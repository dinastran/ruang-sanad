-- +goose Up
-- +goose StatementBegin
-- Template pengingat pertemuan yang disetujui Admin Kelas. Variabel:
-- {panggilan} {nama} {kelas} {guru} {hari} {tanggal} {jam} {kapan}
-- {link_zoom} {pengirim}. Template aktif dipakai bergiliran per santri.
CREATE TABLE IF NOT EXISTS pengingat_template (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    nama TEXT NOT NULL,
    isi TEXT NOT NULL,
    is_aktif INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO pengingat_template (nama, isi) VALUES
('Pengingat standar', 'Assalamu''alaikum {panggilan} 😊
Pengingat kelas {kelas} {kapan}, {hari} {tanggal} pukul {jam} WIB bersama {guru}.
Link Zoom: {link_zoom}
Kalau berhalangan hadir, cukup balas pesan ini ya. Barakallahu fiikum 🙏🏻
— {pengirim}'),
('Pengingat singkat', '{panggilan}, jangan lupa kelas {kelas} {kapan} pukul {jam} WIB ya 😊
Zoom: {link_zoom}
Bila izin, balas pesan ini. — {pengirim}'),
('Pengingat semangat', 'Assalamu''alaikum {panggilan}, semoga sehat selalu. Sampai jumpa di kelas {kelas} bersama {guru}, {kapan} {hari} {tanggal} pukul {jam} WIB.
{link_zoom}
Kabari kami bila tidak bisa hadir ya 🙏🏻 — {pengirim}');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS pengingat_template;
-- +goose StatementEnd
