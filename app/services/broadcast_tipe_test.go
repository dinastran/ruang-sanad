package services

import (
	"context"
	"testing"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

func TestBroadcastFilterTipeKelas(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	for i, s := range []struct{ nama, tipe string }{{"Regu", "Reguler"}, {"Priva", "Private"}, {"Semi", "Semi Private"}, {"Kosong", ""}} {
		f.exec(t, `INSERT INTO santri (nama, status, no_wa, tipe) VALUES (?, 'aktif', ?, ?)`, s.nama, "62811110000"+string(rune('1'+i)), s.tipe)
	}
	hitung := func(tipe ...string) map[string]string {
		p, err := f.svc.Pratinjau(ctx, models.BroadcastFilter{Santri: models.BroadcastSantriFilter{Aktif: true, Status: []string{"aktif"}, Tipe: tipe}}, 0)
		require.NoError(t, err)
		out := map[string]string{}
		for _, k := range p.Penerima {
			out[k.Nama] = k.Program
		}
		return out
	}
	require.Equal(t, map[string]string{"Priva": "Tahsin Private"}, hitung("Private"), "Private tidak ikut membawa Semi Private")
	require.Equal(t, map[string]string{"Priva": "Tahsin Private", "Kosong": "Tahsin"}, hitung("Private", "belum_diisi"))
	require.Equal(t, map[string]string{"Regu": "Tahsin Reguler", "Priva": "Tahsin Private", "Semi": "Tahsin Semi Private", "Kosong": "Tahsin"}, hitung())

	_, err := f.svc.Pratinjau(ctx, models.BroadcastFilter{Santri: models.BroadcastSantriFilter{Aktif: true, Tipe: []string{"VIP"}}}, 0)
	require.ErrorIs(t, err, ErrBroadcastInvalid)
}
