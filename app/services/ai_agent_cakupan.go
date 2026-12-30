package services

import (
	"cmp"
	"context"

	"github.com/maulanashalihin/laju-go/app/models"
)

// AICakupan maps one dashboard menu to its MCP tools, or says why it has
// none. A test in package routes compares this list with the registered pages
// and fails when a menu is missing, so a new menu cannot be forgotten.
type AICakupan struct {
	// Jalur is a page path without parameters. It covers the page and its
	// detail pages (/app/santri covers /app/santri/:id). A trailing "/*" covers
	// the whole subtree; use it only for areas that stay closed to the AI.
	Jalur string
	Menu  string
	Tool  []string
	// Alasan is why there is no tool. Exactly one of Tool and Alasan is set.
	Alasan string
	// Link is the page to open when Jalur itself only serves data to another
	// page or needs an id. Empty = Jalur.
	Link string
}

// AICakupanMenu lists every menu of the dashboard.
var AICakupanMenu = []AICakupan{
	{Jalur: "/app", Menu: "Dashboard", Tool: []string{"ringkasan_kondisi"}},
	{Jalur: "/app/analitik-santri", Menu: "Analisis Santri", Tool: []string{"analitik_santri"}},

	// Akademik
	{Jalur: "/app/santri", Menu: "Data Santri", Tool: []string{"cari_santri", "daftar_santri", "detail_santri", "rekap_alasan_nonaktif"}},
	{Jalur: "/app/santri/new", Menu: "Tambah Santri", Alasan: "Mendaftarkan santri dilakukan manusia di dashboard."},
	{Jalur: "/app/perlu-dilengkapi", Menu: "Perlu Dilengkapi", Tool: []string{"daftar_santri"}},
	{Jalur: "/app/kelas", Menu: "Kelas", Tool: []string{"daftar_kelas", "detail_kelas", "kelas_perlu_perhatian", "tren_program"}},
	{Jalur: "/app/kelas/per-guru", Menu: "Kelas per Guru", Tool: []string{"kelas_per_guru"}},
	{Jalur: "/app/kelas/todo", Menu: "Todo Admin Kelas", Tool: []string{"todo_admin_kelas", "putuskan_izin", "tinjau_kirim_gagal", "kirim_ulang_pesan_gagal", "kirim_rapor_sekarang"}},
	{Jalur: "/app/kelas/tindak-lanjut-alpa", Menu: "Tindak Lanjut Alpa", Tool: []string{"tindak_lanjut_alpa", "selesaikan_tindak_lanjut_alpa"}},
	{Jalur: "/app/jadwal-penawaran", Menu: "Jadwal Penawaran", Tool: []string{"jadwal_penawaran"}},
	{Jalur: "/app/onboarding", Menu: "Onboarding", Tool: []string{"ringkasan_onboarding", "daftar_onboarding"}},
	{Jalur: "/app/onboarding/monitoring", Menu: "Monitoring Onboarding", Tool: []string{"ringkasan_onboarding"}},
	{Jalur: "/app/onboarding/cases", Menu: "Kasus Onboarding", Tool: []string{"daftar_onboarding"}, Link: "/app/onboarding"},
	{Jalur: "/app/onboarding/classes", Menu: "Kuota Kelas Onboarding", Tool: []string{"kuota_kelas_onboarding"}},
	{Jalur: "/app/onboarding/planning/*", Menu: "Rencana Buka Kelas", Alasan: "Rencana kelas baru ditinjau manusia di papan onboarding; kesiapan kuotanya ada di kuota_kelas_onboarding."},
	{Jalur: "/app/ijazah-program", Menu: "Ijazah Program", Tool: []string{"ijazah_program"}},
	{Jalur: "/app/sapa-mahasantri", Menu: "Sapa Mahasantri", Tool: []string{"ringkasan_sapa", "temuan_sapa", "selesaikan_temuan_sapa", "ubah_opt_out_santri"}},
	{Jalur: "/app/sapa-mahasantri/dashboard", Menu: "Dashboard Sapa", Tool: []string{"ringkasan_sapa"}, Link: "/app/sapa-mahasantri?tab=dashboard"},
	{Jalur: "/app/sapa-mahasantri/temuan", Menu: "Temuan Sapa", Tool: []string{"temuan_sapa"}, Link: "/app/sapa-mahasantri?tab=temuan"},
	{Jalur: "/app/sapa-mahasantri/kotak-masuk", Menu: "Kotak Masuk Sapa", Alasan: "Percakapan WhatsApp santri dibaca dan dibalas manusia; ringkasannya ada di temuan_sapa."},
	{Jalur: "/app/sapa-mahasantri/percakapan", Menu: "Percakapan Santri", Alasan: "Isi chat santri hanya dibaca manusia; analisisnya ada di temuan_sapa."},
	{Jalur: "/app/sapa-mahasantri/cari-santri", Menu: "Cari Santri (Kotak Masuk Sapa)", Alasan: "Pencarian untuk memulai chat; pakai cari_santri."},
	{Jalur: "/app/pengingat", Menu: "Pengingat Kelas", Tool: []string{"status_pesan_otomatis"}, Link: "/app/sapa-mahasantri?tab=pengingat"},
	{Jalur: "/app/pengingat/riwayat", Menu: "Riwayat Pengingat Kelas", Tool: []string{"status_pesan_otomatis"}, Link: "/app/sapa-mahasantri?tab=pengingat"},
	{Jalur: "/app/rapor-otomatis", Menu: "Rapor Bulanan Otomatis", Tool: []string{"status_pesan_otomatis"}, Link: "/app/sapa-mahasantri?tab=rapor"},
	{Jalur: "/app/rapor-otomatis/riwayat", Menu: "Riwayat Rapor Bulanan", Tool: []string{"status_pesan_otomatis"}, Link: "/app/sapa-mahasantri?tab=rapor"},
	{Jalur: "/app/riayah", Menu: "Riayah Santri", Tool: []string{"ringkasan_riayah", "santri_perlu_tindak_lanjut", "rapor_riayah_santri", "cari_catatan", "tambah_catatan_riayah", "catat_kontak_riayah"}},
	{Jalur: "/app/riayah/santri", Menu: "Riayah per Santri", Tool: []string{"rapor_riayah_santri"}, Link: "/app/riayah"},

	// CRM
	{Jalur: "/app/leads", Menu: "Pusat CRM / Daftar Lead", Tool: []string{"daftar_lead", "detail_lead", "referensi_crm", "simpan_analisis_lead", "tambah_label_lead", "buat_label_lead", "ubah_tahap_lead", "tugaskan_lead", "set_sumber_lead"}},
	{Jalur: "/app/leads/prioritas", Menu: "Prioritas Lead", Tool: []string{"prioritas_lead", "keluarkan_prioritas_lead", "kembalikan_prioritas_lead", "selesaikan_handoff_lead"}},
	{Jalur: "/app/leads/followups", Menu: "Follow-up", Tool: []string{"antrean_followup", "daftar_kandidat_followup", "usulkan_followup"}},
	{Jalur: "/app/leads/dashboard", Menu: "Analisis CRM", Tool: []string{"analisis_crm", "closing_penanganan"}},
	{Jalur: "/app/leads/laporan", Menu: "Laporan Leads", Tool: []string{"laporan_funnel"}},
	{Jalur: "/app/leads/sumber", Menu: "Sumber Lead", Tool: []string{"daftar_sumber_lead", "buat_sumber_lead", "ubah_sumber_lead", "tambah_teks_pemicu", "hapus_teks_pemicu", "cocokkan_ulang_sumber_lead"}},
	{Jalur: "/app/leads/program", Menu: "Program", Tool: []string{"daftar_program", "detail_program", "buat_sesi_program", "ubah_sesi_program", "catat_hadir_program"}},
	{Jalur: "/app/leads/link-pendaftaran", Menu: "Link Pendaftaran", Tool: []string{"link_pendaftaran"}},
	{Jalur: "/app/leads/affiliate", Menu: "Affiliate", Tool: []string{"ringkasan_affiliate"}},
	{Jalur: "/app/leads/iklan", Menu: "Performa Iklan", Tool: []string{"performa_iklan", "atribusi_iklan", "petakan_kampanye_iklan"}},
	{Jalur: "/app/leads/meta-capi", Menu: "Meta CAPI", Tool: []string{"status_meta_capi"}},
	{Jalur: "/app/broadcast", Menu: "Broadcast WhatsApp", Tool: []string{"referensi_broadcast", "cek_audiens_broadcast", "daftar_broadcast", "laporan_broadcast", "daftar_media_broadcast", "buat_draf_broadcast", "ubah_draf_broadcast", "buat_rangkaian_followup", "rencana_kampanye_broadcast", "ajukan_broadcast", "tarik_pengajuan_broadcast", "hapus_draf_broadcast", "kirim_tes_broadcast", "jeda_broadcast"}},
	{Jalur: "/app/broadcast/baru", Menu: "Buat Broadcast", Tool: []string{"buat_draf_broadcast"}},
	{Jalur: "/app/broadcast/kontak", Menu: "Daftar Kontak Broadcast", Alasan: "Kontak impor sengaja tidak dibuka untuk AI (spec 23 Des 2026); broadcast ke kontak impor dibuat manusia di dashboard."},
	{Jalur: "/app/broadcast/pengaturan", Menu: "Pengaturan Broadcast", Tool: []string{"referensi_broadcast"}},

	// Keuangan
	{Jalur: "/app/keuangan", Menu: "Keuangan", Tool: []string{"rekap_tunggakan"}},
	{Jalur: "/app/keuangan/tagihan", Menu: "Daftar Tagihan", Tool: []string{"daftar_tagihan"}},
	{Jalur: "/app/keuangan/ujroh", Menu: "Ujroh Guru", Tool: []string{"rekap_ujroh"}},
	{Jalur: "/app/laporan/keuangan", Menu: "Laporan Keuangan", Tool: []string{"laporan_keuangan"}},

	// Koordinator Guru
	{Jalur: "/app/koordinator-guru", Menu: "Dashboard Koordinator", Tool: []string{"guru_perlu_perhatian", "daftar_agenda_koordinator"}},
	{Jalur: "/app/koordinator-guru/guru", Menu: "Data Guru", Tool: []string{"daftar_guru", "detail_guru"}},
	{Jalur: "/app/koordinator-guru/guru/impor-profil", Menu: "Impor Profil Guru", Alasan: "Impor data pribadi guru dilakukan manusia di dashboard."},
	{Jalur: "/app/koordinator-guru/monitoring-kelas", Menu: "Monitoring Kelas", Tool: []string{"monitoring_kelas", "tambah_catatan_monitoring"}},
	{Jalur: "/app/koordinator-guru/kunjungan", Menu: "Kunjungan Kelas", Tool: []string{"kunjungan_kelas", "buat_jadwal_kunjungan", "ubah_jadwal_kunjungan", "tambah_tindak_lanjut_kunjungan", "ubah_status_tindak_lanjut_kunjungan"}},
	{Jalur: "/app/koordinator-guru/pembinaan", Menu: "Pembinaan", Tool: []string{"daftar_agenda_koordinator", "buat_pembinaan", "ubah_pembinaan"}},
	{Jalur: "/app/koordinator-guru/rapat", Menu: "Rapat Guru", Tool: []string{"daftar_agenda_koordinator", "buat_rapat", "ubah_rapat"}},
	{Jalur: "/app/koordinator-guru/riwayat-absensi", Menu: "Riwayat Absensi Guru", Tool: []string{"riwayat_absensi_guru"}},
	{Jalur: "/app/koordinator-guru/kalam", Menu: "Kalam Bersanad", Tool: []string{"daftar_agenda_koordinator"}},
	{Jalur: "/app/koordinator-guru/tsi", Menu: "Penilaian TSI", Tool: []string{"rekap_tsi"}},
	{Jalur: "/app/koordinator-guru/todo", Menu: "Todo Koordinator", Tool: []string{"daftar_agenda_koordinator", "buat_todo_koordinator", "ubah_todo_koordinator"}},
	{Jalur: "/app/koordinator-guru/wa-template", Menu: "Template WA Koordinator", Tool: []string{"daftar_agenda_koordinator", "buat_template_wa", "ubah_template_wa"}},

	// Administrasi
	{Jalur: "/app/produk-crm", Menu: "Produk & CRM", Tool: []string{"daftar_produk_crm", "buat_produk_crm", "ubah_produk_crm"}},
	{Jalur: "/app/produk-crm/orders", Menu: "Pesanan Produk", Tool: []string{"pesanan_produk"}},
	{Jalur: "/app/master", Menu: "Data Master", Alasan: "Data referensi; level, tipe, dan angkatan sudah ikut di tool santri dan kelas."},
	{Jalur: "/app/api/master/*", Menu: "Pilihan Data Master", Alasan: "Isi pilihan formulir, bukan halaman."},
	{Jalur: "/app/integrasi-whatsapp", Menu: "Integrasi WhatsApp", Alasan: "Pengaturan teknis dan kunci akses; hanya manusia."},
	{Jalur: "/app/integrasi-api", Menu: "Integrasi API", Alasan: "Kunci akses platform lain; hanya manusia."},
	{Jalur: "/app/ai-akses", Menu: "Akses AI", Alasan: "Mengatur token AI; AI tidak boleh mengatur aksesnya sendiri."},
	{Jalur: "/admin", Menu: "Admin", Alasan: "Akun dan hak akses pengguna; hanya manusia."},
	{Jalur: "/admin/users", Menu: "Kelola Pengguna", Alasan: "Akun dan hak akses pengguna; hanya manusia."},
	{Jalur: "/admin/import", Menu: "Impor CSV", Alasan: "Impor data massal dilakukan manusia."},

	// Halaman pribadi atau milik role tanpa akses AI
	{Jalur: "/app/guru/*", Menu: "Halaman Guru", Alasan: "Halaman kerja role guru, yang tidak punya akses AI. Datanya ada di tool kelas, riayah, dan Koordinator Guru."},
	{Jalur: "/app/affiliate", Menu: "Affiliate Saya", Alasan: "Halaman pribadi affiliate."},
	{Jalur: "/app/tasbih/*", Menu: "Tasbih", Alasan: "Catatan ibadah pribadi pengguna."},
	{Jalur: "/app/profile", Menu: "Profil", Alasan: "Akun pribadi pengguna."},
	{Jalur: "/app/upload", Menu: "Upload", Alasan: "Alat unggah berkas, tanpa data."},
}

// AISemuaTool lists every tool regardless of role or of the services that are
// configured, for tests over the tool catalogue. The tools cannot be run.
func AISemuaTool() []AITool {
	s := &AIAgentService{
		tsi: &TSIService{}, leads: &LeadService{}, koordinator: &KoordinatorService{}, produk: &ProductCRMService{},
		onboarding: &OnboardingService{}, jadwal: &JadwalPenawaranService{}, sapa: &SapaService{}, todo: &TodoAdminKelasService{},
		izin: &IzinService{}, outbox: &AdminKelasOutboxService{}, rapor: &RaporService{}, bc: &BroadcastService{},
		fitur: AILayananFitur{
			Program: &LeadProgramService{}, Ijazah: &ProgramIjazahService{}, Link: &RegistrationService{}, Affiliate: &AffiliateService{},
			Monitoring: &KoordinatorMonitoringService{}, Kunjungan: &KunjunganService{}, Kelas: &KelasService{}, Analitik: &SantriAnalyticsService{},
			Pesanan: &ProductOrderService{}, Pengingat: &PengingatService{}, Ujroh: &UjrohService{}, Laporan: &LaporanService{},
		},
	}
	return s.buildTools()
}

// AIToolPanduan is the guide tool; it belongs to no single menu.
const AIToolPanduan = "panduan_dashboard"

func (s *AIAgentService) panduanTools() []AITool {
	return []AITool{{
		Name:  AIToolPanduan,
		Title: "Panduan dashboard",
		Description: "Arti istilah (status, tahap lead, onboarding, TSI, penanganan closing, dll.) dan peta menu dashboard ke tool yang bisa Anda pakai, " +
			"serta menu yang sengaja tidak dibuka untuk AI beserta alasannya. Pakai bila ragu arti istilah atau tool mana yang tepat.",
		InputSchema: aiSchema(map[string]any{}),
		Roles:       []string{"super_admin", "admin", "keuangan", "cs", "admin_kelas", "koordinator_guru"}, // = aiAllowedRoles
		run:         s.toolPanduanDashboard,
	}}
}

func (s *AIAgentService) toolPanduanDashboard(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	tersedia := map[string]AITool{}
	for _, t := range s.ToolsFor(p.Role, p.CanWrite) {
		tersedia[t.Name] = t
	}
	menu, tertutup := []map[string]any{}, []map[string]any{}
	for _, c := range AICakupanMenu {
		if c.Alasan != "" {
			tertutup = append(tertutup, map[string]any{"menu": c.Menu, "alasan": c.Alasan})
			continue
		}
		baca, tulis := []string{}, []string{}
		for _, nama := range c.Tool {
			t, ok := tersedia[nama]
			switch {
			case !ok:
			case t.Write:
				tulis = append(tulis, nama)
			default:
				baca = append(baca, nama)
			}
		}
		if len(baca)+len(tulis) == 0 {
			continue
		}
		row := map[string]any{"menu": c.Menu, "tool_baca": baca, "link": aiLink(p, cmp.Or(c.Link, c.Jalur))}
		if len(tulis) > 0 {
			row["tool_tulis"] = tulis
		}
		menu = append(menu, row)
	}
	return map[string]any{
		"role": p.Role, "boleh_menulis": p.CanWrite, "boleh_melihat_kontak": p.CanReadContact,
		"istilah": aiIstilah, "menu": menu, "menu_tanpa_tool": tertutup,
		"wewenang_manusia": aiWewenangManusia,
		"catatan":          "Menu yang tidak ada di kedua daftar berarti role Anda tidak punya akses.",
	}, nil
}
