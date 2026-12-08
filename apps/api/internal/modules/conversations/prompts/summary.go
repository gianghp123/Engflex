// Package prompts builds the post-session summary LLM prompt. Pure functions
// only: no config, no network, no database.
package prompts

import (
	"fmt"
	"strings"

	"engflex-api/internal/database/models"
	"engflex-api/internal/llm"
)

// SessionSummaryPromptVersion is bumped whenever this prompt changes so a
// stored recap can record which brief produced it.
const SessionSummaryPromptVersion = 2

// BuildSessionSummaryPrompt renders the objective-check brief: objectives as
// numbered tasks plus the learner's own turns, truncated server-side. The
// model judges each objective against the transcript only — no pronunciation
// claims, no mid-conversation grading.
//
// language names the language the recap prose is written in ("" or "English"
// = the default brief). Only takeaways and levelNote localize: objective
// evidence stays the learner's exact English quote, and objective labels stay
// as seeded.
func BuildSessionSummaryPrompt(objs []models.ScenarioObjective, transcript string, language string) string {
	brief := languageBrief(language, len(objs) > 0)
	keepEnglish := []string{"objective labels", "objective evidence quotes"}
	if len(objs) == 0 {
		keepEnglish = nil
	}
	reminder := llm.LanguageReminder(language,
		[]string{"takeaways", "levelNote"},
		keepEnglish,
	)
	if len(objs) == 0 {
		return brief + "You score a spoken English practice session from its transcript.\n" +
			"Return JSON {takeaways, objectives, levelNote}.\n" +
			"takeaways: 2-3 sentences on what the learner did well and one fix.\n" +
			"objectives: [] (free talk has no objectives).\n" +
			"levelNote: 1 sentence on the learner's level.\n" +
			"Never comment on pronunciation.\n\nTranscript:\n" + transcript + reminder
	}
	var lines []string
	for _, o := range objs {
		lines = append(lines, fmt.Sprintf("%d. %s (%s)", o.ID, o.Label, o.Hint))
	}
	return brief + "You score a spoken English roleplay session from its transcript.\n" +
		"The learner had " + fmt.Sprintf("%d", len(objs)) + " tasks:\n" + strings.Join(lines, "\n") + "\n\n" +
		"Return JSON {takeaways, objectives, levelNote}.\n" +
		"takeaways: 2-3 sentences, one strength + one fix.\n" +
		"objectives: one per task {id, status done|partial|missed, evidence: exact learner quote or ''}.\n" +
		"Be conservative: missed unless the transcript shows it.\n" +
		"levelNote: 1 sentence on the learner's level.\n" +
		"Never comment on pronunciation.\n\nTranscript:\n" + transcript + reminder
}

// languageBrief asks for the recap prose in another language. Empty and English
// return nothing, so the default prompt stays byte-identical to the English
// brief every existing call and test was written against.
func languageBrief(language string, hasObjectives bool) string {
	if language == "" || strings.EqualFold(language, "English") {
		return ""
	}
	brief := "Write the takeaways and levelNote in " + language + " only."
	if hasObjectives {
		brief += " Keep every objective evidence quote in English — it is the learner's own utterance — and leave the objective labels untranslated."
	}
	return brief + "\n\n"
}
