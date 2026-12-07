package dto

import "github.com/shopspring/decimal"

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
