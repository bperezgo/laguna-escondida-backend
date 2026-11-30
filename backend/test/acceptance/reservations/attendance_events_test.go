package reservations

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/test/acceptance/testsupport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var signingSecret = strings.Repeat("s", 43)

func configureMarketingApp(t *testing.T, r *restaurant) {
	t.Helper()
	_, err := testsupport.IntegrationService(t, cloudDB, "http://127.0.0.1/v1").
		SetMarketingApp(context.Background(), r.orgID, dto.MarketingAppCredentials{SigningSecret: signingSecret})
	require.NoError(t, err)
}

type outboxRow struct {
	Type string
	Body []byte
}

func attendanceRows(t *testing.T, orgID string) []outboxRow {
	t.Helper()
	var rows []outboxRow
	require.NoError(t, cloudDB.Raw(`SELECT type, body FROM marketing_event_outbox
		WHERE organization_id = ? AND type IN ('reservation.visited', 'reservation.no_show') ORDER BY created_at, event_id`, orgID).Scan(&rows).Error)
	return rows
}

func (row outboxRow) data(t *testing.T) map[string]any {
	t.Helper()
	var body struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(row.Body, &body))
	return body.Data
}

func startsInMinutes(t *testing.T, id string, minutes int) {
	t.Helper()
	require.NoError(t, cloudDB.Exec(`UPDATE reservations SET starts_at = ? WHERE id = ?`, time.Now().Add(time.Duration(minutes)*time.Minute), id).Error)
}

func (c *cloud) reservationStatus(r *restaurant, id string) dto.ReservationStatus {
	c.t.Helper()
	var got dto.Reservation
	c.withKey(r.managerKey, http.MethodGet, "/api/reservations/"+id, nil).decode(c.t, &got)
	return got.Status
}

func TestReservationAttendance_StaffMarkVisitedAndCorrectToNoShow(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	configureMarketingApp(t, r)
	reservation := c.agentReservation(r, "573005551234", "Ana", at(localDay(t, 1), 20, 0))
	confirmed := c.withKey(r.managerKey, http.MethodPost, "/api/reservations/"+reservation.ID+"/confirm", nil)
	require.Equal(t, http.StatusOK, confirmed.status, string(confirmed.body))

	startsInMinutes(t, reservation.ID, 24*60)
	early := c.withKey(r.managerKey, http.MethodPost, "/api/reservations/"+reservation.ID+"/visited", nil)
	assert.Equal(t, http.StatusConflict, early.status, "more than 60 minutes before its start")
	assert.Equal(t, dto.ReservationStatusConfirmed, c.reservationStatus(r, reservation.ID))

	startsInMinutes(t, reservation.ID, -10)
	visited := c.withKey(r.managerKey, http.MethodPost, "/api/reservations/"+reservation.ID+"/visited", nil)
	require.Equal(t, http.StatusOK, visited.status, string(visited.body))

	rows := attendanceRows(t, r.orgID)
	require.Len(t, rows, 1)
	assert.Equal(t, "reservation.visited", rows[0].Type)
	assert.Equal(t, "visited", rows[0].data(t)["status"])
	assert.Equal(t, "confirmed", rows[0].data(t)["previous_status"])

	corrected := c.withKey(r.managerKey, http.MethodPost, "/api/reservations/"+reservation.ID+"/no-show", nil)
	require.Equal(t, http.StatusOK, corrected.status, string(corrected.body))

	rows = attendanceRows(t, r.orgID)
	require.Len(t, rows, 2, "the visited event is neither withdrawn nor changed")
	assert.Equal(t, "reservation.visited", rows[0].Type)
	assert.Equal(t, "reservation.no_show", rows[1].Type)
	assert.Equal(t, "visited", rows[1].data(t)["previous_status"])

	back := c.withKey(r.managerKey, http.MethodPost, "/api/reservations/"+reservation.ID+"/visited", nil)
	require.Equal(t, http.StatusOK, back.status, string(back.body))
	assert.Equal(t, dto.ReservationStatusVisited, c.reservationStatus(r, reservation.ID))
}

func TestReservationAttendance_NothingMarksAVisitOnItsOwn(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	configureMarketingApp(t, r)
	reservation := c.agentReservation(r, "573005551234", "Ana", at(localDay(t, 1), 20, 0))
	confirmed := c.withKey(r.managerKey, http.MethodPost, "/api/reservations/"+reservation.ID+"/confirm", nil)
	require.Equal(t, http.StatusOK, confirmed.status, string(confirmed.body))

	startsInMinutes(t, reservation.ID, -3*60)

	assert.Equal(t, dto.ReservationStatusConfirmed, c.reservationStatus(r, reservation.ID), "still confirmed, three hours past")
	assert.Empty(t, attendanceRows(t, r.orgID))
}

func TestReservationAttendance_AStaffEnteredReservationRecordsNone(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	configureMarketingApp(t, r)
	reservation := c.staffReservation(r, "3005559876", "Luis", at(localDay(t, 1), 20, 0))
	startsInMinutes(t, reservation.ID, -30)

	marked := c.withKey(r.managerKey, http.MethodPost, "/api/reservations/"+reservation.ID+"/visited", nil)

	require.Equal(t, http.StatusOK, marked.status, string(marked.body))
	assert.Equal(t, dto.ReservationStatusVisited, c.reservationStatus(r, reservation.ID))
	assert.Empty(t, attendanceRows(t, r.orgID))
}

func TestReservationAttendance_MarkingVisitedIsForManagersOfTheSameOrganization(t *testing.T) {
	c := newCloud(t)
	a, b := c.newRestaurant(), c.newRestaurant()
	reservation := c.staffReservation(a, "3005559876", "Luis", at(localDay(t, 1), 20, 0))
	startsInMinutes(t, reservation.ID, -30)

	readOnly := c.withKey(a.agentKey, http.MethodPost, "/api/reservations/"+reservation.ID+"/visited", nil)
	assert.Equal(t, http.StatusForbidden, readOnly.status)
	elsewhere := c.withKey(b.managerKey, http.MethodPost, "/api/reservations/"+reservation.ID+"/visited", nil)
	assert.Equal(t, http.StatusNotFound, elsewhere.status)

	assert.Equal(t, dto.ReservationStatusConfirmed, c.reservationStatus(a, reservation.ID))
}
