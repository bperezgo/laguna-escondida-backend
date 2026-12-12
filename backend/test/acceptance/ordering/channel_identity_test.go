package ordering

import (
	"net/http"
	"net/url"
	"testing"

	"laguna-escondida/backend/internal/domain/dto"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	whatsappGuest  = "CO.1708865504238704"
	otherGuest     = "CO.1869986527527817"
	messengerGuest = "6123456789012345"
)

func identityTakeaway(channel, id string) map[string]any {
	return map[string]any{
		"order_type":        "takeaway",
		"customer_identity": map[string]any{"channel": channel, "id": id},
	}
}

func (c *cloud) mustCreate(key string, r *restaurant, contact map[string]any) string {
	c.t.Helper()
	resp := c.createOrder(key, r, contact)
	require.Equal(c.t, http.StatusCreated, resp.status, string(resp.body))
	var created struct {
		OpenBillID string `json:"open_bill_id"`
		ID         string `json:"id"`
	}
	resp.decode(c.t, &created)
	if created.OpenBillID != "" {
		return created.OpenBillID
	}
	return created.ID
}

func (c *cloud) listByIdentity(r *restaurant, channel, id string) []*dto.OpenBillWithCreator {
	c.t.Helper()
	q := url.Values{"identity_channel": {channel}, "identity_id": {id}}
	resp := c.withKey(r.managerKey, http.MethodGet, "/api/orders?"+q.Encode(), nil)
	require.Equal(c.t, http.StatusOK, resp.status, string(resp.body))
	var list struct {
		OpenBills []*dto.OpenBillWithCreator `json:"open_bills"`
	}
	resp.decode(c.t, &list)
	return list.OpenBills
}

func TestOpenBillRepository_ListByIdentity(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	mine := c.mustCreate(r.agentKey, r, identityTakeaway("whatsapp", whatsappGuest))
	c.mustCreate(r.agentKey, r, identityTakeaway("whatsapp", otherGuest))
	c.mustCreate(r.managerKey, r, takeaway())

	orders := c.listByIdentity(r, "whatsapp", whatsappGuest)

	require.Len(t, orders, 1)
	assert.Equal(t, mine, orders[0].ID)
}

func TestOpenBillRepository_ListByIdentity_OtherChannel(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	c.mustCreate(r.agentKey, r, identityTakeaway("messenger", messengerGuest))

	assert.Empty(t, c.listByIdentity(r, "instagram", messengerGuest))
	assert.Len(t, c.listByIdentity(r, "messenger", messengerGuest), 1)
}

func TestOpenBillRepository_ListByIdentity_OtherOrganization(t *testing.T) {
	c := newCloud(t)
	a, b := c.newRestaurant(), c.newRestaurant()
	c.mustCreate(a.agentKey, a, identityTakeaway("whatsapp", whatsappGuest))
	c.mustCreate(b.agentKey, b, identityTakeaway("whatsapp", whatsappGuest))

	require.Len(t, c.listByIdentity(a, "whatsapp", whatsappGuest), 1)
	require.Len(t, c.listByIdentity(b, "whatsapp", whatsappGuest), 1)
	assert.NotEqual(t, c.listByIdentity(a, "whatsapp", whatsappGuest)[0].ID, c.listByIdentity(b, "whatsapp", whatsappGuest)[0].ID)
}

func TestOpenBillRepository_ReachableConstraint(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	var createdBy string
	require.NoError(t, cloudDB.Raw("SELECT id FROM users WHERE organization_id = ? LIMIT 1", r.orgID).Scan(&createdBy).Error)

	err := cloudDB.Exec(`INSERT INTO open_bills (id, organization_id, temporal_identifier, total_amount, status, created_by, order_type)
		VALUES (?, ?, 'x', 0, 'created', ?, 'takeaway')`, uuid.NewString(), r.orgID, createdBy).Error

	require.Error(t, err)
	assert.Contains(t, err.Error(), "chk_open_bills_reachable")
}

func TestOpenBillRepository_ContactAndOriginRoundTrip(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	id := c.mustCreate(r.agentKey, r, identityTakeaway("instagram", messengerGuest))

	var row struct {
		ContactID     *string
		OriginChannel *string
		OriginUserID  *string
	}
	require.NoError(t, cloudDB.Raw("SELECT contact_id, origin_channel, origin_user_id FROM open_bills WHERE id = ?", id).Scan(&row).Error)
	require.NotNil(t, row.ContactID)
	require.NotNil(t, row.OriginChannel)
	require.NotNil(t, row.OriginUserID)
	assert.Equal(t, "instagram", *row.OriginChannel)
	assert.Equal(t, messengerGuest, *row.OriginUserID)

	resp := c.withKey(r.managerKey, http.MethodGet, "/api/orders/"+id, nil)
	require.Equal(t, http.StatusOK, resp.status, string(resp.body))
	var read dto.OpenBillWithProducts
	resp.decode(t, &read)
	require.NotNil(t, read.ContactID)
	assert.Equal(t, *row.ContactID, *read.ContactID)
	require.NotNil(t, read.Origin)
	require.NotNil(t, read.Origin.Channel)
	assert.Equal(t, "instagram", *read.Origin.Channel)
	assert.NotContains(t, string(resp.body), messengerGuest, "the user id never reaches a response")
}
