package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"engflex-api/internal/utils"
)

// TestTidyTermAndTermKey pins the identity rules on the Go side. The same table
// is asserted against the database's generated term_key in Task 1 Step 9, so the
// two derivations cannot drift apart.
func TestTidyTermAndTermKey(t *testing.T) {
	tests := []struct {
		name string
		in   string
		tidy string
		key  string
	}{
		{"trims", "  bank  ", "bank", "bank"},
		{"preserves display case, folds the key", "Bank", "Bank", "bank"},
		{"collapses inner whitespace", "give   up", "give up", "give up"},
		{"collapses tabs and newlines", "give\t\nup", "give up", "give up"},
		{"camel case term", "iPhone", "iPhone", "iphone"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.tidy, utils.TidyTerm(tt.in))
			assert.Equal(t, tt.key, utils.TermKey(tt.in))
		})
	}
}

func TestQuoteInText(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		quote string
		want  bool
	}{
		{"exact substring", "I would like coffee", "like coffee", true},
		{"case and punctuation drift", "hello i'm lan", "Hello, I’m Lan.", true},
		{"whitespace drift", "i  would like\ncoffee", "I would like coffee", true},
		{"apostrophe dropped", "dont worry", "don't worry", true},
		{"paraphrase rejected", "hello i'm lan", "my name is lan", false},
		{"empty quote rejected", "anything", "", false},
		{"punctuation-only quote rejected", "anything", "...", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, utils.QuoteInText(tt.text, tt.quote))
		})
	}
}
