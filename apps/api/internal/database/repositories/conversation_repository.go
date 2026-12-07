package repositories

import (
	"context"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
)

// ConversationHistoryFilter is the finished-conversation history predicate.
// Status is not a parameter: historyQuery already limits the list to
// ended/failed rows. From/To bound conversations.started_at.
type ConversationHistoryFilter struct {
	ScenarioID *string
	Mode       enums.ConversationMode
	From       *time.Time
	To         *time.Time
	Limit      int
	Offset     int
}

type ConversationRepository interface {
	Create(ctx context.Context, m *models.Conversation) error

	CreateClosingActive(ctx context.Context, m *models.Conversation) error
	GetByID(ctx context.Context, id string) (*models.Conversation, error)

	ListByUser(ctx context.Context, userID string, f ConversationHistoryFilter) ([]*models.Conversation, error)

	CountByUser(ctx context.Context, userID string, f ConversationHistoryFilter) (int64, error)
	SetSpeechStart(ctx context.Context, id, speechSessionID string, maxDurationSec int, startResponse []byte) (int64, error)

	ClearSpeechStart(ctx context.Context, id string) (int64, error)
	SetStatus(ctx context.Context, id string, from, to enums.ConversationStatus) (int64, error)
	SetEnded(ctx context.Context, id string, durationSec *int) (int64, error)

	Update(ctx context.Context, m *models.Conversation) error

	DeleteIfEmpty(ctx context.Context, id string) (bool, error)

	ListEndedDays(ctx context.Context, userID string, since time.Time) ([]string, error)

	SumDurationSince(ctx context.Context, userID string, since time.Time) (int64, error)
	// ListStaleLive returns conversations still marked live after their own
	// max duration plus a five-minute grace, for admin review. The engine may
	// have died before its finalize callback, so no automatic refund/status
	// change happens here.
	ListStaleLive(ctx context.Context, limit int) ([]*models.Conversation, error)
	WithTx(tx *gorm.DB) ConversationRepository
}

type conversationRepository struct {
	db *gorm.DB
}

func NewConversationRepository(db *gorm.DB) ConversationRepository {
	return &conversationRepository{db: db}
}

func (r *conversationRepository) WithTx(tx *gorm.DB) ConversationRepository {
	return &conversationRepository{db: tx}
}

func (r *conversationRepository) Create(ctx context.Context, m *models.Conversation) error {
	return r.db.WithContext(ctx).Create(m).Error
}

func (r *conversationRepository) GetByID(ctx context.Context, id string) (*models.Conversation, error) {
	if _, err := parseID(id, "conversationId"); err != nil {
		return nil, err
	}
	var m models.Conversation
	if err := r.db.WithContext(ctx).First(&m, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *conversationRepository) historyQuery(ctx context.Context, userID string, f ConversationHistoryFilter) *gorm.DB {
	q := r.db.WithContext(ctx).Model(&models.Conversation{}).
		Joins("Scenario").
		Joins("Scenario.Persona").
		Where("conversations.user_id = ?", userID).
		Where("conversations.status IN ?", []enums.ConversationStatus{
			enums.ConversationStatusEnded, enums.ConversationStatusFailed,
		}).
		Where("EXISTS (SELECT 1 FROM conversation_turns t WHERE t.conversation_id = conversations.id)")
	if f.ScenarioID != nil && *f.ScenarioID != "" {
		q = q.Where("conversations.scenario_id = ?", *f.ScenarioID)
	}
	if f.Mode != "" {
		q = q.Where("conversations.mode = ?", f.Mode)
	}
	if f.From != nil {
		q = q.Where("conversations.started_at >= ?", *f.From)
	}
	if f.To != nil {
		q = q.Where("conversations.started_at <= ?", *f.To)
	}
	return q
}

func (r *conversationRepository) ListByUser(ctx context.Context, userID string, f ConversationHistoryFilter) ([]*models.Conversation, error) {
	var out []*models.Conversation
	if err := r.historyQuery(ctx, userID, f).
		Order("conversations.started_at DESC, conversations.id DESC").
		Limit(f.Limit).Offset(f.Offset).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *conversationRepository) CountByUser(ctx context.Context, userID string, f ConversationHistoryFilter) (int64, error) {
	var n int64
	if err := r.historyQuery(ctx, userID, f).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *conversationRepository) ListStaleLive(ctx context.Context, limit int) ([]*models.Conversation, error) {
	out := make([]*models.Conversation, 0)
	err := r.db.WithContext(ctx).
		Where("status = ?", enums.ConversationStatusLive).
		Where("started_at + make_interval(secs => max_duration_sec) + interval '5 minutes' < now()").
		Order("started_at ASC").
		Limit(limit).
		Find(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *conversationRepository) CreateClosingActive(ctx context.Context, m *models.Conversation) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {

		var ids []string
		if err := tx.Model(&models.Conversation{}).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND status IN ?", m.UserID,
				[]enums.ConversationStatus{enums.ConversationStatusPending, enums.ConversationStatusLive}).
			Pluck("id", &ids).Error; err != nil {
			return err
		}
		if len(ids) > 0 {

			if err := tx.Where("id IN ?", ids).
				Where("COALESCE(speech_session_id, '') = ''").
				Where("NOT EXISTS (SELECT 1 FROM conversation_turns WHERE conversation_id = conversations.id)").
				Delete(&models.Conversation{}).Error; err != nil {
				return err
			}
			var remaining []string
			if err := tx.Model(&models.Conversation{}).Where("id IN ?", ids).Pluck("id", &remaining).Error; err != nil {
				return err
			}
			if len(remaining) > 0 {
				if err := tx.Model(&models.Conversation{}).
					Where("id IN ?", remaining).
					Updates(map[string]any{
						"status":     enums.ConversationStatusEnded,
						"ended_at":   gorm.Expr("COALESCE(ended_at, now())"),
						"updated_at": gorm.Expr("now()"),
					}).Error; err != nil {
					return err
				}
			}
		}
		return tx.Create(m).Error
	})
}

func (r *conversationRepository) SetSpeechStart(ctx context.Context, id, speechSessionID string, maxDurationSec int, startResponse []byte) (int64, error) {
	if _, err := parseID(id, "conversationId"); err != nil {
		return 0, err
	}
	res := r.db.WithContext(ctx).
		Model(&models.Conversation{}).
		Where("id = ? AND status = ? AND COALESCE(speech_session_id, '') = ''", id, enums.ConversationStatusPending).
		Updates(map[string]any{
			"speech_session_id":     speechSessionID,
			"speech_start_response": datatypes.JSON(startResponse),
			"max_duration_sec":      maxDurationSec,
			"updated_at":            gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

// ClearSpeechStart drops a poisoned start cache: the engine no longer knows
// the session (dispatcher restart or pending TTL), so the next /start must
// call the engine again instead of replaying the dead session id. Only a
// still-pending row is cleared — a live/ended conversation keeps its
// history.
func (r *conversationRepository) ClearSpeechStart(ctx context.Context, id string) (int64, error) {
	if _, err := parseID(id, "conversationId"); err != nil {
		return 0, err
	}
	res := r.db.WithContext(ctx).
		Model(&models.Conversation{}).
		Where("id = ? AND status = ?", id, enums.ConversationStatusPending).
		Updates(map[string]any{
			"speech_session_id":     "",
			"speech_start_response": nil,
			"updated_at":            gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

func (r *conversationRepository) SetStatus(ctx context.Context, id string, from, to enums.ConversationStatus) (int64, error) {
	if _, err := parseID(id, "conversationId"); err != nil {
		return 0, err
	}
	res := r.db.WithContext(ctx).
		Model(&models.Conversation{}).
		Where("id = ? AND status = ?", id, from).
		Updates(map[string]any{"status": to, "updated_at": gorm.Expr("now()")})
	return res.RowsAffected, res.Error
}

func (r *conversationRepository) SetEnded(ctx context.Context, id string, durationSec *int) (int64, error) {
	if _, err := parseID(id, "conversationId"); err != nil {
		return 0, err
	}
	updates := map[string]any{
		"status":     gorm.Expr("CASE WHEN status = ? THEN status ELSE ? END", enums.ConversationStatusFailed, enums.ConversationStatusEnded),
		"ended_at":   gorm.Expr("COALESCE(ended_at, now())"),
		"updated_at": gorm.Expr("now()"),
	}
	if durationSec != nil {
		updates["duration_sec"] = gorm.Expr("COALESCE(duration_sec, ?)", *durationSec)
	}
	res := r.db.WithContext(ctx).
		Model(&models.Conversation{}).
		Where("id = ?", id).
		Updates(updates)
	return res.RowsAffected, res.Error
}

func (r *conversationRepository) Update(ctx context.Context, m *models.Conversation) error {
	if _, err := parseID(m.ID, "conversationId"); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Save(m).Error
}

func (r *conversationRepository) DeleteIfEmpty(ctx context.Context, id string) (bool, error) {
	if _, err := parseID(id, "conversationId"); err != nil {
		return false, err
	}
	res := r.db.WithContext(ctx).
		Where("id = ?", id).
		Where("NOT EXISTS (SELECT 1 FROM conversation_turns WHERE conversation_id = conversations.id)").
		Delete(&models.Conversation{})
	return res.RowsAffected > 0, res.Error
}

func (r *conversationRepository) ListEndedDays(ctx context.Context, userID string, since time.Time) ([]string, error) {
	var days []string
	err := r.db.WithContext(ctx).Model(&models.Conversation{}).
		Select("DISTINCT to_char(ended_at AT TIME ZONE 'UTC', 'YYYY-MM-DD')").
		Where("user_id = ? AND status = ? AND ended_at >= ?", userID, enums.ConversationStatusEnded, since).
		Scan(&days).Error
	return days, err
}

func (r *conversationRepository) SumDurationSince(ctx context.Context, userID string, since time.Time) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&models.Conversation{}).
		Select("COALESCE(SUM(duration_sec), 0)").
		Where("user_id = ? AND status = ? AND ended_at >= ?", userID, enums.ConversationStatusEnded, since).
		Scan(&total).Error
	return total, err
}
