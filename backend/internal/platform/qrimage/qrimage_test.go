package qrimage

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderPNG_ARealSandboxQR(t *testing.T) {
	svg, err := os.ReadFile("testdata/wompi_sandbox_qr.svg")
	require.NoError(t, err)

	out, err := RenderPNG(string(svg))

	require.NoError(t, err)
	img, err := png.Decode(bytes.NewReader(out))
	require.NoError(t, err)
	side := (97 + 2*quietZone) * pixelsPerModule
	assert.Equal(t, side, img.Bounds().Dx(), "cropped to the 97-module QR: Wompi's canvas is 101 tall")
	assert.Equal(t, side, img.Bounds().Dy())
	assert.Less(t, len(out), 20<<10, "a few KB, not the 111 KB of the SVG")

	modules := len(regexp.MustCompile(`M\d+,\d+h1v1h-1z`).FindAllString(string(svg), -1))
	dark := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if isBlack(img, x, y) {
				dark++
			}
		}
	}
	assert.Equal(t, modules*pixelsPerModule*pixelsPerModule, dark, "every module is drawn, nothing else")
	assertQuietZone(t, img)
}

func TestRenderPNG_IsRGBForWhatsApp(t *testing.T) {
	svg, err := os.ReadFile("testdata/wompi_sandbox_qr.svg")
	require.NoError(t, err)

	out, err := RenderPNG(string(svg))

	require.NoError(t, err)
	const pngColorTypeAt, pngBitDepthAt = 25, 24
	assert.Equal(t, byte(8), out[pngBitDepthAt])
	assert.Contains(t, []byte{2, 6}, out[pngColorTypeAt], "RGB or RGBA: WhatsApp drops a grayscale PNG")
}

func isBlack(img image.Image, x, y int) bool {
	r, _, _, _ := img.At(x, y).RGBA()
	return r == 0
}

func assertQuietZone(t *testing.T, img image.Image) {
	t.Helper()
	margin := quietZone * pixelsPerModule
	b := img.Bounds()
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			inside := x >= margin && x < b.Dx()-margin && y >= margin && y < b.Dy()-margin
			if !inside && isBlack(img, x, y) {
				t.Fatalf("pixel (%d,%d) is dark inside the %d-module quiet zone", x, y, quietZone)
			}
		}
	}
}

func TestRenderPNG_ATinyQR(t *testing.T) {
	svg := `<svg viewBox="0 0 3 3"><rect width="100%" height="100%" fill="#FFFFFF"/><path d="M0,0h1v1h-1z M2,2h1v1h-1z" fill="#000000"/></svg>`

	out, err := RenderPNG(svg)

	require.NoError(t, err)
	img, err := png.Decode(bytes.NewReader(out))
	require.NoError(t, err)
	at := func(module int) int { return (quietZone + module) * pixelsPerModule }
	assert.Equal(t, (3+2*quietZone)*pixelsPerModule, img.Bounds().Dx())
	assert.True(t, isBlack(img, at(0), at(0)))
	assert.True(t, isBlack(img, at(2), at(2)))
	assert.False(t, isBlack(img, at(1), at(1)))
	assertQuietZone(t, img)
}

func TestRenderPNG_CropsToTheModules(t *testing.T) {
	svg := `<svg viewBox="0 0 10 12"><path d="M3,4h1v1h-1z M5,6h1v1h-1z" fill="#000000"/></svg>`

	out, err := RenderPNG(svg)

	require.NoError(t, err)
	img, err := png.Decode(bytes.NewReader(out))
	require.NoError(t, err)
	assert.Equal(t, (3+2*quietZone)*pixelsPerModule, img.Bounds().Dx(), "modules 3..5, plus the margin")
	assert.Equal(t, (3+2*quietZone)*pixelsPerModule, img.Bounds().Dy(), "modules 4..6, plus the margin")
	assertQuietZone(t, img)
}

func TestRenderPNG_Unreadable(t *testing.T) {
	for name, svg := range map[string]string{
		"not an SVG":         "hello",
		"no viewBox":         `<svg><path d="M0,0h1v1h-1z" fill="#000000"/></svg>`,
		"no QR path":         `<svg viewBox="0 0 3 3"></svg>`,
		"no modules":         `<svg viewBox="0 0 3 3"><path d="M0,0L3,3" fill="#000000"/></svg>`,
		"a module outside":   `<svg viewBox="0 0 3 3"><path d="M5,5h1v1h-1z" fill="#000000"/></svg>`,
		"an enormous canvas": `<svg viewBox="0 0 90000 90000"><path d="M0,0h1v1h-1z" fill="#000000"/></svg>`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := RenderPNG(svg)

			require.ErrorIs(t, err, ErrUnreadableQR)
		})
	}
}
