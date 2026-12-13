package ports

import (
	"context"
	"encoding/json"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
)

// PendingInvoiceRepository manages the cloud electronic-invoice submission queue.
// Rows arrive either from service-layer calls to Create (for bills paid on this node) or
// from the sync applier (edge bills replicated via outbox). Consecutive and RequestPayload
// start as nil and are filled in by AssignConsecutive before the first submission attempt.
type PendingInvoiceRepository interface {
	// Create persists a new pending invoice row. The caller constructs the DTO (including
	// the ID and initial status) so the repository is a pure persistence adapter.
	Create(ctx context.Context, pendingInvoice *dto.PendingInvoice) error
	// ListDue returns pending rows whose next_attempt_at is null or due, ordered by
	// consecutive ascending (DIAN numbers submitted lowest-first, NULLs first), capped at limit.
	ListDue(ctx context.Context, limit int) ([]*dto.PendingInvoice, error)
	// AssignConsecutive persists the cloud-assigned prefix, consecutive and built request payload.
	// It returns error.ErrConsecutiveAlreadyAssigned when a concurrent cron tick got there first,
	// so the caller can roll back the number it claimed.
	AssignConsecutive(ctx context.Context, id string, prefix string, consecutive int, requestPayload json.RawMessage) error
	// UpdateRequestPayload overwrites the built request payload, leaving the already-assigned
	// consecutive untouched. It is the rebuild path: an operator (or the code) can clear
	// request_payload to force a fresh build from current bill data while preserving the fiscal
	// number, so a stale/broken payload is regenerated without leaving a gap in the sequence.
	UpdateRequestPayload(ctx context.Context, id string, requestPayload json.RawMessage) error
	// FindSubmittedPayloadByBillID returns the request payload of the bill's submitted row, or
	// nil, nil when the bill was never submitted through the queue.
	FindSubmittedPayloadByBillID(ctx context.Context, billID string) (json.RawMessage, error)
	MarkSubmitted(ctx context.Context, id string) error
	// MarkFailed increments attempts and records the error and the next eligible time.
	MarkFailed(ctx context.Context, id string, errMsg string, nextAttemptAt time.Time) error
}
