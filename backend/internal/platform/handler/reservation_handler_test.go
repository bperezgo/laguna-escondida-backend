package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/ports/mocks"
	"laguna-escondida/backend/internal/domain/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type reservationRig struct {
	router   *gin.Engine
	repo     *mocks.MockReservationRepository
	contacts *mocks.MockContactRecorder
}

func newReservationRig(t *testing.T, roles []int) *reservationRig {
	t.Helper()
	return newReservationRigWithSchedule(t, roles, nil)
}

func newReservationRigWithSchedule(t *testing.T, roles []int, schedule []dto.OpeningWindow) *reservationRig {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rig := &reservationRig{
		repo:     mocks.NewMockReservationRepository(t),
		contacts: mocks.NewMockContactRecorder(t),
	}
	settings := mocks.NewMockOrganizationSettingsRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(&dto.OrganizationSettingsView{Timezone: "America/Bogota", Reservations: dto.ReservationSettings{Schedule: schedule}}, nil).Maybe()
	svc := service.NewReservationService(rig.repo, rig.contacts, immediateUnitOfWork{}, settings,
		service.NewMarketingEventService(nil, nil, nil, false), nil, "CO",
		slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	rig.router = gin.New()
	rig.router.POST("/api/reservations",
		func(c *gin.Context) { c.Set("role_ids", roles) },
		NewReservationHandler(svc).CreateHandler)
	rig.router.GET("/api/reservations/hours",
		func(c *gin.Context) { c.Set("role_ids", roles) },
		RequireAnyPermission(permissions.ReservationsRead, permissions.ReservationsCreate),
		NewReservationHandler(svc).HoursHandler)
	return rig
}

func (r *reservationRig) expectStored() {
	r.contacts.EXPECT().Touch(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, touch dto.ContactTouch) (*dto.Contact, error) {
			return &dto.Contact{ID: "contact-1", Phone: touch.Phone}, nil
		}).Once()
	r.repo.EXPECT().Create(mock.Anything, mock.Anything).Return(nil).Once()
}

func (r *reservationRig) post(source string) *httptest.ResponseRecorder {
	return r.postAt(source, time.Now().Add(48*time.Hour).Format(time.RFC3339))
}

func (r *reservationRig) postAt(source, startsAt string) *httptest.ResponseRecorder {
	body := fmt.Sprintf(`{"customer_phone":"+573005551234","name":"Ana","party_size":2,"starts_at":%q,"source":%q}`,
		startsAt, source)
	rec := httptest.NewRecorder()
	r.router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/reservations", bytes.NewBufferString(body)))
	return rec
}

func TestReservationHandler_Create_AgentRoleCreatesAgent(t *testing.T) {
	rig := newReservationRig(t, []int{permissions.RoleAgent})
	rig.expectStored()

	rec := rig.post("agent")

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"source":"agent"`)
}

func TestReservationHandler_Create_AgentRoleCannotEnterPhone(t *testing.T) {
	rig := newReservationRig(t, []int{permissions.RoleAgent})

	rec := rig.post("phone")

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestReservationHandler_Create_LegacyWhatsAppNeedsCreatePermission(t *testing.T) {
	t.Run("without reservations:create", func(t *testing.T) {
		rig := newReservationRig(t, []int{permissions.RoleManager})

		rec := rig.post("whatsapp")

		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Contains(t, rec.Body.String(), string(permissions.ReservationsCreate))
	})
	t.Run("with reservations:create it is stored as agent", func(t *testing.T) {
		rig := newReservationRig(t, []int{permissions.RoleAgent})
		rig.expectStored()

		rec := rig.post("whatsapp")

		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"source":"agent"`)
	})
}

// nextSaturdayAt is the first Saturday at least three days ahead, at hour:00 in Bogotá.
func nextSaturdayAt(t *testing.T, hour int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("America/Bogota")
	require.NoError(t, err)
	day := time.Now().In(loc).AddDate(0, 0, 3)
	for day.Weekday() != time.Saturday {
		day = day.AddDate(0, 0, 1)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, loc)
}

var saturdayHours = []dto.OpeningWindow{{Day: "sat", Opens: "10:00", Closes: "22:00"}}

func TestReservationHandler_Create_OutsideHoursIs422(t *testing.T) {
	rig := newReservationRigWithSchedule(t, []int{permissions.RoleAgent}, saturdayHours)
	rig.contacts.EXPECT().Touch(mock.Anything, mock.Anything).Return(&dto.Contact{ID: "contact-1"}, nil).Once()

	rec := rig.postAt("agent", nextSaturdayAt(t, 7).Format(time.RFC3339))

	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	var body struct {
		Code        string `json:"code"`
		NextOpensAt string `json:"next_opens_at"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "OUTSIDE_RESERVATION_HOURS", body.Code)
	next, err := time.Parse(time.RFC3339, body.NextOpensAt)
	require.NoError(t, err)
	assert.True(t, next.Equal(nextSaturdayAt(t, 10)), "next_opens_at was %s", body.NextOpensAt)
}

func TestReservationHandler_Hours_Permissions(t *testing.T) {
	tests := []struct {
		name     string
		roles    []int
		wantCode int
	}{
		{name: "agent", roles: []int{permissions.RoleAgent}, wantCode: http.StatusOK},
		{name: "manager", roles: []int{permissions.RoleManager}, wantCode: http.StatusOK},
		{name: "cooker", roles: []int{permissions.RoleCooker}, wantCode: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rig := newReservationRigWithSchedule(t, tt.roles, saturdayHours)
			rec := httptest.NewRecorder()

			rig.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/reservations/hours", nil))

			require.Equal(t, tt.wantCode, rec.Code, rec.Body.String())
			if tt.wantCode == http.StatusOK {
				assert.Contains(t, rec.Body.String(), `"sat"`)
				assert.Contains(t, rec.Body.String(), "America/Bogota")
			}
		})
	}
}
