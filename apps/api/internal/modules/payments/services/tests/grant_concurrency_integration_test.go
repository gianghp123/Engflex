//go:build integration

// Concurrent activation (fault F1 residual): two Grants for the same user
// fired concurrently must serialize on the per-user advisory lock, so the
// second extends the first — both succeed and the max expiry is ~two months
// out, never a single month written twice.
package tests

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"engflex-api/internal/database/repositories"
	"engflex-api/internal/modules/payments/dtos/requests"
	"engflex-api/internal/modules/payments/services"
)

func newGrantIntegrationDB(t *testing.T) *gorm.DB {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; usage integration suite requires a migrated Postgres")
	}
	db, err := gorm.Open(postgres.Open(url), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	require.NoError(t, err)
	return db
}

func TestConcurrentGrantsExtend(t *testing.T) {
	db := newGrantIntegrationDB(t)
	ctx := context.Background()

	// The 1m plan row is seeded by the plans migration; ensure it exists so
	// the test is robust on a freshly migrated database.
	require.NoError(t, db.Exec(
		`INSERT INTO plans (plan, months, amount, currency) VALUES ('1m', 1, 99000, 'VND') ON CONFLICT (plan) DO NOTHING`).Error)

	user := fmt.Sprintf("it_grant_%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM subscriptions WHERE user_id = ?", user).Error
	})

	svc := services.NewSubscriptionService(
		repositories.NewSubscriptionRepository(db),
		repositories.NewPlanRepository(db),
		repositories.NewTransactionManager(db),
	)

	const callers = 2
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := svc.Grant(ctx, user, requests.GrantSubscription{Plan: "1m"})
			errs[i] = err
		}(i)
	}
	close(start)
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err, "both concurrent grants succeed")
	}

	type expiry struct {
		ExpiresAt time.Time
	}
	var rows []expiry
	require.NoError(t, db.Raw(
		"SELECT expires_at FROM subscriptions WHERE user_id = ? AND status = 'active'", user).Scan(&rows).Error)
	require.Len(t, rows, 2, "both grants leave an active row")

	max := rows[0].ExpiresAt
	for _, r := range rows[1:] {
		if r.ExpiresAt.After(max) {
			max = r.ExpiresAt
		}
	}
	require.True(t, max.After(time.Now().AddDate(0, 1, 25)),
		"the second grant extends the first: max expiry %v is ~two months out", max)
}
