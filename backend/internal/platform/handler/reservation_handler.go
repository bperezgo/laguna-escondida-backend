package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/service"

	"github.com/gin-gonic/gin"
)

type ReservationHandler struct {
	reservations *service.ReservationService
}

func NewReservationHandler(reservations *service.ReservationService) *ReservationHandler {
	return &ReservationHandler{reservations: reservations}
}

func (h *ReservationHandler) ListHandler(c *gin.Context) {
	result, err := h.reservations.List(c.Request.Context(), dto.ReservationListQuery{
		Date: c.Query("date"), Status: c.Query("status"), Phone: c.Query("phone"),
		IdentityChannel: c.Query("identity_channel"), IdentityID: c.Query("identity_id"), From: c.Query("from"),
	})
	if err != nil {
		respondCRMError(c, "listing reservations", err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *ReservationHandler) GetHandler(c *gin.Context) {
	result, err := h.reservations.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondCRMError(c, "reading reservation", err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// CreateHandler: the route lets reservations:create or :manage through; an agent request needs
// the first, and a staff-entered (confirmed) reservation the second.
func (h *ReservationHandler) CreateHandler(c *gin.Context) {
	var req dto.CreateReservationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	req.Source = dto.NormalizeReservationSource(req.Source)
	required := permissions.ReservationsManage
	if req.Source == dto.ReservationSourceAgent {
		required = permissions.ReservationsCreate
	}
	if !permissions.HasPermission(callerRoles(c), required) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Insufficient permissions", "required": string(required)})
		return
	}
	result, err := h.reservations.Create(c.Request.Context(), &req)
	if err != nil {
		respondCRMError(c, "creating reservation", err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func (h *ReservationHandler) ConfirmHandler(c *gin.Context) {
	result, err := h.reservations.Confirm(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondCRMError(c, "confirming reservation", err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *ReservationHandler) DeclineHandler(c *gin.Context) {
	var req dto.DeclineReservationRequest
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
			return
		}
	}
	result, err := h.reservations.Decline(c.Request.Context(), c.Param("id"), req.Reason)
	if err != nil {
		respondCRMError(c, "declining reservation", err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// CancelHandler cancels as staff with reservations:manage, otherwise for the guest whose phone or
// channel identity is in the body, which only finds that guest's own reservations.
func (h *ReservationHandler) CancelHandler(c *gin.Context) {
	var req dto.CancelReservationRequest
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
			return
		}
	}
	var (
		result *dto.Reservation
		err    error
	)
	if permissions.HasPermission(callerRoles(c), permissions.ReservationsManage) {
		result, err = h.reservations.CancelByStaff(c.Request.Context(), c.Param("id"))
	} else {
		who := dto.CustomerIdentity{Phone: trimmed(req.CustomerPhone)}
		if id := req.CustomerIdentity; id != nil && strings.TrimSpace(id.Channel) != "" && strings.TrimSpace(id.ID) != "" {
			who.Identity = id
		}
		if who.Empty() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "customer_phone or customer_identity is required", "code": "VALIDATION_ERROR", "field": "customer_phone"})
			return
		}
		result, err = h.reservations.CancelByCustomer(c.Request.Context(), c.Param("id"), who)
	}
	if err != nil {
		respondCRMError(c, "cancelling reservation", err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *ReservationHandler) NoShowHandler(c *gin.Context) {
	result, err := h.reservations.MarkNoShow(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondCRMError(c, "marking reservation no-show", err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *ReservationHandler) VisitedHandler(c *gin.Context) {
	result, err := h.reservations.MarkVisited(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondCRMError(c, "marking reservation visited", err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *ReservationHandler) HoursHandler(c *gin.Context) {
	result, err := h.reservations.Hours(c.Request.Context())
	if err != nil {
		respondCRMError(c, "reading reservation hours", err)
		return
	}
	c.JSON(http.StatusOK, result)
}

type ContactHandler struct {
	contacts *service.ContactService
}

func NewContactHandler(contacts *service.ContactService) *ContactHandler {
	return &ContactHandler{contacts: contacts}
}

func (h *ContactHandler) ListHandler(c *gin.Context) {
	limit, limitErr := optionalInt(c.Query("limit"))
	offset, offsetErr := optionalInt(c.Query("offset"))
	if limitErr != nil || offsetErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limit and offset must be whole numbers"})
		return
	}
	result, err := h.contacts.List(c.Request.Context(), dto.ContactListFilter{Search: c.Query("search"), Limit: limit, Offset: offset})
	if err != nil {
		respondCRMError(c, "listing contacts", err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *ContactHandler) GetHandler(c *gin.Context) {
	result, err := h.contacts.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondCRMError(c, "reading contact", err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func callerRoles(c *gin.Context) []int {
	roleIDs, _ := c.Get("role_ids")
	roles, _ := roleIDs.([]int)
	return roles
}

func optionalInt(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	return strconv.Atoi(raw)
}

func respondCRMError(c *gin.Context, action string, err error) {
	var validation *domainError.ValidationError
	var transition *domainError.ReservationTransitionError
	var outside *domainError.OutsideReservationHoursError
	switch {
	case errors.As(err, &validation):
		c.JSON(http.StatusBadRequest, gin.H{"error": validation.Error(), "code": "VALIDATION_ERROR", "field": validation.Field})
	case errors.As(err, &transition):
		c.JSON(http.StatusConflict, gin.H{"error": transition.Error(), "code": "INVALID_RESERVATION_TRANSITION", "from": transition.From, "to": transition.To})
	case errors.As(err, &outside):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": outside.Error(), "code": "OUTSIDE_RESERVATION_HOURS", "next_opens_at": outside.NextOpensAt})
	case errors.Is(err, domainError.ErrReservationNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "reservation not found", "code": "RESERVATION_NOT_FOUND"})
	case errors.Is(err, domainError.ErrContactNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "contact not found", "code": "CONTACT_NOT_FOUND"})
	default:
		log.Printf("Error %s: %v", action, err)
		RespondError(c, err)
	}
}

func trimmed(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
