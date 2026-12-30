-- +goose Up
-- +goose StatementBegin
-- Kunci API untuk platform lain (/api/v1). Yang disimpan hanya hash SHA-256;
-- kunci aslinya tampil sekali saat dibuat. kelompok dan izin: daftar dipisah
-- koma, artinya ada di services.APIKelompokSemua dan services.APIIzinSemua.
CREATE TABLE IF NOT EXISTS api_kunci (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    nama TEXT NOT NULL,
    kunci_hash TEXT NOT NULL UNIQUE,
    prefix TEXT NOT NULL,
    kelompok TEXT NOT NULL DEFAULT '',
    izin TEXT NOT NULL DEFAULT '',
    berlaku_sampai DATETIME NOT NULL,
    terakhir_dipakai_at DATETIME,
    dicabut_at DATETIME,
    dibuat_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS api_kunci;
-- +goose StatementEnd
