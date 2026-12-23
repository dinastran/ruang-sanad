<script lang="ts">
	import { inertia, router } from "@inertiajs/svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import ImporKontak from "@components/broadcast/ImporKontak.svelte";
	import type { Flash, User } from "@lib/types";
	import { Toast } from "@lib/notifications/toast";
	import { pesanImpor, type KontakDaftar, type KontakHasil } from "@lib/broadcast";
	import { ArrowLeft, Contact, Upload } from "lucide-svelte";

	interface Props { user?: User; daftar: KontakDaftar[] | null }
	let props: Props = $props();
	let daftar = $derived(props.daftar ?? []);
	let impor = $state(false);
	let busy = $state(false);

	const btnUtama = "inline-flex h-9 items-center gap-1.5 rounded-lg bg-brand-700 px-3 text-sm font-semibold text-white hover:bg-brand-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400";

	function selesai(h: KontakHasil) {
		impor = false;
		Toast(pesanImpor(h), "success");
		router.reload({ only: ["daftar"] });
	}

	function hapus(d: KontakDaftar) {
		if (!confirm(`Hapus daftar "${d.nama}" beserta ${d.jumlah} kontaknya? Broadcast yang sudah dijadwalkan tidak terpengaruh.`)) return;
		busy = true;
		router.post(`/app/broadcast/kontak/${d.id}/hapus`, {}, {
			preserveScroll: true,
			onSuccess: (p: { props: Record<string, unknown> }) => {
				const flash = p.props.flash as Flash | undefined;
				if (flash?.error) Toast(flash.error, "error");
				else if (flash?.success) Toast(flash.success, "success");
			},
			onFinish: () => (busy = false),
		});
	}
</script>

<svelte:head><title>Daftar kontak broadcast · Ruang Sanad</title></svelte:head>
<AppLayout user={props.user}>
	<div class="mx-auto max-w-4xl space-y-4 p-4 sm:p-6">
		<a href="/app/broadcast" use:inertia class="inline-flex items-center gap-1 text-sm text-neutral-600 hover:underline dark:text-neutral-400"><ArrowLeft class="h-4 w-4" /> Broadcast</a>
		<header class="flex flex-wrap items-start justify-between gap-3">
			<div>
				<h1 class="flex items-center gap-2 text-xl font-bold text-neutral-900 dark:text-white"><Contact class="h-5 w-5" /> Daftar kontak</h1>
				<p class="mt-1 text-sm text-neutral-600 dark:text-neutral-400">Kontak dari file Excel atau CSV untuk penerima broadcast. Tidak masuk ke data lead.</p>
			</div>
			{#if !impor}<button type="button" class={btnUtama} onclick={() => (impor = true)}><Upload class="h-4 w-4" /> Import kontak</button>{/if}
		</header>

		{#if impor}<ImporKontak {daftar} onselesai={selesai} ontutup={() => (impor = false)} />{/if}

		<section class="overflow-hidden rounded-xl border border-neutral-200 bg-white dark:border-white/10 dark:bg-neutral-900">
			{#if !daftar.length}
				<p class="p-6 text-center text-sm text-neutral-600 dark:text-neutral-400">Belum ada daftar. Import file kontak pertama kamu.</p>
			{:else}
				<ul class="divide-y divide-neutral-100 dark:divide-white/5">
					{#each daftar as d (d.id)}
						<li class="flex items-center justify-between gap-3 px-3 py-2.5 hover:bg-neutral-50 dark:hover:bg-white/[0.03]">
							<div class="min-w-0">
								<a href={`/app/broadcast/kontak/${d.id}`} use:inertia class="break-words font-semibold text-neutral-900 hover:underline dark:text-white">{d.nama}</a>
								<div class="text-xs text-neutral-600 dark:text-neutral-400">{d.jumlah} kontak · diperbarui {d.updated_at} WIB{d.pembuat ? ` · oleh ${d.pembuat}` : ""}</div>
							</div>
							<button type="button" class="shrink-0 px-2 py-1 text-xs text-error hover:underline" aria-label={`Hapus daftar ${d.nama}`} disabled={busy} onclick={() => hapus(d)}>Hapus</button>
						</li>
					{/each}
				</ul>
			{/if}
		</section>
	</div>
</AppLayout>
