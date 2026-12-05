<script lang="ts">
	import { untrack } from "svelte";
	import { inertia, router } from "@inertiajs/svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import type { AbsenRow, Kehadiran, Pembinaan, User } from "@lib/types";
	import { ArrowLeft, Save, Download, MessageCircle, Copy, X, CircleAlert, Info, History } from "lucide-svelte";
	import { pulihkanDraf, simpanDraf, hapusDraf, hariIniWIB } from "@lib/absenDraft";

	interface LaporanAbsensi { jenis_kegiatan: string; judul: string; tanggal: string; keterangan: string; total: number; hadir: number; tidak_hadir: number; izin: number; sakit: number; alfa: number; absen: AbsenRow[]; }
	interface Props { user?: User; pembinaan: Pembinaan; absen?: AbsenRow[]; laporan?: LaporanAbsensi; flash?: { success?: string; error?: string }; }
	let { user, pembinaan, absen = [], laporan, flash }: Props = $props();

	const PILIHAN: { value: Kehadiran; label: string; aktif: string }[] = [
		{ value: "hadir", label: "Hadir", aktif: "bg-green-600 text-white" },
		{ value: "izin", label: "Izin", aktif: "bg-sky-600 text-white" },
		{ value: "sakit", label: "Sakit", aktif: "bg-amber-500 text-white" },
		{ value: "alfa", label: "Alfa", aktif: "bg-red-600 text-white" },
	];
	const LABEL: Record<Kehadiran, string> = { hadir: "Hadir", izin: "Izin", sakit: "Sakit", alfa: "Alfa" };

	// Isian yang belum tersimpan dipulihkan dari draf di browser (lihat lib/absenDraft).
	const awal = untrack(() => pulihkanDraf("pembinaan", pembinaan.id, absen));
	let rows = $state(awal.rows);
	let dipulihkan = $state(awal.dipulihkan);
	$effect(() => simpanDraf("pembinaan", pembinaan.id, rows));

	const hariIni = hariIniWIB();
	// Sesi Libur atau yang tanggalnya belum tiba tidak bisa diabsen (server juga menolak).
	const terkunci = $derived(pembinaan.status === "libur" ? "Pembinaan ini berstatus Libur, jadi tidak bisa diabsen. Ubah statusnya di daftar pembinaan bila ternyata tetap berlangsung." : pembinaan.tanggal > hariIni ? `Pembinaan ini dijadwalkan ${pembinaan.tanggal}. Absensi baru bisa disimpan mulai tanggal tersebut.` : "");
	const akanDitandai = $derived(pembinaan.status === "dijadwalkan" && !terkunci);
	let saving = $state(false);
	let showExport = $state(false);
	let copied = $state(false);
	function save() {
		const belum = rows.find((r) => !r.kehadiran);
		if (belum) { alert(`Pilih status kehadiran ${belum.nama}.`); return; }
		const invalid = rows.find((r) => (r.kehadiran === "hadir" && !r.jam_masuk) || ((r.kehadiran === "izin" || r.kehadiran === "sakit") && !r.alasan.trim()));
		if (invalid) { alert(`Lengkapi absensi ${invalid.nama}: jam masuk untuk hadir atau alasan untuk izin/sakit.`); return; }
		saving = true;
		router.post(`/app/koordinator-guru/pembinaan/${pembinaan.id}/absen`, { absen: rows.map((r) => ({ guru_id: r.guru_id, hadir: r.kehadiran === "hadir", kehadiran: r.kehadiran, jam_masuk: r.jam_masuk, keterangan: r.keterangan, alasan: r.alasan })) }, {
			preserveScroll: true,
			// Bila ditolak server, isian di layar tetap (tidak dimuat ulang dari server).
			preserveState: true,
			onSuccess: (page) => {
				const f = page.props.flash as { error?: string } | undefined;
				if (!f?.error) { hapusDraf("pembinaan", pembinaan.id); dipulihkan = false; }
			},
			onFinish: () => (saving = false),
		});
	}
	function terapkan<T extends (typeof rows)[number]>(r: T, kehadiran: Kehadiran | ""): T {
		const hadir = kehadiran === "hadir";
		return { ...r, kehadiran, hadir, jam_masuk: hadir ? r.jam_masuk : "", alasan: hadir ? "" : r.alasan };
	}
	function setAttendance(guruID: number, kehadiran: Kehadiran) { rows = rows.map((r) => (r.guru_id === guruID ? terapkan(r, kehadiran) : r)); }
	function setAll(kehadiran: Kehadiran | "") { rows = rows.map((r) => terapkan(r, kehadiran)); }
	const hadirCount = $derived(rows.filter((r) => r.kehadiran === "hadir").length);
	const belumDiisi = $derived(rows.filter((r) => !r.kehadiran).length);
	function labelLaporan(r: AbsenRow): string { return r.hadir ? "Hadir" : r.kehadiran ? LABEL[r.kehadiran] : "Alfa"; }
	const waText = $derived(laporan ? [
		`*ABSENSI ${laporan.jenis_kegiatan.toUpperCase()}*`, "", `Kegiatan: ${laporan.judul || "-"}`, `Tanggal: ${laporan.tanggal}`,
		laporan.keterangan ? `Keterangan: ${laporan.keterangan}` : "", "", "*REKAP KEHADIRAN*", `Total: ${laporan.total} guru`, `Hadir: ${laporan.hadir} guru`, `Izin: ${laporan.izin} guru`, `Sakit: ${laporan.sakit} guru`, `Alfa: ${laporan.alfa} guru`, "",
		"*DETAIL ABSENSI*", ...laporan.absen.map((r, i) => `${i + 1}. ${r.nama} - ${labelLaporan(r)}${r.hadir ? `\n   Jam masuk: ${r.jam_masuk || "-"}` : `\n   Alasan: ${r.alasan || "-"}`}\n   Keterangan: ${r.keterangan || "-"}`)
	].filter(Boolean).join("\n") : "");
	async function copyReport() {
		try { await navigator.clipboard.writeText(waText); copied = true; setTimeout(() => (copied = false), 2000); }
		catch { alert("Teks tidak dapat disalin. Silakan salin dari preview secara manual."); }
	}
	function openWhatsApp() { window.open(`https://wa.me/?text=${encodeURIComponent(waText)}`, "_blank", "noopener,noreferrer"); }
</script>

<AppLayout {user} group="koordinator-pembinaan">
	<div class="pt-8 pb-8 border-b border-neutral-200/80 dark:border-white/[0.04]">
		<div class="max-w-4xl mx-auto px-4 sm:px-6">
			<a href="/app/koordinator-guru/pembinaan" use:inertia class="inline-flex items-center gap-1.5 text-sm text-neutral-500 hover:text-brand-600 mb-4"><ArrowLeft class="w-4 h-4" /> Pembinaan</a>
			<h1 class="text-2xl font-semibold text-neutral-900 dark:text-white">Absensi Pembinaan</h1>
			<p class="mt-1.5 text-neutral-600 dark:text-neutral-400">{pembinaan.tanggal} · {pembinaan.topik || "(tanpa topik)"}</p>
		</div>
	</div>

	<div class="max-w-4xl mx-auto px-4 sm:px-6 py-8 space-y-4">
		{#if flash?.success}<div class="rounded-xl bg-green-500/10 border border-green-500/20 p-4 text-sm font-medium text-green-700 dark:text-green-400">{flash.success}</div>{/if}
		{#if flash?.error}<div class="rounded-xl bg-red-500/10 border border-red-500/20 p-4 text-sm font-medium text-red-700 dark:text-red-400" role="alert">{flash.error.replace(/[.\s]*$/, ".")} Isian Anda masih ada di bawah, tidak perlu mengisi ulang.</div>{/if}
		{#if terkunci && !flash?.error}
			<div class="flex gap-3 rounded-xl border border-amber-500/30 bg-amber-500/10 p-4 text-sm text-amber-800 dark:text-amber-300"><CircleAlert class="h-5 w-5 shrink-0" /><p>{terkunci}</p></div>
		{:else if akanDitandai}
			<div class="flex gap-3 rounded-xl border border-sky-500/25 bg-sky-500/10 p-4 text-sm text-sky-800 dark:text-sky-300"><Info class="h-5 w-5 shrink-0" /><p>Status pembinaan masih <span class="font-semibold">Dijadwalkan</span>. Saat absensi disimpan, statusnya otomatis menjadi <span class="font-semibold">Terlaksana</span>.</p></div>
		{/if}
		{#if dipulihkan}
			<div class="flex flex-wrap items-center gap-3 rounded-xl border border-neutral-200 dark:border-white/[0.08] bg-neutral-50 dark:bg-neutral-900 p-4 text-sm text-neutral-700 dark:text-neutral-300">
				<History class="h-5 w-5 shrink-0 text-brand-600 dark:text-brand-400" />
				<p class="flex-1 min-w-48">Isian yang belum tersimpan dipulihkan. Periksa lalu klik simpan.</p>
				<button type="button" onclick={() => { hapusDraf("pembinaan", pembinaan.id); rows = absen.map((a) => ({ ...a })); dipulihkan = false; }} class="text-xs font-semibold text-neutral-600 dark:text-neutral-400 hover:text-red-600 underline">Buang isian ini</button>
			</div>
		{/if}

		<div class="flex items-center justify-between gap-3 flex-wrap">
			<p class="text-sm text-neutral-600 dark:text-neutral-400">Hadir: <span class="font-semibold text-neutral-900 dark:text-white">{hadirCount}</span> / {rows.length}{#if belumDiisi > 0}<span class="ml-2 text-amber-700 dark:text-amber-400">· {belumDiisi} belum diisi</span>{/if}</p>
			<div class="flex gap-2">
				<button onclick={() => setAll("hadir")} class="px-3 py-1.5 rounded-lg bg-green-500/10 text-green-700 dark:text-green-400 text-xs font-semibold">Tandai semua hadir</button>
				<button onclick={() => setAll("")} class="px-3 py-1.5 rounded-lg bg-neutral-500/10 text-neutral-600 dark:text-neutral-400 text-xs font-semibold">Kosongkan</button>
			</div>
		</div>
		{#if laporan}
			<div class="flex justify-end gap-2 flex-wrap">
				<a href={`/app/koordinator-guru/pembinaan/${pembinaan.id}/absen/export`} class="inline-flex items-center gap-2 px-3 py-2 rounded-lg border border-neutral-300 dark:border-neutral-700 text-sm font-semibold text-neutral-700 dark:text-neutral-200 hover:border-brand-400"><Download class="w-4 h-4" /> Export Excel</a>
				<button onclick={() => (showExport = true)} class="inline-flex items-center gap-2 px-3 py-2 rounded-lg bg-green-600 hover:bg-green-700 text-white text-sm font-semibold"><MessageCircle class="w-4 h-4" /> Bagikan ke WhatsApp</button>
			</div>
		{/if}

		<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 divide-y divide-neutral-200/80 dark:divide-white/[0.04]">
			{#each rows as r (r.guru_id)}
				<div class="grid sm:grid-cols-[minmax(0,1fr)_auto_9rem] gap-3 p-4 {r.kehadiran ? '' : 'bg-amber-500/[0.04]'}">
					<div class="min-w-0"><p class="text-sm font-medium text-neutral-900 dark:text-white truncate">{r.nama}</p><p class="text-xs text-neutral-500">{r.status === "tetap" ? "Guru Tetap" : "Part Time"}</p></div>
					<div class="inline-flex self-start rounded-lg bg-neutral-100 dark:bg-neutral-800 p-1 text-xs font-semibold" role="radiogroup" aria-label={`Kehadiran ${r.nama}`}>{#each PILIHAN as opsi (opsi.value)}<button type="button" role="radio" aria-checked={r.kehadiran === opsi.value} onclick={() => setAttendance(r.guru_id, opsi.value)} class="px-3 py-1.5 rounded-md {r.kehadiran === opsi.value ? opsi.aktif : 'text-neutral-600 dark:text-neutral-300'}">{opsi.label}</button>{/each}</div>
					{#if r.kehadiran === "hadir"}<label class="text-xs text-neutral-500">Jam masuk Zoom<input type="time" bind:value={r.jam_masuk} class="mt-1 w-full px-2 py-1.5 rounded-lg bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700 text-sm outline-none focus:border-gold-500" /></label>{/if}
					<div class="sm:col-span-3 grid sm:grid-cols-2 gap-3"><input bind:value={r.keterangan} placeholder="Keterangan (opsional)" class="px-3 py-2 rounded-lg bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700 text-sm outline-none focus:border-gold-500" />{#if r.kehadiran && r.kehadiran !== "hadir"}<input bind:value={r.alasan} placeholder={r.kehadiran === "alfa" ? "Catatan alfa (opsional)" : `Alasan ${LABEL[r.kehadiran].toLowerCase()} (wajib)`} class="px-3 py-2 rounded-lg bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700 text-sm outline-none focus:border-gold-500" />{/if}</div>
				</div>
			{/each}
		</div>

		<div class="flex justify-end"><button onclick={save} disabled={saving || !!terkunci} class="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-brand-700 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 hover:bg-brand-800 text-white text-sm font-semibold disabled:opacity-50 disabled:cursor-not-allowed"><Save class="w-4 h-4" /> {saving ? "Menyimpan..." : akanDitandai ? "Simpan & tandai terlaksana" : "Simpan absensi"}</button></div>
	</div>

	{#if showExport && laporan}
		<div class="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-4 bg-neutral-950/50" role="presentation">
			<div class="w-full max-w-xl rounded-2xl bg-white dark:bg-neutral-900 shadow-xl p-5" role="dialog" aria-modal="true" aria-label="Preview laporan WhatsApp">
				<div class="flex items-center justify-between gap-4"><h2 class="text-lg font-semibold text-neutral-900 dark:text-white">Preview WhatsApp</h2><button onclick={() => (showExport = false)} class="p-1 text-neutral-500 hover:text-neutral-900 dark:hover:text-white"><X class="w-5 h-5" /></button></div>
				<pre class="mt-4 max-h-80 overflow-auto whitespace-pre-wrap rounded-xl bg-neutral-100 dark:bg-neutral-800 p-4 text-sm text-neutral-700 dark:text-neutral-200 font-sans">{waText}</pre>
				<div class="mt-4 flex justify-end gap-2"><button onclick={copyReport} class="inline-flex items-center gap-2 px-3 py-2 rounded-lg border border-neutral-300 dark:border-neutral-700 text-sm font-semibold text-neutral-700 dark:text-neutral-200"><Copy class="w-4 h-4" /> {copied ? "Tersalin" : "Salin teks"}</button><button onclick={openWhatsApp} class="inline-flex items-center gap-2 px-3 py-2 rounded-lg bg-green-600 hover:bg-green-700 text-white text-sm font-semibold"><MessageCircle class="w-4 h-4" /> Buka WhatsApp</button></div>
			</div>
		</div>
	{/if}
</AppLayout>
