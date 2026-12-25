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
	// Unduhan: certificates ready to download (approved data and complete
	// teacher data), else empty.
	Unduhan []ProgramIjazahUnduhan `json:"unduhan"`
}

// Certificates printed for every participant who passed.
const (
	IjazahJenisSamai = "samai"
	IjazahJenisIWQ   = "iwq"
)

// ProgramIjazahGuru is the teacher (mujiz) printed on one kind of certificate
// of one batch.
type ProgramIjazahGuru struct {
	ProgramID int64  `json:"-"`
	BatchID   int64  `json:"-"`
	Jenis     string `json:"jenis"`
	Nama      string `json:"nama"`
	NamaArab  string `json:"nama_arab"`
	FotoPath  string `json:"-"`
	TTDPath   string `json:"-"`
	Tanggal   string `json:"tanggal"` // YYYY-MM-DD
	UpdatedAt string `json:"-"`
	// The mujiz's own teacher: photo beside them on IWQ, name for admins only.
	NamaSyaikh     string `json:"nama_syaikh"`
	FotoSyaikhPath string `json:"-"`
	// Filled by the service.
	Label         string   `json:"label"`
	PerluFoto     bool     `json:"perlu_foto"`
	AdaFoto       bool     `json:"ada_foto"`
	AdaTTD        bool     `json:"ada_ttd"`
	AdaFotoSyaikh bool     `json:"ada_foto_syaikh"`
	Versi         int64    `json:"versi"` // cache-busting for the image URLs
	Lengkap       bool     `json:"lengkap"`
	Kurang        []string `json:"kurang"` // what is still missing, for the admin
}

// ProgramIjazahGuruBatch is the teacher section of one batch.
type ProgramIjazahGuruBatch struct {
	Ijazah []ProgramIjazahGuru `json:"ijazah"`
	// SalinDari: the batch whose teachers can be copied here ("" = none).
	SalinDari string `json:"salin_dari"`
}

// ProgramIjazahUnduhan is one certificate a participant can download.
type ProgramIjazahUnduhan struct {
	Jenis string `json:"jenis"`
	Label string `json:"label"`
}

// ProgramIjazahBatch is one batch on the Ijazah Program page.
type ProgramIjazahBatch struct {
	ID         int64  `json:"id"`
	Nama       string `json:"nama"`
	Mulai      string `json:"mulai"`
	Lulus      int64  `json:"lulus"`
	PerluDicek int64  `json:"perlu_dicek"`
	Disetujui  int64  `json:"disetujui"`
	GuruSiap   bool   `json:"guru_siap"`
}

// ProgramIjazahRingkas is one short program with its batches.
type ProgramIjazahRingkas struct {
	ID    int64                `json:"id"`
	Nama  string               `json:"nama"`
	Batch []ProgramIjazahBatch `json:"batch"`
}

// ProgramIjazahPesertaLulus is a participant on the Ijazah Program page.
// It carries no phone number or order details on purpose: admin_kelas may
// open that page but not the CRM.
type ProgramIjazahPesertaLulus struct {
	OrderID int64          `json:"order_id"`
	OrderNo string         `json:"order_no"`
	Nama    string         `json:"nama"`
	Ijazah  *ProgramIjazah `json:"ijazah"`
}

// ProgramIjazahHalaman is the Ijazah Program page of one batch.
type ProgramIjazahHalaman struct {
	ID        int64                       `json:"id"`
	Nama      string                      `json:"nama"`
	Batches   []ProgramIjazahBatch        `json:"batches"`
	BatchID   int64                       `json:"batch_id"`
	BatchNama string                      `json:"batch_nama"`
	Peserta   []ProgramIjazahPesertaLulus `json:"peserta"`
	Guru      ProgramIjazahGuruBatch      `json:"guru"`
}
