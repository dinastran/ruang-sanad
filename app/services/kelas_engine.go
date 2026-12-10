package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/queries"
)

const DefaultKapasitas = 15

type billingFrequencyReconciler interface {
	ReconcileFrequencyChangeWithQuerier(*queries.Querier, int64, string, string, time.Time) error
}

type KelasEngineService struct {
	querier *queries.Querier
	billing billingFrequencyReconciler
}

func NewKelasEngineService(querier *queries.Querier) *KelasEngineService {
	return &KelasEngineService{querier: querier}
}

func (s *KelasEngineService) WithBilling(billing billingFrequencyReconciler) *KelasEngineService {
	s.billing = billing
	return s
}

func (s *KelasEngineService) WithQuerier(querier *queries.Querier) *KelasEngineService {
	var billing billingFrequencyReconciler
	if s != nil {
		billing = s.billing
	}
	return &KelasEngineService{querier: querier, billing: billing}
}

func (s *KelasEngineService) HitungTipe(kelasKode string) string {
	kode := strings.TrimSpace(strings.ToUpper(kelasKode))
	switch {
	case strings.HasPrefix(kode, "SP"):
		return "Semi Private"
	case strings.HasPrefix(kode, "P"):
		return "Private"
	case strings.HasPrefix(kode, "R"):
		return "Reguler"
	}
	return ""
}

func (s *KelasEngineService) HitungFrekuensi(kelasKode string) string {
	kode := strings.ToUpper(kelasKode)
	switch {
	case strings.Contains(kode, "16X"):
		return "16x pertemuan"
	case strings.Contains(kode, "4X"):
		return "4x pertemuan"
	case strings.Contains(kode, "2X"):
		return "2x/pekan"
	case strings.Contains(kode, "1X"):
		return "1x/pekan"
	}
	return ""
}

// HitungIsLengkap decides whether a santri has enough kelas-placement data to be
// assigned to a class. It intentionally does NOT require tipe/frekuensi: those are
// derived from kelas_kode (a CS field) and many kode formats don't encode them, so
// requiring them would leave santri stuck in "Perlu Dilengkapi" forever even after
// Admin Kelas fills level & jadwal. The fields below are exactly what forms a kelas.
func (s *KelasEngineService) HitungIsLengkap(nama, angkatan, level, jadwal, jenisKelamin string) bool {
	return nama != "" && angkatan != "" && level != "" && jadwal != "" && jenisKelamin != ""
}

// joinSegments joins the non-empty parts with " | " so class keys/names stay clean
// even when optional segments (tipe, frekuensi) are absent.
func joinSegments(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return strings.Join(out, " | ")
}

// BuatKunciKelas builds the grouping key. It keys on kelas_kode (which encodes
// tipe + frekuensi) and the level KODE (stable), so two santri with the same
// placement land in the same class bucket.
func (s *KelasEngineService) BuatKunciKelas(kelasKode, jenisKelamin, levelKode, frekuensi, jadwal, angkatan string) string {
	return joinSegments(kelasKode, jenisKelamin, levelKode, frekuensi, jadwal, angkatan)
}

// namaKelas renders the human-readable class name using the level NAMA (e.g.
// "TQ A") rather than its kode: JK | KodeKelas | Level | Frekuensi | Jadwal | Angkatan.
func namaKelas(jenisKelamin, kelasKode, levelNama, frekuensi, jadwal, angkatan string) string {
	return joinSegments(jenisKelamin, kelasKode, levelNama, frekuensi, jadwal, angkatan)
}

// resolveLevelNama maps a level kode to its display nama, falling back to the
// kode itself when the level isn't found in master data.
func (s *KelasEngineService) resolveLevelNama(ctx context.Context, levelKode string) string {
	if levelKode == "" {
		return ""
	}
	if lv, err := s.querier.GetLevelByKode(ctx, levelKode); err == nil && lv.Nama != "" {
		return lv.Nama
	}
	return levelKode
}

func (s *KelasEngineService) ProcessSantri(ctx context.Context, santri *queries.Santri) error {
	return s.ProcessSantriDenganGuru(ctx, santri, 0)
}

// ProcessSantriDenganGuru places a santri like ProcessSantri, but when guruID > 0
// the guru is part of the placement key: the santri only joins a class with the
// same kunci that belongs to that guru or has no guru yet. A class owned by a
// different guru is never reused, so its guru is never overwritten; a new
// sub-class is created for the chosen guru instead.
func (s *KelasEngineService) ProcessSantriDenganGuru(ctx context.Context, santri *queries.Santri, guruID int64) error {
	tipe := s.HitungTipe(santri.KelasKode)
	frekuensi := s.HitungFrekuensi(santri.KelasKode)
	isLengkap := s.HitungIsLengkap(santri.Nama, santri.AngkatanKelas, santri.Level, santri.Jadwal, santri.JenisKelamin)

	// A planned class has an intentional allocation key, not the legacy
	// grouping key. Ordinary profile edits must not silently auto-move
	// these students to a new class. Explicit manual transfers still use
	// PindahkanSantri instead.
	if santri.KelasID.Valid {
		planned, err := s.querier.IsActivatedClassForSantri(ctx, santri.ID, santri.KelasID.Int64)
		if err != nil {
			return fmt.Errorf("cek penempatan planning: %w", err)
		}
		if planned {
			class, err := s.querier.GetKelasByID(ctx, santri.KelasID.Int64)
			if err != nil {
				return err
			}
			if !isLengkap || class.IsAktif != 1 || class.JenisKelamin != santri.JenisKelamin ||
				class.Angkatan != santri.AngkatanKelas ||
				(class.Level != santri.Level && !bisaLevelCampur(class.Tipe, class.Level, santri.Level)) ||
				class.Frekuensi != frekuensi || class.Jadwal != santri.Jadwal ||
				!strings.EqualFold(class.Tipe, tipe) ||
				(guruID > 0 && (!class.GuruID.Valid || class.GuruID.Int64 != guruID)) {
				return errors.New("perubahan penempatan kelas planning harus melalui tindakan pindah kelas yang eksplisit")
			}
			if err := s.querier.UpdateSantriEngine(ctx, queries.UpdateSantriEngineParams{
				Tipe: tipe, Frekuensi: frekuensi, IsLengkap: 1,
				KelasID: santri.KelasID, UpdatedAt: time.Now(), ID: santri.ID,
			}); err != nil {
				return err
			}
			return sinkronMateriIndividual(ctx, s.querier, santri.KelasID.Int64)
		}
	}

	var kelasID sql.NullInt64
	oldClassExists := false
	oldClassKey := ""
	// In a mixed-level class the santri's own level differs from the class's
	// base level; compare keys with the base level so they stay put.
	levelKunciLama := santri.Level
	if santri.KelasID.Valid {
		current, err := s.querier.GetKelasByID(ctx, santri.KelasID.Int64)
		if err == nil {
			oldClassExists = true
			if current.IsAktif == 1 && guruCocok(current.GuruID, guruID) {
				oldClassKey = current.KunciKelas
				if bisaLevelCampur(current.Tipe, current.Level, santri.Level) && strings.EqualFold(current.Tipe, tipe) {
					levelKunciLama = current.Level
				}
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("get kelas saat ini: %w", err)
		}
	}

	if isLengkap {
		levelNama := s.resolveLevelNama(ctx, santri.Level)
		kunciKelas := s.BuatKunciKelas(santri.KelasKode, santri.JenisKelamin, santri.Level, frekuensi, santri.Jadwal, santri.AngkatanKelas)
		kunciLama := s.BuatKunciKelas(santri.KelasKode, santri.JenisKelamin, levelKunciLama, frekuensi, santri.Jadwal, santri.AngkatanKelas)
		if oldClassExists && (oldClassKey == kunciKelas || oldClassKey == kunciLama) {
			kelasID = santri.KelasID
		}
		if !kelasID.Valid {
			assignedID, err := s.assignKeKelas(ctx, kunciKelas, santri.KelasKode, tipe, santri.JenisKelamin, santri.Level, levelNama, frekuensi, santri.Jadwal, santri.AngkatanKelas, guruID)
			if err != nil {
				return fmt.Errorf("assign ke kelas: %w", err)
			}
			kelasID = sql.NullInt64{Int64: assignedID, Valid: true}
		}
	}

	classChanged := santri.KelasID.Valid && (!kelasID.Valid || santri.KelasID.Int64 != kelasID.Int64)
	enteringClass := kelasID.Valid && (!santri.KelasID.Valid || santri.KelasID.Int64 != kelasID.Int64)
	// Same rule as PindahkanSantri: don't change a roster mid-meeting.
	if santri.Status == StatusSantriAktif {
		if classChanged && oldClassExists {
			if err := ensureTanpaPertemuanBerlangsung(ctx, s.querier, santri.KelasID); err != nil {
				return fmt.Errorf("kelas asal: %w", err)
			}
		}
		if enteringClass {
			if err := ensureTanpaPertemuanBerlangsung(ctx, s.querier, kelasID); err != nil {
				return fmt.Errorf("kelas tujuan: %w", err)
			}
		}
	}
	if classChanged && oldClassExists {
		if err := s.querier.DecrementJumlahSantri(ctx, santri.KelasID.Int64); err != nil {
			return fmt.Errorf("decrement kelas lama: %w", err)
		}
	}

	now := time.Now()
	if err := s.querier.UpdateSantriEngine(ctx, queries.UpdateSantriEngineParams{
		Tipe:      tipe,
		Frekuensi: frekuensi,
		IsLengkap: boolToInt64(isLengkap),
		KelasID:   kelasID,
		UpdatedAt: now,
		ID:        santri.ID,
	}); err != nil {
		return err
	}
	if kelasID.Valid {
		if err := sinkronMateriIndividual(ctx, s.querier, kelasID.Int64); err != nil {
			return err
		}
	}
	if s.billing != nil && santri.Frekuensi != frekuensi {
		if err := s.billing.ReconcileFrequencyChangeWithQuerier(s.querier, santri.ID, santri.Frekuensi, frekuensi, now); err != nil {
			return fmt.Errorf("reconcile billing setelah perubahan frekuensi: %w", err)
		}
	}
	if kelasID.Valid && (!santri.KelasID.Valid || santri.KelasID.Int64 != kelasID.Int64) {
		anchor := int64(0)
		next, err := s.querier.GetNextPertemuanKe(ctx, kelasID.Int64)
		if err != nil {
			return fmt.Errorf("get pertemuan kelas tujuan: %w", err)
		}
		if next > 1 {
			anchor = next
		}
		return s.querier.UpdateSantriPertemuanAwal(ctx, queries.UpdateSantriPertemuanAwalParams{PertemuanAwal: anchor, UpdatedAt: now, ID: santri.ID})
	}
	return nil
}

// guruCocok reports whether a class with kelasGuru can take a santri whose
// chosen guru is guruID. guruID <= 0 means no guru was chosen.
func guruCocok(kelasGuru sql.NullInt64, guruID int64) bool {
	return guruID <= 0 || !kelasGuru.Valid || kelasGuru.Int64 == guruID
}

func (s *KelasEngineService) assignKeKelas(ctx context.Context, kunciKelas, kelasKode, tipe, jenisKelamin, levelKode, levelNama, frekuensi, jadwal, angkatan string, guruID int64) (int64, error) {
	kelasList, err := s.querier.FindKelasByKunci(ctx, kunciKelas)
	if err != nil {
		return 0, err
	}

	// With a chosen guru, prefer that guru's own class before an unassigned one.
	passes := []func(sql.NullInt64) bool{func(g sql.NullInt64) bool { return guruCocok(g, guruID) }}
	if guruID > 0 {
		passes = []func(sql.NullInt64) bool{
			func(g sql.NullInt64) bool { return g.Valid && g.Int64 == guruID },
			func(g sql.NullInt64) bool { return !g.Valid },
		}
	}
	for _, cocok := range passes {
		for _, k := range kelasList {
			if cocok(k.GuruID) && k.JumlahSantri < k.Kapasitas {
				if err := s.querier.IncrementJumlahSantri(ctx, k.ID); err != nil {
					return 0, err
				}
				return k.ID, nil
			}
		}
	}

	subIndex, err := s.querier.GetNextKelasSubIndexByKunci(ctx, kunciKelas)
	if err != nil {
		return 0, err
	}

	nama := namaKelas(jenisKelamin, kelasKode, levelNama, frekuensi, jadwal, angkatan)
	if subIndex > 1 {
		nama = fmt.Sprintf("%s — Kelas %d", nama, subIndex)
	}

	result, err := s.querier.CreateKelas(ctx, queries.CreateKelasParams{
		KunciKelas:   kunciKelas,
		Angkatan:     angkatan,
		Tipe:         tipe,
		JenisKelamin: jenisKelamin,
		Level:        levelKode,
		Frekuensi:    frekuensi,
		Jadwal:       jadwal,
		SubIndex:     subIndex,
		NamaKelas:    nama,
		GuruID:       sql.NullInt64{Int64: guruID, Valid: guruID > 0},
		Kapasitas:    DefaultKapasitas,
		JumlahSantri: 1,
		CreatedAt:    time.Now(),
	})
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := aktifkanMateriIndividualLevel(ctx, s.querier, id, levelKode); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *KelasEngineService) PindahkanSantri(ctx context.Context, santriID, kelasTujuanID int64) error {
	santri, err := s.querier.GetSantriByID(ctx, santriID)
	if err != nil {
		return err
	}
	kelasTujuan, err := s.querier.GetKelasByID(ctx, kelasTujuanID)
	if err != nil {
		return err
	}
	if kelasTujuan.IsAktif != 1 {
		return errors.New("kelas tujuan tidak aktif")
	}
	if santri.JenisKelamin != kelasTujuan.JenisKelamin {
		return errors.New("jenis kelamin santri tidak sesuai dengan kelas tujuan")
	}
	if kelasTujuan.JumlahSantri >= kelasTujuan.Kapasitas && (!santri.KelasID.Valid || santri.KelasID.Int64 != kelasTujuanID) {
		return fmt.Errorf("kelas tujuan sudah penuh (kapasitas %d)", kelasTujuan.Kapasitas)
	}

	sudahDiKelas := santri.KelasID.Valid && santri.KelasID.Int64 == kelasTujuanID
	levelSantri := kelasTujuan.Level
	campur := bisaLevelCampur(kelasTujuan.Tipe, kelasTujuan.Level, santri.Level)
	if santri.Level != kelasTujuan.Level && campur {
		levelSantri = santri.Level
	}
	// A class holding (or about to hold) more than one level is capped at
	// kelasBerjalanMaks, whatever the joining santri's level.
	if campur && !sudahDiKelas {
		komposisi, err := komposisiLevelKelas(ctx, s.querier, kelasTujuanID)
		if err != nil {
			return err
		}
		levelSetelah := map[string]bool{levelSantri: true}
		var terisi int64
		for _, k := range komposisi {
			levelSetelah[k.Level] = true
			terisi += k.Jumlah
		}
		if len(levelSetelah) > 1 && terisi >= kelasBerjalanMaks {
			return fmt.Errorf("kelas campur level sudah maksimal %d santri", kelasBerjalanMaks)
		}
	}

	kelasKode := santri.KelasKode
	if strings.Contains(kelasTujuan.KunciKelas, " | ") {
		kelasKode = kelasKodeDariKunci(kelasTujuan.KunciKelas, kelasTujuan.JenisKelamin)
	}
	now := time.Now()
	updateTarget := queries.UpdateSantriKelasParams{
		KelasID:       sql.NullInt64{Int64: kelasTujuanID, Valid: true},
		AngkatanKelas: kelasTujuan.Angkatan,
		KelasKode:     kelasKode,
		Level:         levelSantri,
		Jadwal:        kelasTujuan.Jadwal,
		Tipe:          kelasTujuan.Tipe,
		Frekuensi:     kelasTujuan.Frekuensi,
		UpdatedAt:     now,
		ID:            santriID,
	}
	if sudahDiKelas {
		if err := s.querier.UpdateSantriKelas(ctx, updateTarget); err != nil {
			return err
		}
		if err := sinkronMateriIndividual(ctx, s.querier, kelasTujuanID); err != nil {
			return err
		}
		if s.billing != nil && santri.Frekuensi != kelasTujuan.Frekuensi {
			return s.billing.ReconcileFrequencyChangeWithQuerier(s.querier, santriID, santri.Frekuensi, kelasTujuan.Frekuensi, now)
		}
		return nil
	}
	// Moving an aktif santri changes both rosters; a meeting in progress in
	// either class could then not be finished.
	if santri.Status == StatusSantriAktif {
		if err := ensureTanpaPertemuanBerlangsung(ctx, s.querier, santri.KelasID); err != nil {
			return fmt.Errorf("kelas asal: %w", err)
		}
		if err := ensureTanpaPertemuanBerlangsung(ctx, s.querier, sql.NullInt64{Int64: kelasTujuanID, Valid: true}); err != nil {
			return fmt.Errorf("kelas tujuan: %w", err)
		}
	}

	if santri.KelasID.Valid {
		if err := s.querier.DecrementJumlahSantri(ctx, santri.KelasID.Int64); err != nil {
			return err
		}
	}

	if err := s.querier.UpdateSantriKelas(ctx, updateTarget); err != nil {
		return err
	}
	if s.billing != nil && santri.Frekuensi != kelasTujuan.Frekuensi {
		if err := s.billing.ReconcileFrequencyChangeWithQuerier(s.querier, santriID, santri.Frekuensi, kelasTujuan.Frekuensi, now); err != nil {
			return fmt.Errorf("reconcile billing setelah pindah frekuensi: %w", err)
		}
	}
	anchor := int64(0)
	next, err := s.querier.GetNextPertemuanKe(ctx, kelasTujuanID)
	if err != nil {
		return fmt.Errorf("get pertemuan kelas tujuan: %w", err)
	}
	if next > 1 {
		anchor = next
	}
	if err := s.querier.UpdateSantriPertemuanAwal(ctx, queries.UpdateSantriPertemuanAwalParams{PertemuanAwal: anchor, UpdatedAt: now, ID: santriID}); err != nil {
		return err
	}
	if err := sinkronMateriIndividual(ctx, s.querier, kelasTujuanID); err != nil {
		return err
	}

	return s.querier.IncrementJumlahSantri(ctx, kelasTujuanID)
}

func boolToInt64(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
