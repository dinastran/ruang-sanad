<script lang="ts">
	import { getCSRFToken } from "@lib/utils/csrf";
	import { Camera } from "lucide-svelte";

	interface Props {
		foto: string;
		nama: string;
		/** POST endpoint taking multipart "file". */
		action: string;
		onuploaded?: (url: string) => void;
	}
	let { foto, nama, action, onuploaded }: Props = $props();

	let uploaded = $state<string | null>(null);
	let current = $derived(uploaded ?? foto);
	let busy = $state(false);
	let error = $state("");
	let input: HTMLInputElement | undefined = $state();

	const inisial = $derived(
		nama
			.split(/\s+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((w) => w[0]?.toUpperCase())
			.join(""),
	);

	async function pilih(e: Event) {
		const file = (e.currentTarget as HTMLInputElement).files?.[0];
		if (!file) return;
		error = "";
		if (file.size > 3 * 1024 * 1024) {
			error = "Ukuran foto maksimal 3 MB.";
			return;
		}
		busy = true;
		try {
			const body = new FormData();
			body.append("file", file);
			const res = await fetch(action, { method: "POST", headers: { "X-XSRF-TOKEN": getCSRFToken(), Accept: "application/json" }, body });
			const data = await res.json().catch(() => ({}));
			if (!res.ok) {
				error = data.error ?? "Foto gagal diunggah.";
				return;
			}
			uploaded = data.url;
			onuploaded?.(data.url);
		} catch {
			error = "Koneksi terputus, coba lagi.";
		} finally {
			busy = false;
			if (input) input.value = "";
		}
	}
</script>

<div class="flex items-center gap-4">
	{#if current}
		<img src={current} alt="Foto {nama}" class="w-20 h-20 rounded-2xl object-cover border border-neutral-200 dark:border-white/10 bg-neutral-100" />
	{:else}
		<div class="w-20 h-20 rounded-2xl bg-brand-400/15 text-brand-700 dark:text-brand-300 flex items-center justify-center text-xl font-semibold" aria-hidden="true">
			{inisial}
		</div>
	{/if}
	<div class="min-w-0">
		<label
			class="inline-flex items-center gap-2 px-4 py-2 min-h-11 rounded-xl border border-neutral-300 dark:border-neutral-700 text-sm font-semibold text-neutral-800 dark:text-neutral-200 hover:bg-neutral-100 dark:hover:bg-white/5 cursor-pointer has-[:disabled]:opacity-50 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-gold-500"
		>
			<Camera class="w-4 h-4" />
			{busy ? "Mengunggah..." : current ? "Ganti foto" : "Unggah foto"}
			<input bind:this={input} type="file" accept="image/jpeg,image/png,image/webp" class="sr-only" disabled={busy} onchange={pilih} />
		</label>
		<p class="mt-1.5 text-xs text-neutral-500">JPG, PNG, atau WEBP, maks 3 MB. Foto tampil di profil guru.</p>
		{#if error}<p class="mt-1 text-xs font-medium text-red-600 dark:text-red-400" role="alert">{error}</p>{/if}
	</div>
</div>
