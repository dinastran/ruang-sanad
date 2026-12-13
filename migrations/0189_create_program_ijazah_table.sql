-- +goose Up
-- +goose StatementBegin
-- Data ijazah peserta program pendek yang lulus (mis. Sepekan Bersama
-- Al-Fatihah). Satu baris = satu peserta (pesanan Produk CRM) yang ditandai
-- lulus oleh admin. Peserta mengisi datanya lewat link pribadi /ijazah/:token.
-- status: belum_isi | sudah_isi | disetujui | perlu_perbaikan.
-- jenis_kelamin menentukan bin (L) / binti (P); diisi saat peserta mengirim
-- data (dari data tercatat, atau pilihan peserta bila belum tercatat).
-- foto_path: nama file foto 3x4 di folder privat ijazah-foto (bukan URL publik).
CREATE TABLE IF NOT EXISTS program_ijazah (
    order_id INTEGER PRIMARY KEY REFERENCES product_orders(id) ON DELETE CASCADE,
    program_id INTEGER NOT NULL REFERENCES lead_programs(id) ON DELETE CASCADE,
    token TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'belum_isi' CHECK (status IN ('belum_isi', 'sudah_isi', 'disetujui', 'perlu_perbaikan')),
    nama_lengkap TEXT NOT NULL DEFAULT '',
    jenis_kelamin TEXT NOT NULL DEFAULT '' CHECK (jenis_kelamin IN ('', 'L', 'P')),
    nama_ayah TEXT NOT NULL DEFAULT '',
    nama_arab TEXT NOT NULL DEFAULT '',
    foto_path TEXT NOT NULL DEFAULT '',
    alasan_perbaikan TEXT NOT NULL DEFAULT '',
    lulus_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    lulus_at DATETIME NOT NULL,
    diisi_at DATETIME,
    disetujui_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    disetujui_at DATETIME,
    updated_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_program_ijazah_program ON program_ijazah(program_id, status);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS program_ijazah;
-- +goose StatementEnd
