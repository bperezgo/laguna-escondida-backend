package error

import "errors"

var (
	ErrProductNotFound             = errors.New("product not found")
	ErrInvalidProductIDs           = errors.New("invalid product ids")
	ErrOrderCreationFailed         = errors.New("failed to create order")
	ErrDuplicateTemporalIdentifier = errors.New("an active order with this temporal identifier already exists")
	ErrOrderNotFound               = errors.New("order not found")
	ErrOrderUpdateFailed           = errors.New("failed to update order")
	ErrOrderPaymentFailed          = errors.New("failed to pay order")
	ErrOrderDeletionFailed         = errors.New("failed to delete order")
	ErrBillOwnerNotFound           = errors.New("bill owner not found")
	ErrSideDishesNotSupported      = errors.New("side dishes are no longer offered; send the plate's choices")
	ErrInvalidLineChoice           = errors.New("invalid plate choice")
)

var (
	ErrIdempotencyKeyInvalid        = errors.New("idempotency key must be 1 to 255 characters")
	ErrIdempotencyKeyReused         = errors.New("idempotency key was already used for a different request")
	ErrIdempotencyRequestInProgress = errors.New("a request with this idempotency key is still in progress")
)

// The agent shares one service user for every customer, so the backend keeps it on its own
// takeaway and delivery orders; telling one customer from another is the MCP server's job.
var (
	ErrAgentOrderTypeNotAllowed = errors.New("the agent can only take takeaway and delivery orders")
	ErrOrderNotOwnedByAgent     = errors.New("the agent can only change takeaway and delivery orders it created")
	// ErrProductNotAvailableToAgent: staff took the product off the agent's menu.
	ErrProductNotAvailableToAgent = errors.New("the agent cannot sell a product that is not available to it")
	// ErrPaymentLinksNotConfigured: an agent order is paid only through Wompi, so none is taken without it.
	ErrPaymentLinksNotConfigured = errors.New("payment links are not configured for this organization")
	// ErrPaymentReviewNotAllowed: only an unpaid, unvoided manual agent order can be marked under review.
	ErrPaymentReviewNotAllowed = errors.New("only an unpaid manual agent order can be marked under review")
)

var (
	ErrOutsideDeliveryZone   = errors.New("the delivery location is outside every active delivery zone")
	ErrDeliveryCloudOnly     = errors.New("deliveries are taken in the cloud")
	ErrDeliveryZoneNotFound  = errors.New("delivery zone not found")
	ErrDeliveryZoneOperation = errors.New("delivery zone operation failed")
)
