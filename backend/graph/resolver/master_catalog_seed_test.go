package resolver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"backend/internal/domain"
)

func TestMutationResolver_SeedDefaultStarterCardgroups_Success(t *testing.T) {
	t.Parallel()

	stub := &stubMasterCatalogUC{
		seedOut: []*domain.Cardgroup{
			{ID: domain.CardgroupID("cg1"), OwnerID: "u1", Name: domain.CardgroupName("Deck A")},
			{ID: domain.CardgroupID("cg2"), OwnerID: "u1", Name: domain.CardgroupName("Deck B")},
		},
	}
	r := &Resolver{MasterCatalogImportUC: stub}

	res, err := r.Mutation().SeedDefaultStarterCardgroups(context.Background())
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Cardgroups, 2)
	assert.Equal(t, "cg1", res.Cardgroups[0].ID)
	assert.Equal(t, "cg2", res.Cardgroups[1].ID)
}
