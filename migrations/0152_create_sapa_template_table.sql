-- +goose Up
-- +goose StatementBegin
-- Template sapaan per tema. Variabel: {nama}, {panggilan}, {kelas}, {guru},
-- {jadwal}, {lama_belajar}, {pengirim}. Satu template aktif dipilih acak per
-- santri agar pesan tidak identik.
CREATE TABLE IF NOT EXISTS sapa_template (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    tema TEXT NOT NULL CHECK (tema IN ('santri_baru', 'perhatian', 'momen', 'rutin')),
    nama TEXT NOT NULL,
    isi TEXT NOT NULL,
    is_aktif INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_sapa_template_tema ON sapa_template(tema, is_aktif);

INSERT INTO sapa_template (tema, nama, isi) VALUES
('santri_baru', 'Sambutan santri baru', 'Assalamu''alaikum {panggilan} 😊

Saya {pengirim}. Terima kasih sudah bergabung belajar di Ruang Sanad. Bagaimana pengalaman {lama_belajar} pertama belajar bersama {guru}, Kak?

Kalau ada yang membingungkan soal jadwal, Zoom, atau materi, cukup balas pesan ini ya 🙏🏻'),
('santri_baru', 'Cek kenyamanan awal', 'Assalamu''alaikum {panggilan} 🌙

Saya {pengirim}. Izin menyapa, Kak. Bagaimana kabarnya dan apakah jadwal kelas {jadwal} sudah terasa nyaman diikuti?

Kami senang sekali kalau Kakak mau berbagi kesan atau kendala di awal belajar 😊'),
('perhatian', 'Menanyakan kabar', 'Assalamu''alaikum {panggilan} 🙏🏻

Saya {pengirim}. Kami ingin menanyakan kabar Kakak. Semoga sehat dan dimudahkan urusannya.

Kalau ada kendala untuk mengikuti kelas belakangan ini, misalnya jadwal atau kesibukan, boleh cerita ya Kak. Insya Allah kami bantu carikan jalan keluarnya.'),
('perhatian', 'Menawarkan bantuan', 'Assalamu''alaikum {panggilan} 😊

Saya {pengirim}. Izin menyapa, Kak. Apakah ada yang bisa kami bantu supaya belajar di kelas {guru} tetap nyaman?

Balas saja pesan ini kapan pun Kakak sempat 🙏🏻'),
('momen', 'Momen belajar', 'Assalamu''alaikum {panggilan} ✨

Saya {pengirim}. Tidak terasa sudah {lama_belajar} Kakak belajar di Ruang Sanad. Barakallahu fiik atas istiqamahnya 🤲🏻

Bagaimana perkembangan bacaan Kakak sejauh ini? Kami senang mendengar cerita atau masukan Kakak.'),
('rutin', 'Sapa rutin', 'Assalamu''alaikum {panggilan} 😊

Saya {pengirim}. Izin menyapa, Kak. Bagaimana kabarnya dan bagaimana belajar di kelas bersama {guru} akhir-akhir ini?

Kalau ada masukan untuk Ruang Sanad, kami senang sekali mendengarnya 🙏🏻'),
('rutin', 'Minta masukan', 'Assalamu''alaikum {panggilan} 🌿

Saya {pengirim}. Semoga Kakak sehat selalu. Kami sedang mengumpulkan masukan santri: apa yang paling Kakak sukai dari kelas sejauh ini, dan apa yang perlu kami perbaiki?

Jawaban singkat pun sangat berarti, Kak 😊');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS sapa_template;
-- +goose StatementEnd
