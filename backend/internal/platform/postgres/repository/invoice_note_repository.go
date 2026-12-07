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

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const voidDiscrepancyCode = 2

type invoiceNoteModel struct {
	postgres.TenantOwned
	ID              string          `gorm:"type:uuid;primaryKey"`
	BillID          string          `gorm:"type:uuid;not null"`
	Kind            string          `gorm:"type:varchar(8);not null"`
	DiscrepancyCode *int            `gorm:"column:discrepancy_code"`
	Reason          string          `gorm:"type:text;not null"`
	Prefix          string          `gorm:"type:varchar(16);not null"`
	Lines           string          `gorm:"type:jsonb;not null"`
	TotalAmount     decimal.Decimal `gorm:"type:numeric(19,4);not null;column:total_amount"`
	TaxAmount       decimal.Decimal `gorm:"type:numeric(19,4);not null;column:tax_amount"`
	PayAmount       decimal.Decimal `gorm:"type:numeric(19,4);not null;column:pay_amount"`
	Status          string          `gorm:"type:varchar(16);not null"`
	Tascode         *string         `gorm:"type:varchar(255)"`
	DocumentNumber  *string         `gorm:"type:varchar(64);column:document_number"`
	CUDE            *string         `gorm:"type:varchar(255);column:cude"`
	ProviderMessage *string         `gorm:"type:text;column:provider_message"`
	DocumentURL     *string         `gorm:"type:text;column:document_url"`
	PDFStoragePath  *string         `gorm:"type:text;column:pdf_storage_path"`
	XMLStoragePath  *string         `gorm:"type:text;column:xml_storage_path"`
	CreatedBy       string          `gorm:"type:uuid;not null;column:created_by"`
	CreatedAt       time.Time       `gorm:"type:timestamptz;not null"`
	UpdatedAt       time.Time       `gorm:"type:timestamptz;not null"`
}

func (invoiceNoteModel) TableName() string {
	return "invoice_notes"
}

type InvoiceNoteRepository struct {
	db *gorm.DB
}

func NewInvoiceNoteRepository(db *gorm.DB) ports.InvoiceNoteRepository {
	return &InvoiceNoteRepository{db: db}
}

func (r *InvoiceNoteRepository) FindByID(ctx context.Context, id string) (*dto.InvoiceNote, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	var model invoiceNoteModel
	err = db.Where("id = ?", id).Take(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find invoice note: %w", err)
	}
	return invoiceNoteToDTO(&model)
}

func (r *InvoiceNoteRepository) GetInvoiceForNotes(ctx context.Context, billID string) (*dto.InvoiceForNotes, *dto.InvoiceNoteLedger, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, nil, err
	}
	bill, err := findBillForNotes(db, billID, false)
	if err != nil {
		return nil, nil, err
	}
	ledger, err := loadNoteLedger(db, billID)
	if err != nil {
		return nil, nil, err
	}
	applyLedger(bill, ledger)
	return bill, ledger, nil
}

// CreateLocked holds the bill's row lock from the ledger read to the commit, so two notes on
// one invoice cannot both pass the guard. The provider call sits inside on purpose: nothing
// is stored unless the provider accepted the note.
func (r *InvoiceNoteRepository) CreateLocked(
	ctx context.Context,
	note *dto.InvoiceNote,
	guard func(bill *dto.InvoiceForNotes, ledger *dto.InvoiceNoteLedger) error,
	issue func(ctx context.Context) (*dto.IssuedInvoiceNote, error),
) error {
	return postgres.TenantTx(ctx, r.db, func(tx *gorm.DB) error {
		bill, err := findBillForNotes(tx, note.BillID, true)
		if err != nil {
			return err
		}
		ledger, err := loadNoteLedger(tx, note.BillID)
		if err != nil {
			return err
		}
		applyLedger(bill, ledger)
		if err = guard(bill, ledger); err != nil {
			return err
		}

		model, err := invoiceNoteToModel(note)
		if err != nil {
			return err
		}
		if err = tx.Create(model).Error; err != nil {
			return fmt.Errorf("insert invoice note: %w", err)
		}

		issued, err := issue(ctx)
		if err != nil {
			return err
		}

		if err = tx.Model(&invoiceNoteModel{}).Where("id = ?", note.ID).Updates(map[string]any{
			"tascode":         issued.Tascode,
			"document_number": issued.DocumentNumber,
			"cude":            issued.CUDE,
		}).Error; err != nil {
			return fmt.Errorf("record issued invoice note: %w", err)
		}

		note.Status = dto.InvoiceNoteStatusPending
		note.Tascode = issued.Tascode
		note.DocumentNumber = issued.DocumentNumber
		note.CUDE = issued.CUDE
		note.CreatedAt = model.CreatedAt
		note.UpdatedAt = model.UpdatedAt
		return nil
	})
}

func (r *InvoiceNoteRepository) List(ctx context.Context, filter dto.InvoiceNoteFilter) (*dto.InvoiceNoteListResponse, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	query := db.Model(&invoiceNoteModel{})
	if filter.BillID != "" {
		query = query.Where("bill_id = ?", filter.BillID)
	}

	var total int64
	if err = query.Count(&total).Error; err != nil {
		return nil, fmt.Errorf("count invoice notes: %w", err)
	}

	var models []invoiceNoteModel
	if err = query.Order("created_at DESC").
		Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Find(&models).Error; err != nil {
		return nil, fmt.Errorf("list invoice notes: %w", err)
	}

	items := make([]dto.InvoiceNote, 0, len(models))
	for i := range models {
		item, convErr := invoiceNoteToDTO(&models[i])
		if convErr != nil {
			return nil, convErr
		}
		items = append(items, *item)
	}
	return &dto.InvoiceNoteListResponse{Items: items, TotalCount: total, Page: filter.Page, PageSize: filter.PageSize}, nil
}

func (r *InvoiceNoteRepository) ListPending(ctx context.Context, limit int) ([]*dto.InvoiceNote, error) {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return nil, err
	}
	var models []invoiceNoteModel
	if err = db.Where("status = ?", string(dto.InvoiceNoteStatusPending)).
		Order("created_at ASC").
		Limit(limit).
		Find(&models).Error; err != nil {
		return nil, fmt.Errorf("list pending invoice notes: %w", err)
	}
	notes := make([]*dto.InvoiceNote, 0, len(models))
	for i := range models {
		note, convErr := invoiceNoteToDTO(&models[i])
		if convErr != nil {
			return nil, convErr
		}
		notes = append(notes, note)
	}
	return notes, nil
}

func (r *InvoiceNoteRepository) MarkAccepted(ctx context.Context, id, documentURL string) error {
	return r.updatePending(ctx, id, map[string]any{
		"status":       string(dto.InvoiceNoteStatusAccepted),
		"document_url": documentURL,
	})
}

func (r *InvoiceNoteRepository) MarkRejected(ctx context.Context, id, message string) error {
	return r.updatePending(ctx, id, map[string]any{
		"status":           string(dto.InvoiceNoteStatusRejected),
		"provider_message": message,
	})
}

func (r *InvoiceNoteRepository) UpdateStoragePaths(ctx context.Context, id, pdfPath, xmlPath string) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	if err = db.Model(&invoiceNoteModel{}).Where("id = ?", id).Updates(map[string]any{
		"pdf_storage_path": pdfPath,
		"xml_storage_path": xmlPath,
		"updated_at":       time.Now(),
	}).Error; err != nil {
		return fmt.Errorf("update invoice note storage paths: %w", err)
	}
	return nil
}

func (r *InvoiceNoteRepository) updatePending(ctx context.Context, id string, values map[string]any) error {
	db, err := postgres.TenantDB(ctx, r.db)
	if err != nil {
		return err
	}
	values["updated_at"] = time.Now()
	if err = db.Model(&invoiceNoteModel{}).
		Where("id = ? AND status = ?", id, string(dto.InvoiceNoteStatusPending)).
		Updates(values).Error; err != nil {
		return fmt.Errorf("update invoice note: %w", err)
	}
	return nil
}

func findBillForNotes(db *gorm.DB, billID string, lock bool) (*dto.InvoiceForNotes, error) {
	query := db.Model(&billModel{}).Select("id", "tascode", "cufe", "pay_amount")
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var bill billModel
	err := query.Where("id = ? AND deleted_at IS NULL", billID).Take(&bill).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domainError.ErrInvoiceNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find invoice for notes: %w", err)
	}
	out := &dto.InvoiceForNotes{BillID: bill.ID, PayAmount: bill.PayAmount, Lines: []dto.InvoiceLineForNotes{}}
	if bill.Tascode != nil {
		out.Tascode = *bill.Tascode
	}
	if bill.CUFE != nil {
		out.CUFE = *bill.CUFE
	}
	return out, nil
}

// loadNoteLedger adds up the invoice's notes that were not rejected (design D4, D12).
func loadNoteLedger(db *gorm.DB, billID string) (*dto.InvoiceNoteLedger, error) {
	var models []invoiceNoteModel
	if err := db.Model(&invoiceNoteModel{}).
		Select("kind", "discrepancy_code", "pay_amount", "lines").
		Where("bill_id = ? AND status <> ?", billID, string(dto.InvoiceNoteStatusRejected)).
		Find(&models).Error; err != nil {
		return nil, fmt.Errorf("load invoice note ledger: %w", err)
	}

	ledger := &dto.InvoiceNoteLedger{CreditedAmount: decimal.Zero, CreditedQuantity: map[int]int{}}
	for i := range models {
		m := &models[i]
		switch dto.InvoiceNoteKind(m.Kind) {
		case dto.InvoiceNoteKindVoid:
			ledger.CreditedAmount = ledger.CreditedAmount.Add(m.PayAmount)
			ledger.Voided = true
		case dto.InvoiceNoteKindCredit:
			ledger.CreditedAmount = ledger.CreditedAmount.Add(m.PayAmount)
			if m.DiscrepancyCode != nil && *m.DiscrepancyCode == voidDiscrepancyCode {
				ledger.Voided = true
			}
			var lines []dto.InvoiceNoteLine
			if err := json.Unmarshal([]byte(m.Lines), &lines); err != nil {
				return nil, fmt.Errorf("decode invoice note lines: %w", err)
			}
			for _, line := range lines {
				if line.SourceLine != nil {
					ledger.CreditedQuantity[*line.SourceLine] += line.Quantity
				}
			}
		}
	}
	return ledger, nil
}

func applyLedger(bill *dto.InvoiceForNotes, ledger *dto.InvoiceNoteLedger) {
	bill.CreditedAmount = ledger.CreditedAmount
	bill.RemainingCredit = bill.PayAmount.Sub(ledger.CreditedAmount)
	bill.Voided = ledger.Voided
}

func invoiceNoteToModel(note *dto.InvoiceNote) (*invoiceNoteModel, error) {
	lines := note.Lines
	if lines == nil {
		lines = []dto.InvoiceNoteLine{}
	}
	encoded, err := json.Marshal(lines)
	if err != nil {
		return nil, fmt.Errorf("encode invoice note lines: %w", err)
	}
	return &invoiceNoteModel{
		ID:              note.ID,
		BillID:          note.BillID,
		Kind:            string(note.Kind),
		DiscrepancyCode: note.DiscrepancyCode,
		Reason:          note.Reason,
		Prefix:          note.Prefix,
		Lines:           string(encoded),
		TotalAmount:     note.TotalAmount,
		TaxAmount:       note.TaxAmount,
		PayAmount:       note.PayAmount,
		Status:          string(dto.InvoiceNoteStatusPending),
		CreatedBy:       note.CreatedBy,
		CreatedAt:       note.CreatedAt,
	}, nil
}

func invoiceNoteToDTO(m *invoiceNoteModel) (*dto.InvoiceNote, error) {
	lines := []dto.InvoiceNoteLine{}
	if err := json.Unmarshal([]byte(m.Lines), &lines); err != nil {
		return nil, fmt.Errorf("decode invoice note lines: %w", err)
	}
	return &dto.InvoiceNote{
		ID:              m.ID,
		BillID:          m.BillID,
		Kind:            dto.InvoiceNoteKind(m.Kind),
		DiscrepancyCode: m.DiscrepancyCode,
		Reason:          m.Reason,
		Prefix:          m.Prefix,
		Status:          dto.InvoiceNoteStatus(m.Status),
		DocumentNumber:  deref(m.DocumentNumber),
		CUDE:            deref(m.CUDE),
		Tascode:         deref(m.Tascode),
		TotalAmount:     m.TotalAmount,
		TaxAmount:       m.TaxAmount,
		PayAmount:       m.PayAmount,
		Lines:           lines,
		DocumentURL:     m.DocumentURL,
		ProviderMessage: m.ProviderMessage,
		PDFStoragePath:  m.PDFStoragePath,
		XMLStoragePath:  m.XMLStoragePath,
		CreatedBy:       m.CreatedBy,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
	}, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
