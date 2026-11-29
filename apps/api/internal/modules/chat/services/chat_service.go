package services

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"engflex-api/internal/chat"
	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
)

// warmDepth is how much history the broker's replay ring holds. Matched to
// the broker's own cap; a larger number here would simply be trimmed.
const warmDepth = 50

type ChatService interface {
	Send(ctx context.Context, userID, body string) (*models.ChatMessage, error)
	History(ctx context.Context, before time.Time, limit int) ([]*models.ChatMessage, error)
	// Warm loads recent history into the broker so reconnecting readers are
	// served from memory instead of hitting the database.
	Warm(ctx context.Context) error
}

type chatService struct {
	repo   repositories.ChatMessageRepository
	broker chat.Broker
}

func NewChatService(repo repositories.ChatMessageRepository, broker chat.Broker) ChatService {
	return &chatService{repo: repo, broker: broker}
}

// Send persists first and broadcasts second. The order matters: reversed,
// a crash between the two would have delivered an id that never existed.
// This way the live fan-out is the only thing lost, and the next boot's
// warm restores the message.
func (s *chatService) Send(ctx context.Context, userID, body string) (*models.ChatMessage, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, common.BadRequest("message body is required")
	}

	m := &models.ChatMessage{
		Room:   models.GlobalChatRoom,
		UserID: userID,
		Body:   body,
	}
	if err := s.repo.Create(ctx, m); err != nil {
		appErr := common.FromDBError(err, "chat message")
		logger.Report(ctx, "send chat message failed", appErr, "userID", userID)
		return nil, appErr
	}

	// A publish failure means the room is draining, not that the message
	// was lost — it is already committed, and readers pick it up on
	// reconnect. Worth a log, not an error to the sender.
	if err := s.broker.Publish(ctx, chat.Message{
		ID:        m.ID,
		UserID:    m.UserID,
		Body:      m.Body,
		CreatedAt: m.CreatedAt,
	}); err != nil {
		slog.WarnContext(ctx, "chat message stored but not broadcast", "id", m.ID, "error", err)
	}
	return m, nil
}

func (s *chatService) History(ctx context.Context, before time.Time, limit int) ([]*models.ChatMessage, error) {
	var (
		items []*models.ChatMessage
		err   error
	)
	if before.IsZero() {
		items, err = s.repo.ListRecent(ctx, models.GlobalChatRoom, limit)
	} else {
		items, err = s.repo.ListBefore(ctx, models.GlobalChatRoom, before, limit)
	}
	if err != nil {
		appErr := common.FromDBError(err, "chat message")
		logger.Report(ctx, "list chat history failed", appErr)
		return nil, appErr
	}
	return items, nil
}

func (s *chatService) Warm(ctx context.Context) error {
	items, err := s.repo.ListRecent(ctx, models.GlobalChatRoom, warmDepth)
	if err != nil {
		return err
	}
	// ListRecent is newest-first for paging; the ring replays in reading
	// order, so flip it.
	seed := make([]chat.Message, 0, len(items))
	for i := len(items) - 1; i >= 0; i-- {
		seed = append(seed, chat.Message{
			ID:        items[i].ID,
			UserID:    items[i].UserID,
			Body:      items[i].Body,
			CreatedAt: items[i].CreatedAt,
		})
	}
	s.broker.Seed(seed)
	slog.InfoContext(ctx, "chat history warmed", "count", len(seed))
	return nil
}
