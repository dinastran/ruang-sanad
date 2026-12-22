-- name: CreateRegistrationLink :one
INSERT INTO registration_links (slug, judul, deskripsi, program_id, lead_source_id, mode, after_submit,
    nominal_override, field_config, wa_template, izinkan_manual, is_aktif, created_by, created_at, updated_at, tampil_kode_referal, meta_tracking, meta_pixel_extra, meta_events)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateRegistrationLink :exec
UPDATE registration_links SET slug = ?, judul = ?, deskripsi = ?, program_id = ?, lead_source_id = ?, mode = ?,
    after_submit = ?, nominal_override = ?, field_config = ?, wa_template = ?, izinkan_manual = ?, is_aktif = ?, updated_at = ?,
    tampil_kode_referal = ?, meta_tracking = ?, meta_pixel_extra = ?, meta_events = ?
WHERE id = ?;

-- name: GetRegistrationLink :one
SELECT * FROM registration_links WHERE id = ?;

-- name: GetRegistrationLinkBySlug :one
SELECT * FROM registration_links WHERE slug = ?;

-- name: ListRegistrationLinks :many
SELECT * FROM registration_links ORDER BY is_aktif DESC, id DESC;

-- name: BumpRegistrationStat :exec
INSERT INTO registration_link_stats (link_id, tanggal, klik, submit, bayar)
VALUES (sqlc.arg(link_id), sqlc.arg(tanggal), sqlc.arg(klik), sqlc.arg(submit), sqlc.arg(bayar))
ON CONFLICT (link_id, tanggal) DO UPDATE SET
    klik = klik + excluded.klik, submit = submit + excluded.submit, bayar = bayar + excluded.bayar;

-- name: ListRegistrationStatsSince :many
SELECT link_id, CAST(SUM(klik) AS INTEGER) AS klik, CAST(SUM(submit) AS INTEGER) AS submit, CAST(SUM(bayar) AS INTEGER) AS bayar
FROM registration_link_stats WHERE tanggal >= ? GROUP BY link_id;

-- name: CreateLeadRegistration :one
INSERT INTO lead_registrations (lead_id, link_id, ref, payload, ip, user_agent, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetLeadRegistrationByRef :one
SELECT * FROM lead_registrations WHERE ref = ?;

-- name: ListLeadRegistrationsByLead :many
SELECT r.*, l.judul AS link_judul, l.slug AS link_slug, l.mode AS link_mode
FROM lead_registrations r JOIN registration_links l ON l.id = r.link_id
WHERE r.lead_id = ? ORDER BY r.created_at DESC, r.id DESC;

-- name: GetLeadByPhone :one
SELECT * FROM leads WHERE phone = ? ORDER BY updated_at DESC, id DESC LIMIT 1;

-- name: GetRegistrationSettings :one
SELECT cs_wa_number, payment_expiry_hours, bank_manual_info, rekening_bank,
    notif_pendaftar_aktif, notif_pendaftar_template, notif_admin_aktif, notif_admin_nomor, notif_admin_template
FROM crm_settings WHERE id = 1;

-- name: UpdateRegistrationSettings :exec
UPDATE crm_settings SET cs_wa_number = ?, payment_expiry_hours = ?, bank_manual_info = ?, rekening_bank = ?,
    notif_pendaftar_aktif = ?, notif_pendaftar_template = ?, notif_admin_aktif = ?, notif_admin_nomor = ?, notif_admin_template = ?,
    updated_by = ?, updated_at = ?
WHERE id = 1;

-- name: CountRecentLeadOutbox :one
SELECT COUNT(*) FROM wa_outbox
WHERE purpose = sqlc.arg(purpose) AND reference_type = 'lead' AND reference_id = sqlc.arg(lead_id)
  AND created_at >= sqlc.arg(since) AND status != 'cancelled';

-- name: ListLinkRegistrationsSince :many
SELECT r.id, r.lead_id, r.payload, r.created_at,
    ld.nama, ld.wa_name, ld.phone, ld.jenis_kelamin, ld.stage, ld.status, ld.payment_amount,
    CAST(COALESCE(ack.id, 0) AS INTEGER) AS ack_id,
    CAST(COALESCE(ack.status, '') AS TEXT) AS ack_status,
    CAST(COALESCE(ack.last_error, '') AS TEXT) AS ack_error,
    CAST(COALESCE((SELECT o.status FROM wa_outbox o
        WHERE o.purpose = 'registration_admin' AND o.reference_type = 'lead' AND o.reference_id = r.lead_id
          AND o.created_at = r.created_at
        ORDER BY CASE o.status WHEN 'failed' THEN 0 WHEN 'queued' THEN 1 WHEN 'sending' THEN 1 ELSE 2 END, o.id
        LIMIT 1), '') AS TEXT) AS admin_status
FROM lead_registrations r
JOIN leads ld ON ld.id = r.lead_id
LEFT JOIN wa_outbox ack ON ack.id = (
    SELECT o.id FROM wa_outbox o
    WHERE o.purpose = 'registration_ack' AND o.reference_type = 'lead' AND o.reference_id = r.lead_id
      AND o.created_at = r.created_at
    ORDER BY o.id DESC LIMIT 1)
WHERE r.link_id = sqlc.arg(link_id) AND r.created_at >= sqlc.arg(since)
ORDER BY r.created_at DESC, r.id DESC
LIMIT 500;

-- name: ListFailedRegistrationOutbox :many
SELECT id FROM wa_outbox
WHERE purpose IN ('registration_ack', 'registration_admin') AND status = 'failed' AND reference_type = 'lead'
  AND reference_id IN (SELECT lr.lead_id FROM lead_registrations lr WHERE lr.link_id = sqlc.arg(link_id) AND lr.created_at >= sqlc.arg(since))
ORDER BY id;
