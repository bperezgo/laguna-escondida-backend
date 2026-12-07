package dto

import (
	"time"

	"github.com/shopspring/decimal"
)

type InvoiceNoteKind string

const (
	InvoiceNoteKindCredit InvoiceNoteKind = "credit"
	InvoiceNoteKindDebit  InvoiceNoteKind = "debit"
	InvoiceNoteKindVoid   InvoiceNoteKind = "void"
)

type InvoiceNoteStatus string

const (
	InvoiceNoteStatusPending  InvoiceNoteStatus = "pending"
	InvoiceNoteStatusAccepted InvoiceNoteStatus = "accepted"
	InvoiceNoteStatusRejected InvoiceNoteStatus = "rejected"
)

// InvoiceNoteLine is one note line. Taxes feed the provider payload only; the stored and
// returned shape carries the rates.
type InvoiceNoteLine struct {
	SourceLine         *int            `json:"source_line"`
	Description        string          `json:"description"`
	Code               string          `json:"code"`
	Quantity           int             `json:"quantity"`
	UnitPriceWithTaxes decimal.Decimal `json:"unit_price_with_taxes"`
	VATRate            decimal.Decimal `json:"vat_rate"`
	ICORate            decimal.Decimal `json:"ico_rate"`
	Total              decimal.Decimal `json:"total"`
	TaxAmount          decimal.Decimal `json:"tax_amount"`
	Taxes              []InvoiceTax    `json:"-"`
}

type CreateInvoiceNoteProviderRequest struct {
	ID              string
	Prefix          string
	RangeKey        string
	Tascode         string
	DiscrepancyCode int
	Reason          string
	Lines           []InvoiceNoteLine
	TotalAmount     decimal.Decimal
	TaxAmount       decimal.Decimal
	PayAmount       decimal.Decimal
}

type VoidInvoiceProviderRequest struct {
	ID      string
	Prefix  string
	Tascode string
	Reason  string
}

type IssuedInvoiceNote struct {
	Tascode        string
	DocumentNumber string
	CUDE           string
}

type InvoiceNote struct {
	ID              string            `json:"id"`
	BillID          string            `json:"bill_id"`
	Kind            InvoiceNoteKind   `json:"kind"`
	DiscrepancyCode *int              `json:"discrepancy_code"`
	Reason          string            `json:"reason"`
	Prefix          string            `json:"-"`
	Status          InvoiceNoteStatus `json:"status"`
	DocumentNumber  string            `json:"document_number"`
	CUDE            string            `json:"cude"`
	Tascode         string            `json:"tascode"`
	TotalAmount     decimal.Decimal   `json:"total_amount"`
	TaxAmount       decimal.Decimal   `json:"tax_amount"`
	PayAmount       decimal.Decimal   `json:"pay_amount"`
	Lines           []InvoiceNoteLine `json:"lines"`
	DocumentURL     *string           `json:"document_url"`
	ProviderMessage *string           `json:"provider_message"`
	PDFStoragePath  *string           `json:"-"`
	XMLStoragePath  *string           `json:"-"`
	CreatedBy       string            `json:"created_by"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"-"`
}

// CreateInvoiceNoteRequest carries the inputs of each line only; the server recomputes
// every amount and, for a line with source_line, every invoice-derived field.
type CreateInvoiceNoteRequest struct {
	ID              string            `json:"id"`
	BillID          string            `json:"bill_id"`
	Kind            InvoiceNoteKind   `json:"kind"`
	DiscrepancyCode int               `json:"discrepancy_code"`
	Reason          string            `json:"reason"`
	Lines           []InvoiceNoteLine `json:"lines"`
}

type VoidInvoiceRequest struct {
	ID     string `json:"id"`
	BillID string `json:"bill_id"`
	Reason string `json:"reason"`
}

// InvoiceNoteLedger is what the notes of one invoice that were not rejected add up to.
type InvoiceNoteLedger struct {
	CreditedAmount   decimal.Decimal
	Voided           bool
	CreditedQuantity map[int]int
}

type InvoiceForNotes struct {
	BillID          string                `json:"bill_id"`
	Tascode         string                `json:"tascode"`
	CUFE            string                `json:"cufe"`
	PayAmount       decimal.Decimal       `json:"pay_amount"`
	CreditedAmount  decimal.Decimal       `json:"credited_amount"`
	RemainingCredit decimal.Decimal       `json:"remaining_credit"`
	Voided          bool                  `json:"voided"`
	LinesAvailable  bool                  `json:"lines_available"`
	Lines           []InvoiceLineForNotes `json:"lines"`
}

// InvoiceLineForNotes is one line as invoiced. Total, VATAmount and ICOAmount are the amounts
// that were sent, kept so crediting a whole line repeats them to the cent.
type InvoiceLineForNotes struct {
	Index              int             `json:"index"`
	Description        string          `json:"description"`
	Code               string          `json:"code"`
	Quantity           int             `json:"quantity"`
	CreditedQuantity   int             `json:"credited_quantity"`
	UnitPriceWithTaxes decimal.Decimal `json:"unit_price_with_taxes"`
	VATRate            decimal.Decimal `json:"vat_rate"`
	ICORate            decimal.Decimal `json:"ico_rate"`
	TotalWithTaxes     decimal.Decimal `json:"total_with_taxes"`
	Total              decimal.Decimal `json:"-"`
	VATAmount          decimal.Decimal `json:"-"`
	ICOAmount          decimal.Decimal `json:"-"`
}

type InvoiceNoteFilter struct {
	BillID   string
	Page     int
	PageSize int
}

type InvoiceNoteListResponse struct {
	Items      []InvoiceNote `json:"items"`
	TotalCount int64         `json:"total_count"`
	Page       int           `json:"page"`
	PageSize   int           `json:"page_size"`
}
