package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"

	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/llm"
	"engflex-api/internal/logger"
	"engflex-api/internal/utils"
	"engflex-api/internal/voice"
)

// analysisContextTurns is how many prior lines the engine sees: enough for
// coherence, cheap enough to stay inside the caller's 60s budget.
const analysisContextTurns = 5

// maxAnalysesPerTurn bounds the LLM generations for one turn across locale
// changes. Cache hits for the current locale never consume the budget.
const maxAnalysesPerTurn = 5

// analyzeGroup dedupes concurrent analyzes for the same user+turn in this
// process. A double-click must not buy two LLM calls; a different locale for
// the same turn is serialized so the generation count cannot lose an update.
var analyzeGroup singleflight.Group

// NormalizeLanguageFeedback validates the engine payload and returns it as
// the stored document. The engine already validated with pydantic; this is
// the last gate before the database, and the only place that guarantees the
// arrays the UI iterates are non-null (the panel maps them directly). Exported
// so the service's external test package can reach it.
func NormalizeLanguageFeedback(raw json.RawMessage) (models.TurnFeedback, error) {
	var present map[string]json.RawMessage
	if err := json.Unmarshal(raw, &present); err != nil {
		return models.TurnFeedback{}, err
	}
	// All five keys must be present: the engine contract guarantees them, so
	// a missing key means validation was bypassed or the shape drifted.
	for _, key := range []string{"corrected", "spans", "relevance", "alternatives", "tip"} {
		if _, ok := present[key]; !ok {
			return models.TurnFeedback{}, common.BadRequest("feedback is missing " + key)
		}
	}
	var fb models.TurnFeedback
	if err := json.Unmarshal(raw, &fb); err != nil {
		return models.TurnFeedback{}, err
	}
	if fb.Corrected == "" || fb.Tip == "" {
		// The two fields the UI cannot render without.
		return models.TurnFeedback{}, common.BadRequest("feedback is missing corrected or tip")
	}
	if fb.Spans == nil {
		fb.Spans = []models.AnalysisSpan{}
	}
	for i, s := range fb.Spans {
		if s.Text == "" || s.Correction == "" {
			return models.TurnFeedback{}, common.UnprocessableEntity("span incomplete")
		}
		if s.Status != enums.SpanStatusIncorrect && s.Status != enums.SpanStatusAwkward {
			return models.TurnFeedback{}, common.UnprocessableEntity("unknown span status")
		}
		if fb.Spans[i].ErrorType == "" {
			fb.Spans[i].ErrorType = enums.ErrorTypeOther
		}
		if !fb.Spans[i].ErrorType.Valid() {
			return models.TurnFeedback{}, common.UnprocessableEntity("unknown error type")
		}
	}
	return fb, nil
}

// BuildAnalyzeRequest assembles the engine payload for one turn: the text
// plus the preceding turns. No level, no objective: the conversation context
// already expresses the topic, and "is this correct English" does not vary
// by level. languageName is the already-resolved English name of the language
// the explanation prose is written in ("" = the engine's default brief).
func (s *ConversationService) BuildAnalyzeRequest(ctx context.Context, conversationID string, position int, languageName string) (voice.AnalyzeTurnRequest, error) {
	turn, err := s.turns.GetTurnByPosition(ctx, conversationID, position)
	if err != nil {
		appErr := common.FromDBError(err, "conversation turn")
		logger.Report(ctx, "analyze turn lookup failed", appErr, "conversationID", conversationID, "position", position)
		return voice.AnalyzeTurnRequest{}, appErr
	}
	if turn.Role != enums.TurnRoleUser {
		return voice.AnalyzeTurnRequest{}, common.BadRequest("only learner turns can be analyzed")
	}
	all, err := s.turns.ListTurns(ctx, conversationID)
	if err != nil {
		appErr := common.FromDBError(err, "conversation turn")
		logger.Report(ctx, "analyze turn context failed", appErr, "conversationID", conversationID)
		return voice.AnalyzeTurnRequest{}, appErr
	}
	return s.buildAnalyzeRequest(turn, all, languageName), nil
}

// buildAnalyzeRequest assembles the engine payload from an already-loaded
// turn and transcript, so the cache path does not re-read them.
func (s *ConversationService) buildAnalyzeRequest(turn *models.ConversationTurn, all []*models.ConversationTurn, languageName string) voice.AnalyzeTurnRequest {
	return voice.AnalyzeTurnRequest{
		ConversationID: turn.ConversationID,
		TurnID:         turn.ID,
		Text:           turn.Text,
		Context:        priorTurns(all, turn.ID, analysisContextTurns),
		Language:       languageName,
	}
}

// AnalyzeTurn runs one synchronous analysis pass for one learner turn and
// upserts its feedback row. Any transport error, empty body, or
// wrong-shaped payload returns an error and writes nothing, so a turn never
// carries a half-decoded feedback.
func (s *ConversationService) AnalyzeTurn(ctx context.Context, userID, conversationID string, position int, language string) (*models.Feedback, error) {
	conv, err := s.getOwned(ctx, userID, conversationID)
	if err != nil {
		return nil, err
	}
	// Per-turn analysis is included in the charged session (spec §8.1): it
	// requires BOTH committed session counters (ai_credit AND voice_session).
	// A conversation with a speech session but no event is pre-launch
	// (grandfathered) and still analyzes. Enforcement is unconditional, so a
	// missing meter fails closed rather than skipping the check.
	if s.access == nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "analyze turn miswired: access dependencies missing", appErr, "conversationID", conversationID)
		return nil, appErr
	}
	if s.usageEvents == nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "analyze turn miswired: usage events missing", appErr, "conversationID", conversationID)
		return nil, appErr
	}
	aiCommitted, err := s.usageEvents.HasCommitted(ctx, userID, []string{
		"conversation:" + conversationID + ":" + string(enums.CounterKindAICredit),
	})
	if err != nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "analyze turn usage check failed", appErr, "conversationID", conversationID)
		return nil, appErr
	}
	voiceCommitted, err := s.usageEvents.HasCommitted(ctx, userID, []string{
		"conversation:" + conversationID + ":" + string(enums.CounterKindVoiceSession),
	})
	if err != nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "analyze turn usage check failed", appErr, "conversationID", conversationID)
		return nil, appErr
	}
	if !(aiCommitted && voiceCommitted) && conv.SpeechSessionID == "" {
		return nil, common.Forbidden("this conversation has no active session").WithCode(common.CodeSessionRequired)
	}
	languageName, ok := llm.ExplanationLanguage(language)
	if !ok {
		return nil, common.BadRequest("unsupported language")
	}
	turn, err := s.turns.GetTurnByPosition(ctx, conversationID, position)
	if err != nil {
		appErr := common.FromDBError(err, "conversation turn")
		logger.Report(ctx, "analyze turn lookup failed", appErr, "conversationID", conversationID, "position", position)
		return nil, appErr
	}
	if turn.Role != enums.TurnRoleUser {
		return nil, common.BadRequest("only learner turns can be analyzed")
	}
	languageKey := llm.LanguageKey(languageName)
	textHash := analysisTextHash(turn.Text)

	result, err, _ := analyzeGroup.Do(userID+":"+turn.ID, func() (any, error) {
		return s.analyzeGenerated(ctx, userID, conversationID, position, turn, languageName, languageKey, textHash)
	})
	if err != nil {
		return nil, err
	}
	feedback, ok := result.(*models.Feedback)
	if !ok || feedback == nil {
		appErr := common.Internal()
		logger.Report(ctx, "analyze turn returned no feedback", appErr, "conversationID", conversationID, "position", position)
		return nil, appErr
	}
	return feedback, nil
}

// analyzeGenerated runs the cache read, the engine call, and the upsert for
// one turn. The singleflight wrapper above serializes calls for the same
// user+turn, so the generation count cannot race.
func (s *ConversationService) analyzeGenerated(ctx context.Context, userID, conversationID string, position int, turn *models.ConversationTurn, languageName, languageKey, textHash string) (*models.Feedback, error) {
	var generations int
	stored, err := s.feedbacks.GetBySubject(ctx, enums.FeedbackSubjectConversationTurn, turn.ID)
	switch {
	case err == nil && stored.Language == languageKey && stored.TextHash == textHash:
		slog.InfoContext(ctx, "turn analysis cache hit", "conversationID", conversationID, "position", position, "language", languageKey)
		return stored, nil
	case err == nil:
		generations = stored.AnalysisCount
		if generations >= maxAnalysesPerTurn {
			appErr := common.TooManyRequests("analysis limit reached for this turn").WithCode(common.CodeRateLimited)
			logger.Report(ctx, "analyze turn cap reached", appErr, "conversationID", conversationID, "position", position, "generations", generations)
			return nil, appErr
		}
	case errors.Is(err, gorm.ErrRecordNotFound):
		// first generation
	default:
		appErr := common.FromDBError(err, "feedback")
		logger.Report(ctx, "analyze cache read failed", appErr, "conversationID", conversationID, "position", position)
		return nil, appErr
	}

	all, err := s.turns.ListTurns(ctx, conversationID)
	if err != nil {
		appErr := common.FromDBError(err, "conversation turn")
		logger.Report(ctx, "analyze turn context failed", appErr, "conversationID", conversationID)
		return nil, appErr
	}
	req := s.buildAnalyzeRequest(turn, all, languageName)

	res, err := s.voice.AnalyzeTurn(ctx, req)
	if err != nil || res == nil || len(bytes.TrimSpace(res.Feedback)) == 0 {
		logger.Report(ctx, "analyze turn engine call failed", common.ServiceUnavailable("analysis unavailable"), "conversationID", conversationID, "position", position)
		return nil, common.ServiceUnavailable("analysis unavailable")
	}
	payload, err := NormalizeLanguageFeedback(res.Feedback)
	if err != nil {
		// A shape drift from the engine is not an outage. The caller can act
		// on neither answer, so the response stays 503 — but the log must say
		// what actually happened, or an engine contract change reads as a
		// voice-service outage for hours.
		logger.Report(ctx, "analyze turn feedback rejected", common.ServiceUnavailable("analysis unavailable"),
			"conversationID", conversationID, "position", position, "reason", err.Error())
		return nil, common.ServiceUnavailable("analysis unavailable")
	}

	feedback := &models.Feedback{
		UserID:        userID,
		SubjectType:   enums.FeedbackSubjectConversationTurn,
		SubjectID:     turn.ID,
		Payload:       payload,
		Language:      languageKey,
		AnalysisCount: generations + 1,
		TextHash:      textHash,
	}
	if err := s.feedbacks.Upsert(ctx, feedback); err != nil {
		appErr := common.FromDBError(err, "feedback")
		logger.Report(ctx, "store turn feedback failed", appErr, "conversationID", conversationID, "position", position)
		return nil, appErr
	}
	slog.InfoContext(ctx, "turn analyzed", "conversationID", conversationID, "position", position, "language", languageKey, "generation", generations+1)
	return feedback, nil
}

// analysisTextHash is the source-text receipt: a corrected turn keeps its id
// but changes the text, so a matching language alone is not a cache hit.
func analysisTextHash(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}

// AnalysisTextHashForTest exposes the same receipt for black-box tests.
func AnalysisTextHashForTest(text string) string { return analysisTextHash(text) }

// priorTurns returns the turns preceding target, oldest first, capped at limit.
func priorTurns(all []*models.ConversationTurn, targetID string, limit int) []voice.ContextTurn {
	cut := len(all)
	for i, turn := range all {
		if turn.ID == targetID {
			cut = i
			break
		}
	}
	prior := all[:cut]
	if len(prior) > limit {
		prior = prior[len(prior)-limit:]
	}
	var out []voice.ContextTurn
	_ = utils.MapSlice(&out, prior)
	return out
}

// GetWithFeedback returns the conversation and its transcript, with each
// turn's coaching record already attached by the repository join: one query,
// no in-memory join here. A turn whose stored payload cannot be decoded comes
// back with a nil Feedback, because an empty coaching panel is worse than no
// panel.
func (s *ConversationService) GetWithFeedback(ctx context.Context, userID, id string) (*models.Conversation, []*models.ConversationTurn, error) {
	conv, err := s.getOwned(ctx, userID, id)
	if err != nil {
		return nil, nil, err
	}
	turns, err := s.turns.ListTurnsWithFeedback(ctx, id)
	if err != nil {
		// A transcript read failure must not 404 the conversation.
		appErr := common.FromDBError(err, "conversation turn")
		logger.Report(ctx, "get conversation turns failed", appErr, "conversationID", id)
		return conv, nil, nil
	}
	for _, turn := range turns {
		// NormalizeLanguageFeedback rejects an empty corrected string on
		// write, so an empty one here means the stored blob is unreadable.
		if turn.Feedback != nil && turn.Feedback.Payload.Corrected == "" {
			turn.Feedback = nil
		}
	}
	return conv, turns, nil
}
