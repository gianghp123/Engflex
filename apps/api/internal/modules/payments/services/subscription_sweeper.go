package services

import (
	"context"
	"log/slog"
	"time"

	"engflex-api/internal/common"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
)

// StartSubscriptionSweeper marks active-but-expired subscriptions once a
// minute until the context is cancelled. Started exactly once from the
// payments module wiring (process lifetime); failures are logged and the
// loop survives, mirroring UsageService.StartSweeper.
func StartSubscriptionSweeper(ctx context.Context, subs repositories.SubscriptionRepository) {
	ticker := time.NewTicker(common.SweeperInterval)
	go func() {
		for {
			select {
			case <-ctx.Done():
				ticker.Stop()
				return
			case <-ticker.C:
				n, err := subs.MarkExpired(ctx, time.Now().UTC())
				if err != nil {
					appErr := common.Internal()
					logger.Report(ctx, "subscription expiry sweep failed", appErr, "cause", err.Error())
					continue
				}
				if n > 0 {
					slog.InfoContext(ctx, "subscriptions expired", "count", n)
				}
			}
		}
	}()
}
