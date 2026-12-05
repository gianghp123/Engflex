package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"engflex-api/internal/database/models"
)

func TestFeedbackDisplayLanguage(t *testing.T) {
	tests := []struct {
		name     string
		stored   string
		expected string
	}{
		{name: "empty defaults to English", stored: "", expected: "English"},
		{name: "plain language stays", stored: "Vietnamese", expected: "Vietnamese"},
		{name: "versioned language strips its suffix", stored: "Vietnamese:v3", expected: "Vietnamese"},
		{name: "multi-digit version strips", stored: "Japanese:v10", expected: "Japanese"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, models.Feedback{Language: tt.stored}.DisplayLanguage())
		})
	}
}
