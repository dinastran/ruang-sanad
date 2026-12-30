package models

import (
	"slices"
	"time"
)

// APIKunci is a key another platform uses to read /api/v1.
type APIKunci struct {
	ID                int64      `json:"id"`
	Nama              string     `json:"nama"`
	Prefix            string     `json:"prefix"`
	Kelompok          []string   `json:"kelompok"`
	Izin              []string   `json:"izin"`
	BerlakuSampai     time.Time  `json:"berlaku_sampai"`
	TerakhirDipakaiAt *time.Time `json:"terakhir_dipakai_at"`
	DicabutAt         *time.Time `json:"dicabut_at"`
	DibuatOleh        string     `json:"dibuat_oleh"`
	CreatedAt         time.Time  `json:"created_at"`
}

func (k APIKunci) PunyaKelompok(nama string) bool { return slices.Contains(k.Kelompok, nama) }
func (k APIKunci) PunyaIzin(nama string) bool     { return slices.Contains(k.Izin, nama) }

// APIWebhook is an address that is told about changed rows.
type APIWebhook struct {
	ID            int64      `json:"id"`
	KunciID       int64      `json:"kunci_id"`
	Nama          string     `json:"nama"`
	URL           string     `json:"url"`
	Garam         string     `json:"-"`
	Sumber        []string   `json:"sumber"`
	SertakanData  bool       `json:"sertakan_data"`
	Aktif         bool       `json:"aktif"`
	Kursor        int64      `json:"-"`
	GagalBeruntun int        `json:"gagal_beruntun"`
	CobaLagiAt    *time.Time `json:"coba_lagi_at"`
	GalatTerakhir string     `json:"galat_terakhir"`
	BerhasilAt    *time.Time `json:"berhasil_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

// APIPemakaian is what one key read from one source in a period.
type APIPemakaian struct {
	KunciID    int64     `json:"kunci_id"`
	Sumber     string    `json:"sumber"`
	Permintaan int64     `json:"permintaan"`
	Baris      int64     `json:"baris"`
	Gagal      int64     `json:"gagal"`
	TerakhirAt time.Time `json:"terakhir_at"`
}
