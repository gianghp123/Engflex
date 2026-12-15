package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/voice/pronunciation"
)

func TestGateErrors(t *testing.T) {
	word := func(name string, confidence float64, phones ...pronunciation.PhoneDetail) pronunciation.MispronouncedWord {
		return pronunciation.MispronouncedWord{Word: name, Confidence: confidence, Phones: phones}
	}
	phone := func(expected, heard string, confidence float64) pronunciation.PhoneDetail {
		return pronunciation.PhoneDetail{Expected: expected, Heard: heard, Confidence: confidence}
	}

	tests := []struct {
		name  string
		input []pronunciation.MispronouncedWord
		want  []string
	}{
		{
			name:  "empty stays empty",
			input: nil,
			want:  []string{},
		},
		{
			name: "drops words below the word floor",
			input: []pronunciation.MispronouncedWord{
				word("think", pronunciation.MinWordConfidence-0.01),
				word("ship", pronunciation.MinWordConfidence),
			},
			want: []string{"ship"},
		},
		{
			name: "prunes phones below the phone floor",
			input: []pronunciation.MispronouncedWord{
				word("think", 0.9,
					phone("θ", "t", pronunciation.MinPhoneConfidence-0.01),
					phone("ɪ", "i", pronunciation.MinPhoneConfidence),
				),
			},
			want: []string{"think"},
		},
		{
			name: "orders by confidence descending and truncates",
			input: []pronunciation.MispronouncedWord{
				word("a", 0.70),
				word("b", 0.95),
				word("c", 0.80),
				word("d", 0.90),
			},
			want: []string{"b", "d", "c"},
		},
		{
			name: "stable order for equal confidence",
			input: []pronunciation.MispronouncedWord{
				word("first", 0.9),
				word("second", 0.9),
				word("third", 0.9),
				word("fourth", 0.9),
			},
			want: []string{"first", "second", "third"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pronunciation.GateErrors(tt.input)
			require.NotNil(t, got)
			names := make([]string, 0, len(got))
			for _, e := range got {
				names = append(names, e.Word)
			}
			assert.Equal(t, tt.want, names)
			if tt.name == "prunes phones below the phone floor" {
				require.Len(t, got[0].Phones, 1)
				assert.Equal(t, "ɪ", got[0].Phones[0].Expected)
			}
		})
	}
}

func TestGateErrorsExclusions(t *testing.T) {
	phone := func(expected, heard string, confidence float64) pronunciation.PhoneDetail {
		return pronunciation.PhoneDetail{Expected: expected, Heard: heard, Confidence: confidence}
	}
	word := func(name string, confidence float64, phones ...pronunciation.PhoneDetail) pronunciation.MispronouncedWord {
		return pronunciation.MispronouncedWord{Word: name, Confidence: confidence, Phones: phones}
	}
	tests := []struct {
		name       string
		input      []pronunciation.MispronouncedWord
		wantErrors int
		wantPhones int
	}{
		{
			name: "reduced vowel phone pruned, other evidence survives",
			input: []pronunciation.MispronouncedWord{word("good", 0.99,
				phone("ʊ", "ə", 0.95), phone("d", "w", 1.0))},
			wantErrors: 1, wantPhones: 1,
		},
		{
			name: "schwa expected is never a finding",
			input: []pronunciation.MispronouncedWord{word("about", 0.99,
				phone("ə", "ʌ", 0.99))},
			wantErrors: 0,
		},
		{
			name: "i to eɪ confusion pruned",
			input: []pronunciation.MispronouncedWord{word("sheep", 0.99,
				phone("i", "eɪ", 0.9))},
			wantErrors: 0,
		},
		{
			name: "function word never consumes a slot",
			input: []pronunciation.MispronouncedWord{word("the", 1.0,
				phone("ð", "z", 1.0))},
			wantErrors: 0,
		},
		{
			name: "content word with the same phone is kept",
			input: []pronunciation.MispronouncedWord{word("brother", 1.0,
				phone("ð", "z", 1.0))},
			wantErrors: 1, wantPhones: 1,
		},
		{
			name:       "an error with no phone details is not dropped",
			input:      []pronunciation.MispronouncedWord{word("suddenly", 0.9)},
			wantErrors: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pronunciation.GateErrors(tt.input)
			assert.Len(t, got, tt.wantErrors)
			if tt.wantErrors > 0 && tt.wantPhones > 0 {
				assert.Len(t, got[0].Phones, tt.wantPhones)
			}
		})
	}
}

func TestGateErrorsForTarget(t *testing.T) {
	phone := func(expected, heard string, confidence float64) pronunciation.PhoneDetail {
		return pronunciation.PhoneDetail{Expected: expected, Heard: heard, Confidence: confidence}
	}
	word := func(name string, confidence float64, phones ...pronunciation.PhoneDetail) pronunciation.MispronouncedWord {
		return pronunciation.MispronouncedWord{Word: name, Confidence: confidence, Phones: phones}
	}
	tests := []struct {
		name      string
		input     []pronunciation.MispronouncedWord
		wantWords []string
	}{
		{
			name: "keeps the function-word target the sentence gate drops",
			input: []pronunciation.MispronouncedWord{
				word("the", 1.0, phone("ð", "d", 1.0)),
			},
			wantWords: []string{"the"},
		},
		{
			name: "still drops words below the word floor",
			input: []pronunciation.MispronouncedWord{
				word("the", pronunciation.MinWordConfidence-0.01, phone("ð", "d", 1.0)),
			},
			wantWords: []string{},
		},
		{
			name: "still prunes reduced-vowel and low-confidence phones",
			input: []pronunciation.MispronouncedWord{
				word("the", 0.95,
					phone("ə", "ʌ", 0.99),
					phone("ð", "d", pronunciation.MinPhoneConfidence-0.01),
					phone("ð", "z", 0.9),
				),
			},
			wantWords: []string{"the"},
		},
		{
			name: "orders by confidence descending and truncates to three",
			input: []pronunciation.MispronouncedWord{
				word("the", 0.70), word("in", 0.95), word("to", 0.80), word("of", 0.90),
			},
			wantWords: []string{"in", "of", "to"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pronunciation.GateErrorsForTarget(tt.input)
			names := make([]string, 0, len(got))
			for _, e := range got {
				names = append(names, e.Word)
			}
			assert.Equal(t, tt.wantWords, names)
			if tt.name == "still prunes reduced-vowel and low-confidence phones" {
				require.Len(t, got, 1)
				require.Len(t, got[0].Phones, 1)
				assert.Equal(t, "ð", got[0].Phones[0].Expected)
				assert.Equal(t, "z", got[0].Phones[0].Heard)
			}
		})
	}
}
