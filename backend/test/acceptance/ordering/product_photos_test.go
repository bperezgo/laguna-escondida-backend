package ordering

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"strings"
	"testing"
	"time"

	"laguna-escondida/backend/internal/domain/ports/mocks"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func setPhotoKey(t *testing.T, productID, key string) {
	t.Helper()
	require.NoError(t, cloudDB.Exec("UPDATE products SET photo_key = ? WHERE id = ?", key, productID).Error)
}

func TestProductPhotos_ListReportsNullPhotoKey(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()

	resp := c.withKey(r.managerKey, http.MethodGet, "/api/products", nil)
	require.Equal(t, http.StatusOK, resp.status, string(resp.body))
	var list struct {
		Products []map[string]json.RawMessage `json:"products"`
	}
	resp.decode(t, &list)

	var found bool
	for _, p := range list.Products {
		var id string
		require.NoError(t, json.Unmarshal(p["id"], &id))
		if id != r.productID {
			continue
		}
		found = true
		raw, ok := p["photo_key"]
		require.True(t, ok, "photo_key is present")
		assert.Equal(t, "null", string(raw))
	}
	assert.True(t, found)
}

func TestProductPhotos_UpdateKeepsPhotoKey(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	key := strings.Repeat("e", 64)
	setPhotoKey(t, r.productID, key)

	put := c.withKey(r.managerKey, http.MethodPut, "/api/products/"+r.productID, map[string]any{
		"name": "Mojarra frita", "category": "platos", "product_type": "SELLABLE", "unit_of_measure": "unit",
		"vat": "0", "ico": "8", "taxes_format": "percentage", "sku": "SKU-" + r.productID[:8], "total_price_with_taxes": "25000",
		"available_to_agent": true,
	})
	require.Equal(t, http.StatusOK, put.status, string(put.body))
	var updated struct {
		PhotoKey *string `json:"photo_key"`
	}
	put.decode(t, &updated)
	require.NotNil(t, updated.PhotoKey)
	assert.Equal(t, key, *updated.PhotoKey)

	get := c.withKey(r.managerKey, http.MethodGet, "/api/products/"+r.productID, nil)
	require.Equal(t, http.StatusOK, get.status, string(get.body))
	var read struct {
		PhotoKey *string `json:"photo_key"`
	}
	get.decode(t, &read)
	require.NotNil(t, read.PhotoKey)
	assert.Equal(t, key, *read.PhotoKey)
}

func storedPhotoKey(t *testing.T, productID string) *string {
	t.Helper()
	var key *string
	require.NoError(t, cloudDB.Raw("SELECT photo_key FROM products WHERE id = ?", productID).Scan(&key).Error)
	return key
}

func jpegFixture(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for i := range img.Pix {
		img.Pix[i] = shade
	}
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, nil))
	return buf.Bytes()
}

func hexSHA(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// uploadingStorage accepts the three objects of each upload.
func uploadingStorage(t *testing.T) *mocks.MockStorageClient {
	storage := mocks.NewMockStorageClient(t)
	storage.EXPECT().Upload(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	return storage
}

func TestProductPhotos_UploadSetsPhotoKey(t *testing.T) {
	storage := mocks.NewMockStorageClient(t)
	c := newCloudWithStorage(t, storage)
	r := c.newRestaurant()
	photo := jpegFixture(t, 120)
	key := hexSHA(photo)
	prefix := r.orgID + "/products/" + key + "/"
	storage.EXPECT().Upload(mock.Anything, prefix+"original.jpg", photo, "image/jpeg").Return(nil)
	storage.EXPECT().Upload(mock.Anything, prefix+"display.jpg", mock.Anything, "image/jpeg").Return(nil)
	storage.EXPECT().Upload(mock.Anything, prefix+"thumb.jpg", mock.Anything, "image/jpeg").Return(nil)

	resp := c.upload(r.managerKey, r.productID, photo)

	require.Equal(t, http.StatusOK, resp.status, string(resp.body))
	var got struct {
		PhotoKey *string `json:"photo_key"`
	}
	resp.decode(t, &got)
	require.NotNil(t, got.PhotoKey)
	assert.Equal(t, key, *got.PhotoKey)
	assert.Equal(t, key, *storedPhotoKey(t, r.productID))
}

func TestProductPhotos_NewUploadReplacesKey(t *testing.T) {
	c := newCloudWithStorage(t, uploadingStorage(t))
	r := c.newRestaurant()
	first, second := jpegFixture(t, 100), jpegFixture(t, 200)

	require.Equal(t, http.StatusOK, c.upload(r.managerKey, r.productID, first).status)
	resp := c.upload(r.managerKey, r.productID, second)

	require.Equal(t, http.StatusOK, resp.status, string(resp.body))
	assert.Equal(t, hexSHA(second), *storedPhotoKey(t, r.productID))
}

func TestProductPhotos_AgentCannotUpload(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()

	resp := c.upload(r.agentKey, r.productID, jpegFixture(t, 120))

	assert.Equal(t, http.StatusForbidden, resp.status, string(resp.body))
	assert.Nil(t, storedPhotoKey(t, r.productID))
}

func TestProductPhotos_OtherOrganizationIs404(t *testing.T) {
	c := newCloud(t)
	a := c.newRestaurant()
	b := c.newRestaurant()

	resp := c.upload(a.managerKey, b.productID, jpegFixture(t, 120))

	assert.Equal(t, http.StatusNotFound, resp.status, string(resp.body))
	assert.Nil(t, storedPhotoKey(t, b.productID))
}

func TestProductPhotos_DeletedProductIs404(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	require.NoError(t, cloudDB.Exec("UPDATE products SET deleted_at = now() WHERE id = ?", r.productID).Error)

	resp := c.upload(r.managerKey, r.productID, jpegFixture(t, 120))

	assert.Equal(t, http.StatusNotFound, resp.status, string(resp.body))
}

func TestProductPhotos_UnauthenticatedIs401(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()

	resp := c.upload("", r.productID, jpegFixture(t, 120))

	assert.Equal(t, http.StatusUnauthorized, resp.status, string(resp.body))
}

func TestProductPhotos_RemoveClearsKey(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	setPhotoKey(t, r.productID, strings.Repeat("e", 64))

	resp := c.withKey(r.managerKey, http.MethodDelete, "/api/products/"+r.productID+"/photo", nil)

	assert.Equal(t, http.StatusNoContent, resp.status, string(resp.body))
	assert.Nil(t, storedPhotoKey(t, r.productID))
}

func TestProductPhotos_AgentCannotRemove(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	setPhotoKey(t, r.productID, strings.Repeat("e", 64))

	resp := c.withKey(r.agentKey, http.MethodDelete, "/api/products/"+r.productID+"/photo", nil)

	assert.Equal(t, http.StatusForbidden, resp.status, string(resp.body))
	assert.NotNil(t, storedPhotoKey(t, r.productID))
}

func noRedirectClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func TestProductPhotos_ThumbRedirectsToPresignedURL(t *testing.T) {
	storage := mocks.NewMockStorageClient(t)
	c := newCloudWithStorage(t, storage)
	r := c.newRestaurant()
	key := strings.Repeat("e", 64)
	setPhotoKey(t, r.productID, key)
	storage.EXPECT().GetPresignedURL(mock.Anything, r.orgID+"/products/"+key+"/thumb.jpg", 15*time.Minute).
		Return("https://bucket.s3.amazonaws.com/thumb.jpg?X-Amz-Signature=x", nil)
	req, err := http.NewRequest(http.MethodGet, c.server.URL+"/api/products/"+r.productID+"/photo", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+r.managerKey)

	resp, err := noRedirectClient().Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()

	assert.Equal(t, http.StatusFound, resp.StatusCode)
	assert.Equal(t, "https://bucket.s3.amazonaws.com/thumb.jpg?X-Amz-Signature=x", resp.Header.Get("Location"))
}

func TestProductPhotos_ThumbWithoutSessionIs401(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()

	resp := c.call(http.MethodGet, "/api/products/"+r.productID+"/photo", nil, nil)

	assert.Equal(t, http.StatusUnauthorized, resp.status)
}

func TestProductPhotos_ThumbOtherOrganizationIs404(t *testing.T) {
	c := newCloud(t)
	a := c.newRestaurant()
	b := c.newRestaurant()
	setPhotoKey(t, b.productID, strings.Repeat("e", 64))

	resp := c.withKey(a.managerKey, http.MethodGet, "/api/products/"+b.productID+"/photo", nil)

	assert.Equal(t, http.StatusNotFound, resp.status, string(resp.body))
}

func TestProductPhotos_PhotoURLHiddenFromAgentIs404(t *testing.T) {
	c := newCloud(t)
	r := c.newRestaurant()
	require.NoError(t, cloudDB.Exec("UPDATE products SET available_to_agent = false, photo_key = ? WHERE id = ?",
		strings.Repeat("e", 64), r.productID).Error)

	resp := c.withKey(r.agentKey, http.MethodGet, "/api/products/"+r.productID+"/photo-url", nil)

	assert.Equal(t, http.StatusNotFound, resp.status, string(resp.body))
}

func TestProductPhotos_PhotoURLOtherOrganizationIs404(t *testing.T) {
	c := newCloud(t)
	a := c.newRestaurant()
	b := c.newRestaurant()
	setPhotoKey(t, b.productID, strings.Repeat("e", 64))

	resp := c.withKey(a.agentKey, http.MethodGet, "/api/products/"+b.productID+"/photo-url", nil)

	assert.Equal(t, http.StatusNotFound, resp.status, string(resp.body))
}
