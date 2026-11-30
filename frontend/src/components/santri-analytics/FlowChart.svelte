<script lang="ts">
	// Arus santri: registrations rise above the baseline, santri who went off
	// hang below it (cuti / nonaktif / tidak lanjut), one column per day or month.
	interface Point { key: string; masuk: number; cuti: number; nonaktif: number; tidak_lanjut: number }
	interface Props { points?: Point[]; bucket?: string; onselect?: (key: string) => void }
	let { points = [], bucket = "day", onselect }: Props = $props();

	const half = 104; // px per side
	let maxUp = $derived(Math.max(1, ...points.map((p) => p.masuk)));
	let maxDown = $derived(Math.max(1, ...points.map((p) => p.cuti + p.nonaktif + p.tidak_lanjut)));
	let scale = $derived(Math.max(maxUp, maxDown));
	let hasData = $derived(points.some((p) => p.masuk + p.cuti + p.nonaktif + p.tidak_lanjut > 0));
	let labelEvery = $derived(Math.max(1, Math.ceil(points.length / (bucket === "day" ? 10 : 12))));
	let active = $state<string | null>(null);
	let activePoint = $derived(points.find((p) => p.key === active) ?? null);

	const dayFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", timeZone: "UTC" });
	const monthFmt = new Intl.DateTimeFormat("id-ID", { month: "short", year: "2-digit", timeZone: "UTC" });
	const longDay = new Intl.DateTimeFormat("id-ID", { weekday: "short", day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });
	const longMonth = new Intl.DateTimeFormat("id-ID", { month: "long", year: "numeric", timeZone: "UTC" });
	function short(key: string) {
		const d = new Date(key.length === 7 ? `${key}-01T00:00:00Z` : `${key}T00:00:00Z`);
		return Number.isNaN(d.getTime()) ? key : (key.length === 7 ? monthFmt : dayFmt).format(d);
	}
	function long(key: string) {
		const d = new Date(key.length === 7 ? `${key}-01T00:00:00Z` : `${key}T00:00:00Z`);
		return Number.isNaN(d.getTime()) ? key : (key.length === 7 ? longMonth : longDay).format(d);
	}
	const h = (n: number) => (n > 0 ? Math.max(2, (n / scale) * half) : 0);
	const fmt = (n: number) => n.toLocaleString("id-ID");
</script>

{#if !hasData}
	<div class="flex h-[248px] flex-col items-center justify-center gap-1 rounded-lg border border-dashed border-neutral-200 text-center dark:border-white/[0.08]">
		<p class="text-sm font-medium text-neutral-700 dark:text-neutral-300">Tidak ada santri masuk atau off pada periode ini</p>
		<p class="text-xs text-neutral-500">Coba periode yang lebih panjang.</p>
	</div>
{:else}
	<div class="relative">
		<!-- Readout: the hovered/focused column, else nothing (summary sits in the hero). -->
		<div class="mb-3 flex min-h-5 flex-wrap items-center gap-x-4 gap-y-1 text-xs tabular-nums" aria-live="polite">
			{#if activePoint}
				<span class="font-semibold text-neutral-900 dark:text-white">{long(activePoint.key)}</span>
				<span class="text-brand-700 dark:text-brand-300">+{fmt(activePoint.masuk)} daftar</span>
				<span class="text-amber-700 dark:text-amber-400">{fmt(activePoint.cuti)} cuti</span>
				<span class="text-rose-700 dark:text-rose-400">{fmt(activePoint.nonaktif)} nonaktif</span>
				<span class="text-neutral-600 dark:text-neutral-400">{fmt(activePoint.tidak_lanjut)} tidak lanjut</span>
			{:else}
				<span class="text-neutral-500">Arahkan ke kolom untuk rincian{onselect ? " · klik untuk fokus ke tanggal itu" : ""}.</span>
			{/if}
		</div>
		<div class="overflow-x-auto pb-1">
			<div class="flex items-stretch gap-[3px]" style={`min-width:${Math.max(points.length * 14, 280)}px`} role="list" aria-label="Arus santri per periode">
				{#each points as p, i (p.key)}
					{@const off = p.cuti + p.nonaktif + p.tidak_lanjut}
					<button type="button" role="listitem"
						class="group relative flex min-w-[10px] flex-1 flex-col items-stretch rounded-[3px] outline-none focus-visible:ring-2 focus-visible:ring-brand-500"
						aria-label={`${long(p.key)}: ${p.masuk} daftar, ${p.cuti} cuti, ${p.nonaktif} nonaktif, ${p.tidak_lanjut} tidak lanjut`}
						onmouseenter={() => (active = p.key)} onmouseleave={() => (active = null)}
						onfocus={() => (active = p.key)} onblur={() => (active = null)}
						onclick={() => onselect?.(p.key)}>
						<span class="pointer-events-none absolute inset-0 rounded-[3px] bg-neutral-900/[0.04] opacity-0 transition-opacity duration-150 group-hover:opacity-100 group-focus-visible:opacity-100 dark:bg-white/[0.05]"></span>
						<span class="flex flex-col justify-end" style={`height:${half}px`}>
							<span class="mx-auto w-full max-w-[22px] rounded-t-[3px] bg-brand-500 transition-[filter] duration-150 group-hover:brightness-110" style={`height:${h(p.masuk)}px`}></span>
						</span>
						<span class="h-px w-full bg-neutral-300 dark:bg-white/15"></span>
						<span class="flex flex-col justify-start" style={`height:${half}px`}>
							{#if off}
								<span class="mx-auto flex w-full max-w-[22px] flex-col overflow-hidden rounded-b-[3px]" style={`height:${h(off)}px`}>
									<span class="bg-rose-500" style={`flex:${p.nonaktif}`}></span>
									<span class="bg-neutral-500" style={`flex:${p.tidak_lanjut}`}></span>
									<span class="bg-amber-400" style={`flex:${p.cuti}`}></span>
								</span>
							{/if}
						</span>
						<span class="mt-1.5 h-4 text-center text-[10px] leading-4 text-neutral-500 tabular-nums">{i % labelEvery === 0 ? short(p.key) : ""}</span>
					</button>
				{/each}
			</div>
		</div>
		<div class="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-neutral-600 dark:text-neutral-400">
			<span class="inline-flex items-center gap-1.5"><i class="h-2.5 w-2.5 rounded-sm bg-brand-500"></i>Daftar baru (atas)</span>
			<span class="inline-flex items-center gap-1.5"><i class="h-2.5 w-2.5 rounded-sm bg-rose-500"></i>Nonaktif</span>
			<span class="inline-flex items-center gap-1.5"><i class="h-2.5 w-2.5 rounded-sm bg-neutral-500"></i>Tidak lanjut</span>
			<span class="inline-flex items-center gap-1.5"><i class="h-2.5 w-2.5 rounded-sm bg-amber-400"></i>Cuti (bawah)</span>
		</div>
	</div>
{/if}
