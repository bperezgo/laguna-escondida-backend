package dto

type ElectronicInvoicePaymentCode string

const (
	ElectronicInvoicePaymentCodeCreditCard             ElectronicInvoicePaymentCode = "credit_card"
	ElectronicInvoicePaymentCodeDebitCard              ElectronicInvoicePaymentCode = "debit_card"
	ElectronicInvoicePaymentCodeCash                   ElectronicInvoicePaymentCode = "cash"
	ElectronicInvoicePaymentCodeTransferDebitBank      ElectronicInvoicePaymentCode = "transfer_debit_bank"
	ElectronicInvoicePaymentCodeTransferCreditBank     ElectronicInvoicePaymentCode = "transfer_credit_bank"
	ElectronicInvoicePaymentCodeTransferDebitInterbank ElectronicInvoicePaymentCode = "transfer_debit_interbank"
)

type DocumentType string

const (
	DocumentTypeNationalIdentificationNumber DocumentType = "CC"
	DocumentTypeNIT                          DocumentType = "NIT"
)

type TaxCode string

const (
	TaxCodeVAT TaxCode = "VAT"
	TaxCodeICO TaxCode = "ICO"
)

type Customer struct {
	DocumentNumber string       `json:"id"`
	DocumentType   DocumentType `json:"document_type"`
	Name           string       `json:"name"`
	Email          string       `json:"email"`
}

type InvoiceAmounts struct {
	TotalAmount    string `json:"totalAmount"`
	DiscountAmount string `json:"discountAmount"`
	TaxAmount      string `json:"taxAmount"`
	PayAmount      string `json:"payAmount"`
}

type InvoiceAllowance struct {
	Charge      string `json:"charge"`
	ReasonCode  string `json:"reasonCode"`
	Description string `json:"description"`
	BaseAmount  string `json:"baseAmount"`
	Amount      string `json:"amount"`
}

type InvoiceTax struct {
	TaxCode   TaxCode `json:"taxCode"`
	TaxAmount string  `json:"taxAmount"`
	Percent   string  `json:"percent"`
}

type InvoiceItem struct {
	Quantity  int                `json:"quantity"`
	ProductID string             `json:"product_id"`
	Allowance []InvoiceAllowance `json:"allowance,omitempty"`
}

type ElectronicInvoice struct {
	PaymentCode ElectronicInvoicePaymentCode `json:"payment_code"`
	Customer    *Customer                    `json:"customer"`
	Items       []InvoiceItem                `json:"items"`
}

// CreateElectronicInvoiceRequest is the input to the fiscal provider client. The line items
// the provider needs live on Bill.Products (built at submission time from bill_products + the
// product master); there is intentionally no separate product list here.
type CreateElectronicInvoiceRequest struct {
	Prefix      string
	Consecutive int
	PaymentCode ElectronicInvoicePaymentCode
	Bill        *Bill
}

type CreateElectronicInvoiceResponse struct {
	Tascode string
	CUFE    string
}

type BillWithTascode struct {
	ID      string
	Tascode string
}

type VerifyInvoiceStatusResponse struct {
	StatusCode int
	StatusText string
	Process    int
	PDF        string
	XML        string
}

type UpdateDocumentURLsResponse struct {
	UpdatedCount int                            `json:"updated_count"`
	FailedBills  []UpdateDocumentURLsFailedBill `json:"failed_bills"`
	// FailedOrganizations lists organizations whose whole run failed, when run for each one.
	FailedOrganizations []UpdateDocumentURLsFailedOrganization `json:"failed_organizations,omitempty"`
}

type UpdateDocumentURLsFailedOrganization struct {
	OrganizationID string `json:"organization_id"`
	Error          string `json:"error"`
}

type UpdateDocumentURLsFailedBill struct {
	BillID string `json:"bill_id"`
	Error  string `json:"error"`
}
