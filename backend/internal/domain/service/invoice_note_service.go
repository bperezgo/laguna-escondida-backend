package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"laguna-escondida/backend/internal/domain/aggregate/bill"
	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/shopspring/decimal"
)

const (
	pendingNotesBatch   = 50
	defaultNotesPage    = 20
	maxNotesPage        = 100
	maxNoteLines        = 100
	maxNoteQuantity     = 10000
	maxNoteDescription  = 200
	maxNoteCode         = 50
	minNoteReason       = 5
	maxNoteReason       = 500
	defaultNoteLineCode = "NOTA"
	providerAccepted    = 2
	providerRejectedMin = 90
)

var (
	maxNoteUnitPrice = decimal.NewFromInt(1_000_000_000)
	allowedVATRates  = []decimal.Decimal{decimal.Zero, decimal.RequireFromString("0.05"), decimal.RequireFromString("0.19")}
	allowedICORates  = []decimal.Decimal{decimal.Zero, decimal.RequireFromString("0.08")}
	hundred          = decimal.NewFromInt(100)
)

type InvoiceNoteService struct {
	client   ports.ElectronicInvoiceClient
	notes    ports.InvoiceNoteRepository
	pending  ports.PendingInvoiceRepository
	settings ports.EInvoicingSettingsRepository
	storage  ports.StorageClient
}

// The service takes no stock, payment, cash or bill-writing port: a note is a fiscal document only.
func NewInvoiceNoteService(
	client ports.ElectronicInvoiceClient,
	notes ports.InvoiceNoteRepository,
	pending ports.PendingInvoiceRepository,
	settings ports.EInvoicingSettingsRepository,
	storage ports.StorageClient,
) *InvoiceNoteService {
	return &InvoiceNoteService{client: client, notes: notes, pending: pending, settings: settings, storage: storage}
}

// InvoiceForNotes is the invoice as the notes page needs it: its credit position and, when the
// submitted payload is stored, the lines that were invoiced.
func (s *InvoiceNoteService) InvoiceForNotes(ctx context.Context, billID string) (*dto.InvoiceForNotes, error) {
	invoice, ledger, err := s.notes.GetInvoiceForNotes(ctx, billID)
	if err != nil {
		return nil, err
	}
	if invoice.Tascode == "" {
		return nil, domainError.ErrInvoiceNotFound
	}
	lines, err := s.loadInvoiceLines(ctx, billID, ledger)
	if err != nil {
		return nil, err
	}
	invoice.LinesAvailable = lines != nil
	invoice.Lines = lines
	if lines == nil {
		invoice.Lines = []dto.InvoiceLineForNotes{}
	}
	return invoice, nil
}

func (s *InvoiceNoteService) CreateNote(ctx context.Context, userID string, req dto.CreateInvoiceNoteRequest) (*dto.InvoiceNote, bool, error) {
	if req.Kind != dto.InvoiceNoteKindCredit && req.Kind != dto.InvoiceNoteKindDebit {
		return nil, false, domainError.ErrInvalidConcept
	}
	return s.issueNote(ctx, userID, req)
}

func (s *InvoiceNoteService) VoidInvoice(ctx context.Context, userID string, req dto.VoidInvoiceRequest) (*dto.InvoiceNote, bool, error) {
	return s.issueNote(ctx, userID, dto.CreateInvoiceNoteRequest{
		ID: req.ID, BillID: req.BillID, Kind: dto.InvoiceNoteKindVoid, Reason: req.Reason,
	})
}

func (s *InvoiceNoteService) ListNotes(ctx context.Context, filter dto.InvoiceNoteFilter) (*dto.InvoiceNoteListResponse, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = defaultNotesPage
	}
	if filter.PageSize > maxNotesPage {
		filter.PageSize = maxNotesPage
	}
	return s.notes.List(ctx, filter)
}

// UpdatePendingStatuses settles the organization's pending notes: accepted ones get their PDF
// and XML stored, rejected ones stop counting toward the invoice. One failing note is logged and skipped.
func (s *InvoiceNoteService) UpdatePendingStatuses(ctx context.Context) error {
	pending, err := s.notes.ListPending(ctx, pendingNotesBatch)
	if err != nil {
		return fmt.Errorf("list pending invoice notes: %w", err)
	}
	for _, note := range pending {
		if err := s.settleNote(ctx, note); err != nil {
			slog.ErrorContext(ctx, "invoice note status update failed",
				slog.String("note_id", note.ID), slog.Any("error", err))
		}
	}
	return nil
}

func (s *InvoiceNoteService) settleNote(ctx context.Context, note *dto.InvoiceNote) error {
	status, err := s.client.Get(ctx, note.Tascode)
	if err != nil {
		return fmt.Errorf("verify note status: %w", err)
	}
	switch {
	case status.StatusCode == http.StatusOK && status.Process == providerAccepted && status.PDF != "":
		if err = s.notes.MarkAccepted(ctx, note.ID, status.PDF); err != nil {
			return fmt.Errorf("mark note accepted: %w", err)
		}
		return s.storeNoteDocuments(ctx, note.ID, status.PDF, status.XML)
	case status.StatusCode == http.StatusOK && status.Process > providerRejectedMin:
		if err = s.notes.MarkRejected(ctx, note.ID, status.StatusText); err != nil {
			return fmt.Errorf("mark note rejected: %w", err)
		}
	}
	return nil
}

func (s *InvoiceNoteService) storeNoteDocuments(ctx context.Context, noteID, pdfURL, xmlURL string) error {
	orgID, err := tenant.RequireOrg(ctx)
	if err != nil {
		return err
	}
	pdfKey, pdfErr := s.copyToStorage(ctx, pdfURL, fmt.Sprintf("%s/invoice_notes/%s.pdf", orgID, noteID), "application/pdf")
	var xmlKey string
	var xmlErr error
	if xmlURL != "" {
		xmlKey, xmlErr = s.copyToStorage(ctx, xmlURL, fmt.Sprintf("%s/invoice_notes/%s.xml", orgID, noteID), "application/xml")
	}
	if pdfKey != "" || xmlKey != "" {
		if err = s.notes.UpdateStoragePaths(ctx, noteID, pdfKey, xmlKey); err != nil {
			return fmt.Errorf("store note document paths: %w", err)
		}
	}
	return errors.Join(pdfErr, xmlErr)
}

func (s *InvoiceNoteService) copyToStorage(ctx context.Context, sourceURL, key, contentType string) (string, error) {
	data, err := downloadNoteDocument(ctx, sourceURL)
	if err != nil {
		return "", err
	}
	if err = s.storage.Upload(ctx, key, data, contentType); err != nil {
		return "", fmt.Errorf("upload %s: %w", key, err)
	}
	return key, nil
}

func downloadNoteDocument(ctx context.Context, sourceURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return nil, errors.New("create download request: invalid document URL")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// The provider's document links can carry a signed token, and a url.Error repeats the whole URL.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return nil, fmt.Errorf("download note document: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download note document: status %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// issueNote runs the checks of design D16 in order, stopping at the first failure.
func (s *InvoiceNoteService) issueNote(ctx context.Context, userID string, req dto.CreateInvoiceNoteRequest) (*dto.InvoiceNote, bool, error) {
	reason := strings.TrimSpace(req.Reason)
	if err := validateNoteRequest(&req, reason); err != nil {
		return nil, false, err
	}

	existing, err := s.notes.FindByID(ctx, req.ID)
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		return existing, false, nil
	}

	orgID, err := tenant.RequireOrg(ctx)
	if err != nil {
		return nil, false, err
	}
	settings, err := s.settings.Get(ctx, orgID)
	if errors.Is(err, domainError.ErrEInvoicingNotConfigured) {
		return nil, false, domainError.ErrNotePrefixNotConfigured
	}
	if err != nil {
		return nil, false, err
	}
	prefix, rangeKey := settings.CreditNotePrefix, ""
	if req.Kind == dto.InvoiceNoteKindDebit {
		prefix, rangeKey = settings.DebitNotePrefix, settings.DebitNoteRangeKey
	}
	if prefix == "" {
		return nil, false, domainError.ErrNotePrefixNotConfigured
	}

	invoice, ledger, err := s.notes.GetInvoiceForNotes(ctx, req.BillID)
	if err != nil {
		return nil, false, err
	}
	if invoice.Tascode == "" {
		return nil, false, domainError.ErrInvoiceNotAccepted
	}

	var noteLines []dto.InvoiceNoteLine
	var invoiceLines []dto.InvoiceLineForNotes
	if req.Kind != dto.InvoiceNoteKindVoid {
		invoiceLines, err = s.invoiceLinesIfSourced(ctx, req, ledger)
		if err != nil {
			return nil, false, err
		}
		noteLines, err = buildNoteLines(req.Lines, invoiceLines, ledger)
		if err != nil {
			return nil, false, err
		}
	}

	if err = s.requireAccepted(ctx, invoice.Tascode); err != nil {
		return nil, false, err
	}

	note := newInvoiceNote(userID, &req, reason, prefix, noteLines, invoice)
	guard := noteGuard(note, invoiceLines)
	issue := func(ctx context.Context) (*dto.IssuedInvoiceNote, error) {
		issued, issueErr := s.sendToProvider(ctx, note, invoice.Tascode, rangeKey)
		if issueErr != nil {
			return nil, providerFailure(issueErr)
		}
		return issued, nil
	}
	if err = s.notes.CreateLocked(ctx, note, guard, issue); err != nil {
		return nil, false, err
	}
	return note, true, nil
}

func (s *InvoiceNoteService) requireAccepted(ctx context.Context, tascode string) error {
	status, err := s.client.Get(ctx, tascode)
	if err != nil {
		return fmt.Errorf("%w: %v", domainError.ErrProviderUnavailable, err)
	}
	if status.StatusCode != http.StatusOK || status.Process != providerAccepted {
		return domainError.ErrInvoiceNotAccepted
	}
	return nil
}

func (s *InvoiceNoteService) sendToProvider(ctx context.Context, note *dto.InvoiceNote, tascode, rangeKey string) (*dto.IssuedInvoiceNote, error) {
	if note.Kind == dto.InvoiceNoteKindVoid {
		return s.client.VoidInvoice(ctx, &dto.VoidInvoiceProviderRequest{
			ID: note.ID, Prefix: note.Prefix, Tascode: tascode, Reason: note.Reason,
		})
	}
	req := &dto.CreateInvoiceNoteProviderRequest{
		ID: note.ID, Prefix: note.Prefix, RangeKey: rangeKey, Tascode: tascode,
		DiscrepancyCode: *note.DiscrepancyCode, Reason: note.Reason, Lines: note.Lines,
		TotalAmount: note.TotalAmount, TaxAmount: note.TaxAmount, PayAmount: note.PayAmount,
	}
	if note.Kind == dto.InvoiceNoteKindDebit {
		return s.client.CreateDebitNote(ctx, req)
	}
	return s.client.CreateCreditNote(ctx, req)
}

func providerFailure(err error) error {
	var providerErr *domainError.ProviderError
	if errors.As(err, &providerErr) {
		return err
	}
	return fmt.Errorf("%w: %v", domainError.ErrProviderUnavailable, err)
}

func newInvoiceNote(
	userID string, req *dto.CreateInvoiceNoteRequest, reason, prefix string,
	lines []dto.InvoiceNoteLine, invoice *dto.InvoiceForNotes,
) *dto.InvoiceNote {
	note := &dto.InvoiceNote{
		ID: req.ID, BillID: req.BillID, Kind: req.Kind, Reason: reason, Prefix: prefix,
		Status: dto.InvoiceNoteStatusPending, Lines: []dto.InvoiceNoteLine{}, CreatedBy: userID,
		TotalAmount: decimal.Zero, TaxAmount: decimal.Zero,
	}
	if req.Kind == dto.InvoiceNoteKindVoid {
		// LaFactura computes the void's amounts; the bill's total is what it reverses.
		note.PayAmount = invoice.PayAmount
		return note
	}
	code := req.DiscrepancyCode
	note.DiscrepancyCode = &code
	note.Lines = lines
	for _, line := range lines {
		note.TotalAmount = note.TotalAmount.Add(line.Total)
		note.TaxAmount = note.TaxAmount.Add(line.TaxAmount)
	}
	note.PayAmount = note.TotalAmount.Add(note.TaxAmount)
	return note
}

// noteGuard is what runs under the bill's lock: voided, then quantity per source line, then the cap.
func noteGuard(note *dto.InvoiceNote, invoiceLines []dto.InvoiceLineForNotes) func(*dto.InvoiceForNotes, *dto.InvoiceNoteLedger) error {
	return func(bill *dto.InvoiceForNotes, ledger *dto.InvoiceNoteLedger) error {
		if ledger.Voided {
			return domainError.ErrInvoiceVoided
		}
		if note.Kind == dto.InvoiceNoteKindDebit {
			return nil
		}
		requested := map[int]int{}
		for _, line := range note.Lines {
			if line.SourceLine != nil {
				requested[*line.SourceLine] += line.Quantity
			}
		}
		for index, quantity := range requested {
			if index >= len(invoiceLines) || ledger.CreditedQuantity[index]+quantity > invoiceLines[index].Quantity {
				return domainError.ErrQuantityExceedsInvoice
			}
		}
		if note.Kind == dto.InvoiceNoteKindVoid {
			if ledger.CreditedAmount.IsPositive() {
				return domainError.ErrCreditExceedsInvoice
			}
			return nil
		}
		if ledger.CreditedAmount.Add(note.PayAmount).GreaterThan(bill.PayAmount) {
			return domainError.ErrCreditExceedsInvoice
		}
		return nil
	}
}

func validateNoteRequest(req *dto.CreateInvoiceNoteRequest, reason string) error {
	switch req.Kind {
	case dto.InvoiceNoteKindCredit:
		if req.DiscrepancyCode < 1 || req.DiscrepancyCode > 5 {
			return domainError.ErrInvalidConcept
		}
	case dto.InvoiceNoteKindDebit:
		if req.DiscrepancyCode < 1 || req.DiscrepancyCode > 4 {
			return domainError.ErrInvalidConcept
		}
	case dto.InvoiceNoteKindVoid:
	default:
		return domainError.ErrInvalidConcept
	}
	if n := utf8.RuneCountInString(reason); n < minNoteReason || n > maxNoteReason {
		return domainError.ErrReasonRequired
	}
	if req.Kind == dto.InvoiceNoteKindVoid {
		return nil
	}
	if len(req.Lines) < 1 || len(req.Lines) > maxNoteLines {
		return domainError.ErrInvalidLine
	}
	for i := range req.Lines {
		if err := validateNoteLine(&req.Lines[i], req.Kind); err != nil {
			return err
		}
	}
	return nil
}

func validateNoteLine(line *dto.InvoiceNoteLine, kind dto.InvoiceNoteKind) error {
	if line.Quantity < 1 || line.Quantity > maxNoteQuantity {
		return domainError.ErrInvalidLine
	}
	if line.SourceLine != nil {
		if kind != dto.InvoiceNoteKindCredit || *line.SourceLine < 0 {
			return domainError.ErrInvalidLine
		}
		return nil
	}
	description := strings.TrimSpace(line.Description)
	if n := utf8.RuneCountInString(description); n < 1 || n > maxNoteDescription {
		return domainError.ErrInvalidLine
	}
	if utf8.RuneCountInString(line.Code) > maxNoteCode {
		return domainError.ErrInvalidLine
	}
	price := line.UnitPriceWithTaxes
	// A value like 1e99999999 parses fast but makes every comparison allocate a huge integer.
	if !plainDecimal(price) || !plainDecimal(line.VATRate) || !plainDecimal(line.ICORate) {
		return domainError.ErrInvalidLine
	}
	if !price.IsPositive() || price.GreaterThan(maxNoteUnitPrice) || !price.Equal(price.Round(2)) {
		return domainError.ErrInvalidLine
	}
	if !containsRate(allowedVATRates, line.VATRate) || !containsRate(allowedICORates, line.ICORate) {
		return domainError.ErrInvalidLine
	}
	return nil
}

func plainDecimal(d decimal.Decimal) bool {
	return d.Exponent() >= -8 && d.Exponent() <= 0
}

func containsRate(allowed []decimal.Decimal, rate decimal.Decimal) bool {
	for _, a := range allowed {
		if a.Equal(rate) {
			return true
		}
	}
	return false
}

func (s *InvoiceNoteService) invoiceLinesIfSourced(ctx context.Context, req dto.CreateInvoiceNoteRequest, ledger *dto.InvoiceNoteLedger) ([]dto.InvoiceLineForNotes, error) {
	for _, line := range req.Lines {
		if line.SourceLine == nil {
			continue
		}
		lines, err := s.loadInvoiceLines(ctx, req.BillID, ledger)
		if err != nil {
			return nil, err
		}
		if lines == nil {
			return nil, domainError.ErrInvalidLine
		}
		return lines, nil
	}
	return nil, nil
}

// loadInvoiceLines rebuilds the invoiced lines from the payload that was submitted (design D2).
// The payload's products already end with the delivery-fee line, so nothing is appended here.
// It returns nil when the bill has no stored payload.
func (s *InvoiceNoteService) loadInvoiceLines(ctx context.Context, billID string, ledger *dto.InvoiceNoteLedger) ([]dto.InvoiceLineForNotes, error) {
	payload, err := s.pending.FindSubmittedPayloadByBillID(ctx, billID)
	if err != nil {
		return nil, err
	}
	if payload == nil {
		return nil, nil
	}
	var request dto.CreateElectronicInvoiceRequest
	if err = json.Unmarshal(payload, &request); err != nil {
		return nil, fmt.Errorf("decode submitted invoice payload: %w", err)
	}
	if request.Bill == nil {
		return nil, nil
	}
	lines := make([]dto.InvoiceLineForNotes, 0, len(request.Bill.Products))
	for i, product := range request.Bill.Products {
		line, lineErr := invoiceLineFromProduct(i, product)
		if lineErr != nil {
			return nil, lineErr
		}
		line.CreditedQuantity = ledger.CreditedQuantity[i]
		lines = append(lines, line)
	}
	return lines, nil
}

func invoiceLineFromProduct(index int, product dto.BillProduct) (dto.InvoiceLineForNotes, error) {
	base := product.Total
	if base.IsZero() {
		base = product.UnitPrice.Mul(decimal.NewFromInt(int64(product.Quantity)))
	}
	line := dto.InvoiceLineForNotes{
		Index: index, Description: product.Name, Code: product.Code, Quantity: product.Quantity, Total: base,
		VATRate: decimal.Zero, ICORate: decimal.Zero, VATAmount: decimal.Zero, ICOAmount: decimal.Zero,
	}
	taxes := decimal.Zero
	for _, tax := range product.Taxes {
		amount, err := decimal.NewFromString(tax.TaxAmount)
		if err != nil {
			return line, fmt.Errorf("invoice line %d tax amount %q: %w", index, tax.TaxAmount, err)
		}
		percent, err := decimal.NewFromString(tax.Percent)
		if err != nil {
			return line, fmt.Errorf("invoice line %d tax percent %q: %w", index, tax.Percent, err)
		}
		taxes = taxes.Add(amount)
		switch tax.TaxCode {
		case dto.TaxCodeVAT:
			line.VATAmount, line.VATRate = amount, percent.Div(hundred)
		case dto.TaxCodeICO:
			line.ICOAmount, line.ICORate = amount, percent.Div(hundred)
		}
	}
	line.TotalWithTaxes = base.Add(taxes)
	if product.Quantity > 0 {
		line.UnitPriceWithTaxes = line.TotalWithTaxes.Div(decimal.NewFromInt(int64(product.Quantity))).Round(2)
	}
	return line, nil
}

// buildNoteLines computes every line with bill.SplitLine (design D3). A line that returns a
// whole invoice line nothing was credited from yet repeats the invoiced amounts, so crediting
// everything never drifts by a cent.
func buildNoteLines(requested []dto.InvoiceNoteLine, invoiceLines []dto.InvoiceLineForNotes, ledger *dto.InvoiceNoteLedger) ([]dto.InvoiceNoteLine, error) {
	out := make([]dto.InvoiceNoteLine, 0, len(requested))
	for _, line := range requested {
		if line.SourceLine == nil {
			out = append(out, freeFormNoteLine(line))
			continue
		}
		index := *line.SourceLine
		if index >= len(invoiceLines) {
			return nil, domainError.ErrInvalidLine
		}
		out = append(out, sourcedNoteLine(index, line.Quantity, invoiceLines[index], ledger.CreditedQuantity[index] == 0))
	}
	return out, nil
}

func freeFormNoteLine(line dto.InvoiceNoteLine) dto.InvoiceNoteLine {
	code := strings.TrimSpace(line.Code)
	if code == "" {
		code = defaultNoteLineCode
	}
	split := bill.SplitLine(line.UnitPriceWithTaxes, line.Quantity, line.VATRate, line.ICORate)
	return assembleNoteLine(nil, strings.TrimSpace(line.Description), code, line.Quantity,
		line.UnitPriceWithTaxes, line.VATRate, line.ICORate, split.Base, split.VAT, split.ICO)
}

func sourcedNoteLine(index, quantity int, invoiced dto.InvoiceLineForNotes, untouched bool) dto.InvoiceNoteLine {
	source := index
	if untouched && quantity == invoiced.Quantity {
		return assembleNoteLine(&source, invoiced.Description, invoiced.Code, quantity,
			invoiced.UnitPriceWithTaxes, invoiced.VATRate, invoiced.ICORate, invoiced.Total, invoiced.VATAmount, invoiced.ICOAmount)
	}
	split := bill.SplitLine(invoiced.UnitPriceWithTaxes, quantity, invoiced.VATRate, invoiced.ICORate)
	return assembleNoteLine(&source, invoiced.Description, invoiced.Code, quantity,
		invoiced.UnitPriceWithTaxes, invoiced.VATRate, invoiced.ICORate, split.Base, split.VAT, split.ICO)
}

func assembleNoteLine(
	source *int, description, code string, quantity int,
	unitPrice, vatRate, icoRate, base, vat, ico decimal.Decimal,
) dto.InvoiceNoteLine {
	var taxes []dto.InvoiceTax
	if vatRate.IsPositive() {
		taxes = append(taxes, noteTax(dto.TaxCodeVAT, vat, vatRate))
	}
	if icoRate.IsPositive() {
		taxes = append(taxes, noteTax(dto.TaxCodeICO, ico, icoRate))
	}
	return dto.InvoiceNoteLine{
		SourceLine: source, Description: description, Code: code, Quantity: quantity,
		UnitPriceWithTaxes: unitPrice, VATRate: vatRate, ICORate: icoRate,
		Total: base, TaxAmount: vat.Add(ico), Taxes: taxes,
	}
}

func noteTax(code dto.TaxCode, amount, rate decimal.Decimal) dto.InvoiceTax {
	return dto.InvoiceTax{TaxCode: code, TaxAmount: amount.StringFixed(2), Percent: rate.Mul(hundred).StringFixed(2)}
}
