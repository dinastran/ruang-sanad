package queries

import (
	"context"
	"database/sql"

	"github.com/maulanashalihin/laju-go/app/models"
)

// Flow and "santri off" queries for Analisis Santri. Off = current status
// cuti, nonaktif or tidak_lanjut. The off date is the effective date
// (tanggal_efektif) of the latest santri_status_log row that moved the santri
// into that status, falling back to its WIB input date; for cuti without a
// log row, cuti_mulai. Santri set off before the log existed have no date
// (tanggal_off NULL) and only show when the period is "all".

const santriOffStatuses = `('cuti', 'nonaktif', 'tidak_lanjut')`

// sqlTanggalEfektifLog is the date a santri_status_log row (alias l) took
// effect: tanggal_efektif, or the WIB input date for rows without one.
const sqlTanggalEfektifLog = `COALESCE(NULLIF(l.tanggal_efektif, ''), date(substr(l.created_at, 1, 19), '+7 hours'))`

// santriOffCTE selects every off santri in the population with its off date.
func santriOffCTE(filters models.SantriAnalyticsFilters) (string, []interface{}) {
	where, args := santriAnalyticsWhere(filters, false)
	return `WITH off_base AS (
		SELECT s.id, s.id_mahasantri, s.nama, s.status, s.status_alasan, s.level, s.tipe, s.angkatan,
			s.cuti_mulai, s.cuti_selesai, COALESCE(strftime('%Y-%m-%d', substr(s.tanggal_daftar, 1, 10)), '') AS tgl_daftar,
			COALESCE(s.kelas_id, 0) AS kelas_now,
			(SELECT ` + sqlTanggalEfektifLog + ` FROM santri_status_log l
			 WHERE l.santri_id = s.id AND l.status_baru = s.status ORDER BY l.created_at DESC, l.id DESC LIMIT 1) AS log_date,
			(SELECT COALESCE(l.kelas_id, 0) FROM santri_status_log l
			 WHERE l.santri_id = s.id AND l.status_baru = s.status ORDER BY l.created_at DESC, l.id DESC LIMIT 1) AS log_kelas
		FROM santri s` + where + ` AND s.status IN ` + santriOffStatuses + `
	), off AS (
		SELECT *, COALESCE(log_date, CASE WHEN status = 'cuti' AND cuti_mulai != '' THEN cuti_mulai END) AS off_date
		FROM off_base
	)`, args
}

// offPeriod limits off rows to the flow period; no bound keeps undated rows.
func offPeriod(filters models.SantriAnalyticsFilters) (string, []interface{}) {
	if filters.DateFrom == "" && filters.DateTo == "" {
		return "1 = 1", nil
	}
	return "off_date IS NOT NULL AND off_date BETWEEN ? AND ?", []interface{}{filters.DateFrom, filters.DateTo}
}

func bucketExpr(column, bucket string) string {
	if bucket == "month" {
		return "substr(" + column + ", 1, 7)"
	}
	return column
}

// SantriFlowMasuk counts registrations (tanggal_daftar) per day/month in
// [from, to]; empty bounds mean all time.
func (q *Queries) SantriFlowMasuk(ctx context.Context, filters models.SantriAnalyticsFilters, bucket string) (map[string]int64, error) {
	where, args := santriAnalyticsWhere(filters, false)
	day := "date(substr(tanggal_daftar, 1, 10))"
	query := `SELECT ` + bucketExpr(day, bucket) + ` AS k, COUNT(*) FROM santri` + where + ` AND ` + day + ` IS NOT NULL`
	if filters.DateFrom != "" {
		query += ` AND ` + day + ` BETWEEN ? AND ?`
		args = append(args, filters.DateFrom, filters.DateTo)
	}
	query += ` GROUP BY k`
	return q.countByKey(ctx, query, args...)
}

// SantriFlowOff counts off santri per day/month of their off date and status.
func (q *Queries) SantriFlowOff(ctx context.Context, filters models.SantriAnalyticsFilters, bucket string) (map[string]map[string]int64, error) {
	cte, args := santriOffCTE(filters)
	period, pargs := offPeriod(filters)
	query := cte + ` SELECT ` + bucketExpr("off_date", bucket) + ` AS k, status, COUNT(*) FROM off
		WHERE off_date IS NOT NULL AND ` + period + ` GROUP BY k, status`
	rows, err := q.db.QueryContext(ctx, query, append(args, pargs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]int64{}
	for rows.Next() {
		var k, status string
		var n int64
		if err := rows.Scan(&k, &status, &n); err != nil {
			return nil, err
		}
		if out[k] == nil {
			out[k] = map[string]int64{}
		}
		out[k][status] = n
	}
	return out, rows.Err()
}

func (q *Queries) countByKey(ctx context.Context, query string, args ...interface{}) (map[string]int64, error) {
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var k sql.NullString
		var n int64
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k.String] += n
	}
	return out, rows.Err()
}

// SantriOffCounts counts off santri in the period per status.
func (q *Queries) SantriOffCounts(ctx context.Context, filters models.SantriAnalyticsFilters) (models.SantriAnalyticsOffCounts, error) {
	cte, args := santriOffCTE(filters)
	period, pargs := offPeriod(filters)
	var c models.SantriAnalyticsOffCounts
	err := q.db.QueryRowContext(ctx, cte+` SELECT COUNT(*),
		COALESCE(SUM(status = 'cuti'), 0), COALESCE(SUM(status = 'nonaktif'), 0), COALESCE(SUM(status = 'tidak_lanjut'), 0),
		COALESCE(SUM(off_date IS NULL), 0)
		FROM off WHERE `+period, append(args, pargs...)...).Scan(&c.Total, &c.Cuti, &c.Nonaktif, &c.TidakLanjut, &c.TanpaTanggal)
	return c, err
}

// offListWhere adds the list's own filters (status, month) to the period.
func offListWhere(filters models.SantriAnalyticsFilters) (string, []interface{}) {
	where, args := offPeriod(filters)
	if filters.OffStatus != "" {
		where += " AND status = ?"
		args = append(args, filters.OffStatus)
	}
	switch filters.OffBulan {
	case "":
	case "tanpa":
		where += " AND off_date IS NULL"
	default:
		where += " AND substr(off_date, 1, 7) = ?"
		args = append(args, filters.OffBulan)
	}
	return where, args
}

// SantriOffMonths counts off santri per month of going off (all statuses in
// the status filter, within the period); key "tanpa" = date not recorded.
func (q *Queries) SantriOffMonths(ctx context.Context, filters models.SantriAnalyticsFilters) ([]models.SantriAnalyticsPoint, error) {
	cte, args := santriOffCTE(filters)
	f := filters
	f.OffBulan = ""
	where, wargs := offListWhere(f)
	return q.santriAnalyticsPoints(ctx, cte+` SELECT COALESCE(substr(off_date, 1, 7), 'tanpa') AS k, COUNT(*) FROM off
		WHERE `+where+` GROUP BY k ORDER BY CASE WHEN k = 'tanpa' THEN 1 ELSE 0 END, k DESC`, append(args, wargs...)...)
}

// SantriOffReasons groups the free-text reason (case-insensitive) of the
// listed off santri.
func (q *Queries) SantriOffReasons(ctx context.Context, filters models.SantriAnalyticsFilters, limit int64) ([]models.SantriAnalyticsPoint, error) {
	cte, args := santriOffCTE(filters)
	where, wargs := offListWhere(filters)
	args = append(append(args, wargs...), limit)
	return q.santriAnalyticsPoints(ctx, cte+` SELECT COALESCE(NULLIF(TRIM(MIN(status_alasan)), ''), 'Tanpa alasan') AS k, COUNT(*) AS n FROM off
		WHERE `+where+` GROUP BY lower(TRIM(status_alasan)) ORDER BY n DESC, k ASC LIMIT ?`, args...)
}

func (q *Queries) SantriOffList(ctx context.Context, filters models.SantriAnalyticsFilters, limit, offset int64) ([]models.SantriAnalyticsOffRow, int64, error) {
	cte, args := santriOffCTE(filters)
	where, wargs := offListWhere(filters)
	args = append(args, wargs...)
	var total int64
	if err := q.db.QueryRowContext(ctx, cte+` SELECT COUNT(*) FROM off WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.db.QueryContext(ctx, cte+` SELECT o.id, o.id_mahasantri, o.nama, o.status, o.status_alasan, COALESCE(o.off_date, ''),
		o.tgl_daftar, o.cuti_mulai, o.cuti_selesai, o.level, o.tipe, o.angkatan, COALESCE(k.nama_kelas, ''), COALESCE(g.nama, '')
		FROM (SELECT * FROM off WHERE `+where+`) o
		LEFT JOIN kelas k ON k.id = COALESCE(NULLIF(o.kelas_now, 0), NULLIF(o.log_kelas, 0))
		LEFT JOIN guru g ON g.id = k.guru_id
		ORDER BY CASE WHEN o.off_date IS NULL THEN 1 ELSE 0 END, o.off_date DESC, o.id DESC
		LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]models.SantriAnalyticsOffRow, 0, limit)
	for rows.Next() {
		var r models.SantriAnalyticsOffRow
		if err := rows.Scan(&r.ID, &r.IDMahasantri, &r.Nama, &r.Status, &r.Alasan, &r.TanggalOff, &r.TanggalDaftar,
			&r.CutiMulai, &r.CutiSelesai, &r.Level, &r.Tipe, &r.Angkatan, &r.Kelas, &r.Guru); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}
