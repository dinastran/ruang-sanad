-- +goose Up
-- +goose StatementBegin
-- Catatan baris yang berubah, untuk /api/v1/perubahan dan webhook. Hanya
-- catatan terakhir per baris yang disimpan. Isinya ditulis pemicu database
-- api_ubah_* yang dipasang aplikasi saat menyala (queries.PasangPemicuAPI),
-- bukan oleh migrasi, supaya tabel yang dibangun ulang ikut tercatat lagi.
-- aksi: dibuat | diubah | dihapus. dibuat_id: id catatan saat baris dibuat.
CREATE TABLE IF NOT EXISTS api_perubahan (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    sumber TEXT NOT NULL,
    baris TEXT NOT NULL,
    aksi TEXT NOT NULL,
    dibuat_id INTEGER,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_api_perubahan_baris ON api_perubahan(sumber, baris);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Tabel sengaja tidak dihapus. Pemicu api_ubah_* menulis ke sini; tanpa tabel
-- ini setiap penyimpanan data di dashboard gagal.
SELECT 1;
-- +goose StatementEnd
