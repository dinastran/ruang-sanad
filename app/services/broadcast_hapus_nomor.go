package services

// Hapus nomor dari daftar penerima satu broadcast: sebelum dijadwalkan lewat
// BroadcastFilter.Kecuali, sesudahnya dengan membatalkan baris yang masih antre.

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

const broadcastMaksKecuali = 5000

var (
	// nomorRapat: a number written without spaces, 0812-3456-7890 included.
	nomorRapat = regexp.MustCompile(`\+?\d[\d.()\-]{7,}\d`)
	// nomorRenggang: a run of digit groups separated by spaces.
	nomorRenggang = regexp.MustCompile(`\+?\d[\d.()+\-\s]{7,}\d`)
)

// nomorTeks normalizes a number found in free text. It is stricter than
// broadcastNomor, so a date or a list number is not read as a phone.
func nomorTeks(raw string) string {
	if n := len(hanyaAngka(raw)); n < 9 || n > 15 {
		return ""
	}
	return broadcastNomor(raw)
}

// BacaNomorTeks reads the phone numbers in pasted text, one per line or
// separated by commas; names and list numbers may be around them. gagal holds
// the pieces without a readable number, so nothing is dropped silently.
func BacaNomorTeks(teks string) (nomor, gagal []string) {
	for _, bagian := range strings.FieldsFunc(teks, func(r rune) bool { return strings.ContainsRune("\n\r,;\t", r) }) {
		if bagian = strings.TrimSpace(bagian); bagian == "" {
			continue
		}
		dapat := []string{}
		for _, m := range nomorRapat.FindAllString(bagian, -1) {
			if n := nomorTeks(m); n != "" {
				dapat = append(dapat, n)
			}
		}
		if len(dapat) == 0 {
			if n := nomorTeks(gabungNomor(nomorRenggang.FindString(bagian))); n != "" {
				dapat = append(dapat, n)
			}
		}
		if len(dapat) == 0 {
			gagal = append(gagal, potong(bagian, 60))
			continue
		}
		for _, n := range dapat {
			if !slices.Contains(nomor, n) {
				nomor = append(nomor, n)
			}
		}
	}
	return nomor, gagal
}

// gabungNomor joins the digit groups of one spaced number, without a list
// number in front of it ("1 0812 3456 7890").
func gabungNomor(s string) string {
	kata := strings.Fields(s)
	for len(kata) > 0 && !strings.HasPrefix(kata[0], "+") && !strings.HasPrefix(kata[0], "0") && !strings.HasPrefix(kata[0], "8") && !strings.HasPrefix(kata[0], "62") {
		kata = kata[1:]
	}
	return strings.Join(kata, "")
}

// rapikanKecuali normalizes and de-duplicates removed numbers. A number that
// cannot be read is refused: the person would think it is off the list.
func rapikanKecuali(list []string) ([]string, error) {
	out := make([]string, 0, len(list))
	ada := make(map[string]bool, len(list))
	for _, raw := range list {
		p := broadcastNomor(raw)
		if p == "" {
			return nil, broadcastInvalid(fmt.Sprintf("nomor yang dihapus tidak valid: %q", potong(raw, 40)))
		}
		if !ada[p] {
			ada[p] = true
			out = append(out, p)
		}
	}
	if len(out) > broadcastMaksKecuali {
		return nil, broadcastInvalid(fmt.Sprintf("maksimal %d nomor yang dihapus per broadcast", broadcastMaksKecuali))
	}
	return out, nil
}

// HapusPenerima takes numbers out of a scheduled broadcast. Only recipients
// still waiting in the queue are affected; it returns how many were removed.
// In a follow-up sequence the later steps for them stop as well (rilisLangkah).
func (s *BroadcastService) HapusPenerima(ctx context.Context, id int64, nomor []string, userID int64) (int64, error) {
	list, err := rapikanKecuali(nomor)
	if err != nil {
		return 0, err
	}
	var jumlah int64
	err = s.withTx(ctx, func(q *queries.Querier) error {
		b, err := q.GetBroadcast(ctx, id)
		if err != nil {
			return err
		}
		if b.Status != "terjadwal" && b.Status != "berjalan" && b.Status != "dijeda" {
			return ErrBroadcastStatus
		}
		nama, err := q.BroadcastUserName(ctx, userID)
		if err != nil {
			return err
		}
		alasan := "dihapus dari daftar"
		if nama != "" {
			alasan += " oleh " + nama
		}
		jumlah, err = q.CancelBroadcastAntreNomor(ctx, id, list, alasan, s.t())
		return err
	})
	return jumlah, err
}

// kataCari splits a search box into a name and a number (digits as stored:
// "0812" matches "62812"). A search with letters is for names only.
func kataCari(cari string) (nama, nomor string) {
	nama = strings.TrimSpace(cari)
	if !strings.ContainsFunc(nama, unicode.IsLetter) {
		nomor = strings.TrimPrefix(hanyaAngka(nama), "0")
	}
	return nama, nomor
}

// dihapusAwal lists the removed numbers in order; kumpulkan fills in who they
// are when they match the filter.
func dihapusAwal(kecuali []string) ([]models.BroadcastKandidat, map[string]int) {
	out, posisi := make([]models.BroadcastKandidat, len(kecuali)), make(map[string]int, len(kecuali))
	for i, p := range kecuali {
		out[i], posisi[p] = models.BroadcastKandidat{Phone: p}, i
	}
	return out, posisi
}
