package ordering

import (
	"context"
	"net/http"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/tenant"
	"laguna-escondida/backend/internal/platform/postgres/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func hideFromAgent(t *testing.T, productID string) {
	t.Helper()
	require.NoError(t, cloudDB.Exec("UPDATE products SET available_to_agent = false WHERE id = ?", productID).Error)
}

func listedProducts(t *testing.T, c *cloud, key string) map[string]dto.Product {
	t.Helper()
	resp := c.withKey(key, http.MethodGet, "/api/products", nil)
	require.Equal(t, http.StatusOK, resp.status, string(resp.body))
	var list dto.ProductListResponse
	resp.decode(t, &list)
	byID := make(map[string]dto.Product, len(list.Products))
	for _, p := range list.Products {
		byID[p.ID] = *p
	}
	return byID
}

func TestAgentMenu_ListOmitsHiddenProducts(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	hidden := seedProduct(t, r.orgID, "Limonada vaso")
	hideFromAgent(t, hidden)

	agentList := listedProducts(t, c, r.agentKey)
	assert.Contains(t, agentList, r.productID)
	assert.NotContains(t, agentList, hidden)

	managerList := listedProducts(t, c, r.managerKey)
	require.Contains(t, managerList, hidden)
	assert.False(t, managerList[hidden].AvailableToAgent)
	assert.True(t, managerList[r.productID].AvailableToAgent)
}

func TestAgentMenu_HiddenProductIs404ForAgent(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	hidden := seedProduct(t, r.orgID, "Limonada vaso")
	hideFromAgent(t, hidden)
	missing := c.withKey(r.agentKey, http.MethodGet, "/api/products/"+uuid.NewString(), nil)

	for _, path := range []string{"/api/products/" + hidden, "/api/products/" + hidden + "/option-slots"} {
		resp := c.withKey(r.agentKey, http.MethodGet, path, nil)
		assert.Equal(t, http.StatusNotFound, resp.status, path)
		assert.JSONEq(t, string(missing.body), string(resp.body), "hidden reads exactly like missing: %s", path)
	}

	resp := c.withKey(r.managerKey, http.MethodGet, "/api/products/"+hidden, nil)
	assert.Equal(t, http.StatusOK, resp.status, string(resp.body))
}

func TestAgentMenu_AgentCannotUpdateFlag(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()

	resp := c.withKey(r.agentKey, http.MethodPut, "/api/products/"+r.productID, map[string]any{
		"name": "Mojarra frita", "category": "platos", "product_type": "SELLABLE", "unit_of_measure": "unit",
		"vat": "0", "ico": "8", "taxes_format": "percentage", "sku": "SKU-X", "total_price_with_taxes": "20000",
		"available_to_agent": false,
	})

	assert.Equal(t, http.StatusForbidden, resp.status, string(resp.body))
	var available bool
	require.NoError(t, cloudDB.Raw("SELECT available_to_agent FROM products WHERE id = ?", r.productID).Scan(&available).Error)
	assert.True(t, available)
}

func TestAgentMenu_OtherOrganizationProductIs404(t *testing.T) {
	c := newCloud(t)
	a := c.newRestaurant()
	b := c.newRestaurant()

	resp := c.withKey(a.agentKey, http.MethodGet, "/api/products/"+b.productID, nil)

	assert.Equal(t, http.StatusNotFound, resp.status, string(resp.body))
}

func TestAgentMenu_ListReportsHasOptionSlots(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	plate := seedProduct(t, r.orgID, "Tilapia")
	require.NoError(t, cloudDB.Exec("UPDATE products SET product_type = 'COMPOSITE' WHERE id = ?", plate).Error)
	now := time.Now().UTC()
	slotID := uuid.NewString()
	require.NoError(t, repository.NewPlateOptionSlotRepository(cloudDB).ReplaceForCompositeProduct(
		tenant.WithOrg(context.Background(), r.orgID), plate, []dto.PlateOptionSlot{{
			ID: slotID, CompositeProductID: plate, Name: "Arroz", Position: 0, CreatedAt: now, UpdatedAt: now,
			Choices: []dto.PlateOptionChoice{{ID: uuid.NewString(), Name: "Sin arroz", IsDefault: true, CreatedAt: now, UpdatedAt: now}},
		}}))

	list := listedProducts(t, c, r.agentKey)

	require.NotNil(t, list[plate].HasOptionSlots)
	require.NotNil(t, list[r.productID].HasOptionSlots)
	assert.True(t, *list[plate].HasOptionSlots)
	assert.False(t, *list[r.productID].HasOptionSlots)
}

func orderBody(productID string, contact map[string]any) map[string]any {
	body := map[string]any{
		"open_bill_id":        uuid.NewString(),
		"temporal_identifier": uuid.NewString(),
		"products":            []map[string]any{{"open_bill_product_id": uuid.NewString(), "product_id": productID, "quantity": 1}},
	}
	for k, v := range contact {
		body[k] = v
	}
	return body
}

func countOrders(t *testing.T, orgID string) int64 {
	t.Helper()
	var n int64
	require.NoError(t, cloudDB.Raw("SELECT count(*) FROM open_bills WHERE organization_id = ?", orgID).Scan(&n).Error)
	return n
}

func TestAgentMenu_AgentOrderWithHiddenProductRefused(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	hidden := seedProduct(t, r.orgID, "Limonada vaso")
	hideFromAgent(t, hidden)
	before := countOrders(t, r.orgID)

	resp := c.withKey(r.agentKey, http.MethodPost, "/api/orders", orderBody(hidden, takeaway()))

	assert.Equal(t, http.StatusUnprocessableEntity, resp.status, string(resp.body))
	assert.Equal(t, "PRODUCT_NOT_AVAILABLE_TO_AGENT", errorCode(t, resp))
	assert.Equal(t, before, countOrders(t, r.orgID), "no order was written")
}

func TestAgentMenu_AgentUpdateToHiddenProductRefused(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	hidden := seedProduct(t, r.orgID, "Limonada vaso")
	hideFromAgent(t, hidden)
	created := c.withKey(r.agentKey, http.MethodPost, "/api/orders", orderBody(r.productID, takeaway()))
	require.Equal(t, http.StatusCreated, created.status, string(created.body))
	var order dto.OpenBill
	created.decode(t, &order)

	resp := c.withKey(r.agentKey, http.MethodPut, "/api/orders/"+order.ID, map[string]any{
		"products": []map[string]any{{"open_bill_product_id": uuid.NewString(), "product_id": hidden, "quantity": 1}},
	})

	assert.Equal(t, http.StatusUnprocessableEntity, resp.status, string(resp.body))
	assert.Equal(t, "PRODUCT_NOT_AVAILABLE_TO_AGENT", errorCode(t, resp))
	var lines []string
	require.NoError(t, cloudDB.Raw("SELECT product_id FROM open_bills_products WHERE open_bill_id = ? AND deleted_at IS NULL", order.ID).
		Scan(&lines).Error)
	assert.Equal(t, []string{r.productID}, lines, "the order keeps its previous lines")
}

func TestAgentMenu_ManagerOrdersHiddenProduct(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	hidden := seedProduct(t, r.orgID, "Limonada vaso")
	hideFromAgent(t, hidden)

	resp := c.withKey(r.managerKey, http.MethodPost, "/api/orders", orderBody(hidden, dineIn()))

	assert.Equal(t, http.StatusCreated, resp.status, string(resp.body))
}

func productBody(sku string, available *bool) map[string]any {
	body := map[string]any{
		"name": "Limonada vaso", "category": "Bebidas", "product_type": "SELLABLE", "unit_of_measure": "unit",
		"sku": sku, "total_price_with_taxes": "5000", "vat": "0", "ico": "8", "taxes_format": "percentage",
	}
	if available != nil {
		body["available_to_agent"] = *available
	}
	return body
}

func storedAvailability(t *testing.T, id string) bool {
	t.Helper()
	var available bool
	require.NoError(t, cloudDB.Raw("SELECT available_to_agent FROM products WHERE id = ?", id).Scan(&available).Error)
	return available
}

func TestAgentMenu_FlagPersistsThroughCreateAndUpdate(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	hidden, shown := false, true
	sku := "SKU-" + uuid.NewString()[:8]

	created := c.withKey(r.managerKey, http.MethodPost, "/api/products", productBody(sku, &hidden))
	require.Equal(t, http.StatusCreated, created.status, string(created.body))
	var product dto.Product
	created.decode(t, &product)
	assert.False(t, product.AvailableToAgent)
	assert.False(t, storedAvailability(t, product.ID), "false is stored, not replaced by the column default")

	kept := c.withKey(r.managerKey, http.MethodPut, "/api/products/"+product.ID, productBody(sku, nil))
	require.Equal(t, http.StatusOK, kept.status, string(kept.body))
	assert.False(t, storedAvailability(t, product.ID), "an update without the field keeps the value")

	switched := c.withKey(r.managerKey, http.MethodPut, "/api/products/"+product.ID, productBody(sku, &shown))
	require.Equal(t, http.StatusOK, switched.status, string(switched.body))
	assert.True(t, storedAvailability(t, product.ID))

	defaulted := c.withKey(r.managerKey, http.MethodPost, "/api/products", productBody("SKU-"+uuid.NewString()[:8], nil))
	require.Equal(t, http.StatusCreated, defaulted.status, string(defaulted.body))
	var fresh dto.Product
	defaulted.decode(t, &fresh)
	assert.True(t, storedAvailability(t, fresh.ID), "a product created without the field is available")
}
