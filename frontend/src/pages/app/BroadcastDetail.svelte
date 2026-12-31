<script lang="ts">
	import { inertia, router } from "@inertiajs/svelte";
	import { onDestroy, untrack } from "svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import DaftarPenerima from "@components/broadcast/DaftarPenerima.svelte";
	import ImporKontak from "@components/broadcast/ImporKontak.svelte";
	import TempelNomor from "@components/broadcast/TempelNomor.svelte";
	import type { Flash, User } from "@lib/types";
	import { Toast } from "@lib/notifications/toast";
	import { getCSRFToken } from "@lib/utils/csrf";
	import { STAGE_LABELS, STATUS_LABELS } from "@lib/leads";
	import {
		PENERIMA_STATUS, JENIS_LABEL, MEDIA_LABEL, SANTRI_STATUS, TIPE_KELAS, statusClass, rapikanFilter, labelStatus, kelasStatus, tanggalWIB, pesanImpor,
		type BroadcastDetail, type Penerima, type Pengaturan, type Perangkat, type Referensi, type Pratinjau, type Opsi, type ImporDraf, type KontakDaftar, type KontakHasil, type TemplatIjazah,
	} from "@lib/broadcast";
	import { ArrowLeft, Plus, Trash2, Users, Paperclip, Send, CalendarClock, Pause, Play, X, RotateCcw, Save, Bot, Check, ListOrdered, Upload, Download, Search } from "lucide-svelte";

	interface Props {
		user?: User; referensi: Referensi; perangkat: Perangkat[] | null; pengaturan: Pengaturan;
		daftarKontak?: KontakDaftar[] | null; templatIjazah: TemplatIjazah; impor?: ImporDraf;
		broadcast: BroadcastDetail | null; penerima?: Penerima[] | null; penerimaTotal?: number; filterStatus?: string; cari?: string; halaman?: number;
	}
	let props: Props = $props();
	let b = $derived(props.broadcast);
	let draf = $derived(!b || b.status === "draf");
	let perangkat = $derived(props.perangkat ?? []);
	let penerima = $derived(props.penerima ?? []);
	let halaman = $derived(props.halaman ?? 1);
	let totalHalaman = $derived(Math.max(1, Math.ceil((props.penerimaTotal ?? 0) / 50)));
	// Follow-up sequence: step 1 holds the audience and start time; later steps only their gap in days.
	let rangkaian = $derived(b?.rangkaian ?? null);
	let langkahLanjut = $derived(!!b && b.langkah_ke > 1);
	let menunggu = $derived(!!b && b.status === "draf" && b.persetujuan === "menunggu");
	let alasanTolak = $state("");

	const PESAN_AWAL = "Assalamu'alaikum Kak {nama},\n\n";
	// The form is seeded once; a save reloads the page with fresh props.
	const awal = untrack(() => props.broadcast);
	const deviceAwal = untrack(() => props.perangkat?.[0]?.device_id ?? "");
	let form = $state({
		judul: awal?.judul ?? "",
		device_id: awal?.device_id ?? deviceAwal,
		varian: awal?.varian?.length ? [...awal.varian] : [PESAN_AWAL],
		filter: rapikanFilter(awal?.filter),
		sertakan_stop: awal ? awal.sertakan_stop : true,
		kecualikan_hari: awal?.kecualikan_hari ?? 7,
		mulai_at: awal?.mulai_input ?? "",
		jeda_hari: awal?.jeda_hari ?? 0,
	});
	// Imported contact lists. A list deleted since the draft was saved is dropped from the filter.
	let daftarKontak = $state(untrack(() => props.daftarKontak ?? []));
	form.filter.impor.daftar_ids = untrack(() => form.filter.impor.daftar_ids.filter((id) => daftarKontak.some((d) => d.id === id)));
	let imporBuka = $state(false);
	// Messages to imported contacts always carry the STOP line (the server checks this too).
	let stopWajib = $derived(form.filter.impor.aktif && !langkahLanjut);
	let sertakanStop = $derived(form.sertakan_stop || stopWajib);
	// Counted from the saved draft, so scheduling asks about what will really be sent.
	let belumDikenal = $derived(props.impor?.belum_dikenal ?? 0);
	let konfirmasiImpor = $state(false);
	let busy = $state(false);
	// Scheduling and approving use the saved draft, so they wait until the form is saved.
	let tersimpan = $state(untrack(() => JSON.stringify(form)));
	let berubah = $derived(JSON.stringify(form) !== tersimpan);
	let pratinjau = $state.raw<Pratinjau | null>(null);
	let pratinjauKunci = $state("");
	let pratinjauLoading = $state(false);
	let pratinjauError = $state("");
	// Removing someone only filters the loaded preview, no new request.
	let kunciFilter = $derived(JSON.stringify([{ ...form.filter, kecuali: [] }, form.kecualikan_hari]));
	let pratinjauBasi = $derived(!!pratinjau && !pratinjauLoading && pratinjauKunci !== kunciFilter);
	let kecuali = $derived(new Set(form.filter.kecuali));
	let penerimaDraf = $derived((pratinjau?.penerima ?? []).filter((k) => !kecuali.has(k.phone)));
	let kandidat = $derived(new Map([...(pratinjau?.penerima ?? []), ...(pratinjau?.dihapus ?? [])].map((k) => [k.phone, k])));
	let dihapusManual = $derived(form.filter.kecuali.map((p) => kandidat.get(p) ?? { phone: p, jenis: "", nama: "", program: "" }).reverse());
	let perJenis = $derived(Object.keys(JENIS_LABEL).map((k) => [k, penerimaDraf.filter((p) => p.jenis === k).length] as const).filter(([, v]) => v));
	let estimasiHari = $derived(props.pengaturan.batas_harian > 0 ? Math.ceil(penerimaDraf.length / props.pengaturan.batas_harian) : 0);
	let cariPenerima = $state(untrack(() => props.cari ?? ""));
	let bisaHapus = $derived(!!b && ["terjadwal", "berjalan", "dijeda"].includes(b.status) && !!b.per_status?.antre);
	let tes = $state({ nomor: "", nama: "" });
	let berkas = $state<FileList | null>(null);

	const input = "w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/30 dark:border-white/10 dark:bg-neutral-950 dark:text-neutral-100";
	const card = "rounded-xl border border-neutral-200 bg-white p-4 dark:border-white/10 dark:bg-neutral-900";
	const label = "mb-1 block text-xs font-semibold text-neutral-600 dark:text-neutral-400";
	const btn = "inline-flex h-9 items-center gap-1.5 rounded-lg px-3 text-sm font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50";
	const btnUtama = `${btn} bg-brand-700 text-white hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400`;
	const btnBiasa = `${btn} border border-neutral-200 bg-white text-neutral-700 hover:bg-neutral-50 dark:border-white/10 dark:bg-neutral-900 dark:text-neutral-200 dark:hover:bg-white/[0.06]`;
	const chip = (on: boolean) => `rounded-full border px-2.5 py-1 text-xs font-medium ${on ? "border-gold-500 bg-gold-100 text-neutral-900 dark:bg-gold-500/20 dark:text-gold-200" : "border-neutral-200 text-neutral-600 hover:bg-neutral-50 dark:border-white/10 dark:text-neutral-300 dark:hover:bg-white/[0.06]"}`;

	const lamaBaca = (pesan: string) => Math.max(3000, pesan.length * 60);

	// Certificate link broadcasts: who gets it, and the message that goes with it.
	type ModeIjazah = "" | "isi" | "unduh";
	let modeIjazah = $derived<ModeIjazah>(form.filter.peserta.ijazah_unduh ? "unduh" : form.filter.peserta.ijazah ? "isi" : "");
	let pesanIjazah = $derived(modeIjazah ? props.templatIjazah[modeIjazah] : "");
	function pilihModeIjazah(mode: ModeIjazah) {
		form.filter.peserta.ijazah = mode === "isi";
		form.filter.peserta.ijazah_unduh = mode === "unduh";
		if (mode) {
			// These links go to participants only, and someone who just got the form link still needs the download link.
			form.filter.lead.aktif = form.filter.santri.aktif = form.filter.impor.aktif = false;
			form.kecualikan_hari = 0;
		}
		// Swap the message only when nobody has written their own.
		const bawaan = [PESAN_AWAL, props.templatIjazah.isi, props.templatIjazah.unduh].map((t) => t.trim());
		if (form.varian.length === 1 && (!form.varian[0].trim() || bawaan.includes(form.varian[0].trim()))) form.varian = [mode ? props.templatIjazah[mode] : PESAN_AWAL];
	}

	function toggle<T>(list: T[], v: T): T[] {
		return list.includes(v) ? list.filter((x) => x !== v) : [...list, v];
	}

	function post(url: string, data: Record<string, unknown> = {}, { onSuccess, onFinish, ...opts }: Record<string, unknown> & { onSuccess?: () => void; onFinish?: () => void } = {}) {
		busy = true;
		router.post(url, data as never, {
			preserveScroll: true,
			...opts,
			onSuccess: (p: { props: Record<string, unknown> }) => {
				const flash = p.props.flash as Flash | undefined;
				if (flash?.error) { Toast(flash.error, "error", lamaBaca(flash.error)); return; }
				if (flash?.success) Toast(flash.success, "success", lamaBaca(flash.success));
				onSuccess?.();
			},
			onFinish: () => {
				busy = false;
				onFinish?.();
			},
		});
	}

	function simpan() {
		const data = { ...form, sertakan_stop: sertakanStop, varian: form.varian.map((v) => v.trim()).filter(Boolean) };
		const dikirim = JSON.stringify(form);
		post(b ? `/app/broadcast/${b.id}` : "/app/broadcast", data, { onSuccess: () => (tersimpan = dikirim) });
	}

	/** Loads the recipients. tempel: pasted numbers to remove, read by the server. */
	async function cekPenerima(tempel = ""): Promise<Pratinjau | null> {
		pratinjauLoading = true;
		pratinjauError = "";
		const kunci = kunciFilter;
		try {
			const res = await fetch("/app/broadcast/pratinjau", {
				method: "POST",
				headers: { "Content-Type": "application/json", Accept: "application/json", "X-XSRF-TOKEN": getCSRFToken() },
				body: JSON.stringify({ filter: form.filter, kecualikan_hari: form.kecualikan_hari, tempel }),
			});
			const body = await res.json().catch(() => ({}));
			if (!res.ok) {
				if (!tempel) pratinjau = null;
				pratinjauError = body.error ?? "Gagal menghitung penerima";
				return null;
			}
			pratinjau = body as Pratinjau;
			pratinjauKunci = kunci;
			return pratinjau;
		} catch {
			pratinjauError = "Koneksi terputus, coba lagi";
			return null;
		} finally {
			pratinjauLoading = false;
		}
	}

	function hapusDariDraf(phone: string) {
		if (!form.filter.kecuali.includes(phone)) form.filter.kecuali.push(phone);
	}

	function kembalikan(phone: string) {
		form.filter.kecuali = form.filter.kecuali.filter((p) => p !== phone);
		// Asks the server again: this person may be skipped for another reason (STOP, just got a broadcast).
		cekPenerima();
	}

	async function tempelDraf(teks: string): Promise<string> {
		const r = await cekPenerima(teks);
		if (!r) return teks;
		const baru = (r.dihapus ?? []).filter((k) => !kecuali.has(k.phone));
		form.filter.kecuali.push(...baru.map((k) => k.phone));
		const cocok = baru.filter((k) => k.jenis).length;
		const sisa = r.tak_terbaca ?? [];
		const pesan = [`${cocok} penerima dihapus dari daftar`];
		if (baru.length > cocok) pesan.push(`${baru.length - cocok} nomor memang tidak ada di daftar`);
		if (sisa.length) pesan.push(`${sisa.length} baris tidak terbaca, masih ada di kotak`);
		Toast(pesan.join("; "), sisa.length || !cocok ? "warning" : "success", 6000);
		return sisa.join("\n");
	}

	function hapusDariAntrean(p: Penerima) {
		const lanjutan = rangkaian ? " Langkah berikutnya di rangkaian ini juga tidak dikirim ke orang ini." : "";
		if (!b || !confirm(`Hapus ${p.nama || p.phone} dari antrean? Pesan ini tidak akan dikirim, dan tidak bisa dikembalikan.${lanjutan}`)) return;
		post(`/app/broadcast/${b.id}/penerima/hapus`, { nomor: p.phone });
	}

	function tempelAntrean(teks: string): Promise<string> {
		return new Promise((selesai) => {
			if (!b || !confirm("Hapus semua nomor ini dari antrean? Pesan ini tidak akan dikirim ke mereka, dan tidak bisa dikembalikan.")) return selesai(teks);
			let sisa = teks;
			post(`/app/broadcast/${b.id}/penerima/hapus`, { tempel: teks }, { onSuccess: () => (sisa = ""), onFinish: () => selesai(sisa) });
		});
	}

	function kontakDiimpor(h: KontakHasil) {
		daftarKontak = [h.daftar, ...daftarKontak.filter((d) => d.id !== h.daftar.id)];
		if (!form.filter.impor.daftar_ids.includes(h.daftar.id)) form.filter.impor.daftar_ids.push(h.daftar.id);
		imporBuka = false;
		pratinjau = null;
		Toast(pesanImpor(h), "success");
	}

	function unggah() {
		const file = berkas?.[0];
		if (!b || !file) return;
		post(`/app/broadcast/${b.id}/media`, { file }, { forceFormData: true, onFinish: () => (berkas = null) });
	}

	function jadwalkan() {
		if (!b) return;
		const kapan = b.mulai_at ? `mulai ${b.mulai_at} WIB` : "secepatnya";
		const manual = form.filter.kecuali.length ? ` (${form.filter.kecuali.length} nomor dihapus manual)` : "";
		const jumlah = (pratinjau && !pratinjauBasi ? `${penerimaDraf.length} penerima` : "semua penerima yang cocok") + manual;
		const isi = rangkaian ? `seluruh rangkaian "${rangkaian.judul}"` : `"${b.judul}"`;
		if (!confirm(`Jadwalkan ${isi} ke ${jumlah}, ${kapan}?\n\nPesan akan benar-benar terkirim lewat ${b.device_id}.`)) return;
		post(`/app/broadcast/${b.id}/jadwalkan`, { konfirmasi_impor: konfirmasiImpor });
	}

	function setujui() {
		if (!b) return;
		const isi = rangkaian ? `seluruh rangkaian "${rangkaian.judul}" (${rangkaian.langkah?.length ?? 0} langkah)` : `"${b.judul}"`;
		const kapan = b.mulai_at ? `mulai ${b.mulai_at} WIB` : "secepatnya";
		if (!confirm(`Setujui ${isi} dan jadwalkan ${kapan}?\n\nPesan akan benar-benar terkirim lewat ${b.device_id} ke penerima yang cocok saat ini.`)) return;
		post(`/app/broadcast/${b.id}/setujui`, { konfirmasi_impor: konfirmasiImpor });
	}

	function tolak() {
		if (!b || !confirm("Tolak pengajuan ini? Draf tetap ada dan tidak dikirim.")) return;
		post(`/app/broadcast/${b.id}/tolak`, { alasan: alasanTolak.trim() }, { onSuccess: () => (alasanTolak = "") });
	}

	function batalkan() {
		if (!b || !confirm("Batalkan broadcast ini? Pesan yang belum terkirim tidak akan dikirim, dan ini tidak bisa diulang.")) return;
		post(`/app/broadcast/${b.id}/batalkan`);
	}

	function hapusDraf() {
		if (!b || !confirm(rangkaian ? "Hapus seluruh rangkaian follow-up ini (semua langkah)?" : "Hapus draf ini?")) return;
		post(`/app/broadcast/${b.id}/hapus`);
	}

	function filterStatus(s: string, page = 1, cari = props.cari ?? "") {
		if (!b) return;
		const p = new URLSearchParams();
		if (s) p.set("status", s);
		if (cari.trim()) p.set("cari", cari.trim());
		if (page > 1) p.set("halaman", String(page));
		router.get(`/app/broadcast/${b.id}?${p.toString()}`, {}, { preserveScroll: true, preserveState: true });
	}

	// Refresh progress while the queue is moving.
	let timer: ReturnType<typeof setInterval> | undefined;
	$effect(() => {
		const aktif = b && (b.status === "berjalan" || b.status === "terjadwal");
		if (aktif && !timer) timer = setInterval(() => router.reload({ only: ["broadcast", "penerima", "penerimaTotal", "perangkat"] }), 20000);
		if (!aktif && timer) { clearInterval(timer); timer = undefined; }
	});
	onDestroy(() => timer && clearInterval(timer));

	const ukuran = (n: number) => (n >= 1 << 20 ? `${(n / (1 << 20)).toFixed(1)} MB` : `${Math.ceil(n / 1024)} KB`);
	const opsi = (l: Opsi[] | null | undefined) => l ?? [];

	// Quick ranges for "lead masuk" (WIB dates, inclusive).
	const presetMasuk = [
		{ label: "Hari ini", dari: 0, sampai: 0 },
		{ label: "Kemarin", dari: -1, sampai: -1 },
		{ label: "7 hari terakhir", dari: -6, sampai: 0 },
	];
	function pilihMasuk(dari: number, sampai: number) {
		form.filter.lead.masuk_dari = tanggalWIB(dari);
		form.filter.lead.masuk_sampai = tanggalWIB(sampai);
	}
	const masukAktif = (dari: number, sampai: number) =>
		form.filter.lead.masuk_dari === tanggalWIB(dari) && form.filter.lead.masuk_sampai === tanggalWIB(sampai);
	const n = (k: string) => b?.per_status?.[k] ?? 0;
	let contohPesan = $derived(
		(form.varian[0] ?? "").replaceAll("{nama}", "Fulan").replaceAll("{program}", "Tahsin Dasar").replaceAll("{link_ijazah}", `${location.origin}/ijazah/link-pribadi-peserta`) +
			(sertakanStop && props.pengaturan.teks_stop ? `\n\n${props.pengaturan.teks_stop}` : ""),
	);
</script>

{#snippet cekImpor()}
	{#if belumDikenal}
		<div class="space-y-2 rounded-lg border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200">
			<p>{belumDikenal} kontak impor belum ada di data lead, santri, atau peserta program. Kiriman massal ke orang yang tidak mengenal nomor ini bisa membuat nomornya diblokir WhatsApp.</p>
			<label class="flex items-start gap-2 font-semibold"><input type="checkbox" class="mt-0.5" bind:checked={konfirmasiImpor} /> <span>Mereka sudah setuju dihubungi Ruang Sanad lewat WhatsApp</span></label>
		</div>
	{/if}
{/snippet}

{#snippet belumDisimpan()}
	{#if berubah}<p class="text-xs font-medium text-amber-700 dark:text-amber-300">Ada perubahan yang belum disimpan. Klik Simpan draf dulu, karena yang dikirim adalah draf yang tersimpan.</p>{/if}
{/snippet}

<svelte:head><title>{b ? b.judul : "Broadcast baru"} · Ruang Sanad</title></svelte:head>
<AppLayout user={props.user}>
	<div class="mx-auto max-w-5xl space-y-4 p-4 sm:p-6">
		<a href="/app/broadcast" use:inertia class="inline-flex items-center gap-1 text-sm text-neutral-600 hover:underline dark:text-neutral-400"><ArrowLeft class="h-4 w-4" /> Semua broadcast</a>

		<header class="flex flex-wrap items-center justify-between gap-3">
			<h1 class="text-xl font-bold text-neutral-900 dark:text-white">{b ? b.judul : "Broadcast baru"}</h1>
			{#if b}<span class="rounded-full px-2.5 py-1 text-xs font-semibold {kelasStatus(b)}">{labelStatus(b)}</span>{/if}
		</header>

		{#if b?.ai}
			<!-- Made through MCP: a person approves before anything is sent -->
			<section class="{card} space-y-3 border-amber-300 dark:border-amber-500/40">
				<p class="flex items-start gap-2 text-sm text-neutral-800 dark:text-neutral-200">
					<Bot class="mt-0.5 h-4 w-4 shrink-0" />
					<span>Dibuat lewat AI{b.ai_token_nama ? ` (token "${b.ai_token_nama}")` : ""} atas nama {b.pembuat.split(" lewat AI")[0] || "-"}.
						{#if menunggu}Diajukan {b.diajukan_at} WIB. Belum ada pesan terkirim; periksa penerima, isi, dan jadwal, lalu setujui atau tolak.
						{:else if b.persetujuan === "ditolak"}Pengajuan ditolak{b.disetujui_oleh ? ` oleh ${b.disetujui_oleh}` : ""}{b.ditolak_alasan ? `: ${b.ditolak_alasan}` : ""}.
						{:else if b.disetujui_oleh}Disetujui oleh {b.disetujui_oleh} pada {b.disetujui_at} WIB.
						{:else if b.status === "draf"}Masih draf, belum diajukan.{/if}</span>
				</p>
				{#if menunggu}
					{@render cekImpor()}
					{@render belumDisimpan()}
					<div class="flex flex-wrap items-center gap-2">
						<button type="button" class={btnUtama} disabled={busy || berubah || (belumDikenal > 0 && !konfirmasiImpor)} onclick={setujui}><Check class="h-4 w-4" /> {rangkaian ? "Setujui dan jadwalkan rangkaian" : "Setujui dan jadwalkan"}</button>
						<input class="{input} sm:w-72" maxlength="500" placeholder="Alasan menolak (opsional)" bind:value={alasanTolak} />
						<button type="button" class="{btn} text-error hover:bg-error/10" disabled={busy} onclick={tolak}><X class="h-4 w-4" /> Tolak</button>
					</div>
				{/if}
			</section>
		{/if}

		{#if rangkaian}
			<section class="{card} space-y-2">
				<h2 class="flex items-center gap-2 font-semibold text-neutral-900 dark:text-white"><ListOrdered class="h-4 w-4" /> Rangkaian follow-up: {rangkaian.judul}</h2>
				<p class="text-xs text-neutral-600 dark:text-neutral-400">
					Penerima ditentukan dari langkah 1 saat dijadwalkan. Tiap langkah berikutnya dikirim sekian hari setelah langkah sebelumnya terkirim ke orang yang sama, dan berhenti untuk orang yang
					{[rangkaian.berhenti.dibalas && "membalas", rangkaian.berhenti.pindah_tahap && "pindah tahap/status lead", rangkaian.berhenti.closing && "sudah closing", "membalas STOP"].filter(Boolean).join(", ")}.
				</p>
				<ol class="space-y-1 text-sm">
					{#each rangkaian.langkah ?? [] as l (l.id)}
						<li class="flex flex-wrap items-center gap-2">
							<span class="w-20 text-xs text-neutral-500">Langkah {l.langkah_ke}</span>
							<a href={`/app/broadcast/${l.id}`} use:inertia class="hover:underline {l.id === b?.id ? 'font-semibold' : ''}">{l.judul}</a>
							<span class="text-xs text-neutral-500">{l.langkah_ke === 1 ? (l.mulai_at ? `mulai ${l.mulai_at} WIB` : "mulai secepatnya") : `+${l.jeda_hari} hari`}</span>
							<span class="rounded-full px-2 py-0.5 text-xs font-semibold {kelasStatus(l)}">{labelStatus(l)}</span>
							{#if l.jumlah}<span class="text-xs text-neutral-500">{l.per_status?.terkirim ?? 0}/{l.jumlah} terkirim · {l.dibalas} dibalas</span>{/if}
						</li>
					{/each}
				</ol>
			</section>
		{/if}

		{#if draf}
			<!-- Draft form -->
			<section class="{card} space-y-3">
				<div class="grid gap-3 sm:grid-cols-2">
					<div>
						<label class={label} for="judul">Judul (hanya terlihat di dashboard)</label>
						<input id="judul" class={input} maxlength="120" bind:value={form.judul} placeholder="Promo Tahsin Januari" />
					</div>
					<div>
						<label class={label} for="device">Kirim dari device</label>
						<select id="device" class={input} bind:value={form.device_id}>
							{#each perangkat as d (d.device_id)}<option value={d.device_id}>{d.label} ({d.terkirim_hari_ini}/{props.pengaturan.batas_harian} hari ini)</option>{/each}
						</select>
					</div>
				</div>
			</section>

			{#if langkahLanjut}
			<section class="{card} space-y-3">
				<h2 class="flex items-center gap-2 font-semibold text-neutral-900 dark:text-white"><CalendarClock class="h-4 w-4" /> Jeda dari langkah sebelumnya</h2>
				<div class="grid gap-3 sm:grid-cols-2">
					<div><label class={label} for="jeda">Kirim berapa hari setelah langkah {b!.langkah_ke - 1} terkirim (1–60)</label>
						<input id="jeda" type="number" min="1" max="60" class={input} bind:value={form.jeda_hari} /></div>
					<p class="self-end text-xs text-neutral-600 dark:text-neutral-400">Penerima, device, dan jam mulai mengikuti langkah 1.</p>
				</div>
			</section>
			{:else}
			<section class="{card} space-y-4">
				<h2 class="flex items-center gap-2 font-semibold text-neutral-900 dark:text-white"><Users class="h-4 w-4" /> Penerima</h2>

				<div class="space-y-2 rounded-lg border border-neutral-100 p-3 dark:border-white/5">
					<label class="flex items-center gap-2 text-sm font-semibold"><input type="checkbox" bind:checked={form.filter.lead.aktif} /> Lead</label>
					{#if form.filter.lead.aktif}
						<div class="space-y-2 pl-6 text-sm">
							<div><span class={label}>Sumber lead (kosong = semua)</span>
								<div class="flex flex-wrap gap-1.5">{#each opsi(props.referensi.sumber) as o (o.id)}<button type="button" class={chip(form.filter.lead.sumber_ids.includes(o.id))} onclick={() => (form.filter.lead.sumber_ids = toggle(form.filter.lead.sumber_ids, o.id))}>{o.nama}</button>{/each}</div></div>
							<div><span class={label}>Program yang diminati (kosong = semua)</span>
								<div class="flex flex-wrap gap-1.5">{#each opsi(props.referensi.program) as o (o.id)}<button type="button" class={chip(form.filter.lead.program_ids.includes(o.id))} onclick={() => (form.filter.lead.program_ids = toggle(form.filter.lead.program_ids, o.id))}>{o.nama}</button>{/each}</div></div>
							<div><span class={label}>Tahap (kosong = semua)</span>
								<div class="flex flex-wrap gap-1.5">{#each Object.entries(STAGE_LABELS).filter(([k]) => k !== "won") as [k, v] (k)}<button type="button" class={chip(form.filter.lead.tahap.includes(k))} onclick={() => (form.filter.lead.tahap = toggle(form.filter.lead.tahap, k))}>{v}</button>{/each}</div></div>
							<div><span class={label}>Status (kosong = semua)</span>
								<div class="flex flex-wrap gap-1.5">{#each ["open", "won", "lost"] as k (k)}<button type="button" class={chip(form.filter.lead.status.includes(k))} onclick={() => (form.filter.lead.status = toggle(form.filter.lead.status, k))}>{STATUS_LABELS[k]}</button>{/each}</div></div>
							{#if opsi(props.referensi.label).length}
								<div><span class={label}>Label (kosong = semua)</span>
									<div class="flex flex-wrap gap-1.5">{#each opsi(props.referensi.label) as o (o.id)}<button type="button" class={chip(form.filter.lead.label_ids.includes(o.id))} onclick={() => (form.filter.lead.label_ids = toggle(form.filter.lead.label_ids, o.id))}>{o.nama}</button>{/each}</div></div>
							{/if}
							<div class="grid gap-2 sm:grid-cols-2">
								<div><label class={label} for="lg">Jenis kelamin</label>
									<select id="lg" class={input} bind:value={form.filter.lead.gender}><option value="">Semua</option><option value="L">Ikhwan</option><option value="P">Akhwat</option></select></div>
								<div><label class={label} for="lc">Chat terakhir dalam (hari, 0 = kapan saja)</label>
									<input id="lc" type="number" min="0" max="3650" class={input} bind:value={form.filter.lead.chat_hari} /></div>
							</div>
							<div><span class={label}>Tanggal lead masuk / chat pertama (WIB, kosong = kapan saja)</span>
								<div class="flex flex-wrap gap-1.5">
									{#each presetMasuk as p (p.label)}<button type="button" class={chip(masukAktif(p.dari, p.sampai))} onclick={() => pilihMasuk(p.dari, p.sampai)}>{p.label}</button>{/each}
									{#if form.filter.lead.masuk_dari || form.filter.lead.masuk_sampai}<button type="button" class={chip(false)} onclick={() => { form.filter.lead.masuk_dari = ""; form.filter.lead.masuk_sampai = ""; }}>Hapus tanggal</button>{/if}
								</div>
								<div class="mt-2 grid gap-2 sm:grid-cols-2">
									<div><label class={label} for="lmd">Dari</label>
										<input id="lmd" type="date" class={input} max={form.filter.lead.masuk_sampai || undefined} bind:value={form.filter.lead.masuk_dari} /></div>
									<div><label class={label} for="lms">Sampai</label>
										<input id="lms" type="date" class={input} min={form.filter.lead.masuk_dari || undefined} bind:value={form.filter.lead.masuk_sampai} /></div>
								</div>
								<p class="mt-1 text-xs text-neutral-500">Satu hari saja: isi Dari dan Sampai dengan tanggal yang sama.</p></div>
						</div>
					{/if}
				</div>

				<div class="space-y-2 rounded-lg border border-neutral-100 p-3 dark:border-white/5">
					<label class="flex items-center gap-2 text-sm font-semibold"><input type="checkbox" bind:checked={form.filter.santri.aktif} /> Santri</label>
					{#if form.filter.santri.aktif}
						<div class="space-y-2 pl-6">
							<div><span class={label}>Tipe kelas (kosong = semua)</span>
								<div class="flex flex-wrap gap-1.5">{#each Object.entries(TIPE_KELAS) as [k, v] (k)}<button type="button" class={chip(form.filter.santri.tipe!.includes(k))} aria-pressed={form.filter.santri.tipe!.includes(k)} onclick={() => (form.filter.santri.tipe = toggle(form.filter.santri.tipe!, k))}>{v}</button>{/each}</div></div>
							<div><span class={label}>Status santri (kosong = semua)</span>
								<div class="flex flex-wrap gap-1.5">{#each Object.entries(SANTRI_STATUS) as [k, v] (k)}<button type="button" class={chip(form.filter.santri.status.includes(k))} onclick={() => (form.filter.santri.status = toggle(form.filter.santri.status, k))}>{v}</button>{/each}</div></div>
							<select class="{input} sm:w-56" aria-label="Jenis kelamin santri" bind:value={form.filter.santri.gender}><option value="">Ikhwan dan akhwat</option><option value="L">Ikhwan</option><option value="P">Akhwat</option></select>
						</div>
					{/if}
				</div>

				<div class="space-y-2 rounded-lg border border-neutral-100 p-3 dark:border-white/5">
					<label class="flex items-center gap-2 text-sm font-semibold"><input type="checkbox" bind:checked={form.filter.peserta.aktif} /> Peserta program</label>
					{#if form.filter.peserta.aktif}
						<div class="pl-6"><span class={label}>Program (kosong = semua program)</span>
							<div class="flex flex-wrap gap-1.5">{#each opsi(props.referensi.program_pendek) as o (o.id)}<button type="button" class={chip(form.filter.peserta.program_ids.includes(o.id))} onclick={() => (form.filter.peserta.program_ids = toggle(form.filter.peserta.program_ids, o.id))}>{o.nama}</button>{/each}</div></div>
						<div class="pl-6"><label class={label} for="pi">Peserta yang dikirimi{#if form.filter.peserta.batch_id !== undefined} (satu batch){/if}</label>
							<select id="pi" class={input} bind:value={() => modeIjazah, pilihModeIjazah}>
								<option value="">Semua peserta program</option>
								<option value="isi">Lulus, belum isi data ijazah: kirim link isi data</option>
								<option value="unduh">Lulus, ijazah sudah jadi: kirim link unduh</option>
							</select>
							{#if modeIjazah}<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400">Pilih minimal satu program. Yang sudah pernah dikirimi link ini lewat broadcast dilewati. Tiap pesan wajib memuat <code>{"{link_ijazah}"}</code>, yang diganti link pribadi tiap peserta.</p>{/if}</div>
					{/if}
				</div>

				<div class="space-y-2 rounded-lg border border-neutral-100 p-3 dark:border-white/5">
					<label class="flex items-center gap-2 text-sm font-semibold"><input type="checkbox" bind:checked={form.filter.impor.aktif} /> Kontak impor</label>
					{#if form.filter.impor.aktif}
						<div class="space-y-3 pl-6">
							{#if daftarKontak.length}
								<div><span class={label}>Daftar kontak (pilih minimal satu)</span>
									<div class="flex flex-wrap gap-1.5">{#each daftarKontak as d (d.id)}<button type="button" class={chip(form.filter.impor.daftar_ids.includes(d.id))} aria-pressed={form.filter.impor.daftar_ids.includes(d.id)} onclick={() => (form.filter.impor.daftar_ids = toggle(form.filter.impor.daftar_ids, d.id))}>{d.nama} ({d.jumlah})</button>{/each}</div></div>
							{:else if !imporBuka}
								<p class="text-xs text-neutral-600 dark:text-neutral-400">Belum ada daftar kontak. Unduh template, isi nomornya, lalu import di sini.</p>
							{/if}
							{#if imporBuka}
								<ImporKontak daftar={daftarKontak} onselesai={kontakDiimpor} ontutup={() => (imporBuka = false)} />
							{:else}
								<div class="flex flex-wrap items-center gap-2">
									<button type="button" class={btnBiasa} onclick={() => (imporBuka = true)}><Upload class="h-4 w-4" /> Import kontak</button>
									<a href="/app/broadcast/kontak/template" class={btnBiasa}><Download class="h-4 w-4" /> Unduh template</a>
									{#if daftarKontak.length}<a href="/app/broadcast/kontak" target="_blank" rel="noopener" class="text-xs underline">Kelola daftar (tab baru)</a>{/if}
								</div>
							{/if}
							{#if !props.pengaturan.teks_stop.trim()}<p class="text-xs text-amber-700 dark:text-amber-300">Kalimat berhenti di Pengaturan masih kosong. Super admin perlu mengisinya sebelum broadcast ke kontak impor bisa dijadwalkan.</p>{/if}
						</div>
					{/if}
				</div>

				<div class="grid gap-3 sm:grid-cols-2">
					<div><label class={label} for="kh">Lewati nomor yang sudah dapat broadcast dalam (hari, 0 = tidak)</label>
						<input id="kh" type="number" min="0" max="365" class={input} bind:value={form.kecualikan_hari} /></div>
					<div class="flex items-end"><button type="button" class={btnBiasa} disabled={pratinjauLoading} onclick={() => cekPenerima()}><Users class="h-4 w-4" /> {pratinjauLoading ? "Menghitung..." : "Cek penerima"}</button></div>
				</div>

				{#if pratinjauError}<p class="text-sm text-error" role="alert">{pratinjauError}</p>{/if}
				{#if !pratinjau && form.filter.kecuali.length}
					<p class="text-sm text-neutral-700 dark:text-neutral-300">{form.filter.kecuali.length} nomor dihapus manual dari broadcast ini. Klik Cek penerima untuk melihat atau mengembalikannya.</p>
				{/if}
				{#if pratinjau}
					<div class="rounded-lg bg-neutral-50 p-3 text-sm dark:bg-white/[0.03]">
						<p class="font-semibold text-neutral-900 dark:text-white" aria-live="polite">{penerimaDraf.length} penerima{dihapusManual.length ? ` · ${dihapusManual.length} dihapus manual` : ""}{#if estimasiHari > 1}<span class="font-normal text-neutral-600 dark:text-neutral-400"> · sekitar {estimasiHari} hari kirim dengan batas harian</span>{/if}</p>
						{#if pratinjauBasi}<p class="mt-1 text-xs font-medium text-amber-700 dark:text-amber-300">Filter sudah berubah. Klik Cek penerima lagi untuk memperbarui daftar ini.</p>{/if}
						<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400">
							{#each perJenis as [k, v] (k)}{JENIS_LABEL[k]}: {v} · {/each}
							Dilewati: {pratinjau.dobel} nomor ganda, {pratinjau.optout} minta berhenti atau tidak mau dihubungi, {pratinjau.baru_dikirim} baru dapat broadcast, {pratinjau.tanpa_nomor} tanpa nomor valid.
						</p>
						{#if pratinjau.impor_belum_dikenal}<p class="mt-1 text-xs text-amber-700 dark:text-amber-300">{pratinjau.impor_belum_dikenal} kontak impor belum ada di data lead, santri, atau peserta program.</p>{/if}
						<div class="mt-3"><DaftarPenerima penerima={penerimaDraf} dihapus={dihapusManual} sibuk={pratinjauLoading} onhapus={hapusDariDraf} onkembalikan={kembalikan} ontempel={tempelDraf} /></div>
					</div>
				{/if}
			</section>
			{/if}

			<section class="{card} space-y-3">
				<h2 class="font-semibold text-neutral-900 dark:text-white">Isi pesan</h2>
				<p class="text-xs text-neutral-600 dark:text-neutral-400">
					Pakai <code>{"{nama}"}</code> dan <code>{"{program}"}</code>{#if modeIjazah}, plus <code>{"{link_ijazah}"}</code> untuk link pribadi {modeIjazah === "unduh" ? "unduh" : "isi data"} ijazah tiap peserta{/if}. Tambahkan beberapa variasi; tiap penerima mendapat satu variasi secara acak dan dua penerima berurutan tidak mendapat variasi yang sama. Fakta (harga, tanggal) sebaiknya sama di semua variasi.
				</p>
				{#if pesanIjazah && !form.varian.some((v) => v.trim() === pesanIjazah.trim())}
					<button type="button" class={btnBiasa} onclick={() => (form.varian = [pesanIjazah, ...form.varian.slice(1)])}>Pakai format {modeIjazah === "unduh" ? "link unduh ijazah" : "link isi data ijazah"} di variasi 1</button>
				{/if}
				{#each form.varian as _, i (i)}
					<div>
						<div class="mb-1 flex items-center justify-between">
							<span class={label}>Variasi {i + 1}</span>
							{#if form.varian.length > 1}<button type="button" class="text-xs text-error hover:underline" onclick={() => (form.varian = form.varian.filter((_, j) => j !== i))}>Hapus</button>{/if}
						</div>
						<textarea class="{input} min-h-28" maxlength="4000" bind:value={form.varian[i]}></textarea>
					</div>
				{/each}
				{#if form.varian.length < 5}<button type="button" class={btnBiasa} onclick={() => (form.varian = [...form.varian, ""])}><Plus class="h-4 w-4" /> Tambah variasi</button>{/if}
				<label class="flex items-start gap-2 text-sm"><input type="checkbox" class="mt-0.5" disabled={stopWajib} bind:checked={() => sertakanStop, (v) => (form.sertakan_stop = v)} />
					<span>Tambahkan kalimat berhenti di akhir pesan: <em class="text-neutral-600 dark:text-neutral-400">{props.pengaturan.teks_stop}</em>{#if stopWajib}<span class="block text-xs text-neutral-600 dark:text-neutral-400">Wajib untuk kontak impor.</span>{/if}</span></label>
				<div><span class={label}>Contoh hasil (variasi 1)</span>
					<pre class="whitespace-pre-wrap rounded-lg bg-emerald-50 p-3 font-sans text-sm text-neutral-800 dark:bg-emerald-500/10 dark:text-neutral-100">{contohPesan}</pre></div>
			</section>

			<section class="{card} space-y-3">
				<h2 class="flex items-center gap-2 font-semibold text-neutral-900 dark:text-white"><CalendarClock class="h-4 w-4" /> {langkahLanjut ? "Simpan" : "Jadwal"}</h2>
				{#if !langkahLanjut}
				<div class="grid gap-3 sm:grid-cols-2">
					<div><label class={label} for="mulai">Mulai kirim (WIB, kosong = secepatnya)</label>
						<input id="mulai" type="datetime-local" class={input} bind:value={form.mulai_at} /></div>
					<p class="self-end text-xs text-neutral-600 dark:text-neutral-400">Kiriman pertama mundur acak sampai 60 detik dari jam mulai, lalu tiap pesan berikutnya berjeda acak {props.pengaturan.jeda_min_detik}–{props.pengaturan.jeda_max_detik} detik (beda menit dan detik), hanya {props.pengaturan.jam_mulai}–{props.pengaturan.jam_selesai} WIB.</p>
				</div>
				{/if}
				<div class="flex flex-wrap gap-2">
					<button type="button" class={btnUtama} disabled={busy} onclick={simpan}><Save class="h-4 w-4" /> {b ? "Simpan draf" : "Simpan dan lanjut"}</button>
					{#if b}<button type="button" class="{btn} text-error hover:bg-error/10" disabled={busy} onclick={hapusDraf}><Trash2 class="h-4 w-4" /> {rangkaian ? "Hapus rangkaian" : "Hapus draf"}</button>{/if}
				</div>
			</section>

			{#if b}
				<section class="{card} space-y-3">
					<h2 class="flex items-center gap-2 font-semibold text-neutral-900 dark:text-white"><Paperclip class="h-4 w-4" /> Lampiran (opsional)</h2>
					{#if b.media_jenis}
						<div class="flex flex-wrap items-center gap-3 text-sm">
							{#if b.media_jenis === "gambar"}<img src={`/app/broadcast/${b.id}/media`} alt="Lampiran" class="h-24 rounded-lg object-cover" />{/if}
							<span>{MEDIA_LABEL[b.media_jenis]}: {b.media_nama} ({ukuran(b.media_ukuran)})</span>
							<a class="text-xs underline" href={`/app/broadcast/${b.id}/media`} target="_blank" rel="noopener">Buka</a>
							<button type="button" class="text-xs text-error hover:underline" disabled={busy} onclick={() => post(`/app/broadcast/${b!.id}/media/hapus`)}>Hapus lampiran</button>
						</div>
						<p class="text-xs text-neutral-600 dark:text-neutral-400">Isi pesan dikirim sebagai keterangan (caption) di bawah lampiran.</p>
					{:else}
						<p class="text-xs text-neutral-600 dark:text-neutral-400">Gambar JPG/PNG maks 5 MB, video MP4, atau file PDF/DOC/XLS/PPT/TXT/CSV/ZIP maks 16 MB.</p>
						<div class="flex flex-wrap items-center gap-2">
							<input type="file" accept=".jpg,.jpeg,.png,.mp4,.pdf,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.zip,.txt,.csv" bind:files={berkas} class="text-sm" />
							<button type="button" class={btnBiasa} disabled={busy || !berkas?.length} onclick={unggah}>Unggah</button>
						</div>
					{/if}
				</section>

				<section class="{card} space-y-3">
					<h2 class="flex items-center gap-2 font-semibold text-neutral-900 dark:text-white"><Send class="h-4 w-4" /> Kirim tes lalu jadwalkan</h2>
					<p class="text-xs text-neutral-600 dark:text-neutral-400">Pesan tes memakai variasi 1 dan lampiran yang sudah tersimpan. Simpan draf dulu bila ada perubahan.</p>
					<div class="grid gap-2 sm:grid-cols-[1fr_1fr_auto]">
						<input class={input} placeholder="Nomor WA tes, mis. 0812..." bind:value={tes.nomor} />
						<input class={input} placeholder="Nama untuk {'{nama}'} (opsional)" bind:value={tes.nama} />
						<button type="button" class={btnBiasa} disabled={busy || !tes.nomor.trim()} onclick={() => post(`/app/broadcast/${b!.id}/tes`, tes)}>Kirim tes</button>
					</div>
					{#if !menunggu}
						<div class="space-y-3 border-t border-neutral-100 pt-3 dark:border-white/5">
							{@render cekImpor()}
							{@render belumDisimpan()}
							<button type="button" class={btnUtama} disabled={busy || berubah || (belumDikenal > 0 && !konfirmasiImpor)} onclick={jadwalkan}><CalendarClock class="h-4 w-4" /> {rangkaian ? "Jadwalkan seluruh rangkaian" : "Jadwalkan broadcast"}</button>
						</div>
					{/if}
				</section>
			{/if}
		{:else if b}
			<!-- Running / finished broadcast -->
			<section class="{card} space-y-3">
				<div class="grid gap-3 text-sm sm:grid-cols-4">
					<div><div class={label}>Penerima</div><div class="text-lg font-bold">{b.jumlah}</div></div>
					<div><div class={label}>Terkirim</div><div class="text-lg font-bold">{n("terkirim")}</div></div>
					<div><div class={label}>Antre</div><div class="text-lg font-bold">{n("antre") + n("mengirim")}</div></div>
					<div><div class={label}>Dibalas</div><div class="text-lg font-bold">{b.dibalas}</div></div>
				</div>
				{#if b.jumlah}
					<div class="h-2 overflow-hidden rounded-full bg-neutral-100 dark:bg-white/10">
						<div class="h-full bg-emerald-500" style="width: {Math.round(((b.jumlah - n('antre') - n('mengirim')) / b.jumlah) * 100)}%"></div>
					</div>
				{/if}
				<p class="text-xs text-neutral-600 dark:text-neutral-400">
					Device {b.device_id} · {b.mulai_at ? `mulai ${b.mulai_at} WIB` : "mulai secepatnya"}{b.selesai_at ? ` · selesai ${b.selesai_at} WIB` : ""}{b.media_jenis ? ` · ${MEDIA_LABEL[b.media_jenis]} ${b.media_nama}` : ""}
					{#if n("gagal") || n("tidak_pasti") || n("dilewati")}<br />Gagal {n("gagal")} · belum pasti {n("tidak_pasti")} · dilewati {n("dilewati")}{/if}
				</p>
				<div class="flex flex-wrap gap-2">
					{#if b.status === "terjadwal" || b.status === "berjalan"}<button type="button" class={btnBiasa} disabled={busy} onclick={() => post(`/app/broadcast/${b!.id}/jeda`)}><Pause class="h-4 w-4" /> Jeda</button>{/if}
					{#if b.status === "dijeda"}<button type="button" class={btnUtama} disabled={busy} onclick={() => post(`/app/broadcast/${b!.id}/lanjutkan`)}><Play class="h-4 w-4" /> Lanjutkan</button>{/if}
					{#if b.status === "terjadwal" || b.status === "berjalan" || b.status === "dijeda"}<button type="button" class="{btn} text-error hover:bg-error/10" disabled={busy} onclick={batalkan}><X class="h-4 w-4" /> Batalkan</button>{/if}
					{#if n("gagal") && b.status !== "dibatalkan"}<button type="button" class={btnBiasa} disabled={busy} onclick={() => post(`/app/broadcast/${b!.id}/kirim-ulang`)}><RotateCcw class="h-4 w-4" /> Kirim ulang {n("gagal")} yang gagal</button>{/if}
				</div>
				{#if n("tidak_pasti")}<p class="text-xs text-amber-700 dark:text-amber-300">Status "belum pasti" tidak dikirim ulang otomatis agar tidak dobel. Cek chat penerimanya di WhatsApp.</p>{/if}
			</section>

			<section class="{card} space-y-3">
				<div class="flex flex-wrap gap-1.5">
					<button type="button" class={chip(!props.filterStatus)} onclick={() => filterStatus("")}>Semua</button>
					{#each Object.entries(PENERIMA_STATUS) as [k, v] (k)}{#if n(k)}<button type="button" class={chip(props.filterStatus === k)} onclick={() => filterStatus(k)}>{v} ({n(k)})</button>{/if}{/each}
				</div>
				<form class="flex flex-wrap items-center gap-2" onsubmit={(e) => { e.preventDefault(); filterStatus(props.filterStatus ?? "", 1, cariPenerima); }}>
					<input type="search" class="{input} min-w-0 flex-1 sm:max-w-72" aria-label="Cari nama atau nomor penerima" placeholder="Cari nama atau nomor" bind:value={cariPenerima} />
					<button type="submit" class={btnBiasa}><Search class="h-4 w-4" /> Cari</button>
					{#if props.cari}<button type="button" class="text-xs underline" onclick={() => { cariPenerima = ""; filterStatus(props.filterStatus ?? "", 1, ""); }}>Hapus pencarian</button>{/if}
				</form>
				{#if bisaHapus}
					<details class="rounded-lg border border-neutral-200 p-3 dark:border-white/10">
						<summary class="cursor-pointer text-sm font-semibold text-neutral-800 dark:text-neutral-200">Hapus beberapa nomor sekaligus dari antrean</summary>
						<div class="mt-3"><TempelNomor sibuk={busy} onhapus={tempelAntrean} /></div>
					</details>
				{/if}
				<div class="overflow-x-auto">
					<table class="w-full text-sm">
						<thead class="text-left text-xs uppercase text-neutral-500"><tr><th class="py-2 pr-3">Penerima</th><th class="py-2 pr-3">Status</th><th class="py-2 pr-3">Waktu kirim</th><th class="py-2">Balasan</th></tr></thead>
						<tbody class="divide-y divide-neutral-100 dark:divide-white/5">
							{#each penerima as p (p.id)}
								<tr>
									<td class="py-2 pr-3">
										{#if p.lead_id}<a href={`/app/leads/${p.lead_id}`} use:inertia class="font-medium hover:underline">{p.nama || p.phone}</a>{:else}<span class="font-medium">{p.nama || p.phone}</span>{/if}
										<div class="text-xs text-neutral-500">{JENIS_LABEL[p.jenis]} · {p.program || "-"} · {p.phone} · variasi {p.varian_ke}</div>
									</td>
									<td class="py-2 pr-3"><span class="rounded-full px-2 py-0.5 text-xs font-semibold {statusClass(p.status)}">{PENERIMA_STATUS[p.status] ?? p.status}</span>
										{#if bisaHapus && p.status === "antre"}<button type="button" class="ml-1 inline-flex h-9 items-center gap-1 rounded-lg px-2 text-xs font-semibold text-error hover:bg-error/10 dark:text-red-300 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50" disabled={busy} aria-label="Hapus {p.nama || p.phone} dari antrean" onclick={() => hapusDariAntrean(p)}><X class="h-3.5 w-3.5" /> Hapus</button>{/if}
										{#if p.alasan}<div class="mt-0.5 max-w-xs text-xs text-neutral-500">{p.alasan}</div>{/if}</td>
									<td class="py-2 pr-3 text-xs text-neutral-600 dark:text-neutral-400">{p.terkirim_at || "-"}</td>
									<td class="py-2 text-xs">{p.dibalas_at || "-"}</td>
								</tr>
							{:else}
								<tr><td colspan="4" class="py-4 text-center text-neutral-500">Tidak ada penerima untuk filter ini.</td></tr>
							{/each}
						</tbody>
					</table>
				</div>
				{#if totalHalaman > 1}
					<div class="flex items-center justify-end gap-2 text-sm">
						<button type="button" class={btnBiasa} disabled={halaman <= 1} onclick={() => filterStatus(props.filterStatus ?? "", halaman - 1)}>Sebelumnya</button>
						<span>{halaman} / {totalHalaman}</span>
						<button type="button" class={btnBiasa} disabled={halaman >= totalHalaman} onclick={() => filterStatus(props.filterStatus ?? "", halaman + 1)}>Berikutnya</button>
					</div>
				{/if}
			</section>

			<section class="{card} space-y-2">
				<h2 class="font-semibold text-neutral-900 dark:text-white">Isi pesan</h2>
				{#each b.varian ?? [] as v, i (i)}
					<div><span class={label}>Variasi {i + 1}</span><pre class="whitespace-pre-wrap rounded-lg bg-neutral-50 p-3 font-sans text-sm dark:bg-white/[0.03]">{v}</pre></div>
				{/each}
			</section>
		{/if}
	</div>
</AppLayout>
