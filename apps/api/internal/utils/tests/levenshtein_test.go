package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"engflex-api/internal/utils"
)

func TestLevenshtein(t *testing.T) {
	tests := []struct {
		name string
		a    string
		b    string
		want int
	}{
		{name: "equal", a: "run", b: "run", want: 0},
		{name: "single substitution", a: "run", b: "ran", want: 1},
		{name: "transposition costs two (plain DP)", a: "vocabluary", b: "vocabulary", want: 2},
		{name: "kitten sitting", a: "kitten", b: "sitting", want: 3},
		{name: "empty to word", a: "", b: "abc", want: 3},
		{name: "unicode runes, not bytes", a: "café", b: "cafe", want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, utils.Levenshtein(tt.a, tt.b))
			assert.Equal(t, tt.want, utils.Levenshtein(tt.b, tt.a), "distance is symmetric")
		})
	}
}
