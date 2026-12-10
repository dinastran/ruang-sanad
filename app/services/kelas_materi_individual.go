package services

import (
	"context"
	"strings"

	"github.com/maulanashalihin/laju-go/app/queries"
)

// Guru of level I (Pra Tahsin) and II (Tahsinul Qiraah) record the last
// material per santri, like Talaqqi, so riayah, profil, and rapor show each
// santri's own batas materi.
var levelWajibMateriIndividual = map[string]bool{"I": true, "II": true}

func wajibMateriIndividual(level string) bool {
	return levelWajibMateriIndividual[strings.TrimSpace(level)]
}

// aktifkanMateriIndividualLevel turns on per-santri material tracking for a
// class whose level requires it. It never turns it off: Admin decides that.
func aktifkanMateriIndividualLevel(ctx context.Context, q *queries.Querier, kelasID int64, level string) error {
	if !wajibMateriIndividual(level) {
		return nil
	}
	return q.SetKelasMateriIndividual(ctx, queries.SetKelasMateriIndividualParams{MateriIndividual: 1, ID: kelasID})
}
