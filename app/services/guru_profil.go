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
	GuruFotoURLPrefix  = "/storage/guru-foto/"
)

var GuruDokumenJenis = []string{"ijazah", "sanad", "cv"}

var guruStatusNikah = []string{"lajang", "menikah", "cerai"}

func NewGuruProfilService(querier *queries.Querier, fotoDir, dokumenDir string) *GuruProfilService {
	return &GuruProfilService{querier: querier, fotoDir: fotoDir, dokumenDir: dokumenDir,
		http: &http.Client{Timeout: 15 * time.Second}, now: time.Now}
}

// --- profile -------------------------------------------------------------------

func (s *GuruProfilService) Get(ctx context.Context, guruID int64) (models.GuruProfil, error) {
	row, err := s.querier.GetGuruProfil(ctx, guruID)
	if errors.Is(err, sql.ErrNoRows) {
		return models.GuruProfil{Bahasa: []models.GuruBahasa{}}, nil
	}
	if err != nil {
		return models.GuruProfil{}, err
	}
	p := models.GuruProfil{
		TempatLahir: row.TempatLahir, TanggalLahir: row.TanggalLahir, StatusNikah: row.StatusNikah, Domisili: row.Domisili,
		Ringkasan: row.Ringkasan, PengalamanMengajar: row.PengalamanMengajar, RiwayatPendidikan: row.RiwayatPendidikan,
		Sanad: row.Sanad, Sumber: row.Sumber, UpdatedAt: row.UpdatedAt, Bahasa: []models.GuruBahasa{},
	}
	if row.HafalanJuz.Valid {
		v := row.HafalanJuz.Float64
		p.HafalanJuz = &v
	}
	_ = json.Unmarshal([]byte(row.Bahasa), &p.Bahasa)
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
	return p, nil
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
	return s.simpan(ctx, actorID, guruID, p, "manual")
}

func (s *GuruProfilService) simpan(ctx context.Context, actorID, guruID int64, p models.GuruProfil, sumber string) error {
	bahasa, _ := json.Marshal(p.Bahasa)
	var hafalan sql.NullFloat64
	if p.HafalanJuz != nil {
		hafalan = sql.NullFloat64{Float64: *p.HafalanJuz, Valid: true}
	}
	return s.querier.UpsertGuruProfil(ctx, queries.UpsertGuruProfilParams{
		GuruID: guruID, TempatLahir: p.TempatLahir, TanggalLahir: p.TanggalLahir, StatusNikah: p.StatusNikah,
		Domisili: p.Domisili, Ringkasan: p.Ringkasan, PengalamanMengajar: p.PengalamanMengajar,
		RiwayatPendidikan: p.RiwayatPendidikan, Sanad: p.Sanad, HafalanJuz: hafalan, Bahasa: string(bahasa),
		Sumber: sumber, UpdatedBy: sql.NullInt64{Int64: actorID, Valid: actorID > 0},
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

func (s *GuruProfilService) ListDokumen(ctx context.Context, guruID int64) ([]models.GuruDokumen, error) {
	rows, err := s.querier.ListGuruDokumen(ctx, guruID)
	if err != nil {
		return nil, err
	}
	out := make([]models.GuruDokumen, 0, len(rows))
	for _, r := range rows {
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
	keterangan = strings.TrimSpace(keterangan)
	if utf8.RuneCountInString(keterangan) > 200 {
		return 0, guruProfilErr("Keterangan maksimal 200 karakter")
	}
	if _, err := s.querier.GuruGetByID(ctx, guruID); err != nil {
		return 0, guruProfilErr("Guru tidak ditemukan")
	}
	if n, err := s.querier.CountGuruDokumen(ctx, guruID); err != nil {
		return 0, err
	} else if n >= guruDokumenPerGuru {
		return 0, guruProfilErr(fmt.Sprintf("Maksimal %d dokumen per guru; hapus yang tidak dipakai", guruDokumenPerGuru))
	}
	data, mime, ext, err := bacaFile(r, guruDokumenMaks, guruDokumenTipe)
	if errors.Is(err, ErrGuruFileTakDidukung) {
		return 0, guruProfilErr("Dokumen harus PDF, JPG, PNG, atau WEBP")
	}
	if err != nil {
		return 0, err
	}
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

// BukaDokumen returns the absolute file path, MIME type and download name of
// one document of this guru.
func (s *GuruProfilService) BukaDokumen(ctx context.Context, guruID, dokumenID int64) (path, mime, nama string, err error) {
	d, err := s.querier.GetGuruDokumen(ctx, queries.GetGuruDokumenParams{ID: dokumenID, GuruID: guruID})
	if err != nil {
		return "", "", "", ErrGuruDokumenTakAda
	}
	full := filepath.Join(s.dokumenDir, filepath.FromSlash(d.Path))
	if rel, err := filepath.Rel(s.dokumenDir, full); err != nil || strings.HasPrefix(rel, "..") {
		return "", "", "", ErrGuruDokumenTakAda
	}
	return full, d.Mime, d.NamaFile, nil
}

func (s *GuruProfilService) HapusDokumen(ctx context.Context, guruID, dokumenID int64) error {
	path, _, _, err := s.BukaDokumen(ctx, guruID, dokumenID)
	if err != nil {
		return err
	}
	if err := s.querier.DeleteGuruDokumen(ctx, queries.DeleteGuruDokumenParams{ID: dokumenID, GuruID: guruID}); err != nil {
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
