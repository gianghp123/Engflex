package tests

import (
	"testing"

	"github.com/stretchr/testify/mock"

	"engflex-api/internal/database/repositories/mocks"
)

// newStateRepo keeps non-state tests focused: state calls are allowed but not
// required, so adding the repository to the service constructor does not
// rewrite every existing expectation.
func newStateRepo(t *testing.T) *mocks.MockAttemptActivityStateRepository {
	t.Helper()
	m := mocks.NewMockAttemptActivityStateRepository(t)
	m.EXPECT().ListByAttempt(mock.Anything, mock.Anything).Return(nil, nil).Maybe()
	m.EXPECT().Upsert(mock.Anything, mock.Anything).Return(nil).Maybe()
	m.EXPECT().DeleteByAttempt(mock.Anything, mock.Anything).Return(nil).Maybe()
	m.EXPECT().DeleteByAttemptAndActivity(mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	m.EXPECT().DeleteByAttemptAndActivityIDs(mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	return m
}
