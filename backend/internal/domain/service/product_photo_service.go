package service

import (
	"context"
	"fmt"
	"time"

	"laguna-escondida/backend/internal/domain/aggregate/product"
	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/domain/tenant"
)

// PhotoURLTTL is how long a signed photo URL works; staff screens cache the redirect for less.
const PhotoURLTTL = 15 * time.Minute

type productReader interface {
	GetProductByID(ctx context.Context, id string, user dto.UserDomain) (*dto.Product, error)
}

type ProductPhotoService struct {
	products productReader
	repo     ports.ProductRepository
	storage  ports.StorageClient
	process  ports.PhotoProcessor
	now      func() time.Time
}

func NewProductPhotoService(products productReader, repo ports.ProductRepository, storage ports.StorageClient, process ports.PhotoProcessor) *ProductPhotoService {
	return &ProductPhotoService{products: products, repo: repo, storage: storage, process: process, now: time.Now}
}

func photoObjectKey(orgID, photoKey, name string) string {
	return fmt.Sprintf("%s/products/%s/%s", orgID, photoKey, name)
}

// Upload stores the original and both copies before pointing the product at them, so a
// failed upload never leaves the product referencing missing objects.
func (s *ProductPhotoService) Upload(ctx context.Context, productID string, data []byte, user dto.UserDomain) (*dto.Product, error) {
	if _, err := s.products.GetProductByID(ctx, productID, user); err != nil {
		return nil, err
	}
	orgID, err := tenant.RequireOrg(ctx)
	if err != nil {
		return nil, err
	}
	copies, err := s.process.Process(data)
	if err != nil {
		return nil, err
	}
	key := product.PhotoKeyFromBytes(data)

	originalName, originalType := "original.jpg", "image/jpeg"
	if copies.OriginalType == "image/png" {
		originalName, originalType = "original.png", "image/png"
	}
	objects := []struct {
		name, contentType string
		data              []byte
	}{
		{originalName, originalType, data},
		{"display.jpg", "image/jpeg", copies.Display},
		{"thumb.jpg", "image/jpeg", copies.Thumb},
	}
	for _, o := range objects {
		if err := s.storage.Upload(ctx, photoObjectKey(orgID, key, o.name), o.data, o.contentType); err != nil {
			return nil, fmt.Errorf("upload product photo %s: %w", o.name, err)
		}
	}
	if err := s.repo.SetPhotoKey(ctx, productID, &key, s.now().UTC()); err != nil {
		return nil, err
	}
	return s.products.GetProductByID(ctx, productID, user)
}

func (s *ProductPhotoService) Remove(ctx context.Context, productID string, user dto.UserDomain) error {
	if _, err := s.products.GetProductByID(ctx, productID, user); err != nil {
		return err
	}
	return s.repo.SetPhotoKey(ctx, productID, nil, s.now().UTC())
}

func (s *ProductPhotoService) ThumbURL(ctx context.Context, productID string, user dto.UserDomain) (string, error) {
	return s.presign(ctx, productID, "thumb.jpg", user)
}

func (s *ProductPhotoService) DisplayURL(ctx context.Context, productID string, user dto.UserDomain) (dto.ProductPhotoURL, error) {
	url, err := s.presign(ctx, productID, "display.jpg", user)
	if err != nil {
		return dto.ProductPhotoURL{}, err
	}
	return dto.ProductPhotoURL{URL: url, ExpiresAt: s.now().UTC().Add(PhotoURLTTL).Truncate(time.Second)}, nil
}

func (s *ProductPhotoService) presign(ctx context.Context, productID, name string, user dto.UserDomain) (string, error) {
	p, err := s.products.GetProductByID(ctx, productID, user)
	if err != nil {
		return "", err
	}
	if p.PhotoKey == nil {
		return "", domainError.ErrProductHasNoPhoto
	}
	orgID, err := tenant.RequireOrg(ctx)
	if err != nil {
		return "", err
	}
	url, err := s.storage.GetPresignedURL(ctx, photoObjectKey(orgID, *p.PhotoKey, name), PhotoURLTTL)
	if err != nil {
		return "", fmt.Errorf("presign product photo: %w", err)
	}
	return url, nil
}

// ThumbForNode serves a box only thumbnails its own organization's live products use.
func (s *ProductPhotoService) ThumbForNode(ctx context.Context, photoKey string) ([]byte, error) {
	if !product.ValidPhotoKey(photoKey) {
		return nil, domainError.ErrProductHasNoPhoto
	}
	orgID, err := tenant.RequireOrg(ctx)
	if err != nil {
		return nil, err
	}
	live, err := s.repo.HasLivePhotoKey(ctx, photoKey)
	if err != nil {
		return nil, err
	}
	if !live {
		return nil, domainError.ErrProductHasNoPhoto
	}
	data, err := s.storage.Download(ctx, photoObjectKey(orgID, photoKey, "thumb.jpg"))
	if err != nil {
		return nil, fmt.Errorf("download product thumbnail: %w", err)
	}
	return data, nil
}

// EdgeProductPhotoService serves thumbnails the box has downloaded, so photos show offline.
type EdgeProductPhotoService struct {
	products productReader
	store    ports.ProductPhotoStore
}

func NewEdgeProductPhotoService(products productReader, store ports.ProductPhotoStore) *EdgeProductPhotoService {
	return &EdgeProductPhotoService{products: products, store: store}
}

// Thumb returns the thumbnail's path on the box's disk.
func (s *EdgeProductPhotoService) Thumb(ctx context.Context, productID string, user dto.UserDomain) (string, error) {
	p, err := s.products.GetProductByID(ctx, productID, user)
	if err != nil {
		return "", err
	}
	if p.PhotoKey == nil || !s.store.Has(*p.PhotoKey) {
		return "", domainError.ErrProductHasNoPhoto
	}
	path, ok := s.store.Path(*p.PhotoKey)
	if !ok {
		return "", domainError.ErrProductHasNoPhoto
	}
	return path, nil
}
