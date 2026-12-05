<script lang="ts">
	import { onMount } from "svelte";
	import { BellRing, CircleAlert, Pencil, Plus } from "lucide-svelte";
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
	const btnGhost = "inline-flex items-center gap-1.5 rounded-lg border border-neutral-300 px-3 py-1.5 text-xs font-medium text-neutral-700 transition-colors hover:bg-neutral-100 active:scale-[0.97] disabled:opacity-50 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800";
	const btnPrimary = "inline-flex items-center gap-1.5 rounded-lg bg-brand-600 px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-brand-700 active:scale-[0.97] disabled:opacity-50 dark:bg-brand-500";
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

	onMount(muat);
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
		<section class="{card} p-5" aria-label="Pengingat hari ini">
			<p class={meta}>Pengingat hari ini · {data.ringkasan.tanggal}</p>
			<dl class="mt-3 grid grid-cols-2 gap-3 text-sm sm:grid-cols-5">
				<div><dt class="text-xs text-neutral-500">Menunggu kirim</dt><dd class="text-2xl font-semibold tabular-nums text-neutral-900 dark:text-white">{data.ringkasan.dijadwalkan}</dd></div>
				<div><dt class="text-xs text-neutral-500">Terkirim</dt><dd class="text-2xl font-semibold tabular-nums text-neutral-900 dark:text-white">{data.ringkasan.terkirim}</dd></div>
				<div><dt class="text-xs text-neutral-500">Dibatalkan</dt><dd class="text-2xl font-semibold tabular-nums text-neutral-900 dark:text-white">{data.ringkasan.batal}</dd></div>
				<div><dt class="text-xs text-neutral-500">Lewat batas</dt><dd class="text-2xl font-semibold tabular-nums {data.ringkasan.kedaluwarsa ? 'text-warning' : 'text-neutral-900 dark:text-white'}">{data.ringkasan.kedaluwarsa}</dd></div>
				<div><dt class="text-xs text-neutral-500">Gagal / tidak pasti</dt><dd class="text-2xl font-semibold tabular-nums {data.ringkasan.gagal ? 'text-error' : 'text-neutral-900 dark:text-white'}">{data.ringkasan.gagal}</dd></div>
			</dl>
			<p class="mt-3 text-xs text-neutral-500" style="text-wrap: pretty">Dibatalkan biasanya karena jadwal dibatalkan/dipindah, santri cuti atau pindah kelas. Kelas yang mulai sebelum jam 07.00 diingatkan pukul 20.00–21.30 malam sebelumnya.</p>
		</section>

		<!-- Settings -->
		<form class="{card} space-y-4 p-5" onsubmit={simpanPengaturan}>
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
			<div class="flex justify-end"><button type="submit" class={btnPrimary} disabled={sibuk}>Simpan pengaturan</button></div>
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
							<a class={btnGhost} href="/app/kelas/{d.kelas_id}">Lengkapi</a>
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
				<form class="{card} space-y-3 p-5" onsubmit={simpanTemplate}>
					<label class={labelCls}>Nama<input class="{field} mt-1" bind:value={tpl.nama} maxlength="60" required /></label>
					<label class={labelCls}>Isi pesan<textarea bind:this={area} rows="6" class="{field} mt-1" bind:value={tpl.isi} aria-describedby="tpl-variabel" required></textarea></label>
					<div id="tpl-variabel" class="flex flex-wrap gap-1.5">
						{#each data.variabel as v (v)}
							<button type="button" class="rounded-md border border-neutral-300 px-2 py-1 font-mono text-[11px] text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800" onclick={() => sisipkan(v)}>{v}</button>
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
						<div class="mt-3 flex gap-2">
							<button type="button" class={btnGhost} onclick={() => mulai(t)}><Pencil class="h-3.5 w-3.5" />Ubah</button>
							<button type="button" class={btnGhost} disabled={sibuk} onclick={() => toggle(t)}>{t.is_aktif ? "Nonaktifkan" : "Aktifkan"}</button>
						</div>
					</li>
				{/each}
			</ul>
		</section>
	</div>
{/if}
