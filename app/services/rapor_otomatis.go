package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Rapor bulanan otomatis (R-01..R-06): one WhatsApp report per active santri
// for the previous month, from the Admin Kelas number through the shared send
// engine. The planner tops the queue up to a daily report quota so the
// reports spread over the first days of the month and nothing is dropped.

const (
	RaporPurpose     = "rapor"
	RaporRefType     = "santri"
	raporPrioritas   = 50
	raporBatasDaftar = 20 // santri registered after this day of the period are skipped
	// R-01: reports are spread over the 1st to this day of the month, at
	// least raporMinHarian a day so a small class is not drip-fed.
	raporSebarSampai  = 10
	raporMinHarian    = 10
	raporUjiPerHari   = 5
	RaporModeMati     = "mati"
	RaporModeAktif    = "aktif"
	raporMateriKosong = "belum tercatat"
)

var RaporVariabel = []string{"{panggilan}", "{nama}", "{kelas}", "{guru}", "{periode}", "{total}", "{hadir}", "{telat}", "{izin}", "{sakit}", "{alpa}", "{persen_hadir}", "{materi}", "{pengirim}"}

type RaporRencanaResult struct {
	Dibuat int
	Note   string
}

type RaporService struct {
	q        *queries.Querier
	riayah   *RiayahSantriService
	outbox   *AdminKelasOutboxService
	pencatat *SapaService // optional: stores sent reports in the Sapa inbox
	now      func() time.Time
	log      *slog.Logger
}

func NewRaporService(q *queries.Querier, riayah *RiayahSantriService, outbox *AdminKelasOutboxService) *RaporService {
	s := &RaporService{q: q, riayah: riayah, outbox: outbox, now: time.Now, log: slog.Default()}
	if outbox != nil {
		outbox.Daftar(RaporPurpose, AKHandler{Cek: s.cek, Sent: s.terkirim})
	}
	return s
}

// SetPencatat lets sent reports appear in the santri's Sapa thread, so a
// "terima kasih" reply to a report is recognised (I-08).
func (s *RaporService) SetPencatat(sapa *SapaService) { s.pencatat = sapa }

func raporKey(santriID int64, periode string, uji bool) string {
	k := fmt.Sprintf("rapor:%d:%s", santriID, periode)
	if uji {
		k += ":uji"
	}
	return k
}

func raporDariKey(key string) (santriID int64, periode string, uji bool, ok bool) {
	p := strings.Split(key, ":")
	if len(p) < 3 || p[0] != "rapor" {
		return 0, "", false, false
	}
	id, err := strconv.ParseInt(p[1], 10, 64)
	if err != nil {
		return 0, "", false, false
	}
	for _, x := range p[3:] {
		if x == "uji" {
			uji = true
		}
	}
	return id, p[2], uji, true
}

func raporUji(set queries.SapaPengaturan) bool {
	return set.UjiRapor == 1 && NormalizeLeadPhone(set.NoUji) != ""
}

func raporPeriodeNama(periode string) string {
	t, err := time.Parse("2006-01", periode)
	if err != nil {
		return periode
	}
	return fmt.Sprintf("%s %d", namaBulanID[t.Month()-1], t.Year())
}

// raporRender fills a template from the report data GetRapor already builds.
func raporRender(isi string, r *models.RiayahRapor, pengirim string, hari time.Time) string {
	persen := "-"
	if hadir := r.Rekap.Hadir + r.Rekap.Telat; r.Rekap.Total > 0 {
		persen = fmt.Sprintf("%d%%", (hadir*100+r.Rekap.Total/2)/r.Rekap.Total)
	}
	materi := raporMateriKosong
	switch {
	case r.BatasAwal != "" && r.BatasAkhir != "" && r.BatasAwal != r.BatasAkhir:
		materi = r.BatasAwal + " sampai " + r.BatasAkhir
	case r.BatasAkhir != "":
		materi = "sampai " + r.BatasAkhir
	}
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	return sapaRenderTambah(isi, sapaSantriData{Nama: r.Santri.Nama, Kelas: r.Santri.NamaKelas, Guru: r.Santri.GuruNama}, pengirim, hari, map[string]string{
		"{periode}": raporPeriodeNama(r.Periode), "{total}": n(r.Rekap.Total), "{hadir}": n(r.Rekap.Hadir), "{telat}": n(r.Rekap.Telat),
		"{izin}": n(r.Rekap.Izin), "{sakit}": n(r.Rekap.Sakit), "{alpa}": n(r.Rekap.Alpa), "{persen_hadir}": persen, "{materi}": materi,
	})
}

func raporPilihTemplate(tpl []queries.RaporTemplate, santriID int64) (queries.RaporTemplate, bool) {
	if len(tpl) == 0 {
		return queries.RaporTemplate{}, false
	}
	return tpl[santriID%int64(len(tpl))], true
}

func (s *RaporService) body(ctx context.Context, santriID int64, periode, pengirim string, tpl []queries.RaporTemplate, now time.Time) (string, error) {
	r, err := s.riayah.GetRaporRingkas(santriID, periode, now)
	if err != nil {
		return "", err
	}
	t, _ := raporPilihTemplate(tpl, santriID)
	return raporRender(t.Isi, r, pengirim, now), nil
}

// Rencanakan tops the report queue up to the daily report quota (R-01).
func (s *RaporService) Rencanakan(ctx context.Context) (RaporRencanaResult, error) {
	var res RaporRencanaResult
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return res, err
	}
	if set.RaporMode != RaporModeAktif {
		res.Note = "rapor otomatis dimatikan"
		return res, nil
	}
	now := s.now().In(wib)
	if now.Before(sapaJam(set.JamMulai, now)) || !now.Before(sapaJam(set.JamSelesai, now)) {
		res.Note = "di luar jam kirim"
		return res, nil
	}
	tpl, err := s.q.ListRaporTemplateAktif(ctx)
	if err != nil {
		return res, err
	}
	if len(tpl) == 0 {
		res.Note = "belum ada template rapor aktif"
		return res, nil
	}
	uji := raporUji(set)
	kuota := set.KuotaRaporHarian
	if uji && kuota > raporUjiPerHari {
		kuota = raporUjiPerHari
	}
	terpakai, err := s.q.CountRaporJatahTerpakai(ctx, sql.NullTime{Time: awalHariWIB(now).UTC(), Valid: true})
	if err != nil {
		return res, err
	}
	sisa := kuota - terpakai
	if sisa <= 0 {
		res.Note = "jatah rapor hari ini sudah terpakai"
		return res, nil
	}
	periode := periodeBulanLalu(now)
	awal, _ := time.Parse("2006-01", periode)
	akhiran := ""
	if uji {
		akhiran = ":uji"
	}
	// R-01: until the 10th, plan only today's share of what is left so the
	// reports spread over the 1st-10th; afterwards the daily quota alone.
	if hari := now.Day(); hari <= raporSebarSampai {
		belum, err := s.q.CountSantriRaporBelum(ctx, queries.CountSantriRaporBelumParams{
			BatasDaftar: awal.AddDate(0, 0, raporBatasDaftar).Format("2006-01-02"),
			Mulai:       awal.Format("2006-01-02"), Selesai: awal.AddDate(0, 1, 0).Format("2006-01-02"),
			Periode: periode, Akhiran: akhiran,
		})
		if err != nil {
			return res, err
		}
		hariIni, err := s.q.CountRaporDirencanakanSejak(ctx, queries.CountRaporDirencanakanSejakParams{
			Sejak: awalHariWIB(now).UTC(), Periode: periode, Akhiran: akhiran,
		})
		if err != nil {
			return res, err
		}
		sisaHari := int64(raporSebarSampai - hari + 1)
		jatah := max((belum+hariIni+sisaHari-1)/sisaHari, raporMinHarian)
		if jatah-hariIni < sisa {
			sisa = jatah - hariIni
		}
		if sisa <= 0 {
			res.Note = "bagian rapor hari ini sudah direncanakan"
			return res, nil
		}
	}
	var setelah int64
	for int64(res.Dibuat) < sisa {
		santri, err := s.q.ListSantriRaporBelum(ctx, queries.ListSantriRaporBelumParams{
			Setelah:     setelah,
			BatasDaftar: awal.AddDate(0, 0, raporBatasDaftar).Format("2006-01-02"),
			Mulai:       awal.Format("2006-01-02"), Selesai: awal.AddDate(0, 1, 0).Format("2006-01-02"),
			Periode: periode, Akhiran: akhiran, Lim: sisa - int64(res.Dibuat),
		})
		if err != nil {
			return res, err
		}
		if len(santri) == 0 {
			break
		}
		for _, st := range santri {
			setelah = st.ID
			phone := NormalizeLeadPhone(st.NoWa)
			if phone == "" {
				continue // shown in Todo "data kurang"
			}
			body, err := s.body(ctx, st.ID, periode, set.NamaPengirim, tpl, now)
			if err != nil {
				return res, err
			}
			key := raporKey(st.ID, periode, uji)
			if err := s.q.SiapkanRaporBatalDirencanakanUlang(ctx, key); err != nil {
				return res, err
			}
			_, baru, err := s.outbox.Enqueue(ctx, nil, AKEnqueue{
				Purpose: RaporPurpose, ToPhone: phone, Body: body, RefType: RaporRefType, RefID: st.ID, SantriID: st.ID,
				IdempotencyKey: key, Prioritas: raporPrioritas, NotBefore: now,
			})
			if err != nil {
				return res, err
			}
			if baru {
				res.Dibuat++
			}
		}
	}
	return res, nil
}

// cek runs right before a report is sent (R-06).
func (s *RaporService) cek(ctx context.Context, row queries.WaOutbox) (AKCek, error) {
	santriID, periode, ujiKey, ok := raporDariKey(row.IdempotencyKey)
	if !ok {
		return AKCek{Alasan: "kunci rapor tidak dikenal"}, nil
	}
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return AKCek{}, err
	}
	st, err := s.q.GetSantriRaporCek(ctx, queries.GetSantriRaporCekParams{Periode: periode, SantriID: santriID})
	if errors.Is(err, sql.ErrNoRows) {
		return AKCek{Alasan: "santri sudah dihapus"}, nil
	}
	if err != nil {
		return AKCek{}, err
	}
	switch {
	case set.RaporMode != RaporModeAktif:
		return AKCek{Alasan: "rapor otomatis dimatikan"}, nil
	case ujiKey != raporUji(set):
		return AKCek{Alasan: "mode uji rapor berubah sejak diantrekan"}, nil
	case st.Status != "aktif":
		return AKCek{Alasan: "status santri sekarang " + st.Status}, nil
	case st.RaporOptOut == 1:
		return AKCek{Alasan: "santri tidak ingin menerima rapor"}, nil
	case st.Terkirim > 0 && !ujiKey:
		return AKCek{Alasan: "rapor periode ini sudah terkirim"}, nil
	case NormalizeLeadPhone(st.NoWa) == "":
		return AKCek{Alasan: "nomor WA santri kosong atau tidak valid"}, nil
	}
	tpl, err := s.q.ListRaporTemplateAktif(ctx)
	if err != nil {
		return AKCek{}, err
	}
	if len(tpl) == 0 {
		return AKCek{Alasan: "tidak ada template rapor aktif"}, nil
	}
	body, err := s.body(ctx, santriID, periode, set.NamaPengirim, tpl, s.now().In(wib))
	if err != nil {
		return AKCek{}, err
	}
	return AKCek{Kirim: true, Body: body}, nil
}

// terkirim records the report as a riayah contact (R-05) and in the thread.
func (s *RaporService) terkirim(ctx context.Context, q *queries.Querier, row queries.WaOutbox, msgID string) error {
	if row.Uji == 1 || !row.SantriID.Valid {
		return nil
	}
	_, periode, _, _ := raporDariKey(row.IdempotencyKey)
	if _, err := q.CreateRiayahKontak(ctx, queries.CreateRiayahKontakParams{
		SantriID: row.SantriID.Int64, Tanggal: sapaTanggal(s.now().UTC()), Media: "wa", Jenis: "rapor", Periode: periode,
		Catatan: "Rapor otomatis " + raporPeriodeNama(periode),
	}); err != nil {
		return err
	}
	if s.pencatat == nil {
		return nil
	}
	return s.pencatat.CatatPesanOtomatis(ctx, q, row.SantriID.Int64, row.ToChatID, row.Body, msgID)
}

// --- settings, templates and page ---------------------------------------------

func (s *RaporService) SimpanPengaturan(ctx context.Context, actorID int64, in models.RaporPengaturan) error {
	switch {
	case in.Mode != RaporModeMati && in.Mode != RaporModeAktif:
		return sapaInputErr("mode rapor harus mati atau aktif")
	case in.KuotaHarian < 1 || in.KuotaHarian > 300:
		return sapaInputErr("jatah rapor harian 1–300")
	}
	return s.q.UpdateRaporPengaturan(ctx, queries.UpdateRaporPengaturanParams{
		RaporMode: in.Mode, UjiRapor: boolInt(in.Uji), KuotaRaporHarian: in.KuotaHarian,
		UpdatedBy: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, UpdatedAt: s.now().UTC().Truncate(time.Second),
	})
}

func raporValidTemplate(in *models.PengingatTemplateInput) error {
	in.Nama, in.Isi = strings.TrimSpace(in.Nama), strings.TrimSpace(in.Isi)
	if in.Nama == "" || utf8RuneLen(in.Nama) > 60 {
		return sapaInputErr("nama template wajib, maksimal 60 karakter")
	}
	if in.Isi == "" || utf8RuneLen(in.Isi) > sapaPanjangPesanMax {
		return sapaInputErr("isi template 1–%d karakter", sapaPanjangPesanMax)
	}
	known := map[string]bool{}
	for _, v := range RaporVariabel {
		known[v] = true
	}
	for _, v := range sapaVariabelRe.FindAllString(in.Isi, -1) {
		if !known[v] {
			return sapaInputErr("variabel %s tidak dikenal", v)
		}
	}
	if !strings.Contains(in.Isi, "{periode}") {
		return sapaInputErr("template rapor wajib memuat {periode}")
	}
	return nil
}

// BuatTemplate adds a report template; saving it is Admin Kelas' approval.
func (s *RaporService) BuatTemplate(ctx context.Context, in models.PengingatTemplateInput) error {
	if err := raporValidTemplate(&in); err != nil {
		return err
	}
	_, err := s.q.CreateRaporTemplate(ctx, queries.CreateRaporTemplateParams{Nama: in.Nama, Isi: in.Isi, IsAktif: boolInt(in.IsAktif), Now: s.now().UTC()})
	return err
}

// UbahTemplate edits a template. At least one template stays active.
func (s *RaporService) UbahTemplate(ctx context.Context, id int64, in models.PengingatTemplateInput) error {
	if err := raporValidTemplate(&in); err != nil {
		return err
	}
	cur, err := s.q.GetRaporTemplate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSapaTidakAda
	}
	if err != nil {
		return err
	}
	if cur.IsAktif == 1 && !in.IsAktif {
		aktif, err := s.q.ListRaporTemplateAktif(ctx)
		if err != nil {
			return err
		}
		if len(aktif) <= 1 {
			return sapaInputErr("minimal satu template rapor harus aktif")
		}
	}
	return s.q.UpdateRaporTemplate(ctx, queries.UpdateRaporTemplateParams{Nama: in.Nama, Isi: in.Isi, IsAktif: boolInt(in.IsAktif), Now: s.now().UTC(), ID: id})
}

// raporContoh renders a template with sample data for the preview.
func (s *RaporService) raporContoh(isi, pengirim string) string {
	now := s.now().In(wib)
	r := &models.RiayahRapor{Periode: periodeBulanLalu(now), Santri: models.RiayahSantriItem{Nama: "Ahmad Fauzi", NamaKelas: "Tahsin Dasar 1", GuruNama: "Ali Rahman"},
		Rekap: models.RiayahRekapKehadiran{Total: 4, Hadir: 3, Telat: 0, Izin: 1}, BatasAwal: "Al-Fatihah 1", BatasAkhir: "Al-Baqarah 5"}
	return raporRender(isi, r, pengirim, now)
}

// Halaman loads the report tab.
func (s *RaporService) Halaman(ctx context.Context) (models.RaporHalaman, error) {
	var h models.RaporHalaman
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return h, err
	}
	h.Pengaturan = models.RaporPengaturan{Mode: set.RaporMode, Uji: set.UjiRapor == 1, KuotaHarian: set.KuotaRaporHarian}
	h.NoUjiAda = NormalizeLeadPhone(set.NoUji) != ""
	h.Variabel = RaporVariabel
	tpl, err := s.q.ListRaporTemplate(ctx)
	if err != nil {
		return h, err
	}
	h.Template = make([]models.PengingatTemplate, 0, len(tpl))
	for _, t := range tpl {
		h.Template = append(h.Template, models.PengingatTemplate{ID: t.ID, Nama: t.Nama, Isi: t.Isi, IsAktif: t.IsAktif == 1, Pratinjau: s.raporContoh(t.Isi, set.NamaPengirim)})
	}
	h.Ringkasan, err = s.ringkasan(ctx, set)
	return h, err
}

// Ringkasan is the progress of last month's reports (Sapa tab, Todo card).
func (s *RaporService) Ringkasan(ctx context.Context) (models.RaporRingkasan, error) {
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return models.RaporRingkasan{}, err
	}
	return s.ringkasan(ctx, set)
}

func (s *RaporService) ringkasan(ctx context.Context, set queries.SapaPengaturan) (models.RaporRingkasan, error) {
	f := s.filter(set, s.now().In(wib))
	rk := models.RaporRingkasan{Mode: set.RaporMode, Uji: f.uji, Periode: f.periode}
	counts, err := s.q.CountRaporStatusPeriode(ctx, "rapor:%:"+f.periode)
	if err != nil {
		return rk, err
	}
	for _, c := range counts {
		switch c.Status {
		case "queued", "sending":
			rk.Dijadwalkan += c.Jumlah
		case "sent":
			rk.Terkirim += c.Jumlah
		case "cancelled", "expired":
			rk.Batal += c.Jumlah
		default:
			rk.Gagal += c.Jumlah
		}
	}
	rk.Belum, err = s.q.CountSantriRaporBelum(ctx, queries.CountSantriRaporBelumParams{
		BatasDaftar: f.batasDaftar, Mulai: f.mulai, Selesai: f.selesai, Periode: f.periode, Akhiran: f.akhiran,
	})
	return rk, err
}

// raporFilter is the period window the planner and the Todo list share.
type raporFilter struct {
	periode, akhiran, batasDaftar, mulai, selesai string
	uji                                           bool
}

func (s *RaporService) filter(set queries.SapaPengaturan, now time.Time) raporFilter {
	periode := periodeBulanLalu(now)
	awal, _ := time.Parse("2006-01", periode)
	f := raporFilter{periode: periode, uji: raporUji(set),
		batasDaftar: awal.AddDate(0, 0, raporBatasDaftar).Format("2006-01-02"),
		mulai:       awal.Format("2006-01-02"), selesai: awal.AddDate(0, 1, 0).Format("2006-01-02")}
	if f.uji {
		f.akhiran = ":uji"
	}
	return f
}

// TodoBelum lists santri still without last month's report once the 1st-10th
// window is over and reports are on: the Todo "Rapor belum terkirim" tasks.
// Santri without a usable number are left to Todo "data kurang".
func (s *RaporService) TodoBelum(ctx context.Context, lim int64) ([]queries.ListSantriRaporBelumRow, string, error) {
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return nil, "", err
	}
	now := s.now().In(wib)
	if set.RaporMode != RaporModeAktif || now.Day() <= raporSebarSampai {
		return nil, "", nil
	}
	f := s.filter(set, now)
	var out []queries.ListSantriRaporBelumRow
	var setelah int64
	for int64(len(out)) < lim {
		rows, err := s.q.ListSantriRaporBelum(ctx, queries.ListSantriRaporBelumParams{
			Setelah: setelah, BatasDaftar: f.batasDaftar, Mulai: f.mulai, Selesai: f.selesai,
			Periode: f.periode, Akhiran: f.akhiran, Lim: lim,
		})
		if err != nil || len(rows) == 0 {
			return out, f.periode, err
		}
		for _, r := range rows {
			setelah = r.ID
			if NormalizeLeadPhone(r.NoWa) != "" && int64(len(out)) < lim {
				out = append(out, r)
			}
		}
	}
	return out, f.periode, nil
}

// KirimSekarang queues last month's report for one santri right away (Todo
// "Kirim rapor sekarang"). It goes through the same checks before sending.
func (s *RaporService) KirimSekarang(ctx context.Context, actorID, santriID int64) error {
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return err
	}
	if set.RaporMode != RaporModeAktif {
		return sapaInputErr("rapor otomatis sedang dimatikan; nyalakan dulu di Sapa Mahasantri, tab Rapor bulanan")
	}
	tpl, err := s.q.ListRaporTemplateAktif(ctx)
	if err != nil {
		return err
	}
	if len(tpl) == 0 {
		return sapaInputErr("belum ada template rapor aktif")
	}
	now := s.now().In(wib)
	f := s.filter(set, now)
	rows, err := s.q.ListSantriRaporBelum(ctx, queries.ListSantriRaporBelumParams{
		Setelah: santriID - 1, BatasDaftar: f.batasDaftar, Mulai: f.mulai, Selesai: f.selesai,
		Periode: f.periode, Akhiran: f.akhiran, Lim: 1,
	})
	if err != nil {
		return err
	}
	if len(rows) == 0 || rows[0].ID != santriID {
		return sapaInputErr("rapor santri ini sudah terkirim, sedang antre, atau santri tidak layak dikirimi rapor")
	}
	phone := NormalizeLeadPhone(rows[0].NoWa)
	if phone == "" {
		return sapaInputErr("nomor WA santri kosong atau tidak valid")
	}
	body, err := s.body(ctx, santriID, f.periode, set.NamaPengirim, tpl, now)
	if err != nil {
		return err
	}
	key := raporKey(santriID, f.periode, f.uji)
	if err := s.q.SiapkanRaporBatalDirencanakanUlang(ctx, key); err != nil {
		return err
	}
	_, _, err = s.outbox.Enqueue(ctx, nil, AKEnqueue{
		Purpose: RaporPurpose, ToPhone: phone, Body: body, RefType: RaporRefType, RefID: santriID, SantriID: santriID,
		IdempotencyKey: key, Prioritas: raporPrioritas, NotBefore: now, DibuatOleh: actorID,
	})
	return err
}

const raporRiwayatBatas = 5000

// Riwayat lists the reports of one period (YYYY-MM; empty is the period now
// being sent, last month), grouped per class, test sends included.
func (s *RaporService) Riwayat(ctx context.Context, periode string) (models.RaporRiwayat, error) {
	var r models.RaporRiwayat
	if periode == "" {
		periode = periodeBulanLalu(s.now().In(wib))
	}
	if _, err := time.Parse("2006-01", periode); err != nil || len(periode) != 7 {
		return r, sapaInputErr("periode tidak valid")
	}
	r.Periode = periode
	rows, err := s.q.ListRaporRiwayat(ctx, queries.ListRaporRiwayatParams{Pola: "rapor:%:" + periode, Batas: raporRiwayatBatas})
	if err != nil {
		return r, err
	}
	r.Terpotong = len(rows) >= raporRiwayatBatas
	r.Kelas = []models.RaporRiwayatKelas{}
	idx := map[int64]int{}
	for _, row := range rows {
		if _, p, _, ok := raporDariKey(row.IdempotencyKey); !ok || p != periode {
			continue
		}
		i, ada := idx[row.KelasID]
		if !ada {
			nama := row.NamaKelas
			if nama == "" {
				nama = "Tanpa kelas"
			}
			r.Kelas = append(r.Kelas, models.RaporRiwayatKelas{KelasID: row.KelasID, NamaKelas: nama, Pesan: []models.PengingatRiwayatPesan{}})
			i = len(r.Kelas) - 1
			idx[row.KelasID] = i
		}
		st := pengingatStatusRiwayat(row.Status)
		waktu := row.UpdatedAt
		switch {
		case st == "terkirim" && row.SentAt.Valid:
			waktu = row.SentAt.Time
		case st == "menunggu":
			waktu = row.NotBefore
		}
		ket := strings.TrimSpace(row.LastError)
		if st == "terkirim" {
			ket = ""
		} else if row.Status == "uncertain" && ket == "" {
			ket = "GOWA tidak bisa memastikan pesan terkirim"
		}
		nama := row.SantriNama
		if nama == "" {
			nama = "Santri tidak ditemukan"
		}
		w := waktu.In(wib)
		k := &r.Kelas[i]
		k.Pesan = append(k.Pesan, models.PengingatRiwayatPesan{
			ID: row.ID, SantriID: row.SantriID, SantriNama: nama, Status: st, Waktu: w.Format("15:04"), Tanggal: w.Format("2006-01-02"),
			Isi: row.Body, Keterangan: ket, Uji: row.Uji == 1,
		})
		pengingatHitung(&k.Jumlah, st)
		pengingatHitung(&r.Jumlah, st)
	}
	sort.SliceStable(r.Kelas, func(a, b int) bool {
		ka, kb := r.Kelas[a], r.Kelas[b]
		if (ka.KelasID == 0) != (kb.KelasID == 0) {
			return kb.KelasID == 0
		}
		return ka.NamaKelas < kb.NamaKelas
	})
	for i := range r.Kelas {
		sort.SliceStable(r.Kelas[i].Pesan, func(a, b int) bool {
			return r.Kelas[i].Pesan[a].SantriNama < r.Kelas[i].Pesan[b].SantriNama
		})
	}
	return r, nil
}
