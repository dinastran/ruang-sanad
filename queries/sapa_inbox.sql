-- name: ListSantriNoWa :many
SELECT id, no_wa, status FROM santri WHERE no_wa <> '';

-- name: InsertSapaPesan :execresult
INSERT INTO sapa_pesan (santri_id, no_wa, arah, sumber, isi, wa_message_id, antrean_id, dikirim_oleh, waktu, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: ClaimSapaPesanDashboard :exec
-- A dashboard send whose webhook echo (admin_wa) arrived first.
UPDATE sapa_pesan SET sumber = ?, dikirim_oleh = ?, antrean_id = ?
WHERE wa_message_id = ? AND wa_message_id <> '' AND sumber = 'admin_wa';

-- name: ListSapaPesanSantri :many
SELECT sp.*, COALESCE(u.name, '') AS pengirim_nama
FROM sapa_pesan sp
LEFT JOIN users u ON u.id = sp.dikirim_oleh
WHERE sp.santri_id = ?
ORDER BY sp.waktu DESC, sp.id DESC
LIMIT ?;

-- name: GetSapaPercakapan :one
SELECT * FROM sapa_percakapan WHERE santri_id = ?;

-- name: UpsertSapaPercakapanMasuk :exec
INSERT INTO sapa_percakapan (santri_id, status, no_wa, pesan_terakhir, pesan_terakhir_at, masuk_terakhir_id, masuk_terakhir_at, belum_dibaca, updated_at)
VALUES (?, 'perlu_dibalas', ?, ?, ?, ?, ?, 1, ?)
ON CONFLICT(santri_id) DO UPDATE SET
    status = 'perlu_dibalas', no_wa = excluded.no_wa,
    pesan_terakhir = excluded.pesan_terakhir, pesan_terakhir_at = excluded.pesan_terakhir_at,
    masuk_terakhir_id = excluded.masuk_terakhir_id, masuk_terakhir_at = excluded.masuk_terakhir_at,
    belum_dibaca = sapa_percakapan.belum_dibaca + 1, updated_at = excluded.updated_at;

-- name: UpsertSapaPercakapanKeluar :exec
INSERT INTO sapa_percakapan (santri_id, status, no_wa, pesan_terakhir, pesan_terakhir_at, keluar_terakhir_at, updated_at)
VALUES (?, 'menunggu_santri', ?, ?, ?, ?, ?)
ON CONFLICT(santri_id) DO UPDATE SET
    status = 'menunggu_santri', no_wa = excluded.no_wa,
    pesan_terakhir = excluded.pesan_terakhir, pesan_terakhir_at = excluded.pesan_terakhir_at,
    keluar_terakhir_at = excluded.keluar_terakhir_at, belum_dibaca = 0, updated_at = excluded.updated_at;

-- name: SetSapaPercakapanStatus :exec
UPDATE sapa_percakapan SET status = ?, belum_dibaca = 0, updated_at = ? WHERE santri_id = ?;

-- name: TandaiSapaDibaca :exec
UPDATE sapa_percakapan SET belum_dibaca = 0 WHERE santri_id = ?;

-- name: ListSapaPercakapan :many
SELECT sp.*, s.nama AS santri_nama, s.id_mahasantri, s.status AS santri_status, COALESCE(k.nama_kelas, '') AS nama_kelas
FROM sapa_percakapan sp
JOIN santri s ON s.id = sp.santri_id
LEFT JOIN kelas k ON k.id = s.kelas_id
WHERE (sqlc.arg('status') = '' OR sp.status = sqlc.arg('status'))
ORDER BY CASE sp.status WHEN 'perlu_dibalas' THEN 0 WHEN 'menunggu_santri' THEN 1 ELSE 2 END,
    CASE WHEN sp.status = 'perlu_dibalas' THEN sp.masuk_terakhir_at END ASC,
    sp.pesan_terakhir_at DESC
LIMIT sqlc.arg('batas');

-- name: CountSapaPercakapanStatus :many
SELECT status, COUNT(*) AS jumlah FROM sapa_percakapan GROUP BY status;

-- name: NextSapaPerluDraf :one
-- Oldest thread waiting for Admin whose draft is missing or older than the
-- newest incoming message; failed attempts wait before retrying.
SELECT * FROM sapa_percakapan
WHERE status = 'perlu_dibalas' AND masuk_terakhir_id IS NOT NULL
  AND (draf_untuk_pesan_id IS NULL OR draf_untuk_pesan_id <> masuk_terakhir_id)
  AND (draf_error = '' OR draf_at IS NULL OR draf_at < ?)
ORDER BY masuk_terakhir_at ASC LIMIT 1;

-- name: SimpanSapaDraf :exec
UPDATE sapa_percakapan SET draf = ?, draf_untuk_pesan_id = ?, draf_at = ?, draf_error = ? WHERE santri_id = ?;

-- name: GagalSapaDraf :exec
UPDATE sapa_percakapan SET draf_at = ?, draf_error = ? WHERE santri_id = ?;

-- name: ResetSapaDraf :exec
UPDATE sapa_percakapan SET draf_untuk_pesan_id = NULL, draf_error = '', draf_at = NULL WHERE santri_id = ?;

-- name: CountKontakSantriTanggalJenis :one
SELECT COUNT(*) FROM riayah_kontak WHERE santri_id = ? AND tanggal = ? AND jenis = ?;

-- name: GetSantriKonteksSapa :one
SELECT s.id, s.nama, s.no_wa, s.status, s.tanggal_daftar, s.mulai_belajar,
    COALESCE(k.nama_kelas, '') AS nama_kelas, COALESCE(k.jadwal, '') AS jadwal, COALESCE(g.nama, '') AS guru_nama,
    COALESCE(g.jenis_kelamin, '') AS guru_jenis_kelamin
FROM santri s
LEFT JOIN kelas k ON k.id = s.kelas_id
LEFT JOIN guru g ON g.id = k.guru_id
WHERE s.id = ?;
