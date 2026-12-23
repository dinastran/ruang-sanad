package models

// Daftar kontak impor untuk broadcast: kontak dari file Excel/CSV, disimpan
// terpisah dari lead.

type BroadcastKontak struct {
	ID      int64  `json:"id"`
	Phone   string `json:"phone"`
	Nama    string `json:"nama"`
	Program string `json:"program"`
}

type BroadcastKontakDaftar struct {
	ID        int64  `json:"id"`
	Nama      string `json:"nama"`
	Jumlah    int64  `json:"jumlah"`
	Pembuat   string `json:"pembuat"`
	UpdatedAt string `json:"updated_at"`
}

// BroadcastKontakSalah is a file row that was not imported.
type BroadcastKontakSalah struct {
	Baris  int    `json:"baris"`
	Nomor  string `json:"nomor"`
	Nama   string `json:"nama"`
	Alasan string `json:"alasan"`
}

// BroadcastKontakBaca is what a contact file contains.
type BroadcastKontakBaca struct {
	Kontak []BroadcastKontak
	Dobel  int
	Salah  []BroadcastKontakSalah
}

// BroadcastKontakPratinjau is shown before the file is saved to a list.
type BroadcastKontakPratinjau struct {
	Valid      int                    `json:"valid"`
	Dobel      int                    `json:"dobel"`
	SalahTotal int                    `json:"salah_total"`
	Salah      []BroadcastKontakSalah `json:"salah"`
	Contoh     []BroadcastKontak      `json:"contoh"`
	// BelumDikenal: numbers that are not a lead, santri, or program participant.
	BelumDikenal int `json:"belum_dikenal"`
}

type BroadcastKontakHasil struct {
	Daftar BroadcastKontakDaftar `json:"daftar"`
	Baru   int64                 `json:"baru"`
	// SudahAda: numbers already on the list; a filled name or program replaces the old one.
	SudahAda int64 `json:"sudah_ada"`
}
