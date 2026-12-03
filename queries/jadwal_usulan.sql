-- name: GetJadwalUsulanTerbuka :one
SELECT * FROM jadwal_usulan
WHERE hari = ? AND jam_mulai = ? AND level = ? AND gender = ? AND status = 'usulan';

-- name: GetJadwalUsulanByID :one
SELECT * FROM jadwal_usulan WHERE id = ?;

-- name: CreateJadwalUsulan :one
INSERT INTO jadwal_usulan (hari, jam_mulai, level, gender, status, created_at, updated_at)
VALUES (?, ?, ?, ?, 'usulan', ?, ?)
RETURNING *;

-- name: TouchJadwalUsulan :exec
UPDATE jadwal_usulan SET updated_at = ? WHERE id = ?;

-- name: AddJadwalUsulanLead :execrows
INSERT INTO jadwal_usulan_lead (usulan_id, lead_id, keterangan, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (usulan_id, lead_id) DO UPDATE SET keterangan = excluded.keterangan;

-- name: DecideJadwalUsulan :execrows
-- Hanya usulan yang masih terbuka yang bisa diputuskan.
UPDATE jadwal_usulan
SET status = ?, jadwal_kode = ?, catatan_admin = ?, diputuskan_oleh = ?, diputuskan_at = ?, updated_at = ?
WHERE id = ? AND status = 'usulan';

-- name: ListJadwalUsulan :many
-- Usulan terbuka (paling banyak peminat dulu) dan yang diputuskan 60 hari terakhir.
SELECT u.*,
    CAST((SELECT COUNT(*) FROM jadwal_usulan_lead ul JOIN leads l ON l.id = ul.lead_id
          WHERE ul.usulan_id = u.id AND l.status IN ('open', 'won')) AS INTEGER) AS peminat_aktif,
    CAST((SELECT COUNT(*) FROM jadwal_usulan_lead ul WHERE ul.usulan_id = u.id) AS INTEGER) AS peminat_total,
    COALESCE(us.name, '') AS diputuskan_oleh_nama
FROM jadwal_usulan u
LEFT JOIN users us ON us.id = u.diputuskan_oleh
WHERE u.status = 'usulan' OR u.diputuskan_at >= sqlc.arg(sejak)
ORDER BY u.status = 'usulan' DESC, peminat_aktif DESC, u.updated_at DESC;

-- name: ListJadwalUsulanLead :many
-- Peminat semua usulan yang tampil, tanpa kontak.
SELECT ul.usulan_id, ul.lead_id, ul.keterangan, ul.created_at,
    l.nama, l.wa_name, l.status, l.stage, l.jadwal_kode, l.verified_at
FROM jadwal_usulan_lead ul
JOIN leads l ON l.id = ul.lead_id
WHERE ul.usulan_id IN (sqlc.slice(ids))
ORDER BY ul.created_at;
