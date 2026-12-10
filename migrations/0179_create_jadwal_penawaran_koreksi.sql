-- +goose Up
-- +goose StatementBegin
-- Koreksi kursi terisi jadwal penawaran oleh manusia (+/- per gender), mis.
-- santri closing dari nomor WA CS lain yang tidak lewat lead CRM. Tidak pernah
-- diubah/dihapus: membatalkan = koreksi lawan, agar riwayat utuh. Koreksi
-- berlaku sejak dibuat sampai "Mulai periode baru" (jadwal manual) atau 30
-- hari (jadwal kelas berjalan, karena santri yang masuk kelas sudah terhitung
-- dari isi kelas).
CREATE TABLE IF NOT EXISTS jadwal_penawaran_koreksi (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    jadwal_id INTEGER NOT NULL REFERENCES jadwal_penawaran(id) ON DELETE CASCADE,
    gender TEXT NOT NULL CHECK (gender IN ('L', 'P')),
    delta INTEGER NOT NULL CHECK (delta != 0),
    catatan TEXT NOT NULL,
    created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_jadwal_penawaran_koreksi_jadwal ON jadwal_penawaran_koreksi(jadwal_id, created_at);
-- +goose StatementEnd

-- +goose StatementBegin
-- Jadwal penawaran yang dipilih santri yang diinput manual (Form Tambah
-- Santri), agar kursinya terhitung seperti lead terverifikasi.
CREATE TABLE IF NOT EXISTS santri_jadwal_penawaran (
    santri_id INTEGER PRIMARY KEY REFERENCES santri(id) ON DELETE CASCADE,
    jadwal_kode TEXT NOT NULL,
    created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_santri_jadwal_penawaran_kode ON santri_jadwal_penawaran(jadwal_kode);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS santri_jadwal_penawaran;
DROP TABLE IF EXISTS jadwal_penawaran_koreksi;
-- +goose StatementEnd
