-- +goose Up
-- +goose StatementBegin
-- Izin baca kontak (no WA, domisili, nama lengkap, nomor di transkrip) untuk
-- token AI/koneksi OAuth. Default 0: token lama tetap tanpa kontak sampai
-- pemiliknya menyalakan izin di /app/ai-akses.
ALTER TABLE ai_tokens ADD COLUMN can_read_contact INTEGER NOT NULL DEFAULT 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE ai_tokens DROP COLUMN can_read_contact;
-- +goose StatementEnd
