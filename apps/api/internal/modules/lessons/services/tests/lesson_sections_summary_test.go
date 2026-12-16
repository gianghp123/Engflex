package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/lessons/dtos/requests"
	"engflex-api/internal/modules/lessons/dtos/responses"
	"engflex-api/internal/modules/lessons/services"
	"engflex-api/internal/utils"
)

// ListSections attaches the hub activity summary: one refs query for the
// units that survived filters, grouped back by lesson with counts.
func TestListSectionsAttachesActivitySummary(t *testing.T) {
	tests := []struct {
		name      string
		req       requests.ListLessons
		setupMock func(secs *mocks.MockLessonSectionRepository, attempts *mocks.MockAttemptRepository, acts *mocks.MockLessonActivityRepository)
		wantCheck func(t *testing.T, got []*models.LessonSection)
		// wantStatus, when non-zero, expects ListSections to fail with that
		// status instead of returning sections.
		wantStatus int
	}{
		{
			name: "attaches ordered refs and counts across sections",
			req:  requests.ListLessons{},
			setupMock: func(secs *mocks.MockLessonSectionRepository, attempts *mocks.MockAttemptRepository, acts *mocks.MockLessonActivityRepository) {
				secs.On("ListWithUnits", mock.Anything, repositories.LessonUnitFilter{}, false).
					Return([]*models.LessonSection{
						{ID: "s1", Title: "One", Units: []*models.Lesson{
							{ID: "a", SectionID: "s1", Title: "A"},
						}},
						{ID: "s2", Title: "Two", Units: []*models.Lesson{
							{ID: "b", SectionID: "s2", Title: "B"},
						}},
					}, nil).Once()
				acts.On("ListRefsByLessonIDs", mock.Anything, []string{"a", "b"}).
					Return([]*models.LessonActivity{
						{ID: "a1", LessonID: "a", PartNumber: 1, Type: enums.ActivityTypeReading},
						{ID: "a2", LessonID: "a", PartNumber: 2, Type: enums.ActivityTypeListening},
						{ID: "b1", LessonID: "b", PartNumber: 1, Type: enums.ActivityTypeWriting},
					}, nil).Once()
			},
			wantCheck: func(t *testing.T, got []*models.LessonSection) {
				t.Helper()
				require.Len(t, got, 2)
				require.Equal(t, 2, got[0].Units[0].PartsTotal)
				require.Len(t, got[0].Units[0].Activities, 2)
				require.Equal(t, 2, got[0].Units[0].Activities[1].PartNumber)
				require.Equal(t, 1, got[1].Units[0].PartsTotal)
				require.Equal(t, enums.ActivityTypeWriting, got[1].Units[0].Activities[0].Type)

				// This is the silent-copier guard: the DTO ref slice must survive
				// MapSlice, not only the model slice.
				var dto []responses.UnitSection
				require.NoError(t, utils.MapSlice(&dto, got))
				require.Equal(t, 2, dto[0].Units[0].PartsTotal)
				require.Len(t, dto[0].Units[0].Activities, 2)
				require.Equal(t, "a2", dto[0].Units[0].Activities[1].ID)
			},
		},
		{
			name: "empty units skip the refs query",
			req:  requests.ListLessons{},
			setupMock: func(secs *mocks.MockLessonSectionRepository, attempts *mocks.MockAttemptRepository, acts *mocks.MockLessonActivityRepository) {
				secs.On("ListWithUnits", mock.Anything, repositories.LessonUnitFilter{}, false).
					Return([]*models.LessonSection{
						{ID: "s1", Title: "One"},
					}, nil).Once()
				// No acts expectation: any refs call panics the mock.
			},
			wantCheck: func(t *testing.T, got []*models.LessonSection) {
				t.Helper()
				require.Len(t, got, 1)
				assert.Empty(t, got[0].Units)
			},
		},
		{
			name: "status filter narrows the refs call to surviving units",
			req:  requests.ListLessons{Status: enums.LessonStatusCompleted},
			setupMock: func(secs *mocks.MockLessonSectionRepository, attempts *mocks.MockAttemptRepository, acts *mocks.MockLessonActivityRepository) {
				secs.On("ListWithUnits", mock.Anything, repositories.LessonUnitFilter{}, false).
					Return([]*models.LessonSection{
						{ID: "s1", Title: "One", Units: []*models.Lesson{
							{ID: "u1", SectionID: "s1", Title: "Done"},
							{ID: "u2", SectionID: "s1", Title: "Todo"},
						}},
					}, nil).Once()
				lessonID := "u1"
				attempts.On("ListLessonAttempts", mock.Anything, "user_1").Return([]*models.Attempt{
					{LessonID: &lessonID, Status: enums.AttemptStatusCompleted},
				}, nil).Once()
				acts.On("ListRefsByLessonIDs", mock.Anything, []string{"u1"}).
					Return([]*models.LessonActivity{
						{ID: "u1p1", LessonID: "u1", PartNumber: 1, Type: enums.ActivityTypeReading},
					}, nil).Once()
			},
			wantCheck: func(t *testing.T, got []*models.LessonSection) {
				t.Helper()
				require.Len(t, got, 1)
				require.Len(t, got[0].Units, 1)
				require.Equal(t, "u1", got[0].Units[0].ID)
				require.Equal(t, 1, got[0].Units[0].PartsTotal)
				require.Len(t, got[0].Units[0].Activities, 1)
			},
		},
		{
			name: "surviving unit with zero refs keeps an empty non-nil summary",
			req:  requests.ListLessons{},
			setupMock: func(secs *mocks.MockLessonSectionRepository, attempts *mocks.MockAttemptRepository, acts *mocks.MockLessonActivityRepository) {
				secs.On("ListWithUnits", mock.Anything, repositories.LessonUnitFilter{}, false).
					Return([]*models.LessonSection{
						{ID: "s1", Title: "One", Units: []*models.Lesson{
							{ID: "c", SectionID: "s1", Title: "Empty"},
							{ID: "d", SectionID: "s1", Title: "Full"},
						}},
					}, nil).Once()
				acts.On("ListRefsByLessonIDs", mock.Anything, []string{"c", "d"}).
					Return([]*models.LessonActivity{
						{ID: "d1", LessonID: "d", PartNumber: 1, Type: enums.ActivityTypeSpeaking},
					}, nil).Once()
			},
			wantCheck: func(t *testing.T, got []*models.LessonSection) {
				t.Helper()
				require.Len(t, got, 1)
				require.Len(t, got[0].Units, 2)
				empty := got[0].Units[0]
				require.Equal(t, 0, empty.PartsTotal)
				require.NotNil(t, empty.Activities)
				assert.Empty(t, empty.Activities)
				require.Equal(t, 1, got[0].Units[1].PartsTotal)

				// The wire shape Commit 2 relies on: an empty summary must
				// map to [] rather than null.
				var dto []responses.UnitSection
				require.NoError(t, utils.MapSlice(&dto, got))
				require.NotNil(t, dto[0].Units[0].Activities)
				assert.Empty(t, dto[0].Units[0].Activities)
			},
		},
		{
			name: "refs query error surfaces 500",
			req:  requests.ListLessons{},
			setupMock: func(secs *mocks.MockLessonSectionRepository, attempts *mocks.MockAttemptRepository, acts *mocks.MockLessonActivityRepository) {
				secs.On("ListWithUnits", mock.Anything, repositories.LessonUnitFilter{}, false).
					Return([]*models.LessonSection{
						{ID: "s1", Title: "One", Units: []*models.Lesson{
							{ID: "e", SectionID: "s1", Title: "Broken"},
						}},
					}, nil).Once()
				acts.On("ListRefsByLessonIDs", mock.Anything, []string{"e"}).
					Return(nil, assert.AnError).Once()
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			secMock := mocks.NewMockLessonSectionRepository(t)
			attemptsMock := mocks.NewMockAttemptRepository(t)
			actsMock := mocks.NewMockLessonActivityRepository(t)
			tt.setupMock(secMock, attemptsMock, actsMock)
			svc := services.NewLessonService(secMock, mocks.NewMockLessonRepository(t), attemptsMock, actsMock,
				mocks.NewMockBookmarkRepository(t), mocks.NewMockCommentRepository(t))

			got, err := svc.ListSections(context.Background(), "user_1", tt.req, false)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			tt.wantCheck(t, got)
		})
	}
}
