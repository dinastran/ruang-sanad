package services

import (
	"strings"
	"testing"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func TestUjrohKonfirmasiDanCatatan(t *testing.T) {
	f := setupUjroh(t)
	f.pertemuan(t, 1, "2026-09-02", "selesai", f.guruUtamaUser, 0)
	f.pertemuan(t, 2, "2026-09-09", "selesai", f.guruUtamaUser, 0)
	ya, tidak, catatan := true, false, "  kurang 1 pertemuan  "
	simpan := func(req models.SimpanUjrohKonfirmasiRequest) error {
		return f.svc.SimpanKonfirmasi("2026-09", f.guruUtamaID, f.guruUtamaUser, req)
	}
	baca := func() (*models.UjrohRekap, models.UjrohGuru) {
		rekap, err := f.svc.GetRekap("2026-09")
		require.NoError(t, err)
		return rekap, findGuru(t, rekap, f.guruUtamaID)
	}
	awal, g := baca()
	require.False(t, g.Dikonfirmasi)

	// The note and the confirmation are saved independently, before locking.
	require.NoError(t, simpan(models.SimpanUjrohKonfirmasiRequest{Catatan: &catatan}))
	require.NoError(t, simpan(models.SimpanUjrohKonfirmasiRequest{Dikonfirmasi: &ya}))
	rekap, g := baca()
	require.True(t, g.Dikonfirmasi)
	require.NotEmpty(t, g.DikonfirmasiAt)
	require.NotEmpty(t, g.DikonfirmasiOleh)
	require.EqualValues(t, 2, g.DikonfirmasiJumlah)
	require.Equal(t, "kurang 1 pertemuan", g.Catatan)
	require.EqualValues(t, 1, rekap.Ringkasan.GuruKonfirmasi)
	require.EqualValues(t, 1, rekap.Ringkasan.GuruBercatatan)
	require.Equal(t, awal.Ringkasan.TotalUjroh, rekap.Ringkasan.TotalUjroh, "no amount changes")

	// A meeting added later leaves the confirmed count behind.
	f.pertemuan(t, 3, "2026-09-16", "selesai", f.guruUtamaUser, 0)
	_, g = baca()
	require.EqualValues(t, 3, g.JumlahPertemuan)
	require.EqualValues(t, 2, g.DikonfirmasiJumlah)

	// Kept through locking and unlocking; still editable while locked.
	require.NoError(t, f.svc.Kunci("2026-09", f.guruUtamaUser))
	require.NoError(t, simpan(models.SimpanUjrohKonfirmasiRequest{Dikonfirmasi: &ya}))
	_, g = baca()
	require.EqualValues(t, 3, g.DikonfirmasiJumlah)
	require.NoError(t, f.svc.Buka("2026-09", f.guruUtamaUser))
	_, g = baca()
	require.True(t, g.Dikonfirmasi)

	require.NoError(t, simpan(models.SimpanUjrohKonfirmasiRequest{Dikonfirmasi: &tidak}))
	_, g = baca()
	require.False(t, g.Dikonfirmasi)
	require.Equal(t, "kurang 1 pertemuan", g.Catatan, "clearing the box keeps the note")

	panjang := strings.Repeat("a", 501)
	require.ErrorIs(t, simpan(models.SimpanUjrohKonfirmasiRequest{Catatan: &panjang}), ErrUjrohCatatanPanjang)
	require.ErrorIs(t, simpan(models.SimpanUjrohKonfirmasiRequest{}), ErrUjrohKonfirmasiTanpa)
	require.ErrorIs(t, f.svc.SimpanKonfirmasi("2026-09", f.guruBadalID, f.guruUtamaUser, models.SimpanUjrohKonfirmasiRequest{Dikonfirmasi: &ya}), ErrUjrohGuruTidakAda)
	require.ErrorIs(t, f.svc.SimpanKonfirmasi("September", f.guruUtamaID, f.guruUtamaUser, models.SimpanUjrohKonfirmasiRequest{Dikonfirmasi: &ya}), ErrUjrohBulanTidakValid)
}
