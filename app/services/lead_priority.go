package services

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// PriorityEditorRoles may take a lead out of Prioritas Lead, undo it, and
// close a CS AI handoff. Keuangan only reads the queue.
var PriorityEditorRoles = []string{"cs", "super_admin"}

// PriorityDismissReasons are the reasons CS picks when taking a lead out of
// the priority queue.
var PriorityDismissReasons = map[string]string{
	"iseng_spam":        "Iseng / spam",
	"salah_sambung":     "Salah sambung",
	"ditangani_di_luar": "Sudah ditangani di luar sistem",
	"lainnya":           "Lainnya",
}

const maxPriorityDismissNote = 300

// DismissPriority takes an open lead out of Prioritas Lead until it writes
// again. With req.Spam the lead is also left out of the funnel reports. An
// open CS AI handoff of the lead is closed with it.
func (s *LeadService) DismissPriority(ctx context.Context, id, actorID int64, req models.LeadPriorityDismissRequest) error {
	return s.dismissPriority(ctx, id, userActor(actorID), req)
}

// DismissPriorityByAI is DismissPriority recorded as done by the AI connection.
func (s *LeadService) DismissPriorityByAI(ctx context.Context, id, tokenID int64, req models.LeadPriorityDismissRequest) error {
	return s.dismissPriority(ctx, id, aiActor(tokenID), req)
}

func (s *LeadService) dismissPriority(ctx context.Context, id int64, actor string, req models.LeadPriorityDismissRequest) error {
	reason := strings.TrimSpace(req.Reason)
	if _, ok := PriorityDismissReasons[reason]; !ok {
		return errors.New("alasan wajib dipilih")
	}
	note := truncateRunes(strings.TrimSpace(req.Note), maxPriorityDismissNote)
	if reason == "lainnya" && note == "" {
		return errors.New("tulis alasan singkat untuk pilihan Lainnya")
	}
	return s.withTx(ctx, func(q *queries.Querier) error {
		l, err := loadLead(ctx, q, id)
		if err != nil {
			return err
		}
		if l.Status != LeadStatusOpen {
			return errors.New("hanya lead yang masih berjalan yang bisa dikeluarkan dari prioritas")
		}
		state, err := q.GetLeadPriorityState(ctx, id)
		if err != nil {
			return err
		}
		now := s.nowUTC()
		if err := q.DismissLeadPriority(ctx, id, now, reason, req.Spam); err != nil {
			return err
		}
		payload := map[string]any{"reason": PriorityDismissReasons[reason], "reason_code": reason, "spam": req.Spam}
		if note != "" {
			payload["note"] = note
		}
		if state.SpamAt.Valid && !req.Spam {
			payload["spam_cleared"] = true
		}
		n, err := q.ResolveLeadHandoff(ctx, id, now)
		if err != nil {
			return err
		}
		if n > 0 {
			payload["handoff_closed"] = true
		}
		return writeLeadEvent(ctx, q, id, newLeadEventID("usr"), "priority.dismissed", actor, payload, now)
	})
}

// RestorePriority undoes DismissPriority, including the spam mark.
func (s *LeadService) RestorePriority(ctx context.Context, id, actorID int64) error {
	return s.restorePriority(ctx, id, userActor(actorID))
}

// RestorePriorityByAI is RestorePriority recorded as done by the AI connection.
func (s *LeadService) RestorePriorityByAI(ctx context.Context, id, tokenID int64) error {
	return s.restorePriority(ctx, id, aiActor(tokenID))
}

func (s *LeadService) restorePriority(ctx context.Context, id int64, actor string) error {
	return s.withTx(ctx, func(q *queries.Querier) error {
		if _, err := loadLead(ctx, q, id); err != nil {
			return err
		}
		state, err := q.GetLeadPriorityState(ctx, id)
		if err != nil {
			return err
		}
		if !state.DismissedAt.Valid && !state.SpamAt.Valid {
			return errors.New("lead ini tidak sedang dikeluarkan dari prioritas")
		}
		now := s.nowUTC()
		if err := q.RestoreLeadPriority(ctx, id, now); err != nil {
			return err
		}
		return writeLeadEvent(ctx, q, id, newLeadEventID("usr"), "priority.restored", actor,
			map[string]any{"spam_cleared": state.SpamAt.Valid}, now)
	})
}

// ResolveHandoff closes an open CS AI handoff by hand. A reply from the CS
// phone closes it automatically (see the message.out ingest).
func (s *LeadService) ResolveHandoff(ctx context.Context, id, actorID int64) error {
	return s.resolveHandoff(ctx, id, userActor(actorID))
}

// ResolveHandoffByAI is ResolveHandoff recorded as done by the AI connection.
func (s *LeadService) ResolveHandoffByAI(ctx context.Context, id, tokenID int64) error {
	return s.resolveHandoff(ctx, id, aiActor(tokenID))
}

func (s *LeadService) resolveHandoff(ctx context.Context, id int64, actor string) error {
	return s.withTx(ctx, func(q *queries.Querier) error {
		if _, err := loadLead(ctx, q, id); err != nil {
			return err
		}
		now := s.nowUTC()
		n, err := q.ResolveLeadHandoff(ctx, id, now)
		if err != nil {
			return err
		}
		if n == 0 {
			return errors.New("tidak ada handoff yang masih terbuka di lead ini")
		}
		return writeLeadEvent(ctx, q, id, newLeadEventID("usr"), "handoff.resolved", actor,
			map[string]any{"by": "manual"}, now)
	})
}

// HandoffSummary is the open CS AI handoff count with the oldest few leads.
func (s *LeadService) HandoffSummary(ctx context.Context) (*models.LeadHandoffSummary, error) {
	n, oldest, err := s.querier.LeadHandoffOpenCount(ctx)
	if err != nil {
		return nil, err
	}
	out := &models.LeadHandoffSummary{Open: n, Items: []models.LeadDashboardPriority{}}
	if n == 0 {
		return out, nil
	}
	if oldest.Valid {
		out.OldestAt = oldest.Time.In(wib).Format(time.RFC3339)
	}
	rows, _, err := s.querier.LeadDashboardPriorityPage(ctx, "", "handoff", 3, 0)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.Items = append(out.Items, priorityItem(r))
	}
	return out, nil
}

// PriorityStatus is the queue state of one lead, for the lead page.
func (s *LeadService) PriorityStatus(ctx context.Context, id int64) (*models.LeadPriorityStatus, error) {
	st, err := s.querier.GetLeadPriorityState(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLeadNotFound
	}
	if err != nil {
		return nil, err
	}
	out := &models.LeadPriorityStatus{
		Dismissed: st.Hidden && st.DismissedAt.Valid, Spam: st.SpamAt.Valid,
		DismissedReason: PriorityDismissReasons[st.DismissedReason],
		HandoffOpen:     st.HandoffAt.Valid && !st.HandoffResolvedAt.Valid,
	}
	if st.DismissedAt.Valid {
		out.DismissedAt = st.DismissedAt.Time.In(wib).Format(time.RFC3339)
	}
	if out.HandoffOpen {
		out.HandoffAt = st.HandoffAt.Time.In(wib).Format(time.RFC3339)
		out.HandoffReason, out.HandoffSummary = st.HandoffReason, st.HandoffSummary
	}
	return out, nil
}
