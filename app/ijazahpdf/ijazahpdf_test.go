package ijazahpdf

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-text/typesetting/font"
	"github.com/stretchr/testify/require"
)

func contohFoto(t *testing.T, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 300, 400))
	for x := range 300 {
		for y := range 400 {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, nil))
	return buf.Bytes()
}

func contohTTD(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 400, 160))
	for x := range 400 {
		y := 80 + int(50*math.Sin(float64(x)/22))
		for d := -4; d <= 4; d++ {
			img.Set(x, y+d, color.NRGBA{20, 48, 110, 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func contoh(t *testing.T) Data {
	return Data{
		NamaLengkap: "Muhammad Fatih", NamaIjazah: "Muhammad Fatih bin Abdullah", NamaArab: "مُحَمَّد فَاتِح بن عبد الله",
		Foto: contohFoto(t, color.RGBA{150, 175, 200, 255}),
		Guru: Guru{Nama: "Ustadz Abdullah bin Ahmad", NamaArab: "عبد الله بن أحمد الأنصاري", Foto: contohFoto(t, color.RGBA{170, 200, 170, 255}), TTD: contohTTD(t),
			NamaSyaikh: "Ustadz Umar bin Hasan", FotoSyaikh: contohFoto(t, color.RGBA{205, 185, 160, 255})},
		Tanggal: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC),
	}
}

func jumlahHalaman(pdf []byte) int { return bytes.Count(pdf, []byte("/Type /Page\n")) }

func TestBuat(t *testing.T) {
	for jenis, halaman := range map[string]int{Samai: 1, IWQ: 2} {
		out, err := Buat(jenis, contoh(t))
		require.NoError(t, err)
		require.True(t, bytes.HasPrefix(out, []byte("%PDF-")))
		require.Equal(t, halaman, jumlahHalaman(out))
		require.Less(t, len(out), 3<<20)
		// IJAZAH_CONTOH=dir go test ./app/ijazahpdf writes samples to look at.
		if dir := os.Getenv("IJAZAH_CONTOH"); dir != "" {
			require.NoError(t, os.WriteFile(filepath.Join(dir, jenis+".pdf"), out, 0o644))
			d := contoh(t)
			d.NamaLengkap = "Siti Nur Azizah Rahmatul Ummah Khairunnisa"
			d.NamaIjazah = d.NamaLengkap + " binti Muhammad Abdurrahman Hidayatullah"
			d.NamaArab = "سِيتِي نُور عَزِيزَة رَحْمَة الأُمَّة خَيْر النِّسَاء بنت محمد عبد الرحمن هداية الله"
			out, err = Buat(jenis, d)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(dir, jenis+"-panjang.pdf"), out, 0o644))
		}
	}
	_, err := Buat("lain", contoh(t))
	require.Error(t, err)
}

func TestBuatKosongTetapJadi(t *testing.T) {
	out, err := Buat(IWQ, Data{})
	require.NoError(t, err)
	require.Equal(t, 2, jumlahHalaman(out))
}

func TestHurufTidakDidukung(t *testing.T) {
	d := contoh(t)
	d.NamaArab = "محمد 漢"
	_, err := Buat(Samai, d)
	var he *HurufError
	require.ErrorAs(t, err, &he)
}

func TestBuatBersamaan(t *testing.T) {
	d := contoh(t)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			_, err := Buat(IWQ, d)
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

func TestTanggalArab(t *testing.T) {
	require.Equal(t, "يوم الثلاثاء ٨ ديسمبر ٢٠٢٦ م", TanggalArab(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)))
	senin := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	for i, hari := range []string{"الاثنين", "الثلاثاء", "الأربعاء", "الخميس", "الجمعة", "السبت", "الأحد"} {
		require.Contains(t, TanggalArab(senin.AddDate(0, 0, i)), "يوم "+hari+" ")
	}
	f, err := muatFont()
	require.NoError(t, err)
	face := font.NewFace(f[0])
	// Digits keep their order inside a right-to-left line: 2 left of 6.
	b, err := susun(face, "سنة ٢٠٢٦ م", true)
	require.NoError(t, err)
	dua, _ := face.NominalGlyph('٢')
	enam, _ := face.NominalGlyph('٦')
	x := map[font.GID]float64{}
	for _, g := range b.glyph {
		if _, ada := x[g.id]; !ada {
			x[g.id] = g.x
		}
	}
	require.Less(t, x[dua], x[enam])
}

func TestBelahDua(t *testing.T) {
	require.Equal(t, []string{"Ahmad"}, belahDua("Ahmad"))
	require.Equal(t, []string{"Ahmad Budi", "bin Abdullah"}, belahDua("Ahmad Budi bin Abdullah"))
	require.Len(t, belahDua(strings.Repeat("a ", 9)), 2)
}
