package repository

import (
	"testing"

	"laguna-escondida/backend/internal/domain/aggregate/bill"
	"laguna-escondida/backend/internal/domain/dto"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The submission job rebuilds the invoice from bill_products, so a lost quantity makes the
// provider refuse the invoice (header total ≠ sum of lines). Run with DB_HOST empty.
func TestBillRepository_Create_KeepsLineQuantities(t *testing.T) {
	rig := newNotesRig(t)

	seed := func(name string, price int64) *dto.Product {
		id := uuid.NewString()
		require.NoError(t, rig.db.DB.WithContext(rig.ctx).Create(&productModel{
			ID: id, Name: name, Category: "Platos", ProductType: "SELLABLE", UnitOfMeasure: "unit",
			Version: 1, UnitPrice: decimal.NewFromInt(price), VAT: decimal.Zero, VATAmount: decimal.Zero,
			ICO: decimal.Zero, ICOAmount: decimal.Zero, SKU: "SKU-" + id[:8], TotalPriceWithTaxes: decimal.NewFromInt(price),
		}).Error)
		return &dto.Product{ID: id, Name: name, Category: "Platos", SKU: "SKU-" + id[:8], TotalPriceWithTaxes: decimal.NewFromInt(price)}
	}
	mojarra := seed("Mojarra frita", 50000)
	cazuela := seed("Cazuela de mariscos", 65000)

	ico := decimal.RequireFromString("0.08")
	lines := []*bill.BillProduct{
		bill.NewBillProduct(mojarra.ID, 2, mojarra.TotalPriceWithTaxes, mojarra.Name, nil, mojarra.Category, mojarra.SKU, nil, decimal.Zero, ico),
		bill.NewBillProduct(cazuela.ID, 3, cazuela.TotalPriceWithTaxes, cazuela.Name, nil, cazuela.Category, cazuela.SKU, nil, decimal.Zero, ico),
	}
	aggregate, err := bill.NewBillFromCreateElectronicInvoiceRequest(&dto.ElectronicInvoice{PaymentCode: "cash"}, lines)
	require.NoError(t, err)

	require.NoError(t, NewBillRepository(rig.db.DB).Create(rig.ctx, aggregate, []*dto.Product{mojarra, cazuela}))

	var rows []billProductModel
	require.NoError(t, rig.db.DB.WithContext(rig.ctx).Where("bill_id = ?", aggregate.ToDTO().ID).Find(&rows).Error)
	got := map[string]int{}
	for _, row := range rows {
		got[row.ProductID] = row.Quantity
	}
	assert.Equal(t, map[string]int{mojarra.ID: 2, cazuela.ID: 3}, got)
}
