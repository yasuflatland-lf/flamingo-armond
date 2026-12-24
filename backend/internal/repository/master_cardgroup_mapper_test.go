package repository

// IsPublished would silently hide a deck with a corrupt status.

import (
	"testing"
	"time"
)

func TestMasterCardgroupToDomain_InvalidStatus_ReturnsError(t *testing.T) {
	t.Parallel()
	row := gormMasterCardgroup{
		ID:        "00000000-0000-0000-0000-000000000001",
		Name:      "Garbage Status Deck",
		Version:   1,
		Status:    "garbage",
		SortOrder: 0,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	got, err := masterCardgroupToDomain(row)
	if err == nil {
		t.Fatalf("expected an error for invalid status, got nil (mapper returned %+v)", got)
	}
	if got != nil {
		t.Fatalf("expected nil aggregate on error, got %+v", got)
	}
}
