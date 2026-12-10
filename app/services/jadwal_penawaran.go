package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// JadwalPenawaranService manages the class schedules offered to calon santri
// (/app/jadwal-penawaran) and what the CS AI bridge reads from them.
//
// A seat counts as taken when a lead with that schedule has a verified
// payment (verified_at) on or after the schedule's periode_mulai and the lead
// is not lost. Quota is per gender (L/P). "Mulai periode baru" moves
// periode_mulai to now, so the next intake starts from zero.
type JadwalPenawaranService struct {
	querier *queries.Querier
	now     func() time.Time
}

func NewJadwalPenawaranService(querier *queries.Querier) *JadwalPenawaranService {
	return &JadwalPenawaranService{querier: querier, now: time.Now}
}

var (
	ErrJadwalNotFound = errors.New("jadwal tidak ditemukan")
	jadwalKodeRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)
	jamRe             = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

var hariNama = map[int]string{1: "Senin", 2: "Selasa", 3: "Rabu", 4: "Kamis", 5: "Jum'at", 6: "Sabtu", 7: "Ahad"}

// parseHari turns "3,6" into [3 6] (sorted, unique, 1..7).
func parseHari(raw string) ([]int, error) {
	seen := map[int]bool{}
	var out []int
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		d, err := strconv.Atoi(p)
		if err != nil || d < 1 || d > 7 {
			return nil, fmt.Errorf("hari %q tidak valid", p)
		}
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("pilih minimal satu hari")
	}
	sort.Ints(out)
	return out, nil
}

func joinHari(days []int) string {
	parts := make([]string, len(days))
	for i, d := range days {
		parts[i] = strconv.Itoa(d)
	}
	return strings.Join(parts, ",")
}

// JadwalLabel is the human text, e.g. "Rabu & Sabtu 19.30–21.00 WIB".
func JadwalLabel(hari, mulai, selesai string) string {
	return fmt.Sprintf("%s %s–%s WIB", hariLabel(hari), strings.ReplaceAll(mulai, ":", "."), strings.ReplaceAll(selesai, ":", "."))
}

// hariLabel is e.g. "Rabu & Sabtu" for "3,6".
func hariLabel(hari string) string {
	days, _ := parseHari(hari)
	names := make([]string, 0, len(days))
	for _, d := range days {
		names = append(names, hariNama[d])
	}
	var h string
	switch len(names) {
	case 0:
		h = "-"
	case 1:
		h = names[0]
	default:
		h = strings.Join(names[:len(names)-1], ", ") + " & " + names[len(names)-1]
	}
	return h
}

func normalizeJadwalInput(req *models.JadwalPenawaranRequest) error {
	days, err := parseHari(req.Hari)
	if err != nil {
		return err
	}
	req.Hari = joinHari(days)
	req.JamMulai, req.JamSelesai = strings.TrimSpace(req.JamMulai), strings.TrimSpace(req.JamSelesai)
	if !jamRe.MatchString(req.JamMulai) || !jamRe.MatchString(req.JamSelesai) {
		return errors.New("jam harus format HH:MM")
	}
	if req.JamSelesai <= req.JamMulai {
		return errors.New("jam selesai harus setelah jam mulai")
	}
	req.Level = strings.TrimSpace(req.Level)
	if req.Level != "" && req.Level != "1" && req.Level != "2" {
		return errors.New("level harus kosong (semua level), 1, atau 2")
	}
	req.Gender = strings.ToUpper(strings.TrimSpace(req.Gender))
	if req.Gender != "" && req.Gender != "L" && req.Gender != "P" {
		return errors.New("jadwal untuk harus ikhwan, akhwat, atau keduanya")
	}
	if req.KuotaPerGender < 1 || req.KuotaPerGender > 500 {
		return errors.New("kuota per gender harus 1–500")
	}
	req.Catatan = truncateRunes(req.Catatan, 300)
	return nil
}

type jadwalSeats map[string]map[string]int64 // kode → gender (L/P) → seats taken

func (s *JadwalPenawaranService) seats(ctx context.Context, rows []queries.JadwalPenawaran) (jadwalSeats, error) {
	start := make(map[string]time.Time, len(rows))
	berjalan := map[string]bool{}
	for _, r := range rows {
		if r.Sumber == models.JadwalSumberKelasBerjalan {
			berjalan[r.Kode] = true
			continue
		}
		start[r.Kode] = r.PeriodeMulai
	}
	leads, err := s.querier.ListVerifiedLeadSeats(ctx)
	if err != nil {
		return nil, err
	}
	// Seats held by an active online payment session (spec §5.3).
	holds, err := s.querier.ListActiveSeatHolds(ctx, sql.NullTime{Time: s.now().UTC(), Valid: true})
	if err != nil {
		return nil, err
	}
	out := jadwalSeats{}
	for _, l := range leads {
		from, ok := start[l.JadwalKode]
		if !ok || !l.VerifiedAt.Valid || l.VerifiedAt.Time.Before(from) {
			continue
		}
		if out[l.JadwalKode] == nil {
			out[l.JadwalKode] = map[string]int64{}
		}
		out[l.JadwalKode][l.JenisKelamin]++
	}
	// Running-class slots: a seat stays taken from verification until the
	// santri is placed in a class, where class occupancy counts it.
	pending, err := s.querier.ListPendingKelasBerjalanSeats(ctx, sql.NullTime{Time: s.now().UTC().AddDate(0, 0, -kelasBerjalanTahanHari), Valid: true})
	if err != nil {
		return nil, err
	}
	for _, l := range pending {
		if out[l.JadwalKode] == nil {
			out[l.JadwalKode] = map[string]int64{}
		}
		out[l.JadwalKode][l.JenisKelamin]++
	}
	// Santri input manual (Form Tambah Santri) yang memilih jadwal ini.
	manual, err := s.querier.ListSantriManualJadwalSeats(ctx)
	if err != nil {
		return nil, err
	}
	tahan := s.now().UTC().AddDate(0, 0, -kelasBerjalanTahanHari)
	for _, m := range manual {
		if !santriManualMenahanKursi(m, start, berjalan, tahan) {
			continue
		}
		if out[m.JadwalKode] == nil {
			out[m.JadwalKode] = map[string]int64{}
		}
		out[m.JadwalKode][m.JenisKelamin]++
		out[m.JadwalKode][seatManualKey]++
	}
	for _, h := range holds {
		if _, ok := start[h.JadwalKode]; !ok && !berjalan[h.JadwalKode] {
			continue
		}
		if out[h.JadwalKode] == nil {
			out[h.JadwalKode] = map[string]int64{}
		}
		out[h.JadwalKode][h.JenisKelamin]++
	}
	return out, nil
}

// seatManualKey counts, inside a jadwalSeats entry, the seats that come from
// manually entered santri (already included in the L/P counts).
const seatManualKey = "manual"

// santriManualMenahanKursi reports whether a manually entered santri takes a
// seat now. On a new-class slot it counts from periode_mulai while the santri
// is aktif or cuti. On a running-class slot it counts only until the santri is
// placed in a class (class occupancy counts them then), at most 30 days.
func santriManualMenahanKursi(m queries.ListSantriManualJadwalSeatsRow, start map[string]time.Time, berjalan map[string]bool, tahan time.Time) bool {
	if berjalan[m.JadwalKode] {
		return !m.KelasID.Valid && m.Status == "aktif" && !m.CreatedAt.Before(tahan)
	}
	from, ok := start[m.JadwalKode]
	if !ok || m.CreatedAt.Before(from) {
		return false
	}
	return m.Status == "aktif" || m.Status == "cuti"
}

func toJadwalResponse(r queries.JadwalPenawaran, taken map[string]int64) models.JadwalPenawaranResponse {
	days, _ := parseHari(r.Hari)
	sisa := func(g string) int64 {
		if r.Gender != "" && r.Gender != g {
			return 0
		}
		return max(r.KuotaPerGender-taken[g], 0)
	}
	var tidakSesuai int64
	switch r.Gender {
	case "L":
		tidakSesuai = taken["P"]
	case "P":
		tidakSesuai = taken["L"]
	}
	return models.JadwalPenawaranResponse{
		ID: r.ID, Kode: r.Kode, Hari: r.Hari, HariList: days, Frekuensi: len(days),
		JamMulai: r.JamMulai, JamSelesai: r.JamSelesai, Label: JadwalLabel(r.Hari, r.JamMulai, r.JamSelesai),
		Level: r.Level, Gender: r.Gender, Untuk: jadwalUntuk(r.Gender), KuotaPerGender: r.KuotaPerGender, IsBuka: r.IsBuka == 1, Urutan: r.Urutan,
		Catatan: r.Catatan, PeriodeMulai: r.PeriodeMulai.UTC().Format(time.RFC3339),
		TerisiIkhwan: taken["L"], TerisiAkhwat: taken["P"], SisaIkhwan: sisa("L"), SisaAkhwat: sisa("P"),
		TanpaGender: taken[""], TidakSesuai: tidakSesuai, Sumber: r.Sumber, SantriManual: taken[seatManualKey],
	}
}

// List returns every schedule with its seat counts (admin page). It first
// brings the running-class slots up to date.
func (s *JadwalPenawaranService) List(ctx context.Context) ([]models.JadwalPenawaranResponse, error) {
	rows, err := s.querier.ListJadwalPenawaran(ctx)
	if err != nil {
		return nil, err
	}
	slots, changed, err := s.sinkronKelasBerjalan(ctx, rows)
	if err != nil {
		return nil, err
	}
	if changed {
		if rows, err = s.querier.ListJadwalPenawaran(ctx); err != nil {
			return nil, err
		}
	}
	taken, err := s.seats(ctx, rows)
	if err != nil {
		return nil, err
	}
	koreksi, err := s.koreksiAktif(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := make([]models.JadwalPenawaranResponse, 0, len(rows))
	for _, r := range rows {
		if taken[r.Kode] == nil {
			taken[r.Kode] = map[string]int64{}
		}
		slot, berjalan := slots[r.Kode]
		berjalan = berjalan && r.Sumber == models.JadwalSumberKelasBerjalan
		if berjalan {
			for _, k := range slot.kelas {
				taken[r.Kode][r.Gender] += min(k.Terisi, int64(kelasBerjalanMaks))
			}
		}
		kr := koreksi[r.ID]
		for _, g := range []string{"L", "P"} {
			taken[r.Kode][g] = max(taken[r.Kode][g]+kr.delta[g], 0)
		}
		resp := toJadwalResponse(r, taken[r.Kode])
		resp.KoreksiIkhwan, resp.KoreksiAkhwat = kr.delta["L"], kr.delta["P"]
		resp.Koreksi = kr.items
		if berjalan {
			resp.Kelas = slot.kelas
		}
		out = append(out, resp)
	}
	return out, nil
}

type jadwalKoreksiAktif struct {
	delta map[string]int64
	items []models.JadwalKoreksiItem
}

// koreksiAktif sums the manual seat corrections still in force per schedule:
// since periode_mulai on a new-class slot, the last 30 days on a running-class
// slot (placed santri are counted by class occupancy after that).
func (s *JadwalPenawaranService) koreksiAktif(ctx context.Context, rows []queries.JadwalPenawaran) (map[int64]jadwalKoreksiAktif, error) {
	tahan := s.now().UTC().AddDate(0, 0, -kelasBerjalanTahanHari)
	batas := make(map[int64]time.Time, len(rows))
	sejak := tahan
	for _, r := range rows {
		b := tahan
		if r.Sumber != models.JadwalSumberKelasBerjalan {
			b = r.PeriodeMulai
		}
		batas[r.ID] = b
		if b.Before(sejak) {
			sejak = b
		}
	}
	list, err := s.querier.ListJadwalPenawaranKoreksiSejak(ctx, sejak)
	if err != nil {
		return nil, err
	}
	out := map[int64]jadwalKoreksiAktif{}
	for _, k := range list {
		b, ok := batas[k.JadwalID]
		if !ok || k.CreatedAt.Before(b) {
			continue
		}
		a := out[k.JadwalID]
		if a.delta == nil {
			a.delta = map[string]int64{}
		}
		a.delta[k.Gender] += k.Delta
		a.items = append(a.items, models.JadwalKoreksiItem{
			ID: k.ID, Gender: k.Gender, Delta: k.Delta, Catatan: k.Catatan, Oleh: k.Oleh,
			CreatedAt: k.CreatedAt.UTC().Format(time.RFC3339),
		})
		out[k.JadwalID] = a
	}
	return out, nil
}

// Koreksi records a manual +/- on the seats taken of one gender, e.g. santri
// closed from another CS number. It never edits earlier rows: undo by adding
// the opposite correction, so the history stays complete.
func (s *JadwalPenawaranService) Koreksi(ctx context.Context, id, actorID int64, req models.JadwalKoreksiRequest) error {
	j, err := s.get(ctx, id)
	if err != nil {
		return err
	}
	g := strings.ToUpper(strings.TrimSpace(req.Gender))
	if g != "L" && g != "P" {
		return errors.New("pilih ikhwan atau akhwat")
	}
	if j.Gender != "" && j.Gender != g {
		return fmt.Errorf("jadwal ini khusus %s", strings.ToLower(jadwalUntuk(j.Gender)))
	}
	if req.Delta == 0 || req.Delta < -50 || req.Delta > 50 {
		return errors.New("jumlah koreksi harus antara -50 dan +50, bukan 0")
	}
	catatan := truncateRunes(strings.TrimSpace(req.Catatan), 300)
	if len([]rune(catatan)) < 5 {
		return errors.New("catatan wajib diisi (mis. nama santri / nomor WA CS asal)")
	}
	return s.querier.CreateJadwalPenawaranKoreksi(ctx, queries.CreateJadwalPenawaranKoreksiParams{
		JadwalID: j.ID, Gender: g, Delta: req.Delta, Catatan: catatan,
		CreatedBy: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, CreatedAt: s.now().UTC().Truncate(time.Second),
	})
}

// Open returns the schedules the CS AI may offer: is_buka, with seat counts.
// Full schedules stay in the list (sisa 0) so the AI can say so. gender "L"
// or "P" keeps only schedules for that gender (and the shared ones).
func (s *JadwalPenawaranService) Open(ctx context.Context, gender string) ([]models.JadwalPenawaranResponse, error) {
	gender = strings.ToUpper(strings.TrimSpace(gender))
	all, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.JadwalPenawaranResponse, 0, len(all))
	for _, j := range all {
		if j.IsBuka && (gender == "" || j.Gender == "" || j.Gender == gender) {
			j.Kelas = nil   // class names stay internal
			j.Koreksi = nil // correction notes stay internal
			out = append(out, j)
		}
	}
	// Running classes first: joining one is the fastest way to start.
	sort.SliceStable(out, func(a, b int) bool {
		return out[a].Sumber == models.JadwalSumberKelasBerjalan && out[b].Sumber != models.JadwalSumberKelasBerjalan
	})
	return out, nil
}

func (s *JadwalPenawaranService) Create(ctx context.Context, req models.JadwalPenawaranRequest) error {
	_, err := s.create(ctx, s.querier, req)
	return err
}

func (s *JadwalPenawaranService) create(ctx context.Context, q *queries.Querier, req models.JadwalPenawaranRequest) (queries.JadwalPenawaran, error) {
	req.Kode = strings.ToLower(strings.TrimSpace(req.Kode))
	if !jadwalKodeRe.MatchString(req.Kode) {
		return queries.JadwalPenawaran{}, errors.New("kode 2–40 karakter: huruf kecil, angka, tanda minus (mis. selasa-malam)")
	}
	if strings.HasPrefix(req.Kode, kelasBerjalanKodePrefix) {
		return queries.JadwalPenawaran{}, errors.New("kode berawalan kb- dipakai jadwal kelas berjalan otomatis")
	}
	if err := normalizeJadwalInput(&req); err != nil {
		return queries.JadwalPenawaran{}, err
	}
	if _, err := q.GetJadwalPenawaranByKode(ctx, req.Kode); err == nil {
		return queries.JadwalPenawaran{}, fmt.Errorf("kode %q sudah dipakai", req.Kode)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return queries.JadwalPenawaran{}, err
	}
	now := s.now().UTC().Truncate(time.Second)
	return q.CreateJadwalPenawaran(ctx, queries.CreateJadwalPenawaranParams{
		Kode: req.Kode, Hari: req.Hari, JamMulai: req.JamMulai, JamSelesai: req.JamSelesai, Level: req.Level, Gender: req.Gender,
		KuotaPerGender: req.KuotaPerGender, IsBuka: boolInt(req.IsBuka), Urutan: req.Urutan, Catatan: req.Catatan,
		PeriodeMulai: now, CreatedAt: now, UpdatedAt: now,
	})
}

// Update changes everything but the kode (leads refer to it).
func (s *JadwalPenawaranService) Update(ctx context.Context, id int64, req models.JadwalPenawaranRequest) error {
	j, err := s.get(ctx, id)
	if err != nil {
		return err
	}
	if j.Sumber == models.JadwalSumberKelasBerjalan {
		// Schedule and seats follow the classes; Admin only opens or closes it.
		return s.querier.SetJadwalPenawaranBuka(ctx, queries.SetJadwalPenawaranBukaParams{
			IsBuka: boolInt(req.IsBuka), Urutan: req.Urutan, UpdatedAt: s.now().UTC().Truncate(time.Second), ID: id,
		})
	}
	if err := normalizeJadwalInput(&req); err != nil {
		return err
	}
	return s.querier.UpdateJadwalPenawaran(ctx, queries.UpdateJadwalPenawaranParams{
		Hari: req.Hari, JamMulai: req.JamMulai, JamSelesai: req.JamSelesai, Level: req.Level, Gender: req.Gender,
		KuotaPerGender: req.KuotaPerGender, IsBuka: boolInt(req.IsBuka), Urutan: req.Urutan, Catatan: req.Catatan,
		UpdatedAt: s.now().UTC().Truncate(time.Second), ID: id,
	})
}

// ResetPeriode starts a new intake: seats verified before now no longer count.
func (s *JadwalPenawaranService) ResetPeriode(ctx context.Context, id int64) error {
	j, err := s.get(ctx, id)
	if err != nil {
		return err
	}
	if j.Sumber == models.JadwalSumberKelasBerjalan {
		return errJadwalKelasBerjalan
	}
	now := s.now().UTC().Truncate(time.Second)
	return s.querier.ResetPeriodeJadwalPenawaran(ctx, queries.ResetPeriodeJadwalPenawaranParams{PeriodeMulai: now, UpdatedAt: now, ID: id})
}

// Delete removes a schedule no lead has chosen; otherwise close it instead.
func (s *JadwalPenawaranService) Delete(ctx context.Context, id int64) error {
	j, err := s.get(ctx, id)
	if err != nil {
		return err
	}
	if j.Sumber == models.JadwalSumberKelasBerjalan {
		return errJadwalKelasBerjalan
	}
	n, err := s.querier.CountLeadsByJadwalKode(ctx, j.Kode)
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("jadwal ini dipilih %d lead; tutup saja (jangan dihapus) agar riwayatnya tetap terbaca", n)
	}
	_, err = s.querier.DeleteJadwalPenawaran(ctx, id)
	return err
}

func (s *JadwalPenawaranService) get(ctx context.Context, id int64) (queries.JadwalPenawaran, error) {
	j, err := s.querier.GetJadwalPenawaranByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrJadwalNotFound
	}
	return j, err
}

var errJadwalKelasBerjalan = errors.New("jadwal kelas berjalan dibuat otomatis dari kelas; cukup buka/tutup")

// jadwalLabelByKode returns the label of a schedule kode, or "" when unknown.
func jadwalLabelByKode(ctx context.Context, q *queries.Querier, kode string) (queries.JadwalPenawaran, string, bool, error) {
	if kode == "" {
		return queries.JadwalPenawaran{}, "", false, nil
	}
	j, err := q.GetJadwalPenawaranByKode(ctx, kode)
	if errors.Is(err, sql.ErrNoRows) {
		return j, "", false, nil
	}
	if err != nil {
		return j, "", false, err
	}
	return j, jadwalFullLabel(j), true, nil
}

// jadwalFullLabel is the label with level and gender, e.g.
// "Selasa 19.30–21.00 WIB (level 2) · khusus ikhwan".
func jadwalFullLabel(j queries.JadwalPenawaran) string {
	label := JadwalLabel(j.Hari, j.JamMulai, j.JamSelesai)
	if j.Level != "" {
		label += " (level " + j.Level + ")"
	}
	if j.Gender != "" {
		label += " · khusus " + strings.ToLower(jadwalUntuk(j.Gender))
	}
	return label
}

func jadwalUntuk(gender string) string {
	switch gender {
	case "L":
		return "Ikhwan"
	case "P":
		return "Akhwat"
	}
	return "Ikhwan & Akhwat"
}

// jadwalGenderMismatch is true when a single-gender schedule is chosen for a
// lead of the other gender. An unknown lead gender is not a mismatch.
func jadwalGenderMismatch(j queries.JadwalPenawaran, leadGender string) bool {
	return j.Gender != "" && leadGender != "" && j.Gender != leadGender
}

func genderNama(g string) string {
	if g == "P" {
		return "akhwat"
	}
	return "ikhwan"
}

// setSantriJadwalPenawaran links a manually entered santri to an offered
// schedule so its seat is counted; kode "" removes the link. A santri whose
// verified CRM lead already has a schedule is counted from the lead, so the
// link is ignored there.
func setSantriJadwalPenawaran(ctx context.Context, q *queries.Querier, santriID int64, kode, gender string, actorID int64, now time.Time) error {
	kode = strings.ToLower(strings.TrimSpace(kode))
	if kode == "" {
		return q.DeleteSantriJadwalPenawaran(ctx, santriID)
	}
	leadKode, err := q.GetLeadJadwalKodeBySantri(ctx, sql.NullInt64{Int64: santriID, Valid: true})
	if err != nil {
		return err
	}
	if leadKode != "" {
		return q.DeleteSantriJadwalPenawaran(ctx, santriID)
	}
	j, err := q.GetJadwalPenawaranByKode(ctx, kode)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("jadwal penawaran tidak ditemukan")
	}
	if err != nil {
		return err
	}
	if jadwalGenderMismatch(j, gender) {
		return fmt.Errorf("jadwal penawaran %s khusus %s", jadwalFullLabel(j), strings.ToLower(jadwalUntuk(j.Gender)))
	}
	return q.UpsertSantriJadwalPenawaran(ctx, queries.UpsertSantriJadwalPenawaranParams{
		SantriID: santriID, JadwalKode: j.Kode, CreatedBy: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, Now: now.UTC().Truncate(time.Second),
	})
}

// SantriInfo returns the offered schedule linked to a santri (santri form).
func (s *JadwalPenawaranService) SantriInfo(ctx context.Context, santriID int64) (models.SantriJadwalPenawaranInfo, error) {
	var out models.SantriJadwalPenawaranInfo
	leadKode, err := s.querier.GetLeadJadwalKodeBySantri(ctx, sql.NullInt64{Int64: santriID, Valid: true})
	if err != nil {
		return out, err
	}
	if leadKode != "" {
		_, label, _, err := jadwalLabelByKode(ctx, s.querier, leadKode)
		if err != nil {
			return out, err
		}
		out.LeadKode, out.LeadLabel = leadKode, label
		return out, nil
	}
	kode, err := s.querier.GetSantriJadwalPenawaran(ctx, santriID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	out.Kode = kode
	return out, nil
}

// Opsi lists the schedules a santri can be linked to: open ones first, with
// the seats left. A full schedule stays choosable: the santri already closed.
func (s *JadwalPenawaranService) Opsi(ctx context.Context) ([]models.JadwalPenawaranOpsi, error) {
	list, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.JadwalPenawaranOpsi, 0, len(list))
	for _, j := range list {
		label := j.Label
		if j.Level != "" {
			label += " (level " + j.Level + ")"
		}
		out = append(out, models.JadwalPenawaranOpsi{
			Kode: j.Kode, Label: label, Gender: j.Gender, IsBuka: j.IsBuka, SisaIkhwan: j.SisaIkhwan, SisaAkhwat: j.SisaAkhwat,
		})
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].IsBuka && !out[b].IsBuka })
	return out, nil
}
