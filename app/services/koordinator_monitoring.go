package services

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

type KoordinatorMonitoringService struct {
	querier       *queries.Querier
	jadwalService *JadwalPertemuanService
}

func NewKoordinatorMonitoringService(querier *queries.Querier, jadwalService *JadwalPertemuanService) *KoordinatorMonitoringService {
	return &KoordinatorMonitoringService{querier: querier, jadwalService: jadwalService}
}

func (s *KoordinatorMonitoringService) List(filter models.ClassMonitoringFilter) (*models.ClassMonitoringResponse, error) {
	start, end, err := monitoringDateRange(filter.StartDate, filter.EndDate)
	if err != nil {
		return nil, err
	}
	if err := s.jadwalService.EnsureRoutineOccurrences(start, end, nil); err != nil {
		return nil, err
	}
	extraScheduleIDs, err := s.querier.ListExtraScheduleIDsForRange(context.Background(), start, end)
	if err != nil {
		return nil, err
	}
	rows, err := s.querier.ListClassMonitoringSchedules(context.Background(), queries.ListClassMonitoringSchedulesParams{
		StartDate: start,
		EndDate:   end,
	})
	if err != nil {
		return nil, err
	}
	unscheduled, err := s.querier.ListUnscheduledMonitoringMeetings(context.Background(), queries.ListUnscheduledMonitoringMeetingsParams{
		StartDate: start,
		EndDate:   end,
	})
	if err != nil {
		return nil, err
	}

	now := time.Now()
	pemenuh, err := cariPemenuhSlot(context.Background(), s.querier, start, end, now.In(wib).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	berhenti, err := s.jadwalKelasBerhenti(start, end)
	if err != nil {
		return nil, err
	}
	items := make([]models.ClassMonitoringItem, 0, len(rows)+len(unscheduled))
	// Pertemuan yang sudah tampil pada slot yang dipenuhinya tidak diulang
	// sebagai sesi spontan atau sesi tambahan.
	tampilDiSlot := map[int64]bool{}
	for _, row := range rows {
		item := mapClassMonitoringItem(row, now)
		item.IsTambahan = extraScheduleIDs[item.ScheduleID]
		if p, ok := pemenuh[item.ScheduleID]; ok {
			if err := s.isiSlotDariPertemuan(&item, p); err != nil {
				return nil, err
			}
			tampilDiSlot[p.PertemuanID] = true
		} else if berhenti[item.ScheduleID] {
			tandaiKelasBerhenti(&item)
		}
		item.KpiStatus = monitoringKpiStatus(item)
		items = append(items, item)
	}
	items = slices.DeleteFunc(items, func(item models.ClassMonitoringItem) bool {
		return item.IsTambahan && item.PertemuanID != nil && tampilDiSlot[*item.PertemuanID]
	})
	for _, row := range unscheduled {
		if tampilDiSlot[row.PertemuanID] {
			continue
		}
		item := mapUnscheduledMonitoringItem(row)
		item.KpiStatus = monitoringKpiStatus(item)
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Tanggal != items[j].Tanggal {
			return items[i].Tanggal < items[j].Tanggal
		}
		if items[i].JamMulai != items[j].JamMulai {
			return items[i].JamMulai < items[j].JamMulai
		}
		return items[i].NamaKelas < items[j].NamaKelas
	})

	response := &models.ClassMonitoringResponse{
		Items:    make([]models.ClassMonitoringItem, 0, len(items)),
		Dipindah: []models.ClassMonitoringMoved{},
	}
	for _, item := range items {
		if filter.GuruID > 0 && !monitoringMatchesGuru(item, filter.GuruID) {
			continue
		}
		if filter.KelasID > 0 && item.KelasID != filter.KelasID {
			continue
		}
		// KPI dihitung sebelum filter status agar memfilter status tidak
		// mengubah nilai. Dengan filter guru, KPI hanya untuk kelas yang
		// guru tersebut PIC-nya (badal dinilai pada guru PIC kelas).
		if filter.GuruID == 0 || (item.GuruUtamaID != nil && *item.GuruUtamaID == filter.GuruID) {
			updateMonitoringKpi(&response.Summary, item)
		}
		if filter.Status != "" && item.Status != filter.Status {
			continue
		}
		if err := s.enrichMonitoringItem(&item, pemenuh[item.ScheduleID].JadwalTambahanID); err != nil {
			return nil, err
		}
		response.Items = append(response.Items, item)
		updateMonitoringSummary(&response.Summary, item)
	}
	// Penanda "Dipindah" bersifat informasi; disembunyikan saat memfilter status.
	if filter.Status == "" {
		moved, err := s.querier.ListMovedMonitoringSchedules(context.Background(), queries.ListMovedMonitoringSchedulesParams{
			StartDate: start,
			EndDate:   end,
		})
		if err != nil {
			return nil, err
		}
		for _, row := range moved {
			item := mapMovedMonitoringItem(row)
			if filter.KelasID > 0 && item.KelasID != filter.KelasID {
				continue
			}
			if filter.GuruID > 0 && !movedMatchesGuru(item, filter.GuruID) {
				continue
			}
			response.Dipindah = append(response.Dipindah, item)
		}
	}
	if response.Summary.Dinilai > 0 {
		dinilai := float64(response.Summary.Dinilai)
		response.Summary.KeterlaksanaanJadwal = float64(response.Summary.Terlaksana) / dinilai * 100
		response.Summary.KetepatanJadwal = float64(response.Summary.TerlaksanaSesuaiJadwal) / dinilai * 100
	}
	return response, nil
}

func (s *KoordinatorMonitoringService) SendReminder(actorID, scheduleID, kelasID int64, req models.MonitoringReminderRequest) error {
	kind := strings.TrimSpace(req.Kind)
	if kind != "presensi_guru" && kind != "absensi_peserta" {
		return fmt.Errorf("jenis pengingat tidak valid")
	}
	target, err := s.querier.GetMonitoringReminderTarget(context.Background(), queries.GetMonitoringReminderTargetParams{
		ID:      scheduleID,
		KelasID: kelasID,
	})
	if err != nil {
		return fmt.Errorf("jadwal tidak ditemukan")
	}
	if target.Status == "dibatalkan" {
		return fmt.Errorf("jadwal sudah dibatalkan")
	}
	if kind == "presensi_guru" && target.Status != "dijadwalkan" {
		return fmt.Errorf("pertemuan sudah dimulai, pengingat presensi tidak diperlukan")
	}
	berhenti, err := s.jadwalKelasBerhenti(target.Tanggal, target.Tanggal)
	if err != nil {
		return err
	}
	if berhenti[scheduleID] {
		return fmt.Errorf("tidak ada santri aktif di kelas ini pada jadwal tersebut, pengingat tidak diperlukan")
	}
	if !target.AssignedUserID.Valid {
		return fmt.Errorf("guru yang bertugas belum terhubung ke akun pengguna")
	}

	title := "Pengingat presensi kelas"
	defaultMessage := fmt.Sprintf("Mohon segera melakukan presensi untuk kelas %s pada %s pukul %s.", target.NamaKelas, target.Tanggal.Format("02/01/2006"), target.JamMulai)
	if kind == "absensi_peserta" {
		title = "Pengingat absensi peserta"
		defaultMessage = fmt.Sprintf("Mohon lengkapi absensi peserta kelas %s pada %s.", target.NamaKelas, target.Tanggal.Format("02/01/2006"))
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		message = defaultMessage
	}

	ctx := context.Background()
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := s.querier.WithTx(tx)
	recent, err := q.CountRecentScheduleReminders(ctx, queries.CountRecentScheduleRemindersParams{
		ScheduleID: sql.NullInt64{Int64: scheduleID, Valid: true},
		Kind:       kind,
	})
	if err != nil {
		return err
	}
	if recent > 0 {
		return fmt.Errorf("pengingat yang sama baru saja dikirim, coba lagi beberapa menit lagi")
	}
	if _, err := q.CreateNotification(ctx, queries.CreateNotificationParams{
		UserID:        target.AssignedUserID.Int64,
		Type:          kind,
		Title:         title,
		Message:       message,
		ActionUrl:     "/app/guru/jadwal-pertemuan",
		ReferenceType: "jadwal_pertemuan",
		ReferenceID:   sql.NullInt64{Int64: scheduleID, Valid: true},
		CreatedBy:     sql.NullInt64{Int64: actorID, Valid: true},
	}); err != nil {
		return err
	}
	if err := q.CreateScheduleActivityLog(ctx, queries.CreateScheduleActivityLogParams{
		JadwalPertemuanID: scheduleID,
		Action:            "pengingat_dikirim",
		Details:           title + " kepada " + target.AssignedTeacherName,
		CreatedBy:         sql.NullInt64{Int64: actorID, Valid: true},
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *KoordinatorMonitoringService) AddNote(actorID, scheduleID, kelasID int64, req models.MonitoringNoteRequest) error {
	note := strings.TrimSpace(req.Note)
	if note == "" {
		return fmt.Errorf("catatan tindak lanjut wajib diisi")
	}
	ctx := context.Background()
	if _, err := s.querier.GetJadwalPertemuanByID(ctx, queries.GetJadwalPertemuanByIDParams{ID: scheduleID, KelasID: kelasID}); err != nil {
		return fmt.Errorf("jadwal tidak ditemukan")
	}
	_, err := s.querier.CreateClassMonitoringNote(ctx, queries.CreateClassMonitoringNoteParams{
		JadwalPertemuanID: scheduleID,
		Note:              note,
		CreatedBy:         sql.NullInt64{Int64: actorID, Valid: true},
	})
	return err
}

// Reschedule, AssignSubstitute and Cancel change the schedule and write the
// activity log in one transaction, so a failed log never leaves a changed
// schedule behind an error message.
func (s *KoordinatorMonitoringService) Reschedule(actorID, scheduleID, kelasID int64, req models.RescheduleRequest) error {
	return s.withScheduleTx(func(ctx context.Context, q *queries.Querier) error {
		if err := s.jadwalService.reschedule(ctx, q, scheduleID, kelasID, req); err != nil {
			return err
		}
		return logScheduleActivity(ctx, q, actorID, scheduleID, "jadwal_diubah", fmt.Sprintf("Jadwal diubah ke %s pukul %s. %s", req.TanggalBaru, req.JamBaru, strings.TrimSpace(req.Alasan)))
	})
}

func (s *KoordinatorMonitoringService) AssignSubstitute(actorID, scheduleID, kelasID int64, req models.BadalRequest) error {
	return s.withScheduleTx(func(ctx context.Context, q *queries.Querier) error {
		if err := s.jadwalService.badal(ctx, q, scheduleID, kelasID, req); err != nil {
			return err
		}
		return logScheduleActivity(ctx, q, actorID, scheduleID, "guru_pengganti_ditetapkan", strings.TrimSpace(req.Alasan))
	})
}

func (s *KoordinatorMonitoringService) Cancel(actorID, scheduleID, kelasID int64, req models.MonitoringCancelRequest) error {
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return fmt.Errorf("alasan pembatalan wajib diisi")
	}
	return s.withScheduleTx(func(ctx context.Context, q *queries.Querier) error {
		if err := batalkanJadwal(ctx, q, scheduleID, kelasID, reason); err != nil {
			return err
		}
		return logScheduleActivity(ctx, q, actorID, scheduleID, "jadwal_dibatalkan", reason)
	})
}

func (s *KoordinatorMonitoringService) withScheduleTx(fn func(ctx context.Context, q *queries.Querier) error) error {
	ctx := context.Background()
	tx, err := s.querier.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(ctx, s.querier.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

func logScheduleActivity(ctx context.Context, q *queries.Querier, actorID, scheduleID int64, action, details string) error {
	return q.CreateScheduleActivityLog(ctx, queries.CreateScheduleActivityLogParams{
		JadwalPertemuanID: scheduleID,
		Action:            action,
		Details:           strings.TrimSpace(details),
		CreatedBy:         sql.NullInt64{Int64: actorID, Valid: true},
	})
}

// jadwalKelasBerhenti returns the unstarted schedules in the range that belong
// to a stopped class or fall in a period without any active santri.
func (s *KoordinatorMonitoringService) jadwalKelasBerhenti(start, end time.Time) (map[int64]bool, error) {
	ids, err := s.querier.ListJadwalKelasBerhenti(context.Background(), queries.ListJadwalKelasBerhentiParams{StartDate: start, EndDate: end})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func tandaiKelasBerhenti(item *models.ClassMonitoringItem) {
	item.Status = "kelas_berhenti"
	item.JatuhTempo = false
	item.NeedsAction = false
	item.TeacherAttendance = "tidak_berlaku"
	item.StudentAttendance = "tidak_berlaku"
}

// isiSlotDariPertemuan shows an unstarted slot with the meeting that fulfilled
// it. A meeting on another date counts as held, but not as on schedule.
func (s *KoordinatorMonitoringService) isiSlotDariPertemuan(item *models.ClassMonitoringItem, p pemenuhSlot) error {
	m, err := s.querier.GetMonitoringMeetingDetail(context.Background(), p.PertemuanID)
	if err != nil {
		return err
	}
	item.PertemuanID = &m.ID
	item.Status = "berlangsung"
	if m.Status == "selesai" {
		item.Status = "selesai"
	}
	item.JatuhTempo = true
	if p.Tanggal != item.Tanggal {
		item.TerlaksanaTanggal = p.Tanggal
	}
	item.ActualStartTime = p.Tanggal + " " + m.JamMulai
	if m.JamSelesai != "" {
		item.ActualEndTime = p.Tanggal + " " + m.JamSelesai
	}
	item.TeacherCheckedInAt = m.CreatedAt.In(wib).Format("2006-01-02 15:04")
	item.TeacherAttendance = "hadir"
	if item.TerlaksanaTanggal == "" && item.TeacherCheckedInAt > item.Tanggal+" "+item.JamMulai {
		item.TeacherAttendance = "terlambat"
	}
	item.ActiveStudentCount = m.ActiveStudentCount
	item.AttendanceCount = m.AttendanceCount
	item.StudentAttendance = "belum_lengkap"
	if m.AttendanceCount >= m.ActiveStudentCount {
		item.StudentAttendance = "lengkap"
	}
	item.Materi = m.Materi
	item.MeetingNote = m.Catatan
	if item.GuruPenggantiID == nil && m.GuruPenggantiID.Valid {
		item.GuruPenggantiID = nullInt64Ptr(m.GuruPenggantiID)
		item.GuruPenggantiNama = m.GuruPenggantiNama
		item.AlasanBadal = m.AlasanBadal
	}
	item.NeedsAction = item.Status == "selesai" && item.StudentAttendance != "lengkap"
	return nil
}

// enrichMonitoringItem loads attendance, notes and activity. jadwalTambahanID
// is the extra session whose meeting fulfilled this slot (0 = none); its notes
// and activity are shown with the slot.
func (s *KoordinatorMonitoringService) enrichMonitoringItem(item *models.ClassMonitoringItem, jadwalTambahanID int64) error {
	ctx := context.Background()
	if item.PertemuanID != nil {
		rows, err := s.querier.ListMonitoringAttendanceByMeeting(ctx, queries.ListMonitoringAttendanceByMeetingParams{
			PertemuanID: *item.PertemuanID,
			KelasID:     sql.NullInt64{Int64: item.KelasID, Valid: true},
		})
		if err != nil {
			return err
		}
		item.Attendance = make([]models.MonitoringAttendance, 0, len(rows))
		for _, row := range rows {
			item.Attendance = append(item.Attendance, models.MonitoringAttendance{
				SantriID:         row.SantriID,
				SantriNama:       row.SantriNama,
				IDMahasantri:     row.IDMahasantri,
				AttendanceStatus: row.AttendanceStatus,
				AttendanceNote:   row.AttendanceNote,
				BatasMateri:      row.BatasMateri,
			})
		}
	}

	// Catatan dan riwayat terikat ke jadwal_pertemuan; pertemuan tanpa jadwal tidak memilikinya.
	if item.TanpaJadwal {
		return nil
	}

	scheduleIDs := []int64{item.ScheduleID}
	if jadwalTambahanID > 0 {
		scheduleIDs = append(scheduleIDs, jadwalTambahanID)
	}
	item.Notes = []models.MonitoringNote{}
	item.Activities = []models.ScheduleActivity{}
	for _, id := range scheduleIDs {
		notes, err := s.querier.ListClassMonitoringNotes(ctx, id)
		if err != nil {
			return err
		}
		for _, row := range notes {
			item.Notes = append(item.Notes, models.MonitoringNote{ID: row.ID, Note: row.Note, AuthorName: row.AuthorName, CreatedAt: row.CreatedAt.In(wib).Format("2006-01-02 15:04")})
		}
		activities, err := s.querier.ListScheduleActivityLogs(ctx, id)
		if err != nil {
			return err
		}
		for _, row := range activities {
			item.Activities = append(item.Activities, models.ScheduleActivity{ID: row.ID, Action: row.Action, Details: row.Details, ActorName: row.ActorName, CreatedAt: row.CreatedAt.In(wib).Format("2006-01-02 15:04")})
		}
	}
	return nil
}

func mapClassMonitoringItem(row queries.ListClassMonitoringSchedulesRow, now time.Time) models.ClassMonitoringItem {
	scheduledDate := row.Tanggal.Format("2006-01-02")
	scheduledAt, _ := time.ParseInLocation("2006-01-02 15:04", scheduledDate+" "+row.JamMulai, wib)
	status := "belum_mulai"
	isDue := !scheduledAt.After(now)
	switch {
	case row.ScheduleStatus == "dibatalkan":
		status = "dibatalkan"
	case row.ScheduleStatus == "selesai" || row.MeetingStatus == "selesai":
		status = "selesai"
		isDue = true
	case row.ScheduleStatus == "dimulai" || row.MeetingStatus == "berlangsung" || row.MeetingStatus == "menyelesaikan":
		status = "berlangsung"
	case !scheduledAt.After(now):
		if scheduledDate < now.In(wib).Format("2006-01-02") {
			status = "tidak_terlaksana"
		} else {
			status = "terlambat"
		}
	}

	teacherAttendance := "belum_hadir"
	checkedInAt := ""
	if row.TeacherCheckedInAt.Valid {
		checkedInAt = row.TeacherCheckedInAt.Time.In(wib).Format("2006-01-02 15:04")
		teacherAttendance = "hadir"
		if row.TeacherCheckedInAt.Time.After(scheduledAt) {
			teacherAttendance = "terlambat"
		}
	}
	studentAttendance := "belum_tersedia"
	if row.PertemuanID.Valid {
		studentAttendance = "belum_lengkap"
		if row.AttendanceCount >= row.ActiveStudentCount {
			studentAttendance = "lengkap"
		}
	}
	if status == "dibatalkan" {
		teacherAttendance = "tidak_berlaku"
		studentAttendance = "tidak_berlaku"
	}

	item := models.ClassMonitoringItem{
		ScheduleID:         row.ScheduleID,
		KelasID:            row.KelasID,
		NamaKelas:          row.NamaKelas,
		Angkatan:           row.Angkatan,
		Level:              row.Level,
		Frekuensi:          row.Frekuensi,
		JadwalKelas:        row.JadwalKelas,
		MateriIndividual:   row.MateriIndividual == 1,
		Tanggal:            row.Tanggal.Format("2006-01-02"),
		JamMulai:           row.JamMulai,
		ScheduleNote:       row.ScheduleNote,
		Status:             status,
		ScheduleStatus:     row.ScheduleStatus,
		JatuhTempo:         isDue,
		IsReschedule:       row.IsReschedule == 1,
		JadwalSemula:       row.JadwalSemula,
		AlasanReschedule:   row.AlasanReschedule,
		GuruUtamaNama:      row.GuruUtamaNama,
		GuruPenggantiNama:  row.GuruPenggantiNama,
		AlasanBadal:        row.AlasanBadal,
		AlasanBatal:        row.AlasanBatal,
		IsSusulan:          row.IsSusulan == 1,
		AlasanSusulan:      row.AlasanSusulan,
		ActualStartTime:    row.ActualStartTime,
		ActualEndTime:      row.ActualEndTime,
		TeacherCheckedInAt: checkedInAt,
		TeacherAttendance:  teacherAttendance,
		StudentAttendance:  studentAttendance,
		ActiveStudentCount: row.ActiveStudentCount,
		AttendanceCount:    row.AttendanceCount,
		Materi:             row.Materi,
		MeetingNote:        row.MeetingNote,
		NeedsAction:        status == "terlambat" || status == "tidak_terlaksana" || (status == "selesai" && studentAttendance != "lengkap"),
		Attendance:         []models.MonitoringAttendance{},
		Notes:              []models.MonitoringNote{},
		Activities:         []models.ScheduleActivity{},
	}
	item.GuruUtamaID = nullInt64Ptr(row.GuruUtamaID)
	item.GuruPenggantiID = nullInt64Ptr(row.GuruPenggantiID)
	item.AssignedUserID = nullInt64Ptr(row.AssignedUserID)
	item.PertemuanID = nullInt64Ptr(row.PertemuanID)
	return item
}

func mapUnscheduledMonitoringItem(row queries.ListUnscheduledMonitoringMeetingsRow) models.ClassMonitoringItem {
	status := "berlangsung"
	if row.MeetingStatus == "selesai" {
		status = "selesai"
	}
	studentAttendance := "belum_lengkap"
	if row.AttendanceCount >= row.ActiveStudentCount {
		studentAttendance = "lengkap"
	}
	pertemuanID := row.PertemuanID
	item := models.ClassMonitoringItem{
		KelasID:            row.KelasID,
		TanpaJadwal:        true,
		NamaKelas:          row.NamaKelas,
		Angkatan:           row.Angkatan,
		Level:              row.Level,
		Frekuensi:          row.Frekuensi,
		JadwalKelas:        row.JadwalKelas,
		MateriIndividual:   row.MateriIndividual == 1,
		Tanggal:            row.Tanggal.Format("2006-01-02"),
		JamMulai:           row.JamMulai,
		Status:             status,
		ScheduleStatus:     "tanpa_jadwal",
		JatuhTempo:         false,
		GuruUtamaNama:      row.GuruUtamaNama,
		GuruPenggantiNama:  row.GuruPenggantiNama,
		AlasanBadal:        row.AlasanBadal,
		PertemuanID:        &pertemuanID,
		ActualStartTime:    row.Tanggal.Format("2006-01-02") + " " + row.JamMulai,
		TeacherCheckedInAt: row.TeacherCheckedInAt.In(wib).Format("2006-01-02 15:04"),
		TeacherAttendance:  "hadir",
		StudentAttendance:  studentAttendance,
		ActiveStudentCount: row.ActiveStudentCount,
		AttendanceCount:    row.AttendanceCount,
		Materi:             row.Materi,
		MeetingNote:        row.MeetingNote,
		NeedsAction:        status == "selesai" && studentAttendance != "lengkap",
		Attendance:         []models.MonitoringAttendance{},
		Notes:              []models.MonitoringNote{},
		Activities:         []models.ScheduleActivity{},
	}
	if row.JamSelesai != "" {
		item.ActualEndTime = row.Tanggal.Format("2006-01-02") + " " + row.JamSelesai
	}
	item.GuruUtamaID = nullInt64Ptr(row.GuruUtamaID)
	item.GuruPenggantiID = nullInt64Ptr(row.GuruPenggantiID)
	return item
}

func monitoringDateRange(startValue, endValue string) (time.Time, time.Time, error) {
	if startValue == "" {
		startValue = time.Now().In(wib).Format("2006-01-02")
	}
	if endValue == "" {
		endValue = startValue
	}
	start, err := time.ParseInLocation("2006-01-02", startValue, wib)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("tanggal awal tidak valid")
	}
	end, err := time.ParseInLocation("2006-01-02", endValue, wib)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("tanggal akhir tidak valid")
	}
	if end.Before(start) {
		return time.Time{}, time.Time{}, fmt.Errorf("tanggal akhir tidak boleh sebelum tanggal awal")
	}
	if end.Sub(start) > 31*24*time.Hour {
		return time.Time{}, time.Time{}, fmt.Errorf("rentang monitoring maksimal 31 hari")
	}
	return start, end, nil
}

func mapMovedMonitoringItem(row queries.ListMovedMonitoringSchedulesRow) models.ClassMonitoringMoved {
	semula := strings.TrimSpace(row.JadwalSemula)
	tanggalSemula, jamSemula := semula, ""
	if len(semula) >= 10 {
		tanggalSemula = semula[:10]
		jamSemula = strings.TrimSpace(semula[10:])
	}
	return models.ClassMonitoringMoved{
		ScheduleID:        row.ScheduleID,
		KelasID:           row.KelasID,
		NamaKelas:         row.NamaKelas,
		JadwalSemula:      semula,
		TanggalSemula:     tanggalSemula,
		JamSemula:         jamSemula,
		TanggalBaru:       row.Tanggal.Format("2006-01-02"),
		JamBaru:           row.JamMulai,
		AlasanReschedule:  row.AlasanReschedule,
		ScheduleStatus:    row.ScheduleStatus,
		GuruUtamaID:       nullInt64Ptr(row.GuruUtamaID),
		GuruUtamaNama:     row.GuruUtamaNama,
		GuruPenggantiID:   nullInt64Ptr(row.GuruPenggantiID),
		GuruPenggantiNama: row.GuruPenggantiNama,
	}
}

func movedMatchesGuru(item models.ClassMonitoringMoved, guruID int64) bool {
	return (item.GuruUtamaID != nil && *item.GuruUtamaID == guruID) || (item.GuruPenggantiID != nil && *item.GuruPenggantiID == guruID)
}

func monitoringMatchesGuru(item models.ClassMonitoringItem, guruID int64) bool {
	return (item.GuruUtamaID != nil && *item.GuruUtamaID == guruID) || (item.GuruPenggantiID != nil && *item.GuruPenggantiID == guruID)
}

func updateMonitoringSummary(summary *models.ClassMonitoringSummary, item models.ClassMonitoringItem) {
	summary.Total++
	switch item.Status {
	case "belum_mulai":
		summary.BelumMulai++
	case "terlambat":
		summary.BelumMulai++
	case "berlangsung":
		summary.Berlangsung++
	case "selesai":
		summary.Selesai++
	case "dibatalkan":
		summary.Dibatalkan++
	case "kelas_berhenti":
		summary.KelasBerhenti++
	}
	if item.NeedsAction {
		summary.PerluTindakan++
	}
}

func updateMonitoringKpi(summary *models.ClassMonitoringSummary, item models.ClassMonitoringItem) {
	if item.KpiStatus == "di_luar_kpi" {
		return
	}
	dipindah := item.IsReschedule || item.TerlaksanaTanggal != ""
	summary.TotalJadwal++
	switch item.KpiStatus {
	case "terlaksana", "tidak_terlaksana":
		summary.Dinilai++
		if item.KpiStatus == "terlaksana" {
			summary.Terlaksana++
			if !dipindah && item.GuruPenggantiID == nil {
				summary.TerlaksanaSesuaiJadwal++
			}
		} else {
			summary.TidakTerlaksana++
		}
		if dipindah {
			summary.Reschedule++
		}
		if item.GuruPenggantiID != nil {
			summary.Badal++
		}
	case "belum_final":
		summary.BelumFinal++
	case "dibatalkan":
		summary.JadwalDibatalkan++
	}
}

// monitoringKpiStatus classifies an item for the KPI. Only final outcomes are
// scored: a session still running, or today's class that has not started yet,
// is "belum_final" until it is closed or the day ends.
func monitoringKpiStatus(item models.ClassMonitoringItem) string {
	if item.TanpaJadwal || item.IsTambahan || item.Status == "kelas_berhenti" {
		return "di_luar_kpi"
	}
	switch item.Status {
	case "selesai":
		return "terlaksana"
	case "tidak_terlaksana":
		return "tidak_terlaksana"
	case "dibatalkan":
		return "dibatalkan"
	case "berlangsung", "terlambat":
		return "belum_final"
	default:
		return "akan_datang"
	}
}
