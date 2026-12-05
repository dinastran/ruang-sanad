-- +goose Up
-- +goose StatementBegin
-- wa_outbox melayani channel kedua: gowa_admin_kelas (nomor Admin Kelas lewat
-- API key GOWA). Kolom baru untuk prioritas, batas waktu kirim, idempotency,
-- hasil request GOWA, santri, mode uji, dan pembuat (balasan Admin).
-- Channel bridge_cs tidak memakai kolom ini.
ALTER TABLE wa_outbox ADD COLUMN prioritas INTEGER NOT NULL DEFAULT 50;
ALTER TABLE wa_outbox ADD COLUMN kirim_paling_lambat DATETIME;
ALTER TABLE wa_outbox ADD COLUMN idempotency_key TEXT NOT NULL DEFAULT '';
ALTER TABLE wa_outbox ADD COLUMN request_id TEXT NOT NULL DEFAULT '';
ALTER TABLE wa_outbox ADD COLUMN santri_id INTEGER REFERENCES santri(id) ON DELETE SET NULL;
ALTER TABLE wa_outbox ADD COLUMN uji INTEGER NOT NULL DEFAULT 0;
ALTER TABLE wa_outbox ADD COLUMN dibuat_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_wa_outbox_idem ON wa_outbox(idempotency_key) WHERE idempotency_key <> '';
CREATE INDEX IF NOT EXISTS idx_wa_outbox_channel_due ON wa_outbox(channel, status, prioritas, not_before);
CREATE INDEX IF NOT EXISTS idx_wa_outbox_reference ON wa_outbox(reference_type, reference_id, status);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_wa_outbox_reference;
DROP INDEX IF EXISTS idx_wa_outbox_channel_due;
DROP INDEX IF EXISTS uq_wa_outbox_idem;
ALTER TABLE wa_outbox DROP COLUMN dibuat_oleh;
ALTER TABLE wa_outbox DROP COLUMN uji;
ALTER TABLE wa_outbox DROP COLUMN santri_id;
ALTER TABLE wa_outbox DROP COLUMN request_id;
ALTER TABLE wa_outbox DROP COLUMN idempotency_key;
ALTER TABLE wa_outbox DROP COLUMN kirim_paling_lambat;
ALTER TABLE wa_outbox DROP COLUMN prioritas;
-- +goose StatementEnd
