-- name: NextSapaPerluAnalisis :one
-- A thread with incoming messages not covered by any analysis, once the
-- conversation went quiet (or Admin closed it / asked for it). Failed
-- attempts wait before the next try.
SELECT sp.santri_id, sp.analisis_diminta,
    CAST(COALESCE((SELECT MAX(a.pesan_sampai_id) FROM sapa_analisis a WHERE a.santri_id = sp.santri_id), 0) AS INTEGER) AS sampai_id
FROM sapa_percakapan sp
WHERE EXISTS (
        SELECT 1 FROM sapa_pesan m
        WHERE m.santri_id = sp.santri_id AND m.arah = 'masuk'
          AND m.id > COALESCE((SELECT MAX(a.pesan_sampai_id) FROM sapa_analisis a WHERE a.santri_id = sp.santri_id), 0))
  AND (sp.analisis_diminta = 1 OR sp.status = 'selesai' OR sp.pesan_terakhir_at < sqlc.arg('sepi_sebelum'))
  AND (sp.analisis_gagal_at IS NULL OR sp.analisis_gagal_at < sqlc.arg('gagal_sebelum'))
ORDER BY sp.analisis_diminta DESC, sp.pesan_terakhir_at ASC
LIMIT 1;

-- name: ListSapaPesanSetelah :many
SELECT * FROM sapa_pesan WHERE santri_id = ? AND id > ? ORDER BY id LIMIT ?;

-- name: ListSapaPesanSebelum :many
SELECT * FROM sapa_pesan WHERE santri_id = ? AND id <= ? ORDER BY id DESC LIMIT ?;

-- name: CountSapaPesanMasukSetelah :one
SELECT COUNT(*) FROM sapa_pesan WHERE santri_id = ? AND arah = 'masuk' AND id > ?;

-- name: MaxSapaAnalisisSampai :one
SELECT CAST(COALESCE(MAX(pesan_sampai_id), 0) AS INTEGER) FROM sapa_analisis WHERE santri_id = ?;

-- name: CreateSapaAnalisis :execresult
INSERT INTO sapa_analisis (santri_id, pesan_dari_id, pesan_sampai_id, ringkasan, sentimen, masalah, usulan,
    saran_tindak_lanjut, tindak_lanjut_status, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetSapaProfil :one
SELECT * FROM sapa_profil WHERE santri_id = ?;

-- name: UpsertSapaProfil :exec
INSERT INTO sapa_profil (santri_id, motivasi, waktu_nyaman, gaya_komunikasi, kepuasan, minat_lanjutan,
    risiko_berhenti, sinyal_risiko, catatan, analisis_id, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(santri_id) DO UPDATE SET
    motivasi = excluded.motivasi, waktu_nyaman = excluded.waktu_nyaman, gaya_komunikasi = excluded.gaya_komunikasi,
    kepuasan = excluded.kepuasan, minat_lanjutan = excluded.minat_lanjutan, risiko_berhenti = excluded.risiko_berhenti,
    sinyal_risiko = excluded.sinyal_risiko, catatan = excluded.catatan, analisis_id = excluded.analisis_id,
    updated_at = excluded.updated_at;

-- name: SelesaiAnalisisPercakapan :exec
UPDATE sapa_percakapan SET analisis_diminta = 0, analisis_gagal_at = NULL, analisis_error = '' WHERE santri_id = ?;

-- name: GagalAnalisisPercakapan :exec
UPDATE sapa_percakapan SET analisis_gagal_at = ?, analisis_error = ? WHERE santri_id = ?;

-- name: MintaAnalisisPercakapan :exec
UPDATE sapa_percakapan SET analisis_diminta = 1, analisis_gagal_at = NULL, analisis_error = '' WHERE santri_id = ?;

-- name: ListSapaAnalisisSantri :many
SELECT a.*, COALESCE(u.name, '') AS tindak_lanjut_nama
FROM sapa_analisis a
LEFT JOIN users u ON u.id = a.tindak_lanjut_oleh
WHERE a.santri_id = ?
ORDER BY a.id DESC LIMIT ?;

-- name: GetSapaAnalisis :one
SELECT * FROM sapa_analisis WHERE id = ?;

-- name: SelesaikanTindakLanjutSapa :exec
UPDATE sapa_analisis SET tindak_lanjut_status = 'selesai', tindak_lanjut_catatan = ?, tindak_lanjut_oleh = ?, tindak_lanjut_at = ?
WHERE id = ? AND tindak_lanjut_status = 'perlu';

-- name: ListSapaTemuan :many
-- Analyses for the Temuan tab. jenis: tindak_lanjut (open follow-ups),
-- masalah (any problem), usulan (any suggestion), '' = all.
SELECT a.*, s.nama AS santri_nama, s.id_mahasantri, COALESCE(k.nama_kelas, '') AS nama_kelas,
    COALESCE(u.name, '') AS tindak_lanjut_nama
FROM sapa_analisis a
JOIN santri s ON s.id = a.santri_id
LEFT JOIN kelas k ON k.id = s.kelas_id
LEFT JOIN users u ON u.id = a.tindak_lanjut_oleh
WHERE a.created_at >= sqlc.arg('dari') AND a.created_at < sqlc.arg('sampai')
  AND (sqlc.arg('jenis') = ''
    OR (sqlc.arg('jenis') = 'tindak_lanjut' AND a.tindak_lanjut_status = 'perlu')
    OR (sqlc.arg('jenis') = 'masalah' AND a.masalah <> '[]')
    OR (sqlc.arg('jenis') = 'usulan' AND a.usulan <> '[]'))
ORDER BY CASE WHEN a.tindak_lanjut_status = 'perlu' THEN 0 ELSE 1 END, a.created_at DESC, a.id DESC
LIMIT sqlc.arg('batas') OFFSET sqlc.arg('lewati');

-- name: CountSapaTindakLanjutPerlu :one
SELECT COUNT(*) FROM sapa_analisis WHERE tindak_lanjut_status = 'perlu';
