<script lang="ts">
	import { CalendarDays, CalendarRange } from "lucide-svelte";

	// Server-side presets (services/santri_analytics_period.go).
	interface Props {
		periode: string;
		bulan?: string;
		from?: string;
		to?: string;
		onchange: (params: Record<string, string>) => void;
	}
	let { periode, bulan = "", from = "", to = "", onchange }: Props = $props();

	const presets = [
		{ key: "today", label: "Hari ini" },
		{ key: "yesterday", label: "Kemarin" },
		{ key: "7d", label: "7 hari" },
		{ key: "14d", label: "14 hari" },
		{ key: "30d", label: "30 hari" },
		{ key: "this_month", label: "Bulan ini" },
		{ key: "all", label: "Semua" },
	];

	let open = $state<"" | "month" | "custom">("");
	let pickMonth = $state("");
	let customFrom = $state("");
	let customTo = $state("");
	let validation = $state("");

	function toggle(kind: "month" | "custom") {
		validation = "";
		if (open === kind) { open = ""; return; }
		open = kind;
		if (kind === "month") pickMonth = bulan || (from ? from.slice(0, 7) : "");
		else { customFrom = from; customTo = to; }
	}
	function applyMonth(e: SubmitEvent) {
		e.preventDefault();
		if (!/^\d{4}-\d{2}$/.test(pickMonth)) { validation = "Pilih bulan terlebih dahulu."; return; }
		open = "";
		onchange({ periode: "month", bulan: pickMonth });
	}
	function applyCustom(e: SubmitEvent) {
		e.preventDefault();
		if (!customFrom || !customTo) { validation = "Isi tanggal mulai dan akhir."; return; }
		if (customFrom > customTo) { validation = "Tanggal mulai harus sebelum atau sama dengan tanggal akhir."; return; }
		open = "";
		onchange({ periode: "custom", date_from: customFrom, date_to: customTo });
	}

	const seg = "relative inline-flex min-h-8 items-center gap-1.5 rounded-md px-3 text-sm font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500";
	const segIdle = " text-neutral-600 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white";
	const segOn = " bg-white text-neutral-900 shadow-[0_0_0_1px_rgba(15,23,42,.08),0_1px_2px_rgba(15,23,42,.08)] dark:bg-neutral-800 dark:text-white dark:shadow-[0_0_0_1px_rgba(255,255,255,.08)]";
	const field = "mt-1 block h-9 rounded-md border border-neutral-300 bg-neutral-50 px-2 text-sm text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/35 dark:border-white/10 dark:bg-neutral-950 dark:text-white";
	const apply = "h-9 rounded-md bg-brand-700 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 px-3 text-sm font-semibold text-white transition-colors hover:bg-brand-800 active:scale-[0.97] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 focus-visible:ring-offset-2 dark:focus-visible:ring-offset-neutral-950";
</script>

<div class="flex flex-col items-stretch gap-2 lg:items-end">
	<div role="group" aria-label="Periode" class="flex flex-wrap gap-0.5 rounded-lg bg-neutral-100 p-1 dark:bg-neutral-900">
		{#each presets as p}
			<button type="button" aria-pressed={periode === p.key} onclick={() => { open = ""; onchange({ periode: p.key }); }}
				class={seg + (periode === p.key && !open ? segOn : segIdle)}>{p.label}</button>
		{/each}
		<button type="button" aria-expanded={open === "month"} aria-pressed={periode === "month"} onclick={() => toggle("month")}
			class={seg + (periode === "month" || open === "month" ? segOn : segIdle)}><CalendarDays size={14} /> Pilih bulan</button>
		<button type="button" aria-expanded={open === "custom"} aria-pressed={periode === "custom"} onclick={() => toggle("custom")}
			class={seg + (periode === "custom" || open === "custom" ? segOn : segIdle)}><CalendarRange size={14} /> Rentang</button>
	</div>
	{#if open === "month"}
		<form class="flex flex-wrap items-end gap-2" onsubmit={applyMonth}>
			<label class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Bulan
				<input type="month" bind:value={pickMonth} class={field} />
			</label>
			<button type="submit" class={apply}>Terapkan</button>
		</form>
	{:else if open === "custom"}
		<form class="flex flex-wrap items-end gap-2" onsubmit={applyCustom}>
			<label class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Dari
				<input type="date" bind:value={customFrom} class={field} />
			</label>
			<label class="text-xs font-medium text-neutral-500 dark:text-neutral-400">Sampai
				<input type="date" bind:value={customTo} class={field} />
			</label>
			<button type="submit" class={apply}>Terapkan</button>
		</form>
	{/if}
	{#if validation}<p role="alert" class="text-sm text-red-600 dark:text-red-400">{validation}</p>{/if}
</div>
