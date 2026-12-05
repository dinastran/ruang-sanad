-- Mesin kirim bersama nomor Admin Kelas (wa_outbox channel gowa_admin_kelas).

-- name: EnqueueAdminKelasOutbox :one
INSERT INTO wa_outbox (purpose, channel, to_chat_id, body, reference_type, reference_id, not_before, status,
    prioritas, kirim_paling_lambat, idempotency_key, santri_id, uji, dibuat_oleh, created_at, updated_at)
VALUES (sqlc.arg(purpose), 'gowa_admin_kelas', sqlc.arg(to_chat_id), sqlc.arg(body), sqlc.arg(reference_type), sqlc.narg(reference_id),
    sqlc.arg(not_before), 'queued', sqlc.arg(prioritas), sqlc.narg(kirim_paling_lambat), sqlc.arg(idempotency_key),
    sqlc.narg(santri_id), 0, sqlc.narg(dibuat_oleh), sqlc.arg(now), sqlc.arg(now))
ON CONFLICT(idempotency_key) WHERE idempotency_key <> '' DO NOTHING
RETURNING id;

-- name: GetWaOutboxByIdem :one
SELECT * FROM wa_outbox WHERE idempotency_key = ?;

-- name: NextAdminKelasDue :one
SELECT * FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND status = 'queued' AND not_before <= sqlc.arg(now)
  AND (kirim_paling_lambat IS NULL OR kirim_paling_lambat > sqlc.arg(now))
  AND prioritas <= sqlc.arg(maks_prioritas)
ORDER BY prioritas, not_before, id
LIMIT 1;

-- name: ClaimWaOutboxRow :execrows
UPDATE wa_outbox SET status = 'sending', attempts = attempts + 1, updated_at = ?
WHERE id = ? AND status = 'queued';

-- name: MarkWaOutboxHasil :exec
UPDATE wa_outbox SET status = sqlc.arg(status), request_id = sqlc.arg(request_id), wa_message_id = sqlc.arg(wa_message_id),
    last_error = sqlc.arg(last_error), sent_at = sqlc.narg(sent_at), to_chat_id = sqlc.arg(to_chat_id), body = sqlc.arg(body),
    uji = sqlc.arg(uji), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: SetWaOutboxStatus :exec
UPDATE wa_outbox SET status = sqlc.arg(status), last_error = sqlc.arg(last_error), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: RequeueWaOutbox :exec
UPDATE wa_outbox SET status = 'queued', not_before = sqlc.arg(not_before), last_error = sqlc.arg(last_error), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: ListAdminKelasLewatBatas :many
SELECT * FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND status = 'queued'
  AND kirim_paling_lambat IS NOT NULL AND kirim_paling_lambat <= ?;

-- name: ListAdminKelasMacet :many
SELECT * FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND status = 'sending' AND updated_at < ?;

-- name: CountAdminKelasSentSince :one
SELECT COUNT(*) FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND status = 'sent' AND sent_at >= ?;

-- name: LastAdminKelasSent :one
SELECT id, sent_at FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND status = 'sent' AND sent_at IS NOT NULL
ORDER BY sent_at DESC, id DESC LIMIT 1;

-- name: ListOutboxAktifByReference :many
SELECT * FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND reference_type = ? AND reference_id = ? AND status = 'queued';

-- name: CountActiveOutboxPurpose :one
SELECT COUNT(*) FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND purpose = ? AND status IN ('queued', 'sending');

-- name: CountAdminKelasStatus :one
SELECT
    CAST(COALESCE(SUM(CASE WHEN status = 'queued' THEN 1 ELSE 0 END), 0) AS INTEGER) AS antre,
    CAST(COALESCE(SUM(CASE WHEN status = 'failed' AND updated_at >= sqlc.arg(sejak) THEN 1 ELSE 0 END), 0) AS INTEGER) AS gagal,
    CAST(COALESCE(SUM(CASE WHEN status = 'uncertain' AND updated_at >= sqlc.arg(sejak) THEN 1 ELSE 0 END), 0) AS INTEGER) AS tidak_pasti
FROM wa_outbox WHERE channel = 'gowa_admin_kelas';

-- name: ListAdminKelasMasalah :many
SELECT * FROM wa_outbox
WHERE channel = 'gowa_admin_kelas' AND status IN ('failed', 'uncertain')
ORDER BY updated_at DESC, id DESC LIMIT ?;

-- name: GetWaOutbox :one
SELECT * FROM wa_outbox WHERE id = ?;

-- name: CancelOutboxByReference :exec
UPDATE wa_outbox SET status = 'cancelled', last_error = sqlc.arg(alasan), updated_at = sqlc.arg(now)
WHERE channel = 'gowa_admin_kelas' AND status = 'queued'
  AND reference_type = sqlc.arg(reference_type) AND reference_id = sqlc.arg(reference_id);

-- name: ReviveCancelledAdminKelas :execrows
-- A row cancelled while still queued (never claimed) comes back when the same
-- key is enqueued again, e.g. a meeting moved away and then back.
UPDATE wa_outbox SET status = 'queued', to_chat_id = sqlc.arg(to_chat_id), body = sqlc.arg(body),
    not_before = sqlc.arg(not_before), prioritas = sqlc.arg(prioritas), kirim_paling_lambat = sqlc.narg(kirim_paling_lambat),
    last_error = '', updated_at = sqlc.arg(now)
WHERE idempotency_key = sqlc.arg(idempotency_key) AND channel = 'gowa_admin_kelas' AND status = 'cancelled' AND attempts = 0;

-- name: SetWaOutboxBody :exec
UPDATE wa_outbox SET body = sqlc.arg(body), updated_at = sqlc.arg(now) WHERE id = sqlc.arg(id);
