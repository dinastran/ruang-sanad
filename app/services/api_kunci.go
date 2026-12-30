package services

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

const (
	APIKunciPrefix   = "rsapi_"
	apiKunciMaksHari = 365
	// Usage rows older than this are deleted.
	apiPemakaianSimpanHari = 180
	apiPemakaianTampilHari = 30
	apiKunciIngatkanHari   = 14
	apiHalaman             = "/app/integrasi-api"
)

var ErrAPIKunciInvalid = errors.New("kunci API tidak valid, kedaluwarsa, atau sudah dicabut")

// APIKunciService manages the keys other platforms use for /api/v1.
type APIKunciService struct {
	querier *queries.Querier
	now     func() time.Time
}

func NewAPIKunciService(q *queries.Querier) *APIKunciService {
	return &APIKunciService{querier: q, now: time.Now}
}

type APIKunciBaru struct {
	Kunci     models.APIKunci `json:"kunci"`
	Plaintext string          `json:"plaintext"`
}

func apiHak(kelompok, izin []string) ([]string, []string, error) {
	kelompok, err := apiPilih(APIKelompokSemua, kelompok)
	if err != nil {
		return nil, nil, err
	}
	if len(kelompok) == 0 {
		return nil, nil, errors.New("pilih minimal satu kelompok data")
	}
	izin, err = apiPilih(APIIzinSemua, izin)
	return kelompok, izin, err
}

func apiNama(nama string) (string, error) {
	nama = strings.TrimSpace(nama)
	if n := utf8.RuneCountInString(nama); n < 3 || n > 60 {
		return "", errors.New("nama harus 3 sampai 60 huruf")
	}
	return nama, nil
}

// Buat creates a key. The plaintext is returned once and never stored.
func (s *APIKunciService) Buat(ctx context.Context, userID int64, nama string, hari int, kelompok, izin []string) (*APIKunciBaru, error) {
	nama, err := apiNama(nama)
	if err != nil {
		return nil, err
	}
	if hari < 1 || hari > apiKunciMaksHari {
		return nil, fmt.Errorf("masa berlaku 1 sampai %d hari", apiKunciMaksHari)
	}
	if kelompok, izin, err = apiHak(kelompok, izin); err != nil {
		return nil, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	plain := APIKunciPrefix + base64.RawURLEncoding.EncodeToString(raw)
	now := s.now().UTC()
	k := models.APIKunci{Nama: nama, Prefix: plain[:len(APIKunciPrefix)+6], Kelompok: kelompok, Izin: izin, BerlakuSampai: now.AddDate(0, 0, hari), CreatedAt: now}
	if k.ID, err = s.querier.CreateAPIKunci(ctx, k, hashAIToken(plain), userID); err != nil {
		return nil, err
	}
	return &APIKunciBaru{Kunci: k, Plaintext: plain}, nil
}

func (s *APIKunciService) Daftar(ctx context.Context) ([]models.APIKunci, error) {
	return s.querier.ListAPIKunci(ctx)
}

func (s *APIKunciService) UbahHak(ctx context.Context, id int64, kelompok, izin []string) error {
	kelompok, izin, err := apiHak(kelompok, izin)
	if err != nil {
		return err
	}
	return adaKunci(s.querier.SetAPIKunciIzin(ctx, id, kelompok, izin))
}

func (s *APIKunciService) Cabut(ctx context.Context, id int64) error {
	return adaKunci(s.querier.CabutAPIKunci(ctx, id, s.now()))
}

func adaKunci(ok bool, err error) error {
	if err == nil && !ok {
		return queries.ErrAPIKunciTidakAda
	}
	return err
}

func apiKunciAktif(k models.APIKunci, now time.Time) bool {
	return k.DicabutAt == nil && k.BerlakuSampai.After(now)
}

// Autentikasi resolves a bearer key.
func (s *APIKunciService) Autentikasi(ctx context.Context, plain string) (models.APIKunci, error) {
	plain = strings.TrimSpace(plain)
	if !strings.HasPrefix(plain, APIKunciPrefix) || len(plain) < len(APIKunciPrefix)+20 {
		return models.APIKunci{}, ErrAPIKunciInvalid
	}
	k, err := s.querier.GetAPIKunciByHash(ctx, hashAIToken(plain))
	if errors.Is(err, queries.ErrAPIKunciTidakAda) {
		return k, ErrAPIKunciInvalid
	}
	if err != nil {
		return k, err
	}
	now := s.now()
	if !apiKunciAktif(k, now) {
		return k, ErrAPIKunciInvalid
	}
	if k.TerakhirDipakaiAt == nil || now.Sub(*k.TerakhirDipakaiAt) >= aiTokenTouchInterval {
		_ = s.querier.SentuhAPIKunci(ctx, k.ID, now)
	}
	return k, nil
}

func (s *APIKunciService) tanggal(mundurHari int) string {
	return s.now().In(apiWIB).AddDate(0, 0, -mundurHari).Format(time.DateOnly)
}

// Catat counts one request. A failure to count never fails the request.
func (s *APIKunciService) Catat(ctx context.Context, kunciID int64, sumber string, baris int, gagal bool) {
	g := 0
	if gagal {
		g = 1
	}
	if err := s.querier.CatatAPIPemakaian(ctx, kunciID, s.tanggal(0), sumber, baris, g, s.now()); err != nil {
		slog.Error("catat pemakaian API gagal", "error", err)
	}
}

// Pemakaian returns what each key read in the last 30 days.
func (s *APIKunciService) Pemakaian(ctx context.Context) ([]models.APIPemakaian, error) {
	return s.querier.ListAPIPemakaian(ctx, s.tanggal(apiPemakaianTampilHari))
}

// Rawat runs daily: it drops old usage rows and warns super admins about keys
// that are about to expire, because an expired key stops the other platform.
func (s *APIKunciService) Rawat(ctx context.Context) error {
	if err := s.querier.HapusAPIPemakaianLama(ctx, s.tanggal(apiPemakaianSimpanHari)); err != nil {
		return err
	}
	daftar, err := s.querier.ListAPIKunci(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	for _, k := range daftar {
		sisa := int(k.BerlakuSampai.Sub(now).Hours() / 24)
		if !apiKunciAktif(k, now) || (sisa != apiKunciIngatkanHari && sisa != 3 && sisa != 0) {
			continue
		}
		if err := s.querier.NotifikasiSuperAdmin(ctx, "api_kunci", "Kunci API hampir habis",
			fmt.Sprintf("Kunci %q berhenti bekerja pada %s. Sebelum itu, buat kunci baru (beserta webhook-nya bila ada) dan ganti di platform tersebut.", k.Nama, k.BerlakuSampai.In(apiWIB).Format("02-01-2006")),
			apiHalaman, "api_kunci", k.ID, now); err != nil {
			return err
		}
	}
	return nil
}
