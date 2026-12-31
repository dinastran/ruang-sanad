package services

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/models"
)

const ujrohCatatanMaks = 500

var (
	ErrUjrohCatatanPanjang  = errors.New("catatan ujroh maksimal 500 karakter")
	ErrUjrohKonfirmasiTanpa = errors.New("tidak ada perubahan konfirmasi atau catatan yang dikirim")
)

// SimpanKonfirmasi records whether a guru confirmed the month's meeting count,
// and/or a note about it. It never changes an amount, so it works before and
// after the month is locked or paid.
func (s *UjrohService) SimpanKonfirmasi(bulan string, guruID, userID int64, req models.SimpanUjrohKonfirmasiRequest) error {
	if req.Dikonfirmasi == nil && req.Catatan == nil {
		return ErrUjrohKonfirmasiTanpa
	}
	catatan := ""
	if req.Catatan != nil {
		catatan = strings.TrimSpace(*req.Catatan)
		if utf8.RuneCountInString(catatan) > ujrohCatatanMaks {
			return ErrUjrohCatatanPanjang
		}
	}
	rekap, err := s.GetRekap(bulan)
	if err != nil {
		return err
	}
	var guru *models.UjrohGuru
	for i := range rekap.Guru {
		if rekap.Guru[i].GuruID == guruID {
			guru = &rekap.Guru[i]
			break
		}
	}
	if guru == nil {
		return ErrUjrohGuruTidakAda
	}

	ctx := context.Background()
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.querier.WithTx(tx)
	if req.Dikonfirmasi != nil {
		at, oleh, jumlah := sql.NullTime{}, sql.NullInt64{}, int64(0)
		if *req.Dikonfirmasi {
			at = sql.NullTime{Time: time.Now().UTC(), Valid: true}
			oleh = sql.NullInt64{Int64: userID, Valid: true}
			jumlah = guru.JumlahPertemuan
		}
		if err := q.SetUjrohKonfirmasi(ctx, rekap.Bulan, guruID, at, oleh, jumlah); err != nil {
			return err
		}
	}
	if req.Catatan != nil {
		if err := q.SetUjrohCatatan(ctx, rekap.Bulan, guruID, catatan, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// isiKonfirmasi adds the confirmations and notes of the month to its rekap.
func (s *UjrohService) isiKonfirmasi(ctx context.Context, rekap *models.UjrohRekap) error {
	rows, err := s.querier.ListUjrohKonfirmasi(ctx, rekap.Bulan)
	if err != nil {
		return err
	}
	index := make(map[int64]int, len(rekap.Guru))
	for i, g := range rekap.Guru {
		index[g.GuruID] = i
	}
	for _, r := range rows {
		i, ok := index[r.GuruID]
		if !ok {
			continue
		}
		g := &rekap.Guru[i]
		g.Catatan = r.Catatan
		if r.Catatan != "" {
			rekap.Ringkasan.GuruBercatatan++
		}
		if r.DikonfirmasiAt.Valid {
			g.Dikonfirmasi = true
			g.DikonfirmasiAt = formatNullDateTime(r.DikonfirmasiAt)
			g.DikonfirmasiOleh = r.DikonfirmasiOleh
			g.DikonfirmasiJumlah = r.JumlahPertemuan
			rekap.Ringkasan.GuruKonfirmasi++
		}
	}
	return nil
}
