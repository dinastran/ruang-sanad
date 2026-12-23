package services

import (
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/stretchr/testify/require"
)

// GOWA's /send/image and /send/video read the Content-Type of the uploaded
// part itself and refuse application/octet-stream ("your video type is not
// allowed"), so each part must carry the file's real MIME.
func TestBroadcastGowaMediaContentType(t *testing.T) {
	cases := []struct {
		req                      GowaMediaRequest
		path, field, contentType string
	}{
		{GowaMediaRequest{Jenis: "video", NamaFile: "Video WhatsApp 2026-12-13 at 06.50.56.mp4", Mime: "video/mp4"}, "/send/video", "video", "video/mp4"},
		{GowaMediaRequest{Jenis: "gambar", NamaFile: "brosur.PNG"}, "/send/image", "image", "image/png"},
		{GowaMediaRequest{Jenis: "file", NamaFile: "jadwal.pdf", Mime: "application/pdf"}, "/send/file", "file", "application/pdf"},
	}
	for _, tc := range cases {
		t.Run(tc.req.Jenis, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, tc.path, r.URL.Path)
				_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				require.NoError(t, err)
				mr := multipart.NewReader(r.Body, params["boundary"])
				fields := map[string]string{}
				var fileType, fileName string
				var fileData []byte
				for {
					p, err := mr.NextPart()
					if err == io.EOF {
						break
					}
					require.NoError(t, err)
					b, _ := io.ReadAll(p)
					if p.FileName() != "" {
						require.Equal(t, tc.field, p.FormName())
						fileType, fileName, fileData = p.Header.Get("Content-Type"), p.FileName(), b
						continue
					}
					fields[p.FormName()] = string(b)
				}
				require.Equal(t, tc.contentType, fileType)
				require.Equal(t, tc.req.NamaFile, fileName)
				require.Equal(t, "isi-berkas", string(fileData))
				require.Equal(t, "628123456789@s.whatsapp.net", fields["phone"])
				require.Equal(t, "Halo", fields["caption"])
				_, _ = w.Write([]byte(`{"code":"SUCCESS","results":{"message_id":"m1"}}`))
			}))
			defer srv.Close()
			c := NewGowaAPIClient(srv.URL+"/", "gwa_key")
			r := tc.req
			r.DeviceID, r.Phone, r.Caption, r.Data = "cs-ai", "628123456789", "Halo", []byte("isi-berkas")
			res, err := c.SendMedia(context.Background(), r)
			require.NoError(t, err)
			require.Equal(t, "m1", res.MessageID)
		})
	}
}

// A broadcast sends its video with the MIME stored at upload; WebP images,
// which GOWA's /send/image refuses, are no longer accepted.
func TestBroadcastMediaVideoDanWebp(t *testing.T) {
	f := setupBroadcast(t)
	ctx := context.Background()
	f.exec(t, `INSERT INTO leads (wa_chat_id, phone, nama) VALUES ('628100000001@s.whatsapp.net', '628100000001', 'A')`)
	id := f.buat(t, models.BroadcastInput{Varian: []string{"Video {nama}"}, Filter: models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}}})
	mp4 := append([]byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), make([]byte, 64)...)
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), make([]byte, 64)...)
	require.ErrorIs(t, f.svc.SimpanMedia(ctx, id, "brosur.webp", webp), ErrBroadcastInvalid)
	require.NoError(t, f.svc.SimpanMedia(ctx, id, "Video WhatsApp 2026-12-13 at 06.50.56.mp4", mp4))
	_, err := f.svc.Jadwalkan(ctx, id, 0, false)
	require.NoError(t, err)
	f.tickSampai(t, f.clock.Add(2*time.Minute))
	require.Len(t, f.gw.media, 1)
	require.Equal(t, "video", f.gw.media[0].Jenis)
	require.Equal(t, "video/mp4", f.gw.media[0].Mime)
	require.Equal(t, "terkirim", f.penerima(t, id)[0].Status)

	// A WebP attached before this change is stopped before it reaches GOWA.
	lama := f.buat(t, models.BroadcastInput{Varian: []string{"Brosur"}, Filter: models.BroadcastFilter{Lead: models.BroadcastLeadFilter{Aktif: true}}})
	_, err = f.db.Exec(`UPDATE broadcasts SET media_jenis = 'gambar', media_path = 'x.webp', media_nama = 'brosur.webp', media_mime = 'image/webp', media_ukuran = 80 WHERE id = ?`, lama)
	require.NoError(t, err)
	_, err = f.svc.Jadwalkan(ctx, lama, 0, false)
	require.ErrorIs(t, err, ErrBroadcastInvalid)
	_, err = f.svc.kirimTes(ctx, lama, "628123456789", "Tes")
	require.ErrorIs(t, err, ErrBroadcastInvalid)
}
