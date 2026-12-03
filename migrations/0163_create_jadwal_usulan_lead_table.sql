-- +goose Up
-- +goose StatementBegin
-- Lead yang meminta waktu sebuah usulan jadwal (peminat).
CREATE TABLE IF NOT EXISTS jadwal_usulan_lead (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    usulan_id INTEGER NOT NULL REFERENCES jadwal_usulan(id) ON DELETE CASCADE,
    lead_id INTEGER NOT NULL REFERENCES leads(id) ON DELETE CASCADE,
    -- Ringkasan kebutuhan waktu dari CS AI, mis. "bisa Selasa/Kamis setelah Isya".
    keterangan TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL,
    UNIQUE (usulan_id, lead_id)
);

CREATE INDEX IF NOT EXISTS idx_jadwal_usulan_lead_lead ON jadwal_usulan_lead(lead_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_jadwal_usulan_lead_lead;
DROP TABLE IF EXISTS jadwal_usulan_lead;
-- +goose StatementEnd
