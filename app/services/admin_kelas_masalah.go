package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/maulanashalihin/laju-go/app/queries"
)

// Admin actions on failed/uncertain sends of the Admin Kelas number (F-07b).

var ErrMasalahSudahDitinjau = errors.New("kiriman ini sudah ditindaklanjuti atau bukan kiriman gagal/tidak pasti")

// TinjauMasalah records "terkirim" (Admin checked WhatsApp) or "batal" for
// many rows at once. The send status itself is kept as evidence.
func (s *AdminKelasOutboxService) TinjauMasalah(ctx context.Context, actorID int64, ids []int64, aksi string) (int, error) {
	if aksi != "terkirim" && aksi != "batal" {
		return 0, sapaInputErr("tindakan tidak valid")
	}
	n := 0
	err := s.withTx(ctx, func(q *queries.Querier) error {
		for _, id := range ids {
			k, err := q.TinjauWaOutbox(ctx, queries.TinjauWaOutboxParams{Tinjauan: aksi, Oleh: akNullInt(actorID), Now: sql.NullTime{Time: s.t(), Valid: true}, ID: id})
			if err != nil {
				return err
			}
			n += int(k)
		}
		return nil
	})
	return n, err
}

// KirimUlangMasalah queues the same message again under a new key
// "<key>:r<n>", so GOWA treats it as a new message. Admin chooses this
// only after checking that the first one did not arrive.
// kirimUlangAkhiran strips an earlier resend suffix so a resend of a
// resend numbers on from the original key (":r2", not ":r1:r1").
var kirimUlangAkhiran = regexp.MustCompile(`:r\d+$`)

func (s *AdminKelasOutboxService) KirimUlangMasalah(ctx context.Context, actorID, id int64) (int64, error) {
	row, err := s.q.GetWaOutbox(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrMasalahSudahDitinjau
	}
	if err != nil {
		return 0, err
	}
	if row.Channel != ChannelAdminKelas || (row.Status != "failed" && row.Status != "uncertain") || row.Tinjauan != "" {
		return 0, ErrMasalahSudahDitinjau
	}
	if row.Purpose == "sapa" {
		return 0, sapaInputErr("sapaan dikirim ulang dari tab Antrean di Sapa Mahasantri")
	}
	now := s.t()
	if row.KirimPalingLambat.Valid && !row.KirimPalingLambat.Time.After(now) {
		return 0, sapaInputErr("batas waktu kirim sudah lewat; pesan ini tidak lagi berguna")
	}
	// A test report keeps its ":uji" marker so the resend is a test too.
	asal := kirimUlangAkhiran.ReplaceAllString(row.IdempotencyKey, "")
	if row.Purpose != RaporPurpose {
		asal = strings.TrimSuffix(asal, ":uji")
	}
	var baru int64
	err = s.withTx(ctx, func(q *queries.Querier) error {
		k, err := q.TinjauWaOutbox(ctx, queries.TinjauWaOutboxParams{Tinjauan: "kirim_ulang", Oleh: akNullInt(actorID), Now: sql.NullTime{Time: now, Valid: true}, ID: id})
		if err != nil {
			return err
		}
		if k == 0 {
			return ErrMasalahSudahDitinjau
		}
		ke, err := q.CountWaOutboxKeyPrefix(ctx, asal+":r")
		if err != nil {
			return err
		}
		in := AKEnqueue{
			Purpose: row.Purpose, ToPhone: row.ToChatID, Body: row.Body, RefType: row.ReferenceType,
			RefID: row.ReferenceID.Int64, SantriID: row.SantriID.Int64, DibuatOleh: actorID,
			IdempotencyKey: fmt.Sprintf("%s:r%d", asal, ke+1), Prioritas: row.Prioritas, NotBefore: now,
		}
		if row.KirimPalingLambat.Valid {
			b := row.KirimPalingLambat.Time
			in.KirimPalingLambat = &b
		}
		baru, _, err = s.Enqueue(ctx, q, in)
		return err
	})
	return baru, err
}
