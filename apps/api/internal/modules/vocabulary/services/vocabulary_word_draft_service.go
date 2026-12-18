package services

import (
	"context"
	"log/slog"
	"strings"

	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/llm"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/modules/vocabulary/dtos/responses"
	"engflex-api/internal/modules/vocabulary/prompts"
	"engflex-api/internal/modules/vocabulary/schemas"
	"engflex-api/internal/utils"
)

// VocabularyWordDraftService generates a draft word entry, preferring a
// usable shared dictionary entry and falling back to the LLM. It writes
// nothing: the dialog shows the draft, the learner edits it, and the existing
// add-word or save endpoint persists the reviewed result.
type VocabularyWordDraftService interface {
	Generate(ctx context.Context, userID string, req requests.GenerateWordDraft) (*responses.WordDraft, error)
}

// WordDraftLookup resolves a term against the caller's visible dictionary
// entries, including inflection candidates. VocabularyItemService satisfies it.
type WordDraftLookup interface {
	Lookup(ctx context.Context, userID, term string) (*models.VocabularyItem, bool, string, error)
}

type vocabularyWordDraftService struct {
	llm    llm.LLMClient
	lookup WordDraftLookup
}

// NewVocabularyWordDraftService builds the service over the shared LLM client
// and the dictionary lookup used before the engine call.
func NewVocabularyWordDraftService(client llm.LLMClient, lookup WordDraftLookup) VocabularyWordDraftService {
	return &vocabularyWordDraftService{llm: client, lookup: lookup}
}

func (s *vocabularyWordDraftService) Generate(ctx context.Context, userID string, req requests.GenerateWordDraft) (*responses.WordDraft, error) {
	term := utils.TidyTerm(req.Term)
	if term == "" {
		return nil, common.BadRequest("term is required")
	}
	languageName, ok := llm.ExplanationLanguage(req.Language)
	if !ok {
		return nil, common.BadRequest("unsupported output language")
	}

	if s.lookup != nil {
		item, _, matchedForm, err := s.lookup.Lookup(ctx, userID, term)
		if err != nil {
			logger.Report(ctx, "word draft dictionary lookup failed; falling back to engine", err, "term", term)
		} else {
			dto, usable, mapErr := dictionaryWordDraft(item, matchedForm, languageName)
			if mapErr != nil {
				logger.Report(ctx, "map dictionary word draft failed; falling back to engine", mapErr, "term", term)
			} else if usable {
				slog.InfoContext(ctx, "word draft resolved from dictionary", "term", term, "itemID", item.ID, "matchedForm", matchedForm, "outputLanguage", languageName)
				return dto, nil
			}
		}
	}

	prompt := prompts.BuildWordDraftPrompt(term, strings.TrimSpace(req.Context), languageName)
	var out schemas.WordDraft
	if err := s.llm.CompleteStructured(ctx, []llm.Message{{Role: "user", Content: prompt}}, &out, schemas.WordDraftSchemaName, schemas.WordDraftSchema); err != nil {
		appErr := common.ServiceUnavailable("generation unavailable")
		logger.Report(ctx, "word draft engine call failed", appErr, "term", term)
		return nil, appErr
	}
	normalized, nErr := schemas.NormalizeWordDraft(out)
	if nErr != nil {
		appErr := common.ServiceUnavailable("generation unavailable")
		logger.Report(ctx, "word draft rejected", appErr, "term", term, "reason", nErr.Error())
		return nil, appErr
	}
	var dto responses.WordDraft
	if mErr := utils.Map(&dto, normalized); mErr != nil {
		logger.Report(ctx, "word draft map failed", mErr, "term", term)
		return nil, common.Internal()
	}
	dto.Source = responses.WordDraftSourceLLM
	slog.InfoContext(ctx, "word draft generated", "term", term, "outputLanguage", languageName)
	return &dto, nil
}

// dictionaryWordDraft maps a usable visible dictionary entry into the draft
// shape in the requested explanation language. Stub or empty-definition
// entries report !usable so the caller falls back to the engine.
func dictionaryWordDraft(item *models.VocabularyItem, matchedForm, languageName string) (*responses.WordDraft, bool, error) {
	if item == nil || item.Details.Stub {
		return nil, false, nil
	}
	definition := strings.TrimSpace(item.Definition)
	longDefinition := strings.TrimSpace(item.Details.LongDefinition)
	if languageName == "Vietnamese" {
		if vi := strings.TrimSpace(item.DefinitionVI); vi != "" {
			definition = vi
		}
		if vi := strings.TrimSpace(item.Details.LongDefinitionVI); vi != "" {
			longDefinition = vi
		}
	}
	if definition == "" {
		return nil, false, nil
	}
	var dto responses.WordDraft
	if err := utils.Map(&dto, item); err != nil {
		return nil, false, err
	}
	dto.Definition = definition
	dto.Details.LongDefinition = longDefinition
	dto.Details.AudioUS = ""
	dto.Details.AudioUK = ""
	dto.Source = responses.WordDraftSourceDictionary
	dto.ItemID = item.ID
	dto.MatchedForm = matchedForm
	return &dto, true, nil
}
