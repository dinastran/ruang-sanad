package models

// GuruBahasa: one language a guru speaks, with level aktif|pasif.
type GuruBahasa struct {
	Bahasa  string `json:"bahasa"`
	Tingkat string `json:"tingkat"`
}

// GuruFieldTambahan: one free-form field the koordinator (or guru) adds to a
// profile, e.g. Prestasi or Pendidikan non formal.
type GuruFieldTambahan struct {
	Label string `json:"label"`
	Isi   string `json:"isi"`
}

// GuruProfil: the extended profile from the "Kelengkapan Profil Guru" form.
type GuruProfil struct {
	TempatLahir        string `json:"tempat_lahir"`
	TanggalLahir       string `json:"tanggal_lahir"`
	StatusNikah        string `json:"status_nikah"`
	Domisili           string `json:"domisili"`
	Ringkasan          string `json:"ringkasan"`
	PengalamanMengajar string `json:"pengalaman_mengajar"`
	RiwayatPendidikan  string `json:"riwayat_pendidikan"`
	Sanad              string `json:"sanad"`
	// HafalanJuz: jumlah juz. Bila HafalanJuzDaftar terisi, sama dengan
	// banyaknya juz di daftar; bila kosong, angka lama yang belum dirinci.
	HafalanJuz *float64 `json:"hafalan_juz"`
	// HafalanJuzDaftar: nomor juz (1-30) yang sudah dihafal, urut naik.
	HafalanJuzDaftar []int        `json:"hafalan_juz_daftar"`
	Bahasa           []GuruBahasa `json:"bahasa"`
	// FieldTambahan: free-form fields in display order. Nil in a save request
	// means "not sent": the stored fields are kept.
	FieldTambahan []GuruFieldTambahan `json:"field_tambahan"`
	Sumber        string              `json:"sumber,omitempty"`
	UpdatedAt     string              `json:"updated_at,omitempty"`
}

type GuruDokumen struct {
	ID         int64  `json:"id"`
	Jenis      string `json:"jenis"`
	NamaFile   string `json:"nama_file"`
	Mime       string `json:"mime"`
	Ukuran     int64  `json:"ukuran"`
	Keterangan string `json:"keterangan"`
	Uploader   string `json:"uploader"`
	CreatedAt  string `json:"created_at"`
}

// GuruImporBaris: one form answer in the import preview.
type GuruImporBaris struct {
	Baris       int        `json:"baris"` // spreadsheet row number (header = 1)
	Timestamp   string     `json:"timestamp"`
	Nama        string     `json:"nama"`
	Email       string     `json:"email"`
	NoWa        string     `json:"no_wa"`
	FotoDrive   string     `json:"foto_drive"`
	Profil      GuruProfil `json:"profil"`
	GuruID      int64      `json:"guru_id"`   // 0 = no match
	GuruNama    string     `json:"guru_nama"` // matched guru
	Cocok       string     `json:"cocok"`     // email | no_wa | nama | ""
	Diganti     bool       `json:"diganti"`   // a newer answer for the same guru exists
	Peringatan  []string   `json:"peringatan"`
	ProfilSudah bool       `json:"profil_sudah"` // guru already has a saved profile
}

type GuruImporPratinjau struct {
	Baris      []GuruImporBaris `json:"baris"`
	Guru       []GuruImporGuru  `json:"guru"` // all guru, for manual matching
	Cocok      int              `json:"cocok"`
	TidakCocok int              `json:"tidak_cocok"`
}

type GuruImporGuru struct {
	ID      int64  `json:"id"`
	Nama    string `json:"nama"`
	IsAktif bool   `json:"is_aktif"`
}

type GuruImporHasil struct {
	Diperbarui  int      `json:"diperbarui"`
	FotoDiunduh int      `json:"foto_diunduh"`
	FotoGagal   []string `json:"foto_gagal"` // guru names whose Drive photo could not be fetched
	Dilewati    int      `json:"dilewati"`
}
