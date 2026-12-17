package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

const (
	StatusSantriAktif       = "aktif"
	StatusSantriCuti        = "cuti"
	StatusSantriNonaktif    = "nonaktif"
	StatusSantriTidakLanjut = "tidak_lanjut"

	alasanCutiBerakhir       = "Cuti berakhir (otomatis)"
	alasanCutiTerjadwalLewat = "Cuti terjadwal terlewat tanpa dimulai (otomatis)"
)

var (
	ErrStatusSantriTidakValid     = errors.New("status harus aktif, cuti, atau nonaktif")
	ErrStatusSantriTerkunci       = errors.New("santri berstatus Tidak Lanjut diatur oleh Keuangan")
	ErrStatusSantriBukanDiKelas   = errors.New("santri tidak terdaftar di kelas ini")
	ErrStatusSantriTidakDitemukan = errors.New("santri tidak ditemukan")
	// SelesaiPertemuan requires attendance for exactly the aktif santri, so the
	// roster must not change while a meeting is in progress.
	ErrRosterPertemuanBerlangsung = errors.New("kelas sedang ada pertemuan berlangsung; coba lagi setelah guru menyelesaikan pertemuan")
)

// statusCutiTerjadwal is the log label for a cuti recorded ahead of its start
// date: the santri stays aktif until cuti_mulai, then the background job
// switches them to cuti.
const statusCutiTerjadwal = "cuti_terjadwal"

// ensureTanpaPertemuanBerlangsung returns ErrRosterPertemuanBerlangsung when the
// class has a meeting in progress.
func ensureTanpaPertemuanBerlangsung(ctx context.Context, q *queries.Querier, kelasID sql.NullInt64) error {
	if !kelasID.Valid {
		return nil
	}
	if _, err := q.GetActivePertemuanByKelas(ctx, kelasID.Int64); err == nil {
		return ErrRosterPertemuanBerlangsung
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}

// wib is the timezone used for cuti dates; the pesantren operates in WIB.
var wib = time.FixedZone("WIB", 7*60*60)

func tanggalWIB(t time.Time) string {
	return t.In(wib).Format(time.DateOnly)
}

// SantriStatusService manages the aktif/cuti/nonaktif lifecycle set by Admin
// Kelas and records every status transition in santri_status_log.
type SantriStatusService struct {
	querier *queries.Querier
	now     func() time.Time
}

func NewSantriStatusService(querier *queries.Querier) *SantriStatusService {
	return &SantriStatusService{querier: querier, now: time.Now}
}

// KategoriAlasanNonaktif lists the standard nonaktif reasons (code, label) in
// display order. Keep in sync with frontend/src/lib/alasanNonaktif.ts.
var KategoriAlasanNonaktif = []struct{ Kode, Label string }{
	{"jadwal", "Jadwal tidak cocok"},
	{"biaya", "Biaya"},
	{"menunggu_kelas", "Menunggu kelas terlalu lama"},
	{"guru", "Guru"},
	{"materi_sulit", "Materi terlalu sulit"},
	{"materi_mudah", "Materi terlalu mudah"},
	{"sibuk", "Sibuk / prioritas lain"},
	{"kesehatan_keluarga", "Kesehatan / keluarga"},
	{"kendala_teknis", "Kendala teknis"},
	{"pindah_lembaga", "Pindah ke lembaga lain"},
	{"tidak_ada_kabar", "Tidak ada kabar"},
	{"selesai", "Selesai program / khatam"},
	{"lainnya", "Lainnya"},
}

const kategoriAlasanLainnya = "lainnya"

func labelKategoriAlasanNonaktif(kode string) (string, bool) {
	for _, k := range KategoriAlasanNonaktif {
		if k.Kode == kode {
			return k.Label, true
		}
	}
	return "", false
}

type statusSantriBaru struct {
	status      string
	alasan      string
	kategori    string
	cutiMulai   string
	cutiSelesai string
	// tanggalEfektif (YYYY-MM-DD WIB) is when the status really took effect;
	// the log's created_at keeps the input time for audit.
	tanggalEfektif string
}

// BatasMundurTanggalEfektif is how many days before the input date a
// nonaktif/cuti status may be backdated.
const BatasMundurTanggalEfektif = 60

// batasMundur returns the earliest effective date allowed for an input on
// tanggalInput (YYYY-MM-DD).
func batasMundur(tanggalInput string) string {
	t, err := time.Parse(time.DateOnly, tanggalInput)
	if err != nil {
		return tanggalInput
	}
	return t.AddDate(0, 0, -BatasMundurTanggalEfektif).Format(time.DateOnly)
}

// validasiTanggalEfektif parses raw (empty = hariIni) and checks it is not in
// the future and not before batas.
func validasiTanggalEfektif(raw, hariIni, batas string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return hariIni, nil
	}
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return "", errors.New("tanggal efektif tidak valid")
	}
	tgl := t.Format(time.DateOnly)
	if tgl > hariIni {
		return "", errors.New("tanggal efektif tidak boleh di masa depan")
	}
	if tgl < batas {
		return "", fmt.Errorf("tanggal efektif paling jauh %d hari ke belakang", BatasMundurTanggalEfektif)
	}
	return tgl, nil
}

func (s *SantriStatusService) validasi(req models.UpdateSantriStatusRequest) (statusSantriBaru, error) {
	hariIni := tanggalWIB(s.now())
	baru := statusSantriBaru{status: strings.TrimSpace(req.Status), alasan: strings.TrimSpace(req.Alasan), tanggalEfektif: hariIni}
	switch baru.status {
	case StatusSantriAktif:
		baru.alasan = ""
		return baru, nil
	case StatusSantriNonaktif:
		tgl, err := validasiTanggalEfektif(req.TanggalEfektif, hariIni, batasMundur(hariIni))
		if err != nil {
			return baru, err
		}
		baru.tanggalEfektif = tgl
		kode := strings.TrimSpace(req.AlasanKategori)
		if kode == "" {
			return baru, errors.New("pilih alasan nonaktif")
		}
		label, ok := labelKategoriAlasanNonaktif(kode)
		if !ok {
			return baru, errors.New("alasan nonaktif tidak dikenal")
		}
		if kode == kategoriAlasanLainnya && baru.alasan == "" {
			return baru, errors.New("keterangan wajib diisi bila alasan Lainnya")
		}
		// status_alasan stays readable everywhere it is already shown;
		// the code is stored separately for reporting.
		baru.kategori = kode
		if baru.alasan != "" {
			baru.alasan = label + ": " + baru.alasan
		} else {
			baru.alasan = label
		}
		return baru, nil
	case StatusSantriCuti:
	default:
		return baru, ErrStatusSantriTidakValid
	}

	if baru.alasan == "" {
		return baru, errors.New("alasan cuti wajib diisi")
	}
	mulai, err := time.Parse(time.DateOnly, strings.TrimSpace(req.CutiMulai))
	if err != nil {
		return baru, errors.New("tanggal mulai cuti tidak valid")
	}
	selesai, err := time.Parse(time.DateOnly, strings.TrimSpace(req.CutiSelesai))
	if err != nil {
		return baru, errors.New("tanggal selesai cuti tidak valid")
	}
	if selesai.Before(mulai) {
		return baru, errors.New("tanggal selesai cuti tidak boleh sebelum tanggal mulai")
	}
	baru.cutiMulai = mulai.Format(time.DateOnly)
	baru.cutiSelesai = selesai.Format(time.DateOnly)
	// For cuti the effective date is the cuti start.
	baru.tanggalEfektif = baru.cutiMulai
	if baru.cutiSelesai < hariIni {
		return baru, errors.New("tanggal selesai cuti sudah lewat")
	}
	return baru, nil
}

// UbahStatus changes a santri's status from the class detail page. Only
// aktif/cuti/nonaktif are allowed; tidak_lanjut stays under Keuangan's control.
func (s *SantriStatusService) UbahStatus(kelasID, santriID, actorID int64, req models.UpdateSantriStatusRequest) error {
	return s.ubahStatus(santriID, &kelasID, actorID, req, false)
}

// UbahStatusSantri changes a santri's status from the Data Santri list, where
// the santri may belong to any class or none. Class rules (meeting in
// progress, capacity) apply only when the santri has a class.
func (s *SantriStatusService) UbahStatusSantri(santriID, actorID int64, req models.UpdateSantriStatusRequest) error {
	return s.ubahStatus(santriID, nil, actorID, req, false)
}

// UbahStatusOlehKeuangan changes a santri's status from the Keuangan pages.
// Tidak Lanjut is Keuangan's own status, so Keuangan may also move a santri
// out of it; the keterangan tidak lanjut is then cleared.
func (s *SantriStatusService) UbahStatusOlehKeuangan(santriID, actorID int64, req models.UpdateSantriStatusRequest) error {
	return s.ubahStatus(santriID, nil, actorID, req, true)
}

// ubahStatus applies a status change. When kelasID is non-nil the santri must
// currently belong to that class. bukaTidakLanjut allows leaving tidak_lanjut.
func (s *SantriStatusService) ubahStatus(santriID int64, kelasID *int64, actorID int64, req models.UpdateSantriStatusRequest, bukaTidakLanjut bool) error {
	baru, err := s.validasi(req)
	if err != nil {
		return err
	}

	ctx := context.Background()
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := s.querier.WithTx(tx)

	santri, err := q.GetSantriByID(ctx, santriID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			if kelasID == nil {
				return ErrStatusSantriTidakDitemukan
			}
			return ErrStatusSantriBukanDiKelas
		}
		return err
	}
	if kelasID != nil && (!santri.KelasID.Valid || santri.KelasID.Int64 != *kelasID) {
		return ErrStatusSantriBukanDiKelas
	}
	dariTidakLanjut := santri.Status == StatusSantriTidakLanjut
	if dariTidakLanjut && !bukaTidakLanjut {
		return ErrStatusSantriTerkunci
	}
	// A backdated cuti start is limited like the nonaktif effective date; an
	// unchanged start (editing a running cuti) is kept as is.
	if baru.status == StatusSantriCuti && baru.cutiMulai != santri.CutiMulai && baru.cutiMulai < batasMundur(tanggalWIB(s.now())) {
		return fmt.Errorf("tanggal mulai cuti paling jauh %d hari ke belakang", BatasMundurTanggalEfektif)
	}
	// A cuti starting after today is only scheduled: the santri stays aktif
	// (and in attendance/billing) until cuti_mulai.
	efektif := baru
	if baru.status == StatusSantriCuti && baru.cutiMulai > tanggalWIB(s.now()) {
		efektif.status = StatusSantriAktif
	}
	// Setting aktif on an aktif santri is allowed when it cancels a scheduled cuti.
	batalkanCutiTerjadwal := santri.Status == StatusSantriAktif && baru.status == StatusSantriAktif && santri.CutiMulai != ""
	if santri.Status == baru.status && baru.status != StatusSantriCuti && !batalkanCutiTerjadwal {
		return fmt.Errorf("status santri sudah %s", baru.status)
	}
	if (santri.Status == StatusSantriAktif) != (efektif.status == StatusSantriAktif) {
		if err := ensureTanpaPertemuanBerlangsung(ctx, q, santri.KelasID); err != nil {
			return err
		}
	}

	// Nonaktif and tidak lanjut released the seat; taking it back needs room in the class.
	if (santri.Status == StatusSantriNonaktif || dariTidakLanjut) && baru.status != StatusSantriNonaktif && santri.KelasID.Valid {
		kelas, err := q.GetKelasByID(ctx, santri.KelasID.Int64)
		if err != nil {
			return err
		}
		if kelas.JumlahSantri >= kelas.Kapasitas {
			return fmt.Errorf("kelas sudah penuh (kapasitas %d)", kelas.Kapasitas)
		}
	}

	if dariTidakLanjut {
		if err := q.UpdateSantriKeuangan(ctx, queries.UpdateSantriKeuanganParams{
			InfaqTerakhir:         santri.InfaqTerakhir,
			KeteranganTidakLanjut: "",
			Status:                efektif.status,
			UpdatedAt:             s.now(),
			ID:                    santri.ID,
		}); err != nil {
			return err
		}
	}

	actor := sql.NullInt64{Int64: actorID, Valid: actorID > 0}
	if efektif.status != baru.status {
		if err := s.simpanDenganLabel(ctx, q, santri, efektif, statusCutiTerjadwal, actor); err != nil {
			return err
		}
	} else if err := s.simpan(ctx, q, santri, baru, actor); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SantriStatusService) simpan(ctx context.Context, q *queries.Querier, santri queries.Santri, baru statusSantriBaru, actor sql.NullInt64) error {
	return s.simpanDenganLabel(ctx, q, santri, baru, baru.status, actor)
}

// simpanDenganLabel stores baru on the santri but records logStatus as the new
// status in the history (used for scheduled cuti, which stays aktif for now).
func (s *SantriStatusService) simpanDenganLabel(ctx context.Context, q *queries.Querier, santri queries.Santri, baru statusSantriBaru, logStatus string, actor sql.NullInt64) error {
	if err := q.UpdateSantriStatusDetail(ctx, queries.UpdateSantriStatusDetailParams{
		Status:               baru.status,
		StatusAlasan:         baru.alasan,
		StatusAlasanKategori: baru.kategori,
		CutiMulai:            baru.cutiMulai,
		CutiSelesai:          baru.cutiSelesai,
		UpdatedAt:            s.now(),
		ID:                   santri.ID,
	}); err != nil {
		return err
	}
	return q.CreateSantriStatusLog(ctx, queries.CreateSantriStatusLogParams{
		SantriID:       santri.ID,
		KelasID:        santri.KelasID,
		StatusLama:     santri.Status,
		StatusBaru:     logStatus,
		Alasan:         baru.alasan,
		AlasanKategori: baru.kategori,
		CutiMulai:      baru.cutiMulai,
		CutiSelesai:    baru.cutiSelesai,
		TanggalEfektif: tanggalEfektifLog(baru, s.now()),
		DibuatOleh:     actor,
	})
}

// tanggalEfektifLog falls back to today (WIB) for transitions that carry no
// effective date of their own (system jobs).
func tanggalEfektifLog(baru statusSantriBaru, now time.Time) string {
	if baru.tanggalEfektif != "" {
		return baru.tanggalEfektif
	}
	if baru.status == StatusSantriCuti && baru.cutiMulai != "" {
		return baru.cutiMulai
	}
	return tanggalWIB(now)
}

// PeringatanTanggalEfektif returns a warning when a backdated nonaktif/cuti
// leaves attendance or non-cancelled infaq bills after the effective date.
// The data is left untouched; admins tidy it up themselves.
func (s *SantriStatusService) PeringatanTanggalEfektif(santriID int64, req models.UpdateSantriStatusRequest) string {
	var tgl string
	switch strings.TrimSpace(req.Status) {
	case StatusSantriNonaktif:
		tgl = strings.TrimSpace(req.TanggalEfektif)
	case StatusSantriCuti:
		tgl = strings.TrimSpace(req.CutiMulai)
	}
	return s.peringatanSetelah(santriID, tgl)
}

func (s *SantriStatusService) peringatanSetelah(santriID int64, tgl string) string {
	if tgl == "" || tgl >= tanggalWIB(s.now()) {
		return ""
	}
	ctx := context.Background()
	absensi, err := s.querier.CountAbsensiSantriSetelah(ctx, queries.CountAbsensiSantriSetelahParams{SantriID: santriID, Tanggal: tgl})
	if err != nil {
		return ""
	}
	tagihan, err := s.querier.CountTagihanSantriSetelah(ctx, queries.CountTagihanSantriSetelahParams{SantriID: santriID, Tanggal: tgl})
	if err != nil {
		return ""
	}
	var bagian []string
	if absensi > 0 {
		bagian = append(bagian, fmt.Sprintf("%d absensi", absensi))
	}
	if tagihan > 0 {
		bagian = append(bagian, fmt.Sprintf("%d tagihan infaq", tagihan))
	}
	if len(bagian) == 0 {
		return ""
	}
	return fmt.Sprintf("Perhatian: masih ada %s setelah tanggal efektif %s. Data tidak diubah otomatis. Mohon dicek manual.", strings.Join(bagian, " dan "), tgl)
}

// StatusEfektif returns when the santri's current nonaktif/cuti status took
// effect and when it was entered. ok is false for other statuses.
func (s *SantriStatusService) StatusEfektif(santriID int64) (models.SantriStatusEfektif, bool, error) {
	ctx := context.Background()
	santri, err := s.querier.GetSantriByID(ctx, santriID)
	if err != nil {
		return models.SantriStatusEfektif{}, false, err
	}
	if santri.Status != StatusSantriNonaktif && santri.Status != StatusSantriCuti {
		return models.SantriStatusEfektif{}, false, nil
	}
	out := models.SantriStatusEfektif{Status: santri.Status}
	if santri.Status == StatusSantriCuti {
		out.TanggalEfektif = santri.CutiMulai
	}
	log, err := s.querier.GetLatestSantriStatusLog(ctx, queries.GetLatestSantriStatusLogParams{SantriID: santriID, StatusBaru: santri.Status})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, false, err
	}
	hariIni := tanggalWIB(s.now())
	if err == nil {
		if out.TanggalEfektif == "" {
			out.TanggalEfektif = log.TanggalEfektif
		}
		if out.TanggalEfektif == "" {
			out.TanggalEfektif = tanggalWIB(log.CreatedAt)
		}
		out.DiinputPada = log.CreatedAt.In(wib).Format("2006-01-02 15:04")
		out.DiinputOleh = log.DibuatOlehNama
		out.BatasMundur = batasMundur(tanggalWIB(log.CreatedAt))
	} else {
		out.BatasMundur = batasMundur(hariIni)
	}
	out.BisaDikoreksi = santri.Status == StatusSantriNonaktif
	return out, true, nil
}

// KoreksiTanggalEfektif corrects the effective date of a santri's current
// nonaktif status (e.g. data entered late, or old data that only had the
// input date). The date may be at most BatasMundurTanggalEfektif days before
// the original input and not in the future. Santri set nonaktif before the
// history existed get a history row so the corrected date is kept. It returns
// the same attendance/billing warning as a status change.
func (s *SantriStatusService) KoreksiTanggalEfektif(santriID, actorID int64, req models.KoreksiTanggalEfektifRequest) (string, error) {
	if strings.TrimSpace(req.TanggalEfektif) == "" {
		return "", errors.New("tanggal efektif wajib diisi")
	}
	ctx := context.Background()
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	q := s.querier.WithTx(tx)

	santri, err := q.GetSantriByID(ctx, santriID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrStatusSantriTidakDitemukan
		}
		return "", err
	}
	if santri.Status != StatusSantriNonaktif {
		return "", errors.New("tanggal efektif hanya bisa dikoreksi untuk santri Nonaktif; untuk Cuti ubah tanggal mulai lewat Ubah Status")
	}
	hariIni := tanggalWIB(s.now())
	log, err := q.GetLatestSantriStatusLog(ctx, queries.GetLatestSantriStatusLogParams{SantriID: santriID, StatusBaru: santri.Status})
	switch {
	case err == nil:
		tgl, err := validasiTanggalEfektif(req.TanggalEfektif, hariIni, batasMundur(tanggalWIB(log.CreatedAt)))
		if err != nil {
			return "", err
		}
		if err := q.UpdateSantriStatusLogTanggalEfektif(ctx, queries.UpdateSantriStatusLogTanggalEfektifParams{TanggalEfektif: tgl, ID: log.ID}); err != nil {
			return "", err
		}
		if err := tx.Commit(); err != nil {
			return "", err
		}
		return s.peringatanSetelah(santriID, tgl), nil
	case errors.Is(err, sql.ErrNoRows):
		tgl, err := validasiTanggalEfektif(req.TanggalEfektif, hariIni, batasMundur(hariIni))
		if err != nil {
			return "", err
		}
		if err := q.CreateSantriStatusLog(ctx, queries.CreateSantriStatusLogParams{
			SantriID:       santri.ID,
			KelasID:        santri.KelasID,
			StatusLama:     santri.Status,
			StatusBaru:     santri.Status,
			Alasan:         santri.StatusAlasan,
			AlasanKategori: santri.StatusAlasanKategori,
			TanggalEfektif: tgl,
			DibuatOleh:     sql.NullInt64{Int64: actorID, Valid: actorID > 0},
		}); err != nil {
			return "", err
		}
		if err := tx.Commit(); err != nil {
			return "", err
		}
		return s.peringatanSetelah(santriID, tgl), nil
	default:
		return "", err
	}
}

// AktifkanCutiBerakhir reactivates santri whose last cuti day has passed (WIB).
// It is idempotent and safe to run repeatedly from a background ticker. A
// santri whose class has a meeting in progress is skipped until the next run,
// and one failing santri does not block the rest.
func (s *SantriStatusService) AktifkanCutiBerakhir() (int, error) {
	ctx := context.Background()
	list, err := s.querier.ListSantriCutiBerakhir(ctx, tanggalWIB(s.now()))
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, santri := range list {
		ok, err := s.aktifkanDariCuti(ctx, santri.ID)
		if err != nil {
			errs = append(errs, fmt.Errorf("santri %d: %w", santri.ID, err))
			continue
		}
		if ok {
			total++
		}
	}
	return total, errors.Join(errs...)
}

func (s *SantriStatusService) aktifkanDariCuti(ctx context.Context, santriID int64) (bool, error) {
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	q := s.querier.WithTx(tx)

	santri, err := q.GetSantriByID(ctx, santriID)
	if err != nil {
		return false, err
	}
	if santri.Status != StatusSantriCuti {
		return false, nil
	}
	if err := ensureTanpaPertemuanBerlangsung(ctx, q, santri.KelasID); err != nil {
		if errors.Is(err, ErrRosterPertemuanBerlangsung) {
			return false, nil
		}
		return false, err
	}
	if err := s.simpan(ctx, q, santri, statusSantriBaru{status: StatusSantriAktif, alasan: alasanCutiBerakhir}, sql.NullInt64{}); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// MulaiCutiTerjadwal switches aktif santri to cuti once their scheduled
// cuti_mulai arrives (WIB). A schedule whose end already passed is dropped.
// Like AktifkanCutiBerakhir it skips classes with a meeting in progress.
func (s *SantriStatusService) MulaiCutiTerjadwal() (int, error) {
	ctx := context.Background()
	hariIni := tanggalWIB(s.now())
	list, err := s.querier.ListSantriCutiTerjadwal(ctx, hariIni)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, santri := range list {
		ok, err := s.mulaiCuti(ctx, santri.ID, hariIni)
		if err != nil {
			errs = append(errs, fmt.Errorf("santri %d: %w", santri.ID, err))
			continue
		}
		if ok {
			total++
		}
	}
	return total, errors.Join(errs...)
}

func (s *SantriStatusService) mulaiCuti(ctx context.Context, santriID int64, hariIni string) (bool, error) {
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	q := s.querier.WithTx(tx)

	santri, err := q.GetSantriByID(ctx, santriID)
	if err != nil {
		return false, err
	}
	if santri.Status != StatusSantriAktif || santri.CutiMulai == "" || santri.CutiMulai > hariIni {
		return false, nil
	}
	if santri.CutiSelesai < hariIni {
		// The whole cuti window passed without the job running; clear it and
		// record why, so the history doesn't end at "cuti terjadwal".
		if err := s.simpan(ctx, q, santri, statusSantriBaru{status: StatusSantriAktif, alasan: alasanCutiTerjadwalLewat}, sql.NullInt64{}); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	if err := ensureTanpaPertemuanBerlangsung(ctx, q, santri.KelasID); err != nil {
		if errors.Is(err, ErrRosterPertemuanBerlangsung) {
			return false, nil
		}
		return false, err
	}
	baru := statusSantriBaru{status: StatusSantriCuti, alasan: santri.StatusAlasan, cutiMulai: santri.CutiMulai, cutiSelesai: santri.CutiSelesai}
	if err := s.simpan(ctx, q, santri, baru, sql.NullInt64{}); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// StartAutoAktifCuti runs AktifkanCutiBerakhir and MulaiCutiTerjadwal on startup
// and then hourly, so cuti starts and ends take effect within the first hour.
func (s *SantriStatusService) StartAutoAktifCuti(interval time.Duration, logf func(job string, total int, err error)) {
	run := func() {
		total, err := s.AktifkanCutiBerakhir()
		logf("auto-aktif cuti", total, err)
		total, err = s.MulaiCutiTerjadwal()
		logf("mulai cuti terjadwal", total, err)
	}
	go func() {
		run()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			run()
		}
	}()
}

func (s *SantriStatusService) ListRiwayatKelas(kelasID int64) ([]models.SantriStatusLogResponse, error) {
	rows, err := s.querier.ListSantriStatusLogByKelas(context.Background(), sql.NullInt64{Int64: kelasID, Valid: true})
	if err != nil {
		return nil, err
	}
	out := make([]models.SantriStatusLogResponse, len(rows))
	for i, r := range rows {
		out[i] = models.SantriStatusLogResponse{
			ID:             r.ID,
			SantriID:       r.SantriID,
			SantriNama:     r.SantriNama,
			StatusLama:     r.StatusLama,
			StatusBaru:     r.StatusBaru,
			Alasan:         r.Alasan,
			AlasanKategori: r.AlasanKategori,
			CutiMulai:      r.CutiMulai,
			CutiSelesai:    r.CutiSelesai,
			TanggalEfektif: r.TanggalEfektif,
			DibuatOlehNama: r.DibuatOlehNama,
			CreatedAt:      r.CreatedAt.In(wib).Format("2006-01-02 15:04"),
		}
	}
	return out, nil
}
