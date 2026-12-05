-- +goose Up
-- +goose StatementBegin
-- Tindakan Admin atas kiriman gagal/tidak pasti nomor Admin Kelas:
-- terkirim (sudah dicek di WhatsApp), batal, kirim_ulang. Status asli tetap.
ALTER TABLE wa_outbox ADD COLUMN tinjauan TEXT NOT NULL DEFAULT '';
ALTER TABLE wa_outbox ADD COLUMN ditinjau_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE wa_outbox ADD COLUMN ditinjau_at DATETIME;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE wa_outbox DROP COLUMN ditinjau_at;
ALTER TABLE wa_outbox DROP COLUMN ditinjau_oleh;
ALTER TABLE wa_outbox DROP COLUMN tinjauan;
-- +goose StatementEnd
