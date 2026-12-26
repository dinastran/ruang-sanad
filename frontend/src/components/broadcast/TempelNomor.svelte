<script lang="ts">
	interface Props {
		sibuk: boolean;
		/** Resolves to the text to leave in the box: the pieces that could not be read. */
		onhapus: (teks: string) => Promise<string>;
	}
	let { sibuk, onhapus }: Props = $props();
	let teks = $state("");
	const id = $props.id();
</script>

<div>
	<label class="mb-1 block text-xs font-semibold text-neutral-600 dark:text-neutral-400" for={id}>Tempel nomor dari CS</label>
	<textarea {id} rows="3" class="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/30 dark:border-white/10 dark:bg-neutral-950 dark:text-neutral-100"
		placeholder={"0812-3456-7890\nSiti 0857 1234 5678"} bind:value={teks}></textarea>
	<div class="mt-1 flex flex-wrap items-center justify-between gap-2">
		<p class="text-xs text-neutral-600 dark:text-neutral-400">Satu nomor per baris atau pisahkan dengan koma. Nama di samping nomor boleh ikut.</p>
		<button type="button" class="inline-flex h-9 items-center rounded-lg px-3 text-sm font-semibold text-error hover:bg-error/10 dark:text-red-300 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50"
			disabled={sibuk || !teks.trim()} onclick={async () => (teks = await onhapus(teks))}>Hapus nomor ini</button>
	</div>
</div>
