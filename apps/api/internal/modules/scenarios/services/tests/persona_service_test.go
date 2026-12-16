package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/scenarios/dtos/requests"
	"engflex-api/internal/modules/scenarios/services"
)

func TestPersonaGetByID(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		setup   func(*repomocks.MockPersonaRepository)
		wantErr int
	}{
		{
			name: "unknown id maps to 404",
			id:   "00000000-0000-0000-0000-000000000000",
			setup: func(repo *repomocks.MockPersonaRepository) {
				repo.On("GetByID", mock.Anything, "00000000-0000-0000-0000-000000000000").
					Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantErr: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repomocks.NewMockPersonaRepository(t)
			tt.setup(repo)
			svc := services.NewPersonaService(repo, nil)

			_, err := svc.GetByID(context.Background(), tt.id)

			requireAppError(t, err, tt.wantErr)
		})
	}
}

// An admin caller also gets the delete-impact block (B9): a scenarios count
// computed per persona, since there is no persona detail route to attach it
// to — the admin table lists and deletes directly.
func TestPersonaList_AdminGetsUsageBlock(t *testing.T) {
	personaID := "11111111-1111-1111-1111-111111111111"
	repo := repomocks.NewMockPersonaRepository(t)
	scenarios := repomocks.NewMockScenarioRepository(t)
	repo.On("List", mock.Anything, 10, 0).
		Return([]*models.Persona{{ID: personaID}}, nil)
	repo.On("Count", mock.Anything).Return(int64(1), nil)
	scenarios.On("CountByPersona", mock.Anything, personaID).Return(int64(3), nil)

	svc := services.NewPersonaService(repo, scenarios)
	items, _, err := svc.List(context.Background(), requests.ListPersonas{}, true)
	require.NoError(t, err)
	require.Len(t, items[0].Usage, 1)
	require.Equal(t, int64(3), items[0].Usage[0].Count)
}

func TestPersonaList_NonAdminNoUsageBlock(t *testing.T) {
	personaID := "11111111-1111-1111-1111-111111111111"
	repo := repomocks.NewMockPersonaRepository(t)
	repo.On("List", mock.Anything, 10, 0).
		Return([]*models.Persona{{ID: personaID}}, nil)
	repo.On("Count", mock.Anything).Return(int64(1), nil)

	svc := services.NewPersonaService(repo, nil)
	items, _, err := svc.List(context.Background(), requests.ListPersonas{}, false)
	require.NoError(t, err)
	require.Nil(t, items[0].Usage)
}
