package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxInvoiceNoteBody = 1 << 20

type InvoiceNoteHandler struct {
	svc *service.InvoiceNoteService
}

func NewInvoiceNoteHandler(svc *service.InvoiceNoteService) *InvoiceNoteHandler {
	return &InvoiceNoteHandler{svc: svc}
}

func (h *InvoiceNoteHandler) CreateNoteHandler(c *gin.Context) {
	var req dto.CreateInvoiceNoteRequest
	if !bindNoteBody(c, &req) || !validNoteIDs(c, req.ID, req.BillID) {
		return
	}
	note, created, err := h.svc.CreateNote(c.Request.Context(), c.GetString("user_id"), req)
	respondNote(c, note, created, err)
}

func (h *InvoiceNoteHandler) VoidInvoiceHandler(c *gin.Context) {
	var req dto.VoidInvoiceRequest
	if !bindNoteBody(c, &req) || !validNoteIDs(c, req.ID, req.BillID) {
		return
	}
	note, created, err := h.svc.VoidInvoice(c.Request.Context(), c.GetString("user_id"), req)
	respondNote(c, note, created, err)
}

func (h *InvoiceNoteHandler) ListNotesHandler(c *gin.Context) {
	filter := dto.InvoiceNoteFilter{BillID: c.Query("bill_id")}
	if filter.BillID != "" && !validNoteIDs(c, filter.BillID) {
		return
	}
	filter.Page, _ = strconv.Atoi(c.Query("page"))
	filter.PageSize, _ = strconv.Atoi(c.Query("page_size"))

	list, err := h.svc.ListNotes(c.Request.Context(), filter)
	if err != nil {
		respondNoteError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *InvoiceNoteHandler) InvoiceForNotesHandler(c *gin.Context) {
	billID := c.Param("bill_id")
	if !validNoteIDs(c, billID) {
		return
	}
	invoice, err := h.svc.InvoiceForNotes(c.Request.Context(), billID)
	if err != nil {
		respondNoteError(c, err)
		return
	}
	c.JSON(http.StatusOK, invoice)
}

func bindNoteBody(c *gin.Context, req any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxInvoiceNoteBody)
	if err := c.ShouldBindJSON(req); err != nil {
		invalidNoteRequest(c)
		return false
	}
	return true
}

func validNoteIDs(c *gin.Context, ids ...string) bool {
	for _, id := range ids {
		if _, err := uuid.Parse(id); err != nil {
			invalidNoteRequest(c)
			return false
		}
	}
	return true
}

func invalidNoteRequest(c *gin.Context) {
	c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body", "code": "invalid_request"})
}

func respondNote(c *gin.Context, note *dto.InvoiceNote, created bool, err error) {
	if err != nil {
		respondNoteError(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, note)
}

func respondNoteError(c *gin.Context, err error) {
	var providerErr *domainError.ProviderError
	switch {
	case errors.Is(err, domainError.ErrInvalidConcept):
		noteError(c, http.StatusBadRequest, "invalid_concept", "Invalid correction concept for this note type")
	case errors.Is(err, domainError.ErrReasonRequired):
		noteError(c, http.StatusBadRequest, "reason_required", "Reason must be 5 to 500 characters")
	case errors.Is(err, domainError.ErrInvalidLine):
		noteError(c, http.StatusBadRequest, "invalid_line", "Invalid note line")
	case errors.Is(err, domainError.ErrInvoiceNotFound):
		noteError(c, http.StatusNotFound, "invoice_not_found", "Invoice not found")
	case errors.Is(err, domainError.ErrInvoiceNotAccepted):
		noteError(c, http.StatusConflict, "invoice_not_accepted", "The invoice is not accepted by the provider")
	case errors.Is(err, domainError.ErrInvoiceVoided):
		noteError(c, http.StatusConflict, "invoice_voided", "The invoice is voided")
	case errors.Is(err, domainError.ErrNotePrefixNotConfigured):
		noteError(c, http.StatusConflict, "note_prefix_not_configured", "Note numbering is not configured")
	case errors.Is(err, domainError.ErrQuantityExceedsInvoice):
		noteError(c, http.StatusUnprocessableEntity, "quantity_exceeds_invoice", "Quantity exceeds what remains on the invoice line")
	case errors.Is(err, domainError.ErrCreditExceedsInvoice):
		noteError(c, http.StatusUnprocessableEntity, "credit_exceeds_invoice", "Credit exceeds what remains on the invoice")
	case errors.As(err, &providerErr):
		log.Printf("Invoicing provider refused a note: %s", providerErr.Text)
		noteError(c, http.StatusBadGateway, "provider_error", providerErr.Text)
	case errors.Is(err, domainError.ErrProviderUnavailable):
		log.Printf("Invoicing provider unavailable for a note: %v", err)
		noteError(c, http.StatusBadGateway, "provider_error", "The invoicing provider did not answer")
	default:
		log.Printf("Error handling an invoice note: %v", err)
		RespondError(c, err)
	}
}

func noteError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": message, "code": code})
}
