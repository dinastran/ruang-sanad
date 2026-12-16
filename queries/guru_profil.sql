-- name: GetGuruProfil :one
SELECT * FROM guru_profil WHERE guru_id = ?;

-- name: UpsertGuruProfil :exec
INSERT INTO guru_profil (guru_id, tempat_lahir, tanggal_lahir, status_nikah, domisili, ringkasan,
    pengalaman_mengajar, riwayat_pendidikan, sanad, hafalan_juz, hafalan_juz_daftar, bahasa, field_tambahan, sumber, updated_by, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, strftime('%Y-%m-%d %H:%M:%S', 'now'))
ON CONFLICT (guru_id) DO UPDATE SET
    tempat_lahir = excluded.tempat_lahir,
    tanggal_lahir = excluded.tanggal_lahir,
    status_nikah = excluded.status_nikah,
    domisili = excluded.domisili,
    ringkasan = excluded.ringkasan,
    pengalaman_mengajar = excluded.pengalaman_mengajar,
    riwayat_pendidikan = excluded.riwayat_pendidikan,
    sanad = excluded.sanad,
    hafalan_juz = excluded.hafalan_juz,
    hafalan_juz_daftar = excluded.hafalan_juz_daftar,
    bahasa = excluded.bahasa,
    field_tambahan = excluded.field_tambahan,
    sumber = excluded.sumber,
    updated_by = excluded.updated_by,
    updated_at = excluded.updated_at;

-- name: ListGuruFieldTambahan :many
SELECT field_tambahan FROM guru_profil WHERE field_tambahan NOT IN ('', '[]');

-- name: UpdateGuruKontakFoto :exec
UPDATE guru SET no_wa = ?, email = ?, foto = ? WHERE id = ?;

-- name: UpdateGuruFoto :exec
UPDATE guru SET foto = ? WHERE id = ?;

-- name: ListGuruUntukImpor :many
SELECT g.id, g.nama, g.no_wa, g.email, g.foto, g.is_aktif, COALESCE(p.updated_at, '') AS profil_updated_at
FROM guru g LEFT JOIN guru_profil p ON p.guru_id = g.id
ORDER BY g.nama;

-- name: ListGuruDokumen :many
SELECT d.*, COALESCE(u.name, '') AS uploader
FROM guru_dokumen d LEFT JOIN users u ON u.id = d.uploaded_by
WHERE d.guru_id = ?
ORDER BY d.created_at DESC, d.id DESC;

-- name: GetGuruDokumen :one
SELECT * FROM guru_dokumen WHERE id = ? AND guru_id = ?;

-- name: CreateGuruDokumen :one
INSERT INTO guru_dokumen (guru_id, jenis, nama_file, path, mime, ukuran, keterangan, uploaded_by)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: DeleteGuruDokumen :exec
DELETE FROM guru_dokumen WHERE id = ? AND guru_id = ?;

-- name: CountGuruDokumen :one
SELECT COUNT(*) FROM guru_dokumen WHERE guru_id = ?;
