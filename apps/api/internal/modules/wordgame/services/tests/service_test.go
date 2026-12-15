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
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/wordgame/dtos/responses"
	"engflex-api/internal/modules/wordgame/services"
	"engflex-api/internal/voice/pronunciation"
	pronunciationmocks "engflex-api/internal/voice/pronunciation/mocks"
)

func chapterFixture(ord int) *models.WordGameChapter {
	return &models.WordGameChapter{
		ID: "11111111-1111-1111-1111-111111111111", Ord: ord, World: 1,
		Text: "the", Type: enums.WordGameChapterTypeWord, Ipa: "ðə", Meaning: "definite article",
		Examples: []*models.WordGameChapterExample{{Ordinal: 1, Text: "The more the better."}},
	}
}

func requireAppError(t *testing.T, err error, status int) *common.AppError {
	t.Helper()
	require.Error(t, err)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, status, appErr.Status)
	return appErr
}

func TestWordGameServiceMap(t *testing.T) {
	ctx := context.Background()
	stars := 2
	avg := 78.0
	best := 90.0
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		setup     func(*mocks.MockWordGameChapterRepository, *mocks.MockWordGameProgressRepository)
		wantTotal int
		wantFirst int
		wantCount int
	}{
		{
			name: "groups chapters into worlds and keeps only passed progress",
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository) {
				ch.On("ListAll", mock.Anything).Return([]*models.WordGameChapter{
					chapterFixture(1), chapterFixture(2), chapterFixture(3),
				}, nil).Once()
				pr.On("ListByUser", mock.Anything, "user_1").Return([]*models.WordGameProgress{
					{UserID: "user_1", ChapterOrder: 1, Stars: &stars, AvgScore: &avg, BestScore: &best, TotalAttempts: 8, FirstPassedAt: &at, LastPassedAt: &at},
					{UserID: "user_1", ChapterOrder: 2, RunAttempts: 2, TotalAttempts: 2},
				}, nil).Once()
			},
			wantTotal: 3, wantFirst: 1, wantCount: 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chapters := mocks.NewMockWordGameChapterRepository(t)
			progress := mocks.NewMockWordGameProgressRepository(t)
			tt.setup(chapters, progress)
			svc := services.NewWordGameService(chapters, progress, pronunciationmocks.NewMockScorer(t), pronunciation.NewInflightGuard(1), mocks.NewMockTransactionManager(t))
			got, err := svc.Map(ctx, "user_1")
			require.NoError(t, err)
			assert.Equal(t, tt.wantTotal, got.Total)
			require.Len(t, got.Worlds, 1)
			assert.Equal(t, tt.wantFirst, got.Worlds[0].First)
			assert.Equal(t, tt.wantCount, got.Worlds[0].Count)
			require.Len(t, got.Progress, 1)
			assert.Equal(t, 1, got.Progress[0].ChapterOrder)
			assert.Equal(t, 8, got.Progress[0].TotalAttempts)
		})
	}
}

func TestWordGameServiceWorld(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name       string
		world      int
		setup      func(*mocks.MockWordGameChapterRepository)
		wantStatus int
		wantLen    int
	}{
		{
			name:  "returns ordered chapter cards without examples",
			world: 1,
			setup: func(ch *mocks.MockWordGameChapterRepository) {
				ch.On("ListByWorld", mock.Anything, 1).Return([]*models.WordGameChapter{chapterFixture(1), chapterFixture(2)}, nil).Once()
			},
			wantLen: 2,
		},
		{
			name:  "unknown world is 404",
			world: 9,
			setup: func(ch *mocks.MockWordGameChapterRepository) {
				ch.On("ListByWorld", mock.Anything, 9).Return([]*models.WordGameChapter{}, nil).Once()
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "non-positive world is 400",
			world:      0,
			setup:      func(ch *mocks.MockWordGameChapterRepository) {},
			wantStatus: http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chapters := mocks.NewMockWordGameChapterRepository(t)
			tt.setup(chapters)
			svc := services.NewWordGameService(chapters, mocks.NewMockWordGameProgressRepository(t), pronunciationmocks.NewMockScorer(t), pronunciation.NewInflightGuard(1), mocks.NewMockTransactionManager(t))
			got, err := svc.World(ctx, tt.world)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.world, got.World)
			assert.Len(t, got.Chapters, tt.wantLen)
			assert.Equal(t, 1, got.Chapters[0].Ord)
			assert.Equal(t, enums.WordGameChapterTypeWord, got.Chapters[0].Type)
		})
	}
}

func TestWordGameServiceChapter(t *testing.T) {
	ctx := context.Background()
	passedStars := 3
	avg := 90.0
	best := 95.0
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	prevStars := 2

	tests := []struct {
		name         string
		order        int
		setup        func(*mocks.MockWordGameChapterRepository, *mocks.MockWordGameProgressRepository)
		wantStatus   int
		wantUnlocked bool
		wantHasProg  bool
		wantExamples int
		wantRun      responses.WordGameRun
	}{
		{
			name:  "chapter 1 is unlocked with zero progress",
			order: 1,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository) {
				ch.On("GetByOrder", mock.Anything, 1).Return(chapterFixture(1), nil).Once()
				ch.On("Count", mock.Anything).Return(int64(75), nil).Once()
				pr.On("Get", mock.Anything, "user_1", 1).Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantUnlocked: true,
			wantExamples: 1,
		},
		{
			name:  "chapter 2 locked until chapter 1 passed",
			order: 2,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository) {
				ch.On("GetByOrder", mock.Anything, 2).Return(chapterFixture(2), nil).Once()
				ch.On("Count", mock.Anything).Return(int64(75), nil).Once()
				pr.On("Get", mock.Anything, "user_1", 2).Return(nil, gorm.ErrRecordNotFound).Once()
				pr.On("Get", mock.Anything, "user_1", 1).Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantUnlocked: false,
			wantExamples: 1,
		},
		{
			name:  "passed chapter exposes progress, run and stays unlocked",
			order: 4,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository) {
				ch.On("GetByOrder", mock.Anything, 4).Return(chapterFixture(4), nil).Once()
				ch.On("Count", mock.Anything).Return(int64(75), nil).Once()
				pr.On("Get", mock.Anything, "user_1", 4).Return(&models.WordGameProgress{
					UserID: "user_1", ChapterOrder: 4, RunAttempts: 6, RunCorrect: 5,
					Stars: &passedStars, AvgScore: &avg, BestScore: &best, TotalAttempts: 6,
					FirstPassedAt: &at, LastPassedAt: &at,
				}, nil).Once()
				pr.On("Get", mock.Anything, "user_1", 3).Return(&models.WordGameProgress{Stars: &prevStars}, nil).Once()
			},
			wantUnlocked: true, wantHasProg: true, wantExamples: 1,
			wantRun: responses.WordGameRun{Attempts: 6, Correct: 5},
		},
		{
			name:  "missing chapter is 404",
			order: 99,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository) {
				ch.On("GetByOrder", mock.Anything, 99).Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "invalid order is 400",
			order:      0,
			setup:      func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository) {},
			wantStatus: http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chapters := mocks.NewMockWordGameChapterRepository(t)
			progress := mocks.NewMockWordGameProgressRepository(t)
			tt.setup(chapters, progress)
			svc := services.NewWordGameService(chapters, progress, pronunciationmocks.NewMockScorer(t), pronunciation.NewInflightGuard(1), mocks.NewMockTransactionManager(t))
			got, err := svc.Chapter(ctx, "user_1", tt.order)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantUnlocked, got.Unlocked)
			assert.Equal(t, 75, got.Total)
			assert.Equal(t, tt.order, got.Chapter.Ord)
			assert.Len(t, got.Chapter.Examples, tt.wantExamples)
			assert.Equal(t, tt.wantHasProg, got.Progress != nil)
			assert.Equal(t, tt.wantRun, got.Run)
		})
	}
}

func TestWordGameServiceAttempt(t *testing.T) {
	ctx := context.Background()
	audio := []byte("fake-webm")
	scoring := &pronunciation.Result{
		Score: 85,
		Errors: []pronunciation.MispronouncedWord{{
			Word: "the", Expected: "ðə", Heard: "də", Confidence: 1.0,
			Phones: []pronunciation.PhoneDetail{{Expected: "ð", Heard: "d", Confidence: 1.0}},
		}},
		Prosody: pronunciation.Prosody{F0: []float64{100}, Energy: []float64{0.5}},
	}
	fifthProgress := func() *models.WordGameProgress {
		return &models.WordGameProgress{
			UserID: "user_1", ChapterOrder: 1,
			RunAttempts: 4, RunCorrect: 4, RunScoreSum: 300, RunBestScore: 90, TotalAttempts: 4,
		}
	}
	passedAt := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	replayProgress := func() *models.WordGameProgress {
		stars, avg, best := 3, 90.0, 95.0
		return &models.WordGameProgress{
			UserID: "user_1", ChapterOrder: 4,
			RunAttempts: 6, RunCorrect: 5, RunScoreSum: 455, RunBestScore: 95,
			Stars: &stars, AvgScore: &avg, BestScore: &best, TotalAttempts: 6,
			FirstPassedAt: &passedAt, LastPassedAt: &passedAt,
		}
	}

	tests := []struct {
		name              string
		order             int
		setup             func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress)
		wantStatus        int
		wantSavedAttempts int
		check             func(t *testing.T, got *responses.WordGameAttemptResponse)
	}{
		{
			name:  "locked chapter is rejected before scoring",
			order: 4,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress) {
				ch.On("GetByOrder", mock.Anything, 4).Return(chapterFixture(4), nil).Once()
				pr.On("Get", mock.Anything, "user_1", 3).Return(nil, gorm.ErrRecordNotFound).Once()
				pr.On("Get", mock.Anything, "user_1", 4).Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantStatus: http.StatusConflict,
		},
		{
			name:  "engine failure leaves progress untouched",
			order: 1,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress) {
				ch.On("GetByOrder", mock.Anything, 1).Return(chapterFixture(1), nil).Once()
				scorer.On("Score", mock.Anything, "the", audio, "audio/webm").Return(nil, common.UnprocessableEntity("unscorable audio")).Once()
			},
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name:  "busy guard is 429 before scoring",
			order: 1,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress) {
				ch.On("GetByOrder", mock.Anything, 1).Return(chapterFixture(1), nil).Once()
				require.True(t, guard.Acquire("user_1"))
			},
			wantStatus: http.StatusTooManyRequests,
		},
		{
			name:  "scoring unavailable leaves progress untouched",
			order: 1,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress) {
				ch.On("GetByOrder", mock.Anything, 1).Return(chapterFixture(1), nil).Once()
				scorer.On("Score", mock.Anything, "the", audio, "audio/webm").Return(nil, common.ServiceUnavailable("pronunciation unavailable").WithCode(common.CodeAIUnavailable)).Once()
			},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:  "unexpected scorer error maps to 500 without progress",
			order: 1,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress) {
				ch.On("GetByOrder", mock.Anything, 1).Return(chapterFixture(1), nil).Once()
				scorer.On("Score", mock.Anything, "the", audio, "audio/webm").Return(nil, errors.New("boom")).Once()
			},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:  "miss at 59.99 records attempt but does not count correct",
			order: 1,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress) {
				ch.On("GetByOrder", mock.Anything, 1).Return(chapterFixture(1), nil).Once()
				scorer.On("Score", mock.Anything, "the", audio, "audio/webm").Return(&pronunciation.Result{Score: 59.99}, nil).Once()
				pr.On("WithTx", mock.Anything).Return(pr).Once()
				pr.On("GetForUpdate", mock.Anything, "user_1", 1).Return(nil, gorm.ErrRecordNotFound).Once()
				pr.On("Save", mock.Anything, mock.AnythingOfType("*models.WordGameProgress")).Run(func(args mock.Arguments) {
					*saved = args.Get(1).(*models.WordGameProgress)
				}).Return(nil).Once()
				expectTxRun(t, tx)
			},
			wantSavedAttempts: 1,
			check: func(t *testing.T, got *responses.WordGameAttemptResponse) {
				assert.Equal(t, 59.99, got.Score)
				assert.False(t, got.Correct)
				assert.Equal(t, 60.0, got.Threshold)
				assert.Equal(t, responses.WordGameRun{Attempts: 1, Correct: 0}, got.Run)
				assert.Nil(t, got.RunResult)
				assert.Nil(t, got.ChapterProgress)
			},
		},
		{
			name:  "replay completion keeps previous best and reports it",
			order: 4,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress) {
				ch.On("GetByOrder", mock.Anything, 4).Return(chapterFixture(4), nil).Once()
				prevStars := 1
				pr.On("Get", mock.Anything, "user_1", 3).Return(&models.WordGameProgress{Stars: &prevStars}, nil).Once()
				pr.On("Get", mock.Anything, "user_1", 4).Return(nil, gorm.ErrRecordNotFound).Once()
				scorer.On("Score", mock.Anything, "the", audio, "audio/webm").Return(&pronunciation.Result{Score: 80}, nil).Once()
				pr.On("WithTx", mock.Anything).Return(pr).Once()
				stars, avg, best := 3, 90.0, 95.0
				pr.On("GetForUpdate", mock.Anything, "user_1", 4).Return(&models.WordGameProgress{
					UserID: "user_1", ChapterOrder: 4,
					RunAttempts: 4, RunCorrect: 4, RunScoreSum: 320, RunBestScore: 80,
					Stars: &stars, AvgScore: &avg, BestScore: &best, TotalAttempts: 10,
					FirstPassedAt: &passedAt, LastPassedAt: &passedAt,
				}, nil).Once()
				pr.On("Save", mock.Anything, mock.AnythingOfType("*models.WordGameProgress")).Run(func(args mock.Arguments) {
					*saved = args.Get(1).(*models.WordGameProgress)
				}).Return(nil).Once()
				expectTxRun(t, tx)
			},
			wantSavedAttempts: 11,
			check: func(t *testing.T, got *responses.WordGameAttemptResponse) {
				require.NotNil(t, got.RunResult)
				assert.Equal(t, responses.WordGameRunResult{Stars: 2, AvgScore: 80, BestScore: 80, Attempts: 5}, *got.RunResult)
				assert.False(t, got.NewBest)
				require.NotNil(t, got.ChapterProgress)
				assert.Equal(t, 3, *got.ChapterProgress.Stars)
				assert.Equal(t, 90.0, *got.ChapterProgress.AvgScore)
				assert.Equal(t, 11, got.ChapterProgress.TotalAttempts)
				require.NotNil(t, got.PreviousBest)
				assert.Equal(t, 3, *got.PreviousBest.Stars)
				assert.Equal(t, responses.WordGameRun{Attempts: 5, Correct: 5}, got.Run)
			},
		},
		{
			name:  "correct attempt records the run and target-mode findings",
			order: 1,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress) {
				ch.On("GetByOrder", mock.Anything, 1).Return(chapterFixture(1), nil).Once()
				scorer.On("Score", mock.Anything, "the", audio, "audio/webm").Return(scoring, nil).Once()
				pr.On("WithTx", mock.Anything).Return(pr).Once()
				pr.On("GetForUpdate", mock.Anything, "user_1", 1).Return(nil, gorm.ErrRecordNotFound).Once()
				pr.On("Save", mock.Anything, mock.AnythingOfType("*models.WordGameProgress")).Run(func(args mock.Arguments) {
					*saved = args.Get(1).(*models.WordGameProgress)
				}).Return(nil).Once()
				expectTxRun(t, tx)
			},
			wantSavedAttempts: 1,
			check: func(t *testing.T, got *responses.WordGameAttemptResponse) {
				assert.Equal(t, 85.0, got.Score)
				assert.True(t, got.Correct)
				assert.Equal(t, 60.0, got.Threshold)
				assert.Equal(t, 1, got.TotalErrors)
				require.Len(t, got.Findings, 1)
				assert.Equal(t, "the", got.Findings[0].Word, "target-mode gating keeps function-word findings")
				assert.Equal(t, responses.WordGameRun{Attempts: 1, Correct: 1}, got.Run)
				assert.Nil(t, got.RunResult)
				assert.False(t, got.NewBest)
				assert.Nil(t, got.ChapterProgress)
				assert.Equal(t, 100.0, got.Prosody.F0[0])
			},
		},
		{
			name:  "fifth correct attempt completes the run",
			order: 1,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress) {
				ch.On("GetByOrder", mock.Anything, 1).Return(chapterFixture(1), nil).Once()
				scorer.On("Score", mock.Anything, "the", audio, "audio/webm").Return(&pronunciation.Result{Score: 80}, nil).Once()
				pr.On("WithTx", mock.Anything).Return(pr).Once()
				pr.On("GetForUpdate", mock.Anything, "user_1", 1).Return(fifthProgress(), nil).Once()
				pr.On("Save", mock.Anything, mock.AnythingOfType("*models.WordGameProgress")).Run(func(args mock.Arguments) {
					*saved = args.Get(1).(*models.WordGameProgress)
				}).Return(nil).Once()
				expectTxRun(t, tx)
			},
			wantSavedAttempts: 5,
			check: func(t *testing.T, got *responses.WordGameAttemptResponse) {
				require.NotNil(t, got.RunResult)
				assert.Equal(t, responses.WordGameRunResult{Stars: 2, AvgScore: 76, BestScore: 90, Attempts: 5}, *got.RunResult)
				assert.True(t, got.NewBest)
				require.NotNil(t, got.ChapterProgress)
				assert.Equal(t, 2, *got.ChapterProgress.Stars)
				assert.Equal(t, 76.0, *got.ChapterProgress.AvgScore)
				assert.Equal(t, 5, got.ChapterProgress.TotalAttempts)
				assert.Nil(t, got.PreviousBest)
			},
		},
		{
			name:  "replay after a pass starts a new run and keeps the best",
			order: 4,
			setup: func(ch *mocks.MockWordGameChapterRepository, pr *mocks.MockWordGameProgressRepository, scorer *pronunciationmocks.MockScorer, tx *mocks.MockTransactionManager, guard *pronunciation.InflightGuard, saved **models.WordGameProgress) {
				ch.On("GetByOrder", mock.Anything, 4).Return(chapterFixture(4), nil).Once()
				stars := 1
				pr.On("Get", mock.Anything, "user_1", 3).Return(&models.WordGameProgress{Stars: &stars}, nil).Once()
				pr.On("Get", mock.Anything, "user_1", 4).Return(nil, gorm.ErrRecordNotFound).Once()
				scorer.On("Score", mock.Anything, "the", audio, "audio/webm").Return(&pronunciation.Result{Score: 80}, nil).Once()
				pr.On("WithTx", mock.Anything).Return(pr).Once()
				pr.On("GetForUpdate", mock.Anything, "user_1", 4).Return(replayProgress(), nil).Once()
				pr.On("Save", mock.Anything, mock.AnythingOfType("*models.WordGameProgress")).Run(func(args mock.Arguments) {
					*saved = args.Get(1).(*models.WordGameProgress)
				}).Return(nil).Once()
				expectTxRun(t, tx)
			},
			wantSavedAttempts: 7,
			check: func(t *testing.T, got *responses.WordGameAttemptResponse) {
				assert.Nil(t, got.RunResult)
				assert.False(t, got.NewBest)
				require.NotNil(t, got.ChapterProgress)
				assert.Equal(t, 3, *got.ChapterProgress.Stars)
				assert.Equal(t, 90.0, *got.ChapterProgress.AvgScore)
				assert.Equal(t, responses.WordGameRun{Attempts: 1, Correct: 1}, got.Run)
				require.NotNil(t, got.PreviousBest)
				assert.Equal(t, 3, *got.PreviousBest.Stars)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chapters := mocks.NewMockWordGameChapterRepository(t)
			progress := mocks.NewMockWordGameProgressRepository(t)
			scorer := pronunciationmocks.NewMockScorer(t)
			tx := mocks.NewMockTransactionManager(t)
			guard := pronunciation.NewInflightGuard(1)
			var saved *models.WordGameProgress
			tt.setup(chapters, progress, scorer, tx, guard, &saved)
			svc := services.NewWordGameService(chapters, progress, scorer, guard, tx)
			got, err := svc.Attempt(ctx, "user_1", tt.order, audio, "audio/webm")
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			if tt.wantSavedAttempts > 0 {
				require.NotNil(t, saved)
				assert.Equal(t, tt.wantSavedAttempts, saved.TotalAttempts, "total attempts keep summing across runs")
			}
			tt.check(t, got)
		})
	}
}

func expectTxRun(t *testing.T, tx *mocks.MockTransactionManager) {
	t.Helper()
	tx.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		fn, ok := args.Get(1).(func(*gorm.DB) error)
		require.True(t, ok)
		require.NoError(t, fn(nil))
	}).Return(nil).Once()
}
