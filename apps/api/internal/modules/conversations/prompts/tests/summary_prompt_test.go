package tests

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/database/models"
	"engflex-api/internal/modules/conversations/prompts"
)

func TestBuildSessionSummaryPromptLanguage(t *testing.T) {
	objs := []models.ScenarioObjective{
		{ID: 1, Label: "Greet the barista", Hint: "Say hello"},
		{ID: 2, Label: "Order a drink", Hint: "Ask for a coffee"},
	}
	transcript := "hello i want to have coffee"

	tests := []struct {
		name       string
		objectives []models.ScenarioObjective
		language   string
		wantBrief  bool
	}{
		{
			name:      "free talk empty language keeps the default brief",
			language:  "",
			wantBrief: false,
		},
		{
			name:      "free talk english keeps the default brief",
			language:  "English",
			wantBrief: false,
		},
		{
			name:      "free talk vietnamese localizes the prose only",
			language:  "Vietnamese",
			wantBrief: true,
		},
		{
			name:       "roleplay empty language keeps the default brief",
			objectives: objs,
			language:   "",
			wantBrief:  false,
		},
		{
			name:       "roleplay english keeps the default brief",
			objectives: objs,
			language:   "English",
			wantBrief:  false,
		},
		{
			name:       "roleplay vietnamese localizes the prose only",
			objectives: objs,
			language:   "Vietnamese",
			wantBrief:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := prompts.BuildSessionSummaryPrompt(tt.objectives, transcript, tt.language)

			require.Contains(t, got, transcript)
			require.Contains(t, got, "levelNote")
			if tt.wantBrief {
				assert.Contains(t, got, "in Vietnamese only")
				assert.Contains(t, got, "takeaways")
				assert.Contains(t, got, "Language reminder:")
				assert.Contains(t, got, "takeaways and levelNote")
				if len(tt.objectives) > 0 {
					assert.Contains(t, got, "evidence")
				}
				assert.Greater(t,
					strings.LastIndex(got, "Language reminder:"),
					strings.LastIndex(got, "Transcript:"),
					"the final reminder must follow the transcript",
				)
			} else {
				assert.NotContains(t, got, "in Vietnamese only")
				assert.NotContains(t, got, "Language reminder:")
			}
		})
	}
}
