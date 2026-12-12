-- +goose Up
-- +goose StatementBegin
-- Pengaturan menu Broadcast WhatsApp (satu baris, id = 1). Jeda acak antar
-- pesan, batas harian per nomor pengirim, dan jam kirim (WIB) berlaku untuk
-- semua broadcast. Diubah Super Admin di halaman Broadcast.
CREATE TABLE IF NOT EXISTS broadcast_pengaturan (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    jeda_min_detik INTEGER NOT NULL DEFAULT 45 CHECK (jeda_min_detik BETWEEN 10 AND 3600),
    jeda_max_detik INTEGER NOT NULL DEFAULT 180 CHECK (jeda_max_detik BETWEEN 10 AND 3600),
    batas_harian INTEGER NOT NULL DEFAULT 150 CHECK (batas_harian BETWEEN 1 AND 1000),
    jam_mulai TEXT NOT NULL DEFAULT '08:00',
    jam_selesai TEXT NOT NULL DEFAULT '20:00',
    teks_stop TEXT NOT NULL DEFAULT 'Balas STOP bila tidak ingin menerima info seperti ini lagi.',
    updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT OR IGNORE INTO broadcast_pengaturan (id) VALUES (1);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS broadcast_pengaturan;
-- +goose StatementEnd
