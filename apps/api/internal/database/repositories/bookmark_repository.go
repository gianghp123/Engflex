package repositories

import (
	"context"

	"engflex-api/internal/common"
	"engflex-api/internal/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BookmarkRepository interface {
	ListByUser(ctx context.Context, userID string, target *BookmarkTarget, kind string) ([]*models.Bookmark, error)
	Get(ctx context.Context, userID string, target BookmarkTarget) (*models.Bookmark, error)
	Create(ctx context.Context, b *models.Bookmark) error
	UpdateNote(ctx context.Context, userID string, target BookmarkTarget, note *string) error
	Delete(ctx context.Context, userID string, target BookmarkTarget) error
	// CountByTarget is the admin delete-impact count: how many bookmarks
	// point at this exact content row, across every user.
	CountByTarget(ctx context.Context, target BookmarkTarget) (int64, error)
	WithTx(tx *gorm.DB) BookmarkRepository
}

type bookmarkRepository struct {
	db *gorm.DB
}

func NewBookmarkRepository(db *gorm.DB) BookmarkRepository {
	return &bookmarkRepository{db: db}
}

func (r *bookmarkRepository) WithTx(tx *gorm.DB) BookmarkRepository {
	return &bookmarkRepository{db: tx}
}

func (r *bookmarkRepository) ListByUser(ctx context.Context, userID string, target *BookmarkTarget, kind string) ([]*models.Bookmark, error) {
	out := make([]*models.Bookmark, 0)
	q := r.db.WithContext(ctx).Where("user_id = ?", userID)
	if target != nil {
		if err := target.Validate(); err != nil {
			return nil, err
		}
		col, id := target.Column()
		q = q.Where(col+" = ?", id)
	} else {
		switch kind {
		case "lesson":
			q = q.Where("lesson_id IS NOT NULL")
		case "video":
			q = q.Where("video_exercise_id IS NOT NULL")
		case "story":
			q = q.Where("story_id IS NOT NULL")
		case "":
		default:
			return nil, &common.InvalidIDError{Name: "kind"}
		}
	}
	if err := q.Order("created_at DESC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *bookmarkRepository) CountByTarget(ctx context.Context, target BookmarkTarget) (int64, error) {
	if err := target.Validate(); err != nil {
		return 0, err
	}
	col, id := target.Column()
	var count int64
	err := r.db.WithContext(ctx).Model(&models.Bookmark{}).Where(col+" = ?", id).Count(&count).Error
	return count, err
}

func (r *bookmarkRepository) Get(ctx context.Context, userID string, target BookmarkTarget) (*models.Bookmark, error) {
	if err := target.Validate(); err != nil {
		return nil, err
	}
	col, id := target.Column()
	if _, err := parseID(id, "target id"); err != nil {
		return nil, err
	}
	var m models.Bookmark
	if err := r.db.WithContext(ctx).First(&m, "user_id = ? AND "+col+" = ?", userID, id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *bookmarkRepository) Create(ctx context.Context, b *models.Bookmark) error {
	target := BookmarkTarget{LessonID: b.LessonID, VideoExerciseID: b.VideoExerciseID, StoryID: b.StoryID}
	if err := target.Validate(); err != nil {
		return err
	}
	_, id := target.Column()
	if _, err := parseID(id, "target id"); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(b).Error
}

func (r *bookmarkRepository) Delete(ctx context.Context, userID string, target BookmarkTarget) error {
	if err := target.Validate(); err != nil {
		return err
	}
	col, id := target.Column()
	if _, err := parseID(id, "target id"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.Bookmark{}, "user_id = ? AND "+col+" = ?", userID, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *bookmarkRepository) UpdateNote(ctx context.Context, userID string, target BookmarkTarget, note *string) error {
	if err := target.Validate(); err != nil {
		return err
	}
	col, id := target.Column()
	if _, err := parseID(id, "target id"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Model(&models.Bookmark{}).
		Where("user_id = ? AND "+col+" = ?", userID, id).
		Update("note", note)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
