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
export interface SantriFilter { aktif: boolean; status: string[]; gender: string }
// ijazah: only participants marked lulus who have not been sent their private
// certificate-data link (messages use {link_ijazah}); batch_id: one batch.
export interface PesertaFilter { aktif: boolean; program_ids: number[]; ijazah?: boolean; batch_id?: number }
export interface BroadcastFilter { lead: LeadFilter; santri: SantriFilter; peserta: PesertaFilter }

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

export interface Pratinjau {
	total: number; per_jenis: Record<string, number> | null; dobel: number; optout: number; baru_dikirim: number;
	tanpa_nomor: number; estimasi_hari: number;
	contoh: { jenis: string; phone: string; nama: string; program: string }[] | null;
}

export const BROADCAST_STATUS: Record<string, string> = {
	draf: "Draf", terjadwal: "Terjadwal", berjalan: "Sedang dikirim", dijeda: "Dijeda", selesai: "Selesai", dibatalkan: "Dibatalkan",
};

export const PENERIMA_STATUS: Record<string, string> = {
	antre: "Antre", mengirim: "Sedang dikirim", terkirim: "Terkirim", gagal: "Gagal", tidak_pasti: "Belum pasti", dilewati: "Dilewati", dibatalkan: "Dibatalkan",
};

export const JENIS_LABEL: Record<string, string> = { lead: "Lead", santri: "Santri", peserta: "Peserta program" };
export const MEDIA_LABEL: Record<string, string> = { gambar: "Gambar", video: "Video", file: "File" };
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

export function filterKosong(): BroadcastFilter {
	return {
		lead: { aktif: true, sumber_ids: [], program_ids: [], tahap: [], status: ["open"], label_ids: [], gender: "", chat_hari: 0, masuk_dari: "", masuk_sampai: "" },
		santri: { aktif: false, status: ["aktif"], gender: "" },
		peserta: { aktif: false, program_ids: [] },
	};
}

/** Today's date in WIB shifted by `geser` days, as "YYYY-MM-DD". */
export function tanggalWIB(geser = 0): string {
	const t = new Date(Date.now() + 7 * 3600_000 + geser * 86_400_000);
	return t.toISOString().slice(0, 10);
}

/** Fills nulls a Go JSON encoder leaves for empty slices. */
export function rapikanFilter(f: BroadcastFilter | null | undefined): BroadcastFilter {
	const d = filterKosong();
	if (!f) return d;
	return {
		lead: { ...d.lead, ...f.lead, sumber_ids: f.lead?.sumber_ids ?? [], program_ids: f.lead?.program_ids ?? [], tahap: f.lead?.tahap ?? [], status: f.lead?.status ?? [], label_ids: f.lead?.label_ids ?? [] },
		santri: { ...d.santri, ...f.santri, status: f.santri?.status ?? [] },
		peserta: { ...d.peserta, ...f.peserta, program_ids: f.peserta?.program_ids ?? [] },
	};
}
