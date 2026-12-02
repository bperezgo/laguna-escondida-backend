package httpclient

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loggedClient(t *testing.T) (*http.Client, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	return &http.Client{Transport: NewLoggingTransport(slog.New(slog.NewJSONHandler(&logs, nil)))}, &logs
}

func TestLoggingTransport_LogsNoBodiesOrQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte(`{"data":{"email":"merchant@example.com","phone_number":"3001234567"}}`))
	}))
	t.Cleanup(server.Close)
	client, logs := loggedClient(t)

	resp, err := client.Post(server.URL+"/v1/transactions?private=key-in-query", "application/json",
		strings.NewReader(`{"acceptance_token":"eyJsecret","customer_email":"buyer@example.com"}`))
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	assert.Contains(t, string(body), "merchant@example.com", "the caller still reads the whole answer")
	for _, leaked := range []string{"eyJsecret", "buyer@example.com", "merchant@example.com", "3001234567", "key-in-query"} {
		assert.NotContains(t, logs.String(), leaked)
	}
	assert.Contains(t, logs.String(), `"path":"/v1/transactions"`)
	assert.Contains(t, logs.String(), `"status_code":200`)
}

func TestLoggingTransport_RedactsCredentialPathSegments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	client, logs := loggedClient(t)
	token := strings.Repeat("a", 68)

	resp, err := client.Get(server.URL + "/api/webhooks/123456789012345678/" + token)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	assert.NotContains(t, logs.String(), token)
	assert.Contains(t, logs.String(), `"path":"/api/webhooks/123456789012345678/[redacted]"`)
}

func TestRedactedPath_KeepsIdentifiers(t *testing.T) {
	path := "/v1/transactions/1368367-1796189880-96059/orders/01a23542-7d9c-766e-aad6-cacfaeee8171"

	assert.Equal(t, path, redactedPath(path))
}
