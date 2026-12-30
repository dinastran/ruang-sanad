package routes

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"

	"github.com/maulanashalihin/laju-go/app/handlers"
	"github.com/maulanashalihin/laju-go/app/middlewares"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

// halamanDashboard returns every GET path under /app and /admin, cut at its
// first parameter: /app/santri/:id belongs to /app/santri.
func halamanDashboard(t *testing.T) []string {
	t.Helper()
	h := Handlers{}
	v := reflect.ValueOf(&h).Elem()
	for i := range v.NumField() {
		if v.Field(i).Kind() == reflect.Pointer {
			v.Field(i).Set(reflect.New(v.Field(i).Type().Elem()))
		}
	}
	users := &services.UserService{}
	h.Upload = handlers.NewUploadHandler(&session.Store{}, users, t.TempDir())
	app := fiber.New()
	SetupRoutes(app, h, &session.Store{}, users, nil, &middlewares.CSRFMiddleware{})

	out := []string{}
	for _, r := range app.GetRoutes(true) {
		if r.Method != fiber.MethodGet {
			continue
		}
		path, _, _ := strings.Cut(r.Path, "/:")
		path = strings.TrimSuffix(path, "/")
		if path == "/app" || path == "/admin" || strings.HasPrefix(path, "/app/") || strings.HasPrefix(path, "/admin/") {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// halamanTanpaMenu are endpoints of a page that is already listed: downloads,
// counters, and form options. They show nothing the page does not show.
func halamanTanpaMenu(path string) bool {
	return slices.Contains([]string{"/export", "/template", "/jumlah"}, path[strings.LastIndex(path, "/"):])
}

// Every dashboard page needs an MCP tool or a written reason for not having
// one. If this test fails after adding a menu: add its tool and list it in
// services.AICakupanMenu (AGENTS.md, "Tool MCP").
func TestSetiapHalamanPunyaToolMCPAtauAlasan(t *testing.T) {
	halaman := halamanDashboard(t)
	require.Greater(t, len(halaman), 50, "daftar halaman tidak terbaca")

	terpakai := map[string]bool{}
	cakup := func(path string) bool {
		ada := false
		for _, c := range services.AICakupanMenu {
			akar, subtree := strings.CutSuffix(c.Jalur, "/*")
			if path == akar || (subtree && strings.HasPrefix(path, akar+"/")) {
				terpakai[c.Jalur], ada = true, true
			}
		}
		return ada
	}
	belum := []string{}
	for _, path := range halaman {
		if !cakup(path) && !halamanTanpaMenu(path) {
			belum = append(belum, path)
		}
	}
	require.Empty(t, belum, "halaman tanpa tool MCP dan tanpa alasan; daftarkan di services.AICakupanMenu")

	for _, c := range services.AICakupanMenu {
		require.True(t, terpakai[c.Jalur], "%s terdaftar di AICakupanMenu tetapi halamannya tidak ada lagi", c.Jalur)
	}
}

func TestCakupanMenuCocokDenganToolMCP(t *testing.T) {
	tool := map[string]bool{}
	for _, x := range services.AISemuaTool() {
		require.False(t, tool[x.Name], "nama tool ganda: %s", x.Name)
		tool[x.Name] = true
	}
	require.Greater(t, len(tool), 80)

	terdaftar, jalur := map[string]bool{services.AIToolPanduan: true}, map[string]bool{}
	for _, c := range services.AICakupanMenu {
		require.NotEmpty(t, c.Menu, c.Jalur)
		require.False(t, jalur[c.Jalur], "jalur ganda: %s", c.Jalur)
		jalur[c.Jalur] = true
		require.NotEqual(t, len(c.Tool) == 0, strings.TrimSpace(c.Alasan) == "", "%s: isi Tool atau Alasan, salah satu saja", c.Jalur)
		for _, nama := range c.Tool {
			require.True(t, tool[nama], "%s menyebut tool yang tidak ada: %s", c.Jalur, nama)
			terdaftar[nama] = true
		}
	}
	for nama := range tool {
		require.True(t, terdaftar[nama], "tool %s belum dicantumkan di menu mana pun di AICakupanMenu", nama)
	}
}
