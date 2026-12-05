-- name: GetSapaPengaturan :one
SELECT * FROM sapa_pengaturan WHERE id = 1;

-- name: UpdateSapaPengaturan :exec
UPDATE sapa_pengaturan SET
    aktif = ?, kuota_harian = ?, jam_mulai = ?, jam_selesai = ?,
    jeda_min_detik = ?, jeda_max_detik = ?, lewati_hari = ?,
    nama_pengirim = ?, no_uji = ?, updated_by = ?, updated_at = ?,
    kuota_per_jam = ?, kuota_harian_total = ?, kuota_harian_keras = ?,
    uji_sapa = ?, uji_pengingat = ?, api_key_kedaluwarsa = ?
WHERE id = 1;

-- name: SetSapaKirimAktif :exec
UPDATE sapa_pengaturan SET kirim_aktif = ?, updated_by = ?, updated_at = ? WHERE id = 1;

-- name: ListSapaTemplate :many
SELECT * FROM sapa_template ORDER BY tema, id;

-- name: ListSapaTemplateAktif :many
SELECT * FROM sapa_template WHERE is_aktif = 1 ORDER BY tema, id;

-- name: GetSapaTemplate :one
SELECT * FROM sapa_template WHERE id = ?;

-- name: CreateSapaTemplate :execresult
INSERT INTO sapa_template (tema, nama, isi, is_aktif, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: UpdateSapaTemplate :exec
UPDATE sapa_template SET tema = ?, nama = ?, isi = ?, is_aktif = ?, updated_at = ? WHERE id = ?;

-- name: ListSapaKandidat :many
-- Santri aktif dengan data untuk memilih dan menyusun sapaan. Kontak
-- terakhir dihitung dari riayah_kontak (semua jenis kecuali tutup_alpa).
SELECT s.id, s.nama, s.no_wa, s.jenis_kelamin, s.tanggal_daftar, s.mulai_belajar,
    COALESCE(k.nama_kelas, '') AS nama_kelas, COALESCE(k.jadwal, '') AS jadwal,
    COALESCE(g.nama, '') AS guru_nama, COALESCE(g.jenis_kelamin, '') AS guru_jenis_kelamin,
    CAST(COALESCE((SELECT MAX(rk.tanggal) FROM riayah_kontak rk
        WHERE rk.santri_id = s.id AND rk.jenis <> 'tutup_alpa'), '') AS TEXT) AS kontak_terakhir,
    CAST(COALESCE((SELECT MAX(sa.tanggal) FROM sapa_antrean sa
        WHERE sa.santri_id = s.id AND sa.status = 'terkirim' AND sa.uji = 0), '') AS TEXT) AS sapa_terakhir
FROM santri s
LEFT JOIN kelas k ON k.id = s.kelas_id
LEFT JOIN guru g ON g.id = k.guru_id
WHERE s.status = 'aktif'
  AND NOT EXISTS (SELECT 1 FROM sapa_optout o WHERE o.santri_id = s.id)
ORDER BY s.id;

-- name: ListSapaSantriTerjadwal :many
-- Santri yang sudah punya baris aktif (antre/mengirim) di antrean mana pun
-- mulai tanggal ini, agar tidak dijadwalkan dua kali.
SELECT DISTINCT santri_id FROM sapa_antrean
WHERE tanggal >= ? AND status IN ('antre', 'mengirim');

-- name: ListSapaAntreanTanggal :many
SELECT sa.*, s.nama AS santri_nama, s.id_mahasantri, COALESCE(k.nama_kelas, '') AS nama_kelas
FROM sapa_antrean sa
JOIN santri s ON s.id = sa.santri_id
LEFT JOIN kelas k ON k.id = s.kelas_id
WHERE sa.tanggal = ?
ORDER BY CASE sa.status WHEN 'mengirim' THEN 0 WHEN 'antre' THEN 1 WHEN 'gagal' THEN 2 WHEN 'terkirim' THEN 3 ELSE 4 END,
    sa.urutan, sa.id;

-- name: GetSapaAntrean :one
SELECT * FROM sapa_antrean WHERE id = ?;

-- name: CountSapaAntreanTerpakai :one
-- Baris yang memakai kuota hari itu (dilewati/batal tidak dihitung).
SELECT COUNT(*) FROM sapa_antrean
WHERE tanggal = ? AND status IN ('antre', 'mengirim', 'terkirim', 'gagal');

-- name: MaxSapaAntreanUrutan :one
SELECT CAST(COALESCE(MAX(urutan), 0) AS INTEGER) FROM sapa_antrean WHERE tanggal = ?;

-- name: CreateSapaAntrean :execresult
INSERT INTO sapa_antrean (santri_id, tanggal, urutan, prioritas, alasan, tema, template_id, pesan, no_wa,
    status, dibuat_oleh, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'antre', ?, ?, ?);

-- name: CountSapaTerkirimTanggal :one
SELECT COUNT(*) FROM sapa_antrean WHERE tanggal = ? AND status = 'terkirim';

-- name: LastSapaTerkirim :one
SELECT id, terkirim_at FROM sapa_antrean
WHERE status = 'terkirim' AND terkirim_at IS NOT NULL
ORDER BY terkirim_at DESC, id DESC LIMIT 1;

-- name: NextSapaDue :one
SELECT * FROM sapa_antrean
WHERE tanggal = ? AND status = 'antre' AND (kirim_setelah IS NULL OR kirim_setelah <= ?)
ORDER BY urutan, id LIMIT 1;

-- name: ClaimSapaAntrean :execrows
UPDATE sapa_antrean SET status = 'mengirim', percobaan = percobaan + 1, updated_at = ?
WHERE id = ? AND status = 'antre';

-- name: MarkSapaTerkirim :exec
UPDATE sapa_antrean SET status = 'terkirim', pesan = ?, no_wa = ?, uji = ?, wa_message_id = ?,
    terkirim_at = ?, riayah_kontak_id = ?, last_error = '', updated_at = ?
WHERE id = ?;

-- name: MarkSapaRetry :exec
UPDATE sapa_antrean SET status = 'antre', kirim_setelah = ?, last_error = ?, updated_at = ? WHERE id = ?;

-- name: SetSapaStatus :exec
UPDATE sapa_antrean SET status = ?, last_error = ?, updated_at = ? WHERE id = ?;

-- name: UpdateSapaPesan :exec
UPDATE sapa_antrean SET pesan = ?, template_id = ?, updated_at = ? WHERE id = ? AND status = 'antre';

-- name: PindahSapaTanggal :exec
UPDATE sapa_antrean SET tanggal = ?, urutan = ?, kirim_setelah = NULL, updated_at = ? WHERE id = ? AND status = 'antre';

-- name: FailStuckSapa :exec
UPDATE sapa_antrean SET status = 'gagal',
    last_error = 'status kirim tidak pasti (server berhenti saat mengirim); cek WhatsApp Admin Kelas sebelum mengirim ulang',
    updated_at = ?
WHERE sapa_antrean.status = 'mengirim' AND sapa_antrean.updated_at < ?
  AND id NOT IN (SELECT reference_id FROM wa_outbox
                 WHERE reference_type = 'sapa_antrean' AND reference_id IS NOT NULL
                   AND status IN ('queued', 'sending'));

-- name: HapusSapaLampauBelumDicoba :exec
-- Antrean hari yang sudah lewat dan belum pernah dicoba dihapus (mis. saat
-- fitur mati); santri itu bisa terpilih lagi di antrean berikutnya.
DELETE FROM sapa_antrean WHERE tanggal < ? AND status = 'antre' AND percobaan = 0;

-- name: GagalkanSapaLampau :exec
UPDATE sapa_antrean SET status = 'gagal', last_error = 'hari kirim sudah lewat sebelum berhasil terkirim', updated_at = ?
WHERE tanggal < ? AND status = 'antre';

-- name: GetKontakTerakhirSantri :one
SELECT CAST(COALESCE(MAX(tanggal), '') AS TEXT) FROM riayah_kontak WHERE santri_id = ? AND jenis <> 'tutup_alpa';

-- name: CreateSapaOptout :exec
INSERT INTO sapa_optout (santri_id, alasan, created_by, created_at) VALUES (?, ?, ?, ?)
ON CONFLICT(santri_id) DO UPDATE SET alasan = excluded.alasan, created_by = excluded.created_by, created_at = excluded.created_at;

-- name: DeleteSapaOptout :exec
DELETE FROM sapa_optout WHERE santri_id = ?;

-- name: ListSapaOptout :many
SELECT o.santri_id, o.alasan, o.created_at, s.nama, s.id_mahasantri, COALESCE(u.name, '') AS oleh
FROM sapa_optout o
JOIN santri s ON s.id = o.santri_id
LEFT JOIN users u ON u.id = o.created_by
ORDER BY o.created_at DESC;

-- name: GetSantriSapaInfo :one
SELECT s.id, s.status, s.nama, s.no_wa,
    EXISTS (SELECT 1 FROM sapa_optout o WHERE o.santri_id = s.id) AS optout
FROM santri s WHERE s.id = ?;

-- name: CountSapaRingkasan :one
SELECT
    CAST(COALESCE(SUM(CASE WHEN status = 'terkirim' AND uji = 0 THEN 1 ELSE 0 END), 0) AS INTEGER) AS terkirim,
    CAST(COALESCE(SUM(CASE WHEN status = 'gagal' THEN 1 ELSE 0 END), 0) AS INTEGER) AS gagal,
    CAST(COALESCE(SUM(CASE WHEN status = 'dilewati' THEN 1 ELSE 0 END), 0) AS INTEGER) AS dilewati,
    COUNT(DISTINCT CASE WHEN status = 'terkirim' AND uji = 0 THEN santri_id END) AS santri_tersapa
FROM sapa_antrean WHERE tanggal >= ? AND tanggal <= ?;

-- name: CountSantriPernahDisapa :one
SELECT COUNT(DISTINCT sa.santri_id) FROM sapa_antrean sa
JOIN santri s ON s.id = sa.santri_id
WHERE sa.status = 'terkirim' AND sa.uji = 0 AND s.status = 'aktif' AND sa.tanggal >= ?;

-- name: BatalkanSapaSantri :exec
UPDATE sapa_antrean SET status = 'batal', last_error = 'santri tidak ingin disapa otomatis', updated_at = ?
WHERE santri_id = ? AND status = 'antre';

-- name: ListGuruSapaTanpaJenisKelamin :many
-- Guru aktif yang mengajar santri aktif tetapi jenis kelaminnya belum diisi,
-- sehingga {guru} tidak bisa diberi sapaan Ustadz/Ustadzah.
SELECT DISTINCT g.nama
FROM guru g
JOIN kelas k ON k.guru_id = g.id
JOIN santri s ON s.kelas_id = k.id AND s.status = 'aktif'
WHERE g.is_aktif = 1 AND g.jenis_kelamin NOT IN ('L', 'P')
ORDER BY g.nama;
