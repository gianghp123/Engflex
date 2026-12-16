package tests

import (
	"testing"

	"github.com/stretchr/testify/require"

	"engflex-api/internal/utils"
)

func TestWordFormGroups(t *testing.T) {
	tests := []struct {
		name string
		term string
		pos  string
		want []utils.WordFormGroup
	}{
		{
			name: "irregular verb keeps labelled past and participle",
			term: "run", pos: "verb",
			want: []utils.WordFormGroup{
				{FormType: "third-person singular", Forms: []string{"runs"}},
				{FormType: "present participle", Forms: []string{"running"}},
				{FormType: "past tense", Forms: []string{"ran"}},
				{FormType: "past participle", Forms: []string{"run"}},
			},
		},
		{
			name: "regular verb",
			term: "walk", pos: "verb",
			want: []utils.WordFormGroup{
				{FormType: "third-person singular", Forms: []string{"walks"}},
				{FormType: "present participle", Forms: []string{"walking"}},
				{FormType: "past / past participle", Forms: []string{"walked"}},
			},
		},
		{
			name: "verb spelling rules",
			term: "study", pos: "verb",
			want: []utils.WordFormGroup{
				{FormType: "third-person singular", Forms: []string{"studies"}},
				{FormType: "present participle", Forms: []string{"studying"}},
				{FormType: "past / past participle", Forms: []string{"studied"}},
			},
		},
		{
			name: "doubled consonant verb",
			term: "stop", pos: "verb",
			want: []utils.WordFormGroup{
				{FormType: "third-person singular", Forms: []string{"stops"}},
				{FormType: "present participle", Forms: []string{"stopping"}},
				{FormType: "past / past participle", Forms: []string{"stopped"}},
			},
		},
		{
			name: "irregular verb with distinct participle",
			term: "write", pos: "verb",
			want: []utils.WordFormGroup{
				{FormType: "third-person singular", Forms: []string{"writes"}},
				{FormType: "present participle", Forms: []string{"writing"}},
				{FormType: "past tense", Forms: []string{"wrote"}},
				{FormType: "past participle", Forms: []string{"written"}},
			},
		},
		{
			name: "be gets its full present set",
			term: "be", pos: "verb",
			want: []utils.WordFormGroup{
				{FormType: "present", Forms: []string{"am", "is", "are"}},
				{FormType: "present participle", Forms: []string{"being"}},
				{FormType: "past tense", Forms: []string{"was", "were"}},
				{FormType: "past participle", Forms: []string{"been"}},
			},
		},
		{
			name: "irregular plural",
			term: "child", pos: "noun",
			want: []utils.WordFormGroup{{FormType: "plural", Forms: []string{"children"}}},
		},
		{
			name: "noun spelling rules",
			term: "city", pos: "noun",
			want: []utils.WordFormGroup{{FormType: "plural", Forms: []string{"cities"}}},
		},
		{
			name: "noun sibilant plural",
			term: "box", pos: "noun",
			want: []utils.WordFormGroup{{FormType: "plural", Forms: []string{"boxes"}}},
		},
		{
			name: "noun f to ves exception",
			term: "leaf", pos: "noun",
			want: []utils.WordFormGroup{{FormType: "plural", Forms: []string{"leaves"}}},
		},
		{
			name: "irregular comparison",
			term: "good", pos: "adjective",
			want: []utils.WordFormGroup{
				{FormType: "comparative", Forms: []string{"better"}},
				{FormType: "superlative", Forms: []string{"best"}},
			},
		},
		{
			name: "one syllable comparison",
			term: "big", pos: "adjective",
			want: []utils.WordFormGroup{
				{FormType: "comparative", Forms: []string{"bigger"}},
				{FormType: "superlative", Forms: []string{"biggest"}},
			},
		},
		{
			name: "two syllable y comparison",
			term: "happy", pos: "adjective",
			want: []utils.WordFormGroup{
				{FormType: "comparative", Forms: []string{"happier"}},
				{FormType: "superlative", Forms: []string{"happiest"}},
			},
		},
		{
			name: "long adjective is not guessed",
			term: "beautiful", pos: "adjective",
			want: nil,
		},
		{
			name: "phrase is skipped",
			term: "take off", pos: "verb",
			want: nil,
		},
		{
			name: "other part of speech is skipped",
			term: "run", pos: "pronoun",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, utils.WordFormGroups(tt.term, tt.pos))
		})
	}
}

func TestFormTypeFor(t *testing.T) {
	tests := []struct {
		name    string
		term    string
		pos     string
		surface string
		want    string
	}{
		{name: "past", term: "run", pos: "verb", surface: "ran", want: "past tense"},
		{name: "third person", term: "run", pos: "verb", surface: "runs", want: "third-person singular"},
		{name: "participle", term: "run", pos: "verb", surface: "running", want: "present participle"},
		{name: "plural", term: "child", pos: "noun", surface: "children", want: "plural"},
		{name: "comparative", term: "good", pos: "adjective", surface: "better", want: "comparative"},
		{name: "unknown surface", term: "run", pos: "verb", surface: "banana", want: ""},
		{name: "nil pos", term: "run", pos: "", surface: "ran", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, utils.FormTypeFor(tt.term, tt.pos, tt.surface))
		})
	}
}
