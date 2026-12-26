package models

// KelasPerGuru is the "Per Guru" view of the Kelas menu.
type KelasPerGuru struct {
	Guru []KelasPerGuruBaris `json:"guru"`
	// KelasNonaktif holds inactive classes that still have aktif/cuti santri.
	// They are left out of every count in Guru.
	KelasNonaktif []KelasPerGuruKelas `json:"kelas_nonaktif"`
}

// KelasPerGuruBaris is one teacher. GuruID 0 collects active classes without
// a teacher.
type KelasPerGuruBaris struct {
	GuruID       int64               `json:"guru_id"`
	Nama         string              `json:"nama"`
	Gelar        string              `json:"gelar"`
	IsAktif      bool                `json:"is_aktif"`
	JumlahKelas  int                 `json:"jumlah_kelas"`
	JumlahSantri int                 `json:"jumlah_santri"` // aktif + cuti
	JumlahCuti   int                 `json:"jumlah_cuti"`
	Kelas        []KelasPerGuruKelas `json:"kelas"`
}

type KelasPerGuruKelas struct {
	ID           int64                `json:"id"`
	Judul        string               `json:"judul"`
	Jadwal       string               `json:"jadwal"`
	Angkatan     string               `json:"angkatan"`
	JenisKelamin string               `json:"jenis_kelamin"`
	GuruNama     string               `json:"guru_nama"`
	Santri       []KelasPerGuruSantri `json:"santri"`
}

type KelasPerGuruSantri struct {
	ID     int64  `json:"id"`
	Nama   string `json:"nama"`
	Status string `json:"status"`
}
