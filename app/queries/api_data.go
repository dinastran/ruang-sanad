package queries

// Handwritten queries behind /api/v1. Unlike the rest of this package the
// table and column names are arguments. They always come from the catalogue in
// package services (services.APIKatalog), never from a request; only values are
// taken from requests, and those are bound as parameters.
import (
	"context"
	"fmt"
	"strings"
	"time"
)

// APIKolomSkema is one column as the database declares it.
type APIKolomSkema struct {
	Nama  string
	Tipe  string // INTEGER, TEXT, REAL, DATE, DATETIME, ...
	Kunci int    // position in the primary key, 0 = not part of it
	Rujuk string // "santri.id" when the column is a foreign key
}

// APISkema returns the columns of every table, in declaration order.
func (q *Queries) APISkema(ctx context.Context) (map[string][]APIKolomSkema, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT m.name, p.name, UPPER(p.type), p.pk,
	 COALESCE((SELECT f."table" || '.' || COALESCE(f."to", 'id') FROM pragma_foreign_key_list(m.name) f WHERE f."from" = p.name LIMIT 1), '')
	 FROM sqlite_master m JOIN pragma_table_info(m.name) p
	 WHERE m.type = 'table' AND m.name NOT LIKE 'sqlite_%' ORDER BY m.name, p.cid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]APIKolomSkema{}
	for rows.Next() {
		var tabel string
		var k APIKolomSkema
		if err := rows.Scan(&tabel, &k.Nama, &k.Tipe, &k.Kunci, &k.Rujuk); err != nil {
			return nil, err
		}
		out[tabel] = append(out[tabel], k)
	}
	return out, rows.Err()
}

// APISaring is one condition. Ekspresi is built from a catalogue column.
type APISaring struct {
	Ekspresi string
	Op       string // =, >=, <, <=
	Nilai    any
}

// APIBacaan selects rows of one table in primary key order.
type APIBacaan struct {
	Tabel   string
	Kolom   []string
	Kunci   []string
	Saring  []APISaring
	Setelah []any // primary key values of the last row already read
	Turun   bool  // newest first
	Batas   int
}

func kutipSQL(nama string) string { return `"` + strings.ReplaceAll(nama, `"`, `""`) + `"` }

func kutipSemua(nama []string) string {
	out := make([]string, len(nama))
	for i, n := range nama {
		out[i] = kutipSQL(n)
	}
	return strings.Join(out, ", ")
}

func tandaTanya(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

func (q *Queries) APIBaris(ctx context.Context, b APIBacaan) ([]map[string]any, error) {
	where, args := []string{}, []any{}
	for _, s := range b.Saring {
		where = append(where, s.Ekspresi+" "+s.Op+" ?")
		args = append(args, s.Nilai)
	}
	arah, banding := "ASC", ">"
	if b.Turun {
		arah, banding = "DESC", "<"
	}
	if len(b.Setelah) > 0 {
		where = append(where, fmt.Sprintf("(%s) %s (%s)", kutipSemua(b.Kunci), banding, tandaTanya(len(b.Setelah))))
		args = append(args, b.Setelah...)
	}
	stmt := "SELECT " + kutipSemua(b.Kolom) + " FROM " + kutipSQL(b.Tabel)
	if len(where) > 0 {
		stmt += " WHERE " + strings.Join(where, " AND ")
	}
	urut := make([]string, len(b.Kunci))
	for i, k := range b.Kunci {
		urut[i] = kutipSQL(k) + " " + arah
	}
	stmt += " ORDER BY " + strings.Join(urut, ", ") + " LIMIT ?"
	return q.apiPilih(ctx, stmt, append(args, b.Batas))
}

// APIBarisByKunci reads the rows with the given primary keys, in any order.
func (q *Queries) APIBarisByKunci(ctx context.Context, tabel string, kolom, kunci []string, nilai [][]any) ([]map[string]any, error) {
	if len(nilai) == 0 {
		return nil, nil
	}
	baris := make([]string, len(nilai))
	args := []any{}
	for i, v := range nilai {
		baris[i] = "(" + tandaTanya(len(kunci)) + ")"
		args = append(args, v...)
	}
	return q.apiPilih(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE (%s) IN (VALUES %s)",
		kutipSemua(kolom), kutipSQL(tabel), kutipSemua(kunci), strings.Join(baris, ", ")), args)
}

func (q *Queries) apiPilih(ctx context.Context, stmt string, args []any) ([]map[string]any, error) {
	rows, err := q.db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	kolom, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		nilai := make([]any, len(kolom))
		ptr := make([]any, len(kolom))
		for i := range nilai {
			ptr[i] = &nilai[i]
		}
		if err := rows.Scan(ptr...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(kolom))
		for i, k := range kolom {
			if b, ok := nilai[i].([]byte); ok {
				nilai[i] = string(b)
			}
			row[k] = nilai[i]
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// APIPerubahanBaris is the last change of one row.
type APIPerubahanBaris struct {
	ID       int64
	Sumber   string
	Baris    string
	Aksi     string // dibuat, diubah, dihapus
	DibuatID int64  // change id at which the row was created, 0 = before logging
	Waktu    time.Time
}

// APIPerubahan lists changes after a cursor, oldest first.
func (q *Queries) APIPerubahan(ctx context.Context, sumber []string, setelah int64, batas int) ([]APIPerubahanBaris, error) {
	out := []APIPerubahanBaris{}
	if len(sumber) == 0 {
		return out, nil
	}
	args := []any{setelah}
	for _, s := range sumber {
		args = append(args, s)
	}
	rows, err := q.db.QueryContext(ctx, `SELECT id, sumber, baris, aksi, COALESCE(dibuat_id, 0), created_at FROM api_perubahan
	 WHERE id > ? AND sumber IN (`+tandaTanya(len(sumber))+`) ORDER BY id LIMIT ?`, append(args, batas)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p APIPerubahanBaris
		if err := rows.Scan(&p.ID, &p.Sumber, &p.Baris, &p.Aksi, &p.DibuatID, &p.Waktu); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// APIKursorTerakhir is the id of the newest change.
func (q *Queries) APIKursorTerakhir(ctx context.Context) (int64, error) {
	var id int64
	err := q.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM api_perubahan`).Scan(&id)
	return id, err
}

// PemicuAPI names a table whose changes are logged and its primary key.
type PemicuAPI struct {
	Tabel string
	Kunci []string
}

const pemicuAPIPrefix = "api_ubah_"

// barisPemicu is the row key as services.kunciBaris writes it: the primary key
// values joined with "~".
func barisPemicu(alias string, kunci []string) string {
	bagian := make([]string, len(kunci))
	for i, k := range kunci {
		bagian[i] = "CAST(" + alias + "." + kutipSQL(k) + " AS TEXT)"
	}
	return strings.Join(bagian, " || '~' || ")
}

// sqlPemicuAPI returns the triggers of one table by name. They mention only
// primary key columns: SQLite refuses DROP COLUMN on a column that a trigger
// uses, so anything more would break future migrations.
func sqlPemicuAPI(p PemicuAPI) map[string]string {
	tabel := "'" + strings.ReplaceAll(p.Tabel, "'", "''") + "'"
	baru, lama := barisPemicu("NEW", p.Kunci), barisPemicu("OLD", p.Kunci)
	buat := func(akhiran, saat, isi string) (string, string) {
		nama := pemicuAPIPrefix + p.Tabel + akhiran
		return nama, "CREATE TRIGGER " + kutipSQL(nama) + " AFTER " + saat + " ON " + kutipSQL(p.Tabel) + " BEGIN " + isi + " END"
	}
	out := map[string]string{}
	nama, stmt := buat("_i", "INSERT", fmt.Sprintf(`DELETE FROM api_perubahan WHERE sumber = %[1]s AND baris = %[2]s;
 INSERT INTO api_perubahan (sumber, baris, aksi) VALUES (%[1]s, %[2]s, 'dibuat');`, tabel, baru))
	out[nama] = stmt
	// An update that changes the key itself is a deletion of the old key.
	nama, stmt = buat("_u", "UPDATE", fmt.Sprintf(`DELETE FROM api_perubahan WHERE %[3]s <> %[2]s AND sumber = %[1]s AND baris = %[3]s;
 INSERT INTO api_perubahan (sumber, baris, aksi) SELECT %[1]s, %[3]s, 'dihapus' WHERE %[3]s <> %[2]s;
 INSERT INTO api_perubahan (sumber, baris, aksi, dibuat_id) VALUES (%[1]s, %[2]s, 'diubah',
 (SELECT CASE WHEN aksi = 'dibuat' THEN id ELSE dibuat_id END FROM api_perubahan WHERE sumber = %[1]s AND baris = %[2]s ORDER BY id DESC LIMIT 1));
 DELETE FROM api_perubahan WHERE sumber = %[1]s AND baris = %[2]s
 AND id <> (SELECT MAX(id) FROM api_perubahan WHERE sumber = %[1]s AND baris = %[2]s);`, tabel, baru, lama))
	out[nama] = stmt
	nama, stmt = buat("_d", "DELETE", fmt.Sprintf(`DELETE FROM api_perubahan WHERE sumber = %[1]s AND baris = %[2]s;
 INSERT INTO api_perubahan (sumber, baris, aksi) VALUES (%[1]s, %[2]s, 'dihapus');`, tabel, lama))
	out[nama] = stmt
	return out
}

// PasangPemicuAPI makes the installed change triggers match the list: missing
// or outdated ones are created, others dropped. It reports how many statements
// ran. Nothing is installed without the api_perubahan table, because a trigger
// that writes to a missing table makes every write to its own table fail.
func (q *Querier) PasangPemicuAPI(ctx context.Context, daftar []PemicuAPI) (int, error) {
	tx, err := q.BeginTx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	mau := map[string]string{}
	rows, err := tx.QueryContext(ctx, `SELECT type, name, COALESCE(sql, '') FROM sqlite_master
	 WHERE type = 'table' OR (type = 'trigger' AND name LIKE 'api\_ubah\_%' ESCAPE '\')`)
	if err != nil {
		return 0, err
	}
	tabel, terpasang := map[string]bool{}, map[string]string{}
	for rows.Next() {
		var jenis, nama, stmt string
		if err := rows.Scan(&jenis, &nama, &stmt); err != nil {
			rows.Close()
			return 0, err
		}
		if jenis == "table" {
			tabel[nama] = true
		} else {
			terpasang[nama] = stmt
		}
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if tabel["api_perubahan"] {
		for _, p := range daftar {
			if tabel[p.Tabel] {
				for nama, stmt := range sqlPemicuAPI(p) {
					mau[nama] = stmt
				}
			}
		}
	}
	n := 0
	for nama, stmt := range terpasang {
		if mau[nama] == stmt {
			delete(mau, nama)
			continue
		}
		if _, err := tx.ExecContext(ctx, "DROP TRIGGER "+kutipSQL(nama)); err != nil {
			return 0, err
		}
		n++
	}
	for _, stmt := range mau {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return 0, err
		}
		n++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if !tabel["api_perubahan"] {
		return n, fmt.Errorf("tabel api_perubahan belum ada; jalankan migrasi")
	}
	return n, nil
}
