package services

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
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
	require.ErrorContains(t, svc.BatalLulus(ctx, f.programID, orderID, 0), "sudah disetujui")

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

	require.NoError(t, svc.BatalLulus(ctx, f.programID, orderID, 0))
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

func TestIjazahLulusOtomatisDanBroadcastLink(t *testing.T) {
	f := setupSBAF(t)
	ctx := t.Context()
	orderID, err := f.service.DaftarkanPeserta(ctx, f.leadID, f.csID, models.LeadPesertaRequest{JenisKelamin: "L"})
	require.NoError(t, err)

	gw := newFakeBroadcastGowa()
	bc := NewBroadcastService(f.querier, t.TempDir(), []BroadcastDevice{{ID: "cs-ai", Label: "CS AI", Gateway: gw}})
	svc := NewProgramIjazahService(f.querier, t.TempDir())
	svc.SetBroadcast(bc)
	f.programs.SetIjazah(svc)
	require.False(t, svc.BroadcastSiap(), "no APP_URL yet")
	bc.SetAppURL("https://dash.test/")
	require.True(t, svc.BroadcastSiap())

	sesi := make([]int64, 4)
	for i := range sesi {
		sesi[i], err = f.programs.CreateSesi(f.programID, models.ProgramSesiRequest{Ke: int64(i + 1), Tanggal: "2026-11-2" + string(rune('2'+i))})
		require.NoError(t, err)
	}
	hadir := func(i int, v bool) {
		t.Helper()
		_, err := f.programs.SetHadir(sesi[i], orderID, v)
		require.NoError(t, err)
	}
	ijazah := func() *models.ProgramIjazah {
		t.Helper()
		d, err := f.programs.Detail(f.programID)
		require.NoError(t, err)
		require.Len(t, d.Peserta, 1)
		return d.Peserta[0].Ijazah
	}

	// S1, S2, S4: a missed session breaks the run.
	hadir(0, true)
	hadir(1, true)
	hadir(3, true)
	require.Nil(t, ijazah())

	// S3 completes S2–S3–S4: lulus at once, and the link broadcast is drafted.
	hadir(2, true)
	x := ijazah()
	require.NotNil(t, x)
	require.Equal(t, models.IjazahOtomatis, x.Sumber)
	d, err := f.programs.Detail(f.programID)
	require.NoError(t, err)
	draf := d.IjazahBroadcast.Isi.Draf
	require.NotZero(t, draf)
	require.Zero(t, d.IjazahBroadcast.Unduh)
	again, err := svc.SiapkanBroadcast(ctx, f.programID, 0, false, f.csID)
	require.NoError(t, err)
	require.Equal(t, draf, again, "one draft per batch")

	// An attendance correction removes an automatic mark nobody acted on.
	hadir(2, false)
	require.Nil(t, ijazah())
	hadir(2, true)
	x = ijazah()
	require.NotNil(t, x)

	// The draft sends each participant their own link.
	n, err := bc.Jadwalkan(ctx, draf, f.csID, false)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	rows, _, err := f.querier.ListBroadcastPenerima(ctx, draf, queries.BroadcastPenerimaFilter{}, 10, 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Contains(t, rows[0].Isi, "https://dash.test/ijazah/"+x.Token)
	require.Contains(t, rows[0].Isi, "Kak Ahmad Budi")
	_, err = svc.SiapkanBroadcast(ctx, f.programID, 0, false, f.csID)
	require.ErrorContains(t, err, "sudah dikirimi link")

	// Once the link went out, a correction keeps the mark (the link stays valid).
	hadir(2, false)
	require.NotNil(t, ijazah())
	hadir(2, true)

	// An admin's cancel sticks: the rule does not mark them again.
	require.NoError(t, svc.BatalLulus(ctx, f.programID, orderID, f.csID))
	hadir(0, false)
	hadir(0, true)
	require.Nil(t, ijazah())

	// Marking by hand still works and lifts the exception.
	n, err = svc.TandaiLulus(ctx, f.programID, []int64{orderID}, f.csID)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	x = ijazah()
	require.Equal(t, models.IjazahManual, x.Sumber)
	kecuali, err := f.querier.ListProgramIjazahKecuali(ctx, f.programID)
	require.NoError(t, err)
	require.Empty(t, kecuali)
}

func TestBroadcastLinkIjazahValidasi(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.svc.SetAppURL("https://dash.test")
	batch := int64(0)
	ijazah := models.BroadcastFilter{Peserta: models.BroadcastPesertaFilter{Aktif: true, Program: []int64{1}, Ijazah: true, BatchID: &batch}}
	_, err := f.svc.Buat(ctx, models.BroadcastInput{Judul: "x", DeviceID: "cs-ai", Varian: []string{"Link: {link_ijazah}"},
		Filter: models.BroadcastFilter{Peserta: models.BroadcastPesertaFilter{Aktif: true}}}, 0)
	require.ErrorContains(t, err, "hanya bisa dipakai")
	_, err = f.svc.Buat(ctx, models.BroadcastInput{Judul: "x", DeviceID: "cs-ai", Varian: []string{"Tanpa link"}, Filter: ijazah}, 0)
	require.ErrorContains(t, err, "wajib memuat {link_ijazah}")
	mix := ijazah
	mix.Santri.Aktif = true
	_, err = f.svc.Buat(ctx, models.BroadcastInput{Judul: "x", DeviceID: "cs-ai", Varian: []string{"{link_ijazah}"}, Filter: mix}, 0)
	require.ErrorContains(t, err, "hanya peserta program")
	_, err = f.svc.Buat(ctx, models.BroadcastInput{Judul: "x", DeviceID: "cs-ai", Varian: []string{"Isi data: {link_ijazah}"}, Filter: ijazah}, 0)
	require.NoError(t, err)
}

func TestBroadcastLinkUnduhIjazah(t *testing.T) {
	f := setupSBAF(t)
	ctx := t.Context()
	bc := NewBroadcastService(f.querier, t.TempDir(), []BroadcastDevice{{ID: "cs-ai", Label: "CS AI", Gateway: newFakeBroadcastGowa()}})
	bc.SetAppURL("https://dash.test")
	svc := NewProgramIjazahService(f.querier, t.TempDir())
	svc.SetBroadcast(bc)
	kirim := func(id int64) queries.BroadcastPenerima {
		t.Helper()
		n, err := bc.Jadwalkan(ctx, id, f.csID, false)
		require.NoError(t, err)
		require.Equal(t, 1, n)
		rows, _, err := f.querier.ListBroadcastPenerima(ctx, id, queries.BroadcastPenerimaFilter{}, 10, 0)
		require.NoError(t, err)
		require.Len(t, rows, 1)
		return rows[0]
	}
	unduh := func() IjazahBroadcastBatch {
		t.Helper()
		st, err := svc.StatusBroadcast(ctx, f.programID, 0)
		require.NoError(t, err)
		require.True(t, st.Siap)
		return st.Unduh
	}

	orderID, err := f.service.DaftarkanPeserta(ctx, f.leadID, f.csID, models.LeadPesertaRequest{JenisKelamin: "L"})
	require.NoError(t, err)
	_, err = svc.TandaiLulus(ctx, f.programID, []int64{orderID}, f.csID)
	require.NoError(t, err)
	isi, err := svc.SiapkanBroadcast(ctx, f.programID, 0, false, f.csID)
	require.NoError(t, err)
	kirim(isi) // the form link went out earlier; it is the same URL

	x, err := f.querier.GetProgramIjazah(ctx, orderID)
	require.NoError(t, err)
	require.NoError(t, svc.Kirim(ctx, x.Token, dataIjazah(), bytes.NewReader(fotoJPEG(t, 300, 400))))
	require.NoError(t, svc.SimpanGuru(ctx, f.programID, 0, "samai", guruLengkap(t), f.csID))
	require.Zero(t, unduh(), "data not approved yet")

	require.NoError(t, svc.Setujui(ctx, f.programID, orderID, f.csID))
	require.Equal(t, IjazahBroadcastBatch{Penerima: 1}, unduh())

	// The AI can count and draft for this audience, but never sees the link.
	agent := NewAIAgentService(f.querier, nil, nil, nil, nil, nil, f.service, nil, nil)
	agent.SetLayananBroadcast(bc)
	cs := aiPenulis("cs", f.csID)
	cs.CanReadContact = true
	audiens := fiturCall(t, agent, cs, "cek_audiens_broadcast", map[string]any{"filter": map[string]any{
		"peserta": map[string]any{"aktif": true, "program_ids": []int64{f.programID}, "ijazah_unduh": true}}})
	raw, err := json.Marshal(audiens)
	require.NoError(t, err)
	require.EqualValues(t, 1, audiens["total"])
	require.NotContains(t, string(raw), x.Token)

	// Without complete teacher data there is nothing to download.
	_, err = f.db.Exec(`UPDATE program_ijazah_guru SET tanggal = ''`)
	require.NoError(t, err)
	require.Zero(t, unduh())
	_, err = svc.SiapkanBroadcast(ctx, f.programID, 0, true, f.csID)
	require.ErrorContains(t, err, "data guru lengkap")
	_, err = f.db.Exec(`UPDATE program_ijazah_guru SET tanggal = '2026-12-08'`)
	require.NoError(t, err)

	id, err := svc.SiapkanBroadcast(ctx, f.programID, 0, true, f.csID)
	require.NoError(t, err)
	require.NotEqual(t, isi, id)
	require.Equal(t, IjazahBroadcastBatch{Draf: id}, unduh())
	again, err := svc.SiapkanBroadcast(ctx, f.programID, 0, true, f.csID)
	require.NoError(t, err)
	require.Equal(t, id, again, "one draft per batch")

	row := kirim(id)
	require.Contains(t, row.Isi, "https://dash.test/ijazah/"+x.Token)
	require.Contains(t, row.Isi, "sudah jadi")
	require.Zero(t, unduh(), "nobody gets the download link twice")

	both := filterBroadcastIjazah(f.programID, 0, true)
	both.Peserta.Ijazah = true
	_, err = bc.Pratinjau(ctx, both, 0)
	require.ErrorContains(t, err, "pilih salah satu")
}
