package services

import (
	"context"
	"sort"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Who handled a lead before the transfer proof (spec 2026-12-28). A closing
// belongs to exactly one group.
const (
	PenangananAI         = "ai"          // CS AI only
	PenangananAdminSapa  = "admin_sapa"  // an admin wrote, but never answered the lead
	PenangananAdminBalas = "admin_balas" // an admin answered the lead or a CS AI handoff
	PenangananForm       = "form"        // registered by form without a CS AI chat
	PenangananTanpaAI    = "tanpa_ai"    // the rest, e.g. recorded by hand
)

// Lead list filters covering leads of any status, closed or not.
const (
	PenangananDilayaniAI   = "dilayani_ai"
	PenangananDibantuAdmin = "dibantu_admin"
)

type leadPenanganan struct {
	LeadID    int64
	ProgramID int64
	Won       bool
	// DilayaniAI: CS AI wrote. DibantuAdmin: an admin wrote as well.
	DilayaniAI   bool
	DibantuAdmin bool
	Kelompok     string
	// TahapAdmin is the lead stage when an admin first wrote ("" without one).
	TahapAdmin string
}

// matches reports whether the lead is in a report figure. The five groups are
// closings; dilayani_ai and dibantu_admin cover every status.
func (p leadPenanganan) matches(penanganan, tahapAdmin string) bool {
	if tahapAdmin != "" && p.TahapAdmin != tahapAdmin {
		return false
	}
	switch penanganan {
	case "":
		return true
	case PenangananDilayaniAI:
		return p.DilayaniAI
	case PenangananDibantuAdmin:
		return p.DibantuAdmin
	}
	return p.Won && p.Kelompok == penanganan
}

func isValidPenanganan(v string) bool {
	switch v {
	case PenangananAI, PenangananAdminSapa, PenangananAdminBalas, PenangananForm, PenangananTanpaAI, PenangananDilayaniAI, PenangananDibantuAdmin:
		return true
	}
	return false
}

// applyPenanganan narrows the lead list to the leads behind a report figure.
// Unknown values are ignored like the other list filters.
func (s *LeadService) applyPenanganan(ctx context.Context, f *queries.LeadListFilter, p models.LeadListParams) error {
	penanganan, tahapAdmin := p.Penanganan, p.TahapAdmin
	if !isValidPenanganan(penanganan) {
		penanganan = ""
	}
	if !isValidLeadStage(tahapAdmin) {
		tahapAdmin = ""
	}
	if penanganan == "" && tahapAdmin == "" {
		return nil
	}
	from, to := f.CreatedFrom, f.CreatedTo
	if f.DateField == "converted" {
		from, to = time.Time{}, time.Time{} // the dates are closing dates
	}
	leads, err := s.leadPenanganan(ctx, from, to)
	if err != nil {
		return err
	}
	f.OnlyIDs = []int64{}
	for _, l := range leads {
		if l.matches(penanganan, tahapAdmin) {
			f.OnlyIDs = append(f.OnlyIDs, l.LeadID)
		}
	}
	return nil
}

// LeadIDsPenanganan lists the leads behind one figure of ClosingPenanganan
// (same period rules), for the AI lead list.
func (s *LeadService) LeadIDsPenanganan(ctx context.Context, from, to, penanganan, tahapAdmin string) ([]int64, error) {
	start, end, _, _, err := s.dashboardRange(from, to)
	if err != nil {
		return nil, err
	}
	leads, err := s.leadPenanganan(ctx, start, end)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, l := range leads {
		if l.matches(penanganan, tahapAdmin) {
			ids = append(ids, l.LeadID)
		}
	}
	return ids, nil
}

// leadPenanganan groups every lead created in [from, to) that counts in the
// funnel. A zero time leaves that side open. The Analisis CRM figures and the
// lead list filter both use it, so their counts agree.
func (s *LeadService) leadPenanganan(ctx context.Context, from, to time.Time) ([]leadPenanganan, error) {
	leads, err := s.querier.ListLeadPenangananLeads(ctx, from, to)
	if err != nil {
		return nil, err
	}
	messages, err := s.querier.ListLeadPenangananMessages(ctx, from, to)
	if err != nil {
		return nil, err
	}
	events, err := s.querier.ListLeadPenangananEvents(ctx, from, to)
	if err != nil {
		return nil, err
	}
	messagesByLead := make(map[int64][]queries.LeadPenangananMessage, len(leads))
	for _, m := range messages {
		messagesByLead[m.LeadID] = append(messagesByLead[m.LeadID], m)
	}
	eventsByLead := make(map[int64][]queries.LeadPenangananEvent, len(leads))
	for _, e := range events {
		eventsByLead[e.LeadID] = append(eventsByLead[e.LeadID], e)
	}
	out := make([]leadPenanganan, 0, len(leads))
	for _, l := range leads {
		out = append(out, kelompokkanLead(l, messagesByLead[l.ID], eventsByLead[l.ID]))
	}
	return out, nil
}

// penangananMulai is when the current sale started: a participant reopened for
// Tahsin Reguler starts over, everyone else starts at the first message (zero).
func penangananMulai(events []queries.LeadPenangananEvent) time.Time {
	var mulai time.Time
	for _, e := range events {
		if e.Type == "lead.offered_reguler" && e.At.After(mulai) {
			mulai = e.At
		}
	}
	return mulai
}

// penangananBatas is when help stops counting: the transfer proof, else the
// last image or document before the payment was verified, else verification,
// else closing. A zero time means the lead has not got that far.
func penangananBatas(l queries.LeadPenangananLead, messages []queries.LeadPenangananMessage, events []queries.LeadPenangananEvent, mulai time.Time) time.Time {
	if l.ProofAt.Valid && !l.ProofAt.Time.Before(mulai) {
		return l.ProofAt.Time
	}
	if !mulai.IsZero() {
		// proof_received_at keeps the first proof, so a reopened lead's new
		// proof is only in the timeline.
		var bukti time.Time
		for _, e := range events {
			if (e.Type == "proof.received" || e.StageTo == LeadStageBuktiMasuk) && !e.At.Before(mulai) && (bukti.IsZero() || e.At.Before(bukti)) {
				bukti = e.At
			}
		}
		if !bukti.IsZero() {
			return bukti
		}
	}
	if l.VerifiedAt.Valid && !l.VerifiedAt.Time.Before(mulai) {
		var gambar time.Time
		for _, m := range messages {
			if m.Sender == "lead" && (m.MediaType == "gambar" || m.MediaType == "dokumen") &&
				!m.At.Before(mulai) && m.At.Before(l.VerifiedAt.Time) && m.At.After(gambar) {
				gambar = m.At
			}
		}
		if !gambar.IsZero() {
			return gambar
		}
		return l.VerifiedAt.Time
	}
	if l.ConvertedAt.Valid && !l.ConvertedAt.Time.Before(mulai) {
		return l.ConvertedAt.Time
	}
	return time.Time{}
}

func kelompokkanLead(l queries.LeadPenangananLead, messages []queries.LeadPenangananMessage, events []queries.LeadPenangananEvent) leadPenanganan {
	mulai := penangananMulai(events)
	batas := penangananBatas(l, messages, events, mulai)
	sort.SliceStable(messages, func(i, j int) bool { return messages[i].At.Before(messages[j].At) })
	sort.SliceStable(events, func(i, j int) bool { return events[i].At.Before(events[j].At) })

	stage := LeadStageBaru
	if !mulai.IsZero() {
		stage = LeadStageRekomendasi // see ReopenLeadForReguler
	}
	var ai, admin, balas, form bool
	// menunggu: the lead wrote, or CS AI asked for help, and nobody answered yet.
	var menungguBalasan, menungguBantuan bool
	var tahapAdmin string
	next := 0
	catatKejadian := func(sampai time.Time) {
		for ; next < len(events) && !events[next].At.After(sampai); next++ {
			e := events[next]
			if e.At.Before(mulai) {
				continue
			}
			if e.Type == "handoff" {
				menungguBantuan = true
			}
			if e.StageTo != "" {
				stage = e.StageTo
			}
		}
	}
	for _, m := range messages {
		if m.At.Before(mulai) {
			continue
		}
		if !batas.IsZero() && !m.At.Before(batas) {
			break
		}
		catatKejadian(m.At)
		switch m.Sender {
		case "lead":
			menungguBalasan = true
		case "ai":
			ai = true
			menungguBalasan = false
		case "admin":
			if !admin {
				admin, tahapAdmin = true, stage
			}
			balas = balas || menungguBalasan || menungguBantuan
			menungguBalasan, menungguBantuan = false, false
		}
	}
	for _, e := range events {
		form = form || (e.Type == "registration.submitted" && !e.At.Before(mulai))
	}

	out := leadPenanganan{
		LeadID: l.ID, ProgramID: l.ProgramID, Won: l.Status == LeadStatusWon,
		DilayaniAI: ai, DibantuAdmin: ai && admin,
	}
	switch {
	case ai && !admin:
		out.Kelompok = PenangananAI
	case ai && balas:
		out.Kelompok = PenangananAdminBalas
	case ai:
		out.Kelompok = PenangananAdminSapa
	case form:
		out.Kelompok = PenangananForm
	default:
		out.Kelompok = PenangananTanpaAI
	}
	if out.DibantuAdmin {
		out.TahapAdmin = tahapAdmin
	}
	return out
}

// ClosingPenanganan compares closings by CS AI alone with those an admin
// helped, for leads created in the period (same range rules as Dashboard).
func (s *LeadService) ClosingPenanganan(ctx context.Context, from, to string) (*models.LeadClosingPenanganan, error) {
	start, end, _, _, err := s.dashboardRange(from, to)
	if err != nil {
		return nil, err
	}
	leads, err := s.leadPenanganan(ctx, start, end)
	if err != nil {
		return nil, err
	}
	programs, err := s.querier.ListLeadPrograms(ctx)
	if err != nil {
		return nil, err
	}
	out := &models.LeadClosingPenanganan{Program: []models.LeadClosingProgram{}, Tahap: []models.LeadClosingTahap{}}
	perProgram := map[int64]*models.LeadClosingProgram{}
	perTahap := map[string]*models.LeadClosingTahap{}
	for _, l := range leads {
		if l.Won {
			out.Closing++
			switch l.Kelompok {
			case PenangananAI:
				out.AI++
			case PenangananAdminSapa:
				out.AdminSapa++
			case PenangananAdminBalas:
				out.AdminBalas++
			case PenangananForm:
				out.Form++
			default:
				out.TanpaAI++
			}
		}
		if !l.DilayaniAI {
			continue
		}
		out.DilayaniAI++
		p := perProgram[l.ProgramID]
		if p == nil {
			p = &models.LeadClosingProgram{ID: l.ProgramID}
			perProgram[l.ProgramID] = p
		}
		p.Dilayani++
		if l.Won && l.Kelompok == PenangananAI {
			p.Closing++
		}
		if !l.DibantuAdmin {
			continue
		}
		out.DibantuAdmin++
		t := perTahap[l.TahapAdmin]
		if t == nil {
			t = &models.LeadClosingTahap{Stage: l.TahapAdmin}
			perTahap[l.TahapAdmin] = t
		}
		t.Dimasuki++
		if l.Won {
			t.Closing++
		}
	}
	for _, p := range programs {
		if row := perProgram[p.ID]; row != nil {
			row.Nama = p.Nama
			out.Program = append(out.Program, *row)
		}
	}
	sort.SliceStable(out.Program, func(i, j int) bool { return out.Program[i].Dilayani > out.Program[j].Dilayani })
	for _, stage := range LeadStages {
		if row := perTahap[stage]; row != nil {
			out.Tahap = append(out.Tahap, *row)
		}
	}
	return out, nil
}
