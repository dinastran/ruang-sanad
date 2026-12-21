<script lang="ts">
	import { inertia } from "@inertiajs/svelte";
	import { STAGE_LABELS, STATUS_LABELS, formatDateTime, leadName, relativeTime, stageTone, waLink } from "@lib/leads";
	import { MessageCircle, Search, X } from "lucide-svelte";

	interface Item {
		id: number; lead_id: number; nama: string; wa_name: string; phone: string; jenis_kelamin: string; domisili: string;
		stage: string; status: string; notif_status: string; isi_ulang: boolean; created_at: string;
	}
	interface List { link_id: number; judul: string; total: number; unik: number; items: Item[] }
	interface Props { linkId: number; judul: string; onclose: () => void }
	let { linkId, judul, onclose }: Props = $props();

	let data = $state<List | null>(null);
	let gagal = $state("");
	let cari = $state("");

	$effect(() => {
		const id = linkId;
		data = null;
		gagal = "";
		fetch(`/app/leads/link-pendaftaran/${id}/pendaftar`, { headers: { Accept: "application/json" } })
			.then(async (r) => {
				if (!r.ok) throw new Error((await r.json().catch(() => null))?.error ?? `HTTP ${r.status}`);
				return r.json();
			})
			.then((d: List) => { if (id === linkId) data = d; })
			.catch((e: Error) => (gagal = e.message || "Gagal memuat daftar"));
	});

	let items = $derived.by(() => {
		const q = cari.trim().toLowerCase();
		const all = data?.items ?? [];
		if (!q) return all;
		const digits = q.replace(/\D/g, "");
		return all.filter((i) =>
			leadName({ ...i, id: i.lead_id }).toLowerCase().includes(q) ||
			i.domisili.toLowerCase().includes(q) ||
			(digits.length >= 3 && i.phone.includes(digits)));
	});

	const notifLabel: Record<string, string> = {
		queued: "Antre", sending: "Mengirim", sent: "Terkirim", failed: "Gagal", cancelled: "Batal", skipped: "Dilewati",
	};
	const notifTone = (s: string) =>
		s === "sent" ? "bg-success/10 text-success"
		: s === "failed" || s === "cancelled" ? "bg-error/10 text-error"
		: "bg-neutral-500/10 text-neutral-600 dark:text-neutral-400";
	const gender = (jk: string) => (jk === "L" ? "Ikhwan" : jk === "P" ? "Akhwat" : "–");
	const tahap = (i: Item) => (i.status === "open" ? STAGE_LABELS[i.stage] ?? i.stage : STATUS_LABELS[i.status] ?? i.status);
</script>

<section class="border-t border-neutral-200/80 bg-neutral-50/60 dark:border-white/[0.07] dark:bg-white/[0.02]" aria-label="Pendaftar {judul}">
	<div class="flex flex-wrap items-center gap-3 px-4 py-3">
		<div class="min-w-0 flex-1">
			<p class="text-sm font-semibold text-neutral-900 dark:text-white">Pendaftar · {judul}</p>
			<p class="text-xs text-neutral-500">
				{#if data}{data.total} pengisian form dari {data.unik} orang · 30 hari terakhir{:else if !gagal}Memuat…{/if}
			</p>
		</div>
		{#if data && data.total > 5}
			<label class="relative">
				<span class="sr-only">Cari pendaftar</span>
				<Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-neutral-400" />
				<input bind:value={cari} placeholder="Cari nama, nomor, domisili" class="h-8 w-56 rounded-md border border-neutral-200 bg-white pl-8 pr-2.5 text-sm focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/35 dark:border-white/10 dark:bg-neutral-950 dark:text-white" />
			</label>
		{/if}
		<button type="button" onclick={onclose} aria-label="Tutup daftar pendaftar" class="inline-flex h-8 w-8 items-center justify-center rounded-md text-neutral-500 hover:bg-neutral-100 hover:text-neutral-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 dark:hover:bg-white/[0.06] dark:hover:text-white"><X size={15} /></button>
	</div>

	{#if gagal}
		<p role="alert" class="px-4 pb-4 text-sm text-error">{gagal}</p>
	{:else if data && data.total === 0}
		<p class="px-4 pb-5 text-sm text-neutral-500">Belum ada yang mengisi form ini dalam 30 hari terakhir.</p>
	{:else if data}
		<div class="max-h-[28rem] overflow-y-auto">
			<table class="w-full text-sm">
				<thead class="sticky top-0 bg-neutral-50 dark:bg-neutral-925">
					<tr class="text-left text-[11px] font-medium uppercase tracking-wide text-neutral-500">
						<th class="px-4 py-2">Waktu</th><th class="px-3 py-2">Nama</th><th class="px-3 py-2">WhatsApp</th>
						<th class="px-3 py-2">Gender · domisili</th><th class="px-3 py-2">Tahap</th><th class="px-3 py-2">Notif WA</th>
					</tr>
				</thead>
				<tbody class="divide-y divide-neutral-200/70 dark:divide-white/[0.05]">
					{#each items as i (i.id)}
						<tr>
							<td class="whitespace-nowrap px-4 py-2.5 text-neutral-600 dark:text-neutral-400" title={formatDateTime(i.created_at)}>{relativeTime(i.created_at)}</td>
							<td class="px-3 py-2.5">
								<a href="/app/leads/{i.lead_id}" use:inertia class="font-medium text-neutral-900 underline-offset-2 hover:underline dark:text-white">{leadName({ ...i, id: i.lead_id })}</a>
								{#if i.isi_ulang}<span class="ml-1.5 rounded bg-neutral-500/10 px-1.5 py-0.5 text-[11px] text-neutral-600 dark:text-neutral-400" title="Orang ini mengisi form lebih dari sekali">isi ulang</span>{/if}
							</td>
							<td class="whitespace-nowrap px-3 py-2.5">
								<a href={waLink(i.phone)} target="_blank" rel="noopener" class="inline-flex items-center gap-1 font-mono text-xs text-neutral-700 hover:text-brand-700 dark:text-neutral-300 dark:hover:text-gold-400"><MessageCircle size={13} />{i.phone}</a>
							</td>
							<td class="px-3 py-2.5 text-neutral-600 dark:text-neutral-400">{gender(i.jenis_kelamin)}{i.domisili ? " · " + i.domisili : ""}</td>
							<td class="px-3 py-2.5"><span class="whitespace-nowrap rounded px-1.5 py-0.5 text-xs font-medium {stageTone(i.stage, i.status)}">{tahap(i)}</span></td>
							<td class="px-3 py-2.5">
								{#if i.notif_status}
									<span class="rounded px-1.5 py-0.5 text-xs {notifTone(i.notif_status)}">{notifLabel[i.notif_status] ?? i.notif_status}</span>
								{:else}<span class="text-xs text-neutral-400" title="Tidak dikirim: notifikasi mati, atau sudah dapat konfirmasi dalam 24 jam terakhir">–</span>{/if}
							</td>
						</tr>
					{:else}
						<tr><td colspan="6" class="px-4 py-4 text-sm text-neutral-500">Tidak ada yang cocok dengan "{cari}".</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
</section>
