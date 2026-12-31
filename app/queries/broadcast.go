package queries

// Handwritten queries for the Broadcast WhatsApp menu: recipient filters
// (dynamic), the frozen recipient list, the send queue per GOWA device, and
// the opt-out list. Times are passed as UTC time.Time so stored text compares
// in order.
import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
)

var ErrBroadcastNotFound = errors.New("broadcast tidak ditemukan")

func inInt(col string, ids []int64, args *[]any) string {
	if len(ids) == 0 {
		return ""
	}
	for _, id := range ids {
		*args = append(*args, id)
	}
	return " AND " + col + " IN (" + strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",") + ")"
}

func inStr(col string, vals []string, args *[]any) string {
	if len(vals) == 0 {
		return ""
	}
	for _, v := range vals {
		*args = append(*args, v)
	}
	return " AND " + col + " IN (" + strings.TrimSuffix(strings.Repeat("?,", len(vals)), ",") + ")"
}

// --- Pengaturan -------------------------------------------------------------

func (q *Queries) GetBroadcastPengaturan(ctx context.Context) (BroadcastPengaturan, error) {
	var p BroadcastPengaturan
	err := q.db.QueryRowContext(ctx, `SELECT id, jeda_min_detik, jeda_max_detik, batas_harian, jam_mulai, jam_selesai, teks_stop, updated_by, updated_at
		FROM broadcast_pengaturan WHERE id = 1`).Scan(&p.ID, &p.JedaMinDetik, &p.JedaMaxDetik, &p.BatasHarian, &p.JamMulai, &p.JamSelesai, &p.TeksStop, &p.UpdatedBy, &p.UpdatedAt)
	return p, err
}

func (q *Queries) UpdateBroadcastPengaturan(ctx context.Context, p BroadcastPengaturan) error {
	_, err := q.db.ExecContext(ctx, `UPDATE broadcast_pengaturan SET jeda_min_detik = ?, jeda_max_detik = ?, batas_harian = ?,
		jam_mulai = ?, jam_selesai = ?, teks_stop = ?, updated_by = ?, updated_at = ? WHERE id = 1`,
		p.JedaMinDetik, p.JedaMaxDetik, p.BatasHarian, p.JamMulai, p.JamSelesai, p.TeksStop, p.UpdatedBy, p.UpdatedAt)
	return err
}

// --- Kandidat penerima --------------------------------------------------------

// BroadcastKandidatLead returns leads matching f. Leads marked spam, that
// asked not to be contacted, or that refused follow-ups are never returned.
// Phone is raw (leads.phone, else the chat id); the service normalizes it.
// masukDari/masukSebelum bound leads.created_at (zero = no bound; masukSebelum
// is exclusive).
func (q *Queries) BroadcastKandidatLead(ctx context.Context, f models.BroadcastLeadFilter, chatSejak, masukDari, masukSebelum time.Time) ([]models.BroadcastKandidat, error) {
	args := []any{}
	where := `WHERE l.status != 'do_not_contact' AND l.followup_permission != 'no' AND l.spam_at IS NULL`
	where += inInt("l.lead_source_id", f.SumberIDs, &args)
	where += inInt(LeadProgramExpr, f.Program, &args)
	where += inStr("l.stage", f.Tahap, &args)
	where += inStr("l.status", f.Status, &args)
	if len(f.LabelIDs) > 0 {
		where += ` AND EXISTS (SELECT 1 FROM lead_label_links k WHERE k.lead_id = l.id` + inInt("k.label_id", f.LabelIDs, &args) + `)`
	}
	if f.Gender != "" {
		where += ` AND l.jenis_kelamin = ?`
		args = append(args, f.Gender)
	}
	if !chatSejak.IsZero() {
		where += ` AND l.last_inbound_at >= ?`
		args = append(args, chatSejak.UTC())
	}
	// created_at is UTC text: "YYYY-MM-DD HH:MM:SS" from CURRENT_TIMESTAMP, or
	// "YYYY-MM-DD HH:MM:SS +0000 UTC" when the driver wrote it. datetime()
	// returns NULL for the second form, so only the first 19 characters are read.
	if !masukDari.IsZero() {
		where += ` AND datetime(substr(l.created_at, 1, 19)) >= ?`
		args = append(args, masukDari.UTC().Format(time.DateTime))
	}
	if !masukSebelum.IsZero() {
		where += ` AND datetime(substr(l.created_at, 1, 19)) < ?`
		args = append(args, masukSebelum.UTC().Format(time.DateTime))
	}
	rows, err := q.db.QueryContext(ctx, `SELECT l.id, CASE WHEN TRIM(l.phone) != '' THEN l.phone ELSE l.wa_chat_id END,
		CASE WHEN TRIM(l.nama) != '' THEN TRIM(l.nama) ELSE TRIM(l.wa_name) END, COALESCE(p.nama, '')
		FROM leads l LEFT JOIN lead_programs p ON p.id = `+LeadProgramExpr+` `+where+` ORDER BY l.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.BroadcastKandidat{}
	for rows.Next() {
		k := models.BroadcastKandidat{Jenis: "lead"}
		if err := rows.Scan(&k.LeadID, &k.Phone, &k.Nama, &k.Program); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// BroadcastTipeBelumDiisi selects santri whose class type is not filled in.
const BroadcastTipeBelumDiisi = "belum_diisi"

// BroadcastKandidatSantri returns santri matching f. {program} follows the
// current class type: "Tahsin Private", or "Tahsin" when it is not filled in.
func (q *Queries) BroadcastKandidatSantri(ctx context.Context, f models.BroadcastSantriFilter) ([]models.BroadcastKandidat, error) {
	args := []any{}
	where := `WHERE TRIM(s.no_wa) != ''` + inStr("s.status", f.Status, &args)
	if f.Gender != "" {
		where += ` AND s.jenis_kelamin = ?`
		args = append(args, f.Gender)
	}
	tipe := make([]string, len(f.Tipe))
	for i, t := range f.Tipe {
		if t != BroadcastTipeBelumDiisi {
			tipe[i] = strings.ToLower(t)
		}
	}
	where += inStr("LOWER(TRIM(s.tipe))", tipe, &args)
	rows, err := q.db.QueryContext(ctx, `SELECT s.id, s.no_wa, TRIM(s.nama), CASE LOWER(TRIM(s.tipe))
		WHEN 'reguler' THEN COALESCE((SELECT nama FROM lead_programs WHERE id = 1), 'Tahsin Reguler')
		WHEN '' THEN 'Tahsin' ELSE 'Tahsin ' || TRIM(s.tipe) END FROM santri s `+where+` ORDER BY s.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.BroadcastKandidat{}
	for rows.Next() {
		k := models.BroadcastKandidat{Jenis: "santri"}
		if err := rows.Scan(&k.SantriID, &k.Phone, &k.Nama, &k.Program); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// BroadcastKandidatPeserta returns active orders of short programs (jenis
// 'program' with a product), matching the program's batch when it has one.
// With f.Ijazah it returns only participants marked lulus whose certificate
// data is not filled in yet and who have not been sent their private link
// (k.IjazahToken holds the link's token). With f.IjazahUnduh it returns those
// whose data is approved and who are not in a sent or queued download
// broadcast; the caller drops batches whose teacher data is incomplete.
func (q *Queries) BroadcastKandidatPeserta(ctx context.Context, f models.BroadcastPesertaFilter) ([]models.BroadcastKandidat, error) {
	args := []any{}
	kolom, join := `''`, ``
	where := `WHERE o.status = 'aktif' AND TRIM(o.no_wa) != '' AND p.jenis = 'program'` + inInt("p.id", f.Program, &args)
	if f.BatchID != nil {
		where += ` AND COALESCE(i.produk_batch_id, 0) = ?`
		args = append(args, *f.BatchID)
	}
	if f.LinkIjazah() {
		kolom = `ij.token`
		join = ` JOIN program_ijazah ij ON ij.order_id = o.id AND ij.program_id = p.id`
	}
	if f.IjazahUnduh {
		// The form link is the same URL, so only download broadcasts count.
		where += ` AND ij.status = 'disetujui' AND NOT EXISTS (SELECT 1 FROM broadcast_penerima bp JOIN broadcasts b ON b.id = bp.broadcast_id
			WHERE bp.order_id = o.id AND bp.status IN ('antre', 'mengirim', 'terkirim', 'tidak_pasti') AND instr(bp.isi, '/ijazah/' || ij.token) > 0
			AND json_extract(b.filter, '$.peserta.ijazah_unduh') = 1)`
	}
	if f.Ijazah {
		where += ` AND ij.status = 'belum_isi' AND NOT EXISTS (SELECT 1 FROM broadcast_penerima bp
			WHERE bp.order_id = o.id AND bp.status IN ('antre', 'mengirim', 'terkirim', 'tidak_pasti') AND instr(bp.isi, '/ijazah/' || ij.token) > 0)`
	}
	rows, err := q.db.QueryContext(ctx, `SELECT o.id, o.no_wa, TRIM(o.nama_pembeli), COALESCE(o.lead_id, 0), p.nama, p.id, COALESCE(i.produk_batch_id, 0), `+kolom+`
		FROM product_orders o
		JOIN product_order_items i ON i.order_id = o.id
		JOIN lead_programs p ON p.produk_id = i.produk_id AND (p.produk_batch_id IS NULL OR p.produk_batch_id = i.produk_batch_id)
		`+join+` `+where+` ORDER BY o.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.BroadcastKandidat{}
	for rows.Next() {
		k := models.BroadcastKandidat{Jenis: "peserta"}
		if err := rows.Scan(&k.OrderID, &k.Phone, &k.Nama, &k.LeadID, &k.Program, &k.ProgramID, &k.BatchID, &k.IjazahToken); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// IjazahLinkTerkirim reports whether a broadcast has sent (or queued) the
// private certificate link with this token.
func (q *Queries) IjazahLinkTerkirim(ctx context.Context, token string) (bool, error) {
	var ada bool
	err := q.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM broadcast_penerima WHERE status IN ('antre', 'mengirim', 'terkirim', 'tidak_pasti')
		AND instr(isi, '/ijazah/' || ?) > 0)`, token).Scan(&ada)
	return ada, err
}

// DrafBroadcastIjazah returns the draft broadcast that sends the certificate
// links of one program batch, or 0. unduh: the download links instead of the
// form links.
func (q *Queries) DrafBroadcastIjazah(ctx context.Context, programID, batchID int64, unduh bool) (int64, error) {
	var id int64
	jenis := `$.peserta.ijazah`
	if unduh {
		jenis = `$.peserta.ijazah_unduh`
	}
	err := q.db.QueryRowContext(ctx, `SELECT id FROM broadcasts WHERE status = 'draf'
		AND json_extract(filter, ?) = 1 AND json_extract(filter, '$.peserta.batch_id') = ?
		AND EXISTS (SELECT 1 FROM json_each(filter, '$.peserta.program_ids') WHERE value = ?)
		ORDER BY id DESC LIMIT 1`, jenis, batchID, programID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// BroadcastNomorDiblokirLead returns raw phones/chat ids of leads that asked
// not to be contacted (applied to santri and participants too).
func (q *Queries) BroadcastNomorDiblokirLead(ctx context.Context) ([]string, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT CASE WHEN TRIM(phone) != '' THEN phone ELSE wa_chat_id END FROM leads
		WHERE status = 'do_not_contact' OR followup_permission = 'no'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (q *Queries) BroadcastOptoutPhones(ctx context.Context) (map[string]bool, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT phone FROM broadcast_optout`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}

// BroadcastPhonesSentSince lists phones that got any broadcast since t.
func (q *Queries) BroadcastPhonesSentSince(ctx context.Context, since time.Time) (map[string]bool, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT DISTINCT phone FROM broadcast_penerima WHERE status IN ('terkirim', 'tidak_pasti') AND terkirim_at >= ?`, since.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}

func (q *Queries) BroadcastReferensi(ctx context.Context) (models.BroadcastReferensi, error) {
	ref := models.BroadcastReferensi{Sumber: []models.BroadcastOpsi{}, Program: []models.BroadcastOpsi{}, ProgramPendek: []models.BroadcastOpsi{}, Label: []models.BroadcastOpsi{}}
	load := func(sqlText string, dst *[]models.BroadcastOpsi) error {
		rows, err := q.db.QueryContext(ctx, sqlText)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var o models.BroadcastOpsi
			if err := rows.Scan(&o.ID, &o.Nama); err != nil {
				return err
			}
			*dst = append(*dst, o)
		}
		return rows.Err()
	}
	if err := load(`SELECT id, nama FROM lead_sources ORDER BY is_aktif DESC, nama`, &ref.Sumber); err != nil {
		return ref, err
	}
	if err := load(`SELECT id, nama FROM lead_programs ORDER BY id = 1 DESC, is_aktif DESC, nama`, &ref.Program); err != nil {
		return ref, err
	}
	if err := load(`SELECT id, nama FROM lead_programs WHERE jenis = 'program' AND produk_id IS NOT NULL ORDER BY is_aktif DESC, nama`, &ref.ProgramPendek); err != nil {
		return ref, err
	}
	if err := load(`SELECT id, nama FROM lead_labels ORDER BY nama`, &ref.Label); err != nil {
		return ref, err
	}
	return ref, nil
}

// --- Broadcast -----------------------------------------------------------------

const broadcastCols = `id, judul, device_id, status, varian, media_jenis, media_path, media_nama, media_mime, media_ukuran,
	filter, sertakan_stop, kecualikan_hari, mulai_at, jumlah_penerima, dibuat_oleh, dijadwalkan_oleh, selesai_at, created_at, updated_at,
	ai_token_id, persetujuan, diajukan_at, disetujui_oleh, disetujui_at, ditolak_alasan, rangkaian_id, langkah_ke, jeda_hari`

func scanBroadcast(row interface{ Scan(...any) error }) (Broadcast, error) {
	var b Broadcast
	err := row.Scan(&b.ID, &b.Judul, &b.DeviceID, &b.Status, &b.Varian, &b.MediaJenis, &b.MediaPath, &b.MediaNama, &b.MediaMime, &b.MediaUkuran,
		&b.Filter, &b.SertakanStop, &b.KecualikanHari, &b.MulaiAt, &b.JumlahPenerima, &b.DibuatOleh, &b.DijadwalkanOleh, &b.SelesaiAt, &b.CreatedAt, &b.UpdatedAt,
		&b.AiTokenID, &b.Persetujuan, &b.DiajukanAt, &b.DisetujuiOleh, &b.DisetujuiAt, &b.DitolakAlasan, &b.RangkaianID, &b.LangkahKe, &b.JedaHari)
	return b, err
}

func (q *Queries) GetBroadcast(ctx context.Context, id int64) (Broadcast, error) {
	b, err := scanBroadcast(q.db.QueryRowContext(ctx, `SELECT `+broadcastCols+` FROM broadcasts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrBroadcastNotFound
	}
	return b, err
}

func (q *Queries) CreateBroadcast(ctx context.Context, b Broadcast) (int64, error) {
	res, err := q.db.ExecContext(ctx, `INSERT INTO broadcasts (judul, device_id, status, varian, media_jenis, media_path, media_nama, media_mime, media_ukuran,
		filter, sertakan_stop, kecualikan_hari, mulai_at, dibuat_oleh, created_at, updated_at,
		ai_token_id, persetujuan, diajukan_at, rangkaian_id, langkah_ke, jeda_hari)
		VALUES (?, ?, 'draf', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.Judul, b.DeviceID, b.Varian, b.MediaJenis, b.MediaPath, b.MediaNama, b.MediaMime, b.MediaUkuran,
		b.Filter, b.SertakanStop, b.KecualikanHari, b.MulaiAt, b.DibuatOleh, b.CreatedAt, b.UpdatedAt,
		b.AiTokenID, b.Persetujuan, b.DiajukanAt, b.RangkaianID, b.LangkahKe, b.JedaHari)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateBroadcastDraft changes a draft only (status 'draf').
func (q *Queries) UpdateBroadcastDraft(ctx context.Context, b Broadcast) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET judul = ?, device_id = ?, varian = ?, filter = ?, sertakan_stop = ?,
		kecualikan_hari = ?, mulai_at = ?, jeda_hari = ?, updated_at = ? WHERE id = ? AND status = 'draf'`,
		b.Judul, b.DeviceID, b.Varian, b.Filter, b.SertakanStop, b.KecualikanHari, b.MulaiAt, b.JedaHari, b.UpdatedAt, b.ID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (q *Queries) SetBroadcastMedia(ctx context.Context, id int64, jenis, path, nama, mime string, ukuran int64, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET media_jenis = ?, media_path = ?, media_nama = ?, media_mime = ?, media_ukuran = ?, updated_at = ?
		WHERE id = ? AND status = 'draf'`, jenis, path, nama, mime, ukuran, now.UTC(), id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ScheduleBroadcast moves a draft to 'terjadwal' with its recipient count.
func (q *Queries) ScheduleBroadcast(ctx context.Context, id int64, mulai time.Time, jumlah, oleh int64, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET status = 'terjadwal', mulai_at = ?, jumlah_penerima = ?, dijadwalkan_oleh = ?, updated_at = ?
		WHERE id = ? AND status = 'draf'`, mulai.UTC(), jumlah, sql.NullInt64{Int64: oleh, Valid: oleh > 0}, now.UTC(), id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetBroadcastStatus changes the status when the current one is in from.
func (q *Queries) SetBroadcastStatus(ctx context.Context, id int64, from []string, to string, now time.Time) (int64, error) {
	args := []any{to, now.UTC(), id}
	cond := inStr("status", from, &args)
	selesai := ""
	if to == "selesai" || to == "dibatalkan" {
		selesai = `, selesai_at = ?`
		args = append([]any{to, now.UTC(), now.UTC()}, args[2:]...)
	}
	res, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET status = ?, updated_at = ?`+selesai+` WHERE id = ?`+cond, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (q *Queries) DeleteBroadcastDraft(ctx context.Context, id int64) (int64, error) {
	res, err := q.db.ExecContext(ctx, `DELETE FROM broadcasts WHERE id = ? AND status = 'draf'`, id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ListBroadcasts returns the newest broadcasts with counts per status.
func (q *Queries) ListBroadcasts(ctx context.Context, limit int64) ([]Broadcast, map[int64]map[string]int64, map[int64]int64, map[int64]string, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT `+broadcastCols+` FROM broadcasts ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	list := []Broadcast{}
	for rows.Next() {
		b, err := scanBroadcast(rows)
		if err != nil {
			rows.Close()
			return nil, nil, nil, nil, err
		}
		list = append(list, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, nil, nil, err
	}
	counts, dibalas, pembuat := map[int64]map[string]int64{}, map[int64]int64{}, map[int64]string{}
	if len(list) == 0 {
		return list, counts, dibalas, pembuat, nil
	}
	ids := make([]int64, len(list))
	for i, b := range list {
		ids[i] = b.ID
	}
	args := []any{}
	cond := inInt("broadcast_id", ids, &args)
	crow, err := q.db.QueryContext(ctx, `SELECT broadcast_id, status, COUNT(*), SUM(dibalas_at IS NOT NULL) FROM broadcast_penerima WHERE 1 = 1`+cond+` GROUP BY broadcast_id, status`, args...)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for crow.Next() {
		var id, n, balas int64
		var st string
		if err := crow.Scan(&id, &st, &n, &balas); err != nil {
			crow.Close()
			return nil, nil, nil, nil, err
		}
		if counts[id] == nil {
			counts[id] = map[string]int64{}
		}
		counts[id][st] = n
		dibalas[id] += balas
	}
	crow.Close()
	args = []any{}
	cond = inInt("b.id", ids, &args)
	prow, err := q.db.QueryContext(ctx, `SELECT b.id, COALESCE(u.name, '') || CASE WHEN b.ai_token_id IS NOT NULL
		THEN ' lewat AI (' || COALESCE(t.nama, 'token dihapus') || ')' ELSE '' END
		FROM broadcasts b LEFT JOIN users u ON u.id = b.dibuat_oleh LEFT JOIN ai_tokens t ON t.id = b.ai_token_id WHERE 1 = 1`+cond, args...)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	defer prow.Close()
	for prow.Next() {
		var id int64
		var nama string
		if err := prow.Scan(&id, &nama); err != nil {
			return nil, nil, nil, nil, err
		}
		pembuat[id] = nama
	}
	return list, counts, dibalas, pembuat, prow.Err()
}

// --- Penerima --------------------------------------------------------------------

func (q *Queries) InsertBroadcastPenerima(ctx context.Context, p BroadcastPenerima) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO broadcast_penerima (broadcast_id, phone, nama, program, jenis, lead_id, santri_id, order_id,
		urutan, varian_ke, isi, status, updated_at, siap_at, tahap_awal, status_awal) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'antre', ?, ?, ?, ?)`,
		p.BroadcastID, p.Phone, p.Nama, p.Program, p.Jenis, p.LeadID, p.SantriID, p.OrderID, p.Urutan, p.VarianKe, p.Isi, p.UpdatedAt,
		p.SiapAt, p.TahapAwal, p.StatusAwal)
	return err
}

const penerimaCols = `id, broadcast_id, phone, nama, program, jenis, lead_id, santri_id, order_id, urutan, varian_ke, isi, status,
	percobaan, kunci, request_id, wa_message_id, alasan, jeda_detik, dicoba_at, terkirim_at, dibalas_at, updated_at,
	siap_at, tahap_awal, status_awal`

func scanPenerima(row interface{ Scan(...any) error }) (BroadcastPenerima, error) {
	var p BroadcastPenerima
	err := row.Scan(&p.ID, &p.BroadcastID, &p.Phone, &p.Nama, &p.Program, &p.Jenis, &p.LeadID, &p.SantriID, &p.OrderID, &p.Urutan, &p.VarianKe, &p.Isi, &p.Status,
		&p.Percobaan, &p.Kunci, &p.RequestID, &p.WaMessageID, &p.Alasan, &p.JedaDetik, &p.DicobaAt, &p.TerkirimAt, &p.DibalasAt, &p.UpdatedAt,
		&p.SiapAt, &p.TahapAwal, &p.StatusAwal)
	return p, err
}

func (q *Queries) GetBroadcastPenerima(ctx context.Context, id int64) (BroadcastPenerima, error) {
	return scanPenerima(q.db.QueryRowContext(ctx, `SELECT `+penerimaCols+` FROM broadcast_penerima WHERE id = ?`, id))
}

// BroadcastPenerimaFilter narrows a recipient list; empty fields match all.
// Status "dibalas" = replied. Nomor holds digits only.
type BroadcastPenerimaFilter struct{ Status, Nama, Nomor string }

// ListBroadcastPenerima lists recipients of one broadcast in send order.
func (q *Queries) ListBroadcastPenerima(ctx context.Context, broadcastID int64, f BroadcastPenerimaFilter, limit, offset int64) ([]BroadcastPenerima, int64, error) {
	where, args := `WHERE broadcast_id = ?`, []any{broadcastID}
	switch f.Status {
	case "":
	case "dibalas":
		where += ` AND dibalas_at IS NOT NULL`
	default:
		where += ` AND status = ?`
		args = append(args, f.Status)
	}
	where += cariNamaNomor(f.Nama, f.Nomor, &args)
	var total int64
	if err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM broadcast_penerima `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT `+penerimaCols+` FROM broadcast_penerima `+where+` ORDER BY urutan, id LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []BroadcastPenerima{}
	for rows.Next() {
		p, err := scanPenerima(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func (q *Queries) CountBroadcastPenerimaStatus(ctx context.Context, broadcastID int64) (map[string]int64, int64, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT status, COUNT(*), SUM(dibalas_at IS NOT NULL) FROM broadcast_penerima WHERE broadcast_id = ? GROUP BY status`, broadcastID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out, balas := map[string]int64{}, int64(0)
	for rows.Next() {
		var st string
		var n, b int64
		if err := rows.Scan(&st, &n, &b); err != nil {
			return nil, 0, err
		}
		out[st] = n
		balas += b
	}
	return out, balas, rows.Err()
}

// --- Antrean kirim ------------------------------------------------------------------

// StartDueBroadcasts moves scheduled broadcasts whose start time passed to 'berjalan'.
func (q *Queries) StartDueBroadcasts(ctx context.Context, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET status = 'berjalan', updated_at = ? WHERE status = 'terjadwal' AND mulai_at <= ?`, now.UTC(), now.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// FinishBroadcasts closes running broadcasts with nothing left to send.
func (q *Queries) FinishBroadcasts(ctx context.Context, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcasts SET status = 'selesai', selesai_at = ?, updated_at = ? WHERE status = 'berjalan'
		AND NOT EXISTS (SELECT 1 FROM broadcast_penerima p WHERE p.broadcast_id = broadcasts.id AND p.status IN ('antre', 'mengirim'))`, now.UTC(), now.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// BroadcastDevicesWithWork lists devices of running broadcasts that still have queued recipients.
func (q *Queries) BroadcastDevicesWithWork(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT DISTINCT b.device_id FROM broadcasts b WHERE b.status = 'berjalan'
		AND EXISTS (SELECT 1 FROM broadcast_penerima p WHERE p.broadcast_id = b.id AND p.status = 'antre'
			AND (p.siap_at IS NULL OR p.siap_at <= ?)) ORDER BY b.device_id`, now.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// LastBroadcastAttempt returns the latest attempt from a device (any broadcast).
func (q *Queries) LastBroadcastAttempt(ctx context.Context, deviceID string) (time.Time, int64, bool, error) {
	var at sql.NullTime
	var jeda int64
	err := q.db.QueryRowContext(ctx, `SELECT p.dicoba_at, p.jeda_detik FROM broadcast_penerima p JOIN broadcasts b ON b.id = p.broadcast_id
		WHERE b.device_id = ? AND p.dicoba_at IS NOT NULL ORDER BY p.dicoba_at DESC, p.id DESC LIMIT 1`, deviceID).Scan(&at, &jeda)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !at.Valid) {
		return time.Time{}, 0, false, nil
	}
	if err != nil {
		return time.Time{}, 0, false, err
	}
	return at.Time, jeda, true, nil
}

// CountBroadcastAttemptsSince counts messages a device sent (or may have
// sent) since t; used for the daily limit per number.
func (q *Queries) CountBroadcastAttemptsSince(ctx context.Context, deviceID string, since time.Time) (int64, error) {
	var n int64
	err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM broadcast_penerima p JOIN broadcasts b ON b.id = p.broadcast_id
		WHERE b.device_id = ? AND p.dicoba_at >= ? AND p.status IN ('mengirim', 'terkirim', 'tidak_pasti')`, deviceID, since.UTC()).Scan(&n)
	return n, err
}

func (q *Queries) CountBroadcastAntreDevice(ctx context.Context, deviceID string) (int64, error) {
	var n int64
	err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM broadcast_penerima p JOIN broadcasts b ON b.id = p.broadcast_id
		WHERE b.device_id = ? AND p.status = 'antre' AND b.status IN ('terjadwal', 'berjalan', 'dijeda')`, deviceID).Scan(&n)
	return n, err
}

// NextBroadcastPenerima returns the next queued recipient of a device: the
// oldest running broadcast first, then the shuffled order.
func (q *Queries) NextBroadcastPenerima(ctx context.Context, deviceID string, now time.Time) (BroadcastPenerima, error) {
	return scanPenerima(q.db.QueryRowContext(ctx, `SELECT `+prefixCols("p.", penerimaCols)+` FROM broadcast_penerima p JOIN broadcasts b ON b.id = p.broadcast_id
		WHERE b.device_id = ? AND b.status = 'berjalan' AND p.status = 'antre' AND (p.siap_at IS NULL OR p.siap_at <= ?)
		ORDER BY b.mulai_at, b.id, p.urutan, p.id LIMIT 1`, deviceID, now.UTC()))
}

func prefixCols(prefix, cols string) string {
	parts := strings.Split(cols, ",")
	for i, c := range parts {
		parts[i] = prefix + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}

// ClaimBroadcastPenerima marks a queued row as being sent and records the
// random gap that must pass before the device sends again.
func (q *Queries) ClaimBroadcastPenerima(ctx context.Context, id, jeda int64, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcast_penerima SET status = 'mengirim', percobaan = percobaan + 1, jeda_detik = ?, dicoba_at = ?, updated_at = ?,
		kunci = CASE WHEN kunci = '' THEN 'bc-' || broadcast_id || '-' || id || '-' || (percobaan + 1) ELSE kunci END
		WHERE id = ? AND status = 'antre'`, jeda, now.UTC(), now.UTC(), id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

type BroadcastHasilParams struct {
	ID                             int64
	Status, RequestID, WaMessageID string
	Alasan                         string
	TerkirimAt                     sql.NullTime
	Now                            time.Time
}

func (q *Queries) SetBroadcastPenerimaHasil(ctx context.Context, p BroadcastHasilParams) error {
	_, err := q.db.ExecContext(ctx, `UPDATE broadcast_penerima SET status = ?, request_id = CASE WHEN ? != '' THEN ? ELSE request_id END,
		wa_message_id = ?, alasan = ?, terkirim_at = ?, updated_at = ? WHERE id = ?`,
		p.Status, p.RequestID, p.RequestID, p.WaMessageID, p.Alasan, p.TerkirimAt, p.Now.UTC(), p.ID)
	return err
}

// RequeueBroadcastPenerima puts a row back in the queue when nothing was sent.
// dicoba_at is kept so the random gap still applies.
func (q *Queries) RequeueBroadcastPenerima(ctx context.Context, id int64, alasan string, now time.Time) error {
	_, err := q.db.ExecContext(ctx, `UPDATE broadcast_penerima SET status = 'antre', alasan = ?, updated_at = ? WHERE id = ?`, alasan, now.UTC(), id)
	return err
}

// ListBroadcastMacet returns rows left in 'mengirim' since before t.
func (q *Queries) ListBroadcastMacet(ctx context.Context, before time.Time) ([]BroadcastPenerima, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT `+penerimaCols+` FROM broadcast_penerima WHERE status = 'mengirim' AND updated_at < ?`, before.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BroadcastPenerima{}
	for rows.Next() {
		p, err := scanPenerima(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ResendBroadcastGagal queues failed rows of a broadcast again.
func (q *Queries) ResendBroadcastGagal(ctx context.Context, broadcastID int64, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcast_penerima SET status = 'antre', kunci = '', alasan = 'dikirim ulang: ' || alasan, updated_at = ?
		WHERE broadcast_id = ? AND status = 'gagal'`, now.UTC(), broadcastID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CancelBroadcastAntreNomor cancels the queued rows of the given phones only.
func (q *Queries) CancelBroadcastAntreNomor(ctx context.Context, broadcastID int64, phones []string, alasan string, now time.Time) (int64, error) {
	if len(phones) == 0 { // inStr adds no condition for an empty list
		return 0, nil
	}
	args := []any{alasan, now.UTC(), broadcastID}
	cond := inStr("phone", phones, &args)
	res, err := q.db.ExecContext(ctx, `UPDATE broadcast_penerima SET status = 'dibatalkan', alasan = ?, updated_at = ?
		WHERE broadcast_id = ? AND status = 'antre'`+cond, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (q *Queries) CancelBroadcastAntre(ctx context.Context, broadcastID int64, alasan string, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcast_penerima SET status = 'dibatalkan', alasan = ?, updated_at = ? WHERE broadcast_id = ? AND status = 'antre'`,
		alasan, now.UTC(), broadcastID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// MarkBroadcastDibalas records a reply on recipients of that phone that got
// a broadcast since t and have no reply yet.
func (q *Queries) MarkBroadcastDibalas(ctx context.Context, phone string, since, now time.Time) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE broadcast_penerima SET dibalas_at = ?, updated_at = ? WHERE phone = ? AND dibalas_at IS NULL
		AND status IN ('terkirim', 'tidak_pasti') AND terkirim_at >= ?`, now.UTC(), now.UTC(), phone, since.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// BroadcastKontakLeadDiblokir reports whether a lead asked not to be contacted.
func (q *Queries) BroadcastKontakLeadDiblokir(ctx context.Context, leadID int64) (bool, error) {
	var n int64
	err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM leads WHERE id = ? AND (status = 'do_not_contact' OR followup_permission = 'no')`, leadID).Scan(&n)
	return n > 0, err
}

// --- Opt-out ------------------------------------------------------------------------

func (q *Queries) IsBroadcastOptout(ctx context.Context, phone string) (bool, error) {
	var n int64
	err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM broadcast_optout WHERE phone = ?`, phone).Scan(&n)
	return n > 0, err
}

// AddBroadcastOptout inserts a phone; an existing entry is kept as is.
func (q *Queries) AddBroadcastOptout(ctx context.Context, o BroadcastOptout) (int64, error) {
	res, err := q.db.ExecContext(ctx, `INSERT OR IGNORE INTO broadcast_optout (phone, sumber, alasan, dicatat_oleh, created_at) VALUES (?, ?, ?, ?, ?)`,
		o.Phone, o.Sumber, o.Alasan, o.DicatatOleh, o.CreatedAt.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (q *Queries) DeleteBroadcastOptout(ctx context.Context, phone string) (int64, error) {
	res, err := q.db.ExecContext(ctx, `DELETE FROM broadcast_optout WHERE phone = ?`, phone)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (q *Queries) ListBroadcastOptout(ctx context.Context, limit int64) ([]BroadcastOptout, int64, error) {
	var total int64
	if err := q.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM broadcast_optout`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT phone, sumber, alasan, dicatat_oleh, created_at FROM broadcast_optout ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []BroadcastOptout{}
	for rows.Next() {
		var o BroadcastOptout
		if err := rows.Scan(&o.Phone, &o.Sumber, &o.Alasan, &o.DicatatOleh, &o.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, o)
	}
	return out, total, rows.Err()
}

// ListBroadcastBelumPasti returns text rows GOWA has not confirmed yet, to ask
// GOWA for their final state.
func (q *Queries) ListBroadcastBelumPasti(ctx context.Context, deviceID string, sejak, before time.Time, limit int64) ([]BroadcastPenerima, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT `+prefixCols("p.", penerimaCols)+` FROM broadcast_penerima p JOIN broadcasts b ON b.id = p.broadcast_id
		WHERE b.device_id = ? AND p.status = 'tidak_pasti' AND p.request_id != '' AND p.dicoba_at >= ? AND p.updated_at < ?
		ORDER BY p.updated_at LIMIT ?`, deviceID, sejak.UTC(), before.UTC(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BroadcastPenerima{}
	for rows.Next() {
		p, err := scanPenerima(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (q *Queries) TouchBroadcastPenerima(ctx context.Context, id int64, now time.Time) error {
	_, err := q.db.ExecContext(ctx, `UPDATE broadcast_penerima SET updated_at = ? WHERE id = ?`, now.UTC(), id)
	return err
}
