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
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/comments/services"
)

const (
	testUserID  = "user_1"
	otherUserID = "user_2"
	examID      = "11111111-1111-1111-1111-111111111111"
	rootID      = "22222222-2222-2222-2222-222222222222"
	replyID     = "33333333-3333-3333-3333-333333333333"
)

func requireAppError(t *testing.T, err error, expectedStatus int) *common.AppError {
	t.Helper()
	require.Error(t, err)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, expectedStatus, appErr.Status)
	return appErr
}

func ptr(s string) *string { return &s }

// The one-level cap is a service rule — the FK would nest forever — so these
// cases are the only thing standing between the UI and an unbounded tree.
func TestCommentService_Create_ReplyDepth(t *testing.T) {
	tests := []struct {
		name       string
		parent     *models.Comment
		parentErr  error
		wantStatus int
	}{
		{
			name:   "reply to a root is allowed",
			parent: &models.Comment{ID: rootID, ContentType: enums.ContentTypeExam, ContentID: examID},
		},
		{
			name:       "reply to a reply is refused",
			parent:     &models.Comment{ID: replyID, ContentType: enums.ContentTypeExam, ContentID: examID, ParentID: ptr(rootID)},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "parent on different content is refused",
			parent:     &models.Comment{ID: rootID, ContentType: enums.ContentTypeStory, ContentID: examID},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "missing parent is a 404",
			parentErr:  gorm.ErrRecordNotFound,
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockCommentRepository(t)
			repo.On("GetByID", mock.Anything, rootID).Return(tt.parent, tt.parentErr).Maybe()
			repo.On("GetByID", mock.Anything, replyID).Return(tt.parent, tt.parentErr).Maybe()
			if tt.wantStatus == 0 {
				repo.On("Create", mock.Anything, mock.MatchedBy(func(m *models.Comment) bool {
					return m.UserID == testUserID && m.ParentID != nil && *m.ParentID == rootID
				})).Return(nil)
			}

			parentID := rootID
			if tt.parent != nil && tt.parent.ParentID != nil {
				parentID = replyID
			}
			svc := services.NewCommentService(repo)
			got, err := svc.Create(context.Background(), testUserID, enums.ContentTypeExam, examID, &parentID, "nice test")

			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "nice test", got.Body)
		})
	}
}

func TestCommentService_Create_TrimsAndRejectsBlank(t *testing.T) {
	repo := mocks.NewMockCommentRepository(t)
	repo.On("Create", mock.Anything, mock.MatchedBy(func(m *models.Comment) bool {
		return m.Body == "hello"
	})).Return(nil).Maybe()
	svc := services.NewCommentService(repo)

	got, err := svc.Create(context.Background(), testUserID, enums.ContentTypeExam, examID, nil, "  hello  ")
	require.NoError(t, err)
	assert.Equal(t, "hello", got.Body)

	_, err = svc.Create(context.Background(), testUserID, enums.ContentTypeExam, examID, nil, "   ")
	requireAppError(t, err, http.StatusBadRequest)
}

// Ownership is checked on the loaded row, not on a WHERE clause, so a
// non-author gets 403 rather than a misleading 404.
func TestCommentService_AuthorOnlyMutations(t *testing.T) {
	tests := []struct {
		name       string
		owner      string
		wantStatus int
	}{
		{name: "author may edit and delete", owner: testUserID},
		{name: "someone else may not", owner: otherUserID, wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row := &models.Comment{ID: rootID, UserID: tt.owner, Body: "before"}

			updRepo := mocks.NewMockCommentRepository(t)
			updRepo.On("GetByID", mock.Anything, rootID).Return(row, nil)
			updRepo.On("UpdateBody", mock.Anything, rootID, "after").Return(nil).Maybe()
			updated, err := services.NewCommentService(updRepo).
				Update(context.Background(), testUserID, rootID, "after")

			delRepo := mocks.NewMockCommentRepository(t)
			delRepo.On("GetByID", mock.Anything, rootID).Return(row, nil)
			delRepo.On("Delete", mock.Anything, rootID).Return(nil).Maybe()
			delErr := services.NewCommentService(delRepo).
				Delete(context.Background(), testUserID, rootID)

			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				requireAppError(t, delErr, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			require.NoError(t, delErr)
			assert.Equal(t, "after", updated.Body)
		})
	}
}

// Replies arrive as one flat batch keyed by parent; List must bucket them
// onto the right root and leave a childless root with no replies.
func TestCommentService_List_NestsRepliesByParent(t *testing.T) {
	secondRoot := "44444444-4444-4444-4444-444444444444"
	roots := []*models.Comment{
		{ID: rootID, ContentType: enums.ContentTypeExam, ContentID: examID},
		{ID: secondRoot, ContentType: enums.ContentTypeExam, ContentID: examID},
	}
	replies := []*models.Comment{
		{ID: replyID, ParentID: ptr(rootID), Body: "first"},
		{ID: "55555555-5555-5555-5555-555555555555", ParentID: ptr(rootID), Body: "second"},
	}

	repo := mocks.NewMockCommentRepository(t)
	repo.On("ListRoots", mock.Anything, "exam", examID, 20, 0).Return(roots, int64(2), nil)
	repo.On("ListReplies", mock.Anything, []string{rootID, secondRoot}).Return(replies, nil)

	got, total, err := services.NewCommentService(repo).
		List(context.Background(), enums.ContentTypeExam, examID, 20, 0)

	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	require.Len(t, got, 2)
	assert.Len(t, got[0].Replies, 2)
	assert.Empty(t, got[1].Replies)
}

func TestCommentService_List_SkipsRepliesQueryWhenEmpty(t *testing.T) {
	repo := mocks.NewMockCommentRepository(t)
	repo.On("ListRoots", mock.Anything, "exam", examID, 20, 0).
		Return([]*models.Comment{}, int64(0), nil)

	got, total, err := services.NewCommentService(repo).
		List(context.Background(), enums.ContentTypeExam, examID, 20, 0)

	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Empty(t, got)
	repo.AssertNotCalled(t, "ListReplies", mock.Anything, mock.Anything)
}
