package services

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// Off santri: the off date comes from the latest status log into the current
// status (UTC timestamp shown as a WIB date); undated ones only in "all".
func setupSantriOff(t *testing.T) *SantriAnalyticsService {
	t.Helper()
	svc, _ := setupSantriOffDB(t)
	return svc
}

func setupSantriOffDB(t *testing.T) (*SantriAnalyticsService, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	for _, st := range []string{
		`INSERT INTO guru (id, nama, is_aktif) VALUES (1, 'Ustadzah Hana', 1)`,
		`INSERT INTO kelas (id, kunci_kelas, angkatan, tipe, jenis_kelamin, level, frekuensi, nama_kelas, guru_id, kapasitas, is_aktif) VALUES (1, 'A', '41', 'Reguler', 'P', 'II', '2x/pekan', 'Kelas Hana', 1, 10, 1)`,
		`INSERT INTO santri (id, nama, status, status_alasan, tanggal_daftar, kelas_id, angkatan) VALUES
			(1, 'Aktif', 'aktif', '', '2026-11-26', 1, '41'),
			(2, 'Mundur Nov', 'nonaktif', 'Mengundurkan diri', '2026-10-01', 1, '41'),
			(3, 'Mundur Okt', 'nonaktif', 'mengundurkan diri', '2026-08-01', NULL, '41'),
			(4, 'Cuti', 'cuti', 'Sakit', '2026-09-01', 1, '41'),
			(5, 'Lama', 'tidak_lanjut', 'Pindah', '2025-01-01', NULL, '40')`,
		// 2026-11-27 20:00 UTC = 28 Nov WIB.
		`INSERT INTO santri_status_log (santri_id, kelas_id, status_lama, status_baru, created_at) VALUES
			(2, 1, 'aktif', 'nonaktif', '2026-11-27 20:00:00'),
			(3, 1, 'aktif', 'cuti', '2026-09-01 03:00:00'),
			(3, 1, 'cuti', 'nonaktif', '2026-10-15 03:00:00'),
			(4, 1, 'aktif', 'cuti', '2026-11-25 03:00:00')`,
	} {
		_, err := db.Exec(st)
		require.NoError(t, err, st)
	}
	svc := NewSantriAnalyticsService(queries.NewQuerier(db))
	svc.now = func() time.Time { return time.Date(2026, 11, 30, 5, 0, 0, 0, time.UTC) }
	return svc, db
}

func TestSantriOffListAndMonths(t *testing.T) {
	svc := setupSantriOff(t)

	all, err := svc.Get(models.SantriAnalyticsFilters{Periode: "all"})
	require.NoError(t, err)
	require.EqualValues(t, 4, all.Off.Counts.Total)
	require.EqualValues(t, 1, all.Off.Counts.TanpaTanggal, "santri 5 has no status log")
	require.EqualValues(t, 4, all.Off.RowTotal)
	require.Equal(t, "Mundur Nov", all.Off.Rows[0].Nama)
	require.Equal(t, "2026-11-28", all.Off.Rows[0].TanggalOff, "UTC log time shown as WIB date")
	require.Equal(t, "Kelas Hana", all.Off.Rows[0].Kelas)
	require.Equal(t, "Ustadzah Hana", all.Off.Rows[0].Guru)
	require.Equal(t, "", all.Off.Rows[3].TanggalOff, "undated last")
	// Off date is the move into the current status, not the earlier cuti.
	var okt models.SantriAnalyticsOffRow
	for _, r := range all.Off.Rows {
		if r.ID == 3 {
			okt = r
		}
	}
	require.Equal(t, "2026-10-15", okt.TanggalOff)
	require.Equal(t, "Kelas Hana", okt.Kelas, "class from the log when the seat was released")

	months := map[string]int64{}
	for _, m := range all.Off.Months {
		months[m.Value] = m.Total
	}
	require.Equal(t, map[string]int64{"2026-11": 2, "2026-10": 1, "tanpa": 1}, months)
	// Reasons group case-insensitively.
	require.Equal(t, "Mengundurkan diri", all.Off.Reasons[0].Label)
	require.EqualValues(t, 2, all.Off.Reasons[0].Total)

	// 7 days (24–30 Nov): only the two November ones; undated are excluded.
	week, err := svc.Get(models.SantriAnalyticsFilters{Periode: "7d"})
	require.NoError(t, err)
	require.Equal(t, "2026-11-24", week.Period.From)
	require.Equal(t, "day", week.Period.Bucket)
	require.Len(t, week.Flow, 7)
	require.EqualValues(t, 2, week.Off.Counts.Total)
	require.EqualValues(t, 1, week.FlowSummary.Nonaktif)
	require.EqualValues(t, 1, week.FlowSummary.Cuti)
	require.EqualValues(t, 1, week.FlowSummary.Masuk)
	require.NotNil(t, week.FlowPrev)

	// List filters: status and month.
	nov, err := svc.Get(models.SantriAnalyticsFilters{Periode: "all", OffStatus: "nonaktif", OffBulan: "2026-10"})
	require.NoError(t, err)
	require.EqualValues(t, 1, nov.Off.RowTotal)
	require.Equal(t, "Mundur Okt", nov.Off.Rows[0].Nama)
	undated, err := svc.Get(models.SantriAnalyticsFilters{Periode: "all", OffBulan: "tanpa"})
	require.NoError(t, err)
	require.EqualValues(t, 1, undated.Off.RowTotal)
	require.Equal(t, "Lama", undated.Off.Rows[0].Nama)

	month, err := svc.Get(models.SantriAnalyticsFilters{Periode: "month", Bulan: "2026-10"})
	require.NoError(t, err)
	require.Equal(t, "Oktober 2026", month.Period.Label)
	require.EqualValues(t, 1, month.Off.Counts.Total)
	require.Equal(t, "2026-09-01", month.Period.PrevFrom)
	require.Equal(t, "2026-09-30", month.Period.PrevTo)
}

func TestResolveSantriPeriod(t *testing.T) {
	now := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC) // 1 Dec 01:00 WIB
	for _, tt := range []struct{ key, from, to, bucket string }{
		{"today", "2026-12-01", "2026-12-01", "day"},
		{"yesterday", "2026-11-30", "2026-11-30", "day"},
		{"14d", "2026-11-18", "2026-12-01", "day"},
		{"this_month", "2026-12-01", "2026-12-01", "day"},
	} {
		p, err := resolveSantriPeriod(models.SantriAnalyticsFilters{Periode: tt.key}, now)
		require.NoError(t, err, tt.key)
		require.Equal(t, tt.from, p.From, tt.key)
		require.Equal(t, tt.to, p.To, tt.key)
		require.Equal(t, tt.bucket, p.Bucket, tt.key)
	}
	p, err := resolveSantriPeriod(models.SantriAnalyticsFilters{Periode: "custom", DateFrom: "2026-01-01", DateTo: "2026-06-30"}, now)
	require.NoError(t, err)
	require.Equal(t, "month", p.Bucket)
	_, err = resolveSantriPeriod(models.SantriAnalyticsFilters{Periode: "custom", DateFrom: "2026-06-01", DateTo: "2026-01-01"}, now)
	require.Error(t, err)
	_, err = resolveSantriPeriod(models.SantriAnalyticsFilters{Periode: "kemarin-lusa"}, now)
	require.Error(t, err)
	def, err := resolveSantriPeriod(models.SantriAnalyticsFilters{}, now)
	require.NoError(t, err)
	require.Equal(t, "30d", def.Key)
}

// The effective date wins over the input date: a santri entered on 28 Nov
// but nonaktif since 20 Oct counts in October.
func TestSantriOffMemakaiTanggalEfektif(t *testing.T) {
	svc, db := setupSantriOffDB(t)
	_, err := db.Exec(`UPDATE santri_status_log SET tanggal_efektif = '2026-10-20' WHERE santri_id = 2`)
	require.NoError(t, err)

	all, err := svc.Get(models.SantriAnalyticsFilters{Periode: "all", OffStatus: "nonaktif", OffBulan: "2026-10"})
	require.NoError(t, err)
	require.EqualValues(t, 2, all.Off.RowTotal)
	require.Equal(t, "Mundur Nov", all.Off.Rows[0].Nama)
	require.Equal(t, "2026-10-20", all.Off.Rows[0].TanggalOff)

	week, err := svc.Get(models.SantriAnalyticsFilters{Periode: "7d"})
	require.NoError(t, err)
	require.EqualValues(t, 0, week.FlowSummary.Nonaktif)
}
