package services

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// labelLevel renders a class's level mix. One level (or none yet) shows the
// level alone; a mix lists each level and its santri count.
func labelLevel(levelDasar string, komposisi []models.LevelJumlah) string {
	if len(komposisi) <= 1 {
		if len(komposisi) == 1 {
			return "Level " + komposisi[0].Level
		}
		return "Level " + levelDasar
	}
	levels := make([]string, len(komposisi))
	jumlah := make([]string, len(komposisi))
	for i, k := range komposisi {
		levels[i] = k.Level
		jumlah[i] = fmt.Sprintf("%d L-%s", k.Jumlah, k.Level)
	}
	return "Level " + strings.Join(levels, " & ") + " · " + strings.Join(jumlah, " · ")
}

// komposisiLevelSemua maps kelas id to its aktif/cuti santri per level.
func komposisiLevelSemua(ctx context.Context, q *queries.Querier) (map[int64][]models.LevelJumlah, error) {
	rows, err := q.ListKomposisiLevelKelas(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]models.LevelJumlah)
	for _, r := range rows {
		if !r.KelasID.Valid {
			continue
		}
		out[r.KelasID.Int64] = append(out[r.KelasID.Int64], models.LevelJumlah{Level: r.Level, Jumlah: r.Jumlah})
	}
	return out, nil
}

// isiKomposisiLevel fills KomposisiLevel and LevelLabel on each class.
func isiKomposisiLevel(ctx context.Context, q *queries.Querier, list []models.KelasResponse) error {
	komposisi, err := komposisiLevelSemua(ctx, q)
	if err != nil {
		return err
	}
	for i := range list {
		k := komposisi[list[i].ID]
		if k == nil {
			k = []models.LevelJumlah{}
		}
		list[i].KomposisiLevel = k
		list[i].LevelLabel = labelLevel(list[i].Level, k)
	}
	return nil
}

// komposisiLevelKelas returns one class's aktif/cuti santri per level.
func komposisiLevelKelas(ctx context.Context, q *queries.Querier, kelasID int64) ([]models.LevelJumlah, error) {
	rows, err := q.ListKomposisiLevelByKelas(ctx, sql.NullInt64{Int64: kelasID, Valid: true})
	if err != nil {
		return nil, err
	}
	out := make([]models.LevelJumlah, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.LevelJumlah{Level: r.Level, Jumlah: r.Jumlah})
	}
	return out, nil
}
