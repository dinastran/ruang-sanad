package queries

import (
	"context"
	"database/sql"
)

// Hand-written like ujroh.go.

type UjrohKonfirmasiRow struct {
	GuruID           int64
	DikonfirmasiAt   sql.NullTime
	DikonfirmasiOleh string
	JumlahPertemuan  int64
	Catatan          string
}

func (q *Querier) ListUjrohKonfirmasi(ctx context.Context, bulan string) ([]UjrohKonfirmasiRow, error) {
	rows, err := q.Queries.db.QueryContext(ctx, `
SELECT k.guru_id, k.dikonfirmasi_at, COALESCE(u.name, ''), k.jumlah_pertemuan, k.catatan
FROM ujroh_konfirmasi k
LEFT JOIN users u ON u.id = k.dikonfirmasi_oleh
WHERE k.bulan = ?`, bulan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UjrohKonfirmasiRow{}
	for rows.Next() {
		var r UjrohKonfirmasiRow
		if err := rows.Scan(&r.GuruID, &r.DikonfirmasiAt, &r.DikonfirmasiOleh, &r.JumlahPertemuan, &r.Catatan); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetUjrohKonfirmasi records (at valid) or clears a guru's confirmation; the
// note is left alone.
func (q *Querier) SetUjrohKonfirmasi(ctx context.Context, bulan string, guruID int64, at sql.NullTime, userID sql.NullInt64, jumlah int64) error {
	_, err := q.Queries.db.ExecContext(ctx, `
INSERT INTO ujroh_konfirmasi (bulan, guru_id, dikonfirmasi_at, dikonfirmasi_oleh, jumlah_pertemuan) VALUES (?, ?, ?, ?, ?)
ON CONFLICT(bulan, guru_id) DO UPDATE SET dikonfirmasi_at = excluded.dikonfirmasi_at, dikonfirmasi_oleh = excluded.dikonfirmasi_oleh,
	jumlah_pertemuan = excluded.jumlah_pertemuan, updated_at = CURRENT_TIMESTAMP`,
		bulan, guruID, at, userID, jumlah)
	return err
}

// SetUjrohCatatan saves a guru's note for bulan; the confirmation is left alone.
func (q *Querier) SetUjrohCatatan(ctx context.Context, bulan string, guruID int64, catatan string, userID int64) error {
	_, err := q.Queries.db.ExecContext(ctx, `
INSERT INTO ujroh_konfirmasi (bulan, guru_id, catatan, catatan_oleh) VALUES (?, ?, ?, ?)
ON CONFLICT(bulan, guru_id) DO UPDATE SET catatan = excluded.catatan, catatan_oleh = excluded.catatan_oleh, updated_at = CURRENT_TIMESTAMP`,
		bulan, guruID, catatan, userID)
	return err
}
