package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

// WhatsApp notices queued when a registration form is submitted. Both leave
// the CS number through the bridge (wa_outbox, channel bridge_cs), so CS AI
// keeps the context when the registrant replies.
const (
	OutboxPurposeRegistrationAck   = "registration_ack"
	OutboxPurposeRegistrationAdmin = "registration_admin"

	// The registrant gets at most one acknowledgement per window; the admin
	// is told about every submit.
	registrationAckWindow = 24 * time.Hour
	maxNotifTemplateRunes = 800
	maxNotifAdminNumbers  = 5
	DefaultNotifPendaftar = "Assalamu'alaikum {nama}, terima kasih sudah mendaftar {program} di Ruang Sanad.\n\nData Anda sudah kami terima (ref {ref}).{jadwal_baris} Tim kami akan segera menghubungi Anda lewat nomor ini untuk langkah berikutnya.\n\nJazakumullahu khairan."
	DefaultNotifAdmin     = "Pendaftar baru{isi_ulang} via form \"{link}\"\n\nNama: {nama}\nWA: {wa}\nGender: {gender}\nProgram: {program}{paket_baris}{jadwal_baris}\nRef: {ref}\n\n{url_lead}"
)

// registrationNotifVars are the placeholders a notice template may use.
type registrationNotifVars struct {
	Nama, Program, Jadwal, Ref, Link, WA, Gender, URLLead string
	Paket                                                 string
	IsiUlang                                              bool
}

func renderRegistrationNotif(tpl string, v registrationNotifVars) string {
	jadwalBaris, isiUlang := "", ""
	if v.Jadwal != "" {
		jadwalBaris = "\nJadwal: " + v.Jadwal
	}
	paketBaris := ""
	if v.Paket != "" {
		paketBaris = "\nPaket: " + v.Paket
	}
	if v.IsiUlang {
		isiUlang = " (isi ulang)"
	}
	out := strings.NewReplacer(
		"{nama}", v.Nama, "{program}", v.Program, "{jadwal_baris}", jadwalBaris, "{paket_baris}", paketBaris, "{paket}", v.Paket, "{jadwal}", v.Jadwal,
		"{ref}", v.Ref, "{link}", v.Link, "{wa}", v.WA, "{gender}", v.Gender,
		"{url_lead}", v.URLLead, "{isi_ulang}", isiUlang,
	).Replace(tpl)
	// The bridge rejects "[[" (CS AI markers) and texts over 1000 characters.
	out = strings.ReplaceAll(strings.TrimSpace(out), "[[", "[ [")
	return truncateRunes(out, 1000)
}

func genderLabel(jk string) string {
	switch jk {
	case "L":
		return "Ikhwan"
	case "P":
		return "Akhwat"
	}
	return "-"
}

// parseAdminNumbers normalizes a comma/newline separated list of numbers.
func parseAdminNumbers(raw string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' || r == ';' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n := NormalizeLeadPhone(part)
		if n == "" || !strings.HasPrefix(n, "62") || len(n) < 10 {
			return nil, errors.New("nomor admin tidak valid: " + part)
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	if len(out) > maxNotifAdminNumbers {
		return nil, errors.New("maksimal 5 nomor admin")
	}
	return out, nil
}

func normalizeNotifTemplate(tpl, def, label string) (string, error) {
	tpl = strings.TrimSpace(strings.ReplaceAll(tpl, "\r\n", "\n"))
	if tpl == "" || tpl == def {
		return "", nil // empty = use the built-in default
	}
	if strings.Contains(tpl, "[[") {
		return "", errors.New(label + " tidak boleh memuat \"[[\"")
	}
	if utf8.RuneCountInString(tpl) > maxNotifTemplateRunes {
		return "", errors.New(label + " maksimal 800 karakter")
	}
	return tpl, nil
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func (s *RegistrationService) WithAppURL(u string) *RegistrationService {
	if u = strings.TrimRight(strings.TrimSpace(u), "/"); u != "" {
		s.appURL = u
	}
	return s
}

type registrationNotice struct {
	lead     queries.Lead
	link     queries.RegistrationLink
	program  string
	jadwal   string
	isiUlang bool
	paket    string
}

// paketLabel names what the registrant chose, e.g. "Infaq 75rb · Rp75.000".
func paketLabel(v *queries.ProdukVarian, amount int64) string {
	harga := ""
	if amount > 0 {
		harga = rupiahLabel(amount)
	}
	if v == nil || strings.TrimSpace(v.Nama) == "" {
		return harga
	}
	if harga == "" {
		return v.Nama
	}
	return v.Nama + " · " + harga
}

// queueRegistrationNotices adds the registrant acknowledgement and the admin
// notice to wa_outbox inside the submit transaction. now must equal the
// lead_registrations.created_at of this submit (the admin page joins on it).
func (s *RegistrationService) queueRegistrationNotices(ctx context.Context, q *queries.Querier, settings queries.GetRegistrationSettingsRow, n registrationNotice, now time.Time) error {
	l := n.lead
	nama := strings.TrimSpace(l.Nama)
	if nama == "" {
		nama = strings.TrimSpace(l.WaName)
	}
	vars := registrationNotifVars{
		Nama: nama, Program: n.program, Jadwal: n.jadwal, Ref: leadRef(l.ID), Link: n.link.Judul,
		WA: "wa.me/" + l.Phone, Gender: genderLabel(l.JenisKelamin), IsiUlang: n.isiUlang, Paket: n.paket,
	}
	if s.appURL != "" {
		vars.URLLead = s.appURL + "/app/leads/" + strconv.FormatInt(l.ID, 10)
	}
	queue := func(purpose, chatID, body string) error {
		_, err := q.CreateWaOutbox(ctx, queries.CreateWaOutboxParams{
			Purpose: purpose, Channel: OutboxChannelBridge, ToChatID: chatID, Body: body,
			ReferenceType: "lead", ReferenceID: sql.NullInt64{Int64: l.ID, Valid: true},
			NotBefore: now, CreatedAt: now, UpdatedAt: now,
		})
		return err
	}

	if settings.NotifPendaftarAktif == 1 && l.Status != LeadStatusDoNotContact && l.WaChatID != "" {
		recent, err := q.CountRecentLeadOutbox(ctx, queries.CountRecentLeadOutboxParams{
			Purpose: OutboxPurposeRegistrationAck, LeadID: sql.NullInt64{Int64: l.ID, Valid: true}, Since: now.Add(-registrationAckWindow),
		})
		if err != nil {
			return err
		}
		if recent == 0 {
			if err := queue(OutboxPurposeRegistrationAck, l.WaChatID, renderRegistrationNotif(orDefault(settings.NotifPendaftarTemplate, DefaultNotifPendaftar), vars)); err != nil {
				return err
			}
		}
	}

	if settings.NotifAdminAktif == 1 {
		numbers, _ := parseAdminNumbers(settings.NotifAdminNomor)
		body := renderRegistrationNotif(orDefault(settings.NotifAdminTemplate, DefaultNotifAdmin), vars)
		for _, num := range numbers {
			if num == l.Phone || num == settings.CsWaNumber {
				continue // never to the registrant themself or to the CS number itself
			}
			if err := queue(OutboxPurposeRegistrationAdmin, num+"@s.whatsapp.net", body); err != nil {
				return err
			}
		}
	}
	return nil
}

// ListLinkRegistrations lists who submitted a link's form in the last 30 days
// (the same window as the "Daftar" count on the admin page).
func (s *RegistrationService) ListLinkRegistrations(ctx context.Context, linkID int64) (*models.LinkRegistrationList, error) {
	link, err := s.querier.GetRegistrationLink(ctx, linkID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLinkTidakAktif
	}
	if err != nil {
		return nil, err
	}
	d := s.now().In(wib).AddDate(0, 0, -29)
	since := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, wib).UTC()
	rows, err := s.querier.ListLinkRegistrationsSince(ctx, queries.ListLinkRegistrationsSinceParams{LinkID: linkID, Since: since})
	if err != nil {
		return nil, err
	}
	perLead := map[int64]int{}
	for _, r := range rows {
		perLead[r.LeadID]++
	}
	jadwalLabel := map[string]string{}
	if s.jadwal != nil {
		if js, err := s.jadwal.List(ctx); err == nil {
			for _, j := range js {
				jadwalLabel[j.Kode] = j.Label
			}
		}
	}
	varianCache := map[int64]*queries.ProdukVarian{}
	varianOf := func(id int64) *queries.ProdukVarian {
		if id <= 0 {
			return nil
		}
		if v, ok := varianCache[id]; ok {
			return v
		}
		var v *queries.ProdukVarian
		if got, err := s.querier.GetProdukVarian(ctx, id); err == nil {
			v = &got
		}
		varianCache[id] = v
		return v
	}

	out := &models.LinkRegistrationList{LinkID: link.ID, Judul: link.Judul, Items: make([]models.LinkRegistrationItem, 0, len(rows))}
	seen := map[int64]int{}
	for _, r := range rows {
		seen[r.LeadID]++
		item := models.LinkRegistrationItem{
			ID: r.ID, LeadID: r.LeadID, Nama: r.Nama, WaName: r.WaName, Phone: r.Phone,
			JenisKelamin: r.JenisKelamin, Stage: r.Stage, Status: r.Status, Tagihan: r.PaymentAmount,
			NotifStatus: r.AckStatus, NotifError: r.AckError, AdminStatus: r.AdminStatus,
			CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
			// Rows are newest first: every row but the lead's oldest is a re-submit.
			IsiUlang: seen[r.LeadID] < perLead[r.LeadID],
		}
		if item.NotifStatus == "failed" || item.AdminStatus == "failed" {
			out.Gagal++
		}
		var p models.RegistrationSubmit
		if json.Unmarshal([]byte(r.Payload), &p) == nil {
			item.Form = models.LinkRegistrationForm{
				Nama: p.Nama, NoWA: p.NoWA, JenisKelamin: p.JenisKelamin, Usia: p.Usia, Domisili: p.Domisili,
				JadwalKode: p.JadwalKode, Jadwal: jadwalLabel[p.JadwalKode], RiwayatBelajar: p.RiwayatBelajar,
				BelajarDimana: p.BelajarDimana, UntukSiapa: p.UntukSiapa, WaktuBelajar: p.WaktuBelajar,
				KodeReferal: p.KodeReferal, PageURL: p.PageURL,
			}
			if v := varianOf(p.VarianID); v != nil {
				item.Paket = v.Nama
				item.PaketHarga = v.Harga
			}
		}
		out.Items = append(out.Items, item)
	}
	out.Total = len(out.Items)
	out.Unik = len(perLead)
	return out, nil
}

// WithOutbox enables "Kirim ulang" for failed registration notices.
func (s *RegistrationService) WithOutbox(o *WAOutboxService) *RegistrationService {
	s.outbox = o
	return s
}

// RetryFailedNotices puts this link's failed registration notices of the
// last 30 days back in the send queue. It reports how many were requeued.
func (s *RegistrationService) RetryFailedNotices(ctx context.Context, linkID, actorID int64) (int, error) {
	if s.outbox == nil {
		return 0, errors.New("antrean kirim WA belum aktif")
	}
	d := s.now().In(wib).AddDate(0, 0, -29)
	since := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, wib).UTC()
	ids, err := s.querier.ListFailedRegistrationOutbox(ctx, queries.ListFailedRegistrationOutboxParams{LinkID: linkID, Since: since})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if err := s.outbox.Retry(ctx, id, actorID); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
