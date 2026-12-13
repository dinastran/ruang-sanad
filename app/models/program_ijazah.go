package models

// Data ijazah peserta program pendek yang lulus (mis. Sepekan Bersama
// Al-Fatihah): admin menandai lulus, peserta mengisi lewat link pribadi.

const (
	IjazahBelumIsi       = "belum_isi"
	IjazahSudahIsi       = "sudah_isi"
	IjazahDisetujui      = "disetujui"
	IjazahPerluPerbaikan = "perlu_perbaikan"

	IjazahManual   = "manual"
	IjazahOtomatis = "otomatis"
)

// ProgramIjazah is one participant's certificate data.
type ProgramIjazah struct {
	OrderID         int64  `json:"order_id"`
	ProgramID       int64  `json:"program_id"`
	Token           string `json:"token"`
	Status          string `json:"status"`
	NamaLengkap     string `json:"nama_lengkap"`
	JenisKelamin    string `json:"jenis_kelamin"`
	NamaAyah        string `json:"nama_ayah"`
	NamaArab        string `json:"nama_arab"`
	FotoPath        string `json:"-"`
	AlasanPerbaikan string `json:"alasan_perbaikan"`
	// Times: stored text from the query; the service turns them into
	// RFC3339 (WIB) before they reach the page.
	LulusAt     string `json:"lulus_at"`
	DiisiAt     string `json:"diisi_at"`
	DisetujuiAt string `json:"disetujui_at"`
	UpdatedAt   string `json:"-"`
	// Sumber: "manual" (marked by an admin) or "otomatis" (3 consecutive
	// sessions attended).
	Sumber string `json:"sumber"`
	// Filled by the service.
	AdaFoto    bool   `json:"ada_foto"`
	FotoVersi  int64  `json:"foto_versi"` // cache-busting for the photo URL
	NamaIjazah string `json:"nama_ijazah"`
}

// ProgramIjazahData is what the participant sends from the private form.
type ProgramIjazahData struct {
	NamaLengkap  string `json:"nama_lengkap"`
	JenisKelamin string `json:"jenis_kelamin"`
	NamaAyah     string `json:"nama_ayah"`
	NamaArab     string `json:"nama_arab"`
	Konfirmasi   bool   `json:"konfirmasi"`
}

// ProgramIjazahPublik is the private form page's data.
type ProgramIjazahPublik struct {
	Program  string            `json:"program"`
	Batch    string            `json:"batch"`
	Nama     string            `json:"nama"` // name at registration
	Status   string            `json:"status"`
	Terkunci bool              `json:"terkunci"`
	Alasan   string            `json:"alasan"`
	Data     ProgramIjazahData `json:"data"`
	// JenisKelaminTercatat: L/P recorded by staff (fixed on the form), or "".
	JenisKelaminTercatat string `json:"jenis_kelamin_tercatat"`
	AdaFoto              bool   `json:"ada_foto"`
	FotoVersi            int64  `json:"foto_versi"`
	NamaIjazah           string `json:"nama_ijazah"`
}
