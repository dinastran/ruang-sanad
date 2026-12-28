package queries

// Handwritten queries for the CS AI vs admin closing report. The grouping
// rules live in app/services/lead_penanganan.go.
import (
	"context"
	"database/sql"
	"strings"
	"time"
)

type LeadPenangananLead struct {
	ID          int64
	ProgramID   int64 // effective program, see LeadProgramExpr
	Status      string
	ProofAt     sql.NullTime
	VerifiedAt  sql.NullTime
	ConvertedAt sql.NullTime
}

type LeadPenangananMessage struct {
	LeadID    int64
	Sender    string // lead, ai, admin, or followup
	MediaType string
	At        time.Time
}

type LeadPenangananEvent struct {
	LeadID  int64
	Type    string
	StageTo string
	At      time.Time
}

// leadPenangananCohort selects leads created in [from, to); a zero time leaves
// that side open.
func leadPenangananCohort(from, to time.Time) (string, []any) {
	conds, args := []string{leadCountedInFunnelSQL}, []any{}
	if !from.IsZero() {
		conds, args = append(conds, "created_at >= ?"), append(args, from.UTC())
	}
	if !to.IsZero() {
		conds, args = append(conds, "created_at < ?"), append(args, to.UTC())
	}
	return strings.Join(conds, " AND "), args
}

func (q *Queries) ListLeadPenangananLeads(ctx context.Context, from, to time.Time) ([]LeadPenangananLead, error) {
	where, args := leadPenangananCohort(from, to)
	rows, err := q.db.QueryContext(ctx, `SELECT l.id, `+LeadProgramExpr+`, l.status, l.proof_received_at, l.verified_at, l.converted_at
	 FROM leads l WHERE `+where+` ORDER BY l.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LeadPenangananLead{}
	for rows.Next() {
		var r LeadPenangananLead
		if err := rows.Scan(&r.ID, &r.ProgramID, &r.Status, &r.ProofAt, &r.VerifiedAt, &r.ConvertedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListLeadPenangananMessages lists who wrote and when, in no particular order.
// Transcripts of lost leads expire, so messages older than the stored
// transcript come from the timeline, which keeps the sender.
func (q *Queries) ListLeadPenangananMessages(ctx context.Context, from, to time.Time) ([]LeadPenangananMessage, error) {
	where, args := leadPenangananCohort(from, to)
	out := []LeadPenangananMessage{}
	for _, query := range []string{
		`SELECT m.lead_id, m.sender, m.media_type, m.sent_at FROM lead_messages m
		 WHERE m.lead_id IN (SELECT id FROM leads WHERE ` + where + `) ORDER BY m.id`,
		`SELECT e.lead_id, CASE e.type WHEN 'message.in' THEN 'lead' ELSE COALESCE(json_extract(e.payload, '$.sender'), '') END,
		  COALESCE(json_extract(e.payload, '$.media_type'), ''), e.created_at
		 FROM lead_events e
		 WHERE e.type IN ('message.in', 'message.out') AND e.lead_id IN (SELECT id FROM leads WHERE ` + where + `)
		  AND NOT EXISTS (SELECT 1 FROM lead_messages m WHERE m.lead_id = e.lead_id AND m.sent_at <= e.created_at)
		 ORDER BY e.id`,
	} {
		rows, err := q.db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var r LeadPenangananMessage
			if err := rows.Scan(&r.LeadID, &r.Sender, &r.MediaType, &r.At); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, r)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ListLeadPenangananEvents lists stage moves and the events the grouping needs.
func (q *Queries) ListLeadPenangananEvents(ctx context.Context, from, to time.Time) ([]LeadPenangananEvent, error) {
	where, args := leadPenangananCohort(from, to)
	rows, err := q.db.QueryContext(ctx, `SELECT e.lead_id, e.type, COALESCE(json_extract(e.payload, '$.stage_to'), ''), e.created_at
	 FROM lead_events e
	 WHERE e.lead_id IN (SELECT id FROM leads WHERE `+where+`)
	  AND (e.type IN ('handoff', 'proof.received', 'registration.submitted', 'lead.offered_reguler')
	   OR json_extract(e.payload, '$.stage_to') IS NOT NULL)
	 ORDER BY e.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LeadPenangananEvent{}
	for rows.Next() {
		var r LeadPenangananEvent
		if err := rows.Scan(&r.LeadID, &r.Type, &r.StageTo, &r.At); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
