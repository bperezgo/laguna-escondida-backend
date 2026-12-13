package handler

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"laguna-escondida/backend/internal/domain/dto"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/platform/productphoto"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func edgePhotoRouter(t *testing.T, store *productphoto.DiskStore, products ...*dto.Product) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	reader := stubProductReader{products: map[string]*dto.Product{}}
	for _, p := range products {
		reader.products[p.ID] = p
	}
	h := NewEdgeProductPhotoHandler(service.NewEdgeProductPhotoService(reader, store))
	router := gin.New()
	router.GET("/api/products/:id/photo", func(c *gin.Context) { c.Set("user_id", "u1") }, h.ServeEdgeThumbHandler)
	return router
}

func newEdgeStore(t *testing.T) *productphoto.DiskStore {
	t.Helper()
	store, err := productphoto.NewDiskStore(filepath.Join(t.TempDir(), "product-photos"))
	require.NoError(t, err)
	return store
}

func TestProductPhotoHandler_ServeEdgeThumb_ServesFile(t *testing.T) {
	store := newEdgeStore(t)
	key := strings.Repeat("a", 64)
	require.NoError(t, store.Write(key, []byte{0xFF, 0xD8, 0xFF, 0xE0}))
	router := edgePhotoRouter(t, store, withPhoto(key))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products/p1/photo", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "image/jpeg", rec.Header().Get("Content-Type"))
	assert.Equal(t, "private, max-age=31536000, immutable", rec.Header().Get("Cache-Control"))
	assert.Equal(t, []byte{0xFF, 0xD8, 0xFF, 0xE0}, rec.Body.Bytes())
}

func TestProductPhotoHandler_ServeEdgeThumb_NotDownloadedIs404(t *testing.T) {
	router := edgePhotoRouter(t, newEdgeStore(t), withPhoto(strings.Repeat("a", 64)))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products/p1/photo", nil))

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.JSONEq(t, `{"error":"Product has no photo","code":"PRODUCT_HAS_NO_PHOTO"}`, rec.Body.String())
}

func TestProductPhotoHandler_ServeEdgeThumb_NoPhotoIs404(t *testing.T) {
	router := edgePhotoRouter(t, newEdgeStore(t), &dto.Product{ID: "p1"})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products/p1/photo", nil))

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.JSONEq(t, `{"error":"Product has no photo","code":"PRODUCT_HAS_NO_PHOTO"}`, rec.Body.String())
}
