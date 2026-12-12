package dto

import (
	"time"

	"github.com/shopspring/decimal"
)

type OpenBillCreator struct {
	ID       string `json:"id"`
	Username string `json:"user_name"`
	Name     string `json:"name"`
}

type OrderType string

const (
	OrderTypeDineIn   OrderType = "dine_in"
	OrderTypeTakeaway OrderType = "takeaway"
	OrderTypeDelivery OrderType = "delivery"
)

// IsHeldUntilPaid reports whether the kitchen must wait for payment. Empty reads as dine-in,
// which is what orders replicated from nodes unaware of order types are.
func (t OrderType) IsHeldUntilPaid() bool {
	return t == OrderTypeTakeaway || t == OrderTypeDelivery
}

// OrderFulfillment is how an order leaves the restaurant and what the hand-over needs.
// Embedded so its fields sit flat in every order JSON.
type OrderFulfillment struct {
	OrderType       OrderType        `json:"order_type"`
	CustomerName    *string          `json:"customer_name,omitempty"`
	CustomerPhone   *string          `json:"customer_phone,omitempty"`
	DeliveryAddress *string          `json:"delivery_address,omitempty"`
	DeliveryLat     *decimal.Decimal `json:"delivery_lat,omitempty"`
	DeliveryLng     *decimal.Decimal `json:"delivery_lng,omitempty"`
	DeliveryZoneID  *string          `json:"delivery_zone_id,omitempty"`
	ContactID       *string          `json:"contact_id,omitempty"`
	DeliveryMapURL  *string          `json:"delivery_map_url,omitempty"`
	// DeliveryFee is the zone's fee when the order was created, ICO included; nil unless delivery.
	// It is part of total_amount but never a line.
	DeliveryFee     *decimal.Decimal `json:"delivery_fee,omitempty"`
	DeliveryFeeBase *decimal.Decimal `json:"delivery_fee_base,omitempty"`
	DeliveryFeeICO  *decimal.Decimal `json:"delivery_fee_ico,omitempty"`
	// DeliveryFeeICORate is the zone's rate when the order was created, a fraction (0.08 = 8%).
	DeliveryFeeICORate *decimal.Decimal `json:"delivery_fee_ico_rate,omitempty"`
	// Origin is set on agent orders only, at creation, and never changes.
	Origin *Origin `json:"origin,omitempty"`
	// VoidReason is payment_expired for an agent order nobody paid in time; nil for any other order.
	VoidReason *string `json:"void_reason,omitempty"`
	// PaymentStrategy is how an agent order is paid, recorded at creation; nil for staff and dine-in orders.
	PaymentStrategy *PaymentStrategy `json:"payment_strategy,omitempty"`
	// PaymentExpiresAt is when an unpaid manual order is voided; nil for any other order.
	PaymentExpiresAt *time.Time `json:"payment_expires_at,omitempty"`
	// PaymentReviewStartedAt is set while staff check a manual order's payment; the order is not expired meanwhile.
	PaymentReviewStartedAt *time.Time `json:"payment_review_started_at,omitempty"`
	// PaymentInstructions and PaymentUnderReview are filled on read for an unpaid manual order, from
	// the organization's current instructions and the review mark.
	PaymentInstructions *string `json:"payment_instructions,omitempty"`
	PaymentUnderReview  *bool   `json:"payment_under_review,omitempty"`
}

// OrderPaymentState is what the payment review checks before marking an order.
type OrderPaymentState struct {
	Strategy *PaymentStrategy
	Paid     bool
	Voided   bool
}

type OpenBill struct {
	ID                 string          `json:"id"`
	TemporalIdentifier string          `json:"temporal_identifier"`
	TotalAmount        decimal.Decimal `json:"total_amount"`
	Status             CommandStatus   `json:"status"`
	CreatedByID        string          `json:"created_by_id"`
	Descriptor         *string         `json:"descriptor,omitempty"`
	Products           []Product       `json:"products,omitempty"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	ClosedAt           *time.Time      `json:"closed_at,omitempty"`
	PaidAt             *time.Time      `json:"paid_at,omitempty"`
	// PaymentURL is the order's active payment link; nil when it has none.
	PaymentURL *string `json:"payment_url,omitempty"`
	// PaymentQRURL is the public image URL of the order's active QR; nil when it has none or it has not arrived.
	PaymentQRURL *string `json:"payment_qr_url,omitempty"`
	OrderFulfillment
}

type OpenBillWithCreator struct {
	ID                 string          `json:"id"`
	TemporalIdentifier string          `json:"temporal_identifier"`
	TotalAmount        decimal.Decimal `json:"total_amount"`
	Status             CommandStatus   `json:"status"`
	CreatedBy          OpenBillCreator `json:"created_by,omitempty"`
	Descriptor         *string         `json:"descriptor,omitempty"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	// PaidAt tells a paid close from a void on the closed list.
	PaidAt *time.Time `json:"paid_at,omitempty"`
	OrderFulfillment
}

type OpenBillProductDetail struct {
	OpenBillProductID string              `json:"open_bill_product_id"`
	Product           Product             `json:"product"`
	Quantity          int                 `json:"quantity"`
	Notes             *string             `json:"notes,omitempty"`
	Status            CommandStatus       `json:"status"`
	Area              *string             `json:"area,omitempty"`
	Priority          int                 `json:"priority"`
	SideDishes        []SideDishSelection `json:"side_dishes,omitempty"`
	Choices           []LineChoice        `json:"choices,omitempty"`
	// CreatedAt is when this line item was first added. Preserved across order
	// updates (the repository upserts by id), so it reflects original creation.
	CreatedAt     time.Time  `json:"created_at"`
	CreatedByName string     `json:"created_by_name"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
}

type OpenBillWithProducts struct {
	ID                 string                  `json:"id"`
	TemporalIdentifier string                  `json:"temporal_identifier"`
	TotalAmount        decimal.Decimal         `json:"total_amount"`
	Status             CommandStatus           `json:"status"`
	CreatedBy          OpenBillCreator         `json:"created_by,omitempty"`
	Descriptor         *string                 `json:"descriptor,omitempty"`
	Products           []OpenBillProductDetail `json:"products"`
	CreatedAt          time.Time               `json:"created_at"`
	UpdatedAt          time.Time               `json:"updated_at"`
	PaidAt             *time.Time              `json:"paid_at,omitempty"`
	PaymentURL         *string                 `json:"payment_url,omitempty"`
	PaymentQRURL       *string                 `json:"payment_qr_url,omitempty"`
	OrderFulfillment
}

type OpenBillListResponse struct {
	OpenBills []*OpenBillWithCreator `json:"open_bills"`
	Total     *int                   `json:"total,omitempty"`
}

type CreateOrderRequest struct {
	OpenBillID         string             `json:"open_bill_id" validate:"required,uuid"`
	TemporalIdentifier string             `json:"temporal_identifier" validate:"required,uuid"`
	Descriptor         *string            `json:"descriptor,omitempty"`
	Products           []OrderProductItem `json:"products" validate:"dive"`
	Origin             *OriginRequest     `json:"origin,omitempty"`
	// PaymentTermsAccepted is the agent's statement that the customer confirmed a summary showing Wompi's
	// terms; without it no QR is created.
	PaymentTermsAccepted bool `json:"payment_terms_accepted,omitempty"`
	OrderContactRequest
}

// OrderContactRequest is set on create only; UpdateOrderRequest deliberately lacks it.
// Coordinates are strings, like the other numeric request fields.
type OrderContactRequest struct {
	OrderType       OrderType `json:"order_type,omitempty"`
	CustomerName    *string   `json:"customer_name,omitempty"`
	CustomerPhone   *string   `json:"customer_phone,omitempty"`
	DeliveryAddress *string   `json:"delivery_address,omitempty"`
	DeliveryLat     *string   `json:"delivery_lat,omitempty"`
	DeliveryLng     *string   `json:"delivery_lng,omitempty"`
	// CustomerIdentity is honored for agent callers only; staff orders need a phone.
	CustomerIdentity *ChannelIdentity `json:"customer_identity,omitempty"`
}

// OrderListFilter narrows the order lists; zero values mean no filter.
type OrderListFilter struct {
	OrderType     OrderType
	CustomerPhone string
	Identity      *ChannelIdentity
}

type OrderProductItem struct {
	OpenBillProductID string              `json:"open_bill_product_id" validate:"required,uuid"`
	ProductID         string              `json:"product_id" validate:"required,uuid"`
	Quantity          int                 `json:"quantity" validate:"required,min=1"`
	Notes             *string             `json:"notes,omitempty"`
	SideDishes        []SideDishSelection `json:"side_dishes,omitempty" validate:"dive"`
	// Choices are choice ids for a plate with option slots; an omitted slot takes its default.
	Choices []string `json:"choices,omitempty"`
	// ResolvedChoices is filled by the server, one per slot, never read from a request.
	ResolvedChoices []LineChoice `json:"-"`
}

// SideDishSelection is the resolved quantity chosen for one of a plate's side-dish options
// on a specific order line. The full resolved set is persisted per line (see design D2), so
// stock diffing and the kitchen ticket read concrete numbers independent of later config edits.
type SideDishSelection struct {
	IngredientProductID string `json:"ingredient_product_id" validate:"required,uuid"`
	Quantity            int    `json:"quantity" validate:"min=0"`
}

type UpdateOrderRequest struct {
	TemporalIdentifier *string            `json:"temporal_identifier,omitempty" validate:"omitempty,uuid"`
	Descriptor         *string            `json:"descriptor,omitempty"`
	Products           []OrderProductItem `json:"products" validate:"dive"`
}

type BillProduct struct {
	ProductID string
	Name      string
	Quantity  int
	UnitPrice decimal.Decimal
	// Total is the line base (tax-inclusive line total minus its taxes); UnitPrice is it
	// divided by Quantity and rounded, so UnitPrice × Quantity may differ by a cent.
	Total       decimal.Decimal
	Description *string
	Category    string
	Code        string
	Allowance   []InvoiceAllowance
	Taxes       []InvoiceTax
}

type Bill struct {
	ID             string          `json:"id"`
	TotalAmount    decimal.Decimal `json:"total_amount"`
	DiscountAmount decimal.Decimal `json:"discount_amount"`
	TaxAmount      decimal.Decimal `json:"tax_amount"`
	PayAmount      decimal.Decimal `json:"pay_amount"`
	PaymentMethod  string          `json:"payment_method"`
	VAT            decimal.Decimal `json:"vat"`
	ICO            decimal.Decimal `json:"ico"`
	Tip            decimal.Decimal `json:"tip"`
	DocumentURL    *string         `json:"document_url,omitempty"`
	PDFStoragePath *string         `json:"pdf_storage_path,omitempty"`
	XMLStoragePath *string         `json:"xml_storage_path,omitempty"`
	Customer       *Customer       `json:"customer,omitempty"`
	Products       []BillProduct   `json:"products,omitempty"`
	// DeliveryFee is the paid order's delivery fee; its base and ICO are already in
	// total_amount and ico. Nil for a bill without one.
	DeliveryFee     *decimal.Decimal `json:"delivery_fee,omitempty"`
	DeliveryFeeBase *decimal.Decimal `json:"delivery_fee_base,omitempty"`
	DeliveryFeeICO  *decimal.Decimal `json:"delivery_fee_ico,omitempty"`
	// DeliveryFeeICORate is the rate the order recorded with its fee; the invoice taxes the fee at it.
	DeliveryFeeICORate *decimal.Decimal `json:"delivery_fee_ico_rate,omitempty"`
	CreatedAt          time.Time        `json:"created_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
}
