package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/lessons/dtos/responses"
	"engflex-api/internal/modules/lessons/services"
	pronunciationmocks "engflex-api/internal/voice/pronunciation/mocks"
)

// writingTryFixture builds one archived try; the label makes ordering
// assertions readable.
func writingTryFixture(label string) services.WritingTryDetail {
	return services.WritingTryDetail{
		Feedback:   writingCanned(),
		RawHash:    services.WritingHashForTest(label),
		WordCount:  len(strings.Fields(label)),
		RawText:    label,
		Language:   "English",
		PromptHash: "archived-prompt",
		ScoredAt:   "2026-01-01T00:00:00Z",
	}
}

// writingDetailAttempt builds an attempt whose writing part carries an
// explicit detail/status/score, so state and archive tests can seed exact
// stored shapes.
func writingDetailAttempt(userID string, status string, score float64, detail services.WritingPartDetail) *models.Attempt {
	m := writingOpenAttempt()
	m.UserID = userID
	parts := map[string]services.PartEntry{
		writingActID: {
			Type: enums.AttemptTypeWriting, Status: status, Score: score, Detail: detail,
		},
	}
	raw, _ := json.Marshal(parts)
	m.Result = raw
	return m
}

// writingDetailAttemptWithTries seeds a scored current try plus an archive.
func writingDetailAttemptWithTries(label string, tries []services.WritingTryDetail) *models.Attempt {
	detail := services.WritingPartDetail{
		Feedback:   writingCanned(),
		RawHash:    services.WritingHashForTest(label),
		WordCount:  len(strings.Fields(label)),
		RawText:    label,
		Language:   "English",
		PromptHash: "stale-prompt",
		ScoredAt:   "2026-01-02T00:00:00Z",
		Tries:      tries,
	}
	return writingDetailAttempt(writingUserID, services.PartStatusScored, 75, detail)
}

func TestScoreWritingTryHistory(t *testing.T) {
	previous := writingText + " Thanks."
	tests := []struct {
		name        string
		attempt     func(t *testing.T) *models.Attempt
		text        string
		llmError    bool
		cacheHit    bool
		wantSaved   bool
		wantStatus  string
		wantTries   int
		wantNewest  string
		wantDropped string
	}{
		{
			name:       "new text archives the previous current try",
			attempt:    func(t *testing.T) *models.Attempt { return writingDetailAttemptWithTries(previous, nil) },
			text:       previous + " One more sentence.",
			wantSaved:  true,
			wantStatus: services.PartStatusScored,
			wantTries:  1,
			wantNewest: previous,
		},
		{
			name:       "cache hit adds no try and writes nothing",
			attempt:    func(t *testing.T) *models.Attempt { return writingScoredAttempt(t) },
			text:       writingText,
			cacheHit:   true,
			wantStatus: services.PartStatusScored,
			wantTries:  0,
		},
		{
			name: "history is capped keeping the newest archive",
			attempt: func(t *testing.T) *models.Attempt {
				tries := make([]services.WritingTryDetail, 0, 20)
				for i := 20; i >= 1; i-- {
					tries = append(tries, writingTryFixture(fmt.Sprintf("old try %d", i)))
				}
				return writingDetailAttemptWithTries(previous, tries)
			},
			text:        previous + " Newest draft.",
			wantSaved:   true,
			wantStatus:  services.PartStatusScored,
			wantTries:   20,
			wantNewest:  previous,
			wantDropped: "old try 1",
		},
		{
			name: "ai failure keeps the archive",
			attempt: func(t *testing.T) *models.Attempt {
				return writingDetailAttemptWithTries(previous, []services.WritingTryDetail{writingTryFixture("kept try")})
			},
			text:       previous + " Failed draft.",
			llmError:   true,
			wantSaved:  true,
			wantStatus: services.PartStatusAIUnavailable,
			wantTries:  1,
			wantNewest: "kept try",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockLessonActivityRepository(t)
			attempts := mocks.NewMockAttemptRepository(t)
			llm := llmmocks.NewMockLLMClient(t)
			seed := tt.attempt(t)
			repo.EXPECT().GetByID(mock.Anything, writingActID).Return(writingActivityFixture(), nil).Once()
			attempts.EXPECT().GetByID(mock.Anything, writingOpenID).Return(seed, nil).Once()
			var saved *models.Attempt
			if tt.wantSaved {
				attempts.EXPECT().Update(mock.Anything, mock.Anything).
					Run(func(ctx context.Context, m *models.Attempt) { saved = m }).
					Return(nil).Once()
			}
			if tt.llmError {
				llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(assert.AnError).Once()
			}
			if tt.wantSaved {
				repo.EXPECT().ListByLesson(mock.Anything, mock.Anything).
					Return([]*models.LessonActivity{{ID: writingActID}}, nil).Once()
			}
			if !tt.cacheHit && !tt.llmError {
				expectLLMCanned(llm, writingCanned())
			}
			svc := services.NewLessonActivityService(repo, pronunciationmocks.NewMockScorer(t), llm, attempts, newStateRepo(t), mocks.NewMockLessonRepository(t))

			_, err := svc.ScoreWriting(context.Background(), writingUserID, writingActID, writingOpenID, tt.text, "")

			if tt.llmError {
				requireAppError(t, err, http.StatusServiceUnavailable)
			} else {
				require.NoError(t, err)
			}
			if !tt.wantSaved {
				assert.Nil(t, saved)
				return
			}
			require.NotNil(t, saved)
			var parts map[string]services.PartEntry
			require.NoError(t, json.Unmarshal(saved.Result, &parts))
			entry, ok := parts[writingActID]
			require.True(t, ok)
			assert.Equal(t, tt.wantStatus, entry.Status)
			if entry.Detail == nil {
				assert.Zero(t, tt.wantTries)
				return
			}
			raw, merr := json.Marshal(entry.Detail)
			require.NoError(t, merr)
			var detail services.WritingPartDetail
			require.NoError(t, json.Unmarshal(raw, &detail))
			require.Len(t, detail.Tries, tt.wantTries)
			if tt.wantNewest != "" {
				assert.Equal(t, tt.wantNewest, detail.Tries[0].RawText)
				if tt.wantNewest == previous {
					assert.NotEmpty(t, detail.Tries[0].ID, "archived tries get a stable render id")
				}
			}
			if tt.wantDropped != "" {
				for _, try := range detail.Tries {
					assert.NotEqual(t, tt.wantDropped, try.RawText)
				}
			}
		})
	}
}

func TestGetWritingState(t *testing.T) {
	tests := []struct {
		name       string
		attempt    func(t *testing.T) *models.Attempt
		activity   *models.LessonActivity
		wantStatus int
		check      func(*testing.T, *responses.WritingStateResponse)
	}{
		{
			name: "returns the draft latest score and archived tries",
			attempt: func(t *testing.T) *models.Attempt {
				return writingDetailAttemptWithTries(writingText, []services.WritingTryDetail{writingTryFixture("first try")})
			},
			check: func(t *testing.T, got *responses.WritingStateResponse) {
				t.Helper()
				assert.Equal(t, writingText, got.Text)
				require.NotNil(t, got.Latest)
				assert.Equal(t, 75.0, got.Latest.Summary.Score)
				require.Len(t, got.Tries, 1)
				assert.Equal(t, "first try", got.Tries[0].Text)
				assert.Equal(t, "2026-01-01T00:00:00Z", got.Tries[0].ScoredAt)
				assert.Equal(t, 1, got.Tries[0].Summary.PointsCovered)
			},
		},
		{
			name:       "part missing is 404",
			attempt:    func(t *testing.T) *models.Attempt { return writingOpenAttempt() },
			wantStatus: http.StatusNotFound,
		},
		{
			name: "another user's attempt is 404",
			attempt: func(t *testing.T) *models.Attempt {
				return writingDetailAttempt("someone-else", services.PartStatusScored, 75, services.WritingPartDetail{
					Feedback: writingCanned(), RawText: writingText,
				})
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "non-writing activity is 422",
			activity:   &models.LessonActivity{ID: writingActID, Type: enums.ActivityTypeReading},
			attempt:    func(t *testing.T) *models.Attempt { return writingScoredAttempt(t) },
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "unavailable part still returns archived tries",
			attempt: func(t *testing.T) *models.Attempt {
				return writingDetailAttempt(writingUserID, services.PartStatusAIUnavailable, 0, services.WritingPartDetail{
					Tries: []services.WritingTryDetail{writingTryFixture("kept try")},
				})
			},
			check: func(t *testing.T, got *responses.WritingStateResponse) {
				t.Helper()
				assert.Nil(t, got.Latest)
				require.Len(t, got.Tries, 1)
				assert.Equal(t, "kept try", got.Tries[0].Text)
			},
		},
		{
			name: "redacted draft and try text come back empty",
			attempt: func(t *testing.T) *models.Attempt {
				return writingDetailAttempt(writingUserID, services.PartStatusScored, 75, services.WritingPartDetail{
					Feedback: writingCanned(),
					RawHash:  "kept",
					Tries: []services.WritingTryDetail{{
						Feedback: writingCanned(), RawHash: "kept-try", WordCount: 2,
					}},
				})
			},
			check: func(t *testing.T, got *responses.WritingStateResponse) {
				t.Helper()
				assert.Empty(t, got.Text)
				require.Len(t, got.Tries, 1)
				assert.Empty(t, got.Tries[0].Text)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockLessonActivityRepository(t)
			attempts := mocks.NewMockAttemptRepository(t)
			activity := tt.activity
			if activity == nil {
				activity = writingActivityFixture()
			}
			repo.EXPECT().GetByID(mock.Anything, writingActID).Return(activity, nil).Once()
			if tt.wantStatus != http.StatusUnprocessableEntity {
				attempts.EXPECT().GetByID(mock.Anything, writingOpenID).Return(tt.attempt(t), nil).Once()
			}
			svc := services.NewLessonActivityService(repo, pronunciationmocks.NewMockScorer(t), llmmocks.NewMockLLMClient(t), attempts, newStateRepo(t), mocks.NewMockLessonRepository(t))

			got, err := svc.GetWritingState(context.Background(), writingUserID, writingActID, writingOpenID)

			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			if tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}
