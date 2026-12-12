-- +goose Up
-- +goose StatementBegin
-- Penerima satu broadcast (dibekukan saat dijadwalkan). Satu nomor hanya
-- sekali per broadcast. urutan diacak; isi = teks final setelah {nama} dan
-- {program} diganti. jeda_detik = jeda acak sebelum pesan berikutnya dari
-- nomor pengirim yang sama, diukur dari dicoba_at.
CREATE TABLE IF NOT EXISTS broadcast_penerima (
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
    -- kunci: Idempotency-Key kirim teks; tetap sama saat dicoba ulang
    -- setelah hasil belum pasti, dikosongkan saat kirim ulang yang gagal.
    kunci TEXT NOT NULL DEFAULT '',
    request_id TEXT NOT NULL DEFAULT '',
    wa_message_id TEXT NOT NULL DEFAULT '',
    alasan TEXT NOT NULL DEFAULT '',
    jeda_detik INTEGER NOT NULL DEFAULT 0,
    dicoba_at DATETIME,
    terkirim_at DATETIME,
    dibalas_at DATETIME,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (broadcast_id, phone)
);

CREATE INDEX IF NOT EXISTS idx_broadcast_penerima_antre ON broadcast_penerima(broadcast_id, status, urutan);
CREATE INDEX IF NOT EXISTS idx_broadcast_penerima_phone ON broadcast_penerima(phone, terkirim_at);
CREATE INDEX IF NOT EXISTS idx_broadcast_penerima_dicoba ON broadcast_penerima(dicoba_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_broadcast_penerima_dicoba;
DROP INDEX IF EXISTS idx_broadcast_penerima_phone;
DROP INDEX IF EXISTS idx_broadcast_penerima_antre;
DROP TABLE IF EXISTS broadcast_penerima;
-- +goose StatementEnd
