package session

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/stretchr/testify/require"
)

// Fiber memakai ulang buffer request, sehingga string dari c.Cookies() dan
// c.Get() berubah isi pada request berikutnya. Bila string itu tersimpan di
// cache sesi, cookie seorang user bisa menunjuk ke sesi user lain.
func TestSesiTidakTertukarAntarUser(t *testing.T) {
	const jumlahUser = 60

	st := siapkan(t)
	st.app.Get("/simpan", func(c *fiber.Ctx) error {
		sess, err := st.store.Get(c)
		if err != nil {
			return err
		}
		if err := sess.Save(); err != nil {
			return err
		}
		return c.JSON(fiber.Map{"uid": sess.Get("user_id")})
	})

	cookie := make(map[int]string, jumlahUser)
	for uid := 1; uid <= jumlahUser; uid++ {
		if uid > 1 {
			_, err := st.db.Exec("INSERT INTO users (id, email, name, role) VALUES (?, ?, ?, 'user')", uid, fmt.Sprintf("u%d@test.local", uid), fmt.Sprintf("U%d", uid))
			require.NoError(t, err)
		}
		id, err := generateSessionID()
		require.NoError(t, err)
		data, err := json.Marshal(SessionData{UserID: int64(uid), Email: fmt.Sprintf("u%d@test.local", uid), Role: "user"})
		require.NoError(t, err)
		require.NoError(t, st.q.CreateSession(context.Background(), &queries.Session{ID: id, UserID: int64(uid), Data: string(data), ExpiresAt: time.Now().Add(ttl30)}))
		cookie[uid] = id
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = st.app.Listener(ln) }()
	t.Cleanup(func() { _ = st.app.Shutdown() })

	// Satu koneksi keep-alive, seperti koneksi reverse proxy ke aplikasi:
	// semua user lewat buffer request yang sama.
	conn, err := net.Dial("tcp", ln.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(30*time.Second)))
	rd := bufio.NewReader(conn)

	for putaran, path := range []string{"/", "/", "/simpan", "/"} {
		for uid := 1; uid <= jumlahUser; uid++ {
			_, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: test.local\r\nCookie: session_id=%s\r\n\r\n", path, cookie[uid])
			require.NoError(t, err)
			resp, err := http.ReadResponse(rd, nil)
			require.NoError(t, err)
			var out struct {
				UID int `json:"uid"`
			}
			err = json.NewDecoder(resp.Body).Decode(&out)
			_ = resp.Body.Close()
			require.NoError(t, err)
			require.Equal(t, uid, out.UID, "putaran %d (%s): cookie user %d membuka sesi user %d", putaran+1, path, uid, out.UID)
		}
	}
}

// Baris yang sempat ditimpa identitas user lain tidak boleh tetap dipakai:
// kolom user_id ditulis saat login dan tidak pernah diubah.
func TestSesiTertukarDiDatabaseDitolak(t *testing.T) {
	st := siapkan(t)
	data, err := json.Marshal(SessionData{UserID: 2, Email: "b@test.local", Role: "super_admin"})
	require.NoError(t, err)
	require.NoError(t, st.q.CreateSession(context.Background(), &queries.Session{ID: "tertukar", UserID: 1, Data: string(data), ExpiresAt: time.Now().Add(ttl30)}))

	uid, _ := st.minta(t, "tertukar", uaChrome130Android)
	require.Nil(t, uid)
	_, err = st.q.GetSessionByID(context.Background(), "tertukar")
	require.ErrorIs(t, err, queries.ErrSessionNotFound)
}
