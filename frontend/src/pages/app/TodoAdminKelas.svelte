<script lang="ts">
	import { router } from "@inertiajs/svelte";
	import { untrack } from "svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import StatusKirimAdminKelas, { type StatusKirim } from "@components/sapa/StatusKirimAdminKelas.svelte";
	import { getCSRFToken } from "@lib/utils/csrf";
	import type { Flash, User } from "@lib/types";
	import { CalendarX2, CheckCheck, CircleAlert, ClipboardCheck, FileText, MessageCircle, PhoneCall, RotateCcw, SearchX, Send, Sparkles, UserCheck, X } from "lucide-svelte";

	interface Item {
		jenis: string;
		id: number;
		santri_id: number;
		santri_nama: string;
		kelas_id: number;
		nama_kelas: string;
		guru_nama: string;
		judul: string;
		isi: string;
		sejak: string;
		umur_menit: number;
		href: string;
		jumlah?: number;
		status_usulan?: "izin" | "sakit";
		hari_ini?: boolean;
		ditangani?: string;
		ditangani_saya?: boolean;
		bisa_kirim_ulang?: boolean;
	}
	interface Bagian {
		jenis: string;
		judul: string;
		items: Item[];
	}
	interface RaporRingkas {
		mode: string;
		uji: boolean;
		belum: number;
		periode: string;
		dijadwalkan: number;
		terkirim: number;
		batal: number;
		gagal: number;
	}
	interface Halaman {
		bagian: Bagian[];
		rapor?: RaporRingkas | null;
		ringkasan: { total: number; per_jenis: Record<string, number>; tertua_menit: number; tertua_judul: string; kontak_tercakup: number; santri_aktif: number; cakupan_kontak_persen: number; cakupan_kontak_hari: number };
		status: StatusKirim;
	}
	interface Props {
		user?: User;
		page: Halaman;
		flash?: Flash;
	}
	let props: Props = $props();
	let data = $state<Halaman>(untrack(() => props.page));
	let sibuk = $state(false);
	let pesan = $state("");
	let galat = $state("");
	let pilihKirim = $state<number[]>([]);

	const IKON: Record<string, typeof CalendarX2> = { izin: CalendarX2, pesan: MessageCircle, kirim: Send, rapor: FileText, alpa: PhoneCall, temuan: Sparkles, data_kurang: SearchX };
	const card = "rounded-xl border border-neutral-200/80 bg-white dark:border-white/[0.06] dark:bg-neutral-925/50";
	const btnGhost = "inline-flex min-h-9 items-center gap-1.5 rounded-lg border border-neutral-300 px-3 py-1.5 text-xs font-medium text-neutral-700 transition-colors hover:bg-neutral-100 active:scale-[0.97] disabled:opacity-50 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800";
	const btnPrimary = "inline-flex min-h-9 items-center gap-1.5 rounded-lg bg-brand-600 px-3 py-1.5 text-xs font-semibold text-white transition-colors hover:bg-brand-700 active:scale-[0.97] disabled:opacity-50 dark:bg-brand-500";

	function umur(m: number): string {
		if (m < 60) return `${m} mnt`;
		if (m < 60 * 24) return `${Math.floor(m / 60)} jam`;
		return `${Math.floor(m / 1440)} hari`;
	}

	async function aksi(url: string, body: unknown, ok: string) {
		sibuk = true;
		galat = "";
		pesan = "";
		try {
			const r = await fetch(url, {
				method: "POST",
				headers: { Accept: "application/json", "Content-Type": "application/json", "X-XSRF-TOKEN": getCSRFToken() },
				body: JSON.stringify(body),
			});
			const d = await r.json().catch(() => ({}));
			if (!r.ok) throw new Error(d.error ?? `HTTP ${r.status}`);
			data = d as Halaman;
			pilihKirim = pilihKirim.filter((id) => data.bagian.some((b) => b.items.some((i) => i.jenis === "kirim" && i.id === id)));
			pesan = ok;
		} catch (e) {
			galat = (e as Error).message;
		} finally {
			sibuk = false;
		}
	}

	function putuskanIzin(it: Item, a: "izin" | "sakit" | "tolak") {
		const label = a === "tolak" ? "ditolak" : `dikonfirmasi sebagai ${a}`;
		aksi(`/app/kelas/todo/izin/${it.id}`, { aksi: a }, `Izin ${it.santri_nama} ${label}`);
	}

	async function balas(it: Item) {
		galat = "";
		const r = await fetch(`/app/kelas/todo/pesan/${it.santri_id}/tangani`, {
			method: "POST",
			headers: { Accept: "application/json", "X-XSRF-TOKEN": getCSRFToken() },
		});
		if (!r.ok && r.status === 409) {
			const d = await r.json().catch(() => ({}));
			if (!confirm(`${d.error ?? "Sedang ditangani Admin lain"}. Tetap buka percakapan?`)) return;
		}
		router.visit(it.href);
	}

	function tinjau(ids: number[], a: "terkirim" | "batal") {
		const teks =
			a === "terkirim"
				? `Tandai ${ids.length} kiriman sebagai sudah sampai? Pastikan sudah dicek di WhatsApp Admin Kelas.`
				: `Batalkan ${ids.length} kiriman? Pesan tidak akan dikirim ulang.`;
		if (!confirm(teks)) return;
		aksi("/app/kelas/todo/kirim/tinjau", { ids, aksi: a }, a === "terkirim" ? "Ditandai sudah sampai" : "Kiriman dibatalkan");
	}

	function kirimUlang(it: Item) {
		if (!confirm(`Kirim ulang ke ${it.santri_nama}? Lakukan ini hanya bila sudah dicek di WhatsApp bahwa pesan pertama TIDAK sampai.`)) return;
		aksi(`/app/kelas/todo/kirim/${it.id}/ulang`, {}, "Masuk antrean kirim ulang");
	}

	function kirimRapor(it: Item) {
		if (!confirm(`Kirim rapor ${it.santri_nama} sekarang lewat WhatsApp Admin Kelas?`)) return;
		aksi(`/app/kelas/todo/rapor/${it.santri_id}/kirim`, {}, `Rapor ${it.santri_nama} masuk antrean kirim`);
	}

	const MODE_RAPOR: Record<string, string> = { mati: "Mati", uji: "Uji", aktif: "Aktif" };
	function namaPeriode(p: string): string {
		const [y, m] = p.split("-").map(Number);
		if (!y || !m) return p;
		return new Date(y, m - 1, 1).toLocaleDateString("id-ID", { month: "long", year: "numeric" });
	}

	function setSaklar(aktif: boolean) {
		router.put("/app/sapa-mahasantri/saklar", { aktif }, { preserveScroll: true, onSuccess: () => router.reload({ only: ["page"] }) });
	}
	$effect(() => {
		data = props.page;
	});

	let semuaKirim = $derived(data.bagian.find((b) => b.jenis === "kirim")?.items.map((i) => i.id) ?? []);
</script>

<svelte:head><title>Todo Admin Kelas</title></svelte:head>

<AppLayout user={props.user} group="todo-admin-kelas">
	<div class="mx-auto max-w-5xl space-y-5 px-4 py-6 sm:px-6">
		<header class="flex flex-wrap items-end justify-between gap-3">
			<div>
				<h1 class="text-xl font-semibold text-neutral-900 dark:text-white">Todo Admin Kelas</h1>
				<p class="mt-1 text-sm text-neutral-500" style="text-wrap: pretty">Semua yang perlu ditangani manusia, urut dari yang paling mendesak. Tugas hilang sendiri setelah dikerjakan.</p>
			</div>
			<dl class="flex gap-5 text-sm">
				<div><dt class="text-xs text-neutral-500">Tugas terbuka</dt><dd class="text-2xl font-semibold tabular-nums text-neutral-900 dark:text-white">{data.ringkasan.total}</dd></div>
				<div title="Santri aktif yang dikontak (sapaan, rapor, atau percakapan Admin) dalam {data.ringkasan.cakupan_kontak_hari} hari terakhir"><dt class="text-xs text-neutral-500">Cakupan kontak</dt><dd class="text-2xl font-semibold tabular-nums text-neutral-900 dark:text-white">{Math.round(data.ringkasan.cakupan_kontak_persen)}%</dd><dd class="text-xs tabular-nums text-neutral-500">{data.ringkasan.kontak_tercakup}/{data.ringkasan.santri_aktif} santri · {data.ringkasan.cakupan_kontak_hari} hari</dd></div>
				{#if data.ringkasan.tertua_menit > 0}
					<div class="max-w-56"><dt class="text-xs text-neutral-500">Tertua</dt><dd class="font-semibold tabular-nums text-neutral-900 dark:text-white">{umur(data.ringkasan.tertua_menit)}</dd><dd class="truncate text-xs text-neutral-500">{data.ringkasan.tertua_judul}</dd></div>
				{/if}
			</dl>
		</header>

		<StatusKirimAdminKelas status={data.status} busy={sibuk} onSaklar={setSaklar} />

		{#if data.rapor}
			{@const r = data.rapor}
			{@const total = r.terkirim + r.dijadwalkan + r.gagal + r.belum}
			<section class="{card} px-4 py-3" aria-label="Progres rapor bulanan">
				<div class="flex flex-wrap items-center justify-between gap-3">
					<h2 class="flex items-center gap-2 text-sm font-semibold text-neutral-900 dark:text-white">
						<FileText class="h-4 w-4 text-brand-500" />Rapor {namaPeriode(r.periode)}
						<span class="rounded-full px-2 py-0.5 text-[11px] font-semibold {r.mode === 'aktif' ? 'bg-success/15 text-success' : 'bg-neutral-200 text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300'}">Mode {MODE_RAPOR[r.mode] ?? r.mode}{r.uji ? " · nomor uji" : ""}</span>
					</h2>
					<a class={btnGhost} href="/app/sapa-mahasantri?tab=rapor">Buka pengaturan rapor</a>
				</div>
				<dl class="mt-3 grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
					<div><dt class="text-xs text-neutral-500">Terkirim</dt><dd class="text-lg font-semibold tabular-nums text-neutral-900 dark:text-white">{r.terkirim}{#if total > 0}<span class="text-xs font-normal text-neutral-500"> / {total}</span>{/if}</dd></div>
					<div><dt class="text-xs text-neutral-500">Dalam antrean</dt><dd class="text-lg font-semibold tabular-nums text-neutral-900 dark:text-white">{r.dijadwalkan}</dd></div>
					<div><dt class="text-xs text-neutral-500">Gagal</dt><dd class="text-lg font-semibold tabular-nums {r.gagal > 0 ? 'text-error' : 'text-neutral-900 dark:text-white'}">{r.gagal}</dd></div>
					<div><dt class="text-xs text-neutral-500">Belum diantrekan</dt><dd class="text-lg font-semibold tabular-nums text-neutral-900 dark:text-white">{r.belum}</dd></div>
				</dl>
				{#if r.mode !== "aktif"}<p class="mt-2 text-xs text-neutral-500">Rapor otomatis belum aktif; tidak ada rapor yang dikirim ke santri.</p>{/if}
			</section>
		{/if}

		{#if pesan}<div class="rounded-xl border border-success/20 bg-success/10 px-4 py-3 text-sm font-medium text-success" role="status">{pesan}</div>{/if}
		{#if galat}<div class="rounded-xl border border-error/20 bg-error/10 px-4 py-3 text-sm font-medium text-error" role="alert">{galat}</div>{/if}

		<nav class="flex flex-wrap gap-2" aria-label="Jenis tugas">
			{#each data.bagian as b (b.jenis)}
				{@const Ikon = IKON[b.jenis] ?? CircleAlert}
				<a href="#todo-{b.jenis}" class="inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium {data.ringkasan.per_jenis[b.jenis] ? 'border-brand-500/40 bg-brand-400/10 text-neutral-900 dark:text-white' : 'border-neutral-200 text-neutral-500 dark:border-white/[0.08]'}">
					<Ikon class="h-3.5 w-3.5" />{b.judul}<span class="tabular-nums">{data.ringkasan.per_jenis[b.jenis] ?? 0}</span>
				</a>
			{/each}
		</nav>

		{#each data.bagian as b (b.jenis)}
			{@const Ikon = IKON[b.jenis] ?? CircleAlert}
			<section id="todo-{b.jenis}" class={card} aria-label={b.judul}>
				<div class="flex flex-wrap items-center justify-between gap-3 border-b border-neutral-200/70 px-4 py-3 dark:border-white/[0.06]">
					<h2 class="flex items-center gap-2 text-sm font-semibold text-neutral-900 dark:text-white"><Ikon class="h-4 w-4 text-brand-500" />{b.judul}</h2>
					{#if b.jenis === "kirim" && b.items.length > 0}
						<div class="flex flex-wrap items-center gap-2">
							<label class="inline-flex items-center gap-1.5 text-xs text-neutral-600 dark:text-neutral-400"><input type="checkbox" class="accent-brand-600" checked={pilihKirim.length === semuaKirim.length} onchange={(e) => (pilihKirim = e.currentTarget.checked ? [...semuaKirim] : [])} />Pilih semua</label>
							<button type="button" class={btnGhost} disabled={sibuk || pilihKirim.length === 0} onclick={() => tinjau(pilihKirim, "terkirim")}><CheckCheck class="h-3.5 w-3.5" />Tandai sampai ({pilihKirim.length})</button>
							<button type="button" class={btnGhost} disabled={sibuk || pilihKirim.length === 0} onclick={() => tinjau(pilihKirim, "batal")}><X class="h-3.5 w-3.5" />Batalkan ({pilihKirim.length})</button>
						</div>
					{:else}
						<span class="text-xs tabular-nums text-neutral-500">{data.ringkasan.per_jenis[b.jenis] ?? 0}</span>
					{/if}
				</div>
				{#if b.items.length === 0}
					<p class="px-4 py-5 text-center text-sm text-neutral-500">Tidak ada tugas.</p>
				{:else}
					<ul class="divide-y divide-neutral-200/70 dark:divide-white/[0.06]">
						{#each b.items as it (it.jenis + it.id + it.judul)}
							<li class="flex flex-wrap items-start gap-3 px-4 py-3">
								{#if b.jenis === "kirim"}
									<input type="checkbox" class="mt-1 accent-brand-600" aria-label="Pilih kiriman {it.santri_nama}" checked={pilihKirim.includes(it.id)} onchange={(e) => (pilihKirim = e.currentTarget.checked ? [...pilihKirim, it.id] : pilihKirim.filter((x) => x !== it.id))} />
								{/if}
								<div class="min-w-0 flex-1">
									<p class="flex flex-wrap items-center gap-x-2 text-sm font-medium text-neutral-900 dark:text-white">
										{#if it.santri_nama}<span>{it.santri_nama}</span>{/if}
										<span class="font-normal text-neutral-600 dark:text-neutral-400">{it.judul}</span>
										{#if it.jumlah}<span class="rounded-full bg-warning/15 px-2 py-0.5 text-[11px] font-semibold tabular-nums text-neutral-800 dark:text-neutral-200">{it.jumlah}</span>{/if}
										{#if it.hari_ini}<span class="rounded-full bg-error/15 px-2 py-0.5 text-[11px] font-semibold text-error">Hari ini</span>{/if}
										{#if it.status_usulan === "sakit"}<span class="rounded-full bg-amber-400/20 px-2 py-0.5 text-[11px] font-semibold text-amber-800 dark:text-amber-300">terbaca: sakit</span>{/if}
									</p>
									{#if it.nama_kelas || it.guru_nama}
										<p class="text-xs text-neutral-500">{[it.nama_kelas, it.guru_nama && `Guru ${it.guru_nama}`].filter(Boolean).join(" · ")}{#if it.sejak} · {umur(it.umur_menit)} lalu{/if}</p>
									{/if}
									{#if it.isi}<p class="mt-1.5 whitespace-pre-line rounded-lg bg-neutral-50 px-3 py-2 text-sm text-neutral-800 dark:bg-neutral-900/60 dark:text-neutral-200">{it.isi}</p>{/if}
									{#if it.ditangani}<p class="mt-1 flex items-center gap-1 text-xs font-medium text-brand-700 dark:text-brand-300"><UserCheck class="h-3.5 w-3.5" />{it.ditangani_saya ? "Sedang Anda tangani" : `Sedang ditangani ${it.ditangani}`}</p>{/if}
								</div>
								<div class="flex flex-wrap gap-2">
									{#if b.jenis === "izin"}
										<button type="button" class={btnPrimary} disabled={sibuk} onclick={() => putuskanIzin(it, "izin")}><ClipboardCheck class="h-3.5 w-3.5" />Konfirmasi izin</button>
										<button type="button" class={btnGhost} disabled={sibuk} onclick={() => putuskanIzin(it, "sakit")}>Konfirmasi sakit</button>
										<button type="button" class={btnGhost} disabled={sibuk} onclick={() => putuskanIzin(it, "tolak")}>Tolak</button>
									{:else if b.jenis === "pesan"}
										<button type="button" class={btnPrimary} onclick={() => balas(it)}><MessageCircle class="h-3.5 w-3.5" />Balas</button>
									{:else if b.jenis === "rapor"}
										<button type="button" class={btnPrimary} disabled={sibuk} onclick={() => kirimRapor(it)}><Send class="h-3.5 w-3.5" />Kirim rapor sekarang</button>
										<a class={btnGhost} href={it.href}>Lihat rapor</a>
									{:else if b.jenis === "kirim"}
										{#if it.bisa_kirim_ulang}<button type="button" class={btnGhost} disabled={sibuk} onclick={() => kirimUlang(it)}><RotateCcw class="h-3.5 w-3.5" />Kirim ulang</button>{/if}
										{#if it.santri_id}<a class={btnGhost} href={it.href}>Buka chat</a>{/if}
									{:else}
										<a class={btnPrimary} href={it.href}>{b.jenis === "data_kurang" ? "Lengkapi" : "Buka"}</a>
									{/if}
								</div>
							</li>
						{/each}
					</ul>
				{/if}
			</section>
		{/each}
	</div>
</AppLayout>
