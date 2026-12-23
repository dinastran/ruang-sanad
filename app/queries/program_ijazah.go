package queries

// Handwritten queries for the certificate (ijazah) data of short-program
// participants who passed. One row per participant order, created when an
// admin marks the participant lulus; the participant fills it in through a
// private link.
import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
)

var ErrProgramIjazahNotFound = errors.New("data ijazah tidak ditemukan")

const programIjazahSelect = `SELECT i.order_id, i.program_id, i.token, i.status, i.nama_lengkap, i.jenis_kelamin, i.nama_ayah, i.nama_arab,
	 i.foto_path, i.alasan_perbaikan, CAST(i.lulus_at AS TEXT), COALESCE(CAST(i.diisi_at AS TEXT), ''), COALESCE(CAST(i.disetujui_at AS TEXT), ''),
	 CAST(i.updated_at AS TEXT), i.sumber
	 FROM program_ijazah i`

func scanProgramIjazah(row interface{ Scan(...any) error }) (models.ProgramIjazah, error) {
	var x models.ProgramIjazah
	err := row.Scan(&x.OrderID, &x.ProgramID, &x.Token, &x.Status, &x.NamaLengkap, &x.JenisKelamin, &x.NamaAyah, &x.NamaArab,
		&x.FotoPath, &x.AlasanPerbaikan, &x.LulusAt, &x.DiisiAt, &x.DisetujuiAt, &x.UpdatedAt, &x.Sumber)
	return x, err
}

// ListProgramIjazah maps order id → certificate row for one program.
func (q *Queries) ListProgramIjazah(ctx context.Context, programID int64) (map[int64]models.ProgramIjazah, error) {
	rows, err := q.db.QueryContext(ctx, programIjazahSelect+` WHERE i.program_id = ?`, programID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]models.ProgramIjazah{}
	for rows.Next() {
		x, err := scanProgramIjazah(rows)
		if err != nil {
			return nil, err
		}
		out[x.OrderID] = x
	}
	return out, rows.Err()
}

func (q *Queries) GetProgramIjazah(ctx context.Context, orderID int64) (models.ProgramIjazah, error) {
	x, err := scanProgramIjazah(q.db.QueryRowContext(ctx, programIjazahSelect+` WHERE i.order_id = ?`, orderID))
	if errors.Is(err, sql.ErrNoRows) {
		return x, ErrProgramIjazahNotFound
	}
	return x, err
}

func (q *Queries) GetProgramIjazahByToken(ctx context.Context, token string) (models.ProgramIjazah, error) {
	x, err := scanProgramIjazah(q.db.QueryRowContext(ctx, programIjazahSelect+` WHERE i.token = ?`, token))
	if errors.Is(err, sql.ErrNoRows) {
		return x, ErrProgramIjazahNotFound
	}
	return x, err
}

// InsertProgramIjazah marks an order lulus (sumber 'manual' or 'otomatis').
// Returns false when it already was.
func (q *Queries) InsertProgramIjazah(ctx context.Context, programID, orderID int64, token, sumber string, oleh int64, now time.Time) (bool, error) {
	res, err := q.db.ExecContext(ctx, `INSERT INTO program_ijazah (order_id, program_id, token, status, sumber, lulus_oleh, lulus_at, updated_at)
	 VALUES (?, ?, ?, 'belum_isi', ?, ?, ?, ?) ON CONFLICT(order_id) DO NOTHING`,
		orderID, programID, token, sumber, nullID(oleh), now.UTC(), now.UTC())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DeleteProgramIjazahOtomatis removes an automatic lulus mark that nobody has
// acted on yet (attendance was unchecked again).
func (q *Queries) DeleteProgramIjazahOtomatis(ctx context.Context, orderID int64) (int64, error) {
	res, err := q.db.ExecContext(ctx, `DELETE FROM program_ijazah WHERE order_id = ? AND sumber = 'otomatis' AND status = 'belum_isi'`, orderID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ListProgramIjazahKecuali returns the orders whose lulus mark an admin
// cancelled; they are never marked lulus automatically again.
func (q *Queries) ListProgramIjazahKecuali(ctx context.Context, programID int64) (map[int64]bool, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT order_id FROM program_ijazah_kecuali WHERE program_id = ?`, programID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (q *Queries) InsertProgramIjazahKecuali(ctx context.Context, programID, orderID, oleh int64, now time.Time) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO program_ijazah_kecuali (order_id, program_id, dibatalkan_oleh, dibatalkan_at) VALUES (?, ?, ?, ?)
	 ON CONFLICT(order_id) DO UPDATE SET program_id = excluded.program_id, dibatalkan_oleh = excluded.dibatalkan_oleh, dibatalkan_at = excluded.dibatalkan_at`,
		orderID, programID, nullID(oleh), now.UTC())
	return err
}

func (q *Queries) DeleteProgramIjazahKecuali(ctx context.Context, orderID int64) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM program_ijazah_kecuali WHERE order_id = ?`, orderID)
	return err
}

// DeleteProgramIjazah cancels a lulus mark, unless the data is approved.
func (q *Queries) DeleteProgramIjazah(ctx context.Context, orderID int64) (int64, error) {
	res, err := q.db.ExecContext(ctx, `DELETE FROM program_ijazah WHERE order_id = ? AND status <> 'disetujui'`, orderID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SubmitProgramIjazah stores the participant's data (status sudah_isi),
// unless it is approved (locked).
func (q *Queries) SubmitProgramIjazah(ctx context.Context, orderID int64, d models.ProgramIjazahData, fotoPath string, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE program_ijazah SET status = 'sudah_isi', nama_lengkap = ?, jenis_kelamin = ?, nama_ayah = ?, nama_arab = ?,
	   foto_path = ?, diisi_at = ?, updated_at = ?
	 WHERE order_id = ? AND status <> 'disetujui'`,
		d.NamaLengkap, d.JenisKelamin, d.NamaAyah, d.NamaArab, fotoPath, now.UTC(), now.UTC(), orderID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetujuiProgramIjazah approves (locks) filled-in data that has a photo.
func (q *Queries) SetujuiProgramIjazah(ctx context.Context, orderID, oleh int64, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE program_ijazah SET status = 'disetujui', alasan_perbaikan = '', disetujui_oleh = ?, disetujui_at = ?, updated_at = ?
	 WHERE order_id = ? AND status = 'sudah_isi' AND foto_path <> ''`, nullID(oleh), now.UTC(), now.UTC(), orderID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PerbaikanProgramIjazah sends filled-in or approved data back to the
// participant with a reason (and unlocks it).
func (q *Queries) PerbaikanProgramIjazah(ctx context.Context, orderID int64, alasan string, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE program_ijazah SET status = 'perlu_perbaikan', alasan_perbaikan = ?, disetujui_oleh = NULL, disetujui_at = NULL, updated_at = ?
	 WHERE order_id = ? AND status IN ('sudah_isi', 'disetujui')`, alasan, now.UTC(), orderID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ProgramIjazahPeserta is what the private form shows about its participant.
type ProgramIjazahPeserta struct {
	Nama        string
	NoWA        string
	OrderNo     string
	OrderAktif  bool
	ProgramNama string
	ProdukID    int64
	BatchID     int64 // product batch of the order (0 = none)
	BatchNama   string
	// JenisKelamin recorded by staff: the class assignment, else the lead.
	JenisKelamin string
}

func (q *Queries) GetProgramIjazahPeserta(ctx context.Context, programID, orderID int64) (ProgramIjazahPeserta, error) {
	var p ProgramIjazahPeserta
	var aktif int64
	err := q.db.QueryRowContext(ctx, `SELECT o.nama_pembeli, o.no_wa, COALESCE(o.order_no, ''), CASE WHEN o.status = 'aktif' THEN 1 ELSE 0 END,
	   lp.nama, COALESCE(lp.produk_id, 0),
	   COALESCE((SELECT it.produk_batch_id FROM product_order_items it
	      WHERE it.order_id = o.id AND it.produk_id = lp.produk_id ORDER BY it.id LIMIT 1), 0),
	   COALESCE((SELECT b.nama FROM product_order_items it JOIN produk_batch b ON b.id = it.produk_batch_id
	      WHERE it.order_id = o.id AND it.produk_id = lp.produk_id ORDER BY it.id LIMIT 1), ''),
	   COALESCE(NULLIF((SELECT k.jenis_kelamin FROM program_peserta_kelas k WHERE k.program_id = lp.id AND k.order_id = o.id), ''),
	            NULLIF(l.jenis_kelamin, ''), '')
	 FROM product_orders o JOIN lead_programs lp ON lp.id = ?
	 LEFT JOIN leads l ON l.id = o.lead_id
	 WHERE o.id = ?`, programID, orderID).
		Scan(&p.Nama, &p.NoWA, &p.OrderNo, &aktif, &p.ProgramNama, &p.ProdukID, &p.BatchID, &p.BatchNama, &p.JenisKelamin)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrProgramIjazahNotFound
	}
	p.OrderAktif = aktif == 1
	if p.JenisKelamin != "L" && p.JenisKelamin != "P" {
		p.JenisKelamin = ""
	}
	return p, err
}

// --- Teachers printed on the certificates ---------------------------------------

const programIjazahGuruSelect = `SELECT program_id, produk_batch_id, jenis, nama, nama_arab, foto_path, ttd_path, tanggal, nama_syaikh, foto_syaikh_path, CAST(updated_at AS TEXT)
	 FROM program_ijazah_guru`

// ListProgramIjazahGuru returns every batch's teachers of one program, most
// recently changed first.
func (q *Queries) ListProgramIjazahGuru(ctx context.Context, programID int64) ([]models.ProgramIjazahGuru, error) {
	rows, err := q.db.QueryContext(ctx, programIjazahGuruSelect+` WHERE program_id = ? ORDER BY updated_at DESC, produk_batch_id DESC`, programID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ProgramIjazahGuru{}
	for rows.Next() {
		var g models.ProgramIjazahGuru
		if err := rows.Scan(&g.ProgramID, &g.BatchID, &g.Jenis, &g.Nama, &g.NamaArab, &g.FotoPath, &g.TTDPath, &g.Tanggal, &g.NamaSyaikh, &g.FotoSyaikhPath, &g.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (q *Queries) UpsertProgramIjazahGuru(ctx context.Context, g models.ProgramIjazahGuru, oleh int64, now time.Time) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO program_ijazah_guru (program_id, produk_batch_id, jenis, nama, nama_arab, foto_path, ttd_path, tanggal, nama_syaikh, foto_syaikh_path, diubah_oleh, updated_at)
	 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	 ON CONFLICT(program_id, produk_batch_id, jenis) DO UPDATE SET nama = excluded.nama, nama_arab = excluded.nama_arab, foto_path = excluded.foto_path,
	   ttd_path = excluded.ttd_path, tanggal = excluded.tanggal, nama_syaikh = excluded.nama_syaikh,
	   foto_syaikh_path = excluded.foto_syaikh_path, diubah_oleh = excluded.diubah_oleh, updated_at = excluded.updated_at`,
		g.ProgramID, g.BatchID, g.Jenis, g.Nama, g.NamaArab, g.FotoPath, g.TTDPath, g.Tanggal, g.NamaSyaikh, g.FotoSyaikhPath, nullID(oleh), now.UTC())
	return err
}
