package services

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Dashboard Sapa Mahasantri (PR 4): what was sent, who replied, how fast
// Admin answered, what santri talked about, compared with the previous
// period of the same length.

const (
	sapaPeriodeMaksHari = 366
	sapaUsulanTeratas   = 10
	// A santri "membalas" when a message arrives within this window after
	// the first greeting of the period; the same rule for both periods
	// keeps the comparison fair.
	sapaJendelaBalas = 72 * time.Hour
)

// SapaPeriode is a closed range of WIB dates.
type SapaPeriode struct {
	Preset string
	Dari   time.Time // 00:00 WIB
	Sampai time.Time // 00:00 WIB of the last day (inclusive)
	Label  string
}

func (p SapaPeriode) hari() int { return int(p.Sampai.Sub(p.Dari).Hours()/24) + 1 }

// sebelumnya is the same-length period right before this one.
func (p SapaPeriode) sebelumnya() SapaPeriode {
	n := p.hari()
	return SapaPeriode{Dari: p.Dari.AddDate(0, 0, -n), Sampai: p.Dari.AddDate(0, 0, -1)}
}

// batasUTC returns [start, end) in UTC for timestamp columns.
func (p SapaPeriode) batasUTC() (time.Time, time.Time) {
	return p.Dari.UTC(), p.Sampai.AddDate(0, 0, 1).UTC()
}

var sapaBulanNama = []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func sapaTglLabel(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), sapaBulanNama[t.Month()], t.Year())
}

// ParseSapaPeriode reads the dashboard filter: preset hari_ini, kemarin,
// 7, 14, 30 (days ending today), bulan (YYYY-MM), tanggal (YYYY-MM-DD) or
// rentang (dari..sampai, at most 366 days). Dates never pass today.
func ParseSapaPeriode(preset, bulan, tanggal, dari, sampai string, now time.Time) (SapaPeriode, error) {
	today := sapaTanggalTime(now)
	parse := func(v string) (time.Time, error) {
		t, err := time.ParseInLocation("2006-01-02", v, wib)
		if err != nil {
			return t, sapaInputErr("tanggal harus format YYYY-MM-DD")
		}
		return t, nil
	}
	p := SapaPeriode{Preset: preset}
	switch preset {
	case "", "7", "14", "30":
		n := 7
		switch preset {
		case "14":
			n = 14
		case "30":
			n = 30
		}
		p.Preset = fmt.Sprint(n)
		p.Dari, p.Sampai = today.AddDate(0, 0, -(n-1)), today
		p.Label = fmt.Sprintf("%d hari terakhir", n)
	case "hari_ini":
		p.Dari, p.Sampai, p.Label = today, today, "Hari ini"
	case "kemarin":
		y := today.AddDate(0, 0, -1)
		p.Dari, p.Sampai, p.Label = y, y, "Kemarin"
	case "bulan":
		if bulan == "" {
			bulan = today.Format("2006-01")
		}
		t, err := time.ParseInLocation("2006-01", bulan, wib)
		if err != nil {
			return p, sapaInputErr("bulan harus format YYYY-MM")
		}
		p.Dari, p.Sampai = t, t.AddDate(0, 1, -1)
		if p.Sampai.After(today) {
			p.Sampai = today
		}
		p.Label = sapaBulanNama[t.Month()] + " " + fmt.Sprint(t.Year())
	case "tanggal":
		t, err := parse(tanggal)
		if err != nil {
			return p, err
		}
		p.Dari, p.Sampai, p.Label = t, t, sapaTglLabel(t)
	case "rentang":
		a, err := parse(dari)
		if err != nil {
			return p, err
		}
		b, err := parse(sampai)
		if err != nil {
			return p, err
		}
		if b.Before(a) {
			return p, sapaInputErr("tanggal akhir sebelum tanggal awal")
		}
		p.Dari, p.Sampai = a, b
		p.Label = sapaTglLabel(a) + " – " + sapaTglLabel(b)
	default:
		return p, sapaInputErr("periode tidak dikenal")
	}
	if p.Dari.After(today) {
		return p, sapaInputErr("periode tidak boleh di masa depan")
	}
	if p.Sampai.After(today) {
		p.Sampai = today
	}
	if p.hari() > sapaPeriodeMaksHari {
		return p, sapaInputErr("rentang maksimal %d hari", sapaPeriodeMaksHari)
	}
	return p, nil
}

// --- metrics -----------------------------------------------------------------------

type sapaAngka struct {
	Terkirim       int64
	Target         int64
	SantriTersapa  int64
	SantriMembalas int64
	PesanMasuk     int64
	BalasanAdmin   int64
	WaktuBalasMed  *float64 // minutes
	Gagal          int64
}

func sapaPersen(a, b int64) *float64 {
	if b <= 0 {
		return nil
	}
	v := float64(int64(float64(a)*1000/float64(b)+0.5)) / 10
	return &v
}

func sapaMedian(xs []float64) *float64 {
	if len(xs) == 0 {
		return nil
	}
	sort.Float64s(xs)
	m := xs[len(xs)/2]
	if len(xs)%2 == 0 {
		m = (xs[len(xs)/2-1] + xs[len(xs)/2]) / 2
	}
	m = float64(int64(m*10+0.5)) / 10
	return &m
}

// hitung computes the core numbers of one period. pesan are all messages
// since the period start (ordered by santri, time) so a reply that arrives
// just after the period still counts for a greeting sent inside it.
func (s *SapaService) hitung(ctx context.Context, p SapaPeriode, kuota int64, pesan []queries.ListSapaPesanSejakRow) (sapaAngka, []queries.ListSapaTerkirimRangeRow, error) {
	var a sapaAngka
	dari, sampai := p.Dari.Format("2006-01-02"), p.Sampai.Format("2006-01-02")
	sent, err := s.querier.ListSapaTerkirimRange(ctx, queries.ListSapaTerkirimRangeParams{Tanggal: dari, Tanggal_2: sampai})
	if err != nil {
		return a, nil, err
	}
	if a.Gagal, err = s.querier.CountSapaGagalRange(ctx, queries.CountSapaGagalRangeParams{Tanggal: dari, Tanggal_2: sampai}); err != nil {
		return a, nil, err
	}
	a.Terkirim = int64(len(sent))
	a.Target = kuota * int64(p.hari())
	pertama := map[int64]time.Time{} // first greeting per santri in the period
	for _, r := range sent {
		if !r.TerkirimAt.Valid {
			continue
		}
		if t, ok := pertama[r.SantriID]; !ok || r.TerkirimAt.Time.Before(t) {
			pertama[r.SantriID] = r.TerkirimAt.Time
		}
	}
	a.SantriTersapa = int64(len(pertama))
	start, end := p.batasUTC()
	membalas := map[int64]bool{}
	var tunggu []float64
	var masukTerbuka = map[int64]time.Time{} // oldest unanswered incoming per santri
	for _, m := range pesan {
		w := m.Waktu.UTC()
		if m.Arah == SapaPesanMasuk {
			if t, ok := pertama[m.SantriID]; ok && !w.Before(t) && w.Before(t.Add(sapaJendelaBalas)) {
				membalas[m.SantriID] = true
			}
			if !w.Before(start) && w.Before(end) {
				a.PesanMasuk++
				if _, ada := masukTerbuka[m.SantriID]; !ada {
					masukTerbuka[m.SantriID] = w
				}
			}
			continue
		}
		human := m.Sumber == SapaSumberDashboard || m.Sumber == SapaSumberAdminWA
		if human && !w.Before(start) && w.Before(end) {
			a.BalasanAdmin++
		}
		if t, ok := masukTerbuka[m.SantriID]; ok && human {
			tunggu = append(tunggu, w.Sub(t).Minutes())
			delete(masukTerbuka, m.SantriID)
		}
	}
	a.SantriMembalas = int64(len(membalas))
	a.WaktuBalasMed = sapaMedian(tunggu)
	return a, sent, nil
}

// Dashboard builds the dashboard for a period.
func (s *SapaService) Dashboard(ctx context.Context, p SapaPeriode) (models.SapaDashboard, error) {
	set, err := s.querier.GetSapaPengaturan(ctx)
	if err != nil {
		return models.SapaDashboard{}, err
	}
	prev := p.sebelumnya()
	pesan, err := s.querier.ListSapaPesanSejak(ctx, prev.Dari.UTC())
	if err != nil {
		return models.SapaDashboard{}, err
	}
	now, prevNow, err := s.angkaDua(ctx, p, prev, set.KuotaHarian, pesan)
	if err != nil {
		return models.SapaDashboard{}, err
	}
	out := models.SapaDashboard{
		Periode: models.SapaPeriodeInfo{Preset: p.Preset, Label: p.Label, Dari: p.Dari.Format("2006-01-02"), Sampai: p.Sampai.Format("2006-01-02"), Hari: p.hari(),
			SebelumnyaDari: prev.Dari.Format("2006-01-02"), SebelumnyaSampai: prev.Sampai.Format("2006-01-02")},
		DataPer: aiWIB(s.now()),
	}
	kpi := func(kode, label string, v, pv *float64, satuan string, naikBaik bool) models.SapaKPI {
		return models.SapaKPI{Kode: kode, Label: label, Nilai: v, Sebelumnya: pv, Satuan: satuan, NaikBaik: naikBaik}
	}
	f := func(v int64) *float64 { x := float64(v); return &x }
	out.KPI = []models.SapaKPI{
		kpi("terkirim", "Sapaan terkirim", f(now.angka.Terkirim), f(prevNow.angka.Terkirim), "", true),
		kpi("capaian", "Capaian target", sapaPersen(now.angka.Terkirim, now.angka.Target), sapaPersen(prevNow.angka.Terkirim, prevNow.angka.Target), "%", true),
		kpi("membalas", "Santri membalas", sapaPersen(now.angka.SantriMembalas, now.angka.SantriTersapa), sapaPersen(prevNow.angka.SantriMembalas, prevNow.angka.SantriTersapa), "%", true),
		kpi("waktu_balas", "Median waktu balas Admin", now.angka.WaktuBalasMed, prevNow.angka.WaktuBalasMed, "menit", false),
		kpi("pesan_masuk", "Pesan santri masuk", f(now.angka.PesanMasuk), f(prevNow.angka.PesanMasuk), "", true),
		kpi("balasan_admin", "Balasan Admin", f(now.angka.BalasanAdmin), f(prevNow.angka.BalasanAdmin), "", true),
	}
	out.Rincian = models.SapaRincian{
		Target: now.angka.Target, SantriTersapa: now.angka.SantriTersapa, SantriMembalas: now.angka.SantriMembalas, Gagal: now.angka.Gagal,
	}
	out.Harian = s.seriHarian(p, now.sent, pesan)
	out.Prioritas = map[string]int64{}
	for _, r := range now.sent {
		out.Prioritas[r.Prioritas]++
	}
	if err := s.isiAnalisis(ctx, p, &out); err != nil {
		return out, err
	}
	if err := s.isiKehadiran(ctx, p, now.sent, &out); err != nil {
		return out, err
	}
	if err := s.isiAdmin(ctx, p, pesan, &out); err != nil {
		return out, err
	}
	risiko, err := s.querier.CountSapaProfilRisiko(ctx)
	if err != nil {
		return out, err
	}
	out.Risiko = map[string]int64{}
	for _, r := range risiko {
		out.Risiko[r.RisikoBerhenti] = r.Jumlah
	}
	ring, err := s.ringkasan(ctx, set, s.now())
	if err != nil {
		return out, err
	}
	out.Sekarang = models.SapaSekarang{PerluDibalas: ring.PerluDibalas, TindakLanjutTerbuka: ring.TindakLanjutTerbuka,
		SantriAktif: ring.SantriAktif, TersapaSiklus: ring.TersapaSiklus, PerkiraanSiklusHari: ring.PerkiraanSiklusHari}
	return out, nil
}

type sapaHasilPeriode struct {
	angka sapaAngka
	sent  []queries.ListSapaTerkirimRangeRow
}

func (s *SapaService) angkaDua(ctx context.Context, p, prev SapaPeriode, kuota int64, pesan []queries.ListSapaPesanSejakRow) (sapaHasilPeriode, sapaHasilPeriode, error) {
	a, sent, err := s.hitung(ctx, p, kuota, pesan)
	if err != nil {
		return sapaHasilPeriode{}, sapaHasilPeriode{}, err
	}
	pa, psent, err := s.hitung(ctx, prev, kuota, pesan)
	if err != nil {
		return sapaHasilPeriode{}, sapaHasilPeriode{}, err
	}
	return sapaHasilPeriode{a, sent}, sapaHasilPeriode{pa, psent}, nil
}

func (s *SapaService) seriHarian(p SapaPeriode, sent []queries.ListSapaTerkirimRangeRow, pesan []queries.ListSapaPesanSejakRow) []models.SapaHarian {
	idx := map[string]int{}
	out := make([]models.SapaHarian, 0, p.hari())
	for d := p.Dari; !d.After(p.Sampai); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		idx[k] = len(out)
		out = append(out, models.SapaHarian{Tanggal: k})
	}
	for _, r := range sent {
		if i, ok := idx[r.Tanggal]; ok {
			out[i].Terkirim++
		}
	}
	for _, m := range pesan {
		i, ok := idx[sapaTanggal(m.Waktu)]
		if !ok {
			continue
		}
		switch {
		case m.Arah == SapaPesanMasuk:
			out[i].PesanMasuk++
		case m.Sumber == SapaSumberDashboard || m.Sumber == SapaSumberAdminWA:
			out[i].BalasanAdmin++
		}
	}
	return out
}

func (s *SapaService) isiAnalisis(ctx context.Context, p SapaPeriode, out *models.SapaDashboard) error {
	start, end := p.batasUTC()
	rows, err := s.querier.ListSapaAnalisisRange(ctx, queries.ListSapaAnalisisRangeParams{CreatedAt: start, CreatedAt_2: end})
	if err != nil {
		return err
	}
	out.Sentimen = map[string]int64{"positif": 0, "netral": 0, "perlu_perhatian": 0}
	kat := map[string]*models.SapaKategoriJumlah{}
	for _, k := range SapaKategoriMasalah {
		kat[k] = &models.SapaKategoriJumlah{Kategori: k}
	}
	out.Usulan = []models.SapaUsulanItem{}
	for _, r := range rows {
		out.Analisis++
		out.Sentimen[r.Sentimen]++
		var masalah []models.SapaMasalah
		_ = json.Unmarshal([]byte(r.Masalah), &masalah)
		for _, m := range masalah {
			k := kat[m.Kategori]
			if k == nil {
				k = kat["lainnya"]
			}
			k.Jumlah++
			if m.Urgensi == "tinggi" {
				k.Tinggi++
			}
		}
		var usulan []string
		_ = json.Unmarshal([]byte(r.Usulan), &usulan)
		for _, u := range usulan {
			if len(out.Usulan) < sapaUsulanTeratas {
				out.Usulan = append(out.Usulan, models.SapaUsulanItem{Teks: u, SantriID: r.SantriID, SantriNama: r.SantriNama, Tanggal: r.CreatedAt.In(wib).Format("2006-01-02")})
			}
			out.JumlahUsulan++
		}
		if r.TindakLanjutStatus != "" {
			out.TindakLanjutDibuka++
		}
	}
	out.Masalah = make([]models.SapaKategoriJumlah, 0, len(kat))
	for _, k := range SapaKategoriMasalah {
		out.Masalah = append(out.Masalah, *kat[k])
	}
	sort.SliceStable(out.Masalah, func(i, j int) bool { return out.Masalah[i].Jumlah > out.Masalah[j].Jumlah })
	return nil
}

// isiKehadiran compares attendance in the period of santri greeted in the
// period with active santri who were not. Correlation, not proof.
func (s *SapaService) isiKehadiran(ctx context.Context, p SapaPeriode, sent []queries.ListSapaTerkirimRangeRow, out *models.SapaDashboard) error {
	rows, err := s.querier.RekapKehadiranAktifRange(ctx, queries.RekapKehadiranAktifRangeParams{Dari: p.Dari.Format("2006-01-02"), Sampai: p.Sampai.Format("2006-01-02")})
	if err != nil {
		return err
	}
	disapa := map[int64]bool{}
	for _, r := range sent {
		disapa[r.SantriID] = true
	}
	var aT, aH, bT, bH, aN, bN int64
	for _, r := range rows {
		if disapa[r.SantriID] {
			aT, aH, aN = aT+r.Total, aH+r.Hadir, aN+1
		} else {
			bT, bH, bN = bT+r.Total, bH+r.Hadir, bN+1
		}
	}
	out.Kehadiran = models.SapaKehadiran{
		Disapa: sapaPersen(aH, aT), BelumDisapa: sapaPersen(bH, bT), SantriDisapa: aN, SantriBelum: bN,
	}
	return nil
}

func (s *SapaService) isiAdmin(ctx context.Context, p SapaPeriode, pesan []queries.ListSapaPesanSejakRow, out *models.SapaDashboard) error {
	start, end := p.batasUTC()
	per := map[string]*models.SapaAdminJumlah{}
	get := func(n string) *models.SapaAdminJumlah {
		if per[n] == nil {
			per[n] = &models.SapaAdminJumlah{Nama: n}
		}
		return per[n]
	}
	for _, m := range pesan {
		w := m.Waktu.UTC()
		if m.Sumber != SapaSumberDashboard || w.Before(start) || !w.Before(end) {
			continue
		}
		n := m.PengirimNama
		if n == "" {
			n = "Tanpa nama"
		}
		get(n).Balasan++
	}
	tl, err := s.querier.ListSapaTindakLanjutDitutupRange(ctx, queries.ListSapaTindakLanjutDitutupRangeParams{
		TindakLanjutAt: nullTime(start), TindakLanjutAt_2: nullTime(end),
	})
	if err != nil {
		return err
	}
	for _, r := range tl {
		get(r.Nama).TindakLanjut += r.Jumlah
	}
	out.Admin = make([]models.SapaAdminJumlah, 0, len(per))
	for _, v := range per {
		out.Admin = append(out.Admin, *v)
	}
	sort.Slice(out.Admin, func(i, j int) bool {
		if out.Admin[i].Balasan != out.Admin[j].Balasan {
			return out.Admin[i].Balasan > out.Admin[j].Balasan
		}
		return out.Admin[i].Nama < out.Admin[j].Nama
	})
	return nil
}
