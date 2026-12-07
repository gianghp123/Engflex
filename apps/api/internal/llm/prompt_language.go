package llm

import "strings"

// LanguageReminder returns the final language directive appended after the
// English examples/schema/transcript. Empty and English return "".
//
// fields is the surface-specific prose list (for example
// "task.answersNote", "every grammar[].reason"); keepEnglish is the
// target-language content that must stay English. The boilerplate lives here
// so every localized prompt ends with the same rule and cannot drift.
func LanguageReminder(language string, fields, keepEnglish []string) string {
	name := strings.TrimSpace(language)
	if name == "" || strings.EqualFold(name, "English") || len(fields) == 0 {
		return ""
	}
	reminder := "\n\nLanguage reminder: the English text above is not the explanation. Write " +
		joinPhrases(fields) + " in " + name + " only. Do not write those fields in English."
	if len(keepEnglish) > 0 {
		reminder += " Keep " + joinPhrases(keepEnglish) +
			" in English — they are the learner's target-language content, not explanations."
	}
	return reminder
}

func joinPhrases(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	case 2:
		return parts[0] + " and " + parts[1]
	default:
		return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
	}
}
