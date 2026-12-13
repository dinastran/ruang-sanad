-- +goose Up
-- +goose StatementBegin
-- Peserta yang tanda lulusnya dibatalkan admin. Sistem tidak menandai mereka
-- lulus otomatis lagi walau kehadirannya memenuhi syarat; admin tetap bisa
-- menandai lulus manual (baris di sini lalu dihapus).
CREATE TABLE IF NOT EXISTS program_ijazah_kecuali (
    order_id INTEGER PRIMARY KEY REFERENCES product_orders(id) ON DELETE CASCADE,
    program_id INTEGER NOT NULL REFERENCES lead_programs(id) ON DELETE CASCADE,
    dibatalkan_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    dibatalkan_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_program_ijazah_kecuali_program ON program_ijazah_kecuali(program_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS program_ijazah_kecuali;
-- +goose StatementEnd
