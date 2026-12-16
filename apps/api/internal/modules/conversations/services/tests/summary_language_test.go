package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/llm"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/conversations/schemas"
	"engflex-api/internal/modules/conversations/services"
	voicemocks "engflex-api/internal/voice/mocks"
)

// llmMessages avoids the local `llm` client variables shadowing the package name.
type llmMessages = []llm.Message

func newSummaryService(t *testing.T) (*services.ConversationService, *repomocks.MockConversationRepository, *repomocks.MockConversationTurnRepository, *llmmocks.MockLLMClient) {
	t.Helper()
	repo := repomocks.NewMockConversationRepository(t)
	turns := repomocks.NewMockConversationTurnRepository(t)
	llm := llmmocks.NewMockLLMClient(t)
	svc := services.NewConversationService(
		repo,
		turns,
		voicemocks.NewMockVoiceClient(t),
		voicemocks.NewMockPronounceEngine(t),
		llm,
		common.MaxVoiceDurationSec,
		repomocks.NewMockFeedbackRepository(t),
		repomocks.NewMockScenarioRepository(t),
		repomocks.NewMockPersonaRepository(t),
		repomocks.NewMockUserProfileRepository(t),
		repomocks.NewMockVoiceSettingRepository(t),
		repomocks.NewMockUsageEventRepository(t),
		meteredAccessBundle(t),
	)
	return svc, repo, turns, llm
}

func endedConversation() *models.Conversation {
	return &models.Conversation{
		ID:         convID,
		UserID:     userID,
		Status:     enums.ConversationStatusEnded,
		Objectives: datatypes.JSON(`[{"id":1,"label":"Greet the barista","hint":"Say hello"}]`),
	}
}

func summaryTurns() []*models.ConversationTurn {
	return []*models.ConversationTurn{
		{
			ID:             "33333333-3333-3333-3333-333333333333",
			ConversationID: convID,
			Position:       1,
			Role:           enums.TurnRoleUser,
			Text:           "hello i want coffee",
		},
	}
}

func summaryLLMReply() schemas.SessionSummaryLLM {
	return schemas.SessionSummaryLLM{
		Takeaways: []string{"Greeted the barista clearly.", "Answer the size question next time."},
		Objectives: []schemas.ObjectiveVerdict{
			{ID: 1, Status: "done", Evidence: "hello i want coffee"},
		},
		LevelNote: "Elementary speaking level.",
	}
}

func TestSummarizeLanguage(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T)
	}{
		{
			name: "vietnamese language reaches the summary prompt",
			run: func(t *testing.T) {
				svc, repo, turns, llm := newSummaryService(t)
				repo.EXPECT().GetByID(mock.Anything, convID).Return(endedConversation(), nil).Once()
				turns.EXPECT().ListTurnsWithFeedback(mock.Anything, convID).Return(summaryTurns(), nil).Once()
				var prompt string
				llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Run(func(ctx context.Context, messages llmMessages, output any, schemaName string, schema map[string]any) {
						prompt = messages[0].Content
						*output.(*schemas.SessionSummaryLLM) = summaryLLMReply()
					}).Return(nil).Once()
				repo.EXPECT().Update(mock.Anything, mock.Anything).Return(nil).Once()

				got, err := svc.Summarize(context.Background(), userID, convID, "vi", false)

				require.NoError(t, err)
				require.NotNil(t, got)
				assert.Contains(t, prompt, "in Vietnamese only")
				assert.Contains(t, prompt, "takeaways")
				assert.Equal(t, "Elementary speaking level.", got.LevelNote)
			},
		},
		{
			name: "unsupported language maps to 400 without any call",
			run: func(t *testing.T) {
				svc, _, _, llm := newSummaryService(t)

				got, err := svc.Summarize(context.Background(), userID, convID, "zz", false)

				requireAppError(t, err, http.StatusBadRequest)
				assert.Nil(t, got)
				llm.AssertNotCalled(t, "CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
		{
			name: "stored summary returns without an llm call",
			run: func(t *testing.T) {
				svc, repo, _, llm := newSummaryService(t)
				conv := endedConversation()
				conv.Summary = datatypes.JSON(`{"takeaways":["Stored takeaway"],"objectives":[],"levelNote":"Stored level note"}`)
				repo.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()

				got, err := svc.Summarize(context.Background(), userID, convID, "vi", false)

				require.NoError(t, err)
				require.NotNil(t, got)
				assert.Equal(t, []string{"Stored takeaway"}, got.Takeaways)
				assert.Equal(t, "Stored level note", got.LevelNote)
				llm.AssertNotCalled(t, "CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
		{
			name: "regenerate bypasses the stored recap and writes language/version",
			run: func(t *testing.T) {
				svc, repo, turns, llm := newSummaryService(t)
				conv := endedConversation()
				conv.Summary = datatypes.JSON(`{"takeaways":["Stored takeaway"],"objectives":[],"levelNote":"Stored level note","language":"English"}`)
				repo.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
				turns.EXPECT().ListTurnsWithFeedback(mock.Anything, convID).Return(summaryTurns(), nil).Once()
				llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Run(func(ctx context.Context, messages llmMessages, output any, schemaName string, schema map[string]any) {
						*output.(*schemas.SessionSummaryLLM) = summaryLLMReply()
					}).Return(nil).Once()
				var saved *models.Conversation
				repo.EXPECT().Update(mock.Anything, mock.Anything).
					Run(func(ctx context.Context, m *models.Conversation) { saved = m }).
					Return(nil).Once()

				got, err := svc.Summarize(context.Background(), userID, convID, "vi", true)

				require.NoError(t, err)
				require.NotNil(t, got)
				assert.Equal(t, "Vietnamese", got.Language)
				assert.GreaterOrEqual(t, got.PromptVersion, 2)
				require.NotNil(t, saved)
				var stored models.ConversationSummary
				require.NoError(t, json.Unmarshal(saved.Summary, &stored))
				assert.Equal(t, "Vietnamese", stored.Language)
				assert.GreaterOrEqual(t, stored.PromptVersion, 2)
				assert.Equal(t, "Elementary speaking level.", stored.LevelNote)
			},
		},
		{
			name: "stored recap is returned when regenerate is false",
			run: func(t *testing.T) {
				svc, repo, _, llm := newSummaryService(t)
				conv := endedConversation()
				conv.Summary = datatypes.JSON(`{"takeaways":["Stored takeaway"],"objectives":[],"levelNote":"Stored level note","language":"English","promptVersion":1}`)
				repo.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()

				got, err := svc.Summarize(context.Background(), userID, convID, "vi", false)

				require.NoError(t, err)
				require.NotNil(t, got)
				assert.Equal(t, "English", got.Language)
				assert.Equal(t, 1, got.PromptVersion)
				llm.AssertNotCalled(t, "CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, tt.run)
	}
}
