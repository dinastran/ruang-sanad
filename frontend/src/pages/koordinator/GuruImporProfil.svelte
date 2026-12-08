<script lang="ts">
	import { inertia } from "@inertiajs/svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import type { GuruProfil, User } from "@lib/types";
	import { getCSRFToken } from "@lib/utils/csrf";
	import { AlertTriangle, ArrowLeft, CheckCircle2, FileSpreadsheet, Upload } from "lucide-svelte";

	interface Baris {
		baris: number;
		timestamp: string;
		nama: string;
		email: string;
		no_wa: string;
		foto_drive: string;
		profil: GuruProfil;
		guru_id: number;
		guru_nama: string;
		cocok: string;
		diganti: boolean;
		peringatan: string[];
		profil_sudah: boolean;
	}
	interface Pratinjau {
		baris: Baris[];
		guru: { id: number; nama: string; is_aktif: boolean }[];
		cocok: number;
		tidak_cocok: number;
	}
	interface Hasil {
		diperbarui: number;
		foto_diunduh: number;
		foto_gagal: string[];
		dilewati: number;
	}
	let { user }: { user?: User } = $props();

	let file = $state<File | null>(null);
	let pratinjau = $state<Pratinjau | null>(null);
	let pilihan = $state<Record<number, number>>({});
	let unduhFoto = $state(true);
	let busy = $state(false);
	let error = $state("");
	let hasil = $state<Hasil | null>(null);

	const COCOK: Record<string, string> = { email: "cocok lewat email", no_wa: "cocok lewat No. WA", nama: "cocok lewat nama", nama_mirip: "nama mirip, cek lagi" };
	const NIKAH: Record<string, string> = { lajang: "Lajang", menikah: "Menikah", cerai: "Cerai" };

	// A guru picked for two rows: only the newest answer is saved.
	let dipilihGanda = $derived.by(() => {
		const n: Record<number, number> = {};
		for (const v of Object.values(pilihan)) if (v) n[v] = (n[v] ?? 0) + 1;
		return n;
	});
	let akanDisimpan = $derived(Object.values(pilihan).filter((v) => v > 0).length);

	async function kirim(url: string, extra: Record<string, string> = {}) {
		const body = new FormData();
		body.append("file", file as File);
		for (const [k, v] of Object.entries(extra)) body.append(k, v);
		const res = await fetch(url, { method: "POST", headers: { "X-XSRF-TOKEN": getCSRFToken(), Accept: "application/json" }, body });
		const data = await res.json().catch(() => ({}));
		if (!res.ok) throw new Error(data.error ?? "Permintaan gagal");
		return data;
	}

	async function lihat() {
		if (!file) return;
		busy = true;
		error = "";
		hasil = null;
		try {
			const pr: Pratinjau = await kirim("/app/koordinator-guru/guru/impor-profil/pratinjau");
			pratinjau = pr;
			pilihan = Object.fromEntries(pr.baris.map((b) => [b.baris, b.diganti ? 0 : b.guru_id]));
		} catch (e) {
			error = (e as Error).message;
		} finally {
			busy = false;
		}
	}

	async function terapkan() {
		if (!file || !pratinjau) return;
		if (!confirm(`Simpan profil untuk ${akanDisimpan} baris? Kolom yang terisi di form akan menimpa profil yang ada.`)) return;
		busy = true;
		error = "";
		try {
			hasil = await kirim("/app/koordinator-guru/guru/impor-profil/terapkan", { pilihan: JSON.stringify(pilihan), unduh_foto: unduhFoto ? "1" : "0" });
			pratinjau = null;
		} catch (e) {
			error = (e as Error).message;
		} finally {
			busy = false;
		}
	}

	const inputClass =
		"w-full px-3.5 py-2.5 rounded-xl bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700 text-sm text-neutral-900 dark:text-white outline-none focus:border-gold-500";
	const btn =
		"inline-flex items-center justify-center gap-2 px-5 py-2.5 min-h-11 rounded-xl bg-brand-700 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 hover:bg-brand-800 text-white text-sm font-semibold disabled:opacity-50";
</script>

<AppLayout {user} group="koordinator-guru">
	<div class="pt-8 pb-10 border-b border-neutral-200/80 dark:border-white/[0.04]">
		<div class="max-w-4xl mx-auto px-4 sm:px-6">
			<a href="/app/koordinator-guru/guru" use:inertia class="inline-flex items-center gap-1.5 text-sm text-neutral-500 hover:text-brand-600 dark:hover:text-brand-400 mb-5"
				><ArrowLeft class="w-4 h-4" /> Data Guru</a
			>
			<h1 class="text-2xl sm:text-3xl font-semibold text-neutral-900 dark:text-white">Impor Profil Guru dari Form</h1>
			<p class="mt-2 text-neutral-600 dark:text-neutral-400">Masukkan jawaban Google Form "Kelengkapan Profil Guru" ke profil guru di dashboard.</p>
		</div>
	</div>

	<div class="max-w-4xl mx-auto px-4 sm:px-6 py-8 space-y-6">
		<section class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-5 sm:p-6 space-y-4">
			<ol class="list-decimal pl-5 space-y-1 text-sm text-neutral-700 dark:text-neutral-300">
				<li>Buka spreadsheet jawaban form, sheet <strong>Form Responses 1</strong>.</li>
				<li>Pilih <strong>File → Download → Comma-separated values (.csv)</strong>.</li>
				<li>Unggah file itu di sini, cek pencocokan guru, lalu simpan.</li>
			</ol>
			<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300"
				>File CSV<input
					type="file"
					accept=".csv,text/csv"
					onchange={(e) => {
						file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null;
						pratinjau = null;
						hasil = null;
					}}
					class="mt-1.5 block w-full text-sm file:mr-3 file:px-4 file:py-2 file:rounded-lg file:border-0 file:bg-brand-400/15 file:text-brand-700 dark:file:text-brand-300 file:font-semibold"
				/></label
			>
			<div class="flex justify-end">
				<button type="button" onclick={lihat} disabled={!file || busy} class={btn}
					><FileSpreadsheet class="w-4 h-4" /> {busy && !pratinjau ? "Membaca..." : "Lihat pratinjau"}</button
				>
			</div>
			{#if error}<p class="text-sm font-medium text-red-600 dark:text-red-400" role="alert">{error}</p>{/if}
		</section>

		{#if hasil}
			<section class="rounded-2xl bg-green-500/10 border border-green-500/20 p-5 space-y-2 text-sm text-neutral-800 dark:text-neutral-200" role="status">
				<p class="flex items-center gap-2 font-semibold text-green-700 dark:text-green-400"><CheckCircle2 class="w-5 h-5" /> Impor selesai</p>
				<p>{hasil.diperbarui} profil guru disimpan, {hasil.dilewati} baris dilewati, {hasil.foto_diunduh} foto diunduh dari Drive.</p>
				{#if hasil.foto_gagal.length}
					<p>
						Foto tidak bisa diunduh (file Drive tidak dibagikan publik atau bukan gambar), unggah manual di profil guru: <strong>{hasil.foto_gagal.join(", ")}</strong>.
					</p>
				{/if}
				<a href="/app/koordinator-guru/guru" use:inertia class="inline-block font-semibold text-brand-700 dark:text-brand-300 hover:underline">Kembali ke Data Guru</a>
			</section>
		{/if}

		{#if pratinjau}
			<section class="space-y-4">
				<div class="flex flex-wrap items-center gap-2 text-sm">
					<span class="px-3 py-1.5 rounded-xl bg-green-500/10 text-green-700 dark:text-green-400 font-semibold">{pratinjau.cocok} cocok otomatis</span>
					<span class="px-3 py-1.5 rounded-xl bg-amber-500/10 text-amber-700 dark:text-amber-400 font-semibold">{pratinjau.tidak_cocok} perlu dipilih manual</span>
				</div>

				{#each pratinjau.baris as b (b.baris)}
					{@const ganda = pilihan[b.baris] > 0 && dipilihGanda[pilihan[b.baris]] > 1}
					<article class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-4 sm:p-5 space-y-3">
						<div class="flex flex-wrap items-start justify-between gap-2">
							<div class="min-w-0">
								<h2 class="font-semibold text-neutral-900 dark:text-white break-words">{b.nama}</h2>
								<p class="text-xs text-neutral-500 break-words">Baris {b.baris} · {b.timestamp}{b.email ? ` · ${b.email}` : ""}</p>
							</div>
							{#if b.guru_id && !b.diganti}
								<span class="text-xs font-semibold px-2.5 py-1 rounded-lg {b.cocok === 'nama_mirip' ? 'bg-amber-500/10 text-amber-700 dark:text-amber-400' : 'bg-green-500/10 text-green-700 dark:text-green-400'}"
									>{COCOK[b.cocok] ?? b.cocok}</span
								>
							{:else if b.diganti}
								<span class="text-xs font-semibold px-2.5 py-1 rounded-lg bg-neutral-500/10 text-neutral-600 dark:text-neutral-400">ada jawaban lebih baru</span>
							{:else}
								<span class="text-xs font-semibold px-2.5 py-1 rounded-lg bg-amber-500/10 text-amber-700 dark:text-amber-400">belum cocok</span>
							{/if}
						</div>

						<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300"
							>Simpan ke guru<select bind:value={pilihan[b.baris]} class={`${inputClass} mt-1.5`}>
								<option value={0}>— Lewati baris ini —</option>
								{#each pratinjau.guru as g (g.id)}<option value={g.id}>{g.nama}{g.is_aktif ? "" : " (nonaktif)"}</option>{/each}
							</select></label
						>
						{#if ganda}<p class="text-xs text-amber-700 dark:text-amber-400">Guru ini dipilih di lebih dari satu baris; hanya jawaban terbaru yang disimpan.</p>{/if}
						{#if b.profil_sudah && pilihan[b.baris] === b.guru_id}<p class="text-xs text-neutral-500">Guru ini sudah punya profil; kolom yang terisi di form akan menimpanya.</p>{/if}

						<dl class="grid grid-cols-2 sm:grid-cols-4 gap-3 text-sm">
							<div><dt class="text-xs text-neutral-500">Lahir</dt><dd class="break-words">{b.profil.tempat_lahir || "—"}{b.profil.tanggal_lahir ? `, ${b.profil.tanggal_lahir}` : ""}</dd></div>
							<div><dt class="text-xs text-neutral-500">Status</dt><dd>{NIKAH[b.profil.status_nikah] ?? "—"}</dd></div>
							<div><dt class="text-xs text-neutral-500">Hafalan</dt><dd>{b.profil.hafalan_juz != null ? `${b.profil.hafalan_juz} juz` : "—"}</dd></div>
							<div><dt class="text-xs text-neutral-500">Bahasa</dt><dd class="break-words">{b.profil.bahasa.map((x) => `${x.bahasa} ${x.tingkat}`).join(", ") || "—"}</dd></div>
						</dl>

						{#if b.peringatan.length}
							<ul class="space-y-1 rounded-xl bg-amber-500/5 border border-amber-500/20 p-3 text-xs text-neutral-700 dark:text-neutral-300">
								{#each b.peringatan as p}<li class="flex items-start gap-1.5"><AlertTriangle class="w-3.5 h-3.5 shrink-0 mt-0.5 text-amber-500" /><span class="break-words">{p}</span></li>{/each}
							</ul>
						{/if}
					</article>
				{/each}

				<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-4 sm:p-5 space-y-3">
					<label class="flex items-start gap-3 text-sm text-neutral-700 dark:text-neutral-300">
						<input type="checkbox" bind:checked={unduhFoto} class="mt-0.5 w-4 h-4 accent-brand-600" />
						<span
							>Coba unduh foto dari Google Drive untuk guru yang belum punya foto. Hanya berhasil bila file foto dibagikan ke "siapa saja yang memiliki link"; yang gagal
							akan disebutkan setelah impor.</span
						>
					</label>
					<p class="text-xs text-neutral-500">
						Kolom profil diisi dari jawaban yang tidak kosong. No. WA, email, dan foto hanya diisi bila data guru masih kosong. Nama, gelar, dan status guru tidak diubah.
					</p>
					<div class="flex justify-end">
						<button type="button" onclick={terapkan} disabled={busy || akanDisimpan === 0} class={btn}
							><Upload class="w-4 h-4" /> {busy ? "Menyimpan..." : `Simpan ${akanDisimpan} profil`}</button
						>
					</div>
				</div>
			</section>
		{/if}
	</div>
</AppLayout>
