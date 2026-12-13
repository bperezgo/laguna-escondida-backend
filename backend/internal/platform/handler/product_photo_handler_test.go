package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports/mocks"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/domain/tenant"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const photoHandlerOrg = "org-1"

type stubProductReader struct{ products map[string]*dto.Product }

func (s stubProductReader) GetProductByID(_ context.Context, id string, _ dto.UserDomain) (*dto.Product, error) {
	p, ok := s.products[id]
	if !ok {
		return nil, domainError.ErrProductNotFound
	}
	copied := *p
	return &copied, nil
}

type photoHandlerRig struct {
	router    *gin.Engine
	repo      *mocks.MockProductRepository
	storage   *mocks.MockStorageClient
	processor *mocks.MockPhotoProcessor
}

func newPhotoHandlerRig(t *testing.T, products ...*dto.Product) *photoHandlerRig {
	gin.SetMode(gin.TestMode)
	reader := stubProductReader{products: map[string]*dto.Product{}}
	for _, p := range products {
		reader.products[p.ID] = p
	}
	r := &photoHandlerRig{
		router:    gin.New(),
		repo:      mocks.NewMockProductRepository(t),
		storage:   mocks.NewMockStorageClient(t),
		processor: mocks.NewMockPhotoProcessor(t),
	}
	h := NewCloudProductPhotoHandler(service.NewProductPhotoService(reader, r.repo, r.storage, r.processor))
	asStaff := func(c *gin.Context) {
		c.Set("user_id", "u1")
		c.Request = c.Request.WithContext(tenant.WithOrg(c.Request.Context(), photoHandlerOrg))
	}
	r.router.POST("/api/products/:id/photo", asStaff, h.UploadHandler)
	r.router.GET("/api/products/:id/photo", asStaff, h.RedirectThumbHandler)
	r.router.GET("/api/products/:id/photo-url", asStaff, h.PhotoURLHandler)
	r.router.GET("/api/sync/product-photos/:photo_key", asStaff, h.NodeThumbHandler)
	return r
}

func multipartPhoto(t *testing.T, field string, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile(field, "photo.jpg")
	require.NoError(t, err)
	_, err = part.Write(data)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return &body, w.FormDataContentType()
}

func (r *photoHandlerRig) do(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.router.ServeHTTP(rec, req)
	return rec
}

func (r *photoHandlerRig) upload(t *testing.T, field string, data []byte) *httptest.ResponseRecorder {
	body, contentType := multipartPhoto(t, field, data)
	req := httptest.NewRequest(http.MethodPost, "/api/products/p1/photo", body)
	req.Header.Set("Content-Type", contentType)
	return r.do(req)
}

func withPhoto(key string) *dto.Product {
	return &dto.Product{ID: "p1", Name: "Bandeja", AvailableToAgent: true, PhotoKey: &key}
}

func TestProductPhotoHandler_Upload_TooLargeIs413(t *testing.T) {
	r := newPhotoHandlerRig(t, &dto.Product{ID: "p1"})

	rec := r.upload(t, "photo", make([]byte, 6*1024*1024))

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	assert.JSONEq(t, `{"error":"The photo is larger than 5 MB","code":"PHOTO_TOO_LARGE"}`, rec.Body.String())
}

func TestProductPhotoHandler_Upload_MissingFieldIs400(t *testing.T) {
	r := newPhotoHandlerRig(t, &dto.Product{ID: "p1"})

	rec := r.upload(t, "other", []byte("x"))

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.JSONEq(t, `{"error":"photo is required"}`, rec.Body.String())
}

func TestProductPhotoHandler_Upload_MapsErrors(t *testing.T) {
	cases := []struct {
		err    error
		status int
		body   string
	}{
		{domainError.ErrPhotoTooLarge, 413, `{"error":"The photo is larger than 5 MB","code":"PHOTO_TOO_LARGE"}`},
		{domainError.ErrPhotoUnsupportedType, 415, `{"error":"The photo must be a JPEG or PNG image","code":"PHOTO_UNSUPPORTED_TYPE"}`},
		{domainError.ErrPhotoUnreadable, 422, `{"error":"The photo could not be read","code":"PHOTO_UNREADABLE"}`},
		{domainError.ErrPhotoDimensionsTooLarge, 422, `{"error":"The photo is larger than 8000 pixels on a side or 40 megapixels","code":"PHOTO_DIMENSIONS_TOO_LARGE"}`},
	}
	for _, tc := range cases {
		t.Run(tc.err.Error(), func(t *testing.T) {
			r := newPhotoHandlerRig(t, &dto.Product{ID: "p1"})
			r.processor.EXPECT().Process([]byte("bytes")).Return(dto.ProductPhotoCopies{}, tc.err)

			rec := r.upload(t, "photo", []byte("bytes"))

			assert.Equal(t, tc.status, rec.Code)
			assert.JSONEq(t, tc.body, rec.Body.String())
		})
	}
}

func TestProductPhotoHandler_Upload_UnknownProductIs404(t *testing.T) {
	r := newPhotoHandlerRig(t)

	rec := r.upload(t, "photo", []byte("bytes"))

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.JSONEq(t, `{"error":"Product not found"}`, rec.Body.String())
}

func TestProductPhotoHandler_RedirectThumb_302WithCache(t *testing.T) {
	r := newPhotoHandlerRig(t, withPhoto("abc"))
	r.storage.EXPECT().GetPresignedURL(mock.Anything, photoHandlerOrg+"/products/abc/thumb.jpg", 15*time.Minute).
		Return("https://bucket.s3.amazonaws.com/t?sig", nil)

	rec := r.do(httptest.NewRequest(http.MethodGet, "/api/products/p1/photo", nil))

	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "https://bucket.s3.amazonaws.com/t?sig", rec.Header().Get("Location"))
	assert.Equal(t, "private, max-age=600", rec.Header().Get("Cache-Control"))
}

func TestProductPhotoHandler_RedirectThumb_NoPhotoIs404(t *testing.T) {
	r := newPhotoHandlerRig(t, &dto.Product{ID: "p1"})

	rec := r.do(httptest.NewRequest(http.MethodGet, "/api/products/p1/photo", nil))

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.JSONEq(t, `{"error":"Product has no photo","code":"PRODUCT_HAS_NO_PHOTO"}`, rec.Body.String())
}

func TestProductPhotoHandler_PhotoURL_ReturnsURLAndExpiry(t *testing.T) {
	r := newPhotoHandlerRig(t, withPhoto("abc"))
	r.storage.EXPECT().GetPresignedURL(mock.Anything, photoHandlerOrg+"/products/abc/display.jpg", 15*time.Minute).
		Return("https://bucket.s3.amazonaws.com/d?sig", nil)

	rec := r.do(httptest.NewRequest(http.MethodGet, "/api/products/p1/photo-url", nil))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var got dto.ProductPhotoURL
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	assert.Equal(t, "https://bucket.s3.amazonaws.com/d?sig", got.URL)
	assert.WithinDuration(t, time.Now().Add(15*time.Minute), got.ExpiresAt, 5*time.Second)
}

func TestProductPhotoHandler_NodeThumb_UniformNotFound(t *testing.T) {
	r := newPhotoHandlerRig(t)
	key := strings.Repeat("a", 64)
	r.repo.EXPECT().HasLivePhotoKey(mock.Anything, key).Return(false, nil)

	for _, k := range []string{key, "not-a-key"} {
		rec := r.do(httptest.NewRequest(http.MethodGet, "/api/sync/product-photos/"+k, nil))

		assert.Equal(t, http.StatusNotFound, rec.Code, k)
		assert.JSONEq(t, `{"error":"photo not found"}`, rec.Body.String(), k)
	}
}

func TestProductPhotoHandler_NodeThumb_ServesJPEG(t *testing.T) {
	r := newPhotoHandlerRig(t)
	key := strings.Repeat("a", 64)
	r.repo.EXPECT().HasLivePhotoKey(mock.Anything, key).Return(true, nil)
	r.storage.EXPECT().Download(mock.Anything, photoHandlerOrg+"/products/"+key+"/thumb.jpg").Return([]byte{0xFF, 0xD8, 0xFF}, nil)

	rec := r.do(httptest.NewRequest(http.MethodGet, "/api/sync/product-photos/"+key, nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "image/jpeg", rec.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, []byte{0xFF, 0xD8, 0xFF}, rec.Body.Bytes())
}
