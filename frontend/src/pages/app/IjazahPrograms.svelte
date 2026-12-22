<script lang="ts">
	import { inertia } from "@inertiajs/svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import type { Flash, User } from "@lib/types";
	import { Check, ChevronRight, TriangleAlert } from "lucide-svelte";

	interface Batch { id: number; nama: string; mulai: string; lulus: number; perlu_dicek: number; disetujui: number; guru_siap: boolean }
	interface Program { id: number; nama: string; batch: Batch[] }
	interface Props { user?: User; programs: Program[]; flash?: Flash }
	let props: Props = $props();
	let programs = $derived(props.programs ?? []);

	const fmtMulai = (t: string) => {
		const d = new Date(t + "T00:00:00");
		return !t || Number.isNaN(d.getTime()) ? "" : d.toLocaleDateString("id-ID", { day: "numeric", month: "short", year: "numeric" });
	};
	const panel = "rounded-xl border border-neutral-200/80 bg-white dark:border-white/[0.07] dark:bg-neutral-925/60";
</script>

<svelte:head><title>Ijazah Program · Ruang Sanad</title></svelte:head>
<AppLayout user={props.user}>
	<div class="mx-auto max-w-4xl space-y-4 px-4 py-6 sm:px-6 lg:py-8">
		<header class="pb-1">
			<h1 class="text-[28px] font-semibold leading-tight tracking-[-0.02em] text-neutral-950 dark:text-white">Ijazah Program</h1>
			<p class="mt-1 max-w-2xl text-sm text-neutral-500 dark:text-neutral-400">Pilih batch untuk mengisi data guru, memeriksa data peserta yang lulus, dan mengunduh ijazahnya.</p>
		</header>

		{#if props.flash?.error}<div role="alert" class="rounded-lg border border-error/20 bg-error/10 px-4 py-3 text-sm font-medium text-red-700 dark:text-red-300">{props.flash.error}</div>{/if}

		{#each programs as p (p.id)}
			<section class={panel + " overflow-hidden"} aria-labelledby={`program-${p.id}`}>
				<h2 id={`program-${p.id}`} class="px-4 pb-3 pt-4 text-base font-semibold text-neutral-950 sm:px-5 dark:text-white">{p.nama}</h2>
				{#if p.batch.length}
					<ul class="divide-y divide-neutral-100 border-t border-neutral-100 dark:divide-white/[0.05] dark:border-white/[0.05]">
						{#each p.batch as b (b.id)}
							<li>
								<a href={`/app/ijazah-program/${p.id}?batch=${b.id}`} use:inertia class="flex items-center gap-3 px-4 py-3 transition-colors hover:bg-neutral-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-gold-500 sm:px-5 dark:hover:bg-white/[0.03]">
									<span class="min-w-0 flex-1">
										<span class="block text-sm font-medium text-neutral-900 dark:text-white">{b.nama}</span>
										<span class="mt-0.5 block text-xs tabular-nums text-neutral-500 dark:text-neutral-400">{b.mulai ? `Mulai ${fmtMulai(b.mulai)} · ` : ""}{b.lulus} lulus · {b.disetujui} disetujui</span>
									</span>
									<span class="flex shrink-0 flex-col items-end gap-1 text-[11px] font-medium sm:flex-row sm:items-center sm:gap-1.5">
										{#if b.perlu_dicek}<span class="rounded-full bg-sky-500/10 px-2 py-0.5 tabular-nums text-sky-800 dark:text-sky-300">{b.perlu_dicek} perlu dicek</span>{/if}
										{#if b.guru_siap}
											<span class="inline-flex items-center gap-1 rounded-full bg-emerald-500/10 px-2 py-0.5 text-emerald-800 dark:text-emerald-300"><Check size={12} /> Guru lengkap</span>
										{:else if b.lulus}
											<span class="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-amber-800 dark:text-amber-300"><TriangleAlert size={12} /> Isi data guru</span>
										{/if}
									</span>
									<ChevronRight size={16} class="shrink-0 text-neutral-400" aria-hidden="true" />
								</a>
							</li>
						{/each}
					</ul>
				{:else}
					<p class="border-t border-neutral-100 px-4 py-5 text-sm text-neutral-500 sm:px-5 dark:border-white/[0.05]">Belum ada batch di program ini.</p>
				{/if}
			</section>
		{:else}
			<p class={panel + " px-4 py-8 text-center text-sm text-neutral-500"}>Belum ada program pendek.</p>
		{/each}
	</div>
</AppLayout>
