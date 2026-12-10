-- +goose Up
-- +goose StatementBegin
-- Level I (Pra Tahsin) dan II (Tahsinul Qiraah) mencatat batas materi per
-- santri seperti Talaqqi.
UPDATE kelas SET materi_individual = 1 WHERE TRIM(level) IN ('I', 'II');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Nilai sebelum migrasi tidak disimpan; Admin bisa mematikan per kelas.
SELECT 1;
-- +goose StatementEnd
