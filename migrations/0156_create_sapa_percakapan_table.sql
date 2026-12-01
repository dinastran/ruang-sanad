-- +goose Up
-- +goose StatementBegin
-- Satu percakapan per santri di kotak masuk Sapa Mahasantri.
-- status: menunggu_santri (pesan terakhir dari kita), perlu_dibalas (santri
-- membalas dan belum dijawab), selesai (Admin menandai beres).
-- draf: usulan balasan dari Hermes untuk pesan masuk draf_untuk_pesan_id.
CREATE TABLE IF NOT EXISTS sapa_percakapan (
    santri_id INTEGER PRIMARY KEY REFERENCES santri(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'menunggu_santri' CHECK (status IN ('menunggu_santri', 'perlu_dibalas', 'selesai')),
    no_wa TEXT NOT NULL DEFAULT '',
    pesan_terakhir TEXT NOT NULL DEFAULT '',
    pesan_terakhir_at DATETIME,
    masuk_terakhir_id INTEGER,
    masuk_terakhir_at DATETIME,
    keluar_terakhir_at DATETIME,
    belum_dibaca INTEGER NOT NULL DEFAULT 0,
    draf TEXT NOT NULL DEFAULT '',
    draf_untuk_pesan_id INTEGER,
    draf_at DATETIME,
    draf_error TEXT NOT NULL DEFAULT '',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_sapa_percakapan_status ON sapa_percakapan(status, masuk_terakhir_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS sapa_percakapan;
-- +goose StatementEnd
