package pronunciation

import (
	"strings"
	"unicode/utf8"

	"engflex-api/internal/common/enums"
)

// CoachingTip maps one expected/heard IPA contrast to a closed coaching-tip
// code. The code crosses the wire and the web localizes it, so the prose
// follows the learner's current UI locale. Unknown contrasts return "" so the
// UI falls back to a generic prompt.
func CoachingTip(expected, heard string) enums.CoachingTip {
	e := strings.TrimSpace(expected)
	h := strings.TrimSpace(heard)
	if e == "" || h == "" || e == h {
		return ""
	}

	switch {
	case strings.Contains(e, "θ") && !strings.Contains(h, "θ") && strings.Contains(h, "t"):
		return enums.CoachingTipThetaToT
	case strings.Contains(e, "ð") && !strings.Contains(h, "ð") && strings.Contains(h, "d"):
		return enums.CoachingTipEthToD
	case strings.Contains(e, "tʃ") && !strings.Contains(h, "tʃ") && strings.Contains(h, "tr"):
		return enums.CoachingTipChToTr
	case strings.Contains(e, "ʃ") && !strings.Contains(h, "ʃ") && strings.Contains(h, "s"):
		return enums.CoachingTipEshToS
	case strings.Contains(e, "l") && !strings.Contains(h, "l") && strings.Contains(h, "n"):
		return enums.CoachingTipLToN
	case strings.Contains(e, "ŋ") && !strings.Contains(h, "ŋ") && strings.Contains(h, "n"):
		return enums.CoachingTipNgToN
	}

	if dropsFinalConsonant(e, h) {
		return enums.CoachingTipFinalConsonant
	}
	return ""
}

// dropsFinalConsonant is the vowel-agnostic fallback: the reference ends in a
// consonant the learner's decode does not. It catches final -t/-k/-p and the
// -ed endings the minimal-pair list targets.
func dropsFinalConsonant(expected, heard string) bool {
	const consonants = "ptkbdgmnszlfrvθðʃʒŋ"
	last, _ := utf8.DecodeLastRuneInString(expected)
	if !strings.ContainsRune(consonants, last) {
		return false
	}
	return !strings.HasSuffix(heard, string(last))
}

// phoneTipRule covers one expected→heard phone substitution. heard == "" means
// any substitution of expected. Anchors mirror the minimal-pair list.
type phoneTipRule struct {
	expected string
	heard    string
	tip      enums.CoachingTip
}

var phoneTipRules = []phoneTipRule{
	{"v", "w", enums.CoachingTipVToW},
	{"z", "s", enums.CoachingTipZToS},
	{"b", "p", enums.CoachingTipBToP},
	{"f", "p", enums.CoachingTipFToP},
	{"θ", "t", enums.CoachingTipThetaToT},
	{"ð", "d", enums.CoachingTipEthToD},
	{"ʃ", "s", enums.CoachingTipEshToS},
	{"tʃ", "tr", enums.CoachingTipChToTr},
	{"l", "n", enums.CoachingTipLToN},
	{"ŋ", "n", enums.CoachingTipNgToN},
	{"iː", "ɪ", enums.CoachingTipLongIToShortI},
	{"æ", "e", enums.CoachingTipAeToE},
	{"t", "k", enums.CoachingTipTToK},
	{"t", "p", enums.CoachingTipTToP},
	{"d", "w", enums.CoachingTipDToW},
	{"ŋ", "l", enums.CoachingTipNgToL},
}

// CoachingTipForPhone returns the coaching-tip code for a single expected→heard
// phone substitution, "" when no rule covers it.
func CoachingTipForPhone(expected, heard string) enums.CoachingTip {
	expected = strings.TrimSpace(expected)
	heard = strings.TrimSpace(heard)
	if expected == "" || heard == "" || expected == heard {
		return ""
	}
	for _, rule := range phoneTipRules {
		if rule.expected == expected && (rule.heard == "" || rule.heard == heard) {
			return rule.tip
		}
	}
	return ""
}
