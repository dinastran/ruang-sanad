<script lang="ts">
	import { onMount } from "svelte";
	import { MediaQuery } from "svelte/reactivity";
	import { inertia } from "@inertiajs/svelte";
	import { fade, fly } from "svelte/transition";
	import { X } from "lucide-svelte";
	import type { KelasPerGuruKelas } from "@lib/types";
	import { count } from "@components/overview/ui";

	// Layar lebar: kolom di samping tabel, tabel tetap bisa diklik.
	// Layar kecil: laci yang menutupi halaman.
	interface Props {
		id: string;
		judul: string;
		kelas: KelasPerGuruKelas[];
		/** Tampilkan nama guru di tiap kelas (daftar kelas nonaktif berisi banyak guru). */
		denganGuru?: boolean;
		kembali: string;
		onclose: () => void;
	}
	let { id, judul, kelas, denganGuru = false, kembali, onclose }: Props = $props();

	const lebar = new MediaQuery("min-width: 1280px");
	let panel = $state<HTMLElement>();
	let jumlahSantri = $derived(kelas.reduce((n, k) => n + k.santri.length, 0));
	let jumlahCuti = $derived(kelas.reduce((n, k) => n + k.santri.filter((s) => s.status === "cuti").length, 0));

	function keterangan(k: KelasPerGuruKelas): string {
		const jk = k.jenis_kelamin === "L" ? "Ikhwan" : k.jenis_kelamin === "P" ? "Akhwat" : "";
		return [k.jadwal, k.angkatan && `Angkatan ${k.angkatan}`, jk, denganGuru && (k.guru_nama || "Belum ada guru")].filter(Boolean).join(" · ");
	}

	onMount(() => {
		if (!lebar.current) panel?.focus({ preventScroll: true });
	});

	$effect(() => {
		if (lebar.current) return;
		document.body.style.overflow = "hidden";
		return () => {
			document.body.style.overflow = "";
		};
	});

	function onKeydown(e: KeyboardEvent) {
		if (e.key === "Escape") {
			// Di kotak pencarian, Escape mengosongkan pencarian, bukan menutup panel.
			if (lebar.current && e.target instanceof HTMLInputElement) return;
			e.preventDefault();
			onclose();
			return;
		}
		// Laci menutupi halaman, jadi Tab berputar di dalamnya.
		if (e.key !== "Tab" || lebar.current || !panel) return;
		const fokus = panel.querySelectorAll<HTMLElement>("a[href], button");
		const awal = fokus[0];
		const akhir = fokus[fokus.length - 1];
		if (e.shiftKey && (document.activeElement === awal || document.activeElement === panel)) {
			e.preventDefault();
			akhir?.focus();
		} else if (!e.shiftKey && document.activeElement === akhir) {
			e.preventDefault();
			awal?.focus();
		}
	}
</script>

<svelte:window onkeydown={onKeydown} />

{#if !lebar.current}
	<button type="button" tabindex="-1" class="fixed inset-0 z-50 h-full w-full bg-neutral-950/50" aria-label="Tutup daftar" transition:fade={{ duration: 150 }} onclick={onclose}></button>
{/if}

<div
	bind:this={panel}
	{id}
	tabindex="-1"
	role={lebar.current ? "region" : "dialog"}
	aria-modal={lebar.current ? undefined : "true"}
	aria-labelledby="{id}-judul"
	in:fly={{ x: 24, duration: 220 }}
	class="fixed inset-y-0 right-0 z-50 flex w-full flex-col bg-white outline-none sm:w-[28rem] sm:border-l sm:border-neutral-200 sm:shadow-raised xl:sticky xl:inset-auto xl:top-20 xl:z-auto xl:max-h-[calc(100dvh-6rem)] xl:w-auto xl:self-start xl:rounded-2xl xl:border xl:shadow-soft dark:bg-neutral-900 dark:sm:border-white/[0.07] dark:xl:shadow-none"
>
	<div class="flex items-start justify-between gap-3 border-b border-neutral-200 py-4 pl-5 pr-3 dark:border-white/[0.07]">
		<div class="min-w-0 pt-1" aria-live="polite">
			<h2 id="{id}-judul" class="text-lg font-semibold leading-snug text-neutral-900 dark:text-white">{judul}</h2>
			<p class="mt-1 text-sm tabular-nums text-neutral-600 dark:text-neutral-300">
				{count(kelas.length)} kelas · {count(jumlahSantri)} mahasantri{jumlahCuti ? `, ${count(jumlahCuti)} di antaranya cuti` : ""}
			</p>
		</div>
		<button type="button" onclick={onclose} aria-label="Tutup daftar" class="grid h-11 w-11 shrink-0 place-items-center rounded-full text-neutral-500 hover:bg-neutral-100 hover:text-neutral-900 dark:text-neutral-400 dark:hover:bg-white/[0.06] dark:hover:text-white">
			<X size={20} />
		</button>
	</div>

	{#key judul}
		<ul class="min-h-0 flex-1 divide-y divide-neutral-200 overflow-y-auto overscroll-contain pb-[env(safe-area-inset-bottom)] dark:divide-white/[0.07]">
			{#each kelas as k (k.id)}
				<li class="px-5 py-4">
					<div class="flex items-baseline justify-between gap-3">
						<h3 class="min-w-0 font-semibold">
							<a href={`/app/kelas/${k.id}?return_to=${encodeURIComponent(kembali)}`} use:inertia class="text-brand-700 hover:underline dark:text-brand-300">{k.judul || "Kelas"}</a>
						</h3>
						<span class="shrink-0 text-xs tabular-nums text-neutral-500 dark:text-neutral-400">{count(k.santri.length)} mahasantri</span>
					</div>
					<p class="mt-0.5 text-xs leading-relaxed text-neutral-500 dark:text-neutral-400">{keterangan(k)}</p>
					{#if k.santri.length}
						<ol class="mt-2.5 text-sm">
							{#each k.santri as s, i (s.id)}
								<li class="flex gap-2.5">
									<span class="w-5 shrink-0 py-2 text-right tabular-nums text-neutral-500 xl:py-1 dark:text-neutral-400" aria-hidden="true">{i + 1}</span>
									<a href={`/app/santri/${s.id}`} use:inertia class="min-w-0 break-words py-2 text-neutral-800 xl:py-1 hover:text-brand-700 hover:underline dark:text-neutral-200 dark:hover:text-brand-300">{s.nama}</a>
									{#if s.status === "cuti"}<span class="my-auto rounded-full bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:text-amber-400">Cuti</span>{/if}
								</li>
							{/each}
						</ol>
					{:else}
						<p class="mt-2.5 text-sm text-neutral-500 dark:text-neutral-400">Belum ada mahasantri.</p>
					{/if}
				</li>
			{/each}
		</ul>
	{/key}
</div>
