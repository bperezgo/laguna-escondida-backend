package productphoto_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"runtime"
	"testing"

	domainError "laguna-escondida/backend/internal/domain/error"
	"laguna-escondida/backend/internal/platform/productphoto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func solid(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y += 16 {
		for x := 0; x < w; x += 16 {
			img.Set(x, y, color.RGBA{R: 200, G: 80, B: 40, A: 255})
		}
	}
	return img
}

func jpegBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, solid(w, h), &jpeg.Options{Quality: 80}))
	return buf.Bytes()
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

// withOrientation6 inserts an APP1 Exif segment whose only IFD entry is orientation 6 (rotate 90°).
func withOrientation6(t *testing.T, jpg []byte) []byte {
	t.Helper()
	tiff := []byte{'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00,
		0x01, 0x00,
		0x12, 0x01, 0x03, 0x00, 0x01, 0x00, 0x00, 0x00, 0x06, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(payload)+2)) //nolint:gosec // a few dozen bytes
	out := []byte{0xFF, 0xD8}
	out = append(out, segment...)
	out = append(out, payload...)
	return append(out, jpg[2:]...)
}

func pngChunk(kind string, data []byte) []byte {
	out := make([]byte, 4, 12+len(data))
	binary.BigEndian.PutUint32(out, uint32(len(data))) //nolint:gosec // at most 13 bytes
	body := append([]byte(kind), data...)
	out = append(out, body...)
	crc := make([]byte, 4)
	binary.BigEndian.PutUint32(crc, crc32.ChecksumIEEE(body))
	return append(out, crc...)
}

func hugePNGHeader() []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 20000)
	binary.BigEndian.PutUint32(ihdr[4:], 20000)
	ihdr[8], ihdr[9] = 8, 6
	out := []byte("\x89PNG\r\n\x1a\n")
	out = append(out, pngChunk("IHDR", ihdr)...)
	return append(out, pngChunk("IEND", nil)...)
}

func bounds(t *testing.T, data []byte) image.Point {
	t.Helper()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, "jpeg", format)
	return image.Pt(cfg.Width, cfg.Height)
}

func TestProcessor_Process_FitsWithinLimits(t *testing.T) {
	copies, err := productphoto.NewProcessor().Process(jpegBytes(t, 4032, 3024))

	require.NoError(t, err)
	assert.Equal(t, image.Pt(1080, 810), bounds(t, copies.Display))
	assert.Equal(t, image.Pt(480, 360), bounds(t, copies.Thumb))
	assert.Equal(t, "image/jpeg", copies.OriginalType)
}

func TestProcessor_Process_SmallPhotoNotEnlarged(t *testing.T) {
	copies, err := productphoto.NewProcessor().Process(pngBytes(t, solid(400, 300)))

	require.NoError(t, err)
	assert.Equal(t, image.Pt(400, 300), bounds(t, copies.Display))
	assert.Equal(t, image.Pt(400, 300), bounds(t, copies.Thumb))
	assert.Equal(t, "image/png", copies.OriginalType)
}

func TestProcessor_Process_AppliesEXIFOrientation(t *testing.T) {
	copies, err := productphoto.NewProcessor().Process(withOrientation6(t, jpegBytes(t, 4032, 3024)))

	require.NoError(t, err)
	assert.Equal(t, image.Pt(810, 1080), bounds(t, copies.Display))
}

func TestProcessor_Process_StripsEXIF(t *testing.T) {
	in := withOrientation6(t, jpegBytes(t, 4032, 3024))
	require.True(t, bytes.Contains(in, []byte("Exif\x00\x00")))

	copies, err := productphoto.NewProcessor().Process(in)

	require.NoError(t, err)
	assert.False(t, bytes.Contains(copies.Display, []byte("Exif\x00\x00")))
	assert.False(t, bytes.Contains(copies.Thumb, []byte("Exif\x00\x00")))
}

func TestProcessor_Process_TransparentPNGOnWhite(t *testing.T) {
	copies, err := productphoto.NewProcessor().Process(pngBytes(t, image.NewNRGBA(image.Rect(0, 0, 10, 10))))

	require.NoError(t, err)
	img, err := jpeg.Decode(bytes.NewReader(copies.Display))
	require.NoError(t, err)
	r, g, b, _ := img.At(5, 5).RGBA()
	assert.GreaterOrEqual(t, r>>8, uint32(250))
	assert.GreaterOrEqual(t, g>>8, uint32(250))
	assert.GreaterOrEqual(t, b>>8, uint32(250))
}

func TestProcessor_Process_PDFIsUnsupported(t *testing.T) {
	_, err := productphoto.NewProcessor().Process([]byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"))

	assert.ErrorIs(t, err, domainError.ErrPhotoUnsupportedType)
}

func TestProcessor_Process_HEICIsUnsupported(t *testing.T) {
	_, err := productphoto.NewProcessor().Process([]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"))

	assert.ErrorIs(t, err, domainError.ErrPhotoUnsupportedType)
}

func TestProcessor_Process_TruncatedJPEGUnreadable(t *testing.T) {
	_, err := productphoto.NewProcessor().Process(jpegBytes(t, 400, 300)[:200])

	assert.ErrorIs(t, err, domainError.ErrPhotoUnreadable)
}

func TestProcessor_Process_HugeDimensionsRefusedBeforeDecode(t *testing.T) {
	_, err := productphoto.NewProcessor().Process(hugePNGHeader())

	assert.ErrorIs(t, err, domainError.ErrPhotoDimensionsTooLarge)
}

func TestProcessor_Process_TooLarge(t *testing.T) {
	_, err := productphoto.NewProcessor().Process(make([]byte, productphoto.MaxUploadBytes+1))

	assert.ErrorIs(t, err, domainError.ErrPhotoTooLarge)
}

// A tiny PNG declaring the maximum 40 MP must not cost more than its decode: flattening a
// full-size canvas before resizing used to allocate about 495 MB for a 166 KB upload.
func TestProcessor_Process_MaxSizePNGAllocatesLittleBeyondDecode(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 8000, 5000))))
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	_, err := productphoto.NewProcessor().Process(buf.Bytes())

	runtime.ReadMemStats(&after)
	require.NoError(t, err)
	assert.Less(t, (after.TotalAlloc-before.TotalAlloc)>>20, uint64(300), "MB allocated")
}
