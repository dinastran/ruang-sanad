<script lang="ts">
	import { inertia, router } from "@inertiajs/svelte";
	import type { RequestPayload } from "@inertiajs/core";
	import AppLayout from "@layouts/AppLayout.svelte";
	import type { Flash, User } from "@lib/types";
	import { ArrowLeft, BellRing, Brain, FileText, CalendarClock, ChartColumn, Lightbulb, TriangleAlert, CheckCheck, HeartHandshake, Inbox, MessageCircleHeart, Plus, RefreshCw, Search, Send, Settings2, Sparkles, UserX } from "lucide-svelte";
	import { getCSRFToken } from "@lib/utils/csrf";
	import { untrack } from "svelte";
	import SapaDashboard from "@components/sapa/SapaDashboard.svelte";
	import StatusKirimAdminKelas, { type StatusKirim } from "@components/sapa/StatusKirimAdminKelas.svelte";
	import PengingatTab from "@components/sapa/PengingatTab.svelte";
	import RaporTab from "@components/sapa/RaporTab.svelte";

	interface Pengaturan {
		aktif: boolean;
		kuota_harian: number;
		jam_mulai: string;
		jam_selesai: string;
		jeda_min_detik: number;
		jeda_max_detik: number;
		lewati_hari: number;
		nama_pengirim: string;
		no_uji: string;
		updated_at: string;
		kirim_aktif: boolean;
		kuota_per_jam: number;
		kuota_harian_total: number;
		kuota_harian_keras: number;
		uji_sapa: boolean;
		uji_pengingat: boolean;
		api_key_kedaluwarsa: string;
	}
	interface Ringkasan {
		tanggal: string;
		terkirim_hari_ini: number;
		kuota_harian: number;
		santri_aktif: number;
		tersapa_siklus: number;
		perkiraan_siklus_hari: number;
		kontak_tercakup: number;
		cakupan_kontak_persen: number;
		cakupan_kontak_hari: number;
		terkirim_7_hari: number;
		gagal_7_hari: number;
		status: "mati" | "terhambat" | "uji" | "menunggu" | "berjalan";
		catatan: string;
		perangkat_siap: boolean;
		perangkat: string;
		perlu_dibalas: number;
		kotak_masuk_aktif: boolean;
		draf_aktif: boolean;
		tindak_lanjut_terbuka: number;
	}
	interface Antrean {
		id: number;
		santri_id: number;
		santri_nama: string;
		id_mahasantri: string;
		nama_kelas: string;
		tanggal: string;
		prioritas: string;
		alasan: string;
		tema: string;
		pesan: string;
		status: "antre" | "mengirim" | "terkirim" | "gagal" | "dilewati" | "batal";
		percobaan: number;
		last_error: string;
		uji: boolean;
		terkirim_at: string;
		manual: boolean;
	}
	interface Template {
		id: number;
		tema: string;
		nama: string;
		isi: string;
		is_aktif: boolean;
	}
	interface Optout {
		santri_id: number;
		nama: string;
		id_mahasantri: string;
		alasan: string;
		oleh: string;
		tanggal: string;
	}
	interface Halaman {
		pengaturan: Pengaturan;
		status: StatusKirim;
		ringkasan: Ringkasan;
		hari_ini: Antrean[];
		besok: Antrean[];
		tanggal_besok: string;
		template: Template[] | null;
		optout: Optout[] | null;
		variabel: string[];
		guru_tanpa_jenis_kelamin: string[] | null;
	}
	interface Props {
		user?: User;
		page: Halaman;
		tab?: string;
		// santri: open this santri's thread in the inbox (link from Todo).
		santri?: number;
		flash?: Flash;
	}
	interface SantriHit {
		id: number;
		nama: string;
		kelas: string;
		kontak_terakhir: string;
		no_wa_valid: boolean;
	}

	let props: Props = $props();
	let p = $derived(props.page);

	const TABS = [
		{ id: "dashboard", label: "Dashboard", icon: ChartColumn },
		{ id: "kotak-masuk", label: "Kotak masuk", icon: Inbox },
		{ id: "temuan", label: "Temuan", icon: Lightbulb },
		{ id: "antrean", label: "Antrean", icon: CalendarClock },
		{ id: "pengingat", label: "Pengingat kelas", icon: BellRing },
		{ id: "rapor", label: "Rapor bulanan", icon: FileText },
		{ id: "template", label: "Template pesan", icon: MessageCircleHeart },
		{ id: "pengaturan", label: "Pengaturan", icon: Settings2 },
		{ id: "optout", label: "Tidak disapa", icon: UserX },
	] as const;
	// No tab in the URL: open the inbox when replies are waiting, else the queue.
	let tab = $state(props.tab && TABS.some((t) => t.id === props.tab) ? props.tab : props.page.ringkasan.perlu_dibalas > 0 ? "kotak-masuk" : "antrean");
	let tabBar = $state<HTMLDivElement | null>(null);
	function tabKeTengah(id: string, smooth = true) {
		const el = tabBar?.querySelector<HTMLElement>(`[data-tab="${id}"]`);
		if (!tabBar || !el) return;
		tabBar.scrollTo({ left: el.offsetLeft - (tabBar.clientWidth - el.offsetWidth) / 2, behavior: smooth ? "smooth" : "auto" });
	}
	$effect(() => {
		if (tabBar) untrack(() => tabKeTengah(tab, false));
	});
	function pilihTab(id: string) {
		tab = id;
		tabKeTengah(id);
		const u = new URL(window.location.href);
		u.searchParams.set("tab", id);
		window.history.replaceState(window.history.state, "", u);
	}

	const PRIORITAS: Record<string, { label: string; cls: string }> = {
		santri_baru: { label: "Santri baru", cls: "bg-brand-500/10 text-brand-700 dark:text-brand-300" },
		perhatian: { label: "Perlu perhatian", cls: "bg-warning/10 text-warning" },
		momen: { label: "Momen belajar", cls: "bg-sand-200/60 text-sand-800 dark:bg-sand-500/15 dark:text-sand-300" },
		lama: { label: "Lama tak disapa", cls: "bg-neutral-200/70 text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300" },
		manual: { label: "Ditambah Admin", cls: "bg-secondary-500/10 text-secondary-700 dark:text-secondary-300" },
	};
	const TEMA: Record<string, { label: string; hint: string }> = {
		santri_baru: { label: "Santri baru", hint: "≤30 hari belajar, belum pernah dikontak" },
		perhatian: { label: "Perlu perhatian", hint: "Kehadiran turun atau progres macet" },
		momen: { label: "Momen belajar", hint: "1, 3, 6, 12 bulan belajar" },
		rutin: { label: "Sapa rutin", hint: "Santri lain; juga cadangan bila tema kosong" },
	};
	const STATUS: Record<Antrean["status"], { label: string; cls: string }> = {
		antre: { label: "Menunggu", cls: "text-neutral-500" },
		mengirim: { label: "Mengirim…", cls: "text-brand-600 dark:text-brand-300" },
		terkirim: { label: "Terkirim", cls: "text-success" },
		gagal: { label: "Gagal", cls: "text-error" },
		dilewati: { label: "Dilewati", cls: "text-neutral-500" },
		batal: { label: "Dibatalkan", cls: "text-neutral-500" },
	};
	const STATUS_UMUM: Record<Ringkasan["status"], { label: string; dot: string }> = {
		berjalan: { label: "Berjalan", dot: "bg-success" },
		menunggu: { label: "Menunggu jam kirim", dot: "bg-brand-400" },
		uji: { label: "Mode uji", dot: "bg-warning" },
		terhambat: { label: "Terhambat", dot: "bg-error" },
		mati: { label: "Mati", dot: "bg-neutral-400" },
	};

	// --- Today's beads: one per quota slot -------------------------------------
	let hariIniAktif = $derived(p.hari_ini.filter((a) => a.status !== "batal" && a.status !== "dilewati"));
	let manik = $derived.by(() => {
		const terkirim = hariIniAktif.filter((a) => a.status === "terkirim").length;
		const gagal = hariIniAktif.filter((a) => a.status === "gagal").length;
		const antre = hariIniAktif.filter((a) => a.status === "antre" || a.status === "mengirim").length;
		const n = Math.max(p.ringkasan.kuota_harian, hariIniAktif.length);
		return Array.from({ length: n }, (_, i) => (i < terkirim ? "terkirim" : i < terkirim + gagal ? "gagal" : i < terkirim + gagal + antre ? "antre" : "kosong"));
	});
	let persenSiklus = $derived(p.ringkasan.santri_aktif ? Math.min(100, Math.round((p.ringkasan.tersapa_siklus / p.ringkasan.santri_aktif) * 100)) : 0);
	let sisaHariSiklus = $derived(p.ringkasan.kuota_harian ? Math.ceil(Math.max(0, p.ringkasan.santri_aktif - p.ringkasan.tersapa_siklus) / p.ringkasan.kuota_harian) : 0);

	function tanggalPanjang(iso: string) {
		const d = new Date(iso + "T00:00:00+07:00");
		return d.toLocaleDateString("id-ID", { weekday: "long", day: "numeric", month: "long", timeZone: "Asia/Jakarta" });
	}

	// --- actions ------------------------------------------------------------------
	let busy = $state(false);
	const opts = { preserveScroll: true, preserveState: true, onFinish: () => (busy = false) };
	function post(url: string, data: RequestPayload = {}, onSuccess?: () => void) {
		busy = true;
		router.post(url, data, { ...opts, onSuccess });
	}
	function put(url: string, data: RequestPayload, onSuccess?: () => void) {
		busy = true;
		router.put(url, data, { ...opts, onSuccess });
	}

	let bukaPesan = $state<number | null>(null);
	let editPesan = $state<number | null>(null);
	let draftPesan = $state("");
	function mulaiUbah(a: Antrean) {
		editPesan = a.id;
		bukaPesan = a.id;
		draftPesan = a.pesan;
	}
	function simpanPesan(a: Antrean) {
		put(`/app/sapa-mahasantri/antrean/${a.id}/pesan`, { pesan: draftPesan }, () => (editPesan = null));
	}
	function batalkan(a: Antrean) {
		if (!confirm(`Batalkan sapaan untuk ${a.santri_nama}? Slotnya diisi santri berikutnya.`)) return;
		post(`/app/sapa-mahasantri/antrean/${a.id}/batal`);
	}
	function besokDariTanggal(iso: string) {
		const d = new Date(iso + "T00:00:00Z");
		d.setUTCDate(d.getUTCDate() + 1);
		return d.toISOString().slice(0, 10);
	}
	function tunda(a: Antrean) {
		const t = prompt("Pindah ke tanggal (YYYY-MM-DD):", besokDariTanggal(a.tanggal));
		if (t) post(`/app/sapa-mahasantri/antrean/${a.id}/tunda`, { tanggal: t.trim() });
	}
	function kirimUlang(a: Antrean) {
		if (!confirm(`Kirim ulang ke ${a.santri_nama}? Cek dulu WhatsApp Admin Kelas: kalau pesannya ternyata sudah masuk, jangan kirim ulang.`)) return;
		post(`/app/sapa-mahasantri/antrean/${a.id}/kirim-ulang`);
	}

	// --- santri picker (add to queue / opt-out) ----------------------------------------
	let cari = $state("");
	let hasil = $state<SantriHit[]>([]);
	let mencari = $state(false);
	let pickerMode = $state<"antrean" | "optout" | null>(null);
	let tanggalTambah = $state("");
	let alasanOptout = $state("");
	let timer: ReturnType<typeof setTimeout> | undefined;
	function bukaPicker(mode: "antrean" | "optout") {
		pickerMode = mode;
		cari = "";
		hasil = [];
		alasanOptout = "";
		tanggalTambah = p.tanggal_besok;
	}
	function onCari() {
		clearTimeout(timer);
		if (cari.trim().length < 2) {
			hasil = [];
			return;
		}
		timer = setTimeout(async () => {
			mencari = true;
			try {
				const r = await fetch(`/app/sapa-mahasantri/cari-santri?q=${encodeURIComponent(cari.trim())}`, { headers: { Accept: "application/json" } });
				hasil = r.ok ? ((await r.json()).items ?? []) : [];
			} finally {
				mencari = false;
			}
		}, 250);
	}
	function pilihSantri(s: SantriHit) {
		if (pickerMode === "antrean") post("/app/sapa-mahasantri/antrean", { santri_id: s.id, tanggal: tanggalTambah }, () => (pickerMode = null));
		else if (pickerMode === "optout") {
			if (!confirm(`${s.nama} tidak akan disapa otomatis lagi. Lanjutkan?`)) return;
			post("/app/sapa-mahasantri/optout", { santri_id: s.id, alasan: alasanOptout }, () => (pickerMode = null));
		}
	}
	function hapusOptout(o: Optout) {
		if (!confirm(`Izinkan ${o.nama} disapa otomatis lagi?`)) return;
		busy = true;
		router.delete(`/app/sapa-mahasantri/optout/${o.santri_id}`, opts);
	}

	// --- settings ---------------------------------------------------------------------
	let form = $state<Pengaturan>({ ...props.page.pengaturan });
	function simpanPengaturan(e: Event) {
		e.preventDefault();
		put("/app/sapa-mahasantri/pengaturan", {
			...form,
			kuota_harian: Number(form.kuota_harian),
			jeda_min_detik: Number(form.jeda_min_detik),
			jeda_max_detik: Number(form.jeda_max_detik),
			lewati_hari: Number(form.lewati_hari),
			kuota_per_jam: Number(form.kuota_per_jam),
			kuota_harian_total: Number(form.kuota_harian_total),
			kuota_harian_keras: Number(form.kuota_harian_keras),
		});
	}
	function setSaklar(aktif: boolean) {
		put("/app/sapa-mahasantri/saklar", { aktif });
	}
	function toggleAktif() {
		const next = !p.pengaturan.aktif;
		const msg = next
			? p.pengaturan.no_uji && p.pengaturan.uji_sapa
				? `Nyalakan dalam MODE UJI? Semua pesan dikirim ke ${p.pengaturan.no_uji}, bukan ke santri.`
				: `Nyalakan Sapa Mahasantri? Mulai jam ${p.pengaturan.jam_mulai} WIB, ${p.pengaturan.kuota_harian} santri per hari akan menerima pesan dari nomor Admin Kelas.`
			: "Matikan Sapa Mahasantri? Pesan yang belum terkirim hari ini tidak akan dikirim.";
		if (!confirm(msg)) return;
		put("/app/sapa-mahasantri/pengaturan", { ...p.pengaturan, aktif: next }, () => (form = { ...form, aktif: next }));
	}

	// --- templates ---------------------------------------------------------------------
	let templates = $derived(p.template ?? []);
	let editTpl = $state<number | null>(null); // 0 = new
	let tplForm = $state({ tema: "rutin", nama: "", isi: "", is_aktif: true });
	let tplArea = $state<HTMLTextAreaElement | null>(null);
	function mulaiTemplate(t?: Template, tema = "rutin") {
		editTpl = t ? t.id : 0;
		tplForm = t ? { tema: t.tema, nama: t.nama, isi: t.isi, is_aktif: t.is_aktif } : { tema, nama: "", isi: "", is_aktif: true };
	}
	function sisipkan(v: string) {
		if (!tplArea) {
			tplForm.isi += v;
			return;
		}
		const { selectionStart: s, selectionEnd: e } = tplArea;
		tplForm.isi = tplForm.isi.slice(0, s) + v + tplForm.isi.slice(e);
		queueMicrotask(() => {
			tplArea?.focus();
			tplArea?.setSelectionRange(s + v.length, s + v.length);
		});
	}
	const CONTOH: Record<string, string> = {
		"{panggilan}": "Kak Aisyah", "{nama}": "Aisyah Rahma", "{kelas}": "P | R 1X | Sabtu 19.30", "{guru}": "Ustadzah Fatimah",
		"{jadwal}": "Sabtu, jam 19.30 WIB", "{lama_belajar}": "3 bulan",
	};
	// Sama dengan server: sapaan yang diketik sebelum {guru} tidak digandakan.
	let pratinjau = $derived(tplForm.isi.replace(/\b(?:ustadzah|ustadz|ustazah|ustaz|ust\.)\s*(?:\/\s*ah\s*)?\{guru\}/gi, "{guru}").replace(/\{[a-z_]+\}/g, (v) => (v === "{pengirim}" ? p.pengaturan.nama_pengirim : (CONTOH[v] ?? v))));
	function simpanTemplate(e: Event) {
		e.preventDefault();
		if (editTpl === 0) post("/app/sapa-mahasantri/template", tplForm, () => (editTpl = null));
		else put(`/app/sapa-mahasantri/template/${editTpl}`, tplForm, () => (editTpl = null));
	}
	function toggleTemplate(t: Template) {
		put(`/app/sapa-mahasantri/template/${t.id}`, { tema: t.tema, nama: t.nama, isi: t.isi, is_aktif: !t.is_aktif });
	}

	const card = "rounded-xl border border-neutral-200/80 bg-white dark:border-white/[0.06] dark:bg-neutral-925/50";
	const field = "w-full rounded-lg border border-neutral-300 bg-neutral-50 px-3 py-2 text-sm text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/35 dark:border-neutral-700/80 dark:bg-neutral-900/60 dark:text-white";
	const labelCls = "block text-xs font-medium text-neutral-600 dark:text-neutral-400";
	const btnGhost = "inline-flex min-h-11 items-center justify-center gap-1.5 rounded-lg border border-neutral-300 px-3 py-1.5 text-xs sm:min-h-9 font-medium text-neutral-700 transition-colors hover:bg-neutral-100 active:scale-[0.97] disabled:opacity-50 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800";
	const btnPrimary = "inline-flex min-h-11 items-center justify-center gap-1.5 rounded-lg bg-brand-700 px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-brand-800 active:scale-[0.97] disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950";
	const meta = "text-[11px] font-medium uppercase tracking-wider text-neutral-500";
	// --- Kotak masuk ---------------------------------------------------------------
	interface Percakapan {
		santri_id: number;
		santri_nama: string;
		id_mahasantri: string;
		santri_status: string;
		nama_kelas: string;
		status: "perlu_dibalas" | "menunggu_santri" | "selesai";
		pesan_terakhir: string;
		pesan_terakhir_at: string;
		masuk_terakhir_at: string;
		belum_dibaca: number;
		ada_draf: boolean;
	}
	interface Pesan {
		id: number;
		arah: "masuk" | "keluar";
		sumber: "santri" | "sapa_otomatis" | "admin_dashboard" | "admin_wa";
		isi: string;
		waktu: string;
		pengirim: string;
	}
	interface Thread {
		santri_id: number;
		santri_nama: string;
		santri_status: string;
		nama_kelas: string;
		guru: string;
		jadwal: string;
		lama_belajar: string;
		status: Percakapan["status"];
		pesan: Pesan[] | null;
		draf: string;
		draf_error: string;
		draf_menunggu: boolean;
		draf_aktif: boolean;
		analisis: Analisis[] | null;
		profil: Profil | null;
		analisis_diminta: boolean;
		analisis_error: string;
	}
	interface Masalah {
		kategori: string;
		deskripsi: string;
		urgensi: "rendah" | "sedang" | "tinggi";
	}
	interface Analisis {
		id: number;
		santri_id: number;
		ringkasan: string;
		sentimen: "positif" | "netral" | "perlu_perhatian";
		masalah: Masalah[] | null;
		usulan: string[] | null;
		saran_tindak_lanjut: string;
		tindak_lanjut_status: "" | "perlu" | "selesai";
		tindak_lanjut_catatan: string;
		tindak_lanjut_oleh: string;
		tindak_lanjut_at: string;
		waktu: string;
	}
	interface Temuan extends Analisis {
		santri_nama: string;
		id_mahasantri: string;
		nama_kelas: string;
	}
	interface Profil {
		motivasi: string;
		waktu_nyaman: string;
		gaya_komunikasi: string;
		kepuasan: string;
		minat_lanjutan: string;
		risiko_berhenti: string;
		sinyal_risiko: string;
		catatan: string;
		updated_at?: string;
	}
	const FILTER = [
		{ id: "perlu_dibalas", label: "Perlu dibalas" },
		{ id: "menunggu_santri", label: "Menunggu santri" },
		{ id: "selesai", label: "Selesai" },
		{ id: "", label: "Semua" },
	] as const;
	const SUMBER: Record<Pesan["sumber"], string> = {
		santri: "",
		sapa_otomatis: "Sapaan otomatis",
		admin_dashboard: "Dari dashboard",
		admin_wa: "Dari HP Admin",
	};
	let filter = $state<string>("perlu_dibalas");
	let daftarPercakapan = $state<Percakapan[]>([]);
	let jumlahStatus = $state<Record<string, number>>({});
	let memuatDaftar = $state(false);
	let gagalDaftar = $state("");
	let aktifSid = $state<number | null>(null);
	let thread = $state<Thread | null>(null);
	let memuatThread = $state(false);
	let balasan = $state("");
	let balasanDariDraf = $state(false);
	let mengirim = $state(false);
	let pesanError = $state("");
	let scroller = $state<HTMLDivElement | null>(null);

	async function api<T>(url: string, init: RequestInit = {}): Promise<T> {
		const r = await fetch(url, {
			...init,
			headers: { Accept: "application/json", "Content-Type": "application/json", "X-XSRF-TOKEN": getCSRFToken(), ...(init.headers ?? {}) },
		});
		const data = await r.json().catch(() => ({}));
		if (!r.ok) throw new Error(data.error ?? `HTTP ${r.status}`);
		return data as T;
	}
	async function muatDaftar() {
		memuatDaftar = true;
		gagalDaftar = "";
		try {
			const d = await api<{ items: Percakapan[] | null; jumlah: Record<string, number> }>(`/app/sapa-mahasantri/kotak-masuk?status=${filter}`);
			daftarPercakapan = d.items ?? [];
			jumlahStatus = d.jumlah ?? {};
		} catch (e) {
			gagalDaftar = (e as Error).message;
		} finally {
			memuatDaftar = false;
		}
	}
	let threadBox = $state<HTMLElement | null>(null);
	async function bukaThread(sid: number, keepDraft = false) {
		const pindah = aktifSid !== sid;
		aktifSid = sid;
		// Phones show the thread in place of the list: start at its top.
		if (pindah && !window.matchMedia("(min-width: 1024px)").matches) queueMicrotask(() => threadBox?.scrollIntoView({ block: "start" }));
		memuatThread = true;
		pesanError = "";
		try {
			const t = await api<Thread>(`/app/sapa-mahasantri/percakapan/${sid}`);
			thread = t;
			if (!keepDraft) {
				balasan = t.draf;
				balasanDariDraf = !!t.draf;
			}
			const row = daftarPercakapan.find((x) => x.santri_id === sid);
			if (row) row.belum_dibaca = 0;
			queueMicrotask(() => scroller?.scrollTo({ top: scroller.scrollHeight }));
		} catch (e) {
			pesanError = (e as Error).message;
		} finally {
			memuatThread = false;
		}
	}
	async function kirimBalasan() {
		if (!thread || !balasan.trim()) return;
		mengirim = true;
		pesanError = "";
		try {
			await api(`/app/sapa-mahasantri/percakapan/${thread.santri_id}/balas`, { method: "POST", body: JSON.stringify({ pesan: balasan }) });
			balasan = "";
			balasanDariDraf = false;
			await Promise.all([bukaThread(thread.santri_id, true), muatDaftar()]);
		} catch (e) {
			pesanError = (e as Error).message;
		} finally {
			mengirim = false;
		}
	}
	async function ubahStatus(status: "selesai" | "perlu_dibalas") {
		if (!thread) return;
		try {
			await api(`/app/sapa-mahasantri/percakapan/${thread.santri_id}/status`, { method: "PUT", body: JSON.stringify({ status }) });
			thread.status = status;
			await muatDaftar();
		} catch (e) {
			pesanError = (e as Error).message;
		}
	}
	async function drafUlang() {
		if (!thread) return;
		try {
			await api(`/app/sapa-mahasantri/percakapan/${thread.santri_id}/draf`, { method: "POST" });
			thread.draf = "";
			thread.draf_error = "";
			thread.draf_menunggu = true;
		} catch (e) {
			pesanError = (e as Error).message;
		}
	}
	function pilihFilter(id: string) {
		filter = id;
		muatDaftar();
	}
	// Load and poll only while the inbox tab is open.
	$effect(() => {
		if (tab !== "kotak-masuk") return;
		untrack(muatDaftar); // only the tab drives this effect, not the filter
		const iv = setInterval(() => {
			muatDaftar();
			// Pick up a draft that Hermes finished in the meantime.
			if (thread && thread.draf_menunggu && !balasan.trim()) bukaThread(thread.santri_id);
		}, 30000);
		return () => clearInterval(iv);
	});
	// --- Analisis & Temuan (PR 3) ------------------------------------------------------
	const SENTIMEN: Record<Analisis["sentimen"], { label: string; cls: string }> = {
		positif: { label: "Positif", cls: "bg-success/10 text-success" },
		netral: { label: "Netral", cls: "bg-neutral-200/70 text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300" },
		perlu_perhatian: { label: "Perlu perhatian", cls: "bg-warning/10 text-warning" },
	};
	const KATEGORI: Record<string, string> = {
		jadwal: "Jadwal", guru: "Guru", materi: "Materi", teknis_zoom: "Teknis/Zoom", pembayaran: "Pembayaran", kesibukan: "Kesibukan", lainnya: "Lainnya",
	};
	const URGENSI_CLS: Record<string, string> = { tinggi: "text-error", sedang: "text-warning", rendah: "text-neutral-500" };
	const RISIKO: Record<string, { label: string; cls: string }> = {
		tinggi: { label: "Risiko berhenti tinggi", cls: "bg-error/10 text-error" },
		sedang: { label: "Risiko berhenti sedang", cls: "bg-warning/10 text-warning" },
		rendah: { label: "Risiko berhenti rendah", cls: "bg-success/10 text-success" },
		tidak_diketahui: { label: "Risiko belum terbaca", cls: "bg-neutral-200/70 text-neutral-600 dark:bg-neutral-800 dark:text-neutral-400" },
	};
	const KEPUASAN: Record<string, string> = { puas: "Puas", cukup: "Cukup", kurang: "Kurang", tidak_diketahui: "Belum terbaca" };

	let tlAktif = $state<number | null>(null);
	let tlCatatan = $state("");
	let tlError = $state("");
	async function selesaikanTL(a: Analisis, after: () => Promise<void> | void) {
		tlError = "";
		try {
			await api(`/app/sapa-mahasantri/analisis/${a.id}/tindak-lanjut`, { method: "PUT", body: JSON.stringify({ catatan: tlCatatan }) });
			tlAktif = null;
			tlCatatan = "";
			await after();
		} catch (e) {
			tlError = (e as Error).message;
		}
	}
	async function mintaAnalisis() {
		if (!thread) return;
		pesanError = "";
		try {
			await api(`/app/sapa-mahasantri/percakapan/${thread.santri_id}/analisis`, { method: "POST" });
			thread.analisis_diminta = true;
			thread.analisis_error = "";
		} catch (e) {
			pesanError = (e as Error).message;
		}
	}

	const JENIS_TEMUAN = [
		{ id: "tindak_lanjut", label: "Perlu tindak lanjut" },
		{ id: "masalah", label: "Masalah" },
		{ id: "usulan", label: "Usulan" },
		{ id: "", label: "Semua analisis" },
	] as const;
	let jenisTemuan = $state<string>("tindak_lanjut");
	let hariTemuan = $state(30);
	let temuan = $state<Temuan[]>([]);
	let temuanHalaman = $state(1);
	let temuanBerikut = $state(false);
	let temuanTerbuka = $state(0);
	let memuatTemuan = $state(false);
	let gagalTemuan = $state("");
	async function muatTemuan(halaman = 1) {
		memuatTemuan = true;
		gagalTemuan = "";
		try {
			const d = await api<{ items: Temuan[]; halaman: number; ada_berikut: boolean; tindak_lanjut_terbuka: number }>(
				`/app/sapa-mahasantri/temuan?jenis=${jenisTemuan}&hari=${hariTemuan}&halaman=${halaman}`,
			);
			temuan = halaman === 1 ? d.items : [...temuan, ...d.items];
			temuanHalaman = d.halaman;
			temuanBerikut = d.ada_berikut;
			temuanTerbuka = d.tindak_lanjut_terbuka;
		} catch (e) {
			gagalTemuan = (e as Error).message;
		} finally {
			memuatTemuan = false;
		}
	}
	$effect(() => {
		if (tab === "temuan") untrack(() => muatTemuan(1));
	});
	function bukaDiKotakMasuk(sid: number) {
		pilihTab("kotak-masuk");
		bukaThread(sid);
	}
	$effect(() => {
		const sid = props.santri;
		if (sid) untrack(() => bukaDiKotakMasuk(sid));
	});
</script>

{#snippet baris(a: Antrean, editable: boolean)}
	{@const pr = PRIORITAS[a.prioritas] ?? PRIORITAS.lama}
	{@const st = STATUS[a.status]}
	<li class="px-4 py-3 {a.status === 'batal' || a.status === 'dilewati' ? 'opacity-60' : ''}">
		<div class="flex items-start gap-3">
			<div class="min-w-0 flex-1">
				<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
					<a href="/app/riayah/santri/{a.santri_id}" use:inertia class="min-w-0 truncate font-medium text-neutral-900 hover:text-brand-700 dark:text-white dark:hover:text-brand-300">{a.santri_nama}</a>
					<span class="rounded-full px-2 py-0.5 text-[11px] font-medium {pr.cls}">{pr.label}</span>
					{#if a.uji}<span class="rounded-full bg-warning/10 px-2 py-0.5 text-[11px] font-medium text-warning">uji</span>{/if}
				</div>
				<p class="mt-0.5 truncate text-xs text-neutral-500">{a.nama_kelas || "Belum ada kelas"}</p>
				<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400">{a.alasan}</p>
				{#if a.last_error && a.status !== "terkirim"}<p class="mt-1 text-xs {a.status === 'gagal' ? 'text-error' : 'text-neutral-500'}">{a.last_error}</p>{/if}
			</div>
			<div class="shrink-0 text-right">
				<p class="text-xs font-medium {st.cls}">{st.label}{#if a.terkirim_at}&nbsp;<span class="tabular-nums">{a.terkirim_at}</span>{/if}</p>
				{#if a.percobaan > 1 && a.status !== "terkirim"}<p class="text-[11px] text-neutral-500">percobaan {a.percobaan}</p>{/if}
			</div>
		</div>
		<div class="mt-2 flex flex-wrap gap-2">
			<button type="button" class={btnGhost} aria-expanded={bukaPesan === a.id} onclick={() => (bukaPesan = bukaPesan === a.id ? null : a.id)}>{bukaPesan === a.id ? "Tutup pesan" : "Lihat pesan"}</button>
			{#if editable && a.status === "antre"}
				<button type="button" class={btnGhost} disabled={busy} onclick={() => mulaiUbah(a)}>Ubah pesan</button>
				<button type="button" class={btnGhost} disabled={busy} onclick={() => tunda(a)}>Tunda</button>
				<button type="button" class="{btnGhost} !text-error" disabled={busy} onclick={() => batalkan(a)}>Batalkan</button>
			{/if}
			{#if a.status === "gagal" && a.tanggal === p.ringkasan.tanggal}
				<button type="button" class={btnGhost} disabled={busy} onclick={() => kirimUlang(a)}>Kirim ulang</button>
			{/if}
		</div>
		{#if bukaPesan === a.id}
			{#if editPesan === a.id}
				<div class="mt-2 space-y-2">
					<textarea class="{field} min-h-40 font-[inherit]" bind:value={draftPesan} maxlength="1500"></textarea>
					<div class="flex justify-end gap-2">
						<button type="button" class={btnGhost} onclick={() => (editPesan = null)}>Batal</button>
						<button type="button" class={btnPrimary} disabled={busy} onclick={() => simpanPesan(a)}>Simpan pesan</button>
					</div>
				</div>
			{:else}
				<!-- WhatsApp-like bubble: what the santri will read -->
				<div class="mt-2 max-w-md whitespace-pre-line break-words rounded-2xl rounded-tl-sm bg-success/10 px-3.5 py-2.5 text-sm leading-relaxed text-neutral-800 dark:bg-success/15 dark:text-neutral-100" style="text-wrap: pretty">{a.pesan}</div>
			{/if}
		{/if}
	</li>
{/snippet}

{#snippet daftar(judul: string, sub: string, list: Antrean[], editable: boolean, kosong: string)}
	<section class={card}>
		<header class="flex items-baseline justify-between gap-3 border-b border-neutral-200/70 px-4 py-3 dark:border-white/[0.06]">
			<div class="min-w-0">
				<h2 class="text-sm font-semibold text-neutral-900 dark:text-white">{judul}</h2>
				<p class="text-xs text-neutral-500">{sub}</p>
			</div>
			<span class="text-xs tabular-nums text-neutral-500">{list.filter((a) => a.status !== "batal" && a.status !== "dilewati").length} santri</span>
		</header>
		{#if list.length === 0}
			<p class="px-4 py-8 text-center text-sm text-neutral-500">{kosong}</p>
		{:else}
			<ul class="divide-y divide-neutral-200/70 dark:divide-white/[0.06]">
				{#each list as a (a.id)}{@render baris(a, editable)}{/each}
			</ul>
		{/if}
	</section>
{/snippet}

{#snippet picker()}
	<div class="{card} space-y-3 p-4">
		<div class="flex items-center justify-between gap-3">
			<h3 class="min-w-0 text-sm font-semibold text-neutral-900 dark:text-white">{pickerMode === "antrean" ? "Tambah santri ke antrean" : "Santri tidak ingin disapa otomatis"}</h3>
			<button type="button" class={btnGhost} onclick={() => (pickerMode = null)}>Tutup</button>
		</div>
		<div class="grid gap-3 sm:grid-cols-[1fr_auto]">
			<label class={labelCls}>Cari nama santri aktif
				<span class="relative mt-1 block">
					<Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-neutral-400" />
					<input class="{field} pl-9" bind:value={cari} oninput={onCari} placeholder="min. 2 huruf" />
				</span>
			</label>
			{#if pickerMode === "antrean"}
				<label class={labelCls}>Tanggal kirim<input type="date" class="{field} mt-1" min={p.ringkasan.tanggal} bind:value={tanggalTambah} /></label>
			{:else}
				<label class={labelCls}>Alasan (opsional)<input class="{field} mt-1" bind:value={alasanOptout} maxlength="200" placeholder="mis. minta tidak dihubungi" /></label>
			{/if}
		</div>
		{#if mencari}<p class="text-xs text-neutral-500">Mencari…</p>{/if}
		{#if hasil.length > 0}
			<ul class="divide-y divide-neutral-200/70 rounded-lg border border-neutral-200/80 dark:divide-white/[0.06] dark:border-white/[0.06]">
				{#each hasil as s (s.id)}
					<li class="flex items-center justify-between gap-3 px-3 py-2">
						<div class="min-w-0">
							<p class="truncate text-sm font-medium text-neutral-900 dark:text-white">{s.nama}</p>
							<p class="truncate text-xs text-neutral-500">{s.kelas || "Belum ada kelas"} · {s.kontak_terakhir ? `kontak terakhir ${s.kontak_terakhir}` : "belum pernah dikontak"}{s.no_wa_valid ? "" : " · nomor WA tidak valid"}</p>
						</div>
						<button type="button" class="{btnGhost} shrink-0" disabled={busy || (pickerMode === "antrean" && !s.no_wa_valid)} onclick={() => pilihSantri(s)}>{pickerMode === "antrean" ? "Tambah" : "Jangan sapa"}</button>
					</li>
				{/each}
			</ul>
		{:else if cari.trim().length >= 2 && !mencari}
			<p class="text-xs text-neutral-500">Tidak ada santri aktif yang cocok.</p>
		{/if}
	</div>
{/snippet}

{#snippet kartuAnalisis(a: Analisis, after: () => Promise<void> | void)}
	{@const se = SENTIMEN[a.sentimen] ?? SENTIMEN.netral}
	<div class="space-y-2">
		<div class="flex flex-wrap items-center gap-2">
			<span class="rounded-full px-2 py-0.5 text-[11px] font-medium {se.cls}">{se.label}</span>
			{#if a.tindak_lanjut_status === "perlu"}<span class="inline-flex items-center gap-1 rounded-full bg-error/10 px-2 py-0.5 text-[11px] font-medium text-error"><TriangleAlert class="h-3 w-3" />Perlu tindak lanjut</span>{/if}
			<span class="text-[11px] tabular-nums text-neutral-500">{a.waktu}</span>
		</div>
		<p class="text-sm leading-relaxed text-neutral-800 dark:text-neutral-200" style="text-wrap: pretty">{a.ringkasan}</p>
		{#if (a.masalah ?? []).length > 0}
			<ul class="space-y-1">
				{#each a.masalah ?? [] as m, i (i)}
					<li class="text-xs text-neutral-700 dark:text-neutral-300"><span class="font-medium {URGENSI_CLS[m.urgensi]}">{KATEGORI[m.kategori] ?? m.kategori} · {m.urgensi}</span>: {m.deskripsi}</li>
				{/each}
			</ul>
		{/if}
		{#if (a.usulan ?? []).length > 0}
			<ul class="space-y-1">
				{#each a.usulan ?? [] as u, i (i)}
					<li class="flex gap-1.5 text-xs text-neutral-700 dark:text-neutral-300"><Lightbulb class="mt-0.5 h-3 w-3 shrink-0 text-sand-500" />{u}</li>
				{/each}
			</ul>
		{/if}
		{#if a.saran_tindak_lanjut}<p class="text-xs text-neutral-600 dark:text-neutral-400"><span class="font-medium">Saran:</span> {a.saran_tindak_lanjut}</p>{/if}
		{#if a.tindak_lanjut_status === "selesai"}
			<p class="rounded-lg bg-success/5 px-2.5 py-1.5 text-xs text-neutral-700 dark:text-neutral-300"><span class="font-medium text-success">Ditindaklanjuti</span> {a.tindak_lanjut_oleh ? `oleh ${a.tindak_lanjut_oleh}` : ""} · {a.tindak_lanjut_at}: {a.tindak_lanjut_catatan}</p>
		{:else if a.tindak_lanjut_status === "perlu"}
			{#if tlAktif === a.id}
				<div class="space-y-2">
					<textarea class="{field} min-h-16 text-xs" bind:value={tlCatatan} maxlength="500" placeholder="Apa yang sudah dilakukan? mis. sudah dipindah ke jadwal Ahad pagi"></textarea>
					{#if tlError}<p class="text-xs text-error">{tlError}</p>{/if}
					<div class="flex justify-end gap-2">
						<button type="button" class={btnGhost} onclick={() => (tlAktif = null)}>Batal</button>
						<button type="button" class={btnGhost} onclick={() => selesaikanTL(a, after)}>Simpan</button>
					</div>
				</div>
			{:else}
				<button type="button" class={btnGhost} onclick={() => { tlAktif = a.id; tlCatatan = ""; tlError = ""; }}>Tandai sudah ditindaklanjuti</button>
			{/if}
		{/if}
	</div>
{/snippet}

{#snippet panelWawasan(t: Thread)}
	<section class="{card} flex flex-col gap-4 p-4">
		<div class="flex items-start justify-between gap-2">
			<div>
				<h3 class="flex items-center gap-1.5 text-sm font-semibold text-neutral-900 dark:text-white"><Brain class="h-4 w-4 text-secondary-500" />Analisis & profil</h3>
				<p class="text-[11px] text-neutral-500">Dugaan AI dari percakapan. Periksa dengan isi chat.</p>
			</div>
			{#if t.draf_aktif}
				<button type="button" class={btnGhost} disabled={t.analisis_diminta} onclick={mintaAnalisis}>{t.analisis_diminta ? "Diproses…" : "Analisis sekarang"}</button>
			{/if}
		</div>
		{#if t.analisis_error}<p class="text-xs text-error">Analisis terakhir gagal: {t.analisis_error}</p>{/if}
		{#if t.profil}
			{@const r = RISIKO[t.profil.risiko_berhenti] ?? RISIKO.tidak_diketahui}
			<div class="space-y-2 rounded-lg bg-neutral-50 p-3 dark:bg-white/[0.03]">
				<div class="flex flex-wrap gap-1.5">
					<span class="rounded-full px-2 py-0.5 text-[11px] font-medium {r.cls}">{r.label}</span>
					<span class="rounded-full bg-neutral-200/70 px-2 py-0.5 text-[11px] font-medium text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300">Kepuasan: {KEPUASAN[t.profil.kepuasan] ?? t.profil.kepuasan}</span>
				</div>
				<dl class="grid gap-1.5 text-xs">
					{#each [["Motivasi", t.profil.motivasi], ["Waktu nyaman", t.profil.waktu_nyaman], ["Gaya komunikasi", t.profil.gaya_komunikasi], ["Minat lanjutan", t.profil.minat_lanjutan], ["Sinyal risiko", t.profil.sinyal_risiko], ["Catatan", t.profil.catatan]] as [k, v] (k)}
						{#if v}<div><dt class="text-neutral-500">{k}</dt><dd class="text-neutral-800 dark:text-neutral-200">{v}</dd></div>{/if}
					{/each}
				</dl>
				{#if t.profil.updated_at}<p class="text-[11px] text-neutral-500">Diperbarui {t.profil.updated_at}</p>{/if}
			</div>
		{:else}
			<p class="text-xs text-neutral-500">Profil terbentuk setelah analisis pertama. Analisis berjalan otomatis 24 jam setelah percakapan sepi, atau saat ditandai selesai.</p>
		{/if}
		{#each t.analisis ?? [] as a (a.id)}
			<div class="border-t border-neutral-200/70 pt-3 dark:border-white/[0.06]">{@render kartuAnalisis(a, () => bukaThread(t.santri_id, true))}</div>
		{/each}
	</section>
{/snippet}

<AppLayout user={props.user}>
	<div class="mx-auto max-w-6xl space-y-4 px-4 py-5 sm:space-y-5 sm:px-6 sm:py-6">
		<!-- Header -->
		<div class="flex flex-wrap items-start justify-between gap-3 sm:gap-4">
			<div class="min-w-0">
				<h1 class="text-2xl font-semibold tracking-tight text-neutral-900 sm:text-3xl dark:text-white" style="text-wrap: balance">Sapa Mahasantri</h1>
				<p class="mt-1 max-w-2xl text-sm text-neutral-600 dark:text-neutral-400" style="text-wrap: pretty">Setiap hari, nomor Admin Kelas menyapa {p.pengaturan.kuota_harian} santri secara bergiliran sampai semua santri aktif tersapa. Pesan pembuka dikirim otomatis dari template yang Anda setujui; balasan santri tetap dijawab Admin.</p>
			</div>
			<div class="flex w-full items-center justify-between gap-2 sm:w-auto sm:justify-end">
				<span class="inline-flex items-center gap-2 rounded-full border border-neutral-200/80 px-3 py-1.5 text-xs font-medium text-neutral-700 dark:border-white/[0.08] dark:text-neutral-300">
					<span class="h-2 w-2 rounded-full {STATUS_UMUM[p.ringkasan.status].dot}"></span>{STATUS_UMUM[p.ringkasan.status].label}
				</span>
				<button type="button" class={p.pengaturan.aktif ? btnGhost : btnPrimary} disabled={busy} onclick={toggleAktif}>
					{#if !p.pengaturan.aktif}<Send class="h-4 w-4" />{/if}{p.pengaturan.aktif ? "Matikan" : "Nyalakan"}
				</button>
			</div>
		</div>

		{#if props.flash?.success}<div class="rounded-xl border border-success/20 bg-success/10 px-4 py-3 text-sm font-medium text-success">{props.flash.success}</div>{/if}
		{#if props.flash?.error}<div class="rounded-xl border border-error/20 bg-error/10 px-4 py-3 text-sm font-medium text-error">{props.flash.error}</div>{/if}

		<StatusKirimAdminKelas status={p.status} {busy} onSaklar={setSaklar} />

		<!-- Hero: today's beads (focal) + the round -->
		<div class="grid gap-4 md:grid-cols-2 lg:grid-cols-[1.6fr_1fr]">
			<section class="{card} p-4 sm:p-5">
				<p class={meta}>Hari ini · {tanggalPanjang(p.ringkasan.tanggal)}</p>
				<div class="mt-2 flex items-end gap-3">
					<p class="text-4xl font-semibold leading-none tracking-tight sm:text-5xl text-neutral-900 tabular-nums dark:text-white">{p.ringkasan.terkirim_hari_ini}</p>
					<p class="pb-1 text-sm text-neutral-500">dari {p.ringkasan.kuota_harian} santri tersapa</p>
				</div>
				<!-- Signature: one bead per quota slot, filled as greetings go out -->
				<div class="mt-4 flex flex-wrap gap-1.5 sm:gap-2" role="img" aria-label="{p.ringkasan.terkirim_hari_ini} dari {p.ringkasan.kuota_harian} sapaan hari ini terkirim">
					{#each manik as m, i (i)}
						<span class="h-3.5 w-3.5 rounded-full transition-colors sm:h-4 sm:w-4 duration-200 {m === 'terkirim' ? 'bg-brand-500 shadow-[0_0_0_3px] shadow-brand-400/20' : m === 'gagal' ? 'bg-error/80' : m === 'antre' ? 'border-2 border-brand-400/70' : 'border-2 border-dashed border-neutral-300 dark:border-neutral-700'}"></span>
					{/each}
				</div>
				<p class="mt-4 text-sm text-neutral-600 dark:text-neutral-400">{p.ringkasan.catatan}</p>
				{#if !p.ringkasan.perangkat_siap}
					<p class="mt-2 text-xs text-error">Device GOWA "{p.ringkasan.perangkat || "admin_kelas"}" belum bisa dipakai. Cek di <a class="underline" href="/app/integrasi-whatsapp">Integrasi WhatsApp</a>.</p>
				{/if}
			</section>
			<section class="{card} flex flex-col p-4 sm:p-5">
				<p class={meta}>Putaran sapaan</p>
				<p class="mt-2 text-2xl font-semibold tracking-tight text-neutral-900 tabular-nums dark:text-white">{p.ringkasan.tersapa_siklus}<span class="text-base font-medium text-neutral-500"> / {p.ringkasan.santri_aktif} santri</span></p>
				<div class="mt-3 h-2 overflow-hidden rounded-full bg-neutral-200/80 dark:bg-neutral-800">
					<div class="h-full rounded-full bg-brand-500 transition-[width] duration-300" style="width: {persenSiklus}%"></div>
				</div>
				<p class="mt-3 text-xs text-neutral-600 dark:text-neutral-400">Satu putaran ±{p.ringkasan.perkiraan_siklus_hari} hari dengan {p.ringkasan.kuota_harian} santri per hari. {#if sisaHariSiklus > 0}Sisa ±{sisaHariSiklus} hari untuk {p.ringkasan.santri_aktif - p.ringkasan.tersapa_siklus} santri.{/if}</p>
				<dl class="mt-4 grid grid-cols-3 gap-3 border-t border-neutral-200/70 pt-3 text-sm md:mt-auto dark:border-white/[0.06]">
					<div><dt class="text-xs text-neutral-500" title="Santri aktif yang dikontak (sapaan, rapor, atau percakapan Admin) dalam {p.ringkasan.cakupan_kontak_hari} hari terakhir">Cakupan {p.ringkasan.cakupan_kontak_hari} hari</dt><dd class="font-semibold tabular-nums text-neutral-900 dark:text-white">{Math.round(p.ringkasan.cakupan_kontak_persen)}%</dd></div>
					<div><dt class="text-xs text-neutral-500">Terkirim 7 hari</dt><dd class="font-semibold tabular-nums text-neutral-900 dark:text-white">{p.ringkasan.terkirim_7_hari}</dd></div>
					<div><dt class="text-xs text-neutral-500">Gagal 7 hari</dt><dd class="font-semibold tabular-nums {p.ringkasan.gagal_7_hari ? 'text-error' : 'text-neutral-900 dark:text-white'}">{p.ringkasan.gagal_7_hari}</dd></div>
				</dl>
			</section>
		</div>

		<!-- Tabs -->
		<div class="tab-scroll -mx-4 flex gap-1 overflow-x-auto border-b border-neutral-200/80 pl-4 pr-10 sm:mx-0 sm:pl-0 lg:pr-0 dark:border-white/[0.06]" role="tablist" bind:this={tabBar}>
			{#each TABS as t (t.id)}
				{@const Icon = t.icon}
				<button type="button" role="tab" aria-selected={tab === t.id} data-tab={t.id} class="-mb-px inline-flex min-h-11 shrink-0 items-center gap-2 border-b-2 px-3 py-2 text-sm font-medium transition-colors {tab === t.id ? 'border-brand-500 text-neutral-900 dark:text-white' : 'border-transparent text-neutral-500 hover:text-neutral-800 dark:hover:text-neutral-200'}" onclick={() => pilihTab(t.id)}>
					<Icon class="h-4 w-4" />{t.label}{#if t.id === "temuan" && p.ringkasan.tindak_lanjut_terbuka > 0}<span class="rounded-full bg-error/10 px-1.5 text-[11px] font-semibold tabular-nums text-error">{p.ringkasan.tindak_lanjut_terbuka}</span>{/if}{#if t.id === "kotak-masuk" && p.ringkasan.perlu_dibalas > 0}<span class="rounded-full bg-warning/15 px-1.5 text-[11px] font-semibold tabular-nums text-warning">{p.ringkasan.perlu_dibalas}</span>{/if}
				</button>
			{/each}
		</div>

		{#if tab === "dashboard"}
			<SapaDashboard onBukaChat={bukaDiKotakMasuk} onBukaTab={pilihTab} />
		{:else if tab === "kotak-masuk"}
			{#if !p.ringkasan.kotak_masuk_aktif}
				<div class="break-words rounded-xl border border-warning/30 bg-warning/5 px-4 py-3 text-sm text-neutral-700 dark:text-neutral-300">
					Balasan santri belum bisa masuk ke sini: <span class="tabular-nums lining-nums text-xs">SAPA_GOWA_WEBHOOK_SECRET</span> belum diisi dan webhook GOWA device <span class="tabular-nums lining-nums text-xs">{p.ringkasan.perangkat || "admin-kelas"}</span> belum diarahkan ke <span class="tabular-nums lining-nums text-xs">/integrations/gowa/admin-kelas</span>.
				</div>
			{/if}
			<div class="grid gap-4 lg:min-h-[32rem] lg:grid-cols-[20rem_1fr] 2xl:grid-cols-[20rem_1fr_22rem]">
				<!-- Thread list -->
				<section class="{card} flex max-h-[70dvh] min-h-0 flex-col lg:max-h-none {aktifSid !== null ? 'hidden lg:flex' : ''}">
					<div class="flex gap-1 overflow-x-auto border-b border-neutral-200/70 p-2 dark:border-white/[0.06]">
						{#each FILTER as f (f.id)}
							<button type="button" class="min-h-10 shrink-0 rounded-lg px-2.5 py-1.5 text-xs font-medium sm:min-h-8 {filter === f.id ? 'bg-brand-400/15 text-brand-800 dark:text-brand-200' : 'text-neutral-600 hover:bg-neutral-100 dark:text-neutral-400 dark:hover:bg-neutral-800'}" onclick={() => pilihFilter(f.id)}>
								{f.label}{#if f.id && jumlahStatus[f.id]}&nbsp;<span class="tabular-nums">{jumlahStatus[f.id]}</span>{/if}
							</button>
						{/each}
					</div>
					{#if gagalDaftar}
						<p class="px-4 py-6 text-center text-sm text-error">{gagalDaftar}</p>
					{:else if memuatDaftar && daftarPercakapan.length === 0}
						<p class="px-4 py-6 text-center text-sm text-neutral-500">Memuat…</p>
					{:else if daftarPercakapan.length === 0}
						<div class="flex flex-col items-center gap-2 px-4 py-12 text-center">
							<CheckCheck class="h-6 w-6 text-neutral-400" />
							<p class="text-sm text-neutral-500">{filter === "perlu_dibalas" ? "Semua balasan santri sudah dijawab." : "Belum ada percakapan."}</p>
						</div>
					{:else}
						<ul class="min-h-0 flex-1 divide-y divide-neutral-200/70 overflow-y-auto dark:divide-white/[0.06]">
							{#each daftarPercakapan as c (c.santri_id)}
								<li>
									<button type="button" class="flex w-full items-start gap-3 px-4 py-3 text-left transition-colors hover:bg-neutral-50 dark:hover:bg-white/[0.03] {aktifSid === c.santri_id ? 'bg-brand-400/[0.08]' : ''}" onclick={() => bukaThread(c.santri_id)}>
										<span class="mt-1.5 h-2 w-2 shrink-0 rounded-full {c.status === 'perlu_dibalas' ? 'bg-warning' : c.status === 'selesai' ? 'bg-neutral-300 dark:bg-neutral-700' : 'bg-brand-400'}"></span>
										<span class="min-w-0 flex-1">
											<span class="flex items-baseline justify-between gap-2">
												<span class="truncate text-sm {c.belum_dibaca ? 'font-semibold text-neutral-900 dark:text-white' : 'font-medium text-neutral-800 dark:text-neutral-200'}">{c.santri_nama}</span>
												<span class="shrink-0 text-[11px] tabular-nums text-neutral-500">{c.pesan_terakhir_at.slice(5)}</span>
											</span>
											<span class="mt-0.5 block truncate text-xs text-neutral-500">{c.pesan_terakhir}</span>
											{#if c.ada_draf && c.status === "perlu_dibalas"}<span class="mt-1 inline-flex items-center gap-1 text-[11px] font-medium text-secondary-700 dark:text-secondary-300"><Sparkles class="h-3 w-3" />draf siap</span>{/if}
										</span>
										{#if c.belum_dibaca}<span class="shrink-0 rounded-full bg-brand-500 px-1.5 text-[11px] font-semibold tabular-nums text-white">{c.belum_dibaca}</span>{/if}
									</button>
								</li>
							{/each}
						</ul>
					{/if}
				</section>

				<!-- Thread -->
				<section bind:this={threadBox} class="{card} flex scroll-mt-20 flex-col lg:min-h-[32rem] {aktifSid === null ? 'hidden lg:flex' : ''}">
					{#if !thread}
						<div class="flex flex-1 flex-col items-center justify-center gap-2 p-8 text-center">
							<Inbox class="h-7 w-7 text-neutral-300 dark:text-neutral-700" />
							<p class="max-w-xs text-sm text-neutral-500">{memuatThread ? "Memuat percakapan…" : "Pilih percakapan untuk membaca dan membalas."}</p>
						</div>
					{:else}
						<header class="flex items-start gap-2 border-b border-neutral-200/70 px-3 py-3 sm:gap-3 sm:px-4 dark:border-white/[0.06]">
							<button type="button" class="{btnGhost} w-11 shrink-0 px-0 lg:hidden" onclick={() => { aktifSid = null; thread = null; }} aria-label="Kembali ke daftar"><ArrowLeft class="h-4 w-4" /></button>
							<div class="min-w-0 flex-1">
								<a href="/app/riayah/santri/{thread.santri_id}" class="font-semibold text-neutral-900 hover:text-brand-700 dark:text-white dark:hover:text-brand-300">{thread.santri_nama}</a>
								<p class="truncate text-xs text-neutral-500">{[thread.nama_kelas, thread.guru, thread.lama_belajar && `${thread.lama_belajar} belajar`, thread.santri_status !== "aktif" && thread.santri_status].filter(Boolean).join(" · ")}</p>
							</div>
							{#if thread.status === "selesai"}
								<button type="button" class="{btnGhost} shrink-0" onclick={() => ubahStatus("perlu_dibalas")}>Buka lagi</button>
							{:else}
								<button type="button" class="{btnGhost} shrink-0" onclick={() => ubahStatus("selesai")} aria-label="Tandai selesai"><CheckCheck class="h-4 w-4" /><span class="hidden sm:inline">Tandai selesai</span><span class="sm:hidden">Selesai</span></button>
							{/if}
						</header>
						<div bind:this={scroller} class="max-h-[55dvh] min-h-48 flex-1 space-y-3 overflow-y-auto bg-neutral-50/60 px-3 py-4 sm:px-4 lg:max-h-[28rem] dark:bg-neutral-950/30">
							{#each thread.pesan ?? [] as m (m.id)}
								<div class="flex {m.arah === 'keluar' ? 'justify-end' : 'justify-start'}">
									<div class="min-w-0 max-w-[85%] sm:max-w-[80%]">
										<div class="whitespace-pre-line break-words rounded-2xl px-3.5 py-2 text-sm leading-relaxed {m.arah === 'keluar' ? 'rounded-br-sm bg-brand-500/12 text-neutral-900 dark:bg-brand-400/15 dark:text-neutral-100' : 'rounded-bl-sm bg-white text-neutral-900 shadow-[0_0_0_1px_rgba(0,0,0,.05),0_1px_2px_rgba(0,0,0,.05)] dark:bg-neutral-800 dark:text-neutral-100'}" style="text-wrap: pretty">{m.isi}</div>
										<p class="mt-1 px-1 text-[11px] text-neutral-500 {m.arah === 'keluar' ? 'text-right' : ''}">{m.waktu.slice(5)}{#if SUMBER[m.sumber]} · {SUMBER[m.sumber]}{/if}{#if m.pengirim} · {m.pengirim}{/if}</p>
									</div>
								</div>
							{:else}
								<p class="py-8 text-center text-sm text-neutral-500">Belum ada pesan.</p>
							{/each}
						</div>
						<footer class="space-y-2 border-t border-neutral-200/70 p-3 dark:border-white/[0.06]">
							{#if balasanDariDraf}
								<p class="flex items-center gap-1.5 text-xs font-medium text-secondary-700 dark:text-secondary-300"><Sparkles class="h-3.5 w-3.5" />Draf dari AI. Baca dan sesuaikan sebelum dikirim.</p>
							{:else if thread.draf_menunggu}
								<p class="text-xs text-neutral-500">AI sedang menyiapkan draf balasan…</p>
							{:else if thread.draf_error && thread.status === "perlu_dibalas"}
								<p class="text-xs text-error">Draf AI gagal: {thread.draf_error}</p>
							{/if}
							<textarea class="{field} min-h-24 resize-y" bind:value={balasan} oninput={() => (balasanDariDraf = false)} maxlength="4000" placeholder="Tulis balasan untuk {thread.santri_nama}…"></textarea>
							{#if pesanError}<p class="text-xs text-error">{pesanError}</p>{/if}
							<div class="flex flex-wrap items-center justify-between gap-2">
								{#if thread.draf_aktif}
									<button type="button" class={btnGhost} onclick={drafUlang}><RefreshCw class="h-3.5 w-3.5" />Buat draf baru</button>
								{:else}
									<span class="text-[11px] text-neutral-500">Draf AI belum aktif (SAPA_HERMES_URL).</span>
								{/if}
								<button type="button" class="{btnPrimary} w-full sm:w-auto" disabled={mengirim || !balasan.trim()} onclick={kirimBalasan}><Send class="h-4 w-4" />{mengirim ? "Mengirim…" : "Kirim lewat WhatsApp"}</button>
							</div>
						</footer>
					{/if}
				</section>
				{#if thread}
					<div class="lg:col-start-2 2xl:col-start-auto {aktifSid === null ? 'hidden lg:block' : ''}">{@render panelWawasan(thread)}</div>
				{/if}
			</div>
		{:else if tab === "temuan"}
			<div class="flex flex-wrap items-center justify-between gap-3">
				<div class="flex flex-wrap gap-1">
					{#each JENIS_TEMUAN as j (j.id)}
						<button type="button" class="min-h-10 rounded-lg px-2.5 py-1.5 text-xs font-medium sm:min-h-8 {jenisTemuan === j.id ? 'bg-brand-400/15 text-brand-800 dark:text-brand-200' : 'text-neutral-600 hover:bg-neutral-100 dark:text-neutral-400 dark:hover:bg-neutral-800'}" onclick={() => { jenisTemuan = j.id; muatTemuan(1); }}>
							{j.label}{#if j.id === "tindak_lanjut" && temuanTerbuka}&nbsp;<span class="tabular-nums">{temuanTerbuka}</span>{/if}
						</button>
					{/each}
				</div>
				{#if jenisTemuan !== "tindak_lanjut"}
					<label class="flex items-center gap-2 text-xs text-neutral-600 dark:text-neutral-400">Periode
						<select class="{field} !w-auto !py-1.5" bind:value={hariTemuan} onchange={() => muatTemuan(1)}>
							<option value={7}>7 hari</option><option value={14}>14 hari</option><option value={30}>30 hari</option><option value={90}>90 hari</option>
						</select>
					</label>
				{/if}
			</div>
			<p class="text-xs text-neutral-500">Ringkasan, masalah, dan usulan adalah dugaan AI dari percakapan, bukan kesimpulan. Masalah berurgensi tinggi atau risiko berhenti tinggi otomatis masuk "Perlu tindak lanjut" sampai Admin menutupnya.</p>
			{#if gagalTemuan}
				<p class="text-sm text-error">{gagalTemuan}</p>
			{:else if memuatTemuan && temuan.length === 0}
				<p class="text-sm text-neutral-500">Memuat…</p>
			{:else if temuan.length === 0}
				<div class="{card} flex flex-col items-center gap-2 px-4 py-12 text-center">
					<CheckCheck class="h-6 w-6 text-neutral-400" />
					<p class="text-sm text-neutral-500">{jenisTemuan === "tindak_lanjut" ? "Tidak ada temuan yang menunggu tindak lanjut." : "Belum ada analisis di periode ini."}</p>
				</div>
			{:else}
				<div class="grid gap-4 md:grid-cols-2">
					{#each temuan as t (t.id)}
						<article class="{card} p-4">
							<header class="mb-3 flex items-start justify-between gap-2">
								<div class="min-w-0">
									<button type="button" class="block max-w-full truncate text-left text-sm font-semibold text-neutral-900 hover:text-brand-700 dark:text-white dark:hover:text-brand-300" onclick={() => bukaDiKotakMasuk(t.santri_id)}>{t.santri_nama}</button>
									<p class="truncate text-xs text-neutral-500">{t.nama_kelas || "Belum ada kelas"}</p>
								</div>
								<button type="button" class="{btnGhost} shrink-0" onclick={() => bukaDiKotakMasuk(t.santri_id)}>Buka chat</button>
							</header>
							{@render kartuAnalisis(t, () => muatTemuan(1))}
						</article>
					{/each}
				</div>
				{#if temuanBerikut}<div class="flex justify-center"><button type="button" class={btnGhost} disabled={memuatTemuan} onclick={() => muatTemuan(temuanHalaman + 1)}>Muat lebih banyak</button></div>{/if}
			{/if}
		{:else if tab === "antrean"}
			<div class="flex flex-wrap items-center justify-between gap-3">
				<p class="text-xs text-neutral-500">Urutan: santri baru → penanda riayah → momen belajar → paling lama tidak dikontak. Santri yang dikontak dalam {p.pengaturan.lewati_hari} hari terakhir dilewati.</p>
				<button type="button" class={btnGhost} onclick={() => bukaPicker("antrean")}><Plus class="h-4 w-4" />Tambah santri</button>
			</div>
			{#if pickerMode === "antrean"}{@render picker()}{/if}
			<div class="grid gap-4 lg:grid-cols-2">
				{@render daftar("Hari ini", tanggalPanjang(p.ringkasan.tanggal), p.hari_ini, true, p.pengaturan.aktif ? "Belum ada antrean hari ini." : "Antrean hari ini disusun saat Sapa Mahasantri dinyalakan.")}
				{@render daftar("Besok", `${tanggalPanjang(p.tanggal_besok)} · bisa diubah sebelum dikirim`, p.besok, true, "Antrean besok disusun otomatis dalam satu menit.")}
			</div>
		{:else if tab === "template"}
			<div class="flex flex-wrap items-center justify-between gap-3">
				<p class="max-w-2xl text-xs text-neutral-500">Satu template aktif dipilih acak untuk setiap santri, supaya pesan tidak identik. Pesan identik berulang adalah pemicu utama nomor diblokir WhatsApp.</p>
				<button type="button" class={btnGhost} disabled={editTpl !== null} onclick={() => mulaiTemplate()}><Plus class="h-4 w-4" />Template baru</button>
			</div>
			{#if p.guru_tanpa_jenis_kelamin?.length}
				{@const daftarGuru = p.guru_tanpa_jenis_kelamin}
				<div class="flex gap-3 rounded-xl border border-warning/30 bg-warning/10 px-4 py-3 text-sm text-neutral-800 dark:text-neutral-200">
					<TriangleAlert class="mt-0.5 h-4 w-4 shrink-0 text-warning" />
					<p>
						<span class="font-semibold">{daftarGuru.length} guru belum diisi jenis kelaminnya,</span> jadi {"{guru}"} tampil tanpa Ustadz/Ustadzah untuk santri mereka:
						{daftarGuru.slice(0, 8).join(", ")}{daftarGuru.length > 8 ? `, dan ${daftarGuru.length - 8} lainnya` : ""}.
						Minta Koordinator Guru melengkapinya di menu Data Guru.
					</p>
				</div>
			{/if}
			{#if editTpl !== null}
				<form class="{card} grid gap-4 p-4 lg:grid-cols-2" onsubmit={simpanTemplate}>
					<div class="space-y-3">
						<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">{editTpl === 0 ? "Template baru" : "Ubah template"}</h3>
						<div class="grid gap-3 sm:grid-cols-2">
							<label class={labelCls}>Tema
								<select class="{field} mt-1" bind:value={tplForm.tema}>
									{#each Object.entries(TEMA) as [k, v] (k)}<option value={k}>{v.label}</option>{/each}
								</select>
							</label>
							<label class={labelCls}>Nama<input class="{field} mt-1" bind:value={tplForm.nama} maxlength="80" required /></label>
						</div>
						<label class={labelCls}>Isi pesan
							<textarea bind:this={tplArea} class="{field} mt-1 min-h-48" bind:value={tplForm.isi} maxlength="1500" required></textarea>
						</label>
						<div class="flex flex-wrap gap-1.5">
							{#each p.variabel as v (v)}
								<button type="button" class="min-h-9 rounded-md border border-neutral-300 px-2.5 py-1 tabular-nums lining-nums text-[11px] text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800" onclick={() => sisipkan(v)}>{v}</button>
							{/each}
						</div>
						<p class="text-xs text-neutral-500">{"{guru}"} sudah termasuk sapaan: <span class="font-medium text-neutral-700 dark:text-neutral-300">Ustadz</span> untuk guru ikhwan, <span class="font-medium text-neutral-700 dark:text-neutral-300">Ustadzah</span> untuk guru akhwat, diikuti nama depan. Tidak perlu menulis "Ustadz" sendiri.</p>
						<label class="inline-flex min-h-11 items-center gap-2 text-sm text-neutral-800 dark:text-neutral-200"><input type="checkbox" class="h-4 w-4 accent-brand-600" bind:checked={tplForm.is_aktif} /> Aktif dipakai</label>
						<div class="flex justify-end gap-2">
							<button type="button" class={btnGhost} onclick={() => (editTpl = null)}>Batal</button>
							<button type="submit" class={btnPrimary} disabled={busy}>Simpan template</button>
						</div>
					</div>
					<div>
						<p class={meta}>Pratinjau (data contoh)</p>
						<div class="mt-2 rounded-2xl bg-neutral-100 p-4 dark:bg-neutral-900/70">
							<div class="max-w-sm whitespace-pre-line rounded-2xl rounded-tl-sm bg-white px-3.5 py-2.5 text-sm leading-relaxed text-neutral-800 shadow-[0_0_0_1px_rgba(0,0,0,.05),0_1px_2px_rgba(0,0,0,.06)] dark:bg-neutral-800 dark:text-neutral-100" style="text-wrap: pretty">{pratinjau || "Pesan akan tampil di sini."}</div>
						</div>
					</div>
				</form>
			{/if}
			<div class="grid gap-4 md:grid-cols-2">
				{#each Object.entries(TEMA) as [k, v] (k)}
					{@const list = templates.filter((t) => t.tema === k)}
					<section class="{card} flex flex-col">
						<header class="flex items-start justify-between gap-3 border-b border-neutral-200/70 px-4 py-3 dark:border-white/[0.06]">
							<div>
								<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">{v.label}</h3>
								<p class="text-xs text-neutral-500">{v.hint}</p>
							</div>
							<span class="text-xs tabular-nums {list.some((t) => t.is_aktif) ? 'text-neutral-500' : 'text-warning'}">{list.filter((t) => t.is_aktif).length} aktif</span>
						</header>
						<ul class="divide-y divide-neutral-200/70 dark:divide-white/[0.06]">
							{#each list as t (t.id)}
								<li class="px-4 py-3 {t.is_aktif ? '' : 'opacity-60'}">
									<div class="flex flex-wrap items-center justify-between gap-2">
										<p class="min-w-0 text-sm font-medium text-neutral-900 dark:text-white">{t.nama}</p>
										<div class="flex gap-2">
											<button type="button" class={btnGhost} disabled={busy || editTpl !== null} onclick={() => mulaiTemplate(t)}>Ubah</button>
											<button type="button" class={btnGhost} disabled={busy} onclick={() => toggleTemplate(t)}>{t.is_aktif ? "Nonaktifkan" : "Aktifkan"}</button>
										</div>
									</div>
									<p class="mt-1 line-clamp-3 whitespace-pre-line text-xs text-neutral-600 dark:text-neutral-400">{t.isi}</p>
								</li>
							{:else}
								<li class="px-4 py-6 text-center text-xs text-neutral-500">Belum ada template. Santri bertema ini memakai template "Sapa rutin".</li>
							{/each}
						</ul>
						<div class="mt-auto px-4 pb-2"><button type="button" class="inline-flex min-h-11 items-center text-xs font-medium text-brand-700 sm:min-h-8 hover:underline dark:text-brand-300" disabled={editTpl !== null} onclick={() => mulaiTemplate(undefined, k)}>+ Tambah ke {v.label.toLowerCase()}</button></div>
					</section>
				{/each}
			</div>
		{:else if tab === "pengingat"}
			<PengingatTab />
		{:else if tab === "rapor"}
			<RaporTab />
		{:else if tab === "pengaturan"}
			<form class="{card} max-w-3xl space-y-5 p-4 sm:p-5" onsubmit={simpanPengaturan}>
				<div class="grid grid-cols-2 gap-4 sm:grid-cols-3">
					<label class="{labelCls} col-span-2 sm:col-span-1">Santri per hari<input type="number" min="1" max="100" class="{field} mt-1 tabular-nums" bind:value={form.kuota_harian} /></label>
					<label class={labelCls}>Jam mulai (WIB)<input type="time" class="{field} mt-1" bind:value={form.jam_mulai} /></label>
					<label class={labelCls}>Jam selesai (WIB)<input type="time" class="{field} mt-1" bind:value={form.jam_selesai} /></label>
					<label class={labelCls}>Jeda minimal antar pesan (detik)<input type="number" min="20" max="3600" class="{field} mt-1 tabular-nums" bind:value={form.jeda_min_detik} /></label>
					<label class={labelCls}>Jeda maksimal antar pesan (detik)<input type="number" min="20" max="3600" class="{field} mt-1 tabular-nums" bind:value={form.jeda_max_detik} /></label>
					<label class="{labelCls} col-span-2 sm:col-span-1">Lewati jika dikontak dalam (hari)<input type="number" min="0" max="90" class="{field} mt-1 tabular-nums" bind:value={form.lewati_hari} /></label>
				</div>
				<p class="text-xs text-neutral-500">Dengan {form.kuota_harian || 0} santri per hari, satu putaran {p.ringkasan.santri_aktif} santri butuh ±{form.kuota_harian ? Math.ceil(p.ringkasan.santri_aktif / Number(form.kuota_harian)) : "–"} hari. Naikkan bertahap: GOWA bukan API resmi WhatsApp, volume tinggi menaikkan risiko nomor diblokir.</p>
				<label class={labelCls}>Nama pengirim (variabel {"{pengirim}"})<input class="{field} mt-1" bind:value={form.nama_pengirim} maxlength="60" /></label>
				<fieldset class="space-y-3 border-t border-neutral-200/70 pt-4 dark:border-white/[0.06]">
					<legend class="text-sm font-semibold text-neutral-900 dark:text-white">Ritme nomor Admin Kelas</legend>
					<p class="text-xs text-neutral-500" style="text-wrap: pretty">Berlaku untuk semua pesan dari nomor ini: sapaan, pengingat kelas, dan balasan. Jeda di atas juga berlaku untuk semuanya. Setelah kuota harian total tercapai, hanya pengingat kelas dan balasan yang tetap dikirim sampai batas keras.</p>
					<div class="grid gap-4 sm:grid-cols-3">
						<label class={labelCls}>Kuota per jam<input type="number" min="1" max="600" class="{field} mt-1 tabular-nums" bind:value={form.kuota_per_jam} /></label>
						<label class={labelCls}>Kuota harian total<input type="number" min="1" class="{field} mt-1 tabular-nums" bind:value={form.kuota_harian_total} /></label>
						<label class={labelCls}>Batas keras harian<input type="number" min="1" class="{field} mt-1 tabular-nums" bind:value={form.kuota_harian_keras} /></label>
					</div>
					<label class="{labelCls} max-w-xs">Tanggal kedaluwarsa API key GOWA<input type="date" class="{field} mt-1" bind:value={form.api_key_kedaluwarsa} /></label>
				</fieldset>
				<div class="rounded-lg border border-warning/30 bg-warning/5 p-3 sm:p-4">
					<label class={labelCls}>Nomor uji (opsional)<input class="{field} mt-1" bind:value={form.no_uji} placeholder="mis. 0812xxxx" /></label>
					<div class="mt-3 flex flex-wrap gap-x-6 gap-y-2">
						<label class="inline-flex min-h-11 items-center gap-2 text-sm text-neutral-800 dark:text-neutral-200"><input type="checkbox" class="h-4 w-4 accent-brand-600" bind:checked={form.uji_sapa} disabled={!form.no_uji} />Uji sapaan</label>
						<label class="inline-flex min-h-11 items-center gap-2 text-sm text-neutral-800 dark:text-neutral-200"><input type="checkbox" class="h-4 w-4 accent-brand-600" bind:checked={form.uji_pengingat} disabled={!form.no_uji} />Uji pengingat kelas</label>
					</div>
					<p class="mt-2 text-xs text-neutral-600 dark:text-neutral-400">Jenis pesan yang dicentang dikirim ke nomor uji, bukan ke santri, dan tidak dicatat sebagai kontak riayah. Balasan Admin selalu ke santri.</p>
				</div>
				<div class="flex flex-col-reverse gap-3 sm:flex-row sm:items-center sm:justify-between">
					<p class="text-xs text-neutral-500">Device: <span class="tabular-nums lining-nums">{p.ringkasan.perangkat || "belum diatur"}</span> · terakhir diubah {p.pengaturan.updated_at}</p>
					<button type="submit" class="{btnPrimary} w-full sm:w-auto" disabled={busy}>Simpan pengaturan</button>
				</div>
			</form>
		{:else}
			<div class="flex flex-wrap items-center justify-between gap-3">
				<p class="max-w-2xl text-xs text-neutral-500">Santri di daftar ini tidak pernah masuk antrean sapaan otomatis. Tambahkan bila santri meminta tidak dihubungi.</p>
				<button type="button" class={btnGhost} onclick={() => bukaPicker("optout")}><UserX class="h-4 w-4" />Tambah santri</button>
			</div>
			{#if pickerMode === "optout"}{@render picker()}{/if}
			<section class={card}>
				{#if (p.optout ?? []).length === 0}
					<div class="flex flex-col items-center gap-2 px-4 py-10 text-center">
						<HeartHandshake class="h-6 w-6 text-neutral-400" />
						<p class="text-sm text-neutral-500">Semua santri aktif bisa disapa.</p>
					</div>
				{:else}
					<ul class="divide-y divide-neutral-200/70 dark:divide-white/[0.06]">
						{#each p.optout ?? [] as o (o.santri_id)}
							<li class="flex items-center justify-between gap-3 px-4 py-3">
								<div class="min-w-0">
									<p class="truncate text-sm font-medium text-neutral-900 dark:text-white">{o.nama}</p>
									<p class="truncate text-xs text-neutral-500">{o.alasan || "Tanpa alasan"} · {o.tanggal}{o.oleh ? ` · oleh ${o.oleh}` : ""}</p>
								</div>
								<button type="button" class="{btnGhost} shrink-0" disabled={busy} onclick={() => hapusOptout(o)}>Izinkan lagi</button>
							</li>
						{/each}
					</ul>
				{/if}
			</section>
		{/if}
	</div>
</AppLayout>

<style>
	/* Nine tabs scroll sideways on phones: fade the right edge so it reads as more. */
	.tab-scroll {
		scrollbar-width: none;
	}
	.tab-scroll::-webkit-scrollbar {
		display: none;
	}
	@media (max-width: 1023.98px) {
		.tab-scroll {
			mask-image: linear-gradient(to right, #000 calc(100% - 2.5rem), transparent);
		}
	}
</style>
