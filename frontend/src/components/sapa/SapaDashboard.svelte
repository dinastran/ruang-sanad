<script lang="ts">
	import { untrack } from "svelte";
	import { ArrowDownRight, ArrowUpRight, Minus, Lightbulb, TriangleAlert } from "lucide-svelte";

	interface KPI {
		kode: string;
		label: string;
		nilai: number | null;
		sebelumnya: number | null;
		satuan: string;
		naik_baik: boolean;
	}
	interface Harian {
		tanggal: string;
		terkirim: number;
		pesan_masuk: number;
		balasan_admin: number;
	}
	interface Dashboard {
		periode: { preset: string; label: string; dari: string; sampai: string; hari: number; sebelumnya_dari: string; sebelumnya_sampai: string };
		data_per: string;
		kpi: KPI[];
		rincian: { target: number; santri_tersapa: number; santri_membalas: number; gagal: number };
		harian: Harian[];
		prioritas: Record<string, number>;
		analisis: number;
		sentimen: Record<string, number>;
		masalah: { kategori: string; jumlah: number; tinggi: number }[];
		usulan: { teks: string; santri_id: number; santri_nama: string; tanggal: string }[];
		jumlah_usulan: number;
		tindak_lanjut_dibuka: number;
		kehadiran: { disapa: number | null; belum_disapa: number | null; santri_disapa: number; santri_belum: number };
		admin: { nama: string; balasan: number; tindak_lanjut: number }[];
		risiko: Record<string, number>;
		sekarang: { perlu_dibalas: number; tindak_lanjut_terbuka: number; santri_aktif: number; tersapa_siklus: number; perkiraan_siklus_hari: number };
	}
	interface Props {
		onBukaChat?: (santriID: number) => void;
		onBukaTab?: (tab: string) => void;
	}
	let { onBukaChat, onBukaTab }: Props = $props();

	// --- filter -----------------------------------------------------------------------
	const PRESET = [
		{ id: "hari_ini", label: "Hari ini" },
		{ id: "kemarin", label: "Kemarin" },
		{ id: "7", label: "7 hari" },
		{ id: "14", label: "14 hari" },
		{ id: "30", label: "30 hari" },
	] as const;
	const hariIni = new Date(Date.now() + 7 * 3600e3).toISOString().slice(0, 10); // WIB
	let preset = $state<string>("7");
	let bulan = $state(hariIni.slice(0, 7));
	let tanggal = $state(hariIni);
	let dari = $state(hariIni);
	let sampai = $state(hariIni);
	let data = $state<Dashboard | null>(null);
	let memuat = $state(false);
	let gagal = $state("");

	async function muat() {
		const q = new URLSearchParams({ preset });
		if (preset === "bulan") q.set("bulan", bulan);
		if (preset === "tanggal") q.set("tanggal", tanggal);
		if (preset === "rentang") {
			q.set("dari", dari);
			q.set("sampai", sampai);
		}
		memuat = true;
		gagal = "";
		try {
			const r = await fetch(`/app/sapa-mahasantri/dashboard?${q}`, { headers: { Accept: "application/json" } });
			const d = await r.json().catch(() => ({}));
			if (!r.ok) throw new Error(d.error ?? `HTTP ${r.status}`);
			data = d as Dashboard;
		} catch (e) {
			gagal = (e as Error).message;
		} finally {
			memuat = false;
		}
	}
	function pilih(p: string) {
		preset = p;
		muat();
	}
	$effect(() => {
		untrack(muat);
	});

	// --- formatting -------------------------------------------------------------------
	const nf = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 });
	function fmt(v: number | null, satuan: string) {
		if (v === null || v === undefined) return "–";
		if (satuan === "%") return `${nf.format(v)}%`;
		if (satuan === "menit") return v >= 120 ? `${nf.format(v / 60)} jam` : `${nf.format(v)} mnt`;
		return nf.format(v);
	}
	function delta(k: KPI): { teks: string; arah: "naik" | "turun" | "sama" | "kosong"; baik: boolean | null } {
		if (k.nilai === null || k.sebelumnya === null) return { teks: "belum ada pembanding", arah: "kosong", baik: null };
		const d = k.nilai - k.sebelumnya;
		if (Math.abs(d) < 0.05) return { teks: "sama dengan sebelumnya", arah: "sama", baik: null };
		const unit = k.satuan === "%" ? " poin" : k.satuan === "menit" ? " mnt" : "";
		const naik = d > 0;
		return { teks: `${naik ? "+" : "−"}${nf.format(Math.abs(d))}${unit}`, arah: naik ? "naik" : "turun", baik: naik === k.naik_baik };
	}
	function tglPendek(iso: string) {
		const [, m, d] = iso.split("-");
		return `${Number(d)}/${Number(m)}`;
	}
	let kpi = $derived(Object.fromEntries((data?.kpi ?? []).map((k) => [k.kode, k])) as Record<string, KPI>);
	let pendukung = $derived((data?.kpi ?? []).filter((k) => k.kode !== "terkirim" && k.kode !== "capaian"));

	// --- daily chart (columns: terkirim; lines: pesan masuk, balasan admin) -----------
	const SERI = [
		{ kode: "terkirim", label: "Sapaan terkirim", varName: "--sapa-s1", bentuk: "kolom" },
		{ kode: "pesan_masuk", label: "Pesan santri", varName: "--sapa-s2", bentuk: "garis" },
		{ kode: "balasan_admin", label: "Balasan Admin", varName: "--sapa-s3", bentuk: "garis" },
	] as const;
	let lebar = $state(640);
	const tinggi = 220;
	const pad = { kiri: 36, kanan: 12, atas: 12, bawah: 28 };
	let harian = $derived(data?.harian ?? []);
	function niceMax(v: number) {
		if (v <= 4) return 4;
		const p = Math.pow(10, Math.floor(Math.log10(v)));
		for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p;
		return 10 * p;
	}
	let yMax = $derived(niceMax(Math.max(1, ...harian.flatMap((h) => [h.terkirim, h.pesan_masuk, h.balasan_admin]))));
	let ticks = $derived([0, yMax / 4, yMax / 2, (3 * yMax) / 4, yMax]);
	let plotW = $derived(Math.max(10, lebar - pad.kiri - pad.kanan));
	let plotH = tinggi - pad.atas - pad.bawah;
	let band = $derived(harian.length ? plotW / harian.length : plotW);
	let barW = $derived(Math.min(24, Math.max(3, band * 0.55)));
	const y = (v: number) => pad.atas + plotH - (v / yMax) * plotH;
	const xMid = (i: number) => pad.kiri + band * i + band / 2;
	function kolom(i: number, v: number) {
		if (v <= 0) return "";
		const x = xMid(i) - barW / 2, top = y(v), base = y(0), r = Math.min(4, barW / 2, base - top);
		return `M${x},${base}V${top + r}Q${x},${top} ${x + r},${top}H${x + barW - r}Q${x + barW},${top} ${x + barW},${top + r}V${base}Z`;
	}
	function garis(kode: "pesan_masuk" | "balasan_admin") {
		return harian.map((h, i) => `${i ? "L" : "M"}${xMid(i)},${y(h[kode])}`).join("");
	}
	let labelTiap = $derived(Math.max(1, Math.ceil(harian.length / Math.max(1, Math.floor(plotW / 44)))));
	let hover = $state<number | null>(null);

	// --- small parts ----------------------------------------------------------------------
	const KATEGORI: Record<string, string> = { jadwal: "Jadwal", guru: "Guru", materi: "Materi", teknis_zoom: "Teknis/Zoom", pembayaran: "Pembayaran", kesibukan: "Kesibukan", lainnya: "Lainnya" };
	let masalahMax = $derived(Math.max(1, ...(data?.masalah ?? []).map((m) => m.jumlah)));
	let masalahAda = $derived((data?.masalah ?? []).filter((m) => m.jumlah > 0));
	const SENTIMEN = [
		{ kode: "perlu_perhatian", label: "Perlu perhatian", varName: "--sapa-neg" },
		{ kode: "netral", label: "Netral", varName: "--sapa-mid" },
		{ kode: "positif", label: "Positif", varName: "--sapa-pos" },
	] as const;
	let sentimenTotal = $derived(SENTIMEN.reduce((a, s) => a + (data?.sentimen[s.kode] ?? 0), 0));
	const RISIKO = [
		{ kode: "tinggi", label: "Tinggi" },
		{ kode: "sedang", label: "Sedang" },
		{ kode: "rendah", label: "Rendah" },
		{ kode: "tidak_diketahui", label: "Belum terbaca" },
	] as const;
	let risikoTotal = $derived(RISIKO.reduce((a, r) => a + (data?.risiko[r.kode] ?? 0), 0));
	const PRIORITAS: Record<string, string> = { santri_baru: "Santri baru", perhatian: "Perlu perhatian", momen: "Momen belajar", lama: "Lama tak disapa", manual: "Ditambah Admin" };

	const card = "rounded-xl border border-neutral-200/80 bg-white dark:border-white/[0.06] dark:bg-neutral-925/50";
	const meta = "text-[11px] font-medium uppercase tracking-wider text-neutral-500";
	const field = "min-h-10 rounded-lg border border-neutral-300 bg-neutral-50 px-2.5 py-1.5 text-xs sm:min-h-0 text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/35 dark:border-neutral-700/80 dark:bg-neutral-900/60 dark:text-white";
</script>

<div class="sapa-viz space-y-4">
	<!-- Filters: one row above everything -->
	<div class="flex flex-wrap items-center gap-2">
		<div class="flex flex-wrap gap-1 rounded-lg border border-neutral-200/80 p-0.5 dark:border-white/[0.08]" role="radiogroup" aria-label="Periode">
			{#each PRESET as p (p.id)}
				<button type="button" role="radio" aria-checked={preset === p.id} class="min-h-10 rounded-md px-2.5 py-1.5 text-xs sm:min-h-0 font-medium transition-colors {preset === p.id ? 'bg-brand-700 text-white dark:bg-gold-500 dark:text-neutral-950' : 'text-neutral-600 hover:bg-neutral-100 dark:text-neutral-400 dark:hover:bg-neutral-800'}" onclick={() => pilih(p.id)}>{p.label}</button>
			{/each}
		</div>
		<label class="flex items-center gap-1.5 text-xs text-neutral-600 dark:text-neutral-400 {preset === 'bulan' ? 'font-semibold text-neutral-900 dark:text-white' : ''}">Bulan
			<input type="month" class={field} max={hariIni.slice(0, 7)} bind:value={bulan} onchange={() => pilih("bulan")} />
		</label>
		<label class="flex items-center gap-1.5 text-xs text-neutral-600 dark:text-neutral-400 {preset === 'tanggal' ? 'font-semibold text-neutral-900 dark:text-white' : ''}">Tanggal
			<input type="date" class={field} max={hariIni} bind:value={tanggal} onchange={() => pilih("tanggal")} />
		</label>
		<div class="flex flex-wrap items-center gap-1.5 text-xs text-neutral-600 dark:text-neutral-400 {preset === 'rentang' ? 'font-semibold text-neutral-900 dark:text-white' : ''}">
			Rentang
			<input type="date" class="{field} min-w-0 flex-1 sm:flex-none" max={hariIni} bind:value={dari} aria-label="Dari tanggal" />
			<span>–</span>
			<input type="date" class="{field} min-w-0 flex-1 sm:flex-none" max={hariIni} bind:value={sampai} aria-label="Sampai tanggal" />
			<button type="button" class="min-h-10 rounded-lg border border-neutral-300 px-2.5 py-1.5 text-xs font-medium text-neutral-700 hover:bg-neutral-100 sm:min-h-0 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800" onclick={() => pilih("rentang")}>Terapkan</button>
		</div>
	</div>

	{#if gagal}
		<p class="rounded-xl border border-error/20 bg-error/10 px-4 py-3 text-sm text-error">{gagal}</p>
	{:else if !data}
		<p class="text-sm text-neutral-500">Memuat dashboard…</p>
	{:else}
		<p class="text-xs text-neutral-500 {memuat ? 'opacity-60' : ''}">
			<span class="font-medium text-neutral-700 dark:text-neutral-300">{data.periode.label}</span> · {data.periode.hari} hari · dibandingkan {tglPendek(data.periode.sebelumnya_dari)}–{tglPendek(data.periode.sebelumnya_sampai)} · data per {data.data_per} WIB
		</p>

		<!-- Hero + KPI row -->
		<div class="grid gap-4 lg:grid-cols-[1.3fr_2fr] {memuat ? 'opacity-60' : ''}">
			{#if kpi.terkirim}
				{@const dt = delta(kpi.terkirim)}
				{@const cap = kpi.capaian?.nilai ?? null}
				<section class="{card} p-5">
					<p class={meta}>Sapaan terkirim</p>
					<div class="mt-2 flex items-end gap-3">
						<p class="text-5xl font-semibold leading-none tracking-tight text-neutral-900 dark:text-white">{fmt(kpi.terkirim.nilai, "")}</p>
						<p class="pb-1 text-sm text-neutral-500">dari target {nf.format(data.rincian.target)}</p>
					</div>
					<!-- Meter: share of target -->
					<div class="mt-4 h-2 overflow-hidden rounded-full bg-neutral-200/80 dark:bg-neutral-800" role="meter" aria-valuemin="0" aria-valuemax="100" aria-valuenow={cap ?? 0} aria-label="Capaian target">
						<div class="h-full rounded-full" style="width: {Math.min(100, cap ?? 0)}%; background: var(--sapa-s1)"></div>
					</div>
					<div class="mt-2 flex flex-wrap items-center justify-between gap-2 text-xs">
						<span class="text-neutral-600 dark:text-neutral-400">Capaian {fmt(cap, "%")}{#if data.rincian.gagal} · {data.rincian.gagal} gagal{/if}</span>
						{@render deltaBadge(dt)}
					</div>
					<p class="mt-3 text-xs text-neutral-600 dark:text-neutral-400">{nf.format(data.rincian.santri_tersapa)} santri tersapa, {nf.format(data.rincian.santri_membalas)} membalas dalam 3 hari.</p>
				</section>
			{/if}
			<div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
				{#each pendukung as k (k.kode)}
					<section class="{card} flex flex-col justify-between p-4">
						<p class="text-xs font-medium text-neutral-600 dark:text-neutral-400">{k.label}</p>
						<p class="mt-2 text-2xl font-semibold tracking-tight text-neutral-900 dark:text-white">{fmt(k.nilai, k.satuan)}</p>
						<div class="mt-1">{@render deltaBadge(delta(k))}</div>
					</section>
				{/each}
			</div>
		</div>

		<!-- Now (snapshot, not period-bound) -->
		<div class="flex flex-wrap gap-2 text-xs">
			<button type="button" class="rounded-full border border-neutral-200/80 px-3 py-1.5 text-neutral-700 hover:bg-neutral-50 dark:border-white/[0.08] dark:text-neutral-300 dark:hover:bg-white/[0.03]" onclick={() => onBukaTab?.("kotak-masuk")}>
				<span class="font-semibold">{data.sekarang.perlu_dibalas}</span> perlu dibalas sekarang
			</button>
			<button type="button" class="inline-flex items-center gap-1 rounded-full border border-neutral-200/80 px-3 py-1.5 text-neutral-700 hover:bg-neutral-50 dark:border-white/[0.08] dark:text-neutral-300 dark:hover:bg-white/[0.03]" onclick={() => onBukaTab?.("temuan")}>
				{#if data.sekarang.tindak_lanjut_terbuka}<TriangleAlert class="h-3.5 w-3.5 text-error" />{/if}<span class="font-semibold">{data.sekarang.tindak_lanjut_terbuka}</span> tindak lanjut terbuka
			</button>
			<span class="rounded-full border border-neutral-200/80 px-3 py-1.5 text-neutral-600 dark:border-white/[0.08] dark:text-neutral-400">Putaran: {data.sekarang.tersapa_siklus}/{data.sekarang.santri_aktif} santri · ±{data.sekarang.perkiraan_siklus_hari} hari per putaran</span>
		</div>

		<!-- Daily chart -->
		<section class="{card} p-5">
			<div class="flex flex-wrap items-baseline justify-between gap-3">
				<div>
					<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Aktivitas harian</h3>
					<p class="text-xs text-neutral-500">Sapaan otomatis, pesan dari santri, dan balasan Admin per hari.</p>
				</div>
				<ul class="flex flex-wrap gap-3 text-xs text-neutral-600 dark:text-neutral-400">
					{#each SERI as s (s.kode)}
						<li class="flex items-center gap-1.5">
							{#if s.bentuk === "kolom"}<span class="h-2.5 w-2.5 rounded-sm" style="background: var({s.varName})"></span>{:else}<span class="h-0.5 w-3.5 rounded-full" style="background: var({s.varName})"></span>{/if}
							{s.label}
						</li>
					{/each}
				</ul>
			</div>
			{#if harian.length < 2}
				<p class="mt-6 rounded-lg bg-neutral-50 px-4 py-6 text-center text-sm text-neutral-500 dark:bg-white/[0.03]">Satu hari: lihat angka di atas. Pilih 7 hari atau lebih untuk melihat tren.</p>
			{:else}
				<div class="relative mt-4" bind:clientWidth={lebar}>
					<svg width={lebar} height={tinggi} role="img" aria-label="Grafik aktivitas harian {data.periode.label}" class="block overflow-visible">
						{#each ticks as t (t)}
							<line x1={pad.kiri} x2={lebar - pad.kanan} y1={y(t)} y2={y(t)} stroke="var(--sapa-grid)" stroke-width="1" />
							<text x={pad.kiri - 8} y={y(t)} dy="0.32em" text-anchor="end" class="tabular-nums" font-size="11" fill="var(--sapa-ink2)">{nf.format(t)}</text>
						{/each}
						<line x1={pad.kiri} x2={lebar - pad.kanan} y1={y(0)} y2={y(0)} stroke="var(--sapa-axis)" stroke-width="1" />
						{#each harian as h, i (h.tanggal)}
							{#if hover === i}<rect x={pad.kiri + band * i} y={pad.atas} width={band} height={plotH} fill="var(--sapa-hover)" />{/if}
							<path d={kolom(i, h.terkirim)} fill="var(--sapa-s1)" />
							{#if i % labelTiap === 0}
								<text x={xMid(i)} y={tinggi - 8} text-anchor="middle" font-size="11" fill="var(--sapa-ink2)">{tglPendek(h.tanggal)}</text>
							{/if}
						{/each}
						<path d={garis("pesan_masuk")} fill="none" stroke="var(--sapa-s2)" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
						<path d={garis("balasan_admin")} fill="none" stroke="var(--sapa-s3)" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
						{#if hover !== null}
							{@const h = harian[hover]}
							<circle cx={xMid(hover)} cy={y(h.pesan_masuk)} r="4" fill="var(--sapa-s2)" stroke="var(--sapa-surface)" stroke-width="2" />
							<circle cx={xMid(hover)} cy={y(h.balasan_admin)} r="4" fill="var(--sapa-s3)" stroke="var(--sapa-surface)" stroke-width="2" />
						{/if}
						<!-- Hit targets: the whole day band -->
						{#each harian as h, i (h.tanggal)}
							<rect role="presentation" x={pad.kiri + band * i} y={pad.atas} width={band} height={plotH} fill="transparent" onpointerenter={() => (hover = i)} onpointerdown={() => (hover = i)} onpointerleave={(e) => { if (e.pointerType === "mouse") hover = null; }} />
						{/each}
					</svg>
					{#if hover !== null}
						{@const h = harian[hover]}
						<div class="pointer-events-none absolute top-0 z-10 w-44 rounded-lg border border-neutral-200/80 bg-white p-2.5 text-xs shadow-[0_4px_12px_rgba(0,0,0,.08)] dark:border-white/[0.08] dark:bg-neutral-900" style="left: {Math.min(Math.max(0, xMid(hover) - 88), lebar - 176)}px">
							<p class="mb-1.5 font-semibold text-neutral-900 dark:text-white">{tglPendek(h.tanggal)}</p>
							{#each SERI as s (s.kode)}
								<p class="flex items-center justify-between gap-2 text-neutral-600 dark:text-neutral-400">
									<span class="flex items-center gap-1.5"><span class="h-2 w-2 rounded-full" style="background: var({s.varName})"></span>{s.label}</span>
									<span class="font-medium tabular-nums text-neutral-900 dark:text-white">{h[s.kode]}</span>
								</p>
							{/each}
						</div>
					{/if}
				</div>
				<details class="mt-3 text-xs">
					<summary class="cursor-pointer text-neutral-500 hover:text-neutral-700 dark:hover:text-neutral-300">Lihat sebagai tabel</summary>
					<div class="mt-2 max-h-64 overflow-auto">
						<table class="w-full text-left tabular-nums">
							<thead class="text-neutral-500"><tr><th class="py-1 font-medium">Tanggal</th>{#each SERI as s (s.kode)}<th class="py-1 text-right font-medium">{s.label}</th>{/each}</tr></thead>
							<tbody class="text-neutral-800 dark:text-neutral-200">
								{#each harian as h (h.tanggal)}
									<tr class="border-t border-neutral-200/70 dark:border-white/[0.06]"><td class="py-1">{h.tanggal}</td><td class="py-1 text-right">{h.terkirim}</td><td class="py-1 text-right">{h.pesan_masuk}</td><td class="py-1 text-right">{h.balasan_admin}</td></tr>
								{/each}
							</tbody>
						</table>
					</div>
				</details>
			{/if}
		</section>

		<div class="grid gap-4 lg:grid-cols-2">
			<!-- Problems: ranked bars, one hue -->
			<section class="{card} p-5">
				<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Masalah yang disampaikan santri</h3>
				<p class="text-xs text-neutral-500">Dari {data.analisis} analisis percakapan di periode ini. Dugaan AI.</p>
				{#if masalahAda.length === 0}
					<p class="mt-6 text-sm text-neutral-500">Belum ada masalah tercatat di periode ini.</p>
				{:else}
					<ul class="mt-4 space-y-2.5">
						{#each masalahAda as m (m.kategori)}
							<li class="grid grid-cols-[6.5rem_1fr_auto] items-center gap-3 text-xs">
								<span class="truncate text-neutral-700 dark:text-neutral-300">{KATEGORI[m.kategori] ?? m.kategori}</span>
								<span class="h-3 overflow-hidden rounded-r bg-transparent"><span class="block h-full rounded-r" style="width: {(m.jumlah / masalahMax) * 100}%; background: var(--sapa-s1)"></span></span>
								<span class="tabular-nums text-neutral-900 dark:text-white"><span class="font-semibold">{m.jumlah}</span>{#if m.tinggi}<span class="ml-1.5 inline-flex items-center gap-0.5 text-error"><TriangleAlert class="h-3 w-3" />{m.tinggi} tinggi</span>{/if}</span>
							</li>
						{/each}
					</ul>
				{/if}
			</section>

			<!-- Sentiment: diverging stacked bar (ordered scale) -->
			<section class="{card} p-5">
				<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Sentimen percakapan</h3>
				<p class="text-xs text-neutral-500">Dugaan AI per episode percakapan.</p>
				{#if sentimenTotal === 0}
					<p class="mt-6 text-sm text-neutral-500">Belum ada analisis di periode ini.</p>
				{:else}
					<div class="mt-5 flex h-8 gap-[2px] overflow-hidden rounded-md" role="img" aria-label="Sentimen: {SENTIMEN.map((s) => `${s.label} ${data?.sentimen[s.kode] ?? 0}`).join(', ')}">
						{#each SENTIMEN as s (s.kode)}
							{@const n = data.sentimen[s.kode] ?? 0}
							{#if n > 0}
								<div class="flex items-center justify-center text-xs font-semibold" style="flex: {n} 1 0; background: var({s.varName}); color: var({s.kode === 'netral' ? '--sapa-ink1' : '--sapa-on-fill'})">{n / sentimenTotal >= 0.12 ? `${Math.round((n / sentimenTotal) * 100)}%` : ""}</div>
							{/if}
						{/each}
					</div>
					<ul class="mt-3 flex flex-wrap gap-4 text-xs text-neutral-600 dark:text-neutral-400">
						{#each SENTIMEN as s (s.kode)}
							<li class="flex items-center gap-1.5"><span class="h-2.5 w-2.5 rounded-sm" style="background: var({s.varName})"></span>{s.label} <span class="tabular-nums font-medium text-neutral-900 dark:text-white">{data.sentimen[s.kode] ?? 0}</span></li>
						{/each}
					</ul>
				{/if}
			</section>

			<!-- Attendance: greeted vs not (two meters) -->
			<section class="{card} p-5">
				<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Kehadiran: disapa vs belum disapa</h3>
				<p class="text-xs text-neutral-500">Kehadiran (hadir + telat) santri aktif di pertemuan periode ini. Perbandingan, bukan bukti sebab-akibat.</p>
				<ul class="mt-4 space-y-3">
					{#each [["Disapa di periode ini", data.kehadiran.disapa, data.kehadiran.santri_disapa, "--sapa-s1"], ["Belum disapa", data.kehadiran.belum_disapa, data.kehadiran.santri_belum, "--sapa-neutral"]] as [label, v, n, c] (label)}
						<li class="text-xs">
							<div class="flex items-baseline justify-between gap-2">
								<span class="text-neutral-700 dark:text-neutral-300">{label} <span class="text-neutral-500">({n} santri)</span></span>
								<span class="text-base font-semibold text-neutral-900 dark:text-white">{fmt(v as number | null, "%")}</span>
							</div>
							<div class="mt-1.5 h-2 overflow-hidden rounded-full bg-neutral-200/80 dark:bg-neutral-800"><div class="h-full rounded-full" style="width: {(v as number | null) ?? 0}%; background: var({c})"></div></div>
						</li>
					{/each}
				</ul>
			</section>

			<!-- Dropout risk: ordered meter list (snapshot) -->
			<section class="{card} p-5">
				<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Risiko berhenti (profil santri aktif)</h3>
				<p class="text-xs text-neutral-500">Kondisi terkini dari profil hasil analisis, tidak terikat periode. Dugaan AI.</p>
				{#if risikoTotal === 0}
					<p class="mt-6 text-sm text-neutral-500">Belum ada profil santri.</p>
				{:else}
					<ul class="mt-4 space-y-2.5">
						{#each RISIKO as r (r.kode)}
							{@const n = data.risiko[r.kode] ?? 0}
							<li class="grid grid-cols-[6.5rem_1fr_auto] items-center gap-3 text-xs">
								<span class="flex items-center gap-1 text-neutral-700 dark:text-neutral-300">{#if r.kode === "tinggi" && n}<TriangleAlert class="h-3 w-3 text-error" />{/if}{r.label}</span>
								<span class="h-3"><span class="block h-full rounded-r" style="width: {(n / risikoTotal) * 100}%; background: var({r.kode === 'tidak_diketahui' ? '--sapa-neutral' : `--sapa-risk-${r.kode}`})"></span></span>
								<span class="font-semibold tabular-nums text-neutral-900 dark:text-white">{n}</span>
							</li>
						{/each}
					</ul>
				{/if}
			</section>
		</div>

		<div class="grid gap-4 lg:grid-cols-[1.4fr_1fr]">
			<!-- Suggestions -->
			<section class="{card} p-5">
				<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Usulan santri <span class="font-normal text-neutral-500">({data.jumlah_usulan})</span></h3>
				{#if data.usulan.length === 0}
					<p class="mt-4 text-sm text-neutral-500">Belum ada usulan di periode ini.</p>
				{:else}
					<ul class="mt-3 divide-y divide-neutral-200/70 dark:divide-white/[0.06]">
						{#each data.usulan as u, i (i)}
							<li class="flex gap-2 py-2 text-sm">
								<Lightbulb class="mt-0.5 h-4 w-4 shrink-0 text-sand-500" />
								<div class="min-w-0">
									<p class="text-neutral-800 dark:text-neutral-200">{u.teks}</p>
									<button type="button" class="text-xs text-neutral-500 hover:text-brand-700 dark:hover:text-brand-300" onclick={() => onBukaChat?.(u.santri_id)}>{u.santri_nama} · {u.tanggal}</button>
								</div>
							</li>
						{/each}
					</ul>
				{/if}
			</section>

			<div class="space-y-4">
				<!-- Admin board -->
				<section class="{card} p-5">
					<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Admin</h3>
					{#if data.admin.length === 0}
						<p class="mt-3 text-sm text-neutral-500">Belum ada balasan dari dashboard di periode ini.</p>
					{:else}
						<table class="mt-3 w-full text-left text-xs">
							<thead class="text-neutral-500"><tr><th class="pb-1 font-medium">Nama</th><th class="pb-1 text-right font-medium">Balasan</th><th class="pb-1 text-right font-medium">Tindak lanjut</th></tr></thead>
							<tbody class="tabular-nums text-neutral-800 dark:text-neutral-200">
								{#each data.admin as a (a.nama)}
									<tr class="border-t border-neutral-200/70 dark:border-white/[0.06]"><td class="py-1.5">{a.nama}</td><td class="py-1.5 text-right">{a.balasan}</td><td class="py-1.5 text-right">{a.tindak_lanjut}</td></tr>
								{/each}
							</tbody>
						</table>
						<p class="mt-2 text-[11px] text-neutral-500">Balasan dari HP Admin tidak tercatat per orang.</p>
					{/if}
				</section>
				<!-- Priority mix -->
				<section class="{card} p-5">
					<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Alasan santri disapa</h3>
					<ul class="mt-3 space-y-1.5 text-xs">
						{#each Object.entries(PRIORITAS) as [k, label] (k)}
							{#if data.prioritas[k]}<li class="flex justify-between text-neutral-700 dark:text-neutral-300"><span>{label}</span><span class="font-semibold tabular-nums text-neutral-900 dark:text-white">{data.prioritas[k]}</span></li>{/if}
						{:else}
							<li class="text-neutral-500">-</li>
						{/each}
						{#if Object.keys(data.prioritas).length === 0}<li class="text-neutral-500">Belum ada sapaan terkirim.</li>{/if}
					</ul>
				</section>
			</div>
		</div>
	{/if}
</div>

{#snippet deltaBadge(d: { teks: string; arah: string; baik: boolean | null })}
	<span class="inline-flex items-center gap-1 text-xs {d.baik === true ? 'text-[var(--sapa-good)]' : d.baik === false ? 'text-[var(--sapa-bad)]' : 'text-neutral-500'}">
		{#if d.arah === "naik"}<ArrowUpRight class="h-3.5 w-3.5" />{:else if d.arah === "turun"}<ArrowDownRight class="h-3.5 w-3.5" />{:else if d.arah === "sama"}<Minus class="h-3.5 w-3.5" />{/if}
		{d.teks}
	</span>
{/snippet}

<style>
	/* Chart roles. Categorical slots 1–3 of the validated reference palette
	   (adjacent CVD ΔE ≥ 12.6 on these surfaces); light-mode slots 2–3 sit
	   under 3:1, so the chart ships a legend, tooltip and table view. */
	.sapa-viz {
		--sapa-surface: #ffffff;
		--sapa-s1: #257de0;
		--sapa-s2: #f47230;
		--sapa-s3: #00b894;
		--sapa-neg: #dc3c3d;
		--sapa-mid: #e2e8f0;
		--sapa-pos: #257de0;
		--sapa-neutral: #94a3b8;
		--sapa-risk-tinggi: #1757ac;
		--sapa-risk-sedang: #519ced;
		--sapa-risk-rendah: #9dc8f7;
		--sapa-grid: #e7e7e7;
		--sapa-axis: #c2c2c2;
		--sapa-hover: rgba(15, 23, 42, 0.04);
		--sapa-ink1: #191919;
		--sapa-ink2: #666666;
		--sapa-on-fill: #ffffff;
		--sapa-good: #006c10;
		--sapa-bad: #b42318;
	}
	:global(.dark) .sapa-viz {
		--sapa-surface: #0b111f;
		--sapa-s1: #338ced;
		--sapa-s2: #e76624;
		--sapa-s3: #00a888;
		--sapa-neg: #dc3c3d;
		--sapa-mid: #334155;
		--sapa-pos: #338ced;
		--sapa-neutral: #64748b;
		--sapa-risk-tinggi: #9dc8f7;
		--sapa-risk-sedang: #519ced;
		--sapa-risk-rendah: #1b64be;
		--sapa-grid: #1e293b;
		--sapa-axis: #334155;
		--sapa-hover: rgba(255, 255, 255, 0.04);
		--sapa-ink1: #efefef;
		--sapa-ink2: #9c9c9c;
		--sapa-on-fill: #ffffff;
		--sapa-good: #53c556;
		--sapa-bad: #f87171;
	}
</style>
