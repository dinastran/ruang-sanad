package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/maulanashalihin/laju-go/app/models"
)

// PerGuru lists every teacher with the active classes they hold and the
// aktif/cuti santri in them. Inactive teachers appear only while they still
// hold an active class; active classes without a teacher come last.
func (s *KelasService) PerGuru(ctx context.Context) (*models.KelasPerGuru, error) {
	gurus, err := s.querier.GuruListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("daftar guru: %w", err)
	}
	kelasList, err := s.querier.ListKelasAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("daftar kelas: %w", err)
	}
	santriList, err := s.querier.ListSantriBerkelasRingkas(ctx)
	if err != nil {
		return nil, fmt.Errorf("daftar santri: %w", err)
	}
	levels, err := s.querier.ListLevel(ctx)
	if err != nil {
		return nil, fmt.Errorf("daftar level: %w", err)
	}
	komposisi, err := komposisiLevelSemua(ctx, s.querier)
	if err != nil {
		return nil, fmt.Errorf("komposisi level: %w", err)
	}

	namaLevel := make(map[string]string, len(levels))
	for _, l := range levels {
		namaLevel[l.Kode] = l.Nama
	}
	santriKelas := make(map[int64][]models.KelasPerGuruSantri)
	for _, m := range santriList {
		id := m.KelasID.Int64
		santriKelas[id] = append(santriKelas[id], models.KelasPerGuruSantri{ID: m.ID, Nama: m.Nama, Status: m.Status})
	}
	namaGuru := make(map[int64]string, len(gurus))
	for _, g := range gurus {
		namaGuru[g.ID] = g.Nama
	}

	hasil := &models.KelasPerGuru{Guru: []models.KelasPerGuruBaris{}, KelasNonaktif: []models.KelasPerGuruKelas{}}
	kelasGuru := make(map[int64][]models.KelasPerGuruKelas)
	for _, k := range kelasList {
		santri := santriKelas[k.ID]
		if santri == nil {
			santri = []models.KelasPerGuruSantri{}
		}
		kodeLevel := []string{k.Level}
		if campuran := komposisi[k.ID]; len(campuran) > 0 {
			kodeLevel = kodeLevel[:0]
			for _, l := range campuran {
				kodeLevel = append(kodeLevel, l.Level)
			}
		}
		level := make([]string, 0, len(kodeLevel))
		for _, kode := range kodeLevel {
			if nama := namaLevel[kode]; nama != "" {
				level = append(level, nama)
			} else if kode != "" {
				level = append(level, "Level "+kode)
			}
		}
		// An unknown guru_id falls into the "no teacher" row so totals add up.
		guruID := int64(0)
		if _, ada := namaGuru[k.GuruID.Int64]; k.GuruID.Valid && ada {
			guruID = k.GuruID.Int64
		}
		item := models.KelasPerGuruKelas{
			ID:           k.ID,
			Judul:        judulKelasRapi(k.Tipe, k.Frekuensi, level, k.SubIndex),
			Jadwal:       jadwalKelasRapi(k.Jadwal),
			Angkatan:     k.Angkatan,
			JenisKelamin: k.JenisKelamin,
			GuruNama:     namaGuru[guruID],
			Santri:       santri,
		}
		if k.IsAktif == 0 {
			if len(santri) > 0 {
				hasil.KelasNonaktif = append(hasil.KelasNonaktif, item)
			}
			continue
		}
		kelasGuru[guruID] = append(kelasGuru[guruID], item)
	}

	for _, g := range gurus {
		kelas := kelasGuru[g.ID]
		if g.IsAktif == 0 && len(kelas) == 0 {
			continue
		}
		hasil.Guru = append(hasil.Guru, barisPerGuru(g.ID, g.Nama, g.Gelar, g.IsAktif == 1, kelas))
	}
	if kelas := kelasGuru[0]; len(kelas) > 0 {
		hasil.Guru = append(hasil.Guru, barisPerGuru(0, "", "", true, kelas))
	}
	return hasil, nil
}

func barisPerGuru(id int64, nama, gelar string, aktif bool, kelas []models.KelasPerGuruKelas) models.KelasPerGuruBaris {
	if kelas == nil {
		kelas = []models.KelasPerGuruKelas{}
	}
	baris := models.KelasPerGuruBaris{GuruID: id, Nama: nama, Gelar: gelar, IsAktif: aktif, JumlahKelas: len(kelas), Kelas: kelas}
	for _, k := range kelas {
		baris.JumlahSantri += len(k.Santri)
		for _, m := range k.Santri {
			if m.Status == "cuti" {
				baris.JumlahCuti++
			}
		}
	}
	return baris
}

// judulKelasRapi builds a short class title, e.g. "Private 1x · PT", from the
// class's own fields. Empty parts are skipped.
func judulKelasRapi(tipe, frekuensi string, level []string, subIndex int64) string {
	bagian := make([]string, 0, 3)
	if awal := strings.TrimSpace(tipe + " " + strings.TrimSuffix(frekuensi, "/pekan")); awal != "" {
		bagian = append(bagian, awal)
	}
	rapi := make([]string, len(level))
	for i, l := range level {
		if l == "TALAQQI" {
			l = "Talaqqi"
		}
		rapi[i] = l
	}
	if len(rapi) > 0 {
		bagian = append(bagian, strings.Join(rapi, " & "))
	}
	if subIndex > 1 {
		bagian = append(bagian, fmt.Sprintf("Kelas %d", subIndex))
	}
	return strings.Join(bagian, " · ")
}

// jadwalKelasRapi shortens "Sabtu, jam 08.30 WIB" to "Sabtu 08.30".
func jadwalKelasRapi(jadwal string) string {
	return strings.NewReplacer(", jam ", " ", " WIB", "").Replace(jadwal)
}
