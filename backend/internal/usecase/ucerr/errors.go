// Package ucerr keeps gqlerr independent of the parent usecase package.
package ucerr

import "errors"

var ErrDisplayNameMissing = errors.New("usecase: display name missing")
var ErrUnauthenticated = errors.New("usecase: not authenticated")

// Pointer receivers prevent value errors from bypassing errors.As checks for pointer types.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return "usecase: validation: " + e.Field + ": " + e.Message
}

type ForbiddenError struct {
	Message string
}

func (e *ForbiddenError) Error() string {
	return "usecase: forbidden: " + e.Message
}

// The frontend cannot associate an empty field name with an input.
func NewValidationError(field, message string) *ValidationError {
	if field == "" {
		panic("ucerr.NewValidationError: field must be non-empty")
	}
	return &ValidationError{Field: field, Message: message}
}

// The frontend supplies fallback text for empty messages.
func NewForbiddenError(message string) *ForbiddenError {
	return &ForbiddenError{Message: message}
}
