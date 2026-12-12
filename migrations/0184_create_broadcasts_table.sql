-- +goose Up
-- +goose StatementBegin
-- Broadcast WhatsApp lewat GOWA: satu baris per kampanye. Penerima dibekukan
-- ke broadcast_penerima saat dijadwalkan. varian = JSON array teks (dipilih
-- acak per penerima); filter = JSON filter penerima yang dipakai.
CREATE TABLE IF NOT EXISTS broadcasts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    judul TEXT NOT NULL,
    device_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'draf'
        CHECK (status IN ('draf', 'terjadwal', 'berjalan', 'dijeda', 'selesai', 'dibatalkan')),
    varian TEXT NOT NULL DEFAULT '[]',
    media_jenis TEXT NOT NULL DEFAULT '' CHECK (media_jenis IN ('', 'gambar', 'video', 'file')),
    media_path TEXT NOT NULL DEFAULT '',
    media_nama TEXT NOT NULL DEFAULT '',
    media_mime TEXT NOT NULL DEFAULT '',
    media_ukuran INTEGER NOT NULL DEFAULT 0,
    filter TEXT NOT NULL DEFAULT '{}',
    sertakan_stop INTEGER NOT NULL DEFAULT 1 CHECK (sertakan_stop IN (0, 1)),
    kecualikan_hari INTEGER NOT NULL DEFAULT 0 CHECK (kecualikan_hari BETWEEN 0 AND 365),
    mulai_at DATETIME,
    jumlah_penerima INTEGER NOT NULL DEFAULT 0,
    dibuat_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    dijadwalkan_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    selesai_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_broadcasts_status ON broadcasts(status, mulai_at);
CREATE INDEX IF NOT EXISTS idx_broadcasts_device ON broadcasts(device_id, status);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_broadcasts_device;
DROP INDEX IF EXISTS idx_broadcasts_status;
DROP TABLE IF EXISTS broadcasts;
-- +goose StatementEnd
