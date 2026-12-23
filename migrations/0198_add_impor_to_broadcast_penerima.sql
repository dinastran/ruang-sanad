-- +goose NO TRANSACTION
-- +goose Up
-- broadcast_penerima.jenis menerima 'impor' (kontak dari daftar hasil impor).
-- SQLite tidak bisa mengubah CHECK, jadi tabel dibuat ulang; id dan urutan id
-- dipertahankan karena id dipakai di kunci kirim GOWA.
PRAGMA foreign_keys = OFF;
BEGIN IMMEDIATE;

CREATE TEMP TABLE broadcast_penerima_seq AS
SELECT seq FROM sqlite_sequence WHERE name = 'broadcast_penerima';

CREATE TABLE broadcast_penerima_baru (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    broadcast_id INTEGER NOT NULL REFERENCES broadcasts(id) ON DELETE CASCADE,
    phone TEXT NOT NULL,
    nama TEXT NOT NULL DEFAULT '',
    program TEXT NOT NULL DEFAULT '',
    jenis TEXT NOT NULL CHECK (jenis IN ('lead', 'santri', 'peserta', 'impor')),
    lead_id INTEGER REFERENCES leads(id) ON DELETE SET NULL,
    santri_id INTEGER REFERENCES santri(id) ON DELETE SET NULL,
    order_id INTEGER REFERENCES product_orders(id) ON DELETE SET NULL,
    urutan INTEGER NOT NULL DEFAULT 0,
    varian_ke INTEGER NOT NULL DEFAULT 1,
    isi TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'antre'
        CHECK (status IN ('antre', 'mengirim', 'terkirim', 'gagal', 'tidak_pasti', 'dilewati', 'dibatalkan')),
    percobaan INTEGER NOT NULL DEFAULT 0,
    kunci TEXT NOT NULL DEFAULT '',
    request_id TEXT NOT NULL DEFAULT '',
    wa_message_id TEXT NOT NULL DEFAULT '',
    alasan TEXT NOT NULL DEFAULT '',
    jeda_detik INTEGER NOT NULL DEFAULT 0,
    dicoba_at DATETIME,
    terkirim_at DATETIME,
    dibalas_at DATETIME,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    siap_at DATETIME,
    tahap_awal TEXT NOT NULL DEFAULT '',
    status_awal TEXT NOT NULL DEFAULT '',
    UNIQUE (broadcast_id, phone)
);

INSERT INTO broadcast_penerima_baru (
    id, broadcast_id, phone, nama, program, jenis, lead_id, santri_id, order_id,
    urutan, varian_ke, isi, status, percobaan, kunci, request_id, wa_message_id,
    alasan, jeda_detik, dicoba_at, terkirim_at, dibalas_at, updated_at, siap_at,
    tahap_awal, status_awal
)
SELECT
    id, broadcast_id, phone, nama, program, jenis, lead_id, santri_id, order_id,
    urutan, varian_ke, isi, status, percobaan, kunci, request_id, wa_message_id,
    alasan, jeda_detik, dicoba_at, terkirim_at, dibalas_at, updated_at, siap_at,
    tahap_awal, status_awal
FROM broadcast_penerima;

DROP TABLE broadcast_penerima;
ALTER TABLE broadcast_penerima_baru RENAME TO broadcast_penerima;
CREATE INDEX idx_broadcast_penerima_antre ON broadcast_penerima(broadcast_id, status, urutan);
CREATE INDEX idx_broadcast_penerima_phone ON broadcast_penerima(phone, terkirim_at);
CREATE INDEX idx_broadcast_penerima_dicoba ON broadcast_penerima(dicoba_at);

UPDATE sqlite_sequence
SET seq = MAX(seq, (SELECT seq FROM broadcast_penerima_seq))
WHERE name = 'broadcast_penerima' AND EXISTS (SELECT 1 FROM broadcast_penerima_seq);
INSERT INTO sqlite_sequence (name, seq)
SELECT 'broadcast_penerima', seq FROM broadcast_penerima_seq
WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'broadcast_penerima');
DROP TABLE broadcast_penerima_seq;

COMMIT;
PRAGMA foreign_keys = ON;

-- +goose Down
-- Penerima impor dicatat sebagai 'lead' tanpa lead_id supaya riwayat kirimnya tetap ada.
PRAGMA foreign_keys = OFF;
BEGIN IMMEDIATE;

CREATE TEMP TABLE broadcast_penerima_seq AS
SELECT seq FROM sqlite_sequence WHERE name = 'broadcast_penerima';

CREATE TABLE broadcast_penerima_lama (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    broadcast_id INTEGER NOT NULL REFERENCES broadcasts(id) ON DELETE CASCADE,
    phone TEXT NOT NULL,
    nama TEXT NOT NULL DEFAULT '',
    program TEXT NOT NULL DEFAULT '',
    jenis TEXT NOT NULL CHECK (jenis IN ('lead', 'santri', 'peserta')),
    lead_id INTEGER REFERENCES leads(id) ON DELETE SET NULL,
    santri_id INTEGER REFERENCES santri(id) ON DELETE SET NULL,
    order_id INTEGER REFERENCES product_orders(id) ON DELETE SET NULL,
    urutan INTEGER NOT NULL DEFAULT 0,
    varian_ke INTEGER NOT NULL DEFAULT 1,
    isi TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'antre'
        CHECK (status IN ('antre', 'mengirim', 'terkirim', 'gagal', 'tidak_pasti', 'dilewati', 'dibatalkan')),
    percobaan INTEGER NOT NULL DEFAULT 0,
    kunci TEXT NOT NULL DEFAULT '',
    request_id TEXT NOT NULL DEFAULT '',
    wa_message_id TEXT NOT NULL DEFAULT '',
    alasan TEXT NOT NULL DEFAULT '',
    jeda_detik INTEGER NOT NULL DEFAULT 0,
    dicoba_at DATETIME,
    terkirim_at DATETIME,
    dibalas_at DATETIME,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    siap_at DATETIME,
    tahap_awal TEXT NOT NULL DEFAULT '',
    status_awal TEXT NOT NULL DEFAULT '',
    UNIQUE (broadcast_id, phone)
);

INSERT INTO broadcast_penerima_lama (
    id, broadcast_id, phone, nama, program, jenis, lead_id, santri_id, order_id,
    urutan, varian_ke, isi, status, percobaan, kunci, request_id, wa_message_id,
    alasan, jeda_detik, dicoba_at, terkirim_at, dibalas_at, updated_at, siap_at,
    tahap_awal, status_awal
)
SELECT
    id, broadcast_id, phone, nama, program, CASE jenis WHEN 'impor' THEN 'lead' ELSE jenis END, lead_id, santri_id, order_id,
    urutan, varian_ke, isi, status, percobaan, kunci, request_id, wa_message_id,
    alasan, jeda_detik, dicoba_at, terkirim_at, dibalas_at, updated_at, siap_at,
    tahap_awal, status_awal
FROM broadcast_penerima;

DROP TABLE broadcast_penerima;
ALTER TABLE broadcast_penerima_lama RENAME TO broadcast_penerima;
CREATE INDEX idx_broadcast_penerima_antre ON broadcast_penerima(broadcast_id, status, urutan);
CREATE INDEX idx_broadcast_penerima_phone ON broadcast_penerima(phone, terkirim_at);
CREATE INDEX idx_broadcast_penerima_dicoba ON broadcast_penerima(dicoba_at);

UPDATE sqlite_sequence
SET seq = MAX(seq, (SELECT seq FROM broadcast_penerima_seq))
WHERE name = 'broadcast_penerima' AND EXISTS (SELECT 1 FROM broadcast_penerima_seq);
INSERT INTO sqlite_sequence (name, seq)
SELECT 'broadcast_penerima', seq FROM broadcast_penerima_seq
WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'broadcast_penerima');
DROP TABLE broadcast_penerima_seq;

COMMIT;
PRAGMA foreign_keys = ON;
