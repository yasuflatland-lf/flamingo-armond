package usecase

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/textdic"
)

func citextImportKey(s string) string { return domain.CardText(s).MatchKey() }

var importKeys = map[string]func(string) string{
	"identity": identityKey,
	"citext":   citextImportKey,
}

func genImportWords() *rapid.Generator[[]textdic.ParsedWord] {
	front := rapid.SampledFrom([]string{"Drive", "drive", "DRIVE", "cat", "Cat", "x", "café", "CAFÉ"})
	back := rapid.SampledFrom([]string{"b1", "b2", "b3", "b4"})
	return rapid.Custom(func(t *rapid.T) []textdic.ParsedWord {
		words := make([]textdic.ParsedWord, rapid.IntRange(0, 8).Draw(t, "count"))
		for i := range words {
			words[i] = textdic.ParsedWord{Front: front.Draw(t, "front"), Back: back.Draw(t, "back"), Line: i + 1}
		}
		return words
	})
}

// A word survives exactly when no later word has the same conflict key.
func expectedImportWords(words []textdic.ParsedWord, key func(string) string) (kept []textdic.ParsedWord, droppedLines []int) {
	for i, word := range words {
		if slices.ContainsFunc(words[i+1:], func(later textdic.ParsedWord) bool {
			return key(later.Front) == key(word.Front)
		}) {
			droppedLines = append(droppedLines, word.Line)
		} else {
			kept = append(kept, word)
		}
	}
	return kept, droppedLines
}

func TestDedupeByKey_Property_LastOccurrenceWins(t *testing.T) {
	t.Parallel()
	for name, key := range importKeys {
		t.Run(name, func(t *testing.T) {
			rapid.Check(t, func(t *rapid.T) {
				words := genImportWords().Draw(t, "words")
				want, droppedLines := expectedImportWords(words, key)
				wordKey := func(w textdic.ParsedWord) string { return key(w.Front) }
				kept, drops := dedupeByKey(words, wordKey, duplicateFrontDiagnostic)
				require.True(t, slices.Equal(want, kept), "got %v, want %v", kept, want)
				require.Len(t, drops, len(words)-len(kept))

				winningBack := make(map[string]string)
				for _, w := range kept {
					require.NotContains(t, winningBack, wordKey(w))
					winningBack[wordKey(w)] = w.Back
				}
				var lines []int
				for _, d := range drops {
					require.Contains(t, droppedLines, d.Line)
					w := words[d.Line-1]
					require.Equal(t, w.Front, d.Front)
					require.Equal(t, w.Back, d.Back)
					require.Equal(t, CardImportErrKindDuplicate, d.Kind)
					require.Contains(t, d.Message, winningBack[wordKey(w)])
					lines = append(lines, d.Line)
				}
				require.ElementsMatch(t, droppedLines, lines)

				again, moreDrops := dedupeByKey(kept, wordKey, duplicateFrontDiagnostic)
				require.Equal(t, kept, again)
				require.Empty(t, moreDrops)
			})
		})
	}
}

func TestRunCardImport_Property_UpsertsOnlySurvivors(t *testing.T) {
	t.Parallel()
	type row struct{ front, back string }
	for name, key := range importKeys {
		t.Run(name, func(t *testing.T) {
			rapid.Check(t, func(t *rapid.T) {
				words := genImportWords().Draw(t, "words")
				kept, droppedLines := expectedImportWords(words, key)
				var upserted []row
				res, err := runCardImport(context.Background(), b64("ignored"), cardImportPipeline[row]{
					process: func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error) {
						return words, nil, nil
					},
					dedupeKey: key,
					newRow: func(front, back domain.CardText, _ time.Time) (row, error) {
						return row{string(front), string(back)}, nil
					},
					upsert: func(_ context.Context, _ repository.Tx, rows []row) (repository.UpsertManyTxResult, error) {
						upserted = append(upserted, rows...)
						return repository.UpsertManyTxResult{}, nil
					},
				})
				require.NoError(t, err)
				require.Len(t, res.Errors, len(droppedLines))
				require.Len(t, upserted, len(kept))
				for i, w := range kept {
					require.Equal(t, row{w.Front, w.Back}, upserted[i])
				}
			})
		})
	}
}

func TestComputeSyncPlan_Property_DedupeLastWins(t *testing.T) {
	t.Parallel()
	pageID := rapid.SampledFrom([]string{"page-1", "page-2", "page-3"})
	invalidBack := strings.Repeat("x", 501)
	rapid.Check(t, func(t *rapid.T) {
		words := genImportWords().Draw(t, "words")
		rows := make([]ParsedRow, len(words))
		var valid []textdic.ParsedWord
		for i, w := range words {
			if rapid.Bool().Draw(t, "invalid") {
				w.Back = invalidBack
			} else {
				valid = append(valid, w)
			}
			rows[i] = ParsedRow{Front: w.Front, Back: w.Back, Line: w.Line, SourcePageID: pageID.Draw(t, "page")}
		}
		kept, droppedLines := expectedImportWords(valid, citextImportKey)
		wantRows := make([]ParsedRow, 0, len(kept))
		for _, w := range kept {
			wantRows = append(wantRows, rows[w.Line-1])
		}

		plan := computeSyncPlan(rows, nil, 0, testPlanCardgroupID, testSyncNow)
		require.Equal(t, wantRows, plan.Rows)
		wantKeys := make(map[string]struct{})
		require.Len(t, plan.DomainSkips, len(words)-len(valid))
		require.Len(t, plan.Cards, len(kept))
		for i, w := range kept {
			wantKeys[citextImportKey(w.Front)] = struct{}{}
			require.Equal(t, w.Front, string(plan.Cards[i].Front))
			require.Equal(t, w.Back, string(plan.Cards[i].Back))
			require.Equal(t, w.Line-1, plan.Cards[i].Position)
		}
		require.Equal(t, wantKeys, plan.KeepFronts)
		var lines []int
		for _, d := range plan.ParseErrors {
			require.Equal(t, CardImportErrKindDuplicate, d.Kind)
			lines = append(lines, d.Line)
		}
		require.ElementsMatch(t, droppedLines, lines)
	})
}
