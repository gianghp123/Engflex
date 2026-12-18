package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"engflex-api/internal/voice/pronunciation"
)

func TestCoachingTip(t *testing.T) {
	tests := []struct {
		name     string
		expected string
		heard    string
		want     string
	}{
		{name: "theta becomes t", expected: "θɪŋk", heard: "tɪŋk", want: "theta_to_t"},
		{name: "eth becomes d", expected: "ðeɪ", heard: "deɪ", want: "eth_to_d"},
		{name: "esh becomes s", expected: "ʃiː", heard: "siː", want: "esh_to_s"},
		{name: "affricate becomes tr", expected: "tʃuː", heard: "truː", want: "ch_to_tr"},
		{name: "l becomes n", expected: "laɪt", heard: "naɪt", want: "l_to_n"},
		{name: "final consonant dropped", expected: "kæt", heard: "kæ", want: "final_consonant"},
		{name: "final IPA consonant dropped", expected: "briːð", heard: "briː", want: "final_consonant"},
		{name: "clean pair has no tip", expected: "kæt", heard: "kæt", want: ""},
		{name: "unknown substitution has no tip", expected: "kɔːl", heard: "kɑːl", want: ""},
		{name: "empty input has no tip", expected: "", heard: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pronunciation.CoachingTip(tt.expected, tt.heard)
			assert.Equal(t, tt.want, string(got))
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
		{name: "vest v heard w", expected: "v", heard: "w", want: "v_to_w"},
		{name: "zip z heard s", expected: "z", heard: "s", want: "z_to_s"},
		{name: "big b heard p", expected: "b", heard: "p", want: "b_to_p"},
		{name: "fan f heard p", expected: "f", heard: "p", want: "f_to_p"},
		{name: "bat t heard k", expected: "t", heard: "k", want: "t_to_k"},
		{name: "cat t heard p", expected: "t", heard: "p", want: "t_to_p"},
		{name: "good d heard w", expected: "d", heard: "w", want: "d_to_w"},
		{name: "sing ng heard l", expected: "ŋ", heard: "l", want: "ng_to_l"},
		{name: "sheep length", expected: "iː", heard: "ɪ", want: "long_i_to_short_i"},
		{name: "cat ae heard e", expected: "æ", heard: "e", want: "ae_to_e"},
		{name: "theta understood", expected: "θ", heard: "t", want: "theta_to_t"},
		{name: "eth understood", expected: "ð", heard: "d", want: "eth_to_d"},
		{name: "esh understood", expected: "ʃ", heard: "s", want: "esh_to_s"},
		{name: "affricate understood", expected: "tʃ", heard: "tr", want: "ch_to_tr"},
		{name: "l understood", expected: "l", heard: "n", want: "l_to_n"},
		{name: "eng understood", expected: "ŋ", heard: "n", want: "ng_to_n"},
		{name: "clean phone has no tip", expected: "v", heard: "v", want: ""},
		{name: "unknown contrast has no tip", expected: "ɡ", heard: "k", want: ""},
		{name: "empty heard has no tip", expected: "v", heard: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pronunciation.CoachingTipForPhone(tt.expected, tt.heard)
			assert.Equal(t, tt.want, string(got))
		})
	}
}
