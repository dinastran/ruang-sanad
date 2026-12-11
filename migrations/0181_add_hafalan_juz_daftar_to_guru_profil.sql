-- +goose Up
-- Hafalan guru dicatat per juz (JSON array angka 1-30), bukan hanya jumlah.
-- Data lama tidak diubah: hafalan_juz yang sudah ada tetap dibaca sebagai
-- jumlah juz yang belum dirinci, karena angka saja tidak menunjukkan juz mana.
-- Bila daftar terisi, hafalan_juz disimpan sama dengan banyaknya juz di daftar.
ALTER TABLE guru_profil ADD COLUMN hafalan_juz_daftar TEXT NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE guru_profil DROP COLUMN hafalan_juz_daftar;
