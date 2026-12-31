package services

import (
	"fmt"
	"strings"
)

// This file decides what leaves the dashboard through /api/v1. Every table
// must be in APIKatalog or APITabelTutup, and every column of a listed table
// must be in Kolom or Tutup. TestAPIKatalogCocokDenganDatabase fails when a
// migration adds a table or column that is in neither, so nothing is exported
// or forgotten by accident (AGENTS.md, "API Integrasi").

// Permissions for sensitive columns. All are off for a new key.
const (
	APIIzinKontak   = "kontak"
	APIIzinChat     = "chat"
	APIIzinHonor    = "honor"
	APIIzinRekening = "rekening"
)

// APIPilihan is one group or permission a key can have.
type APIPilihan struct {
	Kode  string `json:"kode"`
	Label string `json:"label"`
	Ket   string `json:"ket"`
}

// APIKelompokDasar is open to every key: the names behind the ids.
const APIKelompokDasar = "referensi"

var APIKelompokSemua = []APIPilihan{
	{Kode: "santri", Label: "Santri & onboarding", Ket: "Data santri, riwayat status, onboarding"},
	{Kode: "kelas", Label: "Kelas, jadwal & kehadiran", Ket: "Kelas, pertemuan, absensi, jadwal penawaran"},
	{Kode: "guru", Label: "Guru & koordinator", Ket: "Data guru, pembinaan, rapat, kunjungan, TSI"},
	{Kode: "riayah", Label: "Riayah & Sapa Mahasantri", Ket: "Catatan riayah, sapaan, pengingat, rapor"},
	{Kode: "crm", Label: "CRM, pendaftaran & iklan", Ket: "Lead, sumber, link pendaftaran, affiliate, iklan"},
	{Kode: "broadcast", Label: "Broadcast WhatsApp", Ket: "Broadcast, penerima, status kirim"},
	{Kode: "keuangan", Label: "Tagihan & ujroh", Ket: "Tagihan SPP, pembayaran, ujroh, kasbon"},
	{Kode: "produk", Label: "Produk, program & ijazah", Ket: "Produk, pesanan, stok, program pendek, ijazah"},
}

var APIIzinSemua = []APIPilihan{
	{Kode: APIIzinKontak, Label: "Kontak & data pribadi", Ket: "Nomor WA, email, domisili, tanggal lahir, status nikah, isian form pendaftaran"},
	{Kode: APIIzinChat, Label: "Isi chat", Ket: "Isi pesan WhatsApp santri, lead, dan broadcast"},
	{Kode: APIIzinHonor, Label: "Nominal honor", Ket: "Ujroh, komponen, kasbon, dan komisi affiliate per orang"},
	{Kode: APIIzinRekening, Label: "Nomor rekening", Ket: "Rekening affiliate dan rekening pembayaran"},
}

// APISumber is one exported table. Its name is the table name.
type APISumber struct {
	Nama     string
	Kelompok string
	Ket      string
	// Kolom lists the exported columns, separated by whitespace. "no_wa:kontak"
	// needs the permission "kontak".
	Kolom string
	// Tutup lists the columns that never leave, with the reason.
	Tutup map[string]string
}

// apiKolom is one parsed entry of APISumber.Kolom.
type apiKolom struct{ Nama, Izin string }

func (s APISumber) kolom() []apiKolom {
	out := []apiKolom{}
	for _, f := range strings.Fields(s.Kolom) {
		nama, izin, _ := strings.Cut(f, ":")
		out = append(out, apiKolom{Nama: nama, Izin: izin})
	}
	return out
}

// APILaporan is a computed report. It runs the MCP read tool of the same name,
// so its figures match the dashboard.
type APILaporan struct {
	Tool     string
	Kelompok []string // the key needs all of them
	Izin     string   // sensitive permission the key also needs
}

var APILaporanSemua = []APILaporan{
	{Tool: "ringkasan_kondisi", Kelompok: []string{"santri", "kelas", "guru", "riayah", "keuangan", "produk"}},
	{Tool: "tren_program", Kelompok: []string{"santri", "produk"}},
	{Tool: "analitik_santri", Kelompok: []string{"santri"}},
	{Tool: "rekap_alasan_nonaktif", Kelompok: []string{"santri"}},
	{Tool: "ringkasan_onboarding", Kelompok: []string{"santri"}},
	{Tool: "kuota_kelas_onboarding", Kelompok: []string{"santri", "kelas"}},
	{Tool: "kelas_perlu_perhatian", Kelompok: []string{"kelas"}},
	{Tool: "jadwal_penawaran", Kelompok: []string{"kelas"}},
	{Tool: "guru_perlu_perhatian", Kelompok: []string{"guru"}},
	{Tool: "rekap_tsi", Kelompok: []string{"guru"}},
	{Tool: "riwayat_absensi_guru", Kelompok: []string{"guru"}},
	{Tool: "ringkasan_riayah", Kelompok: []string{"riayah"}},
	{Tool: "santri_perlu_tindak_lanjut", Kelompok: []string{"riayah"}},
	{Tool: "ringkasan_sapa", Kelompok: []string{"riayah"}},
	{Tool: "laporan_funnel", Kelompok: []string{"crm"}},
	{Tool: "analisis_crm", Kelompok: []string{"crm"}},
	{Tool: "closing_penanganan", Kelompok: []string{"crm"}},
	{Tool: "performa_iklan", Kelompok: []string{"crm"}},
	{Tool: "atribusi_iklan", Kelompok: []string{"crm"}},
	{Tool: "ringkasan_affiliate", Kelompok: []string{"crm"}, Izin: APIIzinHonor},
	{Tool: "rekap_tunggakan", Kelompok: []string{"keuangan"}},
	{Tool: "laporan_keuangan", Kelompok: []string{"keuangan"}},
	{Tool: "rekap_ujroh", Kelompok: []string{"keuangan"}},
}

func apiPilihanAda(daftar []APIPilihan, kode string) bool {
	for _, p := range daftar {
		if p.Kode == kode {
			return true
		}
	}
	return false
}

// apiPilih keeps the known codes of kode in catalogue order, without doubles.
func apiPilih(daftar []APIPilihan, kode []string) ([]string, error) {
	mau := map[string]bool{}
	for _, k := range kode {
		if !apiPilihanAda(daftar, k) {
			return nil, fmt.Errorf("pilihan %q tidak dikenal", k)
		}
		mau[k] = true
	}
	out := []string{}
	for _, p := range daftar {
		if mau[p.Kode] {
			out = append(out, p.Kode)
		}
	}
	return out, nil
}

var APIKatalog = []APISumber{
	// referensi
	{Nama: "users", Kelompok: "referensi", Ket: "Pengguna dashboard: nama dan role. Dirujuk kolom seperti dibuat_oleh.", Kolom: `id email:kontak name role created_at updated_at`, Tutup: map[string]string{
		"password":       "hash password",
		"avatar":         "lokasi berkas di server; API tidak mengirim berkas",
		"google_id":      "identitas login Google",
		"email_verified": "urusan login",
	}},
	{Nama: "angkatan", Kelompok: "referensi", Ket: "Daftar angkatan.", Kolom: `id kode keterangan is_aktif created_at`},
	{Nama: "level", Kelompok: "referensi", Ket: "Jenjang belajar, sesuai urutan.", Kolom: `id kode nama urutan`},
	{Nama: "jadwal", Kelompok: "referensi", Ket: "Pilihan teks jadwal kelas.", Kolom: `id nama`},
	{Nama: "kode_kelas", Kelompok: "referensi", Ket: "Kode paket kelas: tipe (P private, R reguler, SP semi private) dan frekuensi.", Kolom: `id kode tipe frekuensi urutan`},

	// santri
	{Nama: "santri", Kelompok: "santri", Ket: "Mahasantri. status: aktif, cuti, nonaktif, tidak_lanjut.", Kolom: `
		id id_mahasantri kelas_kode nama jenis_kelamin nominal tanggal_daftar angkatan usia domisili:kontak fu tanggal_vn hasil_vn
		masuk_grup mulai_belajar jumlah level jadwal guru jadwal_catatan infaq_terakhir keterangan_tidak_lanjut tipe frekuensi is_lengkap
		kelas_id status created_by created_at updated_at no_wa:kontak keterangan_vn:kontak email:kontak pertemuan_awal angkatan_kelas
		status_alasan cuti_mulai cuti_selesai status_alasan_kategori rapor_opt_out pengingat_opt_out`, Tutup: map[string]string{
		"voice_note_url": "lokasi berkas di server; API tidak mengirim berkas",
	}},
	{Nama: "santri_status_log", Kelompok: "santri", Ket: "Riwayat perubahan status santri beserta alasannya.", Kolom: `
		id santri_id kelas_id status_lama status_baru alasan cuti_mulai cuti_selesai dibuat_oleh created_at alasan_kategori
		tanggal_efektif`},
	{Nama: "santri_admin_note", Kelompok: "santri", Ket: "Catatan Admin Kelas tentang santri.", Kolom: `id santri_id author_user_id updated_by_user_id catatan created_at updated_at`},
	{Nama: "santri_jadwal_penawaran", Kelompok: "santri", Ket: "Jadwal penawaran yang dipilih santri.", Kolom: `santri_id jadwal_kode created_by created_at updated_at`},
	{Nama: "santri_schedule_alternatives", Kelompok: "santri", Ket: "Jadwal alternatif yang ditawarkan ke santri dan persetujuannya.", Kolom: `
		id santri_id jadwal_kode status consent_channel consent_note consent_confirmed_by consent_confirmed_at updated_by created_at
		updated_at`},
	{Nama: "santri_schedule_alternative_events", Kelompok: "santri", Ket: "Riwayat perubahan jadwal alternatif.", Kolom: `
		id alternative_id santri_id actor_user_id old_status new_status consent_channel reason created_at`},
	{Nama: "onboarding_cases", Kelompok: "santri", Ket: "Kasus onboarding, dari terdaftar sampai masuk kelas.", Kolom: `
		id santri_id stage pic_user_id registered_at deadline_at actual_started_at cancelled_at cancellation_reason created_at updated_at`},
	{Nama: "onboarding_activity_logs", Kelompok: "santri", Ket: "Riwayat tahap onboarding.", Kolom: `id case_id actor_user_id event_type from_stage to_stage note created_at`},
	{Nama: "onboarding_class_controls", Kelompok: "santri", Ket: "Target kuota kelas onboarding.", Kolom: `
		id kelas_id target_kuota first_candidate_at vacancy_alert_sent_at exception_approved_by exception_approved_at exception_reason
		created_at updated_at`},
	{Nama: "onboarding_class_action_logs", Kelompok: "santri", Ket: "Riwayat tindakan atas kelas onboarding.", Kolom: `id kelas_id actor_user_id event_type note created_at`},
	{Nama: "import_log", Kelompok: "santri", Ket: "Riwayat impor CSV santri.", Kolom: `id user_id nama_file total_baris berhasil gagal catatan created_at`},

	// kelas
	{Nama: "kelas", Kelompok: "kelas", Ket: "Kelas belajar: tipe, level, jadwal, guru, kapasitas.", Kolom: `
		id kunci_kelas angkatan tipe jenis_kelamin level frekuensi jadwal sub_index nama_kelas guru_id kapasitas jumlah_santri created_at
		is_aktif pertemuan_terakhir materi_individual level_pertemuan_awal pengingat_pilot`, Tutup: map[string]string{
		"link_zoom": "kunci masuk ruang Zoom",
	}},
	{Nama: "kelas_allowed_levels", Kelompok: "kelas", Ket: "Level yang boleh masuk sebuah kelas.", Kolom: `kelas_id level_kode`},
	{Nama: "kelas_jadwal_rutin", Kelompok: "kelas", Ket: "Hari dan jam rutin kelas. hari: 1 Senin sampai 7 Ahad.", Kolom: `
		id kelas_id hari jam_mulai berlaku_mulai berlaku_sampai is_aktif dibuat_oleh created_at updated_at`},
	{Nama: "kelas_perubahan", Kelompok: "kelas", Ket: "Riwayat ganti level, ganti jadwal, dan pindah santri.", Kolom: `
		id kelas_id santri_id kelas_tujuan_id jenis nilai_lama nilai_baru pertemuan_ke dibuat_oleh created_at alasan`},
	{Nama: "pertemuan", Kelompok: "kelas", Ket: "Sesi kelas yang sudah atau sedang berjalan.", Kolom: `
		id kelas_id pertemuan_ke tanggal jam_mulai jam_selesai materi catatan is_reschedule jadwal_semula alasan_reschedule is_badal
		guru_pengganti_id alasan_badal status dibuat_oleh created_at updated_at level_nama pertemuan_level_ke pengingat_lupa_at`},
	{Nama: "absensi", Kelompok: "kelas", Ket: "Kehadiran santri per pertemuan: hadir, telat, izin, sakit, alpa.", Kolom: `id pertemuan_id santri_id status catatan dibuat_oleh created_at updated_at batas_materi`},
	{Nama: "jadwal_pertemuan", Kelompok: "kelas", Ket: "Rencana pertemuan per tanggal, termasuk reschedule, badal, dan batal.", Kolom: `
		id kelas_id tanggal jam_mulai catatan is_reschedule jadwal_semula alasan_reschedule guru_pengganti_id alasan_badal status
		pertemuan_id dibuat_oleh created_at updated_at jadwal_kelas_berubah jadwal_rutin_id tanggal_rutin is_otomatis is_tambahan
		alasan_batal is_susulan alasan_susulan`},
	{Nama: "izin_usulan", Kelompok: "kelas", Ket: "Usulan izin dari balasan santri, menunggu keputusan Admin Kelas.", Kolom: `
		id jadwal_pertemuan_id santri_id status_usulan pesan_id kutipan:chat status diterapkan diputuskan_oleh diputuskan_at created_at`},
	{Nama: "class_monitoring_notes", Kelompok: "kelas", Ket: "Catatan monitoring koordinator per jadwal pertemuan.", Kolom: `id jadwal_pertemuan_id note created_by created_at`},
	{Nama: "schedule_activity_logs", Kelompok: "kelas", Ket: "Riwayat perubahan jadwal pertemuan.", Kolom: `id jadwal_pertemuan_id action details created_by created_at`},
	{Nama: "jadwal_penawaran", Kelompok: "kelas", Ket: "Jadwal yang ditawarkan ke calon santri dan kuotanya.", Kolom: `
		id kode hari jam_mulai jam_selesai level kuota_per_gender is_buka urutan catatan periode_mulai created_at updated_at gender sumber`},
	{Nama: "jadwal_penawaran_koreksi", Kelompok: "kelas", Ket: "Koreksi manual kursi terisi jadwal penawaran.", Kolom: `id jadwal_id gender delta catatan created_by created_at`},
	{Nama: "jadwal_usulan", Kelompok: "kelas", Ket: "Usulan jadwal baru dari permintaan calon santri.", Kolom: `
		id hari jam_mulai level gender status jadwal_kode catatan_admin diputuskan_oleh diputuskan_at created_at updated_at`},
	{Nama: "jadwal_usulan_lead", Kelompok: "kelas", Ket: "Lead yang meminta sebuah usulan jadwal.", Kolom: `id usulan_id lead_id keterangan created_at`},
	{Nama: "class_plans", Kelompok: "kelas", Ket: "Rencana buka kelas baru.", Kolom: `
		id source status tipe angkatan gender guru_id frequency min_quota capacity target_kelas_id activated_kelas_id score
		ruleset_version version coordinator_confirmed_by coordinator_confirmed_at coordinator_confirmed_version admin_approved_by
		admin_approved_at created_by created_at updated_at`},
	{Nama: "class_plan_slots", Kelompok: "kelas", Ket: "Hari dan jam sebuah rencana kelas.", Kolom: `id plan_id hari jam_mulai jam_selesai`},
	{Nama: "class_plan_levels", Kelompok: "kelas", Ket: "Level sebuah rencana kelas.", Kolom: `plan_id level_kode`},
	{Nama: "class_plan_students", Kelompok: "kelas", Ket: "Calon santri di sebuah rencana kelas.", Kolom: `plan_id santri_id level_kode status schedule_approved added_at`},
	{Nama: "class_plan_exceptions", Kelompok: "kelas", Ket: "Permintaan pengecualian aturan rencana kelas.", Kolom: `id plan_id status reason requested_by requested_at decided_by decided_at decision_note`},
	{Nama: "class_plan_events", Kelompok: "kelas", Ket: "Riwayat status rencana kelas.", Kolom: `id plan_id actor_user_id event_type from_status to_status reason created_at`},

	// guru
	{Nama: "guru", Kelompok: "guru", Ket: "Data guru.", Kolom: `
		id nama jenis_kelamin is_aktif user_id status no_wa:kontak email:kontak tanggal_gabung gelar`, Tutup: map[string]string{
		"foto": "lokasi berkas di server; API tidak mengirim berkas",
	}},
	{Nama: "guru_profil", Kelompok: "guru", Ket: "Profil dan CV guru.", Kolom: `
		guru_id tempat_lahir:kontak tanggal_lahir:kontak status_nikah:kontak domisili:kontak ringkasan pengalaman_mengajar
		riwayat_pendidikan sanad hafalan_juz bahasa sumber updated_by updated_at hafalan_juz_daftar field_tambahan`},
	{Nama: "guru_kompetensi", Kelompok: "guru", Ket: "Kompetensi guru, skala 0 sampai 3 (0 belum, 1 dasar, 2 mahir, 3 bersanad).", Kolom: `
		guru_id hafalan_quran hafalan_tuhfah hafalan_jazariy hafalan_khaqaniy hafalan_syakhawiy sanad_qiroah bahasa_arab_pasif
		bahasa_arab_aktif updated_at`},
	{Nama: "guru_dokumen", Kelompok: "guru", Ket: "Daftar dokumen guru, tanpa berkasnya.", Kolom: `id guru_id jenis nama_file mime ukuran keterangan uploaded_by created_at`, Tutup: map[string]string{
		"path": "lokasi berkas di server; API tidak mengirim berkas",
	}},
	{Nama: "guru_availability", Kelompok: "guru", Ket: "Waktu luang guru per hari.", Kolom: `
		id guru_id hari jam_mulai jam_selesai berlaku_mulai berlaku_sampai confirmed_by confirmed_at created_at updated_at`},
	{Nama: "guru_teaching_levels", Kelompok: "guru", Ket: "Level yang boleh diajar guru.", Kolom: `guru_id level_kode approved_by approved_at`},
	{Nama: "guru_workload_policy", Kelompok: "guru", Ket: "Target dan batas menit mengajar per pekan.", Kolom: `guru_id target_weekly_minutes max_weekly_minutes updated_by updated_at`},
	{Nama: "pembinaan", Kelompok: "guru", Ket: "Sesi pembinaan guru.", Kolom: `id tanggal bulan pekan_ke topik keterangan status created_at updated_at`},
	{Nama: "pembinaan_absen", Kelompok: "guru", Ket: "Kehadiran guru di pembinaan.", Kolom: `id pembinaan_id guru_id hadir alasan created_at updated_at jam_masuk keterangan kehadiran`},
	{Nama: "rapat_guru", Kelompok: "guru", Ket: "Rapat guru.", Kolom: `id tanggal judul catatan status created_at updated_at`},
	{Nama: "rapat_absen", Kelompok: "guru", Ket: "Kehadiran guru di rapat.", Kolom: `id rapat_id guru_id hadir alasan created_at updated_at jam_masuk keterangan kehadiran`},
	{Nama: "tilawah_harian", Kelompok: "guru", Ket: "Tilawah harian guru.", Kolom: `id guru_id tanggal created_at`},
	{Nama: "kalam_bersanad", Kelompok: "guru", Ket: "Kajian Kalam Bersanad.", Kolom: `id tanggal topik kitab keterangan created_at updated_at`},
	{Nama: "kalam_share_log", Kelompok: "guru", Ket: "Guru yang membagikan info Kalam Bersanad.", Kolom: `id kalam_id guru_id created_at`},
	{Nama: "kunjungan_kelas", Kelompok: "guru", Ket: "Kunjungan (observasi) kelas oleh koordinator dan nilainya.", Kolom: `
		id guru_id kelas_id target_mulai target_selesai tanggal jam status catatan created_at updated_at nilai_kedisiplinan nilai_materi
		nilai_metode nilai_interaksi dikirim_at dikirim_oleh dibaca_at tanggapan_guru tanggapan_at`},
	{Nama: "kunjungan_tindak_lanjut", Kelompok: "guru", Ket: "Tindak lanjut hasil kunjungan.", Kolom: `
		id kunjungan_id jenis catatan target_tanggal status selesai_at kunjungan_berikutnya_id dibuat_oleh created_at updated_at`},
	{Nama: "tsi_periode", Kelompok: "guru", Ket: "Periode penilaian TSI per guru per bulan.", Kolom: `id guru_id bulan status created_at updated_at`},
	{Nama: "tsi_kriteria", Kelompok: "guru", Ket: "Indikator TSI dan bobotnya.", Kolom: `id kategori bobot urutan sumber kode nama`},
	{Nama: "tsi_nilai", Kelompok: "guru", Ket: "Nilai TSI per indikator. Kosong berarti belum dinilai.", Kolom: `id periode_id kriteria_id nilai is_override alasan_override catatan updated_at`},
	{Nama: "tsi_audit", Kelompok: "guru", Ket: "Riwayat perubahan nilai TSI.", Kolom: `id periode_id kriteria_id nilai_lama nilai_baru alasan oleh created_at`},
	{Nama: "todo_koordinator", Kelompok: "guru", Ket: "Daftar tugas koordinator guru.", Kolom: `
		id judul teknis kebutuhan deadline pic status recurring link_pendukung catatan created_at updated_at`},

	// riayah
	{Nama: "catatan_riayah", Kelompok: "riayah", Ket: "Catatan riayah guru tentang santri atau kelas.", Kolom: `id guru_id author_user_id target_type target_id catatan created_at updated_at`},
	{Nama: "riayah_kontak", Kelompok: "riayah", Ket: "Log kontak ke santri (sapa, kabar, rapor).", Kolom: `id santri_id guru_id author_user_id tanggal media jenis periode catatan created_at`},
	{Nama: "sapa_antrean", Kelompok: "riayah", Ket: "Antrean sapaan WhatsApp per hari.", Kolom: `
		id santri_id tanggal urutan prioritas alasan tema template_id pesan:chat no_wa:kontak status percobaan kirim_setelah last_error
		wa_message_id uji terkirim_at riayah_kontak_id dibuat_oleh created_at updated_at`},
	{Nama: "sapa_percakapan", Kelompok: "riayah", Ket: "Status percakapan WhatsApp per santri.", Kolom: `
		santri_id status no_wa:kontak pesan_terakhir:chat pesan_terakhir_at masuk_terakhir_id masuk_terakhir_at keluar_terakhir_at
		belum_dibaca draf:chat draf_untuk_pesan_id draf_at draf_error updated_at analisis_diminta analisis_gagal_at analisis_error
		ditangani_oleh ditangani_sampai`},
	{Nama: "sapa_pesan", Kelompok: "riayah", Ket: "Pesan WhatsApp santri, masuk dan keluar.", Kolom: `
		id santri_id no_wa:kontak arah sumber isi:chat wa_message_id antrean_id dikirim_oleh waktu created_at`},
	{Nama: "sapa_analisis", Kelompok: "riayah", Ket: "Analisis AI atas percakapan santri. Dugaan, bukan fakta.", Kolom: `
		id santri_id pesan_dari_id pesan_sampai_id ringkasan sentimen masalah usulan saran_tindak_lanjut tindak_lanjut_status
		tindak_lanjut_catatan tindak_lanjut_oleh tindak_lanjut_at created_at`},
	{Nama: "sapa_profil", Kelompok: "riayah", Ket: "Profil belajar santri dari percakapan. Dugaan AI, bukan fakta.", Kolom: `
		santri_id motivasi waktu_nyaman gaya_komunikasi kepuasan minat_lanjutan risiko_berhenti sinyal_risiko catatan analisis_id
		updated_at`},
	{Nama: "sapa_optout", Kelompok: "riayah", Ket: "Santri yang tidak ingin disapa otomatis.", Kolom: `santri_id alasan created_by created_at`},
	{Nama: "sapa_template", Kelompok: "riayah", Ket: "Template sapaan.", Kolom: `id tema nama isi is_aktif created_at updated_at`},
	{Nama: "sapa_pengaturan", Kelompok: "riayah", Ket: "Pengaturan Sapa Mahasantri, pengingat, dan rapor otomatis.", Kolom: `
		id aktif kuota_harian jam_mulai jam_selesai jeda_min_detik jeda_max_detik lewati_hari nama_pengirim no_uji:kontak updated_by
		updated_at kirim_aktif kuota_per_jam kuota_harian_total kuota_harian_keras uji_sapa uji_pengingat api_key_kedaluwarsa
		pengingat_mode pengingat_jam_sebelum pengingat_batas_jam rapor_mode uji_rapor kuota_rapor_harian`},
	{Nama: "pengingat_template", Kelompok: "riayah", Ket: "Template pengingat kelas.", Kolom: `id nama isi is_aktif created_at updated_at`},
	{Nama: "rapor_template", Kelompok: "riayah", Ket: "Template rapor bulanan.", Kolom: `id nama isi is_aktif created_at updated_at`},
	{Nama: "wa_template", Kelompok: "riayah", Ket: "Template WhatsApp koordinator dan tagihan.", Kolom: `id nama target_type body is_aktif created_at updated_at`},
	{Nama: "wa_outbox", Kelompok: "riayah", Ket: "Antrean kirim WhatsApp (follow-up, pengingat, rapor, notifikasi) dan statusnya.", Kolom: `
		id purpose channel to_chat_id:kontak body:chat reference_type reference_id not_before status attempts last_error sent_at
		wa_message_id created_at updated_at prioritas kirim_paling_lambat santri_id uji dibuat_oleh tinjauan ditinjau_oleh ditinjau_at`, Tutup: map[string]string{
		"idempotency_key": "kunci teknis pengiriman",
		"request_id":      "kunci teknis pengiriman",
	}},

	// crm
	{Nama: "leads", Kelompok: "crm", Ket: "Calon santri. stage adalah tahap, status: open, won, lost.", Kolom: `
		id wa_chat_id:kontak phone:kontak wa_name nama usia domisili:kontak jenis_kelamin paket_kode kelas_kode waktu_belajar
		riwayat_belajar belajar_dimana untuk_siapa stage status lost_reason followup_permission source assigned_user_id payment_amount
		payment_info_sent_at proof_received_at verified_at verified_by converted_at converted_by santri_id needs_review last_inbound_at
		last_outbound_at last_analyzed_message_id created_at updated_at jadwal_kode lead_source_id lead_source_by program_id
		priority_dismissed_at priority_dismissed_reason spam_at handoff_at handoff_reason handoff_summary handoff_resolved_at`},
	{Nama: "lead_messages", Kelompok: "crm", Ket: "Percakapan WhatsApp lead.", Kolom: `id lead_id wa_message_id direction sender body:chat media_type sent_at created_at`},
	{Nama: "lead_events", Kelompok: "crm", Ket: "Riwayat kejadian lead, misalnya pindah tahap.", Kolom: `id lead_id event_id type actor payload:kontak created_at`},
	{Nama: "lead_analyses", Kelompok: "crm", Ket: "Analisis AI per lead. Saran, bukan keputusan.", Kolom: `
		id lead_id ai_token_id summary persona interest_score main_objection suggested_stage suggested_next_action confidence
		analyzed_until_message_id created_at`},
	{Nama: "lead_followups", Kelompok: "crm", Ket: "Follow-up terjadwal dan status persetujuannya.", Kolom: `
		id lead_id step scheduled_at draft_text:chat reason status created_by_kind created_by approved_by approved_at sent_at
		wa_message_id error created_at updated_at`},
	{Nama: "lead_labels", Kelompok: "crm", Ket: "Label lead.", Kolom: `id nama warna created_at`},
	{Nama: "lead_label_links", Kelompok: "crm", Ket: "Label yang terpasang di lead.", Kolom: `lead_id label_id created_by created_at`},
	{Nama: "lead_sources", Kelompok: "crm", Ket: "Sumber lead.", Kolom: `id nama keterangan is_aktif created_at updated_at url program_id jenis`},
	{Nama: "lead_source_patterns", Kelompok: "crm", Ket: "Teks pemicu untuk mengenali sumber lead.", Kolom: `id source_id teks teks_normal created_at`},
	{Nama: "lead_source_meta_campaigns", Kelompok: "crm", Ket: "Kampanye Meta yang dipetakan ke sumber lead.", Kolom: `campaign_id lead_source_id created_at`},
	{Nama: "lead_registrations", Kelompok: "crm", Ket: "Isian form pendaftaran.", Kolom: `id lead_id link_id payload:kontak created_at`, Tutup: map[string]string{
		"ref":        "kunci link publik tanpa login",
		"ip":         "alamat IP dan peramban pendaftar",
		"user_agent": "alamat IP dan peramban pendaftar",
	}},
	{Nama: "registration_links", Kelompok: "crm", Ket: "Link pendaftaran dan pengaturannya.", Kolom: `
		id slug judul deskripsi program_id lead_source_id mode after_submit nominal_override field_config wa_template izinkan_manual
		is_aktif created_by created_at updated_at tampil_kode_referal meta_tracking meta_pixel_extra meta_events`},
	{Nama: "registration_link_stats", Kelompok: "crm", Ket: "Klik, kiriman, dan bayar per link per hari.", Kolom: `link_id tanggal klik submit bayar`},
	{Nama: "affiliates", Kelompok: "crm", Ket: "Affiliate.", Kolom: `
		id kode tipe guru_id user_id nama no_wa:kontak email:kontak status bank_nama:rekening bank_rekening:rekening
		bank_atas_nama:rekening catatan_admin disetujui_oleh disetujui_at created_at updated_at`},
	{Nama: "affiliate_clicks", Kelompok: "crm", Ket: "Klik link affiliate per hari.", Kolom: `affiliate_id tanggal klik`},
	{Nama: "affiliate_commissions", Kelompok: "crm", Ket: "Komisi affiliate.", Kolom: `
		id affiliate_id lead_id santri_id sumber sumber_id bulan_ke basis:honor jenis nilai:honor pola maks_bulan jumlah:honor status
		siap_at dibayar_at dibayar_oleh metode_bayar ujroh_bulan catatan alasan_batal created_at updated_at`},
	{Nama: "affiliate_rules", Kelompok: "crm", Ket: "Aturan komisi. nilai: persen dalam basis poin (1000 = 10%), atau rupiah untuk flat.", Kolom: `id scope target_id jenis nilai:honor pola maks_bulan is_aktif updated_by updated_at`},
	{Nama: "affiliate_settings", Kelompok: "crm", Ket: "Pengaturan affiliate.", Kolom: `
		id masa_berlaku_hari masa_tahan_hari link_tujuan_default_id komponen_ujroh_id template_bagikan updated_by updated_at`},
	{Nama: "lead_affiliates", Kelompok: "crm", Ket: "Affiliate yang membawa sebuah lead.", Kolom: `lead_id affiliate_id sumber diklik_at dikunci_at diubah_oleh`},
	{Nama: "meta_ad_insights_daily", Kelompok: "crm", Ket: "Biaya dan hasil iklan Meta per iklan per hari.", Kolom: `
		id tanggal ad_account_id campaign_id campaign_name adset_id adset_name ad_id ad_name spend impressions reach clicks link_clicks
		messaging_started synced_at`},
	{Nama: "meta_capi_events", Kelompok: "crm", Ket: "Event yang dikirim ke Meta Conversions API dan statusnya.", Kolom: `
		id lead_id event_name event_id event_time value status attempts last_error fbtrace_id test_mode next_attempt_at sent_at created_at`},
	{Nama: "crm_settings", Kelompok: "crm", Ket: "Pengaturan CRM.", Kolom: `
		id paket_ke_kelas_kode followup_enabled followup_send_start followup_send_end followup_min_gap_seconds followup_daily_cap
		transcript_retention_days_lost payment_verified_template updated_by updated_at persona_blocked_keywords followup_only_label
		cs_wa_number:kontak payment_expiry_hours bank_manual_info:rekening rekening_bank:rekening notif_pendaftar_aktif
		notif_pendaftar_template notif_admin_aktif notif_admin_nomor:kontak notif_admin_template`, Tutup: map[string]string{
		"gowa_devices": "nama device server WhatsApp",
	}},

	// broadcast
	{Nama: "broadcasts", Kelompok: "broadcast", Ket: "Broadcast WhatsApp: isi, jadwal, status.", Kolom: `
		id judul status varian media_jenis media_nama media_mime media_ukuran filter sertakan_stop kecualikan_hari mulai_at
		jumlah_penerima dibuat_oleh dijadwalkan_oleh selesai_at created_at updated_at ai_token_id persetujuan diajukan_at disetujui_oleh
		disetujui_at ditolak_alasan rangkaian_id langkah_ke jeda_hari`, Tutup: map[string]string{
		"device_id":  "nama device server WhatsApp",
		"media_path": "lokasi berkas di server; API tidak mengirim berkas",
	}},
	{Nama: "broadcast_penerima", Kelompok: "broadcast", Ket: "Penerima broadcast dan status kirimnya.", Kolom: `
		id broadcast_id phone:kontak nama program jenis lead_id santri_id order_id urutan varian_ke isi:chat status percobaan
		wa_message_id alasan jeda_detik dicoba_at terkirim_at dibalas_at updated_at siap_at tahap_awal status_awal`, Tutup: map[string]string{
		"kunci":      "kunci teknis pengiriman",
		"request_id": "kunci teknis pengiriman",
	}},
	{Nama: "broadcast_rangkaian", Kelompok: "broadcast", Ket: "Rangkaian follow-up broadcast.", Kolom: `
		id judul berhenti_dibalas berhenti_pindah_tahap berhenti_closing dibuat_oleh ai_token_id created_at updated_at`},
	{Nama: "broadcast_optout", Kelompok: "broadcast", Ket: "Nomor yang tidak dikirimi broadcast lagi.", Kolom: `phone:kontak sumber alasan dicatat_oleh created_at`},
	{Nama: "broadcast_kontak_daftar", Kelompok: "broadcast", Ket: "Daftar kontak impor.", Kolom: `id nama dibuat_oleh created_at updated_at`},
	{Nama: "broadcast_kontak", Kelompok: "broadcast", Ket: "Isi daftar kontak impor.", Kolom: `id daftar_id phone:kontak nama program created_at`},
	{Nama: "broadcast_pengaturan", Kelompok: "broadcast", Ket: "Pengaturan kirim broadcast.", Kolom: `
		id jeda_min_detik jeda_max_detik batas_harian jam_mulai jam_selesai teks_stop updated_by updated_at`},

	// keuangan
	{Nama: "tagihan", Kelompok: "keuangan", Ket: "Tagihan SPP. status: belum_bayar, lunas, batal.", Kolom: `
		id santri_id kelas_id pertemuan_id bulan_ke pertemuan_ke nominal tanggal_tagih jatuh_tempo status tanggal_bayar metode catatan
		dicatat_oleh fu_terakhir fu_count created_at updated_at angkatan_kelas`},
	{Nama: "tagihan_follow_up_log", Kelompok: "keuangan", Ket: "Riwayat follow-up tagihan.", Kolom: `id tagihan_id template_id template_nama message_body:chat dikirim_oleh created_at`},
	{Nama: "tagihan_nominal_override", Kelompok: "keuangan", Ket: "Tagihan yang nominalnya diubah manual.", Kolom: `tagihan_id nominal updated_by created_at updated_at`},
	{Nama: "tagihan_batal_batch", Kelompok: "keuangan", Ket: "Pembatalan tagihan massal.", Kolom: `
		id alasan filter_json jumlah total_nominal dibuat_oleh created_at dipulihkan_at dipulihkan_oleh jumlah_dipulihkan`},
	{Nama: "tagihan_batal_batch_item", Kelompok: "keuangan", Ket: "Tagihan di sebuah pembatalan massal.", Kolom: `id batch_id tagihan_id status_lama catatan_lama`},
	{Nama: "santri_billing_progress", Kelompok: "keuangan", Ket: "Hitungan pertemuan santri menuju tagihan berikutnya.", Kolom: `santri_id meeting_count last_billed_month updated_at`},
	{Nama: "santri_billing_meeting", Kelompok: "keuangan", Ket: "Pertemuan yang sudah dihitung untuk tagihan.", Kolom: `id santri_id pertemuan_id frekuensi created_at`},
	{Nama: "payments", Kelompok: "keuangan", Ket: "Pembayaran pendaftaran dari form.", Kolom: `
		id lead_id link_id produk_varian_id metode provider external_id provider_ref amount status paid_at expires_at channel jadwal_kode
		jenis_kelamin perlu_tinjau catatan_sistem created_at updated_at`, Tutup: map[string]string{
		"checkout_url": "link bayar yang bisa dibuka siapa saja",
		"bukti_path":   "lokasi berkas di server; API tidak mengirim berkas",
		"raw_webhook":  "data mentah penyedia pembayaran",
	}},
	{Nama: "ujroh_bulan", Kelompok: "keuangan", Ket: "Status kunci rekap ujroh per bulan.", Kolom: `bulan dikunci_at dikunci_oleh dibuka_at dibuka_oleh created_at`},
	{Nama: "ujroh_guru", Kelompok: "keuangan", Ket: "Rekap ujroh per guru untuk bulan yang dikunci.", Kolom: `
		id bulan guru_id guru_nama guru_status tarif:honor jumlah_pertemuan jumlah_badal total:honor dibayar_at dibayar_oleh catatan_bayar
		created_at total_komponen:honor total_kasbon:honor diterima:honor`},
	{Nama: "ujroh_guru_komponen", Kelompok: "keuangan", Ket: "Komponen ujroh per guru untuk bulan yang dikunci.", Kolom: `
		id bulan guru_id komponen_id komponen_nama jenis jumlah:honor tarif:honor total:honor catatan`},
	{Nama: "ujroh_pertemuan", Kelompok: "keuangan", Ket: "Pertemuan yang dihitung dalam ujroh bulan yang dikunci.", Kolom: `
		id bulan guru_id pertemuan_id kelas_id kelas_nama tanggal pertemuan_ke is_badal tarif:honor`},
	{Nama: "ujroh_konfirmasi", Kelompok: "keuangan", Ket: "Konfirmasi guru atas jumlah pertemuan ujroh per bulan, beserta catatannya.", Kolom: `
		id bulan guru_id dikonfirmasi_at dikonfirmasi_oleh jumlah_pertemuan catatan:honor catatan_oleh updated_at`},
	{Nama: "ujroh_komponen", Kelompok: "keuangan", Ket: "Jenis komponen ujroh.", Kolom: `id nama jenis nominal_default:honor is_aktif diubah_oleh created_at updated_at`},
	{Nama: "ujroh_komponen_bulan", Kelompok: "keuangan", Ket: "Isian komponen ujroh per guru per bulan.", Kolom: `id bulan guru_id komponen_id jumlah:honor tarif:honor catatan diubah_oleh updated_at`},
	{Nama: "ujroh_komponen_guru", Kelompok: "keuangan", Ket: "Nominal komponen khusus per guru.", Kolom: `komponen_id guru_id nominal:honor diubah_oleh updated_at`},
	{Nama: "ujroh_tarif", Kelompok: "keuangan", Ket: "Tarif ujroh per pertemuan menurut status guru.", Kolom: `status nominal:honor diubah_oleh updated_at`},
	{Nama: "ujroh_tarif_guru", Kelompok: "keuangan", Ket: "Tarif khusus per guru.", Kolom: `guru_id nominal:honor diubah_oleh updated_at`},
	{Nama: "kasbon", Kelompok: "keuangan", Ket: "Kasbon guru.", Kolom: `
		id guru_id tanggal nominal:honor cicilan:honor mulai_bulan keterangan dibuat_oleh created_at dibatalkan_at dibatalkan_oleh`},
	{Nama: "kasbon_potongan", Kelompok: "keuangan", Ket: "Potongan kasbon per bulan.", Kolom: `id bulan kasbon_id guru_id nominal:honor`},

	// produk
	{Nama: "produk", Kelompok: "produk", Ket: "Produk dan harganya.", Kolom: `id nama kategori track_stok is_aktif created_at updated_at minimum_stock harga`},
	{Nama: "produk_batch", Kelompok: "produk", Ket: "Batch produk atau program.", Kolom: `id produk_id nama tanggal_mulai tanggal_selesai is_aktif created_at updated_at`},
	{Nama: "produk_varian", Kelompok: "produk", Ket: "Varian harga produk.", Kolom: `id produk_id nama harga paket_kode urutan is_aktif created_at updated_at`},
	{Nama: "mahasantri_produk", Kelompok: "produk", Ket: "Produk yang dimiliki santri.", Kolom: `
		id santri_id produk_id produk_batch_id tanggal status catatan dicatat_oleh dibatalkan_at dibatalkan_oleh created_at updated_at qty`},
	{Nama: "product_orders", Kelompok: "produk", Ket: "Pesanan produk dan peserta program.", Kolom: `
		id order_no tanggal nama_pembeli no_wa:kontak sumber status catatan dicatat_oleh dibatalkan_at dibatalkan_oleh created_at
		updated_at lead_id`},
	{Nama: "product_order_items", Kelompok: "produk", Ket: "Isi pesanan.", Kolom: `id order_id produk_id produk_batch_id qty created_at harga_satuan`},
	{Nama: "stok_mutasi", Kelompok: "produk", Ket: "Keluar masuk stok.", Kolom: `
		id produk_id produk_batch_id tipe qty referensi_type referensi_id catatan dicatat_oleh created_at`},
	{Nama: "stok_opname", Kelompok: "produk", Ket: "Hasil hitung stok fisik.", Kolom: `
		id produk_id produk_batch_id stok_sistem stok_fisik selisih catatan dicatat_oleh created_at`},
	{Nama: "lead_programs", Kelompok: "produk", Ket: "Program yang dipasarkan. jenis: reguler (menjadi santri) atau program (program pendek).", Kolom: `
		id nama jenis produk_id produk_batch_id keterangan is_aktif created_at updated_at kapasitas_kelas`},
	{Nama: "program_kelas", Kelompok: "produk", Ket: "Kelas program pendek.", Kolom: `id program_id jenis_kelamin urutan pengajar created_at`, Tutup: map[string]string{
		"zoom_url": "kunci masuk ruang Zoom",
	}},
	{Nama: "program_peserta_kelas", Kelompok: "produk", Ket: "Pembagian kelas peserta program pendek.", Kolom: `program_id order_id jenis_kelamin kelas_id cara updated_at`},
	{Nama: "program_sesi", Kelompok: "produk", Ket: "Sesi program pendek.", Kolom: `id program_id produk_batch_id ke judul tanggal jam_mulai created_at`, Tutup: map[string]string{
		"token": "kunci link publik tanpa login",
	}},
	{Nama: "program_kehadiran", Kelompok: "produk", Ket: "Kehadiran peserta program per sesi.", Kolom: `id sesi_id order_id cara created_at`},
	{Nama: "program_ijazah", Kelompok: "produk", Ket: "Kelulusan dan data ijazah peserta program.", Kolom: `
		order_id program_id status nama_lengkap jenis_kelamin nama_ayah:kontak nama_arab alasan_perbaikan lulus_oleh lulus_at diisi_at
		disetujui_oleh disetujui_at updated_at sumber`, Tutup: map[string]string{
		"token":     "kunci link publik tanpa login",
		"foto_path": "lokasi berkas di server; API tidak mengirim berkas",
	}},
	{Nama: "program_ijazah_guru", Kelompok: "produk", Ket: "Guru dan syaikh yang tercantum di ijazah.", Kolom: `program_id produk_batch_id jenis nama nama_arab tanggal diubah_oleh updated_at nama_syaikh`, Tutup: map[string]string{
		"foto_path":        "lokasi berkas di server; API tidak mengirim berkas",
		"ttd_path":         "lokasi berkas di server; API tidak mengirim berkas",
		"foto_syaikh_path": "lokasi berkas di server; API tidak mengirim berkas",
	}},
	{Nama: "program_ijazah_kecuali", Kelompok: "produk", Ket: "Peserta yang tanda lulusnya dibatalkan.", Kolom: `order_id program_id dibatalkan_oleh dibatalkan_at`},
}

var APITabelTutup = map[string]string{
	"ai_audit_log":              "riwayat pemakaian AI",
	"ai_tokens":                 "kunci akses AI",
	"oauth_authorization_codes": "kunci akses AI",
	"oauth_clients":             "kunci akses AI",
	"oauth_tokens":              "kunci akses AI",
	"api_kunci":                 "kunci API ini sendiri",
	"api_perubahan":             "dibaca lewat /api/v1/perubahan",
	"api_webhook":               "pengaturan API ini sendiri",
	"api_pemakaian":             "pemakaian API ini sendiri",
	"affiliate_invites":         "kunci undangan affiliate",
	"password_resets":           "kunci ganti password",
	"sessions":                  "sesi login",
	"goose_db_version":          "catatan migrasi database",
	"broadcast_nomor_tes":       "nomor pribadi staf untuk tes",
	"lead_web_signals":          "jejak peramban pendaftar, khusus untuk Meta",
	"meta_ads_sync_runs":        "log teknis sinkron iklan",
	"notifications":             "pemberitahuan pribadi di dashboard; kejadiannya ada di sumber lain",
	"tasbih_badge_user":         "catatan ibadah pribadi",
	"tasbih_dzikir":             "catatan ibadah pribadi",
	"tasbih_paket":              "catatan ibadah pribadi",
	"tasbih_paket_item":         "catatan ibadah pribadi",
	"tasbih_pengaturan":         "catatan ibadah pribadi",
	"tasbih_sesi":               "catatan ibadah pribadi",
	"tasbih_target_user":        "catatan ibadah pribadi",
}
