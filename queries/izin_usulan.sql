-- Usulan izin dari balasan santri (Fase 3, PRD riayah Admin Kelas).

-- name: ListPengingatTerkirimSantri :many
-- Recent reminders delivered to a santri, newest first, with their meeting.
SELECT o.reference_id AS jadwal_id, o.sent_at, jp.status AS jadwal_status,
       CAST(substr(jp.tanggal, 1, 10) AS TEXT) AS tanggal, jp.jam_mulai
FROM wa_outbox o
JOIN jadwal_pertemuan jp ON jp.id = o.reference_id
WHERE o.channel = 'gowa_admin_kelas' AND o.purpose = 'pengingat_kelas' AND o.reference_type = 'jadwal_pertemuan'
  AND o.santri_id = sqlc.arg(santri_id) AND o.status = 'sent' AND o.uji = 0
  AND o.sent_at <= sqlc.arg(sampai)
ORDER BY o.sent_at DESC, o.id DESC
LIMIT 5;

-- name: CreateIzinUsulan :execrows
INSERT INTO izin_usulan (jadwal_pertemuan_id, santri_id, status_usulan, pesan_id, kutipan, created_at)
VALUES (sqlc.arg(jadwal_pertemuan_id), sqlc.arg(santri_id), sqlc.arg(status_usulan), sqlc.narg(pesan_id), sqlc.arg(kutipan), sqlc.arg(now))
ON CONFLICT(jadwal_pertemuan_id, santri_id) DO NOTHING;

-- name: GetIzinUsulan :one
SELECT u.*, jp.kelas_id, jp.status AS jadwal_status, CAST(COALESCE(jp.pertemuan_id, 0) AS INTEGER) AS pertemuan_id,
       CAST(COALESCE(p.status, '') AS TEXT) AS pertemuan_status
FROM izin_usulan u
JOIN jadwal_pertemuan jp ON jp.id = u.jadwal_pertemuan_id
LEFT JOIN pertemuan p ON p.id = jp.pertemuan_id
WHERE u.id = ?;

-- name: PutuskanIzinUsulan :execrows
UPDATE izin_usulan SET status = sqlc.arg(status), status_usulan = sqlc.arg(status_usulan), diterapkan = sqlc.arg(diterapkan),
    diputuskan_oleh = sqlc.narg(diputuskan_oleh), diputuskan_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'usulan';

-- name: ListIzinUsulanTerbuka :many
SELECT u.id, u.santri_id, u.status_usulan, u.kutipan, u.created_at, u.pesan_id,
       CAST(substr(jp.tanggal, 1, 10) AS TEXT) AS tanggal, jp.jam_mulai,
       s.nama AS santri_nama, k.id AS kelas_id, k.nama_kelas,
       CAST(COALESCE(gp.nama, g.nama, '') AS TEXT) AS guru_nama
FROM izin_usulan u
JOIN jadwal_pertemuan jp ON jp.id = u.jadwal_pertemuan_id
JOIN kelas k ON k.id = jp.kelas_id
JOIN santri s ON s.id = u.santri_id
LEFT JOIN guru g ON g.id = k.guru_id
LEFT JOIN guru gp ON gp.id = jp.guru_pengganti_id
WHERE u.status = 'usulan'
ORDER BY tanggal, jp.jam_mulai, u.id;

-- name: ListIzinDikonfirmasiPertemuan :many
SELECT u.santri_id, u.status_usulan, u.kutipan
FROM izin_usulan u
JOIN jadwal_pertemuan jp ON jp.id = u.jadwal_pertemuan_id
WHERE jp.pertemuan_id = ? AND u.status = 'dikonfirmasi';

-- name: GetAbsensiStatusSantri :one
SELECT status, catatan FROM absensi WHERE pertemuan_id = ? AND santri_id = ?;

-- name: SetAbsensiIzinDariAlpa :execrows
UPDATE absensi SET status = sqlc.arg(status), catatan = sqlc.arg(catatan), updated_at = sqlc.arg(now)
WHERE pertemuan_id = sqlc.arg(pertemuan_id) AND santri_id = sqlc.arg(santri_id) AND status = 'alpa';

-- name: ListIzinBelumDiterapkanPertemuan :many
SELECT u.id, u.santri_id, u.status_usulan
FROM izin_usulan u
JOIN jadwal_pertemuan jp ON jp.id = u.jadwal_pertemuan_id
WHERE jp.pertemuan_id = ? AND u.status = 'dikonfirmasi' AND u.diterapkan = '';

-- name: SetIzinUsulanDiterapkan :exec
UPDATE izin_usulan SET diterapkan = ? WHERE id = ?;
