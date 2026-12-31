/**
 * Labels and types for the Broadcast WhatsApp pages.
 * Must stay in sync with Go `app/models/broadcast.go`.
 */

export interface BroadcastRingkas {
	id: number; judul: string; device_id: string; status: string; media_jenis: string;
	mulai_at: string; created_at: string; selesai_at: string; pembuat: string;
	jumlah: number; per_status: Record<string, number> | null; dibalas: number;
	ai: boolean; persetujuan: "" | "menunggu" | "ditolak"; rangkaian_id: number; langkah_ke: number; jeda_hari: number;
}

export interface LeadFilter { aktif: boolean; sumber_ids: number[]; program_ids: number[]; tahap: string[]; status: string[]; label_ids: number[]; gender: string; chat_hari: number;
	/** Lead first came in (WIB), "YYYY-MM-DD", inclusive; empty = no bound. */
	masuk_dari?: string; masuk_sampai?: string }
/** tipe: current class type (keys of TIPE_KELAS); empty = all. */
export interface SantriFilter { aktif: boolean; status: string[]; gender: string; tipe?: string[] }
// ijazah: only participants marked lulus who have not been sent their private
// certificate-data link; ijazah_unduh: only those whose certificate is ready
// and who have not been sent the download link (never both; messages use
// {link_ijazah}); batch_id: one batch.
export interface PesertaFilter { aktif: boolean; program_ids: number[]; ijazah?: boolean; ijazah_unduh?: boolean; batch_id?: number }
/** Ready-made certificate messages: ask for the data, or send the download. */
export interface TemplatIjazah { isi: string; unduh: string }
/** Imported contact lists; an empty daftar_ids is refused by the server. */
export interface ImporFilter { aktif: boolean; daftar_ids: number[] }
export interface BroadcastFilter { lead: LeadFilter; santri: SantriFilter; peserta: PesertaFilter; impor?: ImporFilter;
	/** Numbers removed by hand from this broadcast ("62..."). */
	kecuali?: string[] }

export interface KontakDaftar { id: number; nama: string; jumlah: number; pembuat: string; updated_at: string }
export interface Kontak { id: number; phone: string; nama: string; program: string }
export interface KontakPratinjau {
	valid: number; dobel: number; salah_total: number; belum_dikenal: number;
	salah: { baris: number; nomor: string; nama: string; alasan: string }[] | null;
	contoh: Kontak[] | null;
}
export interface KontakHasil { daftar: KontakDaftar; baru: number; sudah_ada: number }
/** Whether scheduling this draft needs the imported-contacts confirmation. */
export interface ImporDraf { aktif: boolean; belum_dikenal: number }

export interface BroadcastDetail extends BroadcastRingkas {
	varian: string[] | null; filter: BroadcastFilter; sertakan_stop: boolean; kecualikan_hari: number;
	media_nama: string; media_mime: string; media_ukuran: number; mulai_input: string;
	ai_token_nama: string; diajukan_at: string; disetujui_oleh: string; disetujui_at: string; ditolak_alasan: string;
	rangkaian: BroadcastRangkaian | null;
}

export interface BroadcastRangkaian {
	id: number; judul: string;
	berhenti: { dibalas: boolean; pindah_tahap: boolean; closing: boolean };
	langkah: BroadcastRingkas[] | null;
}

export const PERSETUJUAN_LABEL: Record<string, string> = { menunggu: "Menunggu persetujuan", ditolak: "Ditolak" };

/** Status label that also shows an AI draft waiting for, or refused, approval. */
export function labelStatus(b: BroadcastRingkas): string {
	if (b.status === "draf" && b.persetujuan) return PERSETUJUAN_LABEL[b.persetujuan] ?? b.persetujuan;
	return BROADCAST_STATUS[b.status] ?? b.status;
}

export function kelasStatus(b: BroadcastRingkas): string {
	if (b.status === "draf" && b.persetujuan === "menunggu") return statusClass("tidak_pasti");
	if (b.status === "draf" && b.persetujuan === "ditolak") return statusClass("gagal");
	return statusClass(b.status);
}

export interface Penerima {
	id: number; phone: string; nama: string; program: string; jenis: string; lead_id: number; santri_id: number;
	varian_ke: number; status: string; alasan: string; percobaan: number; terkirim_at: string; dibalas_at: string;
}

export interface Pengaturan { jeda_min_detik: number; jeda_max_detik: number; batas_harian: number; jam_mulai: string; jam_selesai: string; teks_stop: string }
export interface Perangkat { device_id: string; label: string; terkirim_hari_ini: number; antre: number }
export interface Opsi { id: number; nama: string }
export interface Referensi { sumber: Opsi[] | null; program: Opsi[] | null; program_pendek: Opsi[] | null; label: Opsi[] | null }
export interface Optout { phone: string; sumber: string; alasan: string; created_at: string }

/** One person in the preview, before the broadcast is scheduled. */
export interface Kandidat { jenis: string; phone: string; nama: string; program: string }

export interface Pratinjau {
	total: number; per_jenis: Record<string, number> | null; dobel: number; optout: number; baru_dikirim: number;
	tanpa_nomor: number; estimasi_hari: number; impor_belum_dikenal: number;
	penerima: Kandidat[] | null; dihapus: Kandidat[] | null; tak_terbaca: string[] | null;
}

/** Search by name, or by number however it is typed ("0812-34" finds "6281234..."). */
export function cocokKandidat(k: Kandidat, cari: string): boolean {
	const kata = cari.trim().toLowerCase();
	if (!kata || k.nama.toLowerCase().includes(kata)) return true;
	if (/\p{L}/u.test(kata)) return false;
	const angka = kata.replace(/\D/g, "").replace(/^0/, "");
	return angka !== "" && k.phone.includes(angka);
}

export const BROADCAST_STATUS: Record<string, string> = {
	draf: "Draf", terjadwal: "Terjadwal", berjalan: "Sedang dikirim", dijeda: "Dijeda", selesai: "Selesai", dibatalkan: "Dibatalkan",
};

export const PENERIMA_STATUS: Record<string, string> = {
	antre: "Antre", mengirim: "Sedang dikirim", terkirim: "Terkirim", gagal: "Gagal", tidak_pasti: "Belum pasti", dilewati: "Dilewati", dibatalkan: "Dibatalkan",
};

export const JENIS_LABEL: Record<string, string> = { lead: "Lead", santri: "Santri", peserta: "Peserta program", impor: "Kontak impor" };
export const MEDIA_LABEL: Record<string, string> = { gambar: "Gambar", video: "Video", file: "File" };
export const TIPE_KELAS: Record<string, string> = { Reguler: "Reguler", Private: "Private", "Semi Private": "Semi Private", belum_diisi: "Belum diisi" };
export const SANTRI_STATUS: Record<string, string> = { aktif: "Aktif", cuti: "Cuti", nonaktif: "Nonaktif", tidak_lanjut: "Tidak lanjut" };

export function statusClass(s: string): string {
	switch (s) {
		case "terkirim": case "selesai": return "bg-emerald-500/10 text-emerald-800 dark:text-emerald-300";
		case "gagal": case "dibatalkan": return "bg-error/10 text-error";
		case "tidak_pasti": case "dijeda": return "bg-amber-500/10 text-amber-800 dark:text-amber-300";
		case "berjalan": case "mengirim": case "terjadwal": return "bg-blue-500/10 text-blue-800 dark:text-blue-300";
		default: return "bg-neutral-100 text-neutral-700 dark:bg-white/10 dark:text-neutral-200";
	}
}

export function filterKosong(): Required<BroadcastFilter> {
	return {
		lead: { aktif: true, sumber_ids: [], program_ids: [], tahap: [], status: ["open"], label_ids: [], gender: "", chat_hari: 0, masuk_dari: "", masuk_sampai: "" },
		santri: { aktif: false, status: ["aktif"], gender: "", tipe: [] },
		peserta: { aktif: false, program_ids: [] },
		impor: { aktif: false, daftar_ids: [] },
		kecuali: [],
	};
}

/** Result of a contact import, for the toast. */
export function pesanImpor(h: KontakHasil): string {
	return `${h.baru} kontak masuk ke "${h.daftar.nama}"${h.sudah_ada ? `, ${h.sudah_ada} sudah ada di daftar` : ""}`;
}

/** Today's date in WIB shifted by `geser` days, as "YYYY-MM-DD". */
export function tanggalWIB(geser = 0): string {
	const t = new Date(Date.now() + 7 * 3600_000 + geser * 86_400_000);
	return t.toISOString().slice(0, 10);
}

/** Fills nulls a Go JSON encoder leaves for empty slices. */
export function rapikanFilter(f: BroadcastFilter | null | undefined): Required<BroadcastFilter> {
	const d = filterKosong();
	if (!f) return d;
	return {
		lead: { ...d.lead, ...f.lead, sumber_ids: f.lead?.sumber_ids ?? [], program_ids: f.lead?.program_ids ?? [], tahap: f.lead?.tahap ?? [], status: f.lead?.status ?? [], label_ids: f.lead?.label_ids ?? [] },
		santri: { ...d.santri, ...f.santri, status: f.santri?.status ?? [], tipe: f.santri?.tipe ?? [] },
		peserta: { ...d.peserta, ...f.peserta, program_ids: f.peserta?.program_ids ?? [] },
		impor: { aktif: f.impor?.aktif ?? false, daftar_ids: f.impor?.daftar_ids ?? [] },
		kecuali: f.kecuali ?? [],
	};
}
