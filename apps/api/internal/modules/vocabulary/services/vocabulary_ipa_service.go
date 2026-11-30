package services

import (
	"context"
	"errors"
	"log/slog"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/dictionary"
	"engflex-api/internal/logger"
	"engflex-api/internal/utils"
)

// VocabularyIPAService resolves a term's IPA. It is DB-first: a stored
// details.ipa never calls the dictionary provider.
type VocabularyIPAService interface {
	Get(ctx context.Context, userID, term string) (string, error)
}

type vocabularyIPAService struct {
	items  repositories.VocabularyItemRepository
	client dictionary.Client
}

// NewVocabularyIPAService wires the lookup to the dictionary repository and
// the external provider.
func NewVocabularyIPAService(items repositories.VocabularyItemRepository, client dictionary.Client) VocabularyIPAService {
	return &vocabularyIPAService{items: items, client: client}
}

func (s *vocabularyIPAService) Get(ctx context.Context, userID, term string) (string, error) {
	key := utils.TermKey(term)
	if key == "" {
		return "", common.BadRequest("term is required")
	}
	if len([]rune(key)) > common.TermMaxLength {
		return "", common.BadRequest("term is too long")
	}

	item, err := s.items.GetVisibleByTermKey(ctx, userID, key)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "ipa db lookup failed", appErr, "termKey", key)
		return "", appErr
	}
	if item != nil && item.Details.IPA != "" {
		slog.InfoContext(ctx, "ipa served from details", "termKey", key)
		return item.Details.IPA, nil
	}

	ipa, err := s.client.IPA(ctx, utils.TidyTerm(term))
	if errors.Is(err, dictionary.ErrNoIPA) {
		slog.InfoContext(ctx, "ipa not available", "termKey", key)
		return "", nil
	}
	if err != nil {
		appErr := common.ServiceUnavailable("dictionary unavailable")
		logger.Report(ctx, "dictionary lookup failed", appErr, "termKey", key)
		return "", appErr
	}
	slog.InfoContext(ctx, "ipa fetched", "termKey", key)
	return ipa, nil
}
