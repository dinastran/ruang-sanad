package services

import (
	"context"
	"database/sql"
	"strings"

	"github.com/maulanashalihin/laju-go/app/queries"
)

// Reguler classes of level I and II may hold santri of both levels as long as
// gender and schedule match. kelas.level is then only the base level; each
// santri keeps their own level and the guru tracks material per santri.
var levelCampurDiizinkan = map[string]bool{"I": true, "II": true}

func isTipeReguler(tipe string) bool {
	t := strings.ToLower(strings.TrimSpace(tipe))
	return t == "reguler" || t == "regular"
}

// bisaLevelCampur reports whether a santri of santriLevel may sit in a class
// of tipe kelasTipe and base level kelasLevel while keeping their own level.
func bisaLevelCampur(kelasTipe, kelasLevel, santriLevel string) bool {
	return isTipeReguler(kelasTipe) && levelCampurDiizinkan[kelasLevel] && levelCampurDiizinkan[santriLevel]
}

// sinkronMateriIndividual turns on per-santri material tracking once a class
// holds more than one level. It never turns it off: Admin decides that.
func sinkronMateriIndividual(ctx context.Context, q *queries.Querier, kelasID int64) error {
	n, err := q.CountLevelBerbedaKelas(ctx, sql.NullInt64{Int64: kelasID, Valid: true})
	if err != nil {
		return err
	}
	if n <= 1 {
		return nil
	}
	return q.SetKelasMateriIndividual(ctx, queries.SetKelasMateriIndividualParams{MateriIndividual: 1, ID: kelasID})
}
