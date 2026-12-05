-- +goose Up
-- P-02/P-05: santri yang tidak ingin menerima pengingat pertemuan.
ALTER TABLE santri ADD COLUMN pengingat_opt_out INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE santri DROP COLUMN pengingat_opt_out;
