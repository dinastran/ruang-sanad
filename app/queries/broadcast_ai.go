package queries

// Handwritten queries for broadcasts planned through MCP (AI): approval,
// follow-up sequences (rangkaian), the per-user test number, the media
// library, and reports.
import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// BroadcastTertahan marks follow-up recipients that wait for their previous
// step: siap_at is set to this value until the previous step resolves.
var BroadcastTertahan = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)

var ErrBroadcastRangkaianNotFound = errors.New("rangkaian broadcast tidak ditemukan")

// --- Persetujuan ------------------------------------------------------------------

// AjukanBroadcast marks an AI draft as waiting for a human approval.
func (q *Queries) AjukanBroadcast(ctx context.Context, id int64, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET persetujuan = 'menunggu', diajukan_at = ?, ditolak_alasan = '', updated_at = ?
		WHERE id = ? AND status = 'draf' AND ai_token_id IS NOT NULL AND persetujuan IN ('', 'ditolak')`, now.UTC(), now.UTC(), id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// TarikPengajuanBroadcast makes a waiting AI draft editable again.
func (q *Queries) TarikPengajuanBroadcast(ctx context.Context, id int64, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET persetujuan = '', diajukan_at = NULL, updated_at = ?
		WHERE id = ? AND status = 'draf' AND persetujuan = 'menunggu'`, now.UTC(), id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// TolakBroadcast rejects a waiting AI draft with a reason.
func (q *Queries) TolakBroadcast(ctx context.Context, id int64, alasan string, oleh int64, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET persetujuan = 'ditolak', ditolak_alasan = ?, disetujui_oleh = ?, disetujui_at = ?, updated_at = ?
		WHERE id = ? AND status = 'draf' AND persetujuan = 'menunggu'`, alasan, sql.NullInt64{Int64: oleh, Valid: oleh > 0}, now.UTC(), now.UTC(), id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetujuiBroadcast records who approved an AI broadcast (called while scheduling).
func (q *Queries) SetujuiBroadcast(ctx context.Context, id, oleh int64, now time.Time) error {
	_, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET persetujuan = '', ditolak_alasan = '', disetujui_oleh = ?, disetujui_at = ?, updated_at = ?
		WHERE id = ? AND ai_token_id IS NOT NULL`, sql.NullInt64{Int64: oleh, Valid: oleh > 0}, now.UTC(), now.UTC(), id)
	return err
}

// BroadcastTokenNama returns the AI token name of a broadcast (” when none).
func (q *Queries) BroadcastTokenNama(ctx context.Context, tokenID int64) (string, error) {
	var nama string
	err := q.db.QueryRowContext(ctx, `SELECT nama FROM ai_tokens WHERE id = ?`, tokenID).Scan(&nama)
	if errors.Is(err, sql.ErrNoRows) {
		return "token dihapus", nil
	}
	return nama, err
}

// UserName returns a user's display name (” when missing).
func (q *Queries) BroadcastUserName(ctx context.Context, userID int64) (string, error) {
	var nama string
	err := q.db.QueryRowContext(ctx, `SELECT name FROM users WHERE id = ?`, userID).Scan(&nama)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return nama, err
}

// --- Rangkaian --------------------------------------------------------------------

func (q *Queries) CreateBroadcastRangkaian(ctx context.Context, r BroadcastRangkaian) (int64, error) {
	res, err := q.db.ExecContext(ctx, `INSERT INTO broadcast_rangkaian (judul, berhenti_dibalas, berhenti_pindah_tahap, berhenti_closing,
		dibuat_oleh, ai_token_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Judul, r.BerhentiDibalas, r.BerhentiPindahTahap, r.BerhentiClosing, r.DibuatOleh, r.AiTokenID, r.CreatedAt.UTC(), r.UpdatedAt.UTC())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (q *Queries) GetBroadcastRangkaian(ctx context.Context, id int64) (BroadcastRangkaian, error) {
	var r BroadcastRangkaian
	err := q.db.QueryRowContext(ctx, `SELECT id, judul, berhenti_dibalas, berhenti_pindah_tahap, berhenti_closing, dibuat_oleh, ai_token_id,
		created_at, updated_at FROM broadcast_rangkaian WHERE id = ?`, id).Scan(&r.ID, &r.Judul, &r.BerhentiDibalas, &r.BerhentiPindahTahap,
		&r.BerhentiClosing, &r.DibuatOleh, &r.AiTokenID, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrBroadcastRangkaianNotFound
	}
	return r, err
}

// ListBroadcastLangkah returns the broadcasts of a sequence in step order.
func (q *Queries) ListBroadcastLangkah(ctx context.Context, rangkaianID int64) ([]Broadcast, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT `+broadcastCols+` FROM broadcasts WHERE rangkaian_id = ? ORDER BY langkah_ke, id`, rangkaianID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Broadcast{}
	for rows.Next() {
		b, err := scanBroadcast(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SetBroadcastRangkaianPersetujuan applies an approval state to every draft step.
func (q *Queries) SetBroadcastRangkaianPersetujuan(ctx context.Context, rangkaianID int64, from []string, to string, now time.Time) (int64, error) {
	args := []any{to, now.UTC(), rangkaianID}
	cond := inStr("persetujuan", from, &args)
	diajukan := ""
	if to == "menunggu" {
		diajukan = `, diajukan_at = ?, ditolak_alasan = ''`
		args = append([]any{to, now.UTC(), now.UTC()}, args[2:]...)
	}
	res, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET persetujuan = ?, updated_at = ?`+diajukan+`
		WHERE rangkaian_id = ? AND status = 'draf'`+cond, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// LeadTahapStatus returns stage and status per lead id.
func (q *Queries) LeadTahapStatus(ctx context.Context, ids []int64) (map[int64][2]string, error) {
	out := map[int64][2]string{}
	if len(ids) == 0 {
		return out, nil
	}
	args := []any{}
	cond := inInt("id", ids, &args)
	rows, err := q.db.QueryContext(ctx, `SELECT id, stage, status FROM leads WHERE 1 = 1`+cond, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var st, status string
		if err := rows.Scan(&id, &st, &status); err != nil {
			return nil, err
		}
		out[id] = [2]string{st, status}
	}
	return out, rows.Err()
}

// BroadcastLangkahTertunda is a follow-up recipient waiting for its previous step.
type BroadcastLangkahTertunda struct {
	ID             int64
	JedaHari       int64
	PrevStatus     string
	PrevTerkirimAt sql.NullTime
	PrevBroadcast  string
}

// ListBroadcastLangkahTertunda lists waiting follow-up rows whose previous
// step for the same phone has a final result.
func (q *Queries) ListBroadcastLangkahTertunda(ctx context.Context, limit int64) ([]BroadcastLangkahTertunda, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT p.id, b.jeda_hari, COALESCE(prev.status, 'hilang'), prev.terkirim_at, COALESCE(pb.status, 'hilang')
		FROM broadcast_penerima p
		JOIN broadcasts b ON b.id = p.broadcast_id
		LEFT JOIN broadcasts pb ON pb.rangkaian_id = b.rangkaian_id AND pb.langkah_ke = b.langkah_ke - 1
		LEFT JOIN broadcast_penerima prev ON prev.broadcast_id = pb.id AND prev.phone = p.phone
		WHERE b.rangkaian_id IS NOT NULL AND b.langkah_ke > 1 AND b.status IN ('terjadwal', 'berjalan', 'dijeda')
		AND p.status = 'antre' AND p.siap_at = ?
		AND (prev.id IS NULL OR prev.status IN ('terkirim', 'dilewati', 'dibatalkan')
			OR (prev.status = 'gagal' AND pb.status IN ('selesai', 'dibatalkan')))
		ORDER BY p.id LIMIT ?`, BroadcastTertahan, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BroadcastLangkahTertunda{}
	for rows.Next() {
		var t BroadcastLangkahTertunda
		if err := rows.Scan(&t.ID, &t.JedaHari, &t.PrevStatus, &t.PrevTerkirimAt, &t.PrevBroadcast); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetBroadcastPenerimaSiap releases a waiting follow-up row.
func (q *Queries) SetBroadcastPenerimaSiap(ctx context.Context, id int64, siap, now time.Time) error {
	_, err := q.db.ExecContext(ctx, `UPDATE broadcast_penerima SET siap_at = ?, updated_at = ? WHERE id = ? AND status = 'antre'`, siap.UTC(), now.UTC(), id)
	return err
}

// BroadcastSudahDibalasRangkaian reports whether a phone replied to any step of
// a sequence, or (for a lead) chatted after the first step reached it.
func (q *Queries) BroadcastSudahDibalasRangkaian(ctx context.Context, rangkaianID int64, phone string, leadID sql.NullInt64) (bool, error) {
	var n int64
	err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM broadcast_penerima p JOIN broadcasts b ON b.id = p.broadcast_id
		WHERE b.rangkaian_id = ? AND p.phone = ? AND p.dibalas_at IS NOT NULL`, rangkaianID, phone).Scan(&n)
	if err != nil || n > 0 || !leadID.Valid {
		return n > 0, err
	}
	err = q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM leads l WHERE l.id = ? AND l.last_inbound_at IS NOT NULL
		AND l.last_inbound_at > (SELECT MIN(p.terkirim_at) FROM broadcast_penerima p JOIN broadcasts b ON b.id = p.broadcast_id
			WHERE b.rangkaian_id = ? AND p.phone = ? AND p.terkirim_at IS NOT NULL)`, leadID.Int64, rangkaianID, phone).Scan(&n)
	return n > 0, err
}

// MarkBroadcastRangkaianDibalas records a reply on every sent row of a phone in
// sequences that are still running (no 7-day window).
func (q *Queries) MarkBroadcastRangkaianDibalas(ctx context.Context, phone string, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcast_penerima SET dibalas_at = ?, updated_at = ? WHERE phone = ? AND dibalas_at IS NULL
		AND status IN ('terkirim', 'tidak_pasti') AND broadcast_id IN (SELECT id FROM broadcasts WHERE rangkaian_id IN
			(SELECT rangkaian_id FROM broadcasts WHERE rangkaian_id IS NOT NULL AND status IN ('terjadwal', 'berjalan', 'dijeda')))`,
		now.UTC(), now.UTC(), phone)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// --- Nomor tes -----------------------------------------------------------------------

func (q *Queries) SimpanBroadcastNomorTes(ctx context.Context, userID int64, phone string, now time.Time) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO broadcast_nomor_tes (user_id, phone, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET phone = excluded.phone, updated_at = excluded.updated_at`, userID, phone, now.UTC())
	return err
}

func (q *Queries) GetBroadcastNomorTes(ctx context.Context, userID int64) (string, error) {
	var phone string
	err := q.db.QueryRowContext(ctx, `SELECT phone FROM broadcast_nomor_tes WHERE user_id = ?`, userID).Scan(&phone)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return phone, err
}

// --- Media & laporan -----------------------------------------------------------------

// ListBroadcastMedia returns the newest broadcasts that carry an attachment.
func (q *Queries) ListBroadcastMedia(ctx context.Context, limit int64) ([]Broadcast, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT `+broadcastCols+` FROM broadcasts WHERE media_path != '' ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Broadcast{}
	for rows.Next() {
		b, err := scanBroadcast(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// BroadcastVarianStat is the result of one message variation.
type BroadcastVarianStat struct {
	VarianKe int64
	Terkirim int64
	Dibalas  int64
	Total    int64
}

func (q *Queries) BroadcastStatVarian(ctx context.Context, broadcastID int64) ([]BroadcastVarianStat, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT varian_ke, SUM(status IN ('terkirim', 'tidak_pasti')), SUM(dibalas_at IS NOT NULL), COUNT(*)
		FROM broadcast_penerima WHERE broadcast_id = ? GROUP BY varian_ke ORDER BY varian_ke`, broadcastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BroadcastVarianStat{}
	for rows.Next() {
		var v BroadcastVarianStat
		if err := rows.Scan(&v.VarianKe, &v.Terkirim, &v.Dibalas, &v.Total); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// BroadcastStatAlasan counts skipped/failed rows per reason.
func (q *Queries) BroadcastStatAlasan(ctx context.Context, broadcastID int64) (map[string]int64, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT alasan, COUNT(*) FROM broadcast_penerima WHERE broadcast_id = ? AND status IN ('dilewati', 'gagal')
		GROUP BY alasan ORDER BY COUNT(*) DESC LIMIT 10`, broadcastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var a string
		var n int64
		if err := rows.Scan(&a, &n); err != nil {
			return nil, err
		}
		out[a] = n
	}
	return out, rows.Err()
}

// BroadcastStatLead counts lead recipients that reached a later stage after
// the message reached them: verified payment and closing (won).
func (q *Queries) BroadcastStatLead(ctx context.Context, broadcastID int64) (lead, bayar, closing int64, err error) {
	err = q.db.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(SUM(l.verified_at IS NOT NULL AND l.verified_at >= p.terkirim_at), 0),
		COALESCE(SUM(l.status = 'won' AND COALESCE(l.converted_at, l.verified_at, l.updated_at) >= p.terkirim_at), 0)
		FROM broadcast_penerima p JOIN leads l ON l.id = p.lead_id
		WHERE p.broadcast_id = ? AND p.terkirim_at IS NOT NULL`, broadcastID).Scan(&lead, &bayar, &closing)
	return
}

// BroadcastKonteksProgram is a program with its CRM product, for writing copy.
type BroadcastKonteksProgram struct {
	ID          int64
	Nama        string
	Jenis       string
	Keterangan  string
	Aktif       bool
	Produk      string
	Kategori    string
	Harga       int64
	Batch       string
	BatchMulai  sql.NullTime
	BatchAkhir  sql.NullTime
	Varian      []BroadcastKonteksVarian
	ProdukID    int64
	ProdukAktif bool
}

type BroadcastKonteksVarian struct {
	Nama  string
	Harga int64
}

// BroadcastKonteksProgram lists active programs with product, batch and
// price variations.
func (q *Queries) BroadcastKonteksProgram(ctx context.Context) ([]BroadcastKonteksProgram, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT lp.id, lp.nama, lp.jenis, lp.keterangan, lp.is_aktif,
		COALESCE(pr.id, 0), COALESCE(pr.nama, ''), COALESCE(pr.kategori, ''), COALESCE(pr.harga, 0), COALESCE(pr.is_aktif, 0),
		COALESCE(pb.nama, ''), pb.tanggal_mulai, pb.tanggal_selesai
		FROM lead_programs lp LEFT JOIN produk pr ON pr.id = lp.produk_id LEFT JOIN produk_batch pb ON pb.id = lp.produk_batch_id
		WHERE lp.is_aktif = 1 ORDER BY lp.id = 1 DESC, lp.nama LIMIT 100`)
	if err != nil {
		return nil, err
	}
	out := []BroadcastKonteksProgram{}
	produk := []int64{}
	for rows.Next() {
		var p BroadcastKonteksProgram
		var aktif, produkAktif int64
		if err := rows.Scan(&p.ID, &p.Nama, &p.Jenis, &p.Keterangan, &aktif, &p.ProdukID, &p.Produk, &p.Kategori, &p.Harga, &produkAktif,
			&p.Batch, &p.BatchMulai, &p.BatchAkhir); err != nil {
			rows.Close()
			return nil, err
		}
		p.Aktif, p.ProdukAktif = aktif == 1, produkAktif == 1
		if p.ProdukID > 0 {
			produk = append(produk, p.ProdukID)
		}
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(produk) == 0 {
		return out, err
	}
	args := []any{}
	cond := inInt("produk_id", produk, &args)
	vrows, err := q.db.QueryContext(ctx, `SELECT produk_id, nama, harga FROM produk_varian WHERE is_aktif = 1`+cond+` ORDER BY produk_id, urutan, id`, args...)
	if err != nil {
		return nil, err
	}
	defer vrows.Close()
	varian := map[int64][]BroadcastKonteksVarian{}
	for vrows.Next() {
		var id int64
		var v BroadcastKonteksVarian
		if err := vrows.Scan(&id, &v.Nama, &v.Harga); err != nil {
			return nil, err
		}
		varian[id] = append(varian[id], v)
	}
	for i := range out {
		out[i].Varian = varian[out[i].ProdukID]
	}
	return out, vrows.Err()
}
