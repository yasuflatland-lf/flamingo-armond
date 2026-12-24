package domain

import (
	"strings"

	"github.com/google/uuid"
)

// ID values are always lowercase, hyphenated UUIDs.
type UserID string
type CardgroupID string
type CardID string
type MasterCardgroupID string
type MasterCardID string
type RoleID string

type IDType interface {
	UserID | CardgroupID | CardID | MasterCardgroupID | MasterCardID | RoleID
}

func CanonicalID(raw string) (string, bool) {
	if len(raw) != 36 || uuid.Validate(raw) != nil {
		return "", false
	}
	return strings.ToLower(raw), true
}

func ParseID[T IDType](raw string) (T, bool) {
	id, ok := CanonicalID(raw)
	return T(id), ok
}
