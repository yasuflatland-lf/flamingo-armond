package usecase

import "backend/internal/usecase/ucerr"

// Without a positive first, the repository would apply an unrequested page size or silently drop the cursor.
func validateRelayArgs(first *int, after *PageCursor) error {
	if after != nil && (first == nil || *first <= 0) {
		return ucerr.NewValidationError("after", "after requires first")
	}
	return nil
}
