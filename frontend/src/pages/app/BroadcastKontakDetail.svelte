<script lang="ts">
	import { inertia, router } from "@inertiajs/svelte";
	import { untrack } from "svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import ImporKontak from "@components/broadcast/ImporKontak.svelte";
	import type { Flash, User } from "@lib/types";
	import { Toast } from "@lib/notifications/toast";
	import { pesanImpor, type Kontak, type KontakDaftar, type KontakHasil } from "@lib/broadcast";
	import { ArrowLeft, Search, Trash2, Upload } from "lucide-svelte";

	interface Props { user?: User; daftar: KontakDaftar; kontak: Kontak[] | null; total: number; cari: string; halaman: number }
	let props: Props = $props();
	let kontak = $derived(props.kontak ?? []);
	let totalHalaman = $derived(Math.max(1, Math.ceil(props.total / 50)));
	let cari = $state(untrack(() => props.cari));
	let impor = $state(false);
	let busy = $state(false);

	const btn = "inline-flex h-9 items-center gap-1.5 rounded-lg px-3 text-sm font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50";
	const btnUtama = `${btn} bg-brand-700 text-white hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400`;
	const btnBiasa = `${btn} border border-neutral-200 bg-white text-neutral-700 hover:bg-neutral-50 dark:border-white/10 dark:bg-neutral-900 dark:text-neutral-200 dark:hover:bg-white/[0.06]`;
	const alamat = $derived(`/app/broadcast/kontak/${props.daftar.id}`);

	function buka(kata: string, halaman = 1) {
		const p = new URLSearchParams();
		if (kata.trim()) p.set("cari", kata.trim());
		if (halaman > 1) p.set("halaman", String(halaman));
		router.get(p.size ? `${alamat}?${p}` : alamat, {}, { preserveScroll: true, preserveState: true });
	}

	function post(url: string, data: Record<string, unknown> = {}) {
		busy = true;
		router.post(url, data as never, {
			preserveScroll: true,
			preserveState: true,
			onSuccess: (p: { props: Record<string, unknown> }) => {
				const flash = p.props.flash as Flash | undefined;
				if (flash?.error) Toast(flash.error, "error");
				else if (flash?.success) Toast(flash.success, "success");
			},
			onFinish: () => (busy = false),
		});
	}

	function selesai(h: KontakHasil) {
		impor = false;
		Toast(pesanImpor(h), "success");
		router.reload();
	}

	function hapusDaftar() {
		if (confirm(`Hapus daftar "${props.daftar.nama}" beserta ${props.daftar.jumlah} kontaknya? Broadcast yang sudah dijadwalkan tidak terpengaruh.`)) post(`${alamat}/hapus`);
	}

	function hapusKontak(k: Kontak) {
		if (confirm(`Hapus ${k.nama || k.phone} dari daftar ini?`)) post(`${alamat}/hapus-kontak`, { kontak_id: k.id });
	}
</script>

<svelte:head><title>{props.daftar.nama} · Daftar kontak · Ruang Sanad</title></svelte:head>
<AppLayout user={props.user}>
	<div class="mx-auto max-w-4xl space-y-4 p-4 sm:p-6">
		<a href="/app/broadcast/kontak" use:inertia class="inline-flex items-center gap-1 text-sm text-neutral-600 hover:underline dark:text-neutral-400"><ArrowLeft class="h-4 w-4" /> Semua daftar kontak</a>
		<header class="flex flex-wrap items-start justify-between gap-3">
			<div class="min-w-0">
				<h1 class="break-words text-xl font-bold text-neutral-900 dark:text-white">{props.daftar.nama}</h1>
				<p class="mt-1 text-sm text-neutral-600 dark:text-neutral-400">{props.daftar.jumlah} kontak · diperbarui {props.daftar.updated_at} WIB{props.daftar.pembuat ? ` · oleh ${props.daftar.pembuat}` : ""}</p>
			</div>
			<div class="flex flex-wrap gap-2">
				{#if !impor}<button type="button" class={btnUtama} onclick={() => (impor = true)}><Upload class="h-4 w-4" /> Tambah dari file</button>{/if}
				<button type="button" class="{btn} text-error hover:bg-error/10" disabled={busy} onclick={hapusDaftar}><Trash2 class="h-4 w-4" /> Hapus daftar</button>
			</div>
		</header>

		{#if impor}<ImporKontak daftar={[]} tujuanTetap={props.daftar} onselesai={selesai} ontutup={() => (impor = false)} />{/if}

		<section class="space-y-3 rounded-xl border border-neutral-200 bg-white p-4 dark:border-white/10 dark:bg-neutral-900">
			<form class="flex gap-2" onsubmit={(e) => { e.preventDefault(); buka(cari); }}>
				<input type="search" aria-label="Cari nama atau nomor" placeholder="Cari nama atau nomor" class="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/30 dark:border-white/10 dark:bg-neutral-950 dark:text-neutral-100" bind:value={cari} />
				<button type="submit" class={btnBiasa}><Search class="h-4 w-4" /> Cari</button>
			</form>
			<ul class="divide-y divide-neutral-100 text-sm dark:divide-white/5">
				{#each kontak as k (k.id)}
					<li class="flex items-center justify-between gap-3 py-2">
						<div class="min-w-0">
							<div class="break-words font-medium text-neutral-900 dark:text-white">{k.nama || "(tanpa nama)"}</div>
							<div class="text-xs text-neutral-600 dark:text-neutral-400">{k.phone}{k.program ? ` · ${k.program}` : ""}</div>
						</div>
						<button type="button" class="shrink-0 px-2 py-1 text-xs text-error hover:underline" aria-label={`Hapus ${k.nama || k.phone}`} disabled={busy} onclick={() => hapusKontak(k)}>Hapus</button>
					</li>
				{:else}
					<li class="py-4 text-center text-neutral-600 dark:text-neutral-400">{props.cari ? "Tidak ada kontak yang cocok." : "Daftar ini kosong."}</li>
				{/each}
			</ul>
			{#if totalHalaman > 1}
				<div class="flex items-center justify-end gap-2 text-sm">
					<button type="button" class={btnBiasa} disabled={props.halaman <= 1} onclick={() => buka(props.cari, props.halaman - 1)}>Sebelumnya</button>
					<span>{props.halaman} / {totalHalaman}</span>
					<button type="button" class={btnBiasa} disabled={props.halaman >= totalHalaman} onclick={() => buka(props.cari, props.halaman + 1)}>Berikutnya</button>
				</div>
			{/if}
		</section>
	</div>
</AppLayout>
