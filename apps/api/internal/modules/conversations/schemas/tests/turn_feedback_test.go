package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/modules/conversations/schemas"
)

func TestTurnFeedbackSchemaStrictAndNullable(t *testing.T) {
	schema := schemas.TurnFeedbackSchema
	assert.Equal(t, false, schema["additionalProperties"])
	required, _ := schema["required"].([]any)
	for _, key := range []string{"corrected", "spans", "relevance", "alternatives", "tip"} {
		assert.Contains(t, required, key)
	}
	assert.Equal(t, "turn_feedback", schemas.TurnFeedbackSchemaName)

	defs, _ := schema["$defs"].(map[string]any)
	require.NotNil(t, defs)

	nullable := func(defName, property string) {
		def, _ := defs[defName].(map[string]any)
		require.NotNil(t, def, defName)
		props, _ := def["properties"].(map[string]any)
		prop, _ := props[property].(map[string]any)
		require.NotNil(t, prop, defName+"."+property)
		anyOf, _ := prop["anyOf"].([]any)
		require.Len(t, anyOf, 2, defName+"."+property+" must be nullable")
		null, _ := anyOf[1].(map[string]any)
		assert.Equal(t, "null", null["type"])
		defRequired, _ := def["required"].([]any)
		assert.Contains(t, defRequired, property, "nullable fields stay required")
	}
	nullable("Relevance", "reason")
	nullable("SpanAlternatives", "language")
	nullable("SpanAlternatives", "contextual")

	enumOf := func(defName, property string) []any {
		def, _ := defs[defName].(map[string]any)
		require.NotNil(t, def, defName)
		props, _ := def["properties"].(map[string]any)
		prop, _ := props[property].(map[string]any)
		require.NotNil(t, prop, defName+"."+property)
		values, _ := prop["enum"].([]any)
		return values
	}
	assert.ElementsMatch(t, []any{"incorrect", "awkward"}, enumOf("AnalysisSpan", "status"))
	assert.ElementsMatch(t, []any{
		"verb_tense", "subject_verb_agreement", "article", "preposition",
		"plural", "word_order", "spelling", "punctuation",
		"lexical_choice", "collocation", "other",
	}, enumOf("AnalysisSpan", "errorType"))
	assert.ElementsMatch(t, []any{
		"relevant", "partially_relevant", "off_topic", "not_applicable",
	}, enumOf("Relevance", "status"))

	for name, def := range defs {
		child, _ := def.(map[string]any)
		if child == nil || child["type"] != "object" {
			continue
		}
		assert.Equal(t, false, child["additionalProperties"], name)
	}
}
