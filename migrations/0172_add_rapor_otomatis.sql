-- +goose Up
-- +goose StatementBegin
-- Rapor bulanan otomatis dari nomor Admin Kelas (fase 4 PRD riayah).
ALTER TABLE sapa_pengaturan ADD COLUMN rapor_mode TEXT NOT NULL DEFAULT 'mati';
ALTER TABLE sapa_pengaturan ADD COLUMN uji_rapor INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sapa_pengaturan ADD COLUMN kuota_rapor_harian INTEGER NOT NULL DEFAULT 100;
ALTER TABLE santri ADD COLUMN rapor_opt_out INTEGER NOT NULL DEFAULT 0;

-- Template rapor yang disetujui Admin Kelas. Variabel: {panggilan} {nama}
-- {kelas} {guru} {periode} {hadir} {telat} {izin} {sakit} {alpa} {total}
-- {persen_hadir} {materi} {pengirim}.
CREATE TABLE IF NOT EXISTS rapor_template (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    nama TEXT NOT NULL,
    isi TEXT NOT NULL,
    is_aktif INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO rapor_template (nama, isi) VALUES
('Rapor standar', 'Assalamu''alaikum {panggilan} 😊
Berikut rapor belajar {nama} di kelas {kelas} bulan {periode}:
• Pertemuan: {total}
• Hadir: {hadir}, telat: {telat}, izin: {izin}, sakit: {sakit}, alpa: {alpa}
• Kehadiran: {persen_hadir}
• Materi: {materi}
Jazakumullahu khairan atas semangatnya. Bila ada pertanyaan, balas pesan ini ya 🙏🏻
— {pengirim}');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS rapor_template;
ALTER TABLE santri DROP COLUMN rapor_opt_out;
ALTER TABLE sapa_pengaturan DROP COLUMN kuota_rapor_harian;
ALTER TABLE sapa_pengaturan DROP COLUMN uji_rapor;
ALTER TABLE sapa_pengaturan DROP COLUMN rapor_mode;
-- +goose StatementEnd
