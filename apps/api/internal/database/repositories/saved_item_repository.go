package repositories

import (
	"context"
	"strings"

	"engflex-api/internal/database/models"

	"gorm.io/gorm"
)

type SavedItemRepository interface {
	ListLibrary(ctx context.Context, userID, kind, search string, isAdmin bool, limit, offset int) ([]*models.SavedItem, error)
	CountLibrary(ctx context.Context, userID, kind, search string, isAdmin bool) (int64, error)
	LibraryStats(ctx context.Context, userID string) (*models.SavedLibrary, error)
	GetTarget(ctx context.Context, target BookmarkTarget) (*models.SavedItem, error)
}

type savedItemRepository struct {
	db *gorm.DB
}

func NewSavedItemRepository(db *gorm.DB) SavedItemRepository {
	return &savedItemRepository{db: db}
}

func (r *savedItemRepository) library(ctx context.Context, userID string) *gorm.DB {
	return r.db.WithContext(ctx).Model(&models.SavedItem{}).Table(`(
		SELECT lesson_id, video_exercise_id, story_id, NULL::uuid AS vocabulary_item_id,
		       note, created_at
		FROM bookmarks WHERE user_id = ?
		UNION ALL
		SELECT NULL, NULL, NULL, item_id, note, created_at
		FROM user_vocabulary WHERE user_id = ?
	) AS saved_items`, userID, userID)
}

func joinSavedContent(q *gorm.DB, userID string, isAdmin bool) *gorm.DB {
	return q.
		Joins(`LEFT JOIN lessons AS "Lesson" ON "Lesson".id = saved_items.lesson_id
			AND "Lesson".deleted_at IS NULL
			AND (? OR "Lesson".status = 'published')`, isAdmin).
		Joins(`LEFT JOIN video_exercises AS "VideoExercise" ON "VideoExercise".id = saved_items.video_exercise_id
			AND "VideoExercise".deleted_at IS NULL
			AND (? OR "VideoExercise".status = 'published')`, isAdmin).
		Joins(`LEFT JOIN stories AS "Story" ON "Story".id = saved_items.story_id
			AND "Story".deleted_at IS NULL`).
		Joins(`LEFT JOIN vocabulary_items AS "VocabularyItem" ON "VocabularyItem".id = saved_items.vocabulary_item_id
			AND "VocabularyItem".deleted_at IS NULL
			AND (? OR "VocabularyItem".status = 'published')
			AND ("VocabularyItem".created_by_user_id IS NULL OR "VocabularyItem".created_by_user_id = ?)`, isAdmin, userID)
}

func (r *savedItemRepository) filteredLibrary(ctx context.Context, userID, kind, search string, isAdmin bool) *gorm.DB {
	q := joinSavedContent(r.library(ctx, userID), userID, isAdmin)
	switch kind {
	case "lesson":
		q = q.Where("saved_items.lesson_id IS NOT NULL")
	case "video":
		q = q.Where("saved_items.video_exercise_id IS NOT NULL")
	case "story":
		q = q.Where("saved_items.story_id IS NOT NULL")
	case "vocab":
		q = q.Where("saved_items.vocabulary_item_id IS NOT NULL")
	case "":
	default:
		q = q.Where("1 = 0")
	}
	if search = strings.TrimSpace(search); search != "" {
		q = q.Where(`strpos(lower(concat_ws(' ', "Lesson".title, "VideoExercise".title, "Story".title, "VocabularyItem".term, saved_items.note)), lower(?)) > 0`, search)
	}
	return q
}

func (r *savedItemRepository) GetTarget(ctx context.Context, target BookmarkTarget) (*models.SavedItem, error) {
	if err := target.Validate(); err != nil {
		return nil, err
	}
	_, id := target.Column()
	if _, err := parseID(id, "target id"); err != nil {
		return nil, err
	}
	var item models.SavedItem
	source := r.db.WithContext(ctx).Model(&models.SavedItem{}).
		Table("(SELECT ?::uuid AS lesson_id, ?::uuid AS video_exercise_id, ?::uuid AS story_id, NULL::uuid AS vocabulary_item_id) AS saved_items",
			target.LessonID, target.VideoExerciseID, target.StoryID)
	err := joinSavedContent(source, "", true).
		Select(`saved_items.*,
			"Lesson".id AS "Lesson__id", "Lesson".status AS "Lesson__status",
			"VideoExercise".id AS "VideoExercise__id", "VideoExercise".status AS "VideoExercise__status",
			"Story".id AS "Story__id"`).
		Take(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *savedItemRepository) ListLibrary(ctx context.Context, userID, kind, search string, isAdmin bool, limit, offset int) ([]*models.SavedItem, error) {
	items := make([]*models.SavedItem, 0)
	err := r.filteredLibrary(ctx, userID, kind, search, isAdmin).
		Select(`saved_items.*,
			"Lesson".id AS "Lesson__id", "Lesson".title AS "Lesson__title", "Lesson".slug AS "Lesson__slug", "Lesson".description AS "Lesson__description",
			"VideoExercise".id AS "VideoExercise__id", "VideoExercise".slug AS "VideoExercise__slug", "VideoExercise".title AS "VideoExercise__title", "VideoExercise".description AS "VideoExercise__description",
			"Story".id AS "Story__id", "Story".title AS "Story__title", "Story".slug AS "Story__slug",
			"VocabularyItem".id AS "VocabularyItem__id", "VocabularyItem".term AS "VocabularyItem__term", "VocabularyItem".definition AS "VocabularyItem__definition"`).
		Order("saved_items.created_at DESC, saved_items.lesson_id, saved_items.video_exercise_id, saved_items.story_id, saved_items.vocabulary_item_id").
		Limit(limit).Offset(offset).Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *savedItemRepository) CountLibrary(ctx context.Context, userID, kind, search string, isAdmin bool) (int64, error) {
	var total int64
	err := r.filteredLibrary(ctx, userID, kind, search, isAdmin).Count(&total).Error
	return total, err
}

func (r *savedItemRepository) LibraryStats(ctx context.Context, userID string) (*models.SavedLibrary, error) {
	var library models.SavedLibrary
	if err := r.library(ctx, userID).Select(`count(*) AS total,
		count(*) FILTER (WHERE btrim(note) <> '') AS with_notes,
		count(*) FILTER (WHERE lesson_id IS NOT NULL) AS lesson,
		count(*) FILTER (WHERE video_exercise_id IS NOT NULL) AS video,
		count(*) FILTER (WHERE story_id IS NOT NULL) AS story,
		count(*) FILTER (WHERE vocabulary_item_id IS NOT NULL) AS vocab`).Scan(&library).Error; err != nil {
		return nil, err
	}
	return &library, nil
}
