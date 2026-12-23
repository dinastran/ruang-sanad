-- +goose Up
-- +goose StatementBegin
-- Guru dari mujiz (gurunya guru) di Ijazah Qiroah IWQ: nama Latin dan foto 3x4
-- di samping foto mujiz. Tidak dipakai Ijazah Samai.
ALTER TABLE program_ijazah_guru ADD COLUMN nama_syaikh TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE program_ijazah_guru ADD COLUMN foto_syaikh_path TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE program_ijazah_guru DROP COLUMN foto_syaikh_path;
-- +goose StatementEnd
-- +goose StatementBegin
ALTER TABLE program_ijazah_guru DROP COLUMN nama_syaikh;
-- +goose StatementEnd
