package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"engflex-api/internal/common/enums"
)

func TestLevelCEFRMapping(t *testing.T) {
	tests := []struct {
		level enums.Level
		want  string
	}{
		{level: enums.LevelBeginner, want: "A2"},
		{level: enums.LevelIntermediate, want: "B1"},
		{level: enums.LevelAdvanced, want: "C1"},
		{level: enums.Level(""), want: ""},
		{level: enums.Level("unknown"), want: ""},
	}
	for _, tt := range tests {
		t.Run(string(tt.level), func(t *testing.T) {
			assert.Equal(t, tt.want, tt.level.CEFR())
		})
	}
}
