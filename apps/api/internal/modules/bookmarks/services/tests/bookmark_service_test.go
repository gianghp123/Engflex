package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/bookmarks/dtos/requests"
	"engflex-api/internal/modules/bookmarks/services"
)

func newBookmarkService(t *testing.T, repo *mocks.MockBookmarkRepository, library *mocks.MockSavedItemRepository) services.BookmarkService {
	t.Helper()
	return services.NewBookmarkService(repo, library)
}

func requireAppError(t *testing.T, err error, expectedStatus int) *common.AppError {
	require.Error(t, err)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, expectedStatus, appErr.Status)
	return appErr
}

func TestBookmarkService_Save_Idempotent(t *testing.T) {
	userID := "user_1"
	storyID := "11111111-1111-1111-1111-111111111111"
	lessonID := "22222222-2222-2222-2222-222222222222"
	videoID := "33333333-3333-3333-3333-333333333333"

	tests := []struct {
		name       string
		req        requests.SaveBookmark
		target     *models.SavedItem
		wantStatus int
	}{
		{"story bookmark", requests.SaveBookmark{StoryID: &storyID}, &models.SavedItem{Story: &models.Story{}}, 0},
		{"lesson bookmark", requests.SaveBookmark{LessonID: &lessonID}, &models.SavedItem{Lesson: &models.Lesson{Status: enums.PublishStatusPublished}}, 0},
		{"video bookmark", requests.SaveBookmark{VideoExerciseID: &videoID}, &models.SavedItem{VideoExercise: &models.VideoExercise{Status: enums.PublishStatusPublished}}, 0},
		{"missing story", requests.SaveBookmark{StoryID: &storyID}, &models.SavedItem{}, http.StatusNotFound},
		{"draft lesson", requests.SaveBookmark{LessonID: &storyID}, &models.SavedItem{Lesson: &models.Lesson{Status: enums.PublishStatusDraft}}, http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockBookmarkRepository(t)
			library := mocks.NewMockSavedItemRepository(t)
			target := repositories.BookmarkTarget{
				LessonID: tt.req.LessonID, VideoExerciseID: tt.req.VideoExerciseID, StoryID: tt.req.StoryID,
			}
			library.EXPECT().GetTarget(mock.Anything, target).Return(tt.target, nil)
			svc := newBookmarkService(t, repo, library)
			if tt.wantStatus != 0 {
				got, err := svc.Save(context.Background(), userID, tt.req, false)
				requireAppError(t, err, tt.wantStatus)
				require.Nil(t, got)
				return
			}
			repo.EXPECT().Create(mock.Anything, mock.Anything).Return(nil).Once()
			row := &models.Bookmark{
				UserID: userID, LessonID: tt.req.LessonID,
				VideoExerciseID: tt.req.VideoExerciseID, StoryID: tt.req.StoryID,
			}
			repo.EXPECT().Get(mock.Anything, userID, target).Return(row, nil).Once()

			got, err := svc.Save(context.Background(), userID, tt.req, false)
			require.NoError(t, err)
			require.NotNil(t, got)
		})
	}
}

func TestBookmarkService_SaveUsesExplicitTarget(t *testing.T) {
	const userID = "user_1"
	lessonID := "22222222-2222-2222-2222-222222222222"
	videoID := "33333333-3333-3333-3333-333333333333"
	storyID := "11111111-1111-1111-1111-111111111111"

	tests := []struct {
		name   string
		req    requests.SaveBookmark
		target *models.SavedItem
		check  func(*testing.T, *models.Bookmark)
	}{
		{
			name:   "lesson",
			req:    requests.SaveBookmark{LessonID: &lessonID},
			target: &models.SavedItem{Lesson: &models.Lesson{Status: enums.PublishStatusPublished}},
			check: func(t *testing.T, b *models.Bookmark) {
				require.NotNil(t, b.LessonID)
				require.Equal(t, lessonID, *b.LessonID)
				require.Nil(t, b.VideoExerciseID)
				require.Nil(t, b.StoryID)
			},
		},
		{
			name:   "video",
			req:    requests.SaveBookmark{VideoExerciseID: &videoID},
			target: &models.SavedItem{VideoExercise: &models.VideoExercise{Status: enums.PublishStatusPublished}},
			check: func(t *testing.T, b *models.Bookmark) {
				require.Nil(t, b.LessonID)
				require.NotNil(t, b.VideoExerciseID)
				require.Equal(t, videoID, *b.VideoExerciseID)
				require.Nil(t, b.StoryID)
			},
		},
		{
			name:   "story",
			req:    requests.SaveBookmark{StoryID: &storyID},
			target: &models.SavedItem{Story: &models.Story{}},
			check: func(t *testing.T, b *models.Bookmark) {
				require.Nil(t, b.LessonID)
				require.Nil(t, b.VideoExerciseID)
				require.NotNil(t, b.StoryID)
				require.Equal(t, storyID, *b.StoryID)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockBookmarkRepository(t)
			library := mocks.NewMockSavedItemRepository(t)
			target := repositories.BookmarkTarget{
				LessonID: tt.req.LessonID, VideoExerciseID: tt.req.VideoExerciseID, StoryID: tt.req.StoryID,
			}
			library.EXPECT().GetTarget(mock.Anything, target).Return(tt.target, nil).Once()

			var saved *models.Bookmark
			repo.EXPECT().Create(mock.Anything, mock.Anything).
				Run(func(_ context.Context, b *models.Bookmark) { saved = b }).
				Return(nil).Once()
			repo.EXPECT().Get(mock.Anything, userID, target).
				Return(&models.Bookmark{
					UserID: userID, LessonID: tt.req.LessonID,
					VideoExerciseID: tt.req.VideoExerciseID, StoryID: tt.req.StoryID,
				}, nil).Once()

			svc := services.NewBookmarkService(repo, library)
			got, err := svc.Save(context.Background(), userID, tt.req, false)
			require.NoError(t, err)
			require.NotNil(t, got)
			require.NotNil(t, saved)
			tt.check(t, saved)
		})
	}
}

func TestBookmarkService_ListByUser(t *testing.T) {
	userID := "user_1"
	storyID := "11111111-1111-1111-1111-111111111111"
	lessonID := "22222222-2222-2222-2222-222222222222"
	rows := []*models.Bookmark{
		{UserID: userID, StoryID: &storyID},
		{UserID: userID, LessonID: &lessonID},
	}
	storyTarget := &repositories.BookmarkTarget{StoryID: &storyID}

	tests := []struct {
		name       string
		target     *repositories.BookmarkTarget
		kind       string
		mockReturn []*models.Bookmark
		mockErr    error
		wantErr    bool
		wantStatus int
		wantLen    int
	}{
		{"list all bookmarks", nil, "", rows, nil, false, 0, 2},
		{"list story bookmarks", nil, "story", rows[:1], nil, false, 0, 1},
		{"list by explicit target", storyTarget, "", rows[:1], nil, false, 0, 1},
		{"db error mapped to 500", nil, "", nil, gorm.ErrInvalidDB, true, http.StatusInternalServerError, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockBookmarkRepository(t)
			repo.EXPECT().ListByUser(mock.Anything, userID, tt.target, tt.kind).Return(tt.mockReturn, tt.mockErr).Once()
			svc := newBookmarkService(t, repo, mocks.NewMockSavedItemRepository(t))

			items, err := svc.ListByUser(context.Background(), userID, tt.target, tt.kind)
			if tt.wantErr {
				requireAppError(t, err, tt.wantStatus)
				assert.Nil(t, items)
				return
			}
			require.NoError(t, err)
			assert.Len(t, items, tt.wantLen)
		})
	}
}

func TestBookmarkService_Unsave(t *testing.T) {
	userID := "user_1"
	storyID := "11111111-1111-1111-1111-111111111111"
	target := repositories.BookmarkTarget{StoryID: &storyID}

	tests := []struct {
		name       string
		mockErr    error
		wantErr    bool
		wantStatus int
	}{
		{"successful unsave", nil, false, 0},
		{"not found returns 404", gorm.ErrRecordNotFound, true, http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockBookmarkRepository(t)
			repo.EXPECT().Delete(mock.Anything, userID, target).Return(tt.mockErr).Once()
			svc := newBookmarkService(t, repo, mocks.NewMockSavedItemRepository(t))

			err := svc.Unsave(context.Background(), userID, target)
			if tt.wantErr {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
		})
	}
}
