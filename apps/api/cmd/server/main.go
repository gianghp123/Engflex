package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/getsentry/sentry-go"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"engflex-api/config"
	"engflex-api/internal/common"
	"engflex-api/internal/logger"
	"engflex-api/internal/metrics"
	"engflex-api/internal/observability"
	"engflex-api/internal/server"
)

// @title			EngFlex API
// @version		1.0
// @description	English learning control plane. Success responses use the {message, data[, pagination]} envelope; failures use {message} with the HTTP status code.
// @host			localhost:8000
// @BasePath		/api/v1
// @securitydefinitions.apikey	BearerAuth
// @in							header
// @name						Authorization
// @description				Clerk session token: "Bearer <token>". Paste any token into the Authorize dialog (remembered across reloads); apps/api/.env carries a long-lived SWAGGER_TESTING_JWT for manual curl calls.
func main() {
	// Load .env (when present) + environment into a typed config.
	// Run from apps/api so the default ".env" resolves.
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// Install the structured logger before anything else logs.
	slog.SetDefault(logger.New(cfg.Log.Level, cfg.Log.Format))

	sentryEnabled, err := observability.Init(cfg.Sentry)
	if err != nil {
		slog.Warn("sentry disabled: init failed", "error", err)
	} else if sentryEnabled {
		defer sentry.Flush(2 * time.Second)
		slog.Info("sentry enabled", "environment", cfg.Sentry.Environment)
	} else {
		slog.Info("sentry disabled: no DSN")
	}

	// Gin's debug output is development noise.
	if cfg.Server.Env != "development" {
		gin.SetMode(gin.ReleaseMode)
	}

	if cfg.Auth.ClerkSecretKey == "" {
		slog.Error("missing CLERK_SECRET_KEY")
		os.Exit(1)
	}
	clerk.SetKey(cfg.Auth.ClerkSecretKey)

	slog.Info("starting engflex api",
		"env", cfg.Server.Env,
		"addr", cfg.Server.Addr(),
		"database", cfg.Database.LogValue(),
	)

	db, err := gorm.Open(postgres.Open(cfg.Database.DSN()), &gorm.Config{})
	if err != nil {
		slog.Error("failed to open database", "error", err)
		os.Exit(1)
	}

	// Option A ships with per-item content gating off (spec §5.4); the
	// switch is read on every content read and never mutated afterwards.
	common.SetContentGating(cfg.Access.ContentGating)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	appMetrics := metrics.New()
	appMetrics.Start(cfg.Metrics.Addr)
	router, lifecycle := server.New(db, cfg, appMetrics)
	if err := lifecycle.Warm(ctx); err != nil {
		slog.Warn("chat history warm failed, starting with empty replay", "error", err)
	}

	slog.Info("swagger docs available", "url", "http://localhost:"+cfg.Server.Port+"/swagger/index.html")

	srv := &http.Server{
		Addr:              cfg.Server.Addr(),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		// WriteTimeout is deliberately left at zero. It is absolute from
		// the start of the response, so any value at all would sever every
		// SSE stream on a fixed schedule. Individual frame writes are
		// bounded by a per-write deadline in the stream handler instead.
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		slog.Error("server exited unexpectedly", "error", err)
		os.Exit(1)
	case <-ctx.Done():
		// Restore default signal handling so a second Ctrl-C kills at once
		// rather than waiting out the drain.
		stop()
		slog.Info("shutdown signal received, releasing sse clients")
		// Drain must run before Shutdown, which waits for connections to
		// fall idle. An SSE stream never does, so without this the server
		// would block for the whole timeout and then cut streams mid-frame.
		lifecycle.Drain()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("graceful shutdown timed out, forcing close", "error", err)
			_ = srv.Close()
		}
		slog.Info("server stopped")
	}
}
