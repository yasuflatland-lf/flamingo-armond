package usecase

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type fakeMasterCGRepo struct {
	byID          map[string]*domain.MasterCardgroup
	findErr       error
	findErrOnCall int
	starters      []*domain.MasterCardgroup
	startersErr   error
	findCalls     int
	startersCall  int
	startersTx    repository.Tx

	pooledCalls int
	txHandles   []repository.Tx
}

func (f *fakeMasterCGRepo) FindPublishedByID(_ context.Context, id string) (*domain.MasterCardgroup, error) {
	f.pooledCalls++
	return f.findPublished(id)
}

func (f *fakeMasterCGRepo) FindPublishedByIDTx(_ context.Context, tx repository.Tx, id string) (*domain.MasterCardgroup, error) {
	f.txHandles = append(f.txHandles, tx)
	return f.findPublished(id)
}

func (f *fakeMasterCGRepo) findPublished(id string) (*domain.MasterCardgroup, error) {
	f.findCalls++
	if f.findErr != nil && (f.findErrOnCall == 0 || f.findErrOnCall == f.findCalls) {
		return nil, f.findErr
	}
	m, ok := f.byID[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return m, nil
}

func (f *fakeMasterCGRepo) ListPublishedDefaultStartersTx(_ context.Context, tx repository.Tx) ([]*domain.MasterCardgroup, error) {
	f.startersCall++
	f.startersTx = tx
	return f.starters, f.startersErr
}

type fakeMasterCardRepo struct {
	byMaster    map[string][]*domain.MasterCard
	listErr     error
	pooledCalls int
	txHandles   []repository.Tx
}

func (f *fakeMasterCardRepo) ListByMasterCardgroup(_ context.Context, masterID string) ([]*domain.MasterCard, error) {
	f.pooledCalls++
	return f.listByMaster(masterID)
}

func (f *fakeMasterCardRepo) ListByMasterCardgroupTx(_ context.Context, tx repository.Tx, masterID string) ([]*domain.MasterCard, error) {
	f.txHandles = append(f.txHandles, tx)
	return f.listByMaster(masterID)
}

func (f *fakeMasterCardRepo) listByMaster(masterID string) ([]*domain.MasterCard, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.byMaster[masterID], nil
}

type fakeUserCardRepo struct {
	// Caller mutations must not affect assertions on captured cards.
	captured          [][]*domain.Card
	upsertErr         error
	upsertCall        int
	result            repository.UpsertManyTxResult
	existingFronts    map[string]map[string]bool
	countFrontsCalls  int
	countFrontsInputs [][]string
	foldErr           error
	foldCalls         int
	foldFronts        [][]string
	foldTxHandles     []repository.Tx
	writeEvents       []string
	upsertTxHandles   []repository.Tx
}

func (f *fakeUserCardRepo) CountMatchingFrontsFold(_ context.Context, cardgroupID string, loweredFronts []string) (int64, error) {
	f.countFrontsCalls++
	f.countFrontsInputs = append(f.countFrontsInputs, append([]string(nil), loweredFronts...))
	present := f.existingFronts[cardgroupID]
	var n int64
	for _, lowered := range loweredFronts {
		for front := range present {
			if strings.ToLower(front) == lowered {
				n++
				break
			}
		}
	}
	return n, nil
}

func (f *fakeUserCardRepo) FoldFrontCaseToTx(_ context.Context, tx repository.Tx, _ string, fronts []string) (int64, error) {
	f.foldCalls++
	f.writeEvents = append(f.writeEvents, "fold")
	f.foldTxHandles = append(f.foldTxHandles, tx)
	f.foldFronts = append(f.foldFronts, append([]string(nil), fronts...))
	if f.foldErr != nil {
		return 0, f.foldErr
	}
	return 0, nil
}

func (f *fakeUserCardRepo) UpsertManyTx(_ context.Context, tx repository.Tx, cards []*domain.Card) (repository.UpsertManyTxResult, error) {
	f.upsertCall++
	f.writeEvents = append(f.writeEvents, "upsert")
	f.upsertTxHandles = append(f.upsertTxHandles, tx)
	batch := make([]*domain.Card, len(cards))
	for i, c := range cards {
		clone := *c
		batch[i] = &clone
	}
	f.captured = append(f.captured, batch)
	if f.upsertErr != nil {
		return repository.UpsertManyTxResult{}, f.upsertErr
	}
	if f.result.Inserted != 0 || f.result.Updated != 0 {
		return f.result, nil
	}
	return repository.UpsertManyTxResult{Inserted: int64(len(cards))}, nil
}

type fakeUserCG struct {
	count       int64
	countErr    error
	calls       int
	lastUser    string
	createErr   error
	createCalls int
	// Caller mutations must not affect assertions on captured cardgroups.
	createdCGs        []*domain.Cardgroup
	byID              map[string]*domain.Cardgroup
	findByIDCalls     int
	findByIDErr       error
	findByIDErrOnCall int
	lockCalls         int
	lockErr           error
	onLock            func()
	lockUser          string
	lockCountAtCall   int
	lockTx            repository.Tx
	countTx           repository.Tx
}

func (f *fakeUserCG) FindByID(_ context.Context, id string) (*domain.Cardgroup, error) {
	f.findByIDCalls++
	if f.findByIDErrOnCall != 0 && f.findByIDCalls == f.findByIDErrOnCall {
		return nil, f.findByIDErr
	}
	cg, ok := f.byID[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return cg, nil
}

func (f *fakeUserCG) CountByOwnerTx(_ context.Context, tx repository.Tx, ownerID string) (int64, error) {
	f.calls++
	f.lastUser = ownerID
	f.countTx = tx
	return f.count, f.countErr
}

func (f *fakeUserCG) AcquireUserCardgroupLockTx(_ context.Context, tx repository.Tx, userID string) error {
	f.lockCalls++
	f.lockUser = userID
	f.lockCountAtCall = f.calls
	f.lockTx = tx
	if f.onLock != nil {
		f.onLock()
	}
	return f.lockErr
}

func (f *fakeUserCG) CreateTx(_ context.Context, _ repository.Tx, cg *domain.Cardgroup) error {
	f.createCalls++
	clone := *cg
	f.createdCGs = append(f.createdCGs, &clone)
	if f.createErr != nil {
		return f.createErr
	}
	return nil
}

func recordingTxRunner() (repository.TxRunner, *int) {
	calls := 0
	runner := func(_ context.Context, fn func(repository.Tx) error) error {
		calls++
		return fn(&fakeTx{})
	}
	return runner, &calls
}

func masterCG(id, name string) *domain.MasterCardgroup {
	return &domain.MasterCardgroup{
		ID:               id,
		Name:             domain.CardgroupName(name),
		Status:           domain.MasterStatusPublished,
		IsDefaultStarter: true,
	}
}

func masterCard(id, masterID, front, back string, pos int) *domain.MasterCard {
	return &domain.MasterCard{
		ID:                id,
		MasterCardgroupID: masterID,
		CardFace: domain.CardFace{
			Front: domain.CardText(front),
			Back:  domain.CardText(back),
		},
		Position: pos,
	}
}

func newSeedUsecase(
	t *testing.T,
	cg masterDeckCardgroupRepo,
	card masterDeckCardRepo,
	user masterDeckUserCardRepo,
	userCG masterDeckUserCardgroupRepo,
) (*masterDeckUsecase, *int) {
	t.Helper()
	runner, calls := recordingTxRunner()
	uc := NewMasterDeckUsecase(cg, card, user, userCG, &mockAdminRoleTxReader{}, runner, newTestLogger())
	return uc, calls
}

func TestNewMasterDeckUsecase_PanicsOnNilDeps(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{}
	card := &fakeMasterCardRepo{}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{}
	logger := newTestLogger()
	runner := fakeTxRunner()

	assert.PanicsWithValue(t, "usecase: master deck: tx runner is required", func() {
		NewMasterDeckUsecase(cg, card, user, userCG, &mockAdminRoleTxReader{}, nil, logger)
	})

	cases := []struct {
		name string
		fn   func()
	}{
		{"nil masterCG", func() { NewMasterDeckUsecase(nil, card, user, userCG, &mockAdminRoleTxReader{}, runner, logger) }},
		{"nil masterCard", func() { NewMasterDeckUsecase(cg, nil, user, userCG, &mockAdminRoleTxReader{}, runner, logger) }},
		{"nil userCard", func() { NewMasterDeckUsecase(cg, card, nil, userCG, &mockAdminRoleTxReader{}, runner, logger) }},
		{"nil userCG", func() { NewMasterDeckUsecase(cg, card, user, nil, &mockAdminRoleTxReader{}, runner, logger) }},
		{"nil roles", func() { NewMasterDeckUsecase(cg, card, user, userCG, nil, runner, logger) }},
		{"nil logger", func() { NewMasterDeckUsecase(cg, card, user, userCG, &mockAdminRoleTxReader{}, runner, nil) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Panics(t, tc.fn)
		})
	}
}

func TestCopyMasterToUser_CopiesContentWithFreshIDsAndPositions(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {
			masterCard("mc1", masterID, "front-1", "back-1", 0),
			masterCard("mc2", masterID, "front-2", "back-2", 1),
			masterCard("mc3", masterID, "front-3", "back-3", 2),
		},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{}

	uc, calls := newSeedUsecase(t, cg, card, user, userCG)

	copyRes, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-1")
	got := copyRes.Cardgroup
	require.NoError(t, err)
	require.Equal(t, 1, *calls, "should run in exactly one transaction")

	require.NotNil(t, got)
	assert.NotEmpty(t, got.ID)
	assert.Equal(t, domain.UserID("owner-1"), got.OwnerID)
	assert.Equal(t, domain.CardgroupName("Starter Deck"), got.Name)

	require.Len(t, user.captured, 1)
	copied := user.captured[0]
	require.Len(t, copied, 3)

	for i, c := range copied {
		src := card.byMaster[masterID][i]
		assert.Equal(t, src.Front, c.Front, "front preserved")
		assert.Equal(t, src.Back, c.Back, "back preserved")
		assert.Equal(t, src.Position, c.Position, "position preserved")
		assert.NotEmpty(t, c.ID)
		assert.NotEqual(t, src.ID, c.ID, "card id is freshly generated")
		assert.Equal(t, got.ID, c.CardgroupID, "card points at the new cardgroup")
	}

	assert.Equal(t, 1, user.upsertCall)
}

// The last card can disappear between the publication check and card enumeration.
func TestCopyMasterToUser_EmptyDeck_ReturnsNotFoundWithoutWriting(t *testing.T) {
	t.Parallel()

	const masterID = "m-empty"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Empty Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{}

	uc, calls := newSeedUsecase(t, cg, card, user, userCG)

	copyRes, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-2")
	got := copyRes.Cardgroup
	require.Error(t, err)
	require.ErrorIs(t, err, repository.ErrNotFound,
		"an empty deck must collapse into the same not-found the catalog uses for an unknown id")
	assert.Nil(t, got)
	require.Equal(t, 1, *calls)

	assert.Zero(t, user.upsertCall, "no card batch is written for a deck that left the catalog")
	assert.Empty(t, user.captured)
	assert.Zero(t, userCG.createCalls, "no cardgroup row is created for a deck that left the catalog")
}

func TestCopyMasterToUser_MasterNotFound_ReturnsInternalChain(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{}}
	card := &fakeMasterCardRepo{}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	copyRes, err := uc.CopyMasterToUser(context.Background(), "missing", "owner-3")
	got := copyRes.Cardgroup
	require.Error(t, err)
	assert.Nil(t, got)
	assertInternalChain(t, err, "usecase: master deck: copy master to user")
	assert.Empty(t, user.captured, "no cards persisted when the master lookup fails")
}

func TestMasterDeckUsecase_CopyMasterToUser_DemotedOwnerAtLimit_ReturnsLimitReached(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: {masterCard("mc1", masterID, "f", "b", 0)}}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 5}

	roles := &mockAdminRoleTxReader{isAdmin: true}
	runner, _ := recordingTxRunner()
	uc := NewMasterDeckUsecase(cg, card, user, userCG, roles, runner, newTestLogger())
	userCG.onLock = func() { roles.isAdmin = false }

	res, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-capped")
	require.NoError(t, err)
	assert.Equal(t, &CardgroupLimitInfo{Limit: 5, Current: 5}, res.LimitReached)
	assert.Nil(t, res.Cardgroup)
	assert.Equal(t, 1, roles.calls)
	assert.Equal(t, 0, userCG.createCalls, "no cardgroup is inserted at the limit")
	assert.Equal(t, 0, userCG.lockCountAtCall, "the lock is taken before the count")
	assert.Equal(t, 0, cg.findCalls, "the master row is not read (or FOR SHARE locked) at the limit")
	assert.Empty(t, user.captured)
}

func TestMasterDeckUsecase_CopyMasterToUser_AdminReadInsideTx(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: {masterCard("mc1", masterID, "f", "b", 0)}}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 4}

	roles := &mockAdminRoleTxReader{onCall: func() {
		require.Equal(t, 1, userCG.lockCalls)
		require.Zero(t, userCG.calls)
		require.Zero(t, cg.findCalls)
	}}
	runner, calls := recordingTxRunner()
	uc := NewMasterDeckUsecase(cg, card, user, userCG, roles, runner, newTestLogger())

	res, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-under")
	require.NoError(t, err)
	require.NotNil(t, res.Cardgroup)
	assert.Nil(t, res.LimitReached)
	assert.Equal(t, 1, *calls, "lock, count and copy share one transaction")
	require.NotNil(t, userCG.lockTx)
	assert.Same(t, userCG.lockTx, userCG.countTx, "the count runs on the locked transaction")
	assert.Equal(t, 1, roles.calls)
	assert.Same(t, userCG.lockTx, roles.gotTx)
	assert.Equal(t, "owner-under", roles.gotUser)
	assert.Equal(t, domain.AdminRoleName, roles.gotRole)
	assert.Equal(t, 1, userCG.createCalls)
}

func TestCopyMasterToUser_ReadsRunOnLockTx(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: {masterCard("mc1", masterID, "f", "b", 0)}}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 4}
	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	res, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-under")
	require.NoError(t, err)
	require.NotNil(t, res.Cardgroup)
	require.NotNil(t, userCG.lockTx)
	assert.Zero(t, card.pooledCalls)
	require.Len(t, card.txHandles, 1)
	assert.Same(t, userCG.lockTx, card.txHandles[0])
	assert.Zero(t, cg.pooledCalls)
	require.Len(t, cg.txHandles, 1)
	assert.Same(t, userCG.lockTx, cg.txHandles[0])
}

func TestCopyMasterToUser_LockError_Wrapped(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: {masterCard("mc1", masterID, "f", "b", 0)}}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{lockErr: errors.New("db: lock failed")}
	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	res, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-error")
	assertInternalChain(t, err, "usecase: master deck: copy master to user")
	assertInternalChain(t, err, "acquire owner cardgroup lock")
	assert.Equal(t, CopyMasterToUserResult{}, res)
	assert.Equal(t, 0, userCG.calls)
	assert.Zero(t, userCG.createCalls)
	assert.Zero(t, cg.findCalls)
	assert.Zero(t, user.upsertCall)
}

func TestCopyMasterToUser_CountError_Wrapped(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: {masterCard("mc1", masterID, "f", "b", 0)}}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{countErr: errors.New("db down")}
	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	res, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-error")
	assertInternalChain(t, err, "usecase: master deck: copy master to user")
	assertInternalChain(t, err, "count owner cardgroups")
	assert.Equal(t, CopyMasterToUserResult{}, res)
	assert.Equal(t, 1, userCG.calls)
	assert.Zero(t, userCG.createCalls)
	assert.Zero(t, cg.findCalls)
	assert.Zero(t, user.upsertCall)
}

func TestCopyMasterToUser_CountCancelled_IdentityPreserved(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: {masterCard("mc1", masterID, "f", "b", 0)}}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{countErr: context.Canceled}
	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	res, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-error")
	require.Equal(t, context.Canceled, err)
	assert.Equal(t, CopyMasterToUserResult{}, res)
	assert.Equal(t, 1, userCG.calls)
	assert.Zero(t, userCG.createCalls)
	assert.Zero(t, cg.findCalls)
	assert.Zero(t, user.upsertCall)
}

func TestCopyMasterToUser_LockCancelled_IdentityPreserved(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: {masterCard("mc1", masterID, "f", "b", 0)}}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{lockErr: context.Canceled}
	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	res, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-error")
	require.Equal(t, context.Canceled, err)
	assert.Equal(t, CopyMasterToUserResult{}, res)
	assert.Equal(t, 0, userCG.calls)
	assert.Zero(t, userCG.createCalls)
	assert.Zero(t, cg.findCalls)
	assert.Zero(t, user.upsertCall)
}

func TestCopyMasterToUser_AdminAtLimit_StillLocksAndCounts(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: {masterCard("mc1", masterID, "f", "b", 0)}}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 5}

	runner, _ := recordingTxRunner()
	uc := NewMasterDeckUsecase(cg, card, user, userCG, &mockAdminRoleTxReader{isAdmin: true}, runner, newTestLogger())

	res, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-admin")
	require.NoError(t, err)
	require.NotNil(t, res.Cardgroup)
	assert.Nil(t, res.LimitReached)
	assert.Equal(t, 1, userCG.lockCalls)
	assert.Equal(t, 1, userCG.calls)
}

func TestSeedForNewUser_CopiesAllDefaultStarters(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{
		byID: map[string]*domain.MasterCardgroup{
			"m1": masterCG("m1", "Deck One"),
			"m2": masterCG("m2", "Deck Two"),
		},
		starters: []*domain.MasterCardgroup{masterCG("m1", "Deck One"), masterCG("m2", "Deck Two")},
	}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		"m1": {masterCard("a1", "m1", "f1", "b1", 0)},
		"m2": {masterCard("a2", "m2", "f2", "b2", 0), masterCard("a3", "m2", "f3", "b3", 1)},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 0}

	uc, calls := newSeedUsecase(t, cg, card, user, userCG)

	seeded, err := uc.SeedForNewUser(context.Background(), "new-user")
	require.NoError(t, err)
	require.Equal(t, 1, *calls, "the whole batch runs in a single transaction")
	require.Len(t, seeded, 2, "one cardgroup per default starter")

	assert.Equal(t, 1, userCG.calls)
	assert.Equal(t, "new-user", userCG.lastUser)

	require.Len(t, user.captured, 2)
	assert.Len(t, user.captured[0], 1)
	assert.Len(t, user.captured[1], 2)

	for _, batch := range user.captured {
		for _, c := range batch {
			assert.NotEmpty(t, c.ID)
			assert.NotEmpty(t, c.CardgroupID)
		}
	}
}

func TestSeedForNewUser_ReadsRunOnLockTx(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{
		byID: map[string]*domain.MasterCardgroup{
			"m1": masterCG("m1", "Deck One"),
			"m2": masterCG("m2", "Deck Two"),
		},
		starters: []*domain.MasterCardgroup{masterCG("m1", "Deck One"), masterCG("m2", "Deck Two")},
	}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		"m1": {masterCard("a1", "m1", "f1", "b1", 0)},
		"m2": {masterCard("a2", "m2", "f2", "b2", 0)},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{}
	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	seeded, err := uc.SeedForNewUser(context.Background(), "new-user")
	require.NoError(t, err)
	require.Len(t, seeded, 2)
	require.NotNil(t, userCG.lockTx)
	assert.Same(t, userCG.lockTx, cg.startersTx)
	assert.Zero(t, cg.pooledCalls)
	require.Len(t, cg.txHandles, 2)
	for _, tx := range cg.txHandles {
		assert.Same(t, userCG.lockTx, tx)
	}
	assert.Zero(t, card.pooledCalls)
	require.Len(t, card.txHandles, 2)
	for _, tx := range card.txHandles {
		assert.Same(t, userCG.lockTx, tx)
	}
}

func TestSeedForNewUser_OneExistingDeck_NoOps(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{
		byID:     map[string]*domain.MasterCardgroup{"m1": masterCG("m1", "Deck One")},
		starters: []*domain.MasterCardgroup{masterCG("m1", "Deck One")},
	}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{"m1": {masterCard("a1", "m1", "f", "b", 0)}}}
	userCG := &fakeUserCG{count: 1}
	uc, _ := newSeedUsecase(t, cg, card, &fakeUserCardRepo{}, userCG)

	seeded, err := uc.SeedForNewUser(context.Background(), "returning-user")
	require.NoError(t, err)
	require.Empty(t, seeded)
	assert.Equal(t, 0, cg.startersCall)
	assert.Equal(t, 0, userCG.createCalls)
}

func TestSeedForNewUser_SecondCall_NoOps(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{
		byID:     map[string]*domain.MasterCardgroup{"m1": masterCG("m1", "Deck One")},
		starters: []*domain.MasterCardgroup{masterCG("m1", "Deck One")},
	}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{"m1": {masterCard("a1", "m1", "f", "b", 0)}}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 3}

	uc, calls := newSeedUsecase(t, cg, card, user, userCG)

	seeded, err := uc.SeedForNewUser(context.Background(), "returning-user")
	require.NoError(t, err)
	require.Equal(t, 1, *calls, "the guard still runs inside a transaction (advisory lock)")
	require.NotNil(t, seeded, "no-op path returns a non-nil empty slice, not nil")
	require.Empty(t, seeded, "no cardgroups seeded on no-op path")

	assert.Equal(t, 1, userCG.calls)
	assert.Equal(t, 0, cg.startersCall, "default starters are not listed when the guard trips")
	assert.Equal(t, 0, cg.findCalls, "no master deck is looked up on the no-op path")
	assert.Equal(t, 0, userCG.createCalls, "no user cardgroup is inserted on the no-op path")
	assert.Empty(t, user.captured, "no cards persisted on the no-op path")
}

func TestSeedForNewUser_TakesAdvisoryLockBeforeCounting(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{starters: nil}
	card := &fakeMasterCardRepo{}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 5}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	_, err := uc.SeedForNewUser(context.Background(), "lock-user")
	require.NoError(t, err)

	assert.Equal(t, 1, userCG.lockCalls, "the advisory lock is taken once")
	assert.Equal(t, 0, userCG.lockCountAtCall, "the lock is taken before the idempotency count")
	// Per-user locks avoid contention between unrelated signups.
	assert.Equal(t, "lock-user", userCG.lockUser)
	require.NotNil(t, userCG.lockTx)
	assert.Same(t, userCG.lockTx, userCG.countTx)
}

func TestSeedForNewUser_StopsAtGeneralUserLimit(t *testing.T) {
	t.Parallel()

	ids := []string{"s1", "s2", "s3", "s4", "s5", "s6"}
	byID := map[string]*domain.MasterCardgroup{}
	byMaster := map[string][]*domain.MasterCard{}
	starters := make([]*domain.MasterCardgroup, 0, len(ids))
	for _, id := range ids {
		m := masterCG(id, "Deck "+id)
		byID[id] = m
		starters = append(starters, m)
		byMaster[id] = []*domain.MasterCard{masterCard("c-"+id, id, "f-"+id, "b-"+id, 0)}
	}
	cg := &fakeMasterCGRepo{byID: byID, starters: starters}
	card := &fakeMasterCardRepo{byMaster: byMaster}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 0}

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	runner, _ := recordingTxRunner()
	roles := &mockAdminRoleTxReader{}
	uc := NewMasterDeckUsecase(cg, card, user, userCG, roles, runner, logger)

	seeded, err := uc.SeedForNewUser(context.Background(), "six-starters-user")
	require.NoError(t, err)
	require.Len(t, seeded, 5)
	assert.Equal(t, 5, userCG.createCalls)
	assert.Equal(t, 1, roles.calls)
	assert.Contains(t, logs.String(), "usecase: master deck: seed for new user: default starters exceed general-user cardgroup limit; remaining starters skipped")
	assert.Contains(t, logs.String(), `"level":"WARN"`)
	assert.Contains(t, logs.String(), `"user_id":"six-starters-user"`)
	assert.Contains(t, logs.String(), `"limit":5`)
	assert.Contains(t, logs.String(), `"published_starters":6`)
	assert.Contains(t, logs.String(), `"skipped":1`)
	assert.Equal(t, 1, strings.Count(logs.String(), `"level":"WARN"`))
	for _, created := range userCG.createdCGs {
		assert.NotEqual(t, domain.CardgroupName("Deck s6"), created.Name, "the sixth starter must not be seeded")
	}
}

func TestSeedForNewUser_ExactlyLimitStarters_NoWarning(t *testing.T) {
	t.Parallel()

	ids := []string{"s1", "s2", "s3", "s4", "s5"}
	byID := map[string]*domain.MasterCardgroup{}
	byMaster := map[string][]*domain.MasterCard{}
	starters := make([]*domain.MasterCardgroup, 0, len(ids))
	for _, id := range ids {
		m := masterCG(id, "Deck "+id)
		byID[id] = m
		starters = append(starters, m)
		byMaster[id] = []*domain.MasterCard{masterCard("c-"+id, id, "f-"+id, "b-"+id, 0)}
	}
	cg := &fakeMasterCGRepo{byID: byID, starters: starters}
	card := &fakeMasterCardRepo{byMaster: byMaster}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 0}

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	runner, _ := recordingTxRunner()
	uc := NewMasterDeckUsecase(cg, card, user, userCG, &mockAdminRoleTxReader{}, runner, logger)

	seeded, err := uc.SeedForNewUser(context.Background(), "five-starters-user")
	require.NoError(t, err)
	require.Len(t, seeded, 5)
	assert.Equal(t, 5, userCG.createCalls)
	assert.Empty(t, logs.String())
}

func TestSeedForNewUser_NoStarters_NoCopies(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{starters: nil}
	card := &fakeMasterCardRepo{}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 0}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	seeded, err := uc.SeedForNewUser(context.Background(), "no-starter-user")
	require.NoError(t, err)
	require.NotNil(t, seeded, "no-defaults path returns a non-nil empty slice, not nil")
	require.Empty(t, seeded, "no cardgroups seeded when no default starters exist")
	assert.Equal(t, 1, cg.startersCall)
	assert.Empty(t, user.captured)
}

func TestSeedForNewUser_CountError_Propagates(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{}
	card := &fakeMasterCardRepo{}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{countErr: errors.New("db down")}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	_, err := uc.SeedForNewUser(context.Background(), "err-user")
	require.Error(t, err)
	assertInternalChain(t, err, "usecase: master deck: seed for new user")
	assert.Empty(t, user.captured)
}

func TestSeedForNewUser_ListStartersError_PropagatesChain(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{startersErr: errors.New("starters query failed")}
	card := &fakeMasterCardRepo{}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 0}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	_, err := uc.SeedForNewUser(context.Background(), "starter-err-user")
	require.Error(t, err)
	assertInternalChain(t, err, "usecase: master deck: seed for new user")
	assert.Equal(t, 1, cg.startersCall, "ListPublishedDefaultStartersTx was attempted")
	assert.Empty(t, user.captured, "no cards persisted when listing starters fails")
}

// An admin removing a starter during seeding should not break signup.
func TestSeedForNewUser_StarterLeftCatalog_SkipsAndSeedsTheRest(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{
		byID:     map[string]*domain.MasterCardgroup{"m1": masterCG("m1", "Deck One")},
		starters: []*domain.MasterCardgroup{masterCG("m1", "Deck One"), masterCG("m2", "Deck Two")},
	}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		"m1": {masterCard("a1", "m1", "f1", "b1", 0)},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 0}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	seeded, err := uc.SeedForNewUser(context.Background(), "mid-loop-user")
	require.NoError(t, err, "one starter leaving the catalog must not fail the whole seed")
	require.Len(t, seeded, 1, "only the still-visible starter is seeded")
	assert.Equal(t, domain.CardgroupName("Deck One"), seeded[0].Name)
	require.Len(t, user.captured, 1, "the skipped starter writes no cards")
}

func TestSeedForNewUser_StarterEmptied_IsSkipped(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{
		byID: map[string]*domain.MasterCardgroup{
			"m1": masterCG("m1", "Deck One"),
			"m2": masterCG("m2", "Deck Two"),
		},
		starters: []*domain.MasterCardgroup{masterCG("m1", "Deck One"), masterCG("m2", "Deck Two")},
	}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		"m1": {masterCard("a1", "m1", "f1", "b1", 0)},
		"m2": {},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 0}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	seeded, err := uc.SeedForNewUser(context.Background(), "emptied-starter-user")
	require.NoError(t, err)
	require.Len(t, seeded, 1, "the emptied starter is skipped, the other is seeded")
	assert.Equal(t, domain.CardgroupName("Deck One"), seeded[0].Name)
	assert.Equal(t, 1, userCG.createCalls, "no cardgroup row is created for the emptied starter")
}

// A database failure must not silently leave a user with a partial seed.
func TestSeedForNewUser_MidLoopInfraFailure_AbortsBatch(t *testing.T) {
	t.Parallel()

	boom := errors.New("db down")
	cg := &fakeMasterCGRepo{
		byID:     map[string]*domain.MasterCardgroup{"m1": masterCG("m1", "Deck One")},
		starters: []*domain.MasterCardgroup{masterCG("m1", "Deck One"), masterCG("m2", "Deck Two")},
	}
	card := &fakeMasterCardRepo{
		byMaster: map[string][]*domain.MasterCard{"m1": {masterCard("a1", "m1", "f1", "b1", 0)}},
	}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 0}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)
	cg.findErrOnCall = 2
	cg.findErr = boom

	_, err := uc.SeedForNewUser(context.Background(), "infra-failure-user")
	require.Error(t, err)
	assertInternalChain(t, err, "usecase: master deck: seed for new user")
	require.Len(t, user.captured, 1, "only the first starter was copied before the abort")
}

func TestSeedForNewUser_ContextCancelled_PassesThrough(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{}
	card := &fakeMasterCardRepo{}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{countErr: context.Canceled}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	_, err := uc.SeedForNewUser(context.Background(), "cancelled-user")
	require.Error(t, err)
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %v", err)
	}
}

func TestCopyMasterToUser_ContextCancelled_PassesThrough(t *testing.T) {
	t.Parallel()

	cg := &fakeMasterCGRepo{findErr: context.Canceled}
	card := &fakeMasterCardRepo{}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	copyRes, err := uc.CopyMasterToUser(context.Background(), "any-master", "owner-cancel")
	got := copyRes.Cardgroup
	require.Error(t, err)
	assert.Nil(t, got)
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %v", err)
	}
}

func TestCopyMasterToUser_ListMasterCards_ContextCancelled_PassesThrough(t *testing.T) {
	t.Parallel()

	const masterID = "master-id"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Deck")}}
	card := &fakeMasterCardRepo{listErr: context.Canceled}
	uc, _ := newSeedUsecase(t, cg, card, &fakeUserCardRepo{}, &fakeUserCG{})

	copyRes, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-cancel")
	require.Error(t, err)
	assert.Nil(t, copyRes.Cardgroup)
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %v", err)
	}
}

func TestCopyMasterToUser_CreateUserCardgroup_ContextCancelled_PassesThrough(t *testing.T) {
	t.Parallel()

	const masterID = "master-id"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {masterCard("mc1", masterID, "f1", "b1", 0)},
	}}
	userCG := &fakeUserCG{createErr: context.Canceled}
	uc, _ := newSeedUsecase(t, cg, card, &fakeUserCardRepo{}, userCG)

	copyRes, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-cancel")
	require.Error(t, err)
	assert.Nil(t, copyRes.Cardgroup)
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %v", err)
	}
}

func TestCopyMasterToUser_ListCardsError_ReturnsInternalChain(t *testing.T) {
	t.Parallel()

	const masterID = "m-listerr"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Deck")}}
	card := &fakeMasterCardRepo{listErr: errors.New("list cards failed")}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	copyRes, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-listerr")
	got := copyRes.Cardgroup
	require.Error(t, err)
	assert.Nil(t, got)
	assertInternalChain(t, err, "usecase: master deck: copy master to user")
	assert.Equal(t, 0, userCG.createCalls, "no cardgroup is inserted when listing cards fails")
	assert.Empty(t, user.captured)
}

func TestCopyMasterToUser_CreateCGError_PropagatesChain(t *testing.T) {
	t.Parallel()

	const masterID = "m-createerr"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {masterCard("mc1", masterID, "f1", "b1", 0)},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{createErr: errors.New("db constraint violation")}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	copyRes, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-createerr")
	got := copyRes.Cardgroup
	require.Error(t, err)
	assert.Nil(t, got)
	assertInternalChain(t, err, "usecase: master deck: copy master to user")
	assert.Equal(t, 1, userCG.createCalls, "CreateTx was attempted")
	assert.Empty(t, user.captured, "no cards persisted when cardgroup creation fails")
}

func TestCopyMasterToUser_UpsertCardsError_PropagatesChain(t *testing.T) {
	t.Parallel()

	const masterID = "m-upserterr"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {masterCard("mc1", masterID, "f1", "b1", 0)},
	}}
	user := &fakeUserCardRepo{upsertErr: errors.New("upsert failed")}
	userCG := &fakeUserCG{}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	copyRes, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-upserterr")
	got := copyRes.Cardgroup
	require.Error(t, err)
	assert.Nil(t, got)
	assertInternalChain(t, err, "usecase: master deck: copy master to user")
	assert.Equal(t, 1, user.upsertCall, "the card insert was attempted")
	require.Len(t, user.captured, 1)
}

var stubTxRunner = repository.TxRunner(func(ctx context.Context, fn func(tx repository.Tx) error) error {
	return fn(nil)
})

func mustCardgroup(t *testing.T, id, ownerID, name string) *domain.Cardgroup {
	t.Helper()
	return &domain.Cardgroup{
		ID:      domain.CardgroupID(id),
		OwnerID: domain.UserID(ownerID),
		Name:    domain.CardgroupName(name),
	}
}

type advancingClock struct {
	fixedClock
}

func (c *advancingClock) Now() time.Time {
	now := c.fixedClock.Now()
	c.now = c.now.Add(time.Second)
	return now
}

func TestMergeMasterIntoCardgroup_StampsOneInstant(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"
	masterCards := []*domain.MasterCard{
		masterCard("mc-1", masterID, "alpha", "first", 0),
		masterCard("mc-2", masterID, "beta", "second", 1),
		masterCard("mc-3", masterID, "gamma", "third", 2),
	}
	user := &fakeUserCardRepo{}
	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: masterCards}},
		user,
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: mustCardgroup(t, destID, ownerID, "My Deck")}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+9", 9*60*60))
	clock := &advancingClock{fixedClock{now: now}}
	uc.clock = clock

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.NoError(t, err)
	require.Len(t, user.captured, 1)
	require.Len(t, user.captured[0], 3)
	for _, card := range user.captured[0] {
		require.Equal(t, now.UTC(), card.CreatedAt)
	}
	require.Equal(t, now.Add(time.Second), clock.now)
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_AddsAndUpdates(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	masterCards := []*domain.MasterCard{
		masterCard("mc-1", masterID, "alpha", "first", 0),
		masterCard("mc-2", masterID, "beta", "second", 1),
	}
	destCG := mustCardgroup(t, destID, ownerID, "My Deck")
	user := &fakeUserCardRepo{result: repository.UpsertManyTxResult{Inserted: 1, Updated: 1}}

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: masterCards}},
		user,
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: destCG}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	res, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, int64(1), res.Added)
	assert.Equal(t, int64(1), res.Updated)
	assert.Equal(t, domain.CardgroupID(destID), res.Cardgroup.ID)
	require.Equal(t, 1, user.foldCalls)
	require.Equal(t, []string{"alpha", "beta"}, user.foldFronts[0])
	require.Equal(t, []string{"fold", "upsert"}, user.writeEvents)
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_NotOwned_NotFound(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const otherID = "99999999-9999-7999-8999-999999999999"
	const destID = "22222222-2222-7222-8222-222222222222"
	destCG := mustCardgroup(t, destID, otherID, "Not Mine")

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{}, &fakeMasterCardRepo{}, &fakeUserCardRepo{},
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: destCG}},
		&mockAdminRoleTxReader{},
		stubTxRunner, newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), "master-id", domain.CardgroupID(destID), domain.UserID(ownerID))
	assertValidationError(t, err, "cardgroupId", "cardgroup not found")
}

// A pooled read would release the FOR SHARE lock before the write, a race that final-state assertions miss.
func TestMasterDeckUsecase_MergeMasterIntoCardgroup_PublishedProbeRunsOnTxHandle(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {masterCard("mc-1", masterID, "alpha", "first", 0)},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{byID: map[string]*domain.Cardgroup{destID: mustCardgroup(t, destID, ownerID, "My Deck")}}
	runner, _ := recordingTxRunner()

	uc := NewMasterDeckUsecase(cg, card, user, userCG, &mockAdminRoleTxReader{}, runner, newTestLogger())

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.NoError(t, err)

	assert.Zero(t, cg.pooledCalls, "the merge must not probe the master on a pooled connection")
	require.Len(t, cg.txHandles, 1, "the merge probes the published master exactly once, on its transaction")
	assert.Zero(t, card.pooledCalls, "the merge must not list master cards on a pooled connection")
	require.Len(t, card.txHandles, 1)
	assert.Same(t, cg.txHandles[0], card.txHandles[0])
	require.Len(t, user.upsertTxHandles, 1)
	require.Len(t, user.foldTxHandles, 1)
	assert.Same(t, user.foldTxHandles[0], cg.txHandles[0],
		"the published probe and case fold must share one transaction handle")
	assert.Same(t, user.upsertTxHandles[0], cg.txHandles[0],
		"the published probe and the card upsert must share one transaction handle")
}

func TestMasterDeckUsecase_CopyMasterToUser_PublishedProbeRunsOnTxHandle(t *testing.T) {
	t.Parallel()
	const masterID = "m-txhandle"

	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Deck")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {masterCard("mc1", masterID, "f1", "b1", 0)},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{}

	uc, _ := newSeedUsecase(t, cg, card, user, userCG)

	_, err := uc.CopyMasterToUser(context.Background(), masterID, "owner-txhandle")
	require.NoError(t, err)

	assert.Zero(t, cg.pooledCalls, "the copy must not probe the master on a pooled connection")
	assert.Zero(t, user.foldCalls, "a fresh destination has no case variants to fold")
	require.Len(t, cg.txHandles, 1)
	assert.Zero(t, card.pooledCalls)
	require.Len(t, card.txHandles, 1)
	assert.Same(t, cg.txHandles[0], card.txHandles[0])
	require.Len(t, user.upsertTxHandles, 1)
	assert.Same(t, user.upsertTxHandles[0], cg.txHandles[0],
		"the published probe and the card upsert must share one transaction handle")
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_DestNotFound_Validation(t *testing.T) {
	t.Parallel()
	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{}, &fakeMasterCardRepo{}, &fakeUserCardRepo{},
		&fakeUserCG{byID: map[string]*domain.Cardgroup{}},
		&mockAdminRoleTxReader{},
		stubTxRunner, newTestLogger(),
	)
	_, err := uc.MergeMasterIntoCardgroup(context.Background(), "master-id", domain.CardgroupID("33333333-3333-7333-8333-333333333333"), domain.UserID("u"))
	var ve *ucerr.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "cardgroupId", ve.Field)
}

// A master can be unpublished after the catalog check but before the merge reads it again.
func TestMasterDeckUsecase_MergeMasterIntoCardgroup_MasterUnpublishedMidFlight_NoImport(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {masterCard("mc-1", masterID, "alpha", "first", 0)},
	}}
	user := &fakeUserCardRepo{}
	destCG := mustCardgroup(t, destID, ownerID, "My Deck")

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{}},
		card,
		user,
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: destCG}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	require.ErrorIs(t, err, repository.ErrNotFound, "the published-scoped re-read must surface ErrNotFound for an unpublished master")
	assert.Equal(t, 0, user.upsertCall, "no cards are upserted when the master is no longer published")
	assert.Empty(t, user.captured, "no draft content is snapshotted into the destination")
}

// Deleting the last card after the catalog check could make an empty merge look successful.
func TestMasterDeckUsecase_MergeMasterIntoCardgroup_EmptyDeck_ReturnsNotFound(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id-empty"

	destCG := mustCardgroup(t, destID, ownerID, "My Deck")
	userCard := &fakeUserCardRepo{}

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: {}}},
		userCard,
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: destCG}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	res, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	require.ErrorIs(t, err, repository.ErrNotFound,
		"an empty master must collapse into the same not-found the catalog uses for an unknown id")
	assert.Nil(t, res)
	assert.Zero(t, userCard.foldCalls, "an empty catalog deck must not trigger a fold")
	assert.Zero(t, userCard.upsertCall, "the destination must not be written for a deck that left the catalog")
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_FoldError_PropagatesChain(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	user := &fakeUserCardRepo{foldErr: errors.New("fold failed")}
	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
			masterID: {masterCard("mc-1", masterID, "Apple", "new", 0)},
		}},
		user,
		&fakeUserCG{byID: map[string]*domain.Cardgroup{
			destID: mustCardgroup(t, destID, ownerID, "My Deck"),
		}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	assertInternalChain(t, err, "usecase: master deck: merge master into cardgroup: fold case variants")
	assert.Zero(t, user.upsertCall, "the upsert must not run after a failed case fold")
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_FoldDuplicateFront_ReturnsValidation(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	user := &fakeUserCardRepo{foldErr: eris.Wrap(repository.ErrCardDuplicateFront, "repository: card: fold front case")}
	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
			masterID: {masterCard("mc-1", masterID, "Apple", "new", 0)},
		}},
		user,
		&fakeUserCG{byID: map[string]*domain.Cardgroup{
			destID: mustCardgroup(t, destID, ownerID, "My Deck"),
		}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	got, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	assert.Nil(t, got)
	assertValidationError(t, err, "cardgroupId", "cardgroup changed during the merge; try again")
	assert.NotErrorIs(t, err, repository.ErrNotFound, "must not enter MergeMaster's not-found branch")
	assert.Zero(t, user.upsertCall, "the upsert must not run after a failed case fold")
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_FoldCancellation_PassesThrough(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
			masterID: {masterCard("mc-1", masterID, "Apple", "new", 0)},
		}},
		&fakeUserCardRepo{foldErr: context.Canceled},
		&fakeUserCG{byID: map[string]*domain.Cardgroup{
			destID: mustCardgroup(t, destID, ownerID, "My Deck"),
		}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Equal(t, context.Canceled, err)
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_ListCardsError_PropagatesChain(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	destCG := mustCardgroup(t, destID, ownerID, "My Deck")

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{listErr: errors.New("list cards failed")},
		&fakeUserCardRepo{},
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: destCG}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	assertInternalChain(t, err, "usecase: master deck: merge master into cardgroup")
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_UpsertCardsError_PropagatesChain(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	masterCards := []*domain.MasterCard{
		masterCard("mc-1", masterID, "alpha", "first", 0),
	}
	destCG := mustCardgroup(t, destID, ownerID, "My Deck")

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: masterCards}},
		&fakeUserCardRepo{upsertErr: errors.New("upsert failed")},
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: destCG}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	assertInternalChain(t, err, "usecase: master deck: merge master into cardgroup")
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_ContextCancelled_PassesThrough(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	destCG := mustCardgroup(t, destID, ownerID, "My Deck")

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{listErr: context.Canceled},
		&fakeUserCardRepo{},
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: destCG}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %v", err)
	}
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_VerifyPublishedMaster_ContextCancelled_PassesThrough(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	destCG := mustCardgroup(t, destID, ownerID, "My Deck")

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{findErr: context.Canceled},
		&fakeMasterCardRepo{},
		&fakeUserCardRepo{},
		&fakeUserCG{byID: map[string]*domain.Cardgroup{destID: destCG}},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	assertCancelled(t, err)
	if err != context.Canceled {
		t.Fatalf("expected unwrapped context.Canceled, got %v", err)
	}
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_PostTxFindByID_ContextCancelled_PassesThrough(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	masterCards := []*domain.MasterCard{
		masterCard("mc-1", masterID, "alpha", "first", 0),
	}
	destCG := mustCardgroup(t, destID, ownerID, "My Deck")

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: masterCards}},
		&fakeUserCardRepo{},
		&fakeUserCG{
			byID:              map[string]*domain.Cardgroup{destID: destCG},
			findByIDErr:       context.Canceled,
			findByIDErrOnCall: 2,
		},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	if err != context.Canceled {
		t.Fatalf("expected bare context.Canceled sentinel, got: %v (%T)", err, err)
	}
	assertCancelled(t, err)
}

func TestMasterDeckUsecase_MergeMasterIntoCardgroup_PostTxFindByIDError_PropagatesChain(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	masterCards := []*domain.MasterCard{
		masterCard("mc-1", masterID, "alpha", "first", 0),
	}
	destCG := mustCardgroup(t, destID, ownerID, "My Deck")

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: masterCards}},
		&fakeUserCardRepo{},
		&fakeUserCG{
			byID:              map[string]*domain.Cardgroup{destID: destCG},
			findByIDErr:       errors.New("db down"),
			findByIDErrOnCall: 2,
		},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	assertInternalChain(t, err, "usecase: master deck: merge master into cardgroup: find destination")
}

// If the destination disappears after commit, propagating ErrNotFound would blame the master and hide the committed merge.
func TestMasterDeckUsecase_MergeMasterIntoCardgroup_PostTxDestVanished_NotErrNotFound(t *testing.T) {
	t.Parallel()
	const ownerID = "11111111-1111-7111-8111-111111111111"
	const destID = "22222222-2222-7222-8222-222222222222"
	const masterID = "master-id"

	masterCards := []*domain.MasterCard{
		masterCard("mc-1", masterID, "alpha", "first", 0),
	}
	destCG := mustCardgroup(t, destID, ownerID, "My Deck")

	uc := NewMasterDeckUsecase(
		&fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Master")}},
		&fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: masterCards}},
		&fakeUserCardRepo{},
		&fakeUserCG{
			byID:              map[string]*domain.Cardgroup{destID: destCG},
			findByIDErr:       repository.ErrNotFound,
			findByIDErrOnCall: 2,
		},
		&mockAdminRoleTxReader{},
		stubTxRunner,
		newTestLogger(),
	)

	_, err := uc.MergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID(ownerID))
	require.Error(t, err)
	require.NotErrorIs(t, err, repository.ErrNotFound, "the post-commit read-back must not surface the ErrNotFound sentinel")
	assertInternalChain(t, err, "usecase: master deck: merge master into cardgroup: destination cardgroup vanished after merge commit")
}

func TestPreviewMergeMasterIntoCardgroup_CountsAddedAndUpdated(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	const destID = "cg-1"
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {
			masterCard("mc1", masterID, "Apple", "a", 0),
			masterCard("mc2", masterID, "Banana", "b", 1),
			masterCard("mc3", masterID, "Cherry", "c", 2),
		},
	}}
	user := &fakeUserCardRepo{existingFronts: map[string]map[string]bool{
		destID: {"apple": true, "BANANA": true},
	}}
	userCG := &fakeUserCG{byID: map[string]*domain.Cardgroup{
		destID: {ID: domain.CardgroupID(destID), OwnerID: "owner-1", Name: domain.CardgroupName("My Deck")},
	}}
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter")}}

	uc := NewMasterDeckUsecase(cg, card, user, userCG, &mockAdminRoleTxReader{}, stubTxRunner, newTestLogger())

	got, err := uc.PreviewMergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID("owner-1"))
	require.NoError(t, err)
	require.Equal(t, int64(1), got.Added, "Cherry is new")
	require.Equal(t, int64(2), got.Updated, "Apple + Banana already present")
	require.Equal(t, []string{"apple", "banana", "cherry"}, user.countFrontsInputs[0])
	assert.Equal(t, 1, cg.pooledCalls, "the dry run verifies published status on a pooled connection")
	assert.Empty(t, cg.txHandles, "a read-only dry run opens no transaction and takes no row lock")
}

// Cards survive unpublishing, so counting them alone could preview a merge that would be rejected.
func TestPreviewMergeMasterIntoCardgroup_MasterUnpublished_ReturnsNotFound(t *testing.T) {
	t.Parallel()

	const masterID = "m-unpublished"
	const destID = "cg-1"
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {masterCard("mc1", masterID, "Apple", "a", 0)},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{byID: map[string]*domain.Cardgroup{
		destID: {ID: domain.CardgroupID(destID), OwnerID: "owner-1", Name: domain.CardgroupName("My Deck")},
	}}
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{}}

	uc := NewMasterDeckUsecase(cg, card, user, userCG, &mockAdminRoleTxReader{}, stubTxRunner, newTestLogger())

	_, err := uc.PreviewMergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), domain.UserID("owner-1"))
	require.ErrorIs(t, err, repository.ErrNotFound,
		"the dry run must surface ErrNotFound so PreviewMergeMaster collapses it into the not-found outcome")
	assert.Zero(t, user.countFrontsCalls, "no tally is computed for a deck that has left the catalog")
}

func TestPreviewMergeMasterIntoCardgroup_DestNotOwned_RejectedBeforeAnyRead(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	const destID = "cg-1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {masterCard("mc1", masterID, "Apple", "a", 0)},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{byID: map[string]*domain.Cardgroup{
		destID: {ID: domain.CardgroupID(destID), OwnerID: "other-owner", Name: domain.CardgroupName("Other Deck")},
	}}
	uc := NewMasterDeckUsecase(cg, card, user, userCG, &mockAdminRoleTxReader{}, stubTxRunner, newTestLogger())

	_, err := uc.PreviewMergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), "owner-1")
	assert.Error(t, err)
	assert.Zero(t, user.countFrontsCalls)
	assert.Zero(t, cg.pooledCalls)
}

func TestPreviewMergeMasterIntoCardgroup_DestNotFound_RejectedBeforeAnyRead(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	const destID = "cg-1"
	cg := &fakeMasterCGRepo{byID: map[string]*domain.MasterCardgroup{masterID: masterCG(masterID, "Starter")}}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{
		masterID: {masterCard("mc1", masterID, "Apple", "a", 0)},
	}}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{byID: map[string]*domain.Cardgroup{}}
	uc := NewMasterDeckUsecase(cg, card, user, userCG, &mockAdminRoleTxReader{}, stubTxRunner, newTestLogger())

	_, err := uc.PreviewMergeMasterIntoCardgroup(context.Background(), masterID, domain.CardgroupID(destID), "owner-1")
	assert.Error(t, err)
	assert.Zero(t, user.countFrontsCalls)
	assert.Zero(t, cg.pooledCalls)
}

func TestSeedForNewUser_Admin_ReceivesEveryStarterBeyondLimit(t *testing.T) {
	t.Parallel()

	ids := []string{"s1", "s2", "s3", "s4", "s5", "s6"}
	byID := map[string]*domain.MasterCardgroup{}
	byMaster := map[string][]*domain.MasterCard{}
	starters := make([]*domain.MasterCardgroup, 0, len(ids))
	for _, id := range ids {
		m := masterCG(id, "Deck "+id)
		byID[id] = m
		starters = append(starters, m)
		byMaster[id] = []*domain.MasterCard{masterCard("c-"+id, id, "f-"+id, "b-"+id, 0)}
	}
	cg := &fakeMasterCGRepo{byID: byID, starters: starters}
	card := &fakeMasterCardRepo{byMaster: byMaster}
	user := &fakeUserCardRepo{}
	userCG := &fakeUserCG{count: 0}

	roles := &mockAdminRoleTxReader{isAdmin: true}
	runner, _ := recordingTxRunner()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	uc := NewMasterDeckUsecase(cg, card, user, userCG, roles, runner, logger)

	seeded, err := uc.SeedForNewUser(context.Background(), "admin-starter-user")

	require.NoError(t, err)
	require.Len(t, seeded, 6)
	assert.Equal(t, 6, userCG.createCalls)
	assert.Equal(t, 1, roles.calls)
	assert.NotContains(t, logs.String(), `"level":"WARN"`)
}

func TestSeedForNewUser_AdminRoleReadInsideLockTx(t *testing.T) {
	t.Parallel()

	userCG := &fakeUserCG{}
	roles := &mockAdminRoleTxReader{onCall: func() {
		require.Equal(t, 1, userCG.lockCalls)
		require.Zero(t, userCG.calls)
	}}
	runner, calls := recordingTxRunner()
	uc := NewMasterDeckUsecase(&fakeMasterCGRepo{}, &fakeMasterCardRepo{}, &fakeUserCardRepo{}, userCG, roles, runner, newTestLogger())

	_, err := uc.SeedForNewUser(context.Background(), "new-user")
	require.NoError(t, err)
	assert.Equal(t, 1, *calls)
	require.NotNil(t, userCG.lockTx)
	assert.Same(t, userCG.lockTx, userCG.countTx)
	assert.Equal(t, 1, roles.calls)
	assert.Same(t, userCG.lockTx, roles.gotTx)
	assert.Equal(t, "new-user", roles.gotUser)
	assert.Equal(t, domain.AdminRoleName, roles.gotRole)
}

func TestSeedForNewUser_AdminRoleReadError_AbortsWithoutCopy(t *testing.T) {
	t.Parallel()

	boom := errors.New("db down")
	cg := &fakeMasterCGRepo{}
	userCG := &fakeUserCG{}
	roles := &mockAdminRoleTxReader{err: boom}
	runner, _ := recordingTxRunner()
	uc := NewMasterDeckUsecase(cg, &fakeMasterCardRepo{}, &fakeUserCardRepo{}, userCG, roles, runner, newTestLogger())

	seeded, err := uc.SeedForNewUser(context.Background(), "new-user")
	require.ErrorIs(t, err, boom)
	assertInternalChain(t, err, "usecase: master deck: seed for new user")
	assertInternalChain(t, err, "read admin role")
	assert.Nil(t, seeded)
	assert.Zero(t, userCG.calls)
	assert.Zero(t, cg.startersCall)
	assert.Zero(t, userCG.createCalls)
}

func TestSeedForNewUser_AdminWithExistingDeck_NoOps(t *testing.T) {
	t.Parallel()

	const masterID = "m1"
	starter := masterCG(masterID, "Starter Deck")
	cg := &fakeMasterCGRepo{
		byID:     map[string]*domain.MasterCardgroup{masterID: starter},
		starters: []*domain.MasterCardgroup{starter},
	}
	card := &fakeMasterCardRepo{byMaster: map[string][]*domain.MasterCard{masterID: {masterCard("mc1", masterID, "f", "b", 0)}}}
	userCG := &fakeUserCG{count: 1}
	roles := &mockAdminRoleTxReader{isAdmin: true}
	runner, _ := recordingTxRunner()
	uc := NewMasterDeckUsecase(cg, card, &fakeUserCardRepo{}, userCG, roles, runner, newTestLogger())

	seeded, err := uc.SeedForNewUser(context.Background(), "returning-admin")
	require.NoError(t, err)
	assert.Empty(t, seeded)
	assert.Equal(t, 1, roles.calls)
	assert.Zero(t, cg.startersCall)
	assert.Zero(t, userCG.createCalls)
}
