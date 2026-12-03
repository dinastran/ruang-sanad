package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// Jadwal usulan: class times the CS AI proposes because calon santri asked
// for them and no open schedule fits (bridge event schedule.requested).
// Admin Kelas reviews each proposal on /app/jadwal-penawaran: opening it
// creates a jadwal_penawaran, rejecting it closes it.

const (
	JadwalUsulanStatusUsulan  = "usulan"
	JadwalUsulanStatusDibuka  = "dibuka"
	JadwalUsulanStatusDitolak = "ditolak"

	jadwalUsulanRiwayatHari = 60
)

var ErrJadwalUsulanSudahDiputuskan = errors.New("usulan ini sudah diputuskan")

// JadwalUsulanLabel is e.g. "Selasa & Kamis mulai 20.00 WIB": the CS AI only
// knows the start time; Admin Kelas sets the end time when opening it.
func JadwalUsulanLabel(hari, mulai string) string {
	return hariLabel(hari) + " mulai " + strings.ReplaceAll(mulai, ":", ".") + " WIB"
}

func jadwalUsulanWaktu(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// ListUsulan returns open proposals (most interested leads first) and the
// ones decided in the last 60 days, each with its leads.
func (s *JadwalPenawaranService) ListUsulan(ctx context.Context) ([]models.JadwalUsulanResponse, error) {
	sejak := s.now().UTC().AddDate(0, 0, -jadwalUsulanRiwayatHari)
	rows, err := s.querier.ListJadwalUsulan(ctx, sql.NullTime{Time: sejak, Valid: true})
	if err != nil {
		return nil, err
	}
	out := make([]models.JadwalUsulanResponse, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(rows))
	idx := map[int64]int{}
	for i, r := range rows {
		ids = append(ids, r.ID)
		idx[r.ID] = i
		u := models.JadwalUsulanResponse{
			ID: r.ID, Hari: r.Hari, JamMulai: r.JamMulai, Label: JadwalUsulanLabel(r.Hari, r.JamMulai),
			Level: r.Level, Gender: r.Gender, Untuk: jadwalUntuk(r.Gender), Status: r.Status,
			PeminatAktif: r.PeminatAktif, PeminatTotal: r.PeminatTotal, JadwalKode: r.JadwalKode,
			CatatanAdmin: r.CatatanAdmin, DiputuskanOlehNama: r.DiputuskanOlehNama,
			DiusulkanAt: jadwalUsulanWaktu(r.CreatedAt), TerakhirDiminta: jadwalUsulanWaktu(r.UpdatedAt),
			Peminat: []models.JadwalUsulanPeminat{},
		}
		if r.Gender == "" {
			u.Untuk = "Belum diketahui"
		}
		if r.DiputuskanAt.Valid {
			u.DiputuskanAt = jadwalUsulanWaktu(r.DiputuskanAt.Time)
		}
		out = append(out, u)
	}
	leads, err := s.querier.ListJadwalUsulanLead(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, l := range leads {
		nama := strings.TrimSpace(l.Nama)
		if nama == "" {
			nama = strings.TrimSpace(l.WaName)
		}
		i := idx[l.UsulanID]
		out[i].Peminat = append(out[i].Peminat, models.JadwalUsulanPeminat{
			LeadID: l.LeadID, LeadRef: fmt.Sprintf("L-%d", l.LeadID), Nama: nama, Status: l.Status, Stage: l.Stage,
			Keterangan: l.Keterangan, JadwalKode: l.JadwalKode, Terverifikasi: l.VerifiedAt.Valid,
			DimintaAt: jadwalUsulanWaktu(l.CreatedAt),
		})
	}
	return out, nil
}

// BukaUsulan creates the schedule from a proposal and marks it opened. Its
// open leads that have no schedule yet (and are not paid) get the new
// schedule as their choice, so CS sees it on the lead and the seat counts
// once payment is verified. It returns how many leads got the schedule.
func (s *JadwalPenawaranService) BukaUsulan(ctx context.Context, id, actorID int64, req models.JadwalUsulanBukaRequest) (int, error) {
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.querier.WithTx(tx)

	u, err := q.GetJadwalUsulanByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrJadwalNotFound
	} else if err != nil {
		return 0, err
	}
	if u.Status != JadwalUsulanStatusUsulan {
		return 0, ErrJadwalUsulanSudahDiputuskan
	}
	j, err := s.create(ctx, q, req.JadwalPenawaranRequest)
	if err != nil {
		return 0, err
	}
	now := s.now().UTC().Truncate(time.Second)
	n, err := q.DecideJadwalUsulan(ctx, queries.DecideJadwalUsulanParams{
		Status: JadwalUsulanStatusDibuka, JadwalKode: j.Kode, CatatanAdmin: truncateRunes(strings.TrimSpace(req.CatatanAdmin), 300),
		DiputuskanOleh: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, DiputuskanAt: nullTime(now), UpdatedAt: now, ID: id,
	})
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, ErrJadwalUsulanSudahDiputuskan
	}

	peminat, err := q.ListJadwalUsulanLead(ctx, []int64{id})
	if err != nil {
		return 0, err
	}
	label := jadwalFullLabel(j)
	diisi := 0
	for _, p := range peminat {
		l, err := q.GetLeadByID(ctx, p.LeadID)
		if err != nil {
			return 0, err
		}
		if l.Status != LeadStatusOpen || l.VerifiedAt.Valid || l.JadwalKode != "" || jadwalGenderMismatch(j, l.JenisKelamin) {
			continue
		}
		l.JadwalKode = j.Kode
		if err := saveLead(ctx, q, l, now); err != nil {
			return 0, err
		}
		payload := map[string]any{"jadwal_kode": j.Kode, "jadwal_label": label, "usulan_id": id, "sumber": "usulan_jadwal_dibuka"}
		if err := writeLeadEvent(ctx, q, l.ID, newLeadEventID("usulan"), "schedule.assigned", userActor(actorID), payload, now); err != nil {
			return 0, err
		}
		diisi++
	}
	return diisi, tx.Commit()
}

// TolakUsulan closes a proposal without opening a schedule.
func (s *JadwalPenawaranService) TolakUsulan(ctx context.Context, id, actorID int64, req models.JadwalUsulanTolakRequest) error {
	if _, err := s.querier.GetJadwalUsulanByID(ctx, id); errors.Is(err, sql.ErrNoRows) {
		return ErrJadwalNotFound
	} else if err != nil {
		return err
	}
	now := s.now().UTC().Truncate(time.Second)
	n, err := s.querier.DecideJadwalUsulan(ctx, queries.DecideJadwalUsulanParams{
		Status: JadwalUsulanStatusDitolak, CatatanAdmin: truncateRunes(strings.TrimSpace(req.CatatanAdmin), 300),
		DiputuskanOleh: sql.NullInt64{Int64: actorID, Valid: actorID > 0}, DiputuskanAt: nullTime(now), UpdatedAt: now, ID: id,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrJadwalUsulanSudahDiputuskan
	}
	return nil
}
