package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func (f *pengingatFixture) todo() *TodoAdminKelasService {
	s := NewTodoAdminKelasService(f.q, NewRiayahSantriService(f.q), f.outbox)
	s.now = func() time.Time { return f.clock }
	return s
}

func TestTodoUrutanDanIsi(t *testing.T) {
	f := izinSetup(t)
	f.balasSantri(t, "6281211111111@s.whatsapp.net", "maaf ustadz saya izin malam ini", "17:00")
	f.balasSantri(t, "6281222222222@s.whatsapp.net", "kak materi pekan lalu sampai mana ya?", "16:00")
	_, err := f.db.Exec(`UPDATE wa_outbox SET status = 'uncertain', last_error = 'GOWA tidak bisa memastikan' WHERE purpose = 'pengingat_kelas' AND santri_id = 3`)
	require.NoError(t, err)
	f.clock = f.wib(t, f.besok, "17:30")

	bagian, rk, err := f.todo().Kumpulkan(context.Background(), 1)
	require.NoError(t, err)
	var urutan []string
	for _, b := range bagian {
		urutan = append(urutan, b.Jenis)
	}
	require.Equal(t, []string{TodoIzin, TodoPesan, TodoKirim, TodoRapor, TodoAlpa, TodoTemuan, TodoDataKurang}, urutan)

	require.Len(t, bagian[0].Items, 1)
	iz := bagian[0].Items[0]
	require.Equal(t, int64(1), iz.SantriID)
	require.Equal(t, "Kelas A", iz.NamaKelas)
	require.Equal(t, "Ali Rahman", iz.GuruNama)
	require.True(t, iz.HariIni)
	require.Contains(t, iz.Isi, "izin malam ini")

	require.Len(t, bagian[1].Items, 2)
	require.Equal(t, int64(2), bagian[1].Items[0].SantriID, "oldest first")
	require.Equal(t, int64(90), bagian[1].Items[0].UmurMenit)

	require.Len(t, bagian[2].Items, 1)
	require.True(t, bagian[2].Items[0].BisaKirimUlang)
	require.Equal(t, int64(3), bagian[2].Items[0].SantriID)

	var tanpaLink bool
	for _, it := range bagian[6].Items {
		if it.Judul == "Kelas tanpa link Zoom" {
			tanpaLink = true
			require.Contains(t, it.Isi, "Kelas B")
		}
	}
	require.True(t, tanpaLink, "kelas B has no Zoom link")
	require.Equal(t, 1, rk.PerJenis[TodoIzin])
	require.Equal(t, 2, rk.PerJenis[TodoPesan])
	require.Greater(t, rk.TertuaMenit, int64(90), "the uncertain send from ~15:31 is older than the 16:00 message")
	require.Contains(t, rk.TertuaJudul, "Kirim gagal")
}

func TestTodoTanganiCegahAdminLain(t *testing.T) {
	f := izinSetup(t)
	_, err := f.db.Exec(`INSERT INTO users (id,email,name,password,role) VALUES (2,'ak2@x.id','Admin Dua','x','admin_kelas')`)
	require.NoError(t, err)
	f.balasSantri(t, "6281222222222@s.whatsapp.net", "kak materi pekan lalu sampai mana ya?", "16:00")
	todo := f.todo()
	ctx := context.Background()
	require.NoError(t, todo.Tangani(ctx, 1, 2))
	require.ErrorIs(t, todo.Tangani(ctx, 2, 2), ErrTodoSedangDitangani)
	require.NoError(t, todo.Tangani(ctx, 1, 2), "same Admin may renew")

	bagian, _, err := todo.Kumpulkan(ctx, 2)
	require.NoError(t, err)
	require.Equal(t, "Admin Kelas", bagian[1].Items[0].Ditangani)
	require.False(t, bagian[1].Items[0].DitanganiSaya)

	f.clock = f.clock.Add(16 * time.Minute)
	require.NoError(t, todo.Tangani(ctx, 2, 2))
}

// Review I-5: the menu badge reuses a recent count instead of rebuilding the
// whole Todo on every page; opening the Todo page refreshes it.
func TestTodoJumlahDiCache(t *testing.T) {
	f := izinSetup(t)
	todo := f.todo()
	ctx := context.Background()
	awal, err := todo.Jumlah(ctx, 1)
	require.NoError(t, err)
	f.balasSantri(t, "6281222222222@s.whatsapp.net", "kak materi pekan lalu sampai mana ya?", "16:00")
	n, err := todo.Jumlah(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, awal.Total, n.Total)
	_, err = todo.Halaman(ctx, 1)
	require.NoError(t, err)
	n, err = todo.Jumlah(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, awal.Total+1, n.Total)
}
