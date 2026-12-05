-- +goose Up
-- +goose StatementBegin
-- Usulan izin dari balasan santri atas pengingat kelas. Admin Kelas
-- mengonfirmasi (izin/sakit) atau menolak; absensi baru terisi setelah itu.
-- status: usulan | dikonfirmasi | ditolak. diterapkan: hasil penerapan ke
-- absensi bila pertemuan sudah ditutup saat dikonfirmasi.
CREATE TABLE IF NOT EXISTS izin_usulan (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    jadwal_pertemuan_id INTEGER NOT NULL REFERENCES jadwal_pertemuan(id) ON DELETE CASCADE,
    santri_id INTEGER NOT NULL REFERENCES santri(id) ON DELETE CASCADE,
    status_usulan TEXT NOT NULL CHECK (status_usulan IN ('izin', 'sakit')),
    pesan_id INTEGER,
    kutipan TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'usulan' CHECK (status IN ('usulan', 'dikonfirmasi', 'ditolak')),
    diterapkan TEXT NOT NULL DEFAULT '',
    diputuskan_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    diputuskan_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (jadwal_pertemuan_id, santri_id)
);
CREATE INDEX IF NOT EXISTS idx_izin_usulan_status ON izin_usulan(status, created_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS izin_usulan;
-- +goose StatementEnd
