package services

// Pembaca file kontak impor (Excel .xlsx atau CSV) dan template-nya. Nomor
// yang meragukan ditolak dan dilaporkan, tidak ditebak: salah satu digit
// berarti pesan terkirim ke orang lain.

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/xuri/excelize/v2"
)

const (
	BroadcastMaxFileKontak  = 5 << 20
	broadcastMaxBarisKontak = 5000
	kontakLembar            = "Kontak"
)

var (
	kontakIlmiah  = regexp.MustCompile(`^(\d)(?:[.,](\d+))?[eE]\+?(\d{1,2})$`)
	kontakDesimal = regexp.MustCompile(`^(\+?\d{8,})[.,]0+$`)
	kontakBukan   = regexp.MustCompile(`[^a-z0-9]+`)

	kontakKolomNomor = map[string]bool{"nomor_wa": true, "no_wa": true, "nomor_whatsapp": true, "no_whatsapp": true, "whatsapp": true, "wa": true,
		"nomor": true, "nomor_hp": true, "no_hp": true, "hp": true, "phone": true, "phone_number": true, "telepon": true, "no_telepon": true}
	kontakKolomNama    = map[string]bool{"nama": true, "nama_lengkap": true, "name": true}
	kontakKolomProgram = map[string]bool{"program": true}
)

func hanyaAngka(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// nomorKontakImpor turns a file cell into WhatsApp digits, or explains why it
// cannot be used.
func nomorKontakImpor(raw string) (nomor, alasan string) {
	raw = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "'"))
	if raw == "" {
		return "", "nomor kosong"
	}
	if m := kontakIlmiah.FindStringSubmatch(raw); m != nil {
		// 6.28123E+12 has lost its last digits; 6.281234567890E+12 has not.
		if fmt.Sprint(len(m[2])) != strings.TrimLeft(m[3], "0") {
			return "", "nomor terpotong oleh Excel; ubah kolom nomor ke format Teks lalu isi ulang"
		}
		raw = m[1] + m[2]
	}
	if m := kontakDesimal.FindStringSubmatch(raw); m != nil {
		raw = m[1]
	}
	digit := hanyaAngka(raw)
	if strings.ContainsFunc(raw, unicode.IsLetter) {
		return "", "nomor memuat huruf"
	}
	luar := strings.HasPrefix(raw, "+")
	if strings.HasPrefix(digit, "00") {
		luar, digit = true, strings.TrimLeft(digit, "0")
	}
	if !luar || strings.HasPrefix(digit, "62") {
		digit = NormalizeLeadPhone(digit)
	}
	if len(digit) < 10 || len(digit) > 15 {
		return "", "jumlah angka tidak sesuai nomor WhatsApp"
	}
	return digit, ""
}

type barisKontak struct {
	nomor int // row number in the file, from 1
	sel   []string
}

func (b barisKontak) kosong() bool {
	for _, s := range b.sel {
		if strings.TrimSpace(s) != "" {
			return false
		}
	}
	return true
}

func (b barisKontak) ambil(i int) string {
	if i < 0 || i >= len(b.sel) {
		return ""
	}
	return strings.Join(strings.Fields(b.sel[i]), " ")
}

// bacaKontakFile reads the contacts of an .xlsx or CSV file with a header row.
func bacaKontakFile(data []byte) (models.BroadcastKontakBaca, error) {
	var hasil models.BroadcastKontakBaca
	if len(data) == 0 {
		return hasil, broadcastInvalid("file kosong")
	}
	if len(data) > BroadcastMaxFileKontak {
		return hasil, broadcastInvalid("ukuran file kontak maksimal 5 MB")
	}
	var baris []barisKontak
	var err error
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		baris, err = barisKontakXLSX(data)
	case bytes.HasPrefix(data, []byte("\xd0\xcf\x11\xe0")):
		return hasil, broadcastInvalid("format .xls lama tidak didukung; simpan ulang sebagai .xlsx")
	case bytes.IndexByte(data, 0) >= 0:
		return hasil, broadcastInvalid("format file tidak didukung; pakai Excel (.xlsx) atau CSV UTF-8")
	default:
		baris, err = barisKontakCSV(data)
	}
	if err != nil {
		return hasil, err
	}
	if len(baris) == 0 {
		return hasil, broadcastInvalid("file kosong")
	}
	nomor, nama, program := -1, -1, -1
	for i, h := range baris[0].sel {
		h = strings.Trim(kontakBukan.ReplaceAllString(strings.ToLower(h), "_"), "_")
		switch {
		case nomor < 0 && kontakKolomNomor[h]:
			nomor = i
		case nama < 0 && kontakKolomNama[h]:
			nama = i
		case program < 0 && kontakKolomProgram[h]:
			program = i
		}
	}
	if nomor < 0 {
		return hasil, broadcastInvalid("kolom nomor_wa tidak ditemukan di baris pertama; pakai template yang disediakan")
	}
	if len(baris)-1 > broadcastMaxBarisKontak {
		return hasil, broadcastInvalid(fmt.Sprintf("maksimal %d kontak per file; bagi menjadi beberapa file", broadcastMaxBarisKontak))
	}
	posisi := map[string]int{}
	for _, b := range baris[1:] {
		k := models.BroadcastKontak{Nama: potong(b.ambil(nama), 100), Program: potong(b.ambil(program), 100)}
		var alasan string
		if k.Phone, alasan = nomorKontakImpor(b.ambil(nomor)); alasan != "" {
			hasil.Salah = append(hasil.Salah, models.BroadcastKontakSalah{Baris: b.nomor, Nomor: potong(b.ambil(nomor), 40), Nama: k.Nama, Alasan: alasan})
			continue
		}
		if _, ada := posisi[k.Phone]; ada {
			hasil.Dobel++
			continue
		}
		posisi[k.Phone] = len(hasil.Kontak)
		hasil.Kontak = append(hasil.Kontak, k)
	}
	return hasil, nil
}

func barisKontakXLSX(data []byte) ([]barisKontak, error) {
	rusak := broadcastInvalid("file Excel tidak bisa dibaca; simpan ulang sebagai .xlsx atau CSV")
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{RawCellValue: true, UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 16 << 20})
	if err != nil {
		return nil, rusak
	}
	defer f.Close()
	lembar := ""
	for _, n := range f.GetSheetList() {
		if lembar == "" || strings.EqualFold(n, kontakLembar) {
			lembar = n
		}
	}
	rows, err := f.Rows(lembar)
	if err != nil {
		return nil, rusak
	}
	defer rows.Close()
	out := []barisKontak{}
	for i := 1; rows.Next(); i++ {
		sel, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, rusak
		}
		if b := (barisKontak{nomor: i, sel: sel}); !b.kosong() {
			out = append(out, b)
		}
		if len(out) > broadcastMaxBarisKontak+1 {
			break
		}
	}
	if rows.Error() != nil {
		return nil, rusak
	}
	return out, nil
}

func barisKontakCSV(data []byte) ([]barisKontak, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		// Excel's plain "CSV" is saved in a single-byte Western encoding.
		r := make([]rune, len(data))
		for i, b := range data {
			r[i] = rune(b)
		}
		data = []byte(string(r))
	}
	kepala, _, _ := bytes.Cut(bytes.TrimLeft(data, "\r\n"), []byte("\n"))
	pemisah := ','
	for _, p := range []rune{';', '\t'} {
		if bytes.Count(kepala, []byte(string(p))) > bytes.Count(kepala, []byte(string(pemisah))) {
			pemisah = p
		}
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes = pemisah, -1, true
	out := []barisKontak{}
	for len(out) <= broadcastMaxBarisKontak+1 {
		sel, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, broadcastInvalid("file CSV tidak bisa dibaca; pakai template yang disediakan")
		}
		n, _ := r.FieldPos(0)
		if b := (barisKontak{nomor: n, sel: sel}); !b.kosong() {
			out = append(out, b)
		}
	}
	return out, nil
}

// TemplateKontak builds the Excel template. The examples are on a separate
// sheet, so an untouched example can never receive a message.
func TemplateKontak() ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName(f.GetSheetName(0), kontakLembar); err != nil {
		return nil, err
	}
	const petunjuk = "Petunjuk"
	if _, err := f.NewSheet(petunjuk); err != nil {
		return nil, err
	}
	teks, err := f.NewStyle(&excelize.Style{NumFmt: 49}) // "@": keeps the leading 0 of 0812…
	if err != nil {
		return nil, err
	}
	tebal, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, NumFmt: 49})
	if err != nil {
		return nil, err
	}
	baris := [][]any{
		{"Kolom", "Wajib?", "Keterangan"},
		{"nomor_wa", "Wajib", "Contoh 081234567890 atau 6281234567890. Nomor luar negeri diawali + dan kode negara."},
		{"nama", "Opsional", "Mengisi {nama} di pesan. Kosong = \"Kak\"."},
		{"program", "Opsional", "Mengisi {program} di pesan. Kosong = \"Ruang Sanad\"."},
		{},
		{"Contoh isi lembar Kontak", "", ""},
		{"nomor_wa", "nama", "program"},
		{"081234567890", "Siti Aminah", "Tahsin Reguler"},
		{"6281234567891", "Budi", ""},
		{},
		{"Catatan", "", ""},
		{fmt.Sprintf("Isi kontak di lembar %s, mulai baris 2. Maksimal %d kontak per file.", kontakLembar, broadcastMaxBarisKontak), "", ""},
		{"Nomor dobel, nomor yang salah, dan nomor yang pernah minta berhenti dilewati otomatis.", "", ""},
	}
	langkah := []error{
		f.SetColStyle(kontakLembar, "A:C", teks), f.SetColWidth(kontakLembar, "A", "C", 24),
		f.SetSheetRow(kontakLembar, "A1", &[]any{"nomor_wa", "nama", "program"}), f.SetCellStyle(kontakLembar, "A1", "C1", tebal),
		f.SetColWidth(petunjuk, "A", "B", 24), f.SetColWidth(petunjuk, "C", "C", 80),
	}
	for i, b := range baris {
		langkah = append(langkah, f.SetSheetRow(petunjuk, fmt.Sprintf("A%d", i+1), &b))
	}
	for _, r := range []int{1, 6, 7, 11} {
		langkah = append(langkah, f.SetCellStyle(petunjuk, fmt.Sprintf("A%d", r), fmt.Sprintf("C%d", r), tebal))
	}
	if err := errors.Join(langkah...); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
