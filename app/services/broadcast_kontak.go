package services

// Daftar kontak impor: kontak dari file yang dipakai sebagai penerima
// broadcast tanpa dijadikan lead.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

const kontakPerHalaman = 50

var errBroadcastImporStop = broadcastInvalid("kalimat berhenti (STOP) wajib aktif bila memakai kontak impor")

// tolakImporAI: contact lists are chosen by a person in the dashboard only.
func tolakImporAI(f models.BroadcastFilter) error {
	if f.Impor.Aktif {
		return broadcastInvalid("daftar kontak impor hanya bisa dipakai dari dashboard, tidak lewat AI")
	}
	return nil
}

// cekDaftarImpor refuses a filter that names a contact list that is gone.
func cekDaftarImpor(ctx context.Context, q *queries.Querier, f models.BroadcastFilter) error {
	if !f.Impor.Aktif {
		return nil
	}
	for _, id := range f.Impor.DaftarIDs {
		if _, err := q.GetBroadcastKontakDaftar(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// cekKirimImpor guards the sending number when a broadcast goes to imported
// contacts: every message carries the STOP line, and a person has confirmed
// the contacts the dashboard does not know.
func cekKirimImpor(f models.BroadcastFilter, langkah []queries.Broadcast, set queries.BroadcastPengaturan, belumDikenal int, konfirmasi bool) error {
	if !f.Impor.Aktif {
		return nil
	}
	for _, b := range langkah {
		if b.SertakanStop != 1 {
			if len(langkah) > 1 {
				return fmt.Errorf("%w di langkah %d", errBroadcastImporStop, b.LangkahKe)
			}
			return errBroadcastImporStop
		}
	}
	if strings.TrimSpace(set.TeksStop) == "" {
		return broadcastInvalid("kalimat berhenti di Pengaturan Broadcast masih kosong; isi dulu sebelum mengirim ke kontak impor")
	}
	if belumDikenal > 0 && !konfirmasi {
		return broadcastInvalid(fmt.Sprintf("%d kontak impor belum dikenal; centang konfirmasi dulu", belumDikenal))
	}
	return nil
}

// ImporDraf counts the imported recipients of a draft (or its sequence) that
// the dashboard does not know.
func (s *BroadcastService) ImporDraf(ctx context.Context, id int64) (models.BroadcastImporDraf, error) {
	var out models.BroadcastImporDraf
	b, err := s.q.GetBroadcast(ctx, id)
	if err != nil || b.Status != "draf" {
		return out, err
	}
	list, err := s.langkahDraf(ctx, b)
	if err != nil || len(list) == 0 {
		return out, err
	}
	var f models.BroadcastFilter
	if err := json.Unmarshal([]byte(list[0].Filter), &f); err != nil || !f.Impor.Aktif {
		return out, err
	}
	h, err := s.kumpulkan(ctx, s.q, f, list[0].KecualikanHari, s.t())
	return models.BroadcastImporDraf{Aktif: true, BelumDikenal: h.info.ImporBelumDikenal}, err
}

func toKontakDaftar(d queries.BroadcastKontakDaftarRow) models.BroadcastKontakDaftar {
	return models.BroadcastKontakDaftar{ID: d.ID, Nama: d.Nama, Jumlah: d.Jumlah, Pembuat: d.Pembuat, UpdatedAt: d.UpdatedAt.In(wib).Format("2006-01-02 15:04")}
}

func (s *BroadcastService) DaftarKontak(ctx context.Context) ([]models.BroadcastKontakDaftar, error) {
	rows, err := s.q.ListBroadcastKontakDaftar(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.BroadcastKontakDaftar, 0, len(rows))
	for _, d := range rows {
		out = append(out, toKontakDaftar(d))
	}
	return out, nil
}

// nomorDikenal is the set of numbers that belong to a lead, santri, or
// product buyer.
func nomorDikenal(ctx context.Context, q *queries.Querier) (map[string]bool, error) {
	list, err := q.BroadcastNomorDikenal(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(list))
	for _, raw := range list {
		if p := broadcastNomor(raw); p != "" {
			out[p] = true
		}
	}
	return out, nil
}

// PratinjauKontak reads a file without saving anything.
func (s *BroadcastService) PratinjauKontak(ctx context.Context, data []byte) (models.BroadcastKontakPratinjau, error) {
	p := models.BroadcastKontakPratinjau{Salah: []models.BroadcastKontakSalah{}, Contoh: []models.BroadcastKontak{}}
	baca, err := bacaKontakFile(data)
	if err != nil {
		return p, err
	}
	dikenal, err := nomorDikenal(ctx, s.q)
	if err != nil {
		return p, err
	}
	for _, k := range baca.Kontak {
		if !dikenal[k.Phone] {
			p.BelumDikenal++
		}
	}
	p.Valid, p.Dobel, p.SalahTotal = len(baca.Kontak), baca.Dobel, len(baca.Salah)
	p.Salah = append(p.Salah, baca.Salah[:min(len(baca.Salah), 100)]...)
	p.Contoh = append(p.Contoh, baca.Kontak[:min(len(baca.Kontak), 5)]...)
	return p, nil
}

// ImporKontak saves the valid contacts of a file to an existing list
// (daftarID > 0) or to a new list called nama.
func (s *BroadcastService) ImporKontak(ctx context.Context, data []byte, daftarID int64, nama string, userID int64) (models.BroadcastKontakHasil, error) {
	var hasil models.BroadcastKontakHasil
	nama = strings.Join(strings.Fields(nama), " ")
	if daftarID <= 0 && (nama == "" || len([]rune(nama)) > 60) {
		return hasil, broadcastInvalid("nama daftar wajib diisi, maksimal 60 karakter")
	}
	baca, err := bacaKontakFile(data)
	if err != nil {
		return hasil, err
	}
	if len(baca.Kontak) == 0 {
		return hasil, broadcastInvalid("tidak ada nomor yang bisa diimpor dari file ini")
	}
	now := s.t()
	err = s.withTx(ctx, func(q *queries.Querier) error {
		var sebelum int64
		if daftarID > 0 {
			lama, err := q.GetBroadcastKontakDaftar(ctx, daftarID)
			if err != nil {
				return err
			}
			sebelum = lama.Jumlah
			if err := q.TouchBroadcastKontakDaftar(ctx, daftarID, now); err != nil {
				return err
			}
		} else {
			ada, err := q.AdaNamaBroadcastKontakDaftar(ctx, nama)
			if err != nil {
				return err
			}
			if ada {
				return broadcastInvalid(fmt.Sprintf("daftar \"%s\" sudah ada; pakai nama lain atau tambahkan ke daftar itu", nama))
			}
			if daftarID, err = q.CreateBroadcastKontakDaftar(ctx, queries.BroadcastKontakDaftar{Nama: nama, DibuatOleh: sql0(userID), CreatedAt: now, UpdatedAt: now}); err != nil {
				return err
			}
		}
		for _, k := range baca.Kontak {
			if err := q.UpsertBroadcastKontak(ctx, queries.BroadcastKontak{DaftarID: daftarID, Phone: k.Phone, Nama: k.Nama, Program: k.Program, CreatedAt: now}); err != nil {
				return err
			}
		}
		d, err := q.GetBroadcastKontakDaftar(ctx, daftarID)
		if err != nil {
			return err
		}
		hasil.Daftar = toKontakDaftar(d)
		hasil.Baru = d.Jumlah - sebelum
		hasil.SudahAda = int64(len(baca.Kontak)) - hasil.Baru
		return nil
	})
	return hasil, err
}

// IsiDaftarKontak lists one page of a contact list, searched by name or number.
func (s *BroadcastService) IsiDaftarKontak(ctx context.Context, id int64, cari string, halaman int64) (models.BroadcastKontakDaftar, []models.BroadcastKontak, int64, error) {
	d, err := s.q.GetBroadcastKontakDaftar(ctx, id)
	if err != nil {
		return models.BroadcastKontakDaftar{}, nil, 0, err
	}
	cari = strings.TrimSpace(cari)
	nomor := ""
	if !strings.ContainsFunc(cari, unicode.IsLetter) {
		nomor = strings.TrimLeft(hanyaAngka(cari), "0") // "0812" matches the stored "62812"
	}
	rows, total, err := s.q.ListBroadcastKontak(ctx, id, cari, nomor, kontakPerHalaman, (max(halaman, 1)-1)*kontakPerHalaman)
	return toKontakDaftar(d), rows, total, err
}

func (s *BroadcastService) HapusKontak(ctx context.Context, daftarID, kontakID int64) error {
	n, err := s.q.DeleteBroadcastKontak(ctx, daftarID, kontakID)
	if err == nil && n == 0 {
		return broadcastInvalid("kontak tidak ditemukan")
	}
	return err
}

// HapusDaftarKontak refuses while a draft still sends to the list. Scheduled
// broadcasts are not affected: their recipients are already frozen.
func (s *BroadcastService) HapusDaftarKontak(ctx context.Context, id int64) error {
	return s.withTx(ctx, func(q *queries.Querier) error {
		if _, err := q.GetBroadcastKontakDaftar(ctx, id); err != nil {
			return err
		}
		draf, err := q.DrafPemakaiKontakDaftar(ctx, id)
		if err != nil {
			return err
		}
		if len(draf) > 0 {
			return broadcastInvalid(fmt.Sprintf("daftar masih dipakai draf \"%s\"; hapus dari draf itu dulu", strings.Join(draf, "\", \"")))
		}
		return q.DeleteBroadcastKontakDaftar(ctx, id)
	})
}
