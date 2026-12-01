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
	Pengaturan   SapaPengaturan    `json:"pengaturan"`
	Ringkasan    SapaRingkasan     `json:"ringkasan"`
	HariIni      []SapaAntreanItem `json:"hari_ini"`
	Besok        []SapaAntreanItem `json:"besok"`
	TanggalBesok string            `json:"tanggal_besok"`
	Template     []SapaTemplate    `json:"template"`
	Optout       []SapaOptout      `json:"optout"`
	Variabel     []string          `json:"variabel"`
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
}
