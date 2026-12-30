package queries

// Handwritten queries for API keys, their webhooks, and usage counters.
import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
)

var ErrAPIKunciTidakAda = errors.New("kunci API tidak ditemukan")

func pisahKoma(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' })
}

const apiKunciKolom = `k.id, k.nama, k.prefix, k.kelompok, k.izin, k.berlaku_sampai, k.terakhir_dipakai_at, k.dicabut_at, COALESCE(u.name, ''), k.created_at
 FROM api_kunci k LEFT JOIN users u ON u.id = k.dibuat_oleh`

func scanAPIKunci(scan func(...any) error) (models.APIKunci, error) {
	var k models.APIKunci
	var kelompok, izin string
	var dipakai, dicabut sql.NullTime
	err := scan(&k.ID, &k.Nama, &k.Prefix, &kelompok, &izin, &k.BerlakuSampai, &dipakai, &dicabut, &k.DibuatOleh, &k.CreatedAt)
	k.Kelompok, k.Izin = pisahKoma(kelompok), pisahKoma(izin)
	k.TerakhirDipakaiAt, k.DicabutAt = nullTimePtr(dipakai), nullTimePtr(dicabut)
	return k, err
}

func (q *Queries) CreateAPIKunci(ctx context.Context, k models.APIKunci, hash string, userID int64) (int64, error) {
	var id int64
	err := q.db.QueryRowContext(ctx, `INSERT INTO api_kunci (nama, kunci_hash, prefix, kelompok, izin, berlaku_sampai, dibuat_oleh, created_at)
	 VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, k.Nama, hash, k.Prefix, strings.Join(k.Kelompok, ","), strings.Join(k.Izin, ","),
		k.BerlakuSampai.UTC(), userID, k.CreatedAt.UTC()).Scan(&id)
	return id, err
}

func (q *Queries) ListAPIKunci(ctx context.Context) ([]models.APIKunci, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT `+apiKunciKolom+` ORDER BY k.dicabut_at IS NOT NULL, k.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.APIKunci{}
	for rows.Next() {
		k, err := scanAPIKunci(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (q *Queries) apiKunci(ctx context.Context, where string, arg any) (models.APIKunci, error) {
	k, err := scanAPIKunci(q.db.QueryRowContext(ctx, `SELECT `+apiKunciKolom+` WHERE `+where, arg).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return k, ErrAPIKunciTidakAda
	}
	return k, err
}

func (q *Queries) GetAPIKunci(ctx context.Context, id int64) (models.APIKunci, error) {
	return q.apiKunci(ctx, `k.id = ?`, id)
}

func (q *Queries) GetAPIKunciByHash(ctx context.Context, hash string) (models.APIKunci, error) {
	return q.apiKunci(ctx, `k.kunci_hash = ?`, hash)
}

func (q *Queries) apiUbah(ctx context.Context, stmt string, args ...any) (bool, error) {
	res, err := q.db.ExecContext(ctx, stmt, args...)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (q *Queries) SetAPIKunciIzin(ctx context.Context, id int64, kelompok, izin []string) (bool, error) {
	return q.apiUbah(ctx, `UPDATE api_kunci SET kelompok = ?, izin = ? WHERE id = ? AND dicabut_at IS NULL`, strings.Join(kelompok, ","), strings.Join(izin, ","), id)
}

func (q *Queries) CabutAPIKunci(ctx context.Context, id int64, at time.Time) (bool, error) {
	return q.apiUbah(ctx, `UPDATE api_kunci SET dicabut_at = ? WHERE id = ? AND dicabut_at IS NULL`, at.UTC(), id)
}

func (q *Queries) SentuhAPIKunci(ctx context.Context, id int64, at time.Time) error {
	_, err := q.db.ExecContext(ctx, `UPDATE api_kunci SET terakhir_dipakai_at = ? WHERE id = ?`, at.UTC(), id)
	return err
}

func (q *Queries) CatatAPIPemakaian(ctx context.Context, kunciID int64, tanggal, sumber string, baris, gagal int, at time.Time) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO api_pemakaian (kunci_id, tanggal, sumber, permintaan, baris, gagal, terakhir_at) VALUES (?, ?, ?, 1, ?, ?, ?)
	 ON CONFLICT(kunci_id, tanggal, sumber) DO UPDATE SET permintaan = permintaan + 1, baris = baris + excluded.baris, gagal = gagal + excluded.gagal, terakhir_at = excluded.terakhir_at`,
		kunciID, tanggal, sumber, baris, gagal, at.UTC())
	return err
}

// ListAPIPemakaian sums usage per key and source since a date (YYYY-MM-DD).
func (q *Queries) ListAPIPemakaian(ctx context.Context, sejak string) ([]models.APIPemakaian, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT p.kunci_id, p.sumber, t.permintaan, t.baris, t.gagal, p.terakhir_at
	 FROM api_pemakaian p JOIN (
	   SELECT kunci_id, sumber, MAX(tanggal) AS tanggal, SUM(permintaan) AS permintaan, SUM(baris) AS baris, SUM(gagal) AS gagal
	   FROM api_pemakaian WHERE tanggal >= ? GROUP BY kunci_id, sumber
	 ) t ON t.kunci_id = p.kunci_id AND t.sumber = p.sumber AND t.tanggal = p.tanggal
	 ORDER BY t.baris DESC, p.sumber`, sejak)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.APIPemakaian{}
	for rows.Next() {
		var p models.APIPemakaian
		if err := rows.Scan(&p.KunciID, &p.Sumber, &p.Permintaan, &p.Baris, &p.Gagal, &p.TerakhirAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (q *Queries) HapusAPIPemakaianLama(ctx context.Context, sebelum string) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM api_pemakaian WHERE tanggal < ?`, sebelum)
	return err
}

const apiWebhookKolom = `id, kunci_id, nama, url, garam, sumber, sertakan_data, is_aktif, kursor, gagal_beruntun, coba_lagi_at, galat_terakhir, berhasil_at, created_at FROM api_webhook`

func scanAPIWebhook(scan func(...any) error) (models.APIWebhook, error) {
	var w models.APIWebhook
	var sumber string
	var coba, berhasil sql.NullTime
	err := scan(&w.ID, &w.KunciID, &w.Nama, &w.URL, &w.Garam, &sumber, &w.SertakanData, &w.Aktif, &w.Kursor, &w.GagalBeruntun, &coba, &w.GalatTerakhir, &berhasil, &w.CreatedAt)
	w.Sumber = pisahKoma(sumber)
	w.CobaLagiAt, w.BerhasilAt = nullTimePtr(coba), nullTimePtr(berhasil)
	return w, err
}

func (q *Queries) CreateAPIWebhook(ctx context.Context, w models.APIWebhook) (int64, error) {
	var id int64
	err := q.db.QueryRowContext(ctx, `INSERT INTO api_webhook (kunci_id, nama, url, garam, sumber, sertakan_data, kursor, created_at)
	 VALUES (?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(id), 0) FROM api_perubahan), ?) RETURNING id`,
		w.KunciID, w.Nama, w.URL, w.Garam, strings.Join(w.Sumber, ","), boolInt(w.SertakanData), w.CreatedAt.UTC()).Scan(&id)
	return id, err
}

func (q *Queries) ListAPIWebhook(ctx context.Context) ([]models.APIWebhook, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT `+apiWebhookKolom+` ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.APIWebhook{}
	for rows.Next() {
		w, err := scanAPIWebhook(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (q *Queries) GetAPIWebhook(ctx context.Context, id int64) (models.APIWebhook, error) {
	return scanAPIWebhook(q.db.QueryRowContext(ctx, `SELECT `+apiWebhookKolom+` WHERE id = ?`, id).Scan)
}

// SetAPIWebhookAktif also clears the failure count, so a webhook that is
// switched on again is tried at once.
func (q *Queries) SetAPIWebhookAktif(ctx context.Context, id int64, aktif bool) (bool, error) {
	return q.apiUbah(ctx, `UPDATE api_webhook SET is_aktif = ?, gagal_beruntun = 0, coba_lagi_at = NULL WHERE id = ?`, boolInt(aktif), id)
}

func (q *Queries) HapusAPIWebhook(ctx context.Context, id int64) (bool, error) {
	return q.apiUbah(ctx, `DELETE FROM api_webhook WHERE id = ?`, id)
}

// MajukanAPIWebhook moves the cursor after a delivery. A zero berhasil only
// skips changes that are not for this webhook.
func (q *Queries) MajukanAPIWebhook(ctx context.Context, id, kursor int64, berhasil time.Time) error {
	if berhasil.IsZero() {
		_, err := q.db.ExecContext(ctx, `UPDATE api_webhook SET kursor = ? WHERE id = ?`, kursor, id)
		return err
	}
	_, err := q.db.ExecContext(ctx, `UPDATE api_webhook SET kursor = ?, berhasil_at = ?, gagal_beruntun = 0, coba_lagi_at = NULL, galat_terakhir = '' WHERE id = ?`, kursor, berhasil.UTC(), id)
	return err
}

func (q *Queries) GagalAPIWebhook(ctx context.Context, id int64, galat string, cobaLagi time.Time, matikan bool) error {
	_, err := q.db.ExecContext(ctx, `UPDATE api_webhook SET gagal_beruntun = gagal_beruntun + 1, galat_terakhir = ?, coba_lagi_at = ?, is_aktif = CASE WHEN ? THEN 0 ELSE is_aktif END WHERE id = ?`,
		galat, cobaLagi.UTC(), boolInt(matikan), id)
	return err
}

// NotifikasiSuperAdmin puts one in-app notification in every super admin's
// list. The same kind, reference and day is sent once.
func (q *Queries) NotifikasiSuperAdmin(ctx context.Context, kind, judul, pesan, url, refType string, refID int64, at time.Time) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO notifications (user_id, type, title, message, action_url, reference_type, reference_id, created_at)
	 SELECT u.id, ?, ?, ?, ?, ?, ?, ? FROM users u WHERE u.role = 'super_admin'
	 AND NOT EXISTS (SELECT 1 FROM notifications n WHERE n.user_id = u.id AND n.type = ? AND n.reference_id = ? AND n.created_at >= ?)`,
		kind, judul, pesan, url, refType, refID, at.UTC(), kind, refID, at.UTC().Add(-24*time.Hour))
	return err
}
