package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

const (
	apiWebhookBatas = 100 // changes per delivery
	// A webhook that is behind catches up over several ticks.
	apiWebhookMaksKirim = 20
	apiWebhookMaksGagal = 24
	apiWebhookMaks      = 10
	apiWebhookTunggu    = 10 * time.Second
)

// apiWebhookJeda is the wait after the 1st, 2nd, ... failure in a row. The
// last one repeats, so 24 failures span about two and a half days.
var apiWebhookJeda = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 3 * time.Hour}

var (
	ErrAPIWebhookTidakAda = errors.New("webhook tidak ditemukan")
	errAlamatLokal        = errors.New("alamat lokal")
)

// APIWebhookService tells other platforms about changed rows.
type APIWebhookService struct {
	querier *queries.Querier
	data    *APIDataService
	rahasia []byte
	// hostLokal are hosts allowed over http or on a private address.
	hostLokal []string
	client    *http.Client
	now       func() time.Time
}

func NewAPIWebhookService(q *queries.Querier, data *APIDataService, rahasia []byte, hostLokal []string) *APIWebhookService {
	s := &APIWebhookService{querier: q, data: data, rahasia: rahasia, hostLokal: hostLokal, now: time.Now}
	// The address is checked after DNS, at the moment of connecting, so a
	// public name that points to an internal server is refused too.
	publik := &net.Dialer{Timeout: apiWebhookTunggu, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !alamatPublik(ap.Addr()) {
			return errAlamatLokal
		}
		return nil
	}}
	bebas := &net.Dialer{Timeout: apiWebhookTunggu}
	s.client = &http.Client{
		Timeout: apiWebhookTunggu,
		Transport: &http.Transport{
			MaxIdleConns:    apiWebhookMaks,
			IdleConnTimeout: time.Minute,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if host, _, err := net.SplitHostPort(addr); err == nil && slices.Contains(s.hostLokal, strings.ToLower(host)) {
					return bebas.DialContext(ctx, network, addr)
				}
				return publik.DialContext(ctx, network, addr)
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return s
}

var apiAlamatKhusus = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("2002::/16"),
}

func alamatPublik(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	return !slices.ContainsFunc(apiAlamatKhusus, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func (s *APIWebhookService) cekURL(mentah string) (string, error) {
	mentah = strings.TrimSpace(mentah)
	u, err := url.Parse(mentah)
	if err != nil || u.Hostname() == "" || len(mentah) > 500 {
		return "", errors.New("alamat webhook tidak valid")
	}
	if u.User != nil {
		return "", errors.New("alamat webhook tidak boleh berisi username atau password")
	}
	host := strings.ToLower(u.Hostname())
	lokal := slices.Contains(s.hostLokal, host)
	if u.Scheme != "https" && !(u.Scheme == "http" && lokal) {
		return "", errors.New("alamat webhook harus https")
	}
	if ip, err := netip.ParseAddr(host); !lokal && (host == "localhost" || (err == nil && !alamatPublik(ip))) {
		return "", errors.New("alamat lokal harus didaftarkan dulu di API_WEBHOOK_HOST_LOKAL")
	}
	return mentah, nil
}

// kunciTandaTangan derives the signing secret, so a copy of the database does
// not contain it. Changing SESSION_SECRET changes every signing secret.
func (s *APIWebhookService) kunciTandaTangan(garam string) string {
	m := hmac.New(sha256.New, s.rahasia)
	m.Write([]byte("api-webhook:" + garam))
	return "whsec_" + hex.EncodeToString(m.Sum(nil))
}

func tandaTanganWebhook(kunci string, waktu int64, isi []byte) string {
	m := hmac.New(sha256.New, []byte(kunci))
	m.Write([]byte(strconv.FormatInt(waktu, 10) + "."))
	m.Write(isi)
	return "t=" + strconv.FormatInt(waktu, 10) + ",v1=" + hex.EncodeToString(m.Sum(nil))
}

type APIWebhookBaru struct {
	Webhook models.APIWebhook `json:"webhook"`
	Rahasia string            `json:"rahasia"`
}

func (s *APIWebhookService) Daftar(ctx context.Context) ([]models.APIWebhook, error) {
	return s.querier.ListAPIWebhook(ctx)
}

// Buat registers an address. It receives changes made from now on.
func (s *APIWebhookService) Buat(ctx context.Context, w models.APIWebhook) (*APIWebhookBaru, error) {
	var err error
	if w.Nama, err = apiNama(w.Nama); err != nil {
		return nil, err
	}
	if w.URL, err = s.cekURL(w.URL); err != nil {
		return nil, err
	}
	k, err := s.querier.GetAPIKunci(ctx, w.KunciID)
	if err != nil {
		return nil, err
	}
	if !apiKunciAktif(k, s.now()) {
		return nil, ErrAPIKunciInvalid
	}
	for _, nama := range w.Sumber {
		if _, err := s.data.pilih(k, nama); err != nil {
			return nil, err
		}
	}
	ada, err := s.querier.ListAPIWebhook(ctx)
	if err != nil {
		return nil, err
	}
	if len(ada) >= apiWebhookMaks {
		return nil, fmt.Errorf("maksimal %d webhook; hapus yang tidak dipakai", apiWebhookMaks)
	}
	garam := make([]byte, 16)
	if _, err := rand.Read(garam); err != nil {
		return nil, err
	}
	w.Garam, w.CreatedAt, w.Aktif = hex.EncodeToString(garam), s.now().UTC(), true
	if w.ID, err = s.querier.CreateAPIWebhook(ctx, w); err != nil {
		return nil, err
	}
	return &APIWebhookBaru{Webhook: w, Rahasia: s.kunciTandaTangan(w.Garam)}, nil
}

func adaWebhook(ok bool, err error) error {
	if err == nil && !ok {
		return ErrAPIWebhookTidakAda
	}
	return err
}

func (s *APIWebhookService) SetAktif(ctx context.Context, id int64, aktif bool) error {
	return adaWebhook(s.querier.SetAPIWebhookAktif(ctx, id, aktif))
}

func (s *APIWebhookService) Hapus(ctx context.Context, id int64) error {
	return adaWebhook(s.querier.HapusAPIWebhook(ctx, id))
}

type apiKirimanWebhook struct {
	Jenis     string `json:"jenis"` // perubahan, tes
	WebhookID int64  `json:"webhook_id"`
	APIDaftarPerubahan
}

// Tes sends an empty delivery so the receiver can check its signature code.
func (s *APIWebhookService) Tes(ctx context.Context, id int64) error {
	w, err := s.querier.GetAPIWebhook(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAPIWebhookTidakAda
	}
	if err != nil {
		return err
	}
	return s.kirim(ctx, w, apiKirimanWebhook{Jenis: "tes", WebhookID: w.ID,
		APIDaftarPerubahan: APIDaftarPerubahan{Data: []APIPerubahan{}, Kursor: w.Kursor, VersiKatalog: s.data.versi}})
}

// kirim posts one signed delivery. The error text is shown on the dashboard.
func (s *APIWebhookService) kirim(ctx context.Context, w models.APIWebhook, isi apiKirimanWebhook) error {
	body, err := json.Marshal(isi)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return errors.New("alamat webhook tidak valid")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "RuangSanad-Webhook/1")
	req.Header.Set("X-RuangSanad-Signature", tandaTanganWebhook(s.kunciTandaTangan(w.Garam), s.now().Unix(), body))
	res, err := s.client.Do(req)
	var ne net.Error
	switch {
	case errors.Is(err, errAlamatLokal):
		return errors.New("alamat mengarah ke jaringan lokal; daftarkan host-nya di API_WEBHOOK_HOST_LOKAL")
	case errors.As(err, &ne) && ne.Timeout():
		return fmt.Errorf("tidak menjawab dalam %d detik", int(apiWebhookTunggu.Seconds()))
	case err != nil:
		return errors.New("tidak bisa dihubungi")
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("membalas status %d", res.StatusCode)
	}
	return nil
}

// Jalankan delivers pending changes to every webhook that is due. Webhooks run
// side by side, so one slow receiver does not hold up the others.
func (s *APIWebhookService) Jalankan(ctx context.Context) error {
	daftar, err := s.querier.ListAPIWebhook(ctx)
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	now := s.now()
	for _, w := range daftar {
		if !w.Aktif || (w.CobaLagiAt != nil && w.CobaLagiAt.After(now)) {
			continue
		}
		k, err := s.querier.GetAPIKunci(ctx, w.KunciID)
		if err != nil {
			return err
		}
		if !apiKunciAktif(k, now) {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.jalankanSatu(ctx, w, k); err != nil {
				slog.Error("webhook API gagal diproses", "webhook", w.ID, "error", err)
			}
		}()
	}
	wg.Wait()
	return nil
}

func (s *APIWebhookService) jalankanSatu(ctx context.Context, w models.APIWebhook, k models.APIKunci) error {
	for range apiWebhookMaksKirim {
		isi, err := s.data.perubahan(ctx, k, w.Sumber, w.Kursor, apiWebhookBatas, w.SertakanData)
		if err != nil {
			return err
		}
		if len(isi.Data) == 0 {
			if isi.Kursor > w.Kursor {
				return s.querier.MajukanAPIWebhook(ctx, w.ID, isi.Kursor, time.Time{})
			}
			return nil
		}
		if err := s.kirim(ctx, w, apiKirimanWebhook{Jenis: "perubahan", WebhookID: w.ID, APIDaftarPerubahan: *isi}); err != nil {
			return s.gagal(ctx, w, err)
		}
		if err := s.querier.MajukanAPIWebhook(ctx, w.ID, isi.Kursor, s.now()); err != nil {
			return err
		}
		w.Kursor, w.GagalBeruntun = isi.Kursor, 0
		if !isi.MasihAda {
			return nil
		}
	}
	return nil
}

func (s *APIWebhookService) gagal(ctx context.Context, w models.APIWebhook, sebab error) error {
	jeda := apiWebhookJeda[min(w.GagalBeruntun, len(apiWebhookJeda)-1)]
	matikan := w.GagalBeruntun+1 >= apiWebhookMaksGagal
	if err := s.querier.GagalAPIWebhook(ctx, w.ID, sebab.Error(), s.now().Add(jeda), matikan); err != nil || !matikan {
		return err
	}
	return s.querier.NotifikasiSuperAdmin(ctx, "api_webhook", "Webhook API dimatikan",
		fmt.Sprintf("Webhook %q gagal %d kali berturut-turut (%s). Setelah penerimanya diperbaiki, nyalakan lagi; perubahan yang tertunda tetap dikirim.", w.Nama, apiWebhookMaksGagal, sebab),
		apiHalaman, "api_webhook", w.ID, s.now())
}
