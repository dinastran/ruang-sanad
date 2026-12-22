<script lang="ts">
	import { inertia } from "@inertiajs/svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import type { Flash, User } from "@lib/types";
	import ProgramIjazah, { type Ijazah } from "@components/program/ProgramIjazah.svelte";
	import IjazahGuru, { type GuruBatchIjazah } from "@components/program/IjazahGuru.svelte";
	import { ArrowLeft } from "lucide-svelte";

	interface Batch { id: number; nama: string; mulai: string; lulus: number; perlu_dicek: number; disetujui: number; guru_siap: boolean }
	interface Halaman {
		id: number;
		nama: string;
		batches: Batch[];
		batch_id: number;
		batch_nama: string;
		peserta: { order_id: number; order_no: string; nama: string; ijazah: Ijazah | null }[];
		guru: GuruBatchIjazah;
	}
	interface Props { user?: User; program: Halaman; flash?: Flash }
	let props: Props = $props();
	let program = $derived(props.program);
	let base = $derived(`/app/ijazah-program/${program.id}`);
	let disetujui = $derived(program.peserta.filter((p) => p.ijazah?.status === "disetujui").length);
</script>

<svelte:head><title>Ijazah {program.nama} · Ruang Sanad</title></svelte:head>
<AppLayout user={props.user}>
	<div class="mx-auto max-w-5xl space-y-4 px-4 py-6 sm:px-6 lg:py-8">
		<header class="pb-1">
			<a href="/app/ijazah-program" use:inertia class="inline-flex items-center gap-1 text-xs font-medium text-neutral-500 hover:text-neutral-800 dark:text-neutral-400 dark:hover:text-white"><ArrowLeft size={13} /> Ijazah Program</a>
			<h1 class="mt-1 text-[28px] font-semibold leading-tight tracking-[-0.02em] text-neutral-950 dark:text-white">{program.nama}</h1>
		</header>

		{#if props.flash?.success}<div role="status" class="rounded-lg border border-success/20 bg-success/10 px-4 py-3 text-sm font-medium text-emerald-800 dark:text-emerald-300">{props.flash.success}</div>{/if}
		{#if props.flash?.error}<div role="alert" class="rounded-lg border border-error/20 bg-error/10 px-4 py-3 text-sm font-medium text-red-700 dark:text-red-300">{props.flash.error}</div>{/if}

		{#if program.batches.length > 1}
			<nav class="flex gap-2 overflow-x-auto pb-1" aria-label="Batch">
				{#each program.batches as b (b.id)}
					{@const aktif = b.id === program.batch_id}
					<a href={`${base}?batch=${b.id}`} use:inertia={{ preserveScroll: true }} aria-current={aktif ? "page" : undefined}
						class="flex min-w-[8.5rem] shrink-0 flex-col rounded-lg border px-3 py-2 transition-colors {aktif ? 'border-brand-600 bg-brand-700 text-white dark:border-gold-500 dark:bg-gold-500 dark:text-neutral-950' : 'border-neutral-200 bg-white text-neutral-800 hover:bg-neutral-50 dark:border-white/10 dark:bg-transparent dark:text-neutral-200 dark:hover:bg-white/[0.04]'}">
						<span class="text-sm font-semibold">{b.nama}</span>
						<span class="text-xs tabular-nums {aktif ? 'opacity-85' : 'text-neutral-500'}">{b.lulus} lulus · {b.perlu_dicek} perlu dicek</span>
					</a>
				{/each}
			</nav>
		{/if}

		<IjazahGuru {base} batchID={program.batch_id} batchNama={program.batch_nama} guru={program.guru} lulusDisetujui={disetujui} />
		<ProgramIjazah {base} cetakSaja guru={program.guru} programNama={program.nama} batchNama={program.batch_nama} batchID={program.batch_id} peserta={program.peserta} canEdit />
	</div>
</AppLayout>
