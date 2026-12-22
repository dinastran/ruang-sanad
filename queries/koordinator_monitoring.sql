-- name: ListClassMonitoringSchedules :many
SELECT
    jp.id AS schedule_id,
    jp.kelas_id,
    k.nama_kelas,
    k.angkatan,
    k.level,
    k.frekuensi,
    k.jadwal AS jadwal_kelas,
    k.materi_individual,
    jp.tanggal,
    jp.jam_mulai,
    jp.catatan AS schedule_note,
    jp.status AS schedule_status,
    jp.is_reschedule,
    jp.jadwal_semula,
    jp.alasan_reschedule,
    k.guru_id AS guru_utama_id,
    COALESCE(gu.nama, '') AS guru_utama_nama,
    jp.guru_pengganti_id,
    COALESCE(gb.nama, '') AS guru_pengganti_nama,
    jp.alasan_badal,
    jp.alasan_batal,
    jp.is_susulan,
    jp.alasan_susulan,
    ua.id AS assigned_user_id,
    jp.pertemuan_id,
    COALESCE(p.status, '') AS meeting_status,
    COALESCE(p.jam_mulai, '') AS actual_start_time,
    COALESCE(p.jam_selesai, '') AS actual_end_time,
    COALESCE(p.materi, '') AS materi,
    COALESCE(p.catatan, '') AS meeting_note,
    p.created_at AS teacher_checked_in_at,
    -- Once attendance is recorded, judge completeness against the roster at
    -- meeting time (the absensi rows), not today's roster, so later enrolment
    -- or status changes don't reopen finished meetings.
    CAST(CASE
        WHEN EXISTS (SELECT 1 FROM absensi a WHERE a.pertemuan_id = jp.pertemuan_id)
            THEN (SELECT COUNT(*) FROM absensi a WHERE a.pertemuan_id = jp.pertemuan_id)
        ELSE (SELECT COUNT(*) FROM santri s WHERE s.kelas_id = k.id AND s.status = 'aktif')
    END AS INTEGER) AS active_student_count,
    (SELECT COUNT(*) FROM absensi a WHERE a.pertemuan_id = jp.pertemuan_id) AS attendance_count
FROM jadwal_pertemuan jp
JOIN kelas k ON k.id = jp.kelas_id
LEFT JOIN guru gu ON gu.id = k.guru_id
LEFT JOIN guru gb ON gb.id = jp.guru_pengganti_id
LEFT JOIN users ua ON ua.id = CASE WHEN jp.guru_pengganti_id IS NOT NULL THEN gb.user_id ELSE gu.user_id END
    AND ua.role IN ('guru', 'super_admin')
LEFT JOIN pertemuan p ON p.id = jp.pertemuan_id
WHERE substr(jp.tanggal, 1, 10) >= substr(sqlc.arg(start_date), 1, 10)
  AND substr(jp.tanggal, 1, 10) <= substr(sqlc.arg(end_date), 1, 10)
ORDER BY jp.tanggal, jp.jam_mulai, k.nama_kelas, jp.id;

-- name: ListMovedMonitoringSchedules :many
-- Jadwal yang di-reschedule keluar dari tanggal asalnya, untuk penanda
-- "Dipindah" pada tanggal asal. Tidak masuk KPI.
SELECT
    jp.id AS schedule_id,
    jp.kelas_id,
    k.nama_kelas,
    jp.tanggal,
    jp.jam_mulai,
    jp.jadwal_semula,
    jp.alasan_reschedule,
    jp.status AS schedule_status,
    k.guru_id AS guru_utama_id,
    COALESCE(gu.nama, '') AS guru_utama_nama,
    jp.guru_pengganti_id,
    COALESCE(gb.nama, '') AS guru_pengganti_nama
FROM jadwal_pertemuan jp
JOIN kelas k ON k.id = jp.kelas_id
LEFT JOIN guru gu ON gu.id = k.guru_id
LEFT JOIN guru gb ON gb.id = jp.guru_pengganti_id
WHERE jp.is_reschedule = 1
  AND length(jp.jadwal_semula) >= 10
  AND substr(jp.jadwal_semula, 1, 10) >= substr(sqlc.arg(start_date), 1, 10)
  AND substr(jp.jadwal_semula, 1, 10) <= substr(sqlc.arg(end_date), 1, 10)
  AND substr(jp.jadwal_semula, 1, 10) <> substr(jp.tanggal, 1, 10)
ORDER BY jp.jadwal_semula, k.nama_kelas, jp.id;

-- name: ListUnscheduledMonitoringMeetings :many
-- Pertemuan yang dimulai langsung oleh guru tanpa jadwal_pertemuan terkait.
SELECT
    p.id AS pertemuan_id,
    p.kelas_id,
    k.nama_kelas,
    k.angkatan,
    k.level,
    k.frekuensi,
    k.jadwal AS jadwal_kelas,
    k.materi_individual,
    p.tanggal,
    p.jam_mulai,
    p.jam_selesai,
    p.status AS meeting_status,
    p.materi,
    p.catatan AS meeting_note,
    p.created_at AS teacher_checked_in_at,
    k.guru_id AS guru_utama_id,
    COALESCE(gu.nama, '') AS guru_utama_nama,
    p.guru_pengganti_id,
    COALESCE(gb.nama, '') AS guru_pengganti_nama,
    p.alasan_badal,
    CAST(CASE
        WHEN EXISTS (SELECT 1 FROM absensi a WHERE a.pertemuan_id = p.id)
            THEN (SELECT COUNT(*) FROM absensi a WHERE a.pertemuan_id = p.id)
        ELSE (SELECT COUNT(*) FROM santri s WHERE s.kelas_id = k.id AND s.status = 'aktif')
    END AS INTEGER) AS active_student_count,
    (SELECT COUNT(*) FROM absensi a WHERE a.pertemuan_id = p.id) AS attendance_count
FROM pertemuan p
JOIN kelas k ON k.id = p.kelas_id
LEFT JOIN guru gu ON gu.id = k.guru_id
LEFT JOIN guru gb ON gb.id = p.guru_pengganti_id
WHERE substr(p.tanggal, 1, 10) >= substr(sqlc.arg(start_date), 1, 10)
  AND substr(p.tanggal, 1, 10) <= substr(sqlc.arg(end_date), 1, 10)
  AND NOT EXISTS (SELECT 1 FROM jadwal_pertemuan jp WHERE jp.pertemuan_id = p.id)
ORDER BY p.tanggal, p.jam_mulai, k.nama_kelas, p.id;

-- name: ListJadwalKelasBerhenti :many
-- Jadwal yang belum dimulai tetapi tidak perlu ditagih ke guru:
-- 1. Kelas sekarang berhenti (dinonaktifkan atau tanpa santri aktif) dan tidak
--    ada pertemuan lagi sejak tanggal jadwal itu. Jadwal yang terlewat sebelum
--    pertemuan terakhir tetap dinilai.
-- 2. Pada tanggal jadwal tidak ada santri kelas yang aktif menurut riwayat
--    status, mis. masa cuti kelas private yang sekarang sudah kembali.
SELECT jp.id
FROM jadwal_pertemuan jp
JOIN kelas k ON k.id = jp.kelas_id
WHERE jp.status = 'dijadwalkan'
  AND substr(jp.tanggal, 1, 10) >= substr(sqlc.arg(start_date), 1, 10)
  AND substr(jp.tanggal, 1, 10) <= substr(sqlc.arg(end_date), 1, 10)
  AND (
    (
        (k.is_aktif = 0 OR NOT EXISTS (SELECT 1 FROM santri s WHERE s.kelas_id = k.id AND s.status = 'aktif'))
        AND NOT EXISTS (
            SELECT 1 FROM pertemuan p
            WHERE p.kelas_id = k.id AND substr(p.tanggal, 1, 10) >= substr(jp.tanggal, 1, 10)
        )
    )
    OR (
        EXISTS (SELECT 1 FROM santri s WHERE s.kelas_id = k.id)
        AND NOT EXISTS (
            SELECT 1 FROM santri s
            WHERE s.kelas_id = k.id
              AND COALESCE(
                (SELECT l.status_baru FROM santri_status_log l
                 WHERE l.santri_id = s.id AND l.tanggal_efektif != ''
                   AND l.status_baru IN ('aktif', 'cuti', 'nonaktif', 'tidak_lanjut')
                   AND l.tanggal_efektif <= substr(jp.tanggal, 1, 10)
                 ORDER BY l.tanggal_efektif DESC, l.id DESC LIMIT 1),
                (SELECT l.status_lama FROM santri_status_log l
                 WHERE l.santri_id = s.id AND l.tanggal_efektif != ''
                   AND l.status_baru IN ('aktif', 'cuti', 'nonaktif', 'tidak_lanjut')
                   AND l.tanggal_efektif > substr(jp.tanggal, 1, 10)
                 ORDER BY l.tanggal_efektif, l.id LIMIT 1),
                s.status
              ) = 'aktif'
        )
    )
  )
ORDER BY jp.id;

-- name: ListSlotJadwal :many
-- Slot jadwal resmi (bukan sesi tambahan) untuk mencocokkan pertemuan yang
-- tidak terhubung ke jadwalnya. Lihat slot_terpenuhi.go.
SELECT id, kelas_id, tanggal, status
FROM jadwal_pertemuan
WHERE is_tambahan = 0
  AND status != 'dibatalkan'
  AND substr(tanggal, 1, 10) >= substr(sqlc.arg(start_date), 1, 10)
  AND substr(tanggal, 1, 10) <= substr(sqlc.arg(end_date), 1, 10)
ORDER BY kelas_id, tanggal, id;

-- name: ListPertemuanDiLuarSlot :many
-- Pertemuan yang tidak dimulai dari slot jadwal resmi: tanpa jadwal sama
-- sekali, atau dimulai dari sesi tambahan (jadwal_tambahan_id > 0).
SELECT p.id, p.kelas_id, p.tanggal, CAST(COALESCE(jp.id, 0) AS INTEGER) AS jadwal_tambahan_id
FROM pertemuan p
LEFT JOIN jadwal_pertemuan jp ON jp.kelas_id = p.kelas_id AND jp.pertemuan_id = p.id
WHERE substr(p.tanggal, 1, 10) >= substr(sqlc.arg(start_date), 1, 10)
  AND substr(p.tanggal, 1, 10) <= substr(sqlc.arg(end_date), 1, 10)
  AND (jp.id IS NULL OR jp.is_tambahan = 1)
ORDER BY p.kelas_id, p.tanggal, p.id;

-- name: GetMonitoringMeetingDetail :one
SELECT
    p.id,
    p.tanggal,
    p.jam_mulai,
    p.jam_selesai,
    p.status,
    p.materi,
    p.catatan,
    p.created_at,
    p.guru_pengganti_id,
    COALESCE(gb.nama, '') AS guru_pengganti_nama,
    p.alasan_badal,
    CAST(CASE
        WHEN EXISTS (SELECT 1 FROM absensi a WHERE a.pertemuan_id = p.id)
            THEN (SELECT COUNT(*) FROM absensi a WHERE a.pertemuan_id = p.id)
        ELSE (SELECT COUNT(*) FROM santri s WHERE s.kelas_id = p.kelas_id AND s.status = 'aktif')
    END AS INTEGER) AS active_student_count,
    (SELECT COUNT(*) FROM absensi a WHERE a.pertemuan_id = p.id) AS attendance_count
FROM pertemuan p
LEFT JOIN guru gb ON gb.id = p.guru_pengganti_id
WHERE p.id = ?;

-- name: GetMonitoringReminderTarget :one
SELECT
    jp.id AS schedule_id,
    jp.kelas_id,
    k.nama_kelas,
    jp.tanggal,
    jp.jam_mulai,
    jp.status,
    COALESCE(gb.nama, gu.nama, '') AS assigned_teacher_name,
    ua.id AS assigned_user_id
FROM jadwal_pertemuan jp
JOIN kelas k ON k.id = jp.kelas_id
LEFT JOIN guru gu ON gu.id = k.guru_id
LEFT JOIN guru gb ON gb.id = jp.guru_pengganti_id
LEFT JOIN users ua ON ua.id = CASE WHEN jp.guru_pengganti_id IS NOT NULL THEN gb.user_id ELSE gu.user_id END
    AND ua.role IN ('guru', 'super_admin')
WHERE jp.id = ? AND jp.kelas_id = ?;

-- name: CountRecentScheduleReminders :one
SELECT COUNT(*)
FROM notifications
WHERE reference_type = 'jadwal_pertemuan'
  AND reference_id = sqlc.arg(schedule_id)
  AND type = sqlc.arg(kind)
  AND created_at >= datetime('now', '-5 minutes');

-- name: ListMonitoringAttendanceByMeeting :many
SELECT
    s.id AS santri_id,
    s.nama AS santri_nama,
    s.id_mahasantri,
    COALESCE(a.status, 'belum_diisi') AS attendance_status,
    COALESCE(a.catatan, '') AS attendance_note,
    COALESCE(a.batas_materi, '') AS batas_materi
FROM santri s
LEFT JOIN absensi a ON a.santri_id = s.id AND a.pertemuan_id = sqlc.arg(pertemuan_id)
-- Recorded attendance keeps the roster as it was at the meeting; before any
-- attendance exists, fall back to the current active roster.
WHERE a.id IS NOT NULL
   OR (
        s.kelas_id = sqlc.arg(kelas_id) AND s.status = 'aktif'
        AND NOT EXISTS (SELECT 1 FROM absensi x WHERE x.pertemuan_id = sqlc.arg(pertemuan_id))
   )
ORDER BY s.nama;

-- name: CreateClassMonitoringNote :one
INSERT INTO class_monitoring_notes (jadwal_pertemuan_id, note, created_by)
VALUES (?, ?, ?)
RETURNING id;

-- name: ListClassMonitoringNotes :many
SELECT
    n.id,
    n.jadwal_pertemuan_id,
    n.note,
    n.created_at,
    COALESCE(u.name, 'Sistem') AS author_name
FROM class_monitoring_notes n
LEFT JOIN users u ON u.id = n.created_by
WHERE n.jadwal_pertemuan_id = ?
ORDER BY n.created_at DESC, n.id DESC;

-- name: CreateScheduleActivityLog :exec
INSERT INTO schedule_activity_logs (jadwal_pertemuan_id, action, details, created_by)
VALUES (?, ?, ?, ?);

-- name: ListScheduleActivityLogs :many
SELECT
    l.id,
    l.jadwal_pertemuan_id,
    l.action,
    l.details,
    l.created_at,
    COALESCE(u.name, 'Sistem') AS actor_name
FROM schedule_activity_logs l
LEFT JOIN users u ON u.id = l.created_by
WHERE l.jadwal_pertemuan_id = ?
ORDER BY l.created_at DESC, l.id DESC;

-- name: CreateNotification :one
INSERT INTO notifications (
    user_id, type, title, message, action_url,
    reference_type, reference_id, created_by
) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: ListNotificationsForUser :many
SELECT id, type, title, message, action_url, read_at, created_at
FROM notifications
WHERE user_id = ?
ORDER BY (read_at IS NULL) DESC, created_at DESC, id DESC
LIMIT 20;

-- name: MarkNotificationRead :execrows
UPDATE notifications
SET read_at = COALESCE(read_at, CURRENT_TIMESTAMP)
WHERE id = ? AND user_id = ?;
