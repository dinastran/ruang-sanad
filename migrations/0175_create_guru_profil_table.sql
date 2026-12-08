-- +goose Up
-- Profil lengkap guru (isian Google Form "Kelengkapan Profil Guru Tahsin").
-- Satu baris per guru; kolom inti (nama, no_wa, email, foto) tetap di tabel guru.
CREATE TABLE guru_profil (
    guru_id INTEGER PRIMARY KEY REFERENCES guru(id) ON DELETE CASCADE,
    tempat_lahir TEXT NOT NULL DEFAULT '',
    tanggal_lahir TEXT NOT NULL DEFAULT '',
    status_nikah TEXT NOT NULL DEFAULT '',
    domisili TEXT NOT NULL DEFAULT '',
    ringkasan TEXT NOT NULL DEFAULT '',
    pengalaman_mengajar TEXT NOT NULL DEFAULT '',
    riwayat_pendidikan TEXT NOT NULL DEFAULT '',
    sanad TEXT NOT NULL DEFAULT '',
    hafalan_juz REAL,
    bahasa TEXT NOT NULL DEFAULT '[]',
    sumber TEXT NOT NULL DEFAULT 'manual',
    updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%d %H:%M:%S', 'now'))
);

-- +goose Down
DROP TABLE IF EXISTS guru_profil;
