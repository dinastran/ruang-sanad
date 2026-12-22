package ijazahpdf

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"
	"sync"
	"unicode"

	"github.com/go-pdf/fpdf"
	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// PDF viewers do not join Arabic letters by themselves, so names are shaped
// with HarfBuzz and drawn as outlines instead of PDF text.

var (
	//go:embed aset/Amiri-Bold.ttf
	amiriBold []byte
	//go:embed aset/Amiri-Regular.ttf
	amiriRegular []byte

	muatFont = sync.OnceValues(func() ([2]*font.Font, error) {
		var out [2]*font.Font
		for i, data := range [][]byte{amiriBold, amiriRegular} {
			f, err := font.ParseTTF(bytes.NewReader(data))
			if err != nil {
				return out, fmt.Errorf("font ijazah: %w", err)
			}
			out[i] = f.Font
		}
		return out, nil
	})
)

const mmPerPt = 25.4 / 72

// HurufError: the text has a character the certificate font cannot draw.
type HurufError struct{ Teks string }

func (e *HurufError) Error() string {
	return fmt.Sprintf("Ada huruf yang tidak bisa dicetak di ijazah pada tulisan \"%s\"", e.Teks)
}

type glyph struct {
	id   font.GID
	x, y float64 // em units from the line's left end and baseline
}

// baris is one shaped line; positions and width are in em.
type baris struct {
	face  *font.Face
	glyph []glyph
	lebar float64
}

// potongan splits RTL text into runs: digits read left to right even inside
// Arabic text.
func potongan(r []rune) [][2]int {
	var out [][2]int
	for i := 0; i < len(r); {
		j := i + 1
		for j < len(r) && unicode.IsDigit(r[j]) == unicode.IsDigit(r[i]) {
			j++
		}
		out = append(out, [2]int{i, j})
		i = j
	}
	return out
}

func susun(face *font.Face, s string, arab bool) (baris, error) {
	const ukuran = 1000
	r := []rune(s)
	b := baris{face: face}
	runs := [][2]int{{0, len(r)}}
	if arab {
		runs = potongan(r)
	}
	em := func(v fixed.Int26_6) float64 { return float64(v) / 64 / ukuran }
	var hb shaping.HarfbuzzShaper
	// Arabic lines are laid out from the last run (leftmost) to the first.
	for n := range runs {
		run := runs[n]
		in := shaping.Input{Text: r, RunStart: run[0], RunEnd: run[1], Face: face, Size: fixed.I(ukuran),
			Direction: di.DirectionLTR, Script: language.Latin, Language: "id"}
		if arab {
			run = runs[len(runs)-1-n]
			in.RunStart, in.RunEnd, in.Script, in.Language = run[0], run[1], language.Arabic, "ar"
			if !unicode.IsDigit(r[run[0]]) {
				in.Direction = di.DirectionRTL
			}
		}
		for _, g := range hb.Shape(in).Glyphs {
			if g.GlyphID == 0 {
				return b, &HurufError{Teks: s}
			}
			b.glyph = append(b.glyph, glyph{id: g.GlyphID, x: b.lebar + em(g.XOffset), y: em(g.YOffset)})
			b.lebar += em(g.Advance)
		}
	}
	return b, nil
}

// gambar draws the line with its left end at x (mm), baseline y, size in pt.
func (b baris) gambar(p *fpdf.Fpdf, x, y, pt float64) {
	mm := pt * mmPerPt
	k := mm / float64(b.face.Upem())
	for _, g := range b.glyph {
		o, ok := b.face.GlyphData(g.id).(font.GlyphOutline)
		if !ok || len(o.Segments) == 0 {
			continue
		}
		titik := func(q ot.SegmentPoint) (float64, float64) {
			return x + g.x*mm + float64(q.X)*k, y - g.y*mm - float64(q.Y)*k
		}
		for _, sg := range o.Segments {
			x1, y1 := titik(sg.Args[0])
			switch sg.Op {
			case ot.SegmentOpMoveTo:
				p.MoveTo(x1, y1)
			case ot.SegmentOpLineTo:
				p.LineTo(x1, y1)
			case ot.SegmentOpQuadTo:
				x2, y2 := titik(sg.Args[1])
				p.CurveTo(x1, y1, x2, y2)
			case ot.SegmentOpCubeTo:
				x2, y2 := titik(sg.Args[1])
				x3, y3 := titik(sg.Args[2])
				p.CurveBezierCubicTo(x1, y1, x2, y2, x3, y3)
			}
		}
		p.DrawPath("F")
	}
}

// tempat is where a text goes: centred on (x, y) mm, at most lebar mm wide.
type tempat struct {
	x, y, lebar float64
	pt, ptMin   float64 // preferred size, and the smallest before wrapping
	ptDua       float64 // largest size on two lines; 0 = 72% of pt
	arab, tebal bool
	rataKanan   bool // x is the right end instead of the centre
	warna       [3]int
}

// belahDua splits a text into two lines of similar length.
func belahDua(s string) []string {
	kata := strings.Fields(s)
	if len(kata) < 2 {
		return []string{s}
	}
	pilih, selisih := 1, len(s)
	for i := 1; i < len(kata); i++ {
		a, b := len(strings.Join(kata[:i], " ")), len(strings.Join(kata[i:], " "))
		if d := max(a-b, b-a); d < selisih {
			pilih, selisih = i, d
		}
	}
	return []string{strings.Join(kata[:pilih], " "), strings.Join(kata[pilih:], " ")}
}

// tulis draws s in its place: shrunk to fit, then on two lines when one line
// would become too small to read.
func (h *halaman) tulis(s string, t tempat) {
	s = strings.TrimSpace(s)
	if s == "" || h.err != nil {
		return
	}
	face := h.biasa
	if t.tebal {
		face = h.tebal
	}
	teks := []string{s}
	var garis []baris
	var pt float64
	for {
		garis, pt = garis[:0], t.pt
		for _, x := range teks {
			b, err := susun(face, x, t.arab)
			if err != nil {
				h.err = err
				return
			}
			garis = append(garis, b)
			if muat := t.lebar / (b.lebar * mmPerPt); muat < pt {
				pt = muat
			}
		}
		if len(teks) > 1 {
			dua := t.ptDua
			if dua == 0 {
				dua = t.pt * 0.72 // two lines share the space of one
			}
			pt = min(pt, dua)
			break
		}
		dua := belahDua(s)
		if pt >= t.ptMin || len(dua) == 1 {
			break
		}
		teks = dua
	}
	h.pdf.SetFillColor(t.warna[0], t.warna[1], t.warna[2])
	turun, jarak := 0.3, 1.35 // em: optical centre to baseline, line spacing
	if !t.arab {
		turun, jarak = 0.24, 1.1
	}
	mm := pt * mmPerPt
	y := t.y + turun*mm - float64(len(garis)-1)*jarak*mm/2
	for _, b := range garis {
		x := t.x - b.lebar*mm/2
		if t.rataKanan {
			x = t.x - b.lebar*mm
		}
		b.gambar(h.pdf, x, y, pt)
		y += jarak * mm
	}
}

// CekHuruf reports whether the certificate font can print s.
func CekHuruf(s string, arab bool) error {
	f, err := muatFont()
	if err != nil {
		return err
	}
	i := 1 // names in Latin use the regular face
	if arab {
		i = 0
	}
	_, err = susun(font.NewFace(f[i]), s, arab)
	return err
}
