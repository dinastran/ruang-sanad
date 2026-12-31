package services

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func ttdPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	for x := range 400 {
		for y := range 200 {
			img.Set(x, y, color.White)
		}
	}
	for x := 60; x < 340; x++ {
		for d := range 8 {
			img.Set(x, 60+x/5+d, color.RGBA{20, 40, 120, 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

// pesertaDisetujui: one participant with approved certificate data.
func pesertaDisetujui(t *testing.T, f *sbafFixture, svc *ProgramIjazahService) (orderID int64, token string) {
	t.Helper()
	ctx := t.Context()
	orderID, err := f.service.DaftarkanPeserta(ctx, f.leadID, f.csID, models.LeadPesertaRequest{JenisKelamin: "L"})
	require.NoError(t, err)
	_, err = svc.TandaiLulus(ctx, f.programID, []int64{orderID}, f.csID)
	require.NoError(t, err)
	x, err := f.querier.GetProgramIjazah(ctx, orderID)
	require.NoError(t, err)
	require.NoError(t, svc.Kirim(ctx, x.Token, dataIjazah(), bytes.NewReader(fotoJPEG(t, 300, 400))))
	return orderID, x.Token
}

func guruLengkap(t *testing.T) IjazahGuruInput {
	return IjazahGuruInput{Nama: "Ustadz Abdullah, Lc.", NamaArab: "عبد الله بن أحمد", Tanggal: "2026-12-08", NamaSyaikh: "Ustadz Umar bin Hasan",
		Foto: bytes.NewReader(fotoJPEG(t, 300, 400)), FotoSyaikh: bytes.NewReader(fotoJPEG(t, 300, 400)), TTD: bytes.NewReader(ttdPNG(t))}
}

func TestIjazahCetakAlur(t *testing.T) {
	f := setupSBAF(t)
	ctx := t.Context()
	dir := t.TempDir()
	svc := NewProgramIjazahService(f.querier, dir)
	orderID, token := pesertaDisetujui(t, f, svc)

	// Not approved yet, then approved without teacher data.
	_, err := svc.CetakAdmin(ctx, f.programID, orderID, "samai")
	require.ErrorContains(t, err, "disetujui")
	require.NoError(t, svc.Setujui(ctx, f.programID, orderID, f.csID))
	_, err = svc.CetakPublik(ctx, token, "samai")
	require.ErrorContains(t, err, "data guru batch ini belum lengkap")
	_, err = svc.SiapkanZip(ctx, f.programID, 0, "")
	require.ErrorContains(t, err, "Lengkapi dulu data guru")
	pub, err := svc.Publik(ctx, token)
	require.NoError(t, err)
	require.Empty(t, pub.Unduhan)

	// Samai needs no photo; saved without a signature it stays closed.
	in := guruLengkap(t)
	in.TTD, in.Foto = nil, nil
	require.NoError(t, svc.SimpanGuru(ctx, f.programID, 0, "samai", in, f.csID))
	g, err := svc.GuruBatch(ctx, f.programID, 0)
	require.NoError(t, err)
	require.Len(t, g.Ijazah, 2)
	require.Equal(t, []string{"tanda tangan"}, g.Ijazah[0].Kurang)
	in.TTD = bytes.NewReader(ttdPNG(t))
	require.NoError(t, svc.SimpanGuru(ctx, f.programID, 0, "samai", in, f.csID))

	pub, err = svc.Publik(ctx, token)
	require.NoError(t, err)
	require.Equal(t, []models.ProgramIjazahUnduhan{{Jenis: "samai", Label: "Ijazah Samai"}}, pub.Unduhan, "each certificate opens on its own")
	pdf, err := svc.CetakPublik(ctx, token, "samai")
	require.NoError(t, err)
	require.Equal(t, "ijazah-samai-ahmad-budi.pdf", pdf.NamaFile)
	require.True(t, bytes.HasPrefix(pdf.Data, []byte("%PDF-")))
	_, err = svc.CetakPublik(ctx, token, "iwq")
	require.Error(t, err)
	_, err = svc.CetakPublik(ctx, token, "lain")
	require.ErrorContains(t, err, "Jenis ijazah")

	require.NoError(t, svc.SimpanGuru(ctx, f.programID, 0, "iwq", guruLengkap(t), f.csID))
	pdf, err = svc.CetakAdmin(ctx, f.programID, orderID, "iwq")
	require.NoError(t, err)
	require.Equal(t, 2, bytes.Count(pdf.Data, []byte("/Type /Page\n")))

	// Saving the text again keeps the images; a new image replaces its file.
	berkas := func() int { fs, _ := os.ReadDir(dir); return len(fs) }
	require.Equal(t, 5, berkas(), "participant photo, 2 signatures, teacher and syaikh photos")
	in = guruLengkap(t)
	in.Foto, in.FotoSyaikh, in.TTD, in.Nama = nil, nil, nil, "Ustadz Lain"
	require.NoError(t, svc.SimpanGuru(ctx, f.programID, 0, "iwq", in, f.csID))
	require.NoError(t, svc.SimpanGuru(ctx, f.programID, 0, "iwq", guruLengkap(t), f.csID))
	require.Equal(t, 5, berkas())
	g, _ = svc.GuruBatch(ctx, f.programID, 0)
	require.True(t, g.Ijazah[1].Lengkap)

	// ZIP: a participant whose photo is lost does not stop the others.
	z, err := svc.SiapkanZip(ctx, f.programID, 0, "")
	require.NoError(t, err)
	// Split by group: only the asked group is included.
	zl, err := svc.SiapkanZip(ctx, f.programID, 0, "L")
	require.NoError(t, err)
	require.Len(t, zl.baris, 1)
	require.Contains(t, zl.NamaFile, "pdf-ikhwan-")
	_, err = svc.SiapkanZip(ctx, f.programID, 0, "P")
	require.ErrorContains(t, err, "Belum ada ijazah akhwat")
	_, err = svc.SiapkanZip(ctx, f.programID, 0, "X")
	require.ErrorContains(t, err, "ikhwan atau akhwat")
	_, err = f.db.Exec(`UPDATE program_ijazah SET jenis_kelamin = 'P' WHERE order_id = ?`, orderID)
	require.NoError(t, err)
	zp, err := svc.SiapkanZip(ctx, f.programID, 0, "P")
	require.NoError(t, err)
	require.Len(t, zp.baris, 1)
	_, err = svc.SiapkanZip(ctx, f.programID, 0, "L")
	require.ErrorContains(t, err, "Belum ada ijazah ikhwan")

	x, _ := f.querier.GetProgramIjazah(ctx, orderID)
	full, _ := svc.fotoFull(x.FotoPath)
	isi := func() map[string]string {
		var buf bytes.Buffer
		require.NoError(t, svc.TulisZipPDF(ctx, &buf, z))
		zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		require.NoError(t, err)
		out := map[string]string{}
		for _, zf := range zr.File {
			r, _ := zf.Open()
			b, _ := io.ReadAll(r)
			r.Close()
			out[zf.Name] = string(b)
		}
		return out
	}
	files := isi()
	require.Len(t, files, 2)
	require.Contains(t, files, "ijazah-samai/001-ahmad-budi.pdf")
	require.Contains(t, files, "ijazah-qiroah-iwq/001-ahmad-budi.pdf")
	require.NoError(t, os.Remove(full))
	files = isi()
	require.Contains(t, files, "ijazah-samai/001-ahmad-budi.pdf", "Samai has no photo")
	require.Contains(t, files["GAGAL.txt"], "Ahmad Budi - Ijazah Qiroah IWQ")
	require.NotContains(t, files["GAGAL.txt"], dir, "no server paths in the download")

	// Asking for corrections closes the downloads again.
	require.NoError(t, svc.MintaPerbaikan(ctx, f.programID, orderID, "Ejaan nama"))
	_, err = svc.CetakPublik(ctx, token, "samai")
	require.ErrorContains(t, err, "disetujui")
}

func TestIjazahGuruValidasi(t *testing.T) {
	f := setupSBAF(t)
	ctx := t.Context()
	dir := t.TempDir()
	svc := NewProgramIjazahService(f.querier, dir)
	simpan := func(ubah func(*IjazahGuruInput)) error {
		in := guruLengkap(t)
		ubah(&in)
		return svc.SimpanGuru(ctx, f.programID, 0, "iwq", in, f.csID)
	}
	require.ErrorContains(t, simpan(func(in *IjazahGuruInput) { in.NamaArab = "Abdullah" }), "huruf Arab")
	require.ErrorContains(t, simpan(func(in *IjazahGuruInput) { in.Nama = "عبد الله" }), "huruf Latin")
	require.ErrorContains(t, simpan(func(in *IjazahGuruInput) { in.Tanggal = "08-12-2026" }), "Tanggal")
	require.ErrorContains(t, simpan(func(in *IjazahGuruInput) { in.Foto = bytes.NewReader(fotoJPEG(t, 400, 400)) }), "3x4")
	require.ErrorContains(t, simpan(func(in *IjazahGuruInput) { in.NamaSyaikh = "عارف" }), "Nama syaikh")
	require.ErrorContains(t, simpan(func(in *IjazahGuruInput) { in.FotoSyaikh = bytes.NewReader(fotoJPEG(t, 400, 400)) }), "3x4")
	require.ErrorContains(t, simpan(func(in *IjazahGuruInput) { in.TTD = strings.NewReader("bukan gambar") }), "PNG atau JPG")
	fs, _ := os.ReadDir(dir)
	require.Empty(t, fs, "a refused form leaves no files behind")
	require.ErrorContains(t, svc.SimpanGuru(ctx, f.programID, 999, "iwq", guruLengkap(t), f.csID), "Batch tidak ditemukan")
	require.ErrorContains(t, svc.SimpanGuru(ctx, 1, 0, "iwq", guruLengkap(t), f.csID), "program pendek")

	// IWQ stays closed until the syaikh's photo is there; the name is optional.
	require.NoError(t, simpan(func(in *IjazahGuruInput) { in.NamaSyaikh, in.FotoSyaikh = "", nil }))
	g, err := svc.GuruBatch(ctx, f.programID, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"foto syaikh"}, g.Ijazah[1].Kurang)

	// The sample opens before the data is complete.
	pdf, err := svc.Contoh(ctx, f.programID, 0, "iwq")
	require.NoError(t, err)
	require.Equal(t, "contoh-ijazah-qiroah-iwq.pdf", pdf.NamaFile)
}

func TestIjazahGuruSalinAntarBatchDanTanggal(t *testing.T) {
	f := setupSBAF(t)
	ctx := t.Context()
	batch := func(nama, mulai string) int64 {
		res, err := f.db.Exec(`INSERT INTO produk_batch (produk_id, nama, tanggal_mulai, is_aktif) VALUES (?, ?, ?, 1)`, f.produkID, nama, mulai)
		require.NoError(t, err)
		id, _ := res.LastInsertId()
		return id
	}
	b1, b2 := batch("Batch #1", "2026-11-22"), batch("Batch #2", "2026-11-29")
	for i, tgl := range []string{"2026-11-29", "2026-12-04", "2026-12-01"} {
		_, err := f.programs.CreateSesi(f.programID, models.ProgramSesiRequest{BatchID: b2, Ke: int64(i + 1), Tanggal: tgl})
		require.NoError(t, err)
	}
	dir := t.TempDir()
	svc := NewProgramIjazahService(f.querier, dir)

	g, err := svc.GuruBatch(ctx, f.programID, b1)
	require.NoError(t, err)
	require.Equal(t, "2026-11-22", g.Ijazah[0].Tanggal, "no sessions: the batch start")
	require.Equal(t, []string{"nama guru", "nama Arab", "tanda tangan"}, g.Ijazah[0].Kurang, "the suggested date is not missing")
	require.Empty(t, g.SalinDari)
	_, err = svc.SalinGuru(ctx, f.programID, b2, f.csID)
	require.ErrorContains(t, err, "Belum ada data guru")

	// A date cleared by the admin stays empty and keeps the certificate closed.
	tanpa := guruLengkap(t)
	tanpa.Tanggal = ""
	require.NoError(t, svc.SimpanGuru(ctx, f.programID, b1, "samai", tanpa, f.csID))
	g, err = svc.GuruBatch(ctx, f.programID, b1)
	require.NoError(t, err)
	require.Equal(t, []string{"tanggal"}, g.Ijazah[0].Kurang)

	require.NoError(t, svc.SimpanGuru(ctx, f.programID, b1, "samai", guruLengkap(t), f.csID))
	require.NoError(t, svc.SimpanGuru(ctx, f.programID, b1, "iwq", guruLengkap(t), f.csID))
	g, err = svc.GuruBatch(ctx, f.programID, b2)
	require.NoError(t, err)
	require.Equal(t, "Batch #1", g.SalinDari)
	require.Equal(t, "2026-12-04", g.Ijazah[0].Tanggal, "the last session")
	n, err := svc.SalinGuru(ctx, f.programID, b2, f.csID)
	require.NoError(t, err)
	require.Equal(t, 2, n)
	g, _ = svc.GuruBatch(ctx, f.programID, b2)
	require.True(t, g.Ijazah[0].Lengkap && g.Ijazah[1].Lengkap)
	require.Equal(t, "2026-12-04", g.Ijazah[1].Tanggal, "own date, not batch 1's")
	require.Empty(t, g.SalinDari, "nothing left to copy")
	require.Equal(t, "Ustadz Umar bin Hasan", g.Ijazah[1].NamaSyaikh)
	require.Empty(t, g.Ijazah[0].NamaSyaikh, "Samai has no syaikh")
	f1, err := svc.BerkasGuru(ctx, f.programID, b1, "iwq", "foto-syaikh")
	require.NoError(t, err)
	f2, err := svc.BerkasGuru(ctx, f.programID, b2, "iwq", "foto-syaikh")
	require.NoError(t, err)
	require.NotEqual(t, f1, f2, "each batch owns its files")

	// Replacing a signature in batch 2 leaves batch 1 intact.
	require.NoError(t, svc.SimpanGuru(ctx, f.programID, b2, "samai", guruLengkap(t), f.csID))
	path, err := svc.BerkasGuru(ctx, f.programID, b1, "samai", "ttd")
	require.NoError(t, err)
	require.FileExists(t, path)
	_, err = svc.BerkasGuru(ctx, f.programID, b1, "samai", "foto")
	require.Error(t, err, "Samai has no teacher photo")
}

func TestIjazahHalamanTanpaNomorWA(t *testing.T) {
	f := setupSBAF(t)
	ctx := t.Context()
	svc := NewProgramIjazahService(f.querier, t.TempDir())
	pesertaDisetujui(t, f, svc)

	h, err := svc.Halaman(ctx, f.programID, -1)
	require.NoError(t, err)
	require.Len(t, h.Peserta, 1)
	require.EqualValues(t, 1, h.Batches[0].PerluDicek)
	raw, err := json.Marshal(h)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "81234567890")
	require.NotContains(t, string(raw), "no_wa")

	daftar, err := svc.DaftarProgram(ctx)
	require.NoError(t, err)
	require.Len(t, daftar, 1, "only short programs")
	require.EqualValues(t, 1, daftar[0].Batch[0].Lulus)
}
