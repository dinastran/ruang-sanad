<script lang="ts">
	import { router } from "@inertiajs/svelte";
	import type { GuruDokumen } from "@lib/types";
	import { getCSRFToken } from "@lib/utils/csrf";
	import { FileText, Lock, Trash2, Upload } from "lucide-svelte";

	interface Props {
		dokumen: GuruDokumen[];
		/** Base URL: POST base (upload), GET/DELETE base/:id. */
		base: string;
	}
	let { dokumen, base }: Props = $props();

	const JENIS = [
		{ value: "ijazah", label: "Ijazah / sertifikat pendidikan" },
		{ value: "sanad", label: "Sertifikat sanad / syahadah" },
		{ value: "cv", label: "CV" },
	];
	const jenisLabel = (v: string) => JENIS.find((j) => j.value === v)?.label ?? v;

	// After an upload the server returns the full list; deleting reloads props.
	let uploaded = $state<GuruDokumen[] | null>(null);
	let items = $derived(uploaded ?? dokumen);
	let jenis = $state("ijazah");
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
		if (file.size > 10 * 1024 * 1024) {
			error = "Ukuran dokumen maksimal 10 MB.";
			return;
		}
		busy = true;
		try {
			const body = new FormData();
			body.append("file", file);
			body.append("jenis", jenis);
			body.append("keterangan", keterangan);
			const res = await fetch(base, { method: "POST", headers: { "X-XSRF-TOKEN": getCSRFToken(), Accept: "application/json" }, body });
			const data = await res.json().catch(() => ({}));
			if (!res.ok) {
				error = data.error ?? "Dokumen gagal diunggah.";
				return;
			}
			uploaded = data.dokumen;
			keterangan = "";
			file = null;
			if (input) input.value = "";
		} catch {
			error = "Koneksi terputus, coba lagi.";
		} finally {
			busy = false;
		}
	}

	function hapus(d: GuruDokumen) {
		if (!confirm(`Hapus dokumen "${d.nama_file}"? File akan dihapus permanen.`)) return;
		router.delete(`${base}/${d.id}`, { preserveScroll: true, onSuccess: () => (uploaded = null) });
	}
</script>

<section class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-5 sm:p-6 space-y-5">
	<div>
		<div class="flex items-center gap-2">
			<FileText class="w-5 h-5 text-brand-600 dark:text-brand-300" />
			<h2 class="font-semibold text-neutral-900 dark:text-white">Dokumen Pendukung</h2>
		</div>
		<p class="mt-2 flex items-start gap-1.5 text-sm text-neutral-600 dark:text-neutral-400">
			<Lock class="w-4 h-4 shrink-0 mt-0.5" />
			<span>Hanya bisa dibuka oleh guru yang bersangkutan, Koordinator Guru, dan Super Admin.</span>
		</p>
	</div>

	{#each JENIS as j (j.value)}
		{@const list = items.filter((d) => d.jenis === j.value)}
		<div>
			<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">{j.label}</h3>
			{#if list.length}
				<ul class="mt-2 divide-y divide-neutral-200/80 dark:divide-white/[0.06] rounded-xl border border-neutral-200/80 dark:border-white/[0.06]">
					{#each list as d (d.id)}
						<li class="flex items-center gap-3 px-4 py-3">
							<div class="min-w-0 flex-1">
								<a href={`${base}/${d.id}`} target="_blank" rel="noopener" class="block truncate text-sm font-medium text-brand-700 dark:text-brand-300 hover:underline">{d.nama_file}</a>
								<p class="mt-0.5 text-xs text-neutral-500 break-words">
									{ukuran(d.ukuran)} · {d.created_at}{d.uploader ? ` · ${d.uploader}` : ""}{d.keterangan ? ` · ${d.keterangan}` : ""}
								</p>
							</div>
							<button
								type="button"
								onclick={() => hapus(d)}
								aria-label="Hapus {d.nama_file}"
								class="shrink-0 inline-flex items-center justify-center w-11 h-11 rounded-xl text-neutral-500 hover:bg-red-500/10 hover:text-red-600"><Trash2 class="w-4 h-4" /></button
							>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="mt-1 text-sm text-neutral-500">Belum ada.</p>
			{/if}
		</div>
	{/each}

	<form
		onsubmit={(e) => {
			e.preventDefault();
			unggah();
		}}
		class="rounded-xl bg-neutral-50 dark:bg-white/[0.03] border border-neutral-200/80 dark:border-white/[0.06] p-4 space-y-3"
	>
		<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Unggah dokumen</h3>
		<div class="grid sm:grid-cols-2 gap-3">
			<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300"
				>Jenis<select bind:value={jenis} class={`${inputClass} mt-1.5`}>
					{#each JENIS as j (j.value)}<option value={j.value}>{j.label}</option>{/each}
				</select></label
			>
			<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300"
				>Keterangan (opsional)<input bind:value={keterangan} maxlength="200" placeholder="mis. Syahadah riwayat Hafs" class={`${inputClass} mt-1.5`} /></label
			>
		</div>
		<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300"
			>File (PDF, JPG, PNG, WEBP, maks 10 MB)<input
				bind:this={input}
				type="file"
				accept="application/pdf,image/jpeg,image/png,image/webp"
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
