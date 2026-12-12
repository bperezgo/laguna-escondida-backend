package handler

import (
	"bytes"
	"context"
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
	gin.SetMode(gin.TestMode)
	rig := &reservationRig{
		repo:     mocks.NewMockReservationRepository(t),
		contacts: mocks.NewMockContactRecorder(t),
	}
	settings := mocks.NewMockOrganizationSettingsRepository(t)
	settings.EXPECT().Get(mock.Anything).Return(&dto.OrganizationSettingsView{Timezone: "America/Bogota"}, nil).Maybe()
	svc := service.NewReservationService(rig.repo, rig.contacts, immediateUnitOfWork{}, settings,
		service.NewMarketingEventService(nil, nil, nil, false), nil, "CO",
		slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	rig.router = gin.New()
	rig.router.POST("/api/reservations",
		func(c *gin.Context) { c.Set("role_ids", roles) },
		NewReservationHandler(svc).CreateHandler)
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
	body := fmt.Sprintf(`{"customer_phone":"+573005551234","name":"Ana","party_size":2,"starts_at":%q,"source":%q}`,
		time.Now().Add(48*time.Hour).Format(time.RFC3339), source)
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
