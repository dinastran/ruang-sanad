-- +goose NO TRANSACTION
-- +goose Up
-- Sesi program pendek dipisah per batch produk (produk_batch). Nomor sesi
-- kini unik per batch, jadi tabel dibangun ulang. produk_batch_id 0 = tanpa
-- batch (produk program yang tidak memakai batch).
-- Sesi lama ditempatkan ke batch peserta yang paling banyak mengisi absensi
-- sesi itu; bila belum ada absensi, ke batch terakhir yang tanggal mulainya
-- <= tanggal sesi. Nomor sesi lalu diurutkan ulang per batch menurut tanggal.
-- Token link absensi tidak berubah.
PRAGMA foreign_keys = OFF;
BEGIN IMMEDIATE;

CREATE TEMP TABLE program_sesi_sequence_backup AS
SELECT seq FROM sqlite_sequence WHERE name = 'program_sesi';

CREATE TABLE program_sesi_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    program_id INTEGER NOT NULL REFERENCES lead_programs(id) ON DELETE CASCADE,
    produk_batch_id INTEGER NOT NULL DEFAULT 0,
    ke INTEGER NOT NULL,
    judul TEXT NOT NULL DEFAULT '',
    tanggal TEXT NOT NULL,
    jam_mulai TEXT NOT NULL DEFAULT '',
    token TEXT NOT NULL UNIQUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (program_id, produk_batch_id, ke)
);

WITH tebak AS (
    SELECT s.id, COALESCE(
        (SELECT i.produk_batch_id FROM program_kehadiran k
           JOIN product_order_items i ON i.order_id = k.order_id
          WHERE k.sesi_id = s.id AND i.produk_id = p.produk_id AND i.produk_batch_id IS NOT NULL
          GROUP BY i.produk_batch_id ORDER BY COUNT(*) DESC, i.produk_batch_id DESC LIMIT 1),
        (SELECT b.id FROM produk_batch b
          WHERE b.produk_id = p.produk_id AND b.tanggal_mulai IS NOT NULL
            AND strftime('%Y-%m-%d', b.tanggal_mulai) <= s.tanggal
          ORDER BY strftime('%Y-%m-%d', b.tanggal_mulai) DESC, b.id DESC LIMIT 1),
        (SELECT b.id FROM produk_batch b WHERE b.produk_id = p.produk_id
          ORDER BY COALESCE(strftime('%Y-%m-%d', b.tanggal_mulai), '9999-12-31'), b.id LIMIT 1),
        0) AS batch_id
    FROM program_sesi s JOIN lead_programs p ON p.id = s.program_id
)
INSERT INTO program_sesi_new (id, program_id, produk_batch_id, ke, judul, tanggal, jam_mulai, token, created_at)
SELECT s.id, s.program_id, t.batch_id,
       ROW_NUMBER() OVER (PARTITION BY s.program_id, t.batch_id ORDER BY s.tanggal, s.jam_mulai, s.ke, s.id),
       s.judul, s.tanggal, s.jam_mulai, s.token, s.created_at
FROM program_sesi s JOIN tebak t ON t.id = s.id;

DROP TABLE program_sesi;
ALTER TABLE program_sesi_new RENAME TO program_sesi;

UPDATE sqlite_sequence
SET seq = MAX(seq, (SELECT seq FROM program_sesi_sequence_backup))
WHERE name = 'program_sesi';
INSERT INTO sqlite_sequence (name, seq)
SELECT 'program_sesi', seq FROM program_sesi_sequence_backup
WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'program_sesi');
DROP TABLE program_sesi_sequence_backup;

COMMIT;
PRAGMA foreign_keys = ON;

-- +goose Down
-- Nomor sesi dikembalikan unik per program (diurutkan menurut tanggal).
PRAGMA foreign_keys = OFF;
BEGIN IMMEDIATE;

CREATE TEMP TABLE program_sesi_sequence_backup AS
SELECT seq FROM sqlite_sequence WHERE name = 'program_sesi';

CREATE TABLE program_sesi_old (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    program_id INTEGER NOT NULL REFERENCES lead_programs(id) ON DELETE CASCADE,
    ke INTEGER NOT NULL,
    judul TEXT NOT NULL DEFAULT '',
    tanggal TEXT NOT NULL,
    jam_mulai TEXT NOT NULL DEFAULT '',
    token TEXT NOT NULL UNIQUE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (program_id, ke)
);

INSERT INTO program_sesi_old (id, program_id, ke, judul, tanggal, jam_mulai, token, created_at)
SELECT id, program_id,
       ROW_NUMBER() OVER (PARTITION BY program_id ORDER BY tanggal, jam_mulai, produk_batch_id, ke, id),
       judul, tanggal, jam_mulai, token, created_at
FROM program_sesi;

DROP TABLE program_sesi;
ALTER TABLE program_sesi_old RENAME TO program_sesi;

UPDATE sqlite_sequence
SET seq = MAX(seq, (SELECT seq FROM program_sesi_sequence_backup))
WHERE name = 'program_sesi';
INSERT INTO sqlite_sequence (name, seq)
SELECT 'program_sesi', seq FROM program_sesi_sequence_backup
WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'program_sesi');
DROP TABLE program_sesi_sequence_backup;

COMMIT;
PRAGMA foreign_keys = ON;
