-- Rapor bulanan otomatis (fase 4 PRD riayah Admin Kelas).

-- name: ListSantriRaporBelum :many
-- Active santri due a report for the period that have no report row yet.
-- Paged by id (setelah) so santri with unusable numbers cannot fill a page.
-- A row cancelled before it ever reached GOWA (request_id empty) may be
-- planned again: pausing reports must not drop them (R-01).
SELECT s.id, s.nama, s.no_wa,
       CAST(COALESCE(k.id, 0) AS INTEGER) AS kelas_id, CAST(COALESCE(k.nama_kelas, '') AS TEXT) AS nama_kelas,
       CAST(COALESCE(g.nama, '') AS TEXT) AS guru_nama
FROM santri s
LEFT JOIN kelas k ON k.id = s.kelas_id
LEFT JOIN guru g ON g.id = k.guru_id
WHERE s.id > sqlc.arg(setelah) AND s.status = 'aktif' AND s.rapor_opt_out = 0 AND TRIM(s.no_wa) <> ''
  AND (s.tanggal_daftar IS NULL OR s.tanggal_daftar < CAST(sqlc.arg(batas_daftar) AS TEXT))
  AND EXISTS (
      SELECT 1 FROM absensi a JOIN pertemuan p ON p.id = a.pertemuan_id
      WHERE a.santri_id = s.id AND p.status = 'selesai'
        AND p.tanggal >= CAST(sqlc.arg(mulai) AS TEXT) AND p.tanggal < CAST(sqlc.arg(selesai) AS TEXT))
  AND NOT EXISTS (
      SELECT 1 FROM riayah_kontak rk WHERE rk.santri_id = s.id AND rk.jenis = 'rapor' AND rk.periode = CAST(sqlc.arg(periode) AS TEXT))
  AND NOT EXISTS (
      SELECT 1 FROM wa_outbox o
      WHERE o.idempotency_key = 'rapor:' || s.id || ':' || CAST(sqlc.arg(periode) AS TEXT) || CAST(sqlc.arg(akhiran) AS TEXT)
        AND NOT (o.status = 'cancelled' AND (o.attempts = 0 OR o.request_id = '')))
ORDER BY s.id
LIMIT sqlc.arg(lim);

-- name: CountRaporJatahTerpakai :one
-- Reports waiting to send plus those sent since the start of today.
SELECT CAST(COUNT(*) AS INTEGER) FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND purpose = 'rapor'
  AND (status IN ('queued', 'sending') OR (status = 'sent' AND sent_at >= sqlc.arg(sejak)));

-- name: GetSantriRaporCek :one
SELECT s.status, s.rapor_opt_out, s.no_wa,
       CAST((SELECT COUNT(*) FROM riayah_kontak rk WHERE rk.santri_id = s.id AND rk.jenis = 'rapor' AND rk.periode = CAST(sqlc.arg(periode) AS TEXT)) AS INTEGER) AS terkirim
FROM santri s WHERE s.id = sqlc.arg(santri_id);

-- name: ListRaporTemplate :many
SELECT * FROM rapor_template ORDER BY id;

-- name: ListRaporTemplateAktif :many
SELECT * FROM rapor_template WHERE is_aktif = 1 ORDER BY id;

-- name: GetRaporTemplate :one
SELECT * FROM rapor_template WHERE id = ?;

-- name: CreateRaporTemplate :execresult
INSERT INTO rapor_template (nama, isi, is_aktif, created_at, updated_at)
VALUES (sqlc.arg(nama), sqlc.arg(isi), sqlc.arg(is_aktif), sqlc.arg(now), sqlc.arg(now));

-- name: UpdateRaporTemplate :exec
UPDATE rapor_template SET nama = sqlc.arg(nama), isi = sqlc.arg(isi), is_aktif = sqlc.arg(is_aktif), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: UpdateRaporPengaturan :exec
UPDATE sapa_pengaturan SET rapor_mode = sqlc.arg(rapor_mode), uji_rapor = sqlc.arg(uji_rapor), kuota_rapor_harian = sqlc.arg(kuota_rapor_harian),
    updated_by = sqlc.arg(updated_by), updated_at = sqlc.arg(updated_at)
WHERE id = 1;

-- name: CountRaporStatusPeriode :many
SELECT status, CAST(COUNT(*) AS INTEGER) AS jumlah FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND purpose = 'rapor' AND idempotency_key LIKE CAST(sqlc.arg(pola) AS TEXT)
GROUP BY status;

-- name: SetSantriRaporOptOut :execrows
UPDATE santri SET rapor_opt_out = ? WHERE id = ?;

-- name: SiapkanRaporBatalDirencanakanUlang :exec
-- Lets the engine revive a report cancelled before it reached GOWA.
UPDATE wa_outbox SET attempts = 0
WHERE idempotency_key = sqlc.arg(idempotency_key) AND channel = 'gowa_admin_kelas'
  AND status = 'cancelled' AND request_id = '';

-- name: SetSantriPengingatOptOut :execrows
UPDATE santri SET pengingat_opt_out = ? WHERE id = ?;

-- name: CountSantriRaporBelum :one
-- Same filter as ListSantriRaporBelum, for spreading reports over 1-10 (R-01).
SELECT CAST(COUNT(*) AS INTEGER)
FROM santri s
WHERE s.status = 'aktif' AND s.rapor_opt_out = 0 AND TRIM(s.no_wa) <> ''
  AND (s.tanggal_daftar IS NULL OR s.tanggal_daftar < CAST(sqlc.arg(batas_daftar) AS TEXT))
  AND EXISTS (
      SELECT 1 FROM absensi a JOIN pertemuan p ON p.id = a.pertemuan_id
      WHERE a.santri_id = s.id AND p.status = 'selesai'
        AND p.tanggal >= CAST(sqlc.arg(mulai) AS TEXT) AND p.tanggal < CAST(sqlc.arg(selesai) AS TEXT))
  AND NOT EXISTS (
      SELECT 1 FROM riayah_kontak rk WHERE rk.santri_id = s.id AND rk.jenis = 'rapor' AND rk.periode = CAST(sqlc.arg(periode) AS TEXT))
  AND NOT EXISTS (
      SELECT 1 FROM wa_outbox o
      WHERE o.idempotency_key = 'rapor:' || s.id || ':' || CAST(sqlc.arg(periode) AS TEXT) || CAST(sqlc.arg(akhiran) AS TEXT)
        AND NOT (o.status = 'cancelled' AND (o.attempts = 0 OR o.request_id = '')));

-- name: CountRaporDirencanakanSejak :one
-- Reports of the period planned (queued or revived) since the start of today.
SELECT CAST(COUNT(*) AS INTEGER) FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND purpose = 'rapor' AND not_before >= sqlc.arg(sejak)
  AND idempotency_key GLOB 'rapor:*:' || CAST(sqlc.arg(periode) AS TEXT) || CAST(sqlc.arg(akhiran) AS TEXT)
  AND status <> 'cancelled';

-- name: ListRaporRiwayat :many
-- Report rows of one period (live and test), with the santri's current class.
SELECT o.id, o.idempotency_key, o.status, o.body, o.last_error, o.sent_at, o.not_before, o.updated_at, o.uji,
       CAST(COALESCE(o.santri_id, 0) AS INTEGER) AS santri_id,
       CAST(COALESCE(s.nama, '') AS TEXT) AS santri_nama,
       CAST(COALESCE(k.id, 0) AS INTEGER) AS kelas_id,
       CAST(COALESCE(k.nama_kelas, '') AS TEXT) AS nama_kelas
FROM wa_outbox o
LEFT JOIN santri s ON s.id = o.santri_id
LEFT JOIN kelas k ON k.id = s.kelas_id
WHERE o.channel = 'gowa_admin_kelas' AND o.purpose = 'rapor'
  AND (o.idempotency_key LIKE CAST(sqlc.arg(pola) AS TEXT) OR o.idempotency_key LIKE CAST(sqlc.arg(pola) AS TEXT) || ':%')
ORDER BY o.id
LIMIT sqlc.arg(batas);
