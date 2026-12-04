// Package schemas holds the translation LLM output shape and its validation.
package schemas

import (
	"fmt"
	"strings"

	"engflex-api/internal/llm"
)

const translationCap = 1000

// Translation is the only output the translation brief asks for.
type Translation struct {
	Translation string `json:"translation" jsonschema_description:"The translated text only, with no commentary or language label"`
}

// TranslationSchemaName is the schema label sent to the engine.
const TranslationSchemaName = "translation"

// TranslationSchema is generated from Translation; drift is impossible.
var TranslationSchema = llm.GenerateSchema[Translation]()

// NormalizeTranslation rejects an empty answer and caps a runaway one.
func NormalizeTranslation(out Translation) (Translation, error) {
	out.Translation = strings.TrimSpace(out.Translation)
	if out.Translation == "" {
		return out, fmt.Errorf("translation is empty")
	}
	if r := []rune(out.Translation); len(r) > translationCap {
		out.Translation = string(r[:translationCap])
	}
	return out, nil
}
