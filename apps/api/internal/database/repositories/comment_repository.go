package repositories

import (
	"context"

	"engflex-api/internal/database/models"

	"gorm.io/gorm"
)

type CommentRepository interface {
	// ListRoots returns one page of top-level comments plus the total root
	// count for the thread. Replies are not included — fetch them for the
	// returned ids with ListReplies, which keeps the query count at two
	// regardless of page size.
	ListRoots(ctx context.Context, contentType, contentID string, limit, offset int) ([]*models.Comment, int64, error)
	ListReplies(ctx context.Context, parentIDs []string) ([]*models.Comment, error)
	GetByID(ctx context.Context, id string) (*models.Comment, error)
	Create(ctx context.Context, m *models.Comment) error
	UpdateBody(ctx context.Context, id, body string) error
	Delete(ctx context.Context, id string) error
	WithTx(tx *gorm.DB) CommentRepository
}

type commentRepository struct {
	db *gorm.DB
}

func NewCommentRepository(db *gorm.DB) CommentRepository {
	return &commentRepository{db: db}
}

func (r *commentRepository) WithTx(tx *gorm.DB) CommentRepository {
	return &commentRepository{db: tx}
}

func (r *commentRepository) ListRoots(ctx context.Context, contentType, contentID string, limit, offset int) ([]*models.Comment, int64, error) {
	if _, err := parseID(contentID, "contentId"); err != nil {
		return nil, 0, err
	}
	base := r.db.WithContext(ctx).Model(&models.Comment{}).
		Where("content_type = ? AND content_id = ? AND parent_id IS NULL", contentType, contentID)

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	out := make([]*models.Comment, 0)
	if err := base.Order("created_at DESC").Limit(limit).Offset(offset).Find(&out).Error; err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (r *commentRepository) ListReplies(ctx context.Context, parentIDs []string) ([]*models.Comment, error) {
	out := make([]*models.Comment, 0)
	if len(parentIDs) == 0 {
		return out, nil
	}
	if err := r.db.WithContext(ctx).
		Where("parent_id IN ?", parentIDs).
		Order("created_at ASC").
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *commentRepository) GetByID(ctx context.Context, id string) (*models.Comment, error) {
	if _, err := parseID(id, "id"); err != nil {
		return nil, err
	}
	var m models.Comment
	if err := r.db.WithContext(ctx).First(&m, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *commentRepository) Create(ctx context.Context, m *models.Comment) error {
	if _, err := parseID(m.ContentID, "contentId"); err != nil {
		return err
	}
	if m.ParentID != nil {
		if _, err := parseID(*m.ParentID, "parentId"); err != nil {
			return err
		}
	}
	return r.db.WithContext(ctx).Create(m).Error
}

func (r *commentRepository) UpdateBody(ctx context.Context, id, body string) error {
	if _, err := parseID(id, "id"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Model(&models.Comment{}).
		Where("id = ?", id).
		Update("body", body)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// Delete soft-deletes: models.Comment carries gorm.DeletedAt, so this stamps
// the column and every later read filters the row out. Replies are left
// behind on purpose — the ON DELETE CASCADE only fires on a hard delete, and
// orphaning a reply's text would lose a conversation the author did not
// consent to removing.
func (r *commentRepository) Delete(ctx context.Context, id string) error {
	if _, err := parseID(id, "id"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.Comment{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
