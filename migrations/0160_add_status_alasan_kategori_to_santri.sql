-- +goose Up
-- +goose StatementBegin
-- Kategori baku alasan nonaktif (kode, mis. 'jadwal'); kosong untuk status
-- lain dan data lama. status_alasan tetap berisi teks yang bisa dibaca.
ALTER TABLE santri ADD COLUMN status_alasan_kategori TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE santri DROP COLUMN status_alasan_kategori;
-- +goose StatementEnd
