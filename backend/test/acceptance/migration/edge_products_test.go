package migration

import (
	"context"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/tenant"
	"laguna-escondida/backend/internal/platform/postgres/migrations"
	"laguna-escondida/backend/internal/platform/postgres/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A box whose trim was blocked stays at the shared version, without plate_option_slots; its
// product list must still answer.
const edgeProductsDBName = "laguna_accept_edge_products"

func TestEdgeProducts_ListOnTrimmedAndUntrimmedBoxes(t *testing.T) {
	if !gateEnabled() {
		t.Skip("Skipping acceptance test. Set RUN_ACCEPTANCE_TESTS=true to run (needs Docker or DB_HOST).")
	}

	ctx := context.Background()
	base, container := resolveConn(t, ctx)
	if container != nil {
		defer func() { _ = container.Terminate(ctx) }()
	}

	for _, tc := range []struct {
		name    string
		trimmed bool
	}{
		{"untrimmed box", false},
		{"up-to-date box", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := migrateTo(t, base, edgeProductsDBName, migrations.Edge, migrations.SharedVersion)
			if tc.trimmed {
				closeGorm(db)
				db = migrateFresh(t, base, edgeProductsDBName, migrations.Edge)
			}
			defer closeGorm(db)
			orgCtx := tenant.WithOrg(ctx, lagunaOrgID)
			p := pullResponse(time.Now().UTC().Truncate(time.Microsecond)).Products[0]
			require.NoError(t, repository.NewSyncReferenceRepository(db).UpsertProducts(orgCtx, []dto.ProductSyncPayload{p}))
			products := repository.NewProductRepository(db)

			withSlots, err := products.FindIDsWithOptionSlots(orgCtx, []string{p.ID})

			require.NoError(t, err)
			assert.False(t, withSlots[p.ID])
		})
	}
}
