/**
 * Shared frontend types.
 *
 * Must stay in sync with Go backend `app/models/dto.go` UserResponse.
 */

export interface User {
	id: number;
	email: string;
	name: string;
	avatar: string;
	role: string;
	email_verified: boolean;
}

/**
 * Common flash message shape from Inertia.
 * Backend sets via `s.store.Flash(c, "error", ...)` and `inertiaService.Render`
 * merges into `props.flash` automatically.
 */
export interface GuruKelas {
	id: number;
	level_label?: string;
	guru_id?: number;
	guru_nama: string;
	nama_kelas: string;
	level: string;
	tipe: string;
	frekuensi: string;
	jadwal: string;
	jenis_kelamin: string;
	kapasitas: number;
	jumlah_santri: number;
	pertemuan_terakhir?: string;
	tanggal_terakhir?: string;
	materi_terakhir?: string;
	materi_individual?: boolean;
}

export interface SantriGuru {
	id: number;
	id_mahasantri: string;
	nama: string;
	level?: string;
	usia?: number;
	domisili: string;
	no_wa: string;
	tanggal_mulai: string;
	persen_hadir: number;
	total_hadir: number;
	total_izin: number;
	total_sakit: number;
	total_alpa: number;
	total_telat: number;
	tanggal_hadir_terakhir: string;
	batas_materi_terakhir: string;
}

export interface PertemuanGuru {
	id: number;
	kelas_id: number;
	pertemuan_ke: number;
	pertemuan_level_ke?: number;
	level_nama?: string;
	tanggal: string;
	jam_mulai: string;
	jam_selesai: string;
	materi: string;
	catatan: string;
	batas_materi: string;
	is_reschedule: boolean;
	jadwal_semula: string;
	alasan_reschedule: string;
	is_badal: boolean;
	guru_pengganti_id?: number;
	alasan_badal: string;
	status: string;
	is_susulan?: boolean;
	alasan_susulan?: string;
}

export interface JadwalDibatalkan {
	id: number;
	tanggal: string;
	jam_mulai: string;
	alasan_batal: string;
	dibatalkan_oleh: string;
	dibatalkan_oleh_role: string;
	dibatalkan_pada: string;
}

export interface RiwayatMengajarItem {
	id: number;
	kelas_id: number;
	kelas_nama: string;
	guru_nama: string;
	pertemuan_ke: number;
	pertemuan_level_ke: number;
	level_nama: string;
	tanggal: string;
	jam_mulai: string;
	jam_selesai: string;
	materi: string;
	catatan: string;
	is_reschedule: boolean;
	jadwal_semula: string;
	alasan_reschedule: string;
	is_badal: boolean;
	guru_pengganti_id?: number;
	alasan_badal: string;
	status: string;
}

export interface RiwayatMengajarSummary {
	total_dimulai: number;
	selesai: number;
	belum_selesai: number;
	kelas_diajar: number;
}

export interface AbsensiGuru {
	id: number;
	pertemuan_id: number;
	santri_id: number;
	santri_nama: string;
	status: string;
	catatan: string;
}

export interface JadwalPertemuanGuru {
	id: number;
	kelas_id: number;
	kelas_nama: string;
	guru_utama_id?: number;
	guru_utama_nama: string;
	tanggal: string;
	jam_mulai: string;
	catatan: string;
	is_reschedule: boolean;
	jadwal_semula: string;
	alasan_reschedule: string;
	guru_pengganti_id?: number;
	guru_pengganti_nama: string;
	alasan_badal: string;
	jadwal_kelas_berubah?: boolean;
	is_susulan?: boolean;
	alasan_susulan?: string;
	status: string;
	pertemuan_id?: number;
	can_manage: boolean;
	can_start: boolean;
	can_susulan?: boolean;
	/** Tanggal pertemuan yang sudah memenuhi jadwal ini di luar tombol Mulai-nya. */
	terlaksana_tanggal?: string;
}

export interface GuruDashboard {
	total_kelas: number;
	total_santri: number;
	santri_aktif: number;
	total_pertemuan: number;
	jadwal_hari_ini: GuruKelas[];
	kelas_belum_absen: GuruKelas[];
}

export interface GuruDirectory {
	id: number;
	nama: string;
	gelar: string;
	jenis_kelamin: string;
	status: string;
	no_wa: string;
	email: string;
	tanggal_gabung: string;
	foto: string;
	is_aktif: boolean;
	user_id?: number;
	linked_user_name: string;
	linked_user_email: string;
	total_kelas: number;
	total_santri: number;
}

export interface GuruBahasa {
	bahasa: string;
	tingkat: "aktif" | "pasif";
}

export interface GuruProfil {
	tempat_lahir: string;
	tanggal_lahir: string;
	status_nikah: string;
	domisili: string;
	ringkasan: string;
	pengalaman_mengajar: string;
	riwayat_pendidikan: string;
	sanad: string;
	/** Jumlah juz; bila hafalan_juz_daftar kosong, angka lama yang belum dirinci. */
	hafalan_juz: number | null;
	/** Nomor juz (1-30) yang sudah dihafal. */
	hafalan_juz_daftar?: number[];
	bahasa: GuruBahasa[];
	/** Field tambahan bebas per guru (mis. Prestasi), urut sesuai tampilan. */
	field_tambahan?: GuruFieldTambahan[];
	sumber?: string;
	updated_at?: string;
}

export interface GuruFieldTambahan {
	label: string;
	isi: string;
}

export interface GuruDokumen {
	id: number;
	jenis: string;
	nama_file: string;
	mime: string;
	ukuran: number;
	keterangan: string;
	uploader: string;
	created_at: string;
}

export interface LinkableUser {
	id: number;
	name: string;
	email: string;
	role: string;
}

export interface GuruRingkas {
	id: number;
	nama: string;
	no_wa: string;
}

export interface KoordinatorDashboard {
	tanggal: string;
	total_guru: number;
	guru_tetap: number;
	guru_part_time: number;
	total_kelas: number;
	total_santri: number;
	tindak_lanjut: DashboardTindakLanjut[];
	todo: DashboardTodo[];
	agenda: DashboardAgenda[];
	tsi_bulan: string;
	tsi_belum_final: number;
}

export interface DashboardTindakLanjut {
	id: number;
	kunjungan_id: number;
	jenis: string;
	catatan: string;
	guru_nama: string;
	target_tanggal: string;
	terlambat: boolean;
}

export interface DashboardTodo {
	id: number;
	judul: string;
	deadline: string;
	pic: string;
	status: string;
	terlambat: boolean;
}

export interface DashboardAgenda {
	jenis: "pembinaan" | "rapat" | "kunjungan";
	id: number;
	tanggal: string;
	jam: string;
	judul: string;
	href: string;
}

export interface Kompetensi {
	hafalan_quran: number;
	hafalan_tuhfah: number;
	hafalan_jazariy: number;
	hafalan_khaqaniy: number;
	hafalan_syakhawiy: number;
	sanad_qiroah: number;
	bahasa_arab_pasif: number;
	bahasa_arab_aktif: number;
}

export interface Riayah {
	id: number;
	target_type: string;
	target_id: number;
	target_nama?: string;
	catatan: string;
	penulis_nama: string;
	created_at: string;
}

export type Kehadiran = "hadir" | "izin" | "sakit" | "alfa";

export interface AbsenRow {
	guru_id: number;
	nama: string;
	status: string;
	hadir: boolean;
	/** Kosong bila absensi guru ini belum pernah diisi. */
	kehadiran: Kehadiran | "";
	jam_masuk: string;
	keterangan: string;
	alasan: string;
}

export interface AnalisisKehadiranSesi {
	id: number;
	tanggal: string;
	judul: string;
}

export interface AnalisisKehadiranGuru {
	guru_id: number;
	nama: string;
	no_wa: string;
	alfa_beruntun: number;
	level: "merah" | "oranye" | "";
	/** Sejajar dengan AnalisisKehadiran.sesi (terbaru dulu); "" = tidak ada catatan absen. */
	riwayat: (Kehadiran | "")[];
	hadir_terakhir: number;
	dicatat_terakhir: number;
	terakhir_hadir: string;
}

export interface AnalisisKehadiran {
	ambang_alfa: number;
	ambang_waspada: number;
	sesi: AnalisisKehadiranSesi[];
	guru: AnalisisKehadiranGuru[];
	merah: number;
	waspada: number;
	persen_hadir: number | null;
}

export type FilterAlfa = "merah" | "waspada" | "semua";

export interface RingkasanAlfaBeruntun {
	ambang_alfa: number;
	pembinaan_merah: number;
	pembinaan_waspada: number;
	rapat_merah: number;
	rapat_waspada: number;
}

export interface Pembinaan {
	id: number;
	tanggal: string;
	bulan: string;
	pekan_ke: number;
	topik: string;
	keterangan: string;
	status: string;
}

export interface Rapat {
	id: number;
	tanggal: string;
	judul: string;
	catatan: string;
	status: string;
}

export interface KunjunganNilaiAspek {
	kode: string;
	label: string;
	nilai: number;
	predikat: string;
}

export type KunjunganStatusKirim = "draft" | "terkirim" | "dibaca" | "ditanggapi";

export interface TindakLanjut {
	id: number;
	kunjungan_id: number;
	jenis: "apresiasi" | "monitoring" | "koordinasi" | "coaching" | "pembinaan";
	jenis_label: string;
	internal: boolean;
	catatan: string;
	target_tanggal: string;
	status: "terbuka" | "selesai";
	selesai_at: string;
	terlambat: boolean;
	kunjungan_berikutnya_id?: number;
	guru_id?: number;
	guru_nama?: string;
	kelas_nama?: string;
	kunjungan_tanggal?: string;
}

export interface Kunjungan {
	id: number;
	guru_id: number;
	guru_nama: string;
	kelas_id?: number;
	kelas_nama: string;
	target_mulai: string;
	target_selesai: string;
	tanggal: string;
	jam: string;
	status: string;
	catatan: string;
	nilai_kedisiplinan: number;
	nilai_materi: number;
	nilai_metode: number;
	nilai_interaksi: number;
	aspek: KunjunganNilaiAspek[];
	nilai_lengkap: boolean;
	nilai_rata_rata: number;
	predikat: string;
	status_kirim: KunjunganStatusKirim;
	dikirim_at: string;
	dibaca_at: string;
	tanggapan_guru: string;
	tanggapan_at: string;
	wa_link: string;
	tindak_lanjut: TindakLanjut[];
}

export interface KunjunganRekapGuru {
	guru_id: number;
	guru_nama: string;
	jumlah_kunjungan: number;
	tanggal_terakhir: string;
	nilai_terakhir: number;
	predikat_terakhir: string;
	nilai_sebelumnya: number;
	tren: "naik" | "turun" | "tetap" | "";
	rata_rata_aspek: { kode: string; label: string; rata_rata: number }[];
	tindak_lanjut_terbuka: number;
}

export interface KunjunganDashboard {
	kunjungan: Kunjungan[];
	rekap: KunjunganRekapGuru[];
	tindak_lanjut_terbuka: TindakLanjut[];
	belum_ditanggapi: Kunjungan[];
}

export interface Kalam {
	id: number;
	tanggal: string;
	topik: string;
	kitab: string;
	keterangan: string;
	total_share: number;
}

export interface KalamShareRow {
	guru_id: number;
	nama: string;
	sudah_share: boolean;
}

export interface WaTemplate {
	id: number;
	nama: string;
	target_type: string;
	body: string;
	is_aktif: boolean;
}

export interface TilawahStatus {
	sudah_hari_ini: boolean;
	bulan_ini: number;
	tanggal: string[];
}

export interface KelasSimple {
	id: number;
	nama_kelas: string;
	guru_id: number; // 0 = belum ada guru
}

export interface MonitoringKelasSummary {
	total: number;
	belum_mulai: number;
	berlangsung: number;
	selesai: number;
	dibatalkan: number;
	perlu_tindakan: number;
	total_jadwal: number;
	dinilai: number;
	terlaksana: number;
	terlaksana_sesuai_jadwal: number;
	reschedule: number;
	badal: number;
	tidak_terlaksana: number;
	belum_final: number;
	jadwal_dibatalkan: number;
	kelas_berhenti: number;
	keterlaksanaan_jadwal: number;
	ketepatan_jadwal: number;
}

export interface MonitoringKelasAttendance {
	santri_id: number;
	santri_nama: string;
	id_mahasantri: string;
	attendance_status: string;
	attendance_note: string;
	batas_materi: string;
}

export interface MonitoringKelasNote {
	id: number;
	note: string;
	author_name: string;
	created_at: string;
}

export interface MonitoringKelasActivity {
	id: number;
	action: string;
	details: string;
	actor_name: string;
	created_at: string;
}

export interface MonitoringKelasItem {
	schedule_id: number;
	tanpa_jadwal: boolean;
	is_tambahan: boolean;
	kelas_id: number;
	nama_kelas: string;
	angkatan: string;
	level: string;
	frekuensi: string;
	jadwal_kelas: string;
	materi_individual: boolean;
	tanggal: string;
	jam_mulai: string;
	schedule_note: string;
	status: "belum_mulai" | "berlangsung" | "selesai" | "dibatalkan" | "terlambat" | "tidak_terlaksana" | "kelas_berhenti";
	schedule_status: string;
	jatuh_tempo: boolean;
	kpi_status: "terlaksana" | "tidak_terlaksana" | "belum_final" | "dibatalkan" | "akan_datang" | "di_luar_kpi";
	is_reschedule: boolean;
	jadwal_semula: string;
	alasan_reschedule: string;
	/** Tanggal pelaksanaan bila berbeda dari tanggal jadwal tanpa reschedule tercatat. */
	terlaksana_tanggal: string;
	guru_utama_id?: number;
	guru_utama_nama: string;
	guru_pengganti_id?: number;
	guru_pengganti_nama: string;
	alasan_badal: string;
	alasan_batal?: string;
	is_susulan?: boolean;
	alasan_susulan?: string;
	assigned_user_id?: number;
	pertemuan_id?: number;
	actual_start_time: string;
	actual_end_time: string;
	teacher_checked_in_at: string;
	teacher_attendance: "belum_hadir" | "hadir" | "terlambat" | "tidak_berlaku";
	student_attendance: "belum_tersedia" | "belum_lengkap" | "lengkap" | "tidak_berlaku";
	active_student_count: number;
	attendance_count: number;
	materi: string;
	meeting_note: string;
	needs_action: boolean;
	attendance: MonitoringKelasAttendance[];
	notes: MonitoringKelasNote[];
	activities: MonitoringKelasActivity[];
}

export interface MonitoringKelasData {
	summary: MonitoringKelasSummary;
	items: MonitoringKelasItem[];
	dipindah: MonitoringKelasDipindah[];
}

export interface MonitoringKelasDipindah {
	schedule_id: number;
	kelas_id: number;
	nama_kelas: string;
	jadwal_semula: string;
	tanggal_semula: string;
	jam_semula: string;
	tanggal_baru: string;
	jam_baru: string;
	alasan_reschedule: string;
	schedule_status: string;
	guru_utama_id?: number;
	guru_utama_nama: string;
	guru_pengganti_id?: number;
	guru_pengganti_nama: string;
}

export interface MonitoringKelasFilters {
	StartDate: string;
	EndDate: string;
	GuruID: number;
	KelasID: number;
	Status: string;
}

export interface AppNotification {
	id: number;
	type: string;
	title: string;
	message: string;
	action_url: string;
	read: boolean;
	created_at: string;
}

export interface TsiKriteriaNilai {
	kriteria_id: number;
	kategori: string;
	bobot: number;
	urutan: number;
	sumber: string;
	kode: string;
	nama: string;
	nilai: number | null;
	auto_nilai: number | null;
	raw_display: string;
	is_override: boolean;
	alasan_override: string;
	catatan: string;
}

export interface TsiKategoriSkor {
	kategori: string;
	bobot: number;
	rata_rata: number | null;
	skor: number;
	terisi: number;
	total: number;
}

export interface TsiPenilaian {
	periode_id: number;
	guru_id: number;
	guru_nama: string;
	bulan: string;
	status: string;
	kriteria: TsiKriteriaNilai[];
	kategori: TsiKategoriSkor[];
	total: number;
	predikat: string;
}

export interface Todo {
	id: number;
	judul: string;
	teknis: string;
	kebutuhan: string;
	deadline: string;
	pic: string;
	status: string;
	recurring: string;
	link_pendukung: string;
	catatan: string;
}

export interface TsiRekapRow {
	guru_id: number;
	guru_nama: string;
	guru_status: string;
	bulan: string;
	status: string;
	kompetensi: number;
	kepuasan: number;
	kedisiplinan: number;
	kontribusi: number;
	total: number;
	predikat: string;
}

export interface Riayah {
	id: number;
	target_type: string;
	target_id: number;
	target_nama: string;
	catatan: string;
	penulis_nama: string;
	created_at: string;
}

export interface Flash {
	error?: string;
	success?: string;
	warning?: string;
	info?: string;
}

export interface Tagihan {
	id: number;
	santri_id: number;
	santri_nama: string;
	id_mahasantri: string;
	no_wa: string;
	kelas_id?: number;
	kelas_nama: string;
	guru_nama: string;
	angkatan: string;
	angkatan_kelas: string;
	frekuensi: string;
	bulan_ke: number;
	pertemuan_ke: number;
	nominal: number;
	nominal_override: boolean;
	tanggal_tagih: string;
	jatuh_tempo: string;
	status: string;
	tanggal_bayar: string;
	metode: string;
	catatan: string;
	fu_terakhir: string;
	fu_count: number;
	// Status santri, bukan status tagihan.
	santri_status: string;
	santri_status_alasan: string;
	santri_cuti_mulai: string;
	santri_cuti_selesai: string;
}

export interface KeuanganBulan {
	bulan: string;
	label: string;
	kas_masuk_spp: number;
	jumlah_bayar_spp: number;
	kas_masuk_produk: number;
	kas_masuk: number;
	kas_keluar: number;
	jumlah_ujroh_dibayar: number;
	kas_bersih: number;
	terbit_jumlah: number;
	terbit_nominal: number;
	terbit_lunas_nominal: number;
	kolektibilitas: number;
}

export interface KeuanganPiutangGroup {
	label: string;
	href: string;
	jumlah_santri: number;
	jumlah_tagihan: number;
	nominal: number;
}

export interface KeuanganDashboard {
	bulan: string;
	bulan_label: string;
	bulan_sebelum: string;
	bulan_berikut: string;
	hari_ini: string;
	sekarang: KeuanganBulan;
	sebelumnya: KeuanganBulan;
	tren: KeuanganBulan[];
	aging: { key: string; label: string; jumlah: number; nominal: number }[];
	total_piutang: number;
	jumlah_piutang: number;
	jumlah_terlambat: number;
	prioritas: (Tagihan & { hari_telat: number })[];
	piutang_kelas: KeuanganPiutangGroup[];
	piutang_angkatan: KeuanganPiutangGroup[];
	ujroh: {
		bulan: string;
		terkunci: boolean;
		total_ujroh: number;
		total_dibayar: number;
		total_belum: number;
		jumlah_guru: number;
		guru_dibayar: number;
		kewajiban_terkunci: number;
		kewajiban_terkunci_guru: number;
		estimasi_berjalan: number;
	};
	produk: { jumlah_order: number; jumlah_qty: number; omzet: number };
}

export interface TagihanBatalBatch {
	id: number;
	alasan: string;
	filter_ringkas: string;
	jumlah: number;
	total_nominal: number;
	dibuat_oleh_nama: string;
	created_at: string;
	dipulihkan_at: string;
	dipulihkan_oleh_nama: string;
	jumlah_dipulihkan: number;
}

export interface TagihanFollowUpLog {
	id: number;
	template_id?: number;
	template_nama: string;
	message_body: string;
	petugas_nama: string;
	created_at: string;
}

export interface RingkasanKeuangan {
	total_tagihan: number;
	nominal_tagihan: number;
	total_lunas: number;
	nominal_lunas: number;
	total_belum_bayar: number;
	nominal_belum_bayar: number;
	total_terlambat: number;
	kolektibilitas: number;
}

// Riayah santri
export type RiayahPenandaKode = "kehadiran" | "kontak" | "progres";
export type RiayahPenandaLevel = "merah" | "oranye" | "kuning";

export interface RiayahPenanda {
	kode: RiayahPenandaKode;
	level: RiayahPenandaLevel;
	alasan: string;
	/** "admin_kelas" = ditangani Admin Kelas (info bagi guru); kosong = tugas guru. */
	penanggung?: "admin_kelas";
}

/** Status tindak lanjut santri yang alpa berturut-turut (tugas Admin Kelas). */
export interface RiayahTindakLanjutAlpa {
	status: "perlu" | "selesai";
	alpa_beruntun: number;
	alpa_terakhir: string;
	/** Status 5 pertemuan terakhir, terbaru dulu. */
	absen_terakhir: string[];
	kontak_tanggal: string;
	kontak_media: string;
	kontak_oleh: string;
	kontak_jenis: string;
	kontak_catatan: string;
}

export interface RiayahSantriItem {
	id: number;
	nama: string;
	id_mahasantri: string;
	no_wa: string;
	kelas_id: number;
	nama_kelas: string;
	level: string;
	jadwal: string;
	guru_id: number;
	guru_nama: string;
	persen_hadir_30: number | null;
	total_pertemuan_30: number;
	batas_materi_terakhir: string;
	kontak_terakhir: string;
	kontak_guru_terakhir: string;
	guru_belum_disapa: boolean;
	guru_belum_pernah_disapa: boolean;
	guru_rapor_terkirim: boolean;
	rapor_terkirim: boolean;
	penanda: RiayahPenanda[];
	tindak_lanjut_alpa: RiayahTindakLanjutAlpa | null;
}

export interface RiayahGuruMonitoring {
	guru_id: number;
	guru_nama: string;
	total_santri: number;
	perlu_perhatian: number;
	belum_disapa: number;
	belum_pernah_disapa: number;
	coverage_riayah: number;
	rapor_belum: number;
	aktivitas_terakhir: string;
}

export interface RiayahRingkasan {
	total_santri: number;
	perlu_perhatian: number;
	kehadiran: number;
	kontak: number;
	progres: number;
	alpa_perlu_dihubungi: number;
	rapor_periode: string;
	rapor_terkirim: number;
	kontak_tercakup: number;
	cakupan_kontak_persen: number;
	cakupan_kontak_hari: number;
}

export interface RiayahTimelineItem {
	jenis: "pertemuan" | "catatan" | "kontak";
	id: number;
	tanggal: string;
	waktu: string;
	judul: string;
	status?: string;
	isi?: string;
	materi?: string;
	batas_materi?: string;
	media?: string;
	penulis?: string;
	bisa_hapus: boolean;
}

export interface RiayahRekapKehadiran {
	total: number;
	hadir: number;
	telat: number;
	izin: number;
	sakit: number;
	alpa: number;
}

export interface RiayahSantriProfil {
	santri: RiayahSantriItem;
	domisili: string;
	usia: number | null;
	mulai_belajar: string;
	rekap: RiayahRekapKehadiran;
	timeline: RiayahTimelineItem[];
	rapor_opt_out: boolean;
	pengingat_opt_out: boolean;
}

export interface RiayahWATemplate {
	nama: string;
	body: string;
}

export interface RiayahRapor {
	periode: string;
	periode_opsi: string[];
	santri: RiayahSantriItem;
	rekap: RiayahRekapKehadiran;
	batas_awal: string;
	batas_akhir: string;
	pertemuan: RiayahTimelineItem[];
	terkirim_pada: string[];
	pesan_minimal: number;
}

// Dashboard guru
export type GuruSlotStatus = "belum" | "berlangsung" | "selesai" | "dibadalkan";

export interface GuruSlotKelas {
	kelas_id: number;
	nama_kelas: string;
	level: string;
	tanggal: string;
	jam: string;
	jumlah_santri: number;
	sumber: "rutin" | "jadwal";
	jadwal_id: number;
	jadwal_status: string;
	status: GuruSlotStatus;
	pertemuan_id: number;
	keterangan: string;
	sebagai_badal: boolean;
}

export interface GuruKinerja {
	tilawah_streak: number;
	tilawah_bulan_ini: number;
	sudah_tilawah: boolean;
	tsi_bulan: string;
	tsi_total: number | null;
	tsi_predikat: string;
	pembinaan_hadir: number;
	pembinaan_total: number;
	rapat_hadir: number;
}

export interface GuruBeranda {
	tanggal: string;
	hari_ini: GuruSlotKelas[];
	tertunda: GuruSlotKelas[];
	jadwal_tak_terbaca: { kelas_id: number; nama_kelas: string; jadwal: string }[];
	kinerja: GuruKinerja | null;
	agenda: { jenis: "pembinaan" | "rapat" | "kalam"; tanggal: string; judul: string }[];
}

// --- Ujroh Guru (Keuangan) ---

export interface UjrohPertemuan {
	pertemuan_id: number;
	kelas_id: number;
	kelas_nama: string;
	tanggal: string;
	pertemuan_ke: number;
	is_badal: boolean;
	tarif: number;
}

export interface UjrohGuru {
	guru_id: number;
	guru_nama: string;
	guru_status: string;
	tarif: number;
	tarif_khusus: boolean;
	jumlah_pertemuan: number;
	jumlah_badal: number;
	total: number;
	dibayar: boolean;
	dibayar_at: string;
	dibayar_oleh: string;
	catatan_bayar: string;
	selisih: boolean;
	live_jumlah: number;
	live_total: number;
	pertemuan: UjrohPertemuan[];
	// total = pokok dari pertemuan; diterima = total + total_komponen - total_kasbon.
	total_komponen: number;
	total_kasbon: number;
	diterima: number;
	komponen: UjrohKomponenLine[];
	kasbon: UjrohKasbonLine[];
	// Konfirmasi guru atas jumlah pertemuan; dikonfirmasi_jumlah = jumlah saat dikonfirmasi.
	dikonfirmasi: boolean;
	dikonfirmasi_at: string;
	dikonfirmasi_oleh: string;
	dikonfirmasi_jumlah: number;
	catatan: string;
}

export interface UjrohKomponenLine {
	komponen_id: number;
	komponen_nama: string;
	jenis: "tetap" | "insidental" | string;
	jumlah: number;
	tarif: number;
	total: number;
	catatan: string;
	diubah_bulan: boolean;
	nominal_tetap: number;
}

export interface UjrohKasbonLine {
	kasbon_id: number;
	tanggal: string;
	keterangan: string;
	total_kasbon: number;
	sisa_sebelum: number;
	potongan: number;
	sisa_setelah: number;
}

export interface UjrohKomponen {
	id: number;
	nama: string;
	jenis: "tetap" | "insidental" | string;
	nominal_default: number;
	is_aktif: boolean;
	penerima: Record<string, number>;
}

export interface Kasbon {
	id: number;
	guru_id: number;
	guru_nama: string;
	tanggal: string;
	nominal: number;
	cicilan: number;
	mulai_bulan: string;
	keterangan: string;
	dibuat_oleh: string;
	terpotong: number;
	sisa: number;
	status: "berjalan" | "lunas" | "dibatalkan" | string;
}

export interface UjrohRekap {
	bulan: string;
	terkunci: boolean;
	dikunci_at: string;
	dikunci_oleh: string;
	dibuka_at: string;
	dibuka_oleh: string;
	guru: UjrohGuru[];
	// total_ujroh = jumlah diterima (bersih) seluruh guru.
	ringkasan: {
		total_ujroh: number; total_pokok: number; total_komponen: number; total_kasbon: number;
		total_dibayar: number; total_belum: number; jumlah_guru: number; jumlah_pertemuan: number;
		guru_konfirmasi: number; guru_bercatatan: number;
	};
	tanpa_guru: UjrohPertemuan[];
	berlangsung: number;
	guru_baru_selisih: UjrohGuru[];
}

export interface UjrohTarif {
	tetap: number;
	part_time: number;
}

export interface UjrohTarifGuru {
	guru_id: number;
	nama: string;
	status: string;
	is_aktif: boolean;
	tarif_khusus: number | null;
}

export interface PertemuanBelumDitutup {
	id: number;
	kelas_id: number;
	kelas_nama: string;
	guru_nama: string;
	guru_pengganti_nama: string;
	pertemuan_ke: number;
	tanggal: string;
	jam_mulai: string;
	durasi_jam: number;
	lupa: boolean;
}

export interface GuruHapusInfo {
	guru_id: number;
	nama: string;
	is_aktif: boolean;
	bisa_dihapus: boolean;
	kelas_aktif: string[];
	riwayat: { label: string; jumlah: number }[];
}

// Laporan Keuangan per periode (basis kas).
export interface LaporanKelompok {
	nama: string;
	jumlah: number;
	nominal: number;
}

export interface LaporanPembayaran {
	tagihan_id: number;
	tanggal_bayar: string;
	santri_id: number;
	id_mahasantri: string;
	santri_nama: string;
	angkatan_kelas: string;
	kelas_nama: string;
	bulan_ke: number;
	nominal: number;
	metode: string;
	catatan: string;
	dicatat_oleh: string;
}

export interface LaporanUjrohDibayar {
	bulan: string;
	guru_nama: string;
	pokok: number;
	komponen: number;
	kasbon: number;
	diterima: number;
	dibayar_at: string;
	catatan: string;
}

export interface LaporanKasbon {
	tanggal: string;
	guru_nama: string;
	nominal: number;
	keterangan: string;
}

export interface LaporanSantri {
	santri_id: number;
	id_mahasantri: string;
	nama: string;
	angkatan: string;
	angkatan_kelas: string;
	kelas_nama: string;
	status: string;
	nominal_spp: number;
	keterangan_tidak_lanjut: string;
	terbit_periode: number;
	dibayar_periode: number;
	belum_bayar: number;
	jumlah_belum_bayar: number;
	terlambat: number;
	jumlah_terlambat: number;
	pembayaran_terakhir: { tanggal: string; bulan_ke: number; nominal: number; metode: string } | null;
	catatan_infaq_lama: string;
}

export interface LaporanKeuangan {
	filter: { dari: string; sampai: string; status: string; angkatan_kelas: string };
	ringkasan: {
		pemasukan_spp: number; jumlah_bayar_spp: number; pemasukan_produk: number; jumlah_order_produk: number; total_pemasukan: number;
		pengeluaran_ujroh: number; jumlah_ujroh: number; pengeluaran_kasbon: number; jumlah_kasbon: number; total_pengeluaran: number;
		saldo: number;
	};
	spp_per_metode: LaporanKelompok[];
	spp_per_angkatan: LaporanKelompok[];
	tagihan: { jumlah: number; nominal: number; jumlah_lunas: number; nominal_lunas: number; jumlah_batal: number; persen_lunas: number };
	piutang: { belum_bayar: number; jumlah_tagihan: number; terlambat: number; jumlah_terlambat: number; jumlah_santri: number };
	pembayaran: LaporanPembayaran[];
	ujroh: LaporanUjrohDibayar[];
	kasbon: LaporanKasbon[];
	santri: LaporanSantri[];
	tidak_lanjut: LaporanSantri[];
	opsi_angkatan: string[];
}

/** Tab "Per Guru" di menu Kelas (Go: models.KelasPerGuru). */
export interface KelasPerGuruSantri {
	id: number;
	nama: string;
	status: "aktif" | "cuti";
}

export interface KelasPerGuruKelas {
	id: number;
	judul: string;
	jadwal: string;
	angkatan: string;
	jenis_kelamin: string;
	guru_nama: string;
	santri: KelasPerGuruSantri[];
}

export interface KelasPerGuruBaris {
	/** 0 = kelas aktif yang belum punya guru. */
	guru_id: number;
	nama: string;
	gelar: string;
	is_aktif: boolean;
	jumlah_kelas: number;
	jumlah_santri: number;
	jumlah_cuti: number;
	kelas: KelasPerGuruKelas[];
}

export interface KelasPerGuru {
	guru: KelasPerGuruBaris[];
	/** Kelas nonaktif yang masih berisi santri; tidak masuk hitungan guru. */
	kelas_nonaktif: KelasPerGuruKelas[];
}
