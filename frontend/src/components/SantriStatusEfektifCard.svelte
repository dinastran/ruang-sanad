<script lang="ts">
	import { router } from "@inertiajs/svelte";
	import StatusBadge from "@components/StatusBadge.svelte";
	import { CalendarClock, Pencil } from "lucide-svelte";

	interface StatusEfektif {
		status: string;
		tanggal_efektif: string;
		diinput_pada: string;
		diinput_oleh: string;
		batas_mundur: string;
		bisa_dikoreksi: boolean;
	}

	interface Props {
		santriId: number;
		info: StatusEfektif;
	}

	let { santriId, info }: Props = $props();

	const labelStatus: Record<string, string> = { cuti: "Cuti", nonaktif: "Nonaktif" };

	function hariIni(): string {
		const d = new Date();
		return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
	}

	function formatTanggal(iso: string): string {
		if (!iso) return "-";
		const [y, m, d] = iso.slice(0, 10).split("-").map(Number);
		return new Date(y, m - 1, d).toLocaleDateString("id-ID", { day: "numeric", month: "long", year: "numeric" });
	}

	function formatInput(waktu: string): string {
		if (!waktu) return "-";
		return `${formatTanggal(waktu)}, ${waktu.slice(11, 16)} WIB`;
	}

	let editing = $state(false);
	// svelte-ignore state_referenced_locally
	let tanggal = $state(info.tanggal_efektif);
	let loading = $state(false);
	let valid = $derived(!!tanggal && tanggal <= hariIni() && (!info.batas_mundur || tanggal >= info.batas_mundur) && tanggal !== info.tanggal_efektif);

	function mulaiEdit() {
		tanggal = info.tanggal_efektif || hariIni();
		editing = true;
	}

	function simpan(e: SubmitEvent) {
		e.preventDefault();
		if (!valid) return;
		loading = true;
		router.put(`/app/santri/${santriId}/tanggal-efektif`, { tanggal_efektif: tanggal }, {
			preserveScroll: true,
			onSuccess: () => { editing = false; },
			onFinish: () => { loading = false; },
		});
	}
</script>

<section class="rounded-2xl border border-neutral-200/80 bg-white p-6 dark:border-white/[0.06] dark:bg-neutral-925/50" aria-labelledby="status-efektif-title">
	<div class="flex items-start gap-3">
		<div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-warning/10 text-warning">
			<CalendarClock class="h-5 w-5" />
		</div>
		<div class="min-w-0 flex-1">
			<h2 id="status-efektif-title" class="flex flex-wrap items-center gap-2 text-base font-semibold text-neutral-900 dark:text-white">
				Status {labelStatus[info.status] ?? info.status} <StatusBadge status={info.status} />
			</h2>
			<p class="mt-1 text-sm text-neutral-600 dark:text-neutral-400">Tanggal efektif dipakai di Analisis Santri (kolom Tanggal off). Tanggal input disimpan sebagai jejak audit.</p>
		</div>
	</div>

	<dl class="mt-5 grid gap-4 sm:grid-cols-2">
		<div>
			<dt class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Tanggal efektif</dt>
			<dd class="mt-1 text-sm font-semibold text-neutral-900 dark:text-white">{formatTanggal(info.tanggal_efektif)}</dd>
		</div>
		<div>
			<dt class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Diinput</dt>
			<dd class="mt-1 text-sm text-neutral-700 dark:text-neutral-300">
				{info.diinput_pada ? formatInput(info.diinput_pada) : "Tidak tercatat"}{#if info.diinput_oleh} · {info.diinput_oleh}{/if}
			</dd>
		</div>
	</dl>

	{#if info.bisa_dikoreksi}
		{#if editing}
			<form onsubmit={simpan} class="mt-5 flex flex-col gap-3 border-t border-neutral-100 pt-4 sm:flex-row sm:items-end dark:border-neutral-800">
				<label class="block flex-1">
					<span class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Koreksi tanggal efektif</span>
					<input type="date" bind:value={tanggal} min={info.batas_mundur || undefined} max={hariIni()} required class="mt-1 w-full rounded-xl border border-neutral-300 bg-neutral-100/80 px-3 py-2.5 text-sm text-neutral-900 outline-none focus:border-gold-500 focus:ring-2 focus:ring-gold-500/35 dark:border-neutral-700/80 dark:bg-neutral-800/50 dark:text-white" />
					<span class="mt-1 block text-xs text-neutral-500 dark:text-neutral-400">Paling jauh 60 hari sebelum tanggal input{#if info.batas_mundur} ({formatTanggal(info.batas_mundur)}){/if}. Absensi dan tagihan tidak diubah otomatis.</span>
				</label>
				<div class="flex gap-2 sm:pb-6">
					<button type="button" onclick={() => (editing = false)} disabled={loading} class="rounded-xl border border-neutral-300 px-4 py-2.5 text-sm font-medium text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700/80 dark:text-neutral-300 dark:hover:bg-neutral-800">Batal</button>
					<button type="submit" disabled={!valid || loading} class="rounded-xl bg-brand-700 px-4 py-2.5 text-sm font-semibold text-white hover:bg-brand-800 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400">{loading ? "Menyimpan..." : "Simpan"}</button>
				</div>
			</form>
		{:else}
			<button type="button" onclick={mulaiEdit} class="mt-5 inline-flex items-center gap-1.5 rounded-lg text-sm font-semibold text-brand-700 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 dark:text-brand-300">
				<Pencil class="h-4 w-4" /> Koreksi tanggal efektif
			</button>
		{/if}
	{:else if info.status === "cuti"}
		<p class="mt-5 border-t border-neutral-100 pt-4 text-xs text-neutral-500 dark:border-neutral-800 dark:text-neutral-400">Tanggal efektif cuti mengikuti tanggal mulai cuti. Ubah lewat tombol Ubah Status di Data Santri atau Detail Kelas.</p>
	{/if}
</section>
