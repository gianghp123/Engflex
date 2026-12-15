// Voice charging contract (spec §8.1): cached ICE replays free, engine
// failure releases, the winner of the SetSpeechStart race commits and the
// loser releases, every non-admin start meters, and AnalyzeTurn requires a
// committed (or grandfathered) session.
package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	llmmocks "engflex-api/internal/llm/mocks"
	accessservices "engflex-api/internal/modules/access/services"
	accessmocks "engflex-api/internal/modules/access/services/mocks"
	"engflex-api/internal/modules/conversations/dtos/responses"
	"engflex-api/internal/modules/conversations/services"
	"engflex-api/internal/voice"
	voicemocks "engflex-api/internal/voice/mocks"
)

// fakeVoice is a scriptable VoiceClient. It embeds the interface so only
// the methods a test exercises need overriding; any other engine call
// panics on the nil embedded value — an unexpected call fails loudly.
type fakeVoice struct {
	voice.VoiceClient
	start    *voice.StartResponse
	startErr error
	startReq **voice.StartRequest
	endErr   error
	ended    *[]string
}

func (f fakeVoice) Start(ctx context.Context, req voice.StartRequest) (*voice.StartResponse, error) {
	if f.startReq != nil {
		*f.startReq = &req
	}
	return f.start, f.startErr
}

func (f fakeVoice) End(ctx context.Context, engineSessionID string) error {
	if f.ended != nil {
		*f.ended = append(*f.ended, engineSessionID)
	}
	return f.endErr
}

func pendingConversation() *models.Conversation {
	return &models.Conversation{
		ID:     "00000000-0000-0000-0000-000000000101",
		UserID: "user_1",
		Mode:   enums.ConversationModeFreeTalk,
		Status: enums.ConversationStatusPending,
	}
}

func cachedStartResponse() datatypes.JSON {
	return datatypes.JSON([]byte(`{"sessionId":"engine-1","iceConfig":{"iceServers":[]}}`))
}

func engineStartResponse(sessionID string) *voice.StartResponse {
	return &voice.StartResponse{
		SessionID: sessionID,
		ICEConfig: &responses.IceConfig{IceServers: []responses.IceServer{{URLs: []string{"stun:x"}}}},
	}
}

func allowVoiceDecision() accessservices.Decision {
	return accessservices.Decision{Allow: true, Plan: enums.PlanKeyFree,
		Charges: []accessservices.Charge{
			{Counter: enums.CounterKindAICredit, Amount: 5},
		}}
}

func allowScenarioDecision() accessservices.Decision {
	return accessservices.Decision{Allow: true, Plan: enums.PlanKeyFree,
		Charges: []accessservices.Charge{
			{Counter: enums.CounterKindAICredit, Amount: 4},
		}}
}

func newAccessMocks(t *testing.T) (*accessmocks.MockPolicyDecider, *accessmocks.MockUsageMeter, *services.AccessDependencies) {
	t.Helper()
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)
	return policy, usage, &services.AccessDependencies{Policy: policy, Usage: usage, Tx: &trackingTx{}}
}

// trackingTx is a TransactionManager fake that counts runs: the atomicity
// tests assert the state write and its settlement share one Run, and that
// the repos joined it via WithTx.
type trackingTx struct{ runs int }

func (f *trackingTx) Run(ctx context.Context, fn func(*gorm.DB) error) error {
	f.runs++
	return fn(nil)
}

func expectVoicePrincipal(t *testing.T, policy *accessmocks.MockPolicyDecider) {
	t.Helper()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, nil).Once()
}

// expectStartCache wires the Start cache write: the conversation repo joins
// the tx and stores the engine session. Start must not settle the hold here;
// the hold stays reserved until Offer commits it on the live transition.
func expectStartCache(t *testing.T, conversations *repomocks.MockConversationRepository, sessionID string, rows int64) {
	t.Helper()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetSpeechStart(mock.Anything, "00000000-0000-0000-0000-000000000101", sessionID, mock.Anything, mock.Anything).Return(rows, nil).Once()
}

// meteredAccessBundle wires permissive but fully metered access mocks for
// tests that exercise Start without asserting the meter: Principal resolves
// a free user, Decide allows the standard voice charges, and Reserve holds.
// Settlement happens at Offer, so only by-base stubs are optional here.
// Maybe() keeps the stubs optional so tests that never start a session still
// pass AssertExpectations.
func meteredAccessBundle(t *testing.T) *services.AccessDependencies {
	t.Helper()
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)
	policy.EXPECT().Principal(mock.Anything, mock.Anything, mock.Anything).
		Return(accessservices.Principal{Plan: enums.PlanKeyFree}, nil).Maybe()
	policy.EXPECT().Decide(mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(allowVoiceDecision(), nil).Maybe()
	usage.EXPECT().Reserve(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-stub", Status: accessservices.ReservationStatusReserved}, nil).Maybe()
	usage.EXPECT().CommitByBaseTx(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(5, nil).Maybe()
	usage.EXPECT().ReleaseByBaseTx(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	usage.EXPECT().ReleaseByBase(mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	usage.EXPECT().Release(mock.Anything, mock.Anything).Return(nil).Maybe()
	refunds := accessmocks.NewMockCreditRefunder(t)
	refunds.EXPECT().Refund(mock.Anything, mock.Anything).Return(0, nil).Maybe()
	return &services.AccessDependencies{Policy: policy, Usage: usage, Refunds: refunds, Tx: &trackingTx{}}
}

func newTestService(t *testing.T, conversations *repomocks.MockConversationRepository, usage *repomocks.MockUsageEventRepository, engine voice.VoiceClient, deps *services.AccessDependencies) *services.ConversationService {
	t.Helper()
	profiles := repomocks.NewMockUserProfileRepository(t)
	profiles.EXPECT().GetByUserID(mock.Anything, mock.Anything).Return(nil, gorm.ErrRecordNotFound).Maybe()
	settings := repomocks.NewMockVoiceSettingRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(&models.VoiceSetting{ID: true, FreeTalkMaxDurationMin: 5}, nil).Maybe()
	return services.NewConversationServiceForTest(conversations, usage, engine, deps, profiles, settings)
}

func newOfferTestService(t *testing.T, conversations *repomocks.MockConversationRepository, engine voice.VoiceClient, deps *services.AccessDependencies) *services.ConversationService {
	t.Helper()
	return newOfferTestServiceWithEvents(t, conversations, repomocks.NewMockUsageEventRepository(t), engine, deps)
}

func newOfferTestServiceWithEvents(t *testing.T, conversations *repomocks.MockConversationRepository, events *repomocks.MockUsageEventRepository, engine voice.VoiceClient, deps *services.AccessDependencies) *services.ConversationService {
	t.Helper()
	return services.NewConversationServiceForTest(conversations, events, engine, deps,
		repomocks.NewMockUserProfileRepository(t), repomocks.NewMockVoiceSettingRepository(t))
}

func liveReadyConversation() *models.Conversation {
	conv := pendingConversation()
	conv.SpeechSessionID = "engine-1"
	return conv
}

func TestStartHoldsMeteredSession(t *testing.T) {
	policy, usage, deps := newAccessMocks(t)
	conv := pendingConversation()

	expectVoicePrincipal(t, policy)
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionFreeTalkStart).
		Return(allowVoiceDecision(), nil).Once()
	usage.EXPECT().Reserve(mock.Anything, accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 5}},
		"conversation:00000000-0000-0000-0000-000000000101", enums.UsageRefTypeConversation,
		"00000000-0000-0000-0000-000000000101", common.VoiceLeaseTTL, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-1", Status: accessservices.ReservationStatusReserved}, nil).Once()

	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(conv, nil).Once()
	expectStartCache(t, conversations, "engine-1", 1)

	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{
		start: engineStartResponse("engine-1"),
	}, deps)
	got, ice, err := svc.Start(context.Background(), "user_1", "00000000-0000-0000-0000-000000000101", false)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.NotNil(t, ice)
	usage.AssertNotCalled(t, "CommitTx", mock.Anything, mock.Anything, mock.Anything)
	usage.AssertNotCalled(t, "CommitByBaseTx", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	usage.AssertNotCalled(t, "Release", mock.Anything, mock.Anything)
}

func TestStartCachedNeverCharges(t *testing.T) {
	_, _, deps := newAccessMocks(t)
	conv := pendingConversation()
	conv.SpeechSessionID = "engine-1"
	conv.SpeechStartResponse = cachedStartResponse()

	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(conv, nil).Once()

	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{}, deps)
	_, ice, err := svc.Start(context.Background(), "user_1", "00000000-0000-0000-0000-000000000101", false)
	require.NoError(t, err)
	require.NotNil(t, ice, "cached ICE replays without touching the access services")
}

func TestStartDeniedByPolicy(t *testing.T) {
	policy, _, deps := newAccessMocks(t)
	conv := pendingConversation()
	expectVoicePrincipal(t, policy)
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionFreeTalkStart).
		Return(accessservices.Decision{Allow: false, Code: common.CodeInsufficientCredits, Plan: enums.PlanKeyFree}, nil).Once()

	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(conv, nil).Once()

	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{}, deps)
	_, _, err := svc.Start(context.Background(), "user_1", "00000000-0000-0000-0000-000000000101", false)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 429, appErr.Status)
	require.Equal(t, common.CodeInsufficientCredits, appErr.Code)
}

func TestStartEngineFailureReleases(t *testing.T) {
	policy, usage, deps := newAccessMocks(t)
	conv := pendingConversation()
	expectVoicePrincipal(t, policy)
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionFreeTalkStart).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKeyFree,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}}, nil).Once()
	usage.EXPECT().Reserve(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-9", Status: accessservices.ReservationStatusReserved}, nil).Once()
	usage.EXPECT().Release(mock.Anything, "res-9").Return(nil).Once()

	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(conv, nil).Once()

	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{startErr: errors.New("boom")}, deps)
	_, _, err := svc.Start(context.Background(), "user_1", "00000000-0000-0000-0000-000000000101", false)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 503, appErr.Status, "engine never started: released, not charged")
}

// TestStartCacheWriteFailureReleases pins the pre-settle guarantee: when the
// start row cannot be cached inside the settle tx, the hold is released and
// the request fails closed (503) — the user is never charged for a session
// that was not recorded.
func TestStartCacheWriteFailureReleases(t *testing.T) {
	policy, usage, deps := newAccessMocks(t)
	conv := pendingConversation()
	expectVoicePrincipal(t, policy)
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionFreeTalkStart).
		Return(allowVoiceDecision(), nil).Once()
	usage.EXPECT().Reserve(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-cache", Status: accessservices.ReservationStatusReserved}, nil).Once()
	usage.EXPECT().Release(mock.Anything, "res-cache").Return(nil).Once()
	// No CommitByBaseTx expectation: mockery fails the test if Start settles.

	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(conv, nil).Once()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetSpeechStart(mock.Anything, "00000000-0000-0000-0000-000000000101", "engine-1", mock.Anything, mock.Anything).
		Return(int64(0), errors.New("boom")).Once()

	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{
		start: engineStartResponse("engine-1"),
	}, deps)
	_, _, err := svc.Start(context.Background(), "user_1", "00000000-0000-0000-0000-000000000101", false)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 503, appErr.Status)
	require.Equal(t, common.CodePolicyUnavailable, appErr.Code)
}

func TestStartRaceLoserReleasesReservation(t *testing.T) {
	policy, usage, deps := newAccessMocks(t)
	conv := pendingConversation()
	expectVoicePrincipal(t, policy)
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionFreeTalkStart).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKeyFree,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}}, nil).Once()
	usage.EXPECT().Reserve(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-race", Status: accessservices.ReservationStatusReserved}, nil).Once()
	usage.EXPECT().Release(mock.Anything, "res-race").Return(nil).Once()

	raced := pendingConversation()
	raced.SpeechSessionID = "engine-winner"
	raced.SpeechStartResponse = cachedStartResponse()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(conv, nil).Once()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetSpeechStart(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(int64(0), nil).Once()
	conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(raced, nil).Once()

	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{
		start: engineStartResponse("engine-loser"),
	}, deps)
	_, ice, err := svc.Start(context.Background(), "user_1", "00000000-0000-0000-0000-000000000101", false)
	require.NoError(t, err, "the loser replays the winner's cached ICE")
	require.NotNil(t, ice)
}

func TestStartInProgressReplayReturns409(t *testing.T) {
	policy, usage, deps := newAccessMocks(t)
	conv := pendingConversation()
	expectVoicePrincipal(t, policy)
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionFreeTalkStart).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKeyFree,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}}, nil).Once()
	usage.EXPECT().Reserve(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(nil, common.Conflict("a request for this item is already in progress").
			WithCode("in_progress")).Once()

	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(conv, nil).Once()

	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{}, deps)
	_, _, err := svc.Start(context.Background(), "user_1", "00000000-0000-0000-0000-000000000101", false)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 409, appErr.Status)
	require.Equal(t, "in_progress", appErr.Code)
}

// TestStartCommittedReplayReplaysCache pins the Reserve-contract branch the
// brief sketch omits: an all-committed replay returns (Committed, nil), so
// Start must re-read and replay the cached ICE without calling the engine.
func TestStartCommittedReplayReplaysCache(t *testing.T) {
	policy, usage, deps := newAccessMocks(t)
	conv := pendingConversation()
	expectVoicePrincipal(t, policy)
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionFreeTalkStart).
		Return(allowVoiceDecision(), nil).Once()
	usage.EXPECT().Reserve(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-old", Status: accessservices.ReservationStatusCommitted}, nil).Once()

	winner := pendingConversation()
	winner.SpeechSessionID = "engine-1"
	winner.SpeechStartResponse = cachedStartResponse()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(conv, nil).Once()
	conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(winner, nil).Once()

	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{
		startErr: errors.New("engine must not be called on a committed replay"),
	}, deps)
	got, ice, err := svc.Start(context.Background(), "user_1", "00000000-0000-0000-0000-000000000101", false)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "engine-1", got.SpeechSessionID)
	require.NotNil(t, ice)
}

func voiceChargingTurn() *models.ConversationTurn {
	return &models.ConversationTurn{
		ID: "33333333-3333-3333-3333-333333333333", ConversationID: "00000000-0000-0000-0000-000000000101",
		Position: 1, Role: enums.TurnRoleUser, Text: "I go yesterday.",
	}
}

// TestAnalyzeTurnEnforcement pins the AnalyzeTurn guard: the committed
// ai_credit event (or a grandfathered speech session) analyzes; an unpaid
// conversation is 403; a store failure is 503.
func TestAnalyzeTurnEnforcement(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	good := `{"corrected":"I went yesterday.","spans":[],"relevance":{"status":"relevant","reason":null},"alternatives":{"language":null,"contextual":null},"tip":"past tense"}`

	tests := []struct {
		name        string
		speech      string // SpeechSessionID on the owned conversation
		aiCredit    bool
		commitErr   error
		wantStatus  int
		wantCode    string
		expectUsage bool
	}{
		{name: "committed credit analyzes", aiCredit: true, expectUsage: true},
		{name: "grandfathered speech session analyzes without an event", speech: "engine-1", expectUsage: true},
		{name: "missing credit commit returns session_required", wantStatus: 403, wantCode: common.CodeSessionRequired, expectUsage: true},
		{name: "usage check failure is 503", commitErr: errors.New("boom"), wantStatus: 503, wantCode: common.CodePolicyUnavailable, expectUsage: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy := accessmocks.NewMockPolicyDecider(t)
			usage := accessmocks.NewMockUsageMeter(t)
			deps := &services.AccessDependencies{Policy: policy, Usage: usage}

			conversations := repomocks.NewMockConversationRepository(t)
			conversations.EXPECT().GetByID(mock.Anything, convID).Return(&models.Conversation{
				ID: convID, UserID: "user_1", Status: enums.ConversationStatusPending,
				SpeechSessionID: tt.speech,
			}, nil).Once()

			usageEvents := repomocks.NewMockUsageEventRepository(t)
			if tt.expectUsage {
				usageEvents.EXPECT().HasCommitted(mock.Anything, "user_1", []string{
					"conversation:" + convID + ":ai_credit",
				}).Return(tt.aiCredit, tt.commitErr).Once()
			}

			turns := repomocks.NewMockConversationTurnRepository(t)
			feedbacks := repomocks.NewMockFeedbackRepository(t)
			client := llmmocks.NewMockLLMClient(t)
			if tt.wantStatus == 0 {
				turns.EXPECT().GetTurnByPosition(mock.Anything, convID, 1).Return(voiceChargingTurn(), nil).Once()
				turns.EXPECT().ListTurns(mock.Anything, convID).Return([]*models.ConversationTurn{voiceChargingTurn()}, nil).Once()
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Run(fillFeedback(t, good)).Return(nil).Once()
				feedbacks.EXPECT().GetByTurnID(mock.Anything, voiceChargingTurn().ID).
					Return(nil, gorm.ErrRecordNotFound).Once()
				feedbacks.EXPECT().Upsert(mock.Anything, mock.Anything).Return(nil).Once()
			}

			svc := services.NewConversationService(conversations, turns, voicemocks.NewMockVoiceClient(t),
				voicemocks.NewMockPronounceEngine(t), client, 300, feedbacks,
				repomocks.NewMockScenarioRepository(t), repomocks.NewMockPersonaRepository(t),
				repomocks.NewMockUserProfileRepository(t), repomocks.NewMockVoiceSettingRepository(t),
				usageEvents, deps)

			got, err := svc.AnalyzeTurn(context.Background(), "user_1", convID, 1, "")
			if tt.wantStatus != 0 {
				appErr := &common.AppError{}
				require.ErrorAs(t, err, &appErr)
				require.Equal(t, tt.wantStatus, appErr.Status)
				require.Equal(t, tt.wantCode, appErr.Code)
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
		})
	}
}

func TestStartScenarioPromptPayload(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	const personaID = "00000000-0000-0000-0000-000000000202"
	const scenarioID = "00000000-0000-0000-0000-000000000303"
	conv := &models.Conversation{ID: convID, UserID: "user_1", Mode: enums.ConversationModeRoleplay, Status: enums.ConversationStatusPending, ScenarioID: ptr(scenarioID)}
	scenario := &models.Scenario{
		ID: scenarioID, PersonaID: ptr(personaID), Title: "Coffee", Objective: "Order a drink.",
		CEFRLevel: enums.ScenarioDifficultyB2, MaxDuration: 8,
		Details: models.ScenarioDetail{
			Role: "Customer", InterlocutorRole: "Barista", GoalFormat: "4-6 turns",
			Context: []string{"At the cafe."}, Opening: models.DetailOpening{Label: "Maya", Text: "Hi there!"},
			Vocab: []string{"to go"},
		},
	}
	persona := &models.Persona{ID: personaID, Name: "Maya", RoleTitle: "Barista", Gender: enums.GenderFemale}
	profiles := repomocks.NewMockUserProfileRepository(t)
	profiles.EXPECT().GetByUserID(mock.Anything, mock.Anything).Return(nil, gorm.ErrRecordNotFound).Maybe()
	settings := repomocks.NewMockVoiceSettingRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(&models.VoiceSetting{ID: true, FreeTalkMaxDurationMin: 5}, nil).Maybe()
	scenarios := repomocks.NewMockScenarioRepository(t)
	scenarios.EXPECT().GetByID(mock.Anything, scenarioID).Return(scenario, nil).Once()
	personas := repomocks.NewMockPersonaRepository(t)
	personas.EXPECT().GetByID(mock.Anything, personaID).Return(persona, nil).Once()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetSpeechStart(mock.Anything, convID, "engine-1", 480, mock.Anything).Return(int64(1), nil).Once()
	var got *voice.StartRequest
	engine := fakeVoice{start: engineStartResponse("engine-1"), startReq: &got}
	svc := services.NewConversationService(
		conversations, repomocks.NewMockConversationTurnRepository(t), engine,
		voicemocks.NewMockPronounceEngine(t), llmmocks.NewMockLLMClient(t), common.MaxVoiceDurationSec,
		repomocks.NewMockFeedbackRepository(t), scenarios, personas, profiles, settings,
		repomocks.NewMockUsageEventRepository(t), meteredAccessBundle(t),
	)
	_, _, err := svc.Start(context.Background(), "user_1", convID, false)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, 480, got.Body.MaxDuration)
	require.NotNil(t, got.Body.Scenario)
	require.NotNil(t, got.Body.Scenario.Details)
	assert.Equal(t, "Barista", got.Body.Scenario.Details.InterlocutorRole)
	assert.Equal(t, "Hi there!", got.Body.Scenario.Details.Opening.Text)
	assert.Equal(t, []string{"to go"}, got.Body.Scenario.Details.Vocab)
	assert.Equal(t, 480, conv.MaxDurationSec)
}

func ptr[T any](v T) *T { return &v }

// Admin bypass on the paid voice path (spec §5.5): after Principal reports
// an admin, a denial-shaped Decide is ignored and no hold is ever reserved
// or committed — the engine still provisions. A free user with the same
// denial keeps the 429.
func TestStartAdminBypassSkipsMetering(t *testing.T) {
	tests := []struct {
		name       string
		isAdmin    bool
		principal  accessservices.Principal
		wantStatus int
	}{
		{
			name:       "admin succeeds despite a denial-shaped decide",
			isAdmin:    true,
			principal:  accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyAdmin, IsAdmin: true},
			wantStatus: 0,
		},
		{
			name:       "free user with the same denial is still denied",
			isAdmin:    false,
			principal:  accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree},
			wantStatus: 429,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy, usage, deps := newAccessMocks(t)
			conv := pendingConversation()
			policy.EXPECT().Principal(mock.Anything, "user_1", tt.isAdmin).
				Return(tt.principal, nil).Once()
			if !tt.principal.IsAdmin {
				policy.EXPECT().Decide(mock.Anything, "user_1", tt.isAdmin, accessservices.ActionFreeTalkStart).
					Return(accessservices.Decision{Allow: false, Code: common.CodeInsufficientCredits, Plan: enums.PlanKeyFree}, nil).Once()
			} else {
				policy.EXPECT().Decide(mock.Anything, "user_1", tt.isAdmin, accessservices.ActionFreeTalkStart).
					Return(accessservices.Decision{Allow: false, Code: common.CodeInsufficientCredits, Plan: enums.PlanKeyAdmin}, nil).Once()
			}

			conversations := repomocks.NewMockConversationRepository(t)
			conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(conv, nil).Once()
			if tt.wantStatus == 0 {
				conversations.EXPECT().SetSpeechStart(mock.Anything, "00000000-0000-0000-0000-000000000101", "engine-admin", mock.Anything, mock.Anything).
					Return(int64(1), nil).Once()
			}

			svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{
				start: engineStartResponse("engine-admin"),
			}, deps)
			got, ice, err := svc.Start(context.Background(), "user_1", "00000000-0000-0000-0000-000000000101", tt.isAdmin)
			if tt.wantStatus != 0 {
				appErr := &common.AppError{}
				require.ErrorAs(t, err, &appErr)
				require.Equal(t, tt.wantStatus, appErr.Status)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
			require.NotNil(t, ice)
			usage.AssertNotCalled(t, "Reserve", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			usage.AssertNotCalled(t, "CommitByBaseTx", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

// Enforcement never falls back to unmetered: a Principal or Decide store
// error fails the start closed (503) instead of provisioning a session.
func TestStartFailsClosedOnStoreErrors(t *testing.T) {
	unavailable := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
	tests := []struct {
		name  string
		setup func(*accessmocks.MockPolicyDecider)
	}{
		{
			name: "principal store error fails closed",
			setup: func(policy *accessmocks.MockPolicyDecider) {
				policy.EXPECT().Principal(mock.Anything, "user_1", false).
					Return(accessservices.Principal{}, unavailable).Once()
			},
		},
		{
			name: "decide store error fails closed",
			setup: func(policy *accessmocks.MockPolicyDecider) {
				policy.EXPECT().Principal(mock.Anything, "user_1", false).
					Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, nil).Once()
				policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionFreeTalkStart).
					Return(accessservices.Decision{}, unavailable).Once()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy, usage, deps := newAccessMocks(t)
			conv := pendingConversation()
			tt.setup(policy)

			conversations := repomocks.NewMockConversationRepository(t)
			conversations.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000101").Return(conv, nil).Once()

			svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{
				startErr: errors.New("engine must not be called when the policy store fails"),
			}, deps)
			_, ice, err := svc.Start(context.Background(), "user_1", "00000000-0000-0000-0000-000000000101", false)
			appErr := &common.AppError{}
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, 503, appErr.Status)
			require.Equal(t, common.CodePolicyUnavailable, appErr.Code)
			require.Nil(t, ice)
			usage.AssertNotCalled(t, "Reserve", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestOfferLiveCommitsHold(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	tests := []struct {
		name         string
		rows         int64
		settled      int
		commitErr    error
		secondStatus enums.ConversationStatus
		wantStatus   int
		wantErr      bool
		wantCommit   bool
		wantEvents   bool
		committed    bool
		wantEnd      bool
	}{
		{name: "live transition commits", rows: 1, settled: 5, wantStatus: 200, wantCommit: true},
		{name: "race lost to a live winner", rows: 0, secondStatus: enums.ConversationStatusLive, wantStatus: 200},
		{name: "race lost to end returns 409 and stops the engine", rows: 0, secondStatus: enums.ConversationStatusEnded, wantStatus: 409, wantErr: true, wantEnd: true},
		{name: "commit failure surfaces 503 and stops the engine", rows: 1, commitErr: errors.New("meter down"), wantStatus: 503, wantErr: true, wantCommit: true, wantEnd: true},
		{name: "counter drift surfaces 500 and stops the engine", rows: 1, commitErr: repositories.ErrCounterDrift, wantStatus: 500, wantErr: true, wantCommit: true, wantEnd: true},
		{name: "already committed replay passes", rows: 1, wantStatus: 200, wantCommit: true, wantEvents: true, committed: true},
		{name: "live without a charge fails closed and stops the engine", rows: 1, wantStatus: 503, wantErr: true, wantCommit: true, wantEvents: true, wantEnd: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, usage, deps := newAccessMocks(t)
			conv := liveReadyConversation()
			events := repomocks.NewMockUsageEventRepository(t)
			conversations := repomocks.NewMockConversationRepository(t)
			conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
			conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
			conversations.EXPECT().SetStatus(mock.Anything, convID, enums.ConversationStatusPending, enums.ConversationStatusLive).
				Return(tt.rows, nil).Once()
			if tt.wantCommit {
				usage.EXPECT().CommitByBaseTx(mock.Anything, mock.Anything, "user_1", "conversation:"+convID).
					Return(tt.settled, tt.commitErr).Once()
			}
			if tt.wantEvents {
				events.EXPECT().WithTx(mock.Anything).Return(events).Once()
				events.EXPECT().HasCommitted(mock.Anything, "user_1", []string{"conversation:" + convID + ":ai_credit"}).
					Return(tt.committed, nil).Once()
			}
			if tt.secondStatus != "" {
				refreshed := liveReadyConversation()
				refreshed.Status = tt.secondStatus
				conversations.EXPECT().GetByID(mock.Anything, convID).Return(refreshed, nil).Once()
			}
			engine := voicemocks.NewMockVoiceClient(t)
			if tt.wantEnd {
				engine.EXPECT().End(mock.Anything, "engine-1").Return(nil).Once()
			} else {
				engine.EXPECT().End(mock.Anything, mock.Anything).Return(nil).Maybe()
			}
			engine.EXPECT().Offer(mock.Anything, "engine-1", "POST", mock.Anything).
				Return([]byte(`{"sdp":"answer"}`), 200, nil).Once()
			svc := newOfferTestServiceWithEvents(t, conversations, events, engine, deps)
			_, status, err := svc.Offer(context.Background(), "user_1", convID, "POST", []byte(`{}`), false)
			if tt.wantErr {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantStatus, status)
		})
	}
}

func TestOfferPreLiveFailureReleasesHold(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	tests := []struct {
		name       string
		status     int
		body       string
		rows       int64
		wantErr    bool
		wantStatus int
	}{
		{name: "engine 500 marks failed and releases", status: 500, body: `{"detail":"boom"}`, rows: 1, wantStatus: 500},
		{name: "engine 400 marks failed and releases", status: 400, body: `{"detail":"bad"}`, rows: 1, wantStatus: 400},
		{name: "race lost does not release", status: 500, body: `{"detail":"boom"}`, rows: 0, wantStatus: 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, usage, deps := newAccessMocks(t)
			conv := liveReadyConversation()
			conversations := repomocks.NewMockConversationRepository(t)
			conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
			conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
			conversations.EXPECT().SetStatus(mock.Anything, convID, enums.ConversationStatusPending, enums.ConversationStatusFailed).
				Return(tt.rows, nil).Once()
			if tt.rows == 1 {
				usage.EXPECT().ReleaseByBaseTx(mock.Anything, mock.Anything, "user_1", "conversation:"+convID).
					Return(nil).Once()
			}
			engine := voicemocks.NewMockVoiceClient(t)
			if tt.rows == 1 {
				engine.EXPECT().End(mock.Anything, "engine-1").Return(nil).Once()
			} else {
				engine.EXPECT().End(mock.Anything, mock.Anything).Return(nil).Maybe()
			}
			engine.EXPECT().Offer(mock.Anything, "engine-1", "POST", mock.Anything).
				Return([]byte(tt.body), tt.status, nil).Once()
			svc := newOfferTestService(t, conversations, engine, deps)
			_, gotStatus, err := svc.Offer(context.Background(), "user_1", convID, "POST", []byte(`{}`), false)
			require.NoError(t, err)
			require.Equal(t, tt.wantStatus, gotStatus)
		})
	}
}

func TestOfferPending409ReconcilesLiveAndCommits(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	_, usage, deps := newAccessMocks(t)
	conv := liveReadyConversation()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetStatus(mock.Anything, convID, enums.ConversationStatusPending, enums.ConversationStatusLive).
		Return(int64(1), nil).Once()
	usage.EXPECT().CommitByBaseTx(mock.Anything, mock.Anything, "user_1", "conversation:"+convID).
		Return(5, nil).Once()
	engine := voicemocks.NewMockVoiceClient(t)
	engine.EXPECT().End(mock.Anything, mock.Anything).Return(nil).Maybe()
	engine.EXPECT().Offer(mock.Anything, "engine-1", "POST", mock.Anything).
		Return([]byte(`{"detail":"session already live"}`), 409, nil).Once()
	svc := newOfferTestService(t, conversations, engine, deps)
	_, status, err := svc.Offer(context.Background(), "user_1", convID, "POST", []byte(`{}`), false)
	require.NoError(t, err)
	require.Equal(t, 409, status)
}

// The dead-engine clear path releases a pending hold and refunds a committed
// session (spec §8.1): the engine forgot the session, so the unsettled hold
// is released and any settled charge is returned best-effort. The client
// still gets the 409 retry; neither cleanup failure masks the retry signal.
func TestOfferEngine404CleansUpBothLedgerStates(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	tests := []struct {
		name       string
		status     enums.ConversationStatus
		refunded   int
		releaseErr error
		refundErr  error
	}{
		{name: "pending releases the hold", status: enums.ConversationStatusPending},
		{name: "live refunds the committed charge", status: enums.ConversationStatusLive, refunded: 5},
		{name: "cleanup failures do not mask the retry", status: enums.ConversationStatusLive, refunded: 5,
			releaseErr: errors.New("release down"), refundErr: errors.New("refund down")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, usage, deps := newAccessMocks(t)
			refunds := accessmocks.NewMockCreditRefunder(t)
			deps.Refunds = refunds
			// Both calls are idempotent and no-op in the wrong state; calling
			// both makes the 404 cleanup robust to a status/ledger mismatch.
			usage.EXPECT().ReleaseByBase(mock.Anything, "user_1", "conversation:"+convID).
				Return(tt.releaseErr).Once()
			refunds.EXPECT().Refund(mock.Anything, mock.MatchedBy(func(in accessservices.RefundInput) bool {
				return in.Source == enums.CreditRefundSourceEngineLoss && in.UserID == "user_1" &&
					in.LedgerRef == convID && in.ConversationID == convID
			})).Return(tt.refunded, tt.refundErr).Once()

			conversations := repomocks.NewMockConversationRepository(t)
			conversations.EXPECT().GetByID(mock.Anything, convID).Return(&models.Conversation{
				ID: convID, UserID: "user_1", Status: tt.status,
				SpeechSessionID: "eng-dead",
			}, nil).Once()
			conversations.EXPECT().ClearSpeechStart(mock.Anything, convID).Return(int64(1), nil).Once()

			engine := voicemocks.NewMockVoiceClient(t)
			engine.EXPECT().End(mock.Anything, mock.Anything).Return(nil).Maybe()
			engine.EXPECT().Offer(mock.Anything, "eng-dead", "POST", mock.Anything).
				Return([]byte(`{"detail":"unknown or expired session"}`), 404, nil).Once()

			svc := newOfferTestService(t, conversations, engine, deps)
			_, _, err := svc.Offer(context.Background(), "user_1", convID, "POST", []byte(`{}`), false)
			requireAppError(t, err, http.StatusConflict)
		})
	}
}

func TestEndReleasesPendingHold(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	_, usage, deps := newAccessMocks(t)
	conv := pendingConversation()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Twice()
	conversations.EXPECT().SetEnded(mock.Anything, convID, (*int)(nil)).Return(int64(1), nil).Once()
	usage.EXPECT().ReleaseByBase(mock.Anything, "user_1", "conversation:"+convID).Return(nil).Once()
	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{}, deps)
	_, err := svc.End(context.Background(), "user_1", convID)
	require.NoError(t, err)
}

func TestEndKeepsCommittedCharge(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	_, usage, deps := newAccessMocks(t)
	conv := pendingConversation()
	conv.Status = enums.ConversationStatusLive
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Twice()
	conversations.EXPECT().SetEnded(mock.Anything, convID, (*int)(nil)).Return(int64(1), nil).Once()
	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{}, deps)
	_, err := svc.End(context.Background(), "user_1", convID)
	require.NoError(t, err)
	usage.AssertNotCalled(t, "ReleaseByBase", mock.Anything, mock.Anything, mock.Anything)
}

func TestEndStopsEngineSession(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	_, _, deps := newAccessMocks(t)
	conv := pendingConversation()
	conv.Status = enums.ConversationStatusLive
	conv.SpeechSessionID = "engine-1"
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Twice()
	conversations.EXPECT().SetEnded(mock.Anything, convID, (*int)(nil)).Return(int64(1), nil).Once()
	var ended []string
	svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t),
		fakeVoice{ended: &ended}, deps)
	_, err := svc.End(context.Background(), "user_1", convID)
	require.NoError(t, err)
	require.Equal(t, []string{"engine-1"}, ended)
}

func TestFinalizeReleasesPendingHold(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	tests := []struct {
		name        string
		status      enums.ConversationStatus
		deleted     bool
		wantSet     bool
		wantRelease bool
	}{
		{name: "pending non-empty releases and records duration", status: enums.ConversationStatusPending, wantSet: true, wantRelease: true},
		{name: "pending empty releases and is discarded", status: enums.ConversationStatusPending, deleted: true, wantRelease: true},
		{name: "live keeps the committed charge", status: enums.ConversationStatusLive, wantSet: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, usage, deps := newAccessMocks(t)
			conv := &models.Conversation{ID: convID, UserID: "user_1", Status: tt.status}
			conversations := repomocks.NewMockConversationRepository(t)
			conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
			conversations.EXPECT().DeleteIfEmpty(mock.Anything, convID).Return(tt.deleted, nil).Once()
			if tt.wantRelease {
				usage.EXPECT().ReleaseByBase(mock.Anything, "user_1", "conversation:"+convID).Return(nil).Once()
			}
			if tt.wantSet {
				conversations.EXPECT().SetEnded(mock.Anything, convID, mock.Anything).Return(int64(1), nil).Once()
			}
			svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t), fakeVoice{}, deps)
			require.NoError(t, svc.Finalize(context.Background(), convID, 60))
		})
	}
}

func TestStartSendsLearnerLevelAndGoals(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	conv := pendingConversation()
	profiles := repomocks.NewMockUserProfileRepository(t)
	profiles.EXPECT().GetByUserID(mock.Anything, "user_1").Return(&models.UserProfile{
		UserID: "user_1",
		Preferences: models.Preferences{
			Level: enums.LevelIntermediate,
			Goals: []enums.Goal{enums.GoalTravel, enums.GoalWork},
		},
	}, nil).Once()
	settings := repomocks.NewMockVoiceSettingRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(&models.VoiceSetting{ID: true, FreeTalkMaxDurationMin: 5}, nil).Maybe()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetSpeechStart(mock.Anything, convID, "engine-1", mock.Anything, mock.Anything).Return(int64(1), nil).Once()
	var got *voice.StartRequest
	engine := fakeVoice{start: engineStartResponse("engine-1"), startReq: &got}
	svc := services.NewConversationService(
		conversations, repomocks.NewMockConversationTurnRepository(t), engine,
		voicemocks.NewMockPronounceEngine(t), llmmocks.NewMockLLMClient(t), common.MaxVoiceDurationSec,
		repomocks.NewMockFeedbackRepository(t), repomocks.NewMockScenarioRepository(t),
		repomocks.NewMockPersonaRepository(t), profiles, settings,
		repomocks.NewMockUsageEventRepository(t), meteredAccessBundle(t),
	)
	_, _, err := svc.Start(context.Background(), "user_1", convID, false)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.NotNil(t, got.Body.Learner)
	assert.Equal(t, "B1", got.Body.Learner.Level)
	assert.Equal(t, []string{"travel", "work"}, got.Body.Learner.Goals)
}

func TestStartWithoutProfileStillStarts(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	conv := pendingConversation()
	profiles := repomocks.NewMockUserProfileRepository(t)
	profiles.EXPECT().GetByUserID(mock.Anything, "user_1").Return(nil, gorm.ErrRecordNotFound).Once()
	settings := repomocks.NewMockVoiceSettingRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(&models.VoiceSetting{ID: true, FreeTalkMaxDurationMin: 5}, nil).Maybe()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetSpeechStart(mock.Anything, convID, "engine-1", mock.Anything, mock.Anything).Return(int64(1), nil).Once()
	var got *voice.StartRequest
	engine := fakeVoice{start: engineStartResponse("engine-1"), startReq: &got}
	svc := services.NewConversationService(
		conversations, repomocks.NewMockConversationTurnRepository(t), engine,
		voicemocks.NewMockPronounceEngine(t), llmmocks.NewMockLLMClient(t), common.MaxVoiceDurationSec,
		repomocks.NewMockFeedbackRepository(t), repomocks.NewMockScenarioRepository(t),
		repomocks.NewMockPersonaRepository(t), profiles, settings,
		repomocks.NewMockUsageEventRepository(t), meteredAccessBundle(t),
	)
	_, _, err := svc.Start(context.Background(), "user_1", convID, false)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Nil(t, got.Body.Learner)
}

func TestStartFreeTalkUsesConfiguredDuration(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	conv := pendingConversation()
	profiles := repomocks.NewMockUserProfileRepository(t)
	profiles.EXPECT().GetByUserID(mock.Anything, "user_1").Return(nil, gorm.ErrRecordNotFound).Maybe()
	settings := repomocks.NewMockVoiceSettingRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(&models.VoiceSetting{ID: true, FreeTalkMaxDurationMin: 7}, nil).Once()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetSpeechStart(mock.Anything, convID, "engine-1", 420, mock.Anything).Return(int64(1), nil).Once()
	var got *voice.StartRequest
	engine := fakeVoice{start: engineStartResponse("engine-1"), startReq: &got}
	svc := services.NewConversationService(
		conversations, repomocks.NewMockConversationTurnRepository(t), engine,
		voicemocks.NewMockPronounceEngine(t), llmmocks.NewMockLLMClient(t), common.MaxVoiceDurationSec,
		repomocks.NewMockFeedbackRepository(t), repomocks.NewMockScenarioRepository(t),
		repomocks.NewMockPersonaRepository(t), profiles, settings,
		repomocks.NewMockUsageEventRepository(t), meteredAccessBundle(t),
	)
	_, _, err := svc.Start(context.Background(), "user_1", convID, false)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, 420, got.Body.MaxDuration)
	assert.Equal(t, 420, conv.MaxDurationSec)
}

func TestStartMissingVoiceSettingsUsesDefault(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	conv := pendingConversation()
	profiles := repomocks.NewMockUserProfileRepository(t)
	profiles.EXPECT().GetByUserID(mock.Anything, "user_1").Return(nil, gorm.ErrRecordNotFound).Maybe()
	settings := repomocks.NewMockVoiceSettingRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(nil, gorm.ErrRecordNotFound).Once()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetSpeechStart(mock.Anything, convID, "engine-1", 900, mock.Anything).Return(int64(1), nil).Once()
	var got *voice.StartRequest
	engine := fakeVoice{start: engineStartResponse("engine-1"), startReq: &got}
	svc := services.NewConversationService(
		conversations, repomocks.NewMockConversationTurnRepository(t), engine,
		voicemocks.NewMockPronounceEngine(t), llmmocks.NewMockLLMClient(t), common.MaxVoiceDurationSec,
		repomocks.NewMockFeedbackRepository(t), repomocks.NewMockScenarioRepository(t),
		repomocks.NewMockPersonaRepository(t), profiles, settings,
		repomocks.NewMockUsageEventRepository(t), meteredAccessBundle(t),
	)
	_, _, err := svc.Start(context.Background(), "user_1", convID, false)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, 900, got.Body.MaxDuration)
}

func TestStartClampsToHardCap(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	const scenarioID = "00000000-0000-0000-0000-000000000303"
	conv := &models.Conversation{ID: convID, UserID: "user_1", Mode: enums.ConversationModeRoleplay, Status: enums.ConversationStatusPending, ScenarioID: ptr(scenarioID)}
	scenarios := repomocks.NewMockScenarioRepository(t)
	scenarios.EXPECT().GetByID(mock.Anything, scenarioID).Return(&models.Scenario{
		ID: scenarioID, Title: "Long", MaxDuration: 90,
	}, nil).Once()
	profiles := repomocks.NewMockUserProfileRepository(t)
	profiles.EXPECT().GetByUserID(mock.Anything, "user_1").Return(nil, gorm.ErrRecordNotFound).Maybe()
	settings := repomocks.NewMockVoiceSettingRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(&models.VoiceSetting{ID: true, FreeTalkMaxDurationMin: 5}, nil).Maybe()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetSpeechStart(mock.Anything, convID, "engine-1", 3600, mock.Anything).Return(int64(1), nil).Once()
	var got *voice.StartRequest
	engine := fakeVoice{start: engineStartResponse("engine-1"), startReq: &got}
	svc := services.NewConversationService(
		conversations, repomocks.NewMockConversationTurnRepository(t), engine,
		voicemocks.NewMockPronounceEngine(t), llmmocks.NewMockLLMClient(t), common.MaxVoiceDurationSec,
		repomocks.NewMockFeedbackRepository(t), scenarios, repomocks.NewMockPersonaRepository(t),
		profiles, settings, repomocks.NewMockUsageEventRepository(t), meteredAccessBundle(t),
	)
	_, _, err := svc.Start(context.Background(), "user_1", convID, false)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, 3600, got.Body.MaxDuration)
	assert.Equal(t, 3600, conv.MaxDurationSec)
}

// TestStartClampsToAbsoluteCapWhenMisconfigured pins the engine hard cap:
// a legacy 90-minute scenario row with a misconfigured (<= 0) service cap
// still provisions at common.MaxVoiceDurationSec, never above it. The nil
// persona repo exercises the promptInputs nil guard on the same path.
func TestStartClampsToAbsoluteCapWhenMisconfigured(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	const scenarioID = "00000000-0000-0000-0000-000000000303"
	const personaID = "00000000-0000-0000-0000-000000000202"
	conv := &models.Conversation{ID: convID, UserID: "user_1", Mode: enums.ConversationModeRoleplay, Status: enums.ConversationStatusPending, ScenarioID: ptr(scenarioID)}
	scenarios := repomocks.NewMockScenarioRepository(t)
	scenarios.EXPECT().GetByID(mock.Anything, scenarioID).Return(&models.Scenario{
		ID: scenarioID, PersonaID: ptr(personaID), Title: "Long", MaxDuration: 90,
	}, nil).Once()
	profiles := repomocks.NewMockUserProfileRepository(t)
	profiles.EXPECT().GetByUserID(mock.Anything, "user_1").Return(nil, gorm.ErrRecordNotFound).Maybe()
	settings := repomocks.NewMockVoiceSettingRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(&models.VoiceSetting{ID: true, FreeTalkMaxDurationMin: 5}, nil).Maybe()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
	conversations.EXPECT().WithTx(mock.Anything).Return(conversations).Once()
	conversations.EXPECT().SetSpeechStart(mock.Anything, convID, "engine-1", 3600, mock.Anything).Return(int64(1), nil).Once()
	var got *voice.StartRequest
	engine := fakeVoice{start: engineStartResponse("engine-1"), startReq: &got}
	svc := services.NewConversationService(
		conversations, repomocks.NewMockConversationTurnRepository(t), engine,
		voicemocks.NewMockPronounceEngine(t), llmmocks.NewMockLLMClient(t), 0,
		repomocks.NewMockFeedbackRepository(t), scenarios, nil,
		profiles, settings, repomocks.NewMockUsageEventRepository(t), meteredAccessBundle(t),
	)
	_, _, err := svc.Start(context.Background(), "user_1", convID, false)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, 3600, got.Body.MaxDuration)
	assert.Equal(t, 3600, conv.MaxDurationSec)
}

func TestStartScenarioChargesScenarioStart(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	const personaID = "00000000-0000-0000-0000-000000000202"
	const scenarioID = "00000000-0000-0000-0000-000000000303"
	policy, usage, deps := newAccessMocks(t)
	conv := &models.Conversation{ID: convID, UserID: "user_1", Mode: enums.ConversationModeRoleplay, Status: enums.ConversationStatusPending, ScenarioID: ptr(scenarioID)}
	expectVoicePrincipal(t, policy)
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionScenarioStart).
		Return(allowScenarioDecision(), nil).Once()
	usage.EXPECT().Reserve(mock.Anything, accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, accessservices.ActionScenarioStart,
		[]accessservices.Charge{
			{Counter: enums.CounterKindAICredit, Amount: 4},
		},
		"conversation:"+convID, enums.UsageRefTypeConversation, convID,
		common.VoiceLeaseTTL, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-scenario", Status: accessservices.ReservationStatusReserved}, nil).Once()

	scenarios := repomocks.NewMockScenarioRepository(t)
	scenarios.EXPECT().GetByID(mock.Anything, scenarioID).Return(&models.Scenario{
		ID: scenarioID, PersonaID: ptr(personaID), Title: "T", MaxDuration: 8,
	}, nil).Once()
	personas := repomocks.NewMockPersonaRepository(t)
	personas.EXPECT().GetByID(mock.Anything, personaID).Return(&models.Persona{ID: personaID, Name: "Maya", RoleTitle: "Barista"}, nil).Once()
	profiles := repomocks.NewMockUserProfileRepository(t)
	profiles.EXPECT().GetByUserID(mock.Anything, "user_1").Return(nil, gorm.ErrRecordNotFound).Maybe()
	settings := repomocks.NewMockVoiceSettingRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(&models.VoiceSetting{ID: true, FreeTalkMaxDurationMin: 5}, nil).Maybe()
	conversations := repomocks.NewMockConversationRepository(t)
	conversations.EXPECT().GetByID(mock.Anything, convID).Return(conv, nil).Once()
	expectStartCache(t, conversations, "engine-scenario", 1)

	svc := services.NewConversationService(
		conversations, repomocks.NewMockConversationTurnRepository(t), fakeVoice{start: engineStartResponse("engine-scenario")},
		voicemocks.NewMockPronounceEngine(t), llmmocks.NewMockLLMClient(t), common.MaxVoiceDurationSec,
		repomocks.NewMockFeedbackRepository(t), scenarios, personas, profiles, settings,
		repomocks.NewMockUsageEventRepository(t), deps,
	)
	_, _, err := svc.Start(context.Background(), "user_1", convID, false)
	require.NoError(t, err)
	assert.Equal(t, 1, deps.Tx.(*trackingTx).runs)
}
