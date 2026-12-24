package domain

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

const canonicalTestID = "abcdef12-3456-789a-bcde-123456789abc"

func TestCanonicalID_AcceptsHyphenatedFormInEitherCase(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{canonicalTestID, strings.ToUpper(canonicalTestID), "AbCdEf12-3456-789A-bcDe-123456789abC"} {
		got, ok := CanonicalID(raw)
		require.True(t, ok)
		require.Equal(t, canonicalTestID, got)
	}
}

func TestCanonicalID_RejectsOtherSpellings(t *testing.T) {
	t.Parallel()
	const id = canonicalTestID
	for _, raw := range []string{
		"", "{" + id + "}", strings.ReplaceAll(id, "-", ""), "urn:uuid:" + id,
		"abcd-ef12-3456-789a-bcde-1234-5678-9abc", " " + id, id + " ",
		id[:35], id + "0", "z" + id[1:], "abcdef1-23456-789a-bcde-123456789abc", "not-a-uuid",
	} {
		got, ok := CanonicalID(raw)
		require.False(t, ok, "accepted %q", raw)
		require.Empty(t, got)
	}
}

func checkParsedID[T IDType](t *testing.T) {
	t.Helper()
	got, ok := ParseID[T](strings.ToUpper(canonicalTestID))
	require.True(t, ok)
	require.Equal(t, T(canonicalTestID), got)
}

func TestParseID_ReturnsCanonicalValueForEveryIDType(t *testing.T) {
	t.Parallel()
	checkParsedID[UserID](t)
	checkParsedID[CardgroupID](t)
	checkParsedID[CardID](t)
	checkParsedID[MasterCardgroupID](t)
	checkParsedID[MasterCardID](t)
	checkParsedID[RoleID](t)
}

func TestCanonicalID_Property_IdempotentAndCaseInsensitive(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		id := uuid.UUID(rapid.SliceOfN(rapid.Byte(), 16, 16).Draw(t, "uuid")).String()
		lower, ok := CanonicalID(id)
		require.True(t, ok)
		require.Equal(t, id, lower)
		upper, ok := CanonicalID(strings.ToUpper(id))
		require.True(t, ok)
		require.Equal(t, lower, upper)
		again, ok := CanonicalID(upper)
		require.True(t, ok)
		require.Equal(t, upper, again)
	})
}
