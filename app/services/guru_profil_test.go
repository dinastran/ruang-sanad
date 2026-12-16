package services

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func setupGuruProfil(t *testing.T) (*GuruProfilService, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	for _, st := range []string{
		`INSERT INTO users (id,email,name,password,role) VALUES (1,'ko@x.id','Koor','x','koordinator_guru')`,
		`INSERT INTO guru (id,nama,jenis_kelamin,is_aktif,no_wa,email) VALUES
		 (1,'Nurul Khotimah','P',1,'','nurul@mail.id'),
		 (2,'Pasha Perdana','L',1,'083192227461',''),
		 (3,'Risma Handayani','P',1,'',''),
		 (4,'Ahmad Fauzi','L',1,'',''),
		 (5,'Ahmad Fauzan','L',1,'','')`,
	} {
		_, err := db.Exec(st)
		require.NoError(t, err, st)
	}
	dir := t.TempDir()
	s := NewGuruProfilService(queries.NewQuerier(db), filepath.Join(dir, "foto"), filepath.Join(dir, "dokumen"))
	s.now = func() time.Time { return time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC) }
	return s, db
}

func TestParseIsianFormGuru(t *testing.T) {
	for in, want := range map[string][2]string{
		"Lampung, 14 September 1996":   {"Lampung", "1996-09-14"},
		"Bandung,20 September 2000":    {"Bandung", "2000-09-20"},
		"Garut 05 juni 1997":           {"Garut", "1997-06-05"},
		"Bengkulu Selatan 07-Mei-2000": {"Bengkulu Selatan", "2000-05-07"},
		"Depok, 3/2/1995":              {"Depok", "1995-02-03"},
	} {
		tempat, tgl, ok := parseTTL(in)
		require.True(t, ok, in)
		require.Equal(t, want, [2]string{tempat, tgl}, in)
	}
	tempat, tgl, ok := parseTTL("Jakarta, 16 Noviyanti 1997")
	require.False(t, ok, "unknown month is not guessed")
	require.Equal(t, "Jakarta, 16 Noviyanti 1997", tempat)
	require.Empty(t, tgl)
	_, _, ok = parseTTL("Bogor, 31 Februari 1990")
	require.False(t, ok)

	for in, want := range map[string]string{"Menikah ": "menikah", "Lajang": "lajang", "Single mom": "cerai", "Belum menikah": "lajang"} {
		got, ok := parseStatusNikah(in)
		require.True(t, ok, in)
		require.Equal(t, want, got, in)
	}
	_, ok = parseStatusNikah("Guru Tetap")
	require.False(t, ok)

	for in, want := range map[string]float64{"4 juz": 4, "telah menyetorkan sebanyak 26 Juz": 26, "bismillah 15 Juz": 15, "20": 20, "2,5 juz": 2.5, "1/2 juz": 0.5} {
		got, ok := parseHafalan(in)
		require.True(t, ok, in)
		require.Equal(t, want, *got, in)
	}
	for _, in := range []string{"Juz 30 ", "Sedang masuk juz 29", "40 juz"} {
		_, ok := parseHafalan(in)
		require.False(t, ok, in)
	}

	b, ok := parseBahasa("Arab pasif,Inggris aktif")
	require.True(t, ok)
	require.Equal(t, []models.GuruBahasa{{Bahasa: "Arab", Tingkat: "pasif"}, {Bahasa: "Inggris", Tingkat: "aktif"}}, b)
	b, ok = parseBahasa("sedikit bahasa arab dasar")
	require.False(t, ok, "level unclear")
	require.Equal(t, "pasif", b[0].Tingkat)

	require.Equal(t, "08954129060", normalisasiWA("+62 895-4129-060"))
	require.Equal(t, "1CFTHTCBoH9xkF-67c-KWiPWCwhMdTj36", driveFileID("https://drive.google.com/open?id=1CFTHTCBoH9xkF-67c-KWiPWCwhMdTj36"))
}

func TestGuruProfilSimpanValidasi(t *testing.T) {
	s, _ := setupGuruProfil(t)
	ctx := context.Background()
	p, err := s.Get(ctx, 1)
	require.NoError(t, err)
	require.Empty(t, p.Bahasa)

	h := 30.5
	require.ErrorIs(t, s.Simpan(ctx, 1, 1, models.GuruProfil{HafalanJuz: &h}), ErrGuruProfil)
	require.ErrorIs(t, s.Simpan(ctx, 1, 1, models.GuruProfil{TanggalLahir: "2030-01-01"}), ErrGuruProfil)
	require.ErrorIs(t, s.Simpan(ctx, 1, 1, models.GuruProfil{StatusNikah: "guru_tetap"}), ErrGuruProfil)
	require.ErrorIs(t, s.Simpan(ctx, 1, 1, models.GuruProfil{Bahasa: []models.GuruBahasa{{Bahasa: "Arab", Tingkat: "fasih"}}}), ErrGuruProfil)
	require.ErrorIs(t, s.Simpan(ctx, 1, 99, models.GuruProfil{}), ErrGuruProfil)

	h = 4.5
	require.NoError(t, s.Simpan(ctx, 1, 1, models.GuruProfil{
		TempatLahir: " Lampung ", TanggalLahir: "1996-09-14", StatusNikah: "menikah", HafalanJuz: &h,
		Bahasa: []models.GuruBahasa{{Bahasa: "Arab", Tingkat: "pasif"}, {Bahasa: "arab", Tingkat: "aktif"}, {Bahasa: " "}},
	}))
	p, err = s.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "Lampung", p.TempatLahir)
	require.Equal(t, 4.5, *p.HafalanJuz)
	require.Equal(t, []models.GuruBahasa{{Bahasa: "Arab", Tingkat: "pasif"}}, p.Bahasa, "duplicates and blanks dropped")
	require.Equal(t, "manual", p.Sumber)
}

func TestGuruFieldTambahan(t *testing.T) {
	s, _ := setupGuruProfil(t)
	ctx := context.Background()
	f := func(xs ...string) []models.GuruFieldTambahan {
		out := []models.GuruFieldTambahan{}
		for i := 0; i+1 < len(xs); i += 2 {
			out = append(out, models.GuruFieldTambahan{Label: xs[i], Isi: xs[i+1]})
		}
		return out
	}
	require.ErrorIs(t, s.Simpan(ctx, 1, 1, models.GuruProfil{FieldTambahan: f("", "isi tanpa nama")}), ErrGuruProfil)
	require.ErrorIs(t, s.Simpan(ctx, 1, 1, models.GuruProfil{FieldTambahan: f("Prestasi", "a", "prestasi ", "b")}), ErrGuruProfil)

	require.NoError(t, s.Simpan(ctx, 1, 1, models.GuruProfil{
		FieldTambahan: f("  Prestasi ", "Juara 1 MTQ\r\n2020 ", "", "", "Pendidikan  non formal", ""),
	}))
	p, err := s.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, f("Prestasi", "Juara 1 MTQ\n2020", "Pendidikan non formal", ""), p.FieldTambahan, "trimmed, blank row dropped, order kept")

	// A save that does not send the fields (older form) keeps them.
	require.NoError(t, s.Simpan(ctx, 1, 1, models.GuruProfil{Domisili: "Bandung"}))
	p, _ = s.Get(ctx, 1)
	require.Len(t, p.FieldTambahan, 2)
	// An empty list clears them.
	require.NoError(t, s.Simpan(ctx, 1, 1, models.GuruProfil{FieldTambahan: f()}))
	p, _ = s.Get(ctx, 1)
	require.Empty(t, p.FieldTambahan)

	require.NoError(t, s.Simpan(ctx, 1, 1, models.GuruProfil{FieldTambahan: f("Prestasi", "x", "Organisasi", "y")}))
	require.NoError(t, s.Simpan(ctx, 1, 2, models.GuruProfil{FieldTambahan: f("prestasi", "z")}))
	label, err := s.LabelFieldTambahan(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"Prestasi", "Organisasi"}, label, "most used first, case-insensitive")
}

var pngKecil = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82")

func TestGuruFotoDanDokumen(t *testing.T) {
	s, db := setupGuruProfil(t)
	ctx := context.Background()

	_, err := s.SimpanFoto(ctx, 1, strings.NewReader("<html>bukan gambar</html>"))
	require.ErrorIs(t, err, ErrGuruProfil)
	url1, err := s.SimpanFoto(ctx, 1, bytes.NewReader(pngKecil))
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(url1, GuruFotoURLPrefix))
	url2, err := s.SimpanFoto(ctx, 1, bytes.NewReader(pngKecil))
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(s.fotoDir, filepath.Base(url1)))
	require.True(t, os.IsNotExist(err), "old photo removed")
	var foto string
	require.NoError(t, db.QueryRow(`SELECT foto FROM guru WHERE id = 1`).Scan(&foto))
	require.Equal(t, url2, foto)

	_, err = s.UnggahDokumen(ctx, 1, 1, "ktp", "ktp.pdf", "", bytes.NewReader([]byte("%PDF-1.4 x")))
	require.ErrorIs(t, err, ErrGuruProfil, "jenis not allowed")
	_, err = s.UnggahDokumen(ctx, 1, 1, "cv", "cv.exe", "", strings.NewReader("MZ\x90\x00 binary"))
	require.ErrorIs(t, err, ErrGuruProfil, "type sniffed, not trusted from the name")
	id, err := s.UnggahDokumen(ctx, 1, 1, "sanad", "../../Syahadah \"Hafs\".pdf", "Syahadah riwayat Hafs", bytes.NewReader([]byte("%PDF-1.4 isi")))
	require.NoError(t, err)

	list, err := s.ListDokumen(ctx, 1)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "Syahadah Hafs.pdf", list[0].NamaFile)
	require.Equal(t, "application/pdf", list[0].Mime)
	require.Equal(t, "Koor", list[0].Uploader)

	path, mime, _, err := s.BukaDokumen(ctx, 1, id)
	require.NoError(t, err)
	require.Equal(t, "application/pdf", mime)
	require.True(t, strings.HasPrefix(path, s.dokumenDir))
	_, _, _, err = s.BukaDokumen(ctx, 2, id)
	require.ErrorIs(t, err, ErrGuruDokumenTakAda, "another guru's document")

	require.NoError(t, s.HapusDokumen(ctx, 1, id))
	_, err = os.Stat(path)
	require.True(t, os.IsNotExist(err))
}

const csvFormGuru = "Timestamp,Email Address,Nama Lengkap,Tempat Tanggal Lahir,Status,Domisili,Nomor Whatspp,Email,Foto Profil,Summary/Profil Profesional Singkat,Pengalaman Mengajar,Riwayat Pendidikan,Sanad dan Riwayat Al-Qur'an yang dimiliki,Hafalan Al-Qur'an,Bahasa\n" +
	"16/10/2026 15:19:05,nurul@mail.id,Nurul Khotimah,\"Lampung, 14 September 1996\",Menikah,Kalimantan Timur,0895 4129 06030,nurul@mail.id,https://drive.google.com/open?id=FOTO1aaaaaaaaaa,Pengajar tahsin online,\"Mengajar TK\nMengajar privat\",SMK,Sanad Hafs,4 juz,Arab Pasif\n" +
	"16/10/2026 15:38:25,pasha@mail.id,Pasha Perdana Al-Ravin,\"Bandung,20 September 2000\",Lajang,Bandung,+62 831-9222-7461,pasha@mail.id,https://drive.google.com/open?id=FOTO2bbbbbbbbbb,Guru tahsin 8 tahun,Mengajar 8 tahun,Sarjana,Qiraat Ashim,5 juz,\"Arab pasif,Inggris aktif\"\n" +
	"16/10/2026 16:32:20,risma@mail.id,Ustadzah Risma handayani,Garut 05 juni 1997,Guru Tetap,Bandung,085352983276,risma@mail.id,,Guru tahsin muslimah,,,,Juz 30,Arab Pasif\n" +
	"17/10/2026 08:00:00,risma@mail.id,Risma Handayani,Garut 05 juni 1997,Menikah,Bandung,085352983276,risma@mail.id,https://drive.google.com/open?id=FOTO3cccccccccc,Versi terbaru,,,,30 juz,Arab Pasif\n" +
	"17/10/2026 09:00:00,x@mail.id,Ahmad Fa,Bogor 1 Januari 1990,Menikah,Bogor,0811,x@mail.id,,,,,,,\n" +
	"17/10/2026 10:00:00,y@mail.id,Orang Baru,Bogor 1 Januari 1990,Menikah,Bogor,0812,y@mail.id,,,,,,,\n"

func TestImporFormGuru(t *testing.T) {
	s, db := setupGuruProfil(t)
	ctx := context.Background()

	pr, err := s.PratinjauImpor(ctx, strings.NewReader(csvFormGuru))
	require.NoError(t, err)
	require.Len(t, pr.Baris, 6)
	b := pr.Baris
	require.Equal(t, int64(1), b[0].GuruID)
	require.Equal(t, "email", b[0].Cocok)
	require.Equal(t, int64(2), b[1].GuruID)
	require.Equal(t, "no_wa", b[1].Cocok)
	require.Equal(t, int64(3), b[2].GuruID)
	require.Equal(t, "nama", b[2].Cocok, "Ustadzah prefix ignored")
	require.True(t, b[2].Diganti, "older answer of the same guru")
	require.False(t, b[3].Diganti)
	require.NotEmpty(t, b[2].Peringatan)
	require.Zero(t, b[4].GuruID, "Ahmad Fa matches two guru: not guessed")
	require.Zero(t, b[5].GuruID)
	require.Equal(t, 4, pr.Cocok)
	require.Len(t, pr.Guru, 5)

	// Drive: FOTO1 is public, FOTO2 is private (sign-in page).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id") == "FOTO1aaaaaaaaaa" {
			_, _ = w.Write(pngKecil)
			return
		}
		_, _ = w.Write([]byte("<html>Sign in</html>"))
	}))
	defer srv.Close()
	asli := driveUnduhURL
	driveUnduhURL = func(id string) string { return srv.URL + "/?id=" + id }
	defer func() { driveUnduhURL = asli }()

	// Row 6 (Ahmad Fa) assigned to guru 4 by hand; row 7 skipped.
	_, err = s.TerapkanImpor(ctx, 1, strings.NewReader(csvFormGuru), map[int]int64{6: 99}, true)
	require.ErrorIs(t, err, ErrGuruProfil)
	hasil, err := s.TerapkanImpor(ctx, 1, strings.NewReader(csvFormGuru), map[int]int64{6: 4, 7: 0}, true)
	require.NoError(t, err)
	require.Equal(t, 4, hasil.Diperbarui)
	require.Equal(t, 2, hasil.Dilewati, "older Risma answer and row 7")
	require.Equal(t, 1, hasil.FotoDiunduh)
	require.Equal(t, []string{"Pasha Perdana", "Risma Handayani"}, hasil.FotoGagal)

	p, err := s.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "Lampung", p.TempatLahir)
	require.Equal(t, "1996-09-14", p.TanggalLahir)
	require.Equal(t, "menikah", p.StatusNikah)
	require.Equal(t, 4.0, *p.HafalanJuz)
	require.Equal(t, "Mengajar TK\nMengajar privat", p.PengalamanMengajar)
	require.Equal(t, "impor_form", p.Sumber)

	p, _ = s.Get(ctx, 3)
	require.Equal(t, "Versi terbaru", p.Ringkasan, "newest answer wins")
	require.Equal(t, 30.0, *p.HafalanJuz)

	var noWa, email, foto string
	require.NoError(t, db.QueryRow(`SELECT no_wa, email, foto FROM guru WHERE id = 1`).Scan(&noWa, &email, &foto))
	require.Equal(t, "0895412906030", noWa, "empty WA filled from the form")
	require.Equal(t, "nurul@mail.id", email)
	require.True(t, strings.HasPrefix(foto, GuruFotoURLPrefix))
	require.NoError(t, db.QueryRow(`SELECT no_wa, email FROM guru WHERE id = 2`).Scan(&noWa, &email))
	require.Equal(t, "083192227461", noWa, "existing WA kept")
	require.Equal(t, "pasha@mail.id", email)

	// Re-import keeps manual edits of fields the form left empty.
	require.NoError(t, s.Simpan(ctx, 1, 4, models.GuruProfil{Sanad: "Diisi koordinator"}))
	_, err = s.TerapkanImpor(ctx, 1, strings.NewReader(csvFormGuru), map[int]int64{6: 4}, false)
	require.NoError(t, err)
	p, _ = s.Get(ctx, 4)
	require.Equal(t, "Diisi koordinator", p.Sanad)
	require.Equal(t, "Bogor", p.Domisili)
}

func TestGuruHafalanPerJuz(t *testing.T) {
	s, db := setupGuruProfil(t)
	ctx := context.Background()

	// A count saved before the per-juz list stays as an unspecified count.
	_, err := db.Exec(`INSERT INTO guru_profil (guru_id, hafalan_juz) VALUES (2, 27)`)
	require.NoError(t, err)
	p, err := s.Get(ctx, 2)
	require.NoError(t, err)
	require.Equal(t, 27.0, *p.HafalanJuz)
	require.Equal(t, []int{}, p.HafalanJuzDaftar)

	require.ErrorIs(t, s.Simpan(ctx, 1, 1, models.GuruProfil{HafalanJuzDaftar: []int{0}}), ErrGuruProfil)
	require.ErrorIs(t, s.Simpan(ctx, 1, 1, models.GuruProfil{HafalanJuzDaftar: []int{31}}), ErrGuruProfil)

	// The list is sorted, deduplicated, and decides the count.
	lama := 27.0
	require.NoError(t, s.Simpan(ctx, 1, 1, models.GuruProfil{HafalanJuz: &lama, HafalanJuzDaftar: []int{30, 1, 29, 2, 30, 3}}))
	p, err = s.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, []int{1, 2, 3, 29, 30}, p.HafalanJuzDaftar)
	require.Equal(t, 5.0, *p.HafalanJuz)

	semua := make([]int, 30)
	for i := range semua {
		semua[i] = i + 1
	}
	require.NoError(t, s.Simpan(ctx, 1, 1, models.GuruProfil{HafalanJuzDaftar: semua}))
	p, err = s.Get(ctx, 1)
	require.NoError(t, err)
	require.Len(t, p.HafalanJuzDaftar, 30)
	require.Equal(t, 30.0, *p.HafalanJuz)

	// Clearing the list and the count clears the hafalan.
	require.NoError(t, s.Simpan(ctx, 1, 1, models.GuruProfil{}))
	p, err = s.Get(ctx, 1)
	require.NoError(t, err)
	require.Nil(t, p.HafalanJuz)
	require.Equal(t, []int{}, p.HafalanJuzDaftar)
}

func TestJenisAudio(t *testing.T) {
	for nama, c := range map[string]struct {
		data      []byte
		mime, ext string
	}{
		"VN WhatsApp (ogg/opus)": {[]byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00OpusHead"), "audio/ogg", ".ogg"},
		"mp3 dengan ID3":         {[]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), "audio/mpeg", ".mp3"},
		"mp3 tanpa ID3":          {[]byte("\xFF\xFB\x90\x64\x00\x00\x00\x00"), "audio/mpeg", ".mp3"},
		"aac (ADTS)":             {[]byte("\xFF\xF1\x50\x80\x00\x1F\xFC"), "audio/aac", ".aac"},
		"m4a":                    {[]byte("\x00\x00\x00\x20ftypM4A \x00\x00\x00\x00M4A mp42isom\x00\x00\x00\x00"), "audio/mp4", ".m4a"},
		"wav":                    {[]byte("RIFF\x24\x00\x00\x00WAVEfmt "), "audio/wav", ".wav"},
		"webm (rekaman browser)": {[]byte("\x1A\x45\xDF\xA3\x9F\x42\x86\x81"), "audio/webm", ".webm"},
	} {
		mime, ext := jenisAudio(c.data)
		require.Equal(t, c.mime, mime, nama)
		require.Equal(t, c.ext, ext, nama)
	}
	for nama, data := range map[string][]byte{
		"pdf":  []byte("%PDF-1.4 x"),
		"html": []byte("<html><script>alert(1)</script></html>"),
		"png":  pngKecil,
		"exe":  []byte("MZ\x90\x00 binary"),
		"teks": []byte("bukan audio"),
	} {
		mime, _ := jenisAudio(data)
		require.Empty(t, mime, nama)
	}
}

func TestGuruRekamanBacaan(t *testing.T) {
	s, _ := setupGuruProfil(t)
	ctx := context.Background()
	ogg := []byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00OpusHead isi")

	_, err := s.UnggahRekaman(ctx, 1, 1, "x.pdf", "", bytes.NewReader([]byte("%PDF-1.4 x")))
	require.ErrorIs(t, err, ErrGuruProfil, "only audio")
	_, err = s.UnggahRekaman(ctx, 1, 99, "vn.opus", "", bytes.NewReader(ogg))
	require.ErrorIs(t, err, ErrGuruProfil, "unknown guru")
	_, err = s.UnggahRekaman(ctx, 1, 1, "vn.opus", "", bytes.NewReader(make([]byte, guruRekamanMaks+1)))
	require.ErrorIs(t, err, ErrGuruProfil, "too big")

	id, err := s.UnggahRekaman(ctx, 1, 1, "PTT-20261211-WA0003.opus", "Al-Fatihah", bytes.NewReader(ogg))
	require.NoError(t, err)
	docID, err := s.UnggahDokumen(ctx, 1, 1, "cv", "cv.pdf", "", bytes.NewReader([]byte("%PDF-1.4 cv")))
	require.NoError(t, err)

	rek, err := s.ListRekaman(ctx, 1)
	require.NoError(t, err)
	require.Len(t, rek, 1)
	require.Equal(t, "PTT-20261211-WA0003.opus", rek[0].NamaFile)
	require.Equal(t, "audio/ogg", rek[0].Mime)
	require.Equal(t, "Al-Fatihah", rek[0].Keterangan)
	dok, err := s.ListDokumen(ctx, 1)
	require.NoError(t, err)
	require.Len(t, dok, 1, "recordings are not listed as documents")
	require.Equal(t, docID, dok[0].ID)

	path, mime, _, err := s.BukaRekaman(ctx, 1, id)
	require.NoError(t, err)
	require.Equal(t, "audio/ogg", mime)
	require.True(t, strings.HasSuffix(path, ".ogg"))
	_, _, _, err = s.BukaRekaman(ctx, 2, id)
	require.ErrorIs(t, err, ErrGuruRekamanTakAda, "another guru's recording")
	_, _, _, err = s.BukaRekaman(ctx, 1, docID)
	require.ErrorIs(t, err, ErrGuruRekamanTakAda, "a document is not a recording")
	_, _, _, err = s.BukaDokumen(ctx, 1, id)
	require.ErrorIs(t, err, ErrGuruDokumenTakAda, "a recording is not a document")
	require.ErrorIs(t, s.HapusDokumen(ctx, 1, id), ErrGuruDokumenTakAda)

	for i := 1; i < guruRekamanPerGuru; i++ {
		_, err = s.UnggahRekaman(ctx, 1, 1, "vn.opus", "", bytes.NewReader(ogg))
		require.NoError(t, err)
	}
	_, err = s.UnggahRekaman(ctx, 1, 1, "vn.opus", "", bytes.NewReader(ogg))
	require.ErrorIs(t, err, ErrGuruProfil, "limit per guru")

	require.NoError(t, s.HapusRekaman(ctx, 1, id))
	_, err = os.Stat(path)
	require.True(t, os.IsNotExist(err))
}
