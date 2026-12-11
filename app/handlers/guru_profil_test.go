package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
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

// Supporting documents are private: a guru reaches only their own, a
// koordinator reaches any, and nobody gets them from /storage.
func TestGuruDokumenAkses(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	pw := hashPW(t, "password123")
	for _, st := range []string{
		fmt.Sprintf(`INSERT INTO users (id,email,name,password,role) VALUES (1,'a@x.id','Guru A','%s','guru'),(2,'b@x.id','Guru B','%s','guru'),(3,'k@x.id','Koor','%s','koordinator_guru')`, pw, pw, pw),
		`INSERT INTO guru (id,nama,user_id,is_aktif) VALUES (10,'Guru A',1,1),(20,'Guru B',2,1)`,
	} {
		_, err := db.Exec(st)
		require.NoError(t, err, st)
	}

	q := queries.NewQuerier(db)
	store := session.New(q, nil, time.Hour)
	inertia := services.NewInertiaService(services.NewAssetService("", "", false), store)
	auth := NewAuthHandler(services.NewAuthService(q, services.AuthServiceConfig{SessionSecret: "test-secret-32-chars-long-for-testing!!"}), store, inertia)
	dir := t.TempDir()
	h := NewGuruProfilHandler(services.NewGuruProfilService(q, filepath.Join(dir, "foto"), filepath.Join(dir, "dokumen")), services.NewGuruService(q), store, inertia)
	users := services.NewUserService(q)
	app := fiber.New()
	app.Post("/login", middlewares.Guest(store), auth.Login)
	p := app.Group("/app", middlewares.AuthRequired(store))
	koor := middlewares.RoleRequired(store, users, "koordinator_guru", "super_admin")
	guru := middlewares.RoleRequired(store, users, "guru", "admin_kelas", "super_admin")
	p.Put("/koordinator-guru/guru/:id/profil", koor, h.Simpan)
	p.Post("/koordinator-guru/guru/:id/dokumen", koor, h.UnggahDokumen)
	p.Get("/koordinator-guru/guru/:id/dokumen/:did", koor, h.BukaDokumen)
	p.Put("/guru/profil", guru, h.SimpanSaya)
	p.Post("/guru/profil/dokumen", guru, h.UnggahDokumenSaya)
	p.Get("/guru/profil/dokumen/:did", guru, h.BukaDokumenSaya)

	login := func(email string) *http.Cookie {
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"`+email+`","password":"password123"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		resp.Body.Close()
		for _, c := range resp.Cookies() {
			if c.Name == "session_id" {
				return c
			}
		}
		t.Fatal("no session")
		return nil
	}
	a, b, k := login("a@x.id"), login("b@x.id"), login("k@x.id")

	do := func(c *http.Cookie, method, path string, body io.Reader, ctype string) *http.Response {
		req := httptest.NewRequest(method, path, body)
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		req.AddCookie(c)
		resp, err := app.Test(req)
		require.NoError(t, err)
		return resp
	}
	unggah := func(c *http.Cookie, path, jenis string, isi []byte) *http.Response {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("jenis", jenis)
		fw, _ := w.CreateFormFile("file", "ijazah.pdf")
		_, _ = fw.Write(isi)
		_ = w.Close()
		return do(c, http.MethodPost, path, &buf, w.FormDataContentType())
	}
	pdf := []byte("%PDF-1.4 ijazah")

	resp := unggah(a, "/app/guru/profil/dokumen", "ijazah", pdf)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var out struct{ ID int64 }
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	resp.Body.Close()

	resp = do(a, http.MethodGet, fmt.Sprintf("/app/guru/profil/dokumen/%d", out.ID), nil, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "application/pdf", resp.Header.Get("Content-Type"))
	require.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.Equal(t, pdf, got)

	resp = do(b, http.MethodGet, fmt.Sprintf("/app/guru/profil/dokumen/%d", out.ID), nil, "")
	require.Equal(t, http.StatusNotFound, resp.StatusCode, "another guru's document")
	resp.Body.Close()
	resp = do(b, http.MethodGet, fmt.Sprintf("/app/koordinator-guru/guru/10/dokumen/%d", out.ID), nil, "")
	require.NotEqual(t, http.StatusOK, resp.StatusCode, "guru cannot use the koordinator route")
	resp.Body.Close()
	resp = do(k, http.MethodGet, fmt.Sprintf("/app/koordinator-guru/guru/10/dokumen/%d", out.ID), nil, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
	resp = do(k, http.MethodGet, fmt.Sprintf("/app/koordinator-guru/guru/20/dokumen/%d", out.ID), nil, "")
	require.Equal(t, http.StatusNotFound, resp.StatusCode, "document id must belong to the guru in the URL")
	resp.Body.Close()

	resp = unggah(a, "/app/guru/profil/dokumen", "cv", []byte("<html><script>alert(1)</script></html>"))
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode, "HTML is rejected")
	resp.Body.Close()

	// The guru saves their own profile; an invalid one is flashed back.
	resp = do(a, http.MethodPut, "/app/guru/profil", strings.NewReader(`{"tempat_lahir":"Garut","hafalan_juz":5,"bahasa":[{"bahasa":"Arab","tingkat":"pasif"}]}`), "application/json")
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	require.Equal(t, "/app/guru/profil", resp.Header.Get("Location"))
	resp.Body.Close()
	var tempat string
	require.NoError(t, db.QueryRow(`SELECT tempat_lahir FROM guru_profil WHERE guru_id = 10`).Scan(&tempat))
	require.Equal(t, "Garut", tempat)
	resp = do(a, http.MethodPut, "/app/guru/profil", strings.NewReader(`{"hafalan_juz":31}`), "application/json")
	require.Equal(t, "/app/guru/profil", resp.Header.Get("Location"))
	resp.Body.Close()
	require.NoError(t, db.QueryRow(`SELECT tempat_lahir FROM guru_profil WHERE guru_id = 10`).Scan(&tempat))
	require.Equal(t, "Garut", tempat, "invalid profile not saved")
}

// Recitation recordings: only koordinator/super admin reach them; the player
// gets byte ranges and the sniffed audio type; ?unduh=1 downloads.
func TestGuruRekamanAkses(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.Up(db, filepath.Join("..", "..", "migrations")))
	pw := hashPW(t, "password123")
	for _, st := range []string{
		fmt.Sprintf(`INSERT INTO users (id,email,name,password,role) VALUES (1,'a@x.id','Guru A','%s','guru'),(3,'k@x.id','Koor','%s','koordinator_guru')`, pw, pw),
		`INSERT INTO guru (id,nama,user_id,is_aktif) VALUES (10,'Guru A',1,1),(20,'Guru B',NULL,1)`,
	} {
		_, err := db.Exec(st)
		require.NoError(t, err, st)
	}

	q := queries.NewQuerier(db)
	store := session.New(q, nil, time.Hour)
	inertia := services.NewInertiaService(services.NewAssetService("", "", false), store)
	auth := NewAuthHandler(services.NewAuthService(q, services.AuthServiceConfig{SessionSecret: "test-secret-32-chars-long-for-testing!!"}), store, inertia)
	dir := t.TempDir()
	h := NewGuruProfilHandler(services.NewGuruProfilService(q, filepath.Join(dir, "foto"), filepath.Join(dir, "dokumen")), services.NewGuruService(q), store, inertia)
	users := services.NewUserService(q)
	app := fiber.New()
	app.Post("/login", middlewares.Guest(store), auth.Login)
	p := app.Group("/app", middlewares.AuthRequired(store))
	koor := middlewares.RoleRequired(store, users, "koordinator_guru", "super_admin")
	p.Post("/koordinator-guru/guru/:id/rekaman", koor, h.UnggahRekaman)
	p.Get("/koordinator-guru/guru/:id/rekaman/:rid", koor, h.BukaRekaman)
	p.Delete("/koordinator-guru/guru/:id/rekaman/:rid", koor, h.HapusRekaman)
	p.Get("/koordinator-guru/guru/:id/dokumen/:did", koor, h.BukaDokumen)

	login := func(email string) *http.Cookie {
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"`+email+`","password":"password123"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		resp.Body.Close()
		for _, c := range resp.Cookies() {
			if c.Name == "session_id" {
				return c
			}
		}
		t.Fatal("no session")
		return nil
	}
	a, k := login("a@x.id"), login("k@x.id")

	do := func(c *http.Cookie, method, path string, body io.Reader, hdr map[string]string) *http.Response {
		req := httptest.NewRequest(method, path, body)
		for key, v := range hdr {
			req.Header.Set(key, v)
		}
		req.AddCookie(c)
		resp, err := app.Test(req)
		require.NoError(t, err)
		return resp
	}
	unggah := func(c *http.Cookie, path string, isi []byte) *http.Response {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("keterangan", "Al-Fatihah")
		fw, _ := w.CreateFormFile("file", "PTT-WA0003.opus")
		_, _ = fw.Write(isi)
		_ = w.Close()
		return do(c, http.MethodPost, path, &buf, map[string]string{"Content-Type": w.FormDataContentType()})
	}
	ogg := []byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00OpusHead 0123456789")

	resp := unggah(a, "/app/koordinator-guru/guru/10/rekaman", ogg)
	require.NotEqual(t, http.StatusOK, resp.StatusCode, "a guru cannot use the koordinator route")
	resp.Body.Close()
	resp = unggah(k, "/app/koordinator-guru/guru/10/rekaman", []byte("<html><script>alert(1)</script></html>"))
	require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode, "non-audio is rejected")
	resp.Body.Close()

	resp = unggah(k, "/app/koordinator-guru/guru/10/rekaman", ogg)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var out struct {
		ID      int64
		Rekaman []struct{ ID int64 }
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	resp.Body.Close()
	require.Len(t, out.Rekaman, 1)
	path := fmt.Sprintf("/app/koordinator-guru/guru/10/rekaman/%d", out.ID)

	resp = do(k, http.MethodGet, path, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "audio/ogg", resp.Header.Get("Content-Type"))
	require.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	require.True(t, strings.HasPrefix(resp.Header.Get("Content-Disposition"), "inline;"))
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.Equal(t, ogg, got)

	resp = do(k, http.MethodGet, path, nil, map[string]string{"Range": "bytes=0-3"})
	require.Equal(t, http.StatusPartialContent, resp.StatusCode, "players need byte ranges")
	require.Equal(t, "audio/ogg", resp.Header.Get("Content-Type"))
	got, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	require.Equal(t, []byte("OggS"), got)

	resp = do(k, http.MethodGet, path+"?unduh=1", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Content-Disposition"), "attachment;")
	require.Contains(t, resp.Header.Get("Content-Disposition"), "PTT-WA0003.opus")
	resp.Body.Close()

	resp = do(a, http.MethodGet, path, nil, nil)
	require.NotEqual(t, http.StatusOK, resp.StatusCode, "a guru cannot play it from the koordinator route")
	resp.Body.Close()
	resp = do(k, http.MethodGet, fmt.Sprintf("/app/koordinator-guru/guru/20/rekaman/%d", out.ID), nil, nil)
	require.Equal(t, http.StatusNotFound, resp.StatusCode, "recording id must belong to the guru in the URL")
	resp.Body.Close()
	resp = do(k, http.MethodGet, fmt.Sprintf("/app/koordinator-guru/guru/10/dokumen/%d", out.ID), nil, nil)
	require.Equal(t, http.StatusNotFound, resp.StatusCode, "a recording is not served as a document")
	resp.Body.Close()

	resp = do(k, http.MethodDelete, path, nil, nil)
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	resp.Body.Close()
	resp = do(k, http.MethodGet, path, nil, nil)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp.Body.Close()
}
