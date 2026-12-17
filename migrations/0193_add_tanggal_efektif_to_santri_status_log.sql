-- +goose Up
-- +goose StatementBegin
-- Tanggal efektif (YYYY-MM-DD, WIB) = tanggal status benar-benar berlaku,
-- terpisah dari created_at (= tanggal admin input, tetap disimpan sebagai
-- jejak audit). Data lama diisi dari tanggal input; cuti memakai cuti_mulai.
ALTER TABLE santri_status_log ADD COLUMN tanggal_efektif TEXT NOT NULL DEFAULT '';

UPDATE santri_status_log
SET tanggal_efektif = CASE
    WHEN status_baru = 'cuti' AND cuti_mulai != '' THEN cuti_mulai
    ELSE COALESCE(date(substr(created_at, 1, 19), '+7 hours'), '')
END;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE santri_status_log DROP COLUMN tanggal_efektif;
-- +goose StatementEnd
