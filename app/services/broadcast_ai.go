package services

// Broadcast lewat MCP (AI) dan follow-up berjenjang (rangkaian).
//
// Semua yang dibuat AI berstatus draf dengan ai_token_id. AI boleh mengajukan
// draf (persetujuan = menunggu) tetapi tidak bisa menjadwalkan: pesan baru
// keluar setelah manusia menekan Setujui (= Jadwalkan) di dashboard. AI tidak
// bisa mengubah pengaturan (jeda, batas harian, jam kirim), daftar berhenti,
// atau melanjutkan broadcast yang dijeda.
//
// Rangkaian: beberapa broadcast berurutan ke audiens yang sama. Audiens
// dibekukan sekali saat disetujui; penerima langkah ke-2 dst tertahan sampai
// langkah sebelumnya terkirim ke orang yang sama, lalu dilepas setelah
// jeda_hari. Saat giliran kirim, penerima dilewati bila sudah membalas, lead
// pindah tahap, atau sudah closing (sesuai syarat berhenti rangkaian).

import (
	"context"
	crand "crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

const (
	broadcastTesAIPerJam  = 10
	broadcastMaxKampanye  = 10 // single broadcasts per plan
	broadcastMaxRangkaian = 3  // sequences per plan
)

var (
	// ErrBroadcastBukanMilikAI: an AI tool may only change drafts its own user made through MCP.
	ErrBroadcastBukanMilikAI  = errors.New("draf ini tidak dibuat lewat AI oleh pengguna Anda; ubah lewat dashboard")
	ErrBroadcastMenunggu      = errors.New("draf sedang menunggu persetujuan; tarik pengajuan dulu bila perlu diubah")
	ErrBroadcastTanpaNomorTes = errors.New("belum ada nomor tes Anda; kirim tes sekali dari dashboard Broadcast agar nomornya tersimpan")
	ErrBroadcastTesTerlalu    = errors.New("kirim tes lewat AI dibatasi 10 kali per jam")
)

// --- Draf --------------------------------------------------------------------------

// BroadcastDrafAI is one draft in an AI plan.
type BroadcastDrafAI struct {
	Input                models.BroadcastInput
	MediaDariBroadcastID int64
}

type broadcastMediaSalinan struct {
	jenis, file, nama, mime string
	ukuran                  int64
}

// salinMedia copies the attachment of an earlier broadcast to a new file, so
// deleting either broadcast never removes the other's file.
func (s *BroadcastService) salinMedia(ctx context.Context, dariID int64) (*broadcastMediaSalinan, error) {
	if dariID <= 0 {
		return nil, nil
	}
	src, err := s.q.GetBroadcast(ctx, dariID)
	if err != nil {
		return nil, broadcastInvalid(fmt.Sprintf("broadcast #%d untuk lampiran tidak ditemukan", dariID))
	}
	if src.MediaPath == "" {
		return nil, broadcastInvalid(fmt.Sprintf("broadcast #%d tidak punya lampiran", dariID))
	}
	data, err := os.ReadFile(filepath.Join(s.mediaDir, filepath.Base(src.MediaPath)))
	if err != nil {
		return nil, broadcastInvalid("file lampiran tidak ditemukan di server")
	}
	var rnd [16]byte
	if _, err := crand.Read(rnd[:]); err != nil {
		return nil, err
	}
	file := hex.EncodeToString(rnd[:]) + strings.ToLower(filepath.Ext(src.MediaPath))
	if err := os.MkdirAll(s.mediaDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(s.mediaDir, file), data, 0o600); err != nil {
		return nil, err
	}
	return &broadcastMediaSalinan{jenis: src.MediaJenis, file: file, nama: src.MediaNama, mime: src.MediaMime, ukuran: src.MediaUkuran}, nil
}

func (s *BroadcastService) buangSalinan(list []*broadcastMediaSalinan) {
	for _, m := range list {
		if m != nil {
			s.hapusFile(m.file)
		}
	}
}

// simpanDraf inserts one prepared draft.
func (s *BroadcastService) simpanDraf(ctx context.Context, q *queries.Querier, b queries.Broadcast, media *broadcastMediaSalinan,
	pembuat models.BroadcastPembuat, rangkaianID, langkah int64, ajukan bool, now time.Time) (int64, error) {
	b.DibuatOleh, b.CreatedAt, b.UpdatedAt = sql0(pembuat.UserID), now, now
	b.AiTokenID = sql0(pembuat.TokenID)
	b.RangkaianID, b.LangkahKe = sql0(rangkaianID), langkah
	if langkah <= 1 {
		b.JedaHari = 0
	}
	if ajukan && pembuat.TokenID > 0 {
		b.Persetujuan = "menunggu"
		b.DiajukanAt = sql.NullTime{Time: now, Valid: true}
	}
	if media != nil {
		b.MediaJenis, b.MediaPath, b.MediaNama, b.MediaMime, b.MediaUkuran = media.jenis, media.file, media.nama, media.mime, media.ukuran
	}
	return q.CreateBroadcast(ctx, b)
}

// BuatDrafAI creates one draft through MCP, optionally with a copied
// attachment, and optionally submits it for approval.
func (s *BroadcastService) BuatDrafAI(ctx context.Context, d BroadcastDrafAI, pembuat models.BroadcastPembuat, ajukan bool) (int64, error) {
	ids, _, err := s.RencanaKampanyeAI(ctx, []BroadcastDrafAI{d}, nil, pembuat, ajukan)
	if err != nil {
		return 0, err
	}
	return ids[0], nil
}

// RencanaKampanyeAI creates several drafts and follow-up sequences in one
// transaction. It returns the ids of the single drafts and of the sequences.
func (s *BroadcastService) RencanaKampanyeAI(ctx context.Context, drafs []BroadcastDrafAI, rangkaian []models.BroadcastRangkaianInput,
	pembuat models.BroadcastPembuat, ajukan bool) ([]int64, []int64, error) {
	if len(drafs) == 0 && len(rangkaian) == 0 {
		return nil, nil, broadcastInvalid("rencana kosong")
	}
	if len(drafs) > broadcastMaxKampanye {
		return nil, nil, broadcastInvalid(fmt.Sprintf("maksimal %d broadcast per rencana", broadcastMaxKampanye))
	}
	if len(rangkaian) > broadcastMaxRangkaian {
		return nil, nil, broadcastInvalid(fmt.Sprintf("maksimal %d rangkaian per rencana", broadcastMaxRangkaian))
	}
	type siap struct {
		b     queries.Broadcast
		media *broadcastMediaSalinan
	}
	for _, d := range drafs {
		if err := tolakImporAI(d.Input.Filter); err != nil {
			return nil, nil, err
		}
	}
	for _, r := range rangkaian {
		if err := tolakImporAI(r.Filter); err != nil {
			return nil, nil, err
		}
	}
	salinan := []*broadcastMediaSalinan{}
	gagal := func(err error) ([]int64, []int64, error) {
		s.buangSalinan(salinan)
		return nil, nil, err
	}
	tunggal := make([]siap, 0, len(drafs))
	for i, d := range drafs {
		d.Input.JedaHari = 0
		m, err := s.salinMedia(ctx, d.MediaDariBroadcastID)
		if err != nil {
			return gagal(fmt.Errorf("broadcast ke-%d: %w", i+1, err))
		}
		salinan = append(salinan, m)
		b, err := s.siapkanInput(d.Input, m != nil)
		if err != nil {
			return gagal(fmt.Errorf("broadcast ke-%d: %w", i+1, err))
		}
		tunggal = append(tunggal, siap{b, m})
	}
	type rSiap struct {
		r       queries.BroadcastRangkaian
		langkah []siap
	}
	seri := make([]rSiap, 0, len(rangkaian))
	for i, r := range rangkaian {
		judul := strings.TrimSpace(r.Judul)
		if judul == "" || len([]rune(judul)) > 100 {
			return gagal(broadcastInvalid(fmt.Sprintf("rangkaian ke-%d: judul wajib diisi, maksimal 100 karakter", i+1)))
		}
		if len(r.Langkah) < 2 || len(r.Langkah) > broadcastMaxLangkah {
			return gagal(broadcastInvalid(fmt.Sprintf("rangkaian ke-%d: isi 2–%d langkah", i+1, broadcastMaxLangkah)))
		}
		rs := rSiap{r: queries.BroadcastRangkaian{Judul: judul, BerhentiDibalas: boolInt(r.Berhenti.Dibalas),
			BerhentiPindahTahap: boolInt(r.Berhenti.PindahTahap), BerhentiClosing: boolInt(r.Berhenti.Closing)}}
		for k, l := range r.Langkah {
			if k > 0 && (l.JedaHari < 1 || l.JedaHari > broadcastMaxJedaHari) {
				return gagal(broadcastInvalid(fmt.Sprintf("rangkaian ke-%d langkah %d: jeda harus 1–%d hari", i+1, k+1, broadcastMaxJedaHari)))
			}
			m, err := s.salinMedia(ctx, l.MediaDariBroadcastID)
			if err != nil {
				return gagal(fmt.Errorf("rangkaian ke-%d langkah %d: %w", i+1, k+1, err))
			}
			salinan = append(salinan, m)
			in := models.BroadcastInput{Judul: fmt.Sprintf("%s · langkah %d", judul, k+1), DeviceID: r.DeviceID, Varian: l.Varian,
				Filter: r.Filter, SertakanStop: r.SertakanStop, KecualikanHari: r.KecualikanHari, JedaHari: l.JedaHari}
			if k == 0 {
				in.MulaiAt, in.JedaHari = r.MulaiAt, 0
			}
			b, err := s.siapkanInput(in, m != nil)
			if err != nil {
				return gagal(fmt.Errorf("rangkaian ke-%d langkah %d: %w", i+1, k+1, err))
			}
			rs.langkah = append(rs.langkah, siap{b, m})
		}
		seri = append(seri, rs)
	}
	now := s.t()
	var ids, rids []int64
	err := s.withTx(ctx, func(q *queries.Querier) error {
		ids, rids = nil, nil
		for _, t := range tunggal {
			id, err := s.simpanDraf(ctx, q, t.b, t.media, pembuat, 0, 0, ajukan, now)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		for _, rs := range seri {
			rs.r.DibuatOleh, rs.r.AiTokenID, rs.r.CreatedAt, rs.r.UpdatedAt = sql0(pembuat.UserID), sql0(pembuat.TokenID), now, now
			rid, err := q.CreateBroadcastRangkaian(ctx, rs.r)
			if err != nil {
				return err
			}
			for k, l := range rs.langkah {
				if _, err := s.simpanDraf(ctx, q, l.b, l.media, pembuat, rid, int64(k+1), ajukan, now); err != nil {
					return err
				}
			}
			rids = append(rids, rid)
		}
		return nil
	})
	if err != nil {
		return gagal(err)
	}
	return ids, rids, nil
}

// milikAI loads a draft an AI tool may change: made through MCP by the same
// user, still a draft.
func (s *BroadcastService) milikAI(ctx context.Context, id int64, pembuat models.BroadcastPembuat) (queries.Broadcast, error) {
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return b, err
	}
	if !b.AiTokenID.Valid || !b.DibuatOleh.Valid || b.DibuatOleh.Int64 != pembuat.UserID {
		return b, ErrBroadcastBukanMilikAI
	}
	if b.Status != "draf" {
		return b, ErrBroadcastStatus
	}
	return b, nil
}

// UbahDrafAI edits an AI draft. mediaDari > 0 replaces the attachment with a
// copy of an earlier broadcast's; hapusMedia removes it.
func (s *BroadcastService) UbahDrafAI(ctx context.Context, id int64, in models.BroadcastInput, mediaDari int64, hapusMedia bool, pembuat models.BroadcastPembuat) error {
	lama, err := s.milikAI(ctx, id, pembuat)
	if err != nil {
		return err
	}
	if lama.Persetujuan == "menunggu" {
		return ErrBroadcastMenunggu
	}
	if err := tolakImporAI(in.Filter); err != nil {
		return err
	}
	// Numbers a person removed stay removed when the AI replaces the filter.
	var filterLama models.BroadcastFilter
	if err := json.Unmarshal([]byte(lama.Filter), &filterLama); err != nil {
		return err
	}
	in.Filter.Kecuali = append(filterLama.Kecuali, in.Filter.Kecuali...)
	if lama.RangkaianID.Valid {
		if in.DeviceID != lama.DeviceID {
			return broadcastInvalid("device rangkaian tidak bisa diubah per langkah")
		}
		if lama.LangkahKe > 1 && (in.JedaHari < 1 || in.JedaHari > broadcastMaxJedaHari) {
			return broadcastInvalid(fmt.Sprintf("jeda follow-up harus 1–%d hari", broadcastMaxJedaHari))
		}
	}
	m, err := s.salinMedia(ctx, mediaDari)
	if err != nil {
		return err
	}
	adaMedia := (lama.MediaJenis != "" && !hapusMedia) || m != nil
	b, err := s.siapkanInput(in, adaMedia)
	if err != nil {
		s.buangSalinan([]*broadcastMediaSalinan{m})
		return err
	}
	b.ID, b.UpdatedAt = id, s.t()
	if lama.LangkahKe <= 1 {
		b.JedaHari = 0
	}
	err = s.withTx(ctx, func(q *queries.Querier) error {
		n, err := q.UpdateBroadcastDraft(ctx, b)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrBroadcastStatus
		}
		if m != nil {
			_, err = q.SetBroadcastMedia(ctx, id, m.jenis, m.file, m.nama, m.mime, m.ukuran, b.UpdatedAt)
		} else if hapusMedia && lama.MediaJenis != "" {
			_, err = q.SetBroadcastMedia(ctx, id, "", "", "", "", 0, b.UpdatedAt)
		}
		return err
	})
	if err != nil {
		s.buangSalinan([]*broadcastMediaSalinan{m})
		return err
	}
	if m != nil || hapusMedia {
		s.hapusFile(lama.MediaPath)
	}
	return nil
}

// HapusDrafAI deletes an AI draft (or its whole sequence) that is not waiting for approval.
func (s *BroadcastService) HapusDrafAI(ctx context.Context, id int64, pembuat models.BroadcastPembuat) error {
	b, err := s.milikAI(ctx, id, pembuat)
	if err != nil {
		return err
	}
	if b.Persetujuan == "menunggu" {
		return ErrBroadcastMenunggu
	}
	return s.HapusDraf(ctx, id)
}

// langkahDraf returns the broadcasts a submission covers: the whole sequence
// for a step, otherwise the broadcast itself.
func (s *BroadcastService) langkahDraf(ctx context.Context, b queries.Broadcast) ([]queries.Broadcast, error) {
	if !b.RangkaianID.Valid {
		return []queries.Broadcast{b}, nil
	}
	return s.q.ListBroadcastLangkah(ctx, b.RangkaianID.Int64)
}

// AjukanAI submits an AI draft (or its whole sequence) for a human approval.
// It returns the number of recipients the audience has right now.
func (s *BroadcastService) AjukanAI(ctx context.Context, id int64, pembuat models.BroadcastPembuat) (int, error) {
	b, err := s.milikAI(ctx, id, pembuat)
	if err != nil {
		return 0, err
	}
	list, err := s.langkahDraf(ctx, b)
	if err != nil {
		return 0, err
	}
	for _, l := range list {
		if l.Status != "draf" {
			return 0, ErrBroadcastStatus
		}
		var varian []string
		_ = json.Unmarshal([]byte(l.Varian), &varian)
		if len(varian) == 0 && l.MediaJenis == "" {
			return 0, broadcastInvalid(fmt.Sprintf("%s: isi minimal satu pesan", l.Judul))
		}
	}
	var f models.BroadcastFilter
	if err := json.Unmarshal([]byte(list[0].Filter), &f); err != nil {
		return 0, err
	}
	if err := tolakImporAI(f); err != nil {
		return 0, err
	}
	p, err := s.Pratinjau(ctx, f, list[0].KecualikanHari)
	if err != nil {
		return 0, err
	}
	if p.Total == 0 {
		return 0, ErrBroadcastKosong
	}
	now := s.t()
	if b.RangkaianID.Valid {
		_, err = s.q.SetBroadcastRangkaianPersetujuan(ctx, b.RangkaianID.Int64, []string{"", "ditolak"}, "menunggu", now)
	} else {
		var n int64
		n, err = s.q.AjukanBroadcast(ctx, id, now)
		if err == nil && n == 0 {
			err = ErrBroadcastMenunggu
		}
	}
	return p.Total, err
}

// TarikPengajuanAI makes a waiting AI draft (or sequence) editable again.
func (s *BroadcastService) TarikPengajuanAI(ctx context.Context, id int64, pembuat models.BroadcastPembuat) error {
	b, err := s.milikAI(ctx, id, pembuat)
	if err != nil {
		return err
	}
	if b.Persetujuan != "menunggu" {
		return broadcastInvalid("draf tidak sedang menunggu persetujuan")
	}
	now := s.t()
	if b.RangkaianID.Valid {
		_, err = s.q.SetBroadcastRangkaianPersetujuan(ctx, b.RangkaianID.Int64, []string{"menunggu"}, "", now)
		return err
	}
	_, err = s.q.TarikPengajuanBroadcast(ctx, id, now)
	return err
}

// --- Persetujuan oleh manusia ----------------------------------------------------------

// Setujui approves a waiting AI draft and schedules it (the whole sequence for a step).
func (s *BroadcastService) Setujui(ctx context.Context, id, userID int64, konfirmasiImpor bool) (int, error) {
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return 0, err
	}
	if b.Status != "draf" || b.Persetujuan != "menunggu" {
		return 0, broadcastInvalid("broadcast ini tidak sedang menunggu persetujuan")
	}
	return s.Jadwalkan(ctx, id, userID, konfirmasiImpor)
}

// Tolak rejects a waiting AI draft (the whole sequence for a step) with a reason.
func (s *BroadcastService) Tolak(ctx context.Context, id int64, alasan string, userID int64) error {
	alasan = strings.TrimSpace(alasan)
	if len([]rune(alasan)) > 500 {
		return broadcastInvalid("alasan maksimal 500 karakter")
	}
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return err
	}
	list, err := s.langkahDraf(ctx, b)
	if err != nil {
		return err
	}
	now := s.t()
	return s.withTx(ctx, func(q *queries.Querier) error {
		total := int64(0)
		for _, l := range list {
			n, err := q.TolakBroadcast(ctx, l.ID, alasan, userID, now)
			if err != nil {
				return err
			}
			total += n
		}
		if total == 0 {
			return broadcastInvalid("broadcast ini tidak sedang menunggu persetujuan")
		}
		return nil
	})
}

// --- Rangkaian -------------------------------------------------------------------------

// jadwalkanRangkaian freezes one audience for every step of a sequence:
// step 1 is sent first, later steps wait for the previous step per person.
func (s *BroadcastService) jadwalkanRangkaian(ctx context.Context, rangkaianID, userID int64, konfirmasiImpor bool) (int, error) {
	now := s.t()
	jumlah := 0
	err := s.withTx(ctx, func(q *queries.Querier) error {
		list, err := q.ListBroadcastLangkah(ctx, rangkaianID)
		if err != nil {
			return err
		}
		if len(list) == 0 || list[0].LangkahKe != 1 {
			return broadcastInvalid("rangkaian tidak lengkap")
		}
		for _, l := range list {
			if l.Status != "draf" {
				return ErrBroadcastStatus
			}
			if err := cekMediaBisaDikirim(l); err != nil {
				return err
			}
		}
		awal := list[0]
		if _, ok := s.devices[awal.DeviceID]; !ok {
			return ErrBroadcastNoDevice
		}
		var f models.BroadcastFilter
		if err := json.Unmarshal([]byte(awal.Filter), &f); err != nil {
			return err
		}
		set, err := q.GetBroadcastPengaturan(ctx)
		if err != nil {
			return err
		}
		h, err := s.kumpulkan(ctx, q, f, awal.KecualikanHari, now)
		if err != nil {
			return err
		}
		if len(h.daftar) == 0 {
			return ErrBroadcastKosong
		}
		if err := cekKirimImpor(f, list, set, h.info.ImporBelumDikenal, konfirmasiImpor); err != nil {
			return err
		}
		daftar := s.acakUrutan(h.daftar)
		leadIDs := []int64{}
		for _, k := range daftar {
			if k.LeadID > 0 {
				leadIDs = append(leadIDs, k.LeadID)
			}
		}
		snap, err := q.LeadTahapStatus(ctx, leadIDs)
		if err != nil {
			return err
		}
		mulai := now
		if awal.MulaiAt.Valid && awal.MulaiAt.Time.After(now) {
			mulai = awal.MulaiAt.Time.UTC()
		}
		tahan := queries.BroadcastTertahan
		for i, l := range list {
			var siap *time.Time
			if i > 0 {
				mulai = mulai.Add(time.Duration(l.JedaHari) * 24 * time.Hour)
				siap = &tahan
			}
			if err := s.bekukan(ctx, q, l, daftar, set, siap, snap, now); err != nil {
				return fmt.Errorf("%s: %w", l.Judul, err)
			}
			if err := s.tandaiDijadwalkan(ctx, q, l, mulai, int64(len(daftar)), userID, now); err != nil {
				return err
			}
		}
		jumlah = len(daftar)
		return nil
	})
	return jumlah, err
}

// rilisLangkah releases waiting follow-up rows whose previous step reached
// the same person (after the step's gap), and skips rows whose previous step
// did not reach them.
func (s *BroadcastService) rilisLangkah(ctx context.Context, now time.Time) error {
	for putaran := 0; putaran < 10; putaran++ {
		list, err := s.q.ListBroadcastLangkahTertunda(ctx, 500)
		if err != nil {
			return err
		}
		for _, t := range list {
			if t.PrevStatus == "terkirim" {
				dasar := now
				if t.PrevTerkirimAt.Valid {
					dasar = t.PrevTerkirimAt.Time
				}
				if err := s.q.SetBroadcastPenerimaSiap(ctx, t.ID, dasar.Add(time.Duration(t.JedaHari)*24*time.Hour), now); err != nil {
					return err
				}
				continue
			}
			alasan := "langkah sebelumnya tidak terkirim"
			if t.PrevStatus == "dilewati" || t.PrevStatus == "dibatalkan" {
				alasan = "rangkaian berhenti di langkah sebelumnya"
			}
			if err := s.q.SetBroadcastPenerimaHasil(ctx, queries.BroadcastHasilParams{ID: t.ID, Status: "dilewati", Alasan: alasan, Now: now}); err != nil {
				return err
			}
		}
		if len(list) < 500 {
			return nil
		}
	}
	return nil
}

// berhentiRangkaian applies the stop conditions of a sequence to a follow-up
// recipient (step 2 onward) at send time.
func (s *BroadcastService) berhentiRangkaian(ctx context.Context, p queries.BroadcastPenerima) (string, error) {
	b, err := s.q.GetBroadcast(ctx, p.BroadcastID)
	if err != nil || !b.RangkaianID.Valid || b.LangkahKe <= 1 {
		return "", err
	}
	r, err := s.q.GetBroadcastRangkaian(ctx, b.RangkaianID.Int64)
	if err != nil {
		return "", err
	}
	if r.BerhentiDibalas == 1 {
		balas, err := s.q.BroadcastSudahDibalasRangkaian(ctx, r.ID, p.Phone, p.LeadID)
		if err != nil {
			return "", err
		}
		if balas {
			return "sudah membalas, follow-up berhenti", nil
		}
	}
	if !p.LeadID.Valid || (r.BerhentiPindahTahap == 0 && r.BerhentiClosing == 0) {
		return "", nil
	}
	now, err := s.q.LeadTahapStatus(ctx, []int64{p.LeadID.Int64})
	if err != nil {
		return "", err
	}
	l, ok := now[p.LeadID.Int64]
	if !ok {
		return "", nil
	}
	if r.BerhentiClosing == 1 && l[1] == "won" {
		return "lead sudah closing, follow-up berhenti", nil
	}
	if r.BerhentiPindahTahap == 1 && p.TahapAwal != "" && (l[0] != p.TahapAwal || l[1] != p.StatusAwal) {
		return "lead pindah tahap, follow-up berhenti", nil
	}
	return "", nil
}

func (s *BroadcastService) hapusRangkaian(ctx context.Context, rangkaianID int64) error {
	list, err := s.q.ListBroadcastLangkah(ctx, rangkaianID)
	if err != nil {
		return err
	}
	for _, l := range list {
		if l.Status != "draf" {
			return ErrBroadcastStatus
		}
	}
	err = s.withTx(ctx, func(q *queries.Querier) error {
		for _, l := range list {
			if _, err := q.DeleteBroadcastDraft(ctx, l.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, l := range list {
		s.hapusFile(l.MediaPath)
	}
	return nil
}

// JedaAtauBatalkan pauses or cancels a broadcast; semuaLangkah applies it to
// every step of its sequence that is still active.
func (s *BroadcastService) JedaAtauBatalkan(ctx context.Context, id int64, batalkan, semuaLangkah bool) (int, error) {
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil {
		return 0, err
	}
	list := []queries.Broadcast{b}
	if semuaLangkah && b.RangkaianID.Valid {
		if list, err = s.q.ListBroadcastLangkah(ctx, b.RangkaianID.Int64); err != nil {
			return 0, err
		}
	}
	n := 0
	for _, l := range list {
		var err error
		if batalkan {
			err = s.Batalkan(ctx, l.ID)
		} else {
			err = s.Jeda(ctx, l.ID)
		}
		if errors.Is(err, ErrBroadcastStatus) && len(list) > 1 {
			continue
		}
		if err != nil {
			return n, err
		}
		n++
	}
	if n == 0 {
		return 0, ErrBroadcastStatus
	}
	return n, nil
}

// --- Tes, media, laporan ------------------------------------------------------------------

// KirimTesAI sends a test of a broadcast to the saved test number of the
// token's owner only, at most 10 times per hour per user.
func (s *BroadcastService) KirimTesAI(ctx context.Context, id int64, pembuat models.BroadcastPembuat, nama string) (string, string, error) {
	phone, err := s.q.GetBroadcastNomorTes(ctx, pembuat.UserID)
	if err != nil {
		return "", "", err
	}
	if phone == "" {
		return "", "", ErrBroadcastTanpaNomorTes
	}
	now := s.now()
	s.mu.Lock()
	if s.tesAI == nil {
		s.tesAI = map[int64][]time.Time{}
	}
	baru := []time.Time{}
	for _, t := range s.tesAI[pembuat.UserID] {
		if now.Sub(t) < time.Hour {
			baru = append(baru, t)
		}
	}
	if len(baru) >= broadcastTesAIPerJam {
		s.tesAI[pembuat.UserID] = baru
		s.mu.Unlock()
		return "", "", ErrBroadcastTesTerlalu
	}
	s.tesAI[pembuat.UserID] = append(baru, now)
	s.mu.Unlock()
	state, err := s.kirimTes(ctx, id, phone, nama)
	return state, phone, err
}

// DaftarMedia lists attachments already uploaded with earlier broadcasts.
func (s *BroadcastService) DaftarMedia(ctx context.Context) ([]models.BroadcastMedia, error) {
	list, err := s.q.ListBroadcastMedia(ctx, 50)
	if err != nil {
		return nil, err
	}
	out := make([]models.BroadcastMedia, 0, len(list))
	for _, b := range list {
		out = append(out, models.BroadcastMedia{BroadcastID: b.ID, Judul: b.Judul, Jenis: b.MediaJenis, Nama: b.MediaNama,
			Mime: b.MediaMime, Ukuran: b.MediaUkuran, CreatedAt: b.CreatedAt.In(wib).Format("2006-01-02 15:04")})
	}
	return out, nil
}

// Laporan sums up one broadcast: status, replies, results per variation,
// reasons for skipped/failed rows, and leads that paid or closed after it.
func (s *BroadcastService) Laporan(ctx context.Context, id int64) (models.BroadcastLaporan, error) {
	var l models.BroadcastLaporan
	d, err := s.Detail(ctx, id)
	if err != nil {
		return l, err
	}
	l.BroadcastRingkas = d.BroadcastRingkas
	stat, err := s.q.BroadcastStatVarian(ctx, id)
	if err != nil {
		return l, err
	}
	l.PerVarian = []models.BroadcastVarianLaporan{}
	for _, v := range stat {
		teks := ""
		if i := int(v.VarianKe) - 1; i >= 0 && i < len(d.Varian) {
			teks = d.Varian[i]
		}
		l.PerVarian = append(l.PerVarian, models.BroadcastVarianLaporan{VarianKe: v.VarianKe, Teks: teks, Total: v.Total, Terkirim: v.Terkirim, Dibalas: v.Dibalas})
	}
	if l.AlasanGagal, err = s.q.BroadcastStatAlasan(ctx, id); err != nil {
		return l, err
	}
	l.PenerimaLead, l.BayarSetelah, l.Closing, err = s.q.BroadcastStatLead(ctx, id)
	return l, err
}

// lengkapiDetail adds approval and sequence information to a detail.
func (s *BroadcastService) lengkapiDetail(ctx context.Context, b queries.Broadcast, d *models.BroadcastDetail) error {
	if b.AiTokenID.Valid {
		nama, err := s.q.BroadcastTokenNama(ctx, b.AiTokenID.Int64)
		if err != nil {
			return err
		}
		d.AITokenNama = nama
	}
	d.DiajukanAt, d.DisetujuiAt, d.DitolakAlasan = fmtWIB(b.DiajukanAt), fmtWIB(b.DisetujuiAt), b.DitolakAlasan
	if b.DisetujuiOleh.Valid {
		nama, err := s.q.BroadcastUserName(ctx, b.DisetujuiOleh.Int64)
		if err != nil {
			return err
		}
		d.DisetujuiOleh = nama
	}
	if b.DibuatOleh.Valid {
		nama, err := s.q.BroadcastUserName(ctx, b.DibuatOleh.Int64)
		if err != nil {
			return err
		}
		d.Pembuat = nama
	}
	if !b.RangkaianID.Valid {
		return nil
	}
	r, err := s.q.GetBroadcastRangkaian(ctx, b.RangkaianID.Int64)
	if err != nil {
		return err
	}
	list, err := s.q.ListBroadcastLangkah(ctx, r.ID)
	if err != nil {
		return err
	}
	info := &models.BroadcastRangkaianInfo{ID: r.ID, Judul: r.Judul, Langkah: []models.BroadcastRingkas{},
		Berhenti: models.BroadcastBerhenti{Dibalas: r.BerhentiDibalas == 1, PindahTahap: r.BerhentiPindahTahap == 1, Closing: r.BerhentiClosing == 1}}
	for _, l := range list {
		per, dibalas, err := s.q.CountBroadcastPenerimaStatus(ctx, l.ID)
		if err != nil {
			return err
		}
		info.Langkah = append(info.Langkah, s.ringkas(l, per, dibalas, ""))
	}
	d.Rangkaian = info
	return nil
}
