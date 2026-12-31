package services

// Broadcast WhatsApp planning tools (menu Broadcast, /app/broadcast). Roles
// mirror routes.BroadcastRoles (cs, super_admin). The AI writes drafts, copy,
// variations, schedules and follow-up sequences, and may submit them; nothing
// is sent to recipients until a person presses Setujui in the dashboard. The
// AI cannot change the sending settings (gap, daily limit, hours), remove
// numbers from the stop list, resume a paused broadcast, or resend failures.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/maulanashalihin/laju-go/app/models"
	"github.com/maulanashalihin/laju-go/app/queries"
)

var aiRolesBroadcast = []string{"cs", "super_admin"}

// SetLayananBroadcast attaches the broadcast service; nil = the broadcast tools are not offered.
func (s *AIAgentService) SetLayananBroadcast(bc *BroadcastService) {
	s.bc = bc
	s.tools = s.buildTools()
}

func aiPembuatBroadcast(p *models.AIPrincipal) models.BroadcastPembuat {
	return models.BroadcastPembuat{UserID: p.UserID, TokenID: p.TokenID}
}

func aiLinkBroadcast(p *models.AIPrincipal, id int64) string {
	return aiLink(p, fmt.Sprintf("/app/broadcast/%d", id))
}

// --- schema ------------------------------------------------------------------------

func aiArrProp(desc string, items map[string]any) map[string]any {
	return map[string]any{"type": "array", "description": desc, "items": items}
}

func aiObjProp(desc string, props map[string]any) map[string]any {
	return map[string]any{"type": "object", "description": desc, "properties": props, "additionalProperties": false}
}

var aiTipeKelasSantri = []string{"Reguler", "Private", "Semi Private", queries.BroadcastTipeBelumDiisi}

var aiBroadcastFilterSchema = aiObjProp("Siapa penerimanya. Minimal satu kelompok dengan aktif=true. Daftar kosong = semua. "+
	"Nomor dobel dipakai sekali (peserta > santri > lead); nomor di daftar berhenti, lead do_not_contact / izin follow-up 'no' selalu dikeluarkan.", map[string]any{
	"lead": aiObjProp("Lead CRM.", map[string]any{
		"aktif":       aiProp("boolean", "true = sertakan lead."),
		"sumber_ids":  aiArrProp("id sumber lead (referensi_broadcast.filter.sumber).", map[string]any{"type": "integer"}),
		"program_ids": aiArrProp("id program yang diminati (referensi_broadcast.filter.program).", map[string]any{"type": "integer"}),
		"tahap":       aiArrProp("Tahap lead.", map[string]any{"type": "string", "enum": []string{"baru", "discovery", "rekomendasi", "form_dikirim", "data_terisi", "info_bayar_dikirim", "bukti_masuk", "terverifikasi"}}),
		"status":      aiArrProp("Status lead (umumnya [\"open\"]).", map[string]any{"type": "string", "enum": []string{"open", "won", "lost"}}),
		"label_ids":   aiArrProp("id label lead (referensi_broadcast.filter.label).", map[string]any{"type": "integer"}),
		"gender":      aiEnumProp("L, P, atau kosong = semua.", "", "L", "P"),
		"chat_hari":   aiIntProp("Hanya lead yang chat dalam N hari terakhir (0 = kapan saja).", 0, 3650),
		"masuk_dari":   aiProp("string", "Hanya lead yang pertama masuk (chat pertama) mulai tanggal ini, YYYY-MM-DD WIB. Kosong = tanpa batas."),
		"masuk_sampai": aiProp("string", "Hanya lead yang pertama masuk sampai tanggal ini (termasuk), YYYY-MM-DD WIB. Kosong = tanpa batas. Satu hari: isi sama dengan masuk_dari."),
	}),
	"santri": aiObjProp("Santri.", map[string]any{
		"aktif":  aiProp("boolean", "true = sertakan santri."),
		"status": aiArrProp("Status santri.", map[string]any{"type": "string", "enum": []string{"aktif", "cuti", "nonaktif", "tidak_lanjut"}}),
		"tipe":   aiArrProp("Tipe kelas santri saat ini. Kosong = semua.", map[string]any{"type": "string", "enum": aiTipeKelasSantri}),
		"gender": aiEnumProp("L, P, atau kosong = semua.", "", "L", "P"),
	}),
	"peserta": aiObjProp("Peserta program pendek (order produk aktif).", map[string]any{
		"aktif":       aiProp("boolean", "true = sertakan peserta."),
		"program_ids": aiArrProp("id program pendek (referensi_broadcast.filter.program_pendek). Kosong = semua.", map[string]any{"type": "integer"}),
		"ijazah": aiProp("boolean", "true = hanya peserta lulus yang belum mengisi data ijazah dan belum dikirimi link-nya. Wajib program_ids, tanpa kelompok lain, dan tiap variasi memuat {link_ijazah}."),
		"ijazah_unduh": aiProp("boolean", "true = hanya peserta yang ijazahnya sudah bisa diunduh dan belum dikirimi link unduh. Syaratnya sama dengan ijazah; jangan dipakai bersamaan."),
	}),
})

var aiBroadcastVarianSchema = aiArrProp("1–5 variasi isi pesan (maks 4000 karakter); tiap penerima dapat satu variasi acak. "+
	"Placeholder: {nama} (nama panggilan penerima), {program}, dan {link_ijazah} (khusus filter peserta.ijazah / ijazah_unduh). Teks STOP ditambahkan otomatis bila sertakan_stop.", map[string]any{"type": "string"})

func aiBroadcastDrafProps() map[string]any {
	return map[string]any{
		"judul":                   aiProp("string", "Judul internal (maks 120 karakter), tidak dikirim ke penerima."),
		"device_id":               aiProp("string", "Device GOWA pengirim dari referensi_broadcast.perangkat. Boleh kosong bila hanya ada satu."),
		"varian":                  aiBroadcastVarianSchema,
		"filter":                  aiBroadcastFilterSchema,
		"sertakan_stop":           aiProp("boolean", "Tambahkan teks cara berhenti (default true)."),
		"kecualikan_hari":         aiIntProp("Lewati nomor yang sudah menerima broadcast dalam N hari terakhir (0–365, default 0).", 0, 365),
		"mulai_at":                aiProp("string", "Jadwal mulai YYYY-MM-DDTHH:MM WIB. Kosong = segera setelah disetujui."),
		"media_dari_broadcast_id": aiIntProp("Lampirkan salinan gambar/video/file dari broadcast lain (daftar_media_broadcast).", 0, math.MaxInt64),
	}
}

func aiBroadcastRangkaianProps() map[string]any {
	return map[string]any{
		"judul":           aiProp("string", "Judul rangkaian (maks 100 karakter); tiap langkah diberi judul \"<judul> · langkah N\"."),
		"device_id":       aiProp("string", "Device GOWA pengirim untuk semua langkah."),
		"filter":          aiBroadcastFilterSchema,
		"sertakan_stop":   aiProp("boolean", "Tambahkan teks cara berhenti (default true)."),
		"kecualikan_hari": aiIntProp("Lewati nomor yang menerima broadcast lain dalam N hari terakhir (0–365).", 0, 365),
		"mulai_at":        aiProp("string", "Mulai langkah 1, YYYY-MM-DDTHH:MM WIB. Kosong = segera setelah disetujui."),
		"berhenti": aiObjProp("Kapan follow-up berhenti per penerima (default semua true). STOP/opt-out selalu menghentikan.", map[string]any{
			"dibalas":      aiProp("boolean", "Berhenti bila penerima sudah membalas / chat lagi."),
			"pindah_tahap": aiProp("boolean", "Berhenti bila tahap atau status lead berubah sejak rangkaian dimulai."),
			"closing":      aiProp("boolean", "Berhenti bila lead sudah won."),
		}),
		"langkah": aiArrProp("2–8 langkah berurutan ke audiens yang sama.", aiObjProp("Satu langkah.", map[string]any{
			"jeda_hari":               aiIntProp("Hari setelah langkah sebelumnya terkirim ke orang yang sama (1–60; langkah 1 diabaikan).", 0, 60),
			"varian":                  aiBroadcastVarianSchema,
			"media_dari_broadcast_id": aiIntProp("Lampiran disalin dari broadcast lain.", 0, math.MaxInt64),
		})),
	}
}

// --- argumen -------------------------------------------------------------------------

type aiBCDraf struct {
	Judul          string                  `json:"judul"`
	DeviceID       string                  `json:"device_id"`
	Varian         []string                `json:"varian"`
	Filter         *models.BroadcastFilter `json:"filter"`
	SertakanStop   *bool                   `json:"sertakan_stop"`
	KecualikanHari int64                   `json:"kecualikan_hari"`
	MulaiAt        string                  `json:"mulai_at"`
	MediaDari      int64                   `json:"media_dari_broadcast_id"`
}

type aiBCRangkaian struct {
	Judul          string                  `json:"judul"`
	DeviceID       string                  `json:"device_id"`
	Filter         *models.BroadcastFilter `json:"filter"`
	SertakanStop   *bool                   `json:"sertakan_stop"`
	KecualikanHari int64                   `json:"kecualikan_hari"`
	MulaiAt        string                  `json:"mulai_at"`
	Berhenti       *struct {
		Dibalas     *bool `json:"dibalas"`
		PindahTahap *bool `json:"pindah_tahap"`
		Closing     *bool `json:"closing"`
	} `json:"berhenti"`
	Langkah []models.BroadcastLangkahInput `json:"langkah"`
}

// aiDecode reads a JSON value strictly (unknown fields are an error, so a
// misspelled filter key never silently widens the audience).
func aiDecode(raw json.RawMessage, label string, out any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return aiArgErr("%s tidak valid: %s", label, strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

func boolDef(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

func (s *AIAgentService) aiDeviceBroadcast(id string) (string, error) {
	if id = strings.TrimSpace(id); id != "" {
		return id, nil
	}
	if len(s.bc.urutan) == 1 {
		return s.bc.urutan[0], nil
	}
	return "", aiArgErr("device_id wajib diisi; pilih dari referensi_broadcast.perangkat")
}

func (s *AIAgentService) aiDrafInput(d aiBCDraf, label string) (BroadcastDrafAI, error) {
	if d.Filter == nil {
		return BroadcastDrafAI{}, aiArgErr("%sfilter wajib diisi", label)
	}
	dev, err := s.aiDeviceBroadcast(d.DeviceID)
	if err != nil {
		return BroadcastDrafAI{}, err
	}
	return BroadcastDrafAI{Input: models.BroadcastInput{Judul: d.Judul, DeviceID: dev, Varian: d.Varian, Filter: *d.Filter,
		SertakanStop: boolDef(d.SertakanStop, true), KecualikanHari: d.KecualikanHari, MulaiAt: d.MulaiAt}, MediaDariBroadcastID: d.MediaDari}, nil
}

func (s *AIAgentService) aiRangkaianInput(r aiBCRangkaian, label string) (models.BroadcastRangkaianInput, error) {
	if r.Filter == nil {
		return models.BroadcastRangkaianInput{}, aiArgErr("%sfilter wajib diisi", label)
	}
	dev, err := s.aiDeviceBroadcast(r.DeviceID)
	if err != nil {
		return models.BroadcastRangkaianInput{}, err
	}
	in := models.BroadcastRangkaianInput{Judul: r.Judul, DeviceID: dev, Filter: *r.Filter, SertakanStop: boolDef(r.SertakanStop, true),
		KecualikanHari: r.KecualikanHari, MulaiAt: r.MulaiAt, Langkah: r.Langkah,
		Berhenti: models.BroadcastBerhenti{Dibalas: true, PindahTahap: true, Closing: true}}
	if r.Berhenti != nil {
		in.Berhenti = models.BroadcastBerhenti{Dibalas: boolDef(r.Berhenti.Dibalas, true), PindahTahap: boolDef(r.Berhenti.PindahTahap, true),
			Closing: boolDef(r.Berhenti.Closing, true)}
	}
	return in, nil
}

// aiErrBroadcast maps broadcast errors to messages the AI can act on.
func aiErrBroadcast(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrBroadcastStatus):
		return aiArgErr("status broadcast tidak mengizinkan aksi ini (cek status dengan daftar_broadcast)")
	case errors.Is(err, ErrBroadcastNoDevice):
		return aiArgErr("device tidak tersedia untuk broadcast; pilih dari referensi_broadcast.perangkat")
	}
	return aiErrLayanan(err)
}

func aiStatusBroadcast(b models.BroadcastRingkas) string {
	if b.Status == "draf" {
		switch b.Persetujuan {
		case "menunggu":
			return "menunggu_persetujuan"
		case "ditolak":
			return "ditolak"
		}
	}
	return b.Status
}

func aiRingkasBroadcast(p *models.AIPrincipal, b models.BroadcastRingkas) map[string]any {
	item := map[string]any{
		"id": b.ID, "judul": b.Judul, "status": aiStatusBroadcast(b), "device_id": b.DeviceID, "dibuat_lewat_ai": b.AI,
		"pembuat": b.Pembuat, "dibuat": b.CreatedAt, "mulai": b.MulaiAt, "selesai": b.SelesaiAt,
		"jumlah_penerima": b.Jumlah, "per_status": b.PerStatus, "dibalas": b.Dibalas, "media": b.MediaJenis,
		"link": aiLinkBroadcast(p, b.ID),
	}
	if b.RangkaianID > 0 {
		item["rangkaian_id"], item["langkah_ke"], item["jeda_hari"] = b.RangkaianID, b.LangkahKe, b.JedaHari
	}
	return item
}

// --- tools ------------------------------------------------------------------------------

func (s *AIAgentService) broadcastTools() []AITool {
	if s.bc == nil {
		return nil
	}
	persetujuan := " Draf buatan AI TIDAK terkirim sebelum manusia menekan Setujui di halaman broadcast."
	return []AITool{
		{
			Name:  "referensi_broadcast",
			Title: "Referensi Broadcast WhatsApp",
			Description: "Bahan merencanakan broadcast: device pengirim dan pemakaian hari ini, pengaturan kirim (jeda acak, batas harian per nomor, jam kirim, teks STOP; " +
				"hanya baca), pilihan filter (sumber, program, program pendek, label beserta id), placeholder, batas, dan data program + produk CRM aktif " +
				"(keterangan, harga, varian harga, batch dan tanggal mulai) untuk menulis copy. Pakai PERTAMA sebelum membuat draf.",
			InputSchema: aiSchema(map[string]any{}),
			Roles:       aiRolesBroadcast,
			run:         s.toolReferensiBroadcast,
		},
		{
			Name:  "cek_audiens_broadcast",
			Title: "Cek audiens broadcast",
			Description: "Hitung penerima dari filter tanpa membuat apa pun: total setelah dedupe, per jenis (lead/santri/peserta), yang dikeluarkan " +
				"(dobel, daftar berhenti, baru menerima broadcast, tanpa nomor), estimasi hari kirim dengan batas harian, dan contoh nama.",
			InputSchema: aiSchema(map[string]any{
				"filter":          aiBroadcastFilterSchema,
				"kecualikan_hari": aiIntProp("Lewati nomor yang menerima broadcast dalam N hari terakhir.", 0, 365),
			}, "filter"),
			Roles: aiRolesBroadcast,
			run:   s.toolCekAudiensBroadcast,
		},
		{
			Name:  "daftar_broadcast",
			Title: "Daftar broadcast",
			Description: "100 broadcast terbaru seperti halaman Broadcast: status (draf, menunggu_persetujuan, ditolak, terjadwal, berjalan, dijeda, selesai, dibatalkan), " +
				"dibuat lewat AI atau tidak, jadwal, jumlah penerima per status, jumlah dibalas, dan rangkaian/langkah.",
			InputSchema: aiSchema(map[string]any{
				"status":       aiEnumProp("Saring status.", "draf", "menunggu_persetujuan", "ditolak", "terjadwal", "berjalan", "dijeda", "selesai", "dibatalkan"),
				"rangkaian_id": aiIntProp("Saring satu rangkaian follow-up.", 1, math.MaxInt64),
			}),
			Roles: aiRolesBroadcast,
			run:   s.toolDaftarBroadcast,
		},
		{
			Name:  "laporan_broadcast",
			Title: "Laporan broadcast",
			Description: "Hasil satu broadcast untuk merencanakan berikutnya: isi variasi, filter, status persetujuan, jumlah per status, dibalas, hasil per variasi " +
				"(terkirim & dibalas), alasan dilewati/gagal, lead yang bayar terverifikasi dan closing setelah menerima pesan, langkah rangkaian, " +
				"dan (opsional) daftar penerima per status.",
			InputSchema: aiSchema(map[string]any{
				"id":              aiIntProp("id broadcast.", 1, math.MaxInt64),
				"penerima_status": aiEnumProp("Tampilkan penerima dengan status ini (50 per halaman).", "antre", "terkirim", "gagal", "tidak_pasti", "dilewati", "dibatalkan", "dibalas", "semua"),
				"halaman":         aiIntProp("Halaman daftar penerima (default 1).", 1, 1000),
			}, "id"),
			Roles: aiRolesBroadcast,
			run:   s.toolLaporanBroadcast,
		},
		{
			Name:        "daftar_media_broadcast",
			Title:       "Daftar lampiran broadcast",
			Description: "Gambar, video, dan file yang sudah diunggah di broadcast sebelumnya (50 terbaru). Pakai broadcast_id-nya di media_dari_broadcast_id untuk melampirkan salinannya.",
			InputSchema: aiSchema(map[string]any{}),
			Roles:       aiRolesBroadcast,
			run:         s.toolDaftarMediaBroadcast,
		},
		{
			Name:  "buat_draf_broadcast",
			Title: "Buat draf broadcast",
			Description: "TULIS. Buat satu draf broadcast: copy dan variasi, filter penerima, jadwal, lampiran. ajukan=true langsung mengajukan ke manusia." + persetujuan +
				" Cek audiens dulu dengan cek_audiens_broadcast.",
			InputSchema: aiSchema(func() map[string]any {
				p := aiBroadcastDrafProps()
				p["ajukan"] = aiProp("boolean", "true = ajukan untuk disetujui (default false = draf saja).")
				return p
			}(), "judul", "varian", "filter"),
			Roles: aiRolesBroadcast,
			Write: true,
			run:   s.toolBuatDrafBroadcast,
		},
		{
			Name:  "ubah_draf_broadcast",
			Title: "Ubah draf broadcast",
			Description: "TULIS. Ubah draf broadcast yang Anda (pengguna token ini) buat lewat AI dan belum diajukan / sudah ditarik / ditolak. Field yang tidak dikirim tetap. " +
				"Untuk langkah rangkaian: filter & jadwal mengikuti langkah 1; jeda_hari untuk langkah 2 dst.",
			InputSchema: aiSchema(func() map[string]any {
				p := aiBroadcastDrafProps()
				p["id"] = aiIntProp("id draf.", 1, math.MaxInt64)
				p["jeda_hari"] = aiIntProp("Langkah rangkaian ke-2 dst: hari setelah langkah sebelumnya.", 1, 60)
				p["hapus_media"] = aiProp("boolean", "true = buang lampiran.")
				return p
			}(), "id"),
			Roles:       aiRolesBroadcast,
			Write:       true,
			Destructive: true,
			run:         s.toolUbahDrafBroadcast,
		},
		{
			Name:  "buat_rangkaian_followup",
			Title: "Buat rangkaian follow-up berjenjang",
			Description: "TULIS. Buat rangkaian follow-up 2–8 langkah ke audiens yang sama (mis. H+0, H+2, H+5). Audiens dibekukan saat disetujui; langkah berikutnya " +
				"dikirim jeda_hari setelah langkah sebelumnya terkirim ke orang itu, dan berhenti per orang bila membalas, pindah tahap, closing, atau STOP." + persetujuan,
			InputSchema: aiSchema(func() map[string]any {
				p := aiBroadcastRangkaianProps()
				p["ajukan"] = aiProp("boolean", "true = ajukan semua langkah untuk disetujui.")
				return p
			}(), "judul", "filter", "langkah"),
			Roles: aiRolesBroadcast,
			Write: true,
			run:   s.toolBuatRangkaianBroadcast,
		},
		{
			Name:  "rencana_kampanye_broadcast",
			Title: "Rencana kampanye broadcast",
			Description: "TULIS. Buat beberapa draf sekaligus dalam satu kali: sampai 10 broadcast (mis. beberapa hari / segmen berbeda) dan sampai 3 rangkaian follow-up. " +
				"Semua dibuat atau tidak sama sekali." + persetujuan,
			InputSchema: aiSchema(map[string]any{
				"broadcast": aiArrProp("Broadcast tunggal.", aiObjProp("Satu broadcast.", aiBroadcastDrafProps())),
				"rangkaian": aiArrProp("Rangkaian follow-up.", aiObjProp("Satu rangkaian.", aiBroadcastRangkaianProps())),
				"ajukan":    aiProp("boolean", "true = ajukan semuanya untuk disetujui."),
			}),
			Roles: aiRolesBroadcast,
			Write: true,
			run:   s.toolRencanaKampanyeBroadcast,
		},
		{
			Name:        "ajukan_broadcast",
			Title:       "Ajukan broadcast untuk disetujui",
			Description: "TULIS. Ajukan draf buatan AI (untuk langkah rangkaian: seluruh rangkaian) agar disetujui manusia. Audiens harus tidak kosong." + persetujuan,
			InputSchema: aiSchema(map[string]any{"id": aiIntProp("id draf.", 1, math.MaxInt64)}, "id"),
			Roles:       aiRolesBroadcast,
			Write:       true,
			run:         s.toolAjukanBroadcast,
		},
		{
			Name:        "tarik_pengajuan_broadcast",
			Title:       "Tarik pengajuan broadcast",
			Description: "TULIS. Tarik draf buatan AI yang sedang menunggu persetujuan agar bisa diubah lagi.",
			InputSchema: aiSchema(map[string]any{"id": aiIntProp("id draf.", 1, math.MaxInt64)}, "id"),
			Roles:       aiRolesBroadcast,
			Write:       true,
			run:         s.toolTarikPengajuanBroadcast,
		},
		{
			Name:        "hapus_draf_broadcast",
			Title:       "Hapus draf broadcast",
			Description: "TULIS. Hapus draf buatan AI milik pengguna token ini yang tidak sedang menunggu persetujuan (langkah rangkaian: seluruh rangkaian draf).",
			InputSchema: aiSchema(map[string]any{"id": aiIntProp("id draf.", 1, math.MaxInt64)}, "id"),
			Roles:       aiRolesBroadcast,
			Write:       true,
			Destructive: true,
			run:         s.toolHapusDrafBroadcast,
		},
		{
			Name:  "kirim_tes_broadcast",
			Title: "Kirim tes broadcast ke nomor sendiri",
			Description: "TULIS. Kirim variasi pertama satu broadcast (dengan lampiran) HANYA ke nomor tes pemilik token, yaitu nomor terakhir yang ia pakai di tombol Kirim tes dashboard. " +
				"Maks 10 kali per jam. Tidak bisa ke nomor lain.",
			InputSchema: aiSchema(map[string]any{
				"id":   aiIntProp("id broadcast.", 1, math.MaxInt64),
				"nama": aiProp("string", "Nama contoh untuk {nama} (default \"Kak\")."),
			}, "id"),
			Roles: aiRolesBroadcast,
			Write: true,
			run:   s.toolKirimTesBroadcast,
		},
		{
			Name:  "jeda_broadcast",
			Title: "Jeda atau batalkan broadcast",
			Description: "TULIS. Jeda (aksi=jeda) atau batalkan (aksi=batalkan, sisa antrean tidak dikirim) broadcast yang terjadwal/berjalan. " +
				"semua_langkah=true menerapkan ke seluruh rangkaian. Melanjutkan broadcast yang dijeda hanya bisa oleh manusia di dashboard.",
			InputSchema: aiSchema(map[string]any{
				"id":            aiIntProp("id broadcast.", 1, math.MaxInt64),
				"aksi":          aiEnumProp("jeda atau batalkan.", "jeda", "batalkan"),
				"semua_langkah": aiProp("boolean", "true = semua langkah rangkaian."),
			}, "id", "aksi"),
			Roles:       aiRolesBroadcast,
			Write:       true,
			Destructive: true,
			run:         s.toolJedaBroadcast,
		},
	}
}

func (s *AIAgentService) toolReferensiBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	set, err := s.bc.Pengaturan(ctx)
	if err != nil {
		return nil, err
	}
	dev, err := s.bc.Perangkat(ctx)
	if err != nil {
		return nil, err
	}
	ref, err := s.bc.Referensi(ctx)
	if err != nil {
		return nil, err
	}
	prog, err := s.bc.q.BroadcastKonteksProgram(ctx)
	if err != nil {
		return nil, err
	}
	program := make([]map[string]any, 0, len(prog))
	for _, pr := range prog {
		item := map[string]any{"id": pr.ID, "nama": pr.Nama, "jenis": pr.Jenis, "keterangan": pr.Keterangan}
		if pr.Produk != "" {
			item["produk"] = map[string]any{"nama": pr.Produk, "kategori": pr.Kategori, "harga": pr.Harga, "aktif": pr.ProdukAktif}
			if len(pr.Varian) > 0 {
				v := make([]map[string]any, 0, len(pr.Varian))
				for _, x := range pr.Varian {
					v = append(v, map[string]any{"nama": x.Nama, "harga": x.Harga})
				}
				item["varian_harga"] = v
			}
		}
		if pr.Batch != "" {
			item["batch"] = map[string]any{"nama": pr.Batch, "mulai": aiWIBNull(pr.BatchMulai), "selesai": aiWIBNull(pr.BatchAkhir)}
		}
		program = append(program, item)
	}
	return map[string]any{
		"perangkat":   dev,
		"pengaturan":  set,
		"filter":      ref,
		"tahap_lead":  []string{"baru", "discovery", "rekomendasi", "form_dikirim", "data_terisi", "info_bayar_dikirim", "bukti_masuk", "terverifikasi"},
		"status_lead": []string{"open", "won", "lost"}, "status_santri": []string{"aktif", "cuti", "nonaktif", "tidak_lanjut"},
		"tipe_kelas_santri": aiTipeKelasSantri,
		"placeholder":       map[string]string{"{nama}": "nama panggilan penerima (kosong → \"Kak\")", "{program}": "program lead / peserta; santri: \"Tahsin\" + tipe kelas, mis. \"Tahsin Private\"",
			broadcastLinkIjazah: "link pribadi ijazah tiap peserta (isi data, lalu unduh setelah disetujui); hanya dengan filter peserta.ijazah atau peserta.ijazah_unduh. Link aslinya diisi sistem saat dijadwalkan"},
		"templat_ijazah": s.bc.TemplatIjazah(),
		"batas": map[string]any{"variasi": broadcastMaxVarian, "karakter_per_pesan": broadcastMaxTeks, "langkah_rangkaian": broadcastMaxLangkah,
			"jeda_hari_maks": broadcastMaxJedaHari, "broadcast_per_rencana": broadcastMaxKampanye, "rangkaian_per_rencana": broadcastMaxRangkaian},
		"program_produk": program,
		"catatan": "Pengaturan kirim hanya bisa diubah Admin di dashboard. Semua draf AI menunggu persetujuan manusia sebelum terkirim. " +
			"Tulis copy dari keterangan program/produk; jangan mengarang harga, tanggal, atau janji yang tidak ada di data.",
		"link": aiLink(p, "/app/broadcast"),
	}, nil
}

func (s *AIAgentService) toolCekAudiensBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	var f models.BroadcastFilter
	raw := a.raw("filter")
	if raw == nil {
		return nil, aiArgErr("filter wajib diisi")
	}
	if err := aiDecode(raw, "filter", &f); err != nil {
		return nil, err
	}
	if err := tolakImporAI(f); err != nil {
		return nil, aiErrBroadcast(err)
	}
	hari, err := a.int("kecualikan_hari", 0, 0, 365)
	if err != nil {
		return nil, err
	}
	pr, err := s.bc.Pratinjau(ctx, f, hari)
	if err != nil {
		return nil, aiErrBroadcast(err)
	}
	contoh := []map[string]any{}
	for i, k := range pr.Penerima {
		if i >= 10 {
			break
		}
		nama := aiFirstName(k.Nama, "")
		if p.CanReadContact {
			nama = k.Nama
		}
		item := map[string]any{"jenis": k.Jenis, "nama": nama, "program": k.Program}
		if k.LeadID > 0 {
			item["lead_ref"] = aiLeadRef(k.LeadID)
		}
		contoh = append(contoh, item)
	}
	return map[string]any{"total": pr.Total, "per_jenis": pr.PerJenis, "dikeluarkan": map[string]int{"dobel": pr.Dobel, "daftar_berhenti": pr.Optout,
		"baru_menerima_broadcast": pr.BaruDikirim, "tanpa_nomor": pr.TanpaNomor}, "estimasi_hari_kirim": pr.EstimasiHari, "contoh": contoh}, nil
}

func (s *AIAgentService) toolDaftarBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	status := a.str("status")
	rid, err := a.int("rangkaian_id", 0, 0, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	list, err := s.bc.Daftar(ctx)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, b := range list {
		if status != "" && aiStatusBroadcast(b) != status {
			continue
		}
		if rid > 0 && b.RangkaianID != rid {
			continue
		}
		out = append(out, aiRingkasBroadcast(p, b))
	}
	return map[string]any{"jumlah": len(out), "broadcast": out, "link": aiLink(p, "/app/broadcast")}, nil
}

func (s *AIAgentService) toolLaporanBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	d, err := s.bc.Detail(ctx, id)
	if err != nil {
		return nil, aiErrBroadcast(err)
	}
	l, err := s.bc.Laporan(ctx, id)
	if err != nil {
		return nil, aiErrBroadcast(err)
	}
	out := aiRingkasBroadcast(p, d.BroadcastRingkas)
	if n := len(d.Filter.Kecuali); n > 0 {
		// Raw phone numbers: only the count leaves the dashboard.
		out["nomor_dihapus_manual"], d.Filter.Kecuali = n, nil
	}
	out["varian"], out["filter"], out["sertakan_stop"], out["kecualikan_hari"] = d.Varian, d.Filter, d.SertakanStop, d.KecualikanHari
	if d.MediaNama != "" {
		out["lampiran"] = map[string]any{"nama": d.MediaNama, "jenis": d.MediaJenis, "ukuran": d.MediaUkuran}
	}
	if d.AITokenNama != "" {
		out["token_ai"] = d.AITokenNama
	}
	out["persetujuan"] = map[string]any{"diajukan": d.DiajukanAt, "diputuskan_oleh": d.DisetujuiOleh, "diputuskan": d.DisetujuiAt, "alasan_tolak": d.DitolakAlasan}
	out["per_varian"], out["alasan_dilewati_gagal"] = l.PerVarian, l.AlasanGagal
	out["lead"] = map[string]any{"penerima_lead_terkirim": l.PenerimaLead, "bayar_terverifikasi_setelahnya": l.BayarSetelah, "closing_setelahnya": l.Closing}
	if d.Rangkaian != nil {
		langkah := []map[string]any{}
		for _, x := range d.Rangkaian.Langkah {
			langkah = append(langkah, aiRingkasBroadcast(p, x))
		}
		out["rangkaian"] = map[string]any{"id": d.Rangkaian.ID, "judul": d.Rangkaian.Judul, "berhenti": d.Rangkaian.Berhenti, "langkah": langkah}
	}
	if st := a.str("penerima_status"); st != "" {
		hal, err := a.int("halaman", 1, 1, 1000)
		if err != nil {
			return nil, err
		}
		if st == "semua" {
			st = ""
		}
		list, total, err := s.bc.Penerima(ctx, id, st, "", hal)
		if err != nil {
			return nil, aiErrBroadcast(err)
		}
		rows := []map[string]any{}
		for _, r := range list {
			nama := aiFirstName(r.Nama, "")
			if p.CanReadContact {
				nama = r.Nama
			}
			item := map[string]any{"jenis": r.Jenis, "nama": nama, "program": r.Program, "status": r.Status, "alasan": r.Alasan,
				"varian_ke": r.VarianKe, "terkirim": r.TerkirimAt, "dibalas": r.DibalasAt}
			if p.CanReadContact {
				item["no_wa"] = r.Phone
			}
			if r.LeadID > 0 {
				item["lead_ref"] = aiLeadRef(r.LeadID)
			}
			rows = append(rows, item)
		}
		out["penerima"] = map[string]any{"total": total, "halaman": hal, "per_halaman": 50, "data": rows}
	}
	return out, nil
}

func (s *AIAgentService) toolDaftarMediaBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	list, err := s.bc.DaftarMedia(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"jumlah": len(list), "media": list}, nil
}

func (s *AIAgentService) toolBuatDrafBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	var d aiBCDraf
	m := map[string]any{}
	for k, v := range a.m {
		if k != "ajukan" {
			m[k] = v
		}
	}
	raw, _ := json.Marshal(m)
	if err := aiDecode(raw, "argumen", &d); err != nil {
		return nil, err
	}
	in, err := s.aiDrafInput(d, "")
	if err != nil {
		return nil, err
	}
	ajukan := a.bool("ajukan")
	if ajukan {
		if err := s.aiCekAudiensAda(ctx, in.Input.Filter, in.Input.KecualikanHari); err != nil {
			return nil, err
		}
	}
	id, err := s.bc.BuatDrafAI(ctx, in, aiPembuatBroadcast(p), ajukan)
	if err != nil {
		return nil, aiErrBroadcast(err)
	}
	status := "draf"
	if ajukan {
		status = "menunggu_persetujuan"
	}
	return map[string]any{"ok": true, "id": id, "status": status, "link": aiLinkBroadcast(p, id),
		"catatan": "Belum ada pesan terkirim. Minta pengguna membuka link dan menekan Setujui bila sudah sesuai."}, nil
}

func (s *AIAgentService) aiCekAudiensAda(ctx context.Context, f models.BroadcastFilter, hari int64) error {
	pr, err := s.bc.Pratinjau(ctx, f, hari)
	if err != nil {
		return aiErrBroadcast(err)
	}
	if pr.Total == 0 {
		return aiArgErr("audiens kosong untuk filter ini; ubah filter sebelum mengajukan")
	}
	return nil
}

func (s *AIAgentService) toolUbahDrafBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	d, err := s.bc.Detail(ctx, id)
	if err != nil {
		return nil, aiErrBroadcast(err)
	}
	in := models.BroadcastInput{Judul: a.strOr("judul", d.Judul), DeviceID: a.strOr("device_id", d.DeviceID), Varian: d.Varian, Filter: d.Filter,
		SertakanStop: a.boolOr("sertakan_stop", d.SertakanStop), KecualikanHari: d.KecualikanHari, MulaiAt: a.strOr("mulai_at", d.MulaiInput), JedaHari: d.JedaHari}
	if a.ada("varian") {
		if in.Varian, err = a.strList("varian"); err != nil {
			return nil, err
		}
	}
	if a.ada("filter") {
		var f models.BroadcastFilter
		if err := aiDecode(a.raw("filter"), "filter", &f); err != nil {
			return nil, err
		}
		in.Filter = f
	}
	if in.KecualikanHari, err = a.int("kecualikan_hari", d.KecualikanHari, 0, 365); err != nil {
		return nil, err
	}
	if in.JedaHari, err = a.int("jeda_hari", d.JedaHari, 0, 60); err != nil {
		return nil, err
	}
	media, err := a.int("media_dari_broadcast_id", 0, 0, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	if err := s.bc.UbahDrafAI(ctx, id, in, media, a.bool("hapus_media"), aiPembuatBroadcast(p)); err != nil {
		return nil, aiErrBroadcast(err)
	}
	return map[string]any{"ok": true, "id": id, "link": aiLinkBroadcast(p, id)}, nil
}

func (s *AIAgentService) toolBuatRangkaianBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	var r aiBCRangkaian
	m := map[string]any{}
	for k, v := range a.m {
		if k != "ajukan" {
			m[k] = v
		}
	}
	raw, _ := json.Marshal(m)
	if err := aiDecode(raw, "argumen", &r); err != nil {
		return nil, err
	}
	in, err := s.aiRangkaianInput(r, "")
	if err != nil {
		return nil, err
	}
	return s.aiSimpanRencana(ctx, p, nil, []models.BroadcastRangkaianInput{in}, a.bool("ajukan"))
}

func (s *AIAgentService) toolRencanaKampanyeBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	var bcs []aiBCDraf
	var rs []aiBCRangkaian
	if raw := a.raw("broadcast"); raw != nil {
		if err := aiDecode(raw, "broadcast", &bcs); err != nil {
			return nil, err
		}
	}
	if raw := a.raw("rangkaian"); raw != nil {
		if err := aiDecode(raw, "rangkaian", &rs); err != nil {
			return nil, err
		}
	}
	drafs := make([]BroadcastDrafAI, 0, len(bcs))
	for i, d := range bcs {
		in, err := s.aiDrafInput(d, fmt.Sprintf("broadcast ke-%d: ", i+1))
		if err != nil {
			return nil, err
		}
		drafs = append(drafs, in)
	}
	seri := make([]models.BroadcastRangkaianInput, 0, len(rs))
	for i, r := range rs {
		in, err := s.aiRangkaianInput(r, fmt.Sprintf("rangkaian ke-%d: ", i+1))
		if err != nil {
			return nil, err
		}
		seri = append(seri, in)
	}
	return s.aiSimpanRencana(ctx, p, drafs, seri, a.bool("ajukan"))
}

func (s *AIAgentService) aiSimpanRencana(ctx context.Context, p *models.AIPrincipal, drafs []BroadcastDrafAI, seri []models.BroadcastRangkaianInput, ajukan bool) (any, error) {
	if ajukan {
		for _, d := range drafs {
			if err := s.aiCekAudiensAda(ctx, d.Input.Filter, d.Input.KecualikanHari); err != nil {
				return nil, aiArgErr("%s: %s", d.Input.Judul, err.Error())
			}
		}
		for _, r := range seri {
			if err := s.aiCekAudiensAda(ctx, r.Filter, r.KecualikanHari); err != nil {
				return nil, aiArgErr("%s: %s", r.Judul, err.Error())
			}
		}
	}
	ids, rids, err := s.bc.RencanaKampanyeAI(ctx, drafs, seri, aiPembuatBroadcast(p), ajukan)
	if err != nil {
		return nil, aiErrBroadcast(err)
	}
	bc := []map[string]any{}
	for _, id := range ids {
		bc = append(bc, map[string]any{"id": id, "link": aiLinkBroadcast(p, id)})
	}
	rk := []map[string]any{}
	for _, rid := range rids {
		list, err := s.bc.q.ListBroadcastLangkah(ctx, rid)
		if err != nil {
			return nil, err
		}
		langkah := []map[string]any{}
		for _, l := range list {
			langkah = append(langkah, map[string]any{"id": l.ID, "langkah_ke": l.LangkahKe, "jeda_hari": l.JedaHari, "link": aiLinkBroadcast(p, l.ID)})
		}
		rk = append(rk, map[string]any{"rangkaian_id": rid, "langkah": langkah})
	}
	status := "draf"
	if ajukan {
		status = "menunggu_persetujuan"
	}
	return map[string]any{"ok": true, "status": status, "broadcast": bc, "rangkaian": rk,
		"catatan": "Belum ada pesan terkirim. Semua menunggu manusia menekan Setujui di dashboard (satu klik per broadcast / per rangkaian)."}, nil
}

func (s *AIAgentService) toolAjukanBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	n, err := s.bc.AjukanAI(ctx, id, aiPembuatBroadcast(p))
	if err != nil {
		return nil, aiErrBroadcast(err)
	}
	return map[string]any{"ok": true, "id": id, "status": "menunggu_persetujuan", "perkiraan_penerima": n, "link": aiLinkBroadcast(p, id),
		"catatan": "Jumlah penerima final dihitung ulang saat disetujui."}, nil
}

func (s *AIAgentService) toolTarikPengajuanBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	if err := s.bc.TarikPengajuanAI(ctx, id, aiPembuatBroadcast(p)); err != nil {
		return nil, aiErrBroadcast(err)
	}
	return map[string]any{"ok": true, "id": id, "status": "draf", "link": aiLinkBroadcast(p, id)}, nil
}

func (s *AIAgentService) toolHapusDrafBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	if err := s.bc.HapusDrafAI(ctx, id, aiPembuatBroadcast(p)); err != nil {
		return nil, aiErrBroadcast(err)
	}
	return map[string]any{"ok": true, "id": id, "dihapus": true}, nil
}

func (s *AIAgentService) toolKirimTesBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	nama, err := a.teks("nama", "nama", false, 60)
	if err != nil {
		return nil, err
	}
	state, _, err := s.bc.KirimTesAI(ctx, id, aiPembuatBroadcast(p), nama)
	if err != nil {
		return nil, aiErrBroadcast(err)
	}
	return map[string]any{"ok": true, "id": id, "dikirim_ke": "nomor tes pemilik token", "status_gowa": state}, nil
}

func (s *AIAgentService) toolJedaBroadcast(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	id, err := a.int("id", 0, 1, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	aksi, err := a.enum("aksi", "", "jeda", "batalkan")
	if err != nil || aksi == "" {
		return nil, aiArgErr("aksi wajib: jeda atau batalkan")
	}
	n, err := s.bc.JedaAtauBatalkan(ctx, id, aksi == "batalkan", a.bool("semua_langkah"))
	if err != nil {
		return nil, aiErrBroadcast(err)
	}
	return map[string]any{"ok": true, "id": id, "aksi": aksi, "broadcast_diubah": n, "link": aiLinkBroadcast(p, id)}, nil
}
