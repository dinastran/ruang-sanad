package services

import (
	"context"
	"strings"

	"github.com/maulanashalihin/laju-go/app/models"
)

// Isi halaman Data Guru > detail (/app/koordinator-guru/guru/:id) untuk
// detail_guru: data akun, profil lengkap, kompetensi, jadwal available, izin
// level, catatan riayah guru, serta daftar dokumen dan rekaman (tanpa berkas).

var aiHariNama = []string{"", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu", "Ahad"}

var aiKompetensiTingkat = []string{"Belum", "Dasar", "Mahir", "Bersanad"}

const (
	aiGuruRiayahMaks  = 30
	aiGuruTeksPanjang = 2000
	aiGuruCatatanMaks = 1000
)

type aiKompetensiItem struct {
	Bidang  string `json:"bidang"`
	Skala   int64  `json:"skala"`
	Tingkat string `json:"tingkat"`
}

type aiGuruAvailable struct {
	Hari          string `json:"hari"`
	JamMulai      string `json:"jam_mulai"`
	JamSelesai    string `json:"jam_selesai"`
	BerlakuMulai  string `json:"berlaku_mulai"`
	BerlakuSampai string `json:"berlaku_sampai,omitempty"`
	Dikonfirmasi  bool   `json:"dikonfirmasi"`
	DikonfirmasiP string `json:"dikonfirmasi_pada,omitempty"`
}

type aiGuruLevel struct {
	Kode       string `json:"kode"`
	Nama       string `json:"nama"`
	Diizinkan  bool   `json:"diizinkan"`
	DisetujuiP string `json:"disetujui_pada,omitempty"`
}

type aiGuruBerkas struct {
	Jenis      string `json:"jenis"`
	NamaFile   string `json:"nama_file"`
	Mime       string `json:"mime"`
	UkuranKB   int64  `json:"ukuran_kb"`
	Keterangan string `json:"keterangan,omitempty"`
	Pengunggah string `json:"pengunggah,omitempty"`
	Diunggah   string `json:"diunggah"`
}

type aiGuruRiayahCatatan struct {
	Catatan string `json:"catatan"`
	Penulis string `json:"penulis,omitempty"`
	Dicatat string `json:"dicatat"`
}

// aiFotoGuruURL: link absolut foto profil guru. Foto unggahan disimpan di
// folder publik dengan nama acak (/storage/guru-foto/...), sama seperti yang
// tampil di halaman, jadi bisa dibuka tanpa login.
func aiFotoGuruURL(p *models.AIPrincipal, foto string) string {
	foto = strings.TrimSpace(foto)
	switch {
	case foto == "":
		return ""
	case strings.HasPrefix(foto, "https://") || strings.HasPrefix(foto, "http://"):
		return foto
	case strings.HasPrefix(foto, "/"):
		return aiLink(p, foto)
	default:
		return ""
	}
}

func aiStatusGuruLabel(s string) string {
	switch s {
	case "tetap":
		return "Guru Tetap"
	case "part_time":
		return "Guru Part Time"
	}
	return s
}

func aiKompetensiList(k *models.KompetensiResponse) []aiKompetensiItem {
	if k == nil {
		return []aiKompetensiItem{}
	}
	tingkat := func(v int64) string {
		if v >= 0 && int(v) < len(aiKompetensiTingkat) {
			return aiKompetensiTingkat[v]
		}
		return ""
	}
	out := make([]aiKompetensiItem, 0, 8)
	for _, f := range []struct {
		bidang string
		v      int64
	}{
		{"Hafalan Qur'an", k.HafalanQuran}, {"Hafalan Tuhfah", k.HafalanTuhfah}, {"Hafalan Jazariy", k.HafalanJazariy},
		{"Hafalan Khaqaniy", k.HafalanKhaqaniy}, {"Hafalan Syakhawiy", k.HafalanSyakhawiy}, {"Sanad Qiro'ah", k.SanadQiroah},
		{"Bahasa Arab Pasif", k.BahasaArabPasif}, {"Bahasa Arab Aktif", k.BahasaArabAktif},
	} {
		out = append(out, aiKompetensiItem{Bidang: f.bidang, Skala: f.v, Tingkat: tingkat(f.v)})
	}
	return out
}

func aiGuruBerkasList(rows []models.GuruDokumen) []aiGuruBerkas {
	out := make([]aiGuruBerkas, 0, len(rows))
	for _, d := range rows {
		out = append(out, aiGuruBerkas{Jenis: d.Jenis, NamaFile: d.NamaFile, Mime: d.Mime, UkuranKB: (d.Ukuran + 1023) / 1024,
			Keterangan: aiTruncate(d.Keterangan, 300), Pengunggah: d.Uploader, Diunggah: d.CreatedAt})
	}
	return out
}

// guruHalamanDetail: isi halaman detail guru yang belum ada di metrik
// detail_guru. Kontak, data pribadi (tanggal lahir, status nikah, domisili),
// dan link foto profil hanya untuk token berizin kontak. Berkas dokumen dan
// rekaman suara tidak pernah keluar; hanya daftarnya.
func (s *AIAgentService) guruHalamanDetail(ctx context.Context, p *models.AIPrincipal, id int64) (map[string]any, error) {
	f := s.fitur
	if f.Guru == nil {
		return nil, nil
	}
	g, err := f.Guru.GetDirectoryByID(id)
	if err != nil {
		return nil, err
	}
	kontak := p.CanReadContact
	akun := map[string]any{"terhubung": g.UserID != nil}
	if g.UserID != nil {
		akun["nama"] = g.LinkedUserName
		if kontak {
			akun["email_akun"] = g.LinkedUserEmail
		}
	}
	data := map[string]any{
		"id":             g.ID,
		"nama":           g.Nama,
		"gelar":          g.Gelar,
		"jenis_kelamin":  g.JenisKelamin,
		"status":         aiStatusGuruLabel(g.Status),
		"tanggal_gabung": g.TanggalGabung,
		"aktif":          g.IsAktif,
		"kelas_aktif":    g.TotalKelas,
		"santri_aktif":   g.TotalSantri,
		"akun_login":     akun,
	}
	if kontak {
		data["no_wa"] = g.NoWa
		data["email"] = g.Email
		if u := aiFotoGuruURL(p, g.Foto); u != "" {
			data["foto_profil_url"] = u
		}
	}
	out := map[string]any{"data_guru": data}

	if s.koordinator != nil {
		k, err := s.koordinator.GetKompetensi(id)
		if err != nil {
			return nil, err
		}
		out["kompetensi"] = aiKompetensiList(k)
	}

	if f.ProfilGuru != nil {
		pr, err := f.ProfilGuru.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		field := make([]models.GuruFieldTambahan, 0, len(pr.FieldTambahan))
		for _, x := range pr.FieldTambahan {
			field = append(field, models.GuruFieldTambahan{Label: x.Label, Isi: aiTruncate(x.Isi, aiGuruCatatanMaks)})
		}
		profil := map[string]any{
			"tempat_lahir":        pr.TempatLahir,
			"ringkasan":           aiTruncate(pr.Ringkasan, aiGuruTeksPanjang),
			"pengalaman_mengajar": aiTruncate(pr.PengalamanMengajar, aiGuruTeksPanjang),
			"riwayat_pendidikan":  aiTruncate(pr.RiwayatPendidikan, aiGuruTeksPanjang),
			"sanad":               aiTruncate(pr.Sanad, aiGuruTeksPanjang),
			"hafalan_juz":         pr.HafalanJuz,
			"hafalan_juz_daftar":  pr.HafalanJuzDaftar,
			"bahasa":              pr.Bahasa,
			"field_tambahan":      field,
			"sumber":              pr.Sumber,
			"diperbarui":          pr.UpdatedAt,
		}
		if kontak {
			profil["tanggal_lahir"] = pr.TanggalLahir
			profil["status_nikah"] = pr.StatusNikah
			profil["domisili"] = pr.Domisili
		}
		out["profil_lengkap"] = profil

		dok, err := f.ProfilGuru.ListDokumen(ctx, id)
		if err != nil {
			return nil, err
		}
		rek, err := f.ProfilGuru.ListRekaman(ctx, id)
		if err != nil {
			return nil, err
		}
		out["dokumen_pendukung"] = aiGuruBerkasList(dok)
		out["rekaman_bacaan"] = aiGuruBerkasList(rek)
		out["catatan_berkas"] = "Isi berkas dokumen dan rekaman suara tidak tersedia lewat MCP; buka di halaman guru (perlu login)."
	}

	if f.AvailableGuru != nil {
		rows, err := f.AvailableGuru.List(ctx, id)
		if err != nil {
			return nil, err
		}
		av := make([]aiGuruAvailable, 0, len(rows))
		for _, r := range rows {
			hari := ""
			if r.Hari >= 1 && int(r.Hari) < len(aiHariNama) {
				hari = aiHariNama[r.Hari]
			}
			av = append(av, aiGuruAvailable{Hari: hari, JamMulai: r.JamMulai, JamSelesai: r.JamSelesai, BerlakuMulai: r.BerlakuMulai,
				BerlakuSampai: r.BerlakuSampai, Dikonfirmasi: r.ConfirmedAt != "", DikonfirmasiP: r.ConfirmedAt})
		}
		out["jadwal_available"] = av
	}

	if f.LevelGuru != nil {
		lv, err := f.LevelGuru.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		disetujui := map[string]string{}
		for _, a := range lv.Approved {
			disetujui[a.LevelKode] = a.ApprovedAt
		}
		levels := make([]aiGuruLevel, 0, len(lv.Available))
		for _, l := range lv.Available {
			at, ok := disetujui[l.Kode]
			levels = append(levels, aiGuruLevel{Kode: l.Kode, Nama: l.Nama, Diizinkan: ok, DisetujuiP: at})
		}
		out["izin_level_mengajar"] = levels
	}

	if f.RiayahGuru != nil {
		rows, err := f.RiayahGuru.ListRiayahByTarget("guru", id)
		if err != nil {
			return nil, err
		}
		cat := make([]aiGuruRiayahCatatan, 0, min(len(rows), aiGuruRiayahMaks))
		for _, r := range aiFirst(rows, aiGuruRiayahMaks) {
			cat = append(cat, aiGuruRiayahCatatan{Catatan: aiTruncate(r.Catatan, aiGuruCatatanMaks), Penulis: r.PenulisNama, Dicatat: r.CreatedAt})
		}
		out["catatan_riayah_guru"] = map[string]any{"total": len(rows), "ditampilkan": len(cat), "catatan": cat}
	}
	return out, nil
}
