// Paid exam AI contract (spec §8.3): cache read free, first call charges
// exactly once, LLM failure releases and allows retry, output and charge
// commit together, non-completed attempts are 422s, and every non-admin
// generate is metered (denials and store failures fail closed).
package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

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
	"engflex-api/internal/llm"
	llmmocks "engflex-api/internal/llm/mocks"
	accessservices "engflex-api/internal/modules/access/services"
	accessmocks "engflex-api/internal/modules/access/services/mocks"
)

// llmMessages avoids the local `llm` client variables shadowing the package name.
type llmMessages = []llm.Message

type fakeOutputs struct {
	existing *models.AIOutput
	created  []*models.AIOutput
	// missFirst models the generate race: the first cache read misses
	// (a concurrent request has not committed yet) and later reads hit.
	missFirst bool
	getCalls  int
}

func (f *fakeOutputs) GetByAttempt(ctx context.Context, attemptID string, kind enums.AIOutputKind, language string) (*models.AIOutput, error) {
	f.getCalls++
	if f.missFirst && f.getCalls == 1 {
		return nil, gorm.ErrRecordNotFound
	}
	if f.existing != nil && f.existing.Language == language {
		return f.existing, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeOutputs) Create(ctx context.Context, m *models.AIOutput) error {
	f.created = append(f.created, m)
	return nil
}

func (f *fakeOutputs) WithTx(tx *gorm.DB) repositories.AIOutputRepository { return f }

func completedAttempt() *models.Attempt {
	return &models.Attempt{
		ID:     "00000000-0000-0000-0000-000000000201",
		UserID: "user_1",
		Status: enums.AttemptStatusCompleted,
		Result: datatypes.JSON([]byte(`{}`)),
	}
}

func newAIR(t *testing.T, outputs *fakeOutputs) (*accessmocks.MockPolicyDecider, *accessmocks.MockUsageMeter, *accessservices.AIReviewService) {
	t.Helper()
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	tests := repomocks.NewMockExamTestRepository(t)
	svc := accessservices.NewAIReviewService(attempts, tests, outputs, llmmocks.NewMockLLMClient(t), policy, usage, fakeTxManager{})
	return policy, usage, svc
}

func TestGetExamReviewCachedReadIsFree(t *testing.T) {
	cached := &models.AIOutput{UserID: "user_1", Language: "English", Kind: enums.AIOutputKindExamReview, Payload: datatypes.JSON([]byte(`{"summary":"ok"}`))}
	policy, usage, svc := newAIR(t, &fakeOutputs{existing: cached})

	got, err := svc.GetExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, cached, got)
	policy.AssertNotCalled(t, "Decide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	usage.AssertNotCalled(t, "Reserve", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestGetStudyPlanCachedReadIsFree(t *testing.T) {
	cached := &models.AIOutput{UserID: "user_1", Language: "English", Kind: enums.AIOutputKindStudyPlan, Payload: datatypes.JSON([]byte(`{"summary":"plan"}`))}
	policy, usage, svc := newAIR(t, &fakeOutputs{existing: cached})

	got, err := svc.GetStudyPlan(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, cached, got)
	policy.AssertNotCalled(t, "Decide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	usage.AssertNotCalled(t, "Reserve", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestExamReviewCachesPerLanguage(t *testing.T) {
	outputs := &fakeOutputs{existing: &models.AIOutput{
		UserID: "user_1", Kind: enums.AIOutputKindExamReview, Language: "English",
		Payload: datatypes.JSON([]byte(`{"summary":"ok"}`)),
	}}
	policy, _, svc := newAIR(t, outputs)

	got, err := svc.GetExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "en")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "English", got.Language)

	_, err = svc.GetExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "vi")
	requireAppError(t, err, http.StatusNotFound)
	policy.AssertNotCalled(t, "Decide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestGenerateExamReviewChargesOnceAndCaches(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}}, nil).Once()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, accessservices.ActionExamReview, mock.Anything,
		"exam_review:00000000-0000-0000-0000-000000000201:English", enums.UsageRefTypeExamAttempt,
		"00000000-0000-0000-0000-000000000201", common.ReviewLeaseTTL, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-r1", Status: accessservices.ReservationStatusReserved}, nil).Once()
	// The attempt's exam content load for prompt building:
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	usage.EXPECT().CommitTx(mock.Anything, mock.Anything, "res-r1").Return(nil).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	out, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Len(t, outputs.created, 1)
	assert.Equal(t, 1, outputs.created[0].CreditsCharged)
	assert.Equal(t, enums.AIOutputKindExamReview, outputs.created[0].Kind)
	assert.Equal(t, "00000000-0000-0000-0000-000000000201", outputs.created[0].AttemptID)
	policy.AssertNotCalled(t, "CreditCost", mock.Anything)
}

func TestGenerateExamReviewLocalizesAndStoresLanguage(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}}, nil).Once()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, accessservices.ActionExamReview, mock.Anything,
		"exam_review:00000000-0000-0000-0000-000000000201:Vietnamese", enums.UsageRefTypeExamAttempt,
		"00000000-0000-0000-0000-000000000201", common.ReviewLeaseTTL, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-vi", Status: accessservices.ReservationStatusReserved}, nil).Once()
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	var prompt string
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Run(func(ctx context.Context, messages llmMessages, output any, schemaName string, schema map[string]any) {
			prompt = messages[0].Content
		}).Return(nil).Once()
	usage.EXPECT().CommitTx(mock.Anything, mock.Anything, "res-vi").Return(nil).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	out, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "vi", false)

	require.NoError(t, err)
	require.NotNil(t, out)
	assert.Contains(t, prompt, "Language reminder:")
	assert.Contains(t, prompt, "in Vietnamese only")
	assert.Contains(t, prompt, "every mistakes[].explanation")
	require.Len(t, outputs.created, 1)
	assert.Equal(t, "Vietnamese", outputs.created[0].Language)
}

func TestGenerateStudyPlanLocalizesAndStoresLanguage(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionStudyPlan).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 2}}}, nil).Once()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, accessservices.ActionStudyPlan, mock.Anything,
		"study_plan:00000000-0000-0000-0000-000000000201:Vietnamese", enums.UsageRefTypeExamAttempt,
		"00000000-0000-0000-0000-000000000201", common.ReviewLeaseTTL, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-plan-vi", Status: accessservices.ReservationStatusReserved}, nil).Once()
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	var prompt string
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Run(func(ctx context.Context, messages llmMessages, output any, schemaName string, schema map[string]any) {
			prompt = messages[0].Content
		}).Return(nil).Once()
	usage.EXPECT().CommitTx(mock.Anything, mock.Anything, "res-plan-vi").Return(nil).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	out, err := svc.GenerateStudyPlan(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "vi", false)

	require.NoError(t, err)
	require.NotNil(t, out)
	assert.Contains(t, prompt, "Language reminder:")
	assert.Contains(t, prompt, "in Vietnamese only")
	assert.Contains(t, prompt, "every focusAreas[].area/detail")
	require.Len(t, outputs.created, 1)
	assert.Equal(t, "Vietnamese", outputs.created[0].Language)
	assert.Equal(t, 2, outputs.created[0].CreditsCharged)
}

func TestGenerateStudyPlanChargesTwoCredits(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionStudyPlan).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 2}}}, nil).Once()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, accessservices.ActionStudyPlan,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 2}},
		"study_plan:00000000-0000-0000-0000-000000000201:English", enums.UsageRefTypeExamAttempt,
		"00000000-0000-0000-0000-000000000201", common.ReviewLeaseTTL, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-p1", Status: accessservices.ReservationStatusReserved}, nil).Once()
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	usage.EXPECT().CommitTx(mock.Anything, mock.Anything, "res-p1").Return(nil).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	out, err := svc.GenerateStudyPlan(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Len(t, outputs.created, 1)
	assert.Equal(t, 2, outputs.created[0].CreditsCharged, "study plan charges exactly 2 credits")
	assert.Equal(t, enums.AIOutputKindStudyPlan, outputs.created[0].Kind)
	assert.Equal(t, "00000000-0000-0000-0000-000000000201", outputs.created[0].AttemptID)
	policy.AssertNotCalled(t, "CreditCost", mock.Anything)
}

func TestGenerateExamReviewLanguageSwitchChargesTwice(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Twice()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Twice()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}}, nil).Twice()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, accessservices.ActionExamReview, mock.Anything,
		"exam_review:00000000-0000-0000-0000-000000000201:English", enums.UsageRefTypeExamAttempt,
		"00000000-0000-0000-0000-000000000201", common.ReviewLeaseTTL, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-en", Status: accessservices.ReservationStatusReserved}, nil).Once()
	usage.EXPECT().Reserve(mock.Anything, accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, accessservices.ActionExamReview, mock.Anything,
		"exam_review:00000000-0000-0000-0000-000000000201:Vietnamese", enums.UsageRefTypeExamAttempt,
		"00000000-0000-0000-0000-000000000201", common.ReviewLeaseTTL, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-vi", Status: accessservices.ReservationStatusReserved}, nil).Once()
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Twice()
	usage.EXPECT().CommitTx(mock.Anything, mock.Anything, "res-en").Return(nil).Once()
	usage.EXPECT().CommitTx(mock.Anything, mock.Anything, "res-vi").Return(nil).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	_, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	require.NoError(t, err)
	_, err = svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "vi", false)
	require.NoError(t, err)

	require.Len(t, outputs.created, 2)
	assert.Equal(t, "English", outputs.created[0].Language)
	assert.Equal(t, "Vietnamese", outputs.created[1].Language)
	assert.Equal(t, 1, outputs.created[0].CreditsCharged)
	assert.Equal(t, 1, outputs.created[1].CreditsCharged)
}

func TestGenerateExamReviewLLMFailureReleases(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}}, nil).Once()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-r2", Status: accessservices.ReservationStatusReserved}, nil).Once()
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(gorm.ErrInvalidDB).Once()
	usage.EXPECT().Release(mock.Anything, "res-r2").Return(nil).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	_, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 503, appErr.Status)
	require.Equal(t, common.CodeAIUnavailable, appErr.Code)
	assert.Empty(t, outputs.created, "no output without a charge, no charge without an output")
	policy.AssertNotCalled(t, "CreditCost", mock.Anything)
}

func TestGenerateRequiresCompletedAttempt(t *testing.T) {
	tests := []struct {
		name   string
		action func(svc *accessservices.AIReviewService) error
	}{
		{"review", func(svc *accessservices.AIReviewService) error {
			_, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
			return err
		}},
		{"study plan", func(svc *accessservices.AIReviewService) error {
			_, err := svc.GenerateStudyPlan(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inProgress := completedAttempt()
			inProgress.Status = enums.AttemptStatusInProgress
			attempts := repomocks.NewMockAttemptRepository(t)
			attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(inProgress, nil).Once()
			policy := accessmocks.NewMockPolicyDecider(t)
			usage := accessmocks.NewMockUsageMeter(t)
			svc := accessservices.NewAIReviewService(attempts, repomocks.NewMockExamTestRepository(t), &fakeOutputs{}, llmmocks.NewMockLLMClient(t), policy, usage, fakeTxManager{})

			err := tt.action(svc)
			appErr := &common.AppError{}
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, 422, appErr.Status, "an unsubmitted attempt has nothing to review")
		})
	}
}

func TestGenerateExamReviewReturnsExistingCacheWithoutMetering(t *testing.T) {
	cached := &models.AIOutput{UserID: "user_1", Language: "English", Kind: enums.AIOutputKindExamReview, Payload: datatypes.JSON([]byte(`{"summary":"ok"}`))}
	outputs := &fakeOutputs{existing: cached}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()

	svc := accessservices.NewAIReviewService(attempts, repomocks.NewMockExamTestRepository(t), outputs, llm, policy, usage, fakeTxManager{})
	got, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	require.NoError(t, err)
	assert.Equal(t, cached, got, "re-POST on a generated review replays free without metering or a second LLM call")
	assert.Empty(t, outputs.created)
	policy.AssertNotCalled(t, "Decide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	usage.AssertNotCalled(t, "Reserve", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	llm.AssertNotCalled(t, "CompleteStructured", mock.Anything)
}

func TestGenerateExamReviewCommittedReplayReturnsCache(t *testing.T) {
	cached := &models.AIOutput{UserID: "user_1", Language: "English", Kind: enums.AIOutputKindExamReview, Payload: datatypes.JSON([]byte(`{}`))}
	// The cache lands between our first read and our Reserve (a concurrent
	// generate committed first): the in_progress replay re-reads it.
	outputs := &fakeOutputs{existing: cached, missFirst: true}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}}, nil).Once()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(nil, common.Conflict("already committed").WithCode("in_progress"))

	svc := accessservices.NewAIReviewService(attempts, repomocks.NewMockExamTestRepository(t), outputs, llm, policy, usage, fakeTxManager{})
	out, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	require.NoError(t, err)
	assert.Equal(t, cached, out, "a committed reservation replays the cache without a second charge or LLM call")
	llm.AssertNotCalled(t, "CompleteStructured", mock.Anything)
	policy.AssertNotCalled(t, "CreditCost", mock.Anything)
}

func TestGenerateDenied(t *testing.T) {
	tests := []struct {
		name     string
		action   func(svc *accessservices.AIReviewService) error
		decision accessservices.Action
	}{
		{"review", func(svc *accessservices.AIReviewService) error {
			_, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
			return err
		}, accessservices.ActionExamReview},
		{"study plan", func(svc *accessservices.AIReviewService) error {
			_, err := svc.GenerateStudyPlan(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
			return err
		}, accessservices.ActionStudyPlan},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attempts := repomocks.NewMockAttemptRepository(t)
			attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
			policy := accessmocks.NewMockPolicyDecider(t)
			usage := accessmocks.NewMockUsageMeter(t)
			policy.EXPECT().Principal(mock.Anything, "user_1", false).
				Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, nil).Once()
			policy.EXPECT().Decide(mock.Anything, "user_1", false, tt.decision).
				Return(accessservices.Decision{Allow: false, Code: common.CodeInsufficientCredits, Plan: enums.PlanKeyFree}, nil).Once()

			svc := accessservices.NewAIReviewService(attempts, repomocks.NewMockExamTestRepository(t), &fakeOutputs{}, llmmocks.NewMockLLMClient(t), policy, usage, fakeTxManager{})
			err := tt.action(svc)
			appErr := &common.AppError{}
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, 429, appErr.Status)
			require.Equal(t, common.CodeInsufficientCredits, appErr.Code)
			policy.AssertNotCalled(t, "CreditCost", mock.Anything)
			usage.AssertNotCalled(t, "Reserve", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

// Admin bypass on paid exam AI (spec §5.5): after Principal reports an admin,
// a denial-shaped Decide is ignored and no hold is ever reserved or
// committed — the LLM still runs and the output is stored unmetered. A free
// user with the same denial keeps the 429.
func TestGenerateAdminBypassSkipsMetering(t *testing.T) {
	tests := []struct {
		name        string
		action      func(svc *accessservices.AIReviewService) (*models.AIOutput, error)
		decision    accessservices.Action
		charges     []accessservices.Charge
		isAdmin     bool
		principal   accessservices.Principal
		wantStatus  int
		wantCredits int
	}{
		{
			name: "admin review succeeds despite a denial-shaped decide",
			action: func(svc *accessservices.AIReviewService) (*models.AIOutput, error) {
				return svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", true)
			}, decision: accessservices.ActionExamReview,
			charges:     []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}},
			isAdmin:     true,
			principal:   accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyAdmin, IsAdmin: true},
			wantCredits: 1,
		},
		{
			name: "admin study plan succeeds despite a denial-shaped decide",
			action: func(svc *accessservices.AIReviewService) (*models.AIOutput, error) {
				return svc.GenerateStudyPlan(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", true)
			}, decision: accessservices.ActionStudyPlan,
			charges:     []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 2}},
			isAdmin:     true,
			principal:   accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyAdmin, IsAdmin: true},
			wantCredits: 2,
		},
		{
			name: "free user with the same denial is still denied",
			action: func(svc *accessservices.AIReviewService) (*models.AIOutput, error) {
				return svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
			}, decision: accessservices.ActionExamReview,
			charges:    []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}},
			principal:  accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree},
			wantStatus: 429,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputs := &fakeOutputs{}
			llm := llmmocks.NewMockLLMClient(t)
			attempts := repomocks.NewMockAttemptRepository(t)
			testsRepo := repomocks.NewMockExamTestRepository(t)
			policy := accessmocks.NewMockPolicyDecider(t)
			usage := accessmocks.NewMockUsageMeter(t)

			attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
			policy.EXPECT().Principal(mock.Anything, "user_1", tt.isAdmin).
				Return(tt.principal, nil).Once()
			policy.EXPECT().Decide(mock.Anything, "user_1", tt.isAdmin, tt.decision).
				Return(accessservices.Decision{Allow: false, Code: common.CodeInsufficientCredits, Plan: tt.principal.Plan,
					Charges: tt.charges}, nil).Once()
			if tt.wantStatus == 0 {
				testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
				llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
			}

			svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
			out, err := tt.action(svc)
			if tt.wantStatus != 0 {
				appErr := &common.AppError{}
				require.ErrorAs(t, err, &appErr)
				require.Equal(t, tt.wantStatus, appErr.Status)
				require.Nil(t, out)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, out)
			require.Len(t, outputs.created, 1)
			assert.Equal(t, tt.wantCredits, outputs.created[0].CreditsCharged, "unmetered output still stamps the decided charges")
			policy.AssertNotCalled(t, "CreditCost", mock.Anything)
			usage.AssertNotCalled(t, "Reserve", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			usage.AssertNotCalled(t, "CommitTx", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

// Enforcement never falls back to unmetered: a Principal or Decide store
// error fails the generate closed (503) instead of producing an unmetered
// output.
func TestGenerateFailsClosedOnStoreErrors(t *testing.T) {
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
				policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
					Return(accessservices.Decision{}, unavailable).Once()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputs := &fakeOutputs{}
			llm := llmmocks.NewMockLLMClient(t)
			attempts := repomocks.NewMockAttemptRepository(t)
			policy := accessmocks.NewMockPolicyDecider(t)
			usage := accessmocks.NewMockUsageMeter(t)

			attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
			tt.setup(policy)

			svc := accessservices.NewAIReviewService(attempts, repomocks.NewMockExamTestRepository(t), outputs, llm, policy, usage, fakeTxManager{})
			out, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
			appErr := &common.AppError{}
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, 503, appErr.Status)
			require.Equal(t, common.CodePolicyUnavailable, appErr.Code)
			require.Nil(t, out)
			assert.Empty(t, outputs.created)
			llm.AssertNotCalled(t, "CompleteStructured", mock.Anything)
			usage.AssertNotCalled(t, "Reserve", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

// Settlement and output commit atomically: when the tx covering the
// ai_outputs insert and the charge fails, the hold is released and the
// request fails closed (503) — no charge without an output.
func TestGenerateSettleFailureRollsBackAndReleases(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}}, nil).Once()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-fail", Status: accessservices.ReservationStatusReserved}, nil).Once()
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	usage.EXPECT().CommitTx(mock.Anything, mock.Anything, "res-fail").Return(errors.New("settle down")).Once()
	usage.EXPECT().Release(mock.Anything, "res-fail").Return(nil).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	_, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 503, appErr.Status)
	require.Equal(t, common.CodePolicyUnavailable, appErr.Code)
	policy.AssertNotCalled(t, "CreditCost", mock.Anything)
}

// TestGenerateReviewRecordsConfiguredCost pins the Task 3 consumer contract:
// the generated output stamps the policy's configured credit cost, not a
// hardcoded literal.
func TestGenerateReviewRecordsConfiguredCost(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 3}}}, nil).Once()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, accessservices.ActionExamReview, mock.Anything,
		"exam_review:00000000-0000-0000-0000-000000000201:English", enums.UsageRefTypeExamAttempt,
		"00000000-0000-0000-0000-000000000201", common.ReviewLeaseTTL, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-cost", Status: accessservices.ReservationStatusReserved}, nil).Once()
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	usage.EXPECT().CommitTx(mock.Anything, mock.Anything, "res-cost").Return(nil).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	out, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Len(t, outputs.created, 1)
	assert.Equal(t, 3, outputs.created[0].CreditsCharged)
	policy.AssertNotCalled(t, "CreditCost", mock.Anything)
}

// TestGenerateReviewStampsDecidedChargesNotSeparateRead pins Important 2:
// an admin price change between the Decide read and the stamp must not
// mismatch the hold. The decision charges 5 while a separate CreditCost
// read would report 3 — the output must stamp 5 and the success path must
// never consult CreditCost.
func TestGenerateReviewStampsDecidedChargesNotSeparateRead(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 5}}}, nil).Once()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, accessservices.ActionExamReview,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 5}},
		"exam_review:00000000-0000-0000-0000-000000000201:English", enums.UsageRefTypeExamAttempt,
		"00000000-0000-0000-0000-000000000201", common.ReviewLeaseTTL, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-mismatch", Status: accessservices.ReservationStatusReserved}, nil).Once()
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	usage.EXPECT().CommitTx(mock.Anything, mock.Anything, "res-mismatch").Return(nil).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	out, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Len(t, outputs.created, 1)
	assert.Equal(t, 5, outputs.created[0].CreditsCharged, "the stamp follows the decided charges, not a separate read")
	policy.AssertNotCalled(t, "CreditCost", mock.Anything)
}

// TestGenerateReviewSkipsReserveWhenZeroCost pins the Task 3 zero-cost
// path: an allowed decision with no charges generates unmetered with
// credits_charged = 0 — a free action must not hold counters.
func TestGenerateReviewSkipsReserveWhenZeroCost(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKeyFree}, nil).Once()
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	out, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	require.NoError(t, err)
	require.NotNil(t, out)
	require.Len(t, outputs.created, 1)
	assert.Equal(t, 0, outputs.created[0].CreditsCharged)
	policy.AssertNotCalled(t, "CreditCost", mock.Anything)
	usage.AssertNotCalled(t, "Reserve", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	usage.AssertNotCalled(t, "CommitTx", mock.Anything, mock.Anything, mock.Anything)
}

// A counter-drifted settle reports a 500 with the distinct drift key (fault
// F6: the ledger moved but no counter did) and does NOT release the hold —
// the reservation stays settled for a human to reconcile, never silently
// unheld. Plain settle failures keep the 503 + release path.
func TestGenerateSettleDriftMapsToInternal(t *testing.T) {
	outputs := &fakeOutputs{}
	llm := llmmocks.NewMockLLMClient(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	testsRepo := repomocks.NewMockExamTestRepository(t)
	policy := accessmocks.NewMockPolicyDecider(t)
	usage := accessmocks.NewMockUsageMeter(t)

	attempts.EXPECT().GetByID(mock.Anything, "00000000-0000-0000-0000-000000000201").Return(completedAttempt(), nil).Once()
	policy.EXPECT().Principal(mock.Anything, "user_1", false).
		Return(accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M}, nil).Once()
	policy.EXPECT().Decide(mock.Anything, "user_1", false, accessservices.ActionExamReview).
		Return(accessservices.Decision{Allow: true, Plan: enums.PlanKey1M,
			Charges: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}}, nil).Once()
	policy.EXPECT().Location().Return(time.UTC).Maybe()
	usage.EXPECT().Reserve(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(&accessservices.Reservation{ID: "res-drift", Status: accessservices.ReservationStatusReserved}, nil).Once()
	testsRepo.EXPECT().GetByID(mock.Anything, mock.Anything, mock.Anything).Return(&models.ExamTestCatalog{}, nil).Maybe()
	llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	usage.EXPECT().CommitTx(mock.Anything, mock.Anything, "res-drift").Return(repositories.ErrCounterDrift).Once()

	svc := accessservices.NewAIReviewService(attempts, testsRepo, outputs, llm, policy, usage, fakeTxManager{})
	_, err := svc.GenerateExamReview(context.Background(), "user_1", "00000000-0000-0000-0000-000000000201", "", false)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 500, appErr.Status)
	usage.AssertNotCalled(t, "Release", mock.Anything, mock.Anything)
	policy.AssertNotCalled(t, "CreditCost", mock.Anything)
}
