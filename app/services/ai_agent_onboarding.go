package services

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Onboarding & jadwal penawaran tools: santri who just closed must be in a
// running class by H+7 (registration date in WIB = H0, see
// OnboardingDeadline). These tools expose that SLA, the class quota board and
// the quota of each offered schedule so the AI can reason about both together.

// Role sets mirror routes/web.go: /app/onboarding (akRole) and
// /app/onboarding/classes + /app/jadwal-penawaran (santriViewRole).
var (
	aiRolesOnboarding  = []string{"super_admin", "admin_kelas"}
	aiRolesKuotaJadwal = []string{"super_admin", "admin_kelas", "cs"}
)

// OnboardingTargetHari is the maximum number of days between closing
// (registration) and the first class for new cases (see OnboardingBatasHari).
const OnboardingTargetHari = OnboardingBatasHari

// aiOnboardingMaksHalamanAgregat caps the pages read when aggregating running
// cases per schedule (100 cases per page).
const aiOnboardingMaksHalamanAgregat = 20

// SetLayananOnboarding attaches the services behind the onboarding and jadwal
// penawaran tools; nil = those tools are not offered.
func (s *AIAgentService) SetLayananOnboarding(onboarding *OnboardingService, jadwal *JadwalPenawaranService) {
	s.onboarding = onboarding
	s.jadwal = jadwal
	s.tools = s.buildTools()
}

var aiOnboardingTahap = []string{"onboarding_baru", "matching_kelas", "waiting_kuota", "siap_mulai", "masuk_kelas", "batal"}

var aiOnboardingTahapLabel = map[string]string{
	"onboarding_baru": "Onboarding baru",
	"matching_kelas":  "Matching kelas",
	"waiting_kuota":   "Menunggu kuota",
	"siap_mulai":      "Siap mulai",
	"masuk_kelas":     "Masuk kelas",
	"batal":           "Batal",
}

const aiOnboardingAturan = "Target: santri yang closing (terdaftar) harus sudah mulai kelas paling lambat H+7 (kasus yang dibuka sebelum aturan ini tetap H+14 sesuai batas tersimpan). " +
	"Tanggal daftar (WIB) = H0; batas = akhir H7. Belum masuk kelas di 3 hari terakhir sebelum batas (H5–H7) = rawan; lewat batas = terlambat. " +
	"Jalur tercepat: masukkan ke kelas Reguler level I/II yang sudah berjalan dengan jadwal & gender sama (penawaran & saran kelas otomatis maks 10 santri per kelas; Admin Kelas boleh menempatkan lebih, sampai kapasitas kelas, bila guru menyanggupi). " +
	"SLA tepat waktu = tahap masuk_kelas dengan tanggal mulai aktual sebelum batas."

func (s *AIAgentService) onboardingTools() []AITool {
	tools := []AITool{}
	if s.onboarding != nil {
		tools = append(tools,
			AITool{
				Name:  "ringkasan_onboarding",
				Title: "Ringkasan onboarding santri baru (target mulai kelas H+7)",
				Description: "Kondisi onboarding mahasantri yang baru closing: KPI SLA mulai kelas maksimal 7 hari sejak daftar, jumlah per tahap, " +
					"daftar santri terlambat (lewat batas H7) dan rawan (H5–H7) beserta kelas/jadwal pilihan/PIC, serta kelas yang kuotanya masih kurang. " +
					"Pakai ini PERTAMA untuk pertanyaan seperti \"siapa santri baru yang belum masuk kelas?\" atau \"apakah target 7 hari tercapai?\".",
				InputSchema: aiSchema(map[string]any{
					"batas": aiIntProp("Jumlah maksimal baris per daftar terlambat/rawan (default 25).", 1, 100),
				}),
				Roles: aiRolesOnboarding,
				run:   s.toolRingkasanOnboarding,
			},
			AITool{
				Name:  "daftar_onboarding",
				Title: "Daftar kasus onboarding",
				Description: "Daftar lengkap kasus onboarding per santri: tahap, tanggal daftar, batas mulai kelas, hari ke-berapa, sisa hari, status SLA, " +
					"kelas, jadwal penawaran yang dipilih saat closing, dan PIC. Filter status SLA, tahap, kelas, angkatan, PIC, atau nama. Berhalaman (100 per halaman).",
				InputSchema: aiSchema(map[string]any{
					"status_sla": aiEnumProp("terlambat = lewat batas belum masuk kelas; rawan = 3 hari terakhir sebelum batas (H5–H7) belum masuk kelas.", "terlambat", "rawan"),
					"tahap":      aiEnumProp("Tahap Kanban. berjalan = semua kecuali masuk_kelas dan batal.", append([]string{"berjalan"}, aiOnboardingTahap...)...),
					"kelas_id":   aiIntProp("Hanya santri di kelas ini.", 1, 1<<31-1),
					"angkatan":   aiProp("string", "Angkatan persis."),
					"kata":       aiProp("string", "Cari nama santri, ID mahasantri, atau nama kelas."),
					"pic_id":     aiIntProp("Hanya kasus dengan PIC (user) ini.", 1, 1<<31-1),
					"tanpa_pic":  aiProp("boolean", "true = hanya kasus yang belum punya PIC."),
					"halaman":    aiIntProp("Nomor halaman, mulai 1.", 1, 10000),
				}),
				Roles: aiRolesOnboarding,
				run:   s.toolDaftarOnboarding,
			},
			AITool{
				Name:  "kuota_kelas_onboarding",
				Title: "Kontrol kuota kelas onboarding",
				Description: "Kelas yang menampung santri onboarding: target kuota operasional, santri terisi, kekurangan, kandidat aktif, " +
					"fase kelas sejak kandidat pertama (Matching H0–1, Fill H2–3, Push H4–5, Resolve H6, Start H7, Overdue >H7; kelas yang sudah berjalan berfase Berjalan dan tidak butuh target kuota), " +
					"status vacancy alert, dan kesiapan mulai (guru, jadwal, kuota). Berhalaman (24 per halaman).",
				InputSchema: aiSchema(map[string]any{
					"status":  aiEnumProp("perlu_target = target kuota belum diisi; kurang = santri < target; siap = siap mulai.", "perlu_target", "kurang", "siap"),
					"kata":    aiProp("string", "Cari nama kelas atau ID kelas."),
					"halaman": aiIntProp("Nomor halaman, mulai 1.", 1, 10000),
				}),
				Roles: aiRolesKuotaJadwal,
				run:   s.toolKuotaKelasOnboarding,
			},
		)
	}
	if s.jadwal != nil {
		tools = append(tools, AITool{
			Name:  "jadwal_penawaran",
			Title: "Jadwal penawaran & sisa kuota",
			Description: "Jadwal kelas yang ditawarkan CS ke calon santri: hari, jam, level, untuk ikhwan/akhwat, kuota per gender, kursi terisi, sisa, " +
				"dan status buka/penuh. Kursi terisi = lead terverifikasi bayar sejak periode_mulai + sesi bayar online aktif + santri input manual yang memilih jadwal itu + koreksi manual (+/-) oleh admin. " +
				"Untuk Admin, juga jumlah santri onboarding yang memilih jadwal itu dan belum masuk kelas (beserta hari tertua menuju batas H7). Jadwal bersumber kelas_berjalan (kode kb-...) = gabungan kelas Reguler level I/II yang sudah berjalan, kursi = 10 per kelas dikurangi isi. " +
				"Juga usulan jadwal baru dari CS AI (waktu yang diminta calon santri tetapi belum ada jadwalnya) beserta jumlah peminat; Admin Kelas yang membuka atau menolaknya.",
			InputSchema: aiSchema(map[string]any{
				"gender":     aiEnumProp("L = ikhwan, P = akhwat. Kosong = semua.", "L", "P"),
				"hanya_buka": aiProp("boolean", "true = hanya jadwal yang sedang dibuka untuk ditawarkan."),
				"level":      aiProp("string", "Level persis, mis. \"Dasar\"."),
			}),
			Roles: aiRolesKuotaJadwal,
			run:   s.toolJadwalPenawaran,
		})
	}
	return tools
}

// --- shared helpers ----------------------------------------------------------

type aiOnboardingStatus struct {
	HariKe        int    `json:"hari_ke"`
	SisaHari      *int   `json:"sisa_hari_menuju_batas,omitempty"`
	HariTerlambat *int   `json:"hari_terlambat,omitempty"`
	StatusSLA     string `json:"status_sla"`
	LamaMenunggu  *int   `json:"lama_tunggu_sampai_mulai_hari,omitempty"`
}

func aiParseWIB(v string) (time.Time, bool) {
	if v == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, v)
	return t, err == nil
}

func aiOnboardingEval(c models.OnboardingBoardCard, now time.Time) aiOnboardingStatus {
	reg, _ := aiParseWIB(c.RegisteredAt)
	deadline, okDeadline := aiParseWIB(c.DeadlineAt)
	if !okDeadline {
		deadline = OnboardingDeadline(reg)
	}
	st := aiOnboardingStatus{HariKe: onboardingCalendarDays(reg, now)}
	switch c.Stage {
	case "batal":
		st.StatusSLA = "batal"
		return st
	case "masuk_kelas":
		started, ok := aiParseWIB(c.ActualStartedAt)
		if !ok {
			st.StatusSLA = "masuk_kelas_tanpa_tanggal_mulai"
			return st
		}
		days := onboardingCalendarDays(reg, started)
		st.LamaMenunggu = &days
		if started.Before(deadline) {
			st.StatusSLA = "masuk_kelas_tepat_waktu"
		} else {
			st.StatusSLA = "masuk_kelas_terlambat"
		}
		return st
	}
	// The last allowed day comes from the case's own deadline: cases opened
	// before the H+7 rule keep H+14.
	batas := onboardingCalendarDays(reg, deadline) - 1
	if !now.Before(deadline) {
		late := st.HariKe - batas
		st.HariTerlambat = &late
		st.StatusSLA = "terlambat"
		return st
	}
	sisa := batas - st.HariKe
	st.SisaHari = &sisa
	if onboardingRawan(deadline, now) {
		st.StatusSLA = "rawan"
	} else {
		st.StatusSLA = "dalam_target"
	}
	return st
}

func (s *AIAgentService) jadwalByKode(ctx context.Context) (map[string]models.JadwalPenawaranResponse, error) {
	out := map[string]models.JadwalPenawaranResponse{}
	if s.jadwal == nil {
		return out, nil
	}
	list, err := s.jadwal.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, j := range list {
		out[j.Kode] = j
	}
	return out, nil
}

func aiOnboardingLink(p *models.AIPrincipal, q string) string {
	if q == "" {
		return aiLink(p, "/app/onboarding")
	}
	return aiLink(p, "/app/onboarding?view=list&q="+url.QueryEscape(q))
}

func (s *AIAgentService) onboardingRow(p *models.AIPrincipal, c models.OnboardingBoardCard, now time.Time, jadwal map[string]models.JadwalPenawaranResponse) map[string]any {
	st := aiOnboardingEval(c, now)
	reg, _ := aiParseWIB(c.RegisteredAt)
	deadline, _ := aiParseWIB(c.DeadlineAt)
	row := map[string]any{
		"kasus_id":       c.ID,
		"santri_id":      c.SantriID,
		"nama":           c.Nama,
		"id_mahasantri":  c.IDMahasantri,
		"tahap":          c.Stage,
		"tahap_label":    aiOnboardingTahapLabel[c.Stage],
		"tanggal_daftar": reg.In(onboardingWIB).Format("2006-01-02"),
		// Deadline is the exclusive start of the day after the last allowed day.
		"batas_mulai_kelas": deadline.In(onboardingWIB).AddDate(0, 0, -1).Format("2006-01-02"),
		"hari_ke":           st.HariKe,
		"status_sla":        st.StatusSLA,
		"level":             c.Level,
		"tipe":              c.Tipe,
		"frekuensi":         c.Frekuensi,
		"angkatan":          c.Angkatan,
		"jenis_kelamin":     c.JenisKelamin,
		"pic":               c.PICName,
		"link_santri":       aiSantriLink(p, c.SantriID),
		"link_onboarding":   aiOnboardingLink(p, c.Nama),
	}
	if c.PICName == "" {
		row["pic"] = "(belum ada PIC)"
	}
	if st.SisaHari != nil {
		row["sisa_hari_menuju_batas"] = *st.SisaHari
	}
	if st.HariTerlambat != nil {
		row["hari_terlambat"] = *st.HariTerlambat
	}
	if st.LamaMenunggu != nil {
		row["lama_tunggu_sampai_mulai_hari"] = *st.LamaMenunggu
	}
	if c.ActualStartedAt != "" {
		if t, ok := aiParseWIB(c.ActualStartedAt); ok {
			row["tanggal_mulai_aktual"] = t.In(onboardingWIB).Format("2006-01-02")
		}
	}
	if c.KelasID > 0 {
		row["kelas_id"] = c.KelasID
		row["kelas"] = c.KelasNama
		row["link_kelas"] = aiKelasLink(p, c.KelasID)
	} else {
		row["kelas"] = "(belum ada kelas)"
	}
	if c.JadwalKode != "" {
		row["jadwal_kode"] = c.JadwalKode
		if j, ok := jadwal[c.JadwalKode]; ok {
			row["jadwal_pilihan"] = jadwalFullLabelResp(j)
		}
	}
	if p.CanReadContact && c.Domisili != "" {
		row["domisili"] = c.Domisili
	}
	return row
}

func jadwalFullLabelResp(j models.JadwalPenawaranResponse) string {
	parts := []string{j.Label}
	if j.Level != "" {
		parts = append(parts, j.Level)
	}
	parts = append(parts, j.Untuk)
	return strings.Join(parts, " · ")
}

func (s *AIAgentService) onboardingCases(ctx context.Context, f queries.OnboardingBoardFilter, page int64) (models.OnboardingBoard, error) {
	f.Now = s.now().UTC()
	return s.onboarding.BoardFiltered(ctx, page, f)
}

// --- ringkasan_onboarding -----------------------------------------------------

func (s *AIAgentService) toolRingkasanOnboarding(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	batas, err := a.int("batas", 25, 1, 100)
	if err != nil {
		return nil, err
	}
	now := s.now()
	kpi, err := s.onboarding.Monitoring(ctx)
	if err != nil {
		return nil, err
	}
	jadwal, err := s.jadwalByKode(ctx)
	if err != nil {
		return nil, err
	}
	daftar := func(sla string) (map[string]any, error) {
		f := queries.OnboardingBoardFilter{SLA: sla, Sort: "deadline", Dir: "asc"}
		board, err := s.onboardingCases(ctx, f, 1)
		if err != nil {
			return nil, err
		}
		rows := make([]map[string]any, 0, batas)
		for _, c := range aiFirst(board.Cases, int(batas)) {
			rows = append(rows, s.onboardingRow(p, c, now, jadwal))
		}
		return map[string]any{"total": board.Total, "ditampilkan": len(rows), "santri": rows}, nil
	}
	terlambat, err := daftar("overdue")
	if err != nil {
		return nil, err
	}
	rawan, err := daftar("at_risk")
	if err != nil {
		return nil, err
	}
	tahap := map[string]any{}
	for _, st := range aiOnboardingTahap {
		tahap[st] = kpi.Stages[st]
	}
	kurang, err := s.onboarding.ClassControlsFiltered(ctx, 1, queries.OnboardingQuotaFilter{Status: "shortage"})
	if err != nil {
		return nil, err
	}
	kelasKurang := make([]map[string]any, 0, len(kurang.Classes))
	for _, k := range kurang.Classes {
		kelasKurang = append(kelasKurang, map[string]any{
			"kelas_id": k.KelasID, "kelas": k.Nama, "terisi": k.JumlahSantri, "target_kuota": k.TargetKuota,
			"kekurangan": k.Kekurangan, "fase": k.Phase, "hari_ke": k.Day, "vacancy_alert_terkirim": k.VacancySentAt != "",
			"link": aiLink(p, "/app/onboarding/classes?q="+url.QueryEscape(k.Nama)),
		})
	}
	return map[string]any{
		"data_per": aiWIB(now),
		"aturan":   aiOnboardingAturan,
		"kpi": map[string]any{
			"total_kasus":                kpi.Total,
			"berjalan":                   kpi.InProgress,
			"sudah_masuk_kelas":          kpi.Completed,
			"batal":                      kpi.Cancelled,
			"jatuh_tempo":                kpi.DueCases,
			"tepat_waktu":                kpi.OnTimeCases,
			"persen_sla_tepat_waktu":     aiRoundPtr(kpi.SLARate),
			"rata_rata_hari_tunggu":      aiRoundPtr(kpi.AvgWaitingDays),
			"terlambat":                  kpi.Overdue,
			"rawan":                      kpi.AtRisk,
			"keterangan_persen_sla":      "tepat_waktu / jatuh_tempo; jatuh_tempo = sudah masuk kelas + berjalan yang lewat batas. null = belum ada kasus jatuh tempo.",
			"vacancy_alert_wajib":        kpi.AlertEligible,
			"vacancy_alert_belum_kirim":  kpi.AlertPending,
			"persen_vacancy_tepat_waktu": aiRoundPtr(kpi.AlertOnTimeRate),
		},
		"per_tahap":               tahap,
		"terlambat":               terlambat,
		"rawan":                   rawan,
		"kelas_kuota_kurang":      map[string]any{"total": kurang.Total, "ditampilkan": len(kelasKurang), "kelas": kelasKurang},
		"link_onboarding":         aiLink(p, "/app/onboarding"),
		"link_monitoring":         aiLink(p, "/app/onboarding/monitoring"),
		"link_kuota_kelas":        aiLink(p, "/app/onboarding/classes"),
		"rincian_tool_berikutnya": "daftar_onboarding (status_sla/tahap), kuota_kelas_onboarding, jadwal_penawaran",
	}, nil
}

// --- daftar_onboarding --------------------------------------------------------

func (s *AIAgentService) toolDaftarOnboarding(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	sla, err := a.enum("status_sla", "", "terlambat", "rawan")
	if err != nil {
		return nil, err
	}
	tahap, err := a.enum("tahap", "", append([]string{"berjalan"}, aiOnboardingTahap...)...)
	if err != nil {
		return nil, err
	}
	kelasID, err := a.int("kelas_id", 0, 0, 1<<31-1)
	if err != nil {
		return nil, err
	}
	picID, err := a.int("pic_id", 0, 0, 1<<31-1)
	if err != nil {
		return nil, err
	}
	page, err := a.int("halaman", 1, 1, 10000)
	if err != nil {
		return nil, err
	}
	kata := a.str("kata")
	if len([]rune(kata)) > 100 {
		return nil, aiArgErr("kata maksimal 100 karakter")
	}
	angkatan := a.str("angkatan")
	if len(angkatan) > 60 {
		return nil, aiArgErr("angkatan terlalu panjang")
	}
	f := queries.OnboardingBoardFilter{Query: kata, ClassID: kelasID, Angkatan: angkatan, Stage: tahap, PICID: picID, UnassignedPIC: a.bool("tanpa_pic")}
	switch sla {
	case "terlambat":
		f.SLA = "overdue"
	case "rawan":
		f.SLA = "at_risk"
	}
	if sla != "" {
		f.Sort, f.Dir = "deadline", "asc"
	}
	board, err := s.onboardingCases(ctx, f, page)
	if err != nil {
		return nil, err
	}
	jadwal, err := s.jadwalByKode(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	rows := make([]map[string]any, 0, len(board.Cases))
	for _, c := range board.Cases {
		rows = append(rows, s.onboardingRow(p, c, now, jadwal))
	}
	out := aiPageInfo(board.Total, page, board.PageSize, len(rows))
	out["data_per"] = aiWIB(now)
	out["aturan"] = aiOnboardingAturan
	out["per_tahap_sesuai_filter"] = board.Counts
	out["kasus"] = rows
	out["link"] = aiLink(p, "/app/onboarding")
	return out, nil
}

// --- kuota_kelas_onboarding ---------------------------------------------------

func aiKelasBelumSiap(k models.OnboardingQuotaClass) []string {
	var alasan []string
	if !k.IsActive {
		alasan = append(alasan, "kelas nonaktif")
	}
	if !k.GuruConfirmed {
		alasan = append(alasan, "guru belum ditetapkan")
	}
	if !k.JadwalConfirmed {
		alasan = append(alasan, "jadwal kelas belum diisi")
	}
	if k.TargetKuota <= 0 {
		alasan = append(alasan, "target kuota belum diisi")
	} else if k.TargetKuota > k.Kapasitas {
		alasan = append(alasan, "target kuota melebihi kapasitas")
	} else if k.JumlahSantri < k.TargetKuota && !k.ExceptionApproved {
		alasan = append(alasan, fmt.Sprintf("kuota kurang %d santri (belum ada pengecualian disetujui)", k.Kekurangan))
	}
	return alasan
}

func (s *AIAgentService) toolKuotaKelasOnboarding(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	status, err := a.enum("status", "", "perlu_target", "kurang", "siap")
	if err != nil {
		return nil, err
	}
	page, err := a.int("halaman", 1, 1, 10000)
	if err != nil {
		return nil, err
	}
	kata := a.str("kata")
	if len([]rune(kata)) > 100 {
		return nil, aiArgErr("kata maksimal 100 karakter")
	}
	filter := queries.OnboardingQuotaFilter{Query: kata, Status: map[string]string{"perlu_target": "needs_target", "kurang": "shortage", "siap": "ready"}[status]}
	board, err := s.onboarding.ClassControlsFiltered(ctx, page, filter)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(board.Classes))
	for _, k := range board.Classes {
		row := map[string]any{
			"kelas_id": k.KelasID, "kelas": k.Nama, "tipe": k.Tipe, "private": k.Private,
			"kapasitas": k.Kapasitas, "terisi": k.JumlahSantri, "kandidat_onboarding_aktif": k.KandidatAktif,
			"target_kuota": k.TargetKuota, "saran_target": k.SuggestedTarget, "kekurangan": k.Kekurangan,
			"kandidat_pertama": k.FirstCandidateAt, "hari_ke": k.Day, "fase": k.Phase,
			"perlu_vacancy_alert": k.VacancyRequired, "vacancy_alert_terkirim": k.VacancySentAt,
			"pengecualian_disetujui": k.ExceptionApproved, "siap_mulai": k.CanStart,
			"link_kelas": aiKelasLink(p, k.KelasID),
			"link":       aiLink(p, "/app/onboarding/classes?q="+url.QueryEscape(k.Nama)),
		}
		if k.ExceptionApproved {
			row["alasan_pengecualian"] = k.ExceptionReason
		}
		if !k.CanStart {
			row["alasan_belum_siap"] = aiKelasBelumSiap(k)
		}
		rows = append(rows, row)
	}
	out := aiPageInfo(board.Total, page, board.PageSize, len(rows))
	out["data_per"] = aiWIB(s.now())
	out["keterangan"] = "Fase dihitung dari tanggal kandidat pertama kelas (WIB): Matching H0–1, Fill H2–3, Push H4–5, Resolve H6, Start H7, Overdue >H7; kelas berjalan tidak memakai fase kuota. " +
		"Vacancy alert wajib mulai H4 bila santri < target. Kelas Private tidak memakai target kuota."
	out["kelas"] = rows
	out["link"] = aiLink(p, "/app/onboarding/classes")
	return out, nil
}

// --- jadwal_penawaran ---------------------------------------------------------

type aiJadwalOnboarding struct {
	Berjalan     int64
	Terlambat    int64
	Rawan        int64
	HariTertua   int
	TanpaJadwal  int64
	Dibaca       int64
	TotalKasus   int64
	TerpotongMax bool
}

// onboardingPerJadwal counts running onboarding cases per chosen schedule.
func (s *AIAgentService) onboardingPerJadwal(ctx context.Context, now time.Time) (map[string]*aiJadwalOnboarding, *aiJadwalOnboarding, error) {
	per := map[string]*aiJadwalOnboarding{}
	total := &aiJadwalOnboarding{}
	for page := int64(1); page <= aiOnboardingMaksHalamanAgregat; page++ {
		board, err := s.onboardingCases(ctx, queries.OnboardingBoardFilter{Stage: "berjalan"}, page)
		if err != nil {
			return nil, nil, err
		}
		total.TotalKasus = board.Total
		for _, c := range board.Cases {
			total.Dibaca++
			if c.JadwalKode == "" {
				total.TanpaJadwal++
				continue
			}
			agg := per[c.JadwalKode]
			if agg == nil {
				agg = &aiJadwalOnboarding{}
				per[c.JadwalKode] = agg
			}
			st := aiOnboardingEval(c, now)
			agg.Berjalan++
			switch st.StatusSLA {
			case "terlambat":
				agg.Terlambat++
			case "rawan":
				agg.Rawan++
			}
			if st.HariKe > agg.HariTertua {
				agg.HariTertua = st.HariKe
			}
		}
		if total.Dibaca >= board.Total || len(board.Cases) == 0 {
			return per, total, nil
		}
	}
	total.TerpotongMax = true
	return per, total, nil
}

func (s *AIAgentService) toolJadwalPenawaran(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	gender, err := a.enum("gender", "", "L", "P")
	if err != nil {
		return nil, err
	}
	level := a.str("level")
	hanyaBuka := a.bool("hanya_buka")
	list, err := s.jadwal.List(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	withOnboarding := s.onboarding != nil && aiHasRole(p.Role, aiRolesOnboarding)
	var per map[string]*aiJadwalOnboarding
	var totalOnb *aiJadwalOnboarding
	if withOnboarding {
		if per, totalOnb, err = s.onboardingPerJadwal(ctx, now); err != nil {
			return nil, err
		}
	}
	rows := make([]map[string]any, 0, len(list))
	var kuotaTotal, terisiTotal, sisaTotal int64
	var penuh int
	for _, j := range list {
		if hanyaBuka && !j.IsBuka {
			continue
		}
		if gender != "" && j.Gender != "" && j.Gender != gender {
			continue
		}
		if level != "" && !strings.EqualFold(j.Level, level) {
			continue
		}
		var kuota, terisi, sisa int64
		switch {
		case gender == "L":
			kuota, terisi, sisa = j.KuotaPerGender, j.TerisiIkhwan, j.SisaIkhwan
		case gender == "P":
			kuota, terisi, sisa = j.KuotaPerGender, j.TerisiAkhwat, j.SisaAkhwat
		case j.Gender == "":
			kuota, terisi, sisa = 2*j.KuotaPerGender, j.TerisiIkhwan+j.TerisiAkhwat, j.SisaIkhwan+j.SisaAkhwat
		case j.Gender == "L":
			kuota, terisi, sisa = j.KuotaPerGender, j.TerisiIkhwan, j.SisaIkhwan
		default:
			kuota, terisi, sisa = j.KuotaPerGender, j.TerisiAkhwat, j.SisaAkhwat
		}
		status := "buka"
		if !j.IsBuka {
			status = "ditutup"
		} else if sisa <= 0 {
			status = "penuh"
		}
		if status == "penuh" {
			penuh++
		}
		kuotaTotal += kuota
		terisiTotal += terisi
		sisaTotal += sisa
		row := map[string]any{
			"jadwal_id": j.ID, "kode": j.Kode, "jadwal": j.Label, "frekuensi_per_pekan": j.Frekuensi,
			"level": j.Level, "untuk": j.Untuk, "status": status,
			"kuota_per_gender": j.KuotaPerGender, "kuota_total": kuota, "terisi_total": terisi, "sisa_total": sisa,
			"terisi_ikhwan": j.TerisiIkhwan, "sisa_ikhwan": j.SisaIkhwan,
			"terisi_akhwat": j.TerisiAkhwat, "sisa_akhwat": j.SisaAkhwat,
			"periode_mulai": aiWIBString(j.PeriodeMulai),
			"persen_terisi": aiPercent(terisi, kuota),
		}
		if j.Catatan != "" {
			row["catatan"] = j.Catatan
		}
		if j.TanpaGender > 0 {
			row["lead_tanpa_gender_tidak_terhitung"] = j.TanpaGender
		}
		if j.TidakSesuai > 0 {
			row["lead_gender_tidak_sesuai_tidak_terhitung"] = j.TidakSesuai
		}
		if j.SantriManual > 0 {
			row["santri_manual"] = j.SantriManual
		}
		if j.KoreksiIkhwan != 0 {
			row["koreksi_ikhwan"] = j.KoreksiIkhwan
		}
		if j.KoreksiAkhwat != 0 {
			row["koreksi_akhwat"] = j.KoreksiAkhwat
		}
		if withOnboarding {
			agg := per[j.Kode]
			if agg == nil {
				agg = &aiJadwalOnboarding{}
			}
			onb := map[string]any{"belum_masuk_kelas": agg.Berjalan, "terlambat": agg.Terlambat, "rawan": agg.Rawan}
			if agg.Berjalan > 0 {
				onb["hari_tertua"] = agg.HariTertua
				onb["sisa_hari_kasus_tertua"] = OnboardingTargetHari - agg.HariTertua
				onb["link"] = aiLink(p, "/app/onboarding")
			}
			row["onboarding"] = onb
		}
		rows = append(rows, row)
	}
	out := map[string]any{
		"data_per":   aiWIB(now),
		"keterangan": "Kursi terisi = lead dengan jadwal ini yang pembayarannya terverifikasi sejak periode_mulai (status open/won) + sesi bayar online yang masih aktif + santri input manual (Form Tambah Santri) yang memilih jadwal ini + koreksi manual kursi (santri_manual, koreksi_ikhwan, koreksi_akhwat).  Jadwal penuh tetap tampil agar bisa disebut penuh.",
		"ringkasan": map[string]any{
			"jumlah_jadwal": len(rows), "jadwal_penuh": penuh,
			"kuota_total": kuotaTotal, "terisi_total": terisiTotal, "sisa_total": sisaTotal,
			"persen_terisi": aiPercent(terisiTotal, kuotaTotal),
		},
		"jadwal": rows,
		"link":   aiLink(p, "/app/jadwal-penawaran"),
	}
	usulan, err := s.jadwal.ListUsulan(ctx)
	if err != nil {
		return nil, err
	}
	usulanRows := make([]map[string]any, 0, len(usulan))
	for _, u := range usulan {
		if u.Status != JadwalUsulanStatusUsulan || (gender != "" && u.Gender != "" && u.Gender != gender) {
			continue
		}
		// Lead refs only, no names: the CRM tools give details to roles that may see them.
		refs := make([]string, 0, len(u.Peminat))
		for _, pm := range u.Peminat {
			refs = append(refs, pm.LeadRef)
		}
		usulanRows = append(usulanRows, map[string]any{
			"usulan_id": u.ID, "waktu": u.Label, "level": u.Level, "untuk": u.Untuk,
			"peminat_aktif": u.PeminatAktif, "peminat_total": u.PeminatTotal, "lead_ref": refs,
			"diusulkan": aiWIBString(u.DiusulkanAt), "terakhir_diminta": aiWIBString(u.TerakhirDiminta),
		})
	}
	out["usulan_jadwal_baru"] = usulanRows
	out["keterangan_usulan"] = "Usulan dibuat otomatis oleh CS AI saat calon santri meminta waktu yang belum ada jadwalnya; permintaan sama (hari, jam mulai, level, gender) digabung. Jam selesai dan kuota ditentukan Admin Kelas saat membuka."
	if withOnboarding {
		info := map[string]any{
			"aturan":                     aiOnboardingAturan,
			"santri_berjalan_total":      totalOnb.TotalKasus,
			"berjalan_tanpa_jadwal_crm":  totalOnb.TanpaJadwal,
			"keterangan_tanpa_jadwal":    "santri yang tidak berasal dari lead CRM atau lead-nya tidak memilih jadwal penawaran",
			"dihitung_dari_kasus_dibaca": totalOnb.Dibaca,
		}
		if totalOnb.TerpotongMax {
			info["peringatan"] = fmt.Sprintf("hanya %d kasus pertama yang dihitung", totalOnb.Dibaca)
		}
		out["onboarding"] = info
	}
	return out, nil
}

func aiWIBString(v string) string {
	if t, ok := aiParseWIB(v); ok {
		return aiWIB(t)
	}
	return v
}
