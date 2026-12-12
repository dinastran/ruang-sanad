package queries

import (
	"context"
	"database/sql"
	"time"
)

// LeadPriorityState is the queue state of one lead: manual dismissal, spam
// mark, and the latest CS AI handoff.
type LeadPriorityState struct {
	DismissedAt       sql.NullTime
	DismissedReason   string
	SpamAt            sql.NullTime
	HandoffAt         sql.NullTime
	HandoffReason     string
	HandoffSummary    string
	HandoffResolvedAt sql.NullTime
	// Hidden is true while the dismissal still keeps the lead out of the queue.
	Hidden bool
}

func (q *Queries) GetLeadPriorityState(ctx context.Context, leadID int64) (LeadPriorityState, error) {
	var s LeadPriorityState
	err := q.db.QueryRowContext(ctx, `SELECT priority_dismissed_at, priority_dismissed_reason, spam_at,
	 handoff_at, handoff_reason, handoff_summary, handoff_resolved_at, `+leadPriorityDismissedSQL+`
	 FROM leads WHERE id = ?`, leadID).Scan(&s.DismissedAt, &s.DismissedReason, &s.SpamAt,
		&s.HandoffAt, &s.HandoffReason, &s.HandoffSummary, &s.HandoffResolvedAt, &s.Hidden)
	return s, err
}

// DismissLeadPriority takes the lead out of the queue. spam sets (or keeps)
// the spam mark; false clears it.
func (q *Queries) DismissLeadPriority(ctx context.Context, leadID int64, at time.Time, reason string, spam bool) error {
	_, err := q.db.ExecContext(ctx, `UPDATE leads SET priority_dismissed_at = ?, priority_dismissed_reason = ?,
	 spam_at = CASE WHEN ? THEN COALESCE(spam_at, ?) ELSE NULL END, updated_at = ? WHERE id = ?`,
		at.UTC(), reason, spam, at.UTC(), at.UTC(), leadID)
	return err
}

// RestoreLeadPriority undoes a dismissal and the spam mark.
func (q *Queries) RestoreLeadPriority(ctx context.Context, leadID int64, at time.Time) error {
	_, err := q.db.ExecContext(ctx, `UPDATE leads SET priority_dismissed_at = NULL, priority_dismissed_reason = '',
	 spam_at = NULL, updated_at = ? WHERE id = ?`, at.UTC(), leadID)
	return err
}

// OpenLeadHandoff records a new CS AI handoff; it replaces an earlier one.
func (q *Queries) OpenLeadHandoff(ctx context.Context, leadID int64, at time.Time, reason, summary string) error {
	_, err := q.db.ExecContext(ctx, `UPDATE leads SET handoff_at = ?, handoff_reason = ?, handoff_summary = ?,
	 handoff_resolved_at = NULL WHERE id = ?`, at.UTC(), reason, summary, leadID)
	return err
}

// ResolveLeadHandoff closes an open handoff raised at or before `at`.
func (q *Queries) ResolveLeadHandoff(ctx context.Context, leadID int64, at time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE leads SET handoff_resolved_at = ?
	 WHERE id = ? AND `+leadHandoffOpenSQL+` AND handoff_at <= ?`, at.UTC(), leadID, at.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ClearLeadHandoffNotesForClosedLeads drops the handoff reason and summary
// (they can repeat chat content) with the transcript retention of closed leads.
func (q *Queries) ClearLeadHandoffNotesForClosedLeads(ctx context.Context, before time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE leads SET handoff_reason = '', handoff_summary = ''
	 WHERE status IN ('lost', 'do_not_contact') AND updated_at < ? AND (handoff_reason <> '' OR handoff_summary <> '')`, before.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// LeadDismissedRow is a lead that CS took out of the queue.
type LeadDismissedRow struct {
	ID          int64
	Nama        string
	Stage       string
	DismissedAt time.Time
	Reason      string
	Spam        bool
}

// ListDismissedLeadPriorities lists open leads still hidden by a dismissal,
// most recent first.
func (q *Queries) ListDismissedLeadPriorities(ctx context.Context, search string, limit, offset int) ([]LeadDismissedRow, int64, error) {
	where, args := leadSearchFilter(` FROM leads WHERE status = 'open' AND `+leadPriorityDismissedSQL, []any{}, search)
	var total int64
	if err := q.db.QueryRowContext(ctx, "SELECT COUNT(*)"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT id, COALESCE(NULLIF(nama, ''), NULLIF(wa_name, ''), 'Lead L-' || id),
	 stage, priority_dismissed_at, priority_dismissed_reason, spam_at IS NOT NULL`+where+
		` ORDER BY priority_dismissed_at DESC, id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]LeadDismissedRow, 0, limit)
	for rows.Next() {
		var r LeadDismissedRow
		if err := rows.Scan(&r.ID, &r.Nama, &r.Stage, &r.DismissedAt, &r.Reason, &r.Spam); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// LeadHandoffOpenCount counts open handoffs that are in the queue, with the
// oldest one's time. Dismissed leads are left out, so the number matches the
// "CS AI butuh admin" filter.
func (q *Queries) LeadHandoffOpenCount(ctx context.Context) (int64, sql.NullTime, error) {
	const where = ` FROM leads WHERE status = 'open' AND ` + leadHandoffOpenSQL + ` AND NOT ` + leadPriorityDismissedSQL
	var n int64
	if err := q.db.QueryRowContext(ctx, `SELECT COUNT(*)`+where).Scan(&n); err != nil || n == 0 {
		return n, sql.NullTime{}, err
	}
	// The column itself (not MIN()) so the driver returns a typed DATETIME.
	var oldest sql.NullTime
	err := q.db.QueryRowContext(ctx, `SELECT handoff_at`+where+` ORDER BY handoff_at ASC LIMIT 1`).Scan(&oldest)
	return n, oldest, err
}

// LeadDashboardSourceCohort is LeadSourceCohort without leads marked spam.
func (q *Queries) LeadDashboardSourceCohort(ctx context.Context, from, to time.Time) ([]LeadSourceCohortRow, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT CAST(COALESCE(lead_source_id, 0) AS INTEGER),
	 COUNT(*),
	 CAST(COALESCE(SUM(CASE WHEN status = 'won' THEN 1 ELSE 0 END), 0) AS INTEGER),
	 CAST(COALESCE(SUM(CASE WHEN status = 'open' THEN 1 ELSE 0 END), 0) AS INTEGER)
	 FROM leads WHERE created_at >= ? AND created_at < ? AND `+leadCountedInFunnelSQL+` GROUP BY 1`, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LeadSourceCohortRow{}
	for rows.Next() {
		var r LeadSourceCohortRow
		if err := rows.Scan(&r.SourceID, &r.Total, &r.Won, &r.Open); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
