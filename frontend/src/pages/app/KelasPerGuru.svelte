<script lang="ts">
	import { tick, untrack } from "svelte";
	import { inertia, router } from "@inertiajs/svelte";
	import { ArrowDown, ArrowUp, Search, TriangleAlert } from "lucide-svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import KelasTabs from "@components/kelas/KelasTabs.svelte";
	import PanelKelasGuru from "@components/kelas/PanelKelasGuru.svelte";
	import { count, panel } from "@components/overview/ui";
	import type { Flash, KelasPerGuru, KelasPerGuruBaris, KelasPerGuruKelas, User } from "@lib/types";

	interface Props {
		user?: User;
		data?: KelasPerGuru;
		filters?: { q?: string; guru?: string; urut?: string };
		flash?: Flash;
		error?: string;
	}
	let { user, data, filters, flash, error }: Props = $props();

	type Kolom = "nama" | "kelas" | "santri";
	const kolomList: { id: Kolom; label: string; angka: boolean }[] = [
		{ id: "nama", label: "Nama pengajar", angka: false },
		{ id: "kelas", label: "kelas", angka: true },
		{ id: "santri", label: "mahasantri", angka: true },
	];
	const NONAKTIF = "nonaktif";
	const TANPA_GURU = "tanpa-guru";
	const PANEL = "daftar-kelas-guru";

	// Isi awal dari URL; setelah itu halaman ini yang memegang nilainya.
	const awal = untrack(() => filters ?? {});
	let cari = $state(awal.q ?? "");
	let dipilih = $state(awal.guru ?? "");
	let urut = $state(/^-?(nama|kelas|santri)$/.test(awal.urut ?? "") ? awal.urut! : "nama");

	let kolomUrut = $derived(urut.replace("-", "") as Kolom);
	let menurun = $derived(urut.startsWith("-"));
	let semua = $derived(data?.guru ?? []);
	let kelasNonaktif = $derived(data?.kelas_nonaktif ?? []);
	let santriNonaktif = $derived(kelasNonaktif.reduce((n, k) => n + k.santri.length, 0));

	const kunci = (g: KelasPerGuruBaris) => (g.guru_id ? String(g.guru_id) : TANPA_GURU);
	const namaLengkap = (g: KelasPerGuruBaris) => (g.guru_id ? [g.nama, g.gelar].filter(Boolean).join(", ") : "Belum ada guru");

	let baris = $derived.by(() => {
		const q = cari.trim().toLocaleLowerCase("id");
		const arah = menurun ? -1 : 1;
		return semua
			.filter((g) => !q || namaLengkap(g).toLocaleLowerCase("id").includes(q))
			.sort((a, b) => {
				// Kelas tanpa guru bukan nama, jadi selalu di baris terakhir.
				if (!a.guru_id !== !b.guru_id) return a.guru_id ? -1 : 1;
				const nama = a.nama.localeCompare(b.nama, "id");
				if (kolomUrut === "nama") return arah * nama;
				const selisih = kolomUrut === "kelas" ? a.jumlah_kelas - b.jumlah_kelas : a.jumlah_santri - b.jumlah_santri;
				return arah * selisih || nama;
			});
	});
	let totalGuru = $derived(baris.filter((g) => g.guru_id).length);
	let totalKelas = $derived(baris.reduce((n, g) => n + g.jumlah_kelas, 0));
	let totalSantri = $derived(baris.reduce((n, g) => n + g.jumlah_santri, 0));

	let isiPanel = $derived.by<{ judul: string; kelas: KelasPerGuruKelas[] } | null>(() => {
		if (!dipilih) return null;
		if (dipilih === NONAKTIF) return kelasNonaktif.length ? { judul: "Kelas nonaktif yang masih berisi mahasantri", kelas: kelasNonaktif } : null;
		const g = semua.find((x) => kunci(x) === dipilih);
		return g?.jumlah_kelas ? { judul: namaLengkap(g), kelas: g.kelas } : null;
	});

	let alamat = $derived.by(() => {
		const params = new URLSearchParams();
		if (cari.trim()) params.set("q", cari.trim());
		if (dipilih) params.set("guru", dipilih);
		if (urut !== "nama") params.set("urut", urut);
		const q = params.toString();
		return "/app/kelas/per-guru" + (q ? `?${q}` : "");
	});

	// URL dan riwayat browser ikut berubah, supaya tombol kembali membuka tampilan yang sama.
	function simpanAlamat() {
		const isi = { q: cari.trim(), guru: dipilih, urut };
		router.replace({ url: alamat, props: (p: Record<string, unknown>) => ({ ...p, filters: isi }), preserveState: true, preserveScroll: true } as Parameters<typeof router.replace>[0]);
	}

	let pemicu: HTMLElement | null = null;
	async function buka(id: string, e: MouseEvent) {
		pemicu = e.currentTarget as HTMLElement;
		dipilih = id;
		simpanAlamat();
		// Dari keyboard (detail 0), fokus pindah ke panel supaya tidak perlu Tab melewati sisa tabel.
		if (e.detail !== 0) return;
		await tick();
		document.getElementById(PANEL)?.focus({ preventScroll: true });
	}
	async function tutup() {
		dipilih = "";
		simpanAlamat();
		await tick();
		pemicu?.focus({ preventScroll: true });
	}

	function urutkan(k: Kolom) {
		// Angka mulai dari yang terbanyak, nama mulai dari A.
		const bawaan = k === "nama" ? "nama" : `-${k}`;
		urut = urut === bawaan ? (menurun ? k : `-${k}`) : bawaan;
		simpanAlamat();
	}
</script>

<svelte:head><title>Kelas per Guru · Ruang Sanad</title></svelte:head>

{#snippet angka(g: KelasPerGuruBaris, nilai: number, satuan: string)}
	{#if g.jumlah_kelas}
		<button
			type="button"
			onclick={(e) => buka(kunci(g), e)}
			aria-expanded={dipilih === kunci(g)}
			aria-controls={PANEL}
			aria-label={`${count(nilai)} ${satuan}, ${namaLengkap(g)}. Lihat nama kelas dan mahasantri`}
			class="inline-flex h-11 min-w-11 items-center justify-end rounded-lg px-3 text-base font-semibold tabular-nums text-brand-700 underline decoration-gold-500/60 underline-offset-4 hover:bg-gold-100/70 hover:decoration-gold-600 dark:text-brand-300 dark:hover:bg-gold-500/10"
		>{count(nilai)}</button>
	{:else}
		<span class="inline-flex h-11 min-w-11 items-center justify-end px-3 text-base tabular-nums text-neutral-500 dark:text-neutral-400">0</span>
	{/if}
{/snippet}

<AppLayout {user} group="dashboard">
	<div class="border-b border-neutral-200/80 pt-8 dark:border-white/[0.04]">
		<div class="mx-auto max-w-6xl px-4 sm:px-6">
			<div class="mb-4 flex items-center gap-2 text-sm text-neutral-500 dark:text-neutral-400">
				<a href="/app" use:inertia class="transition-colors hover:text-brand-600 dark:hover:text-brand-400">Dashboard</a>
				<svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" aria-hidden="true"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7" /></svg>
				<span class="text-neutral-700 dark:text-neutral-300">Kelas per Guru</span>
			</div>
			<h1 class="mb-2 text-2xl font-semibold tracking-tight text-neutral-900 sm:text-3xl dark:text-white">Kelas per Guru</h1>
			<p class="mb-6 text-neutral-600 dark:text-neutral-400">Klik angka untuk melihat nama kelas dan mahasantrinya</p>
			<KelasTabs aktif="guru" />
		</div>
	</div>

	<div class="mx-auto max-w-6xl space-y-5 px-4 py-6 sm:px-6 sm:py-8">
		{#if flash?.success}<div role="status" class="rounded-2xl border border-green-500/20 bg-green-500/10 p-4 text-sm font-medium text-green-700 dark:text-green-400">{flash.success}</div>{/if}
		{#if error || flash?.error}<div role="alert" class="rounded-2xl border border-red-500/20 bg-red-500/10 p-4 text-sm font-medium text-red-700 dark:text-red-400">{error || flash?.error}</div>{/if}

		{#if santriNonaktif > 0}
			<div class="flex flex-wrap items-center gap-x-4 gap-y-3 rounded-2xl border border-amber-500/30 bg-amber-500/[0.07] p-4">
				<TriangleAlert size={20} class="mt-0.5 shrink-0 self-start text-amber-700 dark:text-amber-400" aria-hidden="true" />
				<div class="min-w-0 flex-1 basis-64">
					<p class="font-semibold text-neutral-900 dark:text-white">{count(santriNonaktif)} mahasantri masih tercatat di {count(kelasNonaktif.length)} kelas nonaktif</p>
					<p class="mt-0.5 text-sm text-neutral-600 dark:text-neutral-300">Mereka tidak masuk hitungan tabel. Pindahkan ke kelas lain, atau aktifkan lagi kelasnya.</p>
				</div>
				<button type="button" onclick={(e) => buka(NONAKTIF, e)} aria-expanded={dipilih === NONAKTIF} aria-controls={PANEL} class="min-h-11 rounded-full border border-amber-700/40 px-5 text-sm font-semibold text-amber-900 hover:bg-amber-500/10 dark:border-amber-400/40 dark:text-amber-200">Lihat daftarnya</button>
			</div>
		{/if}

		{#if data}
			<!-- Kolom kanan selalu disediakan, supaya angka tidak bergeser dari kursor saat diklik. -->
			<div class="xl:grid xl:grid-cols-[minmax(0,1fr)_26rem] xl:gap-5">
				<section class={panel + " min-w-0 self-start overflow-hidden"} aria-label="Daftar guru">
					<div class="flex flex-col gap-3 px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-5">
						<label class="relative block sm:w-72">
							<span class="sr-only">Cari nama guru</span>
							<Search size={16} class="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-neutral-500" aria-hidden="true" />
							<input type="search" bind:value={cari} onchange={simpanAlamat} placeholder="Cari nama guru" class="h-11 w-full rounded-xl border border-neutral-300 bg-white pl-10 pr-3 text-base text-neutral-900 outline-none placeholder:text-neutral-500 focus:border-gold-500 focus:ring-2 focus:ring-gold-500/35 sm:text-sm dark:border-neutral-700/80 dark:bg-neutral-925/50 dark:text-white" />
						</label>
						<p class="text-sm tabular-nums text-neutral-600 dark:text-neutral-300" aria-live="polite">{count(totalGuru)} guru · {count(totalKelas)} kelas · {count(totalSantri)} mahasantri</p>
					</div>

					<table class="w-full text-sm">
						<thead>
							<tr class="border-y border-neutral-200 bg-neutral-50/60 dark:border-white/[0.07] dark:bg-white/[0.015]">
								<th scope="col" class="hidden w-14 pl-5 text-left text-xs font-medium text-neutral-500 sm:table-cell dark:text-neutral-400">No.</th>
								{#each kolomList as k (k.id)}
									<th scope="col" aria-sort={kolomUrut === k.id ? (menurun ? "descending" : "ascending") : "none"} class={k.angka ? "text-right last:pr-1 sm:last:pr-2" : "pl-4 text-left sm:pl-2"}>
										<button type="button" onclick={() => urutkan(k.id)} class="inline-flex h-11 items-center gap-1 rounded text-xs font-medium hover:text-neutral-900 dark:hover:text-white {k.angka ? 'px-3' : ''} {kolomUrut === k.id ? 'text-neutral-900 dark:text-white' : 'text-neutral-500 dark:text-neutral-400'}">
											{#if k.angka}<span><span class="hidden sm:inline">Jumlah&nbsp;</span><span class="inline-block first-letter:uppercase sm:first-letter:normal-case">{k.label}</span></span>{:else}{k.label}{/if}
											{#if kolomUrut === k.id}{#if menurun}<ArrowDown size={13} aria-hidden="true" />{:else}<ArrowUp size={13} aria-hidden="true" />{/if}{/if}
										</button>
									</th>
								{/each}
							</tr>
						</thead>
						<tbody class="divide-y divide-neutral-100 dark:divide-white/[0.05]">
							{#each baris as g, i (g.guru_id)}
								<tr class={dipilih === kunci(g) ? "bg-gold-100/50 dark:bg-gold-500/[0.08]" : ""}>
									<td class="hidden pl-5 tabular-nums text-neutral-500 sm:table-cell dark:text-neutral-400">{g.guru_id ? i + 1 : ""}</td>
									<th scope="row" class="py-1.5 pl-4 pr-2 text-left font-medium sm:pl-2 {g.guru_id ? 'text-neutral-900 dark:text-white' : 'text-neutral-500 dark:text-neutral-400'}">
										{namaLengkap(g)}
										{#if !g.is_aktif}<span class="ml-1.5 whitespace-nowrap rounded-full bg-neutral-500/10 px-2 py-0.5 text-[11px] font-medium text-neutral-600 dark:text-neutral-300">Nonaktif</span>{/if}
									</th>
									<td class="py-1.5 text-right">{@render angka(g, g.jumlah_kelas, "kelas")}</td>
									<td class="py-1.5 pr-1 text-right sm:pr-2">{@render angka(g, g.jumlah_santri, "mahasantri")}</td>
								</tr>
							{:else}
								<tr>
									<td colspan="4" class="px-5 py-12 text-center text-neutral-600 dark:text-neutral-300">
										{#if semua.length}
											Tidak ada guru dengan nama "{cari.trim()}".
											<button type="button" class="font-semibold text-brand-700 underline dark:text-brand-300" onclick={() => { cari = ""; simpanAlamat(); }}>Hapus pencarian</button>
										{:else}
											Belum ada guru terdaftar. Guru ditambahkan oleh Koordinator Guru di menu Data Guru.
										{/if}
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
					<p class="border-t border-neutral-100 px-4 py-3 text-xs leading-relaxed text-neutral-500 sm:px-5 dark:border-white/[0.05] dark:text-neutral-400">Dihitung dari kelas aktif. Mahasantri cuti ikut dihitung.</p>
				</section>

				{#if isiPanel}
					<PanelKelasGuru id={PANEL} judul={isiPanel.judul} kelas={isiPanel.kelas} denganGuru={dipilih === NONAKTIF} kembali={alamat} onclose={tutup} />
				{:else}
					<p class="sticky top-20 hidden self-start rounded-2xl border border-dashed border-neutral-300 px-8 py-14 text-center text-sm leading-relaxed text-neutral-600 xl:block dark:border-white/[0.12] dark:text-neutral-300">Nama kelas dan mahasantri tampil di sini setelah Anda mengklik angka di tabel.</p>
				{/if}
			</div>
		{/if}
	</div>
</AppLayout>
