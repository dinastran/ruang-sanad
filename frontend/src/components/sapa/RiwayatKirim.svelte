<script lang="ts" module>
	export type StatusRiwayat = "terkirim" | "menunggu" | "gagal" | "batal" | "lewat_batas";
	export interface JumlahRiwayat {
		terkirim: number;
		menunggu: number;
		gagal: number;
		batal: number;
		lewat_batas: number;
	}
	export interface PesanRiwayat {
		id: number;
		santri_id: number;
		santri_nama: string;
		status: StatusRiwayat;
		waktu: string;
		tanggal?: string;
		isi: string;
		keterangan: string;
		uji: boolean;
	}
	export interface GrupRiwayat {
		key: string;
		judul: string;
		sub: string;
		jumlah: JumlahRiwayat;
		pesan: PesanRiwayat[];
	}
</script>

<script lang="ts">
	import type { Snippet } from "svelte";
	import { inertia } from "@inertiajs/svelte";
	import { ChevronDown, History } from "lucide-svelte";

	interface Props {
		judul: string;
		subjudul: string;
		navigasi: Snippet;
		grup: GrupRiwayat[] | null;
		jumlah: JumlahRiwayat | null;
		terpotong?: boolean;
		memuat: boolean;
		galat: string;
		onUlang: () => void;
		teksKosong: string;
		catatan: string;
		tampilTanggal?: boolean;
	}
	let { judul, subjudul, navigasi, grup, jumlah, terpotong = false, memuat, galat, onUlang, teksKosong, catatan, tampilTanggal = false }: Props = $props();

	const card = "rounded-xl border border-neutral-200/80 bg-white dark:border-white/[0.06] dark:bg-neutral-925/50";
	const STATUS: { id: StatusRiwayat | "semua"; label: string; cls: string }[] = [
		{ id: "terkirim", label: "Terkirim", cls: "text-success" },
		{ id: "menunggu", label: "Menunggu", cls: "text-neutral-500" },
		{ id: "gagal", label: "Gagal", cls: "text-error" },
		{ id: "batal", label: "Dibatalkan", cls: "text-neutral-500" },
		{ id: "lewat_batas", label: "Lewat batas", cls: "text-warning" },
		{ id: "semua", label: "Semua", cls: "" },
	];
	const LABEL = Object.fromEntries(STATUS.map((x) => [x.id, x])) as Record<StatusRiwayat, (typeof STATUS)[number]>;

	let idJudul = $derived(`riwayat-${judul.toLowerCase().replace(/[^a-z0-9]+/g, "-")}`);
	let filter = $state<StatusRiwayat | "semua">("terkirim");
	// Explicit open/closed per group; a lone group starts open.
	let terbuka = $state<Record<string, boolean>>({});
	let bukaIsi = $state<number | null>(null);

	let tampil = $derived(
		(grup ?? [])
			.map((g) => ({ ...g, pesanTampil: filter === "semua" ? g.pesan : g.pesan.filter((m) => m.status === filter) }))
			.filter((g) => g.pesanTampil.length > 0),
	);
	function hitung(id: StatusRiwayat | "semua") {
		if (!jumlah) return 0;
		return id === "semua" ? jumlah.terkirim + jumlah.menunggu + jumlah.gagal + jumlah.batal + jumlah.lewat_batas : jumlah[id];
	}
	function tanggalPendek(iso?: string) {
		if (!iso) return "";
		return new Date(iso + "T00:00:00+07:00").toLocaleDateString("id-ID", { day: "numeric", month: "short", timeZone: "Asia/Jakarta" });
	}
</script>

<section class={card} aria-labelledby={idJudul}>
	<header class="space-y-3 border-b border-neutral-200/70 p-4 dark:border-white/[0.06]">
		<div class="flex flex-wrap items-center justify-between gap-3">
			<div class="min-w-0">
				<h2 id={idJudul} class="flex items-center gap-2 text-sm font-semibold text-neutral-900 dark:text-white"><History class="h-4 w-4 text-brand-500" />{judul}</h2>
				<p class="mt-0.5 text-xs text-neutral-500">{subjudul}</p>
			</div>
			<div class="flex w-full items-center gap-1.5 sm:w-auto">{@render navigasi()}</div>
		</div>
		<div class="-mx-4 flex gap-1.5 overflow-x-auto px-4 pb-0.5 [scrollbar-width:none]" role="radiogroup" aria-label="Status pesan">
			{#each STATUS as f (f.id)}
				<button type="button" role="radio" aria-checked={filter === f.id} class="inline-flex min-h-11 shrink-0 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition-colors sm:min-h-9 {filter === f.id ? 'border-brand-500 bg-brand-400/10 text-neutral-900 dark:text-white' : 'border-neutral-200/80 text-neutral-600 hover:bg-neutral-50 dark:border-white/[0.08] dark:text-neutral-400 dark:hover:bg-white/[0.03]'}" onclick={() => (filter = f.id)}>
					{f.label}<span class="tabular-nums {hitung(f.id) && f.id === 'gagal' ? 'text-error' : 'text-neutral-500'}">{hitung(f.id)}</span>
				</button>
			{/each}
		</div>
	</header>

	{#if galat}
		<p class="px-4 py-6 text-center text-sm text-error">{galat} <button type="button" class="underline" onclick={onUlang}>Coba lagi</button></p>
	{:else if !grup}
		<p class="px-4 py-8 text-center text-sm text-neutral-500">Memuat riwayat…</p>
	{:else if tampil.length === 0}
		<p class="px-4 py-8 text-center text-sm text-neutral-500 {memuat ? 'opacity-60' : ''}">
			{hitung("semua") === 0 ? teksKosong : `Tidak ada pesan berstatus "${STATUS.find((x) => x.id === filter)?.label.toLowerCase()}".`}
		</p>
	{:else}
		<ul class="divide-y divide-neutral-200/70 dark:divide-white/[0.06] {memuat ? 'opacity-60' : ''}">
			{#each tampil as g (g.key)}
				{@const buka = terbuka[g.key] ?? tampil.length === 1}
				<li>
					<button type="button" class="flex min-h-11 w-full items-start gap-3 px-4 py-3 text-left transition-colors hover:bg-neutral-50 dark:hover:bg-white/[0.03]" aria-expanded={buka} onclick={() => (terbuka[g.key] = !buka)}>
						<span class="min-w-0 flex-1">
							<span class="block truncate text-sm font-semibold text-neutral-900 dark:text-white">{g.judul}</span>
							{#if g.sub}<span class="mt-0.5 block text-xs text-neutral-500">{g.sub}</span>{/if}
							<span class="mt-1.5 flex flex-wrap gap-x-3 gap-y-1 text-xs tabular-nums">
								{#each STATUS as f (f.id)}
									{#if f.id !== "semua" && g.jumlah[f.id]}<span class={f.cls}>{g.jumlah[f.id]} {f.label.toLowerCase()}</span>{/if}
								{/each}
							</span>
						</span>
						<ChevronDown class="mt-0.5 h-4 w-4 shrink-0 text-neutral-400 transition-transform duration-200 {buka ? 'rotate-180' : ''}" />
					</button>
					{#if buka}
						<ul class="divide-y divide-neutral-200/60 border-t border-neutral-200/60 bg-neutral-50/60 dark:divide-white/[0.05] dark:border-white/[0.05] dark:bg-white/[0.02]">
							{#each g.pesanTampil as m (m.id)}
								{@const st = LABEL[m.status]}
								<li class="px-4 py-3">
									<div class="flex items-start justify-between gap-3">
										<div class="min-w-0">
											<p class="flex flex-wrap items-center gap-x-2 gap-y-1">
												{#if m.santri_id}
													<a href="/app/riayah/santri/{m.santri_id}" use:inertia class="truncate text-sm font-medium text-neutral-900 hover:text-brand-700 dark:text-white dark:hover:text-brand-300">{m.santri_nama}</a>
												{:else}
													<span class="text-sm font-medium text-neutral-500">{m.santri_nama}</span>
												{/if}
												{#if m.uji}<span class="rounded-full bg-warning/10 px-2 py-0.5 text-[11px] font-medium text-warning">uji</span>{/if}
											</p>
											{#if m.keterangan}<p class="mt-0.5 text-xs {m.status === 'gagal' ? 'text-error' : 'text-neutral-500'}" style="text-wrap: pretty">{m.keterangan}</p>{/if}
										</div>
										<p class="shrink-0 text-right text-xs font-medium {st.cls}">{st.label}<span class="block font-normal tabular-nums text-neutral-500">{m.status === "menunggu" ? "mulai " : ""}{tampilTanggal && m.tanggal ? `${tanggalPendek(m.tanggal)} ` : ""}{m.waktu}</span></p>
									</div>
									<button type="button" class="-ml-1 mt-1 inline-flex min-h-11 items-center px-1 text-xs font-medium text-brand-700 hover:underline sm:min-h-8 dark:text-brand-300" aria-expanded={bukaIsi === m.id} onclick={() => (bukaIsi = bukaIsi === m.id ? null : m.id)}>{bukaIsi === m.id ? "Tutup pesan" : "Lihat pesan"}</button>
									{#if bukaIsi === m.id}
										<div class="max-w-md whitespace-pre-line break-words rounded-2xl rounded-tl-sm bg-success/10 px-3.5 py-2.5 text-sm leading-relaxed text-neutral-800 dark:bg-success/15 dark:text-neutral-100" style="text-wrap: pretty">{m.isi}</div>
									{/if}
								</li>
							{/each}
						</ul>
					{/if}
				</li>
			{/each}
		</ul>
		{#if terpotong}<p class="border-t border-neutral-200/70 px-4 py-2.5 text-xs text-warning dark:border-white/[0.06]">Daftar dipotong; tidak semua pesan ditampilkan.</p>{/if}
	{/if}
	<p class="border-t border-neutral-200/70 px-4 py-2.5 text-xs text-neutral-500 dark:border-white/[0.06]" style="text-wrap: pretty">{catatan}</p>
</section>
