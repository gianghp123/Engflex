package services

import (
	"context"
	"log/slog"
	"strings"

	"engflex-api/internal/common"
	"engflex-api/internal/llm"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/assist/dtos/requests"
	"engflex-api/internal/modules/assist/dtos/responses"
	"engflex-api/internal/modules/assist/prompts"
	"engflex-api/internal/modules/assist/schemas"
	"engflex-api/internal/utils"
)

// TranslateService turns one selected passage into the learner's language.
type TranslateService interface {
	Translate(ctx context.Context, req requests.Translate) (*responses.Translation, error)
}

type translateService struct {
	llm llm.LLMClient
}

// NewTranslateService builds the service over the shared LLM client.
func NewTranslateService(client llm.LLMClient) TranslateService {
	return &translateService{llm: client}
}

func (s *translateService) Translate(ctx context.Context, req requests.Translate) (*responses.Translation, error) {
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return nil, common.BadRequest("text is required")
	}
	language, ok := llm.ExplanationLanguage(req.Language)
	if !ok || language == "" {
		return nil, common.BadRequest("unsupported target language")
	}

	var out schemas.Translation
	if err := s.llm.CompleteStructured(ctx,
		[]llm.Message{{Role: "user", Content: prompts.BuildTranslatePrompt(text, language)}},
		&out, schemas.TranslationSchemaName, schemas.TranslationSchema); err != nil {
		appErr := common.ServiceUnavailable("translation unavailable")
		logger.Report(ctx, "translation engine call failed", appErr, "language", language)
		return nil, appErr
	}
	normalized, nErr := schemas.NormalizeTranslation(out)
	if nErr != nil {
		appErr := common.ServiceUnavailable("translation unavailable")
		logger.Report(ctx, "translation rejected", appErr, "language", language, "reason", nErr.Error())
		return nil, appErr
	}

	var dto responses.Translation
	if mErr := utils.Map(&dto, normalized); mErr != nil {
		logger.Report(ctx, "translation map failed", mErr)
		return nil, common.Internal()
	}
	slog.InfoContext(ctx, "translation generated", "language", language, "chars", len(text))
	return &dto, nil
}
