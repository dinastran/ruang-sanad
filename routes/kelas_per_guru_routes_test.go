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

// Per Guru lists santri names, so it is open to the same roles as the Kelas
// menu only, and must not be swallowed by /kelas/:id.
func TestKelasPerGuruRoleGuard(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "migrations")))

	q := queries.NewQuerier(db)
	store := session.New(q, nil, time.Hour)
	users := services.NewUserService(q)
	t.Chdir(t.TempDir()) // the upload handler creates its folders in the working directory
	inertia := services.NewInertiaService(services.NewAssetService("", "", false), store)
	app := fiber.New()
	setupAppRoutes(app, Handlers{
		Upload:       handlers.NewUploadHandler(store, users, "uploads"),
		KelasPerGuru: handlers.NewKelasPerGuruHandler(services.NewKelasService(q), store, inertia),
	}, store, users, SetupCSRFMiddleware("rahasia-uji", false))

	for i, tc := range []struct {
		role string
		want int
	}{
		{"admin_kelas", 200}, {"super_admin", 200},
		{"cs", 403}, {"guru", 403}, {"koordinator_guru", 403}, {"keuangan", 403},
	} {
		now := time.Now()
		_, err := db.Exec(`INSERT INTO users (id, email, name, role) VALUES (?, ?, ?, ?)`, i+1, tc.role+"@example.test", tc.role, tc.role)
		require.NoError(t, err)
		sid := "sid-" + tc.role
		_, err = db.Exec(`INSERT INTO sessions (id, user_id, data, expires_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			sid, i+1, fmt.Sprintf(`{"user_id":%d,"role":"%s"}`, i+1, tc.role), now.Add(time.Hour), now, now)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodGet, "/app/kelas/per-guru", nil)
		req.AddCookie(&http.Cookie{Name: "session_id", Value: sid})
		req.Header.Set("X-Inertia", "true")
		resp, err := app.Test(req, -1)
		require.NoError(t, err)
		resp.Body.Close()
		require.Equal(t, tc.want, resp.StatusCode, tc.role)
	}
}
