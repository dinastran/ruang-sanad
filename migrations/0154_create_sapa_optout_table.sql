-- +goose Up
-- +goose StatementBegin
-- Santri yang tidak ingin disapa otomatis. Tidak pernah masuk antrean.
CREATE TABLE IF NOT EXISTS sapa_optout (
    santri_id INTEGER PRIMARY KEY REFERENCES santri(id) ON DELETE CASCADE,
    alasan TEXT NOT NULL DEFAULT '',
    created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS sapa_optout;
-- +goose StatementEnd
