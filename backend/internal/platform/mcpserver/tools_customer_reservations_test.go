package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"laguna-escondida/backend/internal/domain/dto"
)

const testReservationID = "019a0000-0000-7000-8000-0000000000a1"

var channelForTest = "ch_1"

func callerHeaders(extra map[string]string) map[string]string {
	headers := map[string]string{customerChannelHeader: "whatsapp", customerPhoneHeader: "573005551234"}
	for k, v := range extra {
		headers[k] = v
	}
	return headers
}

func holds(r *dto.Reservation, want dto.ChannelIdentity) bool {
	for _, identity := range r.ContactIdentities {
		if identity == want {
			return true
		}
	}
	return false
}

// reservationBackend answers the reservation endpoints from a fixed store. A create for
// at most 4 comes back confirmed, as a policy would; any other is requested with auto-confirm off.
func reservationBackend(t *testing.T, stored []*dto.Reservation) *fakeBackend {
	b := newFakeBackend(t)
	b.override = func(w http.ResponseWriter, r *http.Request) bool {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/reservations/hours":
			b.writeJSON(w, http.StatusOK, map[string]any{
				"timezone": "America/Bogota",
				"schedule": []map[string]string{{"day": "sat", "opens": "10:00", "closes": "22:00"}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/reservations":
			var req dto.CreateReservationRequest
			require.NoError(t, json.Unmarshal(b.lastBody(), &req))
			if strings.HasSuffix(req.StartsAt, "T07:00:00-05:00") || strings.HasSuffix(req.StartsAt, "T06:00:00-05:00") {
				var next any = "2026-12-19T10:00:00-05:00"
				if strings.HasSuffix(req.StartsAt, "T06:00:00-05:00") {
					next = nil
				}
				b.writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error": "the reservation is outside the reservation hours", "code": "OUTSIDE_RESERVATION_HOURS", "next_opens_at": next,
				})
				return true
			}
			if req.PartySize > 50 {
				b.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid party_size: must be between 1 and 50", "code": "VALIDATION_ERROR", "field": "party_size"})
				return true
			}
			startsAt, _ := time.Parse(time.RFC3339, req.StartsAt)
			var contactPhone *string
			if req.CustomerPhone != "" {
				contactPhone = &req.CustomerPhone
			}
			created := dto.Reservation{
				ID: testReservationID, ContactPhone: contactPhone, Name: req.Name, PartySize: req.PartySize, StartsAt: startsAt,
				Source: req.Source, Status: dto.ReservationStatusConfirmed, Origin: dto.Origin{ChannelID: req.Origin.ChannelID},
			}
			if req.PartySize > 4 {
				disabled := dto.PendingReasonDisabled
				created.Status, created.PendingReason = dto.ReservationStatusRequested, &disabled
			}
			b.writeJSON(w, http.StatusCreated, created)
		case r.Method == http.MethodGet && r.URL.Path == "/api/reservations":
			listed := stored
			// The phone filter is left to the tool's post-filter; identities are not in the JSON, so the server filters them.
			if channel := r.URL.Query().Get("identity_channel"); channel != "" {
				want := dto.ChannelIdentity{Channel: channel, ID: r.URL.Query().Get("identity_id")}
				listed = nil
				for _, s := range stored {
					if holds(s, want) {
						listed = append(listed, s)
					}
				}
			}
			b.writeJSON(w, http.StatusOK, dto.ReservationListResponse{Reservations: listed, Total: len(listed)})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/cancel"):
			var req dto.CancelReservationRequest
			require.NoError(t, json.Unmarshal(b.lastBody(), &req))
			for _, s := range stored {
				owns := (req.CustomerPhone != nil && s.ContactPhone != nil && *s.ContactPhone == *req.CustomerPhone) ||
					(req.CustomerPhone == nil && req.CustomerIdentity != nil && holds(s, *req.CustomerIdentity))
				if "/api/reservations/"+s.ID+"/cancel" == r.URL.Path && owns {
					cancelled := *s
					cancelled.Status = dto.ReservationStatusCancelled
					b.writeJSON(w, http.StatusOK, cancelled)
					return true
				}
			}
			b.writeJSON(w, http.StatusNotFound, map[string]string{"error": "reservation not found"})
		default:
			return false
		}
		return true
	}
	return b
}

func TestCreateMyReservation_BookingForSixAtEight(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, callerHeaders(map[string]string{
		channelIDHeader: "ch_1", conversationIDHeader: "conv_9",
		attributionSourceHeader: "meta_ctwa", attributionAdIDHeader: "120210000000001", attributionClickedAtHeader: "2026-11-08T14:00:00Z",
	}))
	tomorrow := time.Now().Add(24 * time.Hour).Truncate(time.Hour).Format(time.RFC3339)

	text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Ana", "party_size": 6, "starts_at": tomorrow})

	require.False(t, isErr, text)
	posts := backend.requestsTo(http.MethodPost, "/api/reservations")
	require.Len(t, posts, 1)
	var sent dto.CreateReservationRequest
	require.NoError(t, json.Unmarshal(posts[0].Body, &sent))
	assert.Equal(t, "+573005551234", sent.CustomerPhone, "the header phone, not an argument")
	assert.Equal(t, dto.ReservationSourceAgent, sent.Source)
	assert.Equal(t, "ch_1", *sent.Origin.ChannelID)
	assert.Equal(t, "conv_9", *sent.Origin.ConversationID)
	assert.Equal(t, "meta_ctwa", *sent.Origin.Attribution.Source)
	assert.Equal(t, "120210000000001", *sent.Origin.Attribution.AdID)
	assert.Equal(t, "2026-11-08T14:00:00Z", *sent.Origin.Attribution.ClickedAt)

	var view map[string]any
	require.NoError(t, json.Unmarshal([]byte(text), &view))
	assert.Equal(t, testReservationID, view["reservation_id"])
	assert.Equal(t, "Ana", view["name"])
	assert.EqualValues(t, 6, view["party_size"])
	assert.Equal(t, "requested", view["status"])
	assert.Equal(t, "disabled", view["pending_reason"])
	for _, hidden := range []string{"ch_1", "conv_9", "meta_ctwa", "120210000000001", "origin"} {
		assert.NotContains(t, text, hidden, "the model never sees the origin")
	}
}

const testContactID = "7f3a2b1c-0000-4000-8000-000000000001"

func TestCreateMyReservation_CarriesTheContactID(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, callerHeaders(map[string]string{channelIDHeader: "ch_1", contactIDHeader: testContactID}))
	tomorrow := time.Now().Add(24 * time.Hour).Truncate(time.Hour).Format(time.RFC3339)

	text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Ana", "party_size": 2, "starts_at": tomorrow})

	require.False(t, isErr, text)
	var sent dto.CreateReservationRequest
	require.NoError(t, json.Unmarshal(backend.requestsTo(http.MethodPost, "/api/reservations")[0].Body, &sent))
	require.NotNil(t, sent.Origin)
	assert.Equal(t, testContactID, *sent.Origin.MarketingContactID)
	assert.NotContains(t, text, testContactID)
}

func TestCreateMyReservation_ATableThePolicyConfirms(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, callerHeaders(map[string]string{channelIDHeader: "ch_1"}))
	now := time.Now()
	noon := time.Date(now.Year(), now.Month(), now.Day()+1, 12, 0, 0, 0, now.Location()).Format(time.RFC3339)

	text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Ana", "party_size": 4, "starts_at": noon})

	require.False(t, isErr, text)
	var view map[string]any
	require.NoError(t, json.Unmarshal([]byte(text), &view))
	assert.Equal(t, "confirmed", view["status"])
	assert.NotContains(t, view, "pending_reason")
}

func TestCreateMyReservation_NoChannelHeader(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, callerHeaders(map[string]string{conversationIDHeader: "conv_9"}))

	text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Ana", "party_size": 2, "starts_at": "2030-01-01T20:00:00-05:00"})

	assert.True(t, isErr)
	assert.Contains(t, text, "channel is missing")
	assert.Empty(t, backend.recorded(), "no reservation is created")
}

func TestCreateMyReservation_ValidationNamesTheField(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, callerHeaders(map[string]string{channelIDHeader: "ch_1"}))

	text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Ana", "party_size": 80, "starts_at": "2030-01-01T20:00:00-05:00"})

	assert.True(t, isErr)
	assert.Contains(t, text, "party_size")
}

func TestCreateMyReservation_DescriptionSaysStaffConfirm(t *testing.T) {
	description := toolDescription(t, connectInMemory(t, NewMCPServer(testClient("http://backend.invalid"), ToolsetCustomer)), "create_my_reservation")

	assert.Contains(t, description, "staff will confirm")
	assert.Contains(t, description, "If it is confirmed, the table is booked")
}

func TestGetMyReservations_DropsThePendingReasonOnceAnswered(t *testing.T) {
	partySize := dto.PendingReasonPartySize
	assert.Nil(t, viewReservation(&dto.Reservation{Status: dto.ReservationStatusConfirmed, PendingReason: &partySize}).PendingReason)
	assert.Equal(t, &partySize, viewReservation(&dto.Reservation{Status: dto.ReservationStatusRequested, PendingReason: &partySize}).PendingReason)
}

func TestGetMyReservations_OnlyTheCallersNewestFirst(t *testing.T) {
	now := time.Now()
	stored := []*dto.Reservation{
		{ID: "r-old", ContactPhone: strPtr(callerPhone), Name: "Ana", PartySize: 2, StartsAt: now.Add(-2 * time.Hour), Status: dto.ReservationStatusVisited, Origin: dto.Origin{ChannelID: &channelForTest}},
		{ID: "r-new", ContactPhone: strPtr(callerPhone), Name: "Ana", PartySize: 4, StartsAt: now.Add(48 * time.Hour), Status: dto.ReservationStatusCancelled},
		{ID: "r-other", ContactPhone: strPtr(otherPhone), Name: "Luis", PartySize: 3, StartsAt: now.Add(24 * time.Hour), Status: dto.ReservationStatusConfirmed},
	}
	backend := reservationBackend(t, stored)
	cs := connectCustomer(t, backend, callerHeaders(nil))

	text, isErr := call(t, cs, "get_my_reservations", nil)

	require.False(t, isErr, text)
	var got myReservations
	require.NoError(t, json.Unmarshal([]byte(text), &got))
	require.Len(t, got.Reservations, 2)
	assert.Equal(t, "r-new", got.Reservations[0].ReservationID)
	assert.Equal(t, dto.ReservationStatusCancelled, got.Reservations[0].Status)
	assert.Equal(t, "r-old", got.Reservations[1].ReservationID)
	assert.NotContains(t, text, "Luis")
	assert.NotContains(t, text, "ch_1")

	gets := backend.requestsTo(http.MethodGet, "/api/reservations")
	require.Len(t, gets, 1)
	assert.Contains(t, gets[0].Query, "phone=%2B573005551234")
	assert.Contains(t, gets[0].Query, "from=")
}

func TestCancelMyReservation(t *testing.T) {
	stored := []*dto.Reservation{
		{ID: testReservationID, ContactPhone: strPtr(callerPhone), Name: "Ana", PartySize: 2, StartsAt: time.Now().Add(24 * time.Hour), Status: dto.ReservationStatusConfirmed},
		{ID: "019a0000-0000-7000-8000-0000000000b2", ContactPhone: strPtr(otherPhone), Status: dto.ReservationStatusConfirmed},
	}
	t.Run("tomorrow's table", func(t *testing.T) {
		backend := reservationBackend(t, stored)
		cs := connectCustomer(t, backend, callerHeaders(nil))

		text, isErr := call(t, cs, "cancel_my_reservation", map[string]any{"reservation_id": testReservationID})

		require.False(t, isErr, text)
		assert.Contains(t, text, `"status":"cancelled"`)
		posts := backend.requestsTo(http.MethodPost, "/api/reservations/")
		require.Len(t, posts, 1)
		assert.JSONEq(t, `{"customer_phone":"+573005551234"}`, string(posts[0].Body))
	})
	t.Run("another guest's reservation", func(t *testing.T) {
		backend := reservationBackend(t, stored)
		cs := connectCustomer(t, backend, callerHeaders(nil))

		text, isErr := call(t, cs, "cancel_my_reservation", map[string]any{"reservation_id": "019a0000-0000-7000-8000-0000000000b2"})

		assert.True(t, isErr)
		assert.Equal(t, errReservationNotFound.Error(), text)
	})
	t.Run("not an id", func(t *testing.T) {
		backend := reservationBackend(t, stored)
		cs := connectCustomer(t, backend, callerHeaders(nil))

		text, isErr := call(t, cs, "cancel_my_reservation", map[string]any{"reservation_id": "r1; drop table"})

		assert.True(t, isErr)
		assert.Equal(t, errReservationNotFound.Error(), text, "the same answer, revealing nothing")
		assert.Empty(t, backend.recorded())
	})
}

func TestCustomerToolset_TheRemovedFeedbackToolIsUnknown(t *testing.T) {
	backend := newFakeBackend(t)
	cs := connectCustomer(t, backend, callerHeaders(nil))

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "record_my_feedback", Arguments: map[string]any{"rating": 5}})

	if err == nil {
		assert.True(t, res.IsError)
	}
	assert.Empty(t, backend.recorded(), "nothing is sent to the backend")
}

func TestNewMCPServer_NoToolsetListsAFeedbackTool(t *testing.T) {
	for _, toolset := range []Toolset{ToolsetCustomer, ToolsetFull} {
		for _, name := range toolNames(t, connectInMemory(t, NewMCPServer(testClient("http://backend.invalid"), toolset))) {
			assert.NotContains(t, name, "feedback")
		}
	}
}

func TestCreateDeliveryOrder_AnOrderFromAnAd(t *testing.T) {
	backend := newFakeBackend(t)
	cs := connectCustomer(t, backend, callerHeaders(map[string]string{
		channelIDHeader: "ch_1", attributionSourceHeader: "meta_ctwa", attributionAdIDHeader: "120210000000001",
	}))

	text, isErr := call(t, cs, "create_delivery_order", map[string]any{
		"order_type": "takeaway", "lines": []map[string]any{{"product_id": "019a0000-0000-7000-8000-000000000101", "quantity": 1}},
	})

	require.False(t, isErr, text)
	var sent dto.CreateOrderRequest
	require.NoError(t, json.Unmarshal(backend.requestsTo(http.MethodPost, "/api/orders")[0].Body, &sent))
	require.NotNil(t, sent.Origin)
	assert.Equal(t, "ch_1", *sent.Origin.ChannelID)
	assert.Equal(t, "meta_ctwa", *sent.Origin.Attribution.Source)
	assert.Equal(t, "120210000000001", *sent.Origin.Attribution.AdID)
	for _, hidden := range []string{"meta_ctwa", "120210000000001", "ch_1", "origin"} {
		assert.NotContains(t, text, hidden)
	}
}

func TestCreateDeliveryOrder_CarriesTheContactID(t *testing.T) {
	backend := newFakeBackend(t)
	cs := connectCustomer(t, backend, callerHeaders(map[string]string{contactIDHeader: testContactID}))

	text, isErr := call(t, cs, "create_delivery_order", map[string]any{
		"order_type": "takeaway", "lines": []map[string]any{{"product_id": "019a0000-0000-7000-8000-000000000101", "quantity": 1}},
	})

	require.False(t, isErr, text)
	var sent dto.CreateOrderRequest
	require.NoError(t, json.Unmarshal(backend.requestsTo(http.MethodPost, "/api/orders")[0].Body, &sent))
	require.NotNil(t, sent.Origin)
	assert.Equal(t, testContactID, *sent.Origin.MarketingContactID)
	assert.NotContains(t, text, testContactID)
}

func TestCreateDeliveryOrder_BeforeMarketingAppSendsTheHeaders(t *testing.T) {
	backend := newFakeBackend(t)
	cs := connectCustomer(t, backend, callerHeaders(nil))

	_, isErr := call(t, cs, "create_delivery_order", map[string]any{
		"order_type": "takeaway", "lines": []map[string]any{{"product_id": "019a0000-0000-7000-8000-000000000101", "quantity": 1}},
	})

	require.False(t, isErr)
	body := string(backend.requestsTo(http.MethodPost, "/api/orders")[0].Body)
	assert.NotContains(t, body, "channel_id")
	assert.NotContains(t, body, "marketing_contact_id")
}

func TestCustomerTools_NoToolTakesTheOriginAsAnArgument(t *testing.T) {
	cs := connectInMemory(t, NewMCPServer(testClient("http://backend.invalid"), ToolsetCustomer))
	res, err := cs.ListTools(context.Background(), nil)
	require.NoError(t, err)

	for _, tool := range res.Tools {
		schema, err := json.Marshal(tool.InputSchema)
		require.NoError(t, err)
		for _, forbidden := range []string{"channel", "conversation", "attribution", "ad_id", "clid", "customer_phone", "marketing_contact_id", "contact_id"} {
			assert.NotContains(t, strings.ToLower(string(schema)), forbidden, "%s must not take %s", tool.Name, forbidden)
		}
	}
}

func TestCustomerToolset_AStaffReservationToolIsUnknown(t *testing.T) {
	for _, tool := range []string{"confirm_reservation", "mark_reservation_visited"} {
		t.Run(tool, func(t *testing.T) {
			backend := newFakeBackend(t)
			cs := connectCustomer(t, backend, callerHeaders(nil))

			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: map[string]any{"id": testReservationID}})

			if err == nil {
				assert.True(t, res.IsError)
			}
			assert.Empty(t, backend.recorded(), "nothing is sent to the backend")
		})
	}
}

var staffReservationTools = []string{
	"list_reservations", "get_reservation", "create_reservation", "confirm_reservation", "decline_reservation",
	"cancel_reservation", "mark_reservation_visited", "mark_reservation_no_show", "get_contact",
}

func TestNewMCPServer_FullToolsetHasTheStaffReservationTools(t *testing.T) {
	names := toolNames(t, connectInMemory(t, NewMCPServer(testClient("http://backend.invalid"), ToolsetFull)))

	for _, name := range staffReservationTools {
		assert.Contains(t, names, name)
	}
}

func TestStaffReservationTools_PathsAndBodies(t *testing.T) {
	var got []recordedRequest
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/signin", func(w http.ResponseWriter, _ *http.Request) { writeSignIn(w) })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, recordedRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Body: body})
		_, _ = w.Write([]byte(`{}`))
	})
	backend := httptest.NewServer(mux)
	defer backend.Close()
	cs := connectInMemory(t, NewMCPServer(testClient(backend.URL), ToolsetFull))

	calls := []struct {
		tool string
		args map[string]any
		want string
		body string
	}{
		{"list_reservations", map[string]any{"date": "2026-11-08", "status": "requested"}, "GET /api/reservations?date=2026-11-08&status=requested", ""},
		{"get_reservation", map[string]any{"id": "r1"}, "GET /api/reservations/r1", ""},
		{"create_reservation", map[string]any{"customer_phone": "3005551234", "name": "Ana", "party_size": 4, "starts_at": "2026-11-09T20:00:00-05:00", "source": "phone"},
			"POST /api/reservations", `{"customer_phone":"3005551234","name":"Ana","party_size":4,"starts_at":"2026-11-09T20:00:00-05:00","source":"phone"}`},
		{"confirm_reservation", map[string]any{"id": "r1"}, "POST /api/reservations/r1/confirm", `{}`},
		{"decline_reservation", map[string]any{"id": "r1", "reason": "Fully booked"}, "POST /api/reservations/r1/decline", `{"reason":"Fully booked"}`},
		{"cancel_reservation", map[string]any{"id": "r1"}, "POST /api/reservations/r1/cancel", `{}`},
		{"mark_reservation_visited", map[string]any{"id": "r1"}, "POST /api/reservations/r1/visited", `{}`},
		{"mark_reservation_no_show", map[string]any{"id": "r1"}, "POST /api/reservations/r1/no-show", `{}`},
		{"get_contact", map[string]any{"id": "c1"}, "GET /api/contacts/c1", ""},
	}
	for _, c := range calls {
		text, isErr := call(t, cs, c.tool, c.args)
		require.False(t, isErr, "%s: %s", c.tool, text)
	}

	require.Len(t, got, len(calls))
	for i, c := range calls {
		line := got[i].Method + " " + got[i].Path
		if got[i].Query != "" {
			line += "?" + got[i].Query
		}
		assert.Equal(t, c.want, line, c.tool)
		if c.body != "" {
			assert.JSONEq(t, c.body, string(got[i].Body), c.tool)
		}
	}
}

func toolDescription(t *testing.T, cs *mcp.ClientSession, name string) string {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	require.NoError(t, err)
	for _, tool := range res.Tools {
		if tool.Name == name {
			return tool.Description
		}
	}
	t.Fatalf("tool %s not listed", name)
	return ""
}

const (
	callerUserID = "CO.1708865504238704"
	otherUserID  = "CO.1869986527527817"
	instagramID  = "17841400000000000"
)

func waIdentity(id string) dto.ChannelIdentity {
	return dto.ChannelIdentity{Channel: dto.ChannelWhatsApp, ID: id}
}

func identityHeaders(channel, id string, extra map[string]string) map[string]string {
	headers := map[string]string{customerChannelHeader: channel, customerUserIDHeader: id}
	for k, v := range extra {
		headers[k] = v
	}
	return headers
}

func tomorrowAtTheHour() string {
	return time.Now().Add(24 * time.Hour).Truncate(time.Hour).Format(time.RFC3339)
}

func TestCreateMyReservation_IdentityOnly(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, identityHeaders("whatsapp", callerUserID, map[string]string{channelIDHeader: "ch_1"}))

	text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Ana", "party_size": 2, "starts_at": tomorrowAtTheHour()})

	require.False(t, isErr, text)
	posts := backend.requestsTo(http.MethodPost, "/api/reservations")
	require.Len(t, posts, 1)
	var sent dto.CreateReservationRequest
	require.NoError(t, json.Unmarshal(posts[0].Body, &sent))
	assert.Equal(t, "", sent.CustomerPhone)
	require.NotNil(t, sent.CustomerIdentity)
	assert.Equal(t, waIdentity(callerUserID), *sent.CustomerIdentity)
	assert.NotContains(t, string(posts[0].Body), "customer_phone", "no empty phone is sent")
	assert.NotContains(t, text, callerUserID)
}

func TestCreateMyReservation_FromInstagramIsAnAgentReservation(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, identityHeaders("instagram", instagramID, map[string]string{channelIDHeader: "ch_1"}))

	text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Sofía", "party_size": 2, "starts_at": tomorrowAtTheHour()})

	require.False(t, isErr, text)
	var sent dto.CreateReservationRequest
	require.NoError(t, json.Unmarshal(backend.requestsTo(http.MethodPost, "/api/reservations")[0].Body, &sent))
	assert.Equal(t, dto.ReservationSourceAgent, sent.Source)
	assert.Equal(t, "instagram", sent.CustomerIdentity.Channel)
	require.NotNil(t, sent.Origin.Channel)
	assert.Equal(t, "instagram", *sent.Origin.Channel)
}

func TestCreateMyReservation_BothHeadersSendBoth(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, identityHeaders("whatsapp", callerUserID, map[string]string{channelIDHeader: "ch_1", customerPhoneHeader: "573005551234"}))

	text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Ana", "party_size": 2, "starts_at": tomorrowAtTheHour()})

	require.False(t, isErr, text)
	var sent dto.CreateReservationRequest
	require.NoError(t, json.Unmarshal(backend.requestsTo(http.MethodPost, "/api/reservations")[0].Body, &sent))
	assert.Equal(t, callerPhone, sent.CustomerPhone)
	assert.Equal(t, waIdentity(callerUserID), *sent.CustomerIdentity)
}

func TestCustomerIdentity_NeitherHeader_NoBackendCall(t *testing.T) {
	tests := []struct {
		tool string
		args map[string]any
	}{
		{tool: "create_my_reservation", args: map[string]any{"name": "Ana", "party_size": 2, "starts_at": "2026-12-07T20:00:00-05:00"}},
		{tool: "get_my_reservations"},
		{tool: "cancel_my_reservation", args: map[string]any{"reservation_id": testReservationID}},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			backend := reservationBackend(t, nil)
			cs := connectCustomer(t, backend, map[string]string{channelIDHeader: "ch_1", customerChannelHeader: "whatsapp"})

			text, isErr := call(t, cs, tt.tool, tt.args)

			assert.True(t, isErr)
			assert.Contains(t, text, "the customer identity is missing")
			assert.Empty(t, backend.recorded(), "zero backend requests")
		})
	}
}

func TestCustomerIdentity_MalformedHeaders_NoBackendCall(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string]string
		wantErr string
	}{
		{name: "script user id", headers: identityHeaders("whatsapp", "CO.<script>", nil), wantErr: "the customer user id in X-Customer-User-Id is not a valid whatsapp user id"},
		{name: "oversized user id", headers: identityHeaders("web", strings.Repeat("9", 300), nil), wantErr: "is not a valid web user id"},
		{name: "unknown channel", headers: identityHeaders("snapchat", "abc", nil), wantErr: "the channel in X-Customer-Channel is not supported"},
		{name: "user id without its channel", headers: map[string]string{customerUserIDHeader: callerUserID}, wantErr: "needs its channel in X-Customer-Channel"},
		{name: "valid identity but invalid phone", headers: identityHeaders("whatsapp", callerUserID, map[string]string{customerPhoneHeader: "12345"}), wantErr: "not a valid international number"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backend := reservationBackend(t, nil)
			tt.headers[channelIDHeader] = "ch_1"
			cs := connectCustomer(t, backend, tt.headers)

			text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Ana", "party_size": 2, "starts_at": tomorrowAtTheHour()})

			assert.True(t, isErr)
			assert.Contains(t, text, tt.wantErr)
			assert.Empty(t, backend.recorded(), "zero backend requests")
		})
	}
}

func TestCustomerIdentity_PhoneFromUnverifiedChannel_NoBackendCall(t *testing.T) {
	for _, channel := range []string{"web", "instagram", "messenger", "tiktok"} {
		t.Run(channel, func(t *testing.T) {
			backend := reservationBackend(t, []*dto.Reservation{
				{ID: testReservationID, ContactPhone: strPtr(callerPhone), StartsAt: time.Now().Add(24 * time.Hour), Status: dto.ReservationStatusConfirmed},
			})
			cs := connectCustomer(t, backend, identityHeaders(channel, "ws_1", map[string]string{customerPhoneHeader: "573005551234"}))

			text, isErr := call(t, cs, "cancel_my_reservation", map[string]any{"reservation_id": testReservationID})

			assert.True(t, isErr)
			assert.Contains(t, text, "X-Customer-Phone is only accepted from WhatsApp")
			assert.Empty(t, backend.recorded(), "zero backend requests")
		})
	}
}

func identityStore(now time.Time) []*dto.Reservation {
	return []*dto.Reservation{
		{ID: "r-mine", ContactIdentities: []dto.ChannelIdentity{waIdentity(callerUserID)}, Name: "Ana", PartySize: 2, StartsAt: now.Add(24 * time.Hour), Status: dto.ReservationStatusConfirmed},
		{ID: "r-theirs", ContactIdentities: []dto.ChannelIdentity{waIdentity(otherUserID)}, Name: "Luis", PartySize: 3, StartsAt: now.Add(24 * time.Hour), Status: dto.ReservationStatusConfirmed},
		{ID: "r-staff", Name: "Laura", PartySize: 2, StartsAt: now.Add(24 * time.Hour), Source: dto.ReservationSourceStaff, Status: dto.ReservationStatusConfirmed},
		{ID: "r-insta", ContactIdentities: []dto.ChannelIdentity{{Channel: dto.ChannelInstagram, ID: instagramID}}, Name: "Sofía", PartySize: 4, StartsAt: now.Add(24 * time.Hour), Status: dto.ReservationStatusConfirmed},
	}
}

func TestGetMyReservations_PhoneWithoutChannelRefused(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, map[string]string{customerPhoneHeader: "573005551234", channelIDHeader: "ch_1"})

	text, isErr := call(t, cs, "get_my_reservations", nil)

	assert.True(t, isErr)
	assert.Contains(t, text, "needs its channel in X-Customer-Channel")
	assert.Empty(t, backend.recorded(), "zero backend requests")
}

func TestGetMyReservations_ByIdentityOnlyCallers(t *testing.T) {
	backend := reservationBackend(t, identityStore(time.Now()))
	cs := connectCustomer(t, backend, identityHeaders("whatsapp", callerUserID, nil))

	text, isErr := call(t, cs, "get_my_reservations", nil)

	require.False(t, isErr, text)
	var got myReservations
	require.NoError(t, json.Unmarshal([]byte(text), &got))
	require.Len(t, got.Reservations, 1)
	assert.Equal(t, "r-mine", got.Reservations[0].ReservationID)
	for _, hidden := range []string{"Luis", "Laura", "Sofía"} {
		assert.NotContains(t, text, hidden)
	}

	gets := backend.requestsTo(http.MethodGet, "/api/reservations")
	require.Len(t, gets, 1)
	assert.Contains(t, gets[0].Query, "identity_channel=whatsapp")
	assert.Contains(t, gets[0].Query, "identity_id=CO.1708865504238704")
	assert.NotContains(t, gets[0].Query, "phone=")
}

func TestGetMyReservations_ByInstagramIdentity(t *testing.T) {
	backend := reservationBackend(t, identityStore(time.Now()))
	cs := connectCustomer(t, backend, identityHeaders("instagram", instagramID, nil))

	text, isErr := call(t, cs, "get_my_reservations", nil)

	require.False(t, isErr, text)
	var got myReservations
	require.NoError(t, json.Unmarshal([]byte(text), &got))
	require.Len(t, got.Reservations, 1)
	assert.Equal(t, "r-insta", got.Reservations[0].ReservationID)
}

func TestGetMyReservations_PhoneWinsOverIdentity(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, identityHeaders("whatsapp", callerUserID, map[string]string{customerPhoneHeader: "573005551234"}))

	_, isErr := call(t, cs, "get_my_reservations", nil)

	require.False(t, isErr)
	gets := backend.requestsTo(http.MethodGet, "/api/reservations")
	require.Len(t, gets, 1)
	assert.Contains(t, gets[0].Query, "phone=%2B573005551234")
	assert.NotContains(t, gets[0].Query, "identity_")
}

func TestCancelMyReservation_OtherIdentityNotFound(t *testing.T) {
	stored := []*dto.Reservation{
		{ID: testReservationID, ContactIdentities: []dto.ChannelIdentity{waIdentity(callerUserID)}, Name: "Ana", PartySize: 2, StartsAt: time.Now().Add(24 * time.Hour), Status: dto.ReservationStatusConfirmed},
		{ID: "019a0000-0000-7000-8000-0000000000b2", ContactIdentities: []dto.ChannelIdentity{waIdentity(otherUserID)}, Status: dto.ReservationStatusConfirmed},
	}
	backend := reservationBackend(t, stored)
	cs := connectCustomer(t, backend, identityHeaders("whatsapp", callerUserID, nil))

	text, isErr := call(t, cs, "cancel_my_reservation", map[string]any{"reservation_id": "019a0000-0000-7000-8000-0000000000b2"})

	assert.True(t, isErr)
	assert.Equal(t, errReservationNotFound.Error(), text)
	posts := backend.requestsTo(http.MethodPost, "/api/reservations/")
	require.Len(t, posts, 1)
	assert.JSONEq(t, `{"customer_identity":{"channel":"whatsapp","id":"CO.1708865504238704"}}`, string(posts[0].Body))

	text, isErr = call(t, cs, "cancel_my_reservation", map[string]any{"reservation_id": testReservationID})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"status":"cancelled"`)
}

func TestGetMyReservations_ModelNamedOtherUserID(t *testing.T) {
	backend := reservationBackend(t, identityStore(time.Now()))
	cs := connectCustomer(t, backend, identityHeaders("whatsapp", callerUserID, nil))

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_my_reservations", Arguments: map[string]any{"identity_id": otherUserID, "customer_identity": map[string]any{"channel": "whatsapp", "id": otherUserID}},
	})

	require.True(t, err != nil || res.IsError, "the tool takes no identity argument, so naming one is refused")
	assert.Empty(t, backend.recorded(), "zero backend requests")

	text, isErr := call(t, cs, "get_my_reservations", nil)
	require.False(t, isErr, text)
	assert.Contains(t, text, "r-mine", "only the header's identity is ever looked up")
	assert.NotContains(t, text, "Luis")
	gets := backend.requestsTo(http.MethodGet, "/api/reservations")
	require.Len(t, gets, 1)
	assert.NotContains(t, gets[0].Query, otherUserID)
}

func TestGetReservationHours_ReturnsTheSchedule(t *testing.T) {
	backend := reservationBackend(t, nil)
	cs := connectCustomer(t, backend, map[string]string{})

	text, isErr := call(t, cs, "get_reservation_hours", map[string]any{})

	require.False(t, isErr, text)
	assert.Contains(t, text, "America/Bogota")
	assert.Contains(t, text, `"sat"`)
	assert.Empty(t, backend.requestsTo(http.MethodPost, "/api/reservations"))
}

func TestCreateMyReservation_OutsideTheHours(t *testing.T) {
	headers := callerHeaders(map[string]string{channelIDHeader: "ch_1", conversationIDHeader: "conv_9"})

	t.Run("with a next opening", func(t *testing.T) {
		cs := connectCustomer(t, reservationBackend(t, nil), headers)

		text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Ana", "party_size": 2, "starts_at": "2026-12-19T07:00:00-05:00"})

		require.True(t, isErr, text)
		assert.Contains(t, text, "no reservation was created")
		assert.Contains(t, text, "2026-12-19T10:00:00-05:00")
		assert.Contains(t, text, "get_reservation_hours")
	})

	t.Run("no opening this week", func(t *testing.T) {
		cs := connectCustomer(t, reservationBackend(t, nil), headers)

		text, isErr := call(t, cs, "create_my_reservation", map[string]any{"name": "Ana", "party_size": 2, "starts_at": "2026-12-19T06:00:00-05:00"})

		require.True(t, isErr, text)
		assert.Contains(t, text, "No reservation hours open in the next seven days")
	})
}
