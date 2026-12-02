// Kategori baku alasan nonaktif santri. Urutan dan kode harus sama dengan
// KategoriAlasanNonaktif di app/services/santri_status.go (server memvalidasi).
export const KATEGORI_ALASAN_NONAKTIF = [
	{ kode: "jadwal", label: "Jadwal tidak cocok" },
	{ kode: "biaya", label: "Biaya" },
	{ kode: "menunggu_kelas", label: "Menunggu kelas terlalu lama" },
	{ kode: "guru", label: "Guru" },
	{ kode: "materi_sulit", label: "Materi terlalu sulit" },
	{ kode: "materi_mudah", label: "Materi terlalu mudah" },
	{ kode: "sibuk", label: "Sibuk / prioritas lain" },
	{ kode: "kesehatan_keluarga", label: "Kesehatan / keluarga" },
	{ kode: "kendala_teknis", label: "Kendala teknis" },
	{ kode: "pindah_lembaga", label: "Pindah ke lembaga lain" },
	{ kode: "tidak_ada_kabar", label: "Tidak ada kabar" },
	{ kode: "selesai", label: "Selesai program / khatam" },
	{ kode: "lainnya", label: "Lainnya" },
] as const;

export const KATEGORI_ALASAN_LAINNYA = "lainnya";
