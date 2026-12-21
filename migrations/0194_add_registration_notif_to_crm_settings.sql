-- +goose Up
-- +goose StatementBegin
-- Notifikasi WA saat form pendaftaran diisi: konfirmasi ke pendaftar dan
-- pemberitahuan ke nomor admin (dikirim dari nomor CS lewat bridge).
ALTER TABLE crm_settings ADD COLUMN notif_pendaftar_aktif INTEGER NOT NULL DEFAULT 1;
ALTER TABLE crm_settings ADD COLUMN notif_pendaftar_template TEXT NOT NULL DEFAULT '';
ALTER TABLE crm_settings ADD COLUMN notif_admin_aktif INTEGER NOT NULL DEFAULT 1;
ALTER TABLE crm_settings ADD COLUMN notif_admin_nomor TEXT NOT NULL DEFAULT '628983878621';
ALTER TABLE crm_settings ADD COLUMN notif_admin_template TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE crm_settings DROP COLUMN notif_admin_template;
ALTER TABLE crm_settings DROP COLUMN notif_admin_nomor;
ALTER TABLE crm_settings DROP COLUMN notif_admin_aktif;
ALTER TABLE crm_settings DROP COLUMN notif_pendaftar_template;
ALTER TABLE crm_settings DROP COLUMN notif_pendaftar_aktif;
-- +goose StatementEnd
