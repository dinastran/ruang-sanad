<script lang="ts">
	import { router } from "@inertiajs/svelte";
	import type { GuruDokumen } from "@lib/types";
	import { getCSRFToken } from "@lib/utils/csrf";
	import { Download, Lock, MicVocal, Trash2, Upload } from "lucide-svelte";

	interface Props {
		rekaman: GuruDokumen[];
		/** Base URL: POST base (upload), GET/DELETE base/:id, GET base/:id?unduh=1 (download). */
		base: string;
	}
	let { rekaman, base }: Props = $props();

	const MAKS_MB = 20;

	// After an upload the server returns the full list; deleting reloads props.
	let uploaded = $state<GuruDokumen[] | null>(null);
	let items = $derived(uploaded ?? rekaman);
	let keterangan = $state("");
	let file = $state<File | null>(null);
	let input: HTMLInputElement | undefined = $state();
	let busy = $state(false);
	let error = $state("");

	const inputClass =
		"w-full px-3.5 py-2.5 rounded-xl bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700 text-sm text-neutral-900 dark:text-white outline-none focus:border-gold-500";

	function ukuran(n: number) {
		return n >= 1 << 20 ? `${(n / (1 << 20)).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`;
	}

	async function unggah() {
		if (!file) return;
		error = "";
		if (file.size > MAKS_MB * 1024 * 1024) {
			error = `Ukuran rekaman maksimal ${MAKS_MB} MB.`;
			return;
		}
		busy = true;
		try {
			const body = new FormData();
			body.append("file", file);
			body.append("keterangan", keterangan);
			const res = await fetch(base, { method: "POST", headers: { "X-XSRF-TOKEN": getCSRFToken(), Accept: "application/json" }, body });
			const data = await res.json().catch(() => ({}));
			if (!res.ok) {
				error = data.error ?? "Rekaman gagal diunggah.";
				return;
			}
			uploaded = data.rekaman;
			keterangan = "";
			file = null;
			if (input) input.value = "";
		} catch {
			error = "Koneksi terputus, coba lagi.";
		} finally {
			busy = false;
		}
	}

	function hapus(r: GuruDokumen) {
		if (!confirm(`Hapus rekaman "${r.keterangan || r.nama_file}"? File akan dihapus permanen.`)) return;
		router.delete(`${base}/${r.id}`, { preserveScroll: true, onSuccess: () => (uploaded = null) });
	}
</script>

<section class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-5 sm:p-6 space-y-5">
	<div>
		<div class="flex items-center gap-2">
			<MicVocal class="w-5 h-5 text-brand-600 dark:text-brand-300" />
			<h2 class="font-semibold text-neutral-900 dark:text-white">Rekaman Bacaan</h2>
		</div>
		<p class="mt-2 text-sm text-neutral-600 dark:text-neutral-400">Voice note bacaan Al-Qur'an guru, untuk didengar ulang saat penilaian atau penempatan kelas.</p>
		<p class="mt-1 flex items-start gap-1.5 text-sm text-neutral-600 dark:text-neutral-400">
			<Lock class="w-4 h-4 shrink-0 mt-0.5" />
			<span>Hanya bisa diputar dan diunduh oleh Koordinator Guru dan Super Admin.</span>
		</p>
	</div>

	{#if items.length}
		<ul class="divide-y divide-neutral-200/80 dark:divide-white/[0.06] rounded-xl border border-neutral-200/80 dark:border-white/[0.06]">
			{#each items as r (r.id)}
				<li class="px-4 py-3 space-y-2">
					<div class="flex items-start gap-3">
						<div class="min-w-0 flex-1">
							<p class="text-sm font-medium text-neutral-900 dark:text-white break-words">{r.keterangan || r.nama_file}</p>
							<p class="mt-0.5 text-xs text-neutral-500 break-words">
								{#if r.keterangan}{r.nama_file} · {/if}{ukuran(r.ukuran)} · {r.created_at}{r.uploader ? ` · ${r.uploader}` : ""}
							</p>
						</div>
						<a
							href={`${base}/${r.id}?unduh=1`}
							download={r.nama_file}
							aria-label="Unduh {r.nama_file}"
							title="Unduh"
							class="shrink-0 inline-flex items-center justify-center w-11 h-11 rounded-xl text-neutral-500 hover:bg-brand-400/10 hover:text-brand-700 dark:hover:text-brand-300"><Download class="w-4 h-4" /></a
						>
						<button
							type="button"
							onclick={() => hapus(r)}
							aria-label="Hapus {r.nama_file}"
							title="Hapus"
							class="shrink-0 inline-flex items-center justify-center w-11 h-11 rounded-xl text-neutral-500 hover:bg-red-500/10 hover:text-red-600"><Trash2 class="w-4 h-4" /></button
						>
					</div>
					<audio controls preload="none" src={`${base}/${r.id}`} class="w-full h-10">
						<a href={`${base}/${r.id}?unduh=1`}>Unduh rekaman</a>
					</audio>
				</li>
			{/each}
		</ul>
	{:else}
		<p class="text-sm text-neutral-500">Belum ada rekaman.</p>
	{/if}

	<form
		onsubmit={(e) => {
			e.preventDefault();
			unggah();
		}}
		class="rounded-xl bg-neutral-50 dark:bg-white/[0.03] border border-neutral-200/80 dark:border-white/[0.06] p-4 space-y-3"
	>
		<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Unggah rekaman</h3>
		<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300"
			>Keterangan (opsional)<input bind:value={keterangan} maxlength="200" placeholder="mis. QS Al-Fatihah, tes bacaan Desember" class={`${inputClass} mt-1.5`} /></label
		>
		<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300"
			>File audio (VN WhatsApp .opus/.ogg, MP3, M4A, AAC, WAV, WEBM, maks {MAKS_MB} MB)<input
				bind:this={input}
				type="file"
				accept="audio/*,.opus,.ogg,.oga,.mp3,.m4a,.aac,.wav,.webm"
				onchange={(e) => (file = (e.currentTarget as HTMLInputElement).files?.[0] ?? null)}
				class="mt-1.5 block w-full text-sm text-neutral-700 dark:text-neutral-300 file:mr-3 file:px-4 file:py-2 file:rounded-lg file:border-0 file:bg-brand-400/15 file:text-brand-700 dark:file:text-brand-300 file:font-semibold"
			/></label
		>
		{#if error}<p class="text-sm font-medium text-red-600 dark:text-red-400" role="alert">{error}</p>{/if}
		<div class="flex justify-end">
			<button
				type="submit"
				disabled={busy || !file}
				class="inline-flex items-center gap-2 px-5 py-2.5 min-h-11 rounded-xl bg-brand-700 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 hover:bg-brand-800 text-white text-sm font-semibold disabled:opacity-50"
				><Upload class="w-4 h-4" /> {busy ? "Mengunggah..." : "Unggah"}</button
			>
		</div>
	</form>
</section>
