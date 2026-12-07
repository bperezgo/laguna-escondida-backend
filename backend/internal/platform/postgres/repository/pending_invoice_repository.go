package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/platform/postgres"

	"gorm.io/gorm"
)

// pendingInvoiceModel maps the pending_invoices queue. Rows are created by
// BillRepository.Create and drained by the cloud submission service.
// Consecutive and RequestPayload are NULL until the cloud cron assigns them
// right before the first submission attempt.
type pendingInvoiceModel struct {
	postgres.TenantOwned
	ID             string     `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	BillID         string     `gorm:"column:bill_id"`
	PaymentCode    string     `gorm:"column:payment_code"`
	Prefix         string     `gorm:"column:prefix"`
	Consecutive    *int       `gorm:"column:consecutive"`
	RequestPayload *string    `gorm:"column:request_payload;type:jsonb"`
	Status         string     `gorm:"column:status"`
	Attempts       int        `gorm:"column:attempts"`
	LastAttemptAt  *time.Time `gorm:"column:last_attempt_at"`
	NextAttemptAt  *time.Time `gorm:"column:next_attempt_at"`
	LastError      *string    `gorm:"column:last_error"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at"`
}

func (pendingInvoiceModel) TableName() string {
	return "pending_invoices"
}

type PendingInvoiceRepository struct {
	db *gorm.DB
}

func NewPendingInvoiceRepository(db *gorm.DB) ports.PendingInvoiceRepository {
	return &PendingInvoiceRepository{db: db}
}

// Create persists a new pending invoice row exactly as the caller constructed it.
func (r *PendingInvoiceRepository) Create(ctx context.Context, p *dto.PendingInvoice) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	m := &pendingInvoiceModel{
		ID:          p.ID,
		BillID:      p.BillID,
		PaymentCode: string(p.PaymentCode),
		Status:      string(p.Status),
	}
	return db.Create(m).Error
}

// ListDue returns due pending submissions ordered by consecutive ascending (NULLS FIRST),
// so unassigned rows are processed before already-assigned ones, and submitted numbers are
// issued in sequence. A row is due when it has never been attempted (next_attempt_at IS NULL)
// or its backoff timer has elapsed.
func (r *PendingInvoiceRepository) ListDue(ctx context.Context, limit int) ([]*dto.PendingInvoice, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}

	var models []pendingInvoiceModel
	if err := db.
		Where("status = ? AND (next_attempt_at IS NULL OR next_attempt_at <= ?)",
			string(dto.PendingInvoiceStatusPending), time.Now()).
		Order("consecutive ASC NULLS FIRST").
		Limit(limit).
		Find(&models).Error; err != nil {
		return nil, fmt.Errorf("query due pending invoices: %w", err)
	}

	pendings := make([]*dto.PendingInvoice, len(models))
	for i := range models {
		pendings[i] = toPendingInvoice(&models[i])
	}
	return pendings, nil
}

// AssignConsecutive stores the cloud-assigned prefix, consecutive and built request payload.
// The WHERE consecutive IS NULL guard keeps concurrent cron ticks from double-assigning; the
// loser gets ErrConsecutiveAlreadyAssigned so it can roll back the number it claimed.
func (r *PendingInvoiceRepository) AssignConsecutive(ctx context.Context, id string, prefix string, consecutive int, requestPayload json.RawMessage) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	payload := string(requestPayload)
	res := db.Model(&pendingInvoiceModel{}).
		Where("id = ? AND consecutive IS NULL", id).
		Updates(map[string]any{
			"prefix":          prefix,
			"consecutive":     consecutive,
			"request_payload": payload,
			"updated_at":      time.Now(),
		})
	if res.Error != nil {
		return fmt.Errorf("assign consecutive to pending invoice: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return domainError.ErrConsecutiveAlreadyAssigned
	}
	return nil
}

// UpdateRequestPayload overwrites request_payload for a row while leaving its consecutive
// untouched. Used to rebuild a stale/broken payload (e.g. after an operator sets
// request_payload = NULL) so the invoice re-submits with the SAME fiscal number — no gap.
func (r *PendingInvoiceRepository) UpdateRequestPayload(ctx context.Context, id string, requestPayload json.RawMessage) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	payload := string(requestPayload)
	if err := db.Model(&pendingInvoiceModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"request_payload": payload,
			"updated_at":      time.Now(),
		}).Error; err != nil {
		return fmt.Errorf("update pending invoice request payload: %w", err)
	}
	return nil
}

// MarkSubmitted flips a row to submitted after the provider accepts it.
// FindSubmittedPayloadByBillID returns the payload that was actually sent for the bill, or nil, nil
// when the bill never went through the queue (older invoices) or was not submitted yet.
func (r *PendingInvoiceRepository) FindSubmittedPayloadByBillID(ctx context.Context, billID string) (json.RawMessage, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	var model pendingInvoiceModel
	err = db.Where("bill_id = ? AND status = ? AND request_payload IS NOT NULL", billID, string(dto.PendingInvoiceStatusSubmitted)).
		Order("created_at DESC").
		Take(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find submitted payload: %w", err)
	}
	return json.RawMessage(*model.RequestPayload), nil
}

func (r *PendingInvoiceRepository) MarkSubmitted(ctx context.Context, id string) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}

	now := time.Now()
	if err := db.Model(&pendingInvoiceModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":          string(dto.PendingInvoiceStatusSubmitted),
			"last_attempt_at": now,
			"updated_at":      now,
		}).Error; err != nil {
		return fmt.Errorf("mark pending invoice submitted: %w", err)
	}
	return nil
}

// MarkFailed records a failed attempt: it bumps the attempt counter, stores the error, and
// sets the backoff timer. The row stays pending (never auto-fails on a transient outage), so
// the submitter keeps retrying until the provider answers.
func (r *PendingInvoiceRepository) MarkFailed(ctx context.Context, id string, errMsg string, nextAttemptAt time.Time) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}

	now := time.Now()
	if err := db.Model(&pendingInvoiceModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"attempts":        gorm.Expr("attempts + 1"),
			"last_attempt_at": now,
			"next_attempt_at": nextAttemptAt,
			"last_error":      errMsg,
			"updated_at":      now,
		}).Error; err != nil {
		return fmt.Errorf("mark pending invoice failed: %w", err)
	}
	return nil
}

func toPendingInvoice(m *pendingInvoiceModel) *dto.PendingInvoice {
	var payload json.RawMessage
	if m.RequestPayload != nil {
		payload = json.RawMessage(*m.RequestPayload)
	}
	return &dto.PendingInvoice{
		ID:             m.ID,
		BillID:         m.BillID,
		PaymentCode:    dto.ElectronicInvoicePaymentCode(m.PaymentCode),
		Prefix:         m.Prefix,
		Consecutive:    m.Consecutive,
		RequestPayload: payload,
		Status:         dto.PendingInvoiceStatus(m.Status),
		Attempts:       m.Attempts,
		LastAttemptAt:  m.LastAttemptAt,
		NextAttemptAt:  m.NextAttemptAt,
		LastError:      m.LastError,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
	}
}
