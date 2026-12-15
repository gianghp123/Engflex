package server

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"gorm.io/gorm"

	"engflex-api/config"
	_ "engflex-api/docs"
	chatbroker "engflex-api/internal/chat"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/dictionary"
	"engflex-api/internal/directory"
	"engflex-api/internal/metrics"
	"engflex-api/internal/modules/access"
	"engflex-api/internal/modules/assist"
	"engflex-api/internal/modules/attempts"
	"engflex-api/internal/modules/bookmarks"
	"engflex-api/internal/modules/chat"
	"engflex-api/internal/modules/comments"
	"engflex-api/internal/modules/conversations"
	conversationservices "engflex-api/internal/modules/conversations/services"
	"engflex-api/internal/modules/exams"
	"engflex-api/internal/modules/lessons"
	"engflex-api/internal/modules/marketing"
	"engflex-api/internal/modules/payments"
	"engflex-api/internal/modules/profiles"
	"engflex-api/internal/modules/scenarios"
	"engflex-api/internal/modules/stories"
	"engflex-api/internal/modules/users"
	"engflex-api/internal/modules/videos"
	"engflex-api/internal/modules/vocabulary"
	"engflex-api/internal/modules/wordgame"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/voice"
	"engflex-api/internal/voice/pronunciation"
)

// Lifecycle carries the pieces of the server that outlive a single request
// and therefore cannot be owned by the Gin engine. Only main uses it; tests
// build the engine alone through NewRouter.
type Lifecycle struct {
	// Drain releases every open SSE stream. It must run *before*
	// http.Server.Shutdown, which waits for connections to fall idle — an
	// SSE stream never does, so without this the shutdown blocks for its
	// whole timeout and then kills streams mid-frame.
	Drain func()
	// Warm loads the chat backlog into memory. Separate from route wiring
	// because the router is also built with a nil *gorm.DB in tests.
	Warm func(context.Context) error
}

// NewRouter builds the Gin engine with shared middleware and module routes.
//
// Deprecated: use New, which also returns the Lifecycle. This wrapper stays
// for the route tests, which only exercise routing and pass a nil DB.
func NewRouter(db *gorm.DB, cfg config.Config, m *metrics.Metrics) *gin.Engine {
	engine, _ := New(db, cfg, m)
	return engine
}

// New builds the engine and the lifecycle hooks main needs for a clean
// shutdown. Add domain modules here as they are implemented.
func New(db *gorm.DB, cfg config.Config, appMetrics *metrics.Metrics) (*gin.Engine, *Lifecycle) {
	r := gin.New()
	// Recovery mounts outermost (gin.Default semantics): sentrygin captures
	// the panic first and repanics into Recovery, which writes the
	// {message} envelope. Mounted the other way round, Recovery would
	// swallow the panic before sentrygin sees it and nothing is reported.
	r.Use(
		middleware.Recovery(),
		sentrygin.New(sentrygin.Options{Repanic: true, WaitForDelivery: false}),
		middleware.RequestID(), middleware.RequestLogger(),
	)
	if appMetrics != nil {
		r.Use(appMetrics.GinMiddleware())
	}
	// Trust X-Forwarded-For only from configured proxies so the IP-keyed
	// limiter buckets by real client IP (sona parity). Empty
	// RATE_LIMIT_TRUSTED_PROXIES trusts none: spoofed headers are ignored.
	// Gin defaults to trust-all, which lets any client rotate the header
	// and dodge the limiter — hence the explicit call.
	r.ForwardedByClientIP = true
	proxies := []string{}
	for _, p := range strings.Split(cfg.RateLimit.TrustedProxies, ",") {
		if p = strings.TrimSpace(p); p != "" {
			proxies = append(proxies, p)
		}
	}
	if err := middleware.ApplyProxyTrust(r, proxies); err != nil {
		slog.Error("invalid trusted proxies, trusting none", "value", cfg.RateLimit.TrustedProxies, "error", err)
		if terr := middleware.ApplyProxyTrust(r, nil); terr != nil {
			slog.Error("failed to reset proxy trust", "error", terr)
		}
	}
	r.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.Cors.AllowedOrigins,
		AllowCredentials: true,
		AllowMethods:     []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		MaxAge:           12 * time.Hour,
	}))

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	// Kept from origin/dev so existing probes keep working.
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	// gin-swagger gates every request on a regexp that only accepts an
	// allowlist of asset names (index.html, doc.json, the swagger-ui bundles),
	// so a bare /swagger or /swagger/ is refused from *inside* the handler —
	// gin's own trailing-slash redirect lands straight on that 404. Route both
	// bare forms to the UI entry point so the URL people type works.
	swaggerIndex := func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/swagger/index.html")
	}
	// PersistAuthorization keeps whatever token is pasted into the Authorize
	// dialog in localStorage, so the long-lived SWAGGER_TESTING_JWT (or any
	// freshly minted session token) is entered once instead of on every
	// reload. The doc JSON is unaffected — this is UI state only.
	swaggerAssets := ginSwagger.WrapHandler(swaggerFiles.Handler,
		ginSwagger.PersistAuthorization(true))
	r.GET("/swagger", swaggerIndex)
	r.GET("/swagger/*any", func(c *gin.Context) {
		// The catch-all also matches the bare directory, so screen it here:
		// gin cannot route /swagger/ separately (it panics on the conflict
		// with *any), and c.Param("any") is "/" rather than "" for it.
		if c.Request.URL.Path == "/swagger/" {
			swaggerIndex(c)
			return
		}
		swaggerAssets(c)
	})

	v1 := r.Group("/api/v1")

	// One client for every limiter scope. Built here rather than inside
	// buildLimiter, which used to call redis.NewClient per scope and so
	// opened a fresh connection pool for each one. nil means "no Redis":
	// every scope then uses the in-memory store.
	var redisClient *redis.Client
	if cfg.Redis.URL != "" {
		if opt, err := redis.ParseURL(cfg.Redis.URL); err != nil {
			slog.Warn("rate limiting degraded to memory store", "reason", "bad REDIS_URL", "error", err)
		} else {
			client := redis.NewClient(opt)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			if err := client.Ping(ctx).Err(); err != nil {
				slog.Warn("rate limiting degraded to memory store", "reason", "redis unreachable", "error", err)
				_ = client.Close()
			} else {
				redisClient = client
			}
			cancel()
		}
	}

	// buildLimiter declares a limiter only when the scope has a rate: an
	// unset or empty RATE_LIMIT_* means "no limiter", never a hidden default.
	// When a rate is set it uses the shared Redis store if one connected
	// (shared buckets across replicas) and falls back to the in-memory store
	// otherwise. Any failure degrades loudly but never blocks boot.
	buildLimiter := func(kind, rate, prefix string, keyGetter ...func(*gin.Context) string) gin.HandlerFunc {
		if strings.TrimSpace(rate) == "" {
			return nil
		}
		inMemory := func() gin.HandlerFunc {
			h, err := middleware.NewInMemoryRateLimitMiddleware(rate, keyGetter...)
			if err != nil {
				slog.Error("rate limiting disabled: invalid rate", "kind", kind, "rate", rate, "error", err)
				return nil
			}
			return h
		}
		if redisClient == nil {
			return inMemory()
		}
		h, err := middleware.NewRedisRateLimitMiddleware(
			redisClient, cfg.Redis.KeyPrefix+":rl:"+prefix, rate, keyGetter...)
		if err != nil {
			slog.Error("rate limiting disabled", "kind", kind, "error", err)
			return nil
		}
		return h
	}
	if global := buildLimiter("global", cfg.RateLimit.GlobalRate, "global"); global != nil {
		// Machine-to-machine engine callbacks must never 429: they share
		// the v1 group (and its per-IP bucket) with user traffic. The chat
		// stream is exempt for a different reason: it is one long-lived
		// connection that the browser reopens on every network blip, and
		// counting those reconnects against a per-minute budget would lock
		// a reader out of the room they just dropped from.
		limited := middleware.BypassRateLimitForPrefix("/api/v1/internal/", global)
		v1.Use(middleware.BypassRateLimitForPrefix("/api/v1/chat/stream", limited))
	}
	sessionLimiter := buildLimiter("session", cfg.RateLimit.SessionRate, "session")
	chatLimiter := buildLimiter("chat", cfg.RateLimit.ChatRate, "chat", middleware.UserRateLimitKey)
	translateLimiter := buildLimiter("translate", cfg.RateLimit.TranslateRate, "translate", middleware.UserRateLimitKey)
	generateLimiter := buildLimiter("generate", cfg.RateLimit.GenerateRate, "generate", middleware.UserRateLimitKey)
	ipaLimiter := buildLimiter("ipa", cfg.RateLimit.IPARate, "ipa", middleware.UserRateLimitKey)
	accessSvc := access.NewServices(db, cfg)
	access.RegisterRoutes(v1, accessSvc)
	marketing.RegisterRoutes(v1, db)
	assist.RegisterRoutes(v1, cfg.LLM, translateLimiter)
	conversations.RegisterRoutes(v1, db, cfg.Voice, cfg.LLM, sessionLimiter, &conversationservices.AccessDependencies{
		Policy: accessSvc.Policy,
		Usage:  accessSvc.Usage,
		Loc:    cfg.Access.Location(),
		Tx:     repositories.NewTransactionManager(db),
	}, appMetrics)
	pronounceScorer := pronunciation.NewScorer(voice.NewHTTPPronounceEngine(cfg.Voice.PronounceURL, cfg.Voice.PronounceTimeout))
	scoreGuard := pronunciation.NewInflightGuard(1)
	lessons.RegisterRoutes(v1, db, pronounceScorer, scoreGuard, cfg.LLM, cfg.Media, sessionLimiter)
	wordgame.RegisterRoutes(v1, db, pronounceScorer, scoreGuard, sessionLimiter)
	attempts.RegisterRoutes(v1, db)
	exams.RegisterRoutes(v1, db, cfg.LLM, accessSvc)
	scenarios.RegisterRoutes(v1, db, accessSvc.Policy)
	videos.RegisterRoutes(v1, db, cfg.Voice, sessionLimiter)
	vocabulary.RegisterRoutes(v1, db, cfg.LLM, cfg.Voice, cfg.Minio, generateLimiter, dictionary.NewFreeClient(cfg.Dictionary), ipaLimiter)
	users.RegisterRoutes(v1, db)
	payments.RegisterRoutes(v1, db, accessSvc.Policy, cfg.Sepay)
	profiles.RegisterRoutes(v1, db)
	bookmarks.RegisterRoutes(v1, db)
	// One resolver shared by comments and chat so their author lookups
	// share a cache — the same handful of people are usually in both.
	authors := directory.New()
	comments.RegisterRoutes(v1, db, authors)
	stories.RegisterRoutes(v1, db, cfg.Minio)

	broker := chatbroker.NewHub()
	warmChat := chat.RegisterRoutes(v1, db, broker, authors, chatLimiter)

	return r, &Lifecycle{Drain: broker.Drain, Warm: warmChat}
}
