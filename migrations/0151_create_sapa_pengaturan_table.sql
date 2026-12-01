-- +goose Up
-- +goose StatementBegin
-- Pengaturan Sapa Mahasantri: sapaan otomatis Admin Kelas lewat GOWA. Satu
-- baris (id = 1). aktif = 0 sampai Admin menyalakannya; no_uji diisi = semua
-- pesan dikirim ke nomor itu (uji coba), tidak ke santri.
CREATE TABLE IF NOT EXISTS sapa_pengaturan (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    aktif INTEGER NOT NULL DEFAULT 0,
    kuota_harian INTEGER NOT NULL DEFAULT 10,
    jam_mulai TEXT NOT NULL DEFAULT '09:00',
    jam_selesai TEXT NOT NULL DEFAULT '20:00',
    jeda_min_detik INTEGER NOT NULL DEFAULT 180,
    jeda_max_detik INTEGER NOT NULL DEFAULT 600,
    -- Santri yang sudah dikontak (riayah_kontak) dalam N hari dilewati.
    lewati_hari INTEGER NOT NULL DEFAULT 14,
    nama_pengirim TEXT NOT NULL DEFAULT 'Admin Kelas Ruang Sanad',
    no_uji TEXT NOT NULL DEFAULT '',
    updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT OR IGNORE INTO sapa_pengaturan (id) VALUES (1);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS sapa_pengaturan;
-- +goose StatementEnd
