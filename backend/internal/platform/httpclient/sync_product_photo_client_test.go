package httpclient

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var photoKey = strings.Repeat("a", 64)

func photoServer(t *testing.T, handler http.HandlerFunc) ports.SyncProductPhotoClient {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewSyncProductPhotoClient(&Client{Client: server.Client()}, server.URL, "secret-key", "node-a")
}

func TestSyncProductPhotoClient_Fetch_SendsNodeHeaders(t *testing.T) {
	var gotKey, gotNodeID, gotPath, gotVersion string
	client := photoServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotNodeID, gotPath = r.Header.Get("X-Node-Key"), r.Header.Get("X-Node-ID"), r.URL.Path
		gotVersion = r.Header.Get("X-Edge-Version")
		_, _ = w.Write([]byte{0xFF, 0xD8, 0xFF, 0xE0})
	})

	data, err := client.Fetch(context.Background(), photoKey)

	require.NoError(t, err)
	assert.Equal(t, []byte{0xFF, 0xD8, 0xFF, 0xE0}, data)
	assert.Equal(t, "secret-key", gotKey)
	assert.Equal(t, "node-a", gotNodeID)
	assert.NotEmpty(t, gotVersion)
	assert.Equal(t, "/api/sync/product-photos/"+photoKey, gotPath)
}

func TestSyncProductPhotoClient_Fetch_404IsNoPhoto(t *testing.T) {
	client := photoServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"photo not found"}`))
	})

	_, err := client.Fetch(context.Background(), photoKey)

	assert.ErrorIs(t, err, domainError.ErrProductHasNoPhoto)
}

func TestSyncProductPhotoClient_Fetch_RejectsOversizedBody(t *testing.T) {
	client := photoServer(t, func(w http.ResponseWriter, _ *http.Request) {
		body := append([]byte{0xFF, 0xD8, 0xFF}, bytes.Repeat([]byte{0}, 1<<20)...)
		_, _ = w.Write(body[:1<<20+1])
	})

	_, err := client.Fetch(context.Background(), photoKey)

	assert.ErrorIs(t, err, domainError.ErrPhotoTooLarge)
}

func TestSyncProductPhotoClient_Fetch_RejectsNonJPEG(t *testing.T) {
	client := photoServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>captive portal</html>"))
	})

	_, err := client.Fetch(context.Background(), photoKey)

	assert.ErrorIs(t, err, domainError.ErrPhotoUnreadable)
}
