package tests

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/modules/conversations/prompts"
)

func TestSummarizeDefaultWithoutLearnerTurns(t *testing.T) {
	roleplayObjs := datatypes.JSON(`[{"id":1,"label":"Greet and order a drink","hint":"Say hello and ask for one drink"},{"id":2,"label":"Ask for the bill","hint":"Ask how much it is and say thanks"}]`)
	roleplayMissed := []models.ObjectiveResult{
		{ID: 1, Status: "missed", Evidence: ""},
		{ID: 2, Status: "missed", Evidence: ""},
	}
	tests := []struct {
		name         string
		conv         *models.Conversation
		language     string
		turns        []*models.ConversationTurn
		wantLanguage string
		wantTakeaway string
		wantLevel    string
		wantObjs     []models.ObjectiveResult
	}{
		{
			name: "roleplay with only the partner greeting stores a Vietnamese default",
			conv: &models.Conversation{
				ID: convID, UserID: userID, Status: enums.ConversationStatusEnded,
				Objectives: roleplayObjs,
			},
			language: "vi",
			turns: []*models.ConversationTurn{
				{Position: 1, Role: enums.TurnRoleAI, Text: "Hi there! What can I get for you today?"},
			},
			wantLanguage: "Vietnamese",
			wantTakeaway: "Bạn chưa nói trong buổi luyện này. Hãy thử chào đối tác và trả lời thành tiếng để bắt đầu cuộc trò chuyện nhé.",
			wantLevel:    "Chưa đủ dữ liệu để đánh giá trình độ.",
			wantObjs:     roleplayMissed,
		},
		{
			name: "free talk without turns stores the English default",
			conv: &models.Conversation{
				ID: convID, UserID: userID, Status: enums.ConversationStatusEnded,
				Objectives: datatypes.JSON(`[]`),
			},
			language:     "en",
			turns:        nil,
			wantLanguage: "English",
			wantTakeaway: "You didn't speak in this session. Try greeting your partner and answering out loud to start the conversation.",
			wantLevel:    "Not enough spoken data to estimate a level yet.",
			wantObjs:     []models.ObjectiveResult{},
		},
		{
			name: "whitespace-only learner turn still uses the default",
			conv: &models.Conversation{
				ID: convID, UserID: userID, Status: enums.ConversationStatusEnded,
				Objectives: roleplayObjs,
			},
			turns: []*models.ConversationTurn{
				{Position: 1, Role: enums.TurnRoleAI, Text: "Hi there!"},
				{Position: 2, Role: enums.TurnRoleUser, Text: "   "},
			},
			wantLanguage: "English",
			wantTakeaway: "You didn't speak in this session. Try greeting your partner and answering out loud to start the conversation.",
			wantLevel:    "Not enough spoken data to estimate a level yet.",
			wantObjs:     roleplayMissed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, turns, llm := newSummaryService(t)
			repo.EXPECT().GetByID(mock.Anything, convID).Return(tt.conv, nil).Once()
			turns.EXPECT().ListTurnsWithFeedback(mock.Anything, convID).Return(tt.turns, nil).Once()
			var saved *models.Conversation
			repo.EXPECT().Update(mock.Anything, mock.Anything).
				Run(func(_ context.Context, m *models.Conversation) { saved = m }).
				Return(nil).Once()

			got, err := svc.Summarize(context.Background(), userID, convID, tt.language, false)

			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, []string{tt.wantTakeaway}, got.Takeaways)
			assert.Equal(t, tt.wantLevel, got.LevelNote)
			assert.Equal(t, tt.wantObjs, got.Objectives)
			assert.Equal(t, tt.wantLanguage, got.Language)
			assert.Equal(t, prompts.SessionSummaryPromptVersion, got.PromptVersion)
			llm.AssertNotCalled(t, "CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			require.NotNil(t, saved)
			var stored models.ConversationSummary
			require.NoError(t, json.Unmarshal(saved.Summary, &stored))
			assert.Equal(t, *got, stored)
		})
	}
}
