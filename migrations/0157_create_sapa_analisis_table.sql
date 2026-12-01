-- +goose Up
-- +goose StatementBegin
-- Analisis AI (Hermes) atas satu episode percakapan Sapa Mahasantri:
-- pesan pesan_dari_id..pesan_sampai_id. Hasil adalah DUGAAN AI, bukan fakta.
-- masalah: JSON [{"kategori","deskripsi","urgensi"}]; usulan: JSON ["..."].
-- tindak_lanjut_status: '' = tidak perlu, 'perlu' = ada masalah urgensi
-- tinggi atau AI menyarankan tindak lanjut, 'selesai' = Admin menutupnya.
CREATE TABLE IF NOT EXISTS sapa_analisis (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    santri_id INTEGER NOT NULL REFERENCES santri(id) ON DELETE CASCADE,
    pesan_dari_id INTEGER NOT NULL,
    pesan_sampai_id INTEGER NOT NULL,
    ringkasan TEXT NOT NULL DEFAULT '',
    sentimen TEXT NOT NULL CHECK (sentimen IN ('positif', 'netral', 'perlu_perhatian')),
    masalah TEXT NOT NULL DEFAULT '[]',
    usulan TEXT NOT NULL DEFAULT '[]',
    saran_tindak_lanjut TEXT NOT NULL DEFAULT '',
    tindak_lanjut_status TEXT NOT NULL DEFAULT '' CHECK (tindak_lanjut_status IN ('', 'perlu', 'selesai')),
    tindak_lanjut_catatan TEXT NOT NULL DEFAULT '',
    tindak_lanjut_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    tindak_lanjut_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_sapa_analisis_santri ON sapa_analisis(santri_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_sapa_analisis_tl ON sapa_analisis(tindak_lanjut_status, created_at);
CREATE INDEX IF NOT EXISTS idx_sapa_analisis_created ON sapa_analisis(created_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS sapa_analisis;
-- +goose StatementEnd
