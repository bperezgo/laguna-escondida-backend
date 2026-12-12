package reservations

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/tenant"
	"laguna-escondida/backend/internal/platform/postgres/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const guestPhone = "+573005551234"

func localDay(t *testing.T, daysAhead int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation(bogota)
	require.NoError(t, err)
	now := time.Now().In(loc)
	return time.Date(now.Year(), now.Month(), now.Day()+daysAhead, 0, 0, 0, 0, loc)
}

func at(day time.Time, hour, minute int) string {
	return day.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute).Format(time.RFC3339)
}

func (c *cloud) staffReservation(r *restaurant, phone, name, startsAt string) dto.Reservation {
	c.t.Helper()
	resp := c.withKey(r.managerKey, http.MethodPost, "/api/reservations", map[string]any{
		"customer_phone": phone, "name": name, "party_size": 4, "starts_at": startsAt, "source": "phone",
	})
	require.Equal(c.t, http.StatusCreated, resp.status, string(resp.body))
	var created dto.Reservation
	resp.decode(c.t, &created)
	return created
}

func (c *cloud) agentReservation(r *restaurant, phone, name, startsAt string) dto.Reservation {
	c.t.Helper()
	resp := c.withKey(r.agentKey, http.MethodPost, "/api/reservations", map[string]any{
		"customer_phone": phone, "name": name, "party_size": 6, "starts_at": startsAt, "source": "agent",
		"origin": map[string]any{"channel_id": "ch_1", "conversation_id": "conv_9", "ctwa_clid": "ARAkLk",
			"attribution": map[string]any{"source": "meta_ctwa", "ad_id": "120210000000001", "clicked_at": "yesterday"}},
	})
	require.Equal(c.t, http.StatusCreated, resp.status, string(resp.body))
	var created dto.Reservation
	resp.decode(c.t, &created)
	return created
}

func TestReservations_TheAgentRequestsAndStaffConfirm(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	tomorrow := localDay(t, 1)

	requested := c.agentReservation(r, "573005551234", "Ana", at(tomorrow, 20, 0))
	assert.Equal(t, dto.ReservationStatusRequested, requested.Status)
	assert.Equal(t, guestPhone, *requested.ContactPhone)

	refused := c.withKey(r.agentKey, http.MethodPost, "/api/reservations/"+requested.ID+"/confirm", nil)
	assert.Equal(t, http.StatusForbidden, refused.status, "the agent cannot confirm")

	confirmed := c.withKey(r.managerKey, http.MethodPost, "/api/reservations/"+requested.ID+"/confirm", nil)
	require.Equal(t, http.StatusOK, confirmed.status, string(confirmed.body))
	again := c.withKey(r.managerKey, http.MethodPost, "/api/reservations/"+requested.ID+"/decline", map[string]any{"reason": "late"})
	assert.Equal(t, http.StatusConflict, again.status)

	read := c.withKey(r.managerKey, http.MethodGet, "/api/reservations/"+requested.ID, nil)
	require.Equal(t, http.StatusOK, read.status)
	var got dto.Reservation
	read.decode(t, &got)
	assert.Equal(t, dto.ReservationStatusConfirmed, got.Status)
	assert.Equal(t, "ch_1", *got.Origin.ChannelID)
	assert.Equal(t, "conv_9", *got.Origin.ConversationID)
	assert.Equal(t, "120210000000001", *got.Origin.Attribution.AdID)
	assert.Nil(t, got.Origin.Attribution.ClickedAt, "a garbled click time is dropped")
	assert.NotContains(t, string(read.body), "ARAkLk", "no click identifier is stored")
}

func TestReservations_TonightsListInTimeOrder(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	day := localDay(t, 1)
	late := c.staffReservation(r, "3005551234", "Ana", at(day, 21, 30))
	early := c.staffReservation(r, "3005559876", "Luis", at(day, 19, 0))
	middle := c.agentReservation(r, "573001112233", "Marta", at(day, 20, 0))
	c.staffReservation(r, "3005551234", "Ana", at(localDay(t, 2), 0, 30))
	declined := c.withKey(r.managerKey, http.MethodPost, "/api/reservations/"+middle.ID+"/decline", map[string]any{"reason": "Fully booked"})
	require.Equal(t, http.StatusOK, declined.status, string(declined.body))

	resp := c.withKey(r.managerKey, http.MethodGet, "/api/reservations?date="+day.Format(time.DateOnly), nil)

	require.Equal(t, http.StatusOK, resp.status, string(resp.body))
	var list dto.ReservationListResponse
	resp.decode(t, &list)
	require.Len(t, list.Reservations, 3, "only that local day, in every state")
	assert.Equal(t, []string{early.ID, middle.ID, late.ID},
		[]string{list.Reservations[0].ID, list.Reservations[1].ID, list.Reservations[2].ID})
	assert.Equal(t, "+573005559876", *list.Reservations[0].ContactPhone)
	assert.Equal(t, dto.ReservationStatusDeclined, list.Reservations[1].Status)
	assert.Equal(t, "Fully booked", *list.Reservations[1].DeclineReason)

	confirmedOnly := c.withKey(r.managerKey, http.MethodGet, "/api/reservations?status=confirmed&date="+day.Format(time.DateOnly), nil)
	var filtered dto.ReservationListResponse
	confirmedOnly.decode(t, &filtered)
	assert.Len(t, filtered.Reservations, 2)
}

func TestReservations_TheGuestCancelsOnlyTheirOwn(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	mine := c.agentReservation(r, "573005551234", "Ana", at(localDay(t, 1), 20, 0))
	theirs := c.agentReservation(r, "573119998877", "Luis", at(localDay(t, 1), 20, 0))

	foreign := c.withKey(r.agentKey, http.MethodPost, "/api/reservations/"+theirs.ID+"/cancel", map[string]any{"customer_phone": guestPhone})
	assert.Equal(t, http.StatusNotFound, foreign.status)
	notAnID := c.withKey(r.agentKey, http.MethodPost, "/api/reservations/not-a-uuid/cancel", map[string]any{"customer_phone": guestPhone})
	assert.Equal(t, http.StatusNotFound, notAnID.status)

	own := c.withKey(r.agentKey, http.MethodPost, "/api/reservations/"+mine.ID+"/cancel", map[string]any{"customer_phone": guestPhone})
	require.Equal(t, http.StatusOK, own.status, string(own.body))
	var cancelled dto.Reservation
	own.decode(t, &cancelled)
	assert.Equal(t, dto.CancelledByCustomer, *cancelled.CancelledBy)

	listed := c.withKey(r.agentKey, http.MethodGet, "/api/reservations?phone=573005551234&from="+time.Now().Add(-24*time.Hour).Format(time.RFC3339), nil)
	var list dto.ReservationListResponse
	listed.decode(t, &list)
	require.Len(t, list.Reservations, 1)
	assert.Equal(t, dto.ReservationStatusCancelled, list.Reservations[0].Status)

	var theirsNow dto.Reservation
	c.withKey(r.managerKey, http.MethodGet, "/api/reservations/"+theirs.ID, nil).decode(t, &theirsNow)
	assert.Equal(t, dto.ReservationStatusRequested, theirsNow.Status, "unchanged")
}

func TestStaffCreatesWithoutPhone(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	day := localDay(t, 1)
	for _, name := range []string{"Laura", "Pedro"} {
		resp := c.withKey(r.managerKey, http.MethodPost, "/api/reservations", map[string]any{
			"name": name, "party_size": 2, "starts_at": at(day, 20, 0), "source": "staff",
		})
		require.Equal(t, http.StatusCreated, resp.status, string(resp.body))
		assert.Contains(t, string(resp.body), `"contact_phone":null`)
	}

	resp := c.withKey(r.managerKey, http.MethodGet, "/api/reservations?date="+day.Format(time.DateOnly), nil)

	require.Equal(t, http.StatusOK, resp.status, string(resp.body))
	var list dto.ReservationListResponse
	resp.decode(t, &list)
	require.Len(t, list.Reservations, 2)
	for _, got := range list.Reservations {
		assert.Nil(t, got.ContactPhone)
		assert.Equal(t, dto.ReservationStatusConfirmed, got.Status)
	}
	assert.NotEqual(t, list.Reservations[0].ContactID, list.Reservations[1].ContactID, "guests with neither never merge")
}

func TestInvalidPhoneStill400(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()

	resp := c.withKey(r.managerKey, http.MethodPost, "/api/reservations", map[string]any{
		"customer_phone": "12", "name": "Ana", "party_size": 2, "starts_at": at(localDay(t, 1), 20, 0), "source": "staff",
	})

	require.Equal(t, http.StatusBadRequest, resp.status, string(resp.body))
	assert.Contains(t, string(resp.body), "customer_phone")
}

func TestAgentCancelWithoutIdentity400(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	staff := c.withKey(r.managerKey, http.MethodPost, "/api/reservations", map[string]any{
		"name": "Laura", "party_size": 2, "starts_at": at(localDay(t, 1), 20, 0), "source": "staff",
	})
	require.Equal(t, http.StatusCreated, staff.status, string(staff.body))
	var phoneless dto.Reservation
	staff.decode(t, &phoneless)

	for _, body := range []map[string]any{nil, {}, {"customer_phone": "", "customer_identity": map[string]any{"channel": "whatsapp", "id": "  "}}} {
		resp := c.withKey(r.agentKey, http.MethodPost, "/api/reservations/"+phoneless.ID+"/cancel", body)
		assert.Equal(t, http.StatusBadRequest, resp.status, string(resp.body))
	}
	other := c.withKey(r.agentKey, http.MethodPost, "/api/reservations/"+phoneless.ID+"/cancel",
		map[string]any{"customer_identity": map[string]any{"channel": "whatsapp", "id": "CO.1708865504238704"}})
	assert.Equal(t, http.StatusNotFound, other.status)

	var still dto.Reservation
	c.withKey(r.managerKey, http.MethodGet, "/api/reservations/"+phoneless.ID, nil).decode(t, &still)
	assert.Equal(t, dto.ReservationStatusConfirmed, still.Status, "unchanged")
}

func whatsAppIdentity(id string) map[string]any {
	return map[string]any{"channel": "whatsapp", "id": id}
}

func TestAgentBooksListsAndCancelsByIdentity(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	const mineID, theirsID = "CO.1708865504238704", "CO.1869986527527817"
	book := func(userID, name string) dto.Reservation {
		resp := c.withKey(r.agentKey, http.MethodPost, "/api/reservations", map[string]any{
			"customer_identity": whatsAppIdentity(userID), "name": name, "party_size": 2, "starts_at": at(localDay(t, 1), 20, 0), "source": "agent",
			"origin": map[string]any{"channel_id": "ch_1"},
		})
		require.Equal(t, http.StatusCreated, resp.status, string(resp.body))
		assert.NotContains(t, string(resp.body), userID, "the identity stays internal")
		var created dto.Reservation
		resp.decode(t, &created)
		return created
	}
	first := book(mineID, "Ana")
	second := book(mineID, "Ana")
	theirs := book(theirsID, "Luis")
	assert.Equal(t, first.ContactID, second.ContactID, "one contact per channel identity")

	neither := c.withKey(r.agentKey, http.MethodPost, "/api/reservations", map[string]any{
		"name": "Ana", "party_size": 2, "starts_at": at(localDay(t, 1), 20, 0), "source": "agent",
	})
	assert.Equal(t, http.StatusBadRequest, neither.status, string(neither.body))

	from := time.Now().Add(-24 * time.Hour).Format(time.RFC3339)
	listed := c.withKey(r.agentKey, http.MethodGet, "/api/reservations?identity_channel=whatsapp&identity_id="+mineID+"&from="+url.QueryEscape(from), nil)
	require.Equal(t, http.StatusOK, listed.status, string(listed.body))
	var list dto.ReservationListResponse
	listed.decode(t, &list)
	require.Len(t, list.Reservations, 2)
	assert.NotContains(t, string(listed.body), mineID)

	otherChannel := c.withKey(r.agentKey, http.MethodGet, "/api/reservations?identity_channel=tiktok&identity_id="+mineID+"&from="+url.QueryEscape(from), nil)
	require.Equal(t, http.StatusOK, otherChannel.status, string(otherChannel.body))
	var none dto.ReservationListResponse
	otherChannel.decode(t, &none)
	assert.Empty(t, none.Reservations, "an id matches only on its own channel")

	foreign := c.withKey(r.agentKey, http.MethodPost, "/api/reservations/"+theirs.ID+"/cancel", map[string]any{"customer_identity": whatsAppIdentity(mineID)})
	assert.Equal(t, http.StatusNotFound, foreign.status)
	own := c.withKey(r.agentKey, http.MethodPost, "/api/reservations/"+first.ID+"/cancel", map[string]any{"customer_identity": whatsAppIdentity(mineID)})
	require.Equal(t, http.StatusOK, own.status, string(own.body))
}

func TestAgentBookingFromInstagram(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	const instagramID = "17841400000000000"

	resp := c.withKey(r.agentKey, http.MethodPost, "/api/reservations", map[string]any{
		"customer_identity": map[string]any{"channel": "instagram", "id": instagramID},
		"name":              "Ana", "party_size": 2, "starts_at": at(localDay(t, 1), 20, 0), "source": "agent",
		"origin": map[string]any{"channel_id": "ch_1"},
	})

	require.Equal(t, http.StatusCreated, resp.status, string(resp.body))
	var created dto.Reservation
	resp.decode(t, &created)
	assert.Equal(t, dto.ReservationSourceAgent, created.Source)
	require.NotNil(t, created.Origin.Channel)
	assert.Equal(t, "instagram", *created.Origin.Channel)
	assert.NotContains(t, string(resp.body), instagramID, "the guest's user id never reaches a response")
}

func TestAgentBookingLegacyWhatsAppSourceIsStoredAsAgent(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()

	resp := c.withKey(r.agentKey, http.MethodPost, "/api/reservations", map[string]any{
		"customer_phone": "573005551234", "name": "Ana", "party_size": 2, "starts_at": at(localDay(t, 1), 20, 0), "source": "whatsapp",
		"origin": map[string]any{"channel_id": "ch_1"},
	})

	require.Equal(t, http.StatusCreated, resp.status, string(resp.body))
	var created dto.Reservation
	resp.decode(t, &created)
	assert.Equal(t, dto.ReservationSourceAgent, created.Source)
	assert.Equal(t, "whatsapp", *created.Origin.Channel)
}

func TestContacts_ARegularsHistory(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	first := c.agentReservation(r, "573005551234", "Ana", at(localDay(t, 1), 20, 0))
	second := c.staffReservation(r, "3005551234", "Ana María", at(localDay(t, 3), 20, 0))
	third := c.staffReservation(r, "3005551234", "Ana María", at(localDay(t, 5), 20, 0))
	require.Equal(t, first.ContactID, second.ContactID, "one contact per phone")

	resp := c.withKey(r.managerKey, http.MethodGet, "/api/contacts/"+first.ContactID, nil)

	require.Equal(t, http.StatusOK, resp.status, string(resp.body))
	var detail dto.ContactDetail
	resp.decode(t, &detail)
	assert.Equal(t, guestPhone, detail.Phone)
	assert.Equal(t, "Ana María", *detail.Name, "the latest non-empty name")
	require.NotNil(t, detail.FirstTouch)
	assert.Equal(t, "120210000000001", *detail.FirstTouch.AdID, "the ad that first brought them")
	require.Len(t, detail.Reservations, 3)
	assert.Equal(t, []string{third.ID, second.ID, first.ID},
		[]string{detail.Reservations[0].ID, detail.Reservations[1].ID, detail.Reservations[2].ID}, "newest first")
	assert.NotContains(t, string(resp.body), "feedback")

	search := c.withKey(r.managerKey, http.MethodGet, "/api/contacts?search=maría", nil)
	var list dto.ContactListResponse
	search.decode(t, &list)
	require.Len(t, list.Contacts, 1)
	assert.Equal(t, first.ContactID, list.Contacts[0].ID)
}

func TestContacts_OrganizationBCannotReadOrganizationAs(t *testing.T) {
	c := newCloud(t)
	a, b := c.newRestaurant(), c.newRestaurant()
	inA := c.staffReservation(a, "3005551234", "Ana", at(localDay(t, 1), 20, 0))
	inB := c.staffReservation(b, "3005551234", "Ana", at(localDay(t, 1), 20, 0))
	assert.NotEqual(t, inA.ContactID, inB.ContactID, "the same phone in two restaurants is two contacts")

	assert.Equal(t, http.StatusNotFound, c.withKey(b.managerKey, http.MethodGet, "/api/contacts/"+inA.ContactID, nil).status)
	assert.Equal(t, http.StatusNotFound, c.withKey(b.managerKey, http.MethodGet, "/api/reservations/"+inA.ID, nil).status)

	contacts := repository.NewContactRepository(cloudDB)
	_, err := contacts.FindByID(tenant.WithOrg(context.Background(), b.orgID), inA.ContactID)
	require.ErrorIs(t, err, domainError.ErrContactNotFound)
	found, err := contacts.FindByPhone(tenant.WithOrg(context.Background(), b.orgID), guestPhone)
	require.NoError(t, err)
	assert.Equal(t, inB.ContactID, found.ID)
	page, total, err := contacts.List(tenant.WithOrg(context.Background(), b.orgID), dto.ContactListFilter{Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	assert.Equal(t, inB.ContactID, page[0].ID)
}

func TestOrders_AnAgentOrderKeepsItsOrigin(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	orderID := uuid.NewString()
	created := c.withKey(r.agentKey, http.MethodPost, "/api/orders", map[string]any{
		"open_bill_id": orderID, "temporal_identifier": uuid.NewString(),
		"order_type": "takeaway", "customer_phone": "3005551234", "customer_name": "Ana",
		"products": []map[string]any{{"open_bill_product_id": uuid.NewString(), "product_id": r.productID, "quantity": 1}},
		"origin":   map[string]any{"channel_id": "ch_1", "attribution": map[string]any{"source": "meta_ctwa", "ad_id": "120210000000001"}},
	})
	require.Equal(t, http.StatusCreated, created.status, string(created.body))

	updated := c.withKey(r.agentKey, http.MethodPut, "/api/orders/"+orderID, map[string]any{
		"products": []map[string]any{{"open_bill_product_id": uuid.NewString(), "product_id": r.productID, "quantity": 3}},
	})
	require.Equal(t, http.StatusOK, updated.status, string(updated.body))

	read := c.withKey(r.managerKey, http.MethodGet, "/api/orders/"+orderID, nil)
	require.Equal(t, http.StatusOK, read.status, string(read.body))
	var order dto.OpenBillWithProducts
	read.decode(t, &order)
	require.NotNil(t, order.Origin, "staff read the origin")
	assert.Equal(t, "ch_1", *order.Origin.ChannelID)
	assert.Equal(t, "120210000000001", *order.Origin.Attribution.AdID, "unchanged by the update")

	contact, err := repository.NewContactRepository(cloudDB).FindByPhone(tenant.WithOrg(context.Background(), r.orgID), guestPhone)
	require.NoError(t, err, "the agent order created the guest's contact")
	assert.Equal(t, "Ana", *contact.Name)
	assert.Equal(t, "meta_ctwa", *contact.FirstTouch.Source)
}

func TestOrders_AStaffOrderHasNoOrigin(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	orderID := uuid.NewString()
	created := c.withKey(r.managerKey, http.MethodPost, "/api/orders", map[string]any{
		"open_bill_id": orderID, "temporal_identifier": uuid.NewString(),
		"products": []map[string]any{{"open_bill_product_id": uuid.NewString(), "product_id": r.productID, "quantity": 1}},
	})
	require.Equal(t, http.StatusCreated, created.status, string(created.body))

	read := c.withKey(r.managerKey, http.MethodGet, "/api/orders/"+orderID, nil)
	assert.NotContains(t, string(read.body), `"origin"`)
}
