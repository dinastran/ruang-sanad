package services

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

// insertBatchOrder records an active participant order in one product batch.
func insertBatchOrder(t *testing.T, db *sql.DB, produkID, batchID int64, nama, noWA string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO product_orders (tanggal, nama_pembeli, no_wa, sumber) VALUES ('2026-11-20', ?, ?, 'whatsapp')`, nama, noWA)
	require.NoError(t, err)
	id, _ := res.LastInsertId()
	var batch any
	if batchID > 0 {
		batch = batchID
	}
	_, err = db.Exec(`INSERT INTO product_order_items (order_id, produk_id, produk_batch_id, qty) VALUES (?, ?, ?, 1)`, id, produkID, batch)
	require.NoError(t, err)
	return id
}

func insertBatch(t *testing.T, db *sql.DB, produkID int64, nama, mulai string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO produk_batch (produk_id, nama, tanggal_mulai) VALUES (?, ?, ?)`, produkID, nama, mulai)
	require.NoError(t, err)
	id, _ := res.LastInsertId()
	return id
}

func TestProgramSesiDanKehadiranPerBatch(t *testing.T) {
	f := setupSBAF(t)
	ctx := t.Context()
	b1 := insertBatch(t, f.db, f.produkID, "Batch #1", "2026-11-22")
	b2 := insertBatch(t, f.db, f.produkID, "Batch #2", "2026-11-29")
	_, err := f.db.Exec(`UPDATE lead_programs SET produk_batch_id = ? WHERE id = ?`, b2, f.programID)
	require.NoError(t, err)
	orderA := insertBatchOrder(t, f.db, f.produkID, b1, "Ahmad", "081111111111")
	orderB := insertBatchOrder(t, f.db, f.produkID, b2, "Budi", "082222222222")

	// Session numbers are per batch.
	s1, err := f.programs.CreateSesi(f.programID, models.ProgramSesiRequest{BatchID: b1, Ke: 1, Tanggal: "2026-11-22", JamMulai: "19:45"})
	require.NoError(t, err)
	s2, err := f.programs.CreateSesi(f.programID, models.ProgramSesiRequest{BatchID: b2, Ke: 1, Tanggal: "2026-11-29", JamMulai: "19:45"})
	require.NoError(t, err)
	_, err = f.programs.CreateSesi(f.programID, models.ProgramSesiRequest{BatchID: b2, Ke: 1, Tanggal: "2026-12-02"})
	require.ErrorContains(t, err, "sudah ada di batch ini")
	res, err := f.db.Exec(`INSERT INTO produk (nama, kategori, track_stok, is_aktif, minimum_stock, harga) VALUES ('Program lain', 'program', 0, 1, 0, 0)`)
	require.NoError(t, err)
	lain, _ := res.LastInsertId()
	bLain := insertBatch(t, f.db, lain, "Batch X", "2026-11-01")
	_, err = f.programs.CreateSesi(f.programID, models.ProgramSesiRequest{BatchID: bLain, Ke: 2, Tanggal: "2026-12-02"})
	require.ErrorContains(t, err, "batch tidak dikenal")

	// Default tab: the program's registration batch.
	d, err := f.programs.Detail(f.programID)
	require.NoError(t, err)
	require.Equal(t, b2, d.BatchID)
	require.Len(t, d.Batches, 2)
	require.Equal(t, []int64{b1, b2}, []int64{d.Batches[0].ID, d.Batches[1].ID})
	require.EqualValues(t, 1, d.Batches[0].JumlahSesi)
	require.EqualValues(t, 1, d.Batches[0].JumlahPeserta)
	require.Len(t, d.Sesi, 1)
	require.Equal(t, s2, d.Sesi[0].ID)
	require.Len(t, d.Peserta, 1)
	require.Equal(t, orderB, d.Peserta[0].OrderID)

	d, err = f.programs.DetailBatch(f.programID, b1)
	require.NoError(t, err)
	require.Equal(t, b1, d.BatchID)
	require.Len(t, d.Sesi, 1)
	require.Equal(t, s1, d.Sesi[0].ID)
	require.Len(t, d.Peserta, 1)
	require.Equal(t, orderA, d.Peserta[0].OrderID)

	// The attendance link of a Batch #1 session takes Batch #1 numbers only.
	sesi1, err := f.querier.GetProgramSesi(ctx, s1)
	require.NoError(t, err)
	tm, err := time.ParseInLocation("2006-01-02 15:04", "2026-11-22 19:50", ZonaWaktuRiayah)
	require.NoError(t, err)
	f.programs.now = func() time.Time { return tm }
	_, err = f.programs.Hadir(sesi1.Token, "082222222222")
	require.ErrorContains(t, err, "belum terdaftar")
	_, err = f.programs.Hadir(sesi1.Token, "081111111111")
	require.NoError(t, err)

	// Admin correction only within the session's batch.
	_, err = f.programs.SetHadir(s2, orderA, true)
	require.ErrorContains(t, err, "batch sesi ini")
	_, err = f.programs.SetHadir(s2, orderB, true)
	require.NoError(t, err)

	d, err = f.programs.DetailBatch(f.programID, b1)
	require.NoError(t, err)
	require.Equal(t, []int64{s1}, d.Peserta[0].Hadir)

	// Moving a session to another batch: refused once it has attendance.
	err = f.programs.UpdateSesi(s1, models.ProgramSesiRequest{BatchID: b2, Ke: 5, Tanggal: "2026-11-22"})
	require.ErrorContains(t, err, "tidak bisa dipindah")
	s3, err := f.programs.CreateSesi(f.programID, models.ProgramSesiRequest{BatchID: b1, Ke: 2, Tanggal: "2026-12-12"})
	require.NoError(t, err)
	require.NoError(t, f.programs.UpdateSesi(s3, models.ProgramSesiRequest{BatchID: b2, Ke: 2, Tanggal: "2026-12-12"}))
	d, err = f.programs.DetailBatch(f.programID, b2)
	require.NoError(t, err)
	require.Len(t, d.Sesi, 2)

	// Program list counts the registration batch.
	list, err := f.programs.List()
	require.NoError(t, err)
	for _, p := range list {
		if p.ID == f.programID {
			require.EqualValues(t, 2, p.JumlahSesi)
			require.EqualValues(t, 1, p.JumlahPeserta)
		}
	}
}

func TestProgramKelasKuotaPerBatch(t *testing.T) {
	f := setupSBAF(t)
	b1 := insertBatch(t, f.db, f.produkID, "Batch #1", "2026-11-22")
	b2 := insertBatch(t, f.db, f.produkID, "Batch #2", "2026-11-29")
	_, err := f.db.Exec(`UPDATE lead_programs SET produk_batch_id = ?, kapasitas_kelas = 2 WHERE id = ?`, b2, f.programID)
	require.NoError(t, err)
	for _, b := range []int64{b1, b1, b2} {
		o := insertBatchOrder(t, f.db, f.produkID, b, "Peserta", "")
		_, err = f.db.Exec(`INSERT INTO program_peserta_kelas (program_id, order_id, jenis_kelamin, cara, updated_at) VALUES (?, ?, 'L', 'auto', CURRENT_TIMESTAMP)`, f.programID, o)
		require.NoError(t, err)
	}
	// Batch #1 fills Ikhwan 1 (2/2); Batch #2 reuses Ikhwan 1 with its own count.
	d, err := f.programs.DetailBatch(f.programID, b1)
	require.NoError(t, err)
	require.Len(t, d.Kelas, 1)
	require.EqualValues(t, 2, d.Kelas[0].Jumlah)
	d, err = f.programs.DetailBatch(f.programID, b2)
	require.NoError(t, err)
	require.Len(t, d.Kelas, 1)
	require.EqualValues(t, 1, d.Kelas[0].Jumlah)
	require.Equal(t, d.Kelas[0].ID, d.Peserta[0].KelasID)

	// A class used by any batch cannot be deleted.
	_, err = f.programs.DeleteKelas(d.Kelas[0].ID)
	require.ErrorContains(t, err, "semua batch")
}

// TestMigrasiSesiProgramPerBatch checks migration 0188 on data shaped like
// production: sessions of three batches with numbers running across batches.
func TestMigrasiSesiProgramPerBatch(t *testing.T) {
	migrationsPath, err := filepath.Abs(filepath.Join("..", "..", "migrations"))
	require.NoError(t, err)
	t.Chdir(t.TempDir())
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	require.NoError(t, err)
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.UpTo(db, migrationsPath, 187))

	res, err := db.Exec(`INSERT INTO produk (nama, kategori, track_stok, is_aktif, minimum_stock, harga) VALUES ('SBAF', 'program', 0, 1, 0, 49000)`)
	require.NoError(t, err)
	produkID, _ := res.LastInsertId()
	b1 := insertBatch(t, db, produkID, "Batch #1", "2026-11-22")
	b2 := insertBatch(t, db, produkID, "Batch #2", "2026-11-29")
	b3 := insertBatch(t, db, produkID, "Batch #3", "2026-12-13")
	res, err = db.Exec(`INSERT INTO lead_programs (nama, jenis, produk_id, produk_batch_id) VALUES ('SBAF', 'program', ?, ?)`, produkID, b3)
	require.NoError(t, err)
	pid, _ := res.LastInsertId()
	sesi := map[int64]string{1: "2026-11-22", 2: "2026-11-25", 3: "2026-11-28", 4: "2026-11-29", 5: "2026-12-12", 6: "2026-12-02"}
	ids := map[int64]int64{}
	for ke := int64(1); ke <= 6; ke++ {
		r, err := db.Exec(`INSERT INTO program_sesi (program_id, ke, tanggal, jam_mulai, token) VALUES (?, ?, ?, '19:45', ?)`, pid, ke, sesi[ke], "tok"+string(rune('0'+ke)))
		require.NoError(t, err)
		ids[ke], _ = r.LastInsertId()
	}
	orderB1 := insertBatchOrder(t, db, produkID, b1, "A", "0811")
	orderB2 := insertBatchOrder(t, db, produkID, b2, "B", "0822")
	// Attendance decides over the date: a Batch #2 participant checked in on
	// session 3 (dated within Batch #1).
	for _, k := range [][2]int64{{ids[1], orderB1}, {ids[3], orderB2}, {ids[4], orderB2}} {
		_, err = db.Exec(`INSERT INTO program_kehadiran (sesi_id, order_id) VALUES (?, ?)`, k[0], k[1])
		require.NoError(t, err)
	}

	require.NoError(t, goose.UpTo(db, migrationsPath, 188))

	type row struct {
		batch, ke int64
		token     string
	}
	got := map[int64]row{}
	rows, err := db.Query(`SELECT id, produk_batch_id, ke, token FROM program_sesi`)
	require.NoError(t, err)
	for rows.Next() {
		var id int64
		var r row
		require.NoError(t, rows.Scan(&id, &r.batch, &r.ke, &r.token))
		got[id] = r
	}
	require.NoError(t, rows.Close())
	require.Equal(t, row{b1, 1, "tok1"}, got[ids[1]])
	require.Equal(t, row{b1, 2, "tok2"}, got[ids[2]])
	require.Equal(t, row{b2, 1, "tok3"}, got[ids[3]], "attendance puts session 3 in Batch #2")
	require.Equal(t, row{b2, 2, "tok4"}, got[ids[4]])
	require.Equal(t, row{b2, 3, "tok6"}, got[ids[6]])
	require.Equal(t, row{b2, 4, "tok5"}, got[ids[5]], "12 Des is before Batch #3 starts")

	var hadir, fk int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM program_kehadiran`).Scan(&hadir))
	require.Equal(t, 3, hadir)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&fk))
	require.Zero(t, fk)
	var on int
	require.NoError(t, db.QueryRow(`PRAGMA foreign_keys`).Scan(&on))
	require.Equal(t, 1, on)

	// New sessions keep growing ids; deleting a session still cascades.
	r, err := db.Exec(`INSERT INTO program_sesi (program_id, produk_batch_id, ke, tanggal, token) VALUES (?, ?, 1, '2026-12-13', 'tok7')`, pid, b3)
	require.NoError(t, err)
	newID, _ := r.LastInsertId()
	require.Greater(t, newID, ids[6])
	_, err = db.Exec(`DELETE FROM program_sesi WHERE id = ?`, ids[1])
	require.NoError(t, err)
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM program_kehadiran`).Scan(&hadir))
	require.Equal(t, 2, hadir)

	require.NoError(t, goose.DownTo(db, migrationsPath, 187))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM program_kehadiran`).Scan(&hadir))
	require.Equal(t, 2, hadir)
}
