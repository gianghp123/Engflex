//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

// TestVocabularySearchRankingIntegration pins the emitted SQL against a real
// Postgres: exact term key, then prefix, then substring, with a stable length
// tiebreak. Run with `go test -tags integration ./internal/database/repositories/tests`.
func TestVocabularySearchRankingIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	repo := repositories.NewVocabularyItemRepository(tx)
	base := fmt.Sprintf("r%dcache", time.Now().UnixNano())
	exact := base
	prefix := base + " invalidation"
	substring := "xx" + base
	unrelated := "zzunrelated"
	for _, term := range []string{exact, prefix, substring, unrelated} {
		require.NoError(t, tx.Create(&models.VocabularyItem{
			Term: term, Definition: "ranking fixture", CEFR: cefrPtr(enums.CEFRB1),
			Status: enums.PublishStatusPublished,
		}).Error)
	}

	rows, err := repo.List(ctx, repositories.VocabularyItemFilter{Search: base, Limit: 10})
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, exact, rows[0].Term)
	assert.Equal(t, prefix, rows[1].Term)
	assert.Equal(t, substring, rows[2].Term)

	prefixRows, err := repo.ListByTermKeyPrefix(ctx, base, 10)
	require.NoError(t, err)
	require.Len(t, prefixRows, 2)
	assert.Equal(t, exact, prefixRows[0].Term)
	assert.Equal(t, prefix, prefixRows[1].Term)
}

func cefrPtr(v enums.CEFR) *enums.CEFR { return &v }
