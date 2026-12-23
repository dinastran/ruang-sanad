// Package ijazahpdf prints the certificates of the Al-Fatihah short program:
// Ijazah Samai (1 page) and Ijazah Qiroah IWQ (2 pages). The Canva templates
// are imported as vector pages; names, photos, signature and date are drawn on
// their blank spots. It knows nothing about the database.
package ijazahpdf

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/go-pdf/fpdf/contrib/gofpdi"
	"github.com/go-text/typesetting/font"
)

const (
	Samai = "samai"
	IWQ   = "iwq"
)

// To replace a template, export the design from Canva as an A4 PDF over the
// file here. Moved blank spots need new positions in cetakSamai/cetakIWQ.
var (
	//go:embed aset/samai.pdf
	templateSamai []byte
	//go:embed aset/iwq.pdf
	templateIWQ []byte
	// The institution's stamp. The Samai template already has it printed.
	//go:embed aset/cap.png
	capLembaga []byte
)

// A4 as exported by Canva: 595.5 × 842.25 pt.
const (
	lebarA4  = 595.5 * mmPerPt
	tinggiA4 = 842.25 * mmPerPt
)

type Guru struct {
	Nama     string // Latin, caption under the photo
	NamaArab string
	Foto     []byte // JPEG 3:4 (IWQ)
	TTD      []byte // PNG with a transparent background
	// The mujiz's own teacher, next to them on the IWQ certificate.
	NamaSyaikh string // Latin
	FotoSyaikh []byte // JPEG 3:4
}

type Data struct {
	NamaLengkap string // Latin, without bin/binti
	NamaIjazah  string // Latin, "Nama bin/binti Ayah"
	NamaArab    string
	Foto        []byte // JPEG 3:4 (IWQ)
	Guru        Guru
	Tanggal     time.Time
}

type halaman struct {
	pdf          *fpdf.Fpdf
	tebal, biasa *font.Face
	template     io.ReadSeeker
	imp          *gofpdi.Importer
	err          error
}

var (
	hitam = [3]int{24, 24, 24}
	abu   = [3]int{74, 66, 48}
	emas  = [3]int{138, 109, 20}
)

// Buat prints one certificate. Empty fields leave their spot blank.
func Buat(jenis string, d Data) (out []byte, err error) {
	// The template importer panics on a damaged file.
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("template ijazah %s: %v", jenis, r)
		}
	}()
	f, err := muatFont()
	if err != nil {
		return nil, err
	}
	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "mm", Size: fpdf.SizeType{Wd: lebarA4, Ht: tinggiA4}})
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetCreator("Ruang Sanad", true)
	h := &halaman{pdf: pdf, tebal: font.NewFace(f[0]), biasa: font.NewFace(f[1]), imp: gofpdi.NewImporter()}
	switch jenis {
	case Samai:
		pdf.SetTitle("Ijazah Samai "+d.NamaLengkap, true)
		h.template = bytes.NewReader(templateSamai)
		h.cetakSamai(d)
	case IWQ:
		pdf.SetTitle("Ijazah Qiroah IWQ "+d.NamaIjazah, true)
		h.template = bytes.NewReader(templateIWQ)
		h.cetakIWQ(d)
	default:
		return nil, errors.New("jenis ijazah tidak dikenal")
	}
	if h.err != nil {
		return nil, h.err
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (h *halaman) buka(n int) {
	h.pdf.AddPage()
	id := h.imp.ImportPageFromStream(h.pdf, &h.template, n, "/MediaBox")
	h.imp.UseImportedTemplate(h.pdf, id, 0, 0, lebarA4, tinggiA4)
}

// Positions are in mm from the page's top left, measured on the templates.

func (h *halaman) cetakSamai(d Data) {
	h.buka(1)
	h.tulis(d.Guru.NamaArab, tempat{x: 105, y: 104.6, lebar: 165, pt: 17, ptMin: 11, arab: true, tebal: true, warna: hitam})
	h.tulis(d.NamaArab, tempat{x: 105, y: 120.5, lebar: 165, pt: 15, ptMin: 10, arab: true, tebal: true, warna: hitam})
	h.tulis(d.NamaLengkap, tempat{x: 105, y: 126.3, lebar: 120, pt: 8, ptMin: 6, warna: abu})
	h.tulis(d.Guru.NamaArab, tempat{x: 105, y: 238.8, lebar: 150, pt: 14, ptMin: 10, arab: true, tebal: true, warna: hitam})
	h.tahrir(d.Tanggal, 246.3)
	h.gambar(d.Guru.TTD, "PNG", 95, 256, 42, 18)
	h.tulis(d.Guru.NamaArab, tempat{x: 107, y: 278.6, lebar: 130, pt: 12, ptMin: 9, arab: true, tebal: true, warna: hitam})
}

func (h *halaman) cetakIWQ(d Data) {
	h.buka(1)
	// Read from the right, like the sanad: teacher's teacher, mujiz, student.
	const yFoto = 7
	h.foto(d.Guru.FotoSyaikh, d.Guru.NamaSyaikh, 164, yFoto, 30)
	h.foto(d.Guru.Foto, d.Guru.Nama, 133, yFoto, 30)
	h.foto(d.Foto, d.NamaIjazah, 36, yFoto, 52)
	h.tulis(d.Guru.NamaArab, tempat{x: 105, y: 97.9, lebar: 160, pt: 14, ptMin: 10, arab: true, tebal: true, warna: hitam})
	h.tulis(d.NamaArab, tempat{x: 105, y: 111.4, lebar: 160, pt: 12.5, ptMin: 9, arab: true, tebal: true, warna: hitam})
	h.tahrir(d.Tanggal, 251.7)
	h.gambar(capLembaga, "PNG", 78, 263, 15.5, 14)
	h.gambar(d.Guru.TTD, "PNG", 95, 261.5, 42, 18)
	h.tulis(d.Guru.NamaArab, tempat{x: 105, y: 284.5, lebar: 130, pt: 12, ptMin: 9, arab: true, tebal: true, warna: hitam})

	h.buka(2)
	h.tulis(d.Guru.NamaArab, tempat{x: 62.2, y: 264.1, lebar: 76, pt: 13, ptMin: 9, arab: true, tebal: true, warna: hitam})
	h.tulis(d.NamaArab, tempat{x: 62.9, y: 276.1, lebar: 76, pt: 12, ptMin: 9, arab: true, tebal: true, warna: hitam})
	h.gambar(capLembaga, "PNG", 146, 276.5, 13, 11.5)
	h.gambar(d.Guru.TTD, "PNG", 161, 276, 36, 13)
	h.tulis(d.Guru.NamaArab, tempat{x: 172, y: 291.6, lebar: 60, pt: 10, ptMin: 8, arab: true, tebal: true, warna: hitam})
}

// tahrir writes "written on <day> <date>", centred above the signature.
func (h *halaman) tahrir(t time.Time, y float64) {
	if !t.IsZero() {
		h.tulis("تحريرا في "+TanggalArab(t), tempat{x: 105, y: y, lebar: 120, pt: 11, arab: true, warna: emas})
	}
}

const (
	lebarFoto  = 25.5
	tinggiFoto = lebarFoto * 4 / 3
)

// foto places a 3:4 photo with a thin gold frame and the name under it.
// Without a photo the spot stays empty.
func (h *halaman) foto(data []byte, nama string, x, y, lebarNama float64) {
	if len(data) == 0 {
		return
	}
	h.gambar(data, "JPG", x, y, lebarFoto, tinggiFoto)
	h.pdf.SetDrawColor(184, 137, 43)
	h.pdf.SetLineWidth(0.7)
	h.pdf.Rect(x, y, lebarFoto, tinggiFoto, "D")
	h.tulis(nama, tempat{x: x + lebarFoto/2, y: y + tinggiFoto + 3.4, lebar: lebarNama, pt: 7.5, ptMin: 6.8, ptDua: 6.8, warna: hitam})
}

// gambar fits an image inside the box, centred, keeping its proportions.
func (h *halaman) gambar(data []byte, tipe string, x, y, w, t float64) {
	if len(data) == 0 || h.err != nil {
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width == 0 || cfg.Height == 0 {
		h.err = errors.New("gambar ijazah tidak bisa dibaca")
		return
	}
	skala := min(w/float64(cfg.Width), t/float64(cfg.Height))
	gw, gt := float64(cfg.Width)*skala, float64(cfg.Height)*skala
	opt := fpdf.ImageOptions{ImageType: tipe}
	nama := fmt.Sprintf("%s-%p", tipe, &data[0])
	h.pdf.RegisterImageOptionsReader(nama, opt, bytes.NewReader(data))
	h.pdf.ImageOptions(nama, x+(w-gw)/2, y+(t-gt)/2, gw, gt, false, opt, 0, "")
}

var bulanArab = [...]string{"يناير", "فبراير", "مارس", "أبريل", "مايو", "يونيو", "يوليو", "أغسطس", "سبتمبر", "أكتوبر", "نوفمبر", "ديسمبر"}

func angkaArab(n int) string {
	return strings.Map(func(r rune) rune { return r - '0' + '٠' }, strconv.Itoa(n))
}

var hariArab = [...]string{"الأحد", "الاثنين", "الثلاثاء", "الأربعاء", "الخميس", "الجمعة", "السبت"}

// TanggalArab writes a day and Gregorian date in Arabic:
// "يوم الثلاثاء ٨ ديسمبر ٢٠٢٦ م".
func TanggalArab(t time.Time) string {
	return "يوم " + hariArab[t.Weekday()] + " " + angkaArab(t.Day()) + " " + bulanArab[t.Month()-1] + " " + angkaArab(t.Year()) + " م"
}
