package repository

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rotisserie/eris"
	"github.com/stretchr/testify/require"
)

// Constraint names come from pg_constraint in the migrated public schema.
const (
	cardgroupsOwnerFK = "cardgroups_owner_id_fkey"
	cardgroupsPK      = "cardgroups_pkey"

	cardsCardgroupFK = "cards_cardgroup_id_fkey"
	cardsPK          = "cards_pkey"

	masterCardgroupsPK = "master_cardgroups_pkey"

	masterCardsCardgroupFK = "master_cards_master_cardgroup_id_fkey"
	masterCardsPK          = "master_cards_pkey"

	rolesNameKey = "roles_name_key"
	rolesPK      = "roles_pkey"

	userPreferencesCardgroupFK = "user_preferences_last_viewed_cardgroup_id_fkey"
	userPreferencesPK          = "user_preferences_pkey"
	userPreferencesUserFK      = "user_preferences_user_id_fkey"

	userRolesPK     = "user_roles_pkey"
	userRolesRoleFK = "user_roles_role_id_fkey"
	userRolesUserFK = "user_roles_user_id_fkey"
)

var (
	cardgroupsConstraints       = []string{cardgroupsOwnerFK, cardgroupsPK}
	cardsConstraints            = []string{cardsCardgroupFK, cardsPK, cardsFrontIndex}
	masterCardgroupsConstraints = []string{masterCardgroupsPK, masterCardgroupsNameIndex}
	masterCardsConstraints      = []string{masterCardsCardgroupFK, masterCardsPK, masterCardsFrontIndex}
	rolesConstraints            = []string{rolesNameKey, rolesPK}
	userPreferencesConstraints  = []string{userPreferencesCardgroupFK, userPreferencesPK, userPreferencesUserFK}
	userRolesConstraints        = []string{userRolesPK, userRolesRoleFK, userRolesUserFK}
)

type acceptedViolation struct {
	code       string
	constraint string
	want       error
}

var constraintClassifiers = []struct {
	name        string
	classify    func(error) error
	constraints []string
	accepted    []acceptedViolation
	notFound    bool
}{
	{
		name:        "classifyCardDuplicateFront",
		classify:    classifyCardDuplicateFront,
		constraints: cardsConstraints,
		accepted:    []acceptedViolation{{"23505", cardsFrontIndex, ErrCardDuplicateFront}},
		notFound:    false,
	},
	{
		name:        "classifyCardFKError",
		classify:    classifyCardFKError,
		constraints: cardsConstraints,
		accepted:    []acceptedViolation{{"23503", cardsCardgroupFK, ErrCardCardgroupNotFound}},
		notFound:    true,
	},
	{
		name:        "classifyCardgroupOwnerFKError",
		classify:    classifyCardgroupOwnerFKError,
		constraints: cardgroupsConstraints,
		accepted:    []acceptedViolation{{"23503", cardgroupsOwnerFK, ErrCardgroupOwnerNotFound}},
		notFound:    false,
	},
	{
		name:        "classifyMasterCardFKError",
		classify:    classifyMasterCardFKError,
		constraints: masterCardsConstraints,
		accepted:    []acceptedViolation{{"23503", masterCardsCardgroupFK, ErrMasterCardgroupNotFound}},
		notFound:    true,
	},
	{
		name:        "classifyMasterCardDuplicateFront",
		classify:    classifyMasterCardDuplicateFront,
		constraints: masterCardsConstraints,
		accepted:    []acceptedViolation{{"23505", masterCardsFrontIndex, ErrCardDuplicateFront}},
		notFound:    false,
	},
	{
		name:        "classifyMasterCardgroupDuplicateName",
		classify:    classifyMasterCardgroupDuplicateName,
		constraints: masterCardgroupsConstraints,
		accepted:    []acceptedViolation{{"23505", masterCardgroupsNameIndex, ErrMasterCardgroupDuplicateName}},
		notFound:    false,
	},
	{
		name:        "classifyRoleNameDuplicate",
		classify:    classifyRoleNameDuplicate,
		constraints: rolesConstraints,
		accepted:    []acceptedViolation{{"23505", rolesNameKey, ErrRoleDuplicate}},
		notFound:    false,
	},
	{
		name:        "classifyFKError",
		classify:    classifyFKError,
		constraints: userRolesConstraints,
		accepted: []acceptedViolation{
			{"23503", userRolesUserFK, ErrUserNotFound},
			{"23503", userRolesRoleFK, ErrRoleNotFound},
		},
		notFound: true,
	},
	{
		name:        "classifyUserPreferenceCardgroupFKError",
		classify:    classifyUserPreferenceCardgroupFKError,
		constraints: userPreferencesConstraints,
		accepted: []acceptedViolation{
			{"23503", userPreferencesCardgroupFK, ErrCardgroupNotFound},
			{"22P02", "", ErrCardgroupNotFound},
		},
		notFound: true,
	},
}

func TestConstraintClassifiers_AcceptOnlyTheirConstraint(t *testing.T) {
	t.Parallel()

	for _, classifier := range constraintClassifiers {
		t.Run(classifier.name, func(t *testing.T) {
			for _, code := range []string{"23503", "23505", "23514", "22P02"} {
				for _, constraint := range classifier.constraints {
					t.Run(code+"/"+constraint, func(t *testing.T) {
						var want error
						for _, accepted := range classifier.accepted {
							if accepted.code == code && (accepted.constraint == constraint || accepted.constraint == "") {
								want = accepted.want
								break
							}
						}
						got := classifier.classify(&pgconn.PgError{Code: code, ConstraintName: constraint})
						if want == nil {
							require.NoError(t, got)
						} else {
							require.ErrorIs(t, got, want)
						}
					})
				}
			}
		})
	}
}

func TestConstraintClassifiers_IgnoreOtherErrors(t *testing.T) {
	t.Parallel()

	for _, classifier := range constraintClassifiers {
		t.Run(classifier.name, func(t *testing.T) {
			require.NoError(t, classifier.classify(nil))
			require.NoError(t, classifier.classify(errors.New("non-Postgres error")))
		})
	}
}

func TestConstraintClassifiers_SeeThroughWraps(t *testing.T) {
	t.Parallel()

	for _, classifier := range constraintClassifiers {
		t.Run(classifier.name, func(t *testing.T) {
			for _, accepted := range classifier.accepted {
				t.Run(accepted.code+"/"+accepted.constraint, func(t *testing.T) {
					pgErr := &pgconn.PgError{Code: accepted.code, ConstraintName: accepted.constraint}
					got := classifier.classify(eris.Wrap(pgErr, "repository: write"))
					require.ErrorIs(t, got, accepted.want)
				})
			}
		})
	}
}

func TestConstraintClassifiers_NotFoundJoins(t *testing.T) {
	t.Parallel()

	for _, classifier := range constraintClassifiers {
		t.Run(classifier.name, func(t *testing.T) {
			for _, accepted := range classifier.accepted {
				t.Run(accepted.code+"/"+accepted.constraint, func(t *testing.T) {
					got := classifier.classify(&pgconn.PgError{Code: accepted.code, ConstraintName: accepted.constraint})
					require.ErrorIs(t, got, accepted.want)
					require.Equal(t, classifier.notFound, errors.Is(got, ErrNotFound))
				})
			}
		})
	}
}
