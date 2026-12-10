-- name: ListJadwalPenawaran :many
SELECT * FROM jadwal_penawaran ORDER BY urutan, id;

-- name: GetJadwalPenawaranByID :one
SELECT * FROM jadwal_penawaran WHERE id = ?;

-- name: GetJadwalPenawaranByKode :one
SELECT * FROM jadwal_penawaran WHERE kode = ?;

-- name: CreateJadwalPenawaran :one
INSERT INTO jadwal_penawaran (kode, hari, jam_mulai, jam_selesai, level, gender, kuota_per_gender, is_buka, urutan, catatan, periode_mulai, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateJadwalPenawaran :exec
UPDATE jadwal_penawaran SET
    hari = ?, jam_mulai = ?, jam_selesai = ?, level = ?, gender = ?, kuota_per_gender = ?,
    is_buka = ?, urutan = ?, catatan = ?, updated_at = ?
WHERE id = ?;

-- name: ResetPeriodeJadwalPenawaran :exec
UPDATE jadwal_penawaran SET periode_mulai = ?, updated_at = ? WHERE id = ?;

-- name: DeleteJadwalPenawaran :execrows
DELETE FROM jadwal_penawaran WHERE id = ?;

-- name: CountLeadsByJadwalKode :one
SELECT COUNT(*) FROM leads WHERE jadwal_kode = ?;

-- name: ListVerifiedLeadSeats :many
-- Kursi terpakai: lead dengan jadwal yang pembayarannya sudah diverifikasi
-- dan tidak batal. Pembanding periode dilakukan di service.
SELECT jadwal_kode, jenis_kelamin, verified_at FROM leads
WHERE jadwal_kode != '' AND verified_at IS NOT NULL AND status IN ('open', 'won');

-- name: ListKelasBerjalanPenawaran :many
-- Running Reguler classes level I/II that new santri may join. Occupancy
-- counts aktif and cuti santri.
SELECT k.id, k.nama_kelas, k.jenis_kelamin, k.level, k.jadwal,
       (SELECT COUNT(*) FROM santri s WHERE s.kelas_id = k.id AND s.status IN ('aktif', 'cuti')) AS terisi
FROM kelas k
WHERE k.is_aktif = 1 AND LOWER(k.tipe) IN ('reguler', 'regular') AND k.guru_id IS NOT NULL
  AND k.level IN ('I', 'II') AND k.jenis_kelamin IN ('L', 'P')
  AND EXISTS (SELECT 1 FROM pertemuan p WHERE p.kelas_id = k.id)
ORDER BY k.id;

-- name: ListJadwalRutinKelasAktif :many
SELECT kelas_id, hari, jam_mulai FROM kelas_jadwal_rutin
WHERE is_aktif = 1 AND berlaku_mulai <= CAST(sqlc.arg(tanggal) AS TEXT)
  AND (berlaku_sampai IS NULL OR berlaku_sampai >= CAST(sqlc.arg(tanggal) AS TEXT))
ORDER BY kelas_id, hari;

-- name: UpsertJadwalKelasBerjalan :exec
INSERT INTO jadwal_penawaran (kode, hari, jam_mulai, jam_selesai, level, gender, kuota_per_gender, is_buka, urutan, catatan, periode_mulai, created_at, updated_at, sumber)
VALUES (sqlc.arg(kode), sqlc.arg(hari), sqlc.arg(jam_mulai), sqlc.arg(jam_selesai), '', sqlc.arg(gender), sqlc.arg(kuota_per_gender), 1, 0, sqlc.arg(catatan), sqlc.arg(now), sqlc.arg(now), sqlc.arg(now), 'kelas_berjalan')
ON CONFLICT(kode) DO UPDATE SET
    kuota_per_gender = excluded.kuota_per_gender, catatan = excluded.catatan,
    is_buka = CASE WHEN jadwal_penawaran.kuota_per_gender = 0 THEN 1 ELSE jadwal_penawaran.is_buka END,
    updated_at = excluded.updated_at
WHERE jadwal_penawaran.sumber = 'kelas_berjalan';

-- name: KosongkanJadwalKelasBerjalan :exec
-- A slot whose classes are gone or no longer eligible: no seats, not offered.
UPDATE jadwal_penawaran SET kuota_per_gender = 0, is_buka = 0, updated_at = ?
WHERE id = ? AND sumber = 'kelas_berjalan';

-- name: ListPendingKelasBerjalanSeats :many
-- Paid santri who chose a running-class slot but are not in a class yet.
-- A hold lapses after 30 days or when the santri is no longer active, so a
-- stalled case does not block the seat forever.
SELECT l.jadwal_kode, l.jenis_kelamin FROM leads l
JOIN jadwal_penawaran jp ON jp.kode = l.jadwal_kode AND jp.sumber = 'kelas_berjalan'
LEFT JOIN santri s ON s.id = l.santri_id
WHERE l.verified_at IS NOT NULL AND l.verified_at >= sqlc.arg(sejak) AND l.status IN ('open', 'won')
  AND (l.santri_id IS NULL OR (s.kelas_id IS NULL AND s.status = 'aktif'));

-- name: SetJadwalPenawaranBuka :exec
UPDATE jadwal_penawaran SET is_buka = ?, urutan = ?, updated_at = ? WHERE id = ?;

-- name: CreateJadwalPenawaranKoreksi :exec
INSERT INTO jadwal_penawaran_koreksi (jadwal_id, gender, delta, catatan, created_by, created_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: ListJadwalPenawaranKoreksiSejak :many
-- Koreksi yang mungkin masih berlaku; batas per jadwal dicek di service.
SELECT k.id, k.jadwal_id, k.gender, k.delta, k.catatan, k.created_at,
       CAST(COALESCE(u.name, '') AS TEXT) AS oleh
FROM jadwal_penawaran_koreksi k
LEFT JOIN users u ON u.id = k.created_by
WHERE k.created_at >= sqlc.arg(sejak)
ORDER BY k.created_at DESC, k.id DESC;

-- name: ListSantriManualJadwalSeats :many
-- Santri input manual yang memilih jadwal penawaran. Santri yang sudah punya
-- lead terverifikasi berjadwal tidak dihitung lagi (sudah terhitung dari lead).
SELECT sj.jadwal_kode, s.jenis_kelamin, s.status, s.kelas_id, sj.created_at
FROM santri_jadwal_penawaran sj
JOIN santri s ON s.id = sj.santri_id
WHERE NOT EXISTS (
    SELECT 1 FROM leads l
    WHERE l.santri_id = s.id AND l.jadwal_kode != '' AND l.verified_at IS NOT NULL AND l.status IN ('open', 'won')
);

-- name: GetSantriJadwalPenawaran :one
SELECT jadwal_kode FROM santri_jadwal_penawaran WHERE santri_id = ?;

-- name: GetLeadJadwalKodeBySantri :one
-- Jadwal dari lead CRM terverifikasi milik santri ini ('' bila tidak ada).
SELECT CAST(COALESCE((
    SELECT l.jadwal_kode FROM leads l
    WHERE l.santri_id = sqlc.arg(santri_id) AND l.jadwal_kode != '' AND l.verified_at IS NOT NULL AND l.status IN ('open', 'won')
    ORDER BY l.verified_at DESC LIMIT 1
), '') AS TEXT) AS jadwal_kode;

-- name: UpsertSantriJadwalPenawaran :exec
INSERT INTO santri_jadwal_penawaran (santri_id, jadwal_kode, created_by, created_at, updated_at)
VALUES (sqlc.arg(santri_id), sqlc.arg(jadwal_kode), sqlc.arg(created_by), sqlc.arg(now), sqlc.arg(now))
ON CONFLICT(santri_id) DO UPDATE SET
    jadwal_kode = excluded.jadwal_kode,
    created_by = excluded.created_by,
    created_at = CASE WHEN santri_jadwal_penawaran.jadwal_kode = excluded.jadwal_kode THEN santri_jadwal_penawaran.created_at ELSE excluded.created_at END,
    updated_at = excluded.updated_at;

-- name: DeleteSantriJadwalPenawaran :exec
DELETE FROM santri_jadwal_penawaran WHERE santri_id = ?;
