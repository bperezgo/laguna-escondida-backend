package error

import "errors"

var (
	ErrInvalidConcept          = errors.New("invalid correction concept for this note type")
	ErrReasonRequired          = errors.New("reason must be 5 to 500 characters")
	ErrInvalidLine             = errors.New("invalid note line")
	ErrInvoiceNotFound         = errors.New("invoice not found")
	ErrInvoiceNotAccepted      = errors.New("the invoice is not accepted by the provider")
	ErrInvoiceVoided           = errors.New("the invoice is voided")
	ErrNotePrefixNotConfigured = errors.New("note numbering is not configured")
	ErrQuantityExceedsInvoice  = errors.New("quantity exceeds what remains on the invoice line")
	ErrCreditExceedsInvoice    = errors.New("credit exceeds what remains on the invoice")
	ErrProviderUnavailable     = errors.New("the invoicing provider did not answer")
)

// ProviderError is the invoicing provider refusing a request; Text is its own status text.
type ProviderError struct {
	Text string
}

func (e *ProviderError) Error() string {
	return "invoicing provider error: " + e.Text
}
