package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/voice/pronunciation"
)

func TestCoachingTip(t *testing.T) {
	tests := []struct {
		name     string
		expected string
		heard    string
		wantWord string
		want     bool
	}{
		{name: "theta becomes t", expected: "θɪŋk", heard: "tɪŋk", wantWord: "θ", want: true},
		{name: "eth becomes d", expected: "ðeɪ", heard: "deɪ", wantWord: "ð", want: true},
		{name: "esh becomes s", expected: "ʃiː", heard: "siː", wantWord: "ʃ", want: true},
		{name: "affricate becomes tr", expected: "tʃuː", heard: "truː", wantWord: "tʃ", want: true},
		{name: "l becomes n", expected: "laɪt", heard: "naɪt", wantWord: "/l/", want: true},
		{name: "final consonant dropped", expected: "kæt", heard: "kæ", wantWord: "final", want: true},
		{name: "final IPA consonant dropped", expected: "briːð", heard: "briː", wantWord: "final", want: true},
		{name: "clean pair has no tip", expected: "kæt", heard: "kæt", want: false},
		{name: "unknown substitution has no tip", expected: "kɔːl", heard: "kɑːl", want: false},
		{name: "empty input has no tip", expected: "", heard: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pronunciation.CoachingTip(tt.expected, tt.heard)
			if !tt.want {
				assert.Empty(t, got)
				return
			}
			require.NotEmpty(t, got)
			assert.Contains(t, got, tt.wantWord)
		})
	}
}

func TestCoachingTipForPhone(t *testing.T) {
	tests := []struct {
		name     string
		expected string
		heard    string
		want     string
	}{
		{name: "vest v heard w", expected: "v", heard: "w", want: "lower lip"},
		{name: "zip z heard s", expected: "z", heard: "s", want: "Buzz"},
		{name: "big b heard p", expected: "b", heard: "p", want: "humming"},
		{name: "fan f heard p", expected: "f", heard: "p", want: "teeth"},
		{name: "bat t heard k", expected: "t", heard: "k", want: "tongue-tip"},
		{name: "cat t heard p", expected: "t", heard: "p", want: "tongue-tip"},
		{name: "good d heard w", expected: "d", heard: "w", want: "ridge"},
		{name: "sing ng heard l", expected: "ŋ", heard: "l", want: "back of the mouth"},
		{name: "sheep length", expected: "iː", heard: "ɪ", want: "long"},
		{name: "cat ae heard e", expected: "æ", heard: "e", want: "jaw"},
		{name: "theta understood", expected: "θ", heard: "t", want: "between the teeth"},
		{name: "eth understood", expected: "ð", heard: "d", want: "teeth"},
		{name: "esh understood", expected: "ʃ", heard: "s", want: "Round"},
		{name: "affricate understood", expected: "tʃ", heard: "tr", want: "one sound"},
		{name: "l understood", expected: "l", heard: "n", want: "ridge"},
		{name: "eng understood", expected: "ŋ", heard: "n", want: "back of your mouth"},
		{name: "clean phone has no tip", expected: "v", heard: "v"},
		{name: "unknown contrast has no tip", expected: "ɡ", heard: "k"},
		{name: "empty heard has no tip", expected: "v", heard: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pronunciation.CoachingTipForPhone(tt.expected, tt.heard)
			if tt.want == "" {
				assert.Empty(t, got)
				return
			}
			require.NotEmpty(t, got)
			assert.Contains(t, got, tt.want)
		})
	}
}
