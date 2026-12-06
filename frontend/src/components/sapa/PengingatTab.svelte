<script lang="ts">
	import { onMount } from "svelte";
	import { inertia } from "@inertiajs/svelte";
	import { BellRing, ChevronDown, ChevronLeft, ChevronRight, CircleAlert, History, Pencil, Plus } from "lucide-svelte";
	import { getCSRFToken } from "@lib/utils/csrf";

	interface Pengaturan {
		mode: "mati" | "pilot" | "semua";
		jam_sebelum: number;
		batas_jam: number;
	}
	interface Template {
		id: number;
		nama: string;
		isi: string;
		is_aktif: boolean;
		pratinjau: string;
	}
	interface DataKurang {
		kelas_id: number;
		nama_kelas: string;
		alasan: string;
		santri_aktif: number;
	}
	interface Halaman {
		pengaturan: Pengaturan;
		template: Template[];
		variabel: string[];
		ringkasan: { tanggal: string; dijadwalkan: number; terkirim: number; batal: number; kedaluwarsa: number; gagal: number };
		data_kurang: DataKurang[];
	}

	type StatusRiwayat = "terkirim" | "menunggu" | "gagal" | "batal" | "lewat_batas";
	interface Jumlah {
		terkirim: number;
		menunggu: number;
		gagal: number;
		batal: number;
		lewat_batas: number;
	}
	interface PesanRiwayat {
		id: number;
		santri_id: number;
		santri_nama: string;
		status: StatusRiwayat;
		waktu: string;
		isi: string;
		keterangan: string;
		uji: boolean;
	}
	interface PertemuanRiwayat {
		jadwal_id: number;
		kelas_id: number;
		nama_kelas: string;
		tanggal: string;
		jam: string;
		jumlah: Jumlah;
		pesan: PesanRiwayat[];
	}
	interface Riwayat {
		tanggal: string;
		jumlah: Jumlah;
		pertemuan: PertemuanRiwayat[];
		terpotong: boolean;
	}

	const MODE = [
		{ id: "mati", label: "Mati", info: "Tidak ada pengingat dikirim." },
		{ id: "pilot", label: "Pilot", info: "Hanya kelas yang dicentang \"Ikut pilot pengingat\" di detail kelas." },
		{ id: "semua", label: "Semua kelas", info: "Setiap santri aktif di semua kelas aktif." },
	] as const;
	const ALASAN: Record<string, string> = {
		link_zoom_kosong: "Link Zoom belum diisi",
		jadwal_rutin_kosong: "Belum ada jadwal rutin",
		link_zoom_dan_jadwal_kosong: "Link Zoom dan jadwal rutin kosong",
	};
	const card = "rounded-xl border border-neutral-200/80 bg-white dark:border-white/[0.06] dark:bg-neutral-925/50";
	const field = "w-full rounded-lg border border-neutral-300 bg-neutral-50 px-3 py-2 text-sm text-neutral-900 focus:border-brand-500 focus:outline-none focus:ring-2 focus:ring-brand-400/30 dark:border-neutral-700/80 dark:bg-neutral-900/60 dark:text-white";
	const labelCls = "block text-xs font-medium text-neutral-600 dark:text-neutral-400";
	const btnGhost = "inline-flex min-h-11 items-center justify-center gap-1.5 rounded-lg border border-neutral-300 px-3 py-1.5 text-xs sm:min-h-9 font-medium text-neutral-700 transition-colors hover:bg-neutral-100 active:scale-[0.97] disabled:opacity-50 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800";
	const btnPrimary = "inline-flex min-h-11 items-center justify-center gap-1.5 rounded-lg bg-brand-600 px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-brand-700 active:scale-[0.97] disabled:opacity-50 dark:bg-brand-500";
	const meta = "text-[11px] font-medium uppercase tracking-wider text-neutral-500";

	let data = $state<Halaman | null>(null);
	let memuat = $state(true);
	let galat = $state("");
	let pesan = $state("");
	let sibuk = $state(false);
	let form = $state<Pengaturan>({ mode: "mati", jam_sebelum: 4, batas_jam: 1 });

	async function api(url: string, init: RequestInit = {}): Promise<Halaman> {
		const r = await fetch(url, {
			...init,
			headers: { Accept: "application/json", "Content-Type": "application/json", "X-XSRF-TOKEN": getCSRFToken(), ...(init.headers ?? {}) },
		});
		const d = await r.json().catch(() => ({}));
		if (!r.ok) throw new Error(d.error ?? `HTTP ${r.status}`);
		return d as Halaman;
	}
	function pakai(d: Halaman) {
		data = d;
		form = { ...d.pengaturan };
	}
	async function muat() {
		memuat = true;
		galat = "";
		try {
			pakai(await api("/app/pengingat"));
		} catch (e) {
			galat = (e as Error).message;
		} finally {
			memuat = false;
		}
	}
	async function kirim(url: string, method: string, body: unknown, ok: string, after?: () => void) {
		sibuk = true;
		galat = "";
		pesan = "";
		try {
			pakai(await api(url, { method, body: JSON.stringify(body) }));
			pesan = ok;
			after?.();
		} catch (e) {
			galat = (e as Error).message;
		} finally {
			sibuk = false;
		}
	}
	function simpanPengaturan(e: Event) {
		e.preventDefault();
		if (form.mode === "semua" && data?.pengaturan.mode !== "semua" && !confirm("Kirim pengingat ke SEMUA santri aktif di semua kelas? Pastikan pilot sudah berjalan baik.")) return;
		kirim("/app/pengingat/pengaturan", "PUT", { mode: form.mode, jam_sebelum: Number(form.jam_sebelum), batas_jam: Number(form.batas_jam) }, "Pengaturan pengingat disimpan");
	}

	// --- templates -----------------------------------------------------------------
	let edit = $state<number | null>(null); // 0 = new
	let tpl = $state({ nama: "", isi: "", is_aktif: true });
	let area = $state<HTMLTextAreaElement | null>(null);
	function mulai(t?: Template) {
		edit = t ? t.id : 0;
		tpl = t ? { nama: t.nama, isi: t.isi, is_aktif: t.is_aktif } : { nama: "", isi: "", is_aktif: true };
		queueMicrotask(() => area?.focus());
	}
	function sisipkan(v: string) {
		if (!area) {
			tpl.isi += v;
			return;
		}
		const a = area.selectionStart, b = area.selectionEnd;
		tpl.isi = tpl.isi.slice(0, a) + v + tpl.isi.slice(b);
		queueMicrotask(() => {
			area?.focus();
			area?.setSelectionRange(a + v.length, a + v.length);
		});
	}
	let tanpaJam = $derived(tpl.isi.trim() !== "" && !tpl.isi.includes("{jam}"));
	function simpanTemplate(e: Event) {
		e.preventDefault();
		const url = edit ? `/app/pengingat/template/${edit}` : "/app/pengingat/template";
		kirim(url, edit ? "PUT" : "POST", tpl, "Template disetujui dan disimpan", () => (edit = null));
	}
	function toggle(t: Template) {
		kirim(`/app/pengingat/template/${t.id}`, "PUT", { nama: t.nama, isi: t.isi, is_aktif: !t.is_aktif }, t.is_aktif ? "Template dinonaktifkan" : "Template diaktifkan");
	}

	// --- history ------------------------------------------------------------------
	const STATUS_RIWAYAT: { id: StatusRiwayat | "semua"; label: string; cls: string }[] = [
		{ id: "terkirim", label: "Terkirim", cls: "text-success" },
		{ id: "menunggu", label: "Menunggu", cls: "text-neutral-500" },
		{ id: "gagal", label: "Gagal", cls: "text-error" },
		{ id: "batal", label: "Dibatalkan", cls: "text-neutral-500" },
		{ id: "lewat_batas", label: "Lewat batas", cls: "text-warning" },
		{ id: "semua", label: "Semua", cls: "" },
	];
	const LABEL_STATUS = Object.fromEntries(STATUS_RIWAYAT.map((x) => [x.id, x])) as Record<StatusRiwayat, (typeof STATUS_RIWAYAT)[number]>;

	let riwayat = $state<Riwayat | null>(null);
	let tglRiwayat = $state("");
	let memuatRiwayat = $state(false);
	let galatRiwayat = $state("");
	let filterRiwayat = $state<StatusRiwayat | "semua">("terkirim");
	let terbuka = $state<Record<string, boolean>>({});
	let bukaIsi = $state<number | null>(null);

	function kunciPertemuan(p: PertemuanRiwayat) {
		return `${p.jadwal_id}|${p.tanggal}|${p.jam}`;
	}
	function geserTanggal(iso: string, hari: number) {
		const d = new Date(iso + "T12:00:00Z");
		d.setUTCDate(d.getUTCDate() + hari);
		return d.toISOString().slice(0, 10);
	}
	function tanggalPertemuan(iso: string) {
		if (!iso) return "";
		return new Date(iso + "T00:00:00+07:00").toLocaleDateString("id-ID", { weekday: "short", day: "numeric", month: "short", timeZone: "Asia/Jakarta" });
	}
	function tanggalJudul(iso: string) {
		return new Date(iso + "T00:00:00+07:00").toLocaleDateString("id-ID", { weekday: "long", day: "numeric", month: "long", year: "numeric", timeZone: "Asia/Jakarta" });
	}
	async function muatRiwayat(tgl = tglRiwayat) {
		memuatRiwayat = true;
		galatRiwayat = "";
		try {
			const r = await fetch(`/app/pengingat/riwayat${tgl ? `?tanggal=${encodeURIComponent(tgl)}` : ""}`, { headers: { Accept: "application/json" } });
			const d = await r.json().catch(() => ({}));
			if (!r.ok) throw new Error(d.error ?? `HTTP ${r.status}`);
			riwayat = d as Riwayat;
			tglRiwayat = riwayat.tanggal;
			terbuka = riwayat.pertemuan.length === 1 ? { [kunciPertemuan(riwayat.pertemuan[0])]: true } : {};
			bukaIsi = null;
		} catch (e) {
			galatRiwayat = (e as Error).message;
		} finally {
			memuatRiwayat = false;
		}
	}
	let hariIni = $derived(data?.ringkasan.tanggal ?? "");
	let pertemuanTampil = $derived(
		(riwayat?.pertemuan ?? [])
			.map((p) => ({ ...p, pesanTampil: filterRiwayat === "semua" ? p.pesan : p.pesan.filter((m) => m.status === filterRiwayat) }))
			.filter((p) => p.pesanTampil.length > 0),
	);
	function jumlahFilter(id: StatusRiwayat | "semua") {
		if (!riwayat) return 0;
		const j = riwayat.jumlah;
		return id === "semua" ? j.terkirim + j.menunggu + j.gagal + j.batal + j.lewat_batas : j[id];
	}

	onMount(() => {
		muat();
		muatRiwayat();
	});
</script>

{#if memuat && !data}
	<div class="{card} px-4 py-10 text-center text-sm text-neutral-500">Memuat pengingat…</div>
{:else if !data}
	<div class="rounded-xl border border-error/20 bg-error/10 px-4 py-3 text-sm text-error">{galat || "Gagal memuat pengingat."} <button type="button" class="underline" onclick={muat}>Coba lagi</button></div>
{:else}
	<div class="space-y-5">
		{#if pesan}<div class="rounded-xl border border-success/20 bg-success/10 px-4 py-3 text-sm font-medium text-success" role="status">{pesan}</div>{/if}
		{#if galat}<div class="rounded-xl border border-error/20 bg-error/10 px-4 py-3 text-sm font-medium text-error" role="alert">{galat}</div>{/if}

		<!-- Today's reminders -->
		<section class="{card} p-4 sm:p-5" aria-label="Pengingat hari ini">
			<p class={meta}>Pengingat hari ini · {data.ringkasan.tanggal}</p>
			<dl class="mt-3 grid grid-cols-3 gap-x-3 gap-y-4 text-sm sm:grid-cols-5">
				<div><dt class="text-xs text-neutral-500">Menunggu kirim</dt><dd class="mt-0.5 text-xl font-semibold tabular-nums sm:text-2xl text-neutral-900 dark:text-white">{data.ringkasan.dijadwalkan}</dd></div>
				<div><dt class="text-xs text-neutral-500">Terkirim</dt><dd class="mt-0.5 text-xl font-semibold tabular-nums sm:text-2xl text-neutral-900 dark:text-white">{data.ringkasan.terkirim}</dd></div>
				<div><dt class="text-xs text-neutral-500">Dibatalkan</dt><dd class="mt-0.5 text-xl font-semibold tabular-nums sm:text-2xl text-neutral-900 dark:text-white">{data.ringkasan.batal}</dd></div>
				<div><dt class="text-xs text-neutral-500">Lewat batas</dt><dd class="mt-0.5 text-xl font-semibold tabular-nums sm:text-2xl {data.ringkasan.kedaluwarsa ? 'text-warning' : 'text-neutral-900 dark:text-white'}">{data.ringkasan.kedaluwarsa}</dd></div>
				<div><dt class="text-xs text-neutral-500">Gagal / tidak pasti</dt><dd class="mt-0.5 text-xl font-semibold tabular-nums sm:text-2xl {data.ringkasan.gagal ? 'text-error' : 'text-neutral-900 dark:text-white'}">{data.ringkasan.gagal}</dd></div>
			</dl>
			<p class="mt-3 text-xs text-neutral-500" style="text-wrap: pretty">Dibatalkan biasanya karena jadwal dibatalkan/dipindah, santri cuti atau pindah kelas. Kelas yang mulai sebelum jam 07.00 diingatkan pukul 20.00–21.30 malam sebelumnya.</p>
		</section>

		<!-- History: one day's reminders, grouped per meeting -->
		<section class={card} aria-labelledby="riwayat-judul">
			<header class="space-y-3 border-b border-neutral-200/70 p-4 dark:border-white/[0.06]">
				<div class="flex flex-wrap items-center justify-between gap-3">
					<div class="min-w-0">
						<h2 id="riwayat-judul" class="flex items-center gap-2 text-sm font-semibold text-neutral-900 dark:text-white"><History class="h-4 w-4 text-brand-500" />Riwayat pengingat</h2>
						<p class="mt-0.5 text-xs text-neutral-500">{tglRiwayat ? tanggalJudul(tglRiwayat) : "Memuat…"}</p>
					</div>
					<div class="flex w-full items-center gap-1.5 sm:w-auto">
						<button type="button" class="{btnGhost} w-11 shrink-0 px-0 sm:w-9" aria-label="Hari sebelumnya" disabled={memuatRiwayat || !tglRiwayat} onclick={() => muatRiwayat(geserTanggal(tglRiwayat, -1))}><ChevronLeft class="h-4 w-4" /></button>
						<input type="date" class="{field} min-h-11 flex-1 py-1.5 sm:min-h-9 sm:w-40 sm:flex-none" aria-label="Tanggal riwayat" max={hariIni ? geserTanggal(hariIni, 2) : undefined} bind:value={tglRiwayat} onchange={() => tglRiwayat && muatRiwayat(tglRiwayat)} />
						<button type="button" class="{btnGhost} w-11 shrink-0 px-0 sm:w-9" aria-label="Hari berikutnya" disabled={memuatRiwayat || !tglRiwayat || (!!hariIni && tglRiwayat >= geserTanggal(hariIni, 2))} onclick={() => muatRiwayat(geserTanggal(tglRiwayat, 1))}><ChevronRight class="h-4 w-4" /></button>
						{#if hariIni && tglRiwayat !== hariIni}
							<button type="button" class="{btnGhost} shrink-0" disabled={memuatRiwayat} onclick={() => muatRiwayat(hariIni)}>Hari ini</button>
						{/if}
					</div>
				</div>
				<div class="-mx-4 flex gap-1.5 overflow-x-auto px-4 pb-0.5 [scrollbar-width:none]" role="radiogroup" aria-label="Status pesan">
					{#each STATUS_RIWAYAT as f (f.id)}
						<button type="button" role="radio" aria-checked={filterRiwayat === f.id} class="inline-flex min-h-11 shrink-0 items-center gap-1.5 rounded-full border px-3 text-xs font-medium transition-colors sm:min-h-9 {filterRiwayat === f.id ? 'border-brand-500 bg-brand-400/10 text-neutral-900 dark:text-white' : 'border-neutral-200/80 text-neutral-600 hover:bg-neutral-50 dark:border-white/[0.08] dark:text-neutral-400 dark:hover:bg-white/[0.03]'}" onclick={() => (filterRiwayat = f.id)}>
							{f.label}<span class="tabular-nums {jumlahFilter(f.id) && f.id === 'gagal' ? 'text-error' : 'text-neutral-500'}">{jumlahFilter(f.id)}</span>
						</button>
					{/each}
				</div>
			</header>

			{#if galatRiwayat}
				<p class="px-4 py-6 text-center text-sm text-error">{galatRiwayat} <button type="button" class="underline" onclick={() => muatRiwayat()}>Coba lagi</button></p>
			{:else if !riwayat}
				<p class="px-4 py-8 text-center text-sm text-neutral-500">Memuat riwayat…</p>
			{:else if pertemuanTampil.length === 0}
				<p class="px-4 py-8 text-center text-sm text-neutral-500 {memuatRiwayat ? 'opacity-60' : ''}">
					{jumlahFilter("semua") === 0 ? "Tidak ada pengingat yang dijadwalkan kirim di tanggal ini." : `Tidak ada pesan berstatus "${STATUS_RIWAYAT.find((x) => x.id === filterRiwayat)?.label.toLowerCase()}" di tanggal ini.`}
				</p>
			{:else}
				<ul class="divide-y divide-neutral-200/70 dark:divide-white/[0.06] {memuatRiwayat ? 'opacity-60' : ''}">
					{#each pertemuanTampil as pt (kunciPertemuan(pt))}
						{@const k = kunciPertemuan(pt)}
						{@const buka = !!terbuka[k]}
						<li>
							<button type="button" class="flex min-h-11 w-full items-start gap-3 px-4 py-3 text-left transition-colors hover:bg-neutral-50 dark:hover:bg-white/[0.03]" aria-expanded={buka} onclick={() => (terbuka[k] = !buka)}>
								<span class="min-w-0 flex-1">
									<span class="block truncate text-sm font-semibold text-neutral-900 dark:text-white">{pt.nama_kelas}</span>
									<span class="mt-0.5 block text-xs text-neutral-500">Kelas {tanggalPertemuan(pt.tanggal)} · {pt.jam}</span>
									<span class="mt-1.5 flex flex-wrap gap-x-3 gap-y-1 text-xs tabular-nums">
										{#each STATUS_RIWAYAT as f (f.id)}
											{#if f.id !== "semua" && pt.jumlah[f.id]}<span class={f.cls}>{pt.jumlah[f.id]} {f.label.toLowerCase()}</span>{/if}
										{/each}
									</span>
								</span>
								<ChevronDown class="mt-0.5 h-4 w-4 shrink-0 text-neutral-400 transition-transform duration-200 {buka ? 'rotate-180' : ''}" />
							</button>
							{#if buka}
								<ul class="divide-y divide-neutral-200/60 border-t border-neutral-200/60 bg-neutral-50/60 dark:divide-white/[0.05] dark:border-white/[0.05] dark:bg-white/[0.02]">
									{#each pt.pesanTampil as m (m.id)}
										{@const st = LABEL_STATUS[m.status]}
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
												<p class="shrink-0 text-right text-xs font-medium {st.cls}">{st.label}<span class="block font-normal tabular-nums text-neutral-500">{m.status === "menunggu" ? `mulai ${m.waktu}` : m.waktu}</span></p>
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
				{#if riwayat.terpotong}<p class="border-t border-neutral-200/70 px-4 py-2.5 text-xs text-warning dark:border-white/[0.06]">Daftar dipotong di 3.000 pesan pertama.</p>{/if}
			{/if}
			<p class="border-t border-neutral-200/70 px-4 py-2.5 text-xs text-neutral-500 dark:border-white/[0.06]" style="text-wrap: pretty">Dikelompokkan menurut jadwal kirim di tanggal ini. Pengingat kelas sebelum 07.00 dikirim malam sebelumnya, jadi tercatat di tanggal sebelumnya. Isi pesan yang belum terkirim masih bisa berubah sebelum dikirim.</p>
		</section>

		<!-- Settings -->
		<form class="{card} space-y-4 p-4 sm:p-5" onsubmit={simpanPengaturan}>
			<fieldset>
				<legend class="text-sm font-semibold text-neutral-900 dark:text-white">Pengingat japri sebelum kelas</legend>
				<div class="mt-3 grid gap-2 sm:grid-cols-3" role="radiogroup">
					{#each MODE as m (m.id)}
						<label class="flex min-h-11 cursor-pointer flex-col gap-0.5 rounded-lg border px-3 py-2.5 text-sm transition-colors {form.mode === m.id ? 'border-brand-500 bg-brand-400/10' : 'border-neutral-200/80 hover:bg-neutral-50 dark:border-white/[0.08] dark:hover:bg-white/[0.03]'}">
							<span class="flex items-center gap-2 font-medium text-neutral-900 dark:text-white"><input type="radio" name="mode-pengingat" value={m.id} bind:group={form.mode} class="accent-brand-600" />{m.label}</span>
							<span class="text-xs text-neutral-500">{m.info}</span>
						</label>
					{/each}
				</div>
			</fieldset>
			<div class="grid gap-4 sm:grid-cols-2">
				<label class={labelCls}>Mulai kirim (jam sebelum kelas)<input type="number" min="2" max="8" class="{field} mt-1 tabular-nums" bind:value={form.jam_sebelum} /></label>
				<label class={labelCls}>Batas kirim (jam sebelum kelas)<input type="number" min="0" max="3" class="{field} mt-1 tabular-nums" bind:value={form.batas_jam} /></label>
			</div>
			<p class="text-xs text-neutral-500" style="text-wrap: pretty">Contoh: kelas 19.30 dengan nilai {form.jam_sebelum || "–"} dan {form.batas_jam ?? "–"} → dikirim mulai {form.jam_sebelum ? `${String(19 - Number(form.jam_sebelum)).padStart(2, "0")}.30` : "–"}, tidak dikirim lagi setelah {`${String(19 - Number(form.batas_jam || 0)).padStart(2, "0")}.30`}. Pengingat yang lewat batas dihitung "lewat batas", bukan dikirim terlambat.</p>
			<div class="flex justify-end"><button type="submit" class="{btnPrimary} w-full sm:w-auto" disabled={sibuk}>Simpan pengaturan</button></div>
		</form>

		<!-- Missing data -->
		<section class={card} aria-label="Kelas dengan data kurang">
			<div class="flex items-center justify-between gap-3 border-b border-neutral-200/70 px-4 py-3 dark:border-white/[0.06]">
				<p class="text-sm font-semibold text-neutral-900 dark:text-white">Data kurang</p>
				<span class="text-xs tabular-nums text-neutral-500">{data.data_kurang.length} kelas</span>
			</div>
			{#if data.data_kurang.length === 0}
				<p class="px-4 py-6 text-center text-sm text-neutral-500">Semua kelas{data.pengaturan.mode === "pilot" ? " pilot" : ""} punya link Zoom dan jadwal rutin.</p>
			{:else}
				<ul class="divide-y divide-neutral-200/70 dark:divide-white/[0.06]">
					{#each data.data_kurang as d (d.kelas_id)}
						<li class="flex items-center justify-between gap-3 px-4 py-3">
							<div class="min-w-0">
								<p class="truncate text-sm font-medium text-neutral-900 dark:text-white">{d.nama_kelas}</p>
								<p class="flex items-center gap-1.5 text-xs text-neutral-500"><CircleAlert class="h-3.5 w-3.5 text-warning" />{ALASAN[d.alasan] ?? d.alasan} · {d.santri_aktif} santri aktif</p>
							</div>
							<a class="{btnGhost} shrink-0" href="/app/kelas/{d.kelas_id}" use:inertia>Lengkapi</a>
						</li>
					{/each}
				</ul>
				<p class="border-t border-neutral-200/70 px-4 py-2.5 text-xs text-neutral-500 dark:border-white/[0.06]">Tanpa link, pengingat tetap terkirim dengan tulisan "(link ada di grup kelas)". Tanpa jadwal rutin, pengingat hanya untuk pertemuan yang dijadwalkan manual.</p>
			{/if}
		</section>

		<!-- Templates -->
		<section class="space-y-3">
			<div class="flex flex-wrap items-center justify-between gap-3">
				<p class="max-w-2xl text-xs text-neutral-500">Template aktif dipakai bergiliran per santri. Menyimpan template berarti Admin Kelas menyetujui isinya.</p>
				<button type="button" class={btnGhost} onclick={() => mulai()}><Plus class="h-4 w-4" />Template baru</button>
			</div>
			{#if edit !== null}
				<form class="{card} space-y-3 p-4 sm:p-5" onsubmit={simpanTemplate}>
					<label class={labelCls}>Nama<input class="{field} mt-1" bind:value={tpl.nama} maxlength="60" required /></label>
					<label class={labelCls}>Isi pesan<textarea bind:this={area} rows="6" class="{field} mt-1" bind:value={tpl.isi} aria-describedby="tpl-variabel" required></textarea></label>
					<div id="tpl-variabel" class="flex flex-wrap gap-1.5">
						{#each data.variabel as v (v)}
							<button type="button" class="min-h-9 rounded-md border border-neutral-300 px-2.5 py-1 font-mono text-[11px] text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800" onclick={() => sisipkan(v)}>{v}</button>
						{/each}
					</div>
					{#if tanpaJam}<p class="text-xs font-medium text-error">Template pengingat wajib memuat {"{jam}"}.</p>{/if}
					<label class="inline-flex min-h-11 items-center gap-2 text-sm text-neutral-800 dark:text-neutral-200"><input type="checkbox" class="h-4 w-4 accent-brand-600" bind:checked={tpl.is_aktif} />Aktif</label>
					<div class="flex justify-end gap-2">
						<button type="button" class={btnGhost} onclick={() => (edit = null)}>Batal</button>
						<button type="submit" class={btnPrimary} disabled={sibuk || tanpaJam}>Setujui &amp; simpan</button>
					</div>
				</form>
			{/if}
			<ul class="grid gap-3 md:grid-cols-2">
				{#each data.template as t (t.id)}
					<li class="{card} flex flex-col p-4 {t.is_aktif ? '' : 'opacity-60'}">
						<div class="flex items-start justify-between gap-2">
							<p class="flex items-center gap-2 text-sm font-semibold text-neutral-900 dark:text-white"><BellRing class="h-4 w-4 text-brand-500" />{t.nama}</p>
							<span class="rounded-full px-2 py-0.5 text-[11px] font-semibold {t.is_aktif ? 'bg-success/15 text-success' : 'bg-neutral-200 text-neutral-600 dark:bg-neutral-800 dark:text-neutral-400'}">{t.is_aktif ? "Aktif" : "Nonaktif"}</span>
						</div>
						<p class="mt-3 whitespace-pre-line rounded-lg bg-neutral-50 p-3 text-sm leading-relaxed text-neutral-800 dark:bg-neutral-900/60 dark:text-neutral-200">{t.pratinjau}</p>
						<div class="mt-3 flex flex-wrap gap-2">
							<button type="button" class={btnGhost} onclick={() => mulai(t)}><Pencil class="h-3.5 w-3.5" />Ubah</button>
							<button type="button" class={btnGhost} disabled={sibuk} onclick={() => toggle(t)}>{t.is_aktif ? "Nonaktifkan" : "Aktifkan"}</button>
						</div>
					</li>
				{/each}
			</ul>
		</section>
	</div>
{/if}
