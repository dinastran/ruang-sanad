-- +goose Up
-- +goose StatementBegin
-- sumber: 'manual' bila admin menandai lulus, 'otomatis' bila sistem menandai
-- lulus karena peserta hadir 3 sesi bernomor berurutan dalam batch-nya.
ALTER TABLE program_ijazah ADD COLUMN sumber TEXT NOT NULL DEFAULT 'manual' CHECK (sumber IN ('manual', 'otomatis'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE program_ijazah DROP COLUMN sumber;
-- +goose StatementEnd
