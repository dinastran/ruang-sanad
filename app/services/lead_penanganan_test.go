package services

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

// penangananSeed builds leads with a chat for the CS AI vs admin grouping.
// All clock values are "HH:MM" on 2026-10-24 UTC unless a day is given.
type penangananSeed struct {
	t *testing.T
	f *leadFixture
	n int
}

type penangananLead struct {
	status   string
	proof    string
	verified string
	won      string
	program  int64
	spam     bool
}

func penangananAt(clock string) time.Time {
	at, err := time.Parse("15:04:05", clock+":00")
	if err != nil {
		panic(err)
	}
	return time.Date(2026, 10, 24, at.Hour(), at.Minute(), 0, 0, time.UTC)
}

func newPenangananSeed(t *testing.T) *penangananSeed {
	t.Helper()
	f := setupLeadFixture(t)
	f.clock = time.Date(2026, 10, 25, 5, 0, 0, 0, time.UTC)
	return &penangananSeed{t: t, f: f}
}

func (s *penangananSeed) lead(l penangananLead) int64 {
	s.t.Helper()
	s.n++
	opt := func(clock string) any {
		if clock == "" {
			return nil
		}
		return penangananAt(clock)
	}
	var program, spam any
	if l.program > 0 {
		program = l.program
	}
	if l.spam {
		spam = penangananAt("23:00")
	}
	stage := LeadStageBaru
	if l.status == LeadStatusWon {
		stage = LeadStageTerverifikasi
	}
	res, err := s.f.db.Exec(`INSERT INTO leads (wa_chat_id, status, stage, proof_received_at, verified_at, converted_at, program_id, spam_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		fmt.Sprintf("chat-%d", s.n), l.status, stage, opt(l.proof), opt(l.verified), opt(l.won), program, spam, penangananAt("01:00"), penangananAt("01:00"))
	require.NoError(s.t, err)
	id, err := res.LastInsertId()
	require.NoError(s.t, err)
	return id
}

// msg writes a chat message; sender is lead, ai, admin, or followup.
func (s *penangananSeed) msg(lead int64, clock, sender string, media ...string) {
	s.t.Helper()
	s.n++
	direction, mediaType := "out", ""
	if sender == "lead" {
		direction = "in"
	}
	if len(media) > 0 {
		mediaType = media[0]
	}
	_, err := s.f.db.Exec(`INSERT INTO lead_messages (lead_id, wa_message_id, direction, sender, body, media_type, sent_at, created_at) VALUES (?, ?, ?, ?, 'x', ?, ?, ?)`,
		lead, fmt.Sprintf("wa-%d", s.n), direction, sender, mediaType, penangananAt(clock), penangananAt(clock))
	require.NoError(s.t, err)
}

func (s *penangananSeed) event(lead int64, clock, typ string, payload map[string]any) {
	s.t.Helper()
	s.n++
	raw, err := json.Marshal(payload)
	require.NoError(s.t, err)
	if payload == nil {
		raw = []byte("{}")
	}
	_, err = s.f.db.Exec(`INSERT INTO lead_events (lead_id, event_id, type, actor, payload, created_at) VALUES (?, ?, ?, 'bridge', ?, ?)`,
		lead, fmt.Sprintf("ev-%d", s.n), typ, string(raw), penangananAt(clock))
	require.NoError(s.t, err)
}

func (s *penangananSeed) stage(lead int64, clock, stage string) {
	s.t.Helper()
	s.event(lead, clock, "stage.changed", map[string]any{"stage_to": stage})
}

func (s *penangananSeed) group(lead int64) leadPenanganan {
	s.t.Helper()
	rows, err := s.f.service.leadPenanganan(s.t.Context(), time.Time{}, time.Time{})
	require.NoError(s.t, err)
	for _, r := range rows {
		if r.LeadID == lead {
			return r
		}
	}
	s.t.Fatalf("lead %d not grouped", lead)
	return leadPenanganan{}
}

func (s *penangananSeed) summary() *models.LeadClosingPenanganan {
	s.t.Helper()
	out, err := s.f.service.ClosingPenanganan(s.t.Context(), "2026-10-24", "2026-10-24")
	require.NoError(s.t, err)
	return out
}

func TestLeadPenangananKelompok(t *testing.T) {
	won := penangananLead{status: LeadStatusWon, proof: "04:00", verified: "05:00", won: "05:01"}
	cases := []struct {
		name string
		lead penangananLead
		seed func(s *penangananSeed, id int64)
		want string
	}{
		{"cs ai sendiri, admin hanya setelah bukti transfer", won, func(s *penangananSeed, id int64) {
			s.msg(id, "02:00", "lead")
			s.msg(id, "02:01", "ai")
			s.msg(id, "04:30", "admin")
		}, PenangananAI},
		{"pesan admin sewaktu dengan bukti transfer bukan bantuan", won, func(s *penangananSeed, id int64) {
			s.msg(id, "02:00", "lead")
			s.msg(id, "02:01", "ai")
			s.msg(id, "04:00", "admin")
		}, PenangananAI},
		{"follow-up otomatis bukan bantuan admin", won, func(s *penangananSeed, id int64) {
			s.msg(id, "02:00", "lead")
			s.msg(id, "02:01", "ai")
			s.msg(id, "03:00", "followup")
			s.msg(id, "03:10", "lead")
			s.msg(id, "03:11", "ai")
		}, PenangananAI},
		{"admin menyapa ulang lead yang diam", won, func(s *penangananSeed, id int64) {
			s.msg(id, "02:00", "lead")
			s.msg(id, "02:01", "ai")
			s.msg(id, "03:00", "admin")
			s.msg(id, "03:30", "lead")
			s.msg(id, "03:31", "ai")
		}, PenangananAdminSapa},
		{"admin menjawab pesan yang belum dijawab cs ai", won, func(s *penangananSeed, id int64) {
			s.msg(id, "02:00", "lead")
			s.msg(id, "02:01", "ai")
			s.msg(id, "02:30", "lead")
			s.msg(id, "03:00", "admin")
		}, PenangananAdminBalas},
		{"follow-up otomatis tidak menjawab pertanyaan lead", won, func(s *penangananSeed, id int64) {
			s.msg(id, "02:00", "lead")
			s.msg(id, "02:01", "ai")
			s.msg(id, "02:30", "lead")
			s.msg(id, "02:40", "followup")
			s.msg(id, "03:00", "admin")
		}, PenangananAdminBalas},
		{"admin menjawab permintaan bantuan cs ai", won, func(s *penangananSeed, id int64) {
			s.msg(id, "02:00", "lead")
			s.msg(id, "02:01", "ai")
			s.event(id, "02:01", "handoff", nil)
			s.msg(id, "03:00", "admin")
		}, PenangananAdminBalas},
		{"tanpa bukti transfer tercatat, batasnya gambar terakhir sebelum verifikasi",
			penangananLead{status: LeadStatusWon, verified: "05:00", won: "05:01"}, func(s *penangananSeed, id int64) {
				s.msg(id, "02:00", "lead")
				s.msg(id, "02:01", "ai")
				s.msg(id, "04:00", "lead", "gambar")
				s.msg(id, "04:30", "admin")
			}, PenangananAI},
		{"tanpa bukti dan gambar, batasnya waktu verifikasi",
			penangananLead{status: LeadStatusWon, verified: "05:00", won: "05:01"}, func(s *penangananSeed, id int64) {
				s.msg(id, "02:00", "lead")
				s.msg(id, "02:01", "ai")
				s.msg(id, "04:30", "admin")
				s.msg(id, "05:30", "admin")
			}, PenangananAdminSapa},
		{"daftar lewat form, chat cs ai baru setelah bukti", won, func(s *penangananSeed, id int64) {
			s.event(id, "03:00", "registration.submitted", nil)
			s.msg(id, "03:01", "followup")
			s.msg(id, "04:10", "lead")
			s.msg(id, "04:11", "ai")
		}, PenangananForm},
		{"form setelah dilayani cs ai tetap closing cs ai", won, func(s *penangananSeed, id int64) {
			s.msg(id, "02:00", "lead")
			s.msg(id, "02:01", "ai")
			s.event(id, "03:00", "registration.submitted", nil)
		}, PenangananAI},
		{"dicatat manual, hanya ada pesan admin",
			penangananLead{status: LeadStatusWon, verified: "05:00", won: "05:01"}, func(s *penangananSeed, id int64) {
				s.msg(id, "04:59", "admin")
				s.msg(id, "05:10", "lead")
			}, PenangananTanpaAI},
		{"closing tanpa pesan sama sekali",
			penangananLead{status: LeadStatusWon, won: "05:01"}, func(*penangananSeed, int64) {}, PenangananTanpaAI},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newPenangananSeed(t)
			id := s.lead(c.lead)
			c.seed(s, id)
			got := s.group(id)
			require.Equal(t, c.want, got.Kelompok)
			require.True(t, got.Won)
		})
	}
}

// A participant reopened for the regular class is a new sale: the chat and
// the proof of the first program do not count.
func TestLeadPenangananLeadDibukaLagi(t *testing.T) {
	s := newPenangananSeed(t)
	id := s.lead(penangananLead{status: LeadStatusWon, proof: "03:00", verified: "09:00", won: "09:01"})
	s.msg(id, "02:00", "lead")
	s.msg(id, "02:01", "ai")
	s.msg(id, "02:30", "admin")
	s.event(id, "06:00", "lead.offered_reguler", nil)
	s.msg(id, "07:00", "lead")
	s.msg(id, "07:01", "ai")
	s.event(id, "08:00", "proof.received", nil)
	s.msg(id, "08:30", "admin")
	require.Equal(t, PenangananAI, s.group(id).Kelompok)

	s.msg(id, "07:30", "admin")
	got := s.group(id)
	require.Equal(t, PenangananAdminSapa, got.Kelompok)
	require.Equal(t, LeadStageRekomendasi, got.TahapAdmin, "a reopened lead restarts at rekomendasi")
}

// Transcripts of lost leads expire; the timeline still knows who wrote.
func TestLeadPenangananTranskripTerhapus(t *testing.T) {
	s := newPenangananSeed(t)
	id := s.lead(penangananLead{status: LeadStatusLost})
	s.event(id, "02:00", "message.in", nil)
	s.event(id, "02:01", "message.out", map[string]any{"sender": "ai"})
	s.event(id, "03:00", "message.out", map[string]any{"sender": "admin"})
	got := s.group(id)
	require.True(t, got.DilayaniAI)
	require.True(t, got.DibantuAdmin)
	require.False(t, got.Won)
	require.Equal(t, PenangananAdminSapa, got.Kelompok)
}

func TestLeadPenangananTahapSaatAdminMasuk(t *testing.T) {
	s := newPenangananSeed(t)
	id := s.lead(penangananLead{status: LeadStatusOpen})
	s.msg(id, "02:00", "lead")
	s.msg(id, "02:01", "ai")
	s.stage(id, "02:10", LeadStageRekomendasi)
	s.stage(id, "02:20", LeadStageInfoBayarDikirim)
	s.msg(id, "03:00", "admin")
	s.stage(id, "03:10", LeadStageBuktiMasuk)
	s.msg(id, "03:20", "admin")
	require.Equal(t, LeadStageInfoBayarDikirim, s.group(id).TahapAdmin)

	baru := s.lead(penangananLead{status: LeadStatusOpen})
	s.msg(baru, "02:01", "ai")
	s.msg(baru, "03:00", "admin")
	require.Equal(t, LeadStageBaru, s.group(baru).TahapAdmin)
}

// seedRingkasan fills one lead per situation and returns the seed.
func seedPenangananRingkasan(t *testing.T) *penangananSeed {
	t.Helper()
	s := newPenangananSeed(t)
	_, err := s.f.db.Exec(`INSERT INTO lead_programs (id, nama, jenis, created_at, updated_at) VALUES (7, 'Sepekan', 'program', ?, ?)`, penangananAt("00:00"), penangananAt("00:00"))
	require.NoError(t, err)
	won := penangananLead{status: LeadStatusWon, proof: "04:00", verified: "05:00", won: "05:01"}
	open := penangananLead{status: LeadStatusOpen}
	program := func(l penangananLead) penangananLead { l.program = 7; return l }
	ai := func(id int64) { s.msg(id, "02:00", "lead"); s.msg(id, "02:01", "ai") }

	ai(s.lead(won))
	ai(s.lead(program(won)))
	ai(s.lead(program(won)))
	ai(s.lead(open))

	sapa := s.lead(won)
	ai(sapa)
	s.msg(sapa, "03:00", "admin")

	balas := s.lead(program(won))
	ai(balas)
	s.stage(balas, "02:10", LeadStageInfoBayarDikirim)
	s.msg(balas, "02:30", "lead")
	s.msg(balas, "03:00", "admin")

	diam := s.lead(open)
	ai(diam)
	s.msg(diam, "03:00", "admin")

	form := s.lead(program(won))
	s.event(form, "03:00", "registration.submitted", nil)

	manual := s.lead(penangananLead{status: LeadStatusWon, verified: "05:00", won: "05:01"})
	s.msg(manual, "04:59", "admin")

	spam := open
	spam.spam = true
	ai(s.lead(spam))
	return s
}

func TestLeadPenangananRingkasan(t *testing.T) {
	got := seedPenangananRingkasan(t).summary()
	require.Equal(t, int64(7), got.Closing)
	require.Equal(t, int64(3), got.AI)
	require.Equal(t, int64(1), got.AdminSapa)
	require.Equal(t, int64(1), got.AdminBalas)
	require.Equal(t, int64(1), got.Form)
	require.Equal(t, int64(1), got.TanpaAI)
	require.Equal(t, got.Closing, got.AI+got.AdminSapa+got.AdminBalas+got.Form+got.TanpaAI)
	require.Equal(t, int64(7), got.DilayaniAI, "leads an admin entered stay in the CS AI denominator; spam does not")
	require.Equal(t, int64(3), got.DibantuAdmin, "the manually recorded closing is not an admin result")
	require.Equal(t, []models.LeadClosingProgram{
		{ID: 1, Nama: "Tahsin Reguler", Dilayani: 4, Closing: 1},
		{ID: 7, Nama: "Sepekan", Dilayani: 3, Closing: 2},
	}, got.Program)
	require.Equal(t, []models.LeadClosingTahap{
		{Stage: LeadStageBaru, Dimasuki: 2, Closing: 1},
		{Stage: LeadStageInfoBayarDikirim, Dimasuki: 1, Closing: 1},
	}, got.Tahap)
}

func TestLeadPenangananRingkasanPeriode(t *testing.T) {
	s := seedPenangananRingkasan(t)
	got, err := s.f.service.ClosingPenanganan(t.Context(), "2026-10-20", "2026-10-21")
	require.NoError(t, err)
	require.Zero(t, got.Closing)
	require.Zero(t, got.DilayaniAI)
	require.NotNil(t, got.Program)
	require.Empty(t, got.Program)
	require.NotNil(t, got.Tahap)
	require.Empty(t, got.Tahap)

	_, err = s.f.service.ClosingPenanganan(t.Context(), "2026-10-25", "2026-10-24")
	require.Error(t, err)
}

// Every figure in the report opens the lead list with exactly those leads.
func TestLeadPenangananDaftarSamaDenganRingkasan(t *testing.T) {
	s := seedPenangananRingkasan(t)
	r := s.summary()
	total := func(p models.LeadListParams) int64 {
		t.Helper()
		if p.Status == "" {
			p.Status = "all"
		}
		p.From, p.To = "2026-10-24", "2026-10-24"
		list, err := s.f.service.List(t.Context(), p)
		require.NoError(t, err)
		require.Len(t, list.Items, int(list.Total))
		return list.Total
	}
	require.Equal(t, r.AI, total(models.LeadListParams{Penanganan: PenangananAI}))
	require.Equal(t, r.AdminSapa, total(models.LeadListParams{Penanganan: PenangananAdminSapa}))
	require.Equal(t, r.AdminBalas, total(models.LeadListParams{Penanganan: PenangananAdminBalas}))
	require.Equal(t, r.Form, total(models.LeadListParams{Penanganan: PenangananForm}))
	require.Equal(t, r.TanpaAI, total(models.LeadListParams{Penanganan: PenangananTanpaAI}))
	require.Equal(t, r.DilayaniAI, total(models.LeadListParams{Penanganan: PenangananDilayaniAI}))
	require.Equal(t, r.DibantuAdmin, total(models.LeadListParams{Penanganan: PenangananDibantuAdmin}))
	require.Equal(t, r.AdminSapa+r.AdminBalas, total(models.LeadListParams{Penanganan: PenangananDibantuAdmin, Status: "won"}))
	for _, p := range r.Program {
		require.Equal(t, p.Dilayani, total(models.LeadListParams{Penanganan: PenangananDilayaniAI, ProgramID: p.ID}), p.Nama)
		require.Equal(t, p.Closing, total(models.LeadListParams{Penanganan: PenangananAI, ProgramID: p.ID}), p.Nama)
	}
	for _, h := range r.Tahap {
		require.Equal(t, h.Dimasuki, total(models.LeadListParams{Penanganan: PenangananDibantuAdmin, TahapAdmin: h.Stage}), h.Stage)
		require.Equal(t, h.Closing, total(models.LeadListParams{Penanganan: PenangananDibantuAdmin, TahapAdmin: h.Stage, Status: "won"}), h.Stage)
	}
}

func TestLeadPenangananDaftarNilaiTidakDikenal(t *testing.T) {
	s := seedPenangananRingkasan(t)
	semua, err := s.f.service.List(t.Context(), models.LeadListParams{Status: "all"})
	require.NoError(t, err)
	got, err := s.f.service.List(t.Context(), models.LeadListParams{Status: "all", Penanganan: "xyz", TahapAdmin: "xyz"})
	require.NoError(t, err)
	require.Equal(t, semua.Total, got.Total)

}

func TestLeadPenangananDaftarTanpaHasil(t *testing.T) {
	s := newPenangananSeed(t)
	s.lead(penangananLead{status: LeadStatusOpen})
	got, err := s.f.service.List(t.Context(), models.LeadListParams{Status: "all", Penanganan: PenangananAI})
	require.NoError(t, err)
	require.Zero(t, got.Total, "a filter without matches must not fall back to every lead")
	require.Empty(t, got.Items)
}

// With date_field=converted the dates are closing dates, so a lead created
// before the range still belongs in the list.
func TestLeadPenangananDaftarTanggalClosing(t *testing.T) {
	s := newPenangananSeed(t)
	id := s.lead(penangananLead{status: LeadStatusWon, proof: "04:00", verified: "05:00", won: "05:01"})
	s.msg(id, "02:01", "ai")
	_, err := s.f.db.Exec(`UPDATE leads SET created_at = ? WHERE id = ?`, penangananAt("01:00").AddDate(0, 0, -20), id)
	require.NoError(t, err)
	got, err := s.f.service.List(t.Context(), models.LeadListParams{Status: "won", DateField: "converted", Penanganan: PenangananAI, From: "2026-10-24", To: "2026-10-24"})
	require.NoError(t, err)
	require.Equal(t, int64(1), got.Total)
}

func TestLeadPenangananDaftarHalamanKedua(t *testing.T) {
	s := newPenangananSeed(t)
	for range leadListPageSize + 3 {
		s.msg(s.lead(penangananLead{status: LeadStatusOpen}), "02:01", "ai")
	}
	s.lead(penangananLead{status: LeadStatusOpen})
	first, err := s.f.service.List(t.Context(), models.LeadListParams{Penanganan: PenangananDilayaniAI})
	require.NoError(t, err)
	require.Equal(t, int64(leadListPageSize+3), first.Total)
	next, err := s.f.service.List(t.Context(), models.LeadListParams{Penanganan: PenangananDilayaniAI, Cursor: first.NextCursor})
	require.NoError(t, err)
	require.Len(t, next.Items, 3)
	require.Empty(t, next.NextCursor)
}
