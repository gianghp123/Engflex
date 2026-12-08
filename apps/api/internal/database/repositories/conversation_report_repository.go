package repositories

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
)

// ErrConversationReportNotOpen means the conditional resolve matched no
// row: another admin already resolved/dismissed it.
var ErrConversationReportNotOpen = errors.New("conversation report is not open")

type ConversationReportFilter struct {
	Status enums.ConversationReportStatus
	Limit  int
	Offset int
}

type ConversationReportRepository interface {
	Create(ctx context.Context, m *models.ConversationReport) error
	GetByID(ctx context.Context, id string) (*models.ConversationReport, error)
	GetByClientEvent(ctx context.Context, userID, clientEventID string) (*models.ConversationReport, error)
	List(ctx context.Context, f ConversationReportFilter) ([]*models.ConversationReport, error)
	Count(ctx context.Context, f ConversationReportFilter) (int64, error)
	Resolve(ctx context.Context, id string, status enums.ConversationReportStatus, adminNote, resolvedBy string, refundedCredits int) (*models.ConversationReport, error)
	WithTx(tx *gorm.DB) ConversationReportRepository
}

type conversationReportRepository struct{ db *gorm.DB }

func NewConversationReportRepository(db *gorm.DB) ConversationReportRepository {
	return &conversationReportRepository{db: db}
}

func (r *conversationReportRepository) WithTx(tx *gorm.DB) ConversationReportRepository {
	return &conversationReportRepository{db: tx}
}

func (r *conversationReportRepository) Create(ctx context.Context, m *models.ConversationReport) error {
	return r.db.WithContext(ctx).Create(m).Error
}

func (r *conversationReportRepository) GetByID(ctx context.Context, id string) (*models.ConversationReport, error) {
	if _, err := parseID(id, "reportId"); err != nil {
		return nil, err
	}
	var m models.ConversationReport
	if err := r.db.WithContext(ctx).First(&m, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *conversationReportRepository) GetByClientEvent(ctx context.Context, userID, clientEventID string) (*models.ConversationReport, error) {
	var m models.ConversationReport
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND client_event_id = ?", userID, clientEventID).
		First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func applyReportFilters(q *gorm.DB, f ConversationReportFilter) *gorm.DB {
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	return q
}

func (r *conversationReportRepository) List(ctx context.Context, f ConversationReportFilter) ([]*models.ConversationReport, error) {
	out := make([]*models.ConversationReport, 0)
	q := applyReportFilters(r.db.WithContext(ctx).Model(&models.ConversationReport{}), f)
	if err := q.Order("created_at DESC").Order("id DESC").Limit(f.Limit).Offset(f.Offset).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *conversationReportRepository) Count(ctx context.Context, f ConversationReportFilter) (int64, error) {
	var n int64
	q := applyReportFilters(r.db.WithContext(ctx).Model(&models.ConversationReport{}), f)
	if err := q.Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *conversationReportRepository) Resolve(ctx context.Context, id string, status enums.ConversationReportStatus, adminNote, resolvedBy string, refundedCredits int) (*models.ConversationReport, error) {
	if _, err := parseID(id, "reportId"); err != nil {
		return nil, err
	}
	res := r.db.WithContext(ctx).Model(&models.ConversationReport{}).
		Where("id = ? AND status = ?", id, enums.ConversationReportStatusOpen).
		Updates(map[string]any{
			"status":           status,
			"admin_note":       adminNote,
			"resolved_by":      resolvedBy,
			"resolved_at":      gorm.Expr("now()"),
			"refunded_credits": refundedCredits,
			"updated_at":       gorm.Expr("now()"),
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrConversationReportNotOpen
	}
	return r.GetByID(ctx, id)
}
