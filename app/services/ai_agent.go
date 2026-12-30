package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// AIAmbang holds the thresholds behind "perlu perhatian" in the AI tools.
// Santri-level flags reuse the riayah engine thresholds (riayah_santri.go) so
// the AI agrees with the Riayah Santri page. Adjust these values here.
type AIAmbang struct {
	KelasPersenHadirMin        float64 // class attendance (hadir+telat) last 30 days below this → flag
	KelasTanpaPertemuanHari    int     // no finished meeting for this many days → flag
	KelasPersenSantriPerhatian float64 // share of students flagged by riayah at/above this → flag
	GuruTSIMin                 float64 // TSI total below this ("Perlu Pembinaan") → flag
	GuruKehadiranForumMin      float64 // pembinaan+rapat attendance % below this (90 days) → flag
	TunggakanHariPrioritas     int64   // overdue days at/above this → santri follow-up flag
}

var DefaultAIAmbang = AIAmbang{
	KelasPersenHadirMin:        riayahBatasPersenHadir,
	KelasTanpaPertemuanHari:    14,
	KelasPersenSantriPerhatian: 30,
	GuruTSIMin:                 70,
	GuruKehadiranForumMin:      75,
	TunggakanHariPrioritas:     30,
}

var (
	ErrAITokenTanpaIzinTulis = errors.New("koneksi ini tidak punya izin menulis; hubungkan ulang (atau buat token) dengan mencentang izin menulis")
	ErrAIToolTidakAda        = errors.New("tool tidak dikenal")
	ErrAIToolDitolak         = errors.New("role Anda tidak memiliki akses ke data ini")
	errAIArgumenInvalid      = errors.New("argumen tidak valid")
)

// aiArgError is a user-facing validation error returned to the AI as-is.
type aiArgError struct{ msg string }

func (e aiArgError) Error() string { return e.msg }
func (e aiArgError) Unwrap() error { return errAIArgumenInvalid }

func aiArgErr(format string, a ...any) error { return aiArgError{fmt.Sprintf(format, a...)} }

type aiToolFunc func(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error)

// AITool describes one MCP tool. Roles mirror the dashboard route guards in
// routes/web.go for the same data.
type AITool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Roles       []string       `json:"-"`
	// Write marks a write tool: it also needs a connection with can_write.
	Write bool `json:"-"`
	// Destructive marks a write tool that changes or removes existing data
	// (MCP destructiveHint); additive tools (buat_*, tambah_*) leave it false.
	Destructive bool `json:"-"`
	run         aiToolFunc
}

func (t AITool) allows(role string) bool {
	for _, r := range t.Roles {
		if r == role {
			return true
		}
	}
	return false
}

type AIAgentService struct {
	querier  *queries.Querier
	overview *OverviewService
	finance  *KeuanganDashboardService
	riayah   *RiayahSantriService
	tsi      *TSIService
	santri   *SantriService
	leads    *LeadService
	metaAds  *MetaAdsService  // nil = Performa Iklan tools answer "belum tersedia"
	metaCAPI *MetaCAPIService // nil = Meta CAPI tool answers "belum tersedia"
	// koordinator / produk back the Koordinator Guru and Produk CRM write
	// tools (SetLayananTulis); nil = those tools are not offered.
	koordinator *KoordinatorService
	produk      *ProductCRMService
	// onboarding / jadwal back the onboarding (SLA H+7) and jadwal
	// penawaran tools (SetLayananOnboarding); nil = those tools are not offered.
	onboarding *OnboardingService
	jadwal     *JadwalPenawaranService
	// sapa backs the Sapa Mahasantri tools (SetLayananSapa); nil = not offered.
	sapa *SapaService
	// todo / izin / outbox / rapor back the Todo Admin Kelas tools and their
	// actions (SetLayananTodo); nil todo = those tools are not offered.
	todo   *TodoAdminKelasService
	izin   *IzinService
	outbox *AdminKelasOutboxService
	rapor  *RaporService
	// bc backs the Broadcast WhatsApp planning tools (SetLayananBroadcast); nil = not offered.
	bc *BroadcastService
	// fitur backs the tools of the newer menus (SetLayananFitur).
	fitur  AILayananFitur
	ambang AIAmbang
	now    func() time.Time
	tools  []AITool
}

func NewAIAgentService(q *queries.Querier, overview *OverviewService, finance *KeuanganDashboardService, riayah *RiayahSantriService, tsi *TSIService, santri *SantriService, leads *LeadService, metaAds *MetaAdsService, metaCAPI *MetaCAPIService) *AIAgentService {
	s := &AIAgentService{querier: q, overview: overview, finance: finance, riayah: riayah, tsi: tsi, santri: santri, leads: leads, metaAds: metaAds, metaCAPI: metaCAPI, ambang: DefaultAIAmbang, now: HariIniRiayah}
	s.tools = s.buildTools()
	return s
}

// Tools returns the read tools the role may call, in a stable order.
func (s *AIAgentService) Tools(role string) []AITool { return s.ToolsFor(role, false) }

// ToolsFor returns the tools the role may call; write tools are included
// only when canWrite (a token with the CRM write permission).
func (s *AIAgentService) ToolsFor(role string, canWrite bool) []AITool {
	out := make([]AITool, 0, len(s.tools))
	for _, t := range s.tools {
		if t.allows(role) && (!t.Write || canWrite) {
			out = append(out, t)
		}
	}
	return out
}

func (s *AIAgentService) toolAllowed(name, role string) bool {
	for _, t := range s.tools {
		if t.Name == name {
			return t.allows(role) && !t.Write
		}
	}
	return false
}

func (s *AIAgentService) toolNames(role string) []string {
	out := []string{}
	for _, t := range s.Tools(role) {
		out = append(out, t.Name)
	}
	return out
}

// AIToolResult is the sanitized JSON text of a tool call. IsError marks a
// result the AI should read as a failure (validation, access, not found).
type AIToolResult struct {
	Text    string
	IsError bool
}

// Call runs one tool for the principal, sanitizes the result and writes an
// audit row. It never returns raw internal errors to the AI.
func (s *AIAgentService) Call(ctx context.Context, p *models.AIPrincipal, name string, rawArgs json.RawMessage) AIToolResult {
	started := time.Now()
	argText := strings.TrimSpace(string(rawArgs))
	if argText == "" || argText == "null" {
		argText = "{}"
	}
	if utf8.RuneCountInString(argText) > 2000 {
		argText = string([]rune(argText)[:2000])
	}
	audit := models.AIAuditEntry{UserID: p.UserID, TokenID: p.TokenID, Tool: name, Arguments: RedactContactText(argText), Status: "ok"}
	result := s.call(ctx, p, name, rawArgs)
	if result.IsError {
		audit.Status = "error"
		audit.Pesan = result.Text
	}
	audit.DurasiMs = time.Since(started).Milliseconds()
	if err := s.querier.InsertAIAudit(ctx, audit); err != nil {
		slog.Error("ai audit insert failed", "error", err, "tool", name)
	}
	return result
}

func (s *AIAgentService) call(ctx context.Context, p *models.AIPrincipal, name string, rawArgs json.RawMessage) AIToolResult {
	var tool *AITool
	for i := range s.tools {
		if s.tools[i].Name == name {
			tool = &s.tools[i]
			break
		}
	}
	if tool == nil {
		return AIToolResult{Text: ErrAIToolTidakAda.Error() + ": " + name, IsError: true}
	}
	if !tool.allows(p.Role) {
		return AIToolResult{Text: ErrAIToolDitolak.Error() + " (tool " + name + ", role " + p.Role + ")", IsError: true}
	}
	if tool.Write && !p.CanWrite {
		return AIToolResult{Text: ErrAITokenTanpaIzinTulis.Error() + " (tool " + name + ")", IsError: true}
	}
	args := aiArgs{}
	if len(rawArgs) > 0 && string(rawArgs) != "null" {
		if err := json.Unmarshal(rawArgs, &args.m); err != nil {
			return AIToolResult{Text: "argumen harus berupa objek JSON", IsError: true}
		}
	}
	out, err := tool.run(ctx, p, args)
	if err != nil {
		var ae aiArgError
		var le LeadInputError
		var fb *FollowupBlock
		switch {
		case errors.As(err, &ae):
			return AIToolResult{Text: ae.msg, IsError: true}
		case errors.As(err, &le):
			return AIToolResult{Text: le.Msg, IsError: true}
		case errors.As(err, &fb):
			return AIToolResult{Text: "follow-up ditolak: " + fb.Msg, IsError: true}
		case errors.Is(err, ErrLeadNotFound):
			return AIToolResult{Text: "lead tidak ditemukan; pakai lead_ref dari daftar_lead", IsError: true}
		case errors.Is(err, ErrRiayahAksesDitolak), errors.Is(err, ErrAIToolDitolak):
			return AIToolResult{Text: err.Error(), IsError: true}
		default:
			slog.Error("ai tool failed", "tool", name, "error", err)
			return AIToolResult{Text: "terjadi kesalahan saat mengambil data; coba lagi atau persempit pertanyaan", IsError: true}
		}
	}
	text, err := SanitizeForAI(out, p.CanReadContact)
	if err != nil {
		slog.Error("ai sanitize failed", "tool", name, "error", err)
		return AIToolResult{Text: "gagal menyiapkan data", IsError: true}
	}
	return AIToolResult{Text: text}
}

// --- argument helpers --------------------------------------------------------

type aiArgs struct{ m map[string]any }

func (a aiArgs) str(key string) string {
	v, ok := a.m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strings.TrimSuffix(fmt.Sprintf("%f", t), ".000000")
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func (a aiArgs) int(key string, def, min, max int64) (int64, error) {
	v, ok := a.m[key]
	if !ok || v == nil {
		return def, nil
	}
	var n int64
	switch t := v.(type) {
	case float64:
		if t != float64(int64(t)) {
			return 0, aiArgErr("%s harus bilangan bulat", key)
		}
		n = int64(t)
	case string:
		if _, err := fmt.Sscanf(strings.TrimSpace(t), "%d", &n); err != nil {
			return 0, aiArgErr("%s harus bilangan bulat", key)
		}
	default:
		return 0, aiArgErr("%s harus bilangan bulat", key)
	}
	if n < min || n > max {
		return 0, aiArgErr("%s harus antara %d dan %d", key, min, max)
	}
	return n, nil
}

func (a aiArgs) enum(key, def string, allowed ...string) (string, error) {
	v := a.str(key)
	if v == "" {
		return def, nil
	}
	for _, x := range allowed {
		if v == x {
			return v, nil
		}
	}
	return "", aiArgErr("%s harus salah satu dari: %s", key, strings.Join(allowed, ", "))
}

func (a aiArgs) bool(key string) bool {
	v, ok := a.m[key].(bool)
	return ok && v
}

func (a aiArgs) month(key string, now time.Time) (string, error) {
	v := a.str(key)
	if v == "" {
		return now.Format("2006-01"), nil
	}
	t, err := time.ParseInLocation("2006-01", v, ZonaWaktuRiayah)
	if err != nil || t.Format("2006-01") != v || v > now.Format("2006-01") || t.Year() < 2000 {
		return "", aiArgErr("%s harus format YYYY-MM dan tidak melewati bulan berjalan", key)
	}
	return v, nil
}

// --- schema helpers ----------------------------------------------------------

func aiSchema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func aiProp(typ, desc string) map[string]any { return map[string]any{"type": typ, "description": desc} }

func aiEnumProp(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

func aiIntProp(desc string, min, max int64) map[string]any {
	return map[string]any{"type": "integer", "description": desc, "minimum": min, "maximum": max}
}

func aiLink(p *models.AIPrincipal, path string) string { return p.BaseURL + path }
