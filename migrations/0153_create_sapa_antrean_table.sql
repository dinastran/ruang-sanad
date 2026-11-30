-- +goose Up
-- +goose StatementBegin
-- Antrean Sapa Mahasantri per hari (tanggal WIB 'YYYY-MM-DD'). Satu santri
-- satu baris per hari. Status: antre → mengirim → terkirim / gagal;
-- dilewati (aturan saat kirim) / batal (dibatalkan Admin atau hari lewat).
CREATE TABLE IF NOT EXISTS sapa_antrean (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    santri_id INTEGER NOT NULL REFERENCES santri(id) ON DELETE CASCADE,
    tanggal TEXT NOT NULL,
    urutan INTEGER NOT NULL DEFAULT 0,
    -- santri_baru / perhatian / lama / momen / manual
    prioritas TEXT NOT NULL,
    alasan TEXT NOT NULL DEFAULT '',
    tema TEXT NOT NULL,
    template_id INTEGER REFERENCES sapa_template(id) ON DELETE SET NULL,
    pesan TEXT NOT NULL DEFAULT '',
    no_wa TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'antre' CHECK (status IN ('antre', 'mengirim', 'terkirim', 'gagal', 'dilewati', 'batal')),
    percobaan INTEGER NOT NULL DEFAULT 0,
    kirim_setelah DATETIME,
    last_error TEXT NOT NULL DEFAULT '',
    wa_message_id TEXT NOT NULL DEFAULT '',
    -- 1 = terkirim ke no_uji (uji coba), bukan ke santri.
    uji INTEGER NOT NULL DEFAULT 0,
    terkirim_at DATETIME,
    riayah_kontak_id INTEGER REFERENCES riayah_kontak(id) ON DELETE SET NULL,
    dibuat_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (santri_id, tanggal)
);
CREATE INDEX IF NOT EXISTS idx_sapa_antrean_tanggal ON sapa_antrean(tanggal, status, urutan);
CREATE INDEX IF NOT EXISTS idx_sapa_antrean_santri ON sapa_antrean(santri_id, tanggal DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS sapa_antrean;
-- +goose StatementEnd
