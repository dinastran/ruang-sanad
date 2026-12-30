-- +goose Up
-- +goose StatementBegin
-- Berapa data yang keluar lewat API per kunci, per hari (WIB), per sumber.
CREATE TABLE IF NOT EXISTS api_pemakaian (
    kunci_id INTEGER NOT NULL REFERENCES api_kunci(id) ON DELETE CASCADE,
    tanggal TEXT NOT NULL,
    sumber TEXT NOT NULL,
    permintaan INTEGER NOT NULL DEFAULT 0,
    baris INTEGER NOT NULL DEFAULT 0,
    gagal INTEGER NOT NULL DEFAULT 0,
    terakhir_at DATETIME NOT NULL,
    PRIMARY KEY (kunci_id, tanggal, sumber)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS api_pemakaian;
-- +goose StatementEnd
