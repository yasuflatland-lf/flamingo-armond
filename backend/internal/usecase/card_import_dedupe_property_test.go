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
				diagnostic := func(a, b textdic.ParsedWord) CardImportError {
					return duplicateFrontDiagnostic(
						importRow{a.Line, domain.CardText(a.Front), domain.CardText(a.Back)},
						importRow{b.Line, domain.CardText(b.Front), domain.CardText(b.Back)},
					)
				}
				kept, drops := dedupeByKey(words, wordKey, diagnostic)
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

				again, moreDrops := dedupeByKey(kept, wordKey, diagnostic)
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
				res, err := runCardImport(context.Background(), ImportText{Text: "ignored"}, cardImportPipeline[row]{
					process: func(string) ([]textdic.ParsedWord, []textdic.ValidationError) {
						return words, nil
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

func TestCardImport_Property_PreviewMatchesImport(t *testing.T) {
	t.Parallel()
	for _, target := range []CardImportTarget{CardImportTargetCardgroup, CardImportTargetMasterCardgroup} {
		t.Run(string(target), func(t *testing.T) {
			rapid.Check(t, func(rt *rapid.T) {
				line := rapid.SampledFrom([]string{
					"apple " + uniqueBack(1), "Apple " + uniqueBack(2), "apple " + uniqueBack(3),
					"banana " + uniqueBack(4), "orphan", uniqueBack(5), "apple " + jpRunes(501),
				})
				lines := rapid.SliceOfN(line, 1, 20).Draw(rt, "lines")
				payload := ImportText{Text: strings.Join(lines, "\n")}
				ctx := authedCtx("user-1")
				tx, _ := dictTxRunner()
				repo := &mockDictCardRepo{}
				uc := NewCardImportUsecase(ownedCardImportCardgroupRepo("user-1"), repo, tx)
				preview, err := uc.Validate(ctx, ValidateCardImportInput{Payload: payload, Target: target})
				require.NoError(rt, err)
				type pair struct{ front, back domain.CardText }
				var written []pair
				var warnings []CardImportError
				if target == CardImportTargetMasterCardgroup {
					mc := &mockMasterCardWriteRepo{}
					master := newMasterCardImportUC(t, mc, tx, true, nil)
					out, err := master.ImportMasterCards(ctx, ImportMasterCardsInput{MasterCardgroupID: masterTestDeckID, Payload: payload})
					require.NoError(rt, err)
					warnings = out.Errors
					for _, c := range mc.upsertCaptured {
						written = append(written, pair{c.Front, c.Back})
					}
				} else {
					out, err := uc.Import(ctx, ImportCardsInput{CardgroupID: testCardgroupID, Payload: payload})
					require.NoError(rt, err)
					warnings = out.Errors
					for _, c := range repo.captured {
						written = append(written, pair{c.Front, c.Back})
					}
				}
				require.Equal(rt, preview.Errors, warnings)
				require.Equal(rt, len(written) > 0, preview.Valid)
				require.Len(rt, written, len(preview.ParsedCards))
				last := 0
				for i, c := range preview.ParsedCards {
					require.Greater(rt, c.Line, last)
					last = c.Line
					require.Equal(rt, pair{domain.CardText(c.Front), domain.CardText(c.Back)}, written[i])
				}
				for i := 1; i < len(warnings); i++ {
					require.LessOrEqual(rt, warnings[i-1].Line, warnings[i].Line)
				}
			})
		})
	}
}
