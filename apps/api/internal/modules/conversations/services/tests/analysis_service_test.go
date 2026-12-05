package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/conversations/services"
	"engflex-api/internal/voice"
	voicemocks "engflex-api/internal/voice/mocks"
)

const turnID = "33333333-3333-3333-3333-333333333333"

func userTurn() *models.ConversationTurn {
	return &models.ConversationTurn{
		ID: turnID, ConversationID: convID, Position: 1,
		Role: enums.TurnRoleUser, Text: "I go yesterday.",
	}
}

func newAnalysisService(t *testing.T) (*services.ConversationService, *repomocks.MockConversationRepository, *repomocks.MockConversationTurnRepository, *voicemocks.MockVoiceClient, *repomocks.MockFeedbackRepository) {
	t.Helper()
	repo := repomocks.NewMockConversationRepository(t)
	turnsRepo := repomocks.NewMockConversationTurnRepository(t)
	feedback := repomocks.NewMockFeedbackRepository(t)
	engine := voicemocks.NewMockVoiceClient(t)
	pronounce := voicemocks.NewMockPronounceEngine(t)
	// AnalyzeTurn always requires a charged (or grandfathered) session; these
	// tests focus on the analysis payload, so the meter reports committed.
	usageEvents := repomocks.NewMockUsageEventRepository(t)
	usageEvents.EXPECT().HasCommitted(mock.Anything, mock.Anything, mock.Anything).Return(true, nil).Maybe()
	return services.NewConversationService(repo, turnsRepo, engine, pronounce, llmmocks.NewMockLLMClient(t), 300, feedback, repomocks.NewMockScenarioRepository(t), repomocks.NewMockPersonaRepository(t), repomocks.NewMockUserProfileRepository(t), repomocks.NewMockVoiceSettingRepository(t), usageEvents, meteredAccessBundle(t)), repo, turnsRepo, engine, feedback
}

const goodFeedback = `{"corrected":"I went yesterday.","spans":[],"relevance":{"status":"relevant","reason":null},"alternatives":{"language":null,"contextual":null},"tip":"past tense"}`

func TestAnalyzeTurn(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(*repomocks.MockConversationRepository, *repomocks.MockConversationTurnRepository, *voicemocks.MockVoiceClient, *repomocks.MockFeedbackRepository)
		wantStatus int
		check      func(*testing.T, *models.Feedback)
	}{
		{
			name: "upserts feedback for the turn",
			setup: func(repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, engine *voicemocks.MockVoiceClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).
					Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				engine.On("AnalyzeTurn", mock.Anything, mock.MatchedBy(
					func(req voice.AnalyzeTurnRequest) bool {
						return req.Text == "I go yesterday." && req.TurnID == turnID
					})).Return(&voice.AnalyzeTurnResponse{Feedback: json.RawMessage(goodFeedback)}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).
					Return(nil, gorm.ErrRecordNotFound).Once()
				fb.On("Upsert", mock.Anything, mock.Anything).Return(nil)
			},
			check: func(t *testing.T, f *models.Feedback) {
				assert.Equal(t, turnID, f.TurnID)
				assert.Equal(t, userID, f.UserID)
				raw, err := json.Marshal(f.Payload)
				require.NoError(t, err)
				assert.JSONEq(t, goodFeedback, string(raw))
			},
		},
		{
			name: "rejects a bot turn",
			setup: func(repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, _ *voicemocks.MockVoiceClient, _ *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).
					Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(&models.ConversationTurn{
					ID: turnID, ConversationID: convID, Role: enums.TurnRoleAI, Text: "hi",
				}, nil)
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "unknown position is 404",
			setup: func(repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, _ *voicemocks.MockVoiceClient, _ *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).
					Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).
					Return(nil, gorm.ErrRecordNotFound)
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "engine failure persists nothing",
			setup: func(repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, engine *voicemocks.MockVoiceClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).
					Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).
					Return(nil, gorm.ErrRecordNotFound).Once()
				engine.On("AnalyzeTurn", mock.Anything, mock.Anything).
					Return(nil, errors.New("engine 500"))
			},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name: "empty engine feedback persists nothing",
			setup: func(repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, engine *voicemocks.MockVoiceClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).
					Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).
					Return(nil, gorm.ErrRecordNotFound).Once()
				engine.On("AnalyzeTurn", mock.Anything, mock.Anything).
					Return(&voice.AnalyzeTurnResponse{Feedback: json.RawMessage("")}, nil)
			},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name: "non-object feedback persists nothing",
			setup: func(repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, engine *voicemocks.MockVoiceClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).
					Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).
					Return(nil, gorm.ErrRecordNotFound).Once()
				engine.On("AnalyzeTurn", mock.Anything, mock.Anything).
					Return(&voice.AnalyzeTurnResponse{Feedback: json.RawMessage(`[1,2,3]`)}, nil)
			},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name: "wrong-shape feedback persists nothing",
			setup: func(repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, engine *voicemocks.MockVoiceClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).
					Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).
					Return(nil, gorm.ErrRecordNotFound).Once()
				// The engine's pydantic validation should have caught this, but
				// Go is the last gate before the database.
				engine.On("AnalyzeTurn", mock.Anything, mock.Anything).
					Return(&voice.AnalyzeTurnResponse{
						Feedback: json.RawMessage(`{"corrected":"a","tip":"t"}`),
					}, nil)
			},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name: "foreign conversation is 404",
			setup: func(repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, _ *voicemocks.MockVoiceClient, _ *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).
					Return(&models.Conversation{ID: convID, UserID: "someone_else"}, nil)
			},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, turnsRepo, engine, fb := newAnalysisService(t)
			tt.setup(repo, turnsRepo, engine, fb)

			stored, err := svc.AnalyzeTurn(context.Background(), userID, convID, 1, "")

			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				assert.Nil(t, stored)
				return
			}
			require.NoError(t, err)
			tt.check(t, stored)
		})
	}
}

func TestAnalyze_SendsUpToFiveContextTurns(t *testing.T) {
	svc, repo, turnsRepo, engine, fb := newAnalysisService(t)
	turns := []*models.ConversationTurn{}
	for i := 1; i <= 8; i++ {
		turns = append(turns, &models.ConversationTurn{
			ID:       "44444444-4444-4444-4444-44444444444" + string(rune('0'+i)),
			Text:     "prior",
			Role:     enums.TurnRoleAI,
			Position: i,
		})
	}
	target := userTurn()
	target.Position = 9
	turns = append(turns, target)
	repo.On("GetByID", mock.Anything, convID).
		Return(&models.Conversation{ID: convID, UserID: userID}, nil)
	turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
	turnsRepo.On("ListTurns", mock.Anything, convID).Return(turns, nil)
	engine.On("AnalyzeTurn", mock.Anything, mock.MatchedBy(
		func(req voice.AnalyzeTurnRequest) bool { return len(req.Context) == 5 },
	)).Return(&voice.AnalyzeTurnResponse{Feedback: json.RawMessage(goodFeedback)}, nil)
	fb.On("GetByTurnID", mock.Anything, turnID).
		Return(nil, gorm.ErrRecordNotFound).Once()
	fb.On("Upsert", mock.Anything, mock.Anything).Return(nil)

	_, err := svc.AnalyzeTurn(context.Background(), userID, convID, 1, "")
	require.NoError(t, err)
}

// TestBuildAnalyzeRequest_CarriesTheResolvedLanguage pins the explanation
// language reaching the engine payload. Weight and resolution live in
// AnalyzeTurn / llm.ExplanationLanguage; this is the hand-off itself.
func TestBuildAnalyzeRequest_CarriesTheResolvedLanguage(t *testing.T) {
	svc, _, turnsRepo, _, _ := newAnalysisService(t)
	turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
	turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)

	req, err := svc.BuildAnalyzeRequest(context.Background(), convID, 1, "Vietnamese")
	require.NoError(t, err)
	assert.Equal(t, "Vietnamese", req.Language)
}

func TestAnalyze_RequestCarriesNoLevelOrObjective(t *testing.T) {
	svc, _, turnsRepo, _, _ := newAnalysisService(t)
	// BuildAnalyzeRequest performs no ownership check (AnalyzeTurn does that
	// first), so GetByID is deliberately unmocked here.
	turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
	turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
	// BuildAnalyzeRequest stops before the engine call: engine and Upsert are
	// deliberately unmocked, so any call to them would fail the test.

	req, err := svc.BuildAnalyzeRequest(context.Background(), convID, 1, "")
	require.NoError(t, err)
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "cefr")
	assert.NotContains(t, string(raw), "objective")
}

func TestGetWithFeedback_AttachesFeedbackToTurns(t *testing.T) {
	tests := []struct {
		name         string
		turns        []*models.ConversationTurn
		wantTip      string
		wantLanguage string
		wantFirst    bool
	}{
		{
			name: "coaching record rides along with the turn",
			turns: []*models.ConversationTurn{
				{
					ID: turnID, ConversationID: convID, Position: 1,
					Feedback: &models.Feedback{
						TurnID:  turnID,
						Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
					},
				},
				{ID: "44444444-4444-4444-4444-444444444444", ConversationID: convID, Position: 2, Role: enums.TurnRoleAI},
			},
			wantTip:      "past tense",
			wantLanguage: "English",
			wantFirst:    true,
		},
		{
			name: "versioned cache key is stripped for display",
			turns: []*models.ConversationTurn{
				{
					ID: turnID, ConversationID: convID, Position: 1,
					Feedback: &models.Feedback{
						TurnID:   turnID,
						Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
						Language: "Vietnamese:v3",
					},
				},
			},
			wantTip:      "past tense",
			wantLanguage: "Vietnamese",
			wantFirst:    true,
		},
		{
			name: "a corrupt payload leaves the turn without coaching",
			turns: []*models.ConversationTurn{
				{
					ID: turnID, ConversationID: convID, Position: 1,
					Feedback: &models.Feedback{TurnID: turnID},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, turnsRepo, _, _ := newAnalysisService(t)
			repo.On("GetByID", mock.Anything, convID).
				Return(&models.Conversation{ID: convID, UserID: userID}, nil)
			turnsRepo.On("ListTurnsWithFeedback", mock.Anything, convID).Return(tt.turns, nil)

			_, turns, err := svc.GetWithFeedback(context.Background(), userID, convID)

			require.NoError(t, err)
			require.Len(t, turns, len(tt.turns))
			if tt.wantFirst {
				require.NotNil(t, turns[0].Feedback)
				assert.Equal(t, tt.wantTip, turns[0].Feedback.Payload.Tip)
				assert.Equal(t, tt.wantLanguage, turns[0].Feedback.Language)
				if len(turns) > 1 {
					assert.Nil(t, turns[1].Feedback, "a turn with no feedback keeps a nil relation")
				}
				return
			}
			assert.Nil(t, turns[0].Feedback)
		})
	}
}

func TestAnalyzeTurnCache(t *testing.T) {
	textHash := services.AnalysisTextHashForTest(userTurn().Text)
	tests := []struct {
		name       string
		stored     *models.Feedback
		language   string
		wantStatus int
		wantCalls  int
		wantLang   string
		wantCount  int
	}{
		{
			name: "same locale and prompt version returns the stored analysis without an engine call",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "English:v3", AnalysisCount: 1, TextHash: textHash,
			},
			language:   "",
			wantStatus: http.StatusOK,
			wantCalls:  0,
		},
		{
			name: "same locale and prompt version at the cap is still served from cache",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "English:v3", AnalysisCount: 5, TextHash: textHash,
			},
			language:   "",
			wantStatus: http.StatusOK,
			wantCalls:  0,
		},
		{
			name: "new prompt version invalidates the English cache even at the cap",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "English", AnalysisCount: 5, TextHash: textHash,
			},
			language:   "",
			wantStatus: http.StatusOK,
			wantCalls:  1,
			wantLang:   "English:v3",
			wantCount:  6,
		},
		{
			name: "changed locale regenerates and increments the count",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "English:v3", AnalysisCount: 1, TextHash: textHash,
			},
			language:   "vi",
			wantStatus: http.StatusOK,
			wantCalls:  1,
			wantLang:   "Vietnamese:v3",
			wantCount:  2,
		},
		{
			name: "legacy empty language at the cap upgrades as English",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "", AnalysisCount: 5, TextHash: textHash,
			},
			language:   "",
			wantStatus: http.StatusOK,
			wantCalls:  1,
			wantLang:   "English:v3",
			wantCount:  6,
		},
		{
			name: "old prompt version regenerates instead of serving its payload",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "Vietnamese", AnalysisCount: 1, TextHash: textHash,
			},
			language:   "vi",
			wantStatus: http.StatusOK,
			wantCalls:  1,
			wantLang:   "Vietnamese:v3",
			wantCount:  2,
		},
		{
			name: "current prompt version is served from cache",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "Vietnamese:v3", AnalysisCount: 2, TextHash: textHash,
			},
			language:   "vi",
			wantStatus: http.StatusOK,
			wantCalls:  0,
		},
		{
			name: "prompt-version upgrade at the cap regenerates once",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "Vietnamese", AnalysisCount: 5, TextHash: textHash,
			},
			language:   "vi",
			wantStatus: http.StatusOK,
			wantCalls:  1,
			wantLang:   "Vietnamese:v3",
			wantCount:  6,
		},
		{
			name: "same prompt-version locale at the cap is a cache hit",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "Vietnamese:v3", AnalysisCount: 5, TextHash: textHash,
			},
			language:   "vi",
			wantStatus: http.StatusOK,
			wantCalls:  0,
		},
		{
			name: "changed text invalidates the cache",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "English:v3", AnalysisCount: 1, TextHash: "stale-text-hash",
			},
			language:   "",
			wantStatus: http.StatusOK,
			wantCalls:  1,
			wantLang:   "English:v3",
			wantCount:  2,
		},
		{
			name: "sixth generation is denied",
			stored: &models.Feedback{
				UserID: userID, TurnID: turnID,
				Payload:  models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
				Language: "English:v3", AnalysisCount: 5, TextHash: textHash,
			},
			language:   "vi",
			wantStatus: http.StatusTooManyRequests,
			wantCalls:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, turnsRepo, engine, fb := newAnalysisService(t)
			repo.On("GetByID", mock.Anything, convID).
				Return(&models.Conversation{ID: convID, UserID: userID}, nil)
			turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
			fb.On("GetByTurnID", mock.Anything, turnID).
				Return(tt.stored, nil)

			if tt.wantCalls == 1 {
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil).Once()
				engine.On("AnalyzeTurn", mock.Anything, mock.Anything).
					Return(&voice.AnalyzeTurnResponse{Feedback: json.RawMessage(goodFeedback)}, nil).Once()
				fb.On("Upsert", mock.Anything, mock.MatchedBy(func(f *models.Feedback) bool {
					return f.Language == tt.wantLang && f.AnalysisCount == tt.wantCount && f.TextHash == textHash
				})).Return(nil).Once()
			}

			got, err := svc.AnalyzeTurn(context.Background(), userID, convID, 1, tt.language)

			if tt.wantStatus == http.StatusOK {
				require.NoError(t, err)
				require.NotNil(t, got)
				if tt.wantCalls == 0 {
					assert.Equal(t, tt.stored.Payload, got.Payload)
					assert.Equal(t, tt.stored.Language, got.Language)
					assert.Equal(t, tt.stored.AnalysisCount, got.AnalysisCount)
				} else {
					assert.Equal(t, "I went yesterday.", got.Payload.Corrected)
					assert.Equal(t, tt.wantLang, got.Language)
					assert.Equal(t, tt.wantCount, got.AnalysisCount)
				}
				return
			}
			requireAppError(t, err, tt.wantStatus)
			var appErr *common.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, common.CodeRateLimited, appErr.Code)
			assert.Nil(t, got)
		})
	}
}

// A double-click on a cold cache must produce one LLM call: singleflight
// serializes the second request into the first result and the count only
// increments once.
func TestAnalyzeTurnDoubleClickDedupes(t *testing.T) {
	svc, repo, turnsRepo, engine, fb := newAnalysisService(t)
	repo.On("GetByID", mock.Anything, convID).
		Return(&models.Conversation{ID: convID, UserID: userID}, nil)
	turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil).Maybe()
	turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil).Once()
	fb.On("GetByTurnID", mock.Anything, turnID).
		Return(nil, gorm.ErrRecordNotFound).Once()

	started := make(chan struct{})
	release := make(chan struct{})
	engine.On("AnalyzeTurn", mock.Anything, mock.Anything).
		Run(func(mock.Arguments) { close(started); <-release }).
		Return(&voice.AnalyzeTurnResponse{Feedback: json.RawMessage(goodFeedback)}, nil).Once()
	fb.On("Upsert", mock.Anything, mock.Anything).Return(nil).Once()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = svc.AnalyzeTurn(context.Background(), userID, convID, 1, "")
	}()
	<-started
	go func() {
		defer wg.Done()
		_, _ = svc.AnalyzeTurn(context.Background(), userID, convID, 1, "")
	}()
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
}
