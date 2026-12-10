package services

import (
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func koreksiJadwal(t *testing.T, list []models.JadwalPenawaranResponse, kode string) models.JadwalPenawaranResponse {
	t.Helper()
	for _, j := range list {
		if j.Kode == kode {
			return j
		}
	}
	t.Fatalf("jadwal %s tidak ada", kode)
	return models.JadwalPenawaranResponse{}
}

func TestJadwalSeatsCountManualSantriAndKoreksi(t *testing.T) {
	f := setupLeadFixture(t)
	jadwal := NewJadwalPenawaranService(f.querier)
	santri := NewSantriService(f.querier, NewKelasEngineService(f.querier))

	req := validCreateSantriRequest()
	req.JadwalPenawaranKode = "selasa-malam"
	created, err := santri.Create(req, f.csID)
	require.NoError(t, err)

	list, err := jadwal.List(t.Context())
	require.NoError(t, err)
	j := koreksiJadwal(t, list, "selasa-malam")
	require.EqualValues(t, 1, j.TerisiIkhwan, "manual santri takes a seat")
	require.EqualValues(t, 1, j.SantriManual)
	require.EqualValues(t, 9, j.SisaIkhwan)

	info, err := jadwal.SantriInfo(t.Context(), created.ID)
	require.NoError(t, err)
	require.Equal(t, "selasa-malam", info.Kode)

	// Correction validation.
	for _, bad := range []models.JadwalKoreksiRequest{
		{Gender: "L", Delta: 0, Catatan: "tiga santri dari WA 2"},
		{Gender: "L", Delta: 2, Catatan: ""},
		{Gender: "X", Delta: 2, Catatan: "tiga santri dari WA 2"},
		{Gender: "L", Delta: 51, Catatan: "tiga santri dari WA 2"},
	} {
		require.Errorf(t, jadwal.Koreksi(t.Context(), j.ID, f.csID, bad), "%+v", bad)
	}
	require.NoError(t, jadwal.Koreksi(t.Context(), j.ID, f.csID, models.JadwalKoreksiRequest{Gender: "L", Delta: 2, Catatan: "2 santri closing dari WA CS 2"}))

	list, err = jadwal.List(t.Context())
	require.NoError(t, err)
	j = koreksiJadwal(t, list, "selasa-malam")
	require.EqualValues(t, 3, j.TerisiIkhwan)
	require.EqualValues(t, 2, j.KoreksiIkhwan)
	require.EqualValues(t, 7, j.SisaIkhwan)
	require.EqualValues(t, 10, j.SisaAkhwat, "correction is per gender")
	require.Len(t, j.Koreksi, 1)
	require.Equal(t, "User cs", j.Koreksi[0].Oleh)

	// The CS AI reads the corrected numbers, without the internal notes.
	open, err := jadwal.Open(t.Context(), "L")
	require.NoError(t, err)
	o := koreksiJadwal(t, open, "selasa-malam")
	require.EqualValues(t, 7, o.SisaIkhwan)
	require.Nil(t, o.Koreksi)

	// A negative correction never takes terisi below zero.
	require.NoError(t, jadwal.Koreksi(t.Context(), j.ID, f.csID, models.JadwalKoreksiRequest{Gender: "L", Delta: -10, Catatan: "salah input, batalkan"}))
	list, err = jadwal.List(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 0, koreksiJadwal(t, list, "selasa-malam").TerisiIkhwan)

	// Unlinking the santri frees its seat.
	upd := validUpdateSantriRequest()
	upd.JadwalPenawaranKode = ""
	require.NoError(t, santri.UpdateByCS(created.ID, upd))
	info, err = jadwal.SantriInfo(t.Context(), created.ID)
	require.NoError(t, err)
	require.Empty(t, info.Kode)
}

func TestJadwalManualSantriAndKoreksiEndWithNewPeriode(t *testing.T) {
	f := setupLeadFixture(t)
	jadwal := NewJadwalPenawaranService(f.querier)
	santri := NewSantriService(f.querier, NewKelasEngineService(f.querier))

	req := validCreateSantriRequest()
	req.JadwalPenawaranKode = "selasa-malam"
	_, err := santri.Create(req, f.csID)
	require.NoError(t, err)
	list, err := jadwal.List(t.Context())
	require.NoError(t, err)
	j := koreksiJadwal(t, list, "selasa-malam")
	require.NoError(t, jadwal.Koreksi(t.Context(), j.ID, f.csID, models.JadwalKoreksiRequest{Gender: "L", Delta: 3, Catatan: "3 santri dari WA CS 2"}))

	later := time.Now().Add(time.Minute)
	jadwal.now = func() time.Time { return later }
	require.NoError(t, jadwal.ResetPeriode(t.Context(), j.ID))
	list, err = jadwal.List(t.Context())
	require.NoError(t, err)
	j = koreksiJadwal(t, list, "selasa-malam")
	require.EqualValues(t, 0, j.TerisiIkhwan)
	require.EqualValues(t, 0, j.KoreksiIkhwan)
	require.Empty(t, j.Koreksi)
}

func TestJadwalManualSantriGenderAndStatus(t *testing.T) {
	f := setupLeadFixture(t)
	jadwal := NewJadwalPenawaranService(f.querier)
	santri := NewSantriService(f.querier, NewKelasEngineService(f.querier))
	require.NoError(t, jadwal.Create(t.Context(), models.JadwalPenawaranRequest{
		Kode: "akhwat-pagi", Hari: "1", JamMulai: "06:00", JamSelesai: "07:30", Gender: "P", KuotaPerGender: 10, IsBuka: true,
	}))

	req := validCreateSantriRequest()
	req.JadwalPenawaranKode = "akhwat-pagi"
	_, err := santri.Create(req, f.csID)
	require.ErrorContains(t, err, "khusus akhwat")

	req.JenisKelamin = "P"
	created, err := santri.Create(req, f.csID)
	require.NoError(t, err)
	list, err := jadwal.List(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 1, koreksiJadwal(t, list, "akhwat-pagi").TerisiAkhwat)
	j := koreksiJadwal(t, list, "akhwat-pagi")
	require.Error(t, jadwal.Koreksi(t.Context(), j.ID, f.csID, models.JadwalKoreksiRequest{Gender: "L", Delta: 1, Catatan: "ikhwan di jadwal akhwat"}))

	_, err = f.db.Exec(`UPDATE santri SET status = 'tidak_lanjut' WHERE id = ?`, created.ID)
	require.NoError(t, err)
	list, err = jadwal.List(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 0, koreksiJadwal(t, list, "akhwat-pagi").TerisiAkhwat, "a santri who stopped frees the seat")
}
