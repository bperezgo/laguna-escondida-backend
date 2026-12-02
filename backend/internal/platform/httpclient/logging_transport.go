package httpclient

import (
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// secretSegmentLen is the path-segment length from which a segment is treated as a credential: a
// Discord webhook token (68 chars) or an API key in the path, while UUIDs (36) and Wompi
// transaction ids stay readable.
const secretSegmentLen = 40

// LoggingTransport logs each outbound call's shape, never its bodies or query: those carry
// customer and merchant data (Wompi, DIAN invoices, billing) and acceptance tokens, and a
// log line reaches CloudWatch and Grafana Loki. A client that needs a failed answer's body
// puts a truncated copy in its own error.
type LoggingTransport struct {
	transport http.RoundTripper
	logger    *slog.Logger
}

func NewLoggingTransport(logger *slog.Logger) *LoggingTransport {
	return &LoggingTransport{
		transport: http.DefaultTransport,
		logger:    logger,
	}
}

func (t *LoggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	target := []slog.Attr{
		slog.String("method", req.Method),
		slog.String("host", req.URL.Host),
		slog.String("path", redactedPath(req.URL.Path)),
	}

	resp, err := t.transport.RoundTrip(req)
	duration := time.Since(start)

	if err != nil {
		t.logger.LogAttrs(req.Context(), slog.LevelError, "HTTP Client Request Failed",
			append(target, slog.Duration("duration", duration), slog.Any("error", err))...)
		return nil, err
	}

	t.logger.LogAttrs(req.Context(), slog.LevelInfo, "HTTP Client Response",
		append(target,
			slog.Int("status_code", resp.StatusCode),
			slog.Duration("duration", duration),
			slog.Int64("request_bytes", req.ContentLength),
			slog.Int64("response_bytes", resp.ContentLength),
		)...)

	return resp, nil
}

func redactedPath(path string) string {
	segments := strings.Split(path, "/")
	for i, s := range segments {
		if len(s) >= secretSegmentLen {
			segments[i] = "[redacted]"
		}
	}
	return strings.Join(segments, "/")
}
