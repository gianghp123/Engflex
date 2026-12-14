package utils

import "strings"

// irregular maps a surface form to its base-form candidates. Only forms the
// suffix rules cannot derive (suppletive verbs, irregular plurals, irregular
// comparatives). Ambiguous forms keep multiple bases; the lookup's
// exact-key-first order is what resolves them safely.
var irregular = map[string][]string{
	"am": {"be"}, "is": {"be"}, "are": {"be"}, "was": {"be"}, "were": {"be"}, "been": {"be"},
	"has": {"have"}, "had": {"have"},
	"does": {"do"}, "did": {"do"}, "done": {"do"},
	"went": {"go"}, "gone": {"go"},
	"made": {"make"}, "said": {"say"}, "saw": {"see"}, "seen": {"see"},
	"took": {"take"}, "taken": {"take"}, "came": {"come"}, "got": {"get"},
	"gave": {"give"}, "given": {"give"}, "knew": {"know"}, "known": {"know"},
	"thought": {"think"}, "found": {"find"}, "told": {"tell"}, "felt": {"feel"},
	"left": {"leave"}, "kept": {"keep"}, "held": {"hold"}, "brought": {"bring"},
	"bought": {"buy"}, "wrote": {"write"}, "written": {"write"}, "ran": {"run"},
	"sat": {"sit"}, "stood": {"stand"}, "spoke": {"speak"}, "spoken": {"speak"},
	"ate": {"eat"}, "eaten": {"eat"},
	"children": {"child"}, "men": {"man"}, "women": {"woman"}, "people": {"person"},
	"feet": {"foot"}, "teeth": {"tooth"}, "mice": {"mouse"},
	"better": {"good", "well"}, "best": {"good", "well"},
	"worse": {"bad"}, "worst": {"bad"},
	// Additional high-frequency irregulars the suffix rules cannot derive.
	"spent": {"spend"}, "sent": {"send"}, "paid": {"pay"}, "met": {"meet"},
	"won": {"win"}, "sold": {"sell"}, "lost": {"lose"}, "built": {"build"},
	"caught": {"catch"}, "taught": {"teach"}, "fought": {"fight"},
	"drove": {"drive"}, "driven": {"drive"}, "broke": {"break"}, "broken": {"break"},
	"fell": {"fall"}, "fallen": {"fall"}, "grew": {"grow"}, "grown": {"grow"},
	"began": {"begin"}, "begun": {"begin"}, "drank": {"drink"}, "drunk": {"drink"},
	"sang": {"sing"}, "sung": {"sing"}, "rang": {"ring"}, "rung": {"ring"},
	"swam": {"swim"}, "swum": {"swim"}, "threw": {"throw"}, "thrown": {"throw"},
	"flew": {"fly"}, "flown": {"fly"}, "drew": {"draw"}, "drawn": {"draw"},
	"wore": {"wear"}, "worn": {"wear"}, "chose": {"choose"}, "chosen": {"choose"},
	"forgot": {"forget"}, "forgotten": {"forget"}, "hid": {"hide"}, "hidden": {"hide"},
	"rose": {"rise"}, "risen": {"rise"}, "shook": {"shake"}, "shaken": {"shake"},
	"bit": {"bite"}, "bitten": {"bite"}, "bled": {"bleed"}, "dealt": {"deal"},
	"dug": {"dig"}, "fed": {"feed"}, "hung": {"hang"}, "led": {"lead"},
	"rode": {"ride"}, "ridden": {"ride"}, "sought": {"seek"}, "shot": {"shoot"},
	"slept": {"sleep"}, "slid": {"slide"}, "stole": {"steal"}, "stolen": {"steal"},
	"stuck": {"stick"}, "struck": {"strike"}, "swept": {"sweep"},
	"swung": {"swing"}, "wept": {"weep"}, "woke": {"wake"}, "woken": {"wake"},
}

// endsDoubledConsonant reports whether s ends in the same consonant twice
// ("stop" + "ped" → "stopp"). Go's regexp has no backreferences, so this is a
// plain scan; the consonant set is engclaw's [b-df-hj-np-tv-z].
func endsDoubledConsonant(s string) bool {
	if len(s) < 2 {
		return false
	}
	last := s[len(s)-1]
	return last == s[len(s)-2] && strings.ContainsRune("bcdfghjklmnpqrstvwxyz", rune(last))
}

// BaseFormCandidates returns base-form candidates for an inflected English
// term, most likely first. It is a lookup aid only: the caller tries the exact
// term key first, so a surface form that is itself a headword ("found",
// "left") never resolves to a different entry.
func BaseFormCandidates(term string) []string {
	word := strings.ToLower(strings.TrimSpace(term))
	if word == "" {
		return nil
	}
	if bases, ok := irregular[word]; ok {
		return append([]string(nil), bases...)
	}
	var out []string
	strip := func(suffix string, endings ...string) {
		if !strings.HasSuffix(word, suffix) {
			return
		}
		stem := strings.TrimSuffix(word, suffix)
		if len(stem) < 2 {
			return
		}
		for _, e := range endings {
			out = append(out, stem+e)
		}
	}
	undouble := func(suffix string) {
		if !strings.HasSuffix(word, suffix) {
			return
		}
		stem := strings.TrimSuffix(word, suffix)
		if len(stem) > 2 && endsDoubledConsonant(stem) {
			out = append(out, stem[:len(stem)-1])
		}
	}
	// Order matters: most-likely derivations first.
	strip("'s", "")
	strip("ies", "y", "ie")
	strip("ves", "f", "fe")
	strip("es", "e", "")
	strip("s", "")
	strip("ied", "y")
	undouble("ed")
	strip("ed", "e", "")
	undouble("ing")
	// "lying"/"dying"/"tying" have a one-letter stem before "ying"; the
	// generic strip() drops it, so restore "-ie" explicitly.
	if strings.HasSuffix(word, "ying") {
		stem := strings.TrimSuffix(word, "ying")
		if len(stem) >= 1 {
			out = append(out, stem+"ie")
		}
	}
	strip("ing", "e", "")
	strip("ier", "y")
	strip("iest", "y")
	undouble("er")
	strip("er", "e", "")
	undouble("est")
	strip("est", "e", "")

	seen := make(map[string]bool)
	var dedup []string
	for _, c := range out {
		if c == word || seen[c] || len(c) < 2 {
			continue
		}
		seen[c] = true
		dedup = append(dedup, c)
	}
	return dedup
}
