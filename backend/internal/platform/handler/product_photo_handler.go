package handler

import (
	"errors"
	"io"
	"net/http"

	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/service"
	"laguna-escondida/backend/internal/platform/productphoto"

	"github.com/gin-gonic/gin"
)

type ProductPhotoHandler struct {
	cloud *service.ProductPhotoService
	edge  *service.EdgeProductPhotoService
}

func NewCloudProductPhotoHandler(svc *service.ProductPhotoService) *ProductPhotoHandler {
	return &ProductPhotoHandler{cloud: svc}
}

func NewEdgeProductPhotoHandler(svc *service.EdgeProductPhotoService) *ProductPhotoHandler {
	return &ProductPhotoHandler{edge: svc}
}

var photoTooLargeBody = gin.H{"error": "The photo is larger than 5 MB", "code": "PHOTO_TOO_LARGE"}

func (h *ProductPhotoHandler) UploadHandler(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	// Room above the photo limit for the multipart framing; Process enforces the exact limit.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, productphoto.MaxUploadBytes+64*1024)
	file, _, err := c.Request.FormFile("photo")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, photoTooLargeBody)
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "photo is required"})
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, productphoto.MaxUploadBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "photo is required"})
		return
	}

	product, err := h.cloud.Upload(c.Request.Context(), c.Param("id"), data, user)
	if err != nil {
		respondPhotoError(c, err, "Failed to save the photo")
		return
	}
	c.JSON(http.StatusOK, product)
}

func (h *ProductPhotoHandler) RemoveHandler(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	if err := h.cloud.Remove(c.Request.Context(), c.Param("id"), user); err != nil {
		respondPhotoError(c, err, "Failed to remove the photo")
		return
	}
	c.Status(http.StatusNoContent)
}

// RedirectThumbHandler caches the redirect for less than the signed URL lives, so a browser
// never follows an expired link.
func (h *ProductPhotoHandler) RedirectThumbHandler(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	url, err := h.cloud.ThumbURL(c.Request.Context(), c.Param("id"), user)
	if err != nil {
		respondPhotoError(c, err, "Failed to load the photo")
		return
	}
	c.Header("Cache-Control", "private, max-age=600")
	c.Redirect(http.StatusFound, url)
}

func (h *ProductPhotoHandler) PhotoURLHandler(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	url, err := h.cloud.DisplayURL(c.Request.Context(), c.Param("id"), user)
	if err != nil {
		respondPhotoError(c, err, "Failed to load the photo")
		return
	}
	c.JSON(http.StatusOK, url)
}

// NodeThumbHandler answers every refusal with the same 404, so a box can't learn whether a key
// exists in another organization.
func (h *ProductPhotoHandler) NodeThumbHandler(c *gin.Context) {
	data, err := h.cloud.ThumbForNode(c.Request.Context(), c.Param("photo_key"))
	if err != nil {
		if errors.Is(err, domainError.ErrProductHasNoPhoto) {
			c.JSON(http.StatusNotFound, gin.H{"error": "photo not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load the photo"})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "image/jpeg", data)
}

// ServeEdgeThumbHandler serves the box's downloaded thumbnail; its URL carries the photo key, so it never changes.
func (h *ProductPhotoHandler) ServeEdgeThumbHandler(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	path, err := h.edge.Thumb(c.Request.Context(), c.Param("id"), user)
	if err != nil {
		respondPhotoError(c, err, "Failed to load the photo")
		return
	}
	c.Header("Cache-Control", "private, max-age=31536000, immutable")
	c.Header("Content-Type", "image/jpeg")
	c.File(path)
}

func respondPhotoError(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, domainError.ErrProductNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Product not found"})
	case errors.Is(err, domainError.ErrProductHasNoPhoto):
		c.JSON(http.StatusNotFound, gin.H{"error": "Product has no photo", "code": "PRODUCT_HAS_NO_PHOTO"})
	case errors.Is(err, domainError.ErrPhotoTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, photoTooLargeBody)
	case errors.Is(err, domainError.ErrPhotoUnsupportedType):
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "The photo must be a JPEG or PNG image", "code": "PHOTO_UNSUPPORTED_TYPE"})
	case errors.Is(err, domainError.ErrPhotoUnreadable):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "The photo could not be read", "code": "PHOTO_UNREADABLE"})
	case errors.Is(err, domainError.ErrPhotoDimensionsTooLarge):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "The photo is larger than 8000 pixels on a side or 40 megapixels", "code": "PHOTO_DIMENSIONS_TOO_LARGE"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": fallback})
	}
}
