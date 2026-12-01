-- name: ListSapaTerkirimRange :many
-- Auto greetings actually sent to santri (not test sends) between two WIB dates.
SELECT santri_id, tanggal, terkirim_at, prioritas FROM sapa_antrean
WHERE status = 'terkirim' AND uji = 0 AND tanggal >= ? AND tanggal <= ?
ORDER BY terkirim_at;

-- name: CountSapaGagalRange :one
SELECT COUNT(*) FROM sapa_antrean WHERE status = 'gagal' AND tanggal >= ? AND tanggal <= ?;

-- name: ListSapaPesanSejak :many
SELECT sp.id, sp.santri_id, sp.arah, sp.sumber, sp.dikirim_oleh, sp.waktu, COALESCE(u.name, '') AS pengirim_nama
FROM sapa_pesan sp
LEFT JOIN users u ON u.id = sp.dikirim_oleh
WHERE sp.waktu >= ?
ORDER BY sp.santri_id, sp.waktu, sp.id;

-- name: ListSapaAnalisisRange :many
SELECT a.id, a.santri_id, a.sentimen, a.masalah, a.usulan, a.tindak_lanjut_status, a.tindak_lanjut_at, a.created_at,
    s.nama AS santri_nama, COALESCE(u.name, '') AS tindak_lanjut_nama
FROM sapa_analisis a
JOIN santri s ON s.id = a.santri_id
LEFT JOIN users u ON u.id = a.tindak_lanjut_oleh
WHERE a.created_at >= ? AND a.created_at < ?
ORDER BY a.created_at DESC;

-- name: ListSapaTindakLanjutDitutupRange :many
SELECT COALESCE(u.name, 'Tanpa nama') AS nama, COUNT(*) AS jumlah
FROM sapa_analisis a
LEFT JOIN users u ON u.id = a.tindak_lanjut_oleh
WHERE a.tindak_lanjut_status = 'selesai' AND a.tindak_lanjut_at >= ? AND a.tindak_lanjut_at < ?
GROUP BY u.name;

-- name: CountSapaProfilRisiko :many
SELECT p.risiko_berhenti, COUNT(*) AS jumlah
FROM sapa_profil p JOIN santri s ON s.id = p.santri_id
WHERE s.status = 'aktif'
GROUP BY p.risiko_berhenti;

-- name: RekapKehadiranAktifRange :many
-- Attendance (hadir + telat) of active santri for finished meetings in a date range.
SELECT a.santri_id,
    COUNT(*) AS total,
    CAST(SUM(CASE WHEN a.status IN ('hadir', 'telat') THEN 1 ELSE 0 END) AS INTEGER) AS hadir
FROM absensi a
JOIN pertemuan p ON p.id = a.pertemuan_id
JOIN santri s ON s.id = a.santri_id
WHERE p.status = 'selesai' AND s.status = 'aktif'
  AND p.tanggal >= CAST(sqlc.arg('dari') AS TEXT) AND p.tanggal <= CAST(sqlc.arg('sampai') AS TEXT)
GROUP BY a.santri_id;
