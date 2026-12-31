package services

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/ijazahpdf"
	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Printing the two certificates (Ijazah Samai and Ijazah Qiroah IWQ) of
// participants whose data is approved. An admin sets the teacher (mujiz) per
// certificate per batch: name, signature, date and, for IWQ, a photo plus a
// photo of the mujiz's own teacher (syaikh). PDFs are made on request and never stored.

const ijazahTTDMaks = 5 << 20

type ijazahJenis struct {
	kode, label, berkas string
	foto                bool // prints photos: participant, teacher and syaikh
}

var ijazahDaftarJenis = []ijazahJenis{
	{models.IjazahJenisSamai, "Ijazah Samai", "ijazah-samai", false},
	{models.IjazahJenisIWQ, "Ijazah Qiroah IWQ", "ijazah-qiroah-iwq", true},
}

func cariIjazahJenis(kode string) (ijazahJenis, error) {
	for _, j := range ijazahDaftarJenis {
		if j.kode == kode {
			return j, nil
		}
	}
	return ijazahJenis{}, ijazahErr("Jenis ijazah tidak dikenal")
}

// --- Teachers ----------------------------------------------------------------------

// IjazahGuruInput is the teacher form. Foto, FotoSyaikh and TTD are nil to
// keep the files already uploaded.
type IjazahGuruInput struct {
	Nama, NamaArab, Tanggal, NamaSyaikh string
	Foto, FotoSyaikh, TTD               io.Reader
}

var ijazahGuruLatin = regexp.MustCompile(`^[\p{Latin}][\p{Latin}\p{M} .,'’()-]*$`)

func cekGuruIjazah(in *IjazahGuruInput) error {
	in.Nama, in.NamaArab, in.Tanggal = rapikanNama(in.Nama), rapikanNama(in.NamaArab), strings.TrimSpace(in.Tanggal)
	in.NamaSyaikh = rapikanNama(in.NamaSyaikh)
	for _, x := range []struct{ apa, nama string }{{"Nama guru", in.Nama}, {"Nama syaikh", in.NamaSyaikh}} {
		if utf8.RuneCountInString(x.nama) > ijazahNamaMaks {
			return ijazahErr("%s maksimal %d huruf", x.apa, ijazahNamaMaks)
		}
		if x.nama != "" && !ijazahGuruLatin.MatchString(x.nama) {
			return ijazahErr("%s (huruf Latin) hanya boleh berisi huruf, spasi, titik, koma, tanda petik, dan tanda hubung", x.apa)
		}
	}
	if in.NamaArab != "" {
		if err := cekNamaArab(in.NamaArab); err != nil {
			return ijazahErr("Guru: %s", err.Error())
		}
	}
	if in.Tanggal != "" {
		if _, err := time.Parse("2006-01-02", in.Tanggal); err != nil {
			return ijazahErr("Tanggal ijazah tidak valid")
		}
	}
	if err := cekHurufIjazah(in.NamaSyaikh, ""); err != nil {
		return err
	}
	return cekHurufIjazah(in.Nama, in.NamaArab)
}

// cekHurufIjazah refuses names the certificate font cannot print.
func cekHurufIjazah(latin, arab string) error {
	err := ijazahpdf.CekHuruf(latin, false)
	if err == nil {
		err = ijazahpdf.CekHuruf(arab, true)
	}
	return pesanCetak(err)
}

// pesanCetak turns errors about the content into messages for the user.
func pesanCetak(err error) error {
	var he *ijazahpdf.HurufError
	if errors.As(err, &he) || errors.Is(err, ijazahpdf.ErrTTDFormat) || errors.Is(err, ijazahpdf.ErrTTDUkuran) || errors.Is(err, ijazahpdf.ErrTTDKosong) {
		return ijazahErr("%s", err.Error())
	}
	return err
}

func lengkapiGuru(g *models.ProgramIjazahGuru) {
	j, _ := cariIjazahJenis(g.Jenis)
	g.Label, g.PerluFoto = j.label, j.foto
	g.AdaFoto, g.AdaFotoSyaikh, g.AdaTTD = g.FotoPath != "", g.FotoSyaikhPath != "", g.TTDPath != ""
	if t, ok := queries.ParseStoredTime(g.UpdatedAt); ok {
		g.Versi = t.UnixNano()
	}
	g.Kurang = []string{}
	for _, x := range []struct {
		kurang bool
		apa    string
	}{
		{g.Nama == "", "nama guru"}, {g.NamaArab == "", "nama Arab"}, {j.foto && !g.AdaFoto, "foto"}, {!g.AdaTTD, "tanda tangan"}, {g.Tanggal == "", "tanggal"},
		{j.foto && !g.AdaFotoSyaikh, "foto syaikh"},
	} {
		if x.kurang {
			g.Kurang = append(g.Kurang, x.apa)
		}
	}
	g.Lengkap = len(g.Kurang) == 0
}

// guruIjazah maps certificate kind → teacher for one batch, always with an
// entry per kind.
func (s *ProgramIjazahService) guruIjazah(ctx context.Context, programID, batchID int64) (map[string]models.ProgramIjazahGuru, []models.ProgramIjazahGuru, error) {
	semua, err := s.querier.ListProgramIjazahGuru(ctx, programID)
	if err != nil {
		return nil, nil, err
	}
	out := map[string]models.ProgramIjazahGuru{}
	for _, j := range ijazahDaftarJenis {
		g := models.ProgramIjazahGuru{ProgramID: programID, BatchID: batchID, Jenis: j.kode}
		for _, x := range semua {
			if x.BatchID == batchID && x.Jenis == j.kode {
				g = x
			}
		}
		lengkapiGuru(&g)
		out[j.kode] = g
	}
	return out, semua, nil
}

// cekBatch checks that the batch belongs to the program's product.
func (s *ProgramIjazahService) cekBatch(ctx context.Context, p *models.LeadProgram, batchID int64) error {
	if batchID == 0 || s.namaBatch(ctx, p, batchID) != "" {
		return nil
	}
	return ijazahErr("Batch tidak ditemukan di program ini")
}

// tanggalBatch is the date proposed for a batch's certificates: its last
// session, else its start date.
func (s *ProgramIjazahService) tanggalBatch(ctx context.Context, p *models.LeadProgram, batchID int64) (string, error) {
	sesi, err := s.querier.ListProgramSesi(ctx, p.ID)
	if err != nil {
		return "", err
	}
	tgl := ""
	for _, x := range sesi {
		if x.BatchID == batchID {
			tgl = max(tgl, x.Tanggal)
		}
	}
	if tgl != "" {
		return tgl, nil
	}
	batches, err := s.querier.ListProgramBatches(ctx, p.ProdukID)
	if err != nil {
		return "", err
	}
	for _, b := range batches {
		if b.ID == batchID {
			return b.Mulai, nil
		}
	}
	return "", nil
}

// sumberSalin picks, per kind still empty in this batch, the most recently
// changed teacher of another batch.
func sumberSalin(kini map[string]models.ProgramIjazahGuru, semua []models.ProgramIjazahGuru, batchID int64) map[string]models.ProgramIjazahGuru {
	out := map[string]models.ProgramIjazahGuru{}
	for _, x := range semua { // newest first
		k := kini[x.Jenis]
		if x.BatchID == batchID || x.NamaArab == "" || k.Nama != "" || k.NamaArab != "" || k.NamaSyaikh != "" || k.AdaFoto || k.AdaFotoSyaikh || k.AdaTTD {
			continue
		}
		if _, ada := out[x.Jenis]; !ada {
			out[x.Jenis] = x
		}
	}
	return out
}

// GuruBatch is the teacher section of one batch.
func (s *ProgramIjazahService) GuruBatch(ctx context.Context, programID, batchID int64) (models.ProgramIjazahGuruBatch, error) {
	out := models.ProgramIjazahGuruBatch{Ijazah: []models.ProgramIjazahGuru{}}
	p, err := s.program(ctx, programID)
	if err != nil {
		return out, err
	}
	kini, semua, err := s.guruIjazah(ctx, programID, batchID)
	if err != nil {
		return out, err
	}
	tgl, err := s.tanggalBatch(ctx, p, batchID)
	if err != nil {
		return out, err
	}
	salin := sumberSalin(kini, semua, batchID)
	for _, j := range ijazahDaftarJenis {
		g := kini[j.kode]
		if g.UpdatedAt == "" && tgl != "" { // never saved: suggest the batch date
			g.Tanggal = tgl
			lengkapiGuru(&g)
		}
		out.Ijazah = append(out.Ijazah, g)
		if x, ada := salin[j.kode]; ada && out.SalinDari == "" {
			if out.SalinDari = s.namaBatch(ctx, p, x.BatchID); out.SalinDari == "" {
				out.SalinDari = "batch lain"
			}
		}
	}
	return out, nil
}

// SimpanGuru stores the teacher of one certificate kind. It may be saved
// incomplete; certificates only open once it is complete.
func (s *ProgramIjazahService) SimpanGuru(ctx context.Context, programID, batchID int64, jenis string, in IjazahGuruInput, oleh int64) error {
	p, err := s.program(ctx, programID)
	if err != nil {
		return err
	}
	j, err := cariIjazahJenis(jenis)
	if err != nil {
		return err
	}
	if err := s.cekBatch(ctx, p, batchID); err != nil {
		return err
	}
	if err := cekGuruIjazah(&in); err != nil {
		return err
	}
	kini, _, err := s.guruIjazah(ctx, programID, batchID)
	if err != nil {
		return err
	}
	lama := kini[jenis]
	g := lama
	g.Nama, g.NamaArab, g.Tanggal = in.Nama, in.NamaArab, in.Tanggal
	if j.foto {
		g.NamaSyaikh = in.NamaSyaikh
	}
	var baru []string
	batal := func(err error) error {
		for _, f := range baru {
			s.hapusFoto(f)
		}
		return err
	}
	for _, f := range []struct {
		isi io.Reader
		ke  *string
		apa string
	}{{in.Foto, &g.FotoPath, "-foto"}, {in.FotoSyaikh, &g.FotoSyaikhPath, "-foto-syaikh"}} {
		if f.isi == nil || !j.foto {
			continue
		}
		data, err := bacaFotoIjazah(f.isi)
		if err != nil {
			return batal(err)
		}
		if *f.ke, err = s.tulisBerkasGuru(programID, batchID, jenis+f.apa, ".jpg", data); err != nil {
			return batal(err)
		}
		baru = append(baru, *f.ke)
	}
	if in.TTD != nil {
		data, err := io.ReadAll(io.LimitReader(in.TTD, ijazahTTDMaks+1))
		if err != nil {
			return batal(err)
		}
		if len(data) > ijazahTTDMaks {
			return batal(ijazahErr("Ukuran gambar tanda tangan maksimal 5 MB"))
		}
		if data, err = ijazahpdf.SiapkanTTD(data); err != nil {
			return batal(pesanCetak(err))
		}
		if g.TTDPath, err = s.tulisBerkasGuru(programID, batchID, jenis+"-ttd", ".png", data); err != nil {
			return batal(err)
		}
		baru = append(baru, g.TTDPath)
	}
	if err := s.querier.UpsertProgramIjazahGuru(ctx, g, oleh, s.now()); err != nil {
		return batal(err)
	}
	if g.FotoPath != lama.FotoPath {
		s.hapusFoto(lama.FotoPath)
	}
	if g.FotoSyaikhPath != lama.FotoSyaikhPath {
		s.hapusFoto(lama.FotoSyaikhPath)
	}
	if g.TTDPath != lama.TTDPath {
		s.hapusFoto(lama.TTDPath)
	}
	return nil
}

func (s *ProgramIjazahService) tulisBerkasGuru(programID, batchID int64, apa, ext string, data []byte) (string, error) {
	if err := os.MkdirAll(s.fotoDir, 0o750); err != nil {
		return "", err
	}
	acak := make([]byte, 9)
	if _, err := rand.Read(acak); err != nil {
		return "", err
	}
	nama := fmt.Sprintf("guru-p%d-b%d-%s-%s%s", programID, batchID, apa, base64.RawURLEncoding.EncodeToString(acak), ext)
	return nama, os.WriteFile(filepath.Join(s.fotoDir, nama), data, 0o640)
}

// SalinGuru copies the latest teachers of another batch into the kinds still
// empty here, with this batch's own date. Returns how many were copied.
func (s *ProgramIjazahService) SalinGuru(ctx context.Context, programID, batchID, oleh int64) (int, error) {
	p, err := s.program(ctx, programID)
	if err != nil {
		return 0, err
	}
	if err := s.cekBatch(ctx, p, batchID); err != nil {
		return 0, err
	}
	kini, semua, err := s.guruIjazah(ctx, programID, batchID)
	if err != nil {
		return 0, err
	}
	tgl, err := s.tanggalBatch(ctx, p, batchID)
	if err != nil {
		return 0, err
	}
	n := 0
	for jenis, x := range sumberSalin(kini, semua, batchID) {
		g := x
		g.BatchID, g.FotoPath, g.FotoSyaikhPath, g.TTDPath = batchID, "", "", ""
		if t := kini[jenis].Tanggal; t != "" {
			g.Tanggal = t
		} else {
			g.Tanggal = tgl
		}
		// Each batch owns its files, so replacing one never touches another.
		for _, f := range []struct {
			dari      string
			ke        *string
			apa, akhr string
		}{{x.FotoPath, &g.FotoPath, "-foto", ".jpg"}, {x.FotoSyaikhPath, &g.FotoSyaikhPath, "-foto-syaikh", ".jpg"}, {x.TTDPath, &g.TTDPath, "-ttd", ".png"}} {
			data, err := s.bacaBerkas(f.dari)
			if err != nil || data == nil {
				continue // a lost file is simply uploaded again
			}
			if *f.ke, err = s.tulisBerkasGuru(programID, batchID, jenis+f.apa, f.akhr, data); err != nil {
				return n, err
			}
		}
		if err := s.querier.UpsertProgramIjazahGuru(ctx, g, oleh, s.now()); err != nil {
			return n, err
		}
		n++
	}
	if n == 0 {
		return 0, ijazahErr("Belum ada data guru di batch lain yang bisa disalin")
	}
	return n, nil
}

// bacaBerkas reads a private file; nil when there is none.
func (s *ProgramIjazahService) bacaBerkas(nama string) ([]byte, error) {
	full, ok := s.fotoFull(nama)
	if !ok {
		return nil, nil
	}
	return os.ReadFile(full)
}

// berkasHilang turns a missing file into a message; other errors stay as is.
func berkasHilang(err error, pesan string) error {
	if errors.Is(err, os.ErrNotExist) {
		return ijazahErr("%s", pesan)
	}
	return err
}

// BerkasGuru returns the path of a teacher's "foto", "foto-syaikh" or "ttd".
func (s *ProgramIjazahService) BerkasGuru(ctx context.Context, programID, batchID int64, jenis, berkas string) (string, error) {
	kini, _, err := s.guruIjazah(ctx, programID, batchID)
	if err != nil {
		return "", err
	}
	nama := ""
	switch berkas {
	case "foto":
		nama = kini[jenis].FotoPath
	case "foto-syaikh":
		nama = kini[jenis].FotoSyaikhPath
	case "ttd":
		nama = kini[jenis].TTDPath
	}
	full, ok := s.fotoFull(nama)
	if !ok {
		return "", ijazahErr("Gambar belum diunggah")
	}
	return full, nil
}

// --- PDF ----------------------------------------------------------------------------

// IjazahPDF is one printed certificate.
type IjazahPDF struct {
	NamaFile string
	Data     []byte
}

func (s *ProgramIjazahService) guruCetak(g models.ProgramIjazahGuru) (ijazahpdf.Guru, time.Time, error) {
	out := ijazahpdf.Guru{NamaArab: g.NamaArab}
	var err error
	if out.TTD, err = s.bacaBerkas(g.TTDPath); err != nil {
		return out, time.Time{}, berkasHilang(err, "File tanda tangan guru tidak ditemukan. Unggah ulang di data guru.")
	}
	if g.PerluFoto {
		if out.Foto, err = s.bacaBerkas(g.FotoPath); err != nil {
			return out, time.Time{}, berkasHilang(err, "File foto guru tidak ditemukan. Unggah ulang di data guru.")
		}
		if out.FotoSyaikh, err = s.bacaBerkas(g.FotoSyaikhPath); err != nil {
			return out, time.Time{}, berkasHilang(err, "File foto syaikh tidak ditemukan. Unggah ulang di data guru.")
		}
	}
	tgl, _ := time.Parse("2006-01-02", g.Tanggal)
	return out, tgl, nil
}

func (s *ProgramIjazahService) cetakPeserta(x models.ProgramIjazah, jenis string, guru ijazahpdf.Guru, tgl time.Time) ([]byte, error) {
	d := ijazahpdf.Data{
		NamaLengkap: x.NamaLengkap, NamaIjazah: NamaIjazah(x.NamaLengkap, x.JenisKelamin, x.NamaAyah), NamaArab: x.NamaArab,
		Guru: guru, Tanggal: tgl,
	}
	if j, _ := cariIjazahJenis(jenis); j.foto {
		var err error
		if d.Foto, err = s.bacaBerkas(x.FotoPath); err != nil {
			return nil, berkasHilang(err, "File foto peserta tidak ditemukan. Pilih Minta perbaikan agar peserta mengunggah ulang.")
		}
	}
	out, err := ijazahpdf.Buat(jenis, d)
	return out, pesanCetak(err)
}

// cetak prints one approved participant's certificate.
func (s *ProgramIjazahService) cetak(ctx context.Context, x models.ProgramIjazah, batchID int64, jenis string) (*IjazahPDF, error) {
	j, err := cariIjazahJenis(jenis)
	if err != nil {
		return nil, err
	}
	if x.Status != models.IjazahDisetujui {
		return nil, ijazahErr("Ijazah baru bisa diunduh setelah data peserta disetujui admin")
	}
	kini, _, err := s.guruIjazah(ctx, x.ProgramID, batchID)
	if err != nil {
		return nil, err
	}
	g := kini[jenis]
	if !g.Lengkap {
		return nil, ijazahErr("%s belum siap: data guru batch ini belum lengkap (%s)", j.label, strings.Join(g.Kurang, ", "))
	}
	guru, tgl, err := s.guruCetak(g)
	if err != nil {
		return nil, err
	}
	data, err := s.cetakPeserta(x, jenis, guru, tgl)
	if err != nil {
		return nil, err
	}
	return &IjazahPDF{NamaFile: j.berkas + "-" + ijazahSlug(x.NamaLengkap, 50) + ".pdf", Data: data}, nil
}

// CetakAdmin prints a participant's certificate for staff.
func (s *ProgramIjazahService) CetakAdmin(ctx context.Context, programID, orderID int64, jenis string) (*IjazahPDF, error) {
	x, err := s.row(ctx, programID, orderID)
	if err != nil {
		return nil, err
	}
	p, err := s.querier.GetProgramIjazahPeserta(ctx, programID, orderID)
	if err != nil {
		return nil, err
	}
	return s.cetak(ctx, x, p.BatchID, jenis)
}

// CetakPublik prints the certificate of the participant holding the link.
func (s *ProgramIjazahService) CetakPublik(ctx context.Context, token, jenis string) (*IjazahPDF, error) {
	x, p, err := s.byToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.cetak(ctx, x, p.BatchID, jenis)
}

// unduhan lists the certificates a participant can download now.
func (s *ProgramIjazahService) unduhan(ctx context.Context, x models.ProgramIjazah, batchID int64) ([]models.ProgramIjazahUnduhan, error) {
	out := []models.ProgramIjazahUnduhan{}
	if x.Status != models.IjazahDisetujui {
		return out, nil
	}
	kini, _, err := s.guruIjazah(ctx, x.ProgramID, batchID)
	if err != nil {
		return nil, err
	}
	for _, j := range ijazahDaftarJenis {
		if kini[j.kode].Lengkap {
			out = append(out, models.ProgramIjazahUnduhan{Jenis: j.kode, Label: j.label})
		}
	}
	return out, nil
}

// Contoh prints a sample with the batch's teacher data, complete or not, and
// a made-up participant without a photo.
func (s *ProgramIjazahService) Contoh(ctx context.Context, programID, batchID int64, jenis string) (*IjazahPDF, error) {
	p, err := s.program(ctx, programID)
	if err != nil {
		return nil, err
	}
	j, err := cariIjazahJenis(jenis)
	if err != nil {
		return nil, err
	}
	kini, _, err := s.guruIjazah(ctx, programID, batchID)
	if err != nil {
		return nil, err
	}
	g := kini[jenis]
	if g.Tanggal == "" {
		if g.Tanggal, err = s.tanggalBatch(ctx, p, batchID); err != nil {
			return nil, err
		}
	}
	guru, tgl, err := s.guruCetak(g)
	if err != nil {
		return nil, err
	}
	data, err := ijazahpdf.Buat(jenis, ijazahpdf.Data{
		NamaLengkap: "CONTOH Muhammad Fatih", NamaIjazah: "CONTOH Muhammad Fatih bin Abdullah", NamaArab: "محمد فاتح بن عبد الله", Guru: guru, Tanggal: tgl,
	})
	if err != nil {
		return nil, pesanCetak(err)
	}
	return &IjazahPDF{NamaFile: "contoh-" + j.berkas + ".pdf", Data: data}, nil
}

// --- ZIP of one batch ---------------------------------------------------------------

type ijazahZipJenis struct {
	jenis ijazahJenis
	guru  ijazahpdf.Guru
	tgl   time.Time
}

// IjazahZip is a prepared ZIP of one batch's certificates.
type IjazahZip struct {
	NamaFile string
	baris    []models.ProgramIjazah
	jenis    []ijazahZipJenis
}

// SiapkanZip selects the approved participants of a batch and the
// certificates whose teacher data is complete. jk "L" or "P" keeps only ikhwan
// or akhwat; "" takes everyone.
func (s *ProgramIjazahService) SiapkanZip(ctx context.Context, programID, batchID int64, jk string) (*IjazahZip, error) {
	label, ok := map[string]string{"": "", "L": "ikhwan", "P": "akhwat"}[jk]
	if !ok {
		return nil, ijazahErr("Pilih ikhwan atau akhwat")
	}
	e, err := s.SiapkanEkspor(ctx, programID, batchID, false)
	if err != nil {
		return nil, err
	}
	kini, _, err := s.guruIjazah(ctx, programID, batchID)
	if err != nil {
		return nil, err
	}
	out := &IjazahZip{NamaFile: "pdf-" + e.NamaFile, baris: e.Baris}
	if jk != "" {
		out.NamaFile = "pdf-" + label + "-" + e.NamaFile
		out.baris = slices.DeleteFunc(slices.Clone(e.Baris), func(x models.ProgramIjazah) bool { return x.JenisKelamin != jk })
		if len(out.baris) == 0 {
			return nil, ijazahErr("Belum ada ijazah %s yang disetujui di batch ini", label)
		}
	}
	for _, j := range ijazahDaftarJenis {
		g := kini[j.kode]
		if !g.Lengkap {
			continue
		}
		guru, tgl, err := s.guruCetak(g)
		if err != nil {
			return nil, err
		}
		out.jenis = append(out.jenis, ijazahZipJenis{jenis: j, guru: guru, tgl: tgl})
	}
	if len(out.jenis) == 0 {
		return nil, ijazahErr("Lengkapi dulu data guru batch ini, baru ijazah bisa dibuat")
	}
	return out, nil
}

// TulisZipPDF writes one folder per certificate kind. A participant whose PDF
// cannot be made does not stop the rest; they are listed in GAGAL.txt.
func (s *ProgramIjazahService) TulisZipPDF(ctx context.Context, w io.Writer, z *IjazahZip) error {
	zw := zip.NewWriter(w)
	gagal := []string{}
	for i, x := range z.baris {
		for _, j := range z.jenis {
			if err := ctx.Err(); err != nil {
				return err
			}
			data, err := s.cetakPeserta(x, j.jenis.kode, j.guru, j.tgl)
			if err != nil {
				pesan := "Terjadi kesalahan saat membuat PDF"
				var ie *IjazahError
				if errors.As(err, &ie) {
					pesan = err.Error()
				} else {
					slog.Error("cetak ijazah", "order", x.OrderID, "jenis", j.jenis.kode, "error", err)
				}
				gagal = append(gagal, fmt.Sprintf("%03d %s - %s: %s", i+1, x.NamaLengkap, j.jenis.label, pesan))
				continue
			}
			f, err := zw.CreateHeader(&zip.FileHeader{
				Name: fmt.Sprintf("%s/%03d-%s.pdf", j.jenis.berkas, i+1, ijazahSlug(x.NamaLengkap, 50)), Method: zip.Store, Modified: s.now(),
			})
			if err != nil {
				return err
			}
			if _, err := f.Write(data); err != nil {
				return err
			}
		}
	}
	if len(gagal) > 0 {
		f, err := zw.Create("GAGAL.txt")
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, "Ijazah berikut belum bisa dibuat:\r\n"+strings.Join(gagal, "\r\n")+"\r\n"); err != nil {
			return err
		}
	}
	return zw.Close()
}

// --- Ijazah Program page (admin_kelas, cs, super_admin) -------------------------------

func hitungIjazah(b *models.ProgramIjazahBatch, x models.ProgramIjazah) {
	b.Lulus++
	switch x.Status {
	case models.IjazahSudahIsi:
		b.PerluDicek++
	case models.IjazahDisetujui:
		b.Disetujui++
	}
}

// batchIjazah lists a program's batches with their certificate counts, and
// the batch to show. A program without batches has one entry with id 0.
func (s *ProgramIjazahService) batchIjazah(ctx context.Context, p *models.LeadProgram, want int64) ([]models.ProgramIjazahBatch, int64, []models.ProgramPeserta, map[int64]models.ProgramIjazah, error) {
	batches, err := s.querier.ListProgramBatches(ctx, p.ProdukID)
	if err != nil {
		return nil, 0, nil, nil, err
	}
	sesi, err := s.querier.ListProgramSesi(ctx, p.ID)
	if err != nil {
		return nil, 0, nil, nil, err
	}
	peserta, err := s.querier.ListProgramPeserta(ctx, p.ProdukID, 0)
	if err != nil {
		return nil, 0, nil, nil, err
	}
	tanpaBatch := len(batches) == 0
	batches, tampil := programBatches(p, batches, sesi, peserta, want)
	if tanpaBatch {
		batches = []models.ProgramBatch{{Nama: "Semua peserta"}}
	}
	rows, err := s.querier.ListProgramIjazah(ctx, p.ID)
	if err != nil {
		return nil, 0, nil, nil, err
	}
	out := make([]models.ProgramIjazahBatch, 0, len(batches))
	for _, b := range batches {
		kini, _, err := s.guruIjazah(ctx, p.ID, b.ID)
		if err != nil {
			return nil, 0, nil, nil, err
		}
		siap := true
		for _, j := range ijazahDaftarJenis {
			siap = siap && kini[j.kode].Lengkap
		}
		x := models.ProgramIjazahBatch{ID: b.ID, Nama: b.Nama, Mulai: b.Mulai, GuruSiap: siap}
		for _, o := range peserta {
			if r, ada := rows[o.OrderID]; ada && (tanpaBatch || o.BatchID == b.ID) {
				hitungIjazah(&x, r)
			}
		}
		out = append(out, x)
	}
	if !tanpaBatch {
		peserta = filterPesertaBatch(peserta, tampil)
	}
	return out, tampil, peserta, rows, nil
}

// DaftarProgram lists the short programs that can have certificates.
func (s *ProgramIjazahService) DaftarProgram(ctx context.Context) ([]models.ProgramIjazahRingkas, error) {
	programs, err := s.querier.ListLeadPrograms(ctx)
	if err != nil {
		return nil, err
	}
	out := []models.ProgramIjazahRingkas{}
	for i := range programs {
		p := &programs[i]
		if p.Jenis != LeadProgramJenisProgram || p.ProdukID <= 0 {
			continue
		}
		b, _, _, _, err := s.batchIjazah(ctx, p, -1)
		if err != nil {
			return nil, err
		}
		out = append(out, models.ProgramIjazahRingkas{ID: p.ID, Nama: p.Nama, Batch: b})
	}
	return out, nil
}

// Halaman is the Ijazah Program page of one batch (batchID < 0 = default):
// participants who passed and the teachers, without phone numbers. It also
// applies the automatic lulus rule.
func (s *ProgramIjazahService) Halaman(ctx context.Context, programID, batchID int64) (*models.ProgramIjazahHalaman, error) {
	return s.halaman(ctx, programID, batchID, true)
}

// HalamanBaca is Halaman without marking anyone lulus (AI read tools).
func (s *ProgramIjazahService) HalamanBaca(ctx context.Context, programID, batchID int64) (*models.ProgramIjazahHalaman, error) {
	return s.halaman(ctx, programID, batchID, false)
}

func (s *ProgramIjazahService) halaman(ctx context.Context, programID, batchID int64, cekLulus bool) (*models.ProgramIjazahHalaman, error) {
	p, err := s.program(ctx, programID)
	if err != nil {
		return nil, err
	}
	_, tampil, _, _, err := s.batchIjazah(ctx, p, batchID)
	if err != nil {
		return nil, err
	}
	// Same rule as the CRM program page, so both list the same graduates.
	if cekLulus {
		if _, err := s.CekLulusOtomatis(ctx, programID, tampil, 0); err != nil {
			slog.Error("lulus otomatis", "program", programID, "batch", tampil, "error", err)
		}
	}
	batches, tampil, peserta, rows, err := s.batchIjazah(ctx, p, tampil)
	if err != nil {
		return nil, err
	}
	out := &models.ProgramIjazahHalaman{ID: p.ID, Nama: p.Nama, Batches: batches, BatchID: tampil, Peserta: []models.ProgramIjazahPesertaLulus{}}
	for _, b := range batches {
		if b.ID == tampil {
			out.BatchNama = b.Nama
		}
	}
	for _, o := range peserta {
		if x, ada := rows[o.OrderID]; ada {
			lengkapiIjazah(&x)
			out.Peserta = append(out.Peserta, models.ProgramIjazahPesertaLulus{OrderID: o.OrderID, OrderNo: o.OrderNo, Nama: o.Nama, Ijazah: &x})
		}
	}
	if out.Guru, err = s.GuruBatch(ctx, programID, tampil); err != nil {
		return nil, err
	}
	return out, nil
}
