package routes

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/handlers"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// admin_kelas prints certificates from the Ijazah Program page, and only
// there: the CRM program page stays closed.
func TestIjazahProgramRoleGuard(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "migrations")))
	_, err = db.Exec(`INSERT INTO produk (id, nama, kategori, track_stok, is_aktif, minimum_stock, harga) VALUES (91, 'SBF', 'program', 0, 1, 0, 0);
		INSERT INTO lead_programs (id, nama, jenis, produk_id) VALUES (92, 'SBF', 'program', 91)`)
	require.NoError(t, err)

	q := queries.NewQuerier(db)
	store := session.New(q, nil, time.Hour)
	userService := services.NewUserService(q)
	svc := services.NewProgramIjazahService(q, t.TempDir())
	leads := services.NewLeadService(q, services.NewSantriService(q, services.NewKelasEngineService(q)))
	h := Handlers{
		Leads:         handlers.NewLeadHandler(leads, store, nil),
		LeadPrograms:  handlers.NewLeadProgramHandler(leads, services.NewLeadProgramService(q), nil, store, nil, LeadSourceEditorRoles),
		ProgramIjazah: handlers.NewProgramIjazahHandler(svc, store, nil),
		IjazahCetak:   handlers.NewIjazahCetakHandler(svc, store, nil),
	}
	app := fiber.New()
	setupIjazahPublicRoutes(app, h.ProgramIjazah, h.IjazahCetak)
	g := app.Group("/app")
	setupIjazahProgramRoutes(g, store, userService, h)
	setupLeadRoutes(g, h, store, userService)

	login := func(role string) string {
		res, err := db.Exec(`INSERT INTO users (email, name, role) VALUES (?, ?, ?)`, role+"@example.test", role, role)
		require.NoError(t, err)
		id, _ := res.LastInsertId()
		sid, now := "session-"+role, time.Now()
		_, err = db.Exec(`INSERT INTO sessions (id, user_id, data, expires_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			sid, id, fmt.Sprintf(`{"user_id":%d,"role":"%s"}`, id, role), now.Add(time.Hour), now, now)
		require.NoError(t, err)
		return sid
	}
	do := func(sid, method, path string) *http.Response {
		req := httptest.NewRequest(method, path, nil)
		if sid != "" {
			req.AddCookie(&http.Cookie{Name: "session_id", Value: sid})
		}
		resp, err := app.Test(req, -1)
		require.NoError(t, err)
		return resp
	}

	const contoh = "/app/ijazah-program/92/contoh/iwq?batch=0"
	for _, role := range []string{"admin_kelas", "cs", "super_admin"} {
		resp := do(login(role), http.MethodGet, contoh)
		require.Equal(t, fiber.StatusOK, resp.StatusCode, role)
		require.Equal(t, "application/pdf", resp.Header.Get("Content-Type"))
	}
	for _, role := range []string{"guru", "keuangan", "koordinator_guru"} {
		sid := login(role)
		require.Equal(t, fiber.StatusForbidden, do(sid, http.MethodGet, contoh).StatusCode, role)
		require.Equal(t, fiber.StatusForbidden, do(sid, http.MethodPost, "/app/ijazah-program/92/guru/iwq").StatusCode, role)
		require.Equal(t, fiber.StatusForbidden, do(sid, http.MethodGet, "/app/ijazah-program/92/guru/iwq/ttd").StatusCode, role)
	}

	// Incomplete teacher data: back to the same batch with a message.
	resp := do("session-admin_kelas", http.MethodGet, "/app/ijazah-program/92/pdf-zip?batch=0")
	require.Equal(t, fiber.StatusSeeOther, resp.StatusCode)
	require.Equal(t, "/app/ijazah-program/92?batch=0", resp.Header.Get("Location"))

	// The CRM program page and its actions stay closed for admin_kelas.
	for _, path := range []string{"/app/leads/program", "/app/leads/program/92", "/app/leads/program/92/ijazah/ekspor", "/app/leads/program/92/ijazah/contoh/iwq"} {
		require.Equal(t, fiber.StatusForbidden, do("session-admin_kelas", http.MethodGet, path).StatusCode, path)
	}
	require.Equal(t, fiber.StatusOK, do("session-cs", http.MethodGet, "/app/leads/program/92/ijazah/contoh/samai").StatusCode)

	require.Equal(t, fiber.StatusNotFound, do("", http.MethodGet, "/ijazah/salah/unduh/samai").StatusCode)
}
