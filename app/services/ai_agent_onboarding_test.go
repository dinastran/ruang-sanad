package services

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func setupAIOnboarding(t *testing.T) *AIAgentService {
	t.Helper()
	s, _, db := setupAIAgent(t)
	jadwal := NewJadwalPenawaranService(s.querier)
	jadwal.now = s.now
	s.SetLayananOnboarding(NewOnboardingService(s.querier), jadwal)

	wibDate := func(d string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", d, onboardingWIB)
		require.NoError(t, err)
		return v
	}
	ctx := context.Background()
	// Agent "now" is 2026-03-15 09:00 WIB.
	require.NoError(t, OpenInitialOnboarding(ctx, s.querier, 1, 3, wibDate("2026-02-20 10:00"))) // H23 → terlambat 16 hari (batas H+7)
	require.NoError(t, OpenInitialOnboarding(ctx, s.querier, 2, 3, wibDate("2026-03-10 10:00"))) // H5 → rawan, sisa 2
	require.NoError(t, OpenInitialOnboarding(ctx, s.querier, 4, 3, wibDate("2026-03-13 10:00"))) // H2 → dalam target
	require.NoError(t, OpenInitialOnboarding(ctx, s.querier, 3, 3, wibDate("2026-03-01 10:00"))) // masuk kelas H9
	for _, st := range []string{
		`UPDATE onboarding_cases SET stage='matching_kelas' WHERE santri_id IN (1,2)`,
		`UPDATE onboarding_cases SET stage='waiting_kuota', pic_user_id=3 WHERE santri_id=4`,
		`INSERT INTO leads (wa_chat_id, santri_id, jadwal_kode, jenis_kelamin) VALUES ('w1', 4, 'selasa-malam', 'P')`,
	} {
		_, err := db.Exec(st)
		require.NoError(t, err, st)
	}
	_, err := db.Exec(`UPDATE onboarding_cases SET stage='masuk_kelas', actual_started_at=? WHERE santri_id=3`, wibDate("2026-03-06 08:00").UTC())
	require.NoError(t, err)
	return s
}

func decodeTool(t *testing.T, s *AIAgentService, role, name, args string) map[string]any {
	t.Helper()
	text, isErr := callTool(t, s, aiPrincipal(role, 1), name, args)
	require.False(t, isErr, text)
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(text), &out), text)
	return out
}

func casesByNama(t *testing.T, out map[string]any) map[string]map[string]any {
	t.Helper()
	res := map[string]map[string]any{}
	for _, c := range out["kasus"].([]any) {
		row := c.(map[string]any)
		res[row["nama"].(string)] = row
	}
	return res
}

func TestAIOnboardingDaftarComputesSLA7Hari(t *testing.T) {
	s := setupAIOnboarding(t)
	out := decodeTool(t, s, "super_admin", "daftar_onboarding", `{}`)
	require.EqualValues(t, 4, out["total"])
	rows := casesByNama(t, out)

	require.Equal(t, "terlambat", rows["Ahmad"]["status_sla"])
	require.EqualValues(t, 23, rows["Ahmad"]["hari_ke"])
	require.EqualValues(t, 16, rows["Ahmad"]["hari_terlambat"])
	require.Equal(t, "2026-02-27", rows["Ahmad"]["batas_mulai_kelas"])

	require.Equal(t, "rawan", rows["Budi"]["status_sla"])
	require.EqualValues(t, 2, rows["Budi"]["sisa_hari_menuju_batas"])

	require.Equal(t, "dalam_target", rows["Dewi"]["status_sla"])
	require.EqualValues(t, 5, rows["Dewi"]["sisa_hari_menuju_batas"])
	require.Equal(t, "selasa-malam", rows["Dewi"]["jadwal_kode"])
	require.Contains(t, rows["Dewi"]["jadwal_pilihan"], "Selasa")
	require.Equal(t, "AdminKelas", rows["Dewi"]["pic"])

	require.Equal(t, "masuk_kelas_tepat_waktu", rows["Citra"]["status_sla"])
	require.EqualValues(t, 5, rows["Citra"]["lama_tunggu_sampai_mulai_hari"])

	// Filters reuse the dashboard definitions.
	out = decodeTool(t, s, "admin_kelas", "daftar_onboarding", `{"status_sla":"terlambat"}`)
	require.EqualValues(t, 1, out["total"])
	out = decodeTool(t, s, "admin_kelas", "daftar_onboarding", `{"status_sla":"rawan"}`)
	require.EqualValues(t, 1, out["total"])
	out = decodeTool(t, s, "admin_kelas", "daftar_onboarding", `{"tahap":"berjalan"}`)
	require.EqualValues(t, 3, out["total"])
	out = decodeTool(t, s, "admin_kelas", "daftar_onboarding", `{"tahap":"masuk_kelas"}`)
	require.EqualValues(t, 1, out["total"])
	out = decodeTool(t, s, "admin_kelas", "daftar_onboarding", `{"tanpa_pic":true,"tahap":"berjalan"}`)
	require.EqualValues(t, 2, out["total"])

	_, isErr := callTool(t, s, aiPrincipal("super_admin", 1), "daftar_onboarding", `{"tahap":"x"}`)
	require.True(t, isErr)
}

func TestAIOnboardingRingkasanAndJadwal(t *testing.T) {
	s := setupAIOnboarding(t)
	out := decodeTool(t, s, "super_admin", "ringkasan_onboarding", `{}`)
	require.Contains(t, out["aturan"], "H+7")
	require.EqualValues(t, 1, out["terlambat"].(map[string]any)["total"])
	require.EqualValues(t, 1, out["rawan"].(map[string]any)["total"])
	require.EqualValues(t, 1, out["per_tahap"].(map[string]any)["masuk_kelas"])

	out = decodeTool(t, s, "super_admin", "kuota_kelas_onboarding", `{}`)
	require.NotNil(t, out["kelas"])

	out = decodeTool(t, s, "admin_kelas", "jadwal_penawaran", `{}`)
	var selasa map[string]any
	for _, j := range out["jadwal"].([]any) {
		if row := j.(map[string]any); row["kode"] == "selasa-malam" {
			selasa = row
		}
	}
	require.NotNil(t, selasa)
	require.EqualValues(t, 1, selasa["onboarding"].(map[string]any)["belum_masuk_kelas"])
	require.EqualValues(t, 2, out["onboarding"].(map[string]any)["berjalan_tanpa_jadwal_crm"])

	// CS sees quotas but not onboarding names/aggregates (mirrors route guards).
	out = decodeTool(t, s, "cs", "jadwal_penawaran", `{"gender":"P","hanya_buka":true}`)
	require.Nil(t, out["onboarding"])
	_, isErr := callTool(t, s, aiPrincipal("cs", 5), "daftar_onboarding", `{}`)
	require.True(t, isErr)
	_, isErr = callTool(t, s, aiPrincipal("keuangan", 2), "jadwal_penawaran", `{}`)
	require.True(t, isErr)
}
