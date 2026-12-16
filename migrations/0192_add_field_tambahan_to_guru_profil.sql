-- +goose Up
-- Field tambahan bebas per guru (mis. Prestasi, Pendidikan non formal):
-- JSON array [{"label": "...", "isi": "..."}], urutan sesuai tampilan.
ALTER TABLE guru_profil ADD COLUMN field_tambahan TEXT NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE guru_profil DROP COLUMN field_tambahan;
