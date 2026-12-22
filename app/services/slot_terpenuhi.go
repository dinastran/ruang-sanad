package services

import (
	"context"
	"sort"
	"time"

	"github.com/maulanashalihin/laju-go/app/queries"
)

// Slot jadwal dan pertemuan hanya terhubung bila guru menekan Mulai pada slot
// itu. Kelas yang dimajukan sehari, dimulai spontan, atau dibuat sebagai sesi
// tambahan meninggalkan slotnya berstatus "dijadwalkan", sehingga guru yang
// sudah mengabsen tetap terbaca belum. Pencocokan di sini memakai aturan yang
// sama dengan dashboard guru: slot terpenuhi oleh pertemuan sejak sehari
// sebelumnya sampai sebelum slot berikutnya kelas itu.

const (
	slotMajuHari   = 1 // pertemuan paling awal sehari sebelum slot
	slotMundurHari = 6 // paling lambat enam hari sesudahnya bila tidak ada slot berikutnya
)

type pemenuhSlot struct {
	PertemuanID int64
	Tanggal     string
	// JadwalTambahanID > 0 bila pertemuan dimulai dari sesi tambahan.
	JadwalTambahanID int64
}

// cariPemenuhSlot returns, per jadwal ID, the meeting that fulfils a slot in
// [start, end] that is due but was never started. One meeting fulfils at most
// one slot; the closest date wins.
func cariPemenuhSlot(ctx context.Context, q *queries.Querier, start, end time.Time, hariIni string) (map[int64]pemenuhSlot, error) {
	// Slot dan pertemuan di sekitar rentang ikut dibaca agar hasilnya sama,
	// berapa pun rentang yang sedang dibuka.
	dari, sampai := start.AddDate(0, 0, -7), end.AddDate(0, 0, 7)
	slots, err := q.ListSlotJadwal(ctx, queries.ListSlotJadwalParams{StartDate: dari, EndDate: sampai})
	if err != nil {
		return nil, err
	}
	meetings, err := q.ListPertemuanDiLuarSlot(ctx, queries.ListPertemuanDiLuarSlotParams{StartDate: dari, EndDate: sampai})
	if err != nil {
		return nil, err
	}
	return cocokkanSlot(slots, meetings, hariIni), nil
}

func cocokkanSlot(slots []queries.ListSlotJadwalRow, meetings []queries.ListPertemuanDiLuarSlotRow, hariIni string) map[int64]pemenuhSlot {
	perKelas := map[int64][]queries.ListPertemuanDiLuarSlotRow{}
	for _, m := range meetings {
		perKelas[m.KelasID] = append(perKelas[m.KelasID], m)
	}

	type pasangan struct {
		slotID, jarak int64
		tanggalSlot   string
		pertemuan     queries.ListPertemuanDiLuarSlotRow
	}
	var calon []pasangan
	for i, slot := range slots { // terurut per kelas lalu tanggal
		tanggal := slot.Tanggal.Format("2006-01-02")
		if slot.Status != "dijadwalkan" || tanggal > hariIni {
			continue
		}
		awal := geserTanggal(tanggal, -slotMajuHari)
		akhir := geserTanggal(tanggal, slotMundurHari+1)
		for _, berikut := range slots[i+1:] {
			if berikut.KelasID != slot.KelasID {
				break
			}
			if t := berikut.Tanggal.Format("2006-01-02"); t > tanggal {
				akhir = min(akhir, t)
				break
			}
		}
		for _, m := range perKelas[slot.KelasID] {
			t := m.Tanggal.Format("2006-01-02")
			if t < awal || t >= akhir {
				continue
			}
			calon = append(calon, pasangan{slotID: slot.ID, jarak: selisihHari(tanggal, t), tanggalSlot: tanggal, pertemuan: m})
		}
	}
	sort.SliceStable(calon, func(i, j int) bool {
		a, b := calon[i], calon[j]
		if a.jarak != b.jarak {
			return a.jarak < b.jarak
		}
		if a.tanggalSlot != b.tanggalSlot {
			return a.tanggalSlot < b.tanggalSlot
		}
		if a.slotID != b.slotID {
			return a.slotID < b.slotID
		}
		return a.pertemuan.ID < b.pertemuan.ID
	})

	hasil := map[int64]pemenuhSlot{}
	terpakai := map[int64]bool{}
	for _, c := range calon {
		if _, sudah := hasil[c.slotID]; sudah || terpakai[c.pertemuan.ID] {
			continue
		}
		terpakai[c.pertemuan.ID] = true
		hasil[c.slotID] = pemenuhSlot{
			PertemuanID:      c.pertemuan.ID,
			Tanggal:          c.pertemuan.Tanggal.Format("2006-01-02"),
			JadwalTambahanID: c.pertemuan.JadwalTambahanID,
		}
	}
	return hasil
}

func selisihHari(a, b string) int64 {
	ta, errA := time.Parse("2006-01-02", a)
	tb, errB := time.Parse("2006-01-02", b)
	if errA != nil || errB != nil {
		return 0
	}
	hari := int64(tb.Sub(ta).Hours() / 24)
	if hari < 0 {
		return -hari
	}
	return hari
}
