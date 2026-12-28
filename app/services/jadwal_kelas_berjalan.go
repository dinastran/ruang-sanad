package services

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// New santri may join a running Reguler class (level I Pra Tahsin or II
// Tahsinul Qiraah, mixed) of the same gender and schedule while it has fewer
// than kelasBerjalanMaks santri. Running classes that share gender, days and
// start time form one offered slot (jadwal_penawaran, sumber kelas_berjalan);
// the CS AI sees only the slot, Admin Kelas picks the class at onboarding.
// kelasBerjalanMaks limits what is offered and suggested, not Admin Kelas: a
// santri they place themselves is limited by the class's kapasitas.
const (
	kelasBerjalanMaks       = 10
	kelasBerjalanTahanHari  = 30 // a paid, unplaced santri holds a seat this long
	kelasBerjalanKodePrefix = "kb-"
	kelasBerjalanCatatan    = "Kelas sudah berjalan: santri baru langsung bergabung pada pertemuan terdekat. " +
		"Untuk calon santri level 1 (Pra Tahsin) dan level 2 (Tahsinul Qiraah); satu kelas bisa campuran kedua level."
)

type kelasBerjalanSlot struct {
	kode   string
	hari   string
	mulai  string
	gender string
	kelas  []models.JadwalKelasBerjalanItem
}

// kelasBerjalanJadwal reads one class's days and start time: the active
// routine schedule when there is one, else the schedule text. It refuses a
// class whose days start at different times (a slot has one start time).
func kelasBerjalanJadwal(teks string, rutin []queries.ListJadwalRutinKelasAktifRow) ([]int, string, bool) {
	days := map[int]bool{}
	jam := ""
	if len(rutin) > 0 {
		for _, r := range rutin {
			if jam != "" && r.JamMulai != jam {
				return nil, "", false
			}
			jam = r.JamMulai
			days[int(r.Hari)] = true
		}
	} else {
		for _, seg := range strings.Split(teks, "&") {
			hari, j := parseJadwalKelas(seg)
			if j == "" || len(hari) == 0 {
				return nil, "", false
			}
			if jam != "" && j != jam {
				return nil, "", false
			}
			jam = j
			for d := range hari {
				n := int(d)
				if n == 0 {
					n = 7 // Ahad
				}
				days[n] = true
			}
		}
	}
	if _, ok := planningMinutes(jam); !ok || len(days) == 0 {
		return nil, "", false
	}
	out := make([]int, 0, len(days))
	for d := range days {
		out = append(out, d)
	}
	sort.Ints(out)
	return out, jam, true
}

func kelasBerjalanKode(gender string, days []int, jam string) string {
	var b strings.Builder
	for _, d := range days {
		fmt.Fprintf(&b, "%d", d)
	}
	return fmt.Sprintf("%s%s-%s-%s", kelasBerjalanKodePrefix, strings.ToLower(gender), b.String(), strings.ReplaceAll(jam, ":", ""))
}

func jamTambah(jam string, menit int) string {
	m, _ := planningMinutes(jam)
	m += menit
	if m >= 24*60 {
		m = 24*60 - 1
	}
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

// kelasBerjalanSlots groups the eligible running classes into slots.
func (s *JadwalPenawaranService) kelasBerjalanSlots(ctx context.Context) (map[string]*kelasBerjalanSlot, error) {
	rows, err := s.querier.ListKelasBerjalanPenawaran(ctx)
	if err != nil {
		return nil, err
	}
	rutin, err := s.querier.ListJadwalRutinKelasAktif(ctx, s.now().In(onboardingWIB).Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	perKelas := map[int64][]queries.ListJadwalRutinKelasAktifRow{}
	for _, r := range rutin {
		perKelas[r.KelasID] = append(perKelas[r.KelasID], r)
	}
	komposisi, err := komposisiLevelSemua(ctx, s.querier)
	if err != nil {
		return nil, err
	}
	out := map[string]*kelasBerjalanSlot{}
	for _, k := range rows {
		days, jam, ok := kelasBerjalanJadwal(k.Jadwal, perKelas[k.ID])
		if !ok {
			continue
		}
		kode := kelasBerjalanKode(k.JenisKelamin, days, jam)
		slot := out[kode]
		if slot == nil {
			slot = &kelasBerjalanSlot{kode: kode, hari: joinHari(days), mulai: jam, gender: k.JenisKelamin}
			out[kode] = slot
		}
		slot.kelas = append(slot.kelas, models.JadwalKelasBerjalanItem{
			KelasID: k.ID, Nama: k.NamaKelas, Level: k.Level, Terisi: k.Terisi,
			Sisa:       max(int64(kelasBerjalanMaks)-k.Terisi, 0),
			LevelLabel: labelLevel(k.Level, komposisi[k.ID]),
		})
	}
	return out, nil
}

// sinkronKelasBerjalan keeps the kelas_berjalan rows of jadwal_penawaran in
// step with the running classes. It writes only what changed. kuota_per_gender
// is kelasBerjalanMaks per class; a slot without classes is emptied and closed.
func (s *JadwalPenawaranService) sinkronKelasBerjalan(ctx context.Context, rows []queries.JadwalPenawaran) (map[string]*kelasBerjalanSlot, bool, error) {
	slots, err := s.kelasBerjalanSlots(ctx)
	if err != nil {
		return nil, false, err
	}
	now := s.now().UTC().Truncate(time.Second)
	existing := map[string]queries.JadwalPenawaran{}
	changed := false
	for _, r := range rows {
		if r.Sumber != models.JadwalSumberKelasBerjalan {
			continue
		}
		existing[r.Kode] = r
		if _, ok := slots[r.Kode]; !ok && (r.KuotaPerGender != 0 || r.IsBuka == 1) {
			if err := s.querier.KosongkanJadwalKelasBerjalan(ctx, queries.KosongkanJadwalKelasBerjalanParams{UpdatedAt: now, ID: r.ID}); err != nil {
				return nil, false, err
			}
			changed = true
		}
	}
	for kode, slot := range slots {
		kuota := int64(kelasBerjalanMaks * len(slot.kelas))
		if r, ok := existing[kode]; ok && r.KuotaPerGender == kuota && r.Catatan == kelasBerjalanCatatan {
			continue
		}
		if err := s.querier.UpsertJadwalKelasBerjalan(ctx, queries.UpsertJadwalKelasBerjalanParams{
			Kode: kode, Hari: slot.hari, JamMulai: slot.mulai, JamSelesai: jamTambah(slot.mulai, planningLessonMinutes),
			Gender: slot.gender, KuotaPerGender: kuota, Catatan: kelasBerjalanCatatan, Now: now,
		}); err != nil {
			return nil, false, err
		}
		changed = true
	}
	return slots, changed, nil
}
