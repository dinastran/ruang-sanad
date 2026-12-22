package ijazahpdf

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

// fotoTTD: blue ink on paper that darkens to the right, like a phone photo.
func fotoTTD(t *testing.T, tinta bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 900, 500))
	for x := range 900 {
		for y := range 500 {
			v := uint8(235 - x*90/900 + (x*7+y*13)%5)
			img.Set(x, y, color.RGBA{v, v, v - 6, 255})
		}
	}
	if tinta {
		for x := 250; x < 650; x++ {
			y := 250 + int(60*math.Sin(float64(x)/30))
			for d := -5; d <= 5; d++ {
				img.Set(x, y+d, color.RGBA{25, 45, 120, 255})
			}
		}
	}
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}))
	return buf.Bytes()
}

func TestSiapkanTTDHapusKertasDanPotong(t *testing.T) {
	out, err := SiapkanTTD(fotoTTD(t, true))
	require.NoError(t, err)
	img, err := png.Decode(bytes.NewReader(out))
	require.NoError(t, err)
	b := img.Bounds()
	require.InDelta(t, 408, b.Dx(), 12, "cropped to the ink")
	require.InDelta(t, 140, b.Dy(), 14)
	_, _, _, a := img.At(1, 1).RGBA()
	require.Zero(t, a, "paper is transparent")
	bening := 0
	for x := range b.Dx() {
		for y := range b.Dy() {
			if _, _, _, a := img.At(x, y).RGBA(); a == 0 {
				bening++
			}
		}
	}
	require.Greater(t, float64(bening)/float64(b.Dx()*b.Dy()), 0.8, "also in the shaded half")
}

func TestSiapkanTTDTransparanDipakaiApaAdanya(t *testing.T) {
	out, err := SiapkanTTD(contohTTD(t))
	require.NoError(t, err)
	img, err := png.Decode(bytes.NewReader(out))
	require.NoError(t, err)
	require.InDelta(t, 400, img.Bounds().Dx(), 4)
}

func TestSiapkanTTDDitolak(t *testing.T) {
	_, err := SiapkanTTD(fotoTTD(t, false))
	require.ErrorIs(t, err, ErrTTDKosong)
	_, err = SiapkanTTD([]byte("bukan gambar"))
	require.ErrorIs(t, err, ErrTTDFormat)
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 10, 10))))
	_, err = SiapkanTTD(buf.Bytes())
	require.ErrorIs(t, err, ErrTTDUkuran)
}

func TestCekHuruf(t *testing.T) {
	require.NoError(t, CekHuruf("Nur ‘Aisyah Dzûlhijjah, Lc.", false))
	require.NoError(t, CekHuruf("ٱلرَّحْمَٰن ڤاطمة گل\u200cنار", true))
	require.Error(t, CekHuruf("محمد 漢", true))
}
