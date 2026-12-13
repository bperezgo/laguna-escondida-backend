package repository

import (
	"testing"

	"laguna-escondida/backend/internal/domain/dto"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Boots its own testcontainers Postgres like invoice_note_repository_integration_test.go;
// run with DB_HOST empty.
func TestBillRepository_FindByCriteria_CreditedAmount(t *testing.T) {
	rig := newNotesRig(t)
	bills := NewBillRepository(rig.db.DB)

	plain := rig.seedBill(t, rig.ctx, 100000, "tas-plain")
	partial := rig.seedBill(t, rig.ctx, 100000, "tas-partial")
	voided := rig.seedBill(t, rig.ctx, 80000, "tas-voided")

	rig.create(t, rig.newNote(partial, dto.InvoiceNoteKindCredit, 1, 30000))
	rejected := rig.newNote(partial, dto.InvoiceNoteKindCredit, 1, 10000)
	rig.create(t, rejected)
	require.NoError(t, rig.repo.MarkRejected(rig.ctx, rejected.ID, "rechazada"))
	rig.create(t, rig.newNote(partial, dto.InvoiceNoteKindDebit, 1, 5000))
	rig.create(t, rig.newNote(voided, dto.InvoiceNoteKindVoid, 0, 80000))

	items, total, err := bills.FindByCriteria(rig.ctx, dto.NewBillCriteria())

	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	byID := map[string]dto.InvoiceListItem{}
	for _, item := range items {
		byID[item.ID] = item
	}
	require.Len(t, byID, 3)

	assert.True(t, byID[plain].CreditedAmount.IsZero())
	assert.False(t, byID[plain].Voided)

	assert.True(t, byID[partial].CreditedAmount.Equal(decimal.NewFromInt(30000)), "got %s", byID[partial].CreditedAmount)
	assert.False(t, byID[partial].Voided)

	assert.True(t, byID[voided].CreditedAmount.Equal(decimal.NewFromInt(80000)))
	assert.True(t, byID[voided].Voided)
}
