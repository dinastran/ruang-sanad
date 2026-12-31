-- +goose Up
-- +goose StatementBegin
-- Per-guru check of a month's ujroh: whether the guru confirmed that the
-- meeting count is right, and a note (e.g. ujroh still short). Kept apart from
-- ujroh_guru because it is filled in before the month is locked and must
-- survive unlocking. jumlah_pertemuan is the count the guru confirmed, so a
-- later change in the meetings can be flagged.
CREATE TABLE IF NOT EXISTS ujroh_konfirmasi (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    bulan TEXT NOT NULL CHECK (length(bulan) = 7),
    guru_id INTEGER NOT NULL REFERENCES guru(id) ON DELETE CASCADE,
    dikonfirmasi_at DATETIME,
    dikonfirmasi_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    jumlah_pertemuan INTEGER NOT NULL DEFAULT 0,
    catatan TEXT NOT NULL DEFAULT '',
    catatan_oleh INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (bulan, guru_id)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS ujroh_konfirmasi;
-- +goose StatementEnd
