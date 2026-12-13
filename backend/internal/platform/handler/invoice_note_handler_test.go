package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/permissions"
	"laguna-escondida/backend/internal/domain/ports/mocks"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	noteOrgID  = "019a0000-0000-7000-8000-0000000000a1"
	noteUserID = "019a0000-0000-7000-8000-0000000000aa"
	noteID     = "019a0000-0000-7000-8000-0000000000e1"
	noteBillID = "019a0000-0000-7000-8000-0000000000b1"
)

type noteRig struct {
	router   *gin.Engine
	jwt      *service.JWTService
	client   *mocks.MockElectronicInvoiceClient
	notes    *mocks.MockInvoiceNoteRepository
	settings *mocks.MockEInvoicingSettingsRepository
}

func newNoteRig(t *testing.T) *noteRig {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := &noteRig{
		jwt:      service.NewJWTService("test-secret", tenant.AnyOrganization()),
		client:   mocks.NewMockElectronicInvoiceClient(t),
		notes:    mocks.NewMockInvoiceNoteRepository(t),
		settings: mocks.NewMockEInvoicingSettingsRepository(t),
	}
	svc := service.NewInvoiceNoteService(r.client, r.notes, mocks.NewMockPendingInvoiceRepository(t), r.settings, mocks.NewMockStorageClient(t))
	h := NewInvoiceNoteHandler(svc)
	r.router = gin.New()
	r.router.GET("/api/invoice-notes", JWTAuthMiddleware(r.jwt), RequirePermission(permissions.InvoiceNotesRead), h.ListNotesHandler)
	r.router.GET("/api/invoice-notes/invoices/:bill_id", JWTAuthMiddleware(r.jwt), RequirePermission(permissions.InvoiceNotesRead), h.InvoiceForNotesHandler)
	r.router.POST("/api/invoice-notes", JWTAuthMiddleware(r.jwt), RequirePermission(permissions.InvoiceNotesCreate), h.CreateNoteHandler)
	r.router.POST("/api/invoice-notes/void", JWTAuthMiddleware(r.jwt), RequirePermission(permissions.InvoiceNotesCreate), h.VoidInvoiceHandler)
	return r
}

func (r *noteRig) do(t *testing.T, method, path string, roleID int, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if roleID != 0 {
		token, err := r.jwt.GenerateToken(noteUserID, noteOrgID, "someone", []int{roleID})
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.router.ServeHTTP(rec, req)
	return rec
}

func creditBody(mutate func(map[string]any)) string {
	body := map[string]any{
		"id": noteID, "bill_id": noteBillID, "kind": "credit", "discrepancy_code": 1, "reason": "Devolución de un plato",
		"lines": []map[string]any{{"description": "Ajuste", "quantity": 1, "unit_price_with_taxes": "5000.00", "vat_rate": "0", "ico_rate": "0.08"}},
	}
	if mutate != nil {
		mutate(body)
	}
	raw, _ := json.Marshal(body)
	return string(raw)
}

func TestInvoiceNoteHandler_Unauthenticated(t *testing.T) {
	r := newNoteRig(t)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/invoice-notes"},
		{http.MethodGet, "/api/invoice-notes/invoices/" + noteBillID},
		{http.MethodPost, "/api/invoice-notes"},
		{http.MethodPost, "/api/invoice-notes/void"},
	} {
		assert.Equal(t, http.StatusUnauthorized, r.do(t, route.method, route.path, 0, "{}").Code, route.method+" "+route.path)
	}
}

func TestInvoiceNoteHandler_MissingPermission(t *testing.T) {
	r := newNoteRig(t)
	r.notes.EXPECT().List(mock.Anything, mock.Anything).Return(&dto.InvoiceNoteListResponse{Items: []dto.InvoiceNote{}}, nil)

	assert.Equal(t, http.StatusForbidden, r.do(t, http.MethodPost, "/api/invoice-notes", permissions.RoleServer, creditBody(nil)).Code)
	assert.Equal(t, http.StatusForbidden, r.do(t, http.MethodGet, "/api/invoice-notes", permissions.RoleServer, "").Code)
	assert.Equal(t, http.StatusOK, r.do(t, http.MethodGet, "/api/invoice-notes", permissions.RoleManager, "").Code)
	assert.Equal(t, http.StatusForbidden, r.do(t, http.MethodPost, "/api/invoice-notes", permissions.RoleManager, creditBody(nil)).Code)
	assert.Equal(t, http.StatusForbidden, r.do(t, http.MethodPost, "/api/invoice-notes/void", permissions.RoleManager, `{}`).Code)
}

func TestInvoiceNoteHandler_ErrorMapping(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		repoErr error
		status  int
		code    string
		message string
	}{
		{name: "invalid concept", body: creditBody(func(b map[string]any) { b["discrepancy_code"] = 9 }), status: 400, code: "invalid_concept", message: "Invalid correction concept for this note type"},
		{name: "reason required", body: creditBody(func(b map[string]any) { b["reason"] = "abc" }), status: 400, code: "reason_required", message: "Reason must be 5 to 500 characters"},
		{name: "invalid line", body: creditBody(func(b map[string]any) { b["lines"] = []map[string]any{} }), status: 400, code: "invalid_line", message: "Invalid note line"},
		{name: "invoice not found", repoErr: domainError.ErrInvoiceNotFound, status: 404, code: "invoice_not_found", message: "Invoice not found"},
		{name: "invoice not accepted", repoErr: domainError.ErrInvoiceNotAccepted, status: 409, code: "invoice_not_accepted", message: "The invoice is not accepted by the provider"},
		{name: "invoice voided", repoErr: domainError.ErrInvoiceVoided, status: 409, code: "invoice_voided", message: "The invoice is voided"},
		{name: "prefix not configured", repoErr: domainError.ErrNotePrefixNotConfigured, status: 409, code: "note_prefix_not_configured", message: "Note numbering is not configured"},
		{name: "quantity exceeds", repoErr: domainError.ErrQuantityExceedsInvoice, status: 422, code: "quantity_exceeds_invoice", message: "Quantity exceeds what remains on the invoice line"},
		{name: "credit exceeds", repoErr: domainError.ErrCreditExceedsInvoice, status: 422, code: "credit_exceeds_invoice", message: "Credit exceeds what remains on the invoice"},
		{name: "provider error", repoErr: &domainError.ProviderError{Text: "Rango no activo"}, status: 502, code: "provider_error", message: "Rango no activo"},
		{name: "provider unavailable", repoErr: fmt.Errorf("%w: connection refused to https://secret.example", domainError.ErrProviderUnavailable), status: 502, code: "provider_error", message: "The invoicing provider did not answer"},
		{name: "unexpected", repoErr: errors.New("db password leaked"), status: 500, code: "", message: "Internal server error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newNoteRig(t)
			body := tt.body
			if tt.repoErr != nil {
				r.notes.EXPECT().FindByID(mock.Anything, noteID).Return(nil, tt.repoErr)
				body = creditBody(nil)
			}

			rec := r.do(t, http.MethodPost, "/api/invoice-notes", permissions.RoleAdmin, body)

			require.Equal(t, tt.status, rec.Code, rec.Body.String())
			var got map[string]string
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
			assert.Equal(t, tt.message, got["error"])
			assert.Equal(t, tt.code, got["code"])
		})
	}
}

func TestInvoiceNoteHandler_InvoiceForNotesNotFound(t *testing.T) {
	r := newNoteRig(t)
	r.notes.EXPECT().GetInvoiceForNotes(mock.Anything, noteBillID).Return(nil, nil, domainError.ErrInvoiceNotFound)

	rec := r.do(t, http.MethodGet, "/api/invoice-notes/invoices/"+noteBillID, permissions.RoleManager, "")

	require.Equal(t, http.StatusNotFound, rec.Code)
	assert.JSONEq(t, `{"error":"Invoice not found","code":"invoice_not_found"}`, rec.Body.String())
}

func TestInvoiceNoteHandler_CreateReturns201And200(t *testing.T) {
	t.Run("201 when created", func(t *testing.T) {
		r := newNoteRig(t)
		r.notes.EXPECT().FindByID(mock.Anything, noteID).Return(nil, nil)
		r.settings.EXPECT().Get(mock.Anything, noteOrgID).Return(&dto.EInvoicingSettings{CreditNotePrefix: "NCR"}, nil)
		r.notes.EXPECT().GetInvoiceForNotes(mock.Anything, noteBillID).Return(
			&dto.InvoiceForNotes{BillID: noteBillID, Tascode: "tas-inv", PayAmount: decimal.NewFromInt(100000)},
			&dto.InvoiceNoteLedger{CreditedQuantity: map[int]int{}}, nil)
		r.client.EXPECT().Get(mock.Anything, "tas-inv").Return(&dto.VerifyInvoiceStatusResponse{StatusCode: 200, Process: 2}, nil)
		r.notes.EXPECT().CreateLocked(mock.Anything, mock.Anything, mock.Anything, mock.Anything).RunAndReturn(
			func(ctx context.Context, note *dto.InvoiceNote,
				guard func(*dto.InvoiceForNotes, *dto.InvoiceNoteLedger) error,
				issue func(context.Context) (*dto.IssuedInvoiceNote, error),
			) error {
				if err := guard(&dto.InvoiceForNotes{PayAmount: decimal.NewFromInt(100000)}, &dto.InvoiceNoteLedger{CreditedQuantity: map[int]int{}}); err != nil {
					return err
				}
				issued, err := issue(ctx)
				if err != nil {
					return err
				}
				note.Tascode, note.DocumentNumber = issued.Tascode, issued.DocumentNumber
				return nil
			})
		r.client.EXPECT().CreateCreditNote(mock.Anything, mock.Anything).Return(&dto.IssuedInvoiceNote{Tascode: "tas-note", DocumentNumber: "NCR-1"}, nil)

		rec := r.do(t, http.MethodPost, "/api/invoice-notes", permissions.RoleAdmin, creditBody(nil))

		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var note map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &note))
		assert.Equal(t, noteID, note["id"])
		assert.Equal(t, "NCR-1", note["document_number"])
		assert.Equal(t, "credit", note["kind"])
		assert.Equal(t, noteUserID, note["created_by"])
		assert.NotContains(t, note, "prefix")
	})

	t.Run("200 when the id already exists", func(t *testing.T) {
		r := newNoteRig(t)
		r.notes.EXPECT().FindByID(mock.Anything, noteID).Return(&dto.InvoiceNote{ID: noteID, Kind: dto.InvoiceNoteKindCredit}, nil)

		rec := r.do(t, http.MethodPost, "/api/invoice-notes", permissions.RoleAdmin, creditBody(nil))

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("void", func(t *testing.T) {
		r := newNoteRig(t)
		r.notes.EXPECT().FindByID(mock.Anything, noteID).Return(&dto.InvoiceNote{ID: noteID, Kind: dto.InvoiceNoteKindVoid}, nil)

		rec := r.do(t, http.MethodPost, "/api/invoice-notes/void", permissions.RoleAdmin,
			fmt.Sprintf(`{"id":%q,"bill_id":%q,"reason":"Factura emitida por error"}`, noteID, noteBillID))

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})
}

func TestInvoiceNoteHandler_MalformedBody(t *testing.T) {
	tests := []struct {
		name string
		path string
		body string
	}{
		{"create, not json", "/api/invoice-notes", `{"id":`},
		{"create, id not a uuid", "/api/invoice-notes", creditBody(func(b map[string]any) { b["id"] = "abc" })},
		{"create, bill not a uuid", "/api/invoice-notes", creditBody(func(b map[string]any) { b["bill_id"] = "abc" })},
		{"create, price not a decimal", "/api/invoice-notes", creditBody(func(b map[string]any) {
			b["lines"] = []map[string]any{{"quantity": 1, "unit_price_with_taxes": "abc"}}
		})},
		{"void, not json", "/api/invoice-notes/void", `{"id":`},
		{"void, id not a uuid", "/api/invoice-notes/void", `{"id":"abc","bill_id":"` + noteBillID + `","reason":"motivo"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newNoteRig(t)

			rec := r.do(t, http.MethodPost, tt.path, permissions.RoleAdmin, tt.body)

			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.JSONEq(t, `{"error":"Invalid request body","code":"invalid_request"}`, rec.Body.String())
		})
	}
}

func TestInvoiceNoteHandler_ListPassesFilter(t *testing.T) {
	r := newNoteRig(t)
	r.notes.EXPECT().List(mock.Anything, dto.InvoiceNoteFilter{BillID: noteBillID, Page: 2, PageSize: 10}).
		Return(&dto.InvoiceNoteListResponse{Items: []dto.InvoiceNote{}, TotalCount: 0, Page: 2, PageSize: 10}, nil)

	rec := r.do(t, http.MethodGet, "/api/invoice-notes?bill_id="+noteBillID+"&page=2&page_size=10", permissions.RoleAccountant, "")

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"items":[],"total_count":0,"page":2,"page_size":10}`, rec.Body.String())
}
