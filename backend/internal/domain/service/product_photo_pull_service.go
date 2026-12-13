package service

import (
	"context"
	"fmt"
	"log/slog"
	"sort"

	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/ports"
)

// MaxPhotoDownloadsPerRun keeps one run from saturating the shop's uplink during service.
const MaxPhotoDownloadsPerRun = 50

// ProductPhotoPullService keeps the box's thumbnail folder in step with its live products.
type ProductPhotoPullService struct {
	keys   ports.ProductPhotoKeyLister
	client ports.SyncProductPhotoClient
	store  ports.ProductPhotoStore
	logger *slog.Logger
}

func NewProductPhotoPullService(keys ports.ProductPhotoKeyLister, client ports.SyncProductPhotoClient, store ports.ProductPhotoStore, logger *slog.Logger) *ProductPhotoPullService {
	return &ProductPhotoPullService{keys: keys, client: client, store: store, logger: logger}
}

// Pull fails only when it can't list what it should hold; one bad download is retried next run.
func (s *ProductPhotoPullService) Pull(ctx context.Context) (dto.ProductPhotoPullResult, error) {
	var res dto.ProductPhotoPullResult
	if err := s.store.RemoveTemps(); err != nil {
		s.logger.WarnContext(ctx, "Failed to clear product photo temp files", slog.Any("error", err))
	}
	wanted, err := s.keys.ListLivePhotoKeys(ctx)
	if err != nil {
		return res, fmt.Errorf("list live photo keys: %w", err)
	}

	wantedSet := make(map[string]bool, len(wanted))
	missing := []string{}
	for _, k := range wanted {
		wantedSet[k] = true
		if !s.store.Has(k) {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	if len(missing) > MaxPhotoDownloadsPerRun {
		missing = missing[:MaxPhotoDownloadsPerRun]
	}
	for _, k := range missing {
		data, fetchErr := s.client.Fetch(ctx, k)
		if fetchErr == nil {
			fetchErr = s.store.Write(k, data)
		}
		if fetchErr != nil {
			res.Failed++
			s.logger.WarnContext(ctx, "Product photo download failed", slog.String("photo_key", k), slog.Any("error", fetchErr))
			continue
		}
		res.Downloaded++
	}

	onDisk, err := s.store.Keys()
	if err != nil {
		return res, fmt.Errorf("list downloaded photos: %w", err)
	}
	for _, k := range onDisk {
		if wantedSet[k] {
			continue
		}
		if err := s.store.Remove(k); err != nil {
			s.logger.WarnContext(ctx, "Failed to remove unused product photo", slog.String("photo_key", k), slog.Any("error", err))
			continue
		}
		res.Removed++
	}
	return res, nil
}
