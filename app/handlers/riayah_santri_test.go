package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/middlewares"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

type riayahHandlerFixture struct {
	app     *fiber.App
	db      *sql.DB
	santriA int64
}

func setupRiayahHandler(t *testing.T) *riayahHandlerFixture {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))

	insertUser := func(email, role string) int64 {
		res, err := db.Exec(`INSERT INTO users (email, name, password, role) VALUES (?, ?, ?, ?)`, email, email, hashPW(t, "password123"), role)
		require.NoError(t, err)
		id, err := res.LastInsertId()
		require.NoError(t, err)
		return id
	}
	insertGuru := func(userID int64) int64 {
		res, err := db.Exec(`INSERT INTO guru (nama, user_id, is_aktif) VALUES (?, ?, 1)`, fmt.Sprintf("Guru %d", userID), userID)
		require.NoError(t, err)
		id, err := res.LastInsertId()
		require.NoError(t, err)
		return id
	}
	guruA := insertGuru(insertUser("guru-a@example.com", "guru"))
	insertGuru(insertUser("guru-b@example.com", "guru"))
	insertUser("koordinator@example.com", "koordinator_guru")
	insertUser("admin-kelas@example.com", "admin_kelas")

	res, err := db.Exec(`INSERT INTO kelas (kunci_kelas, angkatan, tipe, jenis_kelamin, level, frekuensi, jadwal, sub_index, nama_kelas, guru_id, kapasitas, jumlah_santri) VALUES ('RA', '2026', 'Reguler', 'L', 'Dasar', '1x/pekan', 'Senin', 1, 'Kelas A', ?, 20, 1)`, guruA)
	require.NoError(t, err)
	kelasA, err := res.LastInsertId()
	require.NoError(t, err)
	res, err = db.Exec(`INSERT INTO santri (nama, kelas_id, status) VALUES ('Santri A', ?, 'aktif')`, kelasA)
	require.NoError(t, err)
	santriA, err := res.LastInsertId()
	require.NoError(t, err)

	q := queries.NewQuerier(db)
	store := session.New(q, nil, time.Hour)
	inertia := services.NewInertiaService(services.NewAssetService("", "", false), store)
	userService := services.NewUserService(q)
	auth := NewAuthHandler(services.NewAuthService(q, services.AuthServiceConfig{SessionSecret: "test-secret-32-chars-long-for-testing!!"}), store, inertia)
	h := NewRiayahSantriHandler(services.NewGuruService(q), services.NewRiayahSantriService(q), store, inertia)

	app := fiber.New()
	app.Post("/login", middlewares.Guest(store), auth.Login)
	protected := app.Group("/app", middlewares.AuthRequired(store))
	// Mirrors routes/web.go (fase 5): riayah lives under /app/riayah; guru reads only.
	readRole := middlewares.RoleRequired(store, userService, "guru", "admin_kelas", "super_admin", "koordinator_guru")
	writeRole := middlewares.RoleRequired(store, userService, "admin_kelas", "super_admin")
	protected.Get("/riayah", readRole, h.Index)
	protected.Get("/riayah/santri/:sid", readRole, h.Profil)
	protected.Get("/riayah/santri/:sid/rapor", readRole, h.Rapor)
	protected.Post("/riayah/santri/:sid/catatan", writeRole, h.CatatanCreate)
	protected.Post("/riayah/santri/:sid/kontak", writeRole, h.KontakCreate)
	protected.Put("/riayah/santri/:sid/rapor-opt-out", writeRole, h.RaporOptOut)
	protected.Put("/riayah/santri/:sid/pengingat-opt-out", writeRole, h.PengingatOptOut)
	protected.Get("/guru/riayah", h.LamaIndex)
	protected.Get("/guru/santri/:sid", h.LamaProfil)
	protected.Get("/guru/santri/:sid/rapor", h.LamaRapor)

	return &riayahHandlerFixture{app: app, db: db, santriA: santriA}
}

func (f *riayahHandlerFixture) login(t *testing.T, email string) *http.Cookie {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(fmt.Sprintf(`{"email":%q,"password":"password123"}`, email)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := f.app.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name == "session_id" {
			return c
		}
	}
	t.Fatalf("login %s tidak menghasilkan session", email)
	return nil
}

func (f *riayahHandlerFixture) do(t *testing.T, cookie *http.Cookie, method, path, body string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.AddCookie(cookie)
	req.Header.Set("X-Inertia", "true")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := f.app.Test(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func inertiaPage(t *testing.T, resp *http.Response) (string, map[string]any) {
	t.Helper()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var page struct {
		Component string         `json:"component"`
		Props     map[string]any `json:"props"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&page))
	return page.Component, page.Props
}

func TestRiayahSantriKoordinatorHanyaMembaca(t *testing.T) {
	f := setupRiayahHandler(t)
	cookie := f.login(t, "koordinator@example.com")

	component, props := inertiaPage(t, f.do(t, cookie, http.MethodGet, "/app/riayah", ""))
	require.Equal(t, "guru/RiayahSantri", component)
	require.Equal(t, false, props["can_write"])
	require.Len(t, props["santri"], 1)

	component, _ = inertiaPage(t, f.do(t, cookie, http.MethodGet, fmt.Sprintf("/app/riayah/santri/%d", f.santriA), ""))
	require.Equal(t, "guru/SantriProfil", component)
	component, props = inertiaPage(t, f.do(t, cookie, http.MethodGet, fmt.Sprintf("/app/riayah/santri/%d/rapor", f.santriA), ""))
	require.Equal(t, "guru/RaporSantri", component)
	require.Equal(t, false, props["can_write"])

	resp := f.do(t, cookie, http.MethodPost, fmt.Sprintf("/app/riayah/santri/%d/catatan", f.santriA), `{"catatan":"tidak boleh"}`)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp = f.do(t, cookie, http.MethodPost, fmt.Sprintf("/app/riayah/santri/%d/kontak", f.santriA), `{"media":"wa"}`)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

// G-01: guru only reads riayah of their own class; writing is Admin Kelas'.
func TestRiayahSantriGuruHanyaMembacaKelasnya(t *testing.T) {
	f := setupRiayahHandler(t)
	profil := fmt.Sprintf("/app/riayah/santri/%d", f.santriA)

	guruB := f.login(t, "guru-b@example.com")
	resp := f.do(t, guruB, http.MethodGet, profil, "")
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	require.Equal(t, "/app/riayah", resp.Header.Get("Location"))

	guruA := f.login(t, "guru-a@example.com")
	component, props := inertiaPage(t, f.do(t, guruA, http.MethodGet, profil, ""))
	require.Equal(t, "guru/SantriProfil", component)
	require.Equal(t, false, props["can_write"])
	resp = f.do(t, guruA, http.MethodPost, profil+"/catatan", `{"catatan":"Alhamdulillah mulai lancar"}`)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp = f.do(t, guruA, http.MethodPost, profil+"/kontak", `{"media":"wa"}`)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp = f.do(t, guruA, http.MethodPut, profil+"/rapor-opt-out", `{"opt_out":true}`)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

// An empty body must not silently turn the automatic report back on.
func TestRiayahRaporOptOutWajibDiisi(t *testing.T) {
	f := setupRiayahHandler(t)
	profil := fmt.Sprintf("/app/riayah/santri/%d", f.santriA)
	ak := f.login(t, "admin-kelas@example.com")
	_, err := f.db.Exec(`UPDATE santri SET rapor_opt_out = 1 WHERE id = ?`, f.santriA)
	require.NoError(t, err)
	for _, body := range []string{`{}`, `{"opt_out":null}`} {
		resp := f.do(t, ak, http.MethodPut, profil+"/rapor-opt-out", body)
		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		var opt int
		require.NoError(t, f.db.QueryRow(`SELECT rapor_opt_out FROM santri WHERE id = ?`, f.santriA).Scan(&opt))
		require.Equal(t, 1, opt, body)
	}
}

// G-02: Admin Kelas writes riayah at the new address; old links redirect.
func TestRiayahSantriAdminKelasDanLinkLama(t *testing.T) {
	f := setupRiayahHandler(t)
	profil := fmt.Sprintf("/app/riayah/santri/%d", f.santriA)
	ak := f.login(t, "admin-kelas@example.com")

	component, props := inertiaPage(t, f.do(t, ak, http.MethodGet, profil, ""))
	require.Equal(t, "guru/SantriProfil", component)
	require.Equal(t, true, props["can_write"])
	resp := f.do(t, ak, http.MethodPost, profil+"/catatan", `{"catatan":"Sudah ditelepon"}`)
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	require.Equal(t, profil, resp.Header.Get("Location"))
	resp = f.do(t, ak, http.MethodPost, profil+"/kontak?kembali=/app/riayah", `{"media":"telepon","catatan":"Menanyakan kabar"}`)
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	require.Equal(t, "/app/riayah", resp.Header.Get("Location"))
	var jumlah int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM riayah_kontak WHERE santri_id = ?`, f.santriA).Scan(&jumlah))
	require.Equal(t, 1, jumlah)

	resp = f.do(t, ak, http.MethodPut, profil+"/rapor-opt-out", `{"opt_out":true}`)
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	var opt int
	require.NoError(t, f.db.QueryRow(`SELECT rapor_opt_out FROM santri WHERE id = ?`, f.santriA).Scan(&opt))
	require.Equal(t, 1, opt)
	_, props = inertiaPage(t, f.do(t, ak, http.MethodGet, profil, ""))
	require.Equal(t, true, props["profil"].(map[string]any)["rapor_opt_out"])

	for lama, baru := range map[string]string{
		"/app/guru/riayah?filter=kontak":                    "/app/riayah?filter=kontak",
		fmt.Sprintf("/app/guru/santri/%d", f.santriA):       profil,
		fmt.Sprintf("/app/guru/santri/%d/rapor", f.santriA): profil + "/rapor",
	} {
		resp = f.do(t, ak, http.MethodGet, lama, "")
		require.Equal(t, http.StatusMovedPermanently, resp.StatusCode, lama)
		require.Equal(t, baru, resp.Header.Get("Location"), lama)
	}
}

// P-02: Admin Kelas turns reminders off for one santri from the profile.
func TestRiayahPengingatOptOut(t *testing.T) {
	f := setupRiayahHandler(t)
	profil := fmt.Sprintf("/app/riayah/santri/%d", f.santriA)
	ak := f.login(t, "admin-kelas@example.com")
	resp := f.do(t, ak, http.MethodPut, profil+"/pengingat-opt-out", `{}`)
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	var opt int
	require.NoError(t, f.db.QueryRow(`SELECT pengingat_opt_out FROM santri WHERE id = ?`, f.santriA).Scan(&opt))
	require.Zero(t, opt, "an empty body changes nothing")
	resp = f.do(t, ak, http.MethodPut, profil+"/pengingat-opt-out", `{"opt_out":true}`)
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	require.NoError(t, f.db.QueryRow(`SELECT pengingat_opt_out FROM santri WHERE id = ?`, f.santriA).Scan(&opt))
	require.Equal(t, 1, opt)
	_, props := inertiaPage(t, f.do(t, ak, http.MethodGet, profil, ""))
	require.Equal(t, true, props["profil"].(map[string]any)["pengingat_opt_out"])

	guruA := f.login(t, "guru-a@example.com")
	resp = f.do(t, guruA, http.MethodPut, profil+"/pengingat-opt-out", `{"opt_out":false}`)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}
