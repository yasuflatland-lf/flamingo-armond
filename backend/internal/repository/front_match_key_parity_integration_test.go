package repository_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

// TestCardTextMatchKey_AgreesWithPostgresFold pins the CardText.MatchKey
// precondition relied on by Notion sync dedupe and prune and by
// CountMatchingFrontsFold. The database LC_CTYPE must be a Unicode-aware
// UTF-8 locale. Under C or POSIX, cases that rely on non-ASCII lowercasing
// would fail.
func TestCardTextMatchKey_AgreesWithPostgresFold(t *testing.T) {
	var ctype string
	require.NoError(t, testDB.GORM.Raw("SELECT datctype FROM pg_database WHERE datname = current_database()").Scan(&ctype).Error)
	t.Logf("PostgreSQL datctype: %s", ctype)

	tests := []struct {
		name      string
		a, b      string
		wantMatch bool
	}{
		{"ASCII", "Drive", "drive", true},
		{"accented Latin", "caf\u00e9", "CAF\u00c9", true},
		{"dotted I", "\u0130", "i", true},
		{"sharp S vs uppercase pair", "\u00df", "SS", false},
		{"sharp S vs lowercase pair", "\u00df", "ss", false},
		{"capital vs lowercase sigma", "\u03a3", "\u03c3", true},
		{"lowercase vs final sigma", "\u03c3", "\u03c2", false},
		{"capital vs final sigma", "\u03a3", "\u03c2", false},
		{"Kelvin sign", "\u212a", "k", true},
		{"uppercase DZ with caron", "\u01c4", "\u01c6", true},
		{"titlecase DZ with caron", "\u01c5", "\u01c6", true},
		{"fullwidth Latin", "\uff21", "\uff41", true},
		{"Roman numeral", "\u216b", "\u217b", true},
		{"Cherokee", "\u13a0", "\uab70", true},
		{"uncased Han", "\u732b", "\u732b", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.wantMatch, domain.CardText(tt.a).MatchKey() == domain.CardText(tt.b).MatchKey(),
				"MatchKey equality for %q and %q", tt.a, tt.b)

			var equal bool
			require.NoError(t, testDB.GORM.Raw("SELECT ?::citext = ?::citext", tt.a, tt.b).Scan(&equal).Error)
			require.Equal(t, tt.wantMatch, equal, "citext equality for %q and %q", tt.a, tt.b)

			for _, input := range []string{tt.a, tt.b} {
				var lower string
				require.NoError(t, testDB.GORM.Raw("SELECT lower(?)", input).Scan(&lower).Error)
				require.Equal(t, lower, domain.CardText(input).MatchKey(), "lower(%q)", input)
			}
		})
	}
}
