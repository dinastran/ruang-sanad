package queries

import (
	"context"

	"github.com/maulanashalihin/laju-go/app/models"
)

// Handwritten read-only query for the AI agent tool rekap_alasan_nonaktif.
// No contact columns are selected.

// AIListNonaktifLog returns every transition to nonaktif between dari and
// sampai (YYYY-MM-DD, WIB), newest first. Kelas and guru are those of the
// class recorded on the log (the class the santri left).
func (q *Queries) AIListNonaktifLog(ctx context.Context, dari, sampai string, limit int64) ([]models.AINonaktifLog, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT l.santri_id, s.nama,
	 date(substr(l.created_at, 1, 19), '+7 hours') AS tgl,
	 l.alasan_kategori, l.alasan, COALESCE(l.kelas_id, 0), COALESCE(k.nama_kelas, ''),
	 COALESCE(g.id, 0), COALESCE(g.nama, ''), s.level, s.tipe, s.status
	 FROM santri_status_log l
	 JOIN santri s ON s.id = l.santri_id
	 LEFT JOIN kelas k ON k.id = l.kelas_id
	 LEFT JOIN guru g ON g.id = k.guru_id
	 WHERE l.status_baru = 'nonaktif'
	   AND date(substr(l.created_at, 1, 19), '+7 hours') BETWEEN ? AND ?
	 ORDER BY l.created_at DESC, l.id DESC
	 LIMIT ?`, dari, sampai, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.AINonaktifLog, 0)
	for rows.Next() {
		var r models.AINonaktifLog
		if err := rows.Scan(&r.SantriID, &r.SantriNama, &r.Tanggal, &r.Kategori, &r.Alasan, &r.KelasID, &r.NamaKelas,
			&r.GuruID, &r.GuruNama, &r.Level, &r.Tipe, &r.StatusSekarang); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
