package services

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A token with the contact permission sees full name, no WA, domisili and
// unmasked transcripts; secrets (voice notes, chat ids) stay hidden.
func TestAICRMContactPermissionOpensLeadContact(t *testing.T) {
	c := setupCRMAgent(t)
	c.ingest(t,
		leadEvent("evt_k1", "message.in", "2026-10-24T03:00:00Z", map[string]string{"wa_message_id": "K1", "body": "Nomor suami saya 0812-3456-7890"}),
		leadEvent("evt_k2", "form.sent", "2026-10-24T03:05:00Z", map[string]string{}),
		leadEvent("evt_k3", "message.in", "2026-10-24T03:10:00Z", map[string]string{"wa_message_id": "K3",
			"body": "Nama: Fulanah binti Fulan\nUsia: 25 th\nDomisili: Bekasi Timur\nIkhwan/Akhwat: Akhwat\nPilihan kelas: 1x"}),
	)
	l := c.lead(t)
	require.NotEmpty(t, l.Phone)
	_, err := c.db.Exec(`INSERT INTO lead_programs (id, nama, jenis) VALUES (7, 'Sepekan Al-Fatihah', 'program') ON CONFLICT(id) DO NOTHING`)
	require.NoError(t, err)
	_, err = c.db.Exec(`UPDATE leads SET program_id = 7 WHERE id = ?`, l.ID)
	require.NoError(t, err)

	open := c.writer()
	open.CanReadContact = true
	ref := fmt.Sprintf("L-%d", l.ID)

	detail, isErr := c.call(t, open, "detail_lead", map[string]any{"lead_ref": ref})
	require.False(t, isErr, detail)
	require.Contains(t, detail, `"no_wa":"`+l.Phone+`"`)
	require.Contains(t, detail, `"domisili":"Bekasi Timur"`)
	require.Contains(t, detail, `"nama":"Fulanah binti Fulan"`)
	require.Contains(t, detail, "0812-3456-7890")
	require.Contains(t, detail, `"program":"Sepekan Al-Fatihah"`)
	require.NotContains(t, detail, "disembunyikan")
	require.NotContains(t, detail, "s.whatsapp.net", "chat id stays hidden")

	list, isErr := c.call(t, open, "daftar_lead", map[string]any{"program_id": 7, "status": "semua"})
	require.False(t, isErr, list)
	require.Contains(t, list, `"no_wa":"`+l.Phone+`"`)
	require.Contains(t, list, `"program_id":7`)
	require.Contains(t, list, ref)
	empty, isErr := c.call(t, open, "daftar_lead", map[string]any{"program_id": 99})
	require.False(t, isErr, empty)
	require.NotContains(t, empty, ref)

	// Same token without the permission: still redacted.
	closed := c.writer()
	detail, isErr = c.call(t, closed, "detail_lead", map[string]any{"lead_ref": ref})
	require.False(t, isErr, detail)
	require.NotContains(t, strings.ToLower(detail), "bekasi")
	require.NotContains(t, detail, l.Phone)
	require.NotContains(t, detail, `"nama":`)
	require.NotContains(t, detail, `"no_wa"`)
	require.Contains(t, detail, `"program":"Sepekan Al-Fatihah"`, "program is not contact data")
	list, isErr = c.call(t, closed, "daftar_lead", map[string]any{"program_id": 7})
	require.False(t, isErr, list)
	require.NotContains(t, list, "binti")
	require.NotContains(t, list, l.Phone)

	ins := c.agent.Instructions(open)
	require.Contains(t, ins, "IZIN KONTAK")
	require.NotContains(t, c.agent.Instructions(closed), "IZIN KONTAK")
}

func TestAISantriContactPermission(t *testing.T) {
	s, _, _ := setupAIAgent(t)
	open := aiPrincipal("super_admin", 1)
	open.CanReadContact = true
	for tool, args := range map[string]string{
		"detail_santri":  `{"santri_id":1}`,
		"cari_santri":    `{"kata":"ahm"}`,
		"daftar_santri":  `{}`,
		"daftar_tagihan": `{}`,
	} {
		text, isErr := callTool(t, s, open, tool, args)
		require.False(t, isErr, tool+": "+text)
		require.Contains(t, text, `"no_wa":"081111111111"`, tool)
		require.Contains(t, text, `"domisili":"Bandung"`, tool)
		require.NotContains(t, text, "/voice/1.mp3", tool)

		closed, isErr := callTool(t, s, aiPrincipal("super_admin", 1), tool, args)
		require.False(t, isErr, tool)
		require.NotContains(t, closed, "081111111111", tool)
		require.NotContains(t, closed, "Bandung", tool)
	}
	// Free text is no longer masked for the contact token.
	text, _ := callTool(t, s, open, "detail_santri", `{"santri_id":1}`)
	require.Contains(t, text, "wa.me/6281300000000")
}

func TestAITokenContactPermission(t *testing.T) {
	c := setupCRMAgent(t)
	tokens := NewAITokenService(c.querier)
	tokens.now = func() time.Time { return c.clock }
	ctx := context.Background()

	_, err := tokens.Create(c.adminID, "admin", "X", 30, false, true)
	require.ErrorIs(t, err, ErrAITokenKontakDitolak)

	created, err := tokens.Create(c.csID, "cs", "Claude", 30, false, true)
	require.NoError(t, err)
	p, err := tokens.Authenticate(ctx, created.Plaintext)
	require.NoError(t, err)
	require.True(t, p.CanReadContact)

	// Toggle off/on on the owner's own token only.
	require.NoError(t, tokens.SetContactAccess(c.csID, "cs", created.Token.ID, false))
	p, err = tokens.Authenticate(ctx, created.Plaintext)
	require.NoError(t, err)
	require.False(t, p.CanReadContact)
	require.ErrorIs(t, tokens.SetContactAccess(c.adminID, "super_admin", created.Token.ID, true), ErrAITokenNotFound)
	require.ErrorIs(t, tokens.SetContactAccess(c.csID, "admin", created.Token.ID, true), ErrAITokenKontakDitolak)

	// A later role change to one without the permission closes it at once.
	require.NoError(t, tokens.SetContactAccess(c.csID, "cs", created.Token.ID, true))
	_, err = c.db.Exec(`UPDATE users SET role = 'admin' WHERE id = ?`, c.csID)
	require.NoError(t, err)
	p, err = tokens.Authenticate(ctx, created.Plaintext)
	require.NoError(t, err)
	require.False(t, p.CanReadContact)
}
