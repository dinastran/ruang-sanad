-- +goose Up
-- +goose StatementBegin
-- Isi daftar kontak impor. phone = angka 62… (atau kode negara lain); satu
-- nomor hanya sekali per daftar. program kosong = {program} "Ruang Sanad".
CREATE TABLE IF NOT EXISTS broadcast_kontak (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    daftar_id INTEGER NOT NULL REFERENCES broadcast_kontak_daftar(id) ON DELETE CASCADE,
    phone TEXT NOT NULL,
    nama TEXT NOT NULL DEFAULT '',
    program TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (daftar_id, phone)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS broadcast_kontak;
-- +goose StatementEnd
