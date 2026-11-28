package repositories

import (
	"context"
	"time"

	"engflex-api/internal/database/models"

	"gorm.io/gorm"
)

type ChatMessageRepository interface {
	// ListRecent returns the newest messages first. Used both for the boot
	// warm of the broker's replay ring and for the first scrollback page.
	ListRecent(ctx context.Context, room string, limit int) ([]*models.ChatMessage, error)
	// ListBefore pages backwards through history. Keyset rather than
	// offset: the room grows at the head while a reader scrolls, and an
	// offset would make messages repeat or vanish.
	ListBefore(ctx context.Context, room string, before time.Time, limit int) ([]*models.ChatMessage, error)
	Create(ctx context.Context, m *models.ChatMessage) error
	WithTx(tx *gorm.DB) ChatMessageRepository
}

type chatMessageRepository struct {
	db *gorm.DB
}

func NewChatMessageRepository(db *gorm.DB) ChatMessageRepository {
	return &chatMessageRepository{db: db}
}

func (r *chatMessageRepository) WithTx(tx *gorm.DB) ChatMessageRepository {
	return &chatMessageRepository{db: tx}
}

func (r *chatMessageRepository) ListRecent(ctx context.Context, room string, limit int) ([]*models.ChatMessage, error) {
	out := make([]*models.ChatMessage, 0)
	if err := r.db.WithContext(ctx).
		Where("room = ?", room).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *chatMessageRepository) ListBefore(ctx context.Context, room string, before time.Time, limit int) ([]*models.ChatMessage, error) {
	out := make([]*models.ChatMessage, 0)
	if err := r.db.WithContext(ctx).
		Where("room = ? AND created_at < ?", room, before).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *chatMessageRepository) Create(ctx context.Context, m *models.ChatMessage) error {
	return r.db.WithContext(ctx).Create(m).Error
}
