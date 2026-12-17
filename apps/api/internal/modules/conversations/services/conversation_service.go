package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/llm"
	"engflex-api/internal/logger"
	accessservices "engflex-api/internal/modules/access/services"
	"engflex-api/internal/modules/conversations/dtos/callbacks"
	"engflex-api/internal/modules/conversations/dtos/requests"
	"engflex-api/internal/modules/conversations/dtos/responses"
	"engflex-api/internal/modules/conversations/prompts"
	"engflex-api/internal/modules/conversations/schemas"
	"engflex-api/internal/utils"
	"engflex-api/internal/voice"
)

// maxSummaryTranscriptChars bounds the LLM input: user turns only, truncated.
const maxSummaryTranscriptChars = 4000

var errEmptyAnswer = errors.New("voice engine returned an empty offer answer")
var errOfferRaceLost = errors.New("offer race lost")
var errOfferNoCharge = errors.New("offer settled no charge")

func voiceChargeBase(conversationID string) string {
	return "conversation:" + conversationID
}

// endEngineSession closes the engine's pending/live peer connection. It is
// best-effort: the database state and the hold are already settled, and the
// engine's on_client_disconnected handler is the fallback when this request
// cannot land (e.g. a tab closed before fetch completed).
func (s *ConversationService) endEngineSession(ctx context.Context, conversationID, engineSessionID string) {
	if engineSessionID == "" || s.voice == nil {
		return
	}
	if err := s.voice.End(ctx, engineSessionID); err != nil {
		logger.Report(ctx, "voice engine end failed", err,
			"conversationID", conversationID, "engineSessionID", engineSessionID)
	}
}

// ConversationService owns the conversation lifecycle rules.
type ConversationService struct {
	conversations repositories.ConversationRepository
	turns         repositories.ConversationTurnRepository
	voice         voice.VoiceClient
	pronounce     voice.PronounceEngine
	llm           llm.LLMClient
	// analyzeLLM is the same client with the analyze session header; nil falls
	// back to llm (tests that do not wire the split).
	analyzeLLM    llm.LLMClient
	maxDuration   int
	feedbacks     repositories.FeedbackRepository
	scenarios     repositories.ScenarioRepository
	personas      repositories.PersonaRepository
	profiles      repositories.UserProfileRepository
	voiceSettings repositories.VoiceSettingRepository
	usageEvents   repositories.UsageEventRepository
	access        *AccessDependencies
}

// SetAnalyzeLLM installs the analyze-specific client (session header only on
// analyze, not on session summaries).
func (s *ConversationService) SetAnalyzeLLM(client llm.LLMClient) { s.analyzeLLM = client }

// NewConversationService builds the service over repository + engine interfaces.
// access must be non-nil: Start and AnalyzeTurn fail closed (503
// policy_unavailable) when the bundle or its enforced dependencies are
// missing, so a miswired service can never provision unmetered sessions.
func NewConversationService(conversations repositories.ConversationRepository, turns repositories.ConversationTurnRepository, voice voice.VoiceClient, pronounce voice.PronounceEngine, llm llm.LLMClient, maxDuration int, feedbacks repositories.FeedbackRepository, scenarios repositories.ScenarioRepository, personas repositories.PersonaRepository, profiles repositories.UserProfileRepository, voiceSettings repositories.VoiceSettingRepository, usageEvents repositories.UsageEventRepository, access *AccessDependencies) *ConversationService {
	return &ConversationService{conversations: conversations, turns: turns, voice: voice, pronounce: pronounce, llm: llm, maxDuration: maxDuration, feedbacks: feedbacks, scenarios: scenarios, personas: personas, profiles: profiles, voiceSettings: voiceSettings, usageEvents: usageEvents, access: access}
}

// NewConversationServiceForTest is a constructor shim exposing the
// enforcement-relevant dependency set for black-box tests. Production
// wiring uses NewConversationService. access must be non-nil, as above.
func NewConversationServiceForTest(conversations repositories.ConversationRepository, usageEvents repositories.UsageEventRepository, voice voice.VoiceClient, access *AccessDependencies, profiles repositories.UserProfileRepository, voiceSettings repositories.VoiceSettingRepository) *ConversationService {
	return &ConversationService{conversations: conversations, usageEvents: usageEvents, voice: voice, access: access, maxDuration: common.MaxVoiceDurationSec, profiles: profiles, voiceSettings: voiceSettings}
}

// Create provisions a pending conversation. A caller with a fresh active
// conversation is rejected (409 active_conversation); stale active rows are
// reaped atomically and their engine sessions / pending holds are cleaned up
// best-effort after commit. Serialization and the insert live in the
// repository (CreateGuardingActive).
func (s *ConversationService) Create(ctx context.Context, userID string, isAdmin bool, req requests.StartConversation) (*models.Conversation, error) {
	if req.Mode == enums.ConversationModeRoleplay && (req.ScenarioID == nil || *req.ScenarioID == "") {
		return nil, common.BadRequest("scenarioId is required for roleplay")
	}
	if req.Mode == enums.ConversationModeFreeTalk && req.ScenarioID != nil && *req.ScenarioID != "" {
		return nil, common.BadRequest("scenarioId is not allowed for free talk")
	}

	// Advisory create-time preflight: deny before inserting a pending row, so
	// the room never opens for a user the meter will refuse. /start still
	// reserves authoritatively; this is the UX gate only.
	if s.access != nil && s.access.Policy != nil {
		action := accessservices.ActionFreeTalkStart
		if req.Mode == enums.ConversationModeRoleplay {
			action = accessservices.ActionScenarioStart
		}
		if err := accessservices.Preflight(ctx, s.access.Policy, userID, isAdmin, action); err != nil {
			if appErr, ok := err.(*common.AppError); ok && appErr.Status >= 500 {
				logger.Report(ctx, "create conversation preflight failed", appErr,
					"userID", userID, "mode", string(req.Mode))
			}
			return nil, err
		}
	}

	m := &models.Conversation{}
	if err := utils.Map(m, req); err != nil {
		logger.Report(ctx, "map start conversation failed", err, "userID", userID)
		return nil, common.Internal()
	}
	m.UserID = userID
	m.Status = enums.ConversationStatusPending
	if req.Mode == enums.ConversationModeRoleplay && req.ScenarioID != nil && *req.ScenarioID != "" {
		if snap, ok := s.objectivesSnapshot(ctx, *req.ScenarioID); ok {
			m.Objectives = datatypes.JSON(snap)
		}
		if snap, ok := s.roleplaySnapshot(ctx, *req.ScenarioID); ok {
			m.RoleplaySnapshot = datatypes.JSON(snap)
		}
	}
	stale, active, err := s.conversations.CreateGuardingActive(ctx, m)
	if err != nil {
		if errors.Is(err, repositories.ErrConversationActive) {
			return nil, activeConversationError()
		}
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "create conversation failed", appErr, "userID", userID)
		return nil, appErr
	}
	if active != nil {
		return nil, activeConversationError()
	}
	for _, closed := range stale {
		s.endEngineSession(ctx, closed.ID, closed.SpeechSessionID)
		if closed.Status == enums.ConversationStatusPending && s.access != nil && s.access.Usage != nil {
			if rerr := s.access.Usage.ReleaseByBase(ctx, userID, voiceChargeBase(closed.ID)); rerr != nil {
				logger.Report(ctx, "release stale pending voice hold failed", rerr, "conversationID", closed.ID)
			}
		}
	}
	if len(stale) > 0 {
		slog.InfoContext(ctx, "stale conversations reaped", "userID", userID, "count", len(stale))
	}
	slog.InfoContext(ctx, "conversation created", "conversationID", m.ID, "mode", m.Mode)
	return m, nil
}

// activeConversationError is the wire error for a fresh active session. The
// code is duplicated into Details because the envelope's data field is what
// the web parses into ApiError.code.
func activeConversationError() *common.AppError {
	return common.Conflict("an active voice session is already in progress").
		WithCode(common.CodeActiveConversation).
		WithDetails(map[string]any{"code": common.CodeActiveConversation})
}

// objectivesSnapshot copies the scenario's objectives at Create time, so a
// later scenario edit cannot rewrite what the learner actually practiced.
func (s *ConversationService) objectivesSnapshot(ctx context.Context, scenarioID string) ([]byte, bool) {
	scenario, err := s.scenarios.GetByID(ctx, scenarioID)
	if err != nil || scenario == nil || len(scenario.Objectives) == 0 {
		return nil, false
	}
	raw := make([]byte, len(scenario.Objectives))
	copy(raw, scenario.Objectives)
	return raw, true
}

// roleplaySnapshot copies the scenario's title and partner persona at
// Create time (B9/G8), so a later scenario rename, persona rename, or
// persona delete cannot rewrite what the learner actually practiced with.
// GetDetail (not GetByID) is needed here since the persona only comes back
// joined. A scenario with no persona assigned still gets its title
// snapshotted — PersonaName/PersonaRoleTitle are left blank.
func (s *ConversationService) roleplaySnapshot(ctx context.Context, scenarioID string) ([]byte, bool) {
	scenario, err := s.scenarios.GetDetail(ctx, scenarioID)
	if err != nil || scenario == nil {
		return nil, false
	}
	snap := models.RoleplaySnapshotData{ScenarioTitle: scenario.Title}
	if scenario.Persona != nil {
		snap.PersonaName = scenario.Persona.Name
		snap.PersonaRoleTitle = scenario.Persona.RoleTitle
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return nil, false
	}
	return raw, true
}

// Get returns the caller's conversation.
func (s *ConversationService) Get(ctx context.Context, userID, id string) (*models.Conversation, error) {
	return s.getOwned(ctx, userID, id)
}

// List returns the caller's finished conversations (ended or failed),
// newest first, with scenario + persona attached for the history row.
func (s *ConversationService) List(ctx context.Context, userID string, req requests.ListConversations) ([]*models.Conversation, int64, error) {
	from, err := utils.ParseOptionalTime(req.From)
	if err != nil {
		return nil, 0, common.BadRequest("from must be RFC3339")
	}
	to, err := utils.ParseOptionalTime(req.To)
	if err != nil {
		return nil, 0, common.BadRequest("to must be RFC3339")
	}
	page, pageSize := req.Page, req.PageSize
	if page < 1 {
		page = common.DefaultPage
	}
	if pageSize < 1 {
		pageSize = common.DefaultPageSize
	}
	if pageSize > common.MaxPageSize {
		pageSize = common.MaxPageSize
	}
	f := repositories.ConversationHistoryFilter{
		ScenarioID: req.ScenarioID,
		Mode:       req.Mode,
		From:       from,
		To:         to,
		Limit:      pageSize,
		Offset:     utils.Offset(page, pageSize),
	}
	rows, err := s.conversations.ListByUser(ctx, userID, f)
	if err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "list conversations failed", appErr, "userID", userID)
		return nil, 0, appErr
	}
	total, err := s.conversations.CountByUser(ctx, userID, f)
	if err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "count conversations failed", appErr, "userID", userID)
		return nil, 0, appErr
	}
	slog.InfoContext(ctx, "conversations listed", "userID", userID, "count", len(rows), "total", total)
	return rows, total, nil
}

// errStartRaceLost aborts the settle transaction when another request won
// the conditional cache write: the tx rolls back and the loser replays the
// winner's cached start outside, releasing its own hold.
var errStartRaceLost = errors.New("start race lost")

// Start reserves the voice charge and leaves it held; Offer commits it when
// the session goes live (2026-12-06 billing design). It provisions the engine
// session (idempotent) and returns the ICE config.
//
// Metering: a cached start replays free and never charges; a fresh start
// reserves the charge before the engine call and releases the hold when the
// engine fails. The hold stays reserved across the start; Offer commits it in
// the same transaction as pending -> live, and Offer/End or the sweeper
// release it when the session never reaches live. Metering is always enforced
// (no shadow mode): a policy store failure or a denial fails the start closed.
// An admin bypasses metering entirely: after Principal, Decide denials are
// ignored and no hold is ever reserved or committed.
func (s *ConversationService) Start(ctx context.Context, userID, id string, isAdmin bool) (*models.Conversation, *responses.IceConfig, error) {
	conv, err := s.getOwned(ctx, userID, id)
	if err != nil {
		return nil, nil, err
	}
	if conv.Status != enums.ConversationStatusPending {
		return nil, nil, common.Conflict("conversation is not pending")
	}
	// Idempotent replay: a started conversation returns its cached ICE and
	// never charges again (spec §3.2).
	if conv.SpeechSessionID != "" && len(conv.SpeechStartResponse) > 0 {
		if cached, ok := decodeStartResponse(conv.SpeechStartResponse); ok {
			return conv, cached.ICEConfig, nil
		}
	}

	var reservation *accessservices.Reservation
	if s.access == nil || s.access.Policy == nil || s.access.Usage == nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "voice start miswired: access dependencies missing", appErr, "conversationID", conv.ID)
		return nil, nil, appErr
	}
	p, perr := s.access.Policy.Principal(ctx, userID, isAdmin)
	if perr != nil {
		logger.Report(ctx, "voice start principal failed", perr, "conversationID", conv.ID, "userID", userID)
		return nil, nil, perr
	}
	action := accessservices.ActionFreeTalkStart
	if conv.Mode == enums.ConversationModeRoleplay {
		action = accessservices.ActionScenarioStart
	}
	d, derr := s.access.Policy.Decide(ctx, userID, isAdmin, action)
	if derr != nil {
		logger.Report(ctx, "voice start decide failed", derr, "conversationID", conv.ID, "userID", userID)
		return nil, nil, derr
	}
	if p.IsAdmin {
		slog.InfoContext(ctx, "voice start admin bypass", "conversationID", conv.ID, "userID", userID)
	} else {
		if !d.Allow {
			return nil, nil, accessservices.AppError(d)
		}
		reservation, err = s.reserveVoice(ctx, p, conv, action, d.Charges)
		if err != nil {
			logger.Report(ctx, "voice start reserve failed", err, "conversationID", conv.ID, "userID", userID)
			return nil, nil, err
		}
		if reservation == nil {
			// A committed replay: another request already settled this
			// conversation's hold — re-read and replay the cached ICE
			// without calling the engine.
			return s.replayRaceWinner(ctx, conv)
		}
	}

	persona, scenario, scenarioMin := s.promptInputs(ctx, conv)
	learner := s.learner(ctx, userID)
	maxDurationSec := s.effectiveMaxDuration(ctx, conv, scenarioMin)
	conv.MaxDurationSec = maxDurationSec
	res, err := s.voice.Start(ctx, voice.StartRequest{
		Transport:               "webrtc",
		EnableDefaultICEServers: true,
		Body: voice.VoiceSessionBody{
			UserID:         userID,
			ConversationID: conv.ID,
			MaxDuration:    maxDurationSec,
			Persona:        persona,
			Scenario:       scenario,
			Learner:        learner,
		},
	})
	if err != nil {
		if reservation != nil {
			_ = s.access.Usage.Release(ctx, reservation.ID)
		}
		logger.Report(ctx, "voice engine start failed", err, "conversationID", conv.ID)
		return nil, nil, common.ServiceUnavailable("voice service unavailable")
	}

	raw, err := json.Marshal(res)
	if err != nil {
		s.endEngineSession(ctx, conv.ID, res.SessionID)
		if reservation != nil {
			_ = s.access.Usage.Release(ctx, reservation.ID)
		}
		logger.Report(ctx, "marshal voice start response failed", err, "conversationID", conv.ID)
		return nil, nil, common.Internal()
	}
	if reservation != nil {
		// The hold stays reserved: Offer commits it in the same transaction
		// as pending -> live. A start that never reaches live is released by
		// Offer/End or the sweeper (spec 2026-12-06 billing design).
		//
		// A lost race rolls back and replays the winner; any other tx error
		// rolls back, releases the hold, and fails closed — the engine
		// session is orphaned but the user is not charged for a session the
		// API cannot serve.
		if s.access.Tx == nil {
			s.endEngineSession(ctx, conv.ID, res.SessionID)
			_ = s.access.Usage.Release(ctx, reservation.ID)
			appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
			logger.Report(ctx, "voice start miswired: transaction manager missing", appErr, "conversationID", conv.ID)
			return nil, nil, appErr
		}
		txErr := s.access.Tx.Run(ctx, func(tx *gorm.DB) error {
			affected, err := s.conversations.WithTx(tx).SetSpeechStart(ctx, conv.ID, res.SessionID, maxDurationSec, raw)
			if err != nil {
				return err
			}
			if affected == 0 {
				return errStartRaceLost
			}
			return nil
		})
		if txErr != nil {
			// The engine session is never handed out on a failed cache
			// write; close it instead of leaving a live peer connection.
			s.endEngineSession(ctx, conv.ID, res.SessionID)
			_ = s.access.Usage.Release(ctx, reservation.ID)
			if errors.Is(txErr, errStartRaceLost) {
				return s.replayRaceWinner(ctx, conv)
			}
			appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
			logger.Report(ctx, "voice start settle failed", appErr, "conversationID", conv.ID, "reservationID", reservation.ID, "cause", txErr.Error())
			return nil, nil, appErr
		}
	} else {
		affected, err := s.conversations.SetSpeechStart(ctx, conv.ID, res.SessionID, maxDurationSec, raw)
		if err != nil {
			s.endEngineSession(ctx, conv.ID, res.SessionID)
			appErr := common.FromDBError(err, "conversation")
			logger.Report(ctx, "cache voice start failed", appErr, "conversationID", conv.ID)
			return nil, nil, appErr
		}
		if affected == 0 {
			// Another request won the conditional update: replay the
			// winner's cached start (unmetered paths hold nothing).
			s.endEngineSession(ctx, conv.ID, res.SessionID)
			return s.replayRaceWinner(ctx, conv)
		}
	}

	conv.SpeechSessionID = res.SessionID
	conv.SpeechStartResponse = raw
	slog.InfoContext(ctx, "conversation start provisioned", "conversationID", conv.ID, "engineSessionID", res.SessionID, "metered", reservation != nil)
	return conv, res.ICEConfig, nil
}

// reserveVoice holds both voice-start counters. It returns (nil, nil) when
// the hold is a committed replay — the caller re-reads and replays the
// cached ICE instead of calling the engine. Denials and live-hold (409s)
// come back as errors.
func (s *ConversationService) reserveVoice(ctx context.Context, p accessservices.Principal, conv *models.Conversation, action accessservices.Action, charges []accessservices.Charge) (*accessservices.Reservation, error) {
	reservation, err := s.access.Usage.Reserve(ctx, p, action, charges,
		"conversation:"+conv.ID, enums.UsageRefTypeConversation, conv.ID,
		common.VoiceLeaseTTL, time.Now().UTC(), s.access.Loc)
	if err != nil {
		// The Reserve contract: a committed replay returns
		// (Committed, nil); a live hold returns (InProgress, 409). Any
		// other error is a denial (429/403) or an outage (503) and
		// propagates untouched — a denied user must never see a session.
		return nil, err
	}
	if reservation == nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "voice reserve returned no reservation", appErr, "userID", p.UserID, "conversationID", conv.ID)
		return nil, appErr
	}
	switch reservation.Status {
	case accessservices.ReservationStatusCommitted:
		return nil, nil
	case accessservices.ReservationStatusInProgress:
		// "in_progress" is the wire code the meter returns for a live
		// hold; the caller maps it to 409.
		return nil, common.Conflict("a request for this item is already in progress").WithCode("in_progress")
	default:
		return reservation, nil
	}
}

// replayRaceWinner re-reads the conversation after losing the Start race
// (committed replay or affected==0) and returns the winner's cached ICE.
// A missing cache is a genuine race with nothing to replay: 409.
func (s *ConversationService) replayRaceWinner(ctx context.Context, conv *models.Conversation) (*models.Conversation, *responses.IceConfig, error) {
	refreshed, err := s.conversations.GetByID(ctx, conv.ID)
	if err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "recheck conversation start failed", appErr, "conversationID", conv.ID)
		return nil, nil, appErr
	}
	if cached, ok := decodeStartResponse(refreshed.SpeechStartResponse); ok {
		return refreshed, cached.ICEConfig, nil
	}
	return nil, nil, common.Conflict("conversation start raced")
}

// Offer proxies SDP/ICE to the engine and applies the state transition on POST.
func (s *ConversationService) Offer(ctx context.Context, userID, id, method string, body []byte, isAdmin bool) ([]byte, int, error) {
	conv, err := s.getOwned(ctx, userID, id)
	if err != nil {
		return nil, 0, err
	}
	if conv.Status == enums.ConversationStatusEnded || conv.Status == enums.ConversationStatusFailed {
		return nil, 0, common.Conflict("conversation is closed")
	}
	if conv.SpeechSessionID == "" {
		return nil, 0, common.Conflict("conversation not started")
	}

	respBody, status, err := s.voice.Offer(ctx, conv.SpeechSessionID, method, body)
	if err != nil {
		// A timeout may still have reached the engine. Close it; the
		// reservation is left for a retry/sweeper, but the peer connection
		// must not outlive the failed request.
		s.endEngineSession(ctx, conv.ID, conv.SpeechSessionID)
		logger.Report(ctx, "voice engine offer failed", err, "conversationID", conv.ID)
		return nil, 0, common.ServiceUnavailable("voice service unavailable")
	}

	// The engine forgot this session (dispatcher restart, pending TTL): the
	// cached start reply is poison. A pending conversation still holds its
	// charge (release it); a live committed charge is left untouched — the
	// user gets the error modal and may report, and an admin adds credits
	// manually if warranted. Both cleanup calls are idempotent and no-op in
	// the wrong state.
	if status == http.StatusNotFound {
		if _, err := s.conversations.ClearSpeechStart(ctx, conv.ID); err != nil {
			appErr := common.FromDBError(err, "conversation")
			logger.Report(ctx, "clear voice start failed", appErr, "conversationID", conv.ID)
			return nil, 0, appErr
		}
		if s.access != nil && s.access.Usage != nil {
			if rerr := s.access.Usage.ReleaseByBase(ctx, userID, voiceChargeBase(conv.ID)); rerr != nil {
				logger.Report(ctx, "release pending voice charge failed", rerr, "conversationID", conv.ID)
			}
		}
		appErr := common.Conflict("voice session expired")
		logger.Report(ctx, "voice session expired; start cache cleared", appErr, "conversationID", conv.ID)
		return nil, 0, appErr
	}

	if method != http.MethodPost {
		return respBody, status, nil
	}

	ok := status >= 200 && status < 300 && len(bytes.TrimSpace(respBody)) > 0
	if ok && conv.Status == enums.ConversationStatusPending {
		if err := s.confirmLive(ctx, userID, conv, isAdmin); err != nil {
			if errors.Is(err, errOfferRaceLost) {
				if rerr := s.reconcileOfferRace(ctx, conv); rerr != nil {
					s.endEngineSession(ctx, conv.ID, conv.SpeechSessionID)
					return nil, 0, rerr
				}
			} else {
				s.endEngineSession(ctx, conv.ID, conv.SpeechSessionID)
				return nil, 0, err
			}
		}
	} else if !ok && status == http.StatusConflict && conv.Status == enums.ConversationStatusPending {
		// The engine says a live session already exists while Go still sees
		// pending: a previous offer's commit transaction failed, or a
		// concurrent offer won. Reconcile to live and commit the hold; the
		// conditional status write makes this safe against the winner.
		if err := s.confirmLive(ctx, userID, conv, isAdmin); err != nil {
			if errors.Is(err, errOfferRaceLost) {
				if rerr := s.reconcileOfferRace(ctx, conv); rerr != nil {
					s.endEngineSession(ctx, conv.ID, conv.SpeechSessionID)
					return nil, 0, rerr
				}
			} else {
				s.endEngineSession(ctx, conv.ID, conv.SpeechSessionID)
				return nil, 0, err
			}
		}
	} else if !ok && conv.Status == enums.ConversationStatusPending {
		if s.failPending(ctx, userID, conv) {
			s.endEngineSession(ctx, conv.ID, conv.SpeechSessionID)
		}
	}

	if !ok {
		if status >= 200 && status < 300 {
			logger.Report(ctx, "voice engine returned an empty answer", errEmptyAnswer, "conversationID", conv.ID)
			return nil, 0, common.ServiceUnavailable("voice service unavailable")
		}
		return respBody, status, nil
	}
	return respBody, status, nil
}

// confirmLive commits the conversation's reserved voice charge in the same
// transaction as pending -> live. A conditional status write means only one
// offer can settle; the loser returns nil and leaves the winner's charge
// alone. A 409 reconcile reaches this path too: the engine already has the
// live session, so the hold must settle rather than expire into a free
// session.
func (s *ConversationService) confirmLive(ctx context.Context, userID string, conv *models.Conversation, isAdmin bool) error {
	if s.access == nil || s.access.Usage == nil || s.access.Tx == nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "voice offer settle miswired", appErr, "conversationID", conv.ID)
		return appErr
	}
	txErr := s.access.Tx.Run(ctx, func(tx *gorm.DB) error {
		affected, err := s.conversations.WithTx(tx).SetStatus(ctx, conv.ID, enums.ConversationStatusPending, enums.ConversationStatusLive)
		if err != nil {
			return err
		}
		if affected == 0 {
			return errOfferRaceLost
		}
		if isAdmin {
			return nil
		}
		if s.usageEvents == nil {
			return errOfferNoCharge
		}
		settled, err := s.access.Usage.CommitByBaseTx(ctx, tx, userID, voiceChargeBase(conv.ID))
		if err != nil {
			return err
		}
		if settled > 0 {
			return nil
		}
		// A duplicate 409/replay can find the row already committed. A live
		// conversation with neither a settlement nor a committed row is a
		// free session: fail closed and let the status write roll back.
		committed, err := s.usageEvents.WithTx(tx).HasCommitted(ctx, userID,
			[]string{voiceChargeBase(conv.ID) + ":" + string(enums.CounterKindAICredit)})
		if err != nil {
			return err
		}
		if !committed {
			return errOfferNoCharge
		}
		return nil
	})
	if errors.Is(txErr, errOfferRaceLost) {
		slog.InfoContext(ctx, "voice offer race lost; winner settles", "conversationID", conv.ID)
		return errOfferRaceLost
	}
	if errors.Is(txErr, errOfferNoCharge) {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "voice offer settled without a charge", appErr, "conversationID", conv.ID)
		return appErr
	}
	if txErr != nil {
		if errors.Is(txErr, repositories.ErrCounterDrift) {
			appErr := common.Internal()
			logger.Report(ctx, "counter drift during voice offer settle", appErr, "conversationID", conv.ID, "cause", txErr.Error())
			return appErr
		}
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "voice offer settle failed", appErr, "conversationID", conv.ID, "cause", txErr.Error())
		return appErr
	}
	slog.InfoContext(ctx, "voice session live and charged", "conversationID", conv.ID)
	return nil
}

// reconcileOfferRace distinguishes the two ways the pending -> live
// conditional write can lose: another offer made the conversation live (safe
// to return its SDP), or End/Finalize closed it (the engine session is an
// orphan; never hand its SDP to a client as if the conversation were live).
func (s *ConversationService) reconcileOfferRace(ctx context.Context, conv *models.Conversation) error {
	refreshed, err := s.conversations.GetByID(ctx, conv.ID)
	if err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "voice offer race recheck failed", appErr, "conversationID", conv.ID)
		return appErr
	}
	if refreshed.Status == enums.ConversationStatusLive {
		slog.InfoContext(ctx, "voice offer race won by a live settlement", "conversationID", conv.ID)
		return nil
	}
	appErr := common.Conflict("conversation is closed")
	logger.Report(ctx, "voice offer race lost to a closed conversation", appErr,
		"conversationID", conv.ID, "status", string(refreshed.Status))
	return appErr
}

// failPending marks a never-live offer failed and releases its hold in one
// transaction. Best-effort: the engine response is still the client's source
// of truth, and an expired hold is released by the sweeper anyway.
func (s *ConversationService) failPending(ctx context.Context, userID string, conv *models.Conversation) bool {
	if s.access == nil || s.access.Usage == nil || s.access.Tx == nil {
		return false
	}
	transitioned := false
	txErr := s.access.Tx.Run(ctx, func(tx *gorm.DB) error {
		affected, err := s.conversations.WithTx(tx).SetStatus(ctx, conv.ID, enums.ConversationStatusPending, enums.ConversationStatusFailed)
		if err != nil {
			return err
		}
		if affected == 0 {
			// Another offer made the conversation live; never release its hold.
			return nil
		}
		transitioned = true
		return s.access.Usage.ReleaseByBaseTx(ctx, tx, userID, voiceChargeBase(conv.ID))
	})
	if txErr != nil {
		if errors.Is(txErr, repositories.ErrCounterDrift) {
			logger.Report(ctx, "counter drift during voice offer release", common.Internal(), "conversationID", conv.ID, "cause", txErr.Error())
			return false
		}
		logger.Report(ctx, "voice offer release failed", common.ServiceUnavailable("policy unavailable"), "conversationID", conv.ID, "cause", txErr.Error())
		return false
	}
	return transitioned
}

// End closes a conversation; idempotent for terminal rows.
func (s *ConversationService) End(ctx context.Context, userID, id string) (*models.Conversation, error) {
	conv, err := s.getOwned(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.conversations.SetEnded(ctx, conv.ID, nil); err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "end conversation failed", appErr, "conversationID", conv.ID)
		return nil, appErr
	}
	if conv.Status != enums.ConversationStatusLive && s.access != nil && s.access.Usage != nil {
		if rerr := s.access.Usage.ReleaseByBase(ctx, userID, voiceChargeBase(conv.ID)); rerr != nil {
			logger.Report(ctx, "release pending charge on end failed", rerr, "conversationID", conv.ID)
		}
	}
	// End is the user's explicit leave. Close the engine peer connection now
	// instead of relying on the max-duration timer or the browser's
	// disconnect event.
	s.endEngineSession(ctx, conv.ID, conv.SpeechSessionID)
	updated, err := s.conversations.GetByID(ctx, conv.ID)
	if err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "get ended conversation failed", appErr, "conversationID", conv.ID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "conversation ended", "conversationID", conv.ID)
	return updated, nil
}

// Finalize records the engine-reported duration (internal callback).
// It is intentionally status-agnostic: the engine reports sessions it ran,
// which are live, or already ended by the user — either way the duration
// must land (first ended_at wins, first duration wins, per SetEnded).
func (s *ConversationService) Finalize(ctx context.Context, id string, durationSec int) error {
	if durationSec < 0 {
		return common.BadRequest("durationSec must be >= 0")
	}
	conv, err := s.conversations.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "finalize conversation lookup failed", appErr, "conversationID", id)
		return appErr
	}
	if conv.Status == enums.ConversationStatusPending && s.access != nil && s.access.Usage != nil {
		if rerr := s.access.Usage.ReleaseByBase(ctx, conv.UserID, voiceChargeBase(id)); rerr != nil {
			logger.Report(ctx, "release pending charge on finalize failed", rerr, "conversationID", id)
		}
	}
	// Zero turns at finalize is definitive: the engine posts its turn batch
	// (awaited) before this callback, so nothing can arrive later. Discard
	// the empty conversation instead of storing empty history.
	deleted, err := s.conversations.DeleteIfEmpty(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "finalize empty-check failed", appErr, "conversationID", id)
		return appErr
	}
	if deleted {
		slog.InfoContext(ctx, "empty conversation discarded", "conversationID", id)
		return nil
	}
	if _, err := s.conversations.SetEnded(ctx, id, &durationSec); err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "finalize conversation failed", appErr, "conversationID", id)
		return appErr
	}
	slog.InfoContext(ctx, "conversation finalized", "conversationID", id, "durationSec", durationSec)
	return nil
}

// IngestTurns stores the engine's finalize-time batch. Positions are made
// idempotent by the repository's ON CONFLICT DO NOTHING upsert, so a retried
// batch cannot duplicate turns.
func (s *ConversationService) IngestTurns(ctx context.Context, id string, req callbacks.IngestTurns) (int, error) {
	if len(req.Turns) == 0 {
		return 0, common.BadRequest("turns must not be empty")
	}
	if len(req.Turns) > common.MaxTurnsPerBatch {
		return 0, common.BadRequest("too many turns in one batch")
	}
	if _, err := s.conversations.GetByID(ctx, id); err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "ingest turns: conversation lookup failed", appErr, "conversationID", id)
		return 0, appErr
	}

	var turns []*models.ConversationTurn
	if err := utils.MapSlice(&turns, req.Turns); err != nil {
		logger.Report(ctx, "map ingest turns failed", err, "conversationID", id)
		return 0, common.Internal()
	}
	for _, turn := range turns {
		turn.ConversationID = id
	}

	stored, err := s.turns.UpsertTurns(ctx, id, turns)
	if err != nil {
		appErr := common.FromDBError(err, "conversation turn")
		logger.Report(ctx, "ingest turns failed", appErr, "conversationID", id)
		return 0, appErr
	}
	slog.InfoContext(ctx, "turns ingested", "conversationID", id, "received", len(turns), "stored", stored)
	return stored, nil
}

// Summarize generates the post-session summary on first view and stores it.
// A stored summary is returned without an LLM call unless regenerate is true,
// which explicitly replaces it. Live sessions are rejected (409); sessions
// with no learner turns store a deterministic default summary (all objectives
// missed) without calling the LLM. language steers the language of the recap
// prose; the stored summary records both that language and the prompt version
// that produced it so the UI can label and refresh stale content.
func (s *ConversationService) Summarize(ctx context.Context, userID, id, language string, regenerate bool) (*models.ConversationSummary, error) {
	languageName, ok := llm.ExplanationLanguage(language)
	if !ok {
		return nil, common.BadRequest("unsupported language")
	}
	conv, err := s.getOwned(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if !regenerate && len(conv.Summary) > 0 && string(conv.Summary) != "null" && string(conv.Summary) != "{}" {
		var existing models.ConversationSummary
		if err := json.Unmarshal(conv.Summary, &existing); err == nil {
			return &existing, nil
		}
	}
	if conv.Status != enums.ConversationStatusEnded && conv.Status != enums.ConversationStatusFailed {
		return nil, common.Conflict("conversation is not finished")
	}
	turns, err := s.turns.ListTurnsWithFeedback(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "conversation turn")
		logger.Report(ctx, "summarize turns load failed", appErr, "conversationID", id)
		return nil, appErr
	}
	var objs []models.ScenarioObjective
	_ = json.Unmarshal(conv.Objectives, &objs)
	userTurns := filterUserTurns(turns)
	var summary *models.ConversationSummary
	if len(userTurns) == 0 {
		summary = defaultSummary(objs, languageName)
	} else {
		transcript := joinUserTurns(userTurns, maxSummaryTranscriptChars)
		prompt := prompts.BuildSessionSummaryPrompt(objs, transcript, languageName)
		var out schemas.SessionSummaryLLM
		if err := s.llm.CompleteStructured(ctx, []llm.Message{{Role: "user", Content: prompt}}, &out, schemas.SessionSummaryName, schemas.SessionSummarySchema); err != nil {
			logger.Report(ctx, "session summary failed", err, "conversationID", id)
			return nil, common.ServiceUnavailable("summary unavailable")
		}
		summary, err = schemas.NormalizeSessionSummary(out, objs, transcript)
		if err != nil {
			logger.Report(ctx, "session summary rejected", err, "conversationID", id)
			return nil, common.ServiceUnavailable("summary unavailable")
		}
	}
	summary.Language = llm.LanguageKey(languageName)
	summary.PromptVersion = prompts.SessionSummaryPromptVersion
	raw, err := json.Marshal(summary)
	if err != nil {
		logger.Report(ctx, "encode summary failed", common.Internal(), "conversationID", id)
		return nil, common.Internal()
	}
	conv.Summary = raw
	if err := s.conversations.Update(ctx, conv); err != nil {
		appErr := common.FromDBError(err, "conversation")
		logger.Report(ctx, "store summary failed", appErr, "conversationID", id)
		return nil, appErr
	}
	slog.InfoContext(ctx, "session summarized", "conversationID", id, "turns", len(userTurns), "default", len(userTurns) == 0)
	return summary, nil
}

// defaultSummary builds the stored recap for a finished session with no
// learner turns (for example the learner left before answering the opener).
// It never calls the LLM: every objective is missed with no evidence, and
// the prose is fixed copy in the requested explanation language (Vietnamese
// or the English fallback).
func defaultSummary(objs []models.ScenarioObjective, languageName string) *models.ConversationSummary {
	takeaway := "You didn't speak in this session. Try greeting your partner and answering out loud to start the conversation."
	levelNote := "Not enough spoken data to estimate a level yet."
	if strings.EqualFold(languageName, "Vietnamese") {
		takeaway = "Bạn chưa nói trong buổi luyện này. Hãy thử chào đối tác và trả lời thành tiếng để bắt đầu cuộc trò chuyện nhé."
		levelNote = "Chưa đủ dữ liệu để đánh giá trình độ."
	}
	out := &models.ConversationSummary{
		Takeaways:  []string{takeaway},
		Objectives: make([]models.ObjectiveResult, 0, len(objs)),
		LevelNote:  levelNote,
	}
	for _, o := range objs {
		out.Objectives = append(out.Objectives, models.ObjectiveResult{ID: o.ID, Status: "missed"})
	}
	return out
}

// filterUserTurns keeps learner turns with text, in position order.
func filterUserTurns(turns []*models.ConversationTurn) []*models.ConversationTurn {
	var out []*models.ConversationTurn
	for _, t := range turns {
		if t.Role == enums.TurnRoleUser && strings.TrimSpace(t.Text) != "" {
			out = append(out, t)
		}
	}
	return out
}

// joinUserTurns concatenates learner turns, truncated at maxChars.
func joinUserTurns(turns []*models.ConversationTurn, maxChars int) string {
	var b strings.Builder
	for _, t := range turns {
		text := strings.TrimSpace(t.Text)
		if text == "" {
			continue
		}
		if b.Len()+len(text)+1 > maxChars {
			break
		}
		b.WriteString(text)
		b.WriteString("\n")
	}
	return b.String()
}

// learner resolves the onboarding profile into the engine's learner body. A
// missing profile never blocks a session: the engine falls back to the scenario
// CEFR / B1. Goals are mapped independently of the level.
func (s *ConversationService) learner(ctx context.Context, userID string) *voice.VoiceLearnerBody {
	if s.profiles == nil {
		return nil
	}
	profile, err := s.profiles.GetByUserID(ctx, userID)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Report(ctx, "learner profile read failed; using engine default", err, "userID", userID)
		}
		return nil
	}
	if profile == nil {
		return nil
	}
	var goals []string
	if err := utils.MapSlice(&goals, profile.Preferences.Goals); err != nil {
		logger.Report(ctx, "map learner goals failed", err, "userID", userID)
		return nil
	}
	out := &voice.VoiceLearnerBody{
		Level: profile.Preferences.Level.CEFR(),
		Goals: goals,
	}
	if out.Level == "" && len(out.Goals) == 0 {
		return nil
	}
	return out
}

// promptInputs resolves the conversation's scenario and persona for
// the session prompt. A missing scenario or persona is not fatal: log a
// warning and fall back to the engine's generic free-talk prompt, because a
// learner who clicked through should still be able to talk.
func (s *ConversationService) promptInputs(ctx context.Context, conv *models.Conversation) (*voice.VoicePersonaBody, *voice.VoiceScenarioBody, int) {
	if s.scenarios == nil {
		return nil, nil, 0
	}
	if conv.ScenarioID == nil || *conv.ScenarioID == "" {
		return nil, nil, 0
	}
	scenario, err := s.scenarios.GetByID(ctx, *conv.ScenarioID)
	if err != nil || scenario == nil {
		logger.Report(ctx, "resolve scenario failed", common.NotFound("scenario not found"), "scenarioID", *conv.ScenarioID)
		return nil, nil, 0
	}
	scenarioBody := voice.VoiceScenarioBody{
		Title:     scenario.Title,
		Objective: scenario.Objective,
		CEFRLevel: string(scenario.CEFRLevel),
	}
	if !scenarioDetailsEmpty(scenario.Details) {
		var details voice.VoiceScenarioDetails
		_ = utils.Map(&details, scenario.Details)
		scenarioBody.Details = &details
	}
	var objs []models.ScenarioObjective
	if len(conv.Objectives) > 0 {
		_ = json.Unmarshal(conv.Objectives, &objs)
	} else {
		_ = json.Unmarshal(scenario.Objectives, &objs)
	}
	for _, o := range objs {
		scenarioBody.Objectives = append(scenarioBody.Objectives, voice.VoiceObjectiveBody{ID: o.ID, Label: o.Label, Hint: o.Hint})
	}
	out := &scenarioBody
	if s.personas == nil {
		return nil, out, scenario.MaxDuration
	}
	if scenario.PersonaID == nil || *scenario.PersonaID == "" {
		return nil, out, scenario.MaxDuration
	}
	persona, err := s.personas.GetByID(ctx, *scenario.PersonaID)
	if err != nil || persona == nil {
		logger.Report(ctx, "resolve persona failed", common.NotFound("persona not found"), "personaID", *scenario.PersonaID)
		return nil, out, scenario.MaxDuration
	}
	var personaBody voice.VoicePersonaBody
	_ = utils.Map(&personaBody, persona)
	return &personaBody, out, scenario.MaxDuration
}

// effectiveMaxDuration resolves the per-session limit in seconds:
// roleplay -> scenario.MaxDuration * 60; free talk -> voice_settings minutes * 60;
// clamp to the configured hard cap. A missing scenario falls back to free talk.
func (s *ConversationService) effectiveMaxDuration(ctx context.Context, conv *models.Conversation, scenarioMin int) int {
	requested := 0
	if conv.ScenarioID != nil && *conv.ScenarioID != "" && scenarioMin > 0 {
		requested = scenarioMin * 60
	} else {
		requested = s.freeTalkMaxDurationMin(ctx) * 60
	}
	if requested <= 0 {
		requested = s.maxDuration
	}
	if s.maxDuration > 0 && requested > s.maxDuration {
		requested = s.maxDuration
	}
	if requested > common.MaxVoiceDurationSec {
		requested = common.MaxVoiceDurationSec
	}
	if requested <= 0 {
		requested = common.MaxVoiceDurationSec
	}
	return requested
}

// freeTalkMaxDurationMin reads the singleton; a missing/broken row never blocks
// a session and never 500s the user path.
func (s *ConversationService) freeTalkMaxDurationMin(ctx context.Context) int {
	if s.voiceSettings == nil {
		return common.DefaultFreeTalkDurationMin
	}
	setting, err := s.voiceSettings.Get(ctx)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Report(ctx, "voice settings read failed; using default", err)
		}
		return common.DefaultFreeTalkDurationMin
	}
	if setting == nil || setting.FreeTalkMaxDurationMin < 1 {
		return common.DefaultFreeTalkDurationMin
	}
	return setting.FreeTalkMaxDurationMin
}

func scenarioDetailsEmpty(d models.ScenarioDetail) bool {
	return d.Role == "" && d.InterlocutorRole == "" && d.GoalFormat == "" &&
		len(d.Context) == 0 && d.Opening.Label == "" && d.Opening.Text == "" && len(d.Vocab) == 0
}

func (s *ConversationService) getOwned(ctx context.Context, userID, id string) (*models.Conversation, error) {
	m, err := s.conversations.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "conversation")
		if appErr.Status >= http.StatusInternalServerError {
			logger.Report(ctx, "get conversation failed", appErr, "conversationID", id)
		}
		return nil, appErr
	}
	if appErr := common.RequireOwner(m.UserID, userID, "conversation"); appErr != nil {
		return nil, appErr
	}
	return m, nil
}

func decodeStartResponse(raw []byte) (*voice.StartResponse, bool) {
	var out voice.StartResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, false
	}
	if out.SessionID == "" {
		return nil, false
	}
	return &out, true
}
