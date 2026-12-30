-- +goose Up
-- +goose StatementBegin
-- Alamat yang diberi tahu saat data berubah. Mengikuti izin api_kunci-nya.
-- sumber: daftar sumber dipisah koma, kosong = semua yang boleh dibaca kunci.
-- garam: bahan kunci tanda tangan (diturunkan bersama SESSION_SECRET).
-- kursor: id api_perubahan terakhir yang sudah diterima alamat ini.
CREATE TABLE IF NOT EXISTS api_webhook (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kunci_id INTEGER NOT NULL REFERENCES api_kunci(id) ON DELETE CASCADE,
    nama TEXT NOT NULL,
    url TEXT NOT NULL,
    garam TEXT NOT NULL,
    sumber TEXT NOT NULL DEFAULT '',
    sertakan_data INTEGER NOT NULL DEFAULT 0,
    is_aktif INTEGER NOT NULL DEFAULT 1,
    kursor INTEGER NOT NULL DEFAULT 0,
    gagal_beruntun INTEGER NOT NULL DEFAULT 0,
    coba_lagi_at DATETIME,
    galat_terakhir TEXT NOT NULL DEFAULT '',
    berhasil_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS api_webhook;
-- +goose StatementEnd
