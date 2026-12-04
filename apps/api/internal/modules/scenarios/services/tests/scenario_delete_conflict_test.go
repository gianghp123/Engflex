package tests

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/scenarios/services"
)

// Deleting a scenario referenced by conversations hits the RESTRICT FK
// (23503) and must surface 409 "in use", not 404.
func TestScenarioService_DeleteMapsFKToConflict(t *testing.T) {
	repo := repomocks.NewMockScenarioRepository(t)
	repo.On("Delete", mock.Anything, "scenario-1").Return(&pgconn.PgError{Code: "23503"}).Once()
	svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

	err := svc.Delete(context.Background(), "scenario-1")
	requireAppError(t, err, 409)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "scenario is in use; unpublish it instead")
}
