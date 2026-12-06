package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Pengingat kelas: one WhatsApp reminder per santri before every meeting,
// from the Admin Kelas number through the shared send engine. Reminders are
// planned ahead and checked again right before sending (schedule, santri,
// class, link and mode), so late changes are honoured.

const (
	PengingatPurpose    = "pengingat_kelas"
	PengingatRefType    = "jadwal_pertemuan"
	pengingatPrioritas  = 20
	pengingatJendela    = 36 * time.Hour
	pengingatJamSubuh   = "07:00"
	pengingatLinkKosong = "(link ada di grup kelas)"
	pengingatMajuJam    = 6
	PengingatModeMati   = "mati"
	PengingatModePilot  = "pilot"
	PengingatModeSemua  = "semua"
)

// PengingatVariabel lists the reminder template variables in display order.
var PengingatVariabel = []string{"{panggilan}", "{nama}", "{kelas}", "{guru}", "{hari}", "{tanggal}", "{jam}", "{kapan}", "{link_zoom}", "{pengirim}"}

var pengingatNamaHari = map[time.Weekday]string{
	time.Monday: "Senin", time.Tuesday: "Selasa", time.Wednesday: "Rabu", time.Thursday: "Kamis",
	time.Friday: "Jumat", time.Saturday: "Sabtu", time.Sunday: "Ahad",
}

type PengingatRencanaResult struct {
	Dibuat     int
	Batal      int
	DataKurang int
	Note       string
}

type PengingatService struct {
	q        *queries.Querier
	jadwal   *JadwalPertemuanService
	outbox   *AdminKelasOutboxService
	pencatat *SapaService // optional: stores sent reminders in the Sapa inbox
	now      func() time.Time
	log      *slog.Logger
}

func NewPengingatService(q *queries.Querier, jadwal *JadwalPertemuanService, outbox *AdminKelasOutboxService) *PengingatService {
	s := &PengingatService{q: q, jadwal: jadwal, outbox: outbox, now: time.Now, log: slog.Default()}
	if outbox != nil {
		outbox.Daftar(PengingatPurpose, AKHandler{Cek: s.cek, Sent: s.terkirim})
	}
	return s
}

// SetPencatat lets sent reminders appear in the santri's Sapa thread.
func (s *PengingatService) SetPencatat(sapa *SapaService) { s.pencatat = sapa }

// pengingatWaktu returns when a reminder for a meeting may go out, the last
// moment it is still useful, and the {kapan} word.
func pengingatWaktu(mulai time.Time, jamSebelum, batasJam int64) (nb, batas time.Time, kapan string) {
	mulai = mulai.In(wib)
	if mulai.Format("15:04") < pengingatJamSubuh {
		kemarin := mulai.AddDate(0, 0, -1)
		nb = time.Date(kemarin.Year(), kemarin.Month(), kemarin.Day(), 20, 0, 0, 0, wib)
		batas = time.Date(kemarin.Year(), kemarin.Month(), kemarin.Day(), 21, 30, 0, 0, wib)
		return nb, batas, "besok"
	}
	return mulai.Add(-time.Duration(jamSebelum) * time.Hour), mulai.Add(-time.Duration(batasJam) * time.Hour), "hari ini"
}

func pengingatMulai(tanggal, jam string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02 15:04", tanggal+" "+strings.TrimSpace(jam), wib)
}

func pengingatKey(jadwalID, santriID int64, tanggal, jam string) string {
	return fmt.Sprintf("pengingat:%d:%d:%sT%s", jadwalID, santriID, tanggal, strings.TrimSpace(jam))
}

// pengingatDariKey reads jadwal, santri, date and time back from a key.
var pengingatKirimUlang = regexp.MustCompile(`:r\d+$`)

func pengingatDariKey(key string) (jadwalID, santriID int64, tanggal, jam string, ok bool) {
	// A manual resend adds ":r<n>"; it names the same meeting.
	key = pengingatKirimUlang.ReplaceAllString(key, "")
	p := strings.SplitN(key, ":", 4)
	if len(p) != 4 || p[0] != "pengingat" {
		return 0, 0, "", "", false
	}
	var err1, err2 error
	jadwalID, err1 = strconv.ParseInt(p[1], 10, 64)
	santriID, err2 = strconv.ParseInt(p[2], 10, 64)
	tj := strings.SplitN(p[3], "T", 2)
	if err1 != nil || err2 != nil || len(tj) != 2 {
		return 0, 0, "", "", false
	}
	return jadwalID, santriID, tj[0], tj[1], true
}

type pengingatData struct {
	Santri, Kelas, Guru, GuruJK, LinkZoom, Kapan, Pengirim string
	Mulai                                                  time.Time
}

func pengingatRender(isi string, d pengingatData) string {
	link := strings.TrimSpace(d.LinkZoom)
	if link == "" {
		link = pengingatLinkKosong
	}
	m := d.Mulai.In(wib)
	return sapaRenderTambah(isi, sapaSantriData{Nama: d.Santri, Kelas: d.Kelas, Guru: d.Guru, GuruJenisKelamin: d.GuruJK}, d.Pengirim, m, map[string]string{
		"{hari}":      pengingatNamaHari[m.Weekday()],
		"{tanggal}":   fmt.Sprintf("%d %s", m.Day(), namaBulanID[m.Month()-1]),
		"{jam}":       m.Format("15.04"),
		"{kapan}":     d.Kapan,
		"{link_zoom}": link,
	})
}

// pilihTemplate rotates active templates per jadwal and santri.
func pilihTemplate(tpl []queries.PengingatTemplate, jadwalID, santriID int64) (queries.PengingatTemplate, bool) {
	if len(tpl) == 0 {
		return queries.PengingatTemplate{}, false
	}
	return tpl[(jadwalID+santriID)%int64(len(tpl))], true
}

type pengingatRencana struct {
	in    AKEnqueue
	mulai time.Time
}

// Rencanakan queues reminders for meetings in the next 36 hours.
func (s *PengingatService) Rencanakan(ctx context.Context) (PengingatRencanaResult, error) {
	var res PengingatRencanaResult
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return res, err
	}
	if set.PengingatMode == PengingatModeMati {
		res.Note = "pengingat dimatikan"
		return res, nil
	}
	now := s.now().In(wib)
	hariIni := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, wib)
	if s.jadwal != nil {
		if err := s.jadwal.EnsureRoutineOccurrences(hariIni, hariIni.AddDate(0, 0, 2), nil); err != nil {
			return res, err
		}
	}
	tpl, err := s.q.ListPengingatTemplateAktif(ctx)
	if err != nil {
		return res, err
	}
	if len(tpl) == 0 {
		res.Note = "belum ada template pengingat aktif"
		return res, nil
	}
	pertemuan, err := s.q.ListPertemuanAkanDatang(ctx, queries.ListPertemuanAkanDatangParams{
		Dari: hariIni.Format("2006-01-02"), Sampai: hariIni.AddDate(0, 0, 2).Format("2006-01-02"), Mode: set.PengingatMode,
	})
	if err != nil {
		return res, err
	}
	var rencana []pengingatRencana
	for _, p := range pertemuan {
		mulai, err := pengingatMulai(p.Tanggal, p.JamMulai)
		if err != nil || !mulai.After(now) || mulai.Sub(now) > pengingatJendela {
			continue
		}
		nb, batas, kapan := pengingatWaktu(mulai, set.PengingatJamSebelum, set.PengingatBatasJam)
		if !batas.After(now) {
			continue
		}
		if nb.Before(now) {
			nb = now
		}
		santri, err := s.q.ListSantriPengingatKelas(ctx, queries.ListSantriPengingatKelasParams{KelasID: sql.NullInt64{Int64: p.KelasID, Valid: true}, Tanggal: p.Tanggal})
		if err != nil {
			return res, err
		}
		for _, st := range santri {
			phone := NormalizeLeadPhone(st.NoWa)
			if phone == "" {
				res.DataKurang++
				continue
			}
			ctxRow, err := s.q.GetPengingatKonteks(ctx, queries.GetPengingatKonteksParams{SantriID: st.ID, JadwalID: p.ID})
			if err != nil {
				return res, err
			}
			t, _ := pilihTemplate(tpl, p.ID, st.ID)
			body := pengingatRender(t.Isi, pengingatData{Santri: st.Nama, Kelas: ctxRow.NamaKelas, Guru: ctxRow.GuruNama, GuruJK: ctxRow.GuruJenisKelamin,
				LinkZoom: ctxRow.LinkZoom, Kapan: kapan, Pengirim: set.NamaPengirim, Mulai: mulai})
			b := batas
			rencana = append(rencana, pengingatRencana{mulai: mulai, in: AKEnqueue{
				Purpose: PengingatPurpose, ToPhone: phone, Body: body, RefType: PengingatRefType, RefID: p.ID, SantriID: st.ID,
				IdempotencyKey: pengingatKey(p.ID, st.ID, p.Tanggal, p.JamMulai), Prioritas: pengingatPrioritas,
				NotBefore: nb, KirimPalingLambat: &b,
			}})
		}
	}
	pengingatAturKapasitas(rencana, set.JedaMaxDetik, now)
	for _, r := range rencana {
		_, baru, err := s.outbox.Enqueue(ctx, nil, r.in)
		if err != nil {
			return res, err
		}
		if baru {
			res.Dibuat++
		}
	}
	return res, nil
}

// pengingatAturKapasitas starts reminders earlier when more share one
// deadline than the send gap lets through between their start and deadline.
func pengingatAturKapasitas(rencana []pengingatRencana, jedaMax int64, now time.Time) {
	if jedaMax < 1 {
		jedaMax = 1
	}
	grup := map[int64][]int{}
	for i, r := range rencana {
		grup[r.in.KirimPalingLambat.Unix()] = append(grup[r.in.KirimPalingLambat.Unix()], i)
	}
	keys := make([]int64, 0, len(grup))
	for k := range grup {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool { return keys[a] < keys[b] })
	for _, k := range keys {
		idx := grup[k]
		awal := rencana[idx[0]].in.NotBefore
		for _, i := range idx {
			if rencana[i].in.NotBefore.Before(awal) {
				awal = rencana[i].in.NotBefore
			}
		}
		muat := int(time.Unix(k, 0).Sub(awal).Seconds()) / int(jedaMax)
		if len(idx) <= muat {
			continue
		}
		for _, i := range idx {
			maju := rencana[i].mulai.Add(-pengingatMajuJam * time.Hour)
			if maju.Before(now) {
				maju = now
			}
			if maju.Before(rencana[i].in.NotBefore) {
				rencana[i].in.NotBefore = maju
			}
		}
	}
}

// cek runs right before a reminder is sent.
func (s *PengingatService) cek(ctx context.Context, row queries.WaOutbox) (AKCek, error) {
	jadwalID, santriID, tanggal, jam, ok := pengingatDariKey(row.IdempotencyKey)
	if !ok {
		return AKCek{Alasan: "kunci pengingat tidak dikenal"}, nil
	}
	k, err := s.q.GetPengingatKonteks(ctx, queries.GetPengingatKonteksParams{SantriID: santriID, JadwalID: jadwalID})
	if errors.Is(err, sql.ErrNoRows) {
		return AKCek{Alasan: "jadwal atau santri sudah dihapus"}, nil
	}
	if err != nil {
		return AKCek{}, err
	}
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return AKCek{}, err
	}
	switch {
	case set.PengingatMode == PengingatModeMati:
		return AKCek{Alasan: "pengingat dimatikan"}, nil
	case set.PengingatMode == PengingatModePilot && k.PengingatPilot != 1:
		return AKCek{Alasan: "kelas tidak lagi ikut pilot pengingat"}, nil
	case k.JadwalStatus != "dijadwalkan":
		return AKCek{Alasan: "jadwal sudah " + k.JadwalStatus}, nil
	case k.Tanggal != tanggal || strings.TrimSpace(k.JamMulai) != jam:
		return AKCek{Alasan: "jadwal dipindah ke " + k.Tanggal + " " + k.JamMulai}, nil
	case k.KelasAktif != 1:
		return AKCek{Alasan: "kelas nonaktif"}, nil
	case k.SantriStatus != "aktif":
		return AKCek{Alasan: "status santri sekarang " + k.SantriStatus}, nil
	case k.SantriKelasID != k.KelasID:
		return AKCek{Alasan: "santri pindah kelas"}, nil
	case k.CutiMulai != "" && k.CutiMulai <= tanggal && (k.CutiSelesai == "" || k.CutiSelesai >= tanggal):
		return AKCek{Alasan: "santri sedang cuti"}, nil
	case k.PengingatOptOut == 1:
		return AKCek{Alasan: "santri tidak ingin menerima pengingat"}, nil
	case NormalizeLeadPhone(k.NoWa) == "":
		return AKCek{Alasan: "nomor WA santri kosong atau tidak valid"}, nil
	}
	mulai, err := pengingatMulai(tanggal, jam)
	if err != nil {
		return AKCek{Alasan: "jam pertemuan tidak valid"}, nil
	}
	tpl, err := s.q.ListPengingatTemplateAktif(ctx)
	if err != nil {
		return AKCek{}, err
	}
	t, ada := pilihTemplate(tpl, jadwalID, santriID)
	if !ada {
		return AKCek{Alasan: "tidak ada template pengingat aktif"}, nil
	}
	_, _, kapan := pengingatWaktu(mulai, set.PengingatJamSebelum, set.PengingatBatasJam)
	body := pengingatRender(t.Isi, pengingatData{Santri: k.SantriNama, Kelas: k.NamaKelas, Guru: k.GuruNama, GuruJK: k.GuruJenisKelamin,
		LinkZoom: k.LinkZoom, Kapan: kapan, Pengirim: set.NamaPengirim, Mulai: mulai})
	return AKCek{Kirim: true, Body: body}, nil
}

// terkirim stores the reminder in the Sapa thread (not as a riayah contact).
func (s *PengingatService) terkirim(ctx context.Context, q *queries.Querier, row queries.WaOutbox, msgID string) error {
	if s.pencatat == nil || row.Uji == 1 || !row.SantriID.Valid {
		return nil
	}
	return s.pencatat.CatatPesanOtomatis(ctx, q, row.SantriID.Int64, row.ToChatID, row.Body, msgID)
}

// DataKurang lists classes in scope whose reminders lack a link or schedule.
func (s *PengingatService) DataKurang(ctx context.Context) ([]models.PengingatDataKurang, error) {
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return nil, err
	}
	mode := set.PengingatMode
	if mode == PengingatModeMati {
		mode = PengingatModeSemua // still worth fixing before switching on
	}
	rows, err := s.q.ListKelasDataKurangPengingat(ctx, mode)
	if err != nil {
		return nil, err
	}
	out := make([]models.PengingatDataKurang, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.PengingatDataKurang{KelasID: r.ID, NamaKelas: r.NamaKelas, Alasan: r.Alasan, SantriAktif: r.SantriAktif})
	}
	return out, nil
}

// --- settings, templates and page ---------------------------------------------

// SimpanPengaturan stores the reminder mode and timing.
func (s *PengingatService) SimpanPengaturan(ctx context.Context, actorID int64, in models.PengingatPengaturan) error {
	switch {
	case in.Mode != PengingatModeMati && in.Mode != PengingatModePilot && in.Mode != PengingatModeSemua:
		return sapaInputErr("mode pengingat harus mati, pilot, atau semua")
	case in.JamSebelum < 2 || in.JamSebelum > 8:
		return sapaInputErr("pengingat dikirim 2–8 jam sebelum kelas")
	case in.BatasJam < 0 || in.BatasJam > 3:
		return sapaInputErr("batas kirim 0–3 jam sebelum kelas")
	case in.BatasJam >= in.JamSebelum:
		return sapaInputErr("batas kirim harus lebih dekat ke jam kelas daripada waktu mulai kirim")
	}
	return s.q.UpdatePengingatPengaturan(ctx, queries.UpdatePengingatPengaturanParams{
		PengingatMode: in.Mode, PengingatJamSebelum: in.JamSebelum, PengingatBatasJam: in.BatasJam,
		UpdatedBy: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, UpdatedAt: s.now().UTC().Truncate(time.Second),
	})
}

func pengingatValidTemplate(in *models.PengingatTemplateInput) error {
	in.Nama, in.Isi = strings.TrimSpace(in.Nama), strings.TrimSpace(in.Isi)
	if in.Nama == "" || utf8RuneLen(in.Nama) > 60 {
		return sapaInputErr("nama template wajib, maksimal 60 karakter")
	}
	if in.Isi == "" || utf8RuneLen(in.Isi) > sapaPanjangPesanMax {
		return sapaInputErr("isi template 1–%d karakter", sapaPanjangPesanMax)
	}
	known := map[string]bool{}
	for _, v := range PengingatVariabel {
		known[v] = true
	}
	for _, v := range sapaVariabelRe.FindAllString(in.Isi, -1) {
		if !known[v] {
			return sapaInputErr("variabel %s tidak dikenal", v)
		}
	}
	if !strings.Contains(in.Isi, "{jam}") {
		return sapaInputErr("template pengingat wajib memuat {jam}")
	}
	return nil
}

func utf8RuneLen(s string) int { return len([]rune(s)) }

// BuatTemplate adds a reminder template; saving it is Admin Kelas' approval.
func (s *PengingatService) BuatTemplate(ctx context.Context, in models.PengingatTemplateInput) error {
	if err := pengingatValidTemplate(&in); err != nil {
		return err
	}
	_, err := s.q.CreatePengingatTemplate(ctx, queries.CreatePengingatTemplateParams{Nama: in.Nama, Isi: in.Isi, IsAktif: boolInt(in.IsAktif), Now: s.now().UTC()})
	return err
}

// UbahTemplate edits a template. At least one template stays active.
func (s *PengingatService) UbahTemplate(ctx context.Context, id int64, in models.PengingatTemplateInput) error {
	if err := pengingatValidTemplate(&in); err != nil {
		return err
	}
	cur, err := s.q.GetPengingatTemplate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSapaTidakAda
	}
	if err != nil {
		return err
	}
	if cur.IsAktif == 1 && !in.IsAktif {
		aktif, err := s.q.ListPengingatTemplateAktif(ctx)
		if err != nil {
			return err
		}
		if len(aktif) <= 1 {
			return sapaInputErr("minimal satu template pengingat harus aktif")
		}
	}
	return s.q.UpdatePengingatTemplate(ctx, queries.UpdatePengingatTemplateParams{Nama: in.Nama, Isi: in.Isi, IsAktif: boolInt(in.IsAktif), Now: s.now().UTC(), ID: id})
}

// pengingatContoh renders a template with sample data for the preview.
func (s *PengingatService) pengingatContoh(isi, pengirim string) string {
	n := s.now().In(wib).AddDate(0, 0, 1)
	mulai := time.Date(n.Year(), n.Month(), n.Day(), 19, 30, 0, 0, wib)
	return pengingatRender(isi, pengingatData{Santri: "Ahmad Fauzi", Kelas: "Tahsin Dasar 1", Guru: "Ali Rahman", GuruJK: "L",
		LinkZoom: "https://us02web.zoom.us/j/1234567890", Kapan: "hari ini", Pengirim: pengirim, Mulai: mulai})
}

// Halaman loads the reminder tab.
func (s *PengingatService) Halaman(ctx context.Context) (models.PengingatHalaman, error) {
	var h models.PengingatHalaman
	set, err := s.q.GetSapaPengaturan(ctx)
	if err != nil {
		return h, err
	}
	h.Pengaturan = models.PengingatPengaturan{Mode: set.PengingatMode, JamSebelum: set.PengingatJamSebelum, BatasJam: set.PengingatBatasJam}
	h.Variabel = PengingatVariabel
	tpl, err := s.q.ListPengingatTemplate(ctx)
	if err != nil {
		return h, err
	}
	h.Template = make([]models.PengingatTemplate, 0, len(tpl))
	for _, t := range tpl {
		h.Template = append(h.Template, models.PengingatTemplate{ID: t.ID, Nama: t.Nama, Isi: t.Isi, IsAktif: t.IsAktif == 1, Pratinjau: s.pengingatContoh(t.Isi, set.NamaPengirim)})
	}
	awal := awalHariWIB(s.now())
	h.Ringkasan.Tanggal = awal.Format("2006-01-02")
	counts, err := s.q.CountPengingatStatusRentang(ctx, queries.CountPengingatStatusRentangParams{Dari: awal.UTC(), Sampai: awal.AddDate(0, 0, 1).UTC()})
	if err != nil {
		return h, err
	}
	for _, c := range counts {
		switch c.Status {
		case "queued", "sending":
			h.Ringkasan.Dijadwalkan += c.Jumlah
		case "sent":
			h.Ringkasan.Terkirim += c.Jumlah
		case "cancelled":
			h.Ringkasan.Batal += c.Jumlah
		case "expired":
			h.Ringkasan.Kedaluwarsa += c.Jumlah
		default:
			h.Ringkasan.Gagal += c.Jumlah
		}
	}
	if h.DataKurang, err = s.DataKurang(ctx); err != nil {
		return h, err
	}
	return h, nil
}

const pengingatRiwayatBatas = 3000

// pengingatStatusRiwayat maps an outbox status to the history status.
func pengingatStatusRiwayat(status string) string {
	switch status {
	case "sent":
		return "terkirim"
	case "queued", "sending":
		return "menunggu"
	case "cancelled":
		return "batal"
	case "expired":
		return "lewat_batas"
	default: // failed, uncertain
		return "gagal"
	}
}

func pengingatHitung(j *models.PengingatRiwayatJumlah, status string) {
	switch status {
	case "terkirim":
		j.Terkirim++
	case "menunggu":
		j.Menunggu++
	case "batal":
		j.Batal++
	case "lewat_batas":
		j.LewatBatas++
	default:
		j.Gagal++
	}
}

// Riwayat lists the reminders planned for one WIB day (YYYY-MM-DD; empty is
// today), grouped per meeting, with each message as it was sent or queued.
func (s *PengingatService) Riwayat(ctx context.Context, tanggal string) (models.PengingatRiwayat, error) {
	var r models.PengingatRiwayat
	awal := awalHariWIB(s.now())
	if tanggal != "" {
		t, err := time.ParseInLocation("2006-01-02", tanggal, wib)
		if err != nil {
			return r, sapaInputErr("tanggal tidak valid")
		}
		awal = t
	}
	r.Tanggal = awal.Format("2006-01-02")
	rows, err := s.q.ListPengingatRiwayat(ctx, queries.ListPengingatRiwayatParams{
		Dari: awal.UTC(), Sampai: awal.AddDate(0, 0, 1).UTC(), Batas: pengingatRiwayatBatas,
	})
	if err != nil {
		return r, err
	}
	r.Terpotong = len(rows) >= pengingatRiwayatBatas
	r.Pertemuan = []models.PengingatRiwayatPertemuan{}
	idx := map[string]int{}
	for _, row := range rows {
		_, _, tgl, jam, _ := pengingatDariKey(row.IdempotencyKey)
		kunci := fmt.Sprintf("%d|%s|%s", row.JadwalID, tgl, jam)
		i, ada := idx[kunci]
		if !ada {
			nama := row.NamaKelas
			if nama == "" {
				nama = "Kelas tidak ditemukan"
			}
			r.Pertemuan = append(r.Pertemuan, models.PengingatRiwayatPertemuan{
				JadwalID: row.JadwalID, KelasID: row.KelasID, NamaKelas: nama, Tanggal: tgl, Jam: strings.ReplaceAll(jam, ":", "."),
				Pesan: []models.PengingatRiwayatPesan{},
			})
			i = len(r.Pertemuan) - 1
			idx[kunci] = i
		}
		st := pengingatStatusRiwayat(row.Status)
		waktu := row.UpdatedAt
		switch {
		case st == "terkirim" && row.SentAt.Valid:
			waktu = row.SentAt.Time
		case st == "menunggu":
			waktu = row.NotBefore
		}
		ket := strings.TrimSpace(row.LastError)
		if st == "terkirim" {
			ket = ""
		} else if row.Status == "uncertain" && ket == "" {
			ket = "GOWA tidak bisa memastikan pesan terkirim"
		}
		nama := row.SantriNama
		if nama == "" {
			nama = "Santri tidak ditemukan"
		}
		p := &r.Pertemuan[i]
		p.Pesan = append(p.Pesan, models.PengingatRiwayatPesan{
			ID: row.ID, SantriID: row.SantriID, SantriNama: nama, Status: st, Waktu: waktu.In(wib).Format("15:04"),
			Isi: row.Body, Keterangan: ket, Uji: row.Uji == 1,
		})
		pengingatHitung(&p.Jumlah, st)
		pengingatHitung(&r.Jumlah, st)
	}
	sort.SliceStable(r.Pertemuan, func(a, b int) bool {
		pa, pb := r.Pertemuan[a], r.Pertemuan[b]
		if pa.Tanggal+pa.Jam != pb.Tanggal+pb.Jam {
			return pa.Tanggal+pa.Jam < pb.Tanggal+pb.Jam
		}
		return pa.NamaKelas < pb.NamaKelas
	})
	for i := range r.Pertemuan {
		sort.SliceStable(r.Pertemuan[i].Pesan, func(a, b int) bool {
			return r.Pertemuan[i].Pesan[a].SantriNama < r.Pertemuan[i].Pesan[b].SantriNama
		})
	}
	return r, nil
}
