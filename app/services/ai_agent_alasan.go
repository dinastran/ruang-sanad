package services

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/maulanashalihin/laju-go/app/models"
)

// Roles that may read why santri stopped (same audience as the status pages).
var aiRolesAlasanNonaktif = []string{"super_admin", "admin_kelas", "koordinator_guru"}

const (
	aiAlasanBelumDikategorikan = "belum_dikategorikan"
	aiAlasanMaksLog            = 5000
	aiAlasanMaksContoh         = 50
	aiAlasanMaksDaftar         = 100
)

func aiKodeAlasanNonaktif() []string {
	kode := make([]string, 0, len(KategoriAlasanNonaktif))
	for _, k := range KategoriAlasanNonaktif {
		kode = append(kode, k.Kode)
	}
	return kode
}

func aiLabelAlasan(kode string) string {
	if kode == "" {
		return "Belum dikategorikan"
	}
	if l, ok := labelKategoriAlasanNonaktif(kode); ok {
		return l
	}
	return kode
}

func (s *AIAgentService) alasanTools() []AITool {
	return []AITool{{
		Name:  "rekap_alasan_nonaktif",
		Title: "Rekap alasan santri nonaktif",
		Description: "Kenapa santri berhenti (nonaktif): jumlah per kategori alasan baku, tren per bulan, dan sebaran per guru, kelas, level, " +
			"dan tipe kelas, dari riwayat perubahan status. Perubahan sebelum kategori baku dipakai muncul sebagai belum_dikategorikan, " +
			"dengan contoh teks alasannya untuk dibaca. Isi kategori untuk melihat daftar santrinya.",
		InputSchema: aiSchema(func() map[string]any {
			props := aiRangeProps()
			props["kategori"] = aiEnumProp("Tampilkan daftar santri untuk satu kategori alasan.", append(aiKodeAlasanNonaktif(), aiAlasanBelumDikategorikan)...)
			props["guru_id"] = aiIntProp("Hanya santri yang keluar dari kelas guru ini.", 1, math.MaxInt32)
			props["kelas_id"] = aiIntProp("Hanya santri yang keluar dari kelas ini.", 1, math.MaxInt32)
			return props
		}()),
		Roles: aiRolesAlasanNonaktif,
		run:   s.toolRekapAlasanNonaktif,
	}}
}

type aiAlasanHitung struct {
	total int64
	per   map[string]int64
}

func (h *aiAlasanHitung) tambah(kode string) {
	if h.per == nil {
		h.per = map[string]int64{}
	}
	h.total++
	h.per[kode]++
}

// perKategori lists counts in the standard order, uncategorized last.
func (h aiAlasanHitung) perKategori() []map[string]any {
	out := make([]map[string]any, 0)
	for _, kode := range append(aiKodeAlasanNonaktif(), "") {
		n := h.per[kode]
		if n == 0 {
			continue
		}
		k := kode
		if k == "" {
			k = aiAlasanBelumDikategorikan
		}
		out = append(out, map[string]any{"kategori": k, "label": aiLabelAlasan(kode), "jumlah": n, "persen": aiPercent(n, h.total)})
	}
	return out
}

func tambahTeks(m map[string]*aiAlasanHitung, key, kategori string) {
	if m[key] == nil {
		m[key] = &aiAlasanHitung{}
	}
	m[key].tambah(kategori)
}

func (s *AIAgentService) toolRekapAlasanNonaktif(ctx context.Context, p *models.AIPrincipal, a aiArgs) (any, error) {
	dari, sampai, err := a.dateRange(731)
	if err != nil {
		return nil, err
	}
	today := s.today()
	if dari == "" {
		awal := time.Date(today.Year(), today.Month()-5, 1, 0, 0, 0, 0, today.Location())
		dari, sampai = awal.Format("2006-01-02"), today.Format("2006-01-02")
	}
	kategori, err := a.enum("kategori", "", append(aiKodeAlasanNonaktif(), aiAlasanBelumDikategorikan)...)
	if err != nil {
		return nil, err
	}
	guruID, err := a.int("guru_id", 0, 0, math.MaxInt32)
	if err != nil {
		return nil, err
	}
	kelasID, err := a.int("kelas_id", 0, 0, math.MaxInt32)
	if err != nil {
		return nil, err
	}

	logs, err := s.querier.AIListNonaktifLog(ctx, dari, sampai, aiAlasanMaksLog+1)
	if err != nil {
		return nil, err
	}
	terpotong := len(logs) > aiAlasanMaksLog
	if terpotong {
		logs = logs[:aiAlasanMaksLog]
	}

	var semua aiAlasanHitung
	bulan := map[string]*aiAlasanHitung{}
	type grup struct {
		id   int64
		nama string
		h    aiAlasanHitung
	}
	guru, kelas := map[int64]*grup{}, map[int64]*grup{}
	level, tipe := map[string]*aiAlasanHitung{}, map[string]*aiAlasanHitung{}
	santriUnik := map[int64]bool{}
	contoh := make([]map[string]any, 0)
	daftar := make([]map[string]any, 0)
	for _, l := range logs {
		if (guruID > 0 && l.GuruID != guruID) || (kelasID > 0 && l.KelasID != kelasID) {
			continue
		}
		semua.tambah(l.Kategori)
		santriUnik[l.SantriID] = true
		bln := l.Tanggal
		if len(bln) >= 7 {
			bln = bln[:7]
		}
		if bulan[bln] == nil {
			bulan[bln] = &aiAlasanHitung{}
		}
		bulan[bln].tambah(l.Kategori)
		if guru[l.GuruID] == nil {
			guru[l.GuruID] = &grup{id: l.GuruID, nama: l.GuruNama}
		}
		guru[l.GuruID].h.tambah(l.Kategori)
		if kelas[l.KelasID] == nil {
			kelas[l.KelasID] = &grup{id: l.KelasID, nama: l.NamaKelas}
		}
		kelas[l.KelasID].h.tambah(l.Kategori)
		tambahTeks(level, l.Level, l.Kategori)
		tambahTeks(tipe, l.Tipe, l.Kategori)

		baris := map[string]any{"santri_id": l.SantriID, "nama": l.SantriNama, "tanggal": l.Tanggal,
			"kategori": aiLabelAlasan(l.Kategori), "alasan": l.Alasan, "kelas": l.NamaKelas, "guru": l.GuruNama,
			"status_sekarang": l.StatusSekarang, "link": aiSantriLink(p, l.SantriID)}
		if l.Kategori == "" && len(contoh) < aiAlasanMaksContoh {
			contoh = append(contoh, baris)
		}
		cocok := kategori == l.Kategori || (kategori == aiAlasanBelumDikategorikan && l.Kategori == "")
		if kategori != "" && cocok && len(daftar) < aiAlasanMaksDaftar {
			daftar = append(daftar, baris)
		}
	}

	perBulan := make([]map[string]any, 0, len(bulan))
	for b, h := range bulan {
		perBulan = append(perBulan, map[string]any{"bulan": b, "total": h.total, "per_kategori": h.perKategori()})
	}
	sort.Slice(perBulan, func(i, j int) bool { return perBulan[i]["bulan"].(string) < perBulan[j]["bulan"].(string) })

	grupList := func(m map[int64]*grup, link func(int64) string, labelKosong string) []map[string]any {
		out := make([]map[string]any, 0, len(m))
		for _, g := range m {
			row := map[string]any{"id": g.id, "nama": g.nama, "total": g.h.total, "per_kategori": g.h.perKategori()}
			if g.id == 0 {
				row["nama"] = labelKosong
			} else {
				row["link"] = link(g.id)
			}
			out = append(out, row)
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["total"].(int64) > out[j]["total"].(int64) })
		return out
	}
	teksList := func(m map[string]*aiAlasanHitung) []map[string]any {
		out := make([]map[string]any, 0, len(m))
		for k, h := range m {
			if k == "" {
				k = "(kosong)"
			}
			out = append(out, map[string]any{"nilai": k, "total": h.total, "per_kategori": h.perKategori()})
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["total"].(int64) > out[j]["total"].(int64) })
		return out
	}

	belum := semua.per[""]
	out := map[string]any{
		"data_per":            today.Format("2006-01-02"),
		"periode":             map[string]string{"dari": dari, "sampai": sampai},
		"total_nonaktif":      semua.total,
		"santri_unik":         len(santriUnik),
		"terkategori":         semua.total - belum,
		"belum_dikategorikan": belum,
		"per_kategori":        semua.perKategori(),
		"per_bulan":           perBulan,
		"per_guru":            grupList(guru, func(id int64) string { return aiGuruLink(p, id) }, "Tanpa kelas/guru"),
		"per_kelas":           grupList(kelas, func(id int64) string { return aiKelasLink(p, id) }, "Tanpa kelas"),
		"per_level":           teksList(level),
		"per_tipe":            teksList(tipe),
		"catatan": "Dihitung dari setiap perubahan status ke nonaktif pada periode (WIB); satu santri bisa tercatat lebih dari sekali. " +
			"Guru/kelas = kelas yang ditinggalkan saat dinonaktifkan. Kategori baku baru dipakai sejak fitur pilihan alasan dirilis; " +
			"perubahan sebelumnya belum_dikategorikan dan hanya punya teks bebas (lihat contoh_belum_dikategorikan). " +
			"Jumlah kecil per guru/kelas belum cukup untuk menyimpulkan pola.",
	}
	if belum > 0 {
		out["contoh_belum_dikategorikan"] = contoh
	}
	if kategori != "" {
		out["santri"] = daftar
	}
	if terpotong {
		out["peringatan"] = "Data melebihi 5000 perubahan; hanya 5000 terbaru yang dihitung. Persempit rentang tanggal."
	}
	return out, nil
}
