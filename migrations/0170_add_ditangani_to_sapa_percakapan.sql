-- +goose Up
-- +goose StatementBegin
-- Penanda "sedang ditangani" di Todo Admin Kelas, berlaku 15 menit, agar
-- dua Admin tidak membalas santri yang sama.
ALTER TABLE sapa_percakapan ADD COLUMN ditangani_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE sapa_percakapan ADD COLUMN ditangani_sampai DATETIME;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE sapa_percakapan DROP COLUMN ditangani_sampai;
ALTER TABLE sapa_percakapan DROP COLUMN ditangani_oleh;
-- +goose StatementEnd
