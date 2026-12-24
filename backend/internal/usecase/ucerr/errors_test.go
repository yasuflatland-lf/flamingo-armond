package ucerr

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewValidationError_PanicsOnEmptyField(t *testing.T) {
	t.Parallel()
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		NewValidationError("", "some message")
	}()
	require.NotNil(t, recovered)
	assert.Equal(t, "ucerr.NewValidationError: field must be non-empty", recovered)
}

func TestErrorStrings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"validation", NewValidationError("after", "cursor not found"), "usecase: validation: after: cursor not found"},
		{"forbidden", NewForbiddenError("only admin can demote"), "usecase: forbidden: only admin can demote"},
		{"empty forbidden message", NewForbiddenError(""), "usecase: forbidden: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.err.Error())
		})
	}
}
