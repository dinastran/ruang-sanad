package services

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

var folderMigrasi = filepath.Join("..", "..", "migrations")

func apiDBKosong(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`PRAGMA foreign_keys = ON`)
	require.NoError(t, err)
	require.NoError(t, goose.SetDialect("sqlite"))
	goose.SetLogger(goose.NopLogger())
	return db
}

type apiUji struct {
	db   *sql.DB
	q    *queries.Querier
	data *APIDataService
}

func newAPIUji(t *testing.T) *apiUji {
	t.Helper()
	db := apiDBKosong(t)
	require.NoError(t, goose.Up(db, folderMigrasi))
	q := queries.NewQuerier(db)
	uang, riayah := NewKeuanganDashboardService(q, NewUjrohService(q)), NewRiayahSantriService(q)
	agent := NewAIAgentService(q, NewOverviewService(q, uang, riayah), uang, riayah, NewTSIService(q), NewSantriService(q, NewKelasEngineService(q)), nil, nil, nil)
	agent.SetLayananFitur(AILayananFitur{Affiliate: NewAffiliateService(q, nil, nil)})
	u := &apiUji{db: db, q: q, data: NewAPIDataService(q, agent)}
	require.NoError(t, u.data.Siapkan(t.Context()))
	return u
}

func (u *apiUji) exec(t *testing.T, stmt string, args ...any) {
	t.Helper()
	_, err := u.db.Exec(stmt, args...)
	require.NoError(t, err, stmt)
}

func semuaKode(p []APIPilihan) []string {
	out := []string{}
	for _, x := range p {
		out = append(out, x.Kode)
	}
	return out
}

// kunciUji has every group and the given sensitive permissions.
func kunciUji(izin ...string) models.APIKunci {
	return models.APIKunci{ID: 1, Nama: "uji", Kelompok: semuaKode(APIKelompokSemua), Izin: izin}
}

// Every table and column must have a decision: exported or closed with a
// reason. If this fails after a migration, edit api_katalog.go (AGENTS.md,
// "API Integrasi"). Until then the new data simply stays inside.
func TestAPIKatalogCocokDenganDatabase(t *testing.T) {
	db := apiDBKosong(t)
	require.NoError(t, goose.Up(db, folderMigrasi))
	skema, err := queries.NewQuerier(db).APISkema(t.Context())
	require.NoError(t, err)
	require.Greater(t, len(skema), 100)

	kelompok := append(semuaKode(APIKelompokSemua), APIKelompokDasar)
	izin := append(semuaKode(APIIzinSemua), "")
	terdaftar := map[string]bool{}
	for _, s := range APIKatalog {
		require.False(t, terdaftar[s.Nama], "%s terdaftar dua kali", s.Nama)
		terdaftar[s.Nama] = true
		require.NotContains(t, APITabelTutup, s.Nama)
		require.Contains(t, kelompok, s.Kelompok, s.Nama)
		require.NotEmpty(t, s.Ket, s.Nama)
		kolomDB := []string{}
		for _, c := range skema[s.Nama] {
			kolomDB = append(kolomDB, c.Nama)
		}
		require.NotEmpty(t, kolomDB, "tabel %s di APIKatalog tidak ada di database", s.Nama)
		diputuskan := []string{}
		for _, c := range s.kolom() {
			require.Contains(t, izin, c.Izin, "%s.%s", s.Nama, c.Nama)
			require.NotContains(t, []string{"batas", "setelah", "urut", "kolom", "_id"}, c.Nama, "nama kolom bentrok dengan parameter API")
			diputuskan = append(diputuskan, c.Nama)
		}
		for nama, alasan := range s.Tutup {
			require.NotEmpty(t, alasan)
			diputuskan = append(diputuskan, nama)
		}
		require.ElementsMatch(t, kolomDB, diputuskan,
			"kolom tabel %s belum cocok dengan app/services/api_katalog.go: tulis di Kolom (boleh keluar) atau Tutup (beserta alasan)", s.Nama)
		for _, c := range skema[s.Nama] {
			if c.Kunci > 0 {
				require.NotContains(t, s.Tutup, c.Nama, "kunci utama %s.%s selalu keluar sebagai _id", s.Nama, c.Nama)
			}
		}
	}
	for nama := range skema {
		require.True(t, terdaftar[nama] || APITabelTutup[nama] != "",
			"tabel %s belum diputuskan: tulis di APIKatalog (boleh keluar) atau APITabelTutup (beserta alasan) di app/services/api_katalog.go", nama)
	}
	for nama := range APITabelTutup {
		require.Contains(t, skema, nama)
	}
}

// Column names that look secret or personal must be closed or need a
// permission. This catches a wrong decision, not a missing one.
func TestAPIKatalogTidakMembukaKolomRahasia(t *testing.T) {
	rahasia := []string{"password", "token", "hash", "secret", "link_zoom", "zoom_url", "raw_webhook", "path", "google_id"}
	pribadi := []string{"no_wa", "phone", "email", "domisili", "rekening", "chat_id"}
	bukan := []string{"ai_token_id", "bank_rekening"}
	for _, s := range APIKatalog {
		for _, c := range s.kolom() {
			for _, r := range rahasia {
				if strings.Contains(c.Nama, r) && !slices.Contains(bukan, c.Nama) {
					t.Errorf("%s.%s tampak rahasia tetapi keluar lewat API", s.Nama, c.Nama)
				}
			}
			for _, r := range pribadi {
				if strings.Contains(c.Nama, r) && c.Izin == "" {
					t.Errorf("%s.%s tampak pribadi tetapi tidak butuh izin", s.Nama, c.Nama)
				}
			}
		}
	}
}

func TestAPILaporanMemakaiToolBacaYangAda(t *testing.T) {
	baca := map[string]bool{}
	for _, x := range AISemuaTool() {
		baca[x.Name] = !x.Write
	}
	for _, l := range APILaporanSemua {
		require.True(t, baca[l.Tool], l.Tool)
		require.NotEmpty(t, l.Kelompok, l.Tool)
		_, err := apiPilih(APIKelompokSemua, l.Kelompok)
		require.NoError(t, err)
		require.NotEqual(t, "monitoring_kelas", l.Tool, "membuat jadwal rutin; GET tidak boleh menulis")
	}
}

func seedAPISantri(t *testing.T, u *apiUji) {
	t.Helper()
	u.exec(t, `INSERT INTO santri (id, nama, jenis_kelamin, status, no_wa, email, domisili, nominal, tanggal_daftar, keterangan_tidak_lanjut, created_at) VALUES
	 (1,'Aisyah','P','aktif','6281234567890','a@contoh.id','Bandung',200000,'2026-12-01','','2026-12-01 01:00:00'),
	 (2,'Bilal','L','cuti','6281234567891','b@contoh.id','Bogor',200000,'2026-12-10','hubungi 0812-3456-7899 atau wa.me/6281299','2026-12-09 18:00:00'),
	 (3,'Citra','P','aktif','6281234567892','c@contoh.id','Depok',250000,'2026-12-20','','2026-12-20 01:00:00')`)
}

func TestAPIBarisHalamanDanSaringan(t *testing.T) {
	u := newAPIUji(t)
	seedAPISantri(t, u)
	ctx, k := t.Context(), kunciUji()
	baca := func(p map[string]string) *APIHalaman {
		t.Helper()
		h, err := u.data.Baris(ctx, k, "santri", p)
		require.NoError(t, err)
		return h
	}
	ids := func(h *APIHalaman) (out []string) {
		for _, r := range h.Data {
			out = append(out, r["_id"].(string))
		}
		return
	}

	h := baca(map[string]string{"batas": "2"})
	require.Equal(t, []string{"1", "2"}, ids(h))
	require.Equal(t, "2", *h.SetelahBerikutnya)
	require.Positive(t, h.KursorPerubahan)
	h = baca(map[string]string{"batas": "2", "setelah": "2"})
	require.Equal(t, []string{"3"}, ids(h))
	require.Nil(t, h.SetelahBerikutnya)
	require.Equal(t, []string{"3", "2"}, ids(baca(map[string]string{"urut": "turun", "batas": "2"})))
	require.Equal(t, []string{"1"}, ids(baca(map[string]string{"urut": "turun", "setelah": "2"})))

	require.Equal(t, []string{"1", "3"}, ids(baca(map[string]string{"status": "aktif"})))
	require.Equal(t, []string{"3"}, ids(baca(map[string]string{"nominal.min": "210000"})))
	require.Equal(t, []string{"1", "2"}, ids(baca(map[string]string{"tanggal_daftar.maks": "2026-12-10"})))
	require.Equal(t, []string{"2"}, ids(baca(map[string]string{"tanggal_daftar": "2026-12-10"})))
	// 9 Dec 18:00 UTC is 10 Dec in WIB.
	require.Equal(t, []string{"2"}, ids(baca(map[string]string{"created_at": "2026-12-10"})))
	require.Equal(t, []string{"1", "2"}, ids(baca(map[string]string{"created_at.maks": "2026-12-10"})))
	require.Equal(t, []string{"2", "3"}, ids(baca(map[string]string{"created_at.min": "2026-12-10T01:00:00+07:00"})))

	row := baca(map[string]string{"batas": "1"}).Data[0]
	require.Equal(t, "2026-12-01", row["tanggal_daftar"])
	require.Equal(t, "2026-12-01T01:00:00Z", row["created_at"])
	require.EqualValues(t, 200000, row["nominal"])
	require.Equal(t, map[string]any{"_id": "1", "nama": "Aisyah"}, baca(map[string]string{"kolom": "nama", "batas": "1"}).Data[0])

	for p, kode := range map[string]string{"statuss=aktif": APIGalatPermintaan, "batas=501": APIGalatPermintaan, "nominal=banyak": APIGalatPermintaan,
		"status.besar=1": APIGalatPermintaan, "tanggal_daftar=kemarin": APIGalatPermintaan, "setelah=x": APIGalatPermintaan, "no_wa=6281234567890": APIGalatIzin,
		"no_wa.min=62812": APIGalatIzin, "kolom=nama,email": APIGalatIzin, "voice_note_url=a": APIGalatPermintaan} {
		nama, v, _ := strings.Cut(p, "=")
		_, err := u.data.Baris(ctx, k, "santri", map[string]string{nama: v})
		var g APIGalat
		require.ErrorAs(t, err, &g, p)
		require.Equal(t, kode, g.Kode, p)
	}
	// Filter names are never SQL.
	_, err := u.data.Baris(ctx, k, "santri", map[string]string{`status" = 'x' OR 1=1 --`: "a"})
	require.Error(t, err)
	require.Empty(t, baca(map[string]string{"status": "' OR 1=1 --"}).Data)
}

func TestAPIIzinPerKunci(t *testing.T) {
	u := newAPIUji(t)
	seedAPISantri(t, u)
	ctx := t.Context()

	tanpa, err := u.data.Satu(ctx, kunciUji(), "santri", "2")
	require.NoError(t, err)
	raw, _ := json.Marshal(tanpa)
	for _, x := range []string{"no_wa", "email", "domisili", "voice_note_url", "6281234567891", "0812-3456-7899", "wa.me", "Bogor"} {
		require.NotContains(t, string(raw), x)
	}
	require.Contains(t, tanpa["keterangan_tidak_lanjut"], "hubungi")

	dengan, err := u.data.Satu(ctx, kunciUji(APIIzinKontak), "santri", "2")
	require.NoError(t, err)
	require.Equal(t, "6281234567891", dengan["no_wa"])
	require.Contains(t, dengan["keterangan_tidak_lanjut"], "0812-3456-7899")
	require.NotContains(t, dengan, "voice_note_url")

	kelasSaja := models.APIKunci{Kelompok: []string{"kelas"}, Izin: semuaKode(APIIzinSemua)}
	var g APIGalat
	_, err = u.data.Baris(ctx, kelasSaja, "santri", nil)
	require.ErrorAs(t, err, &g)
	require.Equal(t, APIGalatIzin, g.Kode)
	_, err = u.data.Baris(ctx, kelasSaja, "level", nil)
	require.NoError(t, err, "referensi terbuka untuk semua kunci")
	_, err = u.data.Baris(ctx, kunciUji(), "sessions", nil)
	require.ErrorAs(t, err, &g)
	require.Equal(t, APIGalatTidakAda, g.Kode)

	// The phone number is the row id here, so the whole source needs the
	// permission, also in the change feed.
	u.exec(t, `INSERT INTO broadcast_optout (phone, sumber) VALUES ('6281234567890', 'manual')`)
	_, err = u.data.Baris(ctx, kunciUji(), "broadcast_optout", nil)
	require.ErrorAs(t, err, &g)
	require.Equal(t, APIGalatIzin, g.Kode)
	ubah, err := u.data.Perubahan(ctx, kunciUji(), nil)
	require.NoError(t, err)
	raw, _ = json.Marshal(ubah)
	require.NotContains(t, string(raw), "6281234567890")
	ubah, err = u.data.Perubahan(ctx, kunciUji(APIIzinKontak), map[string]string{"sumber": "broadcast_optout"})
	require.NoError(t, err)
	require.Len(t, ubah.Data, 1)

	for _, s := range u.data.Sumber(kunciUji()) {
		for _, c := range s.Kolom {
			require.Empty(t, c.Izin, "%s.%s", s.Nama, c.Nama)
		}
	}
}

// Every source must be readable in full, and the row id written by the
// database triggers must be the id the API uses.
func TestAPISemuaSumberTerbaca(t *testing.T) {
	u := newAPIUji(t)
	ctx, k := t.Context(), kunciUji(semuaKode(APIIzinSemua)...)
	require.Len(t, u.data.sumber, len(APIKatalog))
	u.exec(t, `PRAGMA foreign_keys = OFF`)
	u.exec(t, `PRAGMA ignore_check_constraints = ON`)
	skema, err := u.q.APISkema(ctx)
	require.NoError(t, err)
	for _, x := range u.data.sumber {
		kolom, nilai := []string{}, []string{}
		for _, c := range skema[x.Nama] {
			v := "'7'"
			switch apiTipe(c.Tipe) {
			case apiBilangan, apiDesimal:
				v = "7"
			case apiTanggal:
				v = "'2026-12-30'"
			case apiWaktu:
				v = "'2026-12-30 01:02:03'"
			}
			kolom, nilai = append(kolom, `"`+c.Nama+`"`), append(nilai, v)
		}
		u.exec(t, fmt.Sprintf(`DELETE FROM "%s"`, x.Nama))
		var sebelum int64
		require.NoError(t, u.db.QueryRow(`SELECT COALESCE(MAX(id),0) FROM api_perubahan`).Scan(&sebelum))
		u.exec(t, fmt.Sprintf(`INSERT INTO "%s" (%s) VALUES (%s)`, x.Nama, strings.Join(kolom, ","), strings.Join(nilai, ",")))

		hal, err := u.data.Baris(ctx, k, x.Nama, nil)
		require.NoError(t, err, x.Nama)
		require.Len(t, hal.Data, 1, x.Nama)
		require.Len(t, hal.Data[0], len(x.kolom)+1, x.Nama)
		id := hal.Data[0]["_id"].(string)
		satu, err := u.data.Satu(ctx, k, x.Nama, id)
		require.NoError(t, err, x.Nama)
		require.Equal(t, hal.Data[0], satu)
		lanjut, err := u.data.Baris(ctx, k, x.Nama, map[string]string{"setelah": id})
		require.NoError(t, err, x.Nama)
		require.Empty(t, lanjut.Data, x.Nama)
		ubah, err := u.data.Perubahan(ctx, k, map[string]string{"setelah": fmt.Sprint(sebelum), "sumber": x.Nama})
		require.NoError(t, err)
		require.Len(t, ubah.Data, 1, x.Nama)
		require.Equal(t, id, ubah.Data[0].ID, x.Nama)
		require.Equal(t, satu, ubah.Data[0].Data, x.Nama)
	}
}

func TestAPIPerubahanMencatatSekaliPerBaris(t *testing.T) {
	u := newAPIUji(t)
	ctx, k := t.Context(), kunciUji()
	baca := func(setelah int64) *APIDaftarPerubahan {
		t.Helper()
		d, err := u.data.Perubahan(ctx, k, map[string]string{"setelah": fmt.Sprint(setelah)})
		require.NoError(t, err)
		return d
	}
	ringkas := func(d *APIDaftarPerubahan) (out []string) {
		for _, p := range d.Data {
			out = append(out, p.Sumber+" "+p.ID+" "+p.Aksi)
		}
		return
	}
	mulai := baca(0).Kursor
	seedAPISantri(t, u)
	u.exec(t, `UPDATE santri SET status = 'nonaktif' WHERE id = 1`)
	u.exec(t, `UPDATE santri SET status = 'aktif' WHERE id = 1`)
	d := baca(mulai)
	require.Equal(t, []string{"santri 2 dibuat", "santri 3 dibuat", "santri 1 dibuat"}, ringkas(d), "dibuat lalu diubah sebelum dibaca tetap dibuat")
	require.Equal(t, "aktif", d.Data[2].Data["status"])
	require.False(t, d.MasihAda)

	u.exec(t, `UPDATE santri SET nama = 'Aisyah R' WHERE id = 1`)
	// Deleting a santri also deletes its note through the foreign key.
	u.exec(t, `INSERT INTO users (id, name, email, role) VALUES (9, 'Admin', 'x@contoh.id', 'super_admin')`)
	u.exec(t, `INSERT INTO santri_admin_note (id, santri_id, author_user_id, catatan) VALUES (5, 3, 9, 'catatan')`)
	antara := baca(d.Kursor)
	require.Equal(t, []string{"santri 1 diubah", "users 9 dibuat", "santri_admin_note 5 dibuat"}, ringkas(antara))
	u.exec(t, `DELETE FROM santri WHERE id = 3`)
	akhir := baca(antara.Kursor)
	require.ElementsMatch(t, []string{"santri 3 dihapus", "santri_admin_note 5 dihapus"}, ringkas(akhir))
	require.Nil(t, akhir.Data[0].Data)
	require.Empty(t, baca(akhir.Kursor).Data)
	require.Equal(t, akhir.Kursor, baca(akhir.Kursor).Kursor)

	// A reader that has been away for long still gets every row once.
	require.Len(t, baca(mulai).Data, 5)
	var n int
	require.NoError(t, u.db.QueryRow(`SELECT COUNT(*) - COUNT(DISTINCT sumber || baris) FROM api_perubahan`).Scan(&n))
	require.Zero(t, n)

	sebagian, err := u.data.Perubahan(ctx, k, map[string]string{"setelah": fmt.Sprint(mulai), "batas": "2", "sertakan_data": "0"})
	require.NoError(t, err)
	require.True(t, sebagian.MasihAda)
	require.Equal(t, sebagian.Data[1].Kursor, sebagian.Kursor)
	require.Nil(t, sebagian.Data[0].Data)
}

// INSERT OR IGNORE changes how conflicts inside a trigger are handled, and an
// inserted id must still be reported to the caller.
func TestAPIPencatatTidakMengubahPenyimpanan(t *testing.T) {
	u := newAPIUji(t)
	seedAPISantri(t, u)
	res, err := u.db.Exec(`INSERT INTO level (kode, nama, urutan) VALUES ('UJI', 'Uji', 99)`)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)
	var kode string
	require.NoError(t, u.db.QueryRow(`SELECT kode FROM level WHERE id = ?`, id).Scan(&kode))
	require.Equal(t, "UJI", kode)
	res, err = u.db.Exec(`UPDATE santri SET nama = nama || '.'`)
	require.NoError(t, err)
	n, _ := res.RowsAffected()
	require.EqualValues(t, 3, n)
	u.exec(t, `INSERT INTO leads (id, wa_chat_id, phone) VALUES (1, '628@s', '628')`)
	u.exec(t, `INSERT INTO lead_labels (id, nama) VALUES (900, 'Uji')`)
	for range 2 {
		u.exec(t, `INSERT OR IGNORE INTO lead_label_links (lead_id, label_id) VALUES (1, 900)`)
	}
	var catatan int
	require.NoError(t, u.db.QueryRow(`SELECT COUNT(*) FROM api_perubahan WHERE sumber = 'lead_label_links' AND baris = '1~900'`).Scan(&catatan))
	require.Equal(t, 1, catatan)

	// Moving a row to another key: the old key is gone, the new one appears.
	u.exec(t, `INSERT INTO lead_labels (id, nama) VALUES (901, 'Uji 2')`)
	u.exec(t, `UPDATE lead_label_links SET label_id = 901 WHERE lead_id = 1`)
	d, err := u.data.Perubahan(t.Context(), kunciUji(), map[string]string{"sumber": "lead_label_links"})
	require.NoError(t, err)
	require.Len(t, d.Data, 2)
	require.Equal(t, []string{"1~900", "dihapus", "1~901", "diubah"}, []string{d.Data[0].ID, d.Data[0].Aksi, d.Data[1].ID, d.Data[1].Aksi})
}

func pemicuTerpasang(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND name LIKE 'api_ubah_%'`).Scan(&n))
	return n
}

// The triggers stay installed while later migrations run. Here they are put on
// an older database first, so rebuilding a table or dropping a column under
// them is exercised by the real migrations.
func TestAPIPencatatTidakMenggagalkanMigrasi(t *testing.T) {
	db := apiDBKosong(t)
	require.NoError(t, goose.UpTo(db, folderMigrasi, 150))
	_, err := db.Exec(`CREATE TABLE api_perubahan (id INTEGER PRIMARY KEY AUTOINCREMENT, sumber TEXT NOT NULL, baris TEXT NOT NULL, aksi TEXT NOT NULL, dibuat_id INTEGER, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`)
	require.NoError(t, err)
	svc := NewAPIDataService(queries.NewQuerier(db), nil)
	require.NoError(t, svc.Siapkan(t.Context()))
	require.Greater(t, pemicuTerpasang(t, db), 200)

	require.NoError(t, goose.Up(db, folderMigrasi))
	require.NoError(t, svc.Siapkan(t.Context()))
	require.Equal(t, 3*len(APIKatalog), pemicuTerpasang(t, db))
	require.NoError(t, goose.DownTo(db, folderMigrasi, 150), "migrasi turun menghapus kolom dan membangun ulang tabel")
	_, err = db.Exec(`INSERT INTO level (kode, nama, urutan) VALUES ('UJI', 'Uji', 99)`)
	require.NoError(t, err, "penyimpanan tetap jalan setelah migrasi turun")
}

func TestAPIPencatatDipasangSekali(t *testing.T) {
	u := newAPIUji(t)
	pemicu := []queries.PemicuAPI{}
	for _, x := range u.data.sumber {
		pemicu = append(pemicu, queries.PemicuAPI{Tabel: x.Nama, Kunci: x.namaKunci()})
	}
	n, err := u.q.PasangPemicuAPI(t.Context(), pemicu)
	require.NoError(t, err)
	require.Zero(t, n, "tidak ada yang berubah")
	n, err = u.q.PasangPemicuAPI(t.Context(), pemicu[1:])
	require.NoError(t, err)
	require.Equal(t, 3, n, "sumber yang keluar dari katalog tidak dicatat lagi")

	// Without the log table no trigger may remain: each would block writes.
	u.exec(t, `DROP TABLE api_perubahan`)
	_, err = u.q.PasangPemicuAPI(t.Context(), pemicu)
	require.Error(t, err)
	require.Zero(t, pemicuTerpasang(t, u.db))
	u.exec(t, `INSERT INTO level (kode, nama, urutan) VALUES ('UJI', 'Uji', 99)`)
}

func TestAPILaporanSamaDenganToolMCP(t *testing.T) {
	u := newAPIUji(t)
	seedAPISantri(t, u)
	ctx := t.Context()
	isi, err := u.data.Laporan(ctx, kunciUji(), "ringkasan_kondisi", "https://contoh.id", map[string]string{"bulan": "2026-12"})
	require.NoError(t, err)
	require.True(t, json.Valid(isi))
	require.Contains(t, string(isi), "2026-12")
	var n int
	require.NoError(t, u.db.QueryRow(`SELECT COUNT(*) FROM ai_audit_log`).Scan(&n))
	require.Zero(t, n, "bukan pemakaian AI")

	var g APIGalat
	_, err = u.data.Laporan(ctx, models.APIKunci{Kelompok: []string{"santri"}}, "ringkasan_kondisi", "", nil)
	require.ErrorAs(t, err, &g)
	require.Equal(t, APIGalatIzin, g.Kode)
	_, err = u.data.Laporan(ctx, kunciUji(), "ringkasan_affiliate", "", nil)
	require.ErrorAs(t, err, &g)
	require.Equal(t, APIGalatIzin, g.Kode, "komisi per orang butuh izin honor")
	for nama, param := range map[string]map[string]string{"detail_lead": nil, "ubah_tahap_lead": nil, "ringkasan_kondisi": {"salah": "1"}} {
		_, err = u.data.Laporan(ctx, kunciUji(), nama, "", param)
		require.ErrorAs(t, err, &g, nama)
		require.NotEqual(t, APIGalatIzin, g.Kode)
	}
	daftar := u.data.DaftarLaporan(models.APIKunci{Kelompok: []string{"keuangan"}})
	require.NotEmpty(t, daftar)
	for _, l := range daftar {
		require.Contains(t, []string{"rekap_tunggakan", "laporan_keuangan", "rekap_ujroh"}, l.Nama)
	}
}

func TestAPIOpenAPISesuaiIzin(t *testing.T) {
	u := newAPIUji(t)
	raw, err := json.Marshal(u.data.OpenAPI(models.APIKunci{Kelompok: []string{"santri"}}, "https://contoh.id"))
	require.NoError(t, err)
	var doc struct {
		Paths      map[string]any
		Components struct {
			Schemas map[string]struct{ Properties map[string]any }
		}
	}
	require.NoError(t, json.Unmarshal(raw, &doc))
	require.Contains(t, doc.Paths, "/api/v1/data/santri/{id}")
	require.NotContains(t, doc.Paths, "/api/v1/data/tagihan")
	require.Contains(t, doc.Components.Schemas["santri"].Properties, "nama")
	require.NotContains(t, doc.Components.Schemas["santri"].Properties, "no_wa")
}

func TestAPIKunciBuatCabutKedaluwarsa(t *testing.T) {
	u := newAPIUji(t)
	ctx := t.Context()
	u.exec(t, `INSERT INTO users (id, name, email, role) VALUES (1, 'Admin', 'x@contoh.id', 'super_admin')`)
	s := NewAPIKunciService(u.q)
	now := time.Date(2026, 12, 30, 3, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }

	baru, err := s.Buat(ctx, 1, "Papan Target", 30, []string{"kelas", "santri", "santri"}, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"santri", "kelas"}, baru.Kunci.Kelompok)
	require.Empty(t, baru.Kunci.Izin, "data sensitif mati secara bawaan")
	var hash string
	require.NoError(t, u.db.QueryRow(`SELECT kunci_hash FROM api_kunci`).Scan(&hash))
	require.NotContains(t, hash, baru.Plaintext[len(APIKunciPrefix):])

	k, err := s.Autentikasi(ctx, baru.Plaintext)
	require.NoError(t, err)
	require.Equal(t, "Admin", k.DibuatOleh)
	require.NoError(t, s.UbahHak(ctx, k.ID, []string{"santri"}, []string{APIIzinKontak}))
	k, err = s.Autentikasi(ctx, baru.Plaintext)
	require.NoError(t, err)
	require.True(t, k.PunyaIzin(APIIzinKontak))
	require.False(t, k.PunyaKelompok("kelas"))

	for _, salah := range []string{"", "rsapi_", baru.Plaintext + "x", "rsai_" + baru.Plaintext[len(APIKunciPrefix):]} {
		_, err = s.Autentikasi(ctx, salah)
		require.ErrorIs(t, err, ErrAPIKunciInvalid)
	}
	for _, f := range []func() error{
		func() error { _, err := s.Buat(ctx, 1, "ab", 30, []string{"santri"}, nil); return err },
		func() error { _, err := s.Buat(ctx, 1, "Tanpa data", 30, nil, nil); return err },
		func() error { _, err := s.Buat(ctx, 1, "Kelompok salah", 30, []string{"semua"}, nil); return err },
		func() error { _, err := s.Buat(ctx, 1, "Terlalu lama", 366, []string{"santri"}, nil); return err },
	} {
		require.Error(t, f())
	}

	// Warned once 14 days ahead, then the key stops.
	now = now.AddDate(0, 0, 16)
	require.NoError(t, s.Rawat(ctx))
	require.NoError(t, s.Rawat(ctx))
	var n int
	require.NoError(t, u.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE type = 'api_kunci' AND user_id = 1`).Scan(&n))
	require.Equal(t, 1, n)
	now = now.AddDate(0, 0, 14)
	_, err = s.Autentikasi(ctx, baru.Plaintext)
	require.ErrorIs(t, err, ErrAPIKunciInvalid)

	baru, err = s.Buat(ctx, 1, "Dicabut", 30, []string{"santri"}, nil)
	require.NoError(t, err)
	require.NoError(t, s.Cabut(ctx, baru.Kunci.ID))
	_, err = s.Autentikasi(ctx, baru.Plaintext)
	require.ErrorIs(t, err, ErrAPIKunciInvalid)
	require.ErrorIs(t, s.UbahHak(ctx, baru.Kunci.ID, []string{"santri"}, nil), queries.ErrAPIKunciTidakAda)
}

func TestAPIPemakaianDijumlahkan(t *testing.T) {
	u := newAPIUji(t)
	ctx := t.Context()
	s := NewAPIKunciService(u.q)
	now := time.Date(2026, 12, 30, 3, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	baru, err := s.Buat(ctx, 0, "Uji hitung", 365, []string{"santri"}, nil)
	if err != nil { // no user 0
		u.exec(t, `INSERT INTO users (id, name, email, role) VALUES (1, 'Admin', 'x@contoh.id', 'super_admin')`)
		baru, err = s.Buat(ctx, 1, "Uji hitung", 365, []string{"santri"}, nil)
	}
	require.NoError(t, err)
	s.Catat(ctx, baru.Kunci.ID, "santri", 100, false)
	now = now.AddDate(0, 0, 1)
	s.Catat(ctx, baru.Kunci.ID, "santri", 20, false)
	s.Catat(ctx, baru.Kunci.ID, "santri", 0, true)
	p, err := s.Pemakaian(ctx)
	require.NoError(t, err)
	require.Len(t, p, 1)
	require.Equal(t, []int64{3, 120, 1}, []int64{p[0].Permintaan, p[0].Baris, p[0].Gagal})
	now = now.AddDate(0, 0, 200)
	require.NoError(t, s.Rawat(ctx))
	var n int
	require.NoError(t, u.db.QueryRow(`SELECT COUNT(*) FROM api_pemakaian`).Scan(&n))
	require.Zero(t, n)
}

type penerimaUji struct {
	*httptest.Server
	status int
	isi    []apiKirimanWebhook
	tanda  []string
	body   [][]byte
}

func newPenerimaUji(t *testing.T) *penerimaUji {
	p := &penerimaUji{status: http.StatusOK}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var k apiKirimanWebhook
		_ = json.Unmarshal(raw, &k)
		p.isi, p.tanda, p.body = append(p.isi, k), append(p.tanda, r.Header.Get("X-RuangSanad-Signature")), append(p.body, raw)
		w.WriteHeader(p.status)
	}))
	t.Cleanup(p.Close)
	return p
}

func TestAPIWebhookMengirimMengulangDanMati(t *testing.T) {
	u := newAPIUji(t)
	ctx := t.Context()
	u.exec(t, `INSERT INTO users (id, name, email, role) VALUES (1, 'Admin', 'x@contoh.id', 'super_admin')`)
	kunci := NewAPIKunciService(u.q)
	k, err := kunci.Buat(ctx, 1, "Aplikasi", 365, []string{"santri"}, nil)
	require.NoError(t, err)
	seedAPISantri(t, u)

	p := newPenerimaUji(t)
	now := time.Now().UTC()
	s := NewAPIWebhookService(u.q, u.data, []byte("rahasia"), []string{"127.0.0.1"})
	s.now = func() time.Time { return now }
	w, err := s.Buat(ctx, models.APIWebhook{KunciID: k.Kunci.ID, Nama: "Aplikasi", URL: p.URL, SertakanData: true})
	require.NoError(t, err)

	require.NoError(t, s.Jalankan(ctx))
	require.Empty(t, p.isi, "hanya perubahan setelah didaftarkan")
	require.NoError(t, s.Tes(ctx, w.Webhook.ID))
	require.Equal(t, "tes", p.isi[0].Jenis)

	u.exec(t, `UPDATE santri SET status = 'nonaktif' WHERE id = 1`)
	u.exec(t, `INSERT INTO level (kode, nama, urutan) VALUES ('UJI', 'Uji', 99)`)
	u.exec(t, `INSERT INTO lead_labels (nama) VALUES ('Uji')`) // not in this key's groups
	require.NoError(t, s.Jalankan(ctx))
	require.Len(t, p.isi, 2)
	require.Len(t, p.isi[1].Data, 2)
	require.Equal(t, "nonaktif", p.isi[1].Data[0].Data["status"])
	require.NotContains(t, string(p.body[1]), "6281234567890")
	require.Equal(t, tandaTanganWebhook(w.Rahasia, now.Unix(), p.body[1]), p.tanda[1])
	require.NoError(t, s.Jalankan(ctx))
	require.Len(t, p.isi, 2, "tidak dikirim dua kali")

	// Failure: nothing is lost, and the retry waits.
	p.status = http.StatusInternalServerError
	u.exec(t, `UPDATE santri SET status = 'aktif' WHERE id = 1`)
	require.NoError(t, s.Jalankan(ctx))
	require.NoError(t, s.Jalankan(ctx))
	require.Len(t, p.isi, 3)
	got, err := u.q.GetAPIWebhook(ctx, w.Webhook.ID)
	require.NoError(t, err)
	require.Equal(t, 1, got.GagalBeruntun)
	require.Equal(t, "membalas status 500", got.GalatTerakhir)
	u.exec(t, `DELETE FROM santri WHERE id = 2`)
	p.status = http.StatusNoContent
	now = now.Add(61 * time.Second)
	require.NoError(t, s.Jalankan(ctx))
	require.Len(t, p.isi, 4)
	aksi := []string{}
	for _, d := range p.isi[3].Data {
		aksi = append(aksi, d.ID+" "+d.Aksi)
	}
	require.Equal(t, []string{"1 diubah", "2 dihapus"}, aksi)

	// After 24 failures in a row it is switched off and the owner is told.
	p.status = http.StatusBadGateway
	u.exec(t, `UPDATE santri SET nama = 'X' WHERE id = 1`)
	for range apiWebhookMaksGagal + 3 {
		require.NoError(t, s.Jalankan(ctx))
		now = now.Add(4 * time.Hour)
	}
	require.Len(t, p.isi, 4+apiWebhookMaksGagal)
	got, _ = u.q.GetAPIWebhook(ctx, w.Webhook.ID)
	require.False(t, got.Aktif)
	var n int
	require.NoError(t, u.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE type = 'api_webhook'`).Scan(&n))
	require.Equal(t, 1, n)
	p.status = http.StatusOK
	require.NoError(t, s.SetAktif(ctx, w.Webhook.ID, true))
	require.NoError(t, s.Jalankan(ctx))
	require.Equal(t, "X", p.isi[len(p.isi)-1].Data[0].Data["nama"], "perubahan tertunda tetap sampai")

	// A revoked key stops its webhooks.
	require.NoError(t, kunci.Cabut(ctx, k.Kunci.ID))
	jumlah := len(p.isi)
	u.exec(t, `UPDATE santri SET nama = 'Y' WHERE id = 1`)
	require.NoError(t, s.Jalankan(ctx))
	require.Len(t, p.isi, jumlah)
}

func TestAPIWebhookMenolakAlamatLokal(t *testing.T) {
	u := newAPIUji(t)
	ctx := t.Context()
	u.exec(t, `INSERT INTO users (id, name, email, role) VALUES (1, 'Admin', 'x@contoh.id', 'super_admin')`)
	k, err := NewAPIKunciService(u.q).Buat(ctx, 1, "Aplikasi", 365, []string{"santri"}, nil)
	require.NoError(t, err)
	s := NewAPIWebhookService(u.q, u.data, []byte("rahasia"), nil)
	for _, alamat := range []string{"", "ftp://contoh.id", "http://contoh.id/hook", "https://localhost/x", "https://127.0.0.1/x", "https://10.1.2.3", "https://[::1]/", "https://169.254.169.254/latest", "https://user:pw@contoh.id"} {
		_, err := s.Buat(ctx, models.APIWebhook{KunciID: k.Kunci.ID, Nama: "Aplikasi", URL: alamat})
		require.Error(t, err, alamat)
	}
	_, err = s.Buat(ctx, models.APIWebhook{KunciID: k.Kunci.ID, Nama: "Aplikasi", URL: "https://contoh.id/hook", Sumber: []string{"tagihan"}})
	require.Error(t, err, "sumber di luar kelompok kunci")
	for alamat, publik := range map[string]bool{"8.8.8.8": true, "2606:4700::1111": true, "192.168.1.1": false, "172.17.0.1": false, "::ffff:127.0.0.1": false, "100.64.1.1": false, "fd00::1": false, "0.0.0.0": false} {
		require.Equal(t, publik, alamatPublik(netip.MustParseAddr(alamat)), alamat)
	}
	// A public-looking name that resolves to this machine is refused when
	// connecting.
	p := newPenerimaUji(t)
	err = s.kirim(ctx, models.APIWebhook{URL: strings.Replace(p.URL, "127.0.0.1", "localhost", 1)}, apiKirimanWebhook{Jenis: "tes"})
	require.ErrorContains(t, err, "jaringan lokal")
	require.Empty(t, p.isi)
}
