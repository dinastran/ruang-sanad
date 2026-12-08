-- +goose Up
-- Dokumen pendukung guru (ijazah, sertifikat sanad, CV). File disimpan di
-- folder privat (bukan /storage publik) dan hanya diunduh lewat route yang
-- memeriksa hak akses.
CREATE TABLE guru_dokumen (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    guru_id INTEGER NOT NULL REFERENCES guru(id) ON DELETE CASCADE,
    jenis TEXT NOT NULL,
    nama_file TEXT NOT NULL,
    path TEXT NOT NULL,
    mime TEXT NOT NULL,
    ukuran INTEGER NOT NULL,
    keterangan TEXT NOT NULL DEFAULT '',
    uploaded_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%d %H:%M:%S', 'now'))
);

CREATE INDEX idx_guru_dokumen_guru ON guru_dokumen(guru_id);

-- +goose Down
DROP INDEX IF EXISTS idx_guru_dokumen_guru;
DROP TABLE IF EXISTS guru_dokumen;
