package services

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

// todoAgent: an AI agent on the Sapa/izin fixture with the Todo services
// attached, as main.go wires it.
func (f *pengingatFixture) todoAgent(t *testing.T) *AIAgentService {
	t.Helper()
	riayah := NewRiayahSantriService(f.q)
	santri := NewSantriService(f.q, NewKelasEngineService(f.q))
	ujroh := NewUjrohService(f.q)
	finance := NewKeuanganDashboardService(f.q, ujroh)
	agent := NewAIAgentService(f.q, NewOverviewService(f.q, finance, riayah), finance, riayah, NewTSIService(f.q), santri,
		NewLeadService(f.q, santri), NewMetaAdsService(f.q, MetaAdsConfig{}), NewMetaCAPIService(f.q, MetaCAPIConfig{}))
	agent.now = func() time.Time { return f.clock }
	agent.SetLayananSapa(f.sapa)
	rapor := NewRaporService(f.q, riayah, f.outbox)
	agent.SetLayananTodo(f.todo(), f.izin, f.outbox, rapor)
	return agent
}

func todoPrincipal(role string, canWrite bool) *models.AIPrincipal {
	return &models.AIPrincipal{UserID: 1, UserName: "Admin Kelas", Role: role, CanWrite: canWrite, BaseURL: "https://dash.test"}
}

func todoCall(t *testing.T, s *AIAgentService, p *models.AIPrincipal, name string, args map[string]any) (map[string]any, string, bool) {
	t.Helper()
	raw, err := json.Marshal(args)
	require.NoError(t, err)
	r := s.Call(context.Background(), p, name, raw)
	if r.IsError {
		return nil, r.Text, true
	}
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(r.Text), &out), r.Text)
	return out, r.Text, false
}

func todoItemAI(t *testing.T, out map[string]any, jenis string) []any {
	t.Helper()
	for _, b := range out["bagian"].([]any) {
		m := b.(map[string]any)
		if m["jenis"] == jenis {
			return m["items"].([]any)
		}
	}
	t.Fatalf("bagian %s tidak ada", jenis)
	return nil
}

func TestAITodoAdminKelasBacaDanAksi(t *testing.T) {
	f := izinSetup(t)
	f.balasSantri(t, "6281211111111@s.whatsapp.net", "maaf ustadz saya izin malam ini", "17:00")
	_, err := f.db.Exec(`UPDATE wa_outbox SET status = 'uncertain', last_error = 'GOWA tidak bisa memastikan' WHERE purpose = 'pengingat_kelas' AND santri_id IN (2,3)`)
	require.NoError(t, err)
	f.clock = f.wib(t, f.besok, "17:30")
	agent := f.todoAgent(t)
	ak := todoPrincipal("admin_kelas", true)

	// Read: same items as the Todo page, with ids for the action tools.
	out, text, isErr := todoCall(t, agent, ak, "todo_admin_kelas", map[string]any{})
	require.False(t, isErr, text)
	izin := todoItemAI(t, out, TodoIzin)
	require.Len(t, izin, 1)
	require.Contains(t, izin[0].(map[string]any)["isi"], "izin malam ini")
	kirim := todoItemAI(t, out, TodoKirim)
	require.Len(t, kirim, 2)
	require.Equal(t, true, kirim[0].(map[string]any)["bisa_kirim_ulang"])

	out, _, isErr = todoCall(t, agent, ak, "todo_admin_kelas", map[string]any{"jenis": TodoIzin})
	require.False(t, isErr)
	require.Len(t, out["bagian"], 1)

	// Role gating follows the dashboard: koordinator_guru has no Todo.
	_, _, isErr = todoCall(t, agent, todoPrincipal("koordinator_guru", true), "todo_admin_kelas", map[string]any{})
	require.True(t, isErr)
	_, _, isErr = todoCall(t, agent, todoPrincipal("koordinator_guru", true), "ringkasan_riayah", map[string]any{})
	require.False(t, isErr, "koordinator reads riayah")
	_, _, isErr = todoCall(t, agent, todoPrincipal("koordinator_guru", true), "tambah_catatan_riayah", map[string]any{"santri_id": 1, "catatan": "x"})
	require.True(t, isErr, "koordinator cannot write riayah")

	// Without the write permission an action is refused.
	izinID := izin[0].(map[string]any)["id"]
	_, text, isErr = todoCall(t, agent, todoPrincipal("admin_kelas", false), "putuskan_izin", map[string]any{"izin_id": izinID, "aksi": "izin"})
	require.True(t, isErr)
	require.Contains(t, text, "izin menulis")

	// putuskan_izin: the same rule as the button, then refuses a second decision.
	_, text, isErr = todoCall(t, agent, ak, "putuskan_izin", map[string]any{"izin_id": izinID, "aksi": "izin"})
	require.False(t, isErr, text)
	_, status, _ := f.usulan(t, 1)
	require.Equal(t, "dikonfirmasi", status)
	_, text, isErr = todoCall(t, agent, ak, "putuskan_izin", map[string]any{"izin_id": izinID, "aksi": "tolak"})
	require.True(t, isErr)
	require.Contains(t, text, "sudah diputuskan")

	// tinjau_kirim_gagal closes one; kirim_ulang_pesan_gagal re-queues the other.
	id0 := kirim[0].(map[string]any)["id"]
	id1 := kirim[1].(map[string]any)["id"]
	out, text, isErr = todoCall(t, agent, ak, "tinjau_kirim_gagal", map[string]any{"pesan_ids": []any{id0}, "aksi": "terkirim"})
	require.False(t, isErr, text)
	require.EqualValues(t, 1, out["ditinjau"])
	out, text, isErr = todoCall(t, agent, ak, "kirim_ulang_pesan_gagal", map[string]any{"pesan_id": id1})
	require.False(t, isErr, text)
	require.NotZero(t, out["pesan_baru_id"])
	var queued int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM wa_outbox WHERE id = ? AND status = 'queued'`, out["pesan_baru_id"]).Scan(&queued))
	require.Equal(t, 1, queued)
	_, text, isErr = todoCall(t, agent, ak, "kirim_ulang_pesan_gagal", map[string]any{"pesan_id": id1})
	require.True(t, isErr, "already resent")
	require.Contains(t, text, "sudah ditinjau")

	out, _, _ = todoCall(t, agent, ak, "todo_admin_kelas", map[string]any{})
	require.Empty(t, todoItemAI(t, out, TodoKirim))
	require.Empty(t, todoItemAI(t, out, TodoIzin))

	// Every call is audited.
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM ai_audit_log WHERE tool IN ('putuskan_izin','tinjau_kirim_gagal','kirim_ulang_pesan_gagal')`).Scan(&n))
	require.GreaterOrEqual(t, n, 4)
}

func TestAIRiayahTulis(t *testing.T) {
	f := izinSetup(t)
	agent := f.todoAgent(t)
	ak := todoPrincipal("admin_kelas", true)

	_, text, isErr := todoCall(t, agent, ak, "tambah_catatan_riayah", map[string]any{"santri_id": 2, "catatan": "Santri minta pindah jadwal ke Ahad pagi"})
	require.False(t, isErr, text)
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM catatan_riayah WHERE target_type = 'santri' AND target_id = 2 AND author_user_id = 1`).Scan(&n))
	require.Equal(t, 1, n)

	// Validation from the service reaches the AI.
	_, text, isErr = todoCall(t, agent, ak, "catat_kontak_riayah", map[string]any{"santri_id": 2, "media": "wa", "jenis": "tindak_lanjut_alpa", "catatan": "ok"})
	require.True(t, isErr, text)
	_, text, isErr = todoCall(t, agent, ak, "catat_kontak_riayah", map[string]any{"santri_id": 2, "media": "merpati"})
	require.True(t, isErr, text)
	_, text, isErr = todoCall(t, agent, ak, "catat_kontak_riayah", map[string]any{"santri_id": 2, "media": "telepon", "catatan": "Menanyakan kabar, insyaAllah hadir pekan depan"})
	require.False(t, isErr, text)

	_, text, isErr = todoCall(t, agent, ak, "ubah_opt_out_santri", map[string]any{"santri_id": 2, "jenis": "pengingat", "berhenti": "ya"})
	require.True(t, isErr, text)
	_, text, isErr = todoCall(t, agent, ak, "ubah_opt_out_santri", map[string]any{"santri_id": 2, "jenis": "pengingat", "berhenti": true})
	require.False(t, isErr, text)
	_, text, isErr = todoCall(t, agent, ak, "ubah_opt_out_santri", map[string]any{"santri_id": 2, "jenis": "rapor", "berhenti": true})
	require.False(t, isErr, text)
	profil, err := NewRiayahSantriService(f.q).GetProfil(models.RiayahViewer{}, 2, f.clock)
	require.NoError(t, err)
	require.True(t, profil.PengingatOptOut)
	require.True(t, profil.RaporOptOut)

	out, text, isErr := todoCall(t, agent, ak, "rapor_riayah_santri", map[string]any{"santri_id": 2, "periode": f.clock.Format("2006-01")})
	require.False(t, isErr, text)
	require.Equal(t, "Budi Dua", out["santri"])
	require.Contains(t, out["link"], fmt.Sprintf("/app/riayah/santri/%d/rapor", 2))

	out, text, isErr = todoCall(t, agent, ak, "tindak_lanjut_alpa", map[string]any{})
	require.False(t, isErr, text)
	require.Equal(t, "perlu", out["status"])
	_, text, isErr = todoCall(t, agent, ak, "selesaikan_tindak_lanjut_alpa", map[string]any{"santri_id": 2, "alasan": "singkat"})
	require.True(t, isErr, text)
}
