package tests

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/modules/lessons/activityconfig"
	"engflex-api/internal/modules/lessons/prompts"
	lessonschemas "engflex-api/internal/modules/lessons/schemas"
)

func seededWritingConfig() activityconfig.WritingConfig {
	return activityconfig.WritingConfig{
		Task:         "email",
		Instructions: "Write a short self-introduction email to your new team.",
		Stimulus:     "You joined the Osaka office this month.",
		MinWords:     40,
		MaxWords:     60,
		ModelAnswer:  "Hello everyone, my name is Kenji Sato and I am a sales assistant in the Osaka office.",
		Checklist:    []string{"You greeted the team", "You gave your name and role"},
	}
}

func TestBuildWritingScorePrompt(t *testing.T) {
	cfg := seededWritingConfig()
	text := "Hello everyone, my name is Kenji Sato and I is a sales assistant."
	got := prompts.BuildWritingScorePrompt(cfg, text, 55, "")

	tests := []struct {
		name   string
		substr string
	}{
		// Dynamic brief fields.
		{name: "contains task", substr: "email"},
		{name: "contains instructions", substr: "Write a short self-introduction email to your new team."},
		{name: "contains stimulus", substr: "You joined the Osaka office this month."},
		{name: "contains word range", substr: "40-60"},
		{name: "contains word count", substr: "55 words"},
		{name: "contains checklist item 1", substr: "You greeted the team"},
		{name: "contains checklist item 2", substr: "You gave your name and role"},
		{name: "labels the reference", substr: "Reference answer"},
		{name: "contains model answer", substr: "Hello everyone, my name is Kenji Sato and I am a sales assistant in the Osaka office."},
		{name: "contains learner text", substr: "Hello everyone, my name is Kenji Sato and I is a sales assistant."},
		// Six rule markers, one per section.
		{name: "rule task verdicts", substr: "task.verdicts"},
		{name: "rule verdict status enum", substr: "status is covered, partial, or missing"},
		{name: "rule grammar no invention", substr: "never invent errors"},
		{name: "rule phrasing preference", substr: "Never label a stylistic preference"},
		{name: "rule expression slots", substr: "... slots"},
		{name: "rule suggested not a copy", substr: "never a copy of the reference answer"},
		{name: "rule tip no repeat", substr: "do not repeat a span reason"},
		// Exact six-section key list.
		{name: "exact key list", substr: "task, grammar, phrasing, expressions, suggested, tip"},
		// Example markers: trio present, perfect case empty, anti-example.
		{name: "examples marker", substr: "Examples:"},
		{name: "scored example span", substr: `"occurrence": 1`},
		{name: "scored example answers prompt", substr: `"answersPrompt"`},
		{name: "perfect example empty grammar", substr: `"grammar": []`},
		{name: "perfect example empty phrasing", substr: `"phrasing": []`},
		{name: "perfect example tip", substr: "Clean email covering every point."},
		{name: "anti-example marker", substr: "NOT ("},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Contains(t, got, tt.substr)
		})
	}
	require.Contains(t, got, text)
	assert.NotContains(t, got, `"corrected"`)
}

// TestWritingScoreExamplesMatchSchema pins the few-shot outputs to the strict
// json_schema the model is graded against: a required span field missing from
// the examples teaches the model to omit it, and Groq rejects the whole reply
// with json_validate_failed before this package can normalize it.
func TestWritingScoreExamplesMatchSchema(t *testing.T) {
	cfg := seededWritingConfig()
	got := prompts.BuildWritingScorePrompt(cfg, "Hello everyone, my name is Kenji Sato and I is a sales assistant.", 55, "")

	var examples []lessonschemas.WritingFeedback
	for _, line := range strings.Split(got, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, `{"task":`) {
			continue
		}
		var out lessonschemas.WritingFeedback
		require.NoError(t, json.Unmarshal([]byte(line), &out))
		examples = append(examples, out)
	}
	require.Len(t, examples, 2, "expected scored + perfect few-shot examples")

	spans := 0
	for _, out := range examples {
		all := append(append([]lessonschemas.Span{}, out.Grammar...), out.Phrasing...)
		for _, sp := range all {
			spans++
			require.NotEmpty(t, sp.ErrorType, "example span %q has no errorType", sp.Text)
			assert.True(t, sp.ErrorType.Valid(), "example span %q has invalid errorType %q", sp.Text, sp.ErrorType)
		}
	}
	assert.GreaterOrEqual(t, spans, 2, "expected grammar and phrasing example spans")
}

func TestBuildWritingScorePromptLanguage(t *testing.T) {
	cfg := seededWritingConfig()
	text := "Hello everyone, my name is Kenji Sato and I is a sales assistant."

	tests := []struct {
		name      string
		language  string
		wantBrief bool
	}{
		{name: "empty selects the default brief", language: "", wantBrief: false},
		{name: "english selects the default brief", language: "English", wantBrief: false},
		{name: "vietnamese localizes the commentary", language: "Vietnamese", wantBrief: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := prompts.BuildWritingScorePrompt(cfg, text, 55, tt.language)

			if tt.wantBrief {
				assert.Contains(t, got, "in Vietnamese only")
				assert.Contains(t, got, "task.answersNote")
				assert.Contains(t, got, "Keep suggested, expressions")
				// The English few-shot examples must not be the last word:
				// the model mirrors their English `reason` strings unless the
				// rule is repeated after them.
				assert.Contains(t, got, "Language reminder:")
				assert.Contains(t, got, "every grammar[].reason")
				assert.Contains(t, got, "every phrasing[].reason")
				assert.Contains(t, got, "the English text above is not the explanation")
				assert.Greater(t,
					strings.LastIndex(got, "Language reminder:"),
					strings.LastIndex(got, "Examples:"),
					"the language reminder must come after the English examples",
				)
			} else {
				assert.NotContains(t, got, "in Vietnamese only")
				assert.NotContains(t, got, "Language reminder:")
			}
		})
	}
}
