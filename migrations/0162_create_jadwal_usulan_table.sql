-- +goose Up
-- +goose StatementBegin
-- Usulan jadwal kelas baru dari CS AI: waktu yang diminta calon santri
-- tetapi belum ada di jadwal_penawaran yang dibuka. Permintaan dengan hari,
-- jam, level, dan gender yang sama digabung jadi satu usulan. Admin Kelas
-- meninjau: dibuka (menjadi jadwal_penawaran) atau ditolak.
CREATE TABLE IF NOT EXISTS jadwal_usulan (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    -- hari 1=Senin .. 7=Ahad, dipisah koma, sama seperti jadwal_penawaran.
    hari TEXT NOT NULL,
    jam_mulai TEXT NOT NULL,
    -- '' = semua level, '1' atau '2'.
    level TEXT NOT NULL DEFAULT '',
    -- 'L', 'P', atau '' bila gender calon santri belum diketahui.
    gender TEXT NOT NULL DEFAULT '',
    -- usulan, dibuka, ditolak
    status TEXT NOT NULL DEFAULT 'usulan',
    -- Kode jadwal_penawaran yang dibuat saat usulan dibuka.
    jadwal_kode TEXT NOT NULL DEFAULT '',
    catatan_admin TEXT NOT NULL DEFAULT '',
    diputuskan_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    diputuskan_at DATETIME,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

-- Hanya satu usulan terbuka per kombinasi waktu, level, dan gender.
CREATE UNIQUE INDEX IF NOT EXISTS idx_jadwal_usulan_terbuka
    ON jadwal_usulan(hari, jam_mulai, level, gender) WHERE status = 'usulan';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_jadwal_usulan_terbuka;
DROP TABLE IF EXISTS jadwal_usulan;
-- +goose StatementEnd
