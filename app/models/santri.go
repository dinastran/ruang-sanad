package models

type CreateSantriRequest struct {
	KelasKode     string `json:"kelas_kode"`
	Nama          string `json:"nama"`
	JenisKelamin  string `json:"jenis_kelamin"`
	Nominal       int64  `json:"nominal"`
	TanggalDaftar string `json:"tanggal_daftar"`
	Angkatan      string `json:"angkatan"`
	Usia          int64  `json:"usia"`
	Domisili      string `json:"domisili"`
	NoWA          string `json:"no_wa"`
	Email         string `json:"email"`
	// JadwalPenawaranKode links a manually closed santri to an offered
	// schedule so the seat is counted ("" = not from a jadwal penawaran).
	JadwalPenawaranKode string `json:"jadwal_penawaran_kode"`
}

type UpdateSantriCSRequest struct {
	KelasKode     string `json:"kelas_kode"`
	Nama          string `json:"nama"`
	JenisKelamin  string `json:"jenis_kelamin"`
	Nominal       int64  `json:"nominal"`
	TanggalDaftar string `json:"tanggal_daftar"`
	Angkatan      string `json:"angkatan"`
	Usia          int64  `json:"usia"`
	Domisili      string `json:"domisili"`
	NoWA          string `json:"no_wa"`
	Email         string `json:"email"`
	// JadwalPenawaranKode: see CreateSantriRequest. "" removes the link.
	JadwalPenawaranKode string `json:"jadwal_penawaran_kode"`
	// ActorID is set by the handler (who edits), never from the body.
	ActorID int64 `json:"-"`
}

type UpdateSantriAdminKelasRequest struct {
	Fu            string `json:"fu"`
	TanggalVn     string `json:"tanggal_vn"`
	HasilVn       string `json:"hasil_vn"`
	MasukGrup     string `json:"masuk_grup"`
	MulaiBelajar  string `json:"mulai_belajar"`
	Jumlah        int64  `json:"jumlah"`
	AngkatanKelas string `json:"angkatan_kelas"`
	Level         string `json:"level"`
	Jadwal        string `json:"jadwal"`
	Guru          string `json:"guru"`
	GuruID        int64  `json:"guru_id"`
}

type CorrectSantriRegistrationRequest struct {
	Angkatan      string `json:"angkatan"`
	TanggalDaftar string `json:"tanggal_daftar"`
	Konfirmasi    bool   `json:"konfirmasi"`
}

type UpdateSantriKeuanganRequest struct {
	InfaqTerakhir         string `json:"infaq_terakhir"`
	KeteranganTidakLanjut string `json:"keterangan_tidak_lanjut"`
}

type SantriListParams struct {
	AngkatanPendaftaran string
	AngkatanKelas       string
	Level               string
	Tipe                string
	Jadwal              string
	Gender              string
	Status              string
	KelasID             int64
	Lengkap             int64 // -1 = any, 0 = belum, 1 = lengkap
	IDBermasalah        int64 // 0 = semua, 1 = ID perlu ditinjau
	Search              string
	Offset              int64
	Limit               int64
}

type SantriResponse struct {
	ID                     int64   `json:"id"`
	IDMahasantri           string  `json:"id_mahasantri"`
	IDMahasantriBermasalah bool    `json:"id_mahasantri_bermasalah"`
	IDMahasantriTerbit     bool    `json:"id_mahasantri_terbit"`
	KelasKode              string  `json:"kelas_kode"`
	Nama                   string  `json:"nama"`
	JenisKelamin           string  `json:"jenis_kelamin"`
	Nominal                int64   `json:"nominal"`
	TanggalDaftar          string  `json:"tanggal_daftar"`
	Angkatan               string  `json:"angkatan"`
	AngkatanKelas          string  `json:"angkatan_kelas"`
	Usia                   int64   `json:"usia"`
	Domisili               string  `json:"domisili"`
	NoWA                   string  `json:"no_wa"`
	Email                  string  `json:"email"`
	Fu                     string  `json:"fu"`
	TanggalVn              string  `json:"tanggal_vn"`
	HasilVn                string  `json:"hasil_vn"`
	VoiceNoteURL           string  `json:"voice_note_url"`
	KeteranganVn           string  `json:"keterangan_vn"`
	MasukGrup              string  `json:"masuk_grup"`
	MulaiBelajar           string  `json:"mulai_belajar"`
	Jumlah                 int64   `json:"jumlah"`
	Level                  string  `json:"level"`
	Jadwal                 string  `json:"jadwal"`
	Guru                   string  `json:"guru"`
	JadwalCatatan          string  `json:"jadwal_catatan"`
	InfaqTerakhir          string  `json:"infaq_terakhir"`
	KeteranganTidakLanjut  string  `json:"keterangan_tidak_lanjut"`
	Tipe                   string  `json:"tipe"`
	Frekuensi              string  `json:"frekuensi"`
	IsLengkap              bool    `json:"is_lengkap"`
	KelasID                *int64  `json:"kelas_id"`
	KelasNama              string  `json:"kelas_nama,omitempty"`
	Status                 string  `json:"status"`
	StatusAlasan           string  `json:"status_alasan"`
	CutiMulai              string  `json:"cuti_mulai"`
	CutiSelesai            string  `json:"cuti_selesai"`
	TotalHadir             int64   `json:"total_hadir"`
	TotalIzin              int64   `json:"total_izin"`
	TotalSakit             int64   `json:"total_sakit"`
	TotalAlpa              int64   `json:"total_alpa"`
	TotalTelat             int64   `json:"total_telat"`
	PersenHadir            float64 `json:"persen_hadir"`
	CreatedBy              *int64  `json:"created_by"`
	CreatedAt              string  `json:"created_at"`
	UpdatedAt              string  `json:"updated_at"`
}

type SantriListResponse struct {
	Data  []SantriResponse `json:"data"`
	Total int64            `json:"total"`
}

// UpdateSantriStatusRequest is submitted by Admin Kelas from the class detail
// page. CutiMulai/CutiSelesai (YYYY-MM-DD) are required only for status cuti.
type UpdateSantriStatusRequest struct {
	Status string `json:"status"`
	// AlasanKategori is required for status nonaktif: one of the standard
	// codes in services.KategoriAlasanNonaktif. Alasan is then the optional
	// keterangan (required for "lainnya").
	AlasanKategori string `json:"alasan_kategori"`
	Alasan         string `json:"alasan"`
	CutiMulai      string `json:"cuti_mulai"`
	CutiSelesai    string `json:"cuti_selesai"`
	// TanggalEfektif (YYYY-MM-DD) is the date a nonaktif status really took
	// effect; empty means today. For cuti the effective date is CutiMulai.
	TanggalEfektif string `json:"tanggal_efektif"`
}

// KoreksiTanggalEfektifRequest corrects the effective date of a santri's
// current nonaktif status from the santri detail page.
type KoreksiTanggalEfektifRequest struct {
	TanggalEfektif string `json:"tanggal_efektif"`
}

// SantriStatusEfektif describes when the santri's current status took effect
// (TanggalEfektif) and when it was entered (DiinputPada, WIB), for Detail.
type SantriStatusEfektif struct {
	Status         string `json:"status"`
	TanggalEfektif string `json:"tanggal_efektif"`
	DiinputPada    string `json:"diinput_pada"`
	DiinputOleh    string `json:"diinput_oleh"`
	BatasMundur    string `json:"batas_mundur"`
	BisaDikoreksi  bool   `json:"bisa_dikoreksi"`
}

type SantriStatusLogResponse struct {
	ID             int64  `json:"id"`
	SantriID       int64  `json:"santri_id"`
	SantriNama     string `json:"santri_nama"`
	StatusLama     string `json:"status_lama"`
	StatusBaru     string `json:"status_baru"`
	Alasan         string `json:"alasan"`
	AlasanKategori string `json:"alasan_kategori"`
	CutiMulai      string `json:"cuti_mulai"`
	CutiSelesai    string `json:"cuti_selesai"`
	TanggalEfektif string `json:"tanggal_efektif"`
	DibuatOlehNama string `json:"dibuat_oleh_nama"`
	CreatedAt      string `json:"created_at"`
}

type SantriAdminNoteRequest struct {
	Catatan string `json:"catatan"`
}

type SantriAdminNoteResponse struct {
	ID            int64  `json:"id"`
	SantriID      int64  `json:"santri_id"`
	Catatan       string `json:"catatan"`
	AuthorName    string `json:"author_name"`
	UpdatedByName string `json:"updated_by_name"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}
