-- +goose Up
-- +goose StatementBegin
-- Jenis kanal sumber lead untuk CS AI: 'ctwa' (iklan Click-to-WhatsApp),
-- 'lpwa' (landing page → WhatsApp), '' (lainnya/organik). Teks pemicu sumber
-- ctwa/lpwa dikirim ke bridge CS AI agar aturan edukasi per kanal berlaku
-- walau WhatsApp tidak melampirkan data iklan.
ALTER TABLE lead_sources ADD COLUMN jenis TEXT NOT NULL DEFAULT '';
-- +goose StatementEnd
-- +goose StatementBegin
UPDATE lead_sources SET jenis = 'ctwa' WHERE UPPER(nama) LIKE '%CTWA%';
-- +goose StatementEnd
-- +goose StatementBegin
UPDATE lead_sources SET jenis = 'lpwa'
WHERE jenis = '' AND (UPPER(nama) LIKE '%LPWA%' OR UPPER(nama) LIKE 'LP %' OR UPPER(nama) = 'LP');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE lead_sources DROP COLUMN jenis;
-- +goose StatementEnd
