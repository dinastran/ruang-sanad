package models

// Sapa Mahasantri: sapaan otomatis Admin Kelas ke santri aktif lewat GOWA.

type SapaPengaturan struct {
	Aktif        bool   `json:"aktif"`
	KuotaHarian  int64  `json:"kuota_harian"`
	JamMulai     string `json:"jam_mulai"`
	JamSelesai   string `json:"jam_selesai"`
	JedaMinDetik int64  `json:"jeda_min_detik"`
	JedaMaxDetik int64  `json:"jeda_max_detik"`
	LewatiHari   int64  `json:"lewati_hari"`
	NamaPengirim string `json:"nama_pengirim"`
	NoUji        string `json:"no_uji"`
	UpdatedAt    string `json:"updated_at"`
	// Shared send engine for the Admin Kelas number.
	KirimAktif        bool   `json:"kirim_aktif"`
	KuotaPerJam       int64  `json:"kuota_per_jam"`
	KuotaHarianTotal  int64  `json:"kuota_harian_total"`
	KuotaHarianKeras  int64  `json:"kuota_harian_keras"`
	UjiSapa           bool   `json:"uji_sapa"`
	UjiPengingat      bool   `json:"uji_pengingat"`
	APIKeyKedaluwarsa string `json:"api_key_kedaluwarsa"`
}

type SapaTemplate struct {
	ID      int64  `json:"id"`
	Tema    string `json:"tema"`
	Nama    string `json:"nama"`
	Isi     string `json:"isi"`
	IsAktif bool   `json:"is_aktif"`
}

type SapaTemplateInput struct {
	Tema    string `json:"tema"`
	Nama    string `json:"nama"`
	Isi     string `json:"isi"`
	IsAktif bool   `json:"is_aktif"`
}

type SapaAntreanItem struct {
	ID           int64  `json:"id"`
	SantriID     int64  `json:"santri_id"`
	SantriNama   string `json:"santri_nama"`
	IDMahasantri string `json:"id_mahasantri"`
	NamaKelas    string `json:"nama_kelas"`
	Tanggal      string `json:"tanggal"`
	Urutan       int64  `json:"urutan"`
	Prioritas    string `json:"prioritas"`
	Alasan       string `json:"alasan"`
	Tema         string `json:"tema"`
	TemplateID   int64  `json:"template_id"`
	Pesan        string `json:"pesan"`
	Status       string `json:"status"`
	Percobaan    int64  `json:"percobaan"`
	LastError    string `json:"last_error"`
	Uji          bool   `json:"uji"`
	TerkirimAt   string `json:"terkirim_at"`
	Manual       bool   `json:"manual"`
}

type SapaRingkasan struct {
	Tanggal             string `json:"tanggal"`
	TerkirimHariIni     int64  `json:"terkirim_hari_ini"`
	KuotaHarian         int64  `json:"kuota_harian"`
	SantriAktif         int64  `json:"santri_aktif"`
	TersapaSiklus       int64  `json:"tersapa_siklus"`
	SiklusHari          int64  `json:"siklus_hari"`
	PerkiraanSiklusHari int64  `json:"perkiraan_siklus_hari"`
	Terkirim7Hari       int64  `json:"terkirim_7_hari"`
	Gagal7Hari          int64  `json:"gagal_7_hari"`
	Status              string `json:"status"`
	Catatan             string `json:"catatan"`
	PerangkatSiap       bool   `json:"perangkat_siap"`
	Perangkat           string `json:"perangkat"`
	PerluDibalas        int64  `json:"perlu_dibalas"`
	KotakMasukAktif     bool   `json:"kotak_masuk_aktif"`
	DrafAktif           bool   `json:"draf_aktif"`
	TindakLanjutTerbuka int64  `json:"tindak_lanjut_terbuka"`
	// K-03: cakupan kontak Admin Kelas.
	KontakTercakup      int     `json:"kontak_tercakup"`
	CakupanKontakPersen float64 `json:"cakupan_kontak_persen"`
	CakupanKontakHari   int     `json:"cakupan_kontak_hari"`
}

type SapaOptout struct {
	SantriID     int64  `json:"santri_id"`
	Nama         string `json:"nama"`
	IDMahasantri string `json:"id_mahasantri"`
	Alasan       string `json:"alasan"`
	Oleh         string `json:"oleh"`
	Tanggal      string `json:"tanggal"`
}

type SapaHalaman struct {
	Pengaturan   SapaPengaturan        `json:"pengaturan"`
	Status       AdminKelasKirimStatus `json:"status"`
	Ringkasan    SapaRingkasan         `json:"ringkasan"`
	HariIni      []SapaAntreanItem     `json:"hari_ini"`
	Besok        []SapaAntreanItem     `json:"besok"`
	TanggalBesok string                `json:"tanggal_besok"`
	Template     []SapaTemplate        `json:"template"`
	Optout       []SapaOptout          `json:"optout"`
	Variabel     []string              `json:"variabel"`
	// GuruTanpaJenisKelamin: guru aktif yang jenis kelaminnya kosong, sehingga
	// {guru} tampil tanpa Ustadz/Ustadzah.
	GuruTanpaJenisKelamin []string `json:"guru_tanpa_jenis_kelamin"`
}

type SapaPercakapan struct {
	SantriID        int64  `json:"santri_id"`
	SantriNama      string `json:"santri_nama"`
	IDMahasantri    string `json:"id_mahasantri"`
	SantriStatus    string `json:"santri_status"`
	NamaKelas       string `json:"nama_kelas"`
	Status          string `json:"status"`
	PesanTerakhir   string `json:"pesan_terakhir"`
	PesanTerakhirAt string `json:"pesan_terakhir_at"`
	MasukTerakhirAt string `json:"masuk_terakhir_at"`
	BelumDibaca     int64  `json:"belum_dibaca"`
	AdaDraf         bool   `json:"ada_draf"`
}

type SapaPesan struct {
	ID       int64  `json:"id"`
	Arah     string `json:"arah"`
	Sumber   string `json:"sumber"`
	Isi      string `json:"isi"`
	Waktu    string `json:"waktu"`
	Pengirim string `json:"pengirim"`
}

type SapaThread struct {
	SantriID     int64       `json:"santri_id"`
	SantriNama   string      `json:"santri_nama"`
	SantriStatus string      `json:"santri_status"`
	NamaKelas    string      `json:"nama_kelas"`
	Guru         string      `json:"guru"`
	Jadwal       string      `json:"jadwal"`
	LamaBelajar  string      `json:"lama_belajar"`
	Status       string      `json:"status"`
	Pesan        []SapaPesan `json:"pesan"`
	Draf         string      `json:"draf"`
	DrafError    string      `json:"draf_error"`
	DrafMenunggu bool        `json:"draf_menunggu"`
	DrafAktif    bool        `json:"draf_aktif"`
	// PR 3: latest analyses (newest first) and the learning profile.
	Analisis        []SapaAnalisis `json:"analisis"`
	Profil          *SapaProfil    `json:"profil"`
	AnalisisDiminta bool           `json:"analisis_diminta"`
	AnalisisError   string         `json:"analisis_error"`
}

// Analisis & profil (PR 3): AI guesses for Admin to review, not facts.

type SapaMasalah struct {
	Kategori  string `json:"kategori"`
	Deskripsi string `json:"deskripsi"`
	Urgensi   string `json:"urgensi"`
}

type SapaProfil struct {
	Motivasi       string `json:"motivasi"`
	WaktuNyaman    string `json:"waktu_nyaman"`
	GayaKomunikasi string `json:"gaya_komunikasi"`
	Kepuasan       string `json:"kepuasan"`
	MinatLanjutan  string `json:"minat_lanjutan"`
	RisikoBerhenti string `json:"risiko_berhenti"`
	SinyalRisiko   string `json:"sinyal_risiko"`
	Catatan        string `json:"catatan"`
	UpdatedAt      string `json:"updated_at,omitempty"`
}

type SapaAnalisis struct {
	ID                  int64         `json:"id"`
	SantriID            int64         `json:"santri_id"`
	Ringkasan           string        `json:"ringkasan"`
	Sentimen            string        `json:"sentimen"`
	Masalah             []SapaMasalah `json:"masalah"`
	Usulan              []string      `json:"usulan"`
	SaranTindakLanjut   string        `json:"saran_tindak_lanjut"`
	TindakLanjutStatus  string        `json:"tindak_lanjut_status"`
	TindakLanjutCatatan string        `json:"tindak_lanjut_catatan"`
	TindakLanjutOleh    string        `json:"tindak_lanjut_oleh"`
	TindakLanjutAt      string        `json:"tindak_lanjut_at"`
	Waktu               string        `json:"waktu"`
}

type SapaTemuan struct {
	SapaAnalisis
	SantriNama   string `json:"santri_nama"`
	IDMahasantri string `json:"id_mahasantri"`
	NamaKelas    string `json:"nama_kelas"`
}

type SapaTemuanHalaman struct {
	Items               []SapaTemuan `json:"items"`
	Halaman             int64        `json:"halaman"`
	AdaBerikut          bool         `json:"ada_berikut"`
	TindakLanjutTerbuka int64        `json:"tindak_lanjut_terbuka"`
}

// Dashboard (PR 4).

type SapaPeriodeInfo struct {
	Preset           string `json:"preset"`
	Label            string `json:"label"`
	Dari             string `json:"dari"`
	Sampai           string `json:"sampai"`
	Hari             int    `json:"hari"`
	SebelumnyaDari   string `json:"sebelumnya_dari"`
	SebelumnyaSampai string `json:"sebelumnya_sampai"`
}

// SapaKPI compares a value with the previous period. Nil = no denominator.
type SapaKPI struct {
	Kode       string   `json:"kode"`
	Label      string   `json:"label"`
	Nilai      *float64 `json:"nilai"`
	Sebelumnya *float64 `json:"sebelumnya"`
	Satuan     string   `json:"satuan"`
	NaikBaik   bool     `json:"naik_baik"`
}

type SapaRincian struct {
	Target         int64 `json:"target"`
	SantriTersapa  int64 `json:"santri_tersapa"`
	SantriMembalas int64 `json:"santri_membalas"`
	Gagal          int64 `json:"gagal"`
}

type SapaHarian struct {
	Tanggal      string `json:"tanggal"`
	Terkirim     int64  `json:"terkirim"`
	PesanMasuk   int64  `json:"pesan_masuk"`
	BalasanAdmin int64  `json:"balasan_admin"`
}

type SapaKategoriJumlah struct {
	Kategori string `json:"kategori"`
	Jumlah   int64  `json:"jumlah"`
	Tinggi   int64  `json:"tinggi"`
}

type SapaUsulanItem struct {
	Teks       string `json:"teks"`
	SantriID   int64  `json:"santri_id"`
	SantriNama string `json:"santri_nama"`
	Tanggal    string `json:"tanggal"`
}

type SapaKehadiran struct {
	Disapa       *float64 `json:"disapa"`
	BelumDisapa  *float64 `json:"belum_disapa"`
	SantriDisapa int64    `json:"santri_disapa"`
	SantriBelum  int64    `json:"santri_belum"`
}

type SapaAdminJumlah struct {
	Nama         string `json:"nama"`
	Balasan      int64  `json:"balasan"`
	TindakLanjut int64  `json:"tindak_lanjut"`
}

type SapaSekarang struct {
	PerluDibalas        int64 `json:"perlu_dibalas"`
	TindakLanjutTerbuka int64 `json:"tindak_lanjut_terbuka"`
	SantriAktif         int64 `json:"santri_aktif"`
	TersapaSiklus       int64 `json:"tersapa_siklus"`
	PerkiraanSiklusHari int64 `json:"perkiraan_siklus_hari"`
}

type SapaDashboard struct {
	Periode            SapaPeriodeInfo      `json:"periode"`
	DataPer            string               `json:"data_per"`
	KPI                []SapaKPI            `json:"kpi"`
	Rincian            SapaRincian          `json:"rincian"`
	Harian             []SapaHarian         `json:"harian"`
	Prioritas          map[string]int64     `json:"prioritas"`
	Analisis           int64                `json:"analisis"`
	Sentimen           map[string]int64     `json:"sentimen"`
	Masalah            []SapaKategoriJumlah `json:"masalah"`
	Usulan             []SapaUsulanItem     `json:"usulan"`
	JumlahUsulan       int64                `json:"jumlah_usulan"`
	TindakLanjutDibuka int64                `json:"tindak_lanjut_dibuka"`
	Kehadiran          SapaKehadiran        `json:"kehadiran"`
	Admin              []SapaAdminJumlah    `json:"admin"`
	Risiko             map[string]int64     `json:"risiko"`
	Sekarang           SapaSekarang         `json:"sekarang"`
}

// AdminKelasKirimStatus summarises the shared Admin Kelas send engine.
type AdminKelasKirimStatus struct {
	KirimAktif         bool   `json:"kirim_aktif"`
	NomorTerhubung     bool   `json:"nomor_terhubung"`
	NomorDicek         bool   `json:"nomor_dicek"`
	Catatan            string `json:"catatan"`
	TerkirimHariIni    int64  `json:"terkirim_hari_ini"`
	TerkirimJamIni     int64  `json:"terkirim_jam_ini"`
	KuotaPerJam        int64  `json:"kuota_per_jam"`
	KuotaHarianTotal   int64  `json:"kuota_harian_total"`
	KuotaHarianKeras   int64  `json:"kuota_harian_keras"`
	Gagal              int64  `json:"gagal"`
	TidakPasti         int64  `json:"tidak_pasti"`
	Antre              int64  `json:"antre"`
	KeyKedaluwarsaHari *int64 `json:"key_kedaluwarsa_hari"`
	// F-14: key expiring within 14 days, expired, or rejected by GOWA (401).
	PeringatanKey string `json:"peringatan_key"`
}

// PengingatDataKurang is a class whose reminders lack data (no Zoom link or
// no active routine schedule).
type PengingatDataKurang struct {
	KelasID     int64  `json:"kelas_id"`
	NamaKelas   string `json:"nama_kelas"`
	Alasan      string `json:"alasan"`
	SantriAktif int64  `json:"santri_aktif"`
}

type PengingatPengaturan struct {
	Mode       string `json:"mode"`
	JamSebelum int64  `json:"jam_sebelum"`
	BatasJam   int64  `json:"batas_jam"`
}

type PengingatTemplateInput struct {
	Nama    string `json:"nama"`
	Isi     string `json:"isi"`
	IsAktif bool   `json:"is_aktif"`
}

type PengingatTemplate struct {
	ID        int64  `json:"id"`
	Nama      string `json:"nama"`
	Isi       string `json:"isi"`
	IsAktif   bool   `json:"is_aktif"`
	Pratinjau string `json:"pratinjau"`
}

// PengingatRingkasan counts today's reminders (by planned send time, WIB).
type PengingatRingkasan struct {
	Tanggal     string `json:"tanggal"`
	Dijadwalkan int64  `json:"dijadwalkan"`
	Terkirim    int64  `json:"terkirim"`
	Batal       int64  `json:"batal"`
	Kedaluwarsa int64  `json:"kedaluwarsa"`
	Gagal       int64  `json:"gagal"`
}

type PengingatHalaman struct {
	Pengaturan PengingatPengaturan   `json:"pengaturan"`
	Template   []PengingatTemplate   `json:"template"`
	Variabel   []string              `json:"variabel"`
	Ringkasan  PengingatRingkasan    `json:"ringkasan"`
	DataKurang []PengingatDataKurang `json:"data_kurang"`
}

// PengingatRiwayat lists one WIB day's reminders grouped per meeting.
type PengingatRiwayat struct {
	Tanggal   string                      `json:"tanggal"`
	Jumlah    PengingatRiwayatJumlah      `json:"jumlah"`
	Pertemuan []PengingatRiwayatPertemuan `json:"pertemuan"`
	Terpotong bool                        `json:"terpotong"`
}

// PengingatRiwayatJumlah counts reminders by display status.
type PengingatRiwayatJumlah struct {
	Terkirim   int `json:"terkirim"`
	Menunggu   int `json:"menunggu"`
	Gagal      int `json:"gagal"`
	Batal      int `json:"batal"`
	LewatBatas int `json:"lewat_batas"`
}

type PengingatRiwayatPertemuan struct {
	JadwalID  int64                   `json:"jadwal_id"`
	KelasID   int64                   `json:"kelas_id"`
	NamaKelas string                  `json:"nama_kelas"`
	Tanggal   string                  `json:"tanggal"`
	Jam       string                  `json:"jam"`
	Jumlah    PengingatRiwayatJumlah  `json:"jumlah"`
	Pesan     []PengingatRiwayatPesan `json:"pesan"`
}

// PengingatRiwayatPesan is one reminder. Status: terkirim, menunggu, gagal,
// batal, lewat_batas. Waktu is the send time when sent, else the planned
// time (menunggu) or the last change (WIB, "15:04").
type PengingatRiwayatPesan struct {
	ID         int64  `json:"id"`
	SantriID   int64  `json:"santri_id"`
	SantriNama string `json:"santri_nama"`
	Status     string `json:"status"`
	Waktu      string `json:"waktu"`
	// Tanggal (WIB, YYYY-MM-DD) of Waktu; set where a list spans many days.
	Tanggal    string `json:"tanggal,omitempty"`
	Isi        string `json:"isi"`
	Keterangan string `json:"keterangan"`
	Uji        bool   `json:"uji"`
}

// RaporRiwayat lists one period's monthly reports grouped per class (the
// santri's current class).
type RaporRiwayat struct {
	Periode   string                 `json:"periode"`
	Jumlah    PengingatRiwayatJumlah `json:"jumlah"`
	Kelas     []RaporRiwayatKelas    `json:"kelas"`
	Terpotong bool                   `json:"terpotong"`
}

type RaporRiwayatKelas struct {
	KelasID   int64                   `json:"kelas_id"`
	NamaKelas string                  `json:"nama_kelas"`
	Jumlah    PengingatRiwayatJumlah  `json:"jumlah"`
	Pesan     []PengingatRiwayatPesan `json:"pesan"`
}

// RaporPengaturan: automatic monthly report settings (fase 4).
type RaporPengaturan struct {
	Mode        string `json:"mode"`
	Uji         bool   `json:"uji"`
	KuotaHarian int64  `json:"kuota_harian"`
}

// RaporRingkasan counts report rows of one period.
type RaporRingkasan struct {
	Mode string `json:"mode"`
	Uji  bool   `json:"uji"`
	// Belum: santri due a report that has not been planned yet.
	Belum       int64  `json:"belum"`
	Periode     string `json:"periode"`
	Dijadwalkan int64  `json:"dijadwalkan"`
	Terkirim    int64  `json:"terkirim"`
	Batal       int64  `json:"batal"`
	Gagal       int64  `json:"gagal"`
}

type RaporHalaman struct {
	Pengaturan RaporPengaturan     `json:"pengaturan"`
	Template   []PengingatTemplate `json:"template"`
	Variabel   []string            `json:"variabel"`
	Ringkasan  RaporRingkasan      `json:"ringkasan"`
	NoUjiAda   bool                `json:"no_uji_ada"`
}

// IzinAdmin is an izin confirmed by Admin Kelas for one santri in one
// meeting; it pre-fills the guru's close-meeting form.
type IzinAdmin struct {
	Status  string `json:"status"`
	Kutipan string `json:"kutipan"`
}

// TodoItem is one task on the Admin Kelas Todo page. ID refers to the row
// the action works on (usulan izin, santri, wa_outbox, sapa_analisis).
type TodoItem struct {
	Jenis          string `json:"jenis"`
	ID             int64  `json:"id"`
	SantriID       int64  `json:"santri_id"`
	SantriNama     string `json:"santri_nama"`
	KelasID        int64  `json:"kelas_id"`
	NamaKelas      string `json:"nama_kelas"`
	GuruNama       string `json:"guru_nama"`
	Judul          string `json:"judul"`
	Isi            string `json:"isi"`
	Sejak          string `json:"sejak"`
	UmurMenit      int64  `json:"umur_menit"`
	Href           string `json:"href"`
	Jumlah         int64  `json:"jumlah,omitempty"`
	StatusUsulan   string `json:"status_usulan,omitempty"`
	HariIni        bool   `json:"hari_ini,omitempty"`
	Ditangani      string `json:"ditangani,omitempty"`
	DitanganiSaya  bool   `json:"ditangani_saya,omitempty"`
	BisaKirimUlang bool   `json:"bisa_kirim_ulang,omitempty"`
}

type TodoBagian struct {
	Jenis string     `json:"jenis"`
	Judul string     `json:"judul"`
	Items []TodoItem `json:"items"`
}

type TodoRingkasan struct {
	Total       int            `json:"total"`
	PerJenis    map[string]int `json:"per_jenis"`
	TertuaMenit int64          `json:"tertua_menit"`
	TertuaJudul string         `json:"tertua_judul"`
	// K-03: cakupan kontak Admin Kelas (santri aktif dikontak <= 45 hari).
	KontakTercakup      int     `json:"kontak_tercakup"`
	SantriAktif         int     `json:"santri_aktif"`
	CakupanKontakPersen float64 `json:"cakupan_kontak_persen"`
	CakupanKontakHari   int     `json:"cakupan_kontak_hari"`
}

type TodoHalaman struct {
	Bagian    []TodoBagian          `json:"bagian"`
	Ringkasan TodoRingkasan         `json:"ringkasan"`
	Status    AdminKelasKirimStatus `json:"status"`
	Rapor     *RaporRingkasan       `json:"rapor"`
}
