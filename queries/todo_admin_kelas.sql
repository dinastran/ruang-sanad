-- Todo Admin Kelas (Fase 3, PRD riayah Admin Kelas).

-- name: ListTodoPesanPerluDibalas :many
SELECT sp.santri_id, sp.pesan_terakhir, sp.masuk_terakhir_at, sp.ditangani_sampai,
       CAST(COALESCE(u.name, '') AS TEXT) AS ditangani_nama, CAST(COALESCE(sp.ditangani_oleh, 0) AS INTEGER) AS ditangani_oleh,
       s.nama AS santri_nama, CAST(COALESCE(k.id, 0) AS INTEGER) AS kelas_id, CAST(COALESCE(k.nama_kelas, '') AS TEXT) AS nama_kelas,
       CAST(COALESCE(g.nama, '') AS TEXT) AS guru_nama
FROM sapa_percakapan sp
JOIN santri s ON s.id = sp.santri_id
LEFT JOIN kelas k ON k.id = s.kelas_id
LEFT JOIN guru g ON g.id = k.guru_id
LEFT JOIN users u ON u.id = sp.ditangani_oleh
WHERE sp.status = 'perlu_dibalas'
ORDER BY sp.masuk_terakhir_at ASC, sp.santri_id
LIMIT 200;

-- name: TanganiSapaPercakapan :execrows
-- Claims a thread for 15 minutes unless another Admin holds a live claim.
UPDATE sapa_percakapan SET ditangani_oleh = sqlc.arg(oleh), ditangani_sampai = sqlc.arg(sampai)
WHERE santri_id = sqlc.arg(santri_id)
  AND (ditangani_oleh IS NULL OR ditangani_oleh = sqlc.arg(oleh) OR ditangani_sampai IS NULL OR ditangani_sampai <= sqlc.arg(now));

-- name: ListTodoKirimMasalah :many
SELECT o.id, o.purpose, o.status, o.last_error, o.body, o.updated_at, o.idempotency_key,
       CAST(COALESCE(o.santri_id, 0) AS INTEGER) AS santri_id, CAST(COALESCE(s.nama, '') AS TEXT) AS santri_nama,
       CAST(COALESCE(k.id, 0) AS INTEGER) AS kelas_id, CAST(COALESCE(k.nama_kelas, '') AS TEXT) AS nama_kelas,
       CAST(COALESCE(g.nama, '') AS TEXT) AS guru_nama
FROM wa_outbox o
LEFT JOIN santri s ON s.id = o.santri_id
LEFT JOIN kelas k ON k.id = s.kelas_id
LEFT JOIN guru g ON g.id = k.guru_id
WHERE o.channel = 'gowa_admin_kelas' AND o.status IN ('failed', 'uncertain') AND o.tinjauan = '' AND o.uji = 0
ORDER BY o.updated_at ASC, o.id
LIMIT 200;

-- name: TinjauWaOutbox :execrows
UPDATE wa_outbox SET tinjauan = sqlc.arg(tinjauan), ditinjau_oleh = sqlc.narg(oleh), ditinjau_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND channel = 'gowa_admin_kelas' AND status IN ('failed', 'uncertain') AND tinjauan = '';

-- name: CountWaOutboxKeyPrefix :one
SELECT COUNT(*) FROM wa_outbox WHERE idempotency_key LIKE CAST(sqlc.arg(prefix) AS TEXT) || '%';

-- name: ExpireUncertainPengingatLewat :many
-- F-07(a): an uncertain reminder past its deadline needs no human decision.
UPDATE wa_outbox SET status = 'expired', updated_at = sqlc.arg(now)
WHERE channel = 'gowa_admin_kelas' AND purpose = 'pengingat_kelas' AND status = 'uncertain' AND tinjauan = ''
  AND kirim_paling_lambat IS NOT NULL AND kirim_paling_lambat <= sqlc.arg(now)
RETURNING id;

-- name: ListTodoTemuanAI :many
SELECT a.id, a.santri_id, a.ringkasan, a.created_at, s.nama AS santri_nama,
       CAST(COALESCE(k.id, 0) AS INTEGER) AS kelas_id, CAST(COALESCE(k.nama_kelas, '') AS TEXT) AS nama_kelas,
       CAST(COALESCE(g.nama, '') AS TEXT) AS guru_nama
FROM sapa_analisis a
JOIN santri s ON s.id = a.santri_id
LEFT JOIN kelas k ON k.id = s.kelas_id
LEFT JOIN guru g ON g.id = k.guru_id
WHERE a.tindak_lanjut_status = 'perlu'
ORDER BY a.created_at ASC, a.id
LIMIT 200;

-- name: ListSantriAktifNoWA :many
SELECT id, no_wa FROM santri WHERE status = 'aktif';
