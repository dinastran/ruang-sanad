-- +goose Up
-- +goose StatementBegin
-- Guru (mujiz) yang tercetak di ijazah program pendek, per batch dan per jenis
-- ijazah: 'samai' dan 'iwq' (Qiroah). produk_batch_id 0 = tanpa batch.
-- foto_path / ttd_path: nama file di folder privat ijazah-foto (bukan URL
-- publik). tanggal: tanggal program yang dicetak (YYYY-MM-DD).
CREATE TABLE IF NOT EXISTS program_ijazah_guru (
    program_id INTEGER NOT NULL REFERENCES lead_programs(id) ON DELETE CASCADE,
    produk_batch_id INTEGER NOT NULL DEFAULT 0,
    jenis TEXT NOT NULL CHECK (jenis IN ('samai', 'iwq')),
    nama TEXT NOT NULL DEFAULT '',
    nama_arab TEXT NOT NULL DEFAULT '',
    foto_path TEXT NOT NULL DEFAULT '',
    ttd_path TEXT NOT NULL DEFAULT '',
    tanggal TEXT NOT NULL DEFAULT '',
    diubah_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_at DATETIME NOT NULL,
    PRIMARY KEY (program_id, produk_batch_id, jenis)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS program_ijazah_guru;
-- +goose StatementEnd
