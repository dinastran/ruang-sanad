-- +goose Up
-- +goose StatementBegin
-- Profil santri dari percakapan Sapa Mahasantri, diperbarui setiap analisis.
-- DUGAAN AI: hanya hal belajar (motivasi, waktu, gaya komunikasi, kepuasan,
-- minat lanjutan, risiko berhenti). Tidak ada penilaian keagamaan,
-- ekonomi, kesehatan, etnis, atau politik.
CREATE TABLE IF NOT EXISTS sapa_profil (
    santri_id INTEGER PRIMARY KEY REFERENCES santri(id) ON DELETE CASCADE,
    motivasi TEXT NOT NULL DEFAULT '',
    waktu_nyaman TEXT NOT NULL DEFAULT '',
    gaya_komunikasi TEXT NOT NULL DEFAULT '',
    kepuasan TEXT NOT NULL DEFAULT 'tidak_diketahui' CHECK (kepuasan IN ('puas', 'cukup', 'kurang', 'tidak_diketahui')),
    minat_lanjutan TEXT NOT NULL DEFAULT '',
    risiko_berhenti TEXT NOT NULL DEFAULT 'tidak_diketahui' CHECK (risiko_berhenti IN ('rendah', 'sedang', 'tinggi', 'tidak_diketahui')),
    sinyal_risiko TEXT NOT NULL DEFAULT '',
    catatan TEXT NOT NULL DEFAULT '',
    analisis_id INTEGER REFERENCES sapa_analisis(id) ON DELETE SET NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_sapa_profil_risiko ON sapa_profil(risiko_berhenti);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS sapa_profil;
-- +goose StatementEnd
