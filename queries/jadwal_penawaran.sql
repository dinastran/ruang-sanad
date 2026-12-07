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
