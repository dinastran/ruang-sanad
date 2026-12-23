package services

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func fileXLSX(t *testing.T, baris ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, b := range baris {
		require.NoError(t, f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &b))
	}
	var buf bytes.Buffer
	require.NoError(t, f.Write(&buf))
	return buf.Bytes()
}

func nomorKontak(list []models.BroadcastKontak) []string {
	out := []string{}
	for _, k := range list {
		out = append(out, k.Phone)
	}
	return out
}

func TestBacaKontakXLSX(t *testing.T) {
	got, err := bacaKontakFile(fileXLSX(t,
		[]any{"Nomor WA", "Nama", "Program"},
		[]any{int64(6281234567890), " Siti  Aminah ", "Kelas Tajwid"}, // Excel menyimpan nomor sebagai angka
		[]any{"0812-3456-7891", "Budi"},
		[]any{},
		[]any{"081234567890", "Dobel"},
		[]any{"12345", "Pendek"},
		[]any{"", "Tanpa nomor"},
		[]any{"+62 813 0000 0001"},
	))
	require.NoError(t, err)
	require.Equal(t, []models.BroadcastKontak{
		{Phone: "6281234567890", Nama: "Siti Aminah", Program: "Kelas Tajwid"},
		{Phone: "6281234567891", Nama: "Budi"},
		{Phone: "6281300000001"},
	}, got.Kontak)
	require.Equal(t, 1, got.Dobel)
	require.Len(t, got.Salah, 2)
	require.Equal(t, 6, got.Salah[0].Baris, "nomor baris sama dengan di Excel, baris kosong ikut dihitung")
	require.Equal(t, "Pendek", got.Salah[0].Nama)
	require.Equal(t, 7, got.Salah[1].Baris)
}

func TestBacaKontakCSV(t *testing.T) {
	// Excel berbahasa Indonesia menyimpan CSV dengan titik koma dan BOM.
	got, err := bacaKontakFile([]byte("\ufeffNo WhatsApp;Nama Lengkap\r\n081234567890;\"Siti; Aminah\"\r\n\r\n6,28123E+12;Rusak\r\n"))
	require.NoError(t, err)
	require.Equal(t, []models.BroadcastKontak{{Phone: "6281234567890", Nama: "Siti; Aminah"}}, got.Kontak)
	require.Len(t, got.Salah, 1)
	require.Equal(t, 4, got.Salah[0].Baris)
	require.Contains(t, got.Salah[0].Alasan, "Excel")

	got, err = bacaKontakFile([]byte("nama,nomor_wa\nBudi,'081234567891\nAni,6281234567892.0\nLuar,006591234567\nDua,08123456789 / 08123456780\nHuruf,08123456789 istri\n"))
	require.NoError(t, err)
	require.Equal(t, []string{"6281234567891", "6281234567892", "6591234567"}, nomorKontak(got.Kontak))
	require.Len(t, got.Salah, 2, "sel berisi dua nomor atau huruf ditolak, tidak ditebak")

	got, err = bacaKontakFile([]byte("nomor_wa,nama\n081234567890,Ren\xe9\n"))
	require.NoError(t, err)
	require.Equal(t, "René", got.Kontak[0].Nama, "CSV bukan UTF-8")
}

func TestNomorKontakNotasiIlmiah(t *testing.T) {
	p, alasan := nomorKontakImpor("6.281234567890E+12")
	require.Equal(t, "6281234567890", p, alasan)
	for _, rusak := range []string{"6.28123E+12", "6,28E+12", "8.12E10"} {
		p, alasan = nomorKontakImpor(rusak)
		require.Empty(t, p, rusak)
		require.Contains(t, alasan, "Excel")
	}
}

func TestBacaKontakDitolak(t *testing.T) {
	banyak := func(n int) []byte {
		var b strings.Builder
		b.WriteString("nomor_wa\n")
		for i := range n {
			fmt.Fprintf(&b, "0812%08d\n", i)
		}
		return []byte(b.String())
	}
	got, err := bacaKontakFile(banyak(5000))
	require.NoError(t, err)
	require.Len(t, got.Kontak, 5000)
	for nama, data := range map[string][]byte{
		"terlalu banyak": banyak(5001),
		"tanpa kolom":    []byte("telp rumah,nama\n081234567890,Budi\n"),
		"tanpa header":   []byte("081234567890,Budi\n"),
		"kosong":         {},
		"xls lama":       []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1isi"),
		"biner":          []byte("PK\x03\x04bukan xlsx"),
		"utf16":          []byte("\xff\xfen\x00o\x00"),
		"terlalu besar":  bytes.Repeat([]byte("a"), broadcastMaxFileKontak+1),
	} {
		_, err := bacaKontakFile(data)
		require.ErrorIs(t, err, ErrBroadcastInvalid, nama)
	}
}

func TestTemplateKontakTerbaca(t *testing.T) {
	data, err := TemplateKontak()
	require.NoError(t, err)
	got, err := bacaKontakFile(data)
	require.NoError(t, err)
	require.Empty(t, got.Kontak, "contoh di lembar Petunjuk tidak boleh ikut terkirim")
	require.Empty(t, got.Salah)

	// Diisi seperti pengguna: nomor berawalan 0 tetap utuh.
	f, err := excelize.OpenReader(bytes.NewReader(data))
	require.NoError(t, err)
	defer f.Close()
	require.NoError(t, f.SetSheetRow("Kontak", "A2", &[]any{"081234567890", "Siti", ""}))
	var buf bytes.Buffer
	require.NoError(t, f.Write(&buf))
	got, err = bacaKontakFile(buf.Bytes())
	require.NoError(t, err)
	require.Equal(t, []models.BroadcastKontak{{Phone: "6281234567890", Nama: "Siti"}}, got.Kontak)
}

func TestDaftarKontak(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628111100001@s.whatsapp.net', '', 'Lead')`)
	f.exec(t, `INSERT INTO santri (nama, no_wa) VALUES ('Santri', '0811 1100 002')`)
	file := []byte("nomor_wa,nama,program\n08111100001,Lead,\n08111100002,Santri,\n08111100003,Orang Baru,Kelas A\n08111100003,Dobel,\n1,Salah,\n")

	p, err := f.svc.PratinjauKontak(ctx, file)
	require.NoError(t, err)
	require.Equal(t, 3, p.Valid)
	require.Equal(t, 1, p.Dobel)
	require.Equal(t, 1, p.SalahTotal)
	require.Equal(t, 1, p.BelumDikenal, "lead dan santri sudah dikenal")
	daftar, err := f.svc.DaftarKontak(ctx)
	require.NoError(t, err)
	require.Empty(t, daftar, "pratinjau tidak menyimpan")

	h, err := f.svc.ImporKontak(ctx, file, 0, "  Alumni 2025 ", 0)
	require.NoError(t, err)
	require.Equal(t, "Alumni 2025", h.Daftar.Nama)
	require.EqualValues(t, 3, h.Daftar.Jumlah)
	require.EqualValues(t, 3, h.Baru)
	id := h.Daftar.ID

	_, err = f.svc.ImporKontak(ctx, file, 0, "alumni 2025", 0)
	require.ErrorIs(t, err, ErrBroadcastInvalid, "nama daftar dobel")
	_, err = f.svc.ImporKontak(ctx, file, 0, " ", 0)
	require.ErrorIs(t, err, ErrBroadcastInvalid)
	_, err = f.svc.ImporKontak(ctx, []byte("nomor_wa\n1\n"), 0, "Kosong", 0)
	require.ErrorIs(t, err, ErrBroadcastInvalid, "file tanpa nomor valid")
	_, err = f.svc.ImporKontak(ctx, file, 999, "", 0)
	require.Error(t, err)

	h, err = f.svc.ImporKontak(ctx, []byte("nomor_wa,nama\n08111100003,\n08111100002,Nama Baru\n08111100004,Empat\n"), id, "", 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, h.Baru)
	require.EqualValues(t, 2, h.SudahAda)
	require.EqualValues(t, 4, h.Daftar.Jumlah)

	_, isi, total, err := f.svc.IsiDaftarKontak(ctx, id, "", 1)
	require.NoError(t, err)
	require.EqualValues(t, 4, total)
	nama := map[string]models.BroadcastKontak{}
	for _, k := range isi {
		nama[k.Phone] = k
	}
	require.Equal(t, "Orang Baru", nama["628111100003"].Nama, "nama kosong tidak menimpa")
	require.Equal(t, "Kelas A", nama["628111100003"].Program)
	require.Equal(t, "Nama Baru", nama["628111100002"].Nama)

	for _, cari := range []string{"empat", "0811-1100-004", "628111100004"} {
		_, isi, _, err = f.svc.IsiDaftarKontak(ctx, id, cari, 1)
		require.NoError(t, err)
		require.Len(t, isi, 1, cari)
	}
	_, isi, _, err = f.svc.IsiDaftarKontak(ctx, id, "%", 1)
	require.NoError(t, err)
	require.Empty(t, isi, "tanda % bukan wildcard")
	_, isi, _, err = f.svc.IsiDaftarKontak(ctx, id, "Kelas 1", 1)
	require.NoError(t, err)
	require.Empty(t, isi, "angka di dalam nama tidak dicari sebagai nomor")

	require.NoError(t, f.svc.HapusKontak(ctx, id, nama["628111100001"].ID))
	_, _, total, err = f.svc.IsiDaftarKontak(ctx, id, "", 1)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)

	require.NoError(t, f.svc.HapusDaftarKontak(ctx, id))
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM broadcast_kontak`).Scan(&n))
	require.Zero(t, n, "isi ikut terhapus")
	require.Error(t, f.svc.HapusDaftarKontak(ctx, id))
}

func TestMigrasiPenerimaImpor(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	defer db.Close()
	dir := filepath.Join("..", "..", "migrations")
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.UpTo(db, dir, 197))
	exec := func(q string) {
		t.Helper()
		_, err := db.Exec(q)
		require.NoError(t, err)
	}
	exec(`INSERT INTO broadcasts (id, judul, device_id) VALUES (1, 'Lama', 'cs-ai')`)
	exec(`INSERT INTO broadcast_penerima (id, broadcast_id, phone, nama, jenis, isi, status, kunci, siap_at, tahap_awal) VALUES (7, 1, '628111', 'A', 'santri', 'halo', 'terkirim', 'bc-1-7-1', '2026-12-01 00:00:00', 'baru')`)
	exec(`INSERT INTO broadcast_penerima (id, broadcast_id, phone, jenis) VALUES (90, 1, '628112', 'lead')`)
	exec(`DELETE FROM broadcast_penerima WHERE id = 90`)

	cek := func(jenisBaru string) {
		t.Helper()
		var isi, kunci, tahap string
		require.NoError(t, db.QueryRow(`SELECT isi, kunci, tahap_awal FROM broadcast_penerima WHERE id = 7`).Scan(&isi, &kunci, &tahap))
		require.Equal(t, []string{"halo", "bc-1-7-1", "baru"}, []string{isi, kunci, tahap})
		var indeks, fk int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name LIKE 'idx_broadcast_penerima_%'`).Scan(&indeks))
		require.Equal(t, 3, indeks)
		require.NoError(t, db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk))
		require.Equal(t, 1, fk)
		res, err := db.Exec(`INSERT INTO broadcast_penerima (broadcast_id, phone, jenis) VALUES (1, '62899' || ABS(RANDOM()), ?)`, jenisBaru)
		require.NoError(t, err)
		id, _ := res.LastInsertId()
		require.Greater(t, id, int64(90), "id tidak boleh terpakai ulang: dipakai di kunci kirim GOWA")
	}
	require.NoError(t, goose.UpTo(db, dir, 198))
	cek("impor")
	require.NoError(t, goose.DownTo(db, dir, 197))
	cek("lead")
	_, err = db.Exec(`INSERT INTO broadcast_penerima (broadcast_id, phone, jenis) VALUES (1, '62800', 'impor')`)
	require.Error(t, err)
}
