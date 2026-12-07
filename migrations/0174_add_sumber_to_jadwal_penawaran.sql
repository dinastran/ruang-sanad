-- +goose Up
-- +goose StatementBegin
-- Asal jadwal: 'manual' = dibuat Admin (kelas baru), 'kelas_berjalan' =
-- dibuat otomatis dari kelas Reguler level I/II yang sudah berjalan dan masih
-- punya kursi (maks 10 santri per kelas).
ALTER TABLE jadwal_penawaran ADD COLUMN sumber TEXT NOT NULL DEFAULT 'manual';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE jadwal_penawaran DROP COLUMN sumber;
-- +goose StatementEnd
