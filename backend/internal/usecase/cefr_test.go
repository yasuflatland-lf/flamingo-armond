package usecase_test

import (
	"testing"

	"backend/internal/usecase"

	"github.com/stretchr/testify/require"
)

func TestNewCEFRUsecase_NilClassifierPanics(t *testing.T) {
	t.Parallel()
	require.PanicsWithValue(t,
		"usecase: CEFRUsecase requires a non-nil classifier",
		func() { usecase.NewCEFRUsecase(nil) })
}
