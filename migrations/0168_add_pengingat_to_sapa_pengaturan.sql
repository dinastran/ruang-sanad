-- +goose Up
-- +goose StatementBegin
-- Pengingat pertemuan lewat nomor Admin Kelas. mode: mati | pilot (hanya
-- kelas pengingat_pilot = 1) | semua. Dikirim pengingat_jam_sebelum jam
-- sebelum kelas dan paling lambat pengingat_batas_jam jam sebelum kelas.
ALTER TABLE sapa_pengaturan ADD COLUMN pengingat_mode TEXT NOT NULL DEFAULT 'mati' CHECK (pengingat_mode IN ('mati', 'pilot', 'semua'));
ALTER TABLE sapa_pengaturan ADD COLUMN pengingat_jam_sebelum INTEGER NOT NULL DEFAULT 4;
ALTER TABLE sapa_pengaturan ADD COLUMN pengingat_batas_jam INTEGER NOT NULL DEFAULT 1;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE sapa_pengaturan DROP COLUMN pengingat_batas_jam;
ALTER TABLE sapa_pengaturan DROP COLUMN pengingat_jam_sebelum;
ALTER TABLE sapa_pengaturan DROP COLUMN pengingat_mode;
-- +goose StatementEnd
