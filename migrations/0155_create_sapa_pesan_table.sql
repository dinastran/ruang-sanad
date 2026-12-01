-- +goose Up
-- +goose StatementBegin
-- Pesan WhatsApp antara nomor Admin Kelas (GOWA device admin_kelas) dan
-- santri: sapaan otomatis, balasan santri (webhook), dan balasan Admin dari
-- dashboard atau langsung dari HP. Hanya nomor yang cocok dengan santri.
CREATE TABLE IF NOT EXISTS sapa_pesan (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    santri_id INTEGER NOT NULL REFERENCES santri(id) ON DELETE CASCADE,
    no_wa TEXT NOT NULL DEFAULT '',
    arah TEXT NOT NULL CHECK (arah IN ('masuk', 'keluar')),
    sumber TEXT NOT NULL CHECK (sumber IN ('santri', 'sapa_otomatis', 'admin_dashboard', 'admin_wa')),
    isi TEXT NOT NULL DEFAULT '',
    wa_message_id TEXT NOT NULL DEFAULT '',
    antrean_id INTEGER REFERENCES sapa_antrean(id) ON DELETE SET NULL,
    dikirim_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    waktu DATETIME NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_sapa_pesan_wa_id ON sapa_pesan(wa_message_id) WHERE wa_message_id <> '';
CREATE INDEX IF NOT EXISTS idx_sapa_pesan_santri ON sapa_pesan(santri_id, waktu);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS sapa_pesan;
-- +goose StatementEnd
