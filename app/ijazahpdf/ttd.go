package ijazahpdf

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"

	xdraw "golang.org/x/image/draw"
)

var (
	ErrTTDFormat = errors.New("Tanda tangan harus berupa gambar PNG atau JPG")
	ErrTTDUkuran = errors.New("Gambar tanda tangan terlalu kecil atau terlalu besar")
	ErrTTDKosong = errors.New("Tanda tangan tidak terbaca. Pakai foto tanda tangan tinta gelap di kertas putih polos, tanpa benda lain di sekitarnya.")
)

const ttdLebarMaks = 1400

// SiapkanTTD turns a signature image into a cropped PNG with a transparent
// background. A photo of a signature on paper is accepted: the paper (also
// when unevenly lit) becomes transparent, the ink keeps its colour.
func SiapkanTTD(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrTTDFormat
	}
	if cfg.Width < 60 || cfg.Height < 20 || cfg.Width*cfg.Height > 25_000_000 {
		return nil, ErrTTDUkuran
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrTTDFormat
	}
	w, t := cfg.Width, cfg.Height
	if w > ttdLebarMaks {
		w, t = ttdLebarMaks, max(1, t*ttdLebarMaks/w)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, t))
	xdraw.CatmullRom.Scale(img, img.Bounds(), src, src.Bounds(), draw.Src, nil)

	bening := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] < 128 {
			bening++
		}
	}
	if bening*10 < w*t { // no transparent background yet
		hapusKertas(img)
	}

	// Crop to the ink; a row or column needs a few ink pixels to count.
	kolom, garis, tinta := make([]int, w), make([]int, t), 0
	for y := range t {
		for x := range w {
			if img.Pix[img.PixOffset(x, y)+3] > 110 {
				kolom[x]++
				garis[y]++
				tinta++
			}
		}
	}
	if tinta*2000 < w*t || tinta*5 > w*t*2 {
		return nil, ErrTTDKosong
	}
	ada := func(n int) bool { return n >= 2 }
	akhir := func(xs []int) int {
		for i := len(xs) - 1; i >= 0; i-- {
			if ada(xs[i]) {
				return i
			}
		}
		return -1
	}
	x0, x1, y0, y1 := slices.IndexFunc(kolom, ada), akhir(kolom), slices.IndexFunc(garis, ada), akhir(garis)
	if x0 < 0 || y0 < 0 || x1-x0 < 10 || y1-y0 < 5 {
		return nil, ErrTTDKosong
	}
	const tepi = 4
	r := image.Rect(x0-tepi, y0-tepi, x1+tepi+1, y1+tepi+1).Intersect(img.Bounds())
	hasil := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(hasil, hasil.Bounds(), img, r.Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, hasil); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// hapusKertas makes everything about as bright as its surroundings
// transparent. The paper brightness is estimated per tile, so shadows on a
// phone photo do not turn into grey patches.
func hapusKertas(img *image.NRGBA) {
	w, t := img.Rect.Dx(), img.Rect.Dy()
	terang := func(x, y int) float64 {
		c := img.NRGBAAt(x, y)
		return 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
	}
	petak := max(16, w/20)
	nx, ny := (w+petak-1)/petak, (t+petak-1)/petak
	kertas := make([]float64, nx*ny)
	for j := range ny {
		for i := range nx {
			var v []float64
			for y := j * petak; y < min(t, (j+1)*petak); y += 2 {
				for x := i * petak; x < min(w, (i+1)*petak); x += 2 {
					v = append(v, terang(x, y))
				}
			}
			slices.Sort(v)
			kertas[j*nx+i] = max(1, v[len(v)*85/100])
		}
	}
	// Bilinear between tile centres.
	latar := func(x, y int) float64 {
		fx := min(max(float64(x)/float64(petak)-0.5, 0), float64(nx-1))
		fy := min(max(float64(y)/float64(petak)-0.5, 0), float64(ny-1))
		i, j := int(fx), int(fy)
		i2, j2 := min(i+1, nx-1), min(j+1, ny-1)
		fx, fy = fx-float64(i), fy-float64(j)
		return (kertas[j*nx+i]*(1-fx)+kertas[j*nx+i2]*fx)*(1-fy) + (kertas[j2*nx+i]*(1-fx)+kertas[j2*nx+i2]*fx)*fy
	}
	const kosong, penuh = 0.86, 0.58 // brightness relative to the paper
	for y := range t {
		for x := range w {
			a := min(max((kosong-terang(x, y)/latar(x, y))/(kosong-penuh), 0), 1)
			c := img.NRGBAAt(x, y)
			img.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, uint8(a * 255)})
		}
	}
}
