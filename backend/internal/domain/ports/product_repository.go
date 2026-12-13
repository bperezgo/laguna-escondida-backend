package ports

import (
	"context"
	"time"

	"laguna-escondida/backend/internal/domain/aggregate/product"
	"laguna-escondida/backend/internal/domain/dto"
)

type ProductRepository interface {
	// SetPhotoKey sets or clears (nil) a live product's photo key and bumps updated_at so boxes pull it.
	SetPhotoKey(ctx context.Context, id string, photoKey *string, updatedAt time.Time) error
	HasLivePhotoKey(ctx context.Context, photoKey string) (bool, error)
	Create(ctx context.Context, product *product.Aggregate) error
	CreateMany(ctx context.Context, products []*product.Aggregate) error
	Update(ctx context.Context, id string, product *product.Aggregate) error
	Delete(ctx context.Context, id string) error
	FindAll(ctx context.Context, filter dto.ListProductsRequest) ([]*dto.Product, error)
	FindByID(ctx context.Context, id string) (*dto.Product, error)
	FindByIDs(ctx context.Context, ids []string) ([]*dto.Product, error)
	FindByName(ctx context.Context, name string) (*dto.Product, error)
	FindBySKUs(ctx context.Context, skus []string) ([]*dto.Product, error)
	FindAllCategories(ctx context.Context) ([]string, error)
	CreatePreparationResponsibility(ctx context.Context, productID, area string, priority int) (*dto.ProductPreparationResponsibility, error)
	CreatePreparationResponsibilities(ctx context.Context, responsibilities []*dto.ProductPreparationResponsibility) error
	UpdatePreparationResponsibility(ctx context.Context, id string, area string, priority int) (*dto.ProductPreparationResponsibility, error)
	DeletePreparationResponsibility(ctx context.Context, id string) error
	FindPreparationResponsibilityByID(ctx context.Context, id string) (*dto.ProductPreparationResponsibility, error)
	// FindPreparationResponsibilitiesByProductIDs returns at most one responsibility per product,
	// keyed by product ID. Products without a responsibility are absent from the map.
	FindPreparationResponsibilitiesByProductIDs(ctx context.Context, productIDs []string) (map[string]*dto.ProductPreparationResponsibility, error)
	// FindIDsWithOptionSlots returns the given products that have at least one live option slot.
	FindIDsWithOptionSlots(ctx context.Context, productIDs []string) (map[string]bool, error)
}
