package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/wordgame/dtos/responses"
	"engflex-api/internal/utils"
	"engflex-api/internal/voice/pronunciation"
)

type WordGameService interface {
	Map(ctx context.Context, userID string) (*responses.WordGameMap, error)
	World(ctx context.Context, world int) (*responses.WordGameWorldChapters, error)
	Chapter(ctx context.Context, userID string, order int) (*responses.WordGameChapterResponse, error)
	Attempt(ctx context.Context, userID string, order int, audio []byte, mime string) (*responses.WordGameAttemptResponse, error)
}

type wordGameService struct {
	chapters repositories.WordGameChapterRepository
	progress repositories.WordGameProgressRepository
	scorer   pronunciation.Scorer
	guard    *pronunciation.InflightGuard
	tx       repositories.TransactionManager
	now      func() time.Time
}

func NewWordGameService(chapters repositories.WordGameChapterRepository, progress repositories.WordGameProgressRepository, scorer pronunciation.Scorer, guard *pronunciation.InflightGuard, tx repositories.TransactionManager) WordGameService {
	return &wordGameService{chapters: chapters, progress: progress, scorer: scorer, guard: guard, tx: tx, now: time.Now}
}

func progressOrNil(p *models.WordGameProgress, err error) (*models.WordGameProgress, error) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (s *wordGameService) Map(ctx context.Context, userID string) (*responses.WordGameMap, error) {
	chapters, err := s.chapters.ListAll(ctx)
	if err != nil {
		appErr := common.FromDBError(err, "word game chapters")
		logger.Report(ctx, "list word game chapters failed", appErr)
		return nil, appErr
	}
	progress, err := s.progress.ListByUser(ctx, userID)
	if err != nil {
		appErr := common.FromDBError(err, "word game progress")
		logger.Report(ctx, "list word game progress failed", appErr, "userID", userID)
		return nil, appErr
	}
	out := responses.WordGameMap{
		Worlds:   make([]responses.WordGameWorld, 0),
		Total:    len(chapters),
		Progress: make([]responses.WordGameProgressEntry, 0),
	}
	for _, ch := range chapters {
		if len(out.Worlds) == 0 || out.Worlds[len(out.Worlds)-1].World != ch.World {
			out.Worlds = append(out.Worlds, responses.WordGameWorld{World: ch.World, First: ch.Ord, Count: 1})
			continue
		}
		out.Worlds[len(out.Worlds)-1].Count++
	}
	for _, p := range progress {
		if p.Stars == nil {
			continue
		}
		var entry responses.WordGameProgressEntry
		if err := utils.Map(&entry, p); err != nil {
			logger.Report(ctx, "map word game progress failed", common.Internal(), "order", p.ChapterOrder)
			return nil, common.Internal()
		}
		out.Progress = append(out.Progress, entry)
	}
	slog.InfoContext(ctx, "word game map loaded", "userID", userID, "worlds", len(out.Worlds), "passed", len(out.Progress))
	return &out, nil
}

func (s *wordGameService) World(ctx context.Context, world int) (*responses.WordGameWorldChapters, error) {
	if world < 1 {
		return nil, common.BadRequest("world must be positive")
	}
	chapters, err := s.chapters.ListByWorld(ctx, world)
	if err != nil {
		appErr := common.FromDBError(err, "word game world")
		logger.Report(ctx, "list word game world failed", appErr, "world", world)
		return nil, appErr
	}
	if len(chapters) == 0 {
		return nil, common.NotFound("word game world not found")
	}
	var cards []responses.WordGameChapterCard
	if err := utils.MapSlice(&cards, chapters); err != nil {
		logger.Report(ctx, "map word game world failed", common.Internal(), "world", world)
		return nil, common.Internal()
	}
	slog.InfoContext(ctx, "word game world loaded", "world", world, "count", len(cards))
	return &responses.WordGameWorldChapters{World: world, Chapters: cards}, nil
}

func (s *wordGameService) Chapter(ctx context.Context, userID string, order int) (*responses.WordGameChapterResponse, error) {
	if order < 1 {
		return nil, common.BadRequest("invalid chapter order")
	}
	ch, err := s.chapters.GetByOrder(ctx, order)
	if err != nil {
		appErr := common.FromDBError(err, "word game chapter")
		logger.Report(ctx, "get word game chapter failed", appErr, "order", order)
		return nil, appErr
	}
	total, err := s.chapters.Count(ctx)
	if err != nil {
		appErr := common.FromDBError(err, "word game chapters")
		logger.Report(ctx, "count word game chapters failed", appErr)
		return nil, appErr
	}
	cur, err := progressOrNil(s.progress.Get(ctx, userID, order))
	if err != nil {
		appErr := common.FromDBError(err, "word game progress")
		logger.Report(ctx, "load word game progress failed", appErr, "order", order)
		return nil, appErr
	}
	var prev *models.WordGameProgress
	if order > 1 {
		prev, err = progressOrNil(s.progress.Get(ctx, userID, order-1))
		if err != nil {
			appErr := common.FromDBError(err, "word game progress")
			logger.Report(ctx, "load previous word game progress failed", appErr, "order", order)
			return nil, appErr
		}
	}
	selfPassed := cur != nil && cur.Stars != nil
	previousPassed := prev != nil && prev.Stars != nil
	var dtoChapter responses.WordGameChapter
	if err := utils.Map(&dtoChapter, ch); err != nil {
		logger.Report(ctx, "map word game chapter failed", common.Internal(), "order", order)
		return nil, common.Internal()
	}
	if len(ch.Examples) > 0 {
		if err := utils.MapSlice(&dtoChapter.Examples, ch.Examples); err != nil {
			logger.Report(ctx, "map word game examples failed", common.Internal(), "order", order)
			return nil, common.Internal()
		}
	}
	out := &responses.WordGameChapterResponse{
		Chapter:  dtoChapter,
		Total:    int(total),
		Unlocked: IsUnlocked(order, previousPassed, selfPassed),
	}
	if cur != nil {
		out.Run = responses.WordGameRun{Attempts: cur.RunAttempts, Correct: cur.RunCorrect}
	}
	if selfPassed {
		var entry responses.WordGameProgressEntry
		if err := utils.Map(&entry, cur); err != nil {
			logger.Report(ctx, "map word game progress failed", common.Internal(), "order", order)
			return nil, common.Internal()
		}
		out.Progress = &entry
	}
	slog.InfoContext(ctx, "word game chapter loaded", "userID", userID, "order", order, "unlocked", out.Unlocked)
	return out, nil
}

func (s *wordGameService) Attempt(ctx context.Context, userID string, order int, audio []byte, mime string) (*responses.WordGameAttemptResponse, error) {
	if order < 1 {
		return nil, common.BadRequest("invalid chapter order")
	}
	ch, err := s.chapters.GetByOrder(ctx, order)
	if err != nil {
		appErr := common.FromDBError(err, "word game chapter")
		logger.Report(ctx, "load word game chapter failed", appErr, "order", order)
		return nil, appErr
	}
	if order > 1 {
		prev, err := progressOrNil(s.progress.Get(ctx, userID, order-1))
		if err != nil {
			appErr := common.FromDBError(err, "word game progress")
			logger.Report(ctx, "load previous word game progress failed", appErr, "order", order)
			return nil, appErr
		}
		self, err := progressOrNil(s.progress.Get(ctx, userID, order))
		if err != nil {
			appErr := common.FromDBError(err, "word game progress")
			logger.Report(ctx, "load word game progress failed", appErr, "order", order)
			return nil, appErr
		}
		if !IsUnlocked(order, prev != nil && prev.Stars != nil, self != nil && self.Stars != nil) {
			return nil, common.Conflict("chapter locked")
		}
	}
	if !s.guard.Acquire(userID) {
		return nil, common.TooManyRequests("pronunciation scoring is busy").WithCode(common.CodeRateLimited)
	}
	defer s.guard.Release(userID)
	scored, err := s.scorer.Score(ctx, ch.Text, audio, mime)
	if err != nil {
		var appErr *common.AppError
		if errors.As(err, &appErr) {
			logger.Report(ctx, "word game score failed", appErr, "order", order)
			return nil, appErr
		}
		appErr = common.FromDBError(err, "pronunciation")
		logger.Report(ctx, "word game score failed", appErr, "order", order)
		return nil, appErr
	}
	totalErrors := len(scored.Errors)
	findings := pronunciation.GateErrorsForTarget(scored.Errors)
	var resp responses.WordGameAttemptResponse
	if err := utils.Map(&resp, scored); err != nil {
		logger.Report(ctx, "map word game attempt failed", common.Internal(), "order", order)
		return nil, common.Internal()
	}
	if err := utils.MapSlice(&resp.Findings, findings); err != nil {
		logger.Report(ctx, "map word game findings failed", common.Internal(), "order", order)
		return nil, common.Internal()
	}
	resp.Threshold = CorrectScoreThreshold
	resp.Correct = IsCorrect(scored.Score)
	resp.TotalErrors = totalErrors

	txErr := s.tx.Run(ctx, func(db *gorm.DB) error {
		progressRepo := s.progress.WithTx(db)
		cur, err := progressOrNil(progressRepo.GetForUpdate(ctx, userID, order))
		if err != nil {
			return err
		}
		if cur == nil {
			cur = &models.WordGameProgress{UserID: userID, ChapterOrder: order}
		}
		var previousBest *responses.WordGameProgressEntry
		if cur.Stars != nil {
			var entry responses.WordGameProgressEntry
			if err := utils.Map(&entry, cur); err != nil {
				return err
			}
			previousBest = &entry
		}
		runResult, newBest := ApplyAttempt(cur, scored.Score, s.now())
		if err := progressRepo.Save(ctx, cur); err != nil {
			return err
		}
		resp.Run = responses.WordGameRun{Attempts: cur.RunAttempts, Correct: cur.RunCorrect}
		resp.NewBest = newBest
		resp.PreviousBest = previousBest
		if runResult != nil {
			resp.RunResult = &responses.WordGameRunResult{
				Stars: runResult.Stars, AvgScore: runResult.AvgScore,
				BestScore: runResult.BestScore, Attempts: runResult.Attempts,
			}
		}
		if cur.Stars != nil {
			var entry responses.WordGameProgressEntry
			if err := utils.Map(&entry, cur); err != nil {
				return err
			}
			resp.ChapterProgress = &entry
		}
		return nil
	})
	if txErr != nil {
		var appErr *common.AppError
		if errors.As(txErr, &appErr) {
			return nil, appErr
		}
		appErr = common.FromDBError(txErr, "word game progress")
		logger.Report(ctx, "record word game attempt failed", appErr, "order", order)
		return nil, appErr
	}
	slog.InfoContext(ctx, "word game attempt scored", "userID", userID, "order", order, "score", resp.Score, "correct", resp.Correct, "runCompleted", resp.RunResult != nil)
	return &resp, nil
}
