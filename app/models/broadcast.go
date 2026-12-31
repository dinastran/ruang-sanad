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
	// MasukDari/MasukSampai: only leads that first came in (leads.created_at)
	// on these WIB dates, both inclusive, "YYYY-MM-DD"; empty = no bound.
	MasukDari   string `json:"masuk_dari,omitempty"`
	MasukSampai string `json:"masuk_sampai,omitempty"`
}

// BroadcastSantriFilter selects santri by status (aktif, cuti, nonaktif,
// tidak_lanjut) and current class type.
type BroadcastSantriFilter struct {
	Aktif  bool     `json:"aktif"`
	Status []string `json:"status"`
	Gender string   `json:"gender"`
	// Tipe: Reguler, Private, Semi Private, or belum_diisi; empty = all.
	Tipe []string `json:"tipe,omitempty"`
}

// BroadcastPesertaFilter selects participants (active product orders) of
// short programs.
type BroadcastPesertaFilter struct {
	Aktif   bool    `json:"aktif"`
	Program []int64 `json:"program_ids"`
	// Ijazah: only participants marked lulus who have not been sent their
	// private certificate-data link; messages may use {link_ijazah}.
	Ijazah bool `json:"ijazah,omitempty"`
	// IjazahUnduh: only participants whose certificate can be downloaded now
	// (data approved, teacher data of the batch complete) and who have not
	// been sent a download broadcast; messages use {link_ijazah} too, because
	// it is the same private page. Never together with Ijazah.
	IjazahUnduh bool `json:"ijazah_unduh,omitempty"`
	// BatchID: only one product batch (0 = orders without a batch).
	BatchID *int64 `json:"batch_id,omitempty"`
}

// LinkIjazah reports whether the messages carry the private {link_ijazah}.
func (f BroadcastPesertaFilter) LinkIjazah() bool { return f.Ijazah || f.IjazahUnduh }

// BroadcastImporFilter selects imported contact lists. Unlike the other
// groups an empty list is refused, so it never means "everyone".
type BroadcastImporFilter struct {
	Aktif     bool    `json:"aktif"`
	DaftarIDs []int64 `json:"daftar_ids"`
}

type BroadcastFilter struct {
	Lead    BroadcastLeadFilter    `json:"lead"`
	Santri  BroadcastSantriFilter  `json:"santri"`
	Peserta BroadcastPesertaFilter `json:"peserta"`
	Impor   BroadcastImporFilter   `json:"impor,omitzero"`
	// Kecuali: numbers (62…) a person removed from this broadcast's recipients.
	Kecuali []string `json:"kecuali,omitempty"`
}

// BroadcastKandidat is one possible recipient before de-duplication.
type BroadcastKandidat struct {
	Jenis    string `json:"jenis"` // lead | santri | peserta | impor
	Phone    string `json:"phone"`
	Nama     string `json:"nama"`
	Program  string `json:"program"`
	LeadID   int64  `json:"lead_id,omitempty"`
	SantriID int64  `json:"santri_id,omitempty"`
	OrderID  int64  `json:"order_id,omitempty"`
	// IjazahToken: private certificate-link token (ijazah filters only).
	IjazahToken string `json:"-"`
	// ProgramID and BatchID (0 = no batch): participants only.
	ProgramID int64 `json:"-"`
	BatchID   int64 `json:"-"`
}

// BroadcastTemplatIjazah holds the ready-made certificate messages: Isi asks
// for the data, Unduh tells the certificate can be downloaded.
type BroadcastTemplatIjazah struct {
	Isi   string `json:"isi"`
	Unduh string `json:"unduh"`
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
	// JedaHari: follow-up steps only; days after the previous step.
	JedaHari int64 `json:"jeda_hari"`
}

type BroadcastPratinjau struct {
	Total    int                 `json:"total"`
	Penerima []BroadcastKandidat `json:"penerima"`
	// Dihapus: the filter's Kecuali numbers; Jenis is empty when the number does
	// not match the filter.
	Dihapus     []BroadcastKandidat `json:"dihapus"`
	PerJenis    map[string]int      `json:"per_jenis"`
	Dobel       int                 `json:"dobel"`
	Optout      int                 `json:"optout"`
	BaruDikirim int                 `json:"baru_dikirim"`
	TanpaNomor  int                 `json:"tanpa_nomor"`
	// EstimasiHari: days needed at the daily limit of one number.
	EstimasiHari int `json:"estimasi_hari"`
	// ImporBelumDikenal: imported recipients that are not a lead, santri, or
	// program participant.
	ImporBelumDikenal int `json:"impor_belum_dikenal"`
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
	// AI: dibuat lewat MCP. Persetujuan: '' | menunggu | ditolak.
	AI          bool   `json:"ai"`
	Persetujuan string `json:"persetujuan"`
	RangkaianID int64  `json:"rangkaian_id"`
	LangkahKe   int64  `json:"langkah_ke"`
	JedaHari    int64  `json:"jeda_hari"`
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
	// AITokenNama: name of the MCP token that created it ('' = made by a person).
	AITokenNama   string                  `json:"ai_token_nama"`
	DiajukanAt    string                  `json:"diajukan_at"`
	DisetujuiOleh string                  `json:"disetujui_oleh"`
	DisetujuiAt   string                  `json:"disetujui_at"`
	DitolakAlasan string                  `json:"ditolak_alasan"`
	Rangkaian     *BroadcastRangkaianInfo `json:"rangkaian"`
}

// BroadcastBerhenti: when a follow-up sequence stops for one recipient.
type BroadcastBerhenti struct {
	Dibalas     bool `json:"dibalas"`
	PindahTahap bool `json:"pindah_tahap"`
	Closing     bool `json:"closing"`
}

// BroadcastRangkaianInfo describes the follow-up sequence of a broadcast.
type BroadcastRangkaianInfo struct {
	ID       int64              `json:"id"`
	Judul    string             `json:"judul"`
	Berhenti BroadcastBerhenti  `json:"berhenti"`
	Langkah  []BroadcastRingkas `json:"langkah"`
}

// BroadcastLangkahInput is one step of a follow-up sequence.
type BroadcastLangkahInput struct {
	// JedaHari: days after the previous step reached the same person (step 1 ignores it).
	JedaHari int64    `json:"jeda_hari"`
	Varian   []string `json:"varian"`
	// MediaDariBroadcastID copies the attachment of an earlier broadcast.
	MediaDariBroadcastID int64 `json:"media_dari_broadcast_id"`
}

// BroadcastRangkaianInput creates a follow-up sequence: same audience, device
// and settings; step 1 starts at MulaiAt.
type BroadcastRangkaianInput struct {
	Judul          string                  `json:"judul"`
	DeviceID       string                  `json:"device_id"`
	Filter         BroadcastFilter         `json:"filter"`
	SertakanStop   bool                    `json:"sertakan_stop"`
	KecualikanHari int64                   `json:"kecualikan_hari"`
	MulaiAt        string                  `json:"mulai_at"`
	Berhenti       BroadcastBerhenti       `json:"berhenti"`
	Langkah        []BroadcastLangkahInput `json:"langkah"`
}

// BroadcastPembuat says who creates a broadcast: a person, optionally through
// an MCP token (AI). AI-made broadcasts wait for a human approval.
type BroadcastPembuat struct {
	UserID  int64
	TokenID int64
}

// BroadcastMedia is an attachment already uploaded with an earlier broadcast.
type BroadcastMedia struct {
	BroadcastID int64  `json:"broadcast_id"`
	Judul       string `json:"judul"`
	Jenis       string `json:"jenis"`
	Nama        string `json:"nama"`
	Mime        string `json:"mime"`
	Ukuran      int64  `json:"ukuran"`
	CreatedAt   string `json:"created_at"`
}

// BroadcastVarianLaporan is the result of one message variation.
type BroadcastVarianLaporan struct {
	VarianKe int64  `json:"varian_ke"`
	Teks     string `json:"teks"`
	Total    int64  `json:"total"`
	Terkirim int64  `json:"terkirim"`
	Dibalas  int64  `json:"dibalas"`
}

// BroadcastLaporan is the outcome of one broadcast for planning the next one.
type BroadcastLaporan struct {
	BroadcastRingkas
	PerVarian    []BroadcastVarianLaporan `json:"per_varian"`
	AlasanGagal  map[string]int64         `json:"alasan_dilewati_gagal"`
	PenerimaLead int64                    `json:"penerima_lead_terkirim"`
	BayarSetelah int64                    `json:"lead_bayar_terverifikasi_setelahnya"`
	Closing      int64                    `json:"lead_closing_setelahnya"`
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

// BroadcastImporDraf tells the draft page whether scheduling needs the
// "contacts agreed to be messaged" confirmation.
type BroadcastImporDraf struct {
	Aktif        bool `json:"aktif"`
	BelumDikenal int  `json:"belum_dikenal"`
}
