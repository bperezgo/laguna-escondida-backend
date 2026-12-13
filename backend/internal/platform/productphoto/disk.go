package productphoto

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"laguna-escondida/backend/internal/domain/aggregate/product"
)

const fileSuffix = ".jpg"

// DiskStore is the box's thumbnail cache. Every method validates the key before joining it to
// the folder, so a key from the cloud can never name a path outside it.
type DiskStore struct{ dir string }

func NewDiskStore(dir string) (*DiskStore, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create product photo folder: %w", err)
	}
	return &DiskStore{dir: dir}, nil
}

// DirFor is <root>\product-photos for a binary run from <root>\artifacts\edge-node\, next to <root>\state.
func DirFor(executable string) string {
	return filepath.Join(filepath.Dir(executable), "..", "..", "product-photos")
}

func (d *DiskStore) Path(key string) (string, bool) {
	if !product.ValidPhotoKey(key) {
		return "", false
	}
	return filepath.Join(d.dir, key+fileSuffix), true
}

func (d *DiskStore) Has(key string) bool {
	path, ok := d.Path(key)
	if !ok {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// Write goes through a temp file and a rename, so a reader never sees a half-written thumbnail.
func (d *DiskStore) Write(key string, data []byte) error {
	path, ok := d.Path(key)
	if !ok {
		return fmt.Errorf("invalid photo key %q", key)
	}
	tmp, err := os.CreateTemp(d.dir, key+"-*.tmp")
	if err != nil {
		return fmt.Errorf("create photo temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("write photo temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close photo temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("move photo into place: %w", err)
	}
	return nil
}

func (d *DiskStore) Keys() ([]string, error) {
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		return nil, fmt.Errorf("list product photos: %w", err)
	}
	keys := []string{}
	for _, e := range entries {
		key, ok := strings.CutSuffix(e.Name(), fileSuffix)
		if ok && e.Type().IsRegular() && product.ValidPhotoKey(key) {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

func (d *DiskStore) Remove(key string) error {
	path, ok := d.Path(key)
	if !ok {
		return fmt.Errorf("invalid photo key %q", key)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove product photo: %w", err)
	}
	return nil
}

// RemoveTemps deletes temp files a crash left mid-write.
func (d *DiskStore) RemoveTemps() error {
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		return fmt.Errorf("list product photos: %w", err)
	}
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".tmp") {
			if err := os.Remove(filepath.Join(d.dir, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove photo temp file: %w", err)
			}
		}
	}
	return nil
}
