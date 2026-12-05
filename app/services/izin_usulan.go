package services

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Jenis balasan santri atas pesan otomatis.
const (
	BalasanIzin   = "izin"   // menyatakan tidak bisa hadir
	BalasanUcapan = "ucapan" // hanya terima kasih / siap / emoji
	BalasanLain   = "lain"
)

// izinJendelaSetelahMulai: balasan masih dihitung untuk pertemuan sampai
// 30 menit setelah kelas mulai (I-01).
const izinJendelaSetelahMulai = 30 * time.Minute

var ErrIzinSudahDiputuskan = errors.New("usulan izin sudah diputuskan")

var (
	// Kalimat yang jelas menyatakan tidak hadir.
	izinKuat = regexp.MustCompile(`\b(sakit|demam|berhalangan|halangan|dirawat|opname)\b|\b(tidak|tdk|gak|ga|gk|nggak|ngga|enggak|g)\s+(bisa|bs|dapat)\s+(hadir|ikut|join|datang|masuk kelas|kelas|ngaji)\b|\bgabisa\s+(hadir|ikut|join)\b|\b(tidak|tdk|gak|ga|nggak|enggak)\s+hadir\b|\b(absen|libur|skip)\s+dulu\b`)
	izinKata = regexp.MustCompile(`\b(izin|ijin|idzin)\b`)
	// "izin bertanya" dsb. adalah sopan santun, bukan izin tidak hadir.
	izinBukan  = regexp.MustCompile(`\b(izin|ijin|idzin)\s+(bertanya|tanya|share|berbagi|menyampaikan|japri|info|mengirim|kirim|bertanya)\b`)
	izinSakit  = regexp.MustCompile(`\b(sakit|demam|dirawat|opname|meriang|flu|pilek|batuk)\b|kurang (sehat|fit)`)
	ucapanKata = map[string]bool{}
)

func init() {
	for _, w := range strings.Fields(`siap sip ok oke okay okey okee okeh baik baiklah insyaallah insyallah insya insyaa inshaallah in syaa sya allah
		terima kasih terimakasih makasih makasi trims tq thanks thank you thx jazakallah jazakallahu jazakillah jazakumullah khair khairan khoir khoiron
		barakallah barakallahu fiik fiikum fik aamiin amin aamin alhamdulillah nggih njih inggih ya iya yaa iyaa kak ka kakak ustadz ustad ustadzah
		ustazah ustaz ust admin min sama noted mantap hadir sudah udah dicatat banyak semoga dimudahkan wa iyyak iyyakum waiyyak waiyyakum`) {
		ucapanKata[w] = true
	}
}

// KlasifikasiBalasan membaca balasan santri dengan aturan kata kunci. Hasil
// izin selalu menjadi usulan yang dikonfirmasi Admin, jadi kekeliruan tidak
// langsung mengubah absensi; pesan yang tidak dikenali tetap masuk
// "perlu dibalas".
func KlasifikasiBalasan(isi string) (jenis, status string) {
	t := strings.ToLower(strings.TrimSpace(isi))
	if t == "" {
		return BalasanLain, ""
	}
	if izinKuat.MatchString(t) || (izinKata.MatchString(t) && !izinBukan.MatchString(t)) {
		if izinSakit.MatchString(t) {
			return BalasanIzin, "sakit"
		}
		return BalasanIzin, "izin"
	}
	if strings.Contains(t, "?") || len([]rune(t)) > 80 {
		return BalasanLain, ""
	}
	kata := strings.FieldsFunc(t, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, w := range kata {
		if !ucapanKata[w] && w != "2" {
			return BalasanLain, ""
		}
	}
	return BalasanUcapan, ""
}

// IzinService membuat dan memutuskan usulan izin dari balasan santri.
type IzinService struct {
	q   *queries.Querier
	log *slog.Logger
	now func() time.Time
}

func NewIzinService(q *queries.Querier) *IzinService {
	return &IzinService{q: q, log: slog.Default(), now: time.Now}
}

// Proses dijalankan untuk setiap pesan masuk santri yang baru tersimpan.
// Kegagalan dicatat di log saja; pesan tetap ada di kotak masuk.
func (s *IzinService) Proses(ctx context.Context, santriID, pesanID int64, isi string, waktu time.Time) {
	if err := s.proses(ctx, santriID, pesanID, isi, waktu); err != nil {
		s.log.Warn("izin: proses balasan gagal", "santri_id", santriID, "pesan_id", pesanID, "err", err)
	}
}

func (s *IzinService) proses(ctx context.Context, santriID, pesanID int64, isi string, waktu time.Time) error {
	jenis, status := KlasifikasiBalasan(isi)
	switch jenis {
	case BalasanIzin:
		jadwalID, ok, err := s.pertemuanTerbuka(ctx, santriID, waktu)
		if err != nil || !ok {
			return err
		}
		_, err = s.q.CreateIzinUsulan(ctx, queries.CreateIzinUsulanParams{
			JadwalPertemuanID: jadwalID, SantriID: santriID, StatusUsulan: status,
			PesanID: sql.NullInt64{Int64: pesanID, Valid: pesanID > 0}, Kutipan: sapaPotong(isi, 300), Now: s.now().UTC(),
		})
		return err
	case BalasanUcapan:
		otomatis, err := s.balasanAtasOtomatis(ctx, santriID, pesanID)
		if err != nil || !otomatis {
			return err
		}
		return s.q.SetSapaPercakapanStatus(ctx, queries.SetSapaPercakapanStatusParams{Status: SapaStatusSelesai, UpdatedAt: s.now().UTC(), SantriID: santriID})
	}
	return nil
}

// pertemuanTerbuka mencari pertemuan yang pengingatnya sudah terkirim ke
// santri dan belum lewat 30 menit setelah mulai. Bila ada beberapa, pilih
// yang mulainya paling dekat.
func (s *IzinService) pertemuanTerbuka(ctx context.Context, santriID int64, waktu time.Time) (int64, bool, error) {
	rows, err := s.q.ListPengingatTerkirimSantri(ctx, queries.ListPengingatTerkirimSantriParams{
		SantriID: sql.NullInt64{Int64: santriID, Valid: true}, Sampai: sql.NullTime{Time: waktu.UTC(), Valid: true},
	})
	if err != nil {
		return 0, false, err
	}
	type kandidat struct {
		id    int64
		mulai time.Time
	}
	var ada []kandidat
	for _, r := range rows {
		if r.JadwalStatus == "dibatalkan" || !r.JadwalID.Valid {
			continue
		}
		mulai, err := pengingatMulai(r.Tanggal, r.JamMulai)
		if err != nil || waktu.After(mulai.Add(izinJendelaSetelahMulai)) {
			continue
		}
		ada = append(ada, kandidat{r.JadwalID.Int64, mulai})
	}
	if len(ada) == 0 {
		return 0, false, nil
	}
	sort.Slice(ada, func(i, j int) bool { return ada[i].mulai.Before(ada[j].mulai) })
	return ada[0].id, true, nil
}

// balasanAtasOtomatis: pesan keluar terakhir sebelum balasan ini adalah
// pesan otomatis di luar sapaan (pengingat kelas, nanti rapor).
func (s *IzinService) balasanAtasOtomatis(ctx context.Context, santriID, pesanID int64) (bool, error) {
	rows, err := s.q.ListSapaPesanSantri(ctx, queries.ListSapaPesanSantriParams{SantriID: santriID, Limit: 10})
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		if r.ID == pesanID {
			continue
		}
		if r.Arah != SapaPesanKeluar {
			// Another message from the santri since the automatic one may
			// hold a question; leave the thread for Admin.
			return false, nil
		}
		return r.Sumber == SapaSumberOtomatis && !r.AntreanID.Valid, nil
	}
	return false, nil
}

// Putuskan: aksi "izin" atau "sakit" mengonfirmasi, "tolak" menolak.
func (s *IzinService) Putuskan(ctx context.Context, actorID, id int64, aksi string) error {
	if aksi != "izin" && aksi != "sakit" && aksi != "tolak" {
		return sapaInputErr("aksi izin tidak valid")
	}
	tx, err := s.q.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.q.WithTx(tx)
	u, err := q.GetIzinUsulan(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return sapaInputErr("usulan izin tidak ditemukan")
	}
	if err != nil {
		return err
	}
	if u.Status != "usulan" {
		return ErrIzinSudahDiputuskan
	}
	now := s.now().UTC()
	status, statusUsulan, diterapkan := "ditolak", u.StatusUsulan, ""
	if aksi != "tolak" {
		status, statusUsulan = "dikonfirmasi", aksi
		if u.PertemuanID > 0 && u.PertemuanStatus == "selesai" {
			if diterapkan, err = s.terapkan(ctx, q, u.PertemuanID, u.SantriID, aksi, now); err != nil {
				return err
			}
		}
	}
	n, err := q.PutuskanIzinUsulan(ctx, queries.PutuskanIzinUsulanParams{
		Status: status, StatusUsulan: statusUsulan, Diterapkan: diterapkan,
		DiputuskanOleh: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, Now: sql.NullTime{Time: now, Valid: true}, ID: id,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrIzinSudahDiputuskan
	}
	// A confirmation answers the santri's izin message: close the thread
	// unless the santri wrote again. A rejection means the message is not
	// an izin and still needs a normal reply.
	if aksi == "tolak" {
		return tx.Commit()
	}
	if p, err := q.GetSapaPercakapan(ctx, u.SantriID); err == nil && u.PesanID.Valid && p.MasukTerakhirID.Valid && p.MasukTerakhirID.Int64 == u.PesanID.Int64 && p.Status == SapaStatusPerlu {
		if err := q.SetSapaPercakapanStatus(ctx, queries.SetSapaPercakapanStatusParams{Status: SapaStatusSelesai, UpdatedAt: now, SantriID: u.SantriID}); err != nil {
			return err
		}
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return tx.Commit()
}

// terapkan (I-05): pertemuan sudah ditutup guru; hanya status alpa yang
// diganti, catatan guru lain tidak ditimpa.
func (s *IzinService) terapkan(ctx context.Context, q *queries.Querier, pertemuanID, santriID int64, status string, now time.Time) (string, error) {
	a, err := q.GetAbsensiStatusSantri(ctx, queries.GetAbsensiStatusSantriParams{PertemuanID: pertemuanID, SantriID: santriID})
	if errors.Is(err, sql.ErrNoRows) {
		return "tidak diterapkan: santri tidak ada di absensi", nil
	}
	if err != nil {
		return "", err
	}
	if a.Status != "alpa" {
		return "tidak diterapkan: guru mencatat " + a.Status, nil
	}
	catatan := "izin via Admin Kelas"
	if strings.TrimSpace(a.Catatan) != "" {
		catatan = strings.TrimSpace(a.Catatan) + " (izin via Admin Kelas)"
	}
	if _, err := q.SetAbsensiIzinDariAlpa(ctx, queries.SetAbsensiIzinDariAlpaParams{
		Status: status, Catatan: catatan, Now: now, PertemuanID: pertemuanID, SantriID: santriID,
	}); err != nil {
		return "", err
	}
	return "diterapkan ke absensi", nil
}

// UntukPertemuan memberi nilai awal form tutup pertemuan (I-04): santri
// dengan izin terkonfirmasi untuk pertemuan ini.
func (s *IzinService) UntukPertemuan(ctx context.Context, pertemuanID int64) (map[int64]models.IzinAdmin, error) {
	rows, err := s.q.ListIzinDikonfirmasiPertemuan(ctx, sql.NullInt64{Int64: pertemuanID, Valid: true})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]models.IzinAdmin, len(rows))
	for _, r := range rows {
		out[r.SantriID] = models.IzinAdmin{Status: r.StatusUsulan, Kutipan: r.Kutipan}
	}
	return out, nil
}

// TerapkanSaatDitutup applies confirmed izin not yet applied to a meeting
// the guru is closing.
func (s *IzinService) TerapkanSaatDitutup(ctx context.Context, q *queries.Querier, pertemuanID int64) error {
	rows, err := q.ListIzinBelumDiterapkanPertemuan(ctx, sql.NullInt64{Int64: pertemuanID, Valid: true})
	if err != nil {
		return err
	}
	now := s.now().UTC()
	for _, r := range rows {
		d, err := s.terapkan(ctx, q, pertemuanID, r.SantriID, r.StatusUsulan, now)
		if err != nil {
			return err
		}
		if err := q.SetIzinUsulanDiterapkan(ctx, queries.SetIzinUsulanDiterapkanParams{Diterapkan: d, ID: r.ID}); err != nil {
			return err
		}
	}
	return nil
}
