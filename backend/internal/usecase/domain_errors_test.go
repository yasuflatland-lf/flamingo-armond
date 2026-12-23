package usecase

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

func TestTranslateFieldErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		translate func(error) error
		input     error
		wantField string
		wantMsg   string
	}{
		{translateBioErr, domain.ErrBioTooLong, "bio", fmt.Sprintf("bio must be at most %d characters", domain.BioMax)},
		{translateBioErr, domain.ErrBioInvalidCharacter, "bio", "bio contains a character that cannot be saved"},
		{translateCardErr, domain.ErrCardFrontRequired, "front", "front is required"},
		{translateCardErr, domain.ErrCardFrontInvalidCharacter, "front", "front contains a character that cannot be saved"},
		{translateCardErr, domain.ErrCardFrontTooLong, "front", fmt.Sprintf("front must be at most %d characters", domain.CardTextMax)},
		{translateCardErr, domain.ErrCardBackRequired, "back", "back is required"},
		{translateCardErr, domain.ErrCardBackInvalidCharacter, "back", "back contains a character that cannot be saved"},
		{translateCardErr, domain.ErrCardBackTooLong, "back", fmt.Sprintf("back must be at most %d characters", domain.CardTextMax)},
		{translateCardgroupNameErr, domain.ErrCardgroupNameRequired, "name", "name is required"},
		{translateCardgroupNameErr, domain.ErrCardgroupNameInvalidCharacter, "name", "name contains a character that cannot be saved"},
		{translateCardgroupNameErr, domain.ErrCardgroupNameTooLong, "name", fmt.Sprintf("name must be at most %d characters", domain.CardgroupNameMax)},
		{translateDescriptionErr, domain.ErrDescriptionTooLong, "description", fmt.Sprintf("description must be at most %d characters", domain.DescriptionMax)},
		{translateDescriptionErr, domain.ErrDescriptionInvalidCharacter, "description", "description contains a character that cannot be saved"},
		{translateDisplayNameErr, domain.ErrDisplayNameRequired, "displayName", "displayName is required"},
		{translateDisplayNameErr, domain.ErrDisplayNameInvalidCharacter, "displayName", "displayName contains a character that cannot be saved"},
		{translateDisplayNameErr, domain.ErrDisplayNameTooLong, "displayName", fmt.Sprintf("displayName must be at most %d characters", domain.DisplayNameMax)},
		{translateDisplayNameErr, domain.ErrDisplayNameReserved, "displayName", "displayName is reserved"},
		{translateRoleNameErr, domain.ErrRoleNameRequired, "name", "name is required"},
		{translateRoleNameErr, domain.ErrRoleNameTooLong, "name", fmt.Sprintf("name must be at most %d characters", domain.RoleNameMax)},
		{translateRoleNameErr, domain.ErrRoleNameInvalid, "name", "name must contain only lowercase letters, digits, '_' or '-'"},
	}

	for _, tc := range cases {
		t.Run(tc.input.Error(), func(t *testing.T) {
			t.Parallel()
			assertValidationError(t, tc.translate(tc.input), tc.wantField, tc.wantMsg)
		})
	}

	translators := []struct {
		translate func(error) error
		stage     string
	}{
		{translateBioErr, "usecase: translate bio error"},
		{translateCardErr, "usecase: translate card err: unexpected domain error"},
		{translateCardgroupNameErr, "usecase: translate cardgroup name error"},
		{translateDescriptionErr, "usecase: translate description error"},
		{translateDisplayNameErr, "usecase: translate display name error"},
		{translateRoleNameErr, "usecase: translate role name error"},
	}

	for _, tc := range translators {
		t.Run(tc.stage, func(t *testing.T) {
			t.Parallel()
			require.NoError(t, tc.translate(nil))

			err := tc.translate(errors.New("surprise"))
			assertInternalChain(t, err, tc.stage)
			require.EqualError(t, err, tc.stage+": surprise")
		})
	}
}
