-- +goose Up
-- +goose StatementBegin
-- Kuantitas per pencatatan produk Mahasantri (mis. beli 5/10/40 buku).
-- Data lama dianggap 1 unit, sama dengan perilaku sebelumnya (stok -1).
ALTER TABLE mahasantri_produk ADD COLUMN qty INTEGER NOT NULL DEFAULT 1 CHECK (qty > 0);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE mahasantri_produk DROP COLUMN qty;
-- +goose StatementEnd
