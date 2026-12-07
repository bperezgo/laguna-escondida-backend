package ports

import (
	"context"

	"laguna-escondida/backend/internal/domain/dto"
)

type ElectronicInvoiceClient interface {
	Create(ctx context.Context, req *dto.CreateElectronicInvoiceRequest) (*dto.CreateElectronicInvoiceResponse, error)
	CreateSupportDocument(ctx context.Context, req *dto.CreateSupportDocumentRequest) (*dto.CreateSupportDocumentResponse, error)
	CreateCreditNote(ctx context.Context, req *dto.CreateInvoiceNoteProviderRequest) (*dto.IssuedInvoiceNote, error)
	CreateDebitNote(ctx context.Context, req *dto.CreateInvoiceNoteProviderRequest) (*dto.IssuedInvoiceNote, error)
	VoidInvoice(ctx context.Context, req *dto.VoidInvoiceProviderRequest) (*dto.IssuedInvoiceNote, error)
	Get(ctx context.Context, tascode string) (*dto.VerifyInvoiceStatusResponse, error)
}
