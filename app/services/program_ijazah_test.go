package services

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func fotoJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{200, 30, 30, 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, nil))
	return buf.Bytes()
}

func dataIjazah() models.ProgramIjazahData {
	return models.ProgramIjazahData{NamaLengkap: "  Ahmad   Budi ", JenisKelamin: "P", NamaAyah: "Abdullah", NamaArab: "أَحْمَد بُدِي بن عبد الله", Konfirmasi: true}
}

func TestIjazahLulusIsiSetujuiEkspor(t *testing.T) {
	f := setupSBAF(t)
	ctx := t.Context()
	orderID, err := f.service.DaftarkanPeserta(ctx, f.leadID, f.csID, models.LeadPesertaRequest{JenisKelamin: "L"})
	require.NoError(t, err)
	_, err = f.programs.Detail(f.programID) // places the participant in an ikhwan class
	require.NoError(t, err)

	dir := t.TempDir()
	svc := NewProgramIjazahService(f.querier, dir)

	_, err = svc.TandaiLulus(ctx, f.programID, []int64{orderID + 99}, f.csID)
	require.ErrorContains(t, err, "tidak terdaftar")
	n, err := svc.TandaiLulus(ctx, f.programID, []int64{orderID}, f.csID)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	n, err = svc.TandaiLulus(ctx, f.programID, []int64{orderID}, f.csID)
	require.NoError(t, err)
	require.Zero(t, n, "marking twice keeps one link")

	d, err := f.programs.Detail(f.programID)
	require.NoError(t, err)
	require.Len(t, d.Peserta, 1)
	require.NotNil(t, d.Peserta[0].Ijazah)
	require.Equal(t, models.IjazahBelumIsi, d.Peserta[0].Ijazah.Status)
	token := d.Peserta[0].Ijazah.Token
	require.GreaterOrEqual(t, len(token), 32)

	_, err = svc.Publik(ctx, "salah")
	require.ErrorIs(t, err, ErrIjazahTidakAda)
	pub, err := svc.Publik(ctx, token)
	require.NoError(t, err)
	require.Equal(t, "L", pub.JenisKelaminTercatat)
	require.Equal(t, "Ahmad Budi", pub.Nama)
	require.False(t, pub.Terkunci)

	// Validation.
	bad := dataIjazah()
	bad.NamaLengkap = "Ahmad bin Abdullah"
	require.ErrorContains(t, svc.Kirim(ctx, token, bad, nil), "Tulis nama Anda saja")
	bad = dataIjazah()
	bad.NamaArab = "Ahmad احمد"
	require.ErrorContains(t, svc.Kirim(ctx, token, bad, nil), "huruf Arab")
	bad = dataIjazah()
	bad.Konfirmasi = false
	require.ErrorContains(t, svc.Kirim(ctx, token, bad, nil), "Data sudah benar")
	require.ErrorContains(t, svc.Kirim(ctx, token, dataIjazah(), nil), "Unggah foto")
	require.ErrorContains(t, svc.Kirim(ctx, token, dataIjazah(), bytes.NewReader(fotoJPEG(t, 400, 400))), "3x4")
	require.ErrorContains(t, svc.Kirim(ctx, token, dataIjazah(), bytes.NewReader(fotoJPEG(t, 150, 200))), "terlalu kecil")
	require.ErrorContains(t, svc.Kirim(ctx, token, dataIjazah(), strings.NewReader("bukan foto")), "JPG")

	require.NoError(t, svc.Kirim(ctx, token, dataIjazah(), bytes.NewReader(fotoJPEG(t, 300, 400))))
	pub, err = svc.Publik(ctx, token)
	require.NoError(t, err)
	require.Equal(t, models.IjazahSudahIsi, pub.Status)
	require.Equal(t, "L", pub.Data.JenisKelamin, "recorded gender wins over the form")
	require.Equal(t, "Ahmad Budi bin Abdullah", pub.NamaIjazah)
	require.True(t, pub.AdaFoto)
	files, _ := os.ReadDir(dir)
	require.Len(t, files, 1)

	// A new photo replaces the old file.
	require.NoError(t, svc.Kirim(ctx, token, dataIjazah(), bytes.NewReader(fotoJPEG(t, 600, 800))))
	files, _ = os.ReadDir(dir)
	require.Len(t, files, 1)

	_, err = svc.SiapkanEkspor(ctx, f.programID, 0, false)
	require.ErrorContains(t, err, "disetujui")
	require.NoError(t, svc.Setujui(ctx, f.programID, orderID, f.csID))
	require.ErrorIs(t, svc.Kirim(ctx, token, dataIjazah(), nil), ErrIjazahTerkunci)
	require.ErrorContains(t, svc.BatalLulus(ctx, f.programID, orderID), "sudah disetujui")

	e, err := svc.SiapkanEkspor(ctx, f.programID, 0, false)
	require.NoError(t, err)
	require.Len(t, e.Baris, 1)
	require.Equal(t, "ijazah-sepekan-bersama-al-fatihah.zip", e.NamaFile)
	var zbuf bytes.Buffer
	require.NoError(t, svc.TulisZip(&zbuf, e))
	zr, err := zip.NewReader(bytes.NewReader(zbuf.Bytes()), int64(zbuf.Len()))
	require.NoError(t, err)
	isi := map[string]string{}
	for _, zf := range zr.File {
		r, err := zf.Open()
		require.NoError(t, err)
		b, _ := io.ReadAll(r)
		r.Close()
		isi[zf.Name] = string(b)
	}
	require.Contains(t, isi, "foto/001-ahmad-budi.jpg")
	csvTeks := isi["data.csv"]
	require.True(t, strings.HasPrefix(csvTeks, "\xEF\xBB\xBF"), "BOM so Excel reads Arabic")
	require.Contains(t, csvTeks, "Ahmad Budi bin Abdullah,Ahmad Budi,bin,Abdullah,أَحْمَد بُدِي بن عبد الله,Ikhwan")
	require.Contains(t, csvTeks, "foto/001-ahmad-budi.jpg")

	// Correction unlocks; cancelling lulus removes the photo.
	require.ErrorContains(t, svc.MintaPerbaikan(ctx, f.programID, orderID, " "), "alasan")
	require.NoError(t, svc.MintaPerbaikan(ctx, f.programID, orderID, "Foto kurang jelas"))
	pub, err = svc.Publik(ctx, token)
	require.NoError(t, err)
	require.Equal(t, models.IjazahPerluPerbaikan, pub.Status)
	require.Equal(t, "Foto kurang jelas", pub.Alasan)
	require.False(t, pub.Terkunci)
	path, err := svc.FotoPublik(ctx, token)
	require.NoError(t, err)
	require.Equal(t, dir, filepath.Dir(path))

	require.NoError(t, svc.BatalLulus(ctx, f.programID, orderID))
	files, _ = os.ReadDir(dir)
	require.Empty(t, files)
	_, err = svc.Publik(ctx, token)
	require.ErrorIs(t, err, ErrIjazahTidakAda)

	// A cancelled order closes the link.
	_, err = svc.TandaiLulus(ctx, f.programID, []int64{orderID}, f.csID)
	require.NoError(t, err)
	d, _ = f.programs.Detail(f.programID)
	token = d.Peserta[0].Ijazah.Token
	_, err = f.db.Exec(`UPDATE product_orders SET status = 'dibatalkan' WHERE id = ?`, orderID)
	require.NoError(t, err)
	_, err = svc.Publik(ctx, token)
	require.ErrorIs(t, err, ErrIjazahBukanAktif)
}

func TestIjazahNamaArabDanBinBinti(t *testing.T) {
	require.NoError(t, cekNamaArab("فاطمة بنت محمد"))
	require.NoError(t, cekNamaArab("عَائِشَة"))
	require.Error(t, cekNamaArab("Fatimah"))
	require.Error(t, cekNamaArab("فاطمة 2"))
	require.Error(t, cekNamaArab("ف"))
	require.Equal(t, "Fatimah binti Muhammad", NamaIjazah("Fatimah", "P", "Muhammad"))
	require.Equal(t, "", NamaIjazah("Fatimah", "", "Muhammad"))
	require.NoError(t, cekNamaLatin("Nama", "Muhammad Al-Fatih"))
	require.NoError(t, cekNamaLatin("Nama", "Nur'aini A. Siregar"))
	require.Error(t, cekNamaLatin("Nama", "Ahmad 2"))
	require.Error(t, cekNamaLatin("Nama", "احمد"))
}
