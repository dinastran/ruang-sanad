<script lang="ts">
	import { STAGE_LABELS } from "@lib/leads";
	import { fmt, panel, pct, type ClosingPenanganan } from "./types";

	/** onselect opens the lead list with exactly the leads behind a figure. */
	interface Props { data: ClosingPenanganan; onselect: (filter: Record<string, string>) => void }
	let { data, onselect }: Props = $props();

	/** Below this many leads a percentage swings on one or two closings. */
	const MIN_LEADS = 30;

	let dibantu = $derived(data.admin_sapa + data.admin_balas);
	let groups = $derived([
		{ label: "Full CS AI", hint: "Tidak ada pesan admin sebelum bukti transfer", count: data.ai, filter: { penanganan: "ai" }, parts: [] },
		{
			label: "Dibantu admin", hint: "", count: dibantu, filter: { penanganan: "dibantu_admin", status: "won" },
			parts: [
				{ label: "Menyapa ulang", hint: "admin menyapa lead yang diam, CS AI yang menjawab", count: data.admin_sapa, filter: { penanganan: "admin_sapa" } },
				{ label: "Ikut membalas", hint: "admin menjawab lead atau permintaan bantuan CS AI", count: data.admin_balas, filter: { penanganan: "admin_balas" } },
			],
		},
		{ label: "Lewat form", hint: "Mendaftar di form tanpa chat CS AI", count: data.form, filter: { penanganan: "form" }, parts: [] },
		{ label: "Tanpa chat CS AI", hint: "Termasuk closing yang dicatat manual", count: data.tanpa_ai, filter: { penanganan: "tanpa_ai" }, parts: [] },
	]);
	let rates = $derived([
		{ label: "CS AI", closing: data.ai, closingFilter: { penanganan: "ai" }, leads: data.dilayani_ai, leadsFilter: { penanganan: "dilayani_ai" }, unit: "lead dilayani" },
		{ label: "Admin", closing: dibantu, closingFilter: { penanganan: "dibantu_admin", status: "won" }, leads: data.dibantu_admin, leadsFilter: { penanganan: "dibantu_admin" }, unit: "lead dimasuki" },
	]);
	let tables = $derived([
		{
			id: "program", title: "Per program", first: "Program", leads: "Dilayani", closing: "Full CS AI",
			rows: data.program.map((p) => ({
				key: String(p.id), label: p.nama, leads: p.dilayani, closing: p.closing,
				leadsFilter: { penanganan: "dilayani_ai", program: String(p.id) }, closingFilter: { penanganan: "ai", program: String(p.id) },
			})),
			empty: "Belum ada lead yang dilayani CS AI.",
		},
		{
			id: "tahap", title: "Tahap saat admin masuk", first: "Tahap", leads: "Dimasuki", closing: "Closing",
			rows: data.tahap.map((t) => ({
				key: t.stage, label: STAGE_LABELS[t.stage] ?? t.stage, leads: t.dimasuki, closing: t.closing,
				leadsFilter: { penanganan: "dibantu_admin", tahap_admin: t.stage }, closingFilter: { penanganan: "dibantu_admin", tahap_admin: t.stage, status: "won" },
			})),
			empty: "Belum ada lead yang dimasuki admin.",
		},
	]);
</script>

{#snippet count(n: number, filter: Record<string, string>, what: string)}
	{#if n > 0}
		<button type="button" onclick={() => onselect(filter)} aria-label={`Lihat ${fmt(n)} lead: ${what}`}
			class="-mx-1.5 -my-1 rounded px-1.5 py-1 font-semibold tabular-nums text-neutral-900 underline decoration-neutral-300 underline-offset-4 transition-colors hover:text-brand-700 hover:decoration-current focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 dark:text-white dark:decoration-white/25 dark:hover:text-brand-400">{fmt(n)}</button>
	{:else}
		<span class="tabular-nums text-neutral-500 dark:text-neutral-400">0</span>
	{/if}
{/snippet}

{#snippet few(n: number)}
	{#if n < MIN_LEADS}<span class="whitespace-nowrap text-[11px] font-normal text-amber-800 dark:text-amber-300">data sedikit</span>{/if}
{/snippet}

<section class={panel + " p-5 sm:p-6"} aria-labelledby="penanganan-title">
	<h2 id="penanganan-title" class="text-base font-semibold text-neutral-950 dark:text-white">Closing: CS AI vs Admin</h2>
	<p class="mt-0.5 text-xs text-neutral-500 dark:text-neutral-400">Lead masuk periode ini dan status terkininya. Hanya pesan sebelum bukti transfer yang dihitung.</p>

	{#if data.closing === 0 && data.dilayani_ai === 0}
		<p class="py-8 text-center text-sm text-neutral-500 dark:text-neutral-400">Belum ada closing atau chat CS AI dari lead yang masuk pada periode ini.</p>
	{:else}
		<div class="mt-5 grid grid-cols-[minmax(0,1fr)] gap-x-10 gap-y-7 lg:grid-cols-2">
			<div class="space-y-7">
				<div>
					<h3 class="flex flex-wrap items-baseline gap-x-2 text-sm font-semibold text-neutral-900 dark:text-white">
						Porsi closing <span class="font-normal tabular-nums text-neutral-500 dark:text-neutral-400">{fmt(data.closing)} closing</span>
						{#if data.closing > 0}{@render few(data.closing)}{/if}
					</h3>
					<ul class="mt-3 space-y-3.5">
						{#each groups as g (g.label)}
							<li>
								<div class="flex items-baseline justify-between gap-3 text-sm">
									<span class="min-w-0">
										<span class="font-medium text-neutral-900 dark:text-white">{g.label}</span>
										{#if g.hint}<span class="block text-xs text-neutral-500 dark:text-neutral-400">{g.hint}</span>{/if}
									</span>
									<span class="flex shrink-0 items-baseline gap-2">
										{@render count(g.count, g.filter, `closing ${g.label}`)}
										<span class="w-14 text-right tabular-nums text-neutral-700 dark:text-neutral-300">{pct(g.count, data.closing)}</span>
									</span>
								</div>
								<div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-neutral-100 dark:bg-white/[0.06]" aria-hidden="true">
									<div class="h-full rounded-full bg-brand-600 dark:bg-brand-500" style={`width:${data.closing ? (g.count / data.closing) * 100 : 0}%`}></div>
								</div>
								{#if g.parts.length && g.count > 0}
									<ul class="mt-2 space-y-1.5 pl-4">
										{#each g.parts as part (part.label)}
											<li class="flex items-baseline justify-between gap-3 text-xs">
												<span class="min-w-0 text-neutral-500 dark:text-neutral-400"><span class="font-medium text-neutral-700 dark:text-neutral-300">{part.label}</span>: {part.hint}</span>
												<span class="flex shrink-0 items-baseline gap-2">
													{@render count(part.count, part.filter, `closing dibantu admin, ${part.label.toLowerCase()}`)}
													<span class="w-14 text-right tabular-nums text-neutral-500 dark:text-neutral-400">{pct(part.count, data.closing)}</span>
												</span>
											</li>
										{/each}
									</ul>
								{/if}
							</li>
						{/each}
					</ul>
				</div>

				<div>
					<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Tingkat closing</h3>
					<dl class="mt-3 grid grid-cols-2 gap-3">
						{#each rates as r (r.label)}
							<div class="rounded-lg border border-neutral-200/70 bg-neutral-50/60 px-4 py-3 dark:border-white/[0.06] dark:bg-white/[0.025]">
								<dt class="text-xs text-neutral-500 dark:text-neutral-400">{r.label}</dt>
								<dd>
									<span class="mt-1 block text-2xl font-semibold tabular-nums text-neutral-950 dark:text-white">{pct(r.closing, r.leads)}</span>
									<span class="mt-1 block text-xs leading-relaxed text-neutral-500 dark:text-neutral-400">
										{@render count(r.closing, r.closingFilter, `closing ${r.label}`)} dari {@render count(r.leads, r.leadsFilter, `${r.unit} ${r.label}`)} {r.unit}
									</span>
									{#if r.leads > 0}{@render few(r.leads)}{/if}
								</dd>
							</div>
						{/each}
					</dl>
					<p class="mt-3 text-xs leading-relaxed text-neutral-500 [text-wrap:pretty] dark:text-neutral-400">Lead yang dilayani CS AI lalu dimasuki admin tetap ikut di pembagi CS AI. Closing tanpa chat CS AI tidak masuk hitungan admin.</p>
				</div>

			</div>

			<div class="space-y-7">
				{#each tables as t (t.id)}
					<div>
						<h3 id={`penanganan-${t.id}`} class="text-sm font-semibold text-neutral-900 dark:text-white">{t.title}</h3>
						{#if t.rows.length === 0}
							<p class="mt-3 text-sm text-neutral-500 dark:text-neutral-400">{t.empty}</p>
						{:else}
							<table class="mt-2 w-full text-sm" aria-labelledby={`penanganan-${t.id}`}>
								<thead>
									<tr class="text-[11px] text-neutral-500 dark:text-neutral-400">
										<th scope="col" class="pb-2 pr-2 text-left font-medium">{t.first}</th>
										<th scope="col" class="px-2 pb-2 text-right font-medium">{t.leads}</th>
										<th scope="col" class="px-2 pb-2 text-right font-medium">{t.closing}</th>
										<th scope="col" class="pb-2 pl-2 text-right font-medium">Tingkat</th>
									</tr>
								</thead>
								<tbody class="divide-y divide-neutral-100 dark:divide-white/[0.05]">
									{#each t.rows as row (row.key)}
										<tr>
											<th scope="row" class="py-2 pr-2 text-left font-medium text-neutral-900 dark:text-white">{row.label} {@render few(row.leads)}</th>
											<td class="px-2 py-2 text-right">{@render count(row.leads, row.leadsFilter, `${t.leads.toLowerCase()}, ${row.label}`)}</td>
											<td class="px-2 py-2 text-right">{@render count(row.closing, row.closingFilter, `closing, ${row.label}`)}</td>
											<td class="py-2 pl-2 text-right tabular-nums text-neutral-700 dark:text-neutral-300">{pct(row.closing, row.leads)}</td>
										</tr>
									{/each}
								</tbody>
							</table>
						{/if}
					</div>
				{/each}
			</div>
		</div>
		<p class="mt-5 max-w-3xl text-xs leading-relaxed text-neutral-500 [text-wrap:pretty] dark:text-neutral-400">Angka ini menunjukkan siapa yang terlibat, bukan penyebab closing. Lead yang baru masuk masih bisa closing. Follow-up otomatis tidak dihitung sebagai bantuan admin.</p>
	{/if}
</section>
