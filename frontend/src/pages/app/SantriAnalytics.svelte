<script lang="ts">
	import { inertia, router } from "@inertiajs/svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import BarChart from "@components/charts/BarChart.svelte";
	import DonutChart from "@components/charts/DonutChart.svelte";
	import PeriodPicker from "@components/santri-analytics/PeriodPicker.svelte";
	import FlowChart from "@components/santri-analytics/FlowChart.svelte";
	import type { User } from "@lib/types";
	import { ArrowRight, ChevronLeft, ChevronRight, RotateCcw, UserMinus, X, Info } from "lucide-svelte";

	interface MasterItem { id: number; kode: string; keterangan?: string; nama?: string }
	interface AnalyticsFilters {
		date_from: string; date_to: string; angkatan_pendaftaran: string; angkatan_kelas: string; level: string; tipe: string;
		segment_age_bucket: string; segment_gender: string; segment_domisili: string; segment_status: string;
		segment_registration_month: string; page: number; limit: number;
		periode: string; bulan: string; off_status: string; off_bulan: string; off_page: number;
	}
	interface Point { label: string; value: string; total: number }
	interface Cohort { angkatan: string; aktif: number; cuti: number; nonaktif: number; tidak_lanjut: number; lainnya: number; total: number }
	interface Row {
		id: number; id_mahasantri: string; nama: string; usia: number; jenis_kelamin: string; domisili: string;
		tanggal_daftar: string; angkatan: string; angkatan_kelas: string; level: string; tipe: string; status: string;
	}
	interface FlowPoint { key: string; masuk: number; cuti: number; nonaktif: number; tidak_lanjut: number }
	interface FlowSummary { masuk: number; cuti: number; nonaktif: number; tidak_lanjut: number }
	interface OffRow {
		id: number; id_mahasantri: string; nama: string; status: string; alasan: string; tanggal_off: string; tanggal_daftar: string;
		cuti_mulai: string; cuti_selesai: string; level: string; tipe: string; angkatan: string; kelas: string; guru: string;
	}
	interface Data {
		summary: { total: number; aktif: number; cuti: number; nonaktif: number; tidak_lanjut: number; active_rate: number; rata_rata_usia: number };
		age_distribution: Point[]; gender_distribution: Point[]; domisili_distribution: Point[];
		status_distribution: Point[]; status_by_angkatan: Cohort[]; level_distribution: Point[]; tipe_distribution: Point[];
		data_quality: { total: number; usia_kosong: number; domisili_kosong: number; tanggal_daftar_kosong: number; jenis_kelamin_kosong: number };
		rows: Row[]; row_total: number;
		period: { key: string; label: string; from: string; to: string; bucket: string; prev_from: string; prev_to: string };
		flow: FlowPoint[]; flow_summary: FlowSummary; flow_prev: FlowSummary | null;
		off: { counts: { total: number; cuti: number; nonaktif: number; tidak_lanjut: number; tanpa_tanggal: number }; months: Point[]; reasons: Point[]; rows: OffRow[]; row_total: number };
	}
	interface Props { user?: User; filters: AnalyticsFilters; analytics: Data; angkatan?: MasterItem[]; levels?: MasterItem[]; tipes?: string[]; error?: string }

	let { user, filters, analytics, angkatan = [], levels = [], tipes = [], error }: Props = $props();

	const emptySummary = { total: 0, aktif: 0, cuti: 0, nonaktif: 0, tidak_lanjut: 0, active_rate: 0, rata_rata_usia: 0 };
	const emptyFlow = { masuk: 0, cuti: 0, nonaktif: 0, tidak_lanjut: 0 };
	let summary = $derived(analytics?.summary ?? emptySummary);
	let period = $derived(analytics?.period ?? { key: filters?.periode || "30d", label: "", from: "", to: "", bucket: "day", prev_from: "", prev_to: "" });
	let flow = $derived(analytics?.flow_summary ?? emptyFlow);
	let prev = $derived(analytics?.flow_prev ?? null);
	let off = $derived(analytics?.off ?? { counts: { total: 0, cuti: 0, nonaktif: 0, tidak_lanjut: 0, tanpa_tanggal: 0 }, months: [], reasons: [], rows: [], row_total: 0 });
	let offTotalOut = $derived(flow.nonaktif + flow.tidak_lanjut);
	let net = $derived(flow.masuk - offTotalOut);

	let rowTotal = $derived(analytics?.row_total ?? 0);
	let page = $derived(filters?.page || 1);
	let limit = $derived(filters?.limit || 25);
	let totalPages = $derived(Math.max(1, Math.ceil(rowTotal / limit)));
	let startRow = $derived(rowTotal ? (page - 1) * limit + 1 : 0);
	let endRow = $derived(Math.min(page * limit, rowTotal));

	const offLimit = 20;
	let offPage = $derived(filters?.off_page || 1);
	let offPages = $derived(Math.max(1, Math.ceil(off.row_total / offLimit)));
	let offStart = $derived(off.row_total ? (offPage - 1) * offLimit + 1 : 0);
	let offEnd = $derived(Math.min(offPage * offLimit, off.row_total));

	// Status palette, used everywhere a status appears.
	const statusMeta: Record<string, { label: string; dot: string; badge: string }> = {
		aktif: { label: "Aktif", dot: "bg-brand-500", badge: "bg-brand-500/10 text-brand-800 dark:text-brand-300" },
		cuti: { label: "Cuti", dot: "bg-amber-400", badge: "bg-amber-400/15 text-amber-800 dark:text-amber-300" },
		nonaktif: { label: "Nonaktif", dot: "bg-rose-500", badge: "bg-rose-500/10 text-rose-700 dark:text-rose-300" },
		tidak_lanjut: { label: "Tidak lanjut", dot: "bg-neutral-500", badge: "bg-neutral-500/10 text-neutral-700 dark:text-neutral-300" },
	};
	const ageLabels: Record<string, string> = { le17: "Usia ≤17", "18-24": "Usia 18-24", "25-34": "Usia 25-34", "35-44": "Usia 35-44", "45-54": "Usia 45-54", "55plus": "Usia 55+" };
	const genderLabels: Record<string, string> = { P: "Perempuan", L: "Laki-laki", unknown: "Gender tidak diketahui" };
	const segmentKeys = ["segment_age", "segment_gender", "segment_domisili", "segment_status", "segment_month"];
	const periodKeys = ["periode", "bulan", "date_from", "date_to"];
	const offKeys = ["off_status", "off_bulan", "off_page"];

	let segmentChips = $derived([
		filters?.segment_age_bucket ? { key: "segment_age", label: ageLabels[filters.segment_age_bucket] || filters.segment_age_bucket } : null,
		filters?.segment_gender ? { key: "segment_gender", label: genderLabels[filters.segment_gender] || filters.segment_gender } : null,
		filters?.segment_domisili ? { key: "segment_domisili", label: `Domisili ${filters.segment_domisili}` } : null,
		filters?.segment_status ? { key: "segment_status", label: statusMeta[filters.segment_status]?.label || filters.segment_status } : null,
		filters?.segment_registration_month ? { key: "segment_month", label: `Daftar ${monthLabel(filters.segment_registration_month)}` } : null,
	].filter(Boolean) as { key: string; label: string }[]);
	let hasPopulationFilter = $derived(Boolean(filters?.angkatan_pendaftaran || filters?.angkatan_kelas || filters?.level || filters?.tipe));

	function params() { return new URLSearchParams(typeof window !== "undefined" ? window.location.search : ""); }
	function navigate(p: URLSearchParams, opts: { preserveScroll?: boolean } = {}) {
		const q = p.toString();
		router.get(`/app/analitik-santri${q ? `?${q}` : ""}`, {}, { preserveState: true, preserveScroll: opts.preserveScroll ?? true });
	}
	function setPeriod(next: Record<string, string>) {
		const p = params();
		[...periodKeys, "off_page", "page"].forEach((k) => p.delete(k));
		for (const [k, v] of Object.entries(next)) if (v) p.set(k, v);
		navigate(p);
	}
	function setPopulation(key: string, value: string) {
		const p = params();
		["page", "off_page"].forEach((k) => p.delete(k));
		if (value) p.set(key, value); else p.delete(key);
		navigate(p);
	}
	function resetPopulation() {
		const p = params();
		["angkatan_pendaftaran", "angkatan_kelas", "level", "tipe", "page", "off_page", ...segmentKeys].forEach((k) => p.delete(k));
		navigate(p);
	}
	function setOff(key: string, value: string) {
		const p = params();
		p.delete("off_page");
		if (value) p.set(key, value); else p.delete(key);
		navigate(p);
	}
	function clearOff() { const p = params(); offKeys.forEach((k) => p.delete(k)); navigate(p); }
	function offGoto(target: number) { if (target < 1 || target > offPages) return; const p = params(); p.set("off_page", String(target)); navigate(p); }
	function selectBucket(key: string) {
		if (key.length === 7) setPeriod({ periode: "month", bulan: key });
		else setPeriod({ periode: "custom", date_from: key, date_to: key });
	}
	function setSegment(key: string, value: string) { if (!value) return; const p = params(); p.delete("page"); p.set(key, value); navigate(p); }
	function clearSegment(key: string) { const p = params(); p.delete("page"); p.delete(key); navigate(p); }
	function clearSegments() { const p = params(); [...segmentKeys, "page"].forEach((x) => p.delete(x)); navigate(p); }
	function goToPage(target: number) { if (target < 1 || target > totalPages) return; const p = params(); p.set("page", String(target)); navigate(p); }
	function selectCohortStatus(cohort: string, status: string) {
		const p = params(); p.delete("page"); if (cohort !== "Tanpa Angkatan") p.set("angkatan_pendaftaran", cohort); p.set("segment_status", status); navigate(p);
	}

	const fmtDay = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" });
	function dayLabel(d: string) { const x = new Date(`${d}T00:00:00Z`); return d && !Number.isNaN(x.getTime()) ? fmtDay.format(x) : "-"; }
	function monthLabel(month: string) {
		const [year, raw] = month.split("-"), index = Number(raw) - 1;
		if (!year || index < 0 || index > 11) return month;
		return new Intl.DateTimeFormat("id-ID", { month: "long", year: "numeric" }).format(new Date(Number(year), index, 1));
	}
	let rangeLabel = $derived(period.key === "all" ? "Sejak data pertama" : period.from === period.to ? dayLabel(period.from) : `${dayLabel(period.from)} – ${dayLabel(period.to)}`);
	function fmt(n: number) { return (n ?? 0).toLocaleString("id-ID"); }
	function pct(value: number, total: number) { return total > 0 ? (value / total) * 100 : 0; }
	function delta(now: number, before: number | undefined) {
		if (before === undefined || prev === null) return null;
		const d = now - before;
		return { d, text: d === 0 ? "sama" : `${d > 0 ? "+" : "−"}${fmt(Math.abs(d))}` };
	}
	// Time between registration and going off, e.g. "7 bln".
	function tenure(daftar: string, offDate: string) {
		if (!daftar || !offDate) return "";
		const a = new Date(`${daftar}T00:00:00Z`), b = new Date(`${offDate}T00:00:00Z`);
		if (Number.isNaN(a.getTime()) || Number.isNaN(b.getTime()) || b < a) return "";
		const days = Math.round((b.getTime() - a.getTime()) / 86400000);
		if (days < 31) return `${days} hari`;
		const months = Math.round(days / 30.44);
		return months < 12 ? `${months} bln` : `${(months / 12).toFixed(months % 12 ? 1 : 0)} thn`;
	}
	function gender(value: string) { return genderLabels[value] || "Tidak diketahui"; }

	const panel = "rounded-xl border border-neutral-200/80 bg-white dark:border-white/[0.06] dark:bg-neutral-925/60";
	const select = "h-9 w-full rounded-md border border-neutral-200 bg-neutral-50 px-2.5 text-sm text-neutral-900 focus:border-brand-500 focus:outline-none focus:ring-2 focus:ring-brand-500/30 dark:border-white/10 dark:bg-neutral-950 dark:text-white";
	const pager = "inline-flex h-8 w-8 items-center justify-center rounded-md border border-neutral-200 text-neutral-600 transition-colors hover:bg-neutral-50 disabled:opacity-40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 dark:border-white/[0.08] dark:text-neutral-300 dark:hover:bg-white/[0.04]";
	const chip = "inline-flex min-h-8 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500";
	const chipIdle = " border-neutral-200 text-neutral-600 hover:border-neutral-300 hover:text-neutral-900 dark:border-white/[0.08] dark:text-neutral-400 dark:hover:text-white";
	const chipOn = " border-neutral-900 bg-neutral-900 text-white dark:border-white dark:bg-white dark:text-neutral-900";
</script>

{#snippet sectionHead(title: string, note: string)}
	<div class="mb-4">
		<h2 class="text-[15px] font-semibold tracking-tight text-neutral-900 dark:text-white">{title}</h2>
		<p class="mt-0.5 text-xs text-neutral-500 text-pretty">{note}</p>
	</div>
{/snippet}

{#snippet deltaBadge(now: number, before: number | undefined, goodWhenUp: boolean)}
	{@const d = delta(now, before)}
	{#if d}
		<span class={"text-xs font-medium tabular-nums " + (d.d === 0 ? "text-neutral-500" : (d.d > 0) === goodWhenUp ? "text-emerald-700 dark:text-emerald-400" : "text-rose-700 dark:text-rose-400")}
			title={`Periode sebelumnya: ${fmt(before ?? 0)}`}>{d.text} <span class="font-normal text-neutral-500">vs sebelumnya</span></span>
	{/if}
{/snippet}

<AppLayout {user} group="analitik-santri">
	<div class="mx-auto max-w-7xl space-y-6 px-4 py-6 sm:px-6 sm:py-8">
		<!-- Header + period -->
		<header class="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
			<div class="min-w-0">
				<nav class="mb-2 flex items-center gap-1.5 text-xs text-neutral-500" aria-label="Breadcrumb"><a href="/app" use:inertia class="hover:text-brand-600">Dashboard</a><span>/</span><span>Analisis Santri</span></nav>
				<h1 class="text-2xl font-semibold tracking-tight text-neutral-900 text-balance dark:text-white">Analisis Santri</h1>
				<p class="mt-1 text-sm text-neutral-600 dark:text-neutral-400"><span class="font-medium text-neutral-900 dark:text-white">{period.label || "Periode"}</span> · {rangeLabel}</p>
			</div>
			<PeriodPicker periode={period.key} bulan={filters?.bulan || ""} from={period.from} to={period.to} onchange={setPeriod} />
		</header>

		{#if error}<div role="alert" class="rounded-lg border border-red-500/20 bg-red-500/10 p-4 text-sm text-red-700 dark:text-red-400">{error}</div>{/if}

		<!-- Population filters: apply instantly -->
		<div class="flex flex-col gap-3 rounded-xl bg-neutral-100/70 p-3 sm:flex-row sm:items-end dark:bg-neutral-900/60">
			<div class="grid flex-1 grid-cols-2 gap-3 md:grid-cols-4">
				<label class="text-xs font-medium text-neutral-500">Angkatan daftar
					<select class={select + " mt-1"} value={filters.angkatan_pendaftaran || ""} onchange={(e) => setPopulation("angkatan_pendaftaran", e.currentTarget.value)}><option value="">Semua</option>{#each angkatan as item}<option value={item.kode}>{item.keterangan || item.kode}</option>{/each}</select>
				</label>
				<label class="text-xs font-medium text-neutral-500">Angkatan kelas
					<select class={select + " mt-1"} value={filters.angkatan_kelas || ""} onchange={(e) => setPopulation("angkatan_kelas", e.currentTarget.value)}><option value="">Semua</option>{#each angkatan as item}<option value={item.kode}>{item.keterangan || item.kode}</option>{/each}</select>
				</label>
				<label class="text-xs font-medium text-neutral-500">Level
					<select class={select + " mt-1"} value={filters.level || ""} onchange={(e) => setPopulation("level", e.currentTarget.value)}><option value="">Semua</option>{#each levels as item}<option value={item.kode}>{item.nama || item.kode}</option>{/each}</select>
				</label>
				<label class="text-xs font-medium text-neutral-500">Tipe kelas
					<select class={select + " mt-1"} value={filters.tipe || ""} onchange={(e) => setPopulation("tipe", e.currentTarget.value)}><option value="">Semua</option>{#each tipes as tipe}<option value={tipe}>{tipe}</option>{/each}</select>
				</label>
			</div>
			{#if hasPopulationFilter || segmentChips.length}
				<button type="button" onclick={resetPopulation} class="inline-flex h-9 items-center gap-1.5 self-start rounded-md px-3 text-sm font-medium text-neutral-600 hover:bg-white hover:text-neutral-900 sm:self-auto dark:text-neutral-300 dark:hover:bg-neutral-800"><RotateCcw size={14} /> Reset filter</button>
			{/if}
		</div>

		<!-- Hero: now vs this period -->
		<section class={panel + " grid overflow-hidden lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]"}>
			<div class="p-5 sm:p-6">
				<p class="text-xs font-medium uppercase tracking-[0.08em] text-neutral-500">Santri aktif saat ini</p>
				<p class="mt-2 flex items-baseline gap-2">
					<span class="text-[40px] font-semibold leading-none tracking-tight text-neutral-900 tabular-nums dark:text-white">{fmt(summary.aktif)}</span>
					<span class="text-sm text-neutral-500 tabular-nums">dari {fmt(summary.total)} · {summary.active_rate.toFixed(1)}%</span>
				</p>
				<div class="mt-5 flex h-2 overflow-hidden rounded-full bg-neutral-100 dark:bg-neutral-800" aria-hidden="true">
					{#each ["aktif", "cuti", "nonaktif", "tidak_lanjut"] as s}
						{@const v = summary[s as "aktif"]}
						{#if v}<span class={statusMeta[s].dot} style={`width:${pct(v, summary.total)}%`}></span>{/if}
					{/each}
				</div>
				<ul class="mt-3 grid grid-cols-2 gap-x-4 gap-y-1.5 text-sm">
					{#each ["aktif", "cuti", "nonaktif", "tidak_lanjut"] as s}
						<li>
							<button type="button" onclick={() => setSegment("segment_status", s)} class="flex w-full items-center gap-2 rounded text-left hover:text-brand-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 dark:hover:text-brand-300">
								<i class={"h-2 w-2 shrink-0 rounded-full " + statusMeta[s].dot}></i>
								<span class="text-neutral-600 dark:text-neutral-400">{statusMeta[s].label}</span>
								<span class="ml-auto font-medium text-neutral-900 tabular-nums dark:text-white">{fmt(summary[s as "aktif"])}</span>
							</button>
						</li>
					{/each}
				</ul>
			</div>
			<div class="grid border-t border-neutral-200/80 sm:grid-cols-3 lg:border-l lg:border-t-0 dark:border-white/[0.06]">
				<div class="border-b border-neutral-200/80 p-5 sm:border-b-0 sm:border-r sm:p-6 dark:border-white/[0.06]">
					<p class="text-xs font-medium text-neutral-500">Daftar baru</p>
					<p class="mt-2 text-[28px] font-semibold leading-none text-brand-700 tabular-nums dark:text-brand-300">{flow.masuk ? "+" : ""}{fmt(flow.masuk)}</p>
					<p class="mt-2">{@render deltaBadge(flow.masuk, prev?.masuk, true)}</p>
				</div>
				<div class="border-b border-neutral-200/80 p-5 sm:border-b-0 sm:border-r sm:p-6 dark:border-white/[0.06]">
					<p class="text-xs font-medium text-neutral-500" title="Nonaktif + tidak lanjut">Berhenti</p>
					<p class="mt-2 text-[28px] font-semibold leading-none text-rose-700 tabular-nums dark:text-rose-400">{offTotalOut ? "−" : ""}{fmt(offTotalOut)}</p>
					<p class="mt-2">{@render deltaBadge(offTotalOut, prev ? prev.nonaktif + prev.tidak_lanjut : undefined, false)}</p>
					<p class="mt-1 text-xs text-neutral-500 tabular-nums">nonaktif {fmt(flow.nonaktif)} · tidak lanjut {fmt(flow.tidak_lanjut)} · cuti {fmt(flow.cuti)}</p>
				</div>
				<div class="p-5 sm:p-6">
					<p class="text-xs font-medium text-neutral-500">Selisih bersih</p>
					<p class={"mt-2 text-[28px] font-semibold leading-none tabular-nums " + (net >= 0 ? "text-neutral-900 dark:text-white" : "text-rose-700 dark:text-rose-400")}>{net > 0 ? "+" : net < 0 ? "−" : ""}{fmt(Math.abs(net))}</p>
					<p class="mt-2 text-xs text-neutral-500">Daftar baru dikurangi berhenti. Cuti tidak dihitung.</p>
				</div>
			</div>
		</section>

		<!-- Flow chart -->
		<section class={panel + " p-5 sm:p-6"}>
			{@render sectionHead("Arus santri", `Per ${period.bucket === "month" ? "bulan" : "hari"} · daftar baru di atas garis, santri off di bawah garis (dihitung pada tanggal statusnya diubah).`)}
			<FlowChart points={analytics?.flow || []} bucket={period.bucket} onselect={selectBucket} />
		</section>

		<!-- Santri off -->
		<section id="santri-off" class={panel + " overflow-hidden"} aria-labelledby="judul-off">
			<div class="flex flex-col gap-4 border-b border-neutral-200/80 p-5 sm:p-6 dark:border-white/[0.06]">
				<div class="flex flex-wrap items-start justify-between gap-3">
					<div>
						<h2 id="judul-off" class="flex items-center gap-2 text-[15px] font-semibold tracking-tight text-neutral-900 dark:text-white"><UserMinus size={16} class="text-rose-600 dark:text-rose-400" /> Santri off</h2>
						<p class="mt-0.5 text-xs text-neutral-500">Santri yang saat ini cuti, nonaktif, atau tidak lanjut, beserta bulan statusnya berubah · {period.label || "periode"}.</p>
					</div>
					{#if filters.off_status || filters.off_bulan}
						<button type="button" onclick={clearOff} class="inline-flex items-center gap-1 text-xs font-medium text-brand-700 hover:underline dark:text-brand-300"><X size={13} /> Hapus filter off</button>
					{/if}
				</div>
				<div class="flex flex-wrap items-center gap-2">
					<div role="group" aria-label="Status off" class="flex flex-wrap gap-2">
						<button type="button" aria-pressed={!filters.off_status} onclick={() => setOff("off_status", "")} class={chip + (!filters.off_status ? chipOn : chipIdle)}>Semua <span class="tabular-nums opacity-70">{fmt(off.counts.total)}</span></button>
						{#each ["nonaktif", "tidak_lanjut", "cuti"] as s}
							<button type="button" aria-pressed={filters.off_status === s} onclick={() => setOff("off_status", s)} class={chip + (filters.off_status === s ? chipOn : chipIdle)}>
								<i class={"h-1.5 w-1.5 rounded-full " + statusMeta[s].dot}></i>{statusMeta[s].label} <span class="tabular-nums opacity-70">{fmt(off.counts[s as "cuti"])}</span>
							</button>
						{/each}
					</div>
					<label class="flex items-center gap-2 whitespace-nowrap text-xs font-medium text-neutral-500 sm:ml-auto">Bulan off
						<select class={select + " w-auto min-w-[11rem]"} value={filters.off_bulan || ""} onchange={(e) => setOff("off_bulan", e.currentTarget.value)}>
							<option value="">Semua bulan</option>
							{#each off.months as m}<option value={m.value}>{m.label} ({fmt(m.total)})</option>{/each}
						</select>
					</label>
				</div>
			</div>

			<div class="grid grid-cols-[minmax(0,1fr)] xl:grid-cols-[minmax(0,1fr)_15rem]">
				<div class="min-w-0">
					<!-- Phones: one card per santri, the off date stays visible. -->
					<ul class="divide-y divide-neutral-200/70 md:hidden dark:divide-white/[0.05]">
						{#each off.rows as r (r.id)}
							<li>
								<a href={`/app/santri/${r.id}`} use:inertia class="block px-5 py-4 transition-colors active:bg-neutral-50 dark:active:bg-white/[0.03]">
									<div class="flex items-start justify-between gap-3">
										<div class="min-w-0">
											<p class="truncate font-medium text-neutral-900 dark:text-white">{r.nama}</p>
											<p class="truncate text-xs text-neutral-500 tabular-nums">{r.id_mahasantri || "-"}{r.level ? ` · ${r.level}` : ""}</p>
										</div>
										<span class={"inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium " + statusMeta[r.status]?.badge}><i class={"h-1.5 w-1.5 rounded-full " + statusMeta[r.status]?.dot}></i>{statusMeta[r.status]?.label || r.status}</span>
									</div>
									<p class="mt-2 text-sm tabular-nums">
										<span class="font-medium text-neutral-900 dark:text-white">{r.tanggal_off ? dayLabel(r.tanggal_off) : "Tanggal tidak tercatat"}</span>
										{#if r.status === "cuti" && r.cuti_selesai}<span class="text-amber-700 dark:text-amber-400"> · cuti s.d. {dayLabel(r.cuti_selesai)}</span>
										{:else if tenure(r.tanggal_daftar, r.tanggal_off)}<span class="text-neutral-500"> · setelah {tenure(r.tanggal_daftar, r.tanggal_off)}</span>{/if}
									</p>
									{#if r.kelas || r.alasan}
										<p class="mt-1 line-clamp-2 text-xs text-neutral-500">{[r.alasan, r.guru || r.kelas].filter(Boolean).join(" · ")}</p>
									{/if}
								</a>
							</li>
						{:else}
							<li class="px-5 py-12 text-center">
								<p class="text-sm font-medium text-neutral-700 dark:text-neutral-300">Tidak ada santri off {filters.off_status || filters.off_bulan ? "dengan filter ini" : "pada periode ini"}</p>
								<p class="mt-1 text-xs text-neutral-500">Pilih periode “Semua” untuk melihat seluruh santri off.</p>
							</li>
						{/each}
					</ul>
					<div class="relative hidden overflow-x-auto md:block">
						<table class="w-full min-w-[760px] text-sm">
							<thead>
								<tr class="text-left text-xs font-medium text-neutral-500">
									<th class="px-5 py-3 font-medium">Santri</th>
									<th class="px-3 py-3 font-medium">Status</th>
									<th class="px-3 py-3 font-medium">Tanggal off</th>
									<th class="px-3 py-3 font-medium">Kelas terakhir</th>
									<th class="px-3 py-3 font-medium">Alasan</th>
									<th class="px-5 py-3"><span class="sr-only">Aksi</span></th>
								</tr>
							</thead>
							<tbody class="divide-y divide-neutral-200/70 dark:divide-white/[0.05]">
								{#each off.rows as r (r.id)}
									<tr class="align-top transition-colors hover:bg-neutral-50/70 dark:hover:bg-white/[0.02]">
										<td class="px-5 py-3">
											<p class="font-medium text-neutral-900 dark:text-white">{r.nama}</p>
											<p class="whitespace-nowrap text-xs text-neutral-500 tabular-nums">{r.id_mahasantri || "-"}{r.level ? ` · ${r.level}` : ""}{r.tipe ? ` · ${r.tipe}` : ""}</p>
										</td>
										<td class="px-3 py-3"><span class={"inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium " + statusMeta[r.status]?.badge}><i class={"h-1.5 w-1.5 rounded-full " + statusMeta[r.status]?.dot}></i>{statusMeta[r.status]?.label || r.status}</span></td>
										<td class="whitespace-nowrap px-3 py-3 tabular-nums">
											{#if r.tanggal_off}
												<p class="font-medium text-neutral-900 dark:text-white">{dayLabel(r.tanggal_off)}</p>
												{#if r.status === "cuti" && r.cuti_selesai}
													<p class="text-xs text-amber-700 dark:text-amber-400">cuti s.d. {dayLabel(r.cuti_selesai)}</p>
												{:else if tenure(r.tanggal_daftar, r.tanggal_off)}
													<p class="text-xs text-neutral-500">setelah {tenure(r.tanggal_daftar, r.tanggal_off)} belajar</p>
												{/if}
											{:else}
												<p class="text-neutral-500" title="Status diubah sebelum riwayat status dicatat">Tidak tercatat</p>
											{/if}
										</td>
										<td class="max-w-[13rem] px-3 py-3">
											<p class="truncate text-neutral-700 dark:text-neutral-300" title={r.kelas}>{r.kelas || "-"}</p>
											{#if r.guru}<p class="truncate text-xs text-neutral-500">{r.guru}</p>{/if}
										</td>
										<td class="max-w-[12rem] px-3 py-3 text-neutral-700 dark:text-neutral-300"><p class="line-clamp-2" title={r.alasan}>{r.alasan || "-"}</p></td>
										<td class="whitespace-nowrap px-5 py-3 text-right"><a href={`/app/santri/${r.id}`} use:inertia class="inline-flex items-center gap-1 rounded text-xs font-semibold text-brand-700 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 dark:text-brand-300">Detail <ArrowRight size={13} /></a></td>
									</tr>
								{/each}
								{#if !off.rows.length}
									<tr><td colspan="6" class="px-5 py-14 text-center">
										<p class="text-sm font-medium text-neutral-700 dark:text-neutral-300">Tidak ada santri off {filters.off_status || filters.off_bulan ? "dengan filter ini" : "pada periode ini"}</p>
										<p class="mt-1 text-xs text-neutral-500">Pilih periode “Semua” untuk melihat seluruh santri off.</p>
									</td></tr>
								{/if}
							</tbody>
						</table>
					</div>
					<div class="flex flex-wrap items-center justify-between gap-3 border-t border-neutral-200/80 px-5 py-3 dark:border-white/[0.06]">
						<p class="text-xs text-neutral-500 tabular-nums">{off.row_total ? `${fmt(offStart)}–${fmt(offEnd)} dari ${fmt(off.row_total)}` : "0 santri"}</p>
						<div class="flex items-center gap-2">
							<button type="button" aria-label="Halaman sebelumnya" onclick={() => offGoto(offPage - 1)} disabled={offPage <= 1} class={pager}><ChevronLeft size={16} /></button>
							<span class="px-1 text-xs tabular-nums text-neutral-600 dark:text-neutral-400">{offPage} / {offPages}</span>
							<button type="button" aria-label="Halaman berikutnya" onclick={() => offGoto(offPage + 1)} disabled={offPage >= offPages} class={pager}><ChevronRight size={16} /></button>
						</div>
					</div>
				</div>

				<aside class="grid gap-6 border-t border-neutral-200/80 bg-neutral-50/60 p-5 sm:grid-cols-2 xl:block xl:space-y-6 xl:border-l xl:border-t-0 dark:border-white/[0.06] dark:bg-white/[0.015]">
					<div>
						<h3 class="text-xs font-semibold uppercase tracking-[0.08em] text-neutral-500">Per bulan off</h3>
						{#if off.months.length}
							{@const maxM = Math.max(1, ...off.months.map((m) => m.total))}
							<ul class="mt-3 space-y-1">
								{#each off.months as m}
									<li>
										<button type="button" onclick={() => setOff("off_bulan", filters.off_bulan === m.value ? "" : m.value)} aria-pressed={filters.off_bulan === m.value}
											class={"group grid w-full grid-cols-[1fr_auto] items-center gap-x-3 gap-y-1 rounded-md px-2 py-1.5 text-left text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 " + (filters.off_bulan === m.value ? "bg-white shadow-[0_0_0_1px_rgba(15,23,42,.08)] dark:bg-neutral-800" : "hover:bg-white/70 dark:hover:bg-white/[0.04]")}>
											<span class={"truncate " + (m.value === "tanpa" ? "text-neutral-500" : "text-neutral-700 dark:text-neutral-300")}>{m.label}</span>
											<span class="font-medium text-neutral-900 tabular-nums dark:text-white">{fmt(m.total)}</span>
											<span class="col-span-2 h-1 overflow-hidden rounded-full bg-neutral-200/70 dark:bg-neutral-800"><span class="block h-full rounded-full bg-rose-400/80" style={`width:${pct(m.total, maxM)}%`}></span></span>
										</button>
									</li>
								{/each}
							</ul>
						{:else}
							<p class="mt-3 text-xs text-neutral-500">Belum ada.</p>
						{/if}
					</div>
					<div>
						<h3 class="text-xs font-semibold uppercase tracking-[0.08em] text-neutral-500">Alasan teratas</h3>
						{#if off.reasons.length}
							<ul class="mt-3 space-y-2 text-sm">
								{#each off.reasons as r}
									<li class="flex items-start justify-between gap-3"><span class="text-neutral-700 dark:text-neutral-300">{r.label}</span><span class="font-medium text-neutral-900 tabular-nums dark:text-white">{fmt(r.total)}</span></li>
								{/each}
							</ul>
						{:else}
							<p class="mt-3 text-xs text-neutral-500">Belum ada.</p>
						{/if}
					</div>
					{#if off.counts.tanpa_tanggal > 0 || period.key !== "all"}
						<p class="flex gap-2 text-xs leading-relaxed text-neutral-500">
							<Info size={14} class="mt-0.5 shrink-0" />
							<span>Tanggal off = tanggal status diubah di dashboard.{" "}{#if off.counts.tanpa_tanggal > 0} {fmt(off.counts.tanpa_tanggal)} santri tanpa tanggal tercatat (diubah sebelum riwayat status ada).{:else if period.key !== "all"}Santri tanpa tanggal tercatat hanya muncul di periode “Semua”.{/if}</span>
						</p>
					{/if}
				</aside>
			</div>
		</section>

		<!-- Composition now -->
		<div class="pt-2">
			<h2 class="text-lg font-semibold tracking-tight text-neutral-900 dark:text-white">Komposisi saat ini</h2>
			<p class="mt-0.5 text-sm text-neutral-500">Tidak terpengaruh periode. Mengikuti filter angkatan, level, dan tipe. Klik kategori untuk melihat daftar santrinya di bawah.</p>
		</div>

		<div class="grid grid-cols-[minmax(0,1fr)] gap-6 lg:grid-cols-12">
			<section class={panel + " p-5 sm:p-6 lg:col-span-7"}>
				{@render sectionHead("Status per angkatan pendaftaran", "Klik segmen untuk memilih angkatan dan status.")}
				<div class="max-h-[340px] space-y-3.5 overflow-y-auto pr-1">
					{#each analytics?.status_by_angkatan || [] as cohort}
						<div>
							<div class="mb-1 flex justify-between text-sm"><span class="font-medium text-neutral-700 dark:text-neutral-300">{cohort.angkatan}</span><span class="text-neutral-500 tabular-nums">{fmt(cohort.total)}</span></div>
							<div class="flex h-2.5 overflow-hidden rounded-full bg-neutral-100 dark:bg-neutral-800">
								{#each ["aktif", "cuti", "nonaktif", "tidak_lanjut"] as s}
									{@const v = cohort[s as "aktif"]}
									{#if v}<button type="button" aria-label={`${cohort.angkatan} ${statusMeta[s].label} ${v}`} onclick={() => selectCohortStatus(cohort.angkatan, s)} style={`width:${pct(v, cohort.total)}%`} class={statusMeta[s].dot + " transition-[filter] hover:brightness-110"}></button>{/if}
								{/each}
								{#if cohort.lainnya}<span style={`width:${pct(cohort.lainnya, cohort.total)}%`} class="bg-violet-400"></span>{/if}
							</div>
						</div>
					{:else}
						<p class="text-sm text-neutral-500">Belum ada data.</p>
					{/each}
				</div>
				<div class="mt-4 flex flex-wrap gap-x-4 gap-y-1 text-xs text-neutral-600 dark:text-neutral-400">
					{#each ["aktif", "cuti", "nonaktif", "tidak_lanjut"] as s}<span class="inline-flex items-center gap-1.5"><i class={"h-2 w-2 rounded-full " + statusMeta[s].dot}></i>{statusMeta[s].label}</span>{/each}
				</div>
			</section>
			<section class={panel + " p-5 sm:p-6 lg:col-span-5"}>
				{@render sectionHead("Jenis kelamin", "Seluruh status.")}
				<DonutChart items={analytics?.gender_distribution || []} onselect={(value) => setSegment("segment_gender", value)} />
			</section>
			<section class={panel + " p-5 sm:p-6 lg:col-span-4"}>
				{@render sectionHead("Usia", "Hanya santri dengan usia terisi.")}
				<BarChart items={analytics?.age_distribution || []} onselect={(value) => setSegment("segment_age", value)} />
			</section>
			<section class={panel + " p-5 sm:p-6 lg:col-span-4"}>
				{@render sectionHead("Level", "Klik untuk memfilter level.")}
				<BarChart items={analytics?.level_distribution || []} onselect={(value) => setPopulation("level", value)} />
			</section>
			<section class={panel + " p-5 sm:p-6 lg:col-span-4"}>
				{@render sectionHead("Tipe kelas", "Klik untuk memfilter tipe.")}
				<BarChart items={analytics?.tipe_distribution || []} onselect={(value) => setPopulation("tipe", value)} />
			</section>
			<section class={panel + " p-5 sm:p-6 lg:col-span-12"}>
				{@render sectionHead("Domisili teratas", "Teks domisili apa adanya, tanpa normalisasi.")}
				<div class="max-w-3xl">
					<BarChart items={analytics?.domisili_distribution || []} onselect={(value) => setSegment("segment_domisili", value)} />
				</div>
			</section>
		</div>

		<!-- Data quality strip -->
		<div class="flex flex-wrap items-center gap-x-6 gap-y-2 rounded-xl border border-dashed border-neutral-300/80 px-5 py-3 text-sm dark:border-white/[0.1]">
			<span class="text-xs font-semibold uppercase tracking-[0.08em] text-neutral-500">Data kosong</span>
			{#each [
				{ label: "Usia", value: analytics?.data_quality?.usia_kosong || 0 },
				{ label: "Domisili", value: analytics?.data_quality?.domisili_kosong || 0 },
				{ label: "Tanggal daftar", value: analytics?.data_quality?.tanggal_daftar_kosong || 0 },
				{ label: "Gender", value: analytics?.data_quality?.jenis_kelamin_kosong || 0 },
			] as item}
				<span class="text-neutral-600 dark:text-neutral-400">{item.label} <span class={"font-semibold tabular-nums " + (item.value ? "text-amber-700 dark:text-amber-400" : "text-neutral-900 dark:text-white")}>{fmt(item.value)}</span></span>
			{/each}
		</div>

		<!-- Segment list -->
		<section class={panel + " overflow-hidden"}>
			<div class="flex flex-wrap items-end justify-between gap-3 p-5 sm:p-6">
				<div>
					<h2 class="text-[15px] font-semibold tracking-tight text-neutral-900 dark:text-white">Daftar santri</h2>
					<p class="mt-0.5 text-xs text-neutral-500 tabular-nums">{fmt(rowTotal)} santri sesuai filter{segmentChips.length ? " dan pilihan di atas" : ""}.</p>
				</div>
				{#if segmentChips.length}
					<div class="flex flex-wrap items-center gap-2">
						{#each segmentChips as c}<button type="button" onclick={() => clearSegment(c.key)} class="inline-flex min-h-8 items-center gap-1 rounded-full bg-brand-500/10 px-3 text-xs font-medium text-brand-800 hover:bg-brand-500/15 dark:text-brand-300">{c.label} <X size={12} /></button>{/each}
						<button type="button" onclick={clearSegments} class="text-xs font-medium text-neutral-500 hover:text-neutral-900 hover:underline dark:hover:text-white">Hapus semua</button>
					</div>
				{/if}
			</div>
			<div class="relative overflow-x-auto border-t border-neutral-200/80 dark:border-white/[0.06]">
				<table class="w-full min-w-[960px] text-sm">
					<thead><tr class="text-left text-xs text-neutral-500"><th class="px-5 py-3 font-medium">Santri</th><th class="px-3 py-3 font-medium">Usia</th><th class="px-3 py-3 font-medium">Gender</th><th class="px-3 py-3 font-medium">Domisili</th><th class="px-3 py-3 font-medium">Tgl daftar</th><th class="px-3 py-3 font-medium">Angkatan</th><th class="px-3 py-3 font-medium">Level</th><th class="px-3 py-3 font-medium">Tipe</th><th class="px-3 py-3 font-medium">Status</th><th class="px-5 py-3"><span class="sr-only">Aksi</span></th></tr></thead>
					<tbody class="divide-y divide-neutral-200/70 dark:divide-white/[0.05]">
						{#each analytics?.rows || [] as row (row.id)}
							<tr class="transition-colors hover:bg-neutral-50/70 dark:hover:bg-white/[0.02]">
								<td class="px-5 py-3"><p class="font-medium text-neutral-900 dark:text-white">{row.nama}</p><p class="text-xs text-neutral-500 tabular-nums">{row.id_mahasantri || "-"}</p></td>
								<td class="px-3 py-3 tabular-nums">{row.usia > 0 ? row.usia : "-"}</td>
								<td class="px-3 py-3">{gender(row.jenis_kelamin)}</td>
								<td class="max-w-[180px] truncate px-3 py-3" title={row.domisili}>{row.domisili || "-"}</td>
								<td class="px-3 py-3 tabular-nums">{row.tanggal_daftar ? dayLabel(row.tanggal_daftar) : "-"}</td>
								<td class="px-3 py-3">{row.angkatan || "-"}</td>
								<td class="px-3 py-3">{row.level || "-"}</td>
								<td class="px-3 py-3">{row.tipe || "-"}</td>
								<td class="px-3 py-3"><span class={"inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-medium " + (statusMeta[row.status]?.badge || "bg-neutral-100 dark:bg-neutral-800")}>{statusMeta[row.status]?.label || row.status || "-"}</span></td>
								<td class="px-5 py-3 text-right"><a href={`/app/santri/${row.id}`} use:inertia class="inline-flex items-center gap-1 text-xs font-semibold text-brand-700 hover:underline dark:text-brand-300">Detail <ArrowRight size={13} /></a></td>
							</tr>
						{/each}
						{#if !(analytics?.rows || []).length}<tr><td colspan="10" class="px-5 py-12 text-center text-sm text-neutral-500">Tidak ada santri pada pilihan ini.</td></tr>{/if}
					</tbody>
				</table>
			</div>
			<div class="flex flex-wrap items-center justify-between gap-3 border-t border-neutral-200/80 px-5 py-3 dark:border-white/[0.06]">
				<p class="text-xs text-neutral-500 tabular-nums">{rowTotal ? `${fmt(startRow)}–${fmt(endRow)} dari ${fmt(rowTotal)}` : "0 santri"}</p>
				<div class="flex items-center gap-2">
					<button type="button" aria-label="Halaman sebelumnya" onclick={() => goToPage(page - 1)} disabled={page <= 1} class={pager}><ChevronLeft size={16} /></button>
					<span class="px-1 text-xs tabular-nums text-neutral-600 dark:text-neutral-400">{page} / {totalPages}</span>
					<button type="button" aria-label="Halaman berikutnya" onclick={() => goToPage(page + 1)} disabled={page >= totalPages} class={pager}><ChevronRight size={16} /></button>
				</div>
			</div>
		</section>
	</div>
</AppLayout>
