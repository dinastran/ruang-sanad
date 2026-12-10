package models

// JadwalPenawaranRequest creates or updates a schedule offered to calon santri.
type JadwalPenawaranRequest struct {
	Kode           string `json:"kode"` // only used on create
	Hari           string `json:"hari"` // "3,6" (1=Senin .. 7=Ahad)
	JamMulai       string `json:"jam_mulai"`
	JamSelesai     string `json:"jam_selesai"`
	Level          string `json:"level"`  // "" = semua level
	Gender         string `json:"gender"` // "" = ikhwan & akhwat, "L" = ikhwan, "P" = akhwat
	KuotaPerGender int64  `json:"kuota_per_gender"`
	IsBuka         bool   `json:"is_buka"`
	Urutan         int64  `json:"urutan"`
	Catatan        string `json:"catatan"`
}

// JadwalPenawaranResponse is one schedule with its seat counts. It is also
// what the CS AI bridge reads from GET /integrations/cs-ai/jadwal.
type JadwalPenawaranResponse struct {
	ID         int64  `json:"id"`
	Kode       string `json:"kode"`
	Hari       string `json:"hari"`
	HariList   []int  `json:"hari_list"`
	Frekuensi  int    `json:"frekuensi"` // kali per pekan
	JamMulai   string `json:"jam_mulai"`
	JamSelesai string `json:"jam_selesai"`
	Label      string `json:"label"`
	Level      string `json:"level"`
	// Gender: "" = ikhwan & akhwat (kuota per gender), "L" khusus ikhwan,
	// "P" khusus akhwat. A single-gender schedule has no seats for the other
	// gender (its sisa is 0), so it is never offered to them.
	Gender         string `json:"gender"`
	Untuk          string `json:"untuk"` // "Ikhwan", "Akhwat", "Ikhwan & Akhwat"
	KuotaPerGender int64  `json:"kuota_per_gender"`
	IsBuka         bool   `json:"is_buka"`
	Urutan         int64  `json:"urutan"`
	Catatan        string `json:"catatan"`
	PeriodeMulai   string `json:"periode_mulai"`
	TerisiIkhwan   int64  `json:"terisi_ikhwan"`
	TerisiAkhwat   int64  `json:"terisi_akhwat"`
	SisaIkhwan     int64  `json:"sisa_ikhwan"`
	SisaAkhwat     int64  `json:"sisa_akhwat"`
	// TanpaGender counts verified leads whose gender is empty (not in quota).
	TanpaGender int64 `json:"tanpa_gender"`
	// TidakSesuai counts verified leads of the other gender on a
	// single-gender schedule (not in quota; a human should move them).
	TidakSesuai int64 `json:"tidak_sesuai"`
	// Sumber: "manual" (new class opened by Admin) or "kelas_berjalan"
	// (built from running Reguler level I/II classes; max 10 santri each).
	Sumber string `json:"sumber"`
	// Kelas lists the classes behind a kelas_berjalan slot (admin page only;
	// never sent to the CS AI).
	Kelas []JadwalKelasBerjalanItem `json:"kelas,omitempty"`
	// SantriManual: seats from santri entered manually with this schedule
	// (already inside terisi_*).
	SantriManual int64 `json:"santri_manual"`
	// KoreksiIkhwan/KoreksiAkhwat: net manual corrections still in force
	// (already inside terisi_*).
	KoreksiIkhwan int64 `json:"koreksi_ikhwan"`
	KoreksiAkhwat int64 `json:"koreksi_akhwat"`
	// Koreksi is the correction history in force (admin page only).
	Koreksi []JadwalKoreksiItem `json:"koreksi,omitempty"`
}

// JadwalKoreksiRequest adds a manual +/- to the seats taken of one gender.
type JadwalKoreksiRequest struct {
	Gender  string `json:"gender"` // L / P
	Delta   int64  `json:"delta"`  // +3 = 3 kursi terisi di luar sistem; -1 = batalkan
	Catatan string `json:"catatan"`
}

type JadwalKoreksiItem struct {
	ID        int64  `json:"id"`
	Gender    string `json:"gender"`
	Delta     int64  `json:"delta"`
	Catatan   string `json:"catatan"`
	Oleh      string `json:"oleh"`
	CreatedAt string `json:"created_at"`
}

// SantriJadwalPenawaranInfo is the offered schedule of one santri, for the
// santri form.
type SantriJadwalPenawaranInfo struct {
	Kode string `json:"kode"` // chosen manually on the santri form
	// LeadKode/LeadLabel: schedule of the santri's verified CRM lead; its seat
	// is already counted, so the form does not ask again.
	LeadKode  string `json:"lead_kode"`
	LeadLabel string `json:"lead_label"`
}

// JadwalPenawaranOpsi is one schedule a santri can be linked to.
type JadwalPenawaranOpsi struct {
	Kode       string `json:"kode"`
	Label      string `json:"label"`
	Gender     string `json:"gender"`
	IsBuka     bool   `json:"is_buka"`
	SisaIkhwan int64  `json:"sisa_ikhwan"`
	SisaAkhwat int64  `json:"sisa_akhwat"`
}

const (
	JadwalSumberManual        = "manual"
	JadwalSumberKelasBerjalan = "kelas_berjalan"
)

// JadwalKelasBerjalanItem is one running class inside a slot.
type JadwalKelasBerjalanItem struct {
	KelasID int64  `json:"kelas_id"`
	Nama    string `json:"nama"`
	Level   string `json:"level"`
	Terisi  int64  `json:"terisi"`
	Sisa    int64  `json:"sisa"`
	// LevelLabel shows the class's level mix, e.g. "Level I & II · 6 L-I · 3 L-II".
	LevelLabel string `json:"level_label"`
}

// JadwalUsulanResponse is a new class time proposed by the CS AI because
// calon santri asked for it and no open schedule fits.
type JadwalUsulanResponse struct {
	ID       int64  `json:"id"`
	Hari     string `json:"hari"`
	JamMulai string `json:"jam_mulai"`
	Label    string `json:"label"`
	Level    string `json:"level"`
	Gender   string `json:"gender"`
	Untuk    string `json:"untuk"`
	Status   string `json:"status"` // usulan, dibuka, ditolak
	// PeminatAktif counts leads still open (or already santri); the others
	// were lost or stopped replying.
	PeminatAktif       int64                 `json:"peminat_aktif"`
	PeminatTotal       int64                 `json:"peminat_total"`
	JadwalKode         string                `json:"jadwal_kode"`
	CatatanAdmin       string                `json:"catatan_admin"`
	DiputuskanOlehNama string                `json:"diputuskan_oleh_nama"`
	DiputuskanAt       string                `json:"diputuskan_at"`
	DiusulkanAt        string                `json:"diusulkan_at"`
	TerakhirDiminta    string                `json:"terakhir_diminta"`
	Peminat            []JadwalUsulanPeminat `json:"peminat"`
}

// JadwalUsulanPeminat is one lead waiting for a proposed schedule (no contact).
type JadwalUsulanPeminat struct {
	LeadID        int64  `json:"lead_id"`
	LeadRef       string `json:"lead_ref"`
	Nama          string `json:"nama"`
	Status        string `json:"status"`
	Stage         string `json:"stage"`
	Keterangan    string `json:"keterangan"`
	JadwalKode    string `json:"jadwal_kode"`
	Terverifikasi bool   `json:"terverifikasi"`
	DimintaAt     string `json:"diminta_at"`
}

// JadwalUsulanBukaRequest opens a proposal as a new schedule. The schedule
// fields are prefilled from the proposal and may be adjusted.
type JadwalUsulanBukaRequest struct {
	JadwalPenawaranRequest
	CatatanAdmin string `json:"catatan_admin"`
}

type JadwalUsulanTolakRequest struct {
	CatatanAdmin string `json:"catatan_admin"`
}
