package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/platform/qrimage"

	"github.com/gin-gonic/gin"
)

// PaymentQRHandler serves an order's QR as a PNG at its public, unguessable URL: WhatsApp fetches it
// without credentials. No image is stored; it is drawn from the SVG on each request.
type PaymentQRHandler struct {
	qrs    *service.PaymentQRService
	logger *slog.Logger
}

func NewPaymentQRHandler(qrs *service.PaymentQRService, logger *slog.Logger) *PaymentQRHandler {
	return &PaymentQRHandler{qrs: qrs, logger: logger}
}

func (h *PaymentQRHandler) ImageHandler(c *gin.Context) {
	ctx := c.Request.Context()
	svg, found, err := h.qrs.ServeSVG(ctx, c.Param("token"))
	if err != nil {
		h.logger.ErrorContext(ctx, "payment QR image not served: read failed", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read the QR"})
		return
	}
	if !found {
		// The token is a credential to the image, so it is not logged.
		h.logger.WarnContext(ctx, "payment QR image not served: no active QR for the token")
		c.JSON(http.StatusNotFound, gin.H{"error": "QR not found"})
		return
	}
	image, err := qrimage.RenderPNG(svg)
	if err != nil {
		if errors.Is(err, qrimage.ErrUnreadableQR) {
			h.logger.ErrorContext(ctx, "payment QR image not served: SVG not drawn", slog.Any("error", err))
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "QR not found"})
		return
	}
	// A retired QR must stop answering at once, so nothing caches the image.
	c.Header("Cache-Control", "no-store")
	// CORSMiddleware already set a JSON Content-Type and c.Data keeps an existing one; WhatsApp refuses that image.
	c.Header("Content-Type", "image/png")
	c.Data(http.StatusOK, "image/png", image)
}
