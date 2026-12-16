package tests

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"engflex-api/internal/utils"
)

// TestBaseFormCandidates pins the lookup-fallback contract: candidates are
// guesses, tried in order by Lookup, so suffix rules may emit extra forms (the
// database filters them). Irregulars are exact; suffix cases assert the
// expected base form is present and the surface form itself never is.
func TestBaseFormCandidates(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		want  []string
		exact bool
	}{
		// suffix rules
		{name: "ing undoubles", in: "running", want: []string{"run"}},
		{name: "ing drops e", in: "making", want: []string{"make"}},
		{name: "ing keeps plain stem too", in: "walking", want: []string{"walk"}},
		{name: "ying restores ie", in: "lying", want: []string{"lie"}},
		{name: "ed undoubles", in: "stopped", want: []string{"stop"}},
		{name: "ed drops e", in: "hoped", want: []string{"hope"}},
		{name: "ies restores y", in: "studies", want: []string{"study"}},
		{name: "ied restores y", in: "studied", want: []string{"study"}},
		{name: "es bare", in: "boxes", want: []string{"box"}},
		{name: "plain s", in: "cats", want: []string{"cat"}},
		{name: "ves restores fe", in: "knives", want: []string{"knife"}},
		{name: "possessive", in: "cat's", want: []string{"cat"}},
		{name: "comparative undoubles", in: "bigger", want: []string{"big"}},
		{name: "comparative restores y", in: "happier", want: []string{"happy"}},
		{name: "superlative", in: "happiest", want: []string{"happy"}},
		// irregulars (suppletive verbs, plurals, comparatives)
		{name: "irregular past", in: "went", want: []string{"go"}, exact: true},
		{name: "irregular plural", in: "children", want: []string{"child"}, exact: true},
		{name: "multi-base comparative", in: "better", want: []string{"good", "well"}, exact: true},
		{name: "suppletive be", in: "was", want: []string{"be"}, exact: true},
		{name: "ambiguous form keeps candidates", in: "left", want: []string{"leave"}, exact: true},
		{name: "ambiguous found offers find", in: "found", want: []string{"find"}, exact: true},
		// non-inflectable / degenerate input
		{name: "already bare", in: "run", want: []string{}, exact: true},
		{name: "empty", in: "", want: []string{}, exact: true},
		{name: "short stem never emitted", in: "is", want: []string{"be"}, exact: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := utils.BaseFormCandidates(tt.in)
			surface := strings.ToLower(strings.TrimSpace(tt.in))
			if tt.exact {
				if len(tt.want) == 0 {
					require.Empty(t, got)
					return
				}
				require.Equal(t, tt.want, got)
				return
			}
			for _, want := range tt.want {
				require.Contains(t, got, want)
			}
			require.NotContains(t, got, surface)
			// Never emit duplicates: Lookup probes each candidate.
			seen := make(map[string]bool, len(got))
			for _, c := range got {
				require.False(t, seen[c], "duplicate candidate %q in %v", c, got)
				seen[c] = true
			}
		})
	}
}

func TestBaseFormCandidatesOrder(t *testing.T) {
	// The first candidate must be the likely base even when the e-less stem is
	// itself a headword (notes → note, not "not").
	tests := map[string]string{
		"notes": "note", "sites": "site", "cares": "care",
		"using": "use", "hoping": "hope", "riding": "ride", "cutest": "cute",
	}
	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			got := utils.BaseFormCandidates(in)
			require.NotEmpty(t, got)
			require.Equal(t, want, got[0])
		})
	}
}
