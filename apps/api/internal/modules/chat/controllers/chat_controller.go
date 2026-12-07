package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"engflex-api/internal/chat"
	"engflex-api/internal/common"
	"engflex-api/internal/directory"
	"engflex-api/internal/modules/chat/dtos/requests"
	"engflex-api/internal/modules/chat/dtos/responses"
	"engflex-api/internal/modules/chat/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/utils"
)

const (
	// heartbeatInterval keeps intermediaries from reaping an idle stream.
	// Comfortably under the usual 60s load-balancer and ~100s Cloudflare
	// idle cuts.
	heartbeatInterval = 20 * time.Second
	// writeDeadline bounds a single frame write. Without it a dead peer
	// with a full socket buffer parks this goroutine until TCP keepalive
	// eventually gives up.
	writeDeadline = 10 * time.Second
	// defaultHistoryLimit is the scrollback page size.
	defaultHistoryLimit = 20
)

type ChatController struct {
	chat    services.ChatService
	broker  chat.Broker
	authors *directory.Resolver
}

func NewChatController(chatSvc services.ChatService, broker chat.Broker, authors *directory.Resolver) *ChatController {
	return &ChatController{chat: chatSvc, broker: broker, authors: authors}
}

// attachAuthors stamps display names onto a history page in one batched
// lookup. Live SSE frames deliberately skip this — resolving per message
// would put a Clerk round trip in the fan-out path — so the client keeps
// the names it already has for ids it has seen and falls back otherwise.
func (h *ChatController) attachAuthors(ctx context.Context, items []responses.ChatMessage) {
	if h.authors == nil || len(items) == 0 {
		return
	}
	ids := make([]string, 0, len(items))
	for i := range items {
		ids = append(ids, items[i].UserID)
	}
	profiles := h.authors.Resolve(ctx, ids)
	for i := range items {
		if p, ok := profiles[items[i].UserID]; ok {
			items[i].Author = &responses.ChatAuthor{ID: p.ID, Name: p.Name, AvatarURL: p.AvatarURL}
		}
	}
}

func toDTO(m chat.Message) responses.ChatMessage {
	return responses.ChatMessage{
		ID:        m.ID,
		UserID:    m.UserID,
		Body:      m.Body,
		CreatedAt: m.CreatedAt,
	}
}

func encodeEvent(name string, payload any) string {
	body, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("event: %s\ndata: %s\n\n", name, body)
}

// Stream godoc
// @Summary      Subscribe to the community room (SSE)
// @Tags         chat
// @Security     BearerAuth
// @Produce      text/event-stream
// @Success      200 {string} string "event stream"
// @Router       /chat/stream [get]
//
// The loop is written by hand rather than with gin's c.Stream: the real
// select has four arms (client gone, new message, heartbeat, server
// draining) and c.Stream's bool-returning closure hides both that and the
// flush ordering.
func (h *ChatController) Stream(c *gin.Context) {
	sub, err := h.broker.Subscribe(c.Request.Context())
	if err != nil {
		common.Fail(c, common.ServiceUnavailable("chat is restarting"))
		return
	}
	defer sub.Close()

	header := c.Writer.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache, no-transform")
	header.Set("Connection", "keep-alive")
	// Tell nginx and friends not to buffer; without it the proxy holds
	// frames back until its own buffer fills and the stream looks dead.
	header.Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)

	rc := http.NewResponseController(c.Writer)
	write := func(frame string) error {
		if frame == "" {
			return nil
		}
		_ = rc.SetWriteDeadline(time.Now().Add(writeDeadline))
		if _, err := io.WriteString(c.Writer, frame); err != nil {
			return err
		}
		return rc.Flush()
	}

	// Opens the stream immediately and sets the browser's reconnect delay.
	if err := write("retry: 3000\n\n"); err != nil {
		return
	}
	// The backlog was snapshotted in the same broker turn that registered
	// this subscriber, so nothing can be replayed twice or skipped.
	for _, m := range sub.Backlog {
		if err := write(encodeEvent("message", toDTO(m))); err != nil {
			return
		}
	}

	ping := time.NewTicker(heartbeatInterval)
	defer ping.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			// Client went away. Note this does NOT fire on shutdown:
			// http.Server.Shutdown leaves in-flight request contexts alone,
			// which is exactly why the broker has its own Quit channel.
			return

		case <-h.broker.Quit():
			_ = write(encodeEvent("bye", gin.H{"reason": "shutdown"}))
			return

		case m, ok := <-sub.Events:
			if !ok {
				// Drain closes the quit channel and this one together, and
				// select picks at random between two ready cases — so a
				// shutdown reaches the handler through whichever fires
				// first. Both have to say `bye`, or the frame is sent only
				// about half the time.
				switch {
				case errors.Is(sub.Err(), chat.ErrSubscriberOverflow):
					_ = write(encodeEvent("overflow", gin.H{"reason": "too_slow"}))
					slog.WarnContext(c.Request.Context(), "sse subscriber evicted",
						"user_id", middleware.UserID(c))
				case errors.Is(sub.Err(), chat.ErrDrained):
					_ = write(encodeEvent("bye", gin.H{"reason": "shutdown"}))
				}
				return
			}
			if err := write(encodeEvent("message", toDTO(m))); err != nil {
				return
			}

		case <-ping.C:
			// A comment frame: invisible to EventSource, so the client
			// needs no handler for it.
			if err := write(": ping\n\n"); err != nil {
				return
			}
		}
	}
}

// Send godoc
// @Summary      Post a message to the community room
// @Tags         chat
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.SendChatMessage true "message payload"
// @Success      201 {object} common.ApiResponse{data=responses.ChatMessage}
// @Router       /chat/messages [post]
func (h *ChatController) Send(c *gin.Context) {
	var req requests.SendChatMessage
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	m, err := h.chat.Send(c.Request.Context(), middleware.UserID(c), req.Body)
	if err != nil {
		common.Fail(c, err)
		return
	}
	dto := []responses.ChatMessage{{}}
	_ = utils.Map(&dto[0], m)
	h.attachAuthors(c.Request.Context(), dto)
	common.Created(c, "message sent", dto[0])
}

// History godoc
// @Summary      Page backwards through the community room
// @Tags         chat
// @Security     BearerAuth
// @Produce      json
// @Param        before query string false "RFC3339 cursor; omit for the newest page"
// @Param        limit query int false "page size (default 50, max 100)"
// @Success      200 {object} common.ApiResponse{data=[]responses.ChatMessage}
// @Router       /chat/messages [get]
func (h *ChatController) History(c *gin.Context) {
	var req requests.ListChatMessages
	if err := c.ShouldBindQuery(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	var before time.Time
	if req.Before != "" {
		parsed, err := time.Parse(time.RFC3339Nano, req.Before)
		if err != nil {
			common.Fail(c, common.BadRequest("before must be an RFC3339 timestamp"))
			return
		}
		before = parsed
	}
	limit := req.Limit
	if limit == 0 {
		limit = defaultHistoryLimit
	}

	items, err := h.chat.History(c.Request.Context(), before, limit)
	if err != nil {
		common.Fail(c, err)
		return
	}
	dtos := make([]responses.ChatMessage, 0, len(items))
	_ = utils.MapSlice(&dtos, items)
	h.attachAuthors(c.Request.Context(), dtos)
	common.OK(c, "chat history", dtos)
}
