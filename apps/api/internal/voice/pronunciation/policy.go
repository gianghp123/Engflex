package pronunciation

import (
	"sort"
	"strings"
)

// Confidence policy: the engine's per-word precision is low enough that
// showing every flag teaches the learner to distrust the panel. These are
// starting values, not validated policy. Calibration against the recorded
// fixtures (voice/tests/testdata, pinned by TestGatingRecordedFixtures): the
// fully-wrong attempt's word confidences are 0.749–1.0, so the word floor keeps
// all 7 and truncation shows 3; the phone floor drops 2 of 24 phone claims
// (0.314, 0.498). The clean attempt has no errors. Replace these only with a
// larger labelled set — the fixtures cannot measure false positives on their
// own.
const (
	MinWordConfidence  = 0.65
	MinPhoneConfidence = 0.70
	MaxShownErrors     = 3
)

// reducedPhones are never coaching findings: reduced vowels surface
// differently across legitimate pronunciations.
var reducedPhones = map[string]bool{"ə": true, "ɚ": true, "ɝ": true, "ʌ": true}

// functionWords never consume a findings slot; the list is function words a
// learner already controls.
var functionWords = map[string]bool{
	"a": true, "an": true, "the": true, "this": true, "that": true, "these": true, "those": true,
	"i": true, "you": true, "he": true, "she": true, "it": true, "we": true, "they": true,
	"me": true, "him": true, "her": true, "us": true, "them": true,
	"my": true, "your": true, "his": true, "its": true, "our": true, "their": true,
	"am": true, "is": true, "are": true, "was": true, "were": true, "be": true, "been": true, "being": true,
	"do": true, "does": true, "did": true, "doing": true, "have": true, "has": true, "had": true, "having": true,
	"will": true, "would": true, "shall": true, "should": true, "can": true, "could": true,
	"may": true, "might": true, "must": true,
	"to": true, "of": true, "in": true, "on": true, "at": true, "for": true, "with": true,
	"from": true, "by": true, "about": true, "as": true, "into": true,
	"and": true, "or": true, "but": true, "so": true, "if": true, "than": true, "because": true,
	"not": true, "no": true,
}

func excludedPhone(p PhoneDetail) bool {
	// Either side being a reduced vowel makes the claim unreliable: schwa is
	// the canonical "heard" for an unstressed vowel the engine mis-segments.
	if reducedPhones[p.Expected] || reducedPhones[p.Heard] {
		return true
	}
	return (p.Expected == "ɪ" || p.Expected == "i") && p.Heard == "eɪ"
}

// GateErrors drops low-confidence words, prunes low-confidence/reduced phones
// from the words that survive, skips function words, then keeps the
// highest-confidence MaxShownErrors. The caller keeps the pre-gate length
// separately so the UI can say "showing 3 of 7" honestly.
func GateErrors(errors []MispronouncedWord) []MispronouncedWord {
	return gateErrors(errors, true)
}

// GateErrorsForTarget applies the same confidence floors, exclusions, tip
// re-selection, ordering and truncation as GateErrors but keeps function
// words, because the word game's single target can itself be the function
// word ("the", "to", ...). Still coaching-only: never used as a pass gate.
func GateErrorsForTarget(errors []MispronouncedWord) []MispronouncedWord {
	return gateErrors(errors, false)
}

func gateErrors(errors []MispronouncedWord, excludeFunctionWords bool) []MispronouncedWord {
	kept := make([]MispronouncedWord, 0, len(errors))
	for _, e := range errors {
		if e.Confidence < MinWordConfidence {
			continue
		}
		hadPhones := len(e.Phones) > 0
		phones := make([]PhoneDetail, 0, len(e.Phones))
		for _, p := range e.Phones {
			if p.Confidence >= MinPhoneConfidence && !excludedPhone(p) {
				phones = append(phones, p)
			}
		}
		if hadPhones && len(phones) == 0 {
			continue
		}
		if excludeFunctionWords && functionWords[strings.ToLower(strings.TrimSpace(e.Word))] {
			continue
		}
		e.Phones = phones
		// Re-select after pruning so a tip can never cite a phone this gate
		// removed (Plan 2 sets tips before gating).
		e.Tip = worstPhoneTip(e)
		kept = append(kept, e)
	}
	sort.SliceStable(kept, func(i, j int) bool {
		return kept[i].Confidence > kept[j].Confidence
	})
	if len(kept) > MaxShownErrors {
		kept = kept[:MaxShownErrors]
	}
	return kept
}
