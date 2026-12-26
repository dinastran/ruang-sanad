<script lang="ts">
	import { tick } from "svelte";
	import { JENIS_LABEL, cocokKandidat, type Kandidat } from "@lib/broadcast";
	import TempelNomor from "./TempelNomor.svelte";
	import { Undo2, X } from "lucide-svelte";

	interface Props {
		penerima: Kandidat[];
		/** Removed by hand; jenis is empty when the number is not in the filter's result. */
		dihapus: Kandidat[];
		sibuk: boolean;
		onhapus: (phone: string) => void;
		onkembalikan: (phone: string) => void;
		ontempel: (teks: string) => Promise<string>;
	}
	let { penerima, dihapus, sibuk, onhapus, onkembalikan, ontempel }: Props = $props();

	const PER_HALAMAN = 50;
	let cari = $state("");
	let diminta = $state(1);
	let hasil = $derived(penerima.filter((k) => cocokKandidat(k, cari)));
	let jumlahHalaman = $derived(Math.max(1, Math.ceil(hasil.length / PER_HALAMAN)));
	let halaman = $derived(Math.min(diminta, jumlahHalaman));
	let tampil = $derived(hasil.slice((halaman - 1) * PER_HALAMAN, halaman * PER_HALAMAN));

	const tombol = "inline-flex h-9 shrink-0 items-center gap-1 rounded-lg px-2.5 text-xs font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50";
	const kotak = "divide-y divide-neutral-100 overflow-y-auto rounded-lg border border-neutral-200 bg-white dark:divide-white/5 dark:border-white/10 dark:bg-neutral-900";
	const judul = "text-xs font-semibold text-neutral-600 dark:text-neutral-400";

	async function hapus(e: MouseEvent, phone: string) {
		if (e.detail > 1) return; // the second click of a double click lands on the next person
		const li = (e.currentTarget as HTMLElement).closest("li");
		const sebelah = li?.nextElementSibling ?? li?.previousElementSibling;
		onhapus(phone);
		await tick();
		sebelah?.querySelector("button")?.focus({ preventScroll: true });
	}
</script>

{#snippet orang(k: Kandidat, ket: string)}
	<div class="min-w-0">
		<div class="truncate text-sm font-medium text-neutral-900 dark:text-neutral-100">{k.nama || k.phone}</div>
		<div class="truncate text-xs text-neutral-600 dark:text-neutral-400">{ket}</div>
	</div>
{/snippet}

<div class="space-y-4">
	{#if penerima.length}
		<div class="space-y-2">
			<input type="search" class="h-10 w-full rounded-lg border border-neutral-200 bg-white px-3 text-sm text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/30 dark:border-white/10 dark:bg-neutral-950 dark:text-neutral-100"
				aria-label="Cari nama atau nomor penerima" placeholder="Cari nama atau nomor" bind:value={cari} oninput={() => (diminta = 1)} />
			{#if tampil.length}
				<ul class="{kotak} max-h-96" aria-label="Daftar penerima">
					{#each tampil as k (k.phone)}
						<li class="flex items-center justify-between gap-3 py-1.5 pl-3 pr-1.5">
							{@render orang(k, [k.phone, JENIS_LABEL[k.jenis] ?? k.jenis, k.program].filter(Boolean).join(" · "))}
							<button type="button" class="{tombol} text-error hover:bg-error/10 dark:text-red-300" aria-label="Hapus {k.nama || k.phone} dari daftar penerima" onclick={(e) => hapus(e, k.phone)}><X class="h-3.5 w-3.5" /> Hapus</button>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="text-sm text-neutral-600 dark:text-neutral-400">Tidak ada penerima yang cocok dengan "{cari.trim()}".</p>
			{/if}
			{#if jumlahHalaman > 1}
				<div class="flex items-center justify-end gap-2 text-xs text-neutral-700 dark:text-neutral-300">
					<button type="button" class="{tombol} hover:bg-neutral-100 dark:hover:bg-white/[0.06]" disabled={halaman <= 1} onclick={() => (diminta = halaman - 1)}>Sebelumnya</button>
					<span class="tabular-nums">{halaman} / {jumlahHalaman}</span>
					<button type="button" class="{tombol} hover:bg-neutral-100 dark:hover:bg-white/[0.06]" disabled={halaman >= jumlahHalaman} onclick={() => (diminta = halaman + 1)}>Berikutnya</button>
				</div>
			{/if}
		</div>
	{/if}

	<TempelNomor {sibuk} onhapus={ontempel} />

	{#if dihapus.length}
		<div class="space-y-1">
			<h3 class={judul}>Dihapus manual ({dihapus.length}), hanya untuk broadcast ini</h3>
			<ul class="{kotak} max-h-60" aria-label="Nomor yang dihapus manual">
				{#each dihapus as k (k.phone)}
					<li class="flex items-center justify-between gap-3 py-1.5 pl-3 pr-1.5">
						{@render orang(k, [k.nama && k.phone, k.jenis ? JENIS_LABEL[k.jenis] : "Tidak ada di hasil filter ini"].filter(Boolean).join(" · "))}
						<button type="button" class="{tombol} text-neutral-700 hover:bg-neutral-100 dark:text-neutral-200 dark:hover:bg-white/[0.06]" disabled={sibuk} aria-label="Kembalikan {k.nama || k.phone} ke daftar penerima" onclick={() => onkembalikan(k.phone)}><Undo2 class="h-3.5 w-3.5" /> Kembalikan</button>
					</li>
				{/each}
			</ul>
		</div>
	{/if}
</div>
