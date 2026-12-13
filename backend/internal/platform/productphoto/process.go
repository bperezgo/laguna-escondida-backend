package productphoto

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"net/http"

	"laguna-escondida/backend/internal/domain/dto"
	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/domain/ports"

	"github.com/disintegration/imaging"
)

const (
	MaxUploadBytes = 5_242_880
	maxSide        = 8000
	maxPixels      = 40_000_000
	displaySide    = 1080
	thumbSide      = 480
	displayQuality = 82
	thumbQuality   = 75
)

type Processor struct{}

func NewProcessor() ports.PhotoProcessor { return Processor{} }

// Process checks size, real type and declared dimensions before any full decode, so a small
// file declaring a huge image can't exhaust memory. Re-encoding drops all metadata, GPS included.
func (Processor) Process(data []byte) (dto.ProductPhotoCopies, error) {
	if len(data) > MaxUploadBytes {
		return dto.ProductPhotoCopies{}, domainError.ErrPhotoTooLarge
	}
	kind := http.DetectContentType(data)
	if kind != "image/jpeg" && kind != "image/png" {
		return dto.ProductPhotoCopies{}, domainError.ErrPhotoUnsupportedType
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return dto.ProductPhotoCopies{}, fmt.Errorf("%w: %w", domainError.ErrPhotoUnreadable, err)
	}
	if cfg.Width > maxSide || cfg.Height > maxSide || cfg.Width*cfg.Height > maxPixels {
		return dto.ProductPhotoCopies{}, domainError.ErrPhotoDimensionsTooLarge
	}
	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return dto.ProductPhotoCopies{}, fmt.Errorf("%w: %w", domainError.ErrPhotoUnreadable, err)
	}
	// Resize before flattening: compositing a full-size canvas would cost hundreds of MB on a 40 MP photo.
	display, err := encode(onWhite(imaging.Fit(img, displaySide, displaySide, imaging.Lanczos)), displayQuality)
	if err != nil {
		return dto.ProductPhotoCopies{}, err
	}
	thumb, err := encode(onWhite(imaging.Fit(img, thumbSide, thumbSide, imaging.Lanczos)), thumbQuality)
	if err != nil {
		return dto.ProductPhotoCopies{}, err
	}
	return dto.ProductPhotoCopies{Display: display, Thumb: thumb, OriginalType: kind}, nil
}

// onWhite flattens transparency onto white, since JPEG has no alpha and would turn it black.
func onWhite(img image.Image) image.Image {
	b := img.Bounds()
	return imaging.Overlay(imaging.New(b.Dx(), b.Dy(), color.White), img, image.Pt(0, 0), 1.0)
}

func encode(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if err := imaging.Encode(&buf, img, imaging.JPEG, imaging.JPEGQuality(quality)); err != nil {
		return nil, fmt.Errorf("encode photo copy: %w", err)
	}
	return buf.Bytes(), nil
}
