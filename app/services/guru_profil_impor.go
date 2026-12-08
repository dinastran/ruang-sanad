package services

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Import of the Google Form "Kelengkapan Profil Guru" (Sheets → File →
// Download → CSV). The file is parsed on the server twice: once for the
// preview, once when applying with the koordinator's row→guru choices, so the
// saved data never comes from the browser.

type guruImporKolom struct {
	timestamp, emailForm, nama, ttl, status, domisili, wa, email, foto, ringkasan, pengalaman, pendidikan, sanad, hafalan, bahasa int
}

func guruImporHeader(h []string) (guruImporKolom, error) {
	k := guruImporKolom{-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1}
	for i, raw := range h {
		c := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff")))
		switch {
		case c == "timestamp" || c == "stempel waktu":
			k.timestamp = i
		case c == "email address" || c == "alamat email":
			k.emailForm = i
		case strings.Contains(c, "nama"):
			k.nama = i
		case strings.Contains(c, "tempat") && strings.Contains(c, "lahir"):
			k.ttl = i
		case strings.Contains(c, "domisili"):
			k.domisili = i
		case strings.Contains(c, "whats") || strings.Contains(c, "nomor"):
			k.wa = i
		case c == "email":
			k.email = i
		case strings.Contains(c, "foto"):
			k.foto = i
		case strings.Contains(c, "summary") || strings.Contains(c, "profil profesional"):
			k.ringkasan = i
		case strings.Contains(c, "pengalaman"):
			k.pengalaman = i
		case strings.Contains(c, "pendidikan"):
			k.pendidikan = i
		case strings.Contains(c, "sanad"):
			k.sanad = i
		case strings.Contains(c, "hafalan"):
			k.hafalan = i
		case strings.Contains(c, "bahasa"):
			k.bahasa = i
		case c == "status":
			k.status = i
		}
	}
	if k.nama < 0 {
		return k, guruProfilErr("Kolom \"Nama Lengkap\" tidak ditemukan; pastikan file CSV diunduh dari spreadsheet jawaban form")
	}
	return k, nil
}

func kolom(rec []string, i int) string {
	if i < 0 || i >= len(rec) {
		return ""
	}
	return strings.TrimSpace(strings.ReplaceAll(rec[i], "\r\n", "\n"))
}

var guruBulan = map[string]int{
	"januari": 1, "jan": 1, "january": 1,
	"februari": 2, "pebruari": 2, "feb": 2, "february": 2,
	"maret": 3, "mar": 3, "march": 3,
	"april": 4, "apr": 4,
	"mei": 5, "may": 5,
	"juni": 6, "jun": 6, "june": 6,
	"juli": 7, "jul": 7, "july": 7,
	"agustus": 8, "agu": 8, "agt": 8, "aug": 8, "august": 8,
	"september": 9, "sep": 9, "sept": 9,
	"oktober": 10, "okt": 10, "oct": 10, "october": 10,
	"november": 11, "nov": 11, "nop": 11,
	"desember": 12, "des": 12, "dec": 12, "december": 12,
}

var reTanggal = regexp.MustCompile(`(?i)(\d{1,2})[\s\-/.]*([a-z]+|\d{1,2})[\s\-/.,]+(\d{4})`)

// parseTTL splits "Lampung, 14 September 1996" into place and YYYY-MM-DD.
func parseTTL(s string) (tempat, tanggal string, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", true
	}
	m := reTanggal.FindStringSubmatchIndex(s)
	if m == nil {
		return s, "", false
	}
	hari, _ := strconv.Atoi(s[m[2]:m[3]])
	bulanRaw := strings.ToLower(s[m[4]:m[5]])
	bulan, err := strconv.Atoi(bulanRaw)
	if err != nil {
		bulan = guruBulan[bulanRaw]
	}
	tahun, _ := strconv.Atoi(s[m[6]:m[7]])
	tempat = strings.Trim(strings.TrimSpace(s[:m[0]]), ",.-/ ")
	t := time.Date(tahun, time.Month(bulan), hari, 0, 0, 0, 0, time.UTC)
	if bulan < 1 || bulan > 12 || t.Day() != hari || t.Month() != time.Month(bulan) {
		return s, "", false
	}
	return tempat, t.Format("2006-01-02"), true
}

func parseStatusNikah(s string) (string, bool) {
	c := strings.ToLower(s)
	switch {
	case strings.TrimSpace(c) == "":
		return "", true
	case strings.Contains(c, "cerai") || strings.Contains(c, "janda") || strings.Contains(c, "duda") ||
		strings.Contains(c, "single mom") || strings.Contains(c, "single parent"):
		return "cerai", true
	case strings.Contains(c, "belum") || strings.Contains(c, "lajang") || strings.Contains(c, "single"):
		return "lajang", true
	case strings.Contains(c, "nikah") || strings.Contains(c, "kawin") || strings.Contains(c, "married"):
		return "menikah", true
	}
	return "", false
}

var (
	reHafalanJuz   = regexp.MustCompile(`(\d+\s*/\s*\d+|\d+(?:[.,]\d+)?)\s*(?:juz|jz)\b`)
	reHafalanAngka = regexp.MustCompile(`^\s*(\d+(?:[.,]\d+)?)\s*$`)
)

// parseHafalan reads an amount of juz: "4 juz", "telah menyetorkan 26 Juz",
// "2,5 juz", "1/2 juz", "20". "Juz 30" or "sedang masuk juz 29" name a juz,
// not an amount, and are not guessed.
func parseHafalan(s string) (*float64, bool) {
	c := strings.ToLower(strings.TrimSpace(s))
	if c == "" || c == "-" {
		return nil, true
	}
	m := reHafalanJuz.FindStringSubmatch(c)
	if m == nil {
		m = reHafalanAngka.FindStringSubmatch(c)
	}
	if m == nil {
		return nil, false
	}
	var v float64
	if a, b, ok := strings.Cut(m[1], "/"); ok {
		x, _ := strconv.ParseFloat(strings.TrimSpace(a), 64)
		y, _ := strconv.ParseFloat(strings.TrimSpace(b), 64)
		if y == 0 {
			return nil, false
		}
		v = x / y
	} else {
		v, _ = strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	}
	if v < 0 || v > 30 {
		return nil, false
	}
	v = float64(int(v*2)) / 2
	return &v, true
}

var reBahasaPisah = regexp.MustCompile(`(?i)[,;/\n&]|\bdan\b`)

func parseBahasa(s string) ([]models.GuruBahasa, bool) {
	out := []models.GuruBahasa{}
	ok := true
	for _, part := range reBahasaPisah.Split(s, -1) {
		c := strings.ToLower(strings.TrimSpace(part))
		if c == "" || c == "-" {
			continue
		}
		tingkat := ""
		if strings.Contains(c, "aktif") && !strings.Contains(c, "pasif") {
			tingkat = "aktif"
		} else if strings.Contains(c, "pasif") {
			tingkat = "pasif"
		}
		nama := c
		for _, w := range []string{"bahasa", "aktif", "pasif", "(", ")", "-"} {
			nama = strings.ReplaceAll(nama, w, " ")
		}
		nama = strings.Join(strings.Fields(nama), " ")
		if nama == "" {
			continue
		}
		if tingkat == "" {
			tingkat, ok = "pasif", false
		}
		r, n := utf8.DecodeRuneInString(nama)
		nama = string(unicode.ToUpper(r)) + nama[n:]
		if utf8.RuneCountInString(nama) > 30 {
			ok = false
			continue
		}
		out = append(out, models.GuruBahasa{Bahasa: nama, Tingkat: tingkat})
	}
	return out, ok
}

func normalisasiWA(s string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	switch {
	case strings.HasPrefix(d, "62"):
		d = "0" + d[2:]
	case strings.HasPrefix(d, "8"):
		d = "0" + d
	}
	return d
}

var guruSapaan = map[string]bool{"ustadz": true, "ustadzah": true, "ust": true, "ustz": true, "ustadzah.": true, "ustaz": true, "ustazah": true}

func normalisasiNamaGuru(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) })
	out := words[:0]
	for _, w := range words {
		if !guruSapaan[w] {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

var reDriveID = regexp.MustCompile(`(?:id=|/d/)([A-Za-z0-9_-]{10,})`)

func driveFileID(link string) string {
	if m := reDriveID.FindStringSubmatch(link); m != nil {
		return m[1]
	}
	return ""
}

func potong(s string, maks int) string {
	if utf8.RuneCountInString(s) <= maks {
		return s
	}
	return string([]rune(s)[:maks])
}

type guruImporCalon struct {
	id                 int64
	nama, noWa, email  string
	foto               string
	aktif, profilSudah bool
}

// bacaImpor parses the CSV and matches each answer to a guru.
func (s *GuruProfilService) bacaImpor(ctx context.Context, r io.Reader) ([]models.GuruImporBaris, []guruImporCalon, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	recs, err := cr.ReadAll()
	if err != nil {
		return nil, nil, guruProfilErr("File CSV tidak bisa dibaca: " + err.Error())
	}
	if len(recs) < 2 {
		return nil, nil, guruProfilErr("File CSV tidak berisi jawaban")
	}
	if len(recs) > 2001 {
		return nil, nil, guruProfilErr("Maksimal 2000 baris per impor")
	}
	k, err := guruImporHeader(recs[0])
	if err != nil {
		return nil, nil, err
	}
	gurus, err := s.querier.ListGuruUntukImpor(ctx)
	if err != nil {
		return nil, nil, err
	}
	calon := make([]guruImporCalon, 0, len(gurus))
	byEmail, byWA, byNama := map[string][]int{}, map[string][]int{}, map[string][]int{}
	for i, g := range gurus {
		c := guruImporCalon{id: g.ID, nama: g.Nama, noWa: g.NoWa, email: g.Email, foto: g.Foto, aktif: g.IsAktif == 1, profilSudah: g.ProfilUpdatedAt != ""}
		calon = append(calon, c)
		if e := strings.ToLower(strings.TrimSpace(g.Email)); e != "" {
			byEmail[e] = append(byEmail[e], i)
		}
		if w := normalisasiWA(g.NoWa); len(w) >= 9 {
			byWA[w] = append(byWA[w], i)
		}
		if n := normalisasiNamaGuru(g.Nama); n != "" {
			byNama[n] = append(byNama[n], i)
		}
	}
	unik := func(m map[string][]int, key string) int {
		if idx := m[key]; len(idx) == 1 {
			return idx[0]
		}
		return -1
	}

	baris := make([]models.GuruImporBaris, 0, len(recs)-1)
	for i, rec := range recs[1:] {
		nama := kolom(rec, k.nama)
		if nama == "" {
			continue
		}
		b := models.GuruImporBaris{Baris: i + 2, Timestamp: kolom(rec, k.timestamp), Nama: nama, Peringatan: []string{}}
		b.Email = strings.ToLower(kolom(rec, k.email))
		if b.Email == "" {
			b.Email = strings.ToLower(kolom(rec, k.emailForm))
		}
		b.NoWa = normalisasiWA(kolom(rec, k.wa))
		b.FotoDrive = kolom(rec, k.foto)
		if i := strings.IndexAny(b.FotoDrive, ", \n"); i > 0 {
			b.FotoDrive = b.FotoDrive[:i] // several uploads: take the first
		}

		p := models.GuruProfil{Bahasa: []models.GuruBahasa{}}
		ttl := kolom(rec, k.ttl)
		var ok bool
		if p.TempatLahir, p.TanggalLahir, ok = parseTTL(ttl); !ok {
			b.Peringatan = append(b.Peringatan, "Tanggal lahir tidak terbaca dari \""+ttl+"\"; disimpan sebagai tempat lahir, isi tanggalnya manual")
		}
		p.TempatLahir = potong(p.TempatLahir, 100)
		st := kolom(rec, k.status)
		if p.StatusNikah, ok = parseStatusNikah(st); !ok {
			b.Peringatan = append(b.Peringatan, "Status \""+st+"\" bukan status pernikahan; dikosongkan")
		}
		p.Domisili = potong(kolom(rec, k.domisili), 200)
		p.Ringkasan = potong(kolom(rec, k.ringkasan), 2000)
		p.PengalamanMengajar = potong(kolom(rec, k.pengalaman), 4000)
		p.RiwayatPendidikan = potong(kolom(rec, k.pendidikan), 4000)
		p.Sanad = kolom(rec, k.sanad)
		haf := kolom(rec, k.hafalan)
		if p.HafalanJuz, ok = parseHafalan(haf); !ok {
			b.Peringatan = append(b.Peringatan, "Hafalan \""+haf+"\" tidak terbaca sebagai jumlah juz; teksnya disimpan di kolom sanad")
			p.Sanad = strings.TrimSpace(p.Sanad + "\nHafalan (isian form): " + haf)
		}
		p.Sanad = potong(p.Sanad, 4000)
		bhs := kolom(rec, k.bahasa)
		if p.Bahasa, ok = parseBahasa(bhs); !ok {
			b.Peringatan = append(b.Peringatan, "Bahasa \""+bhs+"\": tingkat aktif/pasif tidak jelas, cek lagi")
		}
		b.Profil = p

		idx, cara := -1, ""
		if b.Email != "" {
			if idx = unik(byEmail, b.Email); idx >= 0 {
				cara = "email"
			}
		}
		if idx < 0 && len(b.NoWa) >= 9 {
			if idx = unik(byWA, b.NoWa); idx >= 0 {
				cara = "no_wa"
			}
		}
		if idx < 0 {
			if idx = unik(byNama, normalisasiNamaGuru(nama)); idx >= 0 {
				cara = "nama"
			}
		}
		if idx < 0 {
			// one guru whose name contains, or is contained in, the answer's name
			n := normalisasiNamaGuru(nama)
			hit := -1
			for j, c := range calon {
				cn := normalisasiNamaGuru(c.nama)
				if len(cn) >= 5 && len(n) >= 5 && (strings.Contains(cn, n) || strings.Contains(n, cn)) {
					if hit >= 0 {
						hit = -2
						break
					}
					hit = j
				}
			}
			if hit >= 0 {
				idx, cara = hit, "nama_mirip"
			}
		}
		if idx >= 0 {
			b.GuruID, b.GuruNama, b.Cocok, b.ProfilSudah = calon[idx].id, calon[idx].nama, cara, calon[idx].profilSudah
		}
		baris = append(baris, b)
	}
	tandaiDiganti(baris)
	return baris, calon, nil
}

func guruImporWaktu(ts string) time.Time {
	for _, f := range []string{"02/01/2006 15:04:05", "2/1/2006 15:04:05", "1/2/2006 15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(f, ts); err == nil {
			return t
		}
	}
	return time.Time{}
}

// tandaiDiganti marks older answers of a guru who answered more than once.
func tandaiDiganti(baris []models.GuruImporBaris) {
	terbaru := map[int64]int{}
	for i, b := range baris {
		b.Diganti = false
		baris[i] = b
		if b.GuruID == 0 {
			continue
		}
		if j, ok := terbaru[b.GuruID]; ok {
			if !guruImporWaktu(b.Timestamp).Before(guruImporWaktu(baris[j].Timestamp)) {
				baris[j].Diganti = true
				terbaru[b.GuruID] = i
			} else {
				baris[i].Diganti = true
			}
			continue
		}
		terbaru[b.GuruID] = i
	}
}

// PratinjauImpor parses the CSV and shows which guru each answer goes to.
func (s *GuruProfilService) PratinjauImpor(ctx context.Context, r io.Reader) (*models.GuruImporPratinjau, error) {
	baris, calon, err := s.bacaImpor(ctx, r)
	if err != nil {
		return nil, err
	}
	out := &models.GuruImporPratinjau{Baris: baris, Guru: make([]models.GuruImporGuru, 0, len(calon))}
	for _, c := range calon {
		out.Guru = append(out.Guru, models.GuruImporGuru{ID: c.id, Nama: c.nama, IsAktif: c.aktif})
	}
	for _, b := range baris {
		if b.GuruID > 0 {
			out.Cocok++
		} else {
			out.TidakCocok++
		}
	}
	return out, nil
}

// TerapkanImpor saves the answers. pilihan maps a spreadsheet row to the
// guru chosen in the preview (0 = skip); rows missing from pilihan keep the
// automatic match. When one guru gets several answers the newest wins.
// Profile fields are overwritten by non-empty answers; no_wa, email and foto
// are only filled when the guru has none.
func (s *GuruProfilService) TerapkanImpor(ctx context.Context, actorID int64, r io.Reader, pilihan map[int]int64, unduhFoto bool) (*models.GuruImporHasil, error) {
	baris, calon, err := s.bacaImpor(ctx, r)
	if err != nil {
		return nil, err
	}
	byID := map[int64]guruImporCalon{}
	for _, c := range calon {
		byID[c.id] = c
	}
	for i, b := range baris {
		if gid, ok := pilihan[b.Baris]; ok {
			if _, ada := byID[gid]; gid != 0 && !ada {
				return nil, guruProfilErr(fmt.Sprintf("Baris %d: guru tidak ditemukan", b.Baris))
			}
			baris[i].GuruID = gid
		}
	}
	tandaiDiganti(baris)

	hasil := &models.GuruImporHasil{FotoGagal: []string{}}
	type fotoJob struct {
		guruID   int64
		nama, id string
	}
	var jobs []fotoJob
	for _, b := range baris {
		if b.GuruID == 0 || b.Diganti {
			hasil.Dilewati++
			continue
		}
		g := byID[b.GuruID]
		p, err := s.Get(ctx, b.GuruID)
		if err != nil {
			return nil, err
		}
		gabung(&p, b.Profil)
		if p, err = s.normalisasi(p); err != nil {
			return nil, guruProfilErr(fmt.Sprintf("Baris %d (%s): %s", b.Baris, b.Nama, err.Error()))
		}
		if err := s.simpan(ctx, actorID, b.GuruID, p, "impor_form"); err != nil {
			return nil, err
		}
		noWa, email := g.noWa, g.email
		if strings.TrimSpace(noWa) == "" {
			noWa = b.NoWa
		}
		if strings.TrimSpace(email) == "" && strings.Contains(b.Email, "@") {
			email = b.Email
		}
		if noWa != g.noWa || email != g.email {
			if err := s.querier.UpdateGuruKontakFoto(ctx, queriesKontakFoto(noWa, email, g.foto, b.GuruID)); err != nil {
				return nil, err
			}
		}
		hasil.Diperbarui++
		if unduhFoto && g.foto == "" {
			if id := driveFileID(b.FotoDrive); id != "" {
				jobs = append(jobs, fotoJob{b.GuruID, g.nama, id})
			}
		}
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for _, j := range jobs {
		wg.Add(1)
		go func(j fotoJob) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			err := s.unduhFotoDrive(ctx, j.guruID, j.id)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				hasil.FotoGagal = append(hasil.FotoGagal, j.nama)
			} else {
				hasil.FotoDiunduh++
			}
		}(j)
	}
	wg.Wait()
	sort.Strings(hasil.FotoGagal)
	return hasil, nil
}

// gabung copies the non-empty answers of the form onto the saved profile.
func gabung(p *models.GuruProfil, f models.GuruProfil) {
	set := func(dst *string, v string) {
		if strings.TrimSpace(v) != "" {
			*dst = v
		}
	}
	set(&p.TempatLahir, f.TempatLahir)
	set(&p.TanggalLahir, f.TanggalLahir)
	set(&p.StatusNikah, f.StatusNikah)
	set(&p.Domisili, f.Domisili)
	set(&p.Ringkasan, f.Ringkasan)
	set(&p.PengalamanMengajar, f.PengalamanMengajar)
	set(&p.RiwayatPendidikan, f.RiwayatPendidikan)
	set(&p.Sanad, f.Sanad)
	if f.HafalanJuz != nil {
		p.HafalanJuz = f.HafalanJuz
	}
	if len(f.Bahasa) > 0 {
		p.Bahasa = f.Bahasa
	}
}

// driveUnduhURL is replaced in tests.
var driveUnduhURL = func(id string) string {
	return "https://drive.google.com/uc?export=download&id=" + url.QueryEscape(id)
}

// unduhFotoDrive fetches a form photo. It only works when the file is shared
// "anyone with the link"; a private file returns a sign-in page, which fails
// the image check.
func (s *GuruProfilService) unduhFotoDrive(ctx context.Context, guruID int64, fileID string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, driveUnduhURL(fileID), nil)
	if err != nil {
		return err
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("drive: status %d", resp.StatusCode)
	}
	data, _, ext, err := bacaFile(resp.Body, guruFotoMaks*3, guruFotoTipe)
	if err != nil {
		return err
	}
	g, err := s.querier.GuruGetByID(ctx, guruID)
	if err != nil {
		return err
	}
	if g.Foto != "" {
		return errors.New("foto sudah ada")
	}
	_, err = s.tulisFoto(ctx, guruID, "", data, ext)
	return err
}

func queriesKontakFoto(noWa, email, foto string, id int64) queries.UpdateGuruKontakFotoParams {
	return queries.UpdateGuruKontakFotoParams{NoWa: noWa, Email: email, Foto: foto, ID: id}
}
