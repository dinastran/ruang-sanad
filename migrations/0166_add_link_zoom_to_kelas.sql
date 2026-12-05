-- +goose Up
-- +goose StatementBegin
-- Link Zoom per kelas, dikirim di pengingat pertemuan (dibaca saat kirim,
-- jadi perubahan link langsung terpakai). pengingat_pilot: kelas yang ikut
-- uji coba saat pengingat_mode = 'pilot'.
ALTER TABLE kelas ADD COLUMN link_zoom TEXT NOT NULL DEFAULT '';
ALTER TABLE kelas ADD COLUMN pengingat_pilot INTEGER NOT NULL DEFAULT 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE kelas DROP COLUMN pengingat_pilot;
ALTER TABLE kelas DROP COLUMN link_zoom;
-- +goose StatementEnd
