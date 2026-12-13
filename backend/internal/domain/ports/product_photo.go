package ports

import (
	"context"

	"laguna-escondida/backend/internal/domain/dto"
)

type PhotoProcessor interface {
	Process(data []byte) (dto.ProductPhotoCopies, error)
}

// ProductPhotoStore is the box's on-disk thumbnail cache, keyed by photo key.
type ProductPhotoStore interface {
	Has(key string) bool
	Path(key string) (string, bool)
	Write(key string, data []byte) error
	Keys() ([]string, error)
	Remove(key string) error
	RemoveTemps() error
}

type SyncProductPhotoClient interface {
	Fetch(ctx context.Context, key string) ([]byte, error)
}

type ProductPhotoKeyLister interface {
	ListLivePhotoKeys(ctx context.Context) ([]string, error)
}
