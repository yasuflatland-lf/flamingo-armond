package repository_test

import (
	"context"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/repository"
)

// PostgreSQL char_length counts seven code points for this single grapheme.
const zwjFamily = "\U0001F468\u200D\U0001F469\u200D\U0001F467\u200D\U0001F466"

func maxGraphemeText(n int) string { return strings.Repeat(zwjFamily, n) }

func TestZWJEmojiAtGraphemeCap_CodePointExpansion(t *testing.T) {
	t.Parallel()
	s := maxGraphemeText(domain.CardTextMax)
	require.Equal(t, domain.CardTextMax, domain.GraphemeCount(s))
	require.Equal(t, domain.CardTextMax*7, len([]rune(s)))
}

func TestCardRepository_ZWJEmojiAtGraphemeCap_RoundTrips(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	capText := maxGraphemeText(domain.CardTextMax)
	card := newCard(cg.ID, capText, capText)
	require.NoError(t, repo.Create(ctx, card))

	got, err := repo.FindByID(ctx, card.ID)
	require.NoError(t, err)
	require.Equal(t, capText, got.Front.String())
	require.Equal(t, capText, got.Back.String())

	newFront := maxGraphemeText(domain.CardTextMax-1) + "a"
	updated, err := repo.Update(ctx, card.ID, repository.CardUpdate{Front: &newFront})
	require.NoError(t, err)
	require.Equal(t, newFront, updated.Front.String())
}

func TestCardRepository_IndicConjunctAtGraphemeCap_RoundTrips(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	const kssa = "\u0915\u094D\u0937"
	capText := strings.Repeat(kssa, domain.CardTextMax)
	card := newCard(cg.ID, capText, capText)
	require.NoError(t, repo.Create(ctx, card))

	got, err := repo.FindByID(ctx, card.ID)
	require.NoError(t, err)
	require.Equal(t, capText, got.Front.String())
	require.Equal(t, capText, got.Back.String())

	// Changing both fields exposes updates that silently skip either one.
	shortText := "short"
	updated, err := repo.Update(ctx, card.ID, repository.CardUpdate{Front: &shortText, Back: &shortText})
	require.NoError(t, err)
	require.Equal(t, shortText, updated.Front.String())
	require.Equal(t, shortText, updated.Back.String())

	updated, err = repo.Update(ctx, card.ID, repository.CardUpdate{Front: &capText, Back: &capText})
	require.NoError(t, err)
	require.Equal(t, capText, updated.Front.String())
	require.Equal(t, capText, updated.Back.String())
}

func TestCardgroupRepository_ZWJEmojiAtGraphemeCap_RoundTrips(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	capName := maxGraphemeText(domain.CardgroupNameMax)
	cg := newCardgroup(ownerID, capName)
	seedCardgroup(t, ctx, cg)

	got, err := repo.FindByID(ctx, string(cg.ID))
	require.NoError(t, err)
	require.Equal(t, capName, got.Name.String())

	newName := maxGraphemeText(domain.CardgroupNameMax-1) + "a"
	updated, err := repo.Update(ctx, string(cg.ID), repository.CardgroupUpdate{Name: &newName})
	require.NoError(t, err)
	require.Equal(t, newName, updated.Name.String())
}

func TestDomainRejectsOverCapEmojiBeforeReachingDB(t *testing.T) {
	t.Parallel()

	_, err := domain.ParseCardFront(maxGraphemeText(domain.CardTextMax + 1))
	require.ErrorIs(t, err, domain.ErrCardFrontTooLong)

	_, err = domain.ParseCardgroupName(maxGraphemeText(domain.CardgroupNameMax + 1))
	require.ErrorIs(t, err, domain.ErrCardgroupNameTooLong)
}

func TestCardRepository_CheckViolation_ClassifiesAsTextLengthError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	overBound := strings.Repeat("a", 20001)
	card := newCard(cg.ID, overBound, "back")

	err := repo.Create(ctx, card)
	require.Error(t, err)

	var v *repository.TextLengthViolationError
	require.ErrorAs(t, err, &v)
	require.Equal(t, "front", v.Field)
	require.Equal(t, "cards_front_length", v.Constraint)
}

func TestCardgroupRepository_Update_CheckViolation_ClassifiesAsTextLengthError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	overBound := strings.Repeat("a", 2001)

	cg := newCardgroup(ownerID, "Within Bounds")
	seedCardgroup(t, ctx, cg)

	_, err := repo.Update(ctx, string(cg.ID), repository.CardgroupUpdate{Name: &overBound})
	require.Error(t, err)
	var updated *repository.TextLengthViolationError
	require.ErrorAs(t, err, &updated)
	require.Equal(t, "name", updated.Field)
	require.Equal(t, "cardgroups_name_length", updated.Constraint)
}

func TestCardgroupRepository_CreateTx_CheckViolation_ClassifiesAsTextLengthError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	repo := repository.NewCardgroupRepository(testDB.GORM)

	overBound := strings.Repeat("a", 2001)
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return repo.CreateTx(ctx, repository.NewTxForTest(tx), newCardgroup(ownerID, overBound))
	})
	require.Error(t, err)

	var v *repository.TextLengthViolationError
	require.ErrorAs(t, err, &v)
	require.Equal(t, "name", v.Field)
	require.Equal(t, "cardgroups_name_length", v.Constraint)
}

func TestCardRepository_UpsertManyTx_CheckViolation_ClassifiesAsTextLengthError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	overBound := strings.Repeat("a", 10001)
	err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), []*domain.Card{
			newCard(cg.ID, "upsert-cap-front", overBound),
		})
		return txErr
	})
	require.Error(t, err)

	var v *repository.TextLengthViolationError
	require.ErrorAs(t, err, &v)
	require.Equal(t, "back", v.Field)
	require.Equal(t, "cards_back_length", v.Constraint)
}

func TestTextLengthCheckViolation_ClassifiesOnEveryWriter(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := testDB.GORM
	cardRepo := repository.NewCardRepository(db)
	masterCardRepo := repository.NewMasterCardRepository(db)
	masterCardgroupRepo := repository.NewMasterCardgroupRepository(db)
	runTx := repository.NewTxRunner(db)

	group := insertCardgroup(t, ctx, insertAuthUser(t, ctx))
	card := newCard(group.ID, "front", "back")
	require.NoError(t, cardRepo.Create(ctx, card))
	masterGroup := insertMCGForCardTest(t, ctx, "Length check")
	masterCard := newMasterCard(masterGroup.ID, "front", "back", 0)
	createMasterCardForTest(t, ctx, masterCardRepo, masterCard)

	back := strings.Repeat("a", 10001)
	name := strings.Repeat("a", 2001)
	tests := []struct {
		writer     string
		constraint string
		field      string
		write      func() error
	}{
		{
			writer:     "card.Update",
			constraint: "cards_back_length",
			field:      "back",
			write: func() error {
				_, err := cardRepo.Update(ctx, card.ID, repository.CardUpdate{Back: &back})
				return err
			},
		},
		{
			writer:     "masterCard.CreateTx",
			constraint: "master_cards_back_length",
			field:      "back",
			write: func() error {
				return runTx(ctx, func(tx repository.Tx) error {
					return masterCardRepo.CreateTx(ctx, tx, newMasterCard(masterGroup.ID, "create", back, 1))
				})
			},
		},
		{
			writer:     "masterCard.UpdateTx",
			constraint: "master_cards_back_length",
			field:      "back",
			write: func() error {
				return runTx(ctx, func(tx repository.Tx) error {
					_, err := masterCardRepo.UpdateTx(ctx, tx, masterCard.ID, repository.MasterCardUpdate{Back: &back})
					return err
				})
			},
		},
		{
			writer:     "masterCard.UpsertManyTx",
			constraint: "master_cards_back_length",
			field:      "back",
			write: func() error {
				return runTx(ctx, func(tx repository.Tx) error {
					_, err := masterCardRepo.UpsertManyTx(ctx, tx, []*domain.MasterCard{
						newMasterCard(masterGroup.ID, "upsert", back, 2),
					})
					return err
				})
			},
		},
		{
			writer:     "masterCardgroup.CreateTx",
			constraint: "master_cardgroups_name_length",
			field:      "name",
			write: func() error {
				return runTx(ctx, func(tx repository.Tx) error {
					return masterCardgroupRepo.CreateTx(ctx, tx, newMasterCardgroupMinimal(name))
				})
			},
		},
		{
			writer:     "masterCardgroup.UpdateTx",
			constraint: "master_cardgroups_name_length",
			field:      "name",
			write: func() error {
				return runTx(ctx, func(tx repository.Tx) error {
					_, err := masterCardgroupRepo.UpdateTx(ctx, tx, masterGroup.ID, repository.MasterCardgroupUpdate{Name: &name})
					return err
				})
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.writer, func(t *testing.T) {
			var violation *repository.TextLengthViolationError
			require.ErrorAs(t, tc.write(), &violation)
			require.Equal(t, tc.constraint, violation.Constraint)
			require.Equal(t, tc.field, violation.Field)
		})
	}
}

// Random characters keep pglz from compressing the input below the B-tree limit.
func incompressibleFront(marks int) string {
	r := rand.New(rand.NewPCG(1, 2))
	var b strings.Builder
	for range domain.CardTextMax {
		b.WriteRune(rune(0x4E00 + r.IntN(0x9FFF-0x4E00+1)))
		for range marks {
			b.WriteRune(rune(0x0300 + r.IntN(0x036F-0x0300+1)))
		}
	}
	return b.String()
}

// At ~5,500 bytes the B-tree error names the index. At ~20,500 bytes the earlier tuple check omits it.
const (
	btreeShapeMarks      = 4
	indexTupleShapeMarks = 19
)

var frontIndexShapes = []struct {
	name  string
	marks int
}{
	{name: "btree", marks: btreeShapeMarks},
	{name: "index tuple", marks: indexTupleShapeMarks},
}

func TestIncompressibleFront_IsDomainValid(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		marks     int
		wantRunes int
	}{
		{marks: btreeShapeMarks, wantRunes: 2500},
		{marks: indexTupleShapeMarks, wantRunes: 10000},
	} {
		s := incompressibleFront(tc.marks)
		_, err := domain.ParseCardFront(s)
		require.NoError(t, err, "marks=%d", tc.marks)
		require.Equal(t, domain.CardTextMax, domain.GraphemeCount(s), "marks=%d", tc.marks)
		require.Equal(t, tc.wantRunes, len([]rune(s)), "marks=%d", tc.marks)
	}
}

func requireFrontIndexViolation(t *testing.T, err error, index string) {
	t.Helper()
	var v *repository.TextLengthViolationError
	require.ErrorAs(t, err, &v)
	require.Equal(t, "front", v.Field)
	require.Equal(t, index, v.Constraint)
}

func TestCardRepository_FrontIndexRowTooLarge_ClassifiesAsTextLengthError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	for _, tc := range frontIndexShapes {
		t.Run(tc.name, func(t *testing.T) {
			err := repo.Create(ctx, newCard(cg.ID, incompressibleFront(tc.marks), "back"))
			requireFrontIndexViolation(t, err, "uq_cards_cardgroup_front")
		})
	}
}

func TestCardRepository_UpsertManyTx_FrontIndexRowTooLarge_ClassifiesAsTextLengthError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)

	for _, tc := range frontIndexShapes {
		t.Run(tc.name, func(t *testing.T) {
			err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), []*domain.Card{
					newCard(cg.ID, incompressibleFront(tc.marks), "back"),
				})
				return txErr
			})
			requireFrontIndexViolation(t, err, "uq_cards_cardgroup_front")
		})
	}
}

func TestMasterCardRepository_FrontIndexRowTooLarge_ClassifiesAsTextLengthError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Front-Index-Row-Size-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	for _, tc := range frontIndexShapes {
		t.Run(tc.name, func(t *testing.T) {
			err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
				return repo.CreateTx(ctx, tx, newMasterCard(mcg.ID, incompressibleFront(tc.marks), "back", 0))
			})
			requireFrontIndexViolation(t, err, "uq_master_cards_cg_front")
		})
	}
}

func TestCardRepository_Update_FrontIndexRowTooLarge_ClassifiesAsTextLengthError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ownerID := insertAuthUser(t, ctx)
	cg := insertCardgroup(t, ctx, ownerID)
	repo := repository.NewCardRepository(testDB.GORM)
	card := newCard(cg.ID, "small", "back")
	require.NoError(t, repo.Create(ctx, card))

	for _, tc := range frontIndexShapes {
		t.Run(tc.name, func(t *testing.T) {
			big := incompressibleFront(tc.marks)
			_, err := repo.Update(ctx, card.ID, repository.CardUpdate{Front: &big})
			requireFrontIndexViolation(t, err, "uq_cards_cardgroup_front")
		})
	}
}

func TestMasterCardRepository_Update_FrontIndexRowTooLarge_ClassifiesAsTextLengthError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Front-Index-Row-Size-Update-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)
	card := newMasterCard(mcg.ID, "small", "back", 0)
	createMasterCardForTest(t, ctx, repo, card)

	for _, tc := range frontIndexShapes {
		t.Run(tc.name, func(t *testing.T) {
			big := incompressibleFront(tc.marks)
			err := repository.NewTxRunner(testDB.GORM)(ctx, func(tx repository.Tx) error {
				_, txErr := repo.UpdateTx(ctx, tx, card.ID, repository.MasterCardUpdate{Front: &big})
				return txErr
			})
			requireFrontIndexViolation(t, err, "uq_master_cards_cg_front")
		})
	}
}

func TestMasterCardRepository_UpsertManyTx_FrontIndexRowTooLarge_ClassifiesAsTextLengthError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mcg := insertMCGForCardTest(t, ctx, "Front-Index-Row-Size-Upsert-Group")
	repo := repository.NewMasterCardRepository(testDB.GORM)

	for _, tc := range frontIndexShapes {
		t.Run(tc.name, func(t *testing.T) {
			err := testDB.GORM.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				_, txErr := repo.UpsertManyTx(ctx, repository.NewTxForTest(tx), []*domain.MasterCard{
					newMasterCard(mcg.ID, incompressibleFront(tc.marks), "back", 0),
				})
				return txErr
			})
			requireFrontIndexViolation(t, err, "uq_master_cards_cg_front")
		})
	}
}
