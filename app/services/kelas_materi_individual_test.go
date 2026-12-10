package services

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"
)

func (f campurFixture) prosesSantriBaru(t *testing.T, level string) int64 {
	t.Helper()
	sid := f.santriBaru(t, level)
	s := f.santriRow(t, sid)
	require.NoError(t, f.engine.ProcessSantri(context.Background(), &s))
	kelasID := f.santriRow(t, sid).KelasID
	require.True(t, kelasID.Valid)
	return kelasID.Int64
}

func TestKelasBaruLevelSatuDanDuaMateriIndividual(t *testing.T) {
	f := setupLevelCampur(t)
	require.EqualValues(t, 1, f.materiIndividual(t, f.prosesSantriBaru(t, "I")))
	require.EqualValues(t, 1, f.materiIndividual(t, f.prosesSantriBaru(t, "II")))
}

func TestKelasBaruLevelTigaTetapManual(t *testing.T) {
	f := setupLevelCampur(t)
	require.EqualValues(t, 0, f.materiIndividual(t, f.prosesSantriBaru(t, "III")))
}

func TestGantiLevelKelasKeLevelDuaAktifkanMateriIndividual(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Private", "P1X", "III", 0, "III")
	f.santri(t, "III", sql.NullInt64{Int64: kelasID, Valid: true}, "P1X")
	require.EqualValues(t, 0, f.materiIndividual(t, kelasID))

	require.NoError(t, f.perubahan().GantiLevelKelas(kelasID, "II", f.adminID))
	require.EqualValues(t, 1, f.materiIndividual(t, kelasID))
}

func TestWajibMateriIndividual(t *testing.T) {
	require.True(t, wajibMateriIndividual("I"))
	require.True(t, wajibMateriIndividual(" II "))
	require.False(t, wajibMateriIndividual("III"))
	require.False(t, wajibMateriIndividual(""))
}
