-- +goose Up
-- +goose StatementBegin
-- Nomor yang tidak dikirimi broadcast lagi: membalas STOP (sumber 'balasan')
-- atau ditambahkan manual oleh CS/Super Admin (sumber 'manual').
CREATE TABLE IF NOT EXISTS broadcast_optout (
    phone TEXT PRIMARY KEY,
    sumber TEXT NOT NULL DEFAULT 'manual' CHECK (sumber IN ('balasan', 'manual')),
    alasan TEXT NOT NULL DEFAULT '',
    dicatat_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS broadcast_optout;
-- +goose StatementEnd
