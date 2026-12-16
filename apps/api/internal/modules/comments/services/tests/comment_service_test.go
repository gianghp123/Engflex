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
	"engflex-api/internal/modules/comments/services"
)

const (
	testUserID  = "user_1"
	otherUserID = "user_2"
	lessonID    = "11111111-1111-1111-1111-111111111111"
	videoID     = "22222222-2222-2222-2222-222222222222"
	storyID     = "33333333-3333-3333-3333-333333333333"
	examID      = "44444444-4444-4444-4444-444444444444"
	rootID      = "55555555-5555-5555-5555-555555555555"
	replyID     = "66666666-6666-6666-6666-666666666666"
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

func examTarget() repositories.CommentTarget {
	return repositories.CommentTarget{ExamTestID: ptr(examID)}
}

// Each explicit target must round-trip onto the model: the created row
// carries that target column and no other, so the exclusive arc holds.
func TestCommentService_Create_ExplicitTargets(t *testing.T) {
	tests := []struct {
		name   string
		target repositories.CommentTarget
		check  func(t *testing.T, m *models.Comment)
	}{
		{
			name:   "lesson target",
			target: repositories.CommentTarget{LessonID: ptr(lessonID)},
			check: func(t *testing.T, m *models.Comment) {
				t.Helper()
				require.NotNil(t, m.LessonID)
				assert.Equal(t, lessonID, *m.LessonID)
				assert.Nil(t, m.VideoExerciseID)
				assert.Nil(t, m.StoryID)
				assert.Nil(t, m.ExamTestID)
			},
		},
		{
			name:   "video exercise target",
			target: repositories.CommentTarget{VideoExerciseID: ptr(videoID)},
			check: func(t *testing.T, m *models.Comment) {
				t.Helper()
				require.NotNil(t, m.VideoExerciseID)
				assert.Equal(t, videoID, *m.VideoExerciseID)
				assert.Nil(t, m.LessonID)
				assert.Nil(t, m.StoryID)
				assert.Nil(t, m.ExamTestID)
			},
		},
		{
			name:   "story target",
			target: repositories.CommentTarget{StoryID: ptr(storyID)},
			check: func(t *testing.T, m *models.Comment) {
				t.Helper()
				require.NotNil(t, m.StoryID)
				assert.Equal(t, storyID, *m.StoryID)
				assert.Nil(t, m.LessonID)
				assert.Nil(t, m.VideoExerciseID)
				assert.Nil(t, m.ExamTestID)
			},
		},
		{
			name:   "exam test target",
			target: examTarget(),
			check: func(t *testing.T, m *models.Comment) {
				t.Helper()
				require.NotNil(t, m.ExamTestID)
				assert.Equal(t, examID, *m.ExamTestID)
				assert.Nil(t, m.LessonID)
				assert.Nil(t, m.VideoExerciseID)
				assert.Nil(t, m.StoryID)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockCommentRepository(t)
			repo.On("Create", mock.Anything, mock.MatchedBy(func(m *models.Comment) bool {
				return m.UserID == testUserID && m.Body == "hello" && m.ParentID == nil
			})).Return(nil)

			got, err := services.NewCommentService(repo, nil).
				Create(context.Background(), testUserID, tt.target, nil, "hello")

			require.NoError(t, err)
			tt.check(t, got)
			assert.Equal(t, testUserID, got.UserID)
		})
	}
}

// A target that is missing or names two items never reaches the repository:
// the service rejects it before any query runs.
func TestCommentService_Create_RejectsBadTarget(t *testing.T) {
	tests := []struct {
		name   string
		target repositories.CommentTarget
	}{
		{name: "no target", target: repositories.CommentTarget{}},
		{
			name: "two targets",
			target: repositories.CommentTarget{
				LessonID: ptr(lessonID), StoryID: ptr(storyID),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockCommentRepository(t)
			_, err := services.NewCommentService(repo, nil).
				Create(context.Background(), testUserID, tt.target, nil, "hello")
			requireAppError(t, err, http.StatusBadRequest)
			repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
			repo.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
		})
	}
}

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
			parent: &models.Comment{ID: rootID, ExamTestID: ptr(examID)},
		},
		{
			name:       "reply to a reply is refused",
			parent:     &models.Comment{ID: replyID, ExamTestID: ptr(examID), ParentID: ptr(rootID)},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "parent on different content is refused",
			parent:     &models.Comment{ID: rootID, StoryID: ptr(storyID)},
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
			examTests := mocks.NewMockExamTestRepository(t)
			if tt.wantStatus == 0 {
				// Not TOEIC/IELTS (no category joined), so the reply cap
				// never engages and CountByParent is never called.
				examTests.On("GetByID", mock.Anything, examID, false).
					Return(&models.ExamTestCatalog{ExamTest: models.ExamTest{ID: examID}}, nil).Once()
				repo.On("Create", mock.Anything, mock.MatchedBy(func(m *models.Comment) bool {
					return m.UserID == testUserID && m.ParentID != nil && *m.ParentID == rootID
				})).Return(nil)
			}

			parentID := rootID
			if tt.parent != nil && tt.parent.ParentID != nil {
				parentID = replyID
			}
			svc := services.NewCommentService(repo, examTests)
			got, err := svc.Create(context.Background(), testUserID, examTarget(), &parentID, "nice test")

			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "nice test", got.Body)
		})
	}
}

// TOEIC/IELTS reply threads cap at common.MaxExamCommentReplies (4) — the
// highest-traffic discussion threads in the app. Other targets (lessons,
// videos, stories, and non-TOEIC/IELTS exam categories) are not capped.
func TestCommentService_Create_ExamReplyCap(t *testing.T) {
	tests := []struct {
		name          string
		category      *enums.ExamType
		existingCount int64
		wantStatus    int
	}{
		{name: "toeic under the cap is allowed", category: examTypePtr(enums.ExamTypeTOEIC), existingCount: 3},
		{name: "toeic at the cap is refused", category: examTypePtr(enums.ExamTypeTOEIC), existingCount: 4, wantStatus: http.StatusUnprocessableEntity},
		{name: "ielts at the cap is refused", category: examTypePtr(enums.ExamTypeIELTS), existingCount: 4, wantStatus: http.StatusUnprocessableEntity},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parent := &models.Comment{ID: rootID, ExamTestID: ptr(examID)}
			repo := mocks.NewMockCommentRepository(t)
			repo.On("GetByID", mock.Anything, rootID).Return(parent, nil)
			examTests := mocks.NewMockExamTestRepository(t)
			examTests.On("GetByID", mock.Anything, examID, false).
				Return(&models.ExamTestCatalog{
					ExamTest: models.ExamTest{ID: examID, Category: &models.ExamCategory{Type: *tt.category}},
				}, nil)
			repo.On("CountByParent", mock.Anything, rootID).Return(tt.existingCount, nil)
			if tt.wantStatus == 0 {
				repo.On("Create", mock.Anything, mock.Anything).Return(nil)
			}
			svc := services.NewCommentService(repo, examTests)

			parentID := rootID
			_, err := svc.Create(context.Background(), testUserID, examTarget(), &parentID, "another reply")

			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
		})
	}
}

func examTypePtr(v enums.ExamType) *enums.ExamType { return &v }

func TestCommentService_Create_TrimsAndRejectsBlank(t *testing.T) {
	repo := mocks.NewMockCommentRepository(t)
	repo.On("Create", mock.Anything, mock.MatchedBy(func(m *models.Comment) bool {
		return m.Body == "hello"
	})).Return(nil).Maybe()
	svc := services.NewCommentService(repo, nil)

	got, err := svc.Create(context.Background(), testUserID, examTarget(), nil, "  hello  ")
	require.NoError(t, err)
	assert.Equal(t, "hello", got.Body)

	_, err = svc.Create(context.Background(), testUserID, examTarget(), nil, "   ")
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
			updated, err := services.NewCommentService(updRepo, nil).
				Update(context.Background(), testUserID, rootID, "after")

			delRepo := mocks.NewMockCommentRepository(t)
			delRepo.On("GetByID", mock.Anything, rootID).Return(row, nil)
			delRepo.On("Delete", mock.Anything, rootID).Return(nil).Maybe()
			delErr := services.NewCommentService(delRepo, nil).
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
	secondRoot := "77777777-7777-7777-7777-777777777777"
	roots := []*models.Comment{
		{ID: rootID, ExamTestID: ptr(examID)},
		{ID: secondRoot, ExamTestID: ptr(examID)},
	}
	replies := []*models.Comment{
		{ID: replyID, ParentID: ptr(rootID), Body: "first"},
		{ID: "88888888-8888-8888-8888-888888888888", ParentID: ptr(rootID), Body: "second"},
	}

	repo := mocks.NewMockCommentRepository(t)
	repo.On("ListRoots", mock.Anything, examTarget(), 20, 0).Return(roots, int64(2), nil)
	repo.On("ListReplies", mock.Anything, []string{rootID, secondRoot}).Return(replies, nil)

	got, total, err := services.NewCommentService(repo, nil).
		List(context.Background(), examTarget(), 20, 0)

	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	require.Len(t, got, 2)
	assert.Len(t, got[0].Replies, 2)
	assert.Empty(t, got[1].Replies)
}

func TestCommentService_List_SkipsRepliesQueryWhenEmpty(t *testing.T) {
	repo := mocks.NewMockCommentRepository(t)
	repo.On("ListRoots", mock.Anything, examTarget(), 20, 0).
		Return([]*models.Comment{}, int64(0), nil)

	got, total, err := services.NewCommentService(repo, nil).
		List(context.Background(), examTarget(), 20, 0)

	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Empty(t, got)
	repo.AssertNotCalled(t, "ListReplies", mock.Anything, mock.Anything)
}
