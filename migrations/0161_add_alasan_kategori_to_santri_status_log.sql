-- +goose Up
-- +goose StatementBegin
-- Kategori baku alasan nonaktif pada riwayat status, untuk rekap alasan berhenti.
ALTER TABLE santri_status_log ADD COLUMN alasan_kategori TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE santri_status_log DROP COLUMN alasan_kategori;
-- +goose StatementEnd
