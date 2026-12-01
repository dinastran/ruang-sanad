-- +goose Up
-- +goose StatementBegin
-- Status analisis per percakapan: diminta Admin (analisis sekarang, tanpa
-- menunggu 24 jam) dan kegagalan terakhir (untuk jeda sebelum coba lagi).
ALTER TABLE sapa_percakapan ADD COLUMN analisis_diminta INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sapa_percakapan ADD COLUMN analisis_gagal_at DATETIME;
ALTER TABLE sapa_percakapan ADD COLUMN analisis_error TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE sapa_percakapan DROP COLUMN analisis_error;
ALTER TABLE sapa_percakapan DROP COLUMN analisis_gagal_at;
ALTER TABLE sapa_percakapan DROP COLUMN analisis_diminta;
-- +goose StatementEnd
