package models

// Broadcast WhatsApp (menu Broadcast): pesan teks, gambar, video, atau file
// ke lead, santri, dan peserta program lewat device GOWA yang dipilih.

// BroadcastLeadFilter selects leads. Empty lists mean "all".
type BroadcastLeadFilter struct {
	Aktif     bool     `json:"aktif"`
	SumberIDs []int64  `json:"sumber_ids"`
	Program   []int64  `json:"program_ids"`
	Tahap     []string `json:"tahap"`
	Status    []string `json:"status"`
	LabelIDs  []int64  `json:"label_ids"`
	Gender    string   `json:"gender"`
	// ChatHari: only leads that wrote in the last N days (0 = any time).
	ChatHari int64 `json:"chat_hari"`
}

// BroadcastSantriFilter selects santri by status (aktif, cuti, nonaktif,
// tidak_lanjut).
type BroadcastSantriFilter struct {
	Aktif  bool     `json:"aktif"`
	Status []string `json:"status"`
	Gender string   `json:"gender"`
}

// BroadcastPesertaFilter selects participants (active product orders) of
// short programs.
type BroadcastPesertaFilter struct {
	Aktif   bool    `json:"aktif"`
	Program []int64 `json:"program_ids"`
}

type BroadcastFilter struct {
	Lead    BroadcastLeadFilter    `json:"lead"`
	Santri  BroadcastSantriFilter  `json:"santri"`
	Peserta BroadcastPesertaFilter `json:"peserta"`
}

// BroadcastKandidat is one possible recipient before de-duplication.
type BroadcastKandidat struct {
	Jenis    string `json:"jenis"` // lead | santri | peserta
	Phone    string `json:"phone"`
	Nama     string `json:"nama"`
	Program  string `json:"program"`
	LeadID   int64  `json:"lead_id,omitempty"`
	SantriID int64  `json:"santri_id,omitempty"`
	OrderID  int64  `json:"order_id,omitempty"`
}

// BroadcastInput is what the form sends to save a draft.
type BroadcastInput struct {
	Judul          string          `json:"judul"`
	DeviceID       string          `json:"device_id"`
	Varian         []string        `json:"varian"`
	Filter         BroadcastFilter `json:"filter"`
	SertakanStop   bool            `json:"sertakan_stop"`
	KecualikanHari int64           `json:"kecualikan_hari"`
	// MulaiAt: "YYYY-MM-DDTHH:MM" in WIB; empty = as soon as possible.
	MulaiAt string `json:"mulai_at"`
}

type BroadcastPratinjau struct {
	Total       int                 `json:"total"`
	Contoh      []BroadcastKandidat `json:"contoh"`
	PerJenis    map[string]int      `json:"per_jenis"`
	Dobel       int                 `json:"dobel"`
	Optout      int                 `json:"optout"`
	BaruDikirim int                 `json:"baru_dikirim"`
	TanpaNomor  int                 `json:"tanpa_nomor"`
	// EstimasiHari: days needed at the daily limit of one number.
	EstimasiHari int `json:"estimasi_hari"`
}

type BroadcastRingkas struct {
	ID         int64            `json:"id"`
	Judul      string           `json:"judul"`
	DeviceID   string           `json:"device_id"`
	Status     string           `json:"status"`
	MediaJenis string           `json:"media_jenis"`
	MulaiAt    string           `json:"mulai_at"`
	CreatedAt  string           `json:"created_at"`
	SelesaiAt  string           `json:"selesai_at"`
	Pembuat    string           `json:"pembuat"`
	Jumlah     int64            `json:"jumlah"`
	PerStatus  map[string]int64 `json:"per_status"`
	Dibalas    int64            `json:"dibalas"`
}

type BroadcastDetail struct {
	BroadcastRingkas
	Varian         []string        `json:"varian"`
	Filter         BroadcastFilter `json:"filter"`
	SertakanStop   bool            `json:"sertakan_stop"`
	KecualikanHari int64           `json:"kecualikan_hari"`
	MediaNama      string          `json:"media_nama"`
	MediaMime      string          `json:"media_mime"`
	MediaUkuran    int64           `json:"media_ukuran"`
	MulaiInput     string          `json:"mulai_input"`
}

type BroadcastPenerima struct {
	ID         int64  `json:"id"`
	Phone      string `json:"phone"`
	Nama       string `json:"nama"`
	Program    string `json:"program"`
	Jenis      string `json:"jenis"`
	LeadID     int64  `json:"lead_id"`
	SantriID   int64  `json:"santri_id"`
	VarianKe   int64  `json:"varian_ke"`
	Status     string `json:"status"`
	Alasan     string `json:"alasan"`
	Percobaan  int64  `json:"percobaan"`
	TerkirimAt string `json:"terkirim_at"`
	DibalasAt  string `json:"dibalas_at"`
}

type BroadcastPengaturan struct {
	JedaMinDetik int64  `json:"jeda_min_detik"`
	JedaMaxDetik int64  `json:"jeda_max_detik"`
	BatasHarian  int64  `json:"batas_harian"`
	JamMulai     string `json:"jam_mulai"`
	JamSelesai   string `json:"jam_selesai"`
	TeksStop     string `json:"teks_stop"`
}

type BroadcastOptout struct {
	Phone     string `json:"phone"`
	Sumber    string `json:"sumber"`
	Alasan    string `json:"alasan"`
	CreatedAt string `json:"created_at"`
}

// BroadcastPerangkat is a GOWA device allowed to send broadcasts (from .env).
type BroadcastPerangkat struct {
	DeviceID        string `json:"device_id"`
	Label           string `json:"label"`
	TerkirimHariIni int64  `json:"terkirim_hari_ini"`
	Antre           int64  `json:"antre"`
}

type BroadcastOpsi struct {
	ID   int64  `json:"id"`
	Nama string `json:"nama"`
}

// BroadcastReferensi feeds the filter form.
type BroadcastReferensi struct {
	Sumber        []BroadcastOpsi `json:"sumber"`
	Program       []BroadcastOpsi `json:"program"`
	ProgramPendek []BroadcastOpsi `json:"program_pendek"`
	Label         []BroadcastOpsi `json:"label"`
}
