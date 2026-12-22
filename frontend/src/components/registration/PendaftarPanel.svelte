<script lang="ts">
	import { inertia, router } from "@inertiajs/svelte";
	import { STAGE_LABELS, STATUS_LABELS, UNTUK_SIAPA_LABELS, formatDateTime, formatRupiah, leadName, relativeTime, stageTone, waLink } from "@lib/leads";
	import { ChevronRight, MessageCircle, RotateCw, Search, X } from "lucide-svelte";

	interface Form {
		nama: string; no_wa: string; jenis_kelamin: string; usia: number; domisili: string; jadwal_kode: string; jadwal: string;
		riwayat_belajar: string; belajar_dimana: string; untuk_siapa: string; waktu_belajar: string; kode_referal: string; page_url: string;
	}
	interface Item {
		id: number; lead_id: number; nama: string; wa_name: string; phone: string; jenis_kelamin: string;
		stage: string; status: string; paket: string; paket_harga: number; tagihan: number; form: Form;
		notif_status: string; notif_error: string; admin_status: string; isi_ulang: boolean; created_at: string;
	}
	interface List { link_id: number; judul: string; total: number; unik: number; gagal: number; items: Item[] }
	interface Props { linkId: number; judul: string; onclose: () => void }
	let { linkId, judul, onclose }: Props = $props();

	let data = $state<List | null>(null);
	let gagal = $state("");
	let cari = $state("");
	let buka = $state(0);
	let mengirim = $state(false);

	function muat(id: number) {
		gagal = "";
		fetch(`/app/leads/link-pendaftaran/${id}/pendaftar`, { headers: { Accept: "application/json" } })
			.then(async (r) => {
				if (!r.ok) throw new Error((await r.json().catch(() => null))?.error ?? `HTTP ${r.status}`);
				return r.json();
			})
			.then((d: List) => { if (id === linkId) data = d; })
			.catch((e: Error) => (gagal = e.message || "Gagal memuat daftar"));
	}

	$effect(() => {
		data = null;
		muat(linkId);
	});

	function kirimUlang() {
		mengirim = true;
		router.post(`/app/leads/link-pendaftaran/${linkId}/kirim-ulang`, {}, {
			preserveScroll: true, preserveState: true,
			onSuccess: () => muat(linkId), onFinish: () => (mengirim = false),
		});
	}

	let items = $derived.by(() => {
		const q = cari.trim().toLowerCase();
		const all = data?.items ?? [];
		if (!q) return all;
		const digits = q.replace(/\D/g, "");
		return all.filter((i) =>
			leadName({ ...i, id: i.lead_id }).toLowerCase().includes(q) ||
			i.form.domisili.toLowerCase().includes(q) ||
			i.paket.toLowerCase().includes(q) ||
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
	const hargaPendek = (n: number) => (n >= 1000 && n % 1000 === 0 ? `${n / 1000}rb` : formatRupiah(n));

	function halaman(url: string): string {
		try {
			const u = new URL(url);
			const utm = ["utm_source", "utm_medium", "utm_campaign"].map((k) => u.searchParams.get(k)).filter(Boolean);
			return utm.length ? utm.join(" · ") : u.pathname;
		} catch {
			return url;
		}
	}
	function rincian(i: Item): [string, string][] {
		const f = i.form;
		const rows: [string, string][] = [
			["Nama di form", f.nama], ["No. WA di form", f.no_wa], ["Gender", gender(f.jenis_kelamin)],
			["Usia", f.usia ? `${f.usia} tahun` : ""], ["Domisili", f.domisili],
			["Paket", i.paket ? `${i.paket} · ${formatRupiah(i.paket_harga)}` : ""],
			["Tagihan lead saat ini", i.tagihan ? formatRupiah(i.tagihan) : ""],
			["Jadwal", f.jadwal || f.jadwal_kode], ["Waktu belajar", f.waktu_belajar],
			["Untuk siapa", f.untuk_siapa ? UNTUK_SIAPA_LABELS[f.untuk_siapa] ?? f.untuk_siapa : ""],
			["Pernah belajar", f.riwayat_belajar], ["Belajar di mana", f.belajar_dimana],
			["Kode referal", f.kode_referal], ["Asal halaman", f.page_url ? halaman(f.page_url) : ""],
		];
		return rows.filter(([, v]) => v);
	}
</script>

<section class="border-t border-neutral-200/80 bg-neutral-50/60 dark:border-white/[0.07] dark:bg-white/[0.02]" aria-label="Pendaftar {judul}">
	<div class="flex flex-wrap items-center gap-3 px-4 py-3">
		<div class="min-w-0 flex-1">
			<p class="text-sm font-semibold text-neutral-900 dark:text-white">Pendaftar · {judul}</p>
			<p class="text-xs text-neutral-500">
				{#if data}{data.total} pengisian form dari {data.unik} orang · 30 hari terakhir · klik baris untuk lihat isi form{:else if !gagal}Memuat…{/if}
			</p>
		</div>
		{#if data && data.gagal > 0}
			<button type="button" onclick={kirimUlang} disabled={mengirim} class="inline-flex h-8 items-center gap-1.5 rounded-md border border-error/30 px-2.5 text-sm font-medium text-error hover:bg-error/5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50">
				<RotateCw size={14} class={mengirim ? "animate-spin" : ""} /> Kirim ulang {data.gagal} yang gagal
			</button>
		{/if}
		{#if data && data.total > 5}
			<label class="relative">
				<span class="sr-only">Cari pendaftar</span>
				<Search size={14} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-neutral-400" />
				<input bind:value={cari} placeholder="Cari nama, nomor, paket, domisili" class="h-8 w-60 rounded-md border border-neutral-200 bg-white pl-8 pr-2.5 text-sm focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/35 dark:border-white/10 dark:bg-neutral-950 dark:text-white" />
			</label>
		{/if}
		<button type="button" onclick={onclose} aria-label="Tutup daftar pendaftar" class="inline-flex h-8 w-8 items-center justify-center rounded-md text-neutral-500 hover:bg-neutral-100 hover:text-neutral-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 dark:hover:bg-white/[0.06] dark:hover:text-white"><X size={15} /></button>
	</div>

	{#if gagal}
		<p role="alert" class="px-4 pb-4 text-sm text-error">{gagal}</p>
	{:else if data && data.total === 0}
		<p class="px-4 pb-5 text-sm text-neutral-500">Belum ada yang mengisi form ini dalam 30 hari terakhir.</p>
	{:else if data}
		<div class="max-h-[32rem] overflow-y-auto">
			<table class="w-full text-sm">
				<thead class="sticky top-0 z-10 bg-neutral-50 dark:bg-neutral-925">
					<tr class="text-left text-[11px] font-medium uppercase tracking-wide text-neutral-500">
						<th class="w-8 py-2 pl-3"><span class="sr-only">Rincian</span></th>
						<th class="px-2 py-2">Waktu</th><th class="px-3 py-2">Nama</th><th class="px-3 py-2">WhatsApp</th>
						<th class="px-3 py-2">Paket</th><th class="px-3 py-2">Gender · domisili</th><th class="px-3 py-2">Tahap</th>
						<th class="px-3 py-2">Notif WA</th>
					</tr>
				</thead>
				<tbody class="divide-y divide-neutral-200/70 dark:divide-white/[0.05]">
					{#each items as i (i.id)}
						{@const terbuka = buka === i.id}
						<tr class="cursor-pointer hover:bg-white/70 dark:hover:bg-white/[0.03] {terbuka ? 'bg-white dark:bg-white/[0.03]' : ''}" onclick={() => (buka = terbuka ? 0 : i.id)}>
							<td class="py-2.5 pl-3">
								<button type="button" aria-expanded={terbuka} aria-label="Isi form {leadName({ ...i, id: i.lead_id })}" class="inline-flex h-6 w-6 items-center justify-center rounded text-neutral-400 hover:text-neutral-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 dark:hover:text-white" onclick={(e) => { e.stopPropagation(); buka = terbuka ? 0 : i.id; }}>
									<ChevronRight size={14} class="transition-transform {terbuka ? 'rotate-90' : ''}" />
								</button>
							</td>
							<td class="whitespace-nowrap px-2 py-2.5 text-neutral-600 dark:text-neutral-400" title={formatDateTime(i.created_at)}>{relativeTime(i.created_at)}</td>
							<td class="px-3 py-2.5">
								<a href="/app/leads/{i.lead_id}" use:inertia onclick={(e) => e.stopPropagation()} class="font-medium text-neutral-900 underline-offset-2 hover:underline dark:text-white">{leadName({ ...i, id: i.lead_id })}</a>
								{#if i.isi_ulang}<span class="ml-1.5 rounded bg-neutral-500/10 px-1.5 py-0.5 text-[11px] text-neutral-600 dark:text-neutral-400" title="Orang ini mengisi form lebih dari sekali">isi ulang</span>{/if}
							</td>
							<td class="whitespace-nowrap px-3 py-2.5">
								<a href={waLink(i.phone)} target="_blank" rel="noopener" onclick={(e) => e.stopPropagation()} class="inline-flex items-center gap-1 font-mono text-xs text-neutral-700 hover:text-brand-700 dark:text-neutral-300 dark:hover:text-gold-400"><MessageCircle size={13} />{i.phone}</a>
							</td>
							<td class="whitespace-nowrap px-3 py-2.5">
								{#if i.paket}
									<span class="font-medium text-neutral-900 dark:text-white">{i.paket}</span>
									{#if i.paket_harga && !i.paket.includes(hargaPendek(i.paket_harga))}<span class="ml-1 text-xs tabular-nums text-neutral-500">{hargaPendek(i.paket_harga)}</span>{/if}
								{:else}<span class="text-neutral-400">–</span>{/if}
							</td>
							<td class="px-3 py-2.5 text-neutral-600 dark:text-neutral-400">{gender(i.jenis_kelamin)}{i.form.domisili ? " · " + i.form.domisili : ""}</td>
							<td class="px-3 py-2.5"><span class="whitespace-nowrap rounded px-1.5 py-0.5 text-xs font-medium {stageTone(i.stage, i.status)}">{tahap(i)}</span></td>
							<td class="px-3 py-2.5">
								{#if i.notif_status}
									<span class="rounded px-1.5 py-0.5 text-xs {notifTone(i.notif_status)}" title={i.notif_error || undefined}>{notifLabel[i.notif_status] ?? i.notif_status}</span>
								{:else}<span class="text-xs text-neutral-400" title="Tidak dikirim ke pendaftar: notifikasi mati, atau sudah dapat konfirmasi dalam 24 jam terakhir">–</span>{/if}
							</td>
						</tr>
						{#if terbuka}
							<tr class="bg-white dark:bg-white/[0.03]">
								<td></td>
								<td colspan="7" class="px-2 pb-4 pt-1">
									<dl class="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-2 lg:grid-cols-3">
										{#each rincian(i) as [k, v] (k)}
											<div class="min-w-0">
												<dt class="text-[11px] font-medium text-neutral-500">{k}</dt>
												<dd class="break-words text-neutral-900 dark:text-neutral-100">{v}</dd>
											</div>
										{/each}
									</dl>
									<div class="mt-3 flex flex-wrap gap-x-6 gap-y-1 border-t border-neutral-200/70 pt-2 text-xs text-neutral-600 dark:border-white/[0.06] dark:text-neutral-400">
										<span>Notif ke pendaftar: {i.notif_status ? notifLabel[i.notif_status] ?? i.notif_status : "tidak dikirim"}</span>
										<span>Notif ke admin: {i.admin_status ? notifLabel[i.admin_status] ?? i.admin_status : "tidak dikirim"}</span>
										{#if i.notif_error}<span class="text-error">Alasan gagal: {i.notif_error}</span>{/if}
									</div>
								</td>
							</tr>
						{/if}
					{:else}
						<tr><td colspan="8" class="px-4 py-4 text-sm text-neutral-500">Tidak ada yang cocok dengan "{cari}".</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
</section>
