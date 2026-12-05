-- +goose Up
-- +goose StatementBegin
-- Pengaturan mesin kirim bersama nomor Admin Kelas (sapa, balasan,
-- pengingat): saklar darurat, kuota per jam/hari, mode uji per jenis, dan
-- tanggal kedaluwarsa API key GOWA (key berlaku 90 hari).
ALTER TABLE sapa_pengaturan ADD COLUMN kirim_aktif INTEGER NOT NULL DEFAULT 1;
ALTER TABLE sapa_pengaturan ADD COLUMN kuota_per_jam INTEGER NOT NULL DEFAULT 120;
ALTER TABLE sapa_pengaturan ADD COLUMN kuota_harian_total INTEGER NOT NULL DEFAULT 400;
ALTER TABLE sapa_pengaturan ADD COLUMN kuota_harian_keras INTEGER NOT NULL DEFAULT 500;
ALTER TABLE sapa_pengaturan ADD COLUMN uji_sapa INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sapa_pengaturan ADD COLUMN uji_pengingat INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sapa_pengaturan ADD COLUMN api_key_kedaluwarsa TEXT NOT NULL DEFAULT '';
-- Perilaku lama: no_uji terisi = semua sapaan ke nomor uji.
UPDATE sapa_pengaturan SET uji_sapa = CASE WHEN no_uji <> '' THEN 1 ELSE 0 END;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE sapa_pengaturan DROP COLUMN api_key_kedaluwarsa;
ALTER TABLE sapa_pengaturan DROP COLUMN uji_pengingat;
ALTER TABLE sapa_pengaturan DROP COLUMN uji_sapa;
ALTER TABLE sapa_pengaturan DROP COLUMN kuota_harian_keras;
ALTER TABLE sapa_pengaturan DROP COLUMN kuota_harian_total;
ALTER TABLE sapa_pengaturan DROP COLUMN kuota_per_jam;
ALTER TABLE sapa_pengaturan DROP COLUMN kirim_aktif;
-- +goose StatementEnd
