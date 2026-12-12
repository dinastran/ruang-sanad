-- +goose Up
-- +goose StatementBegin
-- Broadcast lewat MCP (AI) dan follow-up berjenjang.
-- broadcast_rangkaian: satu rangkaian follow-up (beberapa broadcast berurutan
-- ke audiens yang sama). berhenti_* = syarat berhenti per penerima.
CREATE TABLE IF NOT EXISTS broadcast_rangkaian (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    judul TEXT NOT NULL,
    berhenti_dibalas INTEGER NOT NULL DEFAULT 1 CHECK (berhenti_dibalas IN (0, 1)),
    berhenti_pindah_tahap INTEGER NOT NULL DEFAULT 1 CHECK (berhenti_pindah_tahap IN (0, 1)),
    berhenti_closing INTEGER NOT NULL DEFAULT 1 CHECK (berhenti_closing IN (0, 1)),
    dibuat_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    ai_token_id INTEGER REFERENCES ai_tokens(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- ai_token_id: dibuat lewat MCP dengan token ini. persetujuan: '' (dibuat
-- manusia / sudah disetujui), 'menunggu' (diajukan AI, menunggu klik Setujui),
-- 'ditolak'. Broadcast buatan AI tetap berstatus 'draf' sampai manusia
-- menyetujui (= menjadwalkan).
ALTER TABLE broadcasts ADD COLUMN ai_token_id INTEGER REFERENCES ai_tokens(id) ON DELETE SET NULL;
ALTER TABLE broadcasts ADD COLUMN persetujuan TEXT NOT NULL DEFAULT '' CHECK (persetujuan IN ('', 'menunggu', 'ditolak'));
ALTER TABLE broadcasts ADD COLUMN diajukan_at DATETIME;
ALTER TABLE broadcasts ADD COLUMN disetujui_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE broadcasts ADD COLUMN disetujui_at DATETIME;
ALTER TABLE broadcasts ADD COLUMN ditolak_alasan TEXT NOT NULL DEFAULT '';
-- rangkaian_id/langkah_ke: posisi dalam rangkaian follow-up. jeda_hari: hari
-- setelah langkah sebelumnya terkirim ke orang yang sama (langkah 1 = 0).
ALTER TABLE broadcasts ADD COLUMN rangkaian_id INTEGER REFERENCES broadcast_rangkaian(id) ON DELETE SET NULL;
ALTER TABLE broadcasts ADD COLUMN langkah_ke INTEGER NOT NULL DEFAULT 0;
ALTER TABLE broadcasts ADD COLUMN jeda_hari INTEGER NOT NULL DEFAULT 0 CHECK (jeda_hari BETWEEN 0 AND 60);

CREATE INDEX IF NOT EXISTS idx_broadcasts_rangkaian ON broadcasts(rangkaian_id, langkah_ke);
CREATE INDEX IF NOT EXISTS idx_broadcasts_persetujuan ON broadcasts(persetujuan, status);

-- Penerima langkah ke-2 dst: siap_at = boleh dikirim sejak (NULL = langsung).
-- tahap_awal/status_awal = tahap & status lead saat rangkaian dijadwalkan,
-- dipakai untuk syarat berhenti "pindah tahap".
ALTER TABLE broadcast_penerima ADD COLUMN siap_at DATETIME;
ALTER TABLE broadcast_penerima ADD COLUMN tahap_awal TEXT NOT NULL DEFAULT '';
ALTER TABLE broadcast_penerima ADD COLUMN status_awal TEXT NOT NULL DEFAULT '';

-- Nomor tes per pengguna: diisi saat pengguna kirim tes dari dashboard.
-- Kirim tes lewat MCP hanya ke nomor ini (nomor milik pemilik token).
CREATE TABLE IF NOT EXISTS broadcast_nomor_tes (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    phone TEXT NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS broadcast_nomor_tes;
DROP INDEX IF EXISTS idx_broadcasts_persetujuan;
DROP INDEX IF EXISTS idx_broadcasts_rangkaian;
ALTER TABLE broadcast_penerima DROP COLUMN status_awal;
ALTER TABLE broadcast_penerima DROP COLUMN tahap_awal;
ALTER TABLE broadcast_penerima DROP COLUMN siap_at;
ALTER TABLE broadcasts DROP COLUMN jeda_hari;
ALTER TABLE broadcasts DROP COLUMN langkah_ke;
ALTER TABLE broadcasts DROP COLUMN rangkaian_id;
ALTER TABLE broadcasts DROP COLUMN ditolak_alasan;
ALTER TABLE broadcasts DROP COLUMN disetujui_at;
ALTER TABLE broadcasts DROP COLUMN disetujui_oleh;
ALTER TABLE broadcasts DROP COLUMN diajukan_at;
ALTER TABLE broadcasts DROP COLUMN persetujuan;
ALTER TABLE broadcasts DROP COLUMN ai_token_id;
DROP TABLE IF EXISTS broadcast_rangkaian;
-- +goose StatementEnd
