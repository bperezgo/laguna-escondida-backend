package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports/mocks"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	noteTestOrg    = "org-1"
	noteTestID     = "0190a000-0000-7000-8000-000000000001"
	noteTestBillID = "0190a000-0000-7000-8000-0000000000b1"
	noteTestUser   = "user-1"
)

type noteTestRig struct {
	svc      *InvoiceNoteService
	client   *mocks.MockElectronicInvoiceClient
	notes    *mocks.MockInvoiceNoteRepository
	pending  *mocks.MockPendingInvoiceRepository
	settings *mocks.MockEInvoicingSettingsRepository
	storage  *mocks.MockStorageClient
	ctx      context.Context
}

func newNoteTestRig(t *testing.T) *noteTestRig {
	t.Helper()
	rig := &noteTestRig{
		client:   mocks.NewMockElectronicInvoiceClient(t),
		notes:    mocks.NewMockInvoiceNoteRepository(t),
		pending:  mocks.NewMockPendingInvoiceRepository(t),
		settings: mocks.NewMockEInvoicingSettingsRepository(t),
		storage:  mocks.NewMockStorageClient(t),
		ctx:      tenant.WithOrg(context.Background(), noteTestOrg),
	}
	rig.svc = NewInvoiceNoteService(rig.client, rig.notes, rig.pending, rig.settings, rig.storage)
	return rig
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func noteSettings() *dto.EInvoicingSettings {
	return &dto.EInvoicingSettings{
		OrganizationID: noteTestOrg, InvoicePrefix: "LAG", SupportDocumentPrefix: "DS",
		CreditNotePrefix: "NCR", DebitNotePrefix: "NDB", DebitNoteRangeKey: "RK-1",
	}
}

func noteInvoiceHeader() *dto.InvoiceForNotes {
	return &dto.InvoiceForNotes{BillID: noteTestBillID, Tascode: "tas-inv", CUFE: "cufe-1", PayAmount: dec("100000")}
}

func emptyLedger() *dto.InvoiceNoteLedger {
	return &dto.InvoiceNoteLedger{CreditedAmount: decimal.Zero, CreditedQuantity: map[int]int{}}
}

func icoTax(amount, percent string) dto.InvoiceTax {
	return dto.InvoiceTax{TaxCode: dto.TaxCodeICO, TaxAmount: amount, Percent: percent}
}

func payloadWith(t *testing.T, products ...dto.BillProduct) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(&dto.CreateElectronicInvoiceRequest{Prefix: "LAG", Consecutive: 5, Bill: &dto.Bill{Products: products}})
	require.NoError(t, err)
	return raw
}

// 2 × 50.000 with ICO 8%: base 92592.60 + ICO 7407.40 = 100000.00.
func platoProduct() dto.BillProduct {
	return dto.BillProduct{
		Name: "Plato", Code: "P1", Quantity: 2, UnitPrice: dec("46296.30"), Total: dec("92592.60"),
		Taxes: []dto.InvoiceTax{icoTax("7407.40", "8.00")},
	}
}

func deliveryProduct() dto.BillProduct {
	return dto.BillProduct{
		Name: "Domicilio", Code: "DOMICILIO", Quantity: 1, UnitPrice: dec("4629.63"), Total: dec("4629.63"),
		Taxes: []dto.InvoiceTax{icoTax("370.37", "8.00")},
	}
}

func freeLine(description string, quantity int, price, vat, ico string) dto.InvoiceNoteLine {
	return dto.InvoiceNoteLine{
		Description: description, Quantity: quantity,
		UnitPriceWithTaxes: dec(price), VATRate: dec(vat), ICORate: dec(ico),
	}
}

func creditRequest(lines ...dto.InvoiceNoteLine) dto.CreateInvoiceNoteRequest {
	return dto.CreateInvoiceNoteRequest{
		ID: noteTestID, BillID: noteTestBillID, Kind: dto.InvoiceNoteKindCredit, DiscrepancyCode: 1,
		Reason: "Devolución de un plato", Lines: lines,
	}
}

func debitRequest(lines ...dto.InvoiceNoteLine) dto.CreateInvoiceNoteRequest {
	return dto.CreateInvoiceNoteRequest{
		ID: noteTestID, BillID: noteTestBillID, Kind: dto.InvoiceNoteKindDebit, DiscrepancyCode: 1,
		Reason: "Intereses de mora", Lines: lines,
	}
}

func voidRequest() dto.VoidInvoiceRequest {
	return dto.VoidInvoiceRequest{ID: noteTestID, BillID: noteTestBillID, Reason: "Factura emitida por error"}
}

// expectUpToInvoice sets the mocks for steps 2-4 of D16.
func (r *noteTestRig) expectUpToInvoice(ledger *dto.InvoiceNoteLedger) {
	r.notes.EXPECT().FindByID(mock.Anything, noteTestID).Return(nil, nil)
	r.settings.EXPECT().Get(mock.Anything, noteTestOrg).Return(noteSettings(), nil)
	r.notes.EXPECT().GetInvoiceForNotes(mock.Anything, noteTestBillID).Return(noteInvoiceHeader(), ledger, nil)
}

func (r *noteTestRig) expectAccepted() {
	r.client.EXPECT().Get(mock.Anything, "tas-inv").Return(&dto.VerifyInvoiceStatusResponse{StatusCode: 200, Process: 2}, nil)
}

// expectCreateLocked runs the guard against the ledger and, if it passes, the issue callback.
func (r *noteTestRig) expectCreateLocked(ledger *dto.InvoiceNoteLedger, stored **dto.InvoiceNote) {
	r.notes.EXPECT().CreateLocked(mock.Anything, mock.Anything, mock.Anything, mock.Anything).RunAndReturn(
		func(ctx context.Context, note *dto.InvoiceNote,
			guard func(*dto.InvoiceForNotes, *dto.InvoiceNoteLedger) error,
			issue func(context.Context) (*dto.IssuedInvoiceNote, error),
		) error {
			if err := guard(noteInvoiceHeader(), ledger); err != nil {
				return err
			}
			issued, err := issue(ctx)
			if err != nil {
				return err
			}
			note.Tascode, note.DocumentNumber, note.CUDE = issued.Tascode, issued.DocumentNumber, issued.CUDE
			if stored != nil {
				*stored = note
			}
			return nil
		})
}

func issuedNote() *dto.IssuedInvoiceNote {
	return &dto.IssuedInvoiceNote{Tascode: "tas-note", DocumentNumber: "NCR-0000002", CUDE: "cude-1"}
}

// ==================== Issuing ====================

func TestCreateNote_CreditOnAcceptedInvoice(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := emptyLedger()
	rig.expectUpToInvoice(ledger)
	rig.expectAccepted()
	var stored *dto.InvoiceNote
	rig.expectCreateLocked(ledger, &stored)
	var sent *dto.CreateInvoiceNoteProviderRequest
	rig.client.EXPECT().CreateCreditNote(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *dto.CreateInvoiceNoteProviderRequest) (*dto.IssuedInvoiceNote, error) {
			sent = req
			return issuedNote(), nil
		})

	note, created, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(freeLine("Ajuste", 1, "5000", "0", "0.08")))

	require.NoError(t, err)
	assert.True(t, created)
	require.NotNil(t, sent)
	assert.Equal(t, "tas-inv", sent.Tascode)
	assert.Equal(t, "NCR", sent.Prefix)
	assert.Equal(t, noteTestID, sent.ID)
	assert.Equal(t, 1, sent.DiscrepancyCode)
	assert.Equal(t, "Devolución de un plato", sent.Reason)
	assert.Empty(t, sent.RangeKey)
	assert.Equal(t, "tas-note", note.Tascode)
	assert.Equal(t, dto.InvoiceNoteKindCredit, note.Kind)
	assert.Equal(t, noteTestUser, note.CreatedBy)
	assert.Equal(t, noteTestBillID, note.BillID)
}

func TestCreateNote_InvoiceNotAccepted(t *testing.T) {
	rig := newNoteTestRig(t)
	rig.expectUpToInvoice(emptyLedger())
	rig.client.EXPECT().Get(mock.Anything, "tas-inv").Return(&dto.VerifyInvoiceStatusResponse{StatusCode: 200, Process: 1}, nil)

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(freeLine("Ajuste", 1, "5000", "0", "0")))

	assert.ErrorIs(t, err, domainError.ErrInvoiceNotAccepted)
}

func TestCreateNote_ProviderUnavailableOnCheck(t *testing.T) {
	rig := newNoteTestRig(t)
	rig.expectUpToInvoice(emptyLedger())
	rig.client.EXPECT().Get(mock.Anything, "tas-inv").Return(nil, errors.New("connection refused"))

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(freeLine("Ajuste", 1, "5000", "0", "0")))

	assert.ErrorIs(t, err, domainError.ErrProviderUnavailable)
}

func TestCreateNote_PrefixNotConfigured(t *testing.T) {
	tests := []struct {
		name     string
		settings *dto.EInvoicingSettings
		err      error
	}{
		{"empty debit prefix", &dto.EInvoicingSettings{CreditNotePrefix: "NCR"}, nil},
		{"settings missing", nil, domainError.ErrEInvoicingNotConfigured},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rig := newNoteTestRig(t)
			rig.notes.EXPECT().FindByID(mock.Anything, noteTestID).Return(nil, nil)
			rig.settings.EXPECT().Get(mock.Anything, noteTestOrg).Return(tt.settings, tt.err)

			_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, debitRequest(freeLine("Intereses", 1, "5000", "0", "0")))

			assert.ErrorIs(t, err, domainError.ErrNotePrefixNotConfigured)
		})
	}
}

func TestCreateNote_NoTascode(t *testing.T) {
	rig := newNoteTestRig(t)
	rig.notes.EXPECT().FindByID(mock.Anything, noteTestID).Return(nil, nil)
	rig.settings.EXPECT().Get(mock.Anything, noteTestOrg).Return(noteSettings(), nil)
	header := noteInvoiceHeader()
	header.Tascode = ""
	rig.notes.EXPECT().GetInvoiceForNotes(mock.Anything, noteTestBillID).Return(header, emptyLedger(), nil)

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(freeLine("Ajuste", 1, "5000", "0", "0")))

	assert.ErrorIs(t, err, domainError.ErrInvoiceNotAccepted)
}

func TestCreateNote_OtherOrganizationInvoice(t *testing.T) {
	rig := newNoteTestRig(t)
	rig.notes.EXPECT().FindByID(mock.Anything, noteTestID).Return(nil, nil)
	rig.settings.EXPECT().Get(mock.Anything, noteTestOrg).Return(noteSettings(), nil)
	rig.notes.EXPECT().GetInvoiceForNotes(mock.Anything, noteTestBillID).Return(nil, nil, domainError.ErrInvoiceNotFound)

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(freeLine("Ajuste", 1, "5000", "0", "0")))

	assert.ErrorIs(t, err, domainError.ErrInvoiceNotFound)
}

func TestCreateNote_SameIDReturnsExisting(t *testing.T) {
	rig := newNoteTestRig(t)
	existing := &dto.InvoiceNote{ID: noteTestID, Tascode: "tas-note"}
	rig.notes.EXPECT().FindByID(mock.Anything, noteTestID).Return(existing, nil)

	note, created, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(freeLine("Ajuste", 1, "5000", "0", "0")))

	require.NoError(t, err)
	assert.False(t, created)
	assert.Same(t, existing, note)
}

func TestCreateNote_ProviderError(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := emptyLedger()
	rig.expectUpToInvoice(ledger)
	rig.expectAccepted()
	rig.expectCreateLocked(ledger, nil)
	rig.client.EXPECT().CreateCreditNote(mock.Anything, mock.Anything).Return(nil, &domainError.ProviderError{Text: "Rango no activo"})

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(freeLine("Ajuste", 1, "5000", "0", "0")))

	var providerErr *domainError.ProviderError
	require.True(t, errors.As(err, &providerErr))
	assert.Equal(t, "Rango no activo", providerErr.Text)
}

func TestCreateNote_ProviderTransportErrorIsUnavailable(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := emptyLedger()
	rig.expectUpToInvoice(ledger)
	rig.expectAccepted()
	rig.expectCreateLocked(ledger, nil)
	rig.client.EXPECT().CreateCreditNote(mock.Anything, mock.Anything).Return(nil, errors.New("timeout"))

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(freeLine("Ajuste", 1, "5000", "0", "0")))

	assert.ErrorIs(t, err, domainError.ErrProviderUnavailable)
}

// ==================== Validation ====================

func TestCreateNote_InvalidConcept(t *testing.T) {
	tests := []struct {
		name string
		req  dto.CreateInvoiceNoteRequest
	}{
		{"credit 0", func() dto.CreateInvoiceNoteRequest {
			r := creditRequest(freeLine("A", 1, "100", "0", "0"))
			r.DiscrepancyCode = 0
			return r
		}()},
		{"credit 6", func() dto.CreateInvoiceNoteRequest {
			r := creditRequest(freeLine("A", 1, "100", "0", "0"))
			r.DiscrepancyCode = 6
			return r
		}()},
		{"debit 5", func() dto.CreateInvoiceNoteRequest {
			r := debitRequest(freeLine("A", 1, "100", "0", "0"))
			r.DiscrepancyCode = 5
			return r
		}()},
		{"unknown kind", func() dto.CreateInvoiceNoteRequest {
			r := creditRequest(freeLine("A", 1, "100", "0", "0"))
			r.Kind = "void"
			return r
		}()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rig := newNoteTestRig(t)

			_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, tt.req)

			assert.ErrorIs(t, err, domainError.ErrInvalidConcept)
		})
	}
}

func TestCreateNote_ReasonRequired(t *testing.T) {
	for _, reason := range []string{"", "abc", "    ", strings.Repeat("x", 501)} {
		t.Run(reason, func(t *testing.T) {
			rig := newNoteTestRig(t)
			req := creditRequest(freeLine("A", 1, "100", "0", "0"))
			req.Reason = reason

			_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, req)

			assert.ErrorIs(t, err, domainError.ErrReasonRequired)
		})
	}
}

func TestCreateNote_InvalidLine(t *testing.T) {
	good := freeLine("Ajuste", 1, "5000", "0", "0")
	with := func(mutate func(*dto.InvoiceNoteLine)) dto.InvoiceNoteLine {
		l := good
		mutate(&l)
		return l
	}
	tests := []struct {
		name string
		req  dto.CreateInvoiceNoteRequest
	}{
		{"debit with source_line", debitRequest(with(func(l *dto.InvoiceNoteLine) { l.SourceLine = intPtr(0) }))},
		{"price with a huge exponent", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.UnitPriceWithTaxes = dec("1e99999999") }))},
		{"rate with a huge exponent", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.VATRate = dec("1e99999999") }))},
		{"vat 0.10", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.VATRate = dec("0.10") }))},
		{"ico 0.19", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.ICORate = dec("0.19") }))},
		{"quantity 0", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.Quantity = 0 }))},
		{"quantity 10001", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.Quantity = 10001 }))},
		{"price 0", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.UnitPriceWithTaxes = decimal.Zero }))},
		{"price with 3 decimals", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.UnitPriceWithTaxes = dec("10.001") }))},
		{"price above the limit", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.UnitPriceWithTaxes = dec("1000000001") }))},
		{"empty description", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.Description = " " }))},
		{"description too long", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.Description = strings.Repeat("d", 201) }))},
		{"code too long", creditRequest(with(func(l *dto.InvoiceNoteLine) { l.Code = strings.Repeat("c", 51) }))},
		{"no lines", creditRequest()},
		{"101 lines", creditRequest(func() []dto.InvoiceNoteLine {
			lines := make([]dto.InvoiceNoteLine, 101)
			for i := range lines {
				lines[i] = good
			}
			return lines
		}()...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rig := newNoteTestRig(t)

			_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, tt.req)

			assert.ErrorIs(t, err, domainError.ErrInvalidLine)
		})
	}

	t.Run("source_line out of range", func(t *testing.T) {
		rig := newNoteTestRig(t)
		rig.expectUpToInvoice(emptyLedger())
		rig.pending.EXPECT().FindSubmittedPayloadByBillID(mock.Anything, noteTestBillID).Return(payloadWith(t, platoProduct()), nil)

		_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(dto.InvoiceNoteLine{SourceLine: intPtr(1), Quantity: 1}))

		assert.ErrorIs(t, err, domainError.ErrInvalidLine)
	})

	t.Run("source_line without a stored payload", func(t *testing.T) {
		rig := newNoteTestRig(t)
		rig.expectUpToInvoice(emptyLedger())
		rig.pending.EXPECT().FindSubmittedPayloadByBillID(mock.Anything, noteTestBillID).Return(nil, nil)

		_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(dto.InvoiceNoteLine{SourceLine: intPtr(0), Quantity: 1}))

		assert.ErrorIs(t, err, domainError.ErrInvalidLine)
	})
}

// ==================== Line math ====================

func TestCreateNote_CreditFromInvoiceLines(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := emptyLedger()
	rig.expectUpToInvoice(ledger)
	rig.pending.EXPECT().FindSubmittedPayloadByBillID(mock.Anything, noteTestBillID).Return(payloadWith(t, platoProduct()), nil)
	rig.expectAccepted()
	var stored *dto.InvoiceNote
	rig.expectCreateLocked(ledger, &stored)
	var sent *dto.CreateInvoiceNoteProviderRequest
	rig.client.EXPECT().CreateCreditNote(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *dto.CreateInvoiceNoteProviderRequest) (*dto.IssuedInvoiceNote, error) {
			sent = req
			return issuedNote(), nil
		})
	// The client sends a different description and price for the sourced line: the invoice's win.
	req := creditRequest(dto.InvoiceNoteLine{SourceLine: intPtr(0), Quantity: 1, Description: "otro", UnitPriceWithTaxes: dec("1")})

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, req)

	require.NoError(t, err)
	require.Len(t, sent.Lines, 1)
	line := sent.Lines[0]
	assert.Equal(t, "Plato", line.Description)
	assert.Equal(t, "P1", line.Code)
	assert.True(t, line.UnitPriceWithTaxes.Equal(dec("50000")))
	assert.True(t, line.Total.Equal(dec("46296.30")), "base %s", line.Total)
	assert.True(t, line.TaxAmount.Equal(dec("3703.70")), "tax %s", line.TaxAmount)
	require.Len(t, line.Taxes, 1)
	assert.Equal(t, dto.TaxCodeICO, line.Taxes[0].TaxCode)
	assert.Equal(t, "3703.70", line.Taxes[0].TaxAmount)
	assert.Equal(t, "8.00", line.Taxes[0].Percent)
	assert.True(t, sent.TotalAmount.Equal(dec("46296.30")))
	assert.True(t, sent.TaxAmount.Equal(dec("3703.70")))
	assert.True(t, sent.PayAmount.Equal(dec("50000.00")))
	assert.True(t, stored.PayAmount.Equal(dec("50000.00")))
	assert.Equal(t, 0, *stored.Lines[0].SourceLine)
}

func TestCreateNote_FullLineCopiesInvoiceAmounts(t *testing.T) {
	// 3 × 3333.33 ≠ 10000.00: recomputing the whole line would drift a cent.
	odd := dto.BillProduct{
		Name: "Combo", Code: "C1", Quantity: 3, UnitPrice: dec("3086.42"), Total: dec("9259.26"),
		Taxes: []dto.InvoiceTax{icoTax("740.74", "8.00")},
	}
	rig := newNoteTestRig(t)
	ledger := emptyLedger()
	rig.expectUpToInvoice(ledger)
	rig.pending.EXPECT().FindSubmittedPayloadByBillID(mock.Anything, noteTestBillID).Return(payloadWith(t, odd), nil)
	rig.expectAccepted()
	rig.expectCreateLocked(ledger, nil)
	var sent *dto.CreateInvoiceNoteProviderRequest
	rig.client.EXPECT().CreateCreditNote(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *dto.CreateInvoiceNoteProviderRequest) (*dto.IssuedInvoiceNote, error) {
			sent = req
			return issuedNote(), nil
		})

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(dto.InvoiceNoteLine{SourceLine: intPtr(0), Quantity: 3}))

	require.NoError(t, err)
	assert.True(t, sent.Lines[0].Total.Equal(dec("9259.26")))
	assert.True(t, sent.Lines[0].TaxAmount.Equal(dec("740.74")))
	assert.True(t, sent.PayAmount.Equal(dec("10000.00")), "pay %s", sent.PayAmount)
}

func TestCreateNote_FreeFormDebitLineICO(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := emptyLedger()
	rig.expectUpToInvoice(ledger)
	rig.expectAccepted()
	rig.expectCreateLocked(ledger, nil)
	var sent *dto.CreateInvoiceNoteProviderRequest
	rig.client.EXPECT().CreateDebitNote(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *dto.CreateInvoiceNoteProviderRequest) (*dto.IssuedInvoiceNote, error) {
			sent = req
			return issuedNote(), nil
		})

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, debitRequest(freeLine("Intereses", 1, "10800", "0", "0.08")))

	require.NoError(t, err)
	assert.Equal(t, "NDB", sent.Prefix)
	assert.Equal(t, "RK-1", sent.RangeKey)
	line := sent.Lines[0]
	assert.Equal(t, "NOTA", line.Code, "the code defaults to NOTA")
	assert.True(t, line.Total.Equal(dec("10000.00")))
	require.Len(t, line.Taxes, 1)
	assert.Equal(t, "800.00", line.Taxes[0].TaxAmount)
	assert.Equal(t, "8.00", line.Taxes[0].Percent)
	assert.True(t, sent.PayAmount.Equal(dec("10800.00")))
}

func TestCreateNote_QuantityExceedsInvoice(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := &dto.InvoiceNoteLedger{CreditedAmount: dec("50000"), CreditedQuantity: map[int]int{0: 1}}
	rig.expectUpToInvoice(ledger)
	rig.pending.EXPECT().FindSubmittedPayloadByBillID(mock.Anything, noteTestBillID).Return(payloadWith(t, platoProduct()), nil)
	rig.expectAccepted()
	rig.expectCreateLocked(ledger, nil)

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(dto.InvoiceNoteLine{SourceLine: intPtr(0), Quantity: 2}))

	assert.ErrorIs(t, err, domainError.ErrQuantityExceedsInvoice)
}

// ==================== Cap and void ====================

func creditOf(t *testing.T, amount, credited string) error {
	t.Helper()
	rig := newNoteTestRig(t)
	ledger := &dto.InvoiceNoteLedger{CreditedAmount: dec(credited), CreditedQuantity: map[int]int{}}
	rig.expectUpToInvoice(ledger)
	rig.expectAccepted()
	rig.expectCreateLocked(ledger, nil)
	rig.client.EXPECT().CreateCreditNote(mock.Anything, mock.Anything).Return(issuedNote(), nil).Maybe()

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, creditRequest(freeLine("Ajuste", 1, amount, "0", "0")))
	return err
}

func TestCreateNote_CreditWithinRemaining(t *testing.T) {
	require.NoError(t, creditOf(t, "70000", "30000"))
}

func TestCreateNote_CreditAboveRemaining(t *testing.T) {
	assert.ErrorIs(t, creditOf(t, "70000.01", "30000"), domainError.ErrCreditExceedsInvoice)
}

func TestCreateNote_DebitNotCapped(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := &dto.InvoiceNoteLedger{CreditedAmount: dec("100000"), CreditedQuantity: map[int]int{}}
	rig.expectUpToInvoice(ledger)
	rig.expectAccepted()
	rig.expectCreateLocked(ledger, nil)
	rig.client.EXPECT().CreateDebitNote(mock.Anything, mock.Anything).Return(issuedNote(), nil)

	_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, debitRequest(freeLine("Intereses", 1, "500000", "0", "0")))

	require.NoError(t, err)
}

func TestCreateNote_NoteOnVoidedInvoice(t *testing.T) {
	for _, kind := range []dto.InvoiceNoteKind{dto.InvoiceNoteKindCredit, dto.InvoiceNoteKindDebit} {
		t.Run(string(kind), func(t *testing.T) {
			rig := newNoteTestRig(t)
			ledger := &dto.InvoiceNoteLedger{CreditedAmount: dec("100000"), Voided: true, CreditedQuantity: map[int]int{}}
			rig.expectUpToInvoice(ledger)
			rig.expectAccepted()
			rig.expectCreateLocked(ledger, nil)
			req := creditRequest(freeLine("Ajuste", 1, "100", "0", "0"))
			if kind == dto.InvoiceNoteKindDebit {
				req = debitRequest(freeLine("Ajuste", 1, "100", "0", "0"))
			}

			_, _, err := rig.svc.CreateNote(rig.ctx, noteTestUser, req)

			assert.ErrorIs(t, err, domainError.ErrInvoiceVoided)
		})
	}
}

func TestVoidInvoice_IssuesTotalCredit(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := emptyLedger()
	rig.expectUpToInvoice(ledger)
	rig.expectAccepted()
	var stored *dto.InvoiceNote
	rig.expectCreateLocked(ledger, &stored)
	var sent *dto.VoidInvoiceProviderRequest
	rig.client.EXPECT().VoidInvoice(mock.Anything, mock.Anything).RunAndReturn(
		func(_ context.Context, req *dto.VoidInvoiceProviderRequest) (*dto.IssuedInvoiceNote, error) {
			sent = req
			return issuedNote(), nil
		})

	note, created, err := rig.svc.VoidInvoice(rig.ctx, noteTestUser, voidRequest())

	require.NoError(t, err)
	assert.True(t, created)
	assert.Equal(t, dto.InvoiceNoteKindVoid, note.Kind)
	assert.Nil(t, note.DiscrepancyCode)
	assert.True(t, note.PayAmount.Equal(dec("100000")))
	assert.True(t, note.TotalAmount.IsZero())
	assert.Empty(t, note.Lines)
	assert.Equal(t, &dto.VoidInvoiceProviderRequest{ID: noteTestID, Prefix: "NCR", Tascode: "tas-inv", Reason: "Factura emitida por error"}, sent)
}

func TestVoidInvoice_AfterPartialCredit(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := &dto.InvoiceNoteLedger{CreditedAmount: dec("30000"), CreditedQuantity: map[int]int{}}
	rig.expectUpToInvoice(ledger)
	rig.expectAccepted()
	rig.expectCreateLocked(ledger, nil)

	_, _, err := rig.svc.VoidInvoice(rig.ctx, noteTestUser, voidRequest())

	assert.ErrorIs(t, err, domainError.ErrCreditExceedsInvoice)
}

func TestVoidInvoice_AlreadyVoided(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := &dto.InvoiceNoteLedger{CreditedAmount: dec("100000"), Voided: true, CreditedQuantity: map[int]int{}}
	rig.expectUpToInvoice(ledger)
	rig.expectAccepted()
	rig.expectCreateLocked(ledger, nil)

	_, _, err := rig.svc.VoidInvoice(rig.ctx, noteTestUser, voidRequest())

	assert.ErrorIs(t, err, domainError.ErrInvoiceVoided)
}

func TestVoidInvoice_ReasonRequired(t *testing.T) {
	rig := newNoteTestRig(t)
	req := voidRequest()
	req.Reason = "no"

	_, _, err := rig.svc.VoidInvoice(rig.ctx, noteTestUser, req)

	assert.ErrorIs(t, err, domainError.ErrReasonRequired)
}

// ==================== Reads ====================

func TestInvoiceForNotes_LinesFromPayload(t *testing.T) {
	rig := newNoteTestRig(t)
	ledger := &dto.InvoiceNoteLedger{CreditedAmount: dec("50000"), CreditedQuantity: map[int]int{0: 1}}
	header := noteInvoiceHeader()
	header.CreditedAmount = dec("50000")
	header.RemainingCredit = dec("50000")
	rig.notes.EXPECT().GetInvoiceForNotes(mock.Anything, noteTestBillID).Return(header, ledger, nil)
	rig.pending.EXPECT().FindSubmittedPayloadByBillID(mock.Anything, noteTestBillID).
		Return(payloadWith(t, platoProduct(), deliveryProduct()), nil)

	invoice, err := rig.svc.InvoiceForNotes(rig.ctx, noteTestBillID)

	require.NoError(t, err)
	assert.True(t, invoice.LinesAvailable)
	require.Len(t, invoice.Lines, 2)
	first := invoice.Lines[0]
	assert.Equal(t, 0, first.Index)
	assert.Equal(t, "Plato", first.Description)
	assert.Equal(t, "P1", first.Code)
	assert.Equal(t, 2, first.Quantity)
	assert.Equal(t, 1, first.CreditedQuantity)
	assert.True(t, first.UnitPriceWithTaxes.Equal(dec("50000")))
	assert.True(t, first.VATRate.IsZero())
	assert.True(t, first.ICORate.Equal(dec("0.08")))
	assert.True(t, first.TotalWithTaxes.Equal(dec("100000")))
	last := invoice.Lines[1]
	assert.Equal(t, 1, last.Index)
	assert.Equal(t, "Domicilio", last.Description)
	assert.Equal(t, "DOMICILIO", last.Code)
	assert.True(t, last.TotalWithTaxes.Equal(dec("5000")))
	assert.True(t, invoice.RemainingCredit.Equal(dec("50000")))
}

func TestInvoiceForNotes_LinesUnavailable(t *testing.T) {
	rig := newNoteTestRig(t)
	rig.notes.EXPECT().GetInvoiceForNotes(mock.Anything, noteTestBillID).Return(noteInvoiceHeader(), emptyLedger(), nil)
	rig.pending.EXPECT().FindSubmittedPayloadByBillID(mock.Anything, noteTestBillID).Return(nil, nil)

	invoice, err := rig.svc.InvoiceForNotes(rig.ctx, noteTestBillID)

	require.NoError(t, err)
	assert.False(t, invoice.LinesAvailable)
	assert.NotNil(t, invoice.Lines)
	assert.Empty(t, invoice.Lines)
}

func TestInvoiceForNotes_NoTascode(t *testing.T) {
	rig := newNoteTestRig(t)
	header := noteInvoiceHeader()
	header.Tascode = ""
	rig.notes.EXPECT().GetInvoiceForNotes(mock.Anything, noteTestBillID).Return(header, emptyLedger(), nil)

	_, err := rig.svc.InvoiceForNotes(rig.ctx, noteTestBillID)

	assert.ErrorIs(t, err, domainError.ErrInvoiceNotFound)
}

// ==================== Status job ====================

func pendingNote(id string) *dto.InvoiceNote {
	return &dto.InvoiceNote{ID: id, Tascode: "tas-" + id, Status: dto.InvoiceNoteStatusPending}
}

func TestUpdatePendingStatuses_Accepted(t *testing.T) {
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("content of " + r.URL.Path))
	}))
	defer files.Close()
	rig := newNoteTestRig(t)
	rig.notes.EXPECT().ListPending(mock.Anything, 50).Return([]*dto.InvoiceNote{pendingNote("n1")}, nil)
	rig.client.EXPECT().Get(mock.Anything, "tas-n1").Return(&dto.VerifyInvoiceStatusResponse{
		StatusCode: 200, Process: 2, PDF: files.URL + "/n.pdf", XML: files.URL + "/n.xml",
	}, nil)
	rig.notes.EXPECT().MarkAccepted(mock.Anything, "n1", files.URL+"/n.pdf").Return(nil)
	rig.storage.EXPECT().Upload(mock.Anything, "org-1/invoice_notes/n1.pdf", []byte("content of /n.pdf"), "application/pdf").Return(nil)
	rig.storage.EXPECT().Upload(mock.Anything, "org-1/invoice_notes/n1.xml", []byte("content of /n.xml"), "application/xml").Return(nil)
	rig.notes.EXPECT().UpdateStoragePaths(mock.Anything, "n1", "org-1/invoice_notes/n1.pdf", "org-1/invoice_notes/n1.xml").Return(nil)

	require.NoError(t, rig.svc.UpdatePendingStatuses(rig.ctx))
}

func TestUpdatePendingStatuses_Rejected(t *testing.T) {
	rig := newNoteTestRig(t)
	rig.notes.EXPECT().ListPending(mock.Anything, 50).Return([]*dto.InvoiceNote{pendingNote("n1")}, nil)
	rig.client.EXPECT().Get(mock.Anything, "tas-n1").Return(&dto.VerifyInvoiceStatusResponse{
		StatusCode: 200, StatusText: "Rechazado por la DIAN", Process: 95,
	}, nil)
	rig.notes.EXPECT().MarkRejected(mock.Anything, "n1", "Rechazado por la DIAN").Return(nil)

	require.NoError(t, rig.svc.UpdatePendingStatuses(rig.ctx))
}

func TestUpdatePendingStatuses_StillPending(t *testing.T) {
	rig := newNoteTestRig(t)
	rig.notes.EXPECT().ListPending(mock.Anything, 50).Return([]*dto.InvoiceNote{pendingNote("n1")}, nil)
	rig.client.EXPECT().Get(mock.Anything, "tas-n1").Return(&dto.VerifyInvoiceStatusResponse{StatusCode: 200, Process: 1}, nil)

	require.NoError(t, rig.svc.UpdatePendingStatuses(rig.ctx))
}

func TestUpdatePendingStatuses_AcceptedWithoutPDFStaysPending(t *testing.T) {
	rig := newNoteTestRig(t)
	rig.notes.EXPECT().ListPending(mock.Anything, 50).Return([]*dto.InvoiceNote{pendingNote("n1")}, nil)
	rig.client.EXPECT().Get(mock.Anything, "tas-n1").Return(&dto.VerifyInvoiceStatusResponse{StatusCode: 200, Process: 2}, nil)

	require.NoError(t, rig.svc.UpdatePendingStatuses(rig.ctx))
}

func TestUpdatePendingStatuses_OneErrorDoesNotStopOthers(t *testing.T) {
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("x"))
	}))
	defer files.Close()
	rig := newNoteTestRig(t)
	rig.notes.EXPECT().ListPending(mock.Anything, 50).Return([]*dto.InvoiceNote{pendingNote("bad"), pendingNote("n2")}, nil)
	rig.client.EXPECT().Get(mock.Anything, "tas-bad").Return(nil, errors.New("timeout"))
	rig.client.EXPECT().Get(mock.Anything, "tas-n2").Return(&dto.VerifyInvoiceStatusResponse{StatusCode: 200, Process: 2, PDF: files.URL + "/p.pdf"}, nil)
	rig.notes.EXPECT().MarkAccepted(mock.Anything, "n2", files.URL+"/p.pdf").Return(nil)
	rig.storage.EXPECT().Upload(mock.Anything, "org-1/invoice_notes/n2.pdf", []byte("x"), "application/pdf").Return(nil)
	rig.notes.EXPECT().UpdateStoragePaths(mock.Anything, "n2", "org-1/invoice_notes/n2.pdf", "").Return(nil)

	require.NoError(t, rig.svc.UpdatePendingStatuses(rig.ctx))
}

func TestUpdatePendingStatuses_ListFails(t *testing.T) {
	rig := newNoteTestRig(t)
	rig.notes.EXPECT().ListPending(mock.Anything, 50).Return(nil, errors.New("db down"))

	assert.Error(t, rig.svc.UpdatePendingStatuses(rig.ctx))
}

func TestListNotes_ClampsPaging(t *testing.T) {
	rig := newNoteTestRig(t)
	rig.notes.EXPECT().List(mock.Anything, dto.InvoiceNoteFilter{BillID: "b", Page: 1, PageSize: 20}).
		Return(&dto.InvoiceNoteListResponse{}, nil).Once()
	rig.notes.EXPECT().List(mock.Anything, dto.InvoiceNoteFilter{Page: 3, PageSize: 100}).
		Return(&dto.InvoiceNoteListResponse{}, nil).Once()

	_, err := rig.svc.ListNotes(rig.ctx, dto.InvoiceNoteFilter{BillID: "b"})
	require.NoError(t, err)
	_, err = rig.svc.ListNotes(rig.ctx, dto.InvoiceNoteFilter{Page: 3, PageSize: 500})
	require.NoError(t, err)
}
