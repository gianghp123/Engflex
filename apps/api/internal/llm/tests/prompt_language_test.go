package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"engflex-api/internal/llm"
)

func TestLanguageReminder(t *testing.T) {
	tests := []struct {
		name     string
		language string
		fields   []string
		keep     []string
		want     string
	}{
		{
			name: "empty language is a no-op", language: "",
			fields: []string{"tip"}, keep: []string{"text"}, want: "",
		},
		{
			name: "English is a no-op", language: "English",
			fields: []string{"tip"}, keep: []string{"text"}, want: "",
		},
		{
			name: "empty field list is a no-op", language: "Vietnamese",
			fields: nil, keep: []string{"text"}, want: "",
		},
		{
			name: "Vietnamese names the prose and keep-English lists", language: "Vietnamese",
			fields: []string{"task.answersNote", "every grammar[].reason", "tip"},
			keep:   []string{"suggested", "expressions"},
			want: "\n\nLanguage reminder: the English text above is not the explanation. " +
				"Write task.answersNote, every grammar[].reason and tip in Vietnamese only. " +
				"Do not write those fields in English. " +
				"Keep suggested and expressions in English — they are the learner's target-language content, not explanations.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, llm.LanguageReminder(tt.language, tt.fields, tt.keep))
		})
	}
}
