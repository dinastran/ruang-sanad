-- Pengingat pertemuan lewat nomor Admin Kelas. Tanggal jadwal disimpan
-- sebagai DATE yang bisa membawa offset; 10 karakter pertama adalah tanggal
-- kalender sebagaimana dijadwalkan.

-- name: ListPertemuanAkanDatang :many
SELECT jp.id, jp.kelas_id, CAST(substr(jp.tanggal, 1, 10) AS TEXT) AS tanggal, jp.jam_mulai
FROM jadwal_pertemuan jp
JOIN kelas k ON k.id = jp.kelas_id
WHERE jp.status = 'dijadwalkan' AND k.is_aktif = 1
  AND substr(jp.tanggal, 1, 10) BETWEEN CAST(sqlc.arg(dari) AS TEXT) AND CAST(sqlc.arg(sampai) AS TEXT)
  AND (CAST(sqlc.arg(mode) AS TEXT) = 'semua' OR k.pengingat_pilot = 1)
ORDER BY tanggal, jp.jam_mulai, jp.id;

-- name: ListSantriPengingatKelas :many
SELECT id, nama, no_wa FROM santri
WHERE kelas_id = sqlc.arg(kelas_id) AND status = 'aktif' AND pengingat_opt_out = 0
  AND NOT (cuti_mulai <> '' AND cuti_mulai <= CAST(sqlc.arg(tanggal) AS TEXT)
           AND (cuti_selesai = '' OR cuti_selesai >= CAST(sqlc.arg(tanggal) AS TEXT)))
ORDER BY id;

-- name: GetPengingatKonteks :one
SELECT jp.id AS jadwal_id, jp.status AS jadwal_status,
       CAST(substr(jp.tanggal, 1, 10) AS TEXT) AS tanggal, jp.jam_mulai,
       k.id AS kelas_id, k.nama_kelas, k.link_zoom, k.is_aktif AS kelas_aktif, k.pengingat_pilot,
       CAST(COALESCE(gp.nama, g.nama, '') AS TEXT) AS guru_nama,
       CAST(COALESCE(gp.jenis_kelamin, g.jenis_kelamin, '') AS TEXT) AS guru_jenis_kelamin,
       s.id AS santri_id, s.nama AS santri_nama, s.no_wa, s.status AS santri_status,
       CAST(COALESCE(s.kelas_id, 0) AS INTEGER) AS santri_kelas_id, s.cuti_mulai, s.cuti_selesai,
       s.pengingat_opt_out
FROM jadwal_pertemuan jp
JOIN kelas k ON k.id = jp.kelas_id
LEFT JOIN guru g ON g.id = k.guru_id
LEFT JOIN guru gp ON gp.id = jp.guru_pengganti_id
JOIN santri s ON s.id = sqlc.arg(santri_id)
WHERE jp.id = sqlc.arg(jadwal_id);

-- name: ListKelasDataKurangPengingat :many
SELECT k.id, k.nama_kelas,
       CAST(CASE
           WHEN k.link_zoom = '' AND NOT EXISTS (SELECT 1 FROM kelas_jadwal_rutin r WHERE r.kelas_id = k.id AND r.is_aktif = 1) THEN 'link_zoom_dan_jadwal_kosong'
           WHEN k.link_zoom = '' THEN 'link_zoom_kosong'
           ELSE 'jadwal_rutin_kosong'
       END AS TEXT) AS alasan,
       CAST((SELECT COUNT(*) FROM santri s WHERE s.kelas_id = k.id AND s.status = 'aktif') AS INTEGER) AS santri_aktif
FROM kelas k
WHERE k.is_aktif = 1
  AND EXISTS (SELECT 1 FROM santri s WHERE s.kelas_id = k.id AND s.status = 'aktif')
  AND (CAST(sqlc.arg(mode) AS TEXT) = 'semua' OR k.pengingat_pilot = 1)
  AND (k.link_zoom = '' OR NOT EXISTS (SELECT 1 FROM kelas_jadwal_rutin r WHERE r.kelas_id = k.id AND r.is_aktif = 1))
ORDER BY k.nama_kelas, k.id;

-- name: ListPengingatTemplate :many
SELECT * FROM pengingat_template ORDER BY id;

-- name: ListPengingatTemplateAktif :many
SELECT * FROM pengingat_template WHERE is_aktif = 1 ORDER BY id;

-- name: GetPengingatTemplate :one
SELECT * FROM pengingat_template WHERE id = ?;

-- name: CreatePengingatTemplate :execresult
INSERT INTO pengingat_template (nama, isi, is_aktif, created_at, updated_at)
VALUES (sqlc.arg(nama), sqlc.arg(isi), sqlc.arg(is_aktif), sqlc.arg(now), sqlc.arg(now));

-- name: UpdatePengingatTemplate :exec
UPDATE pengingat_template SET nama = sqlc.arg(nama), isi = sqlc.arg(isi), is_aktif = sqlc.arg(is_aktif), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: SetKelasLinkZoom :exec
UPDATE kelas SET link_zoom = ? WHERE id = ?;

-- name: SetKelasPengingatPilot :exec
UPDATE kelas SET pengingat_pilot = ? WHERE id = ?;

-- name: UpdatePengingatPengaturan :exec
UPDATE sapa_pengaturan SET pengingat_mode = sqlc.arg(pengingat_mode), pengingat_jam_sebelum = sqlc.arg(pengingat_jam_sebelum),
    pengingat_batas_jam = sqlc.arg(pengingat_batas_jam), updated_by = sqlc.arg(updated_by), updated_at = sqlc.arg(updated_at)
WHERE id = 1;

-- name: CountPengingatStatusRentang :many
SELECT status, CAST(COUNT(*) AS INTEGER) AS jumlah FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND purpose = 'pengingat_kelas'
  AND not_before >= sqlc.arg(dari) AND not_before < sqlc.arg(sampai)
GROUP BY status;

-- name: ListPengingatRiwayat :many
-- Reminders planned for one WIB day (same window as the daily summary),
-- with the santri and class they were for. Santri or meeting may be gone.
SELECT o.id, o.idempotency_key, o.status, o.body, o.last_error, o.sent_at, o.not_before, o.updated_at, o.uji,
       CAST(COALESCE(o.reference_id, 0) AS INTEGER) AS jadwal_id,
       CAST(COALESCE(o.santri_id, 0) AS INTEGER) AS santri_id,
       CAST(COALESCE(s.nama, '') AS TEXT) AS santri_nama,
       CAST(COALESCE(k.id, 0) AS INTEGER) AS kelas_id,
       CAST(COALESCE(k.nama_kelas, '') AS TEXT) AS nama_kelas
FROM wa_outbox o
LEFT JOIN santri s ON s.id = o.santri_id
LEFT JOIN jadwal_pertemuan jp ON jp.id = o.reference_id
LEFT JOIN kelas k ON k.id = jp.kelas_id
WHERE o.channel = 'gowa_admin_kelas' AND o.purpose = 'pengingat_kelas'
  AND o.not_before >= sqlc.arg(dari) AND o.not_before < sqlc.arg(sampai)
ORDER BY o.not_before, o.id
LIMIT sqlc.arg(batas);
