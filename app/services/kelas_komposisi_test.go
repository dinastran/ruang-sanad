package services

import (
	"database/sql"
	"testing"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func TestLabelLevel(t *testing.T) {
	cases := []struct {
		dasar     string
		komposisi []models.LevelJumlah
		want      string
	}{
		{"II", nil, "Level II"},
		{"II", []models.LevelJumlah{{Level: "II", Jumlah: 4}}, "Level II"},
		{"II", []models.LevelJumlah{{Level: "I", Jumlah: 6}, {Level: "II", Jumlah: 3}}, "Level I & II · 6 L-I · 3 L-II"},
	}
	for _, c := range cases {
		require.Equal(t, c.want, labelLevel(c.dasar, c.komposisi))
	}
}

func TestListAll_KomposisiLevel(t *testing.T) {
	f := setupLevelCampur(t)
	kelasID := f.kelas(t, "Reguler", "R1X", "II", 2, "II")
	f.santri(t, "I", sql.NullInt64{Int64: kelasID, Valid: true}, "R1X")

	list, err := NewKelasService(f.querier).ListAll()
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, []models.LevelJumlah{{Level: "I", Jumlah: 1}, {Level: "II", Jumlah: 2}}, list[0].KomposisiLevel)
	require.Equal(t, "Level I & II · 1 L-I · 2 L-II", list[0].LevelLabel)
}
