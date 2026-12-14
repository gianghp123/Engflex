package pronunciation

import (
	"strings"
	"unicode/utf8"
)

// CoachingTip maps one expected/heard IPA contrast to a short Vietnamese-
// learner coaching string. Static and cheap: no model, no per-request cost.
// Unknown contrasts return "" so the UI falls back to a generic prompt.
func CoachingTip(expected, heard string) string {
	e := strings.TrimSpace(expected)
	h := strings.TrimSpace(heard)
	if e == "" || h == "" || e == h {
		return ""
	}

	switch {
	case strings.Contains(e, "θ") && !strings.Contains(h, "θ") && strings.Contains(h, "t"):
		return "Put your tongue between your teeth for /θ/ (think), not /t/ (tink)."
	case strings.Contains(e, "ð") && !strings.Contains(h, "ð") && strings.Contains(h, "d"):
		return "Touch your tongue to your teeth and voice /ð/ (they), not /d/ (day)."
	case strings.Contains(e, "tʃ") && !strings.Contains(h, "tʃ") && strings.Contains(h, "tr"):
		return "Say /tʃ/ as one sound (chew), not /tr/ (true)."
	case strings.Contains(e, "ʃ") && !strings.Contains(h, "ʃ") && strings.Contains(h, "s"):
		return "Round your lips and pull the tongue back for /ʃ/ (she), not /s/ (see)."
	case strings.Contains(e, "l") && !strings.Contains(h, "l") && strings.Contains(h, "n"):
		return "Lift the tongue tip to the ridge for /l/ (light), not /n/ (night)."
	case strings.Contains(e, "ŋ") && !strings.Contains(h, "ŋ") && strings.Contains(h, "n"):
		return "End with /ŋ/ at the back of your mouth (sing), not /n/ (sin)."
	}

	if dropsFinalConsonant(e, h) {
		return "Say the final consonant — do not drop the end of the word."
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
	tip      string
}

var phoneTipRules = []phoneTipRule{
	{"v", "w", "Bite your lower lip against the top teeth for /v/ (vest); round both lips for /w/ (west)."},
	{"z", "s", "Buzz with your voice for /z/ (zip); /s/ (sip) is whisper only."},
	{"b", "p", "Keep the throat humming for /b/ (big); /p/ (pig) pops with air only."},
	{"f", "p", "Touch the top teeth with the lower lip for /f/ (fan); /p/ (pan) closes both lips."},
	{"θ", "t", "Put the tongue tip between the teeth for /θ/ (think), not behind it for /t/ (tink)."},
	{"ð", "d", "Touch the tongue to the teeth and voice /ð/ (they), not /d/ (day)."},
	{"ʃ", "s", "Round the lips and pull the tongue back for /ʃ/ (she), not /s/ (see)."},
	{"tʃ", "tr", "Say /tʃ/ as one sound (chew), not /tr/ (true)."},
	{"l", "n", "Lift the tongue tip to the ridge for /l/ (light), not /n/ (night)."},
	{"ŋ", "n", "End with /ŋ/ at the back of your mouth (sing), not /n/ (sin)."},
	{"iː", "ɪ", "Stretch /iː/ long (sheep); /ɪ/ (ship) is short and relaxed."},
	{"æ", "e", "Open the jaw wider for /æ/ (cat) than for /e/ (set)."},
	{"t", "k", "End with a crisp tongue-tip /t/ (bat), not a back-of-mouth /k/ (back)."},
	{"t", "p", "End with a tongue-tip /t/ (cat), not a lip-pop /p/ (cap)."},
	{"d", "w", "Keep the tongue tip at the ridge for /d/ (good); do not round the lips for /w/."},
	{"ŋ", "l", "End with /ŋ/ at the back of the mouth (sing), not a tongue-tip /l/ (sill)."},
}

// CoachingTipForPhone returns the coaching line for a single expected→heard
// phone substitution, "" when no rule covers it.
func CoachingTipForPhone(expected, heard string) string {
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
