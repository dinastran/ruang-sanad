package services

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// GuruProfilService: the guru's full profile (Kelengkapan Profil Guru form),
// profile photo, and supporting documents (ijazah, sanad, CV).
//
// Photos go to the public storage folder (they are shown on pages, like user
// avatars) under a random name. Documents go to a private folder next to the
// database and are only served through routes that check access.
type GuruProfilService struct {
	querier    *queries.Querier
	fotoDir    string // served at /storage/guru-foto
	dokumenDir string // private
	http       *http.Client
	now        func() time.Time
}

var (
	ErrGuruProfil          = errors.New("profil guru")
	ErrGuruDokumenTakAda   = errors.New("dokumen tidak ditemukan")
	ErrGuruRekamanTakAda   = errors.New("rekaman tidak ditemukan")
	ErrGuruFileTakDidukung = errors.New("jenis file tidak didukung")
)

// guruProfilErr is a validation error whose message is shown to the user.
type guruProfilErr string

func (e guruProfilErr) Error() string { return string(e) }
func (e guruProfilErr) Unwrap() error { return ErrGuruProfil }

const (
	guruFotoMaks       = 3 << 20
	guruDokumenMaks    = 10 << 20
	guruDokumenPerGuru = 30
	guruRekamanMaks    = 20 << 20
	guruRekamanPerGuru = 10
	GuruFotoURLPrefix  = "/storage/guru-foto/"
)

var GuruDokumenJenis = []string{"ijazah", "sanad", "cv"}

// guruJenisRekaman: rekaman suara bacaan guru (VN). Disimpan di tabel
// guru_dokumen dengan jenis ini, tapi tidak ikut daftar dokumen pendukung.
const guruJenisRekaman = "bacaan"

var guruStatusNikah = []string{"lajang", "menikah", "cerai"}

func NewGuruProfilService(querier *queries.Querier, fotoDir, dokumenDir string) *GuruProfilService {
	return &GuruProfilService{querier: querier, fotoDir: fotoDir, dokumenDir: dokumenDir,
		http: &http.Client{Timeout: 15 * time.Second}, now: time.Now}
}

// --- profile -------------------------------------------------------------------

func (s *GuruProfilService) Get(ctx context.Context, guruID int64) (models.GuruProfil, error) {
	row, err := s.querier.GetGuruProfil(ctx, guruID)
	if errors.Is(err, sql.ErrNoRows) {
		return models.GuruProfil{Bahasa: []models.GuruBahasa{}, HafalanJuzDaftar: []int{}, FieldTambahan: []models.GuruFieldTambahan{}}, nil
	}
	if err != nil {
		return models.GuruProfil{}, err
	}
	p := models.GuruProfil{
		TempatLahir: row.TempatLahir, TanggalLahir: row.TanggalLahir, StatusNikah: row.StatusNikah, Domisili: row.Domisili,
		Ringkasan: row.Ringkasan, PengalamanMengajar: row.PengalamanMengajar, RiwayatPendidikan: row.RiwayatPendidikan,
		Sanad: row.Sanad, Sumber: row.Sumber, UpdatedAt: row.UpdatedAt, Bahasa: []models.GuruBahasa{},
		HafalanJuzDaftar: []int{}, FieldTambahan: []models.GuruFieldTambahan{},
	}
	if row.HafalanJuz.Valid {
		v := row.HafalanJuz.Float64
		p.HafalanJuz = &v
	}
	_ = json.Unmarshal([]byte(row.Bahasa), &p.Bahasa)
	_ = json.Unmarshal([]byte(row.HafalanJuzDaftar), &p.HafalanJuzDaftar)
	if p.HafalanJuzDaftar == nil {
		p.HafalanJuzDaftar = []int{}
	}
	_ = json.Unmarshal([]byte(row.FieldTambahan), &p.FieldTambahan)
	if p.FieldTambahan == nil {
		p.FieldTambahan = []models.GuruFieldTambahan{}
	}
	return p, nil
}

// normalisasi trims and validates a profile; the error message is for the user.
func (s *GuruProfilService) normalisasi(p models.GuruProfil) (models.GuruProfil, error) {
	trim := func(v *string, label string, maks int) error {
		*v = strings.TrimSpace(strings.ReplaceAll(*v, "\r\n", "\n"))
		if utf8.RuneCountInString(*v) > maks {
			return guruProfilErr(fmt.Sprintf("%s maksimal %d karakter", label, maks))
		}
		return nil
	}
	for _, f := range []struct {
		v     *string
		label string
		maks  int
	}{
		{&p.TempatLahir, "Tempat lahir", 100}, {&p.Domisili, "Domisili", 200}, {&p.Ringkasan, "Profil singkat", 2000},
		{&p.PengalamanMengajar, "Pengalaman mengajar", 4000}, {&p.RiwayatPendidikan, "Riwayat pendidikan", 4000},
		{&p.Sanad, "Sanad", 4000}, {&p.TanggalLahir, "Tanggal lahir", 10}, {&p.StatusNikah, "Status", 20},
	} {
		if err := trim(f.v, f.label, f.maks); err != nil {
			return p, err
		}
	}
	if p.TanggalLahir != "" {
		t, err := time.Parse("2006-01-02", p.TanggalLahir)
		if err != nil || t.Year() < 1930 || t.After(s.now()) {
			return p, guruProfilErr("Tanggal lahir tidak valid")
		}
	}
	if p.StatusNikah != "" && !containsStr(guruStatusNikah, p.StatusNikah) {
		return p, guruProfilErr("Status pernikahan tidak valid")
	}
	if p.HafalanJuz != nil {
		v := *p.HafalanJuz
		if v < 0 || v > 30 || math.IsNaN(v) || math.Mod(v*2, 1) != 0 {
			return p, guruProfilErr("Hafalan diisi 0–30 juz (kelipatan 0,5)")
		}
	}
	daftar, err := normalisasiDaftarJuz(p.HafalanJuzDaftar)
	if err != nil {
		return p, err
	}
	p.HafalanJuzDaftar = daftar
	bahasa := make([]models.GuruBahasa, 0, len(p.Bahasa))
	seen := map[string]bool{}
	for _, b := range p.Bahasa {
		b.Bahasa = strings.TrimSpace(b.Bahasa)
		if b.Bahasa == "" {
			continue
		}
		if utf8.RuneCountInString(b.Bahasa) > 30 {
			return p, guruProfilErr("Nama bahasa maksimal 30 karakter")
		}
		if b.Tingkat != "aktif" && b.Tingkat != "pasif" {
			return p, guruProfilErr("Tingkat bahasa harus aktif atau pasif")
		}
		key := strings.ToLower(b.Bahasa)
		if seen[key] {
			continue
		}
		seen[key] = true
		bahasa = append(bahasa, b)
	}
	if len(bahasa) > 10 {
		return p, guruProfilErr("Maksimal 10 bahasa")
	}
	p.Bahasa = bahasa
	if p.FieldTambahan != nil {
		field, err := normalisasiFieldTambahan(p.FieldTambahan)
		if err != nil {
			return p, err
		}
		p.FieldTambahan = field
	}
	return p, nil
}

const (
	guruFieldTambahanMaks = 20
	guruFieldLabelMaks    = 60
	guruFieldIsiMaks      = 4000
)

// normalisasiFieldTambahan trims free-form fields, drops fully empty rows and
// rejects a filled value without a label or a label used twice.
func normalisasiFieldTambahan(in []models.GuruFieldTambahan) ([]models.GuruFieldTambahan, error) {
	out := make([]models.GuruFieldTambahan, 0, len(in))
	seen := map[string]bool{}
	for _, f := range in {
		f.Label = strings.Join(strings.Fields(f.Label), " ")
		f.Isi = strings.TrimSpace(strings.ReplaceAll(f.Isi, "\r\n", "\n"))
		if f.Label == "" && f.Isi == "" {
			continue
		}
		if f.Label == "" {
			return nil, guruProfilErr("Nama field tambahan wajib diisi")
		}
		if utf8.RuneCountInString(f.Label) > guruFieldLabelMaks {
			return nil, guruProfilErr(fmt.Sprintf("Nama field maksimal %d karakter", guruFieldLabelMaks))
		}
		if utf8.RuneCountInString(f.Isi) > guruFieldIsiMaks {
			return nil, guruProfilErr(fmt.Sprintf("Isi field %s maksimal %d karakter", f.Label, guruFieldIsiMaks))
		}
		key := strings.ToLower(f.Label)
		if seen[key] {
			return nil, guruProfilErr(fmt.Sprintf("Field %s dipakai lebih dari sekali", f.Label))
		}
		seen[key] = true
		out = append(out, f)
	}
	if len(out) > guruFieldTambahanMaks {
		return nil, guruProfilErr(fmt.Sprintf("Maksimal %d field tambahan", guruFieldTambahanMaks))
	}
	return out, nil
}

// LabelFieldTambahan lists field names already used on any guru profile, most
// used first, so the form can suggest them and names stay consistent.
func (s *GuruProfilService) LabelFieldTambahan(ctx context.Context) ([]string, error) {
	rows, err := s.querier.ListGuruFieldTambahan(ctx)
	if err != nil {
		return nil, err
	}
	jumlah := map[string]int{}
	nama := map[string]string{}
	for _, r := range rows {
		var fields []models.GuruFieldTambahan
		if json.Unmarshal([]byte(r), &fields) != nil {
			continue
		}
		for _, f := range fields {
			key := strings.ToLower(f.Label)
			if key == "" {
				continue
			}
			if _, ok := nama[key]; !ok {
				nama[key] = f.Label
			}
			jumlah[key]++
		}
	}
	out := make([]string, 0, len(nama))
	for k := range nama {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if jumlah[out[i]] != jumlah[out[j]] {
			return jumlah[out[i]] > jumlah[out[j]]
		}
		return out[i] < out[j]
	})
	for i, k := range out {
		out[i] = nama[k]
	}
	return out, nil
}

// normalisasiDaftarJuz checks juz numbers (1-30), drops duplicates and sorts.
func normalisasiDaftarJuz(in []int) ([]int, error) {
	seen := map[int]bool{}
	out := make([]int, 0, len(in))
	for _, j := range in {
		if j < 1 || j > 30 {
			return nil, guruProfilErr("Nomor juz hafalan harus 1–30")
		}
		if !seen[j] {
			seen[j] = true
			out = append(out, j)
		}
	}
	sort.Ints(out)
	return out, nil
}

// Simpan validates and saves the full profile (replaces every field).
func (s *GuruProfilService) Simpan(ctx context.Context, actorID, guruID int64, p models.GuruProfil) error {
	p, err := s.normalisasi(p)
	if err != nil {
		return err
	}
	if _, err := s.querier.GuruGetByID(ctx, guruID); err != nil {
		return guruProfilErr("Guru tidak ditemukan")
	}
	if p.FieldTambahan == nil {
		lama, err := s.Get(ctx, guruID)
		if err != nil {
			return err
		}
		p.FieldTambahan = lama.FieldTambahan
	}
	return s.simpan(ctx, actorID, guruID, p, "manual")
}

func (s *GuruProfilService) simpan(ctx context.Context, actorID, guruID int64, p models.GuruProfil, sumber string) error {
	bahasa, _ := json.Marshal(p.Bahasa)
	if p.HafalanJuzDaftar == nil {
		p.HafalanJuzDaftar = []int{}
	}
	daftar, _ := json.Marshal(p.HafalanJuzDaftar)
	if p.FieldTambahan == nil {
		p.FieldTambahan = []models.GuruFieldTambahan{}
	}
	field, _ := json.Marshal(p.FieldTambahan)
	var hafalan sql.NullFloat64
	if len(p.HafalanJuzDaftar) > 0 {
		// The list is the precise record; the count always follows it.
		hafalan = sql.NullFloat64{Float64: float64(len(p.HafalanJuzDaftar)), Valid: true}
	} else if p.HafalanJuz != nil {
		hafalan = sql.NullFloat64{Float64: *p.HafalanJuz, Valid: true}
	}
	return s.querier.UpsertGuruProfil(ctx, queries.UpsertGuruProfilParams{
		GuruID: guruID, TempatLahir: p.TempatLahir, TanggalLahir: p.TanggalLahir, StatusNikah: p.StatusNikah,
		Domisili: p.Domisili, Ringkasan: p.Ringkasan, PengalamanMengajar: p.PengalamanMengajar,
		RiwayatPendidikan: p.RiwayatPendidikan, Sanad: p.Sanad, HafalanJuz: hafalan, HafalanJuzDaftar: string(daftar), Bahasa: string(bahasa),
		FieldTambahan: string(field), Sumber: sumber, UpdatedBy: sql.NullInt64{Int64: actorID, Valid: actorID > 0},
	})
}

// --- files ---------------------------------------------------------------------

func guruAcakNama() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// bacaFile reads at most maks bytes and sniffs the type; allowed maps a
// sniffed MIME type to the file extension used on disk.
func bacaFile(r io.Reader, maks int64, allowed map[string]string) ([]byte, string, string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maks+1))
	if err != nil {
		return nil, "", "", err
	}
	if len(data) == 0 {
		return nil, "", "", guruProfilErr("File kosong")
	}
	if int64(len(data)) > maks {
		return nil, "", "", guruProfilErr(fmt.Sprintf("Ukuran file maksimal %d MB", maks>>20))
	}
	mime := http.DetectContentType(data)
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	ext, ok := allowed[mime]
	if !ok {
		return nil, "", "", ErrGuruFileTakDidukung
	}
	return data, mime, ext, nil
}

var guruFotoTipe = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}
var guruDokumenTipe = map[string]string{"application/pdf": ".pdf", "image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

// SimpanFoto stores a new profile photo and points guru.foto at it; the old
// uploaded photo (if any) is removed.
func (s *GuruProfilService) SimpanFoto(ctx context.Context, guruID int64, r io.Reader) (string, error) {
	g, err := s.querier.GuruGetByID(ctx, guruID)
	if err != nil {
		return "", guruProfilErr("Guru tidak ditemukan")
	}
	data, _, ext, err := bacaFile(r, guruFotoMaks, guruFotoTipe)
	if errors.Is(err, ErrGuruFileTakDidukung) {
		return "", guruProfilErr("Foto harus JPG, PNG, atau WEBP")
	}
	if err != nil {
		return "", err
	}
	return s.tulisFoto(ctx, guruID, g.Foto, data, ext)
}

func (s *GuruProfilService) tulisFoto(ctx context.Context, guruID int64, lama string, data []byte, ext string) (string, error) {
	if err := os.MkdirAll(s.fotoDir, 0o755); err != nil {
		return "", err
	}
	nama := fmt.Sprintf("g%d-%s%s", guruID, guruAcakNama(), ext)
	if err := os.WriteFile(filepath.Join(s.fotoDir, nama), data, 0o644); err != nil {
		return "", err
	}
	url := GuruFotoURLPrefix + nama
	if err := s.querier.UpdateGuruFoto(ctx, queries.UpdateGuruFotoParams{Foto: url, ID: guruID}); err != nil {
		_ = os.Remove(filepath.Join(s.fotoDir, nama))
		return "", err
	}
	if strings.HasPrefix(lama, GuruFotoURLPrefix) {
		_ = os.Remove(filepath.Join(s.fotoDir, filepath.Base(lama)))
	}
	return url, nil
}

// ListDokumen lists supporting documents (not voice recordings).
func (s *GuruProfilService) ListDokumen(ctx context.Context, guruID int64) ([]models.GuruDokumen, error) {
	return s.listBerkas(ctx, guruID, false)
}

// ListRekaman lists the guru's recitation recordings, newest first.
func (s *GuruProfilService) ListRekaman(ctx context.Context, guruID int64) ([]models.GuruDokumen, error) {
	return s.listBerkas(ctx, guruID, true)
}

func (s *GuruProfilService) listBerkas(ctx context.Context, guruID int64, rekaman bool) ([]models.GuruDokumen, error) {
	rows, err := s.querier.ListGuruDokumen(ctx, guruID)
	if err != nil {
		return nil, err
	}
	out := make([]models.GuruDokumen, 0, len(rows))
	for _, r := range rows {
		if (r.Jenis == guruJenisRekaman) != rekaman {
			continue
		}
		out = append(out, models.GuruDokumen{ID: r.ID, Jenis: r.Jenis, NamaFile: r.NamaFile, Mime: r.Mime, Ukuran: r.Ukuran,
			Keterangan: r.Keterangan, Uploader: r.Uploader, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

func bersihkanNamaFile(nama string) string {
	nama = filepath.Base(strings.ReplaceAll(nama, "\\", "/"))
	nama = strings.Map(func(r rune) rune {
		if r < 32 || r == '"' || r == '/' || r == 127 {
			return -1
		}
		return r
	}, nama)
	if utf8.RuneCountInString(nama) > 120 {
		nama = string([]rune(nama)[:120])
	}
	if nama == "" || nama == "." {
		nama = "dokumen"
	}
	return nama
}

// UnggahDokumen stores a supporting document (PDF or image) privately.
func (s *GuruProfilService) UnggahDokumen(ctx context.Context, actorID, guruID int64, jenis, namaFile, keterangan string, r io.Reader) (int64, error) {
	if !containsStr(GuruDokumenJenis, jenis) {
		return 0, guruProfilErr("Jenis dokumen tidak valid")
	}
	keterangan, err := s.cekUnggah(ctx, guruID, keterangan)
	if err != nil {
		return 0, err
	}
	if list, err := s.ListDokumen(ctx, guruID); err != nil {
		return 0, err
	} else if len(list) >= guruDokumenPerGuru {
		return 0, guruProfilErr(fmt.Sprintf("Maksimal %d dokumen per guru; hapus yang tidak dipakai", guruDokumenPerGuru))
	}
	data, mime, ext, err := bacaFile(r, guruDokumenMaks, guruDokumenTipe)
	if errors.Is(err, ErrGuruFileTakDidukung) {
		return 0, guruProfilErr("Dokumen harus PDF, JPG, PNG, atau WEBP")
	}
	if err != nil {
		return 0, err
	}
	return s.simpanBerkas(ctx, actorID, guruID, jenis, namaFile, keterangan, data, mime, ext)
}

// UnggahRekaman stores a voice recording of the guru's recitation (VN from
// WhatsApp or a recorder app) privately. The type is sniffed from the bytes.
func (s *GuruProfilService) UnggahRekaman(ctx context.Context, actorID, guruID int64, namaFile, keterangan string, r io.Reader) (int64, error) {
	keterangan, err := s.cekUnggah(ctx, guruID, keterangan)
	if err != nil {
		return 0, err
	}
	if list, err := s.ListRekaman(ctx, guruID); err != nil {
		return 0, err
	} else if len(list) >= guruRekamanPerGuru {
		return 0, guruProfilErr(fmt.Sprintf("Maksimal %d rekaman per guru; hapus yang tidak dipakai", guruRekamanPerGuru))
	}
	data, mime, ext, err := bacaAudio(r, guruRekamanMaks)
	if err != nil {
		return 0, err
	}
	return s.simpanBerkas(ctx, actorID, guruID, guruJenisRekaman, namaFile, keterangan, data, mime, ext)
}

func (s *GuruProfilService) cekUnggah(ctx context.Context, guruID int64, keterangan string) (string, error) {
	keterangan = strings.TrimSpace(keterangan)
	if utf8.RuneCountInString(keterangan) > 200 {
		return "", guruProfilErr("Keterangan maksimal 200 karakter")
	}
	if _, err := s.querier.GuruGetByID(ctx, guruID); err != nil {
		return "", guruProfilErr("Guru tidak ditemukan")
	}
	return keterangan, nil
}

func (s *GuruProfilService) simpanBerkas(ctx context.Context, actorID, guruID int64, jenis, namaFile, keterangan string, data []byte, mime, ext string) (int64, error) {
	dir := filepath.Join(s.dokumenDir, fmt.Sprint(guruID))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return 0, err
	}
	rel := filepath.Join(fmt.Sprint(guruID), guruAcakNama()+ext)
	if err := os.WriteFile(filepath.Join(s.dokumenDir, rel), data, 0o640); err != nil {
		return 0, err
	}
	id, err := s.querier.CreateGuruDokumen(ctx, queries.CreateGuruDokumenParams{
		GuruID: guruID, Jenis: jenis, NamaFile: bersihkanNamaFile(namaFile), Path: filepath.ToSlash(rel), Mime: mime,
		Ukuran: int64(len(data)), Keterangan: keterangan, UploadedBy: sql.NullInt64{Int64: actorID, Valid: actorID > 0},
	})
	if err != nil {
		_ = os.Remove(filepath.Join(s.dokumenDir, rel))
		return 0, err
	}
	return id, nil
}

// bacaAudio reads at most maks bytes and accepts only audio containers that
// browsers can play or that phones export voice notes in. It returns the
// MIME type served back to the browser and the extension used on disk.
func bacaAudio(r io.Reader, maks int64) ([]byte, string, string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maks+1))
	if err != nil {
		return nil, "", "", err
	}
	if len(data) == 0 {
		return nil, "", "", guruProfilErr("File kosong")
	}
	if int64(len(data)) > maks {
		return nil, "", "", guruProfilErr(fmt.Sprintf("Ukuran rekaman maksimal %d MB", maks>>20))
	}
	mime, ext := jenisAudio(data)
	if mime == "" {
		return nil, "", "", guruProfilErr("Rekaman harus file audio: OGG/OPUS (VN WhatsApp), MP3, M4A, AAC, WAV, atau WEBM")
	}
	return data, mime, ext, nil
}

func jenisAudio(data []byte) (mime, ext string) {
	switch http.DetectContentType(data) {
	case "application/ogg":
		return "audio/ogg", ".ogg"
	case "audio/mpeg":
		return "audio/mpeg", ".mp3"
	case "audio/wave":
		return "audio/wav", ".wav"
	case "video/mp4":
		return "audio/mp4", ".m4a"
	case "video/webm":
		return "audio/webm", ".webm"
	}
	// MPEG audio without an ID3 tag starts with an 11-bit frame sync. Layer
	// bits 00 mean an ADTS (AAC) stream instead of MP3.
	if len(data) >= 4 && data[0] == 0xFF && data[1]&0xE0 == 0xE0 {
		if data[1]&0x06 == 0 {
			if data[1]&0xF0 == 0xF0 {
				return "audio/aac", ".aac"
			}
			return "", ""
		}
		if data[1]&0x18 != 0x08 && data[2]&0xF0 != 0xF0 { // valid MPEG version and bitrate
			return "audio/mpeg", ".mp3"
		}
	}
	return "", ""
}

// BukaDokumen returns the absolute file path, MIME type and download name of
// one document of this guru.
func (s *GuruProfilService) BukaDokumen(ctx context.Context, guruID, dokumenID int64) (path, mime, nama string, err error) {
	return s.bukaBerkas(ctx, guruID, dokumenID, false)
}

// BukaRekaman is BukaDokumen for a recitation recording.
func (s *GuruProfilService) BukaRekaman(ctx context.Context, guruID, rekamanID int64) (path, mime, nama string, err error) {
	return s.bukaBerkas(ctx, guruID, rekamanID, true)
}

func (s *GuruProfilService) bukaBerkas(ctx context.Context, guruID, id int64, rekaman bool) (path, mime, nama string, err error) {
	takAda := ErrGuruDokumenTakAda
	if rekaman {
		takAda = ErrGuruRekamanTakAda
	}
	d, err := s.querier.GetGuruDokumen(ctx, queries.GetGuruDokumenParams{ID: id, GuruID: guruID})
	if err != nil || (d.Jenis == guruJenisRekaman) != rekaman {
		return "", "", "", takAda
	}
	full := filepath.Join(s.dokumenDir, filepath.FromSlash(d.Path))
	if rel, err := filepath.Rel(s.dokumenDir, full); err != nil || strings.HasPrefix(rel, "..") {
		return "", "", "", takAda
	}
	return full, d.Mime, d.NamaFile, nil
}

func (s *GuruProfilService) HapusDokumen(ctx context.Context, guruID, dokumenID int64) error {
	return s.hapusBerkas(ctx, guruID, dokumenID, false)
}

func (s *GuruProfilService) HapusRekaman(ctx context.Context, guruID, rekamanID int64) error {
	return s.hapusBerkas(ctx, guruID, rekamanID, true)
}

func (s *GuruProfilService) hapusBerkas(ctx context.Context, guruID, id int64, rekaman bool) error {
	path, _, _, err := s.bukaBerkas(ctx, guruID, id, rekaman)
	if err != nil {
		return err
	}
	if err := s.querier.DeleteGuruDokumen(ctx, queries.DeleteGuruDokumenParams{ID: id, GuruID: guruID}); err != nil {
		return err
	}
	_ = os.Remove(path)
	return nil
}

func containsStr(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
