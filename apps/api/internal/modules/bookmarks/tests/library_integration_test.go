package tests

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/modules/bookmarks/dtos/responses"
	"engflex-api/internal/utils"
)

func TestSavedLibraryPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { require.NoError(t, tx.Rollback().Error) })

	ctx := context.Background()
	userID, otherUser := uuid.NewString(), uuid.NewString()
	story := &models.Story{Slug: uuid.NewString(), Title: "Bookmark story", AudioURL: "fixture"}
	require.NoError(t, tx.Create(story).Error)
	draftVideo := &models.VideoExercise{
		Slug: uuid.NewString(), Title: "Draft video", VideoURL: "fixture",
		Status: enums.PublishStatusDraft,
	}
	require.NoError(t, tx.Create(draftVideo).Error)
	word := &models.VocabularyItem{Term: uuid.NewString(), CEFR: cefrPtr(enums.CEFR("B1")), Status: enums.PublishStatusPublished}
	require.NoError(t, tx.Create(word).Error)
	created := time.Now().UTC().Truncate(time.Second)
	due := created.Add(time.Hour)
	vocab := repositories.NewUserVocabularyRepository(tx)
	require.NoError(t, vocab.Upsert(ctx, &models.UserVocabulary{
		UserID: userID, ItemID: word.ID, SourceType: "manual", State: enums.CardStateReview, Stability: 3.2, SRSDueAt: &due, CreatedAt: created.Add(-2 * time.Second),
	}))
	bookmarks := repositories.NewBookmarkRepository(tx)
	storyID := story.ID
	storyBookmark := &models.Bookmark{UserID: userID, StoryID: &storyID, CreatedAt: created}
	require.NoError(t, bookmarks.Create(ctx, storyBookmark))
	require.NoError(t, bookmarks.Create(ctx, &models.Bookmark{UserID: otherUser, StoryID: &storyID}))
	videoID := draftVideo.ID
	require.NoError(t, bookmarks.Create(ctx, &models.Bookmark{UserID: userID, VideoExerciseID: &videoID, CreatedAt: created.Add(-time.Second)}))
	randomID := uuid.NewString()
	require.NoError(t, tx.SavePoint("bookmark_fk").Error)
	require.Error(t, bookmarks.Create(ctx, &models.Bookmark{UserID: userID, VideoExerciseID: &randomID}))
	require.NoError(t, tx.RollbackTo("bookmark_fk").Error)

	note := "Personal reminder"
	require.NoError(t, vocab.UpdateNote(ctx, userID, word.ID, &note))
	require.ErrorIs(t, vocab.UpdateNote(ctx, otherUser, word.ID, &note), gorm.ErrRecordNotFound)
	state, err := vocab.Get(ctx, userID, word.ID)
	require.NoError(t, err)
	require.Equal(t, enums.CardStateReview, state.State)
	require.InDelta(t, 3.2, state.Stability, 0.0001)
	require.True(t, due.Equal(*state.SRSDueAt))
	storyTarget := repositories.BookmarkTarget{StoryID: &story.ID}
	require.NoError(t, bookmarks.UpdateNote(ctx, userID, storyTarget, &note))
	require.NoError(t, bookmarks.Create(ctx, storyBookmark))
	reloaded, err := bookmarks.Get(ctx, userID, storyTarget)
	require.NoError(t, err)
	require.Equal(t, &note, reloaded.Note)
	require.True(t, created.Equal(reloaded.CreatedAt))

	library := repositories.NewSavedItemRepository(tx)
	target, err := library.GetTarget(ctx, storyTarget)
	require.NoError(t, err)
	require.NotNil(t, target.Story)
	stats, err := library.LibraryStats(ctx, userID)
	require.NoError(t, err)
	require.EqualValues(t, 3, stats.Total)
	require.EqualValues(t, 2, stats.WithNotes)

	tests := []struct {
		name, kind, search string
		offset             int
		total              int64
		wantKind           string
		visible            bool
	}{
		{name: "stable first page across both sources", total: 3, wantKind: "story", visible: true},
		{name: "draft video remains hidden but removable", offset: 1, total: 3, wantKind: "video"},
		{name: "word title searchable for every caller", search: word.Term, total: 1, wantKind: "vocab", visible: true},
		{name: "private note visible to everyone", kind: "vocab", search: "REMINDER", total: 1, wantKind: "vocab", visible: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			total, err := library.CountLibrary(ctx, userID, tt.kind, tt.search, false)
			require.NoError(t, err)
			require.Equal(t, tt.total, total)
			items, err := library.ListLibrary(ctx, userID, tt.kind, tt.search, false, 1, tt.offset)
			require.NoError(t, err)
			if tt.wantKind == "" {
				require.Empty(t, items)
				return
			}
			require.Len(t, items, 1)
			item := items[0]
			switch tt.wantKind {
			case "story":
				require.NotNil(t, item.Story)
				require.Equal(t, story.ID, item.Story.ID)
			case "video":
				require.NotNil(t, item.VideoExerciseID)
				require.Equal(t, draftVideo.ID, *item.VideoExerciseID)
			case "vocab":
				require.NotNil(t, item.VocabularyItem)
				require.Equal(t, word.ID, item.VocabularyItem.ID)
			default:
				t.Fatalf("unknown wantKind %q", tt.wantKind)
			}
			require.Equal(t, tt.visible, item.Story != nil || item.VideoExercise != nil || item.VocabularyItem != nil)
			var dto responses.SavedLibrary
			require.NoError(t, utils.Map(&dto, &models.SavedLibrary{Items: items}))
			require.Len(t, dto.Items, 1)
			dtoItem := dto.Items[0]
			switch tt.wantKind {
			case "story":
				require.NotNil(t, dtoItem.Story)
				require.Equal(t, story.ID, dtoItem.Story.ID)
			case "video":
				require.Nil(t, dtoItem.VideoExercise)
				require.NotNil(t, dtoItem.VideoExerciseID)
				require.Equal(t, draftVideo.ID, *dtoItem.VideoExerciseID)
			case "vocab":
				require.NotNil(t, dtoItem.VocabularyItem)
				require.Equal(t, word.ID, dtoItem.VocabularyItem.ID)
			}
			require.Equal(t, tt.visible, dtoItem.Story != nil || dtoItem.VideoExercise != nil || dtoItem.VocabularyItem != nil)
		})
	}
}

func cefrPtr(v enums.CEFR) *enums.CEFR { return &v }
