-- +goose Up
-- +goose StatementBegin
-- Izin baca kontak yang dipilih di halaman izin OAuth, dibawa ke koneksi
-- (ai_tokens.can_read_contact) saat kode ditukar.
ALTER TABLE oauth_authorization_codes ADD COLUMN can_read_contact INTEGER NOT NULL DEFAULT 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE oauth_authorization_codes DROP COLUMN can_read_contact;
-- +goose StatementEnd
