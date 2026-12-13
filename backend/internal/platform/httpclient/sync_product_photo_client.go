package httpclient

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"
	"laguna-escondida/backend/internal/platform/buildinfo"
)

// maxThumbnailBytes is far above a 480px JPEG; anything larger is not a thumbnail.
const maxThumbnailBytes = 1 << 20

// SyncProductPhotoClient downloads one thumbnail from the cloud with the box's node key.
type SyncProductPhotoClient struct {
	client  *Client
	baseURL string
	nodeKey string
	nodeID  string
}

func NewSyncProductPhotoClient(client *Client, baseURL, nodeKey, nodeID string) ports.SyncProductPhotoClient {
	return &SyncProductPhotoClient{client: client, baseURL: baseURL, nodeKey: nodeKey, nodeID: nodeID}
}

func (c *SyncProductPhotoClient) Fetch(ctx context.Context, key string) (data []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/sync/product-photos/"+key, nil)
	if err != nil {
		return nil, fmt.Errorf("build product photo request: %w", err)
	}
	req.Header.Set("X-Node-Key", c.nodeKey)
	req.Header.Set("X-Node-ID", c.nodeID)
	req.Header.Set("X-Edge-Version", buildinfo.Version)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send product photo request: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxThumbnailBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read product photo response: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, domainError.ErrProductHasNoPhoto
	}
	if resp.StatusCode != http.StatusOK {
		return nil, syncStatusError("product photo", resp, body)
	}
	if len(body) > maxThumbnailBytes {
		return nil, domainError.ErrPhotoTooLarge
	}
	if !bytes.HasPrefix(body, []byte{0xFF, 0xD8, 0xFF}) {
		return nil, domainError.ErrPhotoUnreadable
	}
	return body, nil
}
