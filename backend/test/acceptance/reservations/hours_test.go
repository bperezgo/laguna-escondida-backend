package reservations

import (
	"net/http"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (c *cloud) setReservationSchedule(r *restaurant, windows []dto.OpeningWindow) {
	c.t.Helper()
	resp := c.withKey(r.managerKey, http.MethodPatch, "/api/organization/settings", map[string]any{
		"reservations": map[string]any{"schedule": windows},
	})
	require.Equal(c.t, http.StatusOK, resp.status, string(resp.body))
}

func everyDay(opens, closes string) []dto.OpeningWindow {
	days := []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	windows := make([]dto.OpeningWindow, 0, len(days))
	for _, day := range days {
		windows = append(windows, dto.OpeningWindow{Day: day, Opens: opens, Closes: closes})
	}
	return windows
}

func TestReservations_AnAgentBookingOutsideTheHoursIsRefused(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	tomorrow := localDay(t, 1)
	c.setReservationSchedule(r, everyDay("10:00", "22:00"))

	refused := c.withKey(r.agentKey, http.MethodPost, "/api/reservations", agentBody(4, at(tomorrow, 7, 0)))

	require.Equal(t, http.StatusUnprocessableEntity, refused.status, string(refused.body))
	var body struct {
		Code        string `json:"code"`
		NextOpensAt string `json:"next_opens_at"`
	}
	refused.decode(t, &body)
	assert.Equal(t, "OUTSIDE_RESERVATION_HOURS", body.Code)
	next, err := time.Parse(time.RFC3339, body.NextOpensAt)
	require.NoError(t, err)
	want, err := time.Parse(time.RFC3339, at(tomorrow, 10, 0))
	require.NoError(t, err)
	assert.True(t, want.Equal(next), "next_opens_at was %s", body.NextOpensAt)

	list := c.withKey(r.managerKey, http.MethodGet, "/api/reservations?date="+tomorrow.Format(time.DateOnly), nil)
	require.Equal(t, http.StatusOK, list.status, string(list.body))
	var reservations dto.ReservationListResponse
	list.decode(t, &reservations)
	assert.Empty(t, reservations.Reservations, "nothing was stored")

	contacts := c.withKey(r.managerKey, http.MethodGet, "/api/contacts?search=573005551234", nil)
	require.Equal(t, http.StatusOK, contacts.status, string(contacts.body))
	var found dto.ContactListResponse
	contacts.decode(t, &found)
	assert.Empty(t, found.Contacts, "the guest was not kept either")

	staff := c.staffReservationFor(r, 4, at(tomorrow, 7, 0))
	assert.Equal(t, dto.ReservationStatusConfirmed, staff.Status, "staff book at any hour")

	inside := c.agentReservationFor(r, 4, at(tomorrow, 13, 0))
	assert.Equal(t, dto.ReservationStatusRequested, inside.Status)
	require.NotNil(t, inside.PendingReason)
	assert.Equal(t, dto.PendingReasonDisabled, *inside.PendingReason)
}

func TestReservations_TheHoursAreReadPerOrganization(t *testing.T) {
	c := newCloud(t)
	a := c.newRestaurant()
	b := c.newRestaurant()
	windowA := dto.OpeningWindow{Day: "sat", Opens: "10:00", Closes: "22:00"}
	c.setReservationSchedule(a, []dto.OpeningWindow{windowA})
	c.setReservationSchedule(b, []dto.OpeningWindow{{Day: "sat", Opens: "18:00", Closes: "23:00"}})

	resp := c.withKey(a.agentKey, http.MethodGet, "/api/reservations/hours", nil)

	require.Equal(t, http.StatusOK, resp.status, string(resp.body))
	var hours dto.ReservationHours
	resp.decode(t, &hours)
	assert.Equal(t, bogota, hours.Timezone)
	assert.Equal(t, []dto.OpeningWindow{windowA}, hours.Schedule)

	anonymous := c.call(http.MethodGet, "/api/reservations/hours", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, anonymous.status)
}

func TestReservations_AnOldOutsideScheduleReasonReadsBack(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	old := c.agentReservationFor(r, 4, at(localDay(t, 1), 12, 0))
	require.NoError(t, cloudDB.Exec("UPDATE reservations SET pending_reason = 'outside_schedule' WHERE id = ?", old.ID).Error)

	resp := c.withKey(r.managerKey, http.MethodGet, "/api/reservations/"+old.ID, nil)

	require.Equal(t, http.StatusOK, resp.status, string(resp.body))
	var got dto.Reservation
	resp.decode(t, &got)
	require.NotNil(t, got.PendingReason)
	assert.Equal(t, dto.PendingReasonOutsideSchedule, *got.PendingReason)
}
