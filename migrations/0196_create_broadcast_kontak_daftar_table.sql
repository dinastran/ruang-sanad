-- +goose Up
-- +goose StatementBegin
-- Daftar kontak bernama hasil impor file, dipakai sebagai penerima broadcast.
-- Terpisah dari leads supaya orang yang belum pernah chat tidak ikut terhitung
-- di funnel dan antrean follow-up.
CREATE TABLE IF NOT EXISTS broadcast_kontak_daftar (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    nama TEXT NOT NULL COLLATE NOCASE UNIQUE,
    dibuat_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS broadcast_kontak_daftar;
-- +goose StatementEnd
