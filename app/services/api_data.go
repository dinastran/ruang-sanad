package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

const (
	apiBatasBawaan = 100
	apiBatasMaks   = 500
)

// APIGalat is an error the caller of /api/v1 can act on.
type APIGalat struct{ Kode, Pesan string }

func (e APIGalat) Error() string { return e.Pesan }

const (
	APIGalatPermintaan = "permintaan_salah"
	APIGalatIzin       = "tanpa_izin"
	APIGalatTidakAda   = "tidak_ditemukan"
)

func apiGalat(kode, format string, a ...any) error { return APIGalat{kode, fmt.Sprintf(format, a...)} }

// Column types as the API reports them.
const (
	apiBilangan = "bilangan"
	apiDesimal  = "desimal"
	apiTeks     = "teks"
	apiTanggal  = "tanggal" // 2026-12-30
	apiWaktu    = "waktu"   // 2026-12-30T04:00:00Z
)

func apiTipe(sqlTipe string) string {
	switch sqlTipe {
	case "INTEGER":
		return apiBilangan
	case "REAL":
		return apiDesimal
	case "DATE":
		return apiTanggal
	case "DATETIME", "TIMESTAMP":
		return apiWaktu
	}
	return apiTeks
}

type apiKolomSiap struct {
	apiKolom
	Tipe  string
	Rujuk string
}

// apiSumberSiap is a catalogue entry joined with the database schema.
type apiSumberSiap struct {
	APISumber
	kolom []apiKolomSiap
	kunci []apiKolomSiap // primary key, in key order
}

func (s *apiSumberSiap) namaKunci() []string {
	out := make([]string, len(s.kunci))
	for i, k := range s.kunci {
		out[i] = k.Nama
	}
	return out
}

func (s *apiSumberSiap) cari(nama string) (apiKolomSiap, bool) {
	i := slices.IndexFunc(s.kolom, func(k apiKolomSiap) bool { return k.Nama == nama })
	if i < 0 {
		return apiKolomSiap{}, false
	}
	return s.kolom[i], true
}

// izinKurang is the permission k lacks to read this source at all: that of a
// sensitive primary key, because every row id would reveal it.
func (s *apiSumberSiap) izinKurang(k models.APIKunci) string {
	for _, c := range s.kunci {
		if c.Izin != "" && !k.PunyaIzin(c.Izin) {
			return c.Izin
		}
	}
	return ""
}

func (s *apiSumberSiap) boleh(k models.APIKunci) bool {
	return (s.Kelompok == APIKelompokDasar || k.PunyaKelompok(s.Kelompok)) && s.izinKurang(k) == ""
}

func (s *apiSumberSiap) kolomUntuk(k models.APIKunci) []apiKolomSiap {
	out := []apiKolomSiap{}
	for _, c := range s.kolom {
		if c.Izin == "" || k.PunyaIzin(c.Izin) {
			out = append(out, c)
		}
	}
	return out
}

// APIDataService reads catalogue sources for /api/v1 and the webhooks.
type APIDataService struct {
	querier *queries.Querier
	agent   *AIAgentService
	sumber  []*apiSumberSiap
	versi   string
	now     func() time.Time
	// pencatat says whether changes are being logged. Without it
	// /api/v1/perubahan would silently report nothing new.
	pencatat bool
}

func NewAPIDataService(q *queries.Querier, agent *AIAgentService) *APIDataService {
	return &APIDataService{querier: q, agent: agent, now: time.Now}
}

// Siapkan joins the catalogue with the database and installs the change log.
// Call it once at startup, after the migrations.
func (s *APIDataService) Siapkan(ctx context.Context) error {
	skema, err := s.querier.APISkema(ctx)
	if err != nil {
		return err
	}
	s.sumber = nil
	pemicu := []queries.PemicuAPI{}
	jejak := sha256.New()
	for _, k := range APIKatalog {
		siap := siapkanSumber(k, skema[k.Nama])
		if len(siap.kunci) == 0 {
			slog.Warn("sumber API dilewati: tabel tidak ada atau tanpa kunci utama", "sumber", k.Nama)
			continue
		}
		s.sumber = append(s.sumber, siap)
		pemicu = append(pemicu, queries.PemicuAPI{Tabel: k.Nama, Kunci: siap.namaKunci()})
		fmt.Fprintf(jejak, "%s %v\n", k.Nama, siap.kolom)
	}
	s.versi = hex.EncodeToString(jejak.Sum(nil))[:8]
	n, err := s.querier.PasangPemicuAPI(ctx, pemicu)
	if err != nil {
		return fmt.Errorf("pencatat perubahan API: %w", err)
	}
	s.pencatat = true
	slog.Info("API integrasi siap", "sumber", len(s.sumber), "versi_katalog", s.versi, "pemicu_diperbarui", n)
	return nil
}

func siapkanSumber(k APISumber, skema []queries.APIKolomSkema) *apiSumberSiap {
	siap := &apiSumberSiap{APISumber: k}
	db := map[string]queries.APIKolomSkema{}
	for _, c := range skema {
		db[c.Nama] = c
	}
	for _, c := range k.kolom() {
		d, ada := db[c.Nama]
		if !ada {
			continue
		}
		kol := apiKolomSiap{apiKolom: c, Tipe: apiTipe(d.Tipe), Rujuk: d.Rujuk}
		siap.kolom = append(siap.kolom, kol)
		if d.Kunci > 0 {
			siap.kunci = append(siap.kunci, kol)
		}
	}
	slices.SortStableFunc(siap.kunci, func(a, b apiKolomSiap) int { return db[a.Nama].Kunci - db[b.Nama].Kunci })
	return siap
}

// PencatatAktif reports whether data changes are being logged.
func (s *APIDataService) PencatatAktif() bool { return s.pencatat }

// VersiKatalog changes whenever a source or column is added or removed.
func (s *APIDataService) VersiKatalog() string { return s.versi }

func (s *APIDataService) pilih(k models.APIKunci, nama string) (*apiSumberSiap, error) {
	for _, x := range s.sumber {
		if x.Nama != nama {
			continue
		}
		if x.Kelompok != APIKelompokDasar && !k.PunyaKelompok(x.Kelompok) {
			return nil, apiGalat(APIGalatIzin, "kunci ini tidak punya kelompok data %q untuk membaca %s", x.Kelompok, nama)
		}
		if izin := x.izinKurang(k); izin != "" {
			return nil, apiGalat(APIGalatIzin, "sumber %s butuh izin %q", nama, izin)
		}
		return x, nil
	}
	return nil, apiGalat(APIGalatTidakAda, "sumber %q tidak ada; lihat /api/v1/sumber", nama)
}

// APIInfo answers GET /api/v1.
type APIInfo struct {
	Nama            string    `json:"nama"`
	Kelompok        []string  `json:"kelompok"`
	Izin            []string  `json:"izin"`
	BerlakuSampai   time.Time `json:"berlaku_sampai"`
	VersiKatalog    string    `json:"versi_katalog"`
	KursorPerubahan int64     `json:"kursor_perubahan"`
}

func (s *APIDataService) Info(ctx context.Context, k models.APIKunci) (APIInfo, error) {
	kursor, err := s.querier.APIKursorTerakhir(ctx)
	return APIInfo{Nama: k.Nama, Kelompok: append([]string{APIKelompokDasar}, k.Kelompok...), Izin: append([]string{}, k.Izin...),
		BerlakuSampai: k.BerlakuSampai, VersiKatalog: s.versi, KursorPerubahan: kursor}, err
}

// APIKolomInfo and APISumberInfo describe the catalogue to API users and to
// the dashboard page.
type APIKolomInfo struct {
	Nama  string `json:"nama"`
	Tipe  string `json:"tipe"`
	Rujuk string `json:"merujuk,omitempty"`
	Izin  string `json:"butuh_izin,omitempty"`
}

type APISumberInfo struct {
	Nama       string         `json:"nama"`
	Kelompok   string         `json:"kelompok"`
	Keterangan string         `json:"keterangan"`
	Kunci      []string       `json:"kunci_utama"`
	Kolom      []APIKolomInfo `json:"kolom"`
}

func sumberInfo(x *apiSumberSiap, kolom []apiKolomSiap) APISumberInfo {
	info := APISumberInfo{Nama: x.Nama, Kelompok: x.Kelompok, Keterangan: x.Ket, Kunci: x.namaKunci(), Kolom: []APIKolomInfo{}}
	for _, c := range kolom {
		info.Kolom = append(info.Kolom, APIKolomInfo{Nama: c.Nama, Tipe: c.Tipe, Rujuk: c.Rujuk, Izin: c.Izin})
	}
	return info
}

// Sumber lists what this key can read. Columns it may not read are left out.
func (s *APIDataService) Sumber(k models.APIKunci) []APISumberInfo {
	out := []APISumberInfo{}
	for _, x := range s.sumber {
		if x.boleh(k) {
			out = append(out, sumberInfo(x, x.kolomUntuk(k)))
		}
	}
	return out
}

// Katalog lists every source and column, for the dashboard page.
func (s *APIDataService) Katalog() []APISumberInfo {
	out := []APISumberInfo{}
	for _, x := range s.sumber {
		out = append(out, sumberInfo(x, x.kolom))
	}
	return out
}

// kunciBaris is the row id: the primary key values joined with "~". The
// database triggers write the same text (queries.barisPemicu).
func (s *apiSumberSiap) kunciBaris(row map[string]any) string {
	out := make([]string, len(s.kunci))
	for i, k := range s.kunci {
		out[i] = fmt.Sprint(row[k.Nama])
	}
	return strings.Join(out, "~")
}

// nilaiKunci parses a row id back into primary key values.
func (s *apiSumberSiap) nilaiKunci(id string) ([]any, bool) {
	bagian := strings.SplitN(id, "~", len(s.kunci))
	if len(bagian) != len(s.kunci) {
		return nil, false
	}
	out := make([]any, len(bagian))
	for i, b := range bagian {
		out[i] = b
		if s.kunci[i].Tipe == apiBilangan {
			n, err := strconv.ParseInt(b, 10, 64)
			if err != nil {
				return nil, false
			}
			out[i] = n
		}
	}
	return out, true
}

// mungkinKontak is a cheap filter before the contact patterns run.
func mungkinKontak(s string) bool {
	angka := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '@':
			return true
		case c >= '0' && c <= '9':
			if angka++; angka >= 9 {
				return true
			}
		}
	}
	return strings.Contains(strings.ToLower(s), "wa.me") || strings.Contains(strings.ToLower(s), "whatsapp.com")
}

// rapikan formats one row for JSON and adds its id. Without the contact
// permission, phone numbers and e-mail addresses inside other text are masked.
func (s *apiSumberSiap) rapikan(row map[string]any, kolom []apiKolomSiap, kontak bool) map[string]any {
	out := make(map[string]any, len(kolom)+1)
	for _, c := range kolom {
		v := row[c.Nama]
		switch t := v.(type) {
		case time.Time:
			if c.Tipe == apiTanggal {
				v = t.Format(time.DateOnly)
			} else {
				v = t.UTC().Format(time.RFC3339)
			}
		case string:
			if c.Tipe == apiTanggal && len(t) > len(time.DateOnly) {
				v = t[:len(time.DateOnly)]
			} else if c.Tipe == apiTeks && !kontak && !strings.HasSuffix(c.Nama, "_id") && mungkinKontak(t) {
				v = RedactContactText(t)
			}
		}
		out[c.Nama] = v
	}
	out["_id"] = s.kunciBaris(row)
	return out
}

func namaKolom(kolom []apiKolomSiap) []string {
	out := make([]string, len(kolom))
	for i, c := range kolom {
		out[i] = c.Nama
	}
	return out
}

func apiBatas(params map[string]string) (int, error) {
	v, ada := params["batas"]
	if !ada {
		return apiBatasBawaan, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > apiBatasMaks {
		return 0, apiGalat(APIGalatPermintaan, "batas harus angka 1 sampai %d", apiBatasMaks)
	}
	return n, nil
}

// APIHalaman is one page of a source.
type APIHalaman struct {
	Data []map[string]any `json:"data"`
	// SetelahBerikutnya is the "setelah" value of the next page, null on the
	// last one.
	SetelahBerikutnya *string `json:"setelah_berikutnya"`
	// KursorPerubahan was taken before reading, so changes made while a client
	// pages through the source are found by /perubahan?setelah=<this value of
	// the first page>.
	KursorPerubahan int64 `json:"kursor_perubahan"`
}

// Baris answers GET /api/v1/data/:sumber.
func (s *APIDataService) Baris(ctx context.Context, k models.APIKunci, nama string, params map[string]string) (*APIHalaman, error) {
	x, err := s.pilih(k, nama)
	if err != nil {
		return nil, err
	}
	batas, err := apiBatas(params)
	if err != nil {
		return nil, err
	}
	b := queries.APIBacaan{Tabel: x.Nama, Kunci: x.namaKunci(), Batas: batas + 1}
	kolom := x.kolomUntuk(k)
	for p, v := range params {
		switch p {
		case "batas":
		case "setelah":
			nilai, ok := x.nilaiKunci(v)
			if !ok {
				return nil, apiGalat(APIGalatPermintaan, "setelah tidak valid; pakai setelah_berikutnya dari halaman sebelumnya")
			}
			b.Setelah = nilai
		case "urut":
			if v != "naik" && v != "turun" {
				return nil, apiGalat(APIGalatPermintaan, "urut harus naik atau turun")
			}
			b.Turun = v == "turun"
		case "kolom":
			if kolom, err = pilihKolom(x, k, v); err != nil {
				return nil, err
			}
		default:
			saring, err := apiSaring(x, k, p, v)
			if err != nil {
				return nil, err
			}
			b.Saring = append(b.Saring, saring...)
		}
	}
	b.Kolom = namaKolom(kolom)
	for _, c := range x.kunci {
		if !slices.Contains(b.Kolom, c.Nama) {
			b.Kolom = append(b.Kolom, c.Nama)
		}
	}
	kursor, err := s.querier.APIKursorTerakhir(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.querier.APIBaris(ctx, b)
	if err != nil {
		return nil, err
	}
	hal := &APIHalaman{Data: []map[string]any{}, KursorPerubahan: kursor}
	if len(rows) > batas {
		rows = rows[:batas]
		lanjut := x.kunciBaris(rows[batas-1])
		hal.SetelahBerikutnya = &lanjut
	}
	for _, r := range rows {
		hal.Data = append(hal.Data, x.rapikan(r, kolom, k.PunyaIzin(APIIzinKontak)))
	}
	return hal, nil
}

func kolomDibaca(x *apiSumberSiap, k models.APIKunci, nama string) (apiKolomSiap, error) {
	c, ada := x.cari(nama)
	if !ada {
		return c, apiGalat(APIGalatPermintaan, "parameter atau kolom %q tidak dikenal di sumber %s", nama, x.Nama)
	}
	if c.Izin != "" && !k.PunyaIzin(c.Izin) {
		return c, apiGalat(APIGalatIzin, "kolom %s butuh izin %q", nama, c.Izin)
	}
	return c, nil
}

func pilihKolom(x *apiSumberSiap, k models.APIKunci, daftar string) ([]apiKolomSiap, error) {
	out := []apiKolomSiap{}
	for _, nama := range strings.Split(daftar, ",") {
		c, err := kolomDibaca(x, k, strings.TrimSpace(nama))
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

var apiWIB = time.FixedZone("WIB", 7*3600)

// apiSaring turns "status=aktif" or "tanggal.min=2026-12-01" into conditions.
func apiSaring(x *apiSumberSiap, k models.APIKunci, param, nilai string) ([]queries.APISaring, error) {
	nama, op, _ := strings.Cut(param, ".")
	banding, ok := map[string]string{"": "=", "min": ">=", "maks": "<="}[op]
	if !ok {
		return nil, apiGalat(APIGalatPermintaan, "saringan %q tidak dikenal; pakai kolom, kolom.min, atau kolom.maks", param)
	}
	c, err := kolomDibaca(x, k, nama)
	if err != nil {
		return nil, err
	}
	kolom := `"` + c.Nama + `"`
	satu := func(ekspresi, op string, v any) []queries.APISaring {
		return []queries.APISaring{{Ekspresi: ekspresi, Op: op, Nilai: v}}
	}
	switch c.Tipe {
	case apiBilangan:
		n, err := strconv.ParseInt(nilai, 10, 64)
		if err != nil {
			return nil, apiGalat(APIGalatPermintaan, "%s harus angka bulat", param)
		}
		return satu(kolom, banding, n), nil
	case apiDesimal:
		n, err := strconv.ParseFloat(nilai, 64)
		if err != nil {
			return nil, apiGalat(APIGalatPermintaan, "%s harus angka", param)
		}
		return satu(kolom, banding, n), nil
	case apiTanggal:
		if _, err := time.Parse(time.DateOnly, nilai); err != nil {
			return nil, apiGalat(APIGalatPermintaan, "%s harus YYYY-MM-DD", param)
		}
		return satu("substr("+kolom+", 1, 10)", banding, nilai), nil
	case apiWaktu:
		// Stored as UTC text, with a space or a T between date and time.
		ekspresi := "replace(substr(" + kolom + ", 1, 19), 'T', ' ')"
		utc := func(t time.Time) string { return t.UTC().Format(time.DateTime) }
		if hari, err := time.ParseInLocation(time.DateOnly, nilai, apiWIB); err == nil {
			dari, sebelum := satu(ekspresi, ">=", utc(hari)), satu(ekspresi, "<", utc(hari.AddDate(0, 0, 1)))
			switch op {
			case "min":
				return dari, nil
			case "maks":
				return sebelum, nil
			}
			return append(dari, sebelum...), nil
		}
		t, err := time.Parse(time.RFC3339, nilai)
		if err != nil {
			return nil, apiGalat(APIGalatPermintaan, "%s harus YYYY-MM-DD (hari WIB) atau waktu lengkap seperti 2026-12-30T08:00:00+07:00", param)
		}
		return satu(ekspresi, banding, utc(t)), nil
	}
	return satu(kolom, banding, nilai), nil
}

// Satu answers GET /api/v1/data/:sumber/:id.
func (s *APIDataService) Satu(ctx context.Context, k models.APIKunci, nama, id string) (map[string]any, error) {
	x, err := s.pilih(k, nama)
	if err != nil {
		return nil, err
	}
	rows, err := s.byID(ctx, x, k, []string{id})
	if err != nil {
		return nil, err
	}
	if row, ada := rows[id]; ada {
		return row, nil
	}
	return nil, apiGalat(APIGalatTidakAda, "%s dengan id %q tidak ada", nama, id)
}

func (s *APIDataService) byID(ctx context.Context, x *apiSumberSiap, k models.APIKunci, ids []string) (map[string]map[string]any, error) {
	nilai := [][]any{}
	for _, id := range ids {
		if v, ok := x.nilaiKunci(id); ok {
			nilai = append(nilai, v)
		}
	}
	kolom := x.kolomUntuk(k)
	rows, err := s.querier.APIBarisByKunci(ctx, x.Nama, namaKolom(kolom), x.namaKunci(), nilai)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]any{}
	for _, r := range rows {
		row := x.rapikan(r, kolom, k.PunyaIzin(APIIzinKontak))
		out[row["_id"].(string)] = row
	}
	return out, nil
}

// APIPerubahan is one changed row. Data is its current content, null when the
// row is gone or was not asked for.
type APIPerubahan struct {
	Kursor int64          `json:"kursor"`
	Sumber string         `json:"sumber"`
	ID     string         `json:"id"`
	Aksi   string         `json:"aksi"` // dibuat, diubah, dihapus
	Waktu  time.Time      `json:"waktu"`
	Data   map[string]any `json:"data,omitempty"`
}

type APIDaftarPerubahan struct {
	Data         []APIPerubahan `json:"data"`
	Kursor       int64          `json:"kursor"` // "setelah" of the next call
	MasihAda     bool           `json:"masih_ada"`
	VersiKatalog string         `json:"versi_katalog"`
}

// Perubahan answers GET /api/v1/perubahan.
func (s *APIDataService) Perubahan(ctx context.Context, k models.APIKunci, params map[string]string) (*APIDaftarPerubahan, error) {
	batas, err := apiBatas(params)
	if err != nil {
		return nil, err
	}
	var setelah int64
	var sumber []string
	denganData := true
	for p, v := range params {
		switch p {
		case "batas":
		case "setelah":
			if setelah, err = strconv.ParseInt(v, 10, 64); err != nil || setelah < 0 {
				return nil, apiGalat(APIGalatPermintaan, "setelah harus angka kursor")
			}
		case "sumber":
			for _, nama := range strings.Split(v, ",") {
				x, err := s.pilih(k, strings.TrimSpace(nama))
				if err != nil {
					return nil, err
				}
				sumber = append(sumber, x.Nama)
			}
		case "sertakan_data":
			if v != "0" && v != "1" {
				return nil, apiGalat(APIGalatPermintaan, "sertakan_data harus 0 atau 1")
			}
			denganData = v == "1"
		default:
			return nil, apiGalat(APIGalatPermintaan, "parameter %q tidak dikenal", p)
		}
	}
	if !s.pencatat {
		return nil, fmt.Errorf("pencatat perubahan tidak aktif")
	}
	return s.perubahan(ctx, k, sumber, setelah, batas, denganData)
}

// perubahan lists changes in the given sources (none = all the key can read).
// Sources the key cannot read are left out.
func (s *APIDataService) perubahan(ctx context.Context, k models.APIKunci, sumber []string, setelah int64, batas int, denganData bool) (*APIDaftarPerubahan, error) {
	siap, boleh := map[string]*apiSumberSiap{}, []string{}
	for _, x := range s.sumber {
		if x.boleh(k) && (len(sumber) == 0 || slices.Contains(sumber, x.Nama)) {
			siap[x.Nama] = x
			boleh = append(boleh, x.Nama)
		}
	}
	// Read before the list: with a short page, everything up to here was seen.
	terakhir, err := s.querier.APIKursorTerakhir(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.querier.APIPerubahan(ctx, boleh, setelah, batas+1)
	if err != nil {
		return nil, err
	}
	out := &APIDaftarPerubahan{Data: []APIPerubahan{}, Kursor: max(setelah, terakhir), VersiKatalog: s.versi}
	if len(rows) > batas {
		rows, out.MasihAda = rows[:batas], true
		out.Kursor = rows[batas-1].ID
	} else if len(rows) > 0 {
		out.Kursor = max(out.Kursor, rows[len(rows)-1].ID)
	}
	ids := map[string][]string{}
	for _, r := range rows {
		aksi := r.Aksi
		if aksi == "diubah" && r.DibuatID > setelah {
			aksi = "dibuat" // created and edited since this reader last looked
		}
		out.Data = append(out.Data, APIPerubahan{Kursor: r.ID, Sumber: r.Sumber, ID: r.Baris, Aksi: aksi, Waktu: r.Waktu.UTC()})
		if aksi != "dihapus" {
			ids[r.Sumber] = append(ids[r.Sumber], r.Baris)
		}
	}
	if !denganData {
		return out, nil
	}
	isi := map[string]map[string]map[string]any{}
	for nama, daftar := range ids {
		if isi[nama], err = s.byID(ctx, siap[nama], k, daftar); err != nil {
			return nil, err
		}
	}
	for i, p := range out.Data {
		out.Data[i].Data = isi[p.Sumber][p.ID]
	}
	return out, nil
}

// APILaporanInfo describes one computed report.
type APILaporanInfo struct {
	Nama       string         `json:"nama"`
	Judul      string         `json:"judul"`
	Keterangan string         `json:"keterangan"`
	Parameter  map[string]any `json:"parameter"`
}

func (l APILaporan) boleh(k models.APIKunci) bool {
	return (l.Izin == "" || k.PunyaIzin(l.Izin)) && !slices.ContainsFunc(l.Kelompok, func(g string) bool { return !k.PunyaKelompok(g) })
}

func (s *APIDataService) tool(nama string) (AITool, bool) {
	for _, t := range s.agent.tools {
		if t.Name == nama && !t.Write {
			return t, true
		}
	}
	return AITool{}, false
}

func (s *APIDataService) DaftarLaporan(k models.APIKunci) []APILaporanInfo {
	out := []APILaporanInfo{}
	for _, l := range APILaporanSemua {
		t, ada := s.tool(l.Tool)
		if !ada || !l.boleh(k) {
			continue
		}
		param, _ := t.InputSchema["properties"].(map[string]any)
		out = append(out, APILaporanInfo{Nama: t.Name, Judul: t.Title, Keterangan: t.Description, Parameter: param})
	}
	return out
}

// Laporan answers GET /api/v1/laporan/:nama.
func (s *APIDataService) Laporan(ctx context.Context, k models.APIKunci, nama, baseURL string, params map[string]string) (json.RawMessage, error) {
	i := slices.IndexFunc(APILaporanSemua, func(l APILaporan) bool { return l.Tool == nama })
	t, ada := s.tool(nama)
	if i < 0 || !ada {
		return nil, apiGalat(APIGalatTidakAda, "laporan %q tidak ada; lihat /api/v1/laporan", nama)
	}
	if l := APILaporanSemua[i]; !l.boleh(k) {
		butuh := "kelompok data " + strings.Join(l.Kelompok, ", ")
		if l.Izin != "" {
			butuh += " dan izin " + l.Izin
		}
		return nil, apiGalat(APIGalatIzin, "laporan %s butuh %s", nama, butuh)
	}
	skema, _ := t.InputSchema["properties"].(map[string]any)
	args := map[string]any{}
	for p, v := range params {
		prop, ok := skema[p].(map[string]any)
		if !ok {
			return nil, apiGalat(APIGalatPermintaan, "parameter %q tidak dikenal di laporan %s", p, nama)
		}
		switch prop["type"] {
		case "integer":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return nil, apiGalat(APIGalatPermintaan, "%s harus angka bulat", p)
			}
			args[p] = n
		case "boolean":
			b, err := strconv.ParseBool(v)
			if err != nil {
				return nil, apiGalat(APIGalatPermintaan, "%s harus true atau false", p)
			}
			args[p] = b
		default:
			args[p] = v
		}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	hasil := s.agent.call(ctx, &models.AIPrincipal{UserName: k.Nama, Role: "super_admin", CanReadContact: k.PunyaIzin(APIIzinKontak), BaseURL: baseURL}, nama, raw)
	if hasil.IsError {
		return nil, apiGalat(APIGalatPermintaan, "%s", hasil.Text)
	}
	return json.RawMessage(hasil.Text), nil
}
