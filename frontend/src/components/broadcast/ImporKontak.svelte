<script lang="ts">
	import { untrack } from "svelte";
	import { getCSRFToken } from "@lib/utils/csrf";
	import type { KontakDaftar, KontakHasil, KontakPratinjau } from "@lib/broadcast";
	import { Download, Upload } from "lucide-svelte";

	interface Props {
		daftar: KontakDaftar[];
		/** Fixed target list; without it the person picks a new or existing list. */
		tujuanTetap?: KontakDaftar;
		onselesai: (hasil: KontakHasil) => void;
		ontutup: () => void;
	}
	let { daftar, tujuanTetap, onselesai, ontutup }: Props = $props();

	const MAKS = 5 * 1024 * 1024;
	let file = $state<File | null>(null);
	let hasil = $state<KontakPratinjau | null>(null);
	let error = $state("");
	let proses = $state<"" | "baca" | "simpan">("");
	let tujuan = $state(untrack(() => tujuanTetap?.id ?? 0)); // 0 = new list
	let nama = $state("");
	let urutan = 0; // ignores the answer for a file that has since been replaced

	const input = "w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/30 dark:border-white/10 dark:bg-neutral-950 dark:text-neutral-100";
	const label = "mb-1 block text-xs font-semibold text-neutral-600 dark:text-neutral-400";
	const btn = "inline-flex h-9 items-center gap-1.5 rounded-lg px-3 text-sm font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50";

	async function kirim<T>(path: string, kolom: Record<string, string> = {}): Promise<T> {
		const data = new FormData();
		data.append("file", file!);
		for (const [k, v] of Object.entries(kolom)) data.append(k, v);
		let res: Response;
		try {
			res = await fetch(`/app/broadcast/kontak/${path}`, {
				method: "POST",
				headers: { Accept: "application/json", "X-XSRF-TOKEN": getCSRFToken() },
				body: data,
			});
		} catch {
			throw new Error("File tidak terkirim. Periksa koneksi, lalu pilih ulang filenya.");
		}
		const body = await res.json().catch(() => null);
		if (!res.ok || !body) throw new Error(body?.error ?? "File gagal diproses. Muat ulang halaman, lalu coba lagi.");
		return body as T;
	}

	async function pilih(e: Event) {
		const ini = ++urutan;
		file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null;
		hasil = null;
		error = "";
		proses = "";
		if (!file) return;
		if (file.size > MAKS) { error = "Ukuran file kontak maksimal 5 MB."; return; }
		nama = file.name.replace(/\.[^.]+$/, "").replace(/[_\s]+/g, " ").trim().slice(0, 60);
		proses = "baca";
		try {
			const r = await kirim<KontakPratinjau>("pratinjau");
			if (ini === urutan) hasil = r;
		} catch (err) {
			if (ini === urutan) error = (err as Error).message;
		} finally {
			if (ini === urutan) proses = "";
		}
	}

	async function simpan() {
		if (!hasil?.valid || proses) return;
		proses = "simpan";
		error = "";
		try {
			onselesai(await kirim<KontakHasil>("impor", tujuan ? { daftar_id: String(tujuan) } : { nama }));
		} catch (err) {
			error = (err as Error).message;
		} finally {
			proses = "";
		}
	}
</script>

<div class="space-y-3 rounded-lg border border-neutral-200 bg-neutral-50 p-3 dark:border-white/10 dark:bg-white/[0.03]">
	<div>
		<label class={label} for="berkas-kontak">File kontak (.xlsx atau .csv, maksimal 5.000 kontak)</label>
		<input id="berkas-kontak" type="file" accept=".xlsx,.csv,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" class="w-full text-sm file:mr-3 file:h-9 file:cursor-pointer file:rounded-lg file:border file:border-solid file:border-neutral-200 file:bg-white file:px-3 file:text-sm file:font-semibold file:text-neutral-700 hover:file:bg-neutral-50 dark:file:border-white/10 dark:file:bg-neutral-900 dark:file:text-neutral-200 dark:hover:file:bg-white/[0.06]" disabled={proses === "simpan"} onchange={pilih} />
		<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400">Kolom <code>nomor_wa</code> wajib; <code>nama</code> dan <code>program</code> opsional.
			<a href="/app/broadcast/kontak/template" class="inline-flex items-center gap-1 font-semibold text-neutral-800 underline dark:text-neutral-200"><Download class="h-3.5 w-3.5" /> Unduh template</a></p>
	</div>

	<div aria-live="polite" class="space-y-3">
		{#if proses === "baca"}<p class="text-sm text-neutral-600 dark:text-neutral-400">Membaca file...</p>{/if}
		{#if hasil}
			<div class="text-sm">
				<p class="font-semibold text-neutral-900 dark:text-white">{hasil.valid} nomor bisa dipakai</p>
				<p class="text-xs text-neutral-600 dark:text-neutral-400">Dilewati: {hasil.dobel} dobel, {hasil.salah_total} salah.</p>
				{#if hasil.belum_dikenal}<p class="text-xs text-neutral-600 dark:text-neutral-400">{hasil.belum_dikenal} nomor belum ada di data lead, santri, atau peserta program.</p>{/if}
				{#if hasil.contoh?.length}
					<ul class="mt-2 space-y-0.5 text-xs text-neutral-700 dark:text-neutral-300">
						{#each hasil.contoh as k (k.phone)}<li>{k.phone} · {k.nama || "(tanpa nama)"}{k.program ? ` · ${k.program}` : ""}</li>{/each}
						{#if hasil.valid > hasil.contoh.length}<li>dan {hasil.valid - hasil.contoh.length} lainnya</li>{/if}
					</ul>
				{/if}
				{#if hasil.salah?.length}
					<details class="mt-2 text-xs">
						<summary class="cursor-pointer font-semibold text-neutral-800 dark:text-neutral-200">Lihat {hasil.salah_total} baris yang salah</summary>
						<ul class="mt-1 max-h-48 space-y-0.5 overflow-y-auto text-neutral-700 dark:text-neutral-300">
							{#each hasil.salah as s (s.baris)}<li>Baris {s.baris}: {s.nomor || "(kosong)"}{s.nama ? ` · ${s.nama}` : ""} · {s.alasan}</li>{/each}
							{#if hasil.salah_total > hasil.salah.length}<li>dan {hasil.salah_total - hasil.salah.length} baris lain</li>{/if}
						</ul>
					</details>
				{/if}
			</div>
		{/if}
	</div>

	{#if hasil?.valid && !tujuanTetap}
		<div class="grid gap-3 sm:grid-cols-2">
			{#if daftar.length}
				<div><label class={label} for="tujuan-kontak">Simpan ke</label>
					<select id="tujuan-kontak" class={input} bind:value={tujuan}>
						<option value={0}>Daftar baru</option>
						{#each daftar as d (d.id)}<option value={d.id}>Tambahkan ke {d.nama} ({d.jumlah})</option>{/each}
					</select></div>
			{/if}
			{#if !tujuan}
				<div><label class={label} for="nama-kontak">Nama daftar</label>
					<input id="nama-kontak" class={input} maxlength="60" placeholder="Alumni 2025" bind:value={nama} /></div>
			{/if}
		</div>
	{/if}

	{#if error}<p class="text-sm text-error" role="alert">{error}</p>{/if}

	<div class="flex flex-wrap gap-2">
		{#if hasil?.valid}
			<button type="button" class="{btn} bg-brand-700 text-white hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400" disabled={!!proses || (!tujuan && !nama.trim())} onclick={simpan}><Upload class="h-4 w-4" /> {proses === "simpan" ? "Menyimpan..." : `Simpan ${hasil.valid} kontak`}</button>
		{/if}
		<button type="button" class="{btn} border border-neutral-200 bg-white text-neutral-700 hover:bg-neutral-50 dark:border-white/10 dark:bg-neutral-900 dark:text-neutral-200 dark:hover:bg-white/[0.06]" disabled={proses === "simpan"} onclick={ontutup}>Tutup</button>
	</div>
</div>
