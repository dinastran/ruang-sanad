package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Sapa Mahasantri: Admin Kelas menyapa santri aktif setiap hari lewat GOWA
// (device admin_kelas) untuk membangun kedekatan. Sistem menyusun antrean
// berprioritas, mengirim template yang disetujui satu per satu dengan jeda
// acak, lalu mencatat kontak ke riayah_kontak (jenis sapa_otomatis) supaya
// penanda "lama tidak dikontak" ikut tertutup. Sapaan otomatis tidak menutup
// tindak lanjut alpa: itu tetap butuh percakapan manusia.

const (
	SapaPrioritasBaru      = "santri_baru"
	SapaPrioritasPerhatian = "perhatian"
	SapaPrioritasLama      = "lama"
	SapaPrioritasMomen     = "momen"
	SapaPrioritasManual    = "manual"

	SapaJenisKontak     = "sapa_otomatis"
	SapaPurpose         = "sapa"
	SapaPurposeBalas    = "balasan_admin"
	sapaPrioritasKirim  = 60
	balasPrioritasKirim = 10
	balasTundaWorker    = 2 * time.Minute
	sapaDeviceRole      = "admin_kelas"
	sapaBaruHari        = 30
	sapaMomenToleransi  = 3
	sapaMaksPercobaan   = 3
	sapaJedaUlang       = 5 * time.Minute
	sapaMacetSetelah    = 10 * time.Minute
	sapaPanjangPesanMax = 1500
)

var sapaTemaValid = []string{"santri_baru", "perhatian", "momen", "rutin"}

// sapaMomenBulan are the learning milestones (months since start).
var sapaMomenBulan = []int{1, 3, 6, 12}

// SapaVariabel lists the template variables in display order.
var SapaVariabel = []string{"{panggilan}", "{nama}", "{kelas}", "{guru}", "{jadwal}", "{lama_belajar}", "{pengirim}"}

var (
	ErrSapaInput    = errors.New("input sapa tidak valid")
	ErrSapaTidakAda = errors.New("data sapa tidak ditemukan")
	sapaVariabelRe  = regexp.MustCompile(`\{[a-z_]+\}`)
	sapaJamRe       = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

func sapaInputErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrSapaInput, fmt.Sprintf(format, a...))
}

type SapaService struct {
	querier *queries.Querier
	riayah  *RiayahSantriService
	outbox  *AdminKelasOutboxService // mesin kirim bersama nomor Admin Kelas
	now     func() time.Time
	rnd     *rand.Rand
	log     *slog.Logger
	drafter SapaDrafter // nil = Hermes belum dikonfigurasi
	nomor   sapaPetaNomor
	// webhookAktif: SAPA_GOWA_WEBHOOK_SECRET is set, so replies arrive.
	webhookAktif bool
	izin         *IzinService     // nil = balasan tidak dibaca sebagai izin/ucapan
	broadcast    BroadcastBalasan // nil = balasan tidak dicatat untuk broadcast
}

// SetBroadcast records replies from this number for the Broadcast menu.
func (s *SapaService) SetBroadcast(b BroadcastBalasan) { s.broadcast = b }

func NewSapaService(q *queries.Querier, riayah *RiayahSantriService, outbox *AdminKelasOutboxService) *SapaService {
	s := &SapaService{querier: q, riayah: riayah, outbox: outbox, now: time.Now, rnd: rand.New(rand.NewSource(time.Now().UnixNano())), log: slog.Default()}
	if outbox != nil {
		outbox.Daftar(SapaPurpose, AKHandler{Cek: s.cekSapa, Sent: s.sapaTerkirim, Batal: s.sapaBatal})
		outbox.Daftar(SapaPurposeBalas, AKHandler{Sent: s.balasTerkirim})
	}
	return s
}

// siapKirim reports whether the Admin Kelas send engine has a GOWA client.
func (s *SapaService) siapKirim() bool { return s.outbox != nil && s.outbox.Gateway() != nil }

func (s *SapaService) nowUTC() time.Time { return s.now().UTC().Truncate(time.Second) }

func sapaTanggal(t time.Time) string { return t.In(wib).Format("2006-01-02") }

func sapaPotong(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

func (s *SapaService) withTx(ctx context.Context, fn func(q *queries.Querier) error) error {
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(s.querier.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// device returns the GOWA device id for Admin Kelas from crm_settings.
func (s *SapaService) device(ctx context.Context) (string, error) {
	settings, err := s.querier.GetCRMSettings(ctx)
	if err != nil {
		return "", err
	}
	devices := map[string]string{}
	_ = json.Unmarshal([]byte(settings.GowaDevices), &devices)
	return strings.TrimSpace(devices[sapaDeviceRole]), nil
}

// --- template rendering -------------------------------------------------------

type sapaSantriData struct {
	Nama, Kelas, Guru, Jadwal string
	GuruJenisKelamin          string // "L", "P", atau kosong
	Mulai                     time.Time
	MulaiValid                bool
}

// sapaPanggilan takes the first word of the name that has letters.
func sapaPanggilan(nama string) string {
	for _, w := range strings.Fields(nama) {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) })
		if w != "" {
			return "Kak " + w
		}
	}
	return "Kak"
}

// sapaGuruPrefiks are titles that may already sit in a guru's name or right
// before {guru} in a template; they are dropped so the title is never doubled.
var sapaGuruPrefiks = []string{"ustadzah", "ustadz", "ustazah", "ustaz", "ust."}

// sapaGuru renders a guru as "Ustadz <nama depan>" (L) or "Ustadzah <nama
// depan>" (P). With unknown gender only the first name is used, so a santri
// is never greeted with the wrong title.
func sapaGuru(nama, jenisKelamin string) string {
	var depan string
	for _, w := range strings.Fields(nama) {
		if sapaAdalahGelarGuru(w) {
			continue
		}
		if strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) }) != "" {
			depan = strings.TrimRight(w, ",.")
			break
		}
	}
	if depan == "" {
		return ""
	}
	switch strings.ToUpper(strings.TrimSpace(jenisKelamin)) {
	case "L":
		return "Ustadz " + depan
	case "P":
		return "Ustadzah " + depan
	}
	return depan
}

func sapaAdalahGelarGuru(w string) bool {
	w = strings.ToLower(w)
	for _, p := range sapaGuruPrefiks {
		if w == p {
			return true
		}
	}
	return false
}

// sapaGuruTitelRe matches a title typed right before {guru} in a template
// ("Ustadzah {guru}"), which {guru} now supplies itself.
var sapaGuruTitelRe = regexp.MustCompile(`(?i)\b(?:ustadzah|ustadz|ustazah|ustaz|ust\.)\s*(?:/\s*ah\s*)?\{guru\}`)

// sapaLamaBelajar formats the time since start in words.
func sapaLamaBelajar(mulai, hari time.Time) string {
	days := int(sapaTanggalTime(hari).Sub(sapaTanggalTime(mulai)).Hours() / 24)
	switch {
	case days < 7:
		return "beberapa hari"
	case days < 30:
		return fmt.Sprintf("%d pekan", days/7)
	case days < 365:
		return fmt.Sprintf("%d bulan", days/30)
	default:
		tahun, bulan := days/365, (days%365)/30
		if bulan == 0 {
			return fmt.Sprintf("%d tahun", tahun)
		}
		return fmt.Sprintf("%d tahun %d bulan", tahun, bulan)
	}
}

func sapaTanggalTime(t time.Time) time.Time {
	d := t.In(wib)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, wib)
}

// sapaRender fills the template. Empty data falls back to neutral words so a
// message never shows a raw {variable}.
func sapaRender(isi string, d sapaSantriData, pengirim string, hari time.Time) string {
	return sapaRenderTambah(isi, d, pengirim, hari, nil)
}

// sapaRenderTambah renders a template with extra variables (e.g. the
// meeting-reminder ones) on top of the Sapa set.
func sapaRenderTambah(isi string, d sapaSantriData, pengirim string, hari time.Time, tambahan map[string]string) string {
	or := func(v, def string) string {
		if strings.TrimSpace(v) == "" {
			return def
		}
		return strings.TrimSpace(v)
	}
	lama := "beberapa waktu"
	if d.MulaiValid {
		lama = sapaLamaBelajar(d.Mulai, hari)
	}
	isi = sapaGuruTitelRe.ReplaceAllString(isi, "{guru}")
	pairs := make([]string, 0, 2*len(tambahan)+14)
	for k, v := range tambahan {
		pairs = append(pairs, k, v)
	}
	r := strings.NewReplacer(append(pairs,
		"{panggilan}", sapaPanggilan(d.Nama),
		"{nama}", or(d.Nama, "Kakak"),
		"{kelas}", or(d.Kelas, "kelas Kakak"),
		"{guru}", or(sapaGuru(d.Guru, d.GuruJenisKelamin), "guru kelas"),
		"{jadwal}", or(d.Jadwal, "yang sudah dipilih"),
		"{lama_belajar}", lama,
		"{pengirim}", or(pengirim, "Admin Kelas Ruang Sanad"),
	)...)
	return strings.TrimSpace(r.Replace(isi))
}

func sapaCekVariabel(isi string) error {
	known := map[string]bool{}
	for _, v := range SapaVariabel {
		known[v] = true
	}
	for _, v := range sapaVariabelRe.FindAllString(isi, -1) {
		if !known[v] {
			return sapaInputErr("variabel %s tidak dikenal; yang tersedia: %s", v, strings.Join(SapaVariabel, " "))
		}
	}
	return nil
}

// --- queue building -------------------------------------------------------------

type sapaKandidat struct {
	row       queries.ListSapaKandidatRow
	phone     string
	prioritas string
	alasan    string
	tema      string
	tier      int
	skor      float64 // lower = earlier within the tier
}

// sapaMomen reports the milestone (in months) whose date falls within the
// tolerance of hari, and the milestone date.
func sapaMomen(mulai, hari time.Time) (int, time.Time, bool) {
	m := sapaTanggalTime(mulai)
	h := sapaTanggalTime(hari)
	for _, bulan := range sapaMomenBulan {
		target := m.AddDate(0, bulan, 0)
		diff := h.Sub(target).Hours() / 24
		if diff >= -sapaMomenToleransi && diff <= sapaMomenToleransi {
			return bulan, target, true
		}
	}
	return 0, time.Time{}, false
}

func sapaMulai(r queries.ListSapaKandidatRow) (time.Time, bool) {
	if r.MulaiBelajar.Valid {
		return r.MulaiBelajar.Time, true
	}
	if r.TanggalDaftar.Valid {
		return r.TanggalDaftar.Time, true
	}
	return time.Time{}, false
}

// rankKandidat applies the priority order chosen by management: santri baru,
// riayah flags (kehadiran/progres), longest without contact, milestone. The
// milestone also sets the message theme for santri picked by an earlier tier.
func rankKandidat(rows []queries.ListSapaKandidatRow, penanda map[int64][]models.RiayahPenanda, hari time.Time, lewatiHari int64, exclude map[int64]bool) []sapaKandidat {
	batasKontak := sapaTanggalTime(hari).AddDate(0, 0, -int(lewatiHari)).Format("2006-01-02")
	out := make([]sapaKandidat, 0, len(rows))
	for _, r := range rows {
		if exclude[r.ID] {
			continue
		}
		phone := NormalizeLeadPhone(r.NoWa)
		if phone == "" {
			continue
		}
		if lewatiHari > 0 && r.KontakTerakhir != "" && r.KontakTerakhir >= batasKontak {
			continue
		}
		c := sapaKandidat{row: r, phone: phone}
		mulai, okMulai := sapaMulai(r)
		hariBelajar := -1
		if okMulai {
			hariBelajar = int(sapaTanggalTime(hari).Sub(sapaTanggalTime(mulai)).Hours() / 24)
		}
		var momenBulan int
		momen := false
		if okMulai {
			var target time.Time
			momenBulan, target, momen = sapaMomen(mulai, hari)
			// Already greeted around this milestone: not a milestone any more.
			if momen && r.KontakTerakhir != "" && r.KontakTerakhir >= target.AddDate(0, 0, -sapaMomenToleransi).Format("2006-01-02") {
				momen = false
			}
		}
		var alasanPenanda []string
		for _, p := range penanda[r.ID] {
			if p.Kode == models.PenandaKehadiran || p.Kode == models.PenandaProgres {
				alasanPenanda = append(alasanPenanda, p.Alasan)
			}
		}
		lamaKontak := 100000.0 // never contacted sorts first
		if r.KontakTerakhir != "" {
			if t, err := time.ParseInLocation("2006-01-02", r.KontakTerakhir, wib); err == nil {
				lamaKontak = sapaTanggalTime(hari).Sub(t).Hours() / 24
			}
		}
		switch {
		case hariBelajar >= 0 && hariBelajar <= sapaBaruHari && r.KontakTerakhir == "":
			c.tier, c.prioritas, c.tema = 0, SapaPrioritasBaru, "santri_baru"
			c.alasan = fmt.Sprintf("Santri baru: %d hari sejak mulai, belum pernah dikontak", hariBelajar)
			c.skor = -float64(hariBelajar) // longest waiting first
		case len(alasanPenanda) > 0:
			c.tier, c.prioritas, c.tema = 1, SapaPrioritasPerhatian, "perhatian"
			c.alasan = "Penanda riayah: " + strings.Join(alasanPenanda, "; ")
			c.skor = -lamaKontak
		case momen:
			// Milestones are date-bound: they rank before the general
			// "longest without contact" pool or they would never be reached.
			c.tier, c.prioritas, c.tema = 2, SapaPrioritasMomen, "momen"
			c.alasan = fmt.Sprintf("Momen %d bulan belajar", momenBulan)
			c.skor = -lamaKontak
		default:
			c.tier, c.prioritas, c.tema = 3, SapaPrioritasLama, "rutin"
			if r.KontakTerakhir == "" {
				c.alasan = "Belum pernah dikontak"
			} else {
				c.alasan = fmt.Sprintf("Kontak terakhir %s (%d hari lalu)", r.KontakTerakhir, int(lamaKontak))
			}
			c.skor = -lamaKontak
		}
		if momen && c.tier < 2 {
			c.tema = "momen"
			c.alasan += fmt.Sprintf(" · momen %d bulan belajar", momenBulan)
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].tier != out[j].tier {
			return out[i].tier < out[j].tier
		}
		if out[i].skor != out[j].skor {
			return out[i].skor < out[j].skor
		}
		return out[i].row.ID < out[j].row.ID
	})
	return out
}

func (s *SapaService) templatePerTema(ctx context.Context) (map[string][]queries.SapaTemplate, error) {
	rows, err := s.querier.ListSapaTemplateAktif(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string][]queries.SapaTemplate{}
	for _, t := range rows {
		out[t.Tema] = append(out[t.Tema], t)
	}
	return out, nil
}

func (s *SapaService) pilihTemplate(per map[string][]queries.SapaTemplate, tema string) (queries.SapaTemplate, bool) {
	list := per[tema]
	if len(list) == 0 {
		list = per["rutin"]
	}
	if len(list) == 0 {
		return queries.SapaTemplate{}, false
	}
	return list[s.rnd.Intn(len(list))], true
}

// IsiAntrean tops the queue of a WIB date up to the daily quota. Rows that
// were skipped or cancelled free their slot for the next candidate.
func (s *SapaService) IsiAntrean(ctx context.Context, tanggal string) (int, error) {
	hari, err := time.ParseInLocation("2006-01-02", tanggal, wib)
	if err != nil {
		return 0, sapaInputErr("tanggal tidak valid")
	}
	set, err := s.querier.GetSapaPengaturan(ctx)
	if err != nil {
		return 0, err
	}
	used, err := s.querier.CountSapaAntreanTerpakai(ctx, tanggal)
	if err != nil {
		return 0, err
	}
	need := set.KuotaHarian - used
	if need <= 0 {
		return 0, nil
	}
	templates, err := s.templatePerTema(ctx)
	if err != nil {
		return 0, err
	}
	if len(templates) == 0 {
		return 0, nil
	}
	exclude := map[int64]bool{}
	scheduled, err := s.querier.ListSapaSantriTerjadwal(ctx, sapaTanggal(s.now()))
	if err != nil {
		return 0, err
	}
	for _, id := range scheduled {
		exclude[id] = true
	}
	existing, err := s.querier.ListSapaAntreanTanggal(ctx, tanggal)
	if err != nil {
		return 0, err
	}
	for _, e := range existing {
		exclude[e.SantriID] = true // UNIQUE(santri_id, tanggal)
	}
	rows, err := s.querier.ListSapaKandidat(ctx)
	if err != nil {
		return 0, err
	}
	penanda := map[int64][]models.RiayahPenanda{}
	if s.riayah != nil {
		items, _, err := s.riayah.ListPerhatian(models.RiayahViewer{}, s.now().In(wib))
		if err != nil {
			return 0, err
		}
		for _, it := range items {
			penanda[it.ID] = it.Penanda
		}
	}
	ranked := rankKandidat(rows, penanda, hari, set.LewatiHari, exclude)
	urutan, err := s.querier.MaxSapaAntreanUrutan(ctx, tanggal)
	if err != nil {
		return 0, err
	}
	now := s.nowUTC()
	added := 0
	for _, c := range ranked {
		if int64(added) >= need {
			break
		}
		t, ok := s.pilihTemplate(templates, c.tema)
		if !ok {
			break
		}
		mulai, okMulai := sapaMulai(c.row)
		pesan := sapaRender(t.Isi, sapaSantriData{Nama: c.row.Nama, Kelas: c.row.NamaKelas, Guru: c.row.GuruNama, GuruJenisKelamin: c.row.GuruJenisKelamin, Jadwal: c.row.Jadwal, Mulai: mulai, MulaiValid: okMulai}, set.NamaPengirim, hari)
		urutan++
		if _, err := s.querier.CreateSapaAntrean(ctx, queries.CreateSapaAntreanParams{
			SantriID: c.row.ID, Tanggal: tanggal, Urutan: urutan, Prioritas: c.prioritas, Alasan: c.alasan,
			Tema: t.Tema, TemplateID: sql.NullInt64{Int64: t.ID, Valid: true}, Pesan: pesan, NoWa: c.phone,
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return added, err
		}
		added++
	}
	return added, nil
}

// --- worker ------------------------------------------------------------------------

type SapaTickResult struct {
	Disusun int
	Antre   int // greetings handed to the send engine
	Sent    int
	Failed  int
	Skipped int
	Note    string
}

func sapaJam(hm string, hari time.Time) time.Time {
	d := hari.In(wib)
	t, err := time.ParseInLocation("15:04", hm, wib)
	if err != nil {
		return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, wib)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), 0, 0, wib)
}

// sapaJeda is the random-looking but stable gap after the message with this id.
func sapaJeda(id, minS, maxS int64) time.Duration {
	if maxS < minS {
		maxS = minS
	}
	h := fnv.New32a()
	_, _ = fmt.Fprintf(h, "sapa-%d", id)
	span := maxS - minS + 1
	return time.Duration(minS+int64(h.Sum32())%span) * time.Second
}

// Tick runs one worker cycle: housekeeping, queue for today/tomorrow, and at
// most one send when the switch, window, quota and gap allow it.
func (s *SapaService) Tick(ctx context.Context) (SapaTickResult, error) {
	var res SapaTickResult
	now := s.nowUTC()
	hariIni := sapaTanggal(now)
	besok := sapaTanggal(now.In(wib).AddDate(0, 0, 1))
	if err := s.querier.FailStuckSapa(ctx, queries.FailStuckSapaParams{UpdatedAt: now, UpdatedAt_2: now.Add(-sapaMacetSetelah)}); err != nil {
		return res, err
	}
	if err := s.querier.HapusSapaLampauBelumDicoba(ctx, hariIni); err != nil {
		return res, err
	}
	if err := s.querier.GagalkanSapaLampau(ctx, queries.GagalkanSapaLampauParams{UpdatedAt: now, Tanggal: hariIni}); err != nil {
		return res, err
	}
	set, err := s.querier.GetSapaPengaturan(ctx)
	if err != nil {
		return res, err
	}
	// Tomorrow is always prepared so Admin can review it; today only while on.
	tanggalIsi := []string{besok}
	if set.Aktif == 1 {
		tanggalIsi = []string{hariIni, besok}
	}
	for _, t := range tanggalIsi {
		n, err := s.IsiAntrean(ctx, t)
		if err != nil {
			return res, err
		}
		res.Disusun += n
	}
	if set.Aktif != 1 {
		res.Note = "Sapa Mahasantri dimatikan"
		return res, nil
	}
	start, end := sapaJam(set.JamMulai, now), sapaJam(set.JamSelesai, now)
	if now.Before(start) || !now.Before(end) {
		res.Note = "di luar jam kirim"
		return res, nil
	}
	sent, err := s.querier.CountSapaTerkirimTanggal(ctx, hariIni)
	if err != nil {
		return res, err
	}
	if sent >= set.KuotaHarian {
		res.Note = "kuota harian tercapai"
		return res, nil
	}
	// One greeting at a time in the shared engine: the next is queued only
	// once the previous one is settled, so the daily quota stays exact.
	aktif, err := s.querier.CountActiveOutboxPurpose(ctx, SapaPurpose)
	if err != nil {
		return res, err
	}
	if aktif > 0 {
		res.Note = "menunggu sapaan sebelumnya terkirim"
		return res, nil
	}
	if !s.siapKirim() {
		res.Note = "GOWA API key Admin Kelas belum diatur (GOWA_ADMIN_KELAS_API_KEY)"
		return res, nil
	}
	next, err := s.querier.NextSapaDue(ctx, queries.NextSapaDueParams{Tanggal: hariIni, KirimSetelah: sql.NullTime{Time: now, Valid: true}})
	if errors.Is(err, sql.ErrNoRows) {
		res.Note = "antrean hari ini habis"
		return res, nil
	}
	if err != nil {
		return res, err
	}
	return s.antrekan(ctx, next, set, now, end, res)
}

// sapaPeriksa checks the santri just before queueing and again before
// sending. alasan != "" means the greeting is skipped.
func (s *SapaService) sapaPeriksa(ctx context.Context, a queries.SapaAntrean, set queries.SapaPengaturan, now time.Time) (phone, alasan string, err error) {
	info, err := s.querier.GetSantriSapaInfo(ctx, a.SantriID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "santri sudah dihapus", nil
	}
	if err != nil {
		return "", "", err
	}
	if info.Status != "aktif" {
		return "", "status santri sekarang " + info.Status, nil
	}
	if info.Optout {
		return "", "santri tidak ingin disapa otomatis", nil
	}
	phone = NormalizeLeadPhone(info.NoWa)
	if phone == "" {
		return "", "nomor WA santri kosong atau tidak valid", nil
	}
	if a.Prioritas != SapaPrioritasManual && set.LewatiHari > 0 {
		terakhir, err := s.querier.GetKontakTerakhirSantri(ctx, a.SantriID)
		if err != nil {
			return "", "", err
		}
		batas := sapaTanggalTime(now).AddDate(0, 0, -int(set.LewatiHari)).Format("2006-01-02")
		if terakhir != "" && terakhir >= batas {
			return "", "sudah dikontak " + terakhir, nil
		}
	}
	if strings.TrimSpace(a.Pesan) == "" {
		return "", "pesan kosong", nil
	}
	return phone, "", nil
}

// antrekan claims one sapa_antrean row and hands it to the send engine.
func (s *SapaService) antrekan(ctx context.Context, a queries.SapaAntrean, set queries.SapaPengaturan, now, batas time.Time, res SapaTickResult) (SapaTickResult, error) {
	phone, alasan, err := s.sapaPeriksa(ctx, a, set, now)
	if err != nil {
		return res, err
	}
	err = s.withTx(ctx, func(q *queries.Querier) error {
		n, err := q.ClaimSapaAntrean(ctx, queries.ClaimSapaAntreanParams{UpdatedAt: now, ID: a.ID})
		if err != nil || n == 0 {
			if n == 0 && err == nil {
				res.Note = "antrean sudah diproses"
			}
			return err
		}
		if alasan != "" {
			res.Skipped++
			res.Note = alasan
			return q.SetSapaStatus(ctx, queries.SetSapaStatusParams{Status: "dilewati", LastError: alasan, UpdatedAt: now, ID: a.ID})
		}
		_, _, err = s.outbox.Enqueue(ctx, q, AKEnqueue{
			Purpose: SapaPurpose, ToPhone: phone, Body: a.Pesan, RefType: "sapa_antrean", RefID: a.ID,
			SantriID: a.SantriID, IdempotencyKey: fmt.Sprintf("sapa:%d:%d", a.ID, a.Percobaan+1), Prioritas: sapaPrioritasKirim,
			NotBefore: now, KirimPalingLambat: &batas,
		})
		if err == nil {
			res.Antre++
		}
		return err
	})
	return res, err
}

func (s *SapaService) antreanDariOutbox(ctx context.Context, q *queries.Querier, row queries.WaOutbox) (queries.SapaAntrean, error) {
	if q == nil {
		q = s.querier
	}
	return q.GetSapaAntrean(ctx, row.ReferenceID.Int64)
}

// cekSapa re-checks a queued greeting right before the engine sends it.
func (s *SapaService) cekSapa(ctx context.Context, row queries.WaOutbox) (AKCek, error) {
	a, err := s.antreanDariOutbox(ctx, nil, row)
	if errors.Is(err, sql.ErrNoRows) {
		return AKCek{Alasan: "antrean sapa sudah dihapus"}, nil
	}
	if err != nil {
		return AKCek{}, err
	}
	if a.Status != "mengirim" {
		return AKCek{Alasan: "antrean sapa sudah " + a.Status}, nil
	}
	set, err := s.querier.GetSapaPengaturan(ctx)
	if err != nil {
		return AKCek{}, err
	}
	if set.Aktif != 1 {
		return AKCek{Alasan: "Sapa Mahasantri dimatikan"}, nil
	}
	_, alasan, err := s.sapaPeriksa(ctx, a, set, s.nowUTC())
	if err != nil || alasan != "" {
		return AKCek{Alasan: alasan}, err
	}
	return AKCek{Kirim: true, Body: a.Pesan}, nil
}

// CatatPesanOtomatis stores an automatic message (e.g. a class reminder) in
// the santri's Sapa thread, so a reply arrives with its context.
func (s *SapaService) CatatPesanOtomatis(ctx context.Context, q *queries.Querier, santriID int64, phone, isi, msgID string) error {
	_, err := s.simpanPesan(ctx, q, sapaPesanBaru{
		SantriID: santriID, Phone: phone, Arah: SapaPesanKeluar, Sumber: SapaSumberOtomatis,
		Isi: isi, WaID: msgID, Waktu: s.nowUTC(),
	})
	return err
}

// sapaTerkirim records a delivered greeting inside the engine's transaction.
func (s *SapaService) sapaTerkirim(ctx context.Context, q *queries.Querier, row queries.WaOutbox, msgID string) error {
	a, err := s.antreanDariOutbox(ctx, q, row)
	if err != nil {
		return err
	}
	now := s.nowUTC()
	uji := row.Uji == 1
	tujuan := row.ToChatID
	if uji {
		set, err := q.GetSapaPengaturan(ctx)
		if err != nil {
			return err
		}
		tujuan = NormalizeLeadPhone(set.NoUji)
	}
	var kontakID sql.NullInt64
	if !uji {
		r, err := q.CreateRiayahKontak(ctx, queries.CreateRiayahKontakParams{
			SantriID: a.SantriID, Tanggal: sapaTanggal(now), Media: "wa", Jenis: SapaJenisKontak,
			Catatan: "Sapa Mahasantri (" + a.Tema + "): " + sapaPotong(row.Body, 300),
		})
		if err != nil {
			return err
		}
		id, err := r.LastInsertId()
		if err != nil {
			return err
		}
		kontakID = sql.NullInt64{Int64: id, Valid: true}
	}
	if err := q.MarkSapaTerkirim(ctx, queries.MarkSapaTerkirimParams{
		Pesan: row.Body, NoWa: tujuan, Uji: row.Uji, WaMessageID: msgID,
		TerkirimAt: sql.NullTime{Time: now, Valid: true}, RiayahKontakID: kontakID, UpdatedAt: now, ID: a.ID,
	}); err != nil {
		return err
	}
	if uji {
		return nil // test sends are not part of any santri's conversation
	}
	_, err = s.simpanPesan(ctx, q, sapaPesanBaru{
		SantriID: a.SantriID, Phone: tujuan, Arah: SapaPesanKeluar, Sumber: SapaSumberOtomatis,
		Isi: row.Body, WaID: msgID, AntreanID: a.ID, Waktu: now,
	})
	return err
}

// sapaBatal closes the sapa_antrean row when the engine did not send.
func (s *SapaService) sapaBatal(ctx context.Context, row queries.WaOutbox, status, alasan string) error {
	a, err := s.antreanDariOutbox(ctx, nil, row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil || a.Status != "mengirim" {
		return err
	}
	st := "gagal"
	switch status {
	case "cancelled":
		st = "dilewati"
	case "uncertain":
		alasan = "tidak pasti terkirim, tidak dikirim ulang: " + alasan
	case "expired":
		alasan = "lewat jam kirim: " + alasan
	}
	return s.querier.SetSapaStatus(ctx, queries.SetSapaStatusParams{Status: st, LastError: sapaPotong(alasan, 300), UpdatedAt: s.nowUTC(), ID: a.ID})
}

// --- page & admin actions ---------------------------------------------------------

func sapaPengaturanModel(p queries.SapaPengaturan) models.SapaPengaturan {
	return models.SapaPengaturan{
		Aktif: p.Aktif == 1, KuotaHarian: p.KuotaHarian, JamMulai: p.JamMulai, JamSelesai: p.JamSelesai,
		JedaMinDetik: p.JedaMinDetik, JedaMaxDetik: p.JedaMaxDetik, LewatiHari: p.LewatiHari,
		NamaPengirim: p.NamaPengirim, NoUji: p.NoUji, UpdatedAt: formatWIB(p.UpdatedAt),
		KirimAktif: p.KirimAktif == 1, KuotaPerJam: p.KuotaPerJam, KuotaHarianTotal: p.KuotaHarianTotal,
		KuotaHarianKeras: p.KuotaHarianKeras, UjiSapa: p.UjiSapa == 1, UjiPengingat: p.UjiPengingat == 1,
		APIKeyKedaluwarsa: p.ApiKeyKedaluwarsa,
	}
}

func sapaItem(r queries.ListSapaAntreanTanggalRow) models.SapaAntreanItem {
	it := models.SapaAntreanItem{
		ID: r.ID, SantriID: r.SantriID, SantriNama: r.SantriNama, IDMahasantri: r.IDMahasantri, NamaKelas: r.NamaKelas,
		Tanggal: r.Tanggal, Urutan: r.Urutan, Prioritas: r.Prioritas, Alasan: r.Alasan, Tema: r.Tema,
		TemplateID: r.TemplateID.Int64, Pesan: r.Pesan, Status: r.Status, Percobaan: r.Percobaan, LastError: r.LastError,
		Uji: r.Uji == 1, Manual: r.DibuatOleh.Valid,
	}
	if r.TerkirimAt.Valid {
		it.TerkirimAt = r.TerkirimAt.Time.In(wib).Format("15:04")
	}
	return it
}

func (s *SapaService) antrean(ctx context.Context, tanggal string) ([]models.SapaAntreanItem, error) {
	rows, err := s.querier.ListSapaAntreanTanggal(ctx, tanggal)
	if err != nil {
		return nil, err
	}
	out := make([]models.SapaAntreanItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, sapaItem(r))
	}
	return out, nil
}

// Halaman loads everything the Sapa Mahasantri page shows.
func (s *SapaService) Halaman(ctx context.Context) (models.SapaHalaman, error) {
	now := s.now()
	hariIni, besok := sapaTanggal(now), sapaTanggal(now.In(wib).AddDate(0, 0, 1))
	set, err := s.querier.GetSapaPengaturan(ctx)
	if err != nil {
		return models.SapaHalaman{}, err
	}
	out := models.SapaHalaman{Pengaturan: sapaPengaturanModel(set), TanggalBesok: besok, Variabel: SapaVariabel}
	if s.outbox != nil {
		if out.Status, err = s.outbox.Status(ctx); err != nil {
			return out, err
		}
	} else {
		out.Status = models.AdminKelasKirimStatus{KirimAktif: set.KirimAktif == 1, Catatan: "mesin kirim Admin Kelas belum dipasang"}
	}
	if out.HariIni, err = s.antrean(ctx, hariIni); err != nil {
		return out, err
	}
	if out.Besok, err = s.antrean(ctx, besok); err != nil {
		return out, err
	}
	tpl, err := s.querier.ListSapaTemplate(ctx)
	if err != nil {
		return out, err
	}
	for _, t := range tpl {
		out.Template = append(out.Template, models.SapaTemplate{ID: t.ID, Tema: t.Tema, Nama: t.Nama, Isi: t.Isi, IsAktif: t.IsAktif == 1})
	}
	if out.GuruTanpaJenisKelamin, err = s.querier.ListGuruSapaTanpaJenisKelamin(ctx); err != nil {
		return out, err
	}
	opt, err := s.querier.ListSapaOptout(ctx)
	if err != nil {
		return out, err
	}
	for _, o := range opt {
		out.Optout = append(out.Optout, models.SapaOptout{SantriID: o.SantriID, Nama: o.Nama, IDMahasantri: o.IDMahasantri, Alasan: o.Alasan, Oleh: o.Oleh, Tanggal: o.CreatedAt.In(wib).Format("2006-01-02")})
	}
	out.Ringkasan, err = s.ringkasan(ctx, set, now)
	return out, err
}

func (s *SapaService) ringkasan(ctx context.Context, set queries.SapaPengaturan, now time.Time) (models.SapaRingkasan, error) {
	hariIni := sapaTanggal(now)
	r := models.SapaRingkasan{Tanggal: hariIni, KuotaHarian: set.KuotaHarian}
	var err error
	if s.riayah != nil {
		_, rr, err := s.riayah.ListPerhatian(models.RiayahViewer{}, now.In(wib))
		if err != nil {
			return r, err
		}
		r.KontakTercakup, r.CakupanKontakPersen, r.CakupanKontakHari = rr.KontakTercakup, rr.CakupanKontakPersen, rr.CakupanKontakHari
	}
	if r.TerkirimHariIni, err = s.querier.CountSapaTerkirimTanggal(ctx, hariIni); err != nil {
		return r, err
	}
	kandidat, err := s.querier.ListSapaKandidat(ctx)
	if err != nil {
		return r, err
	}
	r.SantriAktif = int64(len(kandidat))
	if set.KuotaHarian > 0 {
		r.PerkiraanSiklusHari = (r.SantriAktif + set.KuotaHarian - 1) / set.KuotaHarian
	}
	// Coverage of the current round: santri greeted within one estimated cycle.
	r.SiklusHari = r.PerkiraanSiklusHari
	sejak := sapaTanggalTime(now).AddDate(0, 0, -int(max(r.SiklusHari, 1))).Format("2006-01-02")
	if r.TersapaSiklus, err = s.querier.CountSantriPernahDisapa(ctx, sejak); err != nil {
		return r, err
	}
	tujuh, err := s.querier.CountSapaRingkasan(ctx, queries.CountSapaRingkasanParams{Tanggal: sapaTanggalTime(now).AddDate(0, 0, -6).Format("2006-01-02"), Tanggal_2: hariIni})
	if err != nil {
		return r, err
	}
	r.Terkirim7Hari, r.Gagal7Hari = tujuh.Terkirim, tujuh.Gagal
	device, err := s.device(ctx)
	if err != nil {
		return r, err
	}
	r.Perangkat = device
	counts, err := s.querier.CountSapaPercakapanStatus(ctx)
	if err != nil {
		return r, err
	}
	for _, c := range counts {
		if c.Status == SapaStatusPerlu {
			r.PerluDibalas = c.Jumlah
		}
	}
	r.KotakMasukAktif = s.webhookAktif
	r.DrafAktif = s.drafter != nil
	if r.TindakLanjutTerbuka, err = s.querier.CountSapaTindakLanjutPerlu(ctx); err != nil {
		return r, err
	}
	r.PerangkatSiap = s.siapKirim() && device != ""
	switch {
	case set.Aktif != 1:
		r.Status, r.Catatan = "mati", "Sapaan otomatis belum dinyalakan. Antrean besok tetap disusun untuk ditinjau."
	case !r.PerangkatSiap:
		r.Status, r.Catatan = "terhambat", "GOWA atau device admin_kelas belum dikonfigurasi."
	case set.UjiSapa == 1 && NormalizeLeadPhone(set.NoUji) != "":
		r.Status, r.Catatan = "uji", "Mode uji: semua sapaan dikirim ke nomor uji, bukan ke santri."
	default:
		start, end := sapaJam(set.JamMulai, now), sapaJam(set.JamSelesai, now)
		if now.Before(start) || !now.Before(end) {
			r.Status, r.Catatan = "menunggu", fmt.Sprintf("Di luar jam kirim (%s–%s WIB).", set.JamMulai, set.JamSelesai)
		} else {
			r.Status, r.Catatan = "berjalan", "Mengirim satu per satu dengan jeda acak."
		}
	}
	return r, nil
}

func (s *SapaService) SimpanPengaturan(ctx context.Context, actorID int64, in models.SapaPengaturan) error {
	in.JamMulai, in.JamSelesai = strings.TrimSpace(in.JamMulai), strings.TrimSpace(in.JamSelesai)
	switch {
	case in.KuotaHarian < 1 || in.KuotaHarian > 100:
		return sapaInputErr("kuota harian 1–100")
	case !sapaJamRe.MatchString(in.JamMulai) || !sapaJamRe.MatchString(in.JamSelesai):
		return sapaInputErr("jam kirim harus format HH:MM")
	case in.JamMulai >= in.JamSelesai:
		return sapaInputErr("jam mulai harus sebelum jam selesai")
	case in.JedaMinDetik < 20 || in.JedaMaxDetik > 3600 || in.JedaMaxDetik < in.JedaMinDetik:
		return sapaInputErr("jeda 20–3600 detik, dan jeda maksimal tidak boleh lebih kecil dari minimal")
	case in.LewatiHari < 0 || in.LewatiHari > 90:
		return sapaInputErr("lewati santri yang sudah dikontak: 0–90 hari")
	case in.KuotaPerJam < 1 || in.KuotaPerJam > 600:
		return sapaInputErr("kuota per jam nomor Admin Kelas 1–600")
	case in.KuotaHarianTotal < 1:
		return sapaInputErr("kuota harian total minimal 1")
	case in.KuotaHarianKeras < in.KuotaHarianTotal:
		return sapaInputErr("batas keras harian tidak boleh lebih kecil dari kuota harian total")
	}
	in.APIKeyKedaluwarsa = strings.TrimSpace(in.APIKeyKedaluwarsa)
	if in.APIKeyKedaluwarsa != "" {
		if _, err := time.Parse("2006-01-02", in.APIKeyKedaluwarsa); err != nil {
			return sapaInputErr("tanggal kedaluwarsa API key harus format YYYY-MM-DD")
		}
	}
	nama := strings.TrimSpace(in.NamaPengirim)
	if nama == "" || utf8.RuneCountInString(nama) > 60 {
		return sapaInputErr("nama pengirim wajib, maksimal 60 karakter")
	}
	uji := ""
	if strings.TrimSpace(in.NoUji) != "" {
		if uji = NormalizeLeadPhone(in.NoUji); uji == "" {
			return sapaInputErr("nomor uji tidak valid")
		}
	}
	aktif := int64(0)
	if in.Aktif {
		aktif = 1
	}
	// Test mode is per message kind and needs a test number.
	flag := func(b bool) int64 {
		if b && uji != "" {
			return 1
		}
		return 0
	}
	return s.querier.UpdateSapaPengaturan(ctx, queries.UpdateSapaPengaturanParams{
		Aktif: aktif, KuotaHarian: in.KuotaHarian, JamMulai: in.JamMulai, JamSelesai: in.JamSelesai,
		JedaMinDetik: in.JedaMinDetik, JedaMaxDetik: in.JedaMaxDetik, LewatiHari: in.LewatiHari,
		NamaPengirim: nama, NoUji: uji, UpdatedBy: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, UpdatedAt: s.nowUTC(),
		KuotaPerJam: in.KuotaPerJam, KuotaHarianTotal: in.KuotaHarianTotal, KuotaHarianKeras: in.KuotaHarianKeras,
		UjiSapa: flag(in.UjiSapa), UjiPengingat: flag(in.UjiPengingat), ApiKeyKedaluwarsa: in.APIKeyKedaluwarsa,
	})
}

// SetSaklar is the emergency switch for every send from the Admin Kelas number.
func (s *SapaService) SetSaklar(ctx context.Context, actorID int64, aktif bool) error {
	v := int64(0)
	if aktif {
		v = 1
	}
	return s.querier.SetSapaKirimAktif(ctx, queries.SetSapaKirimAktifParams{KirimAktif: v, UpdatedBy: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, UpdatedAt: s.nowUTC()})
}

func sapaValidTemplate(in *models.SapaTemplateInput) error {
	in.Nama, in.Isi = strings.TrimSpace(in.Nama), strings.TrimSpace(in.Isi)
	ok := false
	for _, t := range sapaTemaValid {
		ok = ok || t == in.Tema
	}
	if !ok {
		return sapaInputErr("tema harus salah satu dari: %s", strings.Join(sapaTemaValid, ", "))
	}
	if in.Nama == "" || utf8.RuneCountInString(in.Nama) > 80 {
		return sapaInputErr("nama template wajib, maksimal 80 karakter")
	}
	if n := utf8.RuneCountInString(in.Isi); n < 20 || n > sapaPanjangPesanMax {
		return sapaInputErr("isi template 20–%d karakter", sapaPanjangPesanMax)
	}
	return sapaCekVariabel(in.Isi)
}

func (s *SapaService) BuatTemplate(ctx context.Context, in models.SapaTemplateInput) error {
	if err := sapaValidTemplate(&in); err != nil {
		return err
	}
	now := s.nowUTC()
	_, err := s.querier.CreateSapaTemplate(ctx, queries.CreateSapaTemplateParams{Tema: in.Tema, Nama: in.Nama, Isi: in.Isi, IsAktif: boolInt(in.IsAktif), CreatedAt: now, UpdatedAt: now})
	return err
}

func (s *SapaService) UbahTemplate(ctx context.Context, id int64, in models.SapaTemplateInput) error {
	if err := sapaValidTemplate(&in); err != nil {
		return err
	}
	if _, err := s.querier.GetSapaTemplate(ctx, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSapaTidakAda
		}
		return err
	}
	return s.querier.UpdateSapaTemplate(ctx, queries.UpdateSapaTemplateParams{Tema: in.Tema, Nama: in.Nama, Isi: in.Isi, IsAktif: boolInt(in.IsAktif), UpdatedAt: s.nowUTC(), ID: id})
}

func (s *SapaService) getAntre(ctx context.Context, id int64) (queries.SapaAntrean, error) {
	a, err := s.querier.GetSapaAntrean(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrSapaTidakAda
	}
	return a, err
}

// Batalkan removes a waiting row from the day's queue; IsiAntrean fills the
// freed slot with the next candidate.
func (s *SapaService) Batalkan(ctx context.Context, id int64) error {
	a, err := s.getAntre(ctx, id)
	if err != nil {
		return err
	}
	if a.Status != "antre" {
		return sapaInputErr("hanya antrean yang belum dikirim yang bisa dibatalkan")
	}
	if err := s.querier.SetSapaStatus(ctx, queries.SetSapaStatusParams{Status: "batal", LastError: "dibatalkan Admin", UpdatedAt: s.nowUTC(), ID: id}); err != nil {
		return err
	}
	_, err = s.IsiAntrean(ctx, a.Tanggal)
	return err
}

// Tunda moves a waiting row to another day (today or later).
func (s *SapaService) Tunda(ctx context.Context, id int64, tanggal string) error {
	a, err := s.getAntre(ctx, id)
	if err != nil {
		return err
	}
	if a.Status != "antre" {
		return sapaInputErr("hanya antrean yang belum dikirim yang bisa ditunda")
	}
	if _, err := time.ParseInLocation("2006-01-02", tanggal, wib); err != nil || tanggal < sapaTanggal(s.now()) || tanggal == a.Tanggal {
		return sapaInputErr("tanggal tunda harus hari ini atau setelahnya dan berbeda dari tanggal sekarang")
	}
	existing, err := s.querier.ListSapaAntreanTanggal(ctx, tanggal)
	if err != nil {
		return err
	}
	for _, e := range existing {
		if e.SantriID == a.SantriID {
			return sapaInputErr("santri ini sudah ada di antrean tanggal %s", tanggal)
		}
	}
	urutan, err := s.querier.MaxSapaAntreanUrutan(ctx, tanggal)
	if err != nil {
		return err
	}
	if err := s.querier.PindahSapaTanggal(ctx, queries.PindahSapaTanggalParams{Tanggal: tanggal, Urutan: urutan + 1, UpdatedAt: s.nowUTC(), ID: id}); err != nil {
		return err
	}
	_, err = s.IsiAntrean(ctx, a.Tanggal)
	return err
}

// UbahPesan lets Admin edit one waiting message before it is sent.
func (s *SapaService) UbahPesan(ctx context.Context, id int64, pesan string) error {
	pesan = strings.TrimSpace(pesan)
	if n := utf8.RuneCountInString(pesan); n < 10 || n > sapaPanjangPesanMax {
		return sapaInputErr("pesan 10–%d karakter", sapaPanjangPesanMax)
	}
	if v := sapaVariabelRe.FindString(pesan); v != "" {
		return sapaInputErr("pesan masih berisi variabel %s; tulis teks yang sudah jadi", v)
	}
	a, err := s.getAntre(ctx, id)
	if err != nil {
		return err
	}
	if a.Status != "antre" {
		return sapaInputErr("pesan yang sudah diproses tidak bisa diubah")
	}
	return s.querier.UpdateSapaPesan(ctx, queries.UpdateSapaPesanParams{Pesan: pesan, TemplateID: a.TemplateID, UpdatedAt: s.nowUTC(), ID: id})
}

// KirimUlang puts a failed row back in today's queue.
func (s *SapaService) KirimUlang(ctx context.Context, id int64) error {
	a, err := s.getAntre(ctx, id)
	if err != nil {
		return err
	}
	if a.Status != "gagal" || a.Tanggal != sapaTanggal(s.now()) {
		return sapaInputErr("hanya pesan gagal hari ini yang bisa dikirim ulang; cek WhatsApp Admin Kelas dulu agar tidak dobel")
	}
	return s.querier.MarkSapaRetry(ctx, queries.MarkSapaRetryParams{KirimSetelah: sql.NullTime{}, LastError: "", UpdatedAt: s.nowUTC(), ID: id})
}

// TambahManual adds one santri to a day's queue on Admin's request.
func (s *SapaService) TambahManual(ctx context.Context, actorID, santriID int64, tanggal string) error {
	hari, err := time.ParseInLocation("2006-01-02", tanggal, wib)
	if err != nil || tanggal < sapaTanggal(s.now()) {
		return sapaInputErr("tanggal harus hari ini atau setelahnya")
	}
	info, err := s.querier.GetSantriSapaInfo(ctx, santriID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSapaTidakAda
	}
	if err != nil {
		return err
	}
	if info.Status != "aktif" {
		return sapaInputErr("hanya santri aktif yang bisa disapa")
	}
	if info.Optout {
		return sapaInputErr("santri ini tidak ingin disapa otomatis")
	}
	phone := NormalizeLeadPhone(info.NoWa)
	if phone == "" {
		return sapaInputErr("nomor WA santri kosong atau tidak valid")
	}
	existing, err := s.querier.ListSapaAntreanTanggal(ctx, tanggal)
	if err != nil {
		return err
	}
	for _, e := range existing {
		if e.SantriID == santriID {
			return sapaInputErr("santri ini sudah ada di antrean tanggal %s", tanggal)
		}
	}
	set, err := s.querier.GetSapaPengaturan(ctx)
	if err != nil {
		return err
	}
	templates, err := s.templatePerTema(ctx)
	if err != nil {
		return err
	}
	t, ok := s.pilihTemplate(templates, "rutin")
	if !ok {
		return sapaInputErr("belum ada template aktif")
	}
	var data sapaSantriData
	rows, err := s.querier.ListSapaKandidat(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.ID == santriID {
			mulai, okMulai := sapaMulai(r)
			data = sapaSantriData{Nama: r.Nama, Kelas: r.NamaKelas, Guru: r.GuruNama, GuruJenisKelamin: r.GuruJenisKelamin, Jadwal: r.Jadwal, Mulai: mulai, MulaiValid: okMulai}
		}
	}
	if data.Nama == "" {
		data.Nama = info.Nama
	}
	urutan, err := s.querier.MaxSapaAntreanUrutan(ctx, tanggal)
	if err != nil {
		return err
	}
	now := s.nowUTC()
	_, err = s.querier.CreateSapaAntrean(ctx, queries.CreateSapaAntreanParams{
		SantriID: santriID, Tanggal: tanggal, Urutan: urutan + 1, Prioritas: SapaPrioritasManual, Alasan: "Ditambahkan Admin",
		Tema: t.Tema, TemplateID: sql.NullInt64{Int64: t.ID, Valid: true}, Pesan: sapaRender(t.Isi, data, set.NamaPengirim, hari), NoWa: phone,
		DibuatOleh: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, CreatedAt: now, UpdatedAt: now,
	})
	return err
}

// Optout stops automatic greetings for a santri and cancels waiting rows.
func (s *SapaService) Optout(ctx context.Context, actorID, santriID int64, alasan string) error {
	alasan = sapaPotong(alasan, 200)
	if _, err := s.querier.GetSantriSapaInfo(ctx, santriID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSapaTidakAda
		}
		return err
	}
	now := s.nowUTC()
	return s.withTx(ctx, func(q *queries.Querier) error {
		if err := q.CreateSapaOptout(ctx, queries.CreateSapaOptoutParams{SantriID: santriID, Alasan: alasan, CreatedBy: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, CreatedAt: now}); err != nil {
			return err
		}
		return q.BatalkanSapaSantri(ctx, queries.BatalkanSapaSantriParams{UpdatedAt: now, SantriID: santriID})
	})
}

func (s *SapaService) HapusOptout(ctx context.Context, santriID int64) error {
	return s.querier.DeleteSapaOptout(ctx, santriID)
}

// CariSantri finds active santri (not opted out) by name or ID for the
// "tambah ke antrean" picker.
func (s *SapaService) CariSantri(ctx context.Context, kata string) ([]map[string]any, error) {
	kata = strings.ToLower(strings.TrimSpace(kata))
	if utf8.RuneCountInString(kata) < 2 {
		return []map[string]any{}, nil
	}
	rows, err := s.querier.ListSapaKandidat(ctx)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, r := range rows {
		if !strings.Contains(strings.ToLower(r.Nama), kata) && !strings.Contains(fmt.Sprint(r.ID), kata) {
			continue
		}
		out = append(out, map[string]any{
			"id": r.ID, "nama": r.Nama, "kelas": r.NamaKelas, "kontak_terakhir": r.KontakTerakhir,
			"no_wa_valid": NormalizeLeadPhone(r.NoWa) != "",
		})
		if len(out) >= 10 {
			break
		}
	}
	return out, nil
}
