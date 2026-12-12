-- +goose Up
-- +goose StatementBegin
-- Kontrol antrean Prioritas Lead.
-- priority_dismissed_*: CS mengeluarkan lead dari Prioritas secara manual.
--   Lead kembali ke antrean otomatis bila ada pesan masuk baru atau handoff
--   baru setelah priority_dismissed_at.
-- spam_at: lead ditandai spam/iseng; tidak dihitung di laporan funnel
--   (kecuali lead itu akhirnya closing/won).
-- handoff_*: handoff terakhir dari CS AI ("CS AI butuh admin"). Terbuka
--   selama handoff_resolved_at kosong; selesai otomatis saat admin membalas
--   dari HP CS, atau manual lewat tombol "Selesai".
ALTER TABLE leads ADD COLUMN priority_dismissed_at DATETIME;
ALTER TABLE leads ADD COLUMN priority_dismissed_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE leads ADD COLUMN spam_at DATETIME;
ALTER TABLE leads ADD COLUMN handoff_at DATETIME;
ALTER TABLE leads ADD COLUMN handoff_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE leads ADD COLUMN handoff_summary TEXT NOT NULL DEFAULT '';
ALTER TABLE leads ADD COLUMN handoff_resolved_at DATETIME;
CREATE INDEX IF NOT EXISTS idx_leads_handoff ON leads(handoff_resolved_at, handoff_at);
-- +goose StatementEnd
-- +goose StatementBegin
-- Handoff 7 hari terakhir yang belum dibalas admin ikut tampil sebagai
-- handoff terbuka. Yang lebih lama dianggap sudah lewat.
UPDATE leads SET
    handoff_at = (SELECT e.created_at FROM lead_events e
        WHERE e.lead_id = leads.id AND e.type = 'handoff' ORDER BY e.id DESC LIMIT 1),
    handoff_reason = COALESCE((SELECT json_extract(e.payload, '$.reason') FROM lead_events e
        WHERE e.lead_id = leads.id AND e.type = 'handoff' ORDER BY e.id DESC LIMIT 1), ''),
    handoff_summary = COALESCE((SELECT json_extract(e.payload, '$.summary') FROM lead_events e
        WHERE e.lead_id = leads.id AND e.type = 'handoff' ORDER BY e.id DESC LIMIT 1), '')
WHERE status = 'open' AND EXISTS (
    SELECT 1 FROM lead_events e WHERE e.lead_id = leads.id AND e.type = 'handoff'
      AND e.created_at >= datetime('now', '-7 days')
      AND e.id = (SELECT MAX(e2.id) FROM lead_events e2 WHERE e2.lead_id = leads.id AND e2.type = 'handoff')
      AND NOT EXISTS (SELECT 1 FROM lead_messages m WHERE m.lead_id = leads.id
          AND m.direction = 'out' AND m.sender = 'admin' AND m.sent_at >= e.created_at)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_leads_handoff;
ALTER TABLE leads DROP COLUMN handoff_resolved_at;
ALTER TABLE leads DROP COLUMN handoff_summary;
ALTER TABLE leads DROP COLUMN handoff_reason;
ALTER TABLE leads DROP COLUMN handoff_at;
ALTER TABLE leads DROP COLUMN spam_at;
ALTER TABLE leads DROP COLUMN priority_dismissed_reason;
ALTER TABLE leads DROP COLUMN priority_dismissed_at;
-- +goose StatementEnd
