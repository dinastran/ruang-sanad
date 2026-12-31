package services

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // DecodeConfig for the 3x4 photo
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Certificate (ijazah) data for short-program participants who passed.
// An admin marks participants lulus on the program page; each gets a private
// link /ijazah/:token where they fill in their full name, father's name
// (bin/binti follows the recorded gender), their name in Arabic script and a
// formal 3x4 photo. Admins approve (which locks the data) or send it back
// with a reason, and export the approved data plus photos as one ZIP for the
// certificate designer. Photos are private files, never public URLs.

var (
	ErrIjazahTidakAda   = errors.New("Link data ijazah tidak dikenal. Pastikan link dari admin disalin lengkap.")
	ErrIjazahTerkunci   = errors.New("Data ijazah sudah disetujui admin dan tidak bisa diubah lagi. Hubungi admin bila ada yang perlu dibetulkan.")
	ErrIjazahBukanAktif = errors.New("Pendaftaran program ini tidak aktif lagi. Silakan hubungi admin Ruang Sanad.")
)

// IjazahError is a validation message safe to show to the user.
type IjazahError struct{ msg string }

func (e *IjazahError) Error() string { return e.msg }

func ijazahErr(format string, a ...any) error { return &IjazahError{msg: fmt.Sprintf(format, a...)} }

const (
	ijazahFotoMaks     = 3 << 20
	ijazahFotoMinLebar = 300 // px; 300×400 is about 3x4 cm at 250 dpi
	ijazahNamaMaks     = 80
	ijazahArabMaks     = 120
	ijazahAlasanMaks   = 300
)

type ProgramIjazahService struct {
	querier *queries.Querier
	fotoDir string // private
	now     func() time.Time
	// bc prepares the draft broadcast that sends the private links; nil
	// when WhatsApp broadcast is not set up.
	bc   *BroadcastService
	bcMu sync.Mutex
}

// SetBroadcast lets the service prepare link broadcasts as drafts.
func (s *ProgramIjazahService) SetBroadcast(bc *BroadcastService) { s.bc = bc }

func NewProgramIjazahService(q *queries.Querier, fotoDir string) *ProgramIjazahService {
	return &ProgramIjazahService{querier: q, fotoDir: fotoDir, now: time.Now}
}

// --- Names -------------------------------------------------------------------------

var (
	ijazahLatin   = regexp.MustCompile(`^[\p{Latin}][\p{Latin}\p{M} .'’-]*$`)
	ijazahBinKata = regexp.MustCompile(`(?i)(^|\s)(bin|binti|bint)(\s|$)`)
)

func rapikanNama(s string) string { return strings.Join(strings.Fields(s), " ") }

func cekNamaLatin(label, s string) error {
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return ijazahErr("%s wajib diisi", label)
	}
	if n < 2 || n > ijazahNamaMaks {
		return ijazahErr("%s harus 2–%d huruf", label, ijazahNamaMaks)
	}
	if !ijazahLatin.MatchString(s) {
		return ijazahErr("%s hanya boleh huruf Latin, spasi, titik, tanda petik, dan tanda hubung", label)
	}
	return nil
}

// arabRune: letters, harakat and punctuation of the Arabic blocks.
func arabRune(r rune) bool {
	return (r >= 0x0600 && r <= 0x06FF) || (r >= 0x0750 && r <= 0x077F) || (r >= 0x08A0 && r <= 0x08FF) ||
		(r >= 0xFB50 && r <= 0xFDFF) || (r >= 0xFE70 && r <= 0xFEFF)
}

func cekNamaArab(s string) error {
	if s == "" {
		return ijazahErr("Nama dalam tulisan Arab wajib diisi")
	}
	if utf8.RuneCountInString(s) > ijazahArabMaks {
		return ijazahErr("Nama dalam tulisan Arab maksimal %d karakter", ijazahArabMaks)
	}
	huruf := 0
	for _, r := range s {
		switch {
		case r == ' ' || r == 0x200C || r == 0x200D:
		case arabRune(r):
			if unicode.IsLetter(r) {
				huruf++
			}
		default:
			return ijazahErr("Nama dalam tulisan Arab hanya boleh berisi huruf Arab (tanpa huruf Latin atau angka)")
		}
	}
	if huruf < 2 {
		return ijazahErr("Nama dalam tulisan Arab terlalu pendek")
	}
	return nil
}

// BinBinti is "bin" for ikhwan (L) and "binti" for akhwat (P).
func BinBinti(jk string) string {
	switch jk {
	case "L":
		return "bin"
	case "P":
		return "binti"
	}
	return ""
}

// NamaIjazah composes "Nama bin/binti Ayah" (empty when incomplete).
func NamaIjazah(nama, jk, ayah string) string {
	if nama == "" || ayah == "" || BinBinti(jk) == "" {
		return ""
	}
	return nama + " " + BinBinti(jk) + " " + ayah
}

func normalisasiIjazah(d *models.ProgramIjazahData, jkTercatat string) error {
	d.NamaLengkap = rapikanNama(d.NamaLengkap)
	d.NamaAyah = rapikanNama(d.NamaAyah)
	d.NamaArab = rapikanNama(d.NamaArab)
	if err := cekNamaLatin("Nama lengkap", d.NamaLengkap); err != nil {
		return err
	}
	if ijazahBinKata.MatchString(d.NamaLengkap) {
		return ijazahErr("Tulis nama Anda saja di Nama lengkap. Bin/binti dan nama ayah diisi di kolom berikutnya.")
	}
	if jkTercatat != "" {
		d.JenisKelamin = jkTercatat
	}
	if d.JenisKelamin != "L" && d.JenisKelamin != "P" {
		return ijazahErr("Pilih ikhwan (bin) atau akhwat (binti)")
	}
	if err := cekNamaLatin("Nama ayah", d.NamaAyah); err != nil {
		return err
	}
	if err := cekNamaArab(d.NamaArab); err != nil {
		return err
	}
	if err := cekHurufIjazah(d.NamaLengkap+" "+d.NamaAyah, d.NamaArab); err != nil {
		return err
	}
	if !d.Konfirmasi {
		return ijazahErr("Centang \"Data sudah benar\" setelah memeriksa pratinjau")
	}
	return nil
}

// --- Rows ---------------------------------------------------------------------------

func storedToWIB(raw string) string {
	if raw == "" {
		return ""
	}
	if t, ok := queries.ParseStoredTime(raw); ok {
		return formatLeadTime(t)
	}
	return ""
}

// lengkapiIjazah fills the derived fields and turns stored times into RFC3339.
func lengkapiIjazah(x *models.ProgramIjazah) {
	x.AdaFoto = x.FotoPath != ""
	if t, ok := queries.ParseStoredTime(x.UpdatedAt); ok {
		x.FotoVersi = t.Unix()
	}
	x.LulusAt, x.DiisiAt, x.DisetujuiAt = storedToWIB(x.LulusAt), storedToWIB(x.DiisiAt), storedToWIB(x.DisetujuiAt)
	x.NamaIjazah = NamaIjazah(x.NamaLengkap, x.JenisKelamin, x.NamaAyah)
}

// attachIjazah puts each participant's certificate row on the program page.
func attachIjazah(ctx context.Context, q *queries.Querier, programID int64, peserta []models.ProgramPeserta) error {
	rows, err := q.ListProgramIjazah(ctx, programID)
	if err != nil {
		return err
	}
	for i := range peserta {
		if x, ok := rows[peserta[i].OrderID]; ok {
			lengkapiIjazah(&x)
			peserta[i].Ijazah = &x
		}
	}
	return nil
}

// program checks that the program is a short program with a product.
func (s *ProgramIjazahService) program(ctx context.Context, programID int64) (*models.LeadProgram, error) {
	p, err := s.querier.GetLeadProgram(ctx, programID)
	if err != nil {
		return nil, ijazahErr("Program tidak ditemukan")
	}
	if p.Jenis != LeadProgramJenisProgram || p.ProdukID <= 0 {
		return nil, ijazahErr("Ijazah hanya untuk program pendek yang punya produk")
	}
	return p, nil
}

// row loads an order's certificate row and checks it belongs to the program.
func (s *ProgramIjazahService) row(ctx context.Context, programID, orderID int64) (models.ProgramIjazah, error) {
	x, err := s.querier.GetProgramIjazah(ctx, orderID)
	if err != nil || x.ProgramID != programID {
		return x, ijazahErr("Peserta ini belum ditandai lulus")
	}
	return x, nil
}

func ijazahToken() (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// --- Lulus otomatis --------------------------------------------------------------------

// ijazahSesiBerurutan is how many sessions in a row a participant must
// attend to pass.
const ijazahSesiBerurutan = 3

// hadirBerurutan reports whether the participant attended n sessions in a
// row. sesi is one batch's sessions in session-number order, so a missed
// session breaks the run.
func hadirBerurutan(sesi []models.ProgramSesi, hadir map[int64]bool, n int) bool {
	run := 0
	for _, x := range sesi {
		if !hadir[x.ID] {
			run = 0
			continue
		}
		if run++; run >= n {
			return true
		}
	}
	return false
}

// CekLulusOtomatis marks lulus the participants of one batch (orderID 0 = all
// of them) who attended 3 sessions in a row, unless an admin cancelled their
// mark. An automatic mark nobody has acted on is removed again when the
// attendance no longer qualifies (an attendance correction), as long as its
// link has not been sent. Returns how many were newly marked.
func (s *ProgramIjazahService) CekLulusOtomatis(ctx context.Context, programID, batchID, orderID int64) (int, error) {
	p, err := s.querier.GetLeadProgram(ctx, programID)
	if err != nil {
		return 0, err
	}
	if p.Jenis != LeadProgramJenisProgram || p.ProdukID <= 0 {
		return 0, nil
	}
	semuaSesi, err := s.querier.ListProgramSesi(ctx, programID)
	if err != nil {
		return 0, err
	}
	sesi := []models.ProgramSesi{}
	for _, x := range semuaSesi {
		if x.BatchID == batchID {
			sesi = append(sesi, x)
		}
	}
	sort.SliceStable(sesi, func(i, j int) bool { return sesi[i].Ke < sesi[j].Ke })
	peserta, err := pesertaBatch(ctx, s.querier, p, batchID)
	if err != nil {
		return 0, err
	}
	kehadiran, err := s.querier.ListProgramKehadiran(ctx, programID)
	if err != nil {
		return 0, err
	}
	hadir := map[int64]map[int64]bool{}
	for _, k := range kehadiran {
		if hadir[k.OrderID] == nil {
			hadir[k.OrderID] = map[int64]bool{}
		}
		hadir[k.OrderID][k.SesiID] = true
	}
	rows, err := s.querier.ListProgramIjazah(ctx, programID)
	if err != nil {
		return 0, err
	}
	kecuali, err := s.querier.ListProgramIjazahKecuali(ctx, programID)
	if err != nil {
		return 0, err
	}
	now := s.now()
	baru := 0
	for _, x := range peserta {
		if orderID > 0 && x.OrderID != orderID {
			continue
		}
		lulus := hadirBerurutan(sesi, hadir[x.OrderID], ijazahSesiBerurutan)
		row, ada := rows[x.OrderID]
		switch {
		case lulus && !ada && !kecuali[x.OrderID]:
			token, err := ijazahToken()
			if err != nil {
				return baru, err
			}
			ok, err := s.querier.InsertProgramIjazah(ctx, programID, x.OrderID, token, models.IjazahOtomatis, 0, now)
			if err != nil {
				return baru, err
			}
			if ok {
				baru++
			}
		case !lulus && ada && row.Sumber == models.IjazahOtomatis && row.Status == models.IjazahBelumIsi:
			terkirim, err := s.querier.IjazahLinkTerkirim(ctx, row.Token)
			if err != nil {
				return baru, err
			}
			if !terkirim {
				if _, err := s.querier.DeleteProgramIjazahOtomatis(ctx, x.OrderID); err != nil {
					return baru, err
				}
			}
		}
	}
	if baru > 0 {
		s.siapkanBroadcastDiam(ctx, p, batchID, 0)
	}
	return baru, nil
}

// --- Broadcast link ijazah ----------------------------------------------------------

// BroadcastSiap reports whether link broadcasts can be prepared.
func (s *ProgramIjazahService) BroadcastSiap() bool {
	return s.bc != nil && s.bc.Aktif() && s.bc.appURL != ""
}

// IjazahBroadcastBatch is one kind of link broadcast of a batch: the draft
// (0 = none) or, without one, how many participants a new draft would reach.
type IjazahBroadcastBatch struct {
	Draf     int64 `json:"draf"`
	Penerima int   `json:"penerima"`
}

// IjazahBroadcast is the state of a batch's link broadcasts: Isi asks for the
// certificate data, Unduh sends the download link. Siap: broadcasts are set up.
type IjazahBroadcast struct {
	Siap  bool                 `json:"siap"`
	Isi   IjazahBroadcastBatch `json:"isi"`
	Unduh IjazahBroadcastBatch `json:"unduh"`
}

// StatusBroadcast reads the state of one batch's link broadcasts.
func (s *ProgramIjazahService) StatusBroadcast(ctx context.Context, programID, batchID int64) (IjazahBroadcast, error) {
	out := IjazahBroadcast{Siap: s.BroadcastSiap()}
	if !out.Siap {
		return out, nil
	}
	for _, x := range []struct {
		unduh bool
		dst   *IjazahBroadcastBatch
	}{{false, &out.Isi}, {true, &out.Unduh}} {
		id, err := s.querier.DrafBroadcastIjazah(ctx, programID, batchID, x.unduh)
		if err != nil {
			return out, err
		}
		if x.dst.Draf = id; id > 0 {
			continue
		}
		info, err := s.bc.Pratinjau(ctx, filterBroadcastIjazah(programID, batchID, x.unduh), 0)
		if err != nil {
			return out, err
		}
		x.dst.Penerima = info.Total
	}
	return out, nil
}

func filterBroadcastIjazah(programID, batchID int64, unduh bool) models.BroadcastFilter {
	return models.BroadcastFilter{Peserta: models.BroadcastPesertaFilter{
		Aktif: true, Program: []int64{programID}, Ijazah: !unduh, IjazahUnduh: unduh, BatchID: &batchID}}
}

// SiapkanBroadcast returns the draft broadcast that sends the private link to
// the batch's participants who have not received it yet, creating it when
// there is none: the form link to those who have not filled in their data, or
// with unduh the download link to those whose certificate is ready. It is only
// a draft: an admin or CS checks it and presses Kirim on the broadcast page.
func (s *ProgramIjazahService) SiapkanBroadcast(ctx context.Context, programID, batchID int64, unduh bool, oleh int64) (int64, error) {
	p, err := s.program(ctx, programID)
	if err != nil {
		return 0, err
	}
	return s.siapkanBroadcast(ctx, p, batchID, unduh, oleh)
}

func (s *ProgramIjazahService) siapkanBroadcast(ctx context.Context, p *models.LeadProgram, batchID int64, unduh bool, oleh int64) (int64, error) {
	if s.bc == nil || !s.bc.Aktif() {
		return 0, ijazahErr("Broadcast WhatsApp belum diatur, jadi link perlu dikirim lewat tombol Salin pesan")
	}
	if s.bc.appURL == "" {
		return 0, ijazahErr("APP_URL belum diatur, jadi link ijazah belum bisa dikirim lewat broadcast")
	}
	s.bcMu.Lock()
	defer s.bcMu.Unlock()
	if id, err := s.querier.DrafBroadcastIjazah(ctx, p.ID, batchID, unduh); err != nil || id > 0 {
		return id, err
	}
	f := filterBroadcastIjazah(p.ID, batchID, unduh)
	info, err := s.bc.Pratinjau(ctx, f, 0)
	if err != nil {
		return 0, err
	}
	judul, pesan := "Link ijazah ", ijazahPesanBroadcast
	if unduh {
		judul, pesan = "Link unduh ijazah ", ijazahPesanUnduh
	}
	if info.Total == 0 {
		if unduh {
			return 0, ijazahErr("Belum ada penerima link unduh di batch ini: data peserta harus disetujui, data guru lengkap, dan link unduhnya belum pernah dikirim")
		}
		return 0, ijazahErr("Semua peserta lulus di batch ini sudah dikirimi link atau sudah mengisi data")
	}
	judul += p.Nama
	if nama := s.namaBatch(ctx, p, batchID); nama != "" {
		judul += " · " + nama
	}
	if r := []rune(judul); len(r) > 120 {
		judul = string(r[:120])
	}
	return s.bc.Buat(ctx, models.BroadcastInput{
		Judul: judul, DeviceID: s.bc.urutan[0], Varian: []string{pesan}, Filter: f,
	}, oleh)
}

// siapkanBroadcastDiam prepares the draft after new lulus marks; failures are
// only logged (the marks stand, and the page offers the button again).
func (s *ProgramIjazahService) siapkanBroadcastDiam(ctx context.Context, p *models.LeadProgram, batchID, oleh int64) {
	if !s.BroadcastSiap() {
		return
	}
	if _, err := s.siapkanBroadcast(ctx, p, batchID, false, oleh); err != nil {
		var ie *IjazahError
		if !errors.As(err, &ie) {
			slog.Error("siapkan broadcast link ijazah", "program", p.ID, "batch", batchID, "error", err)
		}
	}
}

func (s *ProgramIjazahService) namaBatch(ctx context.Context, p *models.LeadProgram, batchID int64) string {
	if batchID == 0 {
		return ""
	}
	batches, err := s.querier.ListProgramBatches(ctx, p.ProdukID)
	if err != nil {
		return ""
	}
	for _, b := range batches {
		if b.ID == batchID {
			return b.Nama
		}
	}
	return ""
}

// TandaiLulus marks participants (orders of the program's product) lulus and
// gives each a private form link. Returns how many were newly marked.
func (s *ProgramIjazahService) TandaiLulus(ctx context.Context, programID int64, orderIDs []int64, oleh int64) (int, error) {
	p, err := s.program(ctx, programID)
	if err != nil {
		return 0, err
	}
	if len(orderIDs) == 0 {
		return 0, ijazahErr("Pilih minimal satu peserta")
	}
	peserta, err := s.querier.ListProgramPeserta(ctx, p.ProdukID, 0)
	if err != nil {
		return 0, err
	}
	sah := map[int64]bool{}
	batchOf := map[int64]int64{}
	for _, x := range peserta {
		sah[x.OrderID] = true
		batchOf[x.OrderID] = x.BatchID
	}
	now := s.now()
	baru := 0
	batchBaru := map[int64]bool{}
	for _, oid := range orderIDs {
		if !sah[oid] {
			return baru, ijazahErr("Ada peserta yang tidak terdaftar aktif di program ini; muat ulang halaman")
		}
		token, err := ijazahToken()
		if err != nil {
			return baru, err
		}
		ok, err := s.querier.InsertProgramIjazah(ctx, programID, oid, token, models.IjazahManual, oleh, now)
		if err != nil {
			// The order may already be lulus in another program of the same product.
			return baru, err
		}
		// Marked by hand: the automatic rule may apply to it again.
		if err := s.querier.DeleteProgramIjazahKecuali(ctx, oid); err != nil {
			return baru, err
		}
		if ok {
			baru++
			batchBaru[batchOf[oid]] = true
		}
	}
	for b := range batchBaru {
		s.siapkanBroadcastDiam(ctx, p, b, oleh)
	}
	return baru, nil
}

// BatalLulus cancels a lulus mark (and deletes the form data and photo). The
// participant is then never marked lulus automatically again.
func (s *ProgramIjazahService) BatalLulus(ctx context.Context, programID, orderID, oleh int64) error {
	x, err := s.row(ctx, programID, orderID)
	if err != nil {
		return err
	}
	if x.Status == models.IjazahDisetujui {
		return ijazahErr("Data ijazah ini sudah disetujui. Minta perbaikan dulu bila tanda lulusnya ingin dibatalkan.")
	}
	n, err := s.querier.DeleteProgramIjazah(ctx, orderID)
	if err != nil {
		return err
	}
	if n == 0 {
		return ijazahErr("Data ijazah ini baru saja disetujui; muat ulang halaman")
	}
	s.hapusFoto(x.FotoPath)
	return s.querier.InsertProgramIjazahKecuali(ctx, programID, orderID, oleh, s.now())
}

func (s *ProgramIjazahService) Setujui(ctx context.Context, programID, orderID, oleh int64) error {
	x, err := s.row(ctx, programID, orderID)
	if err != nil {
		return err
	}
	if x.Status != models.IjazahSudahIsi {
		return ijazahErr("Hanya data yang sudah diisi peserta (dan belum disetujui) yang bisa disetujui")
	}
	n, err := s.querier.SetujuiProgramIjazah(ctx, orderID, oleh, s.now())
	if err != nil {
		return err
	}
	if n == 0 {
		return ijazahErr("Data berubah atau fotonya belum ada; muat ulang halaman")
	}
	return nil
}

func (s *ProgramIjazahService) MintaPerbaikan(ctx context.Context, programID, orderID int64, alasan string) error {
	alasan = strings.TrimSpace(alasan)
	if utf8.RuneCountInString(alasan) < 3 {
		return ijazahErr("Tulis alasan perbaikan supaya peserta tahu apa yang harus dibetulkan")
	}
	if utf8.RuneCountInString(alasan) > ijazahAlasanMaks {
		return ijazahErr("Alasan perbaikan maksimal %d karakter", ijazahAlasanMaks)
	}
	x, err := s.row(ctx, programID, orderID)
	if err != nil {
		return err
	}
	if x.Status != models.IjazahSudahIsi && x.Status != models.IjazahDisetujui {
		return ijazahErr("Peserta ini belum mengisi data")
	}
	n, err := s.querier.PerbaikanProgramIjazah(ctx, orderID, alasan, s.now())
	if err != nil {
		return err
	}
	if n == 0 {
		return ijazahErr("Data berubah; muat ulang halaman")
	}
	return nil
}

// --- Photos ---------------------------------------------------------------------------

func (s *ProgramIjazahService) fotoFull(nama string) (string, bool) {
	if nama == "" || nama != filepath.Base(nama) {
		return "", false
	}
	return filepath.Join(s.fotoDir, nama), true
}

func (s *ProgramIjazahService) hapusFoto(nama string) {
	if full, ok := s.fotoFull(nama); ok {
		_ = os.Remove(full)
	}
}

// bacaFotoIjazah accepts the cropped JPEG from the form: 3:4 portrait, at
// least 300×400 px, at most 3 MB.
func bacaFotoIjazah(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, ijazahFotoMaks+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, ijazahErr("File foto kosong")
	}
	if len(data) > ijazahFotoMaks {
		return nil, ijazahErr("Ukuran foto maksimal 3 MB")
	}
	if http.DetectContentType(data) != "image/jpeg" {
		return nil, ijazahErr("Foto harus JPG. Pilih ulang foto lalu atur di pemotong 3x4.")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "jpeg" {
		return nil, ijazahErr("Foto tidak bisa dibaca. Coba foto lain.")
	}
	if cfg.Width < ijazahFotoMinLebar || cfg.Height < ijazahFotoMinLebar*4/3 {
		return nil, ijazahErr("Foto terlalu kecil (minimal %d×%d piksel). Pilih foto dengan resolusi lebih besar.", ijazahFotoMinLebar, ijazahFotoMinLebar*4/3)
	}
	rasio := float64(cfg.Width) / float64(cfg.Height)
	if rasio < 0.73 || rasio > 0.77 {
		return nil, ijazahErr("Foto harus berukuran 3x4 (tegak). Atur ulang di pemotong foto.")
	}
	return data, nil
}

func (s *ProgramIjazahService) tulisFoto(orderID int64, data []byte) (string, error) {
	if err := os.MkdirAll(s.fotoDir, 0o750); err != nil {
		return "", err
	}
	acak := make([]byte, 9)
	if _, err := rand.Read(acak); err != nil {
		return "", err
	}
	nama := fmt.Sprintf("o%d-%s.jpg", orderID, base64.RawURLEncoding.EncodeToString(acak))
	if err := os.WriteFile(filepath.Join(s.fotoDir, nama), data, 0o640); err != nil {
		return "", err
	}
	return nama, nil
}

// FotoAdmin returns the photo file of a participant for the program page.
func (s *ProgramIjazahService) FotoAdmin(ctx context.Context, programID, orderID int64) (string, error) {
	x, err := s.row(ctx, programID, orderID)
	if err != nil {
		return "", err
	}
	full, ok := s.fotoFull(x.FotoPath)
	if !ok {
		return "", ijazahErr("Foto belum diunggah")
	}
	return full, nil
}

// --- Private form ------------------------------------------------------------------------

func (s *ProgramIjazahService) byToken(ctx context.Context, token string) (models.ProgramIjazah, queries.ProgramIjazahPeserta, error) {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 64 {
		return models.ProgramIjazah{}, queries.ProgramIjazahPeserta{}, ErrIjazahTidakAda
	}
	x, err := s.querier.GetProgramIjazahByToken(ctx, token)
	if errors.Is(err, queries.ErrProgramIjazahNotFound) {
		return x, queries.ProgramIjazahPeserta{}, ErrIjazahTidakAda
	}
	if err != nil {
		return x, queries.ProgramIjazahPeserta{}, err
	}
	p, err := s.querier.GetProgramIjazahPeserta(ctx, x.ProgramID, x.OrderID)
	if errors.Is(err, queries.ErrProgramIjazahNotFound) {
		return x, p, ErrIjazahTidakAda
	}
	if err != nil {
		return x, p, err
	}
	if !p.OrderAktif {
		return x, p, ErrIjazahBukanAktif
	}
	return x, p, nil
}

// Publik is the private form page.
func (s *ProgramIjazahService) Publik(ctx context.Context, token string) (*models.ProgramIjazahPublik, error) {
	x, p, err := s.byToken(ctx, token)
	if err != nil {
		return nil, err
	}
	lengkapiIjazah(&x)
	out := &models.ProgramIjazahPublik{
		Program: p.ProgramNama, Batch: p.BatchNama, Nama: p.Nama, Status: x.Status,
		Terkunci: x.Status == models.IjazahDisetujui, Alasan: x.AlasanPerbaikan,
		Data:                 models.ProgramIjazahData{NamaLengkap: x.NamaLengkap, JenisKelamin: x.JenisKelamin, NamaAyah: x.NamaAyah, NamaArab: x.NamaArab},
		JenisKelaminTercatat: p.JenisKelamin, AdaFoto: x.AdaFoto, FotoVersi: x.FotoVersi, NamaIjazah: x.NamaIjazah,
	}
	if x.Status != models.IjazahPerluPerbaikan {
		out.Alasan = ""
	}
	if out.Data.JenisKelamin == "" {
		out.Data.JenisKelamin = p.JenisKelamin
	}
	if out.Unduhan, err = s.unduhan(ctx, x, p.BatchID); err != nil {
		return nil, err
	}
	return out, nil
}

// FotoPublik returns the participant's own photo for the private form.
func (s *ProgramIjazahService) FotoPublik(ctx context.Context, token string) (string, error) {
	x, _, err := s.byToken(ctx, token)
	if err != nil {
		return "", err
	}
	full, ok := s.fotoFull(x.FotoPath)
	if !ok {
		return "", ErrIjazahTidakAda
	}
	return full, nil
}

// Kirim stores the participant's data. foto is the new cropped photo, or nil
// to keep the one already uploaded.
func (s *ProgramIjazahService) Kirim(ctx context.Context, token string, d models.ProgramIjazahData, foto io.Reader) error {
	x, p, err := s.byToken(ctx, token)
	if err != nil {
		return err
	}
	if x.Status == models.IjazahDisetujui {
		return ErrIjazahTerkunci
	}
	if err := normalisasiIjazah(&d, p.JenisKelamin); err != nil {
		return err
	}
	fotoPath := x.FotoPath
	var baru string
	if foto != nil {
		data, err := bacaFotoIjazah(foto)
		if err != nil {
			return err
		}
		if baru, err = s.tulisFoto(x.OrderID, data); err != nil {
			return err
		}
		fotoPath = baru
	}
	if fotoPath == "" {
		return ijazahErr("Unggah foto formal 3x4 dulu")
	}
	n, err := s.querier.SubmitProgramIjazah(ctx, x.OrderID, d, fotoPath, s.now())
	if err != nil || n == 0 {
		s.hapusFoto(baru)
		if err != nil {
			return err
		}
		return ErrIjazahTerkunci
	}
	if baru != "" && x.FotoPath != "" && x.FotoPath != baru {
		s.hapusFoto(x.FotoPath)
	}
	return nil
}

// --- Export ------------------------------------------------------------------------------

// IjazahEkspor is a prepared export: rows in participant order.
type IjazahEkspor struct {
	NamaFile string
	Batch    string
	Baris    []models.ProgramIjazah
	Peserta  map[int64]models.ProgramPeserta
}

var ijazahSlugBuang = regexp.MustCompile(`[^a-z0-9]+`)

func ijazahSlug(s string, maks int) string {
	s = ijazahSlugBuang.ReplaceAllString(strings.ToLower(s), "-")
	s = strings.Trim(s, "-")
	if len(s) > maks {
		s = strings.Trim(s[:maks], "-")
	}
	if s == "" {
		s = "peserta"
	}
	return s
}

// SiapkanEkspor selects the certificate rows of one batch: approved only, or
// (semua) everything filled in, approved or waiting for review.
func (s *ProgramIjazahService) SiapkanEkspor(ctx context.Context, programID, batchID int64, semua bool) (*IjazahEkspor, error) {
	p, err := s.program(ctx, programID)
	if err != nil {
		return nil, err
	}
	batches, err := s.querier.ListProgramBatches(ctx, p.ProdukID)
	if err != nil {
		return nil, err
	}
	peserta, err := s.querier.ListProgramPeserta(ctx, p.ProdukID, 0)
	if err != nil {
		return nil, err
	}
	batchNama := ""
	if len(batches) > 0 {
		peserta = filterPesertaBatch(peserta, batchID)
		for _, b := range batches {
			if b.ID == batchID {
				batchNama = b.Nama
			}
		}
	}
	rows, err := s.querier.ListProgramIjazah(ctx, programID)
	if err != nil {
		return nil, err
	}
	out := &IjazahEkspor{Batch: batchNama, Peserta: map[int64]models.ProgramPeserta{}}
	for _, x := range peserta {
		r, ok := rows[x.OrderID]
		if !ok || r.FotoPath == "" {
			continue
		}
		if r.Status == models.IjazahDisetujui || (semua && r.Status == models.IjazahSudahIsi) {
			lengkapiIjazah(&r)
			out.Baris = append(out.Baris, r)
			out.Peserta[x.OrderID] = x
		}
	}
	if len(out.Baris) == 0 {
		if semua {
			return nil, ijazahErr("Belum ada data ijazah yang diisi peserta di batch ini")
		}
		return nil, ijazahErr("Belum ada data ijazah yang disetujui di batch ini")
	}
	nama := "ijazah-" + ijazahSlug(p.Nama, 40)
	if batchNama != "" {
		nama += "-" + ijazahSlug(batchNama, 30)
	}
	out.NamaFile = nama + ".zip"
	return out, nil
}

// TulisZip writes data.csv (UTF-8 with BOM, opens in Excel) and foto/NNN-nama.jpg
// for each row; the CSV column file_foto names the matching photo.
func (s *ProgramIjazahService) TulisZip(w io.Writer, e *IjazahEkspor) error {
	zw := zip.NewWriter(w)
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"no", "nama_ijazah", "nama_lengkap", "bin_binti", "nama_ayah", "nama_arab", "ikhwan_akhwat", "batch", "no_pesanan", "status", "disetujui_pada", "file_foto"})
	type berkas struct{ nama, path string }
	var foto []berkas
	for i, x := range e.Baris {
		file := fmt.Sprintf("foto/%03d-%s.jpg", i+1, ijazahSlug(x.NamaLengkap, 50))
		if full, ok := s.fotoFull(x.FotoPath); ok {
			foto = append(foto, berkas{file, full})
		}
		ia := "Ikhwan"
		if x.JenisKelamin == "P" {
			ia = "Akhwat"
		}
		tgl := ""
		if t, err := time.Parse(time.RFC3339, x.DisetujuiAt); err == nil {
			tgl = t.Format("2006-01-02 15:04")
		}
		_ = cw.Write([]string{fmt.Sprint(i + 1), csvSafe(x.NamaIjazah), csvSafe(x.NamaLengkap), BinBinti(x.JenisKelamin), csvSafe(x.NamaAyah),
			csvSafe(x.NamaArab), ia, csvSafe(e.Batch), csvSafe(e.Peserta[x.OrderID].OrderNo), x.Status, tgl, file})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	f, err := zw.Create("data.csv")
	if err != nil {
		return err
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		return err
	}
	for _, b := range foto {
		src, err := os.Open(b.path)
		if err != nil {
			return err
		}
		// JPEG is already compressed: store as is.
		dst, err := zw.CreateHeader(&zip.FileHeader{Name: b.nama, Method: zip.Store, Modified: s.now()})
		if err == nil {
			_, err = io.Copy(dst, src)
		}
		src.Close()
		if err != nil {
			return err
		}
	}
	return zw.Close()
}
