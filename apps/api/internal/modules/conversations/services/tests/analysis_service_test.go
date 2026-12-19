package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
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
	"engflex-api/internal/llm"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/conversations/services"
	voicemocks "engflex-api/internal/voice/mocks"
)

const turnID = "33333333-3333-3333-3333-333333333333"

func userTurn() *models.ConversationTurn {
	return &models.ConversationTurn{
		ID: turnID, ConversationID: convID, Position: 1,
		Role: enums.TurnRoleUser, Text: "I go yesterday.",
	}
}

func newAnalysisService(t *testing.T) (*services.ConversationService, *repomocks.MockConversationRepository, *repomocks.MockConversationTurnRepository, *llmmocks.MockLLMClient, *repomocks.MockFeedbackRepository) {
	t.Helper()
	repo := repomocks.NewMockConversationRepository(t)
	turnsRepo := repomocks.NewMockConversationTurnRepository(t)
	feedback := repomocks.NewMockFeedbackRepository(t)
	engine := voicemocks.NewMockVoiceClient(t)
	pronounce := voicemocks.NewMockPronounceEngine(t)
	client := llmmocks.NewMockLLMClient(t)
	// AnalyzeTurn always requires a charged (or grandfathered) session; these
	// tests focus on the analysis payload, so the meter reports committed.
	usageEvents := repomocks.NewMockUsageEventRepository(t)
	usageEvents.EXPECT().HasCommitted(mock.Anything, mock.Anything, mock.Anything).Return(true, nil).Maybe()
	return services.NewConversationService(repo, turnsRepo, engine, pronounce, client, 300, feedback, repomocks.NewMockScenarioRepository(t), repomocks.NewMockPersonaRepository(t), repomocks.NewMockUserProfileRepository(t), repomocks.NewMockVoiceSettingRepository(t), usageEvents, meteredAccessBundle(t)), repo, turnsRepo, client, feedback
}

const goodFeedback = `{"corrected":"I went yesterday.","spans":[],"relevance":{"status":"relevant","reason":null},"alternatives":{"language":null,"contextual":null},"tip":"past tense"}`

func fillFeedback(t *testing.T, raw string) func(mock.Arguments) {
	t.Helper()
	var fb models.TurnFeedback
	require.NoError(t, json.Unmarshal([]byte(raw), &fb))
	return func(args mock.Arguments) {
		*args.Get(2).(*models.TurnFeedback) = fb
	}
}

func expectFeedback(client *llmmocks.MockLLMClient, t *testing.T, raw string) *mock.Call {
	return client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything).Run(fillFeedback(t, raw)).Return(nil)
}

func TestAnalyzeTurn(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(*testing.T, *repomocks.MockConversationRepository, *repomocks.MockConversationTurnRepository, *llmmocks.MockLLMClient, *repomocks.MockFeedbackRepository)
		wantStatus int
		check      func(*testing.T, *models.Feedback)
	}{
		{
			name: "upserts feedback for the turn",
			setup: func(t *testing.T, repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, client *llmmocks.MockLLMClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				expectFeedback(client, t, goodFeedback).Once()
				fb.On("GetByTurnID", mock.Anything, turnID).Return(nil, gorm.ErrRecordNotFound).Once()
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
			setup: func(t *testing.T, repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, _ *llmmocks.MockLLMClient, _ *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(&models.ConversationTurn{
					ID: turnID, ConversationID: convID, Role: enums.TurnRoleAI, Text: "hi",
				}, nil)
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "unknown position is 404",
			setup: func(t *testing.T, repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, _ *llmmocks.MockLLMClient, _ *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(nil, gorm.ErrRecordNotFound)
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "double failure persists nothing",
			setup: func(t *testing.T, repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, client *llmmocks.MockLLMClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).Return(nil, gorm.ErrRecordNotFound).Once()
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(errors.New("engine 500")).Twice()
			},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name: "refusal is 422 with no retry and no upsert",
			setup: func(t *testing.T, repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, client *llmmocks.MockLLMClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).Return(nil, gorm.ErrRecordNotFound).Once()
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(llm.ErrRefused).Once()
			},
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "refusal on the retry is 422, not 503",
			setup: func(t *testing.T, repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, client *llmmocks.MockLLMClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).Return(nil, gorm.ErrRecordNotFound).Once()
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(errors.New("unusable")).Once()
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(llm.ErrRefused).Once()
			},
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "one reminder retry then success",
			setup: func(t *testing.T, repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, client *llmmocks.MockLLMClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).Return(nil, gorm.ErrRecordNotFound).Once()
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(errors.New("unusable")).Once()
				client.On("CompleteStructured", mock.Anything,
					mock.MatchedBy(func(messages []llm.Message) bool {
						return len(messages) == 2 && strings.Contains(messages[0].Content, "Reply with a single bare JSON object only")
					}), mock.Anything, mock.Anything, mock.Anything).
					Run(fillFeedback(t, goodFeedback)).Return(nil).Once()
				fb.On("Upsert", mock.Anything, mock.MatchedBy(func(f *models.Feedback) bool {
					return f.AnalysisCount == 1
				})).Return(nil).Once()
			},
			check: func(t *testing.T, f *models.Feedback) {
				assert.Equal(t, "I went yesterday.", f.Payload.Corrected)
			},
		},
		{
			name: "normalize rejection persists nothing",
			setup: func(t *testing.T, repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, client *llmmocks.MockLLMClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).Return(nil, gorm.ErrRecordNotFound).Once()
				expectFeedback(client, t, `{"corrected":"","tip":"t"}`).Once()
			},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name: "deletion span is dropped instead of failing the turn",
			setup: func(t *testing.T, repo *repomocks.MockConversationRepository, turnsRepo *repomocks.MockConversationTurnRepository, client *llmmocks.MockLLMClient, fb *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
				turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil)
				fb.On("GetByTurnID", mock.Anything, turnID).Return(nil, gorm.ErrRecordNotFound).Once()
				expectFeedback(client, t, `{"corrected":"I went yesterday.","spans":[{"text":"I go","occurrence":1,"status":"incorrect","errorType":"other","correction":"","reason":"drop"},{"text":"go","occurrence":1,"status":"incorrect","errorType":"verb_tense","correction":"went","reason":"past"}],"relevance":{"status":"relevant","reason":null},"alternatives":{"language":null,"contextual":null},"tip":"past tense"}`).Once()
				fb.On("Upsert", mock.Anything, mock.MatchedBy(func(f *models.Feedback) bool {
					return len(f.Payload.Spans) == 1 && f.Payload.Spans[0].Text == "go"
				})).Return(nil).Once()
			},
			check: func(t *testing.T, f *models.Feedback) {
				require.Len(t, f.Payload.Spans, 1)
				assert.Equal(t, "go", f.Payload.Spans[0].Text)
			},
		},
		{
			name: "foreign conversation is 404",
			setup: func(t *testing.T, repo *repomocks.MockConversationRepository, _ *repomocks.MockConversationTurnRepository, _ *llmmocks.MockLLMClient, _ *repomocks.MockFeedbackRepository) {
				repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: "someone_else"}, nil)
			},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, turnsRepo, client, fb := newAnalysisService(t)
			tt.setup(t, repo, turnsRepo, client, fb)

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
	svc, repo, turnsRepo, client, fb := newAnalysisService(t)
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
	repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
	turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
	turnsRepo.On("ListTurns", mock.Anything, convID).Return(turns, nil)
	client.On("CompleteStructured", mock.Anything,
		mock.MatchedBy(func(messages []llm.Message) bool {
			var payload struct {
				Conversation []any `json:"conversation"`
			}
			return len(messages) == 2 && json.Unmarshal([]byte(messages[1].Content), &payload) == nil && len(payload.Conversation) == 5
		}), mock.Anything, mock.Anything, mock.Anything).
		Run(fillFeedback(t, goodFeedback)).Return(nil).Once()
	fb.On("GetByTurnID", mock.Anything, turnID).Return(nil, gorm.ErrRecordNotFound).Once()
	fb.On("Upsert", mock.Anything, mock.Anything).Return(nil)

	_, err := svc.AnalyzeTurn(context.Background(), userID, convID, 1, "")
	require.NoError(t, err)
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
			wantTip: "past tense", wantLanguage: "English", wantFirst: true,
		},
		{
			name: "versioned cache key is stripped for display",
			turns: []*models.ConversationTurn{
				{
					ID: turnID, ConversationID: convID, Position: 1,
					Feedback: &models.Feedback{
						TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"},
						Language: "Vietnamese:v5",
					},
				},
			},
			wantTip: "past tense", wantLanguage: "Vietnamese", wantFirst: true,
		},
		{
			name: "a corrupt payload leaves the turn without coaching",
			turns: []*models.ConversationTurn{
				{ID: turnID, ConversationID: convID, Position: 1, Feedback: &models.Feedback{TurnID: turnID}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, turnsRepo, _, _ := newAnalysisService(t)
			repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
			turnsRepo.On("ListTurnsWithFeedback", mock.Anything, convID).Return(tt.turns, nil)

			_, turns, err := svc.GetWithFeedback(context.Background(), userID, convID)
			require.NoError(t, err)
			require.Len(t, turns, len(tt.turns))
			if tt.wantFirst {
				require.NotNil(t, turns[0].Feedback)
				assert.Equal(t, tt.wantTip, turns[0].Feedback.Payload.Tip)
				assert.Equal(t, tt.wantLanguage, turns[0].Feedback.Language)
				if len(turns) > 1 {
					assert.Nil(t, turns[1].Feedback)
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
			name:     "same locale and prompt version is a cache hit",
			stored:   &models.Feedback{UserID: userID, TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"}, Language: "English:v5", AnalysisCount: 1, TextHash: textHash},
			language: "", wantStatus: http.StatusOK, wantCalls: 0,
		},
		{
			name:     "same locale at the cap is still a cache hit",
			stored:   &models.Feedback{UserID: userID, TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"}, Language: "English:v5", AnalysisCount: 5, TextHash: textHash},
			language: "", wantStatus: http.StatusOK, wantCalls: 0,
		},
		{
			name:     "new prompt version invalidates English at the cap",
			stored:   &models.Feedback{UserID: userID, TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"}, Language: "English", AnalysisCount: 5, TextHash: textHash},
			language: "", wantStatus: http.StatusOK, wantCalls: 1, wantLang: "English:v5", wantCount: 6,
		},
		{
			name:     "changed locale regenerates",
			stored:   &models.Feedback{UserID: userID, TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"}, Language: "English:v5", AnalysisCount: 1, TextHash: textHash},
			language: "vi", wantStatus: http.StatusOK, wantCalls: 1, wantLang: "Vietnamese:v5", wantCount: 2,
		},
		{
			name:     "legacy empty language at the cap upgrades as English",
			stored:   &models.Feedback{UserID: userID, TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"}, Language: "", AnalysisCount: 5, TextHash: textHash},
			language: "", wantStatus: http.StatusOK, wantCalls: 1, wantLang: "English:v5", wantCount: 6,
		},
		{
			name:     "old prompt version regenerates",
			stored:   &models.Feedback{UserID: userID, TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"}, Language: "Vietnamese", AnalysisCount: 1, TextHash: textHash},
			language: "vi", wantStatus: http.StatusOK, wantCalls: 1, wantLang: "Vietnamese:v5", wantCount: 2,
		},
		{
			name:     "current prompt version is a cache hit",
			stored:   &models.Feedback{UserID: userID, TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"}, Language: "Vietnamese:v5", AnalysisCount: 2, TextHash: textHash},
			language: "vi", wantStatus: http.StatusOK, wantCalls: 0,
		},
		{
			name:     "prompt-version upgrade at the cap regenerates once",
			stored:   &models.Feedback{UserID: userID, TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"}, Language: "Vietnamese", AnalysisCount: 5, TextHash: textHash},
			language: "vi", wantStatus: http.StatusOK, wantCalls: 1, wantLang: "Vietnamese:v5", wantCount: 6,
		},
		{
			name:     "changed text invalidates",
			stored:   &models.Feedback{UserID: userID, TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"}, Language: "English:v5", AnalysisCount: 1, TextHash: "stale-text-hash"},
			language: "", wantStatus: http.StatusOK, wantCalls: 1, wantLang: "English:v5", wantCount: 2,
		},
		{
			name:     "sixth generation is denied",
			stored:   &models.Feedback{UserID: userID, TurnID: turnID, Payload: models.TurnFeedback{Corrected: "I went yesterday.", Tip: "past tense"}, Language: "English:v5", AnalysisCount: 5, TextHash: textHash},
			language: "vi", wantStatus: http.StatusTooManyRequests, wantCalls: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, turnsRepo, client, fb := newAnalysisService(t)
			repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
			turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil)
			fb.On("GetByTurnID", mock.Anything, turnID).Return(tt.stored, nil)

			if tt.wantCalls == 1 {
				turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil).Once()
				expectFeedback(client, t, goodFeedback).Once()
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

func TestAnalyzeTurnDoubleClickDedupes(t *testing.T) {
	svc, repo, turnsRepo, client, fb := newAnalysisService(t)
	repo.On("GetByID", mock.Anything, convID).Return(&models.Conversation{ID: convID, UserID: userID}, nil)
	turnsRepo.On("GetTurnByPosition", mock.Anything, convID, 1).Return(userTurn(), nil).Maybe()
	turnsRepo.On("ListTurns", mock.Anything, convID).Return([]*models.ConversationTurn{userTurn()}, nil).Once()
	fb.On("GetByTurnID", mock.Anything, turnID).Return(nil, gorm.ErrRecordNotFound).Once()

	started := make(chan struct{})
	release := make(chan struct{})
	client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			*args.Get(2).(*models.TurnFeedback) = models.TurnFeedback{
				Corrected: "I went yesterday.", Spans: []models.AnalysisSpan{},
				Relevance: models.Relevance{Status: enums.RelevanceRelevant}, Tip: "past tense",
			}
			close(started)
			<-release
		}).Return(nil).Once()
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
