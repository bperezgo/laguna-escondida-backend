package productphoto_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"laguna-escondida/backend/internal/platform/productphoto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var diskKey = strings.Repeat("a", 64)

func newDisk(t *testing.T) (*productphoto.DiskStore, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "product-photos")
	store, err := productphoto.NewDiskStore(dir)
	require.NoError(t, err)
	return store, dir
}

func TestDiskStore_WriteThenHasAndPath(t *testing.T) {
	store, dir := newDisk(t)
	assert.False(t, store.Has(diskKey))

	require.NoError(t, store.Write(diskKey, []byte("jpeg")))

	assert.True(t, store.Has(diskKey))
	path, ok := store.Path(diskKey)
	require.True(t, ok)
	assert.Equal(t, filepath.Join(dir, diskKey+".jpg"), path)
	data, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	assert.Equal(t, []byte("jpeg"), data)
}

func TestDiskStore_RejectsInvalidKeys(t *testing.T) {
	store, dir := newDisk(t)

	_, ok := store.Path("../x")
	assert.False(t, ok)
	assert.Error(t, store.Write("../x", []byte("jpeg")))
	assert.False(t, store.Has("../x"))

	_, err := os.Stat(filepath.Join(filepath.Dir(dir), "x.jpg"))
	assert.True(t, os.IsNotExist(err), "nothing written outside the folder")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestDiskStore_KeysListsOnlyPhotoFiles(t *testing.T) {
	store, dir := newDisk(t)
	require.NoError(t, store.Write(diskKey, []byte("jpeg")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "x.tmp"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0o600))

	keys, err := store.Keys()

	require.NoError(t, err)
	assert.Equal(t, []string{diskKey}, keys)
}

func TestDiskStore_RemoveTemps(t *testing.T) {
	store, dir := newDisk(t)
	require.NoError(t, store.Write(diskKey, []byte("jpeg")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, diskKey+"-123.tmp"), nil, 0o600))

	require.NoError(t, store.RemoveTemps())

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, diskKey+".jpg", entries[0].Name())
}

func TestDiskStore_Remove(t *testing.T) {
	store, _ := newDisk(t)
	require.NoError(t, store.Write(diskKey, []byte("jpeg")))

	require.NoError(t, store.Remove(diskKey))

	assert.False(t, store.Has(diskKey))
}

func TestDirFor_IsRootProductPhotos(t *testing.T) {
	got := productphoto.DirFor("C:/kuentapos/artifacts/edge-node/edge-node.exe")

	assert.Equal(t, filepath.Clean("C:/kuentapos/product-photos"), filepath.Clean(got))
}
