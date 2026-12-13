package ports

import (
	"context"

	"laguna-escondida/backend/internal/domain/dto"
)

type InvoiceNoteRepository interface {
	// FindByID returns nil, nil when the organization has no such note.
	FindByID(ctx context.Context, id string) (*dto.InvoiceNote, error)
	// GetInvoiceForNotes returns the invoice header (no lines) and its ledger. It returns
	// ErrInvoiceNotFound only when the organization has no such bill; a bill without a tascode
	// comes back with Tascode "".
	GetInvoiceForNotes(ctx context.Context, billID string) (*dto.InvoiceForNotes, *dto.InvoiceNoteLedger, error)
	// CreateLocked locks the bill, runs guard against its ledger, stores the note as pending,
	// calls issue and records the provider's answer, all in one transaction. An error from
	// guard or issue stores nothing.
	CreateLocked(
		ctx context.Context,
		note *dto.InvoiceNote,
		guard func(bill *dto.InvoiceForNotes, ledger *dto.InvoiceNoteLedger) error,
		issue func(ctx context.Context) (*dto.IssuedInvoiceNote, error),
	) error
	List(ctx context.Context, filter dto.InvoiceNoteFilter) (*dto.InvoiceNoteListResponse, error)
	// ListPending returns the oldest pending notes first.
	ListPending(ctx context.Context, limit int) ([]*dto.InvoiceNote, error)
	MarkAccepted(ctx context.Context, id, documentURL string) error
	MarkRejected(ctx context.Context, id, message string) error
	UpdateStoragePaths(ctx context.Context, id, pdfPath, xmlPath string) error
}
