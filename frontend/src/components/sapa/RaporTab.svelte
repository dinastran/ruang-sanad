<script lang="ts">
	import { onMount } from "svelte";
	import { ChevronLeft, ChevronRight, FileText, Pencil, Plus } from "lucide-svelte";
	import RiwayatKirim, { type GrupRiwayat, type JumlahRiwayat, type PesanRiwayat } from "./RiwayatKirim.svelte";
	import { getCSRFToken } from "@lib/utils/csrf";

	interface Pengaturan {
		mode: "mati" | "aktif";
		uji: boolean;
		kuota_harian: number;
	}
	interface Template {
		id: number;
		nama: string;
		isi: string;
		is_aktif: boolean;
		pratinjau: string;
	}
	interface Halaman {
		pengaturan: Pengaturan;
		template: Template[];
		variabel: string[];
		ringkasan: { periode: string; dijadwalkan: number; terkirim: number; batal: number; gagal: number };
		no_uji_ada: boolean;
	}

	interface Riwayat {
		periode: string;
		jumlah: JumlahRiwayat;
		kelas: { kelas_id: number; nama_kelas: string; jumlah: JumlahRiwayat; pesan: PesanRiwayat[] }[];
		terpotong: boolean;
	}

	const BULAN = ["Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"];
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
	let form = $state<Pengaturan>({ mode: "mati", uji: false, kuota_harian: 100 });

	function namaPeriode(p: string) {
		const [y, m] = p.split("-");
		return BULAN[Number(m) - 1] ? `${BULAN[Number(m) - 1]} ${y}` : p;
	}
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
			pakai(await api("/app/rapor-otomatis"));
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
		if (form.mode === "aktif" && !form.uji && (data?.pengaturan.mode !== "aktif" || data?.pengaturan.uji) && !confirm("Kirim rapor bulanan ke semua santri aktif yang layak? Pastikan template sudah dicek lewat mode uji.")) return;
		kirim("/app/rapor-otomatis/pengaturan", "PUT", { mode: form.mode, uji: form.uji, kuota_harian: Number(form.kuota_harian) }, "Pengaturan rapor disimpan");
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
	let tanpaPeriode = $derived(tpl.isi.trim() !== "" && !tpl.isi.includes("{periode}"));
	function simpanTemplate(e: Event) {
		e.preventDefault();
		const url = edit ? `/app/rapor-otomatis/template/${edit}` : "/app/rapor-otomatis/template";
		kirim(url, edit ? "PUT" : "POST", tpl, "Template disetujui dan disimpan", () => (edit = null));
	}
	function toggle(t: Template) {
		kirim(`/app/rapor-otomatis/template/${t.id}`, "PUT", { nama: t.nama, isi: t.isi, is_aktif: !t.is_aktif }, t.is_aktif ? "Template dinonaktifkan" : "Template diaktifkan");
	}

	// --- history (per report period) ----------------------------------------------
	let riwayat = $state<Riwayat | null>(null);
	let periodeRiwayat = $state("");
	let memuatRiwayat = $state(false);
	let galatRiwayat = $state("");
	let periodeTerbaru = $derived(data?.ringkasan.periode ?? "");

	function geserBulan(p: string, n: number) {
		const [y, m] = p.split("-").map(Number);
		const d = new Date(Date.UTC(y, m - 1 + n, 1));
		return d.toISOString().slice(0, 7);
	}
	async function muatRiwayat(periode = periodeRiwayat) {
		memuatRiwayat = true;
		galatRiwayat = "";
		try {
			const r = await fetch(`/app/rapor-otomatis/riwayat${periode ? `?periode=${encodeURIComponent(periode)}` : ""}`, { headers: { Accept: "application/json" } });
			const d = await r.json().catch(() => ({}));
			if (!r.ok) throw new Error(d.error ?? `HTTP ${r.status}`);
			riwayat = d as Riwayat;
			periodeRiwayat = riwayat.periode;
		} catch (e) {
			galatRiwayat = (e as Error).message;
		} finally {
			memuatRiwayat = false;
		}
	}
	let grupRiwayat = $derived<GrupRiwayat[] | null>(
		riwayat?.kelas.map((k) => ({ key: String(k.kelas_id), judul: k.nama_kelas, sub: "", jumlah: k.jumlah, pesan: k.pesan })) ?? null,
	);

	onMount(() => {
		muat();
		muatRiwayat();
	});
</script>

{#if memuat && !data}
	<div class="{card} px-4 py-10 text-center text-sm text-neutral-500">Memuat rapor…</div>
{:else if !data}
	<div class="rounded-xl border border-error/20 bg-error/10 px-4 py-3 text-sm text-error">{galat || "Gagal memuat rapor."} <button type="button" class="underline" onclick={muat}>Coba lagi</button></div>
{:else}
	<div class="space-y-5">
		{#if pesan}<div class="rounded-xl border border-success/20 bg-success/10 px-4 py-3 text-sm font-medium text-success" role="status">{pesan}</div>{/if}
		{#if galat}<div class="rounded-xl border border-error/20 bg-error/10 px-4 py-3 text-sm font-medium text-error" role="alert">{galat}</div>{/if}

		<section class="{card} p-4 sm:p-5" aria-label="Rapor periode ini">
			<p class={meta}>Rapor {namaPeriode(data.ringkasan.periode)}</p>
			<dl class="mt-3 grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
				<div><dt class="text-xs text-neutral-500">Menunggu kirim</dt><dd class="text-2xl font-semibold tabular-nums text-neutral-900 dark:text-white">{data.ringkasan.dijadwalkan}</dd></div>
				<div><dt class="text-xs text-neutral-500">Terkirim</dt><dd class="text-2xl font-semibold tabular-nums text-neutral-900 dark:text-white">{data.ringkasan.terkirim}</dd></div>
				<div><dt class="text-xs text-neutral-500">Dibatalkan</dt><dd class="text-2xl font-semibold tabular-nums text-neutral-900 dark:text-white">{data.ringkasan.batal}</dd></div>
				<div><dt class="text-xs text-neutral-500">Gagal / tidak pasti</dt><dd class="text-2xl font-semibold tabular-nums {data.ringkasan.gagal ? 'text-error' : 'text-neutral-900 dark:text-white'}">{data.ringkasan.gagal}</dd></div>
			</dl>
			<p class="mt-3 text-xs text-neutral-500" style="text-wrap: pretty">Mulai tanggal 1, rapor bulan lalu diantrekan di jam kirim sapaan sampai jatah harian, sisanya bergeser ke hari berikut. Dilewati: santri tanpa pertemuan bulan itu, yang mendaftar setelah tanggal 20, atau yang rapornya sudah dikirim guru.</p>
		</section>

		<RiwayatKirim
			judul="Riwayat rapor"
			subjudul={periodeRiwayat ? `Rapor ${namaPeriode(periodeRiwayat)}` : "Memuat…"}
			grup={grupRiwayat}
			jumlah={riwayat?.jumlah ?? null}
			terpotong={riwayat?.terpotong}
			memuat={memuatRiwayat}
			galat={galatRiwayat}
			onUlang={() => muatRiwayat()}
			teksKosong="Belum ada rapor untuk periode ini."
			catatan="Dikelompokkan menurut kelas santri saat ini. Rapor satu periode dikirim bertahap mulai tanggal 1 bulan berikutnya, jadi tanggal kirim ikut ditampilkan."
			tampilTanggal
		>
			{#snippet navigasi()}
				<button type="button" class="{btnGhost} w-11 shrink-0 px-0 sm:w-9" aria-label="Bulan sebelumnya" disabled={memuatRiwayat || !periodeRiwayat} onclick={() => muatRiwayat(geserBulan(periodeRiwayat, -1))}><ChevronLeft class="h-4 w-4" /></button>
				<input type="month" class="{field} min-h-11 flex-1 py-1.5 sm:min-h-9 sm:w-44 sm:flex-none" aria-label="Periode rapor" max={periodeTerbaru || undefined} bind:value={periodeRiwayat} onchange={() => periodeRiwayat && muatRiwayat(periodeRiwayat)} />
				<button type="button" class="{btnGhost} w-11 shrink-0 px-0 sm:w-9" aria-label="Bulan berikutnya" disabled={memuatRiwayat || !periodeRiwayat || (!!periodeTerbaru && periodeRiwayat >= periodeTerbaru)} onclick={() => muatRiwayat(geserBulan(periodeRiwayat, 1))}><ChevronRight class="h-4 w-4" /></button>
				{#if periodeTerbaru && periodeRiwayat !== periodeTerbaru}
					<button type="button" class="{btnGhost} shrink-0" disabled={memuatRiwayat} onclick={() => muatRiwayat(periodeTerbaru)}>Terbaru</button>
				{/if}
			{/snippet}
		</RiwayatKirim>

		<form class="{card} space-y-4 p-4 sm:p-5" onsubmit={simpanPengaturan}>
			<fieldset>
				<legend class="text-sm font-semibold text-neutral-900 dark:text-white">Rapor bulanan otomatis</legend>
				<div class="mt-3 grid gap-2 sm:grid-cols-2" role="radiogroup">
					<label class="flex min-h-11 cursor-pointer flex-col gap-0.5 rounded-lg border px-3 py-2.5 text-sm transition-colors {form.mode === 'mati' ? 'border-brand-500 bg-brand-400/10' : 'border-neutral-200/80 hover:bg-neutral-50 dark:border-white/[0.08] dark:hover:bg-white/[0.03]'}">
						<span class="flex items-center gap-2 font-medium text-neutral-900 dark:text-white"><input type="radio" name="mode-rapor" value="mati" bind:group={form.mode} class="accent-brand-600" />Mati</span>
						<span class="text-xs text-neutral-500">Tidak ada rapor dikirim.</span>
					</label>
					<label class="flex min-h-11 cursor-pointer flex-col gap-0.5 rounded-lg border px-3 py-2.5 text-sm transition-colors {form.mode === 'aktif' ? 'border-brand-500 bg-brand-400/10' : 'border-neutral-200/80 hover:bg-neutral-50 dark:border-white/[0.08] dark:hover:bg-white/[0.03]'}">
						<span class="flex items-center gap-2 font-medium text-neutral-900 dark:text-white"><input type="radio" name="mode-rapor" value="aktif" bind:group={form.mode} class="accent-brand-600" />Aktif</span>
						<span class="text-xs text-neutral-500">Rapor bulan lalu dikirim ke santri aktif yang layak.</span>
					</label>
				</div>
			</fieldset>
			<div class="grid gap-4 sm:grid-cols-2">
				<label class={labelCls}>Jatah rapor per hari<input type="number" min="1" max="300" class="{field} mt-1 tabular-nums" bind:value={form.kuota_harian} /></label>
				<label class="inline-flex min-h-11 items-center gap-2 self-end text-sm text-neutral-800 dark:text-neutral-200">
					<input type="checkbox" class="h-4 w-4 accent-brand-600" bind:checked={form.uji} disabled={!data.no_uji_ada} />
					Mode uji: kirim ke nomor uji (maks. 5 per hari)
				</label>
			</div>
			{#if !data.no_uji_ada}<p class="text-xs text-neutral-500">Isi nomor uji di tab Pengaturan untuk memakai mode uji.</p>{/if}
			<div class="flex justify-end"><button type="submit" class="{btnPrimary} w-full sm:w-auto" disabled={sibuk}>Simpan pengaturan</button></div>
		</form>

		<section class="space-y-3">
			<div class="flex flex-wrap items-center justify-between gap-3">
				<p class="max-w-2xl text-xs text-neutral-500">Template aktif dipakai bergiliran per santri. Isi diambil dari absensi dan batas materi yang dicatat guru. Menyimpan template berarti Admin Kelas menyetujui isinya.</p>
				<button type="button" class={btnGhost} onclick={() => mulai()}><Plus class="h-4 w-4" />Template baru</button>
			</div>
			{#if edit !== null}
				<form class="{card} space-y-3 p-4 sm:p-5" onsubmit={simpanTemplate}>
					<label class={labelCls}>Nama<input class="{field} mt-1" bind:value={tpl.nama} maxlength="60" required /></label>
					<label class={labelCls}>Isi pesan<textarea bind:this={area} rows="8" class="{field} mt-1" bind:value={tpl.isi} aria-describedby="rapor-variabel" required></textarea></label>
					<div id="rapor-variabel" class="flex flex-wrap gap-1.5">
						{#each data.variabel as v (v)}
							<button type="button" class="min-h-9 rounded-md border border-neutral-300 px-2.5 py-1 font-mono text-[11px] text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800" onclick={() => sisipkan(v)}>{v}</button>
						{/each}
					</div>
					{#if tanpaPeriode}<p class="text-xs font-medium text-error">Template rapor wajib memuat {"{periode}"}.</p>{/if}
					<label class="inline-flex min-h-11 items-center gap-2 text-sm text-neutral-800 dark:text-neutral-200"><input type="checkbox" class="h-4 w-4 accent-brand-600" bind:checked={tpl.is_aktif} />Aktif</label>
					<div class="flex justify-end gap-2">
						<button type="button" class={btnGhost} onclick={() => (edit = null)}>Batal</button>
						<button type="submit" class={btnPrimary} disabled={sibuk || tanpaPeriode}>Setujui &amp; simpan</button>
					</div>
				</form>
			{/if}
			<ul class="grid gap-3 md:grid-cols-2">
				{#each data.template as t (t.id)}
					<li class="{card} flex flex-col p-4 {t.is_aktif ? '' : 'opacity-60'}">
						<div class="flex items-start justify-between gap-2">
							<p class="flex items-center gap-2 text-sm font-semibold text-neutral-900 dark:text-white"><FileText class="h-4 w-4 text-brand-500" />{t.nama}</p>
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
