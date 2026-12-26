package queries

// Handwritten queries for imported broadcast contact lists.

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
)

var ErrBroadcastKontakNotFound = errors.New("daftar kontak tidak ditemukan")

const kontakDaftarSelect = `SELECT d.id, d.nama, (SELECT COUNT(*) FROM broadcast_kontak k WHERE k.daftar_id = d.id), COALESCE(u.name, ''), d.updated_at
	FROM broadcast_kontak_daftar d LEFT JOIN users u ON u.id = d.dibuat_oleh `

// BroadcastKontakDaftarRow is a contact list with its size and maker.
type BroadcastKontakDaftarRow struct {
	ID, Jumlah    int64
	Nama, Pembuat string
	UpdatedAt     time.Time
}

func (q *Queries) ListBroadcastKontakDaftar(ctx context.Context) ([]BroadcastKontakDaftarRow, error) {
	rows, err := q.db.QueryContext(ctx, kontakDaftarSelect+`ORDER BY d.updated_at DESC, d.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BroadcastKontakDaftarRow{}
	for rows.Next() {
		var d BroadcastKontakDaftarRow
		if err := rows.Scan(&d.ID, &d.Nama, &d.Jumlah, &d.Pembuat, &d.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (q *Queries) GetBroadcastKontakDaftar(ctx context.Context, id int64) (BroadcastKontakDaftarRow, error) {
	var d BroadcastKontakDaftarRow
	err := q.db.QueryRowContext(ctx, kontakDaftarSelect+`WHERE d.id = ?`, id).Scan(&d.ID, &d.Nama, &d.Jumlah, &d.Pembuat, &d.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrBroadcastKontakNotFound
	}
	return d, err
}

// AdaNamaBroadcastKontakDaftar ignores letter case.
func (q *Queries) AdaNamaBroadcastKontakDaftar(ctx context.Context, nama string) (bool, error) {
	var ada bool
	err := q.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM broadcast_kontak_daftar WHERE nama = ?)`, nama).Scan(&ada)
	return ada, err
}

func (q *Queries) CreateBroadcastKontakDaftar(ctx context.Context, d BroadcastKontakDaftar) (int64, error) {
	res, err := q.db.ExecContext(ctx, `INSERT INTO broadcast_kontak_daftar (nama, dibuat_oleh, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		d.Nama, d.DibuatOleh, d.CreatedAt, d.UpdatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (q *Queries) TouchBroadcastKontakDaftar(ctx context.Context, id int64, now time.Time) error {
	_, err := q.db.ExecContext(ctx, `UPDATE broadcast_kontak_daftar SET updated_at = ? WHERE id = ?`, now, id)
	return err
}

// UpsertBroadcastKontak adds a contact; for a number already on the list only
// a filled name or program replaces the old one.
func (q *Queries) UpsertBroadcastKontak(ctx context.Context, k BroadcastKontak) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO broadcast_kontak (daftar_id, phone, nama, program, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (daftar_id, phone) DO UPDATE SET
			nama = CASE WHEN excluded.nama != '' THEN excluded.nama ELSE nama END,
			program = CASE WHEN excluded.program != '' THEN excluded.program ELSE program END`,
		k.DaftarID, k.Phone, k.Nama, k.Program, k.CreatedAt)
	return err
}

// cariNamaNomor matches the nama or phone column; both empty = no condition.
func cariNamaNomor(nama, nomor string, args *[]any) string {
	cari := []string{}
	if nama != "" {
		cari = append(cari, `nama LIKE ? ESCAPE '\'`)
		*args = append(*args, "%"+escapeLike(nama)+"%")
	}
	if nomor != "" {
		cari = append(cari, `phone LIKE ?`)
		*args = append(*args, "%"+nomor+"%")
	}
	if len(cari) == 0 {
		return ""
	}
	return ` AND (` + strings.Join(cari, " OR ") + `)`
}

// ListBroadcastKontak searches by name (nama) or number (nomor, digits only);
// both empty = everything.
func (q *Queries) ListBroadcastKontak(ctx context.Context, daftarID int64, nama, nomor string, limit, offset int64) ([]models.BroadcastKontak, int64, error) {
	args := []any{daftarID}
	where := `WHERE daftar_id = ?` + cariNamaNomor(nama, nomor, &args)
	var total int64
	if err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM broadcast_kontak `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT id, phone, nama, program FROM broadcast_kontak `+where+` ORDER BY nama = '', nama COLLATE NOCASE, id LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []models.BroadcastKontak{}
	for rows.Next() {
		var k models.BroadcastKontak
		if err := rows.Scan(&k.ID, &k.Phone, &k.Nama, &k.Program); err != nil {
			return nil, 0, err
		}
		out = append(out, k)
	}
	return out, total, rows.Err()
}

func (q *Queries) DeleteBroadcastKontak(ctx context.Context, daftarID, id int64) (int64, error) {
	res, err := q.db.ExecContext(ctx, `DELETE FROM broadcast_kontak WHERE id = ? AND daftar_id = ?`, id, daftarID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteBroadcastKontakDaftar removes a list and its contacts.
func (q *Queries) DeleteBroadcastKontakDaftar(ctx context.Context, id int64) error {
	if _, err := q.db.ExecContext(ctx, `DELETE FROM broadcast_kontak WHERE daftar_id = ?`, id); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, `DELETE FROM broadcast_kontak_daftar WHERE id = ?`, id)
	return err
}

// DrafPemakaiKontakDaftar returns the titles of drafts that send to a list.
func (q *Queries) DrafPemakaiKontakDaftar(ctx context.Context, id int64) ([]string, error) {
	return q.kolomTeks(ctx, `SELECT judul FROM broadcasts WHERE status = 'draf' AND json_extract(filter, '$.impor.aktif') = 1
		AND EXISTS (SELECT 1 FROM json_each(filter, '$.impor.daftar_ids') WHERE value = ?) ORDER BY id`, id)
}

// BroadcastNomorDikenal returns the raw phones and chat ids of every lead,
// santri, and product buyer.
func (q *Queries) BroadcastNomorDikenal(ctx context.Context) ([]string, error) {
	return q.kolomTeks(ctx, `SELECT phone FROM leads WHERE phone != '' UNION SELECT wa_chat_id FROM leads
		UNION SELECT no_wa FROM santri WHERE no_wa != '' UNION SELECT no_wa FROM product_orders WHERE no_wa != ''`)
}

func (q *Queries) kolomTeks(ctx context.Context, sqlText string, args ...any) ([]string, error) {
	rows, err := q.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// BroadcastKandidatImpor returns the contacts of the given lists.
func (q *Queries) BroadcastKandidatImpor(ctx context.Context, daftarIDs []int64) ([]models.BroadcastKandidat, error) {
	args := []any{}
	where := `WHERE 1 = 1` + inInt("daftar_id", daftarIDs, &args)
	rows, err := q.db.QueryContext(ctx, `SELECT phone, nama, program FROM broadcast_kontak `+where+` ORDER BY daftar_id, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.BroadcastKandidat{}
	for rows.Next() {
		k := models.BroadcastKandidat{Jenis: "impor"}
		if err := rows.Scan(&k.Phone, &k.Nama, &k.Program); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
