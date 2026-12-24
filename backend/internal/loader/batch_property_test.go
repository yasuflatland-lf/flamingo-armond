package loader

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/graph-gophers/dataloader/v7"
	"pgregory.net/rapid"

	"backend/internal/domain"
	"backend/internal/repository"
)

func checkResultsFollowKeys[V any](t *rapid.T, name string, batch dataloader.BatchFunc[string, V], calls *int, keys []string, want func(key string) (V, error)) {
	t.Helper()
	results := batch(t.Context(), slices.Clone(keys))
	if *calls != 1 {
		t.Fatalf("%s: repository calls = %d, want 1", name, *calls)
	}
	if len(results) != len(keys) {
		t.Fatalf("%s: results = %d, want %d", name, len(results), len(keys))
	}
	for i, key := range keys {
		got := results[i]
		if got == nil {
			t.Fatalf("%s: result %d for %q is nil", name, i, key)
		}
		value, err := want(key)
		if !reflect.DeepEqual(got.Data, value) || !errors.Is(got.Error, err) {
			t.Fatalf("%s: result %d for %q = (%#v, %v), want (%#v, %v)", name, i, key, got.Data, got.Error, value, err)
		}
	}
}

type ledger[V any] struct {
	rows     map[string]V
	calls    int
	received []string
}

func (l *ledger[V]) lookup(keys []string) map[string]V {
	l.calls++
	l.received = slices.Clone(keys)
	rows := make(map[string]V)
	for _, key := range keys {
		if value, ok := l.rows[key]; ok {
			rows[key] = value
		}
	}
	return rows
}

func (l *ledger[V]) want(key string) (V, error) {
	return l.rows[key], nil
}

func (l *ledger[V]) wantOrNotFound(key string) (V, error) {
	value, ok := l.rows[key]
	if !ok {
		return value, ErrNotFound
	}
	return value, nil
}

type cardLedger struct {
	repository.CardReadRepository
	ledger[*domain.Card]
}

func (r *cardLedger) FindByIDs(_ context.Context, keys []string) (map[string]*domain.Card, error) {
	return r.lookup(keys), nil
}

type cardgroupLedger struct {
	repository.CardgroupRepository
	ledger[*domain.Cardgroup]
}

func (r *cardgroupLedger) FindByIDs(_ context.Context, keys []string) (map[string]*domain.Cardgroup, error) {
	return r.lookup(keys), nil
}

type roleLedger struct {
	repository.UserRoleRepository
	ledger[[]*domain.Role]
}

func (r *roleLedger) ListByUserIDs(_ context.Context, keys []string) (map[string][]*domain.Role, error) {
	return r.lookup(keys), nil
}

type signInLedger struct {
	repository.UserRepository
	ledger[*time.Time]
}

func (r *signInLedger) LastSignInByUserIDs(_ context.Context, keys []string) (map[string]*time.Time, error) {
	return r.lookup(keys), nil
}

type fsrsLedger struct {
	ledger[*domain.UserCardFSRS]
	userID string
}

func (r *fsrsLedger) FindByUserAndCardIDs(_ context.Context, userID string, keys []string) (map[string]*domain.UserCardFSRS, error) {
	rows := r.lookup(keys)
	if userID != r.userID {
		return map[string]*domain.UserCardFSRS{}, nil
	}
	return rows, nil
}

type preferenceLedger struct {
	repository.UserPreferenceRepository
	ledger[*domain.UserPreference]
}

func (r *preferenceLedger) FindByUserIDs(_ context.Context, keys []string) ([]*domain.UserPreference, error) {
	rows := r.lookup(keys)
	prefs := make([]*domain.UserPreference, 0, len(rows))
	for _, key := range keys {
		if pref, ok := rows[key]; ok {
			prefs = append(prefs, pref)
			delete(rows, key)
		}
	}
	// Expose any reliance on repository order instead of user IDs.
	slices.Reverse(prefs)
	return prefs, nil
}

func drawKeys(t *rapid.T) ([]string, []string) {
	ids := rapid.SliceOfNDistinct(rapid.StringMatching("[a-z]{1,4}"), 1, 8, func(id string) string { return id }).Draw(t, "ids")
	keys := rapid.SliceOfN(rapid.SampledFrom(ids), 1, 30).Draw(t, "keys")
	return ids, keys
}

func drawLedger[V any](t *rapid.T, value func(string) V) (ledger[V], []string) {
	ids, keys := drawKeys(t)
	rows := make(map[string]V)
	for _, id := range ids {
		if rapid.Bool().Draw(t, "registered "+id) {
			rows[id] = value(id)
		}
	}
	return ledger[V]{rows: rows}, keys
}

func TestBatchFuncs_Property_ResultsFollowKeys(t *testing.T) {
	t.Run("card", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			rows, keys := drawLedger(t, func(id string) *domain.Card {
				return &domain.Card{ID: domain.CardID(id)}
			})
			repo := &cardLedger{ledger: rows}
			checkResultsFollowKeys(t, "card", cardBatchFunc(repo), &repo.calls, keys, repo.wantOrNotFound)
		})
	})
	t.Run("cardgroup", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			rows, keys := drawLedger(t, func(id string) *domain.Cardgroup {
				return &domain.Cardgroup{ID: domain.CardgroupID(id)}
			})
			repo := &cardgroupLedger{ledger: rows}
			checkResultsFollowKeys(t, "cardgroup", cardgroupBatchFunc(repo), &repo.calls, keys, repo.wantOrNotFound)
		})
	})
	t.Run("roleByUserID", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			rows, keys := drawLedger(t, func(id string) []*domain.Role {
				return []*domain.Role{{ID: domain.RoleID(id), Name: domain.RoleName(id)}}
			})
			repo := &roleLedger{ledger: rows}
			checkResultsFollowKeys(t, "roleByUserID", roleByUserIDBatchFunc(repo), &repo.calls, keys, func(key string) ([]*domain.Role, error) {
				return append([]*domain.Role{}, repo.rows[key]...), nil
			})
		})
	})
	t.Run("lastSignInByUserID", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			ids, keys := drawKeys(t)
			repo := &signInLedger{}
			repo.rows = make(map[string]*time.Time)
			for i, id := range ids {
				switch rapid.SampledFrom([]string{"missing", "nil", "timestamp"}).Draw(t, "sign-in "+id) {
				case "nil":
					repo.rows[id] = nil
				case "timestamp":
					stamp := time.Unix(int64(i), 0)
					repo.rows[id] = &stamp
				}
			}
			checkResultsFollowKeys(t, "lastSignInByUserID", lastSignInByUserIDBatchFunc(repo), &repo.calls, keys, repo.want)
		})
	})
	t.Run("userCardFSRS", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			const viewer = "viewer"
			rows, keys := drawLedger(t, func(id string) *domain.UserCardFSRS {
				return &domain.UserCardFSRS{UserID: viewer, CardID: domain.CardID(id)}
			})
			repo := &fsrsLedger{ledger: rows, userID: viewer}
			checkResultsFollowKeys(t, "userCardFSRS", userCardFSRSBatchFunc(repo, viewer), &repo.calls, keys, repo.want)
		})
	})
	t.Run("userPreference", func(t *testing.T) {
		rapid.Check(t, func(t *rapid.T) {
			rows, keys := drawLedger(t, func(id string) *domain.UserPreference {
				return &domain.UserPreference{UserID: domain.UserID(id)}
			})
			repo := &preferenceLedger{ledger: rows}
			checkResultsFollowKeys(t, "userPreference", userPreferenceBatchFunc(repo), &repo.calls, keys, repo.want)
		})
	})
}

func checkSharedBatch[V any](t *testing.T, name string, loader *dataloader.Loader[string, V], repo *ledger[V]) {
	t.Helper()
	keys := []string{"a", "b", "c"}
	_, errs := loader.LoadMany(t.Context(), keys)()
	if errs != nil {
		t.Errorf("%s: LoadMany errors = %v", name, errs)
	}
	if repo.calls != 1 {
		t.Errorf("%s: repository calls = %d, want 1", name, repo.calls)
	}
	slices.Sort(repo.received)
	if !slices.Equal(repo.received, keys) {
		t.Errorf("%s: repository keys = %v, want %v", name, repo.received, keys)
	}
}

func TestLoaders_ConcurrentLoadsShareOneBatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		users := &signInLedger{}
		roles := &roleLedger{}
		groups := &cardgroupLedger{}
		groups.rows = map[string]*domain.Cardgroup{"a": {ID: "a"}, "b": {ID: "b"}, "c": {ID: "c"}}
		cards := &cardLedger{}
		cards.rows = map[string]*domain.Card{"a": {ID: "a"}, "b": {ID: "b"}, "c": {ID: "c"}}
		prefs := &preferenceLedger{}
		fsrs := &fsrsLedger{userID: "viewer"}
		loaders := NewWithUserCardFSRS(users, roles, groups, cards, prefs, fsrs, "viewer")

		checkSharedBatch(t, "RoleByUserID", loaders.RoleByUserID, &roles.ledger)
		checkSharedBatch(t, "LastSignInByUserID", loaders.LastSignInByUserID, &users.ledger)
		checkSharedBatch(t, "Cardgroup", loaders.Cardgroup, &groups.ledger)
		checkSharedBatch(t, "Card", loaders.Card, &cards.ledger)
		checkSharedBatch(t, "UserCardFSRS", loaders.UserCardFSRS, &fsrs.ledger)
		checkSharedBatch(t, "UserPreference", loaders.UserPreference, &prefs.ledger)
	})
}
