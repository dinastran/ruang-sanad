<script lang="ts">
	import { router, inertia } from "@inertiajs/svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import { Toast } from "@lib/notifications/toast";
	import { getCSRFToken } from "@lib/utils/csrf";
	import type { Flash, User } from "@lib/types";
	import { Check, ChevronDown, CircleAlert, Copy, Database, KeyRound, Pencil, Send, Trash2, Webhook } from "lucide-svelte";

	interface Kunci {
		id: number;
		nama: string;
		prefix: string;
		kelompok: string[];
		izin: string[];
		berlaku_sampai: string;
		terakhir_dipakai_at: string | null;
		dicabut_at: string | null;
		dibuat_oleh: string;
		created_at: string;
	}

	interface WebhookItem {
		id: number;
		kunci_id: number;
		nama: string;
		url: string;
		sumber: string[];
		sertakan_data: boolean;
		aktif: boolean;
		gagal_beruntun: number;
		coba_lagi_at: string | null;
		galat_terakhir: string;
		berhasil_at: string | null;
	}

	interface Pemakaian {
		kunci_id: number;
		sumber: string;
		permintaan: number;
		baris: number;
		gagal: number;
	}

	interface Pilihan {
		kode: string;
		label: string;
		ket: string;
	}

	interface Sumber {
		nama: string;
		kelompok: string;
		keterangan: string;
		kolom: { nama: string; tipe: string; merujuk?: string; butuh_izin?: string }[];
	}

	interface Hak {
		kelompok: string[];
		izin: string[];
	}

	interface Props {
		user?: User;
		api_url: string;
		kunci: Kunci[];
		webhook: WebhookItem[];
		pemakaian: Pemakaian[];
		kelompok: Pilihan[];
		izin: Pilihan[];
		katalog: Sumber[];
		pencatat_aktif: boolean;
	}

	let { user, api_url, kunci, webhook, pemakaian, kelompok, izin, katalog, pencatat_aktif }: Props = $props();

	let nama = $state("");
	let masaBerlaku = $state(180);
	let hakBaru = $state<Hak>({ kelompok: [], izin: [] });
	let menyimpan = $state(false);
	let rahasiaBaru = $state<{ jenis: "kunci" | "webhook"; nilai: string } | null>(null);
	let copied = $state<string | null>(null);

	let diubah = $state<number | null>(null);
	let hakUbah = $state<Hak>({ kelompok: [], izin: [] });

	let formWebhook = $state({ nama: "", url: "", kunci_id: 0, sertakan_data: false, semua: true, sumber: [] as string[] });
	let sibuk = $state<number | null>(null);

	const kunciAktif = $derived(kunci.filter((k) => status(k).label === "Aktif"));
	const kunciNonaktif = $derived(kunci.filter((k) => status(k).label !== "Aktif"));
	const kunciWebhook = $derived(kunci.find((k) => k.id === Number(formWebhook.kunci_id)));
	const sumberWebhook = $derived(
		katalog.filter(
			(s) =>
				kunciWebhook &&
				(s.kelompok === "referensi" || kunciWebhook.kelompok.includes(s.kelompok)) &&
				!(s.kolom[0]?.butuh_izin && !kunciWebhook.izin.includes(s.kolom[0].butuh_izin)),
		),
	);
	const kelompokKatalog = $derived([{ kode: "referensi", label: "Referensi", ket: "Terbuka untuk setiap kunci: nama di balik id yang dipakai data lain" }, ...kelompok]);

	const contoh = $derived(`# 1. Tarik semua santri (ulangi dengan setelah=<setelah_berikutnya> sampai null)
curl -H "Authorization: Bearer $KUNCI_API" \\
  "${api_url}/data/santri?batas=500"

# 2. Setelah itu cukup ambil yang berubah
curl -H "Authorization: Bearer $KUNCI_API" \\
  "${api_url}/perubahan?setelah=<kursor_perubahan>"

# 3. Daftar data dan kolom yang bisa dibaca kunci ini
curl -H "Authorization: Bearer $KUNCI_API" "${api_url}/openapi.json"`);

	const fmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric" });
	const fmtWaktu = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
	const angka = new Intl.NumberFormat("id-ID");

	function tanggal(v: string | null, withTime = false): string {
		if (!v) return "belum pernah";
		const d = new Date(v);
		return Number.isNaN(d.getTime()) ? v : (withTime ? fmtWaktu : fmt).format(d);
	}

	function status(k: Kunci): { label: string; cls: string } {
		if (k.dicabut_at) return { label: "Dicabut", cls: "bg-neutral-200/80 text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300" };
		if (new Date(k.berlaku_sampai).getTime() <= Date.now()) return { label: "Kedaluwarsa", cls: "bg-amber-500/10 text-amber-800 dark:text-amber-300" };
		return { label: "Aktif", cls: "bg-brand-400/10 text-brand-700 dark:text-brand-400" };
	}

	function statusWebhook(w: WebhookItem): { label: string; cls: string } {
		if (!kunciAktif.some((k) => k.id === w.kunci_id)) return { label: "Berhenti: kunci tidak aktif", cls: "bg-neutral-200/80 text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300" };
		if (!w.aktif) return { label: "Mati", cls: "bg-neutral-200/80 text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300" };
		if (w.gagal_beruntun > 0) return { label: `Gagal ${w.gagal_beruntun}×, dicoba lagi`, cls: "bg-amber-500/10 text-amber-800 dark:text-amber-300" };
		return { label: "Aktif", cls: "bg-brand-400/10 text-brand-700 dark:text-brand-400" };
	}

	const pilih = (daftar: string[], kode: string) => (daftar.includes(kode) ? daftar.filter((x) => x !== kode) : [...daftar, kode]);
	const labelKelompok = (kode: string) => kelompok.find((k) => k.kode === kode)?.label ?? kode;
	const labelIzin = (kode: string) => izin.find((k) => k.kode === kode)?.label ?? kode;

	function ringkasPemakaian(id: number): string {
		const p = pemakaian.filter((x) => x.kunci_id === id);
		if (p.length === 0) return "Belum dipakai dalam 30 hari terakhir";
		const jumlah = (f: (x: Pemakaian) => number) => p.reduce((n, x) => n + f(x), 0);
		const gagal = jumlah((x) => x.gagal);
		const teratas = [...p].sort((a, b) => b.baris - a.baris).slice(0, 3).map((x) => x.sumber).join(", ");
		return `30 hari: ${angka.format(jumlah((x) => x.permintaan))} permintaan, ${angka.format(jumlah((x) => x.baris))} baris${gagal ? `, ${angka.format(gagal)} gagal` : ""}. Terbanyak: ${teratas}`;
	}

	async function salin(teks: string, id: string) {
		try {
			await navigator.clipboard.writeText(teks);
			copied = id;
			setTimeout(() => (copied === id ? (copied = null) : null), 2000);
		} catch {
			Toast("Gagal menyalin. Salin manual dari kotak teks.", "error");
		}
	}

	async function kirim(path: string, isi: unknown): Promise<Record<string, any> | null> {
		menyimpan = true;
		try {
			const res = await fetch(`/app/integrasi-api/${path}`, {
				method: "POST",
				headers: { "Content-Type": "application/json", Accept: "application/json", "X-XSRF-TOKEN": getCSRFToken() },
				body: JSON.stringify(isi),
			});
			const data = await res.json().catch(() => ({}));
			if (res.ok) return data;
			Toast(data.error || "Gagal menyimpan. Coba lagi.", "error");
		} catch {
			Toast("Koneksi gagal. Coba lagi.", "error");
		} finally {
			menyimpan = false;
		}
		return null;
	}

	async function buatKunci(event: SubmitEvent) {
		event.preventDefault();
		const data = await kirim("kunci", { nama, masa_berlaku_hari: Number(masaBerlaku), ...hakBaru });
		if (!data) return;
		rahasiaBaru = { jenis: "kunci", nilai: data.plaintext };
		nama = "";
		hakBaru = { kelompok: [], izin: [] };
		router.reload({ only: ["kunci"] });
	}

	async function buatWebhook(event: SubmitEvent) {
		event.preventDefault();
		if (!kunciWebhook) {
			Toast("Pilih kunci API dulu", "error");
			return;
		}
		const { semua, sumber, ...isi } = formWebhook;
		const data = await kirim("webhook", { ...isi, kunci_id: Number(isi.kunci_id), sumber: semua ? [] : sumber });
		if (!data) return;
		rahasiaBaru = { jenis: "webhook", nilai: data.rahasia };
		formWebhook = { nama: "", url: "", kunci_id: 0, sertakan_data: false, semua: true, sumber: [] };
		router.reload({ only: ["webhook"] });
	}

	const opsi = (id: number, selesai?: () => void) => ({
		preserveScroll: true,
		onStart: () => (sibuk = id),
		onSuccess: (page: { props: Record<string, unknown> }) => {
			const flash = page.props.flash as Flash | undefined;
			if (flash?.error) Toast(flash.error, "error");
			else {
				if (flash?.success) Toast(flash.success, "success");
				selesai?.();
			}
		},
		onError: () => Toast("Gagal menyimpan. Coba lagi.", "error"),
		onFinish: () => (sibuk = null),
	});

	function mulaiUbah(k: Kunci) {
		diubah = diubah === k.id ? null : k.id;
		hakUbah = { kelompok: [...k.kelompok], izin: [...k.izin] };
	}

	function cabut(k: Kunci) {
		if (!confirm(`Cabut kunci "${k.nama}"? Platform yang memakainya langsung tidak bisa membaca data, dan kunci ini tidak bisa dihidupkan lagi.`)) return;
		router.delete(`/app/integrasi-api/kunci/${k.id}`, opsi(k.id));
	}

	function hapusWebhook(w: WebhookItem) {
		if (!confirm(`Hapus webhook "${w.nama}"? Platform itu tidak lagi diberi tahu saat data berubah.`)) return;
		router.delete(`/app/integrasi-api/webhook/${w.id}`, opsi(w.id));
	}

	const inputCls = "w-full rounded-xl border border-neutral-300 dark:border-white/[0.1] bg-white dark:bg-neutral-900 px-4 py-2.5 text-sm text-neutral-900 dark:text-white focus:outline-none focus:ring-2 focus:ring-gold-500";
	const labelCls = "block text-sm font-medium text-neutral-700 dark:text-neutral-300 mb-1.5";
	const utamaCls = "rounded-xl bg-brand-700 hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 text-white px-5 py-2.5 text-sm font-semibold disabled:opacity-60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-400 active:scale-[0.97] transition";
	const aksiCls = "inline-flex min-h-9 items-center gap-1.5 rounded-lg px-3 text-xs font-medium text-neutral-700 dark:text-neutral-300 hover:bg-neutral-500/10 disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-brand-400";
	const hapusCls = "inline-flex min-h-9 items-center gap-1.5 rounded-lg px-3 text-xs font-medium text-red-700 dark:text-red-400 hover:bg-red-500/10 disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-red-400";
	const kartuCls = "rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50";
</script>

<svelte:head><title>Integrasi API · Ruang Sanad</title></svelte:head>

{#snippet tombolSalin(teks: string, id: string)}
	<button type="button" onclick={() => salin(teks, id)}
		class="inline-flex shrink-0 items-center gap-2 rounded-xl border border-neutral-200 dark:border-white/[0.08] bg-white dark:bg-neutral-900 px-4 py-2 text-sm font-medium text-neutral-700 dark:text-neutral-300 hover:border-brand-400 focus-visible:outline-2 focus-visible:outline-brand-400 active:scale-[0.97] transition">
		{#if copied === id}<Check class="w-4 h-4" />Tersalin{:else}<Copy class="w-4 h-4" />Salin{/if}
	</button>
{/snippet}

{#snippet pilihHak(h: Hak)}
	<fieldset>
		<legend class={labelCls}>Data yang boleh dibaca</legend>
		<div class="grid gap-x-6 gap-y-1 sm:grid-cols-2">
			{#each kelompok as g (g.kode)}
				<label class="flex min-h-11 items-start gap-3 rounded-lg px-2 py-2 text-sm hover:bg-neutral-500/5">
					<input type="checkbox" checked={h.kelompok.includes(g.kode)} onchange={() => (h.kelompok = pilih(h.kelompok, g.kode))} class="mt-0.5" />
					<span>
						<span class="font-medium text-neutral-900 dark:text-white">{g.label}</span>
						<span class="block text-xs text-neutral-600 dark:text-neutral-400">{g.ket}</span>
					</span>
				</label>
			{/each}
		</div>
	</fieldset>
	<fieldset class="rounded-xl border border-amber-500/30 bg-amber-500/5 p-4">
		<legend class="px-1 text-sm font-medium text-neutral-900 dark:text-white">Data sensitif</legend>
		<p class="px-2 text-xs text-neutral-600 dark:text-neutral-400">Mati kecuali dicentang. Nyalakan hanya bila platform itu benar-benar membutuhkannya.</p>
		<div class="mt-1 grid gap-x-6 gap-y-1 sm:grid-cols-2">
			{#each izin as g (g.kode)}
				<label class="flex min-h-11 items-start gap-3 rounded-lg px-2 py-2 text-sm hover:bg-amber-500/5">
					<input type="checkbox" checked={h.izin.includes(g.kode)} onchange={() => (h.izin = pilih(h.izin, g.kode))} class="mt-0.5" />
					<span>
						<span class="font-medium text-neutral-900 dark:text-white">{g.label}</span>
						<span class="block text-xs text-neutral-600 dark:text-neutral-400">{g.ket}</span>
					</span>
				</label>
			{/each}
		</div>
	</fieldset>
{/snippet}

{#snippet rahasia(jenis: "kunci" | "webhook", judul: string)}
	{#if rahasiaBaru?.jenis === jenis}
		<div class="mt-6 rounded-xl border border-brand-400/40 bg-brand-400/10 p-4" role="status">
			<p class="text-sm font-semibold text-neutral-900 dark:text-white">{judul}</p>
			<div class="mt-3 flex flex-col items-stretch gap-2 sm:flex-row">
				<code class="min-w-0 flex-1 break-all rounded-lg bg-white dark:bg-neutral-950 border border-neutral-200 dark:border-white/[0.08] px-3 py-2 text-xs text-neutral-800 dark:text-neutral-200">{rahasiaBaru.nilai}</code>
				{@render tombolSalin(rahasiaBaru.nilai, "rahasia")}
			</div>
		</div>
	{/if}
{/snippet}

<AppLayout {user}>
	<div class="pt-8 pb-8 border-b border-neutral-200/80 dark:border-white/[0.04]">
		<div class="max-w-5xl mx-auto px-4 sm:px-6">
			<div class="flex items-center gap-2 text-sm text-neutral-500 dark:text-neutral-400 mb-4">
				<a href="/app/profile" use:inertia class="hover:text-brand-600 dark:hover:text-brand-400 transition-colors">Profil</a>
				<span aria-hidden="true">/</span>
				<span class="text-neutral-700 dark:text-neutral-300">Integrasi API</span>
			</div>
			<h1 class="text-2xl sm:text-3xl font-semibold text-neutral-900 dark:text-white mb-2">Integrasi API</h1>
			<p class="text-neutral-600 dark:text-neutral-400 max-w-2xl">
				Bagikan data dashboard ke aplikasi atau website lain. Setiap platform memakai kunci sendiri, hanya bisa membaca, dan hanya melihat data yang Anda centang.
			</p>
		</div>
	</div>

	<div class="max-w-5xl mx-auto px-4 sm:px-6 py-10 space-y-12">
		{#if !pencatat_aktif}
			<div class="rounded-2xl border border-amber-500/30 bg-amber-500/10 p-5 flex gap-3 text-amber-800 dark:text-amber-300" role="alert">
				<CircleAlert class="w-5 h-5 shrink-0 mt-0.5" />
				<div>
					<p class="font-semibold">Pencatat perubahan data tidak aktif.</p>
					<p class="text-sm mt-1">Data masih bisa ditarik, tetapi webhook dan daftar perubahan berhenti. Mulai ulang aplikasi; bila tetap muncul, periksa log server.</p>
				</div>
			</div>
		{/if}

		<section aria-labelledby="alamat-api">
			<h2 id="alamat-api" class="text-lg font-semibold text-neutral-900 dark:text-white mb-3">Alamat API</h2>
			<div class="flex items-stretch gap-2">
				<code class="flex-1 min-w-0 truncate rounded-xl border border-neutral-200 dark:border-white/[0.08] bg-neutral-50 dark:bg-neutral-900 px-4 py-3 text-sm text-neutral-800 dark:text-neutral-200">{api_url}</code>
				{@render tombolSalin(api_url, "url")}
			</div>
		</section>

		<section aria-labelledby="buat-kunci" class="{kartuCls} p-5 sm:p-6">
			<h2 id="buat-kunci" class="text-lg font-semibold text-neutral-900 dark:text-white mb-1 flex items-center gap-2"><KeyRound class="w-5 h-5 text-brand-600 dark:text-brand-400" />Buat kunci</h2>
			<p class="text-sm text-neutral-600 dark:text-neutral-400 mb-5">Satu kunci untuk satu platform, supaya bisa dicabut tanpa mengganggu yang lain.</p>
			<form onsubmit={buatKunci} class="space-y-5">
				<div class="grid gap-4 sm:grid-cols-[1fr_180px]">
					<div>
						<label for="nama-kunci" class={labelCls}>Nama platform</label>
						<input id="nama-kunci" bind:value={nama} required minlength="3" maxlength="60" placeholder="contoh: Website pendaftaran" class={inputCls} />
					</div>
					<div>
						<label for="masa-berlaku" class={labelCls}>Berlaku</label>
						<select id="masa-berlaku" bind:value={masaBerlaku} class={inputCls}>
							<option value={90}>90 hari</option>
							<option value={180}>180 hari</option>
							<option value={365}>1 tahun</option>
						</select>
					</div>
				</div>
				{@render pilihHak(hakBaru)}
				<button type="submit" disabled={menyimpan || hakBaru.kelompok.length === 0} class={utamaCls}>{menyimpan ? "Menyimpan…" : "Buat kunci"}</button>
			</form>
			{@render rahasia("kunci", "Simpan kunci ini sekarang. Kunci tidak ditampilkan lagi.")}
		</section>

		<section aria-labelledby="daftar-kunci">
			<h2 id="daftar-kunci" class="text-lg font-semibold text-neutral-900 dark:text-white mb-3">Kunci</h2>
			{#if kunci.length === 0}
				<div class="rounded-2xl border border-dashed border-neutral-300 dark:border-white/[0.1] p-8 text-center">
					<KeyRound class="w-8 h-8 mx-auto text-neutral-400 mb-2" />
					<p class="text-sm text-neutral-600 dark:text-neutral-400">Belum ada platform yang terhubung. Buat kunci pertama di atas.</p>
				</div>
			{:else}
				<ul class="{kartuCls} divide-y divide-neutral-200/80 dark:divide-white/[0.06]">
					{#each [...kunciAktif, ...kunciNonaktif] as k (k.id)}
						{@const st = status(k)}
						<li class="p-5">
							<div class="flex flex-wrap items-start justify-between gap-3">
								<div class="min-w-0">
									<p class="flex flex-wrap items-center gap-2 font-medium text-neutral-900 dark:text-white">{k.nama}<span class="rounded-full px-2.5 py-0.5 text-xs font-medium {st.cls}">{st.label}</span></p>
									<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400"><span class="font-mono">{k.prefix}…</span> · dibuat {k.dibuat_oleh || "—"} {tanggal(k.created_at)} · berlaku sampai {tanggal(k.berlaku_sampai)} · terakhir dipakai {tanggal(k.terakhir_dipakai_at, true)}</p>
								</div>
								{#if st.label === "Aktif"}
									<div class="flex shrink-0 gap-1">
										<button type="button" onclick={() => mulaiUbah(k)} aria-expanded={diubah === k.id} class={aksiCls}><Pencil class="w-3.5 h-3.5" />Ubah izin</button>
										<button type="button" onclick={() => cabut(k)} disabled={sibuk === k.id} class={hapusCls}><Trash2 class="w-3.5 h-3.5" />Cabut</button>
									</div>
								{/if}
							</div>
							<p class="mt-3 text-sm text-neutral-700 dark:text-neutral-300">{k.kelompok.map(labelKelompok).join(", ")}</p>
							{#if k.izin.length > 0}
								<p class="mt-1 text-sm text-amber-800 dark:text-amber-300">Sensitif: {k.izin.map(labelIzin).join(", ")}</p>
							{/if}
							<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400 tabular-nums">{ringkasPemakaian(k.id)}</p>
							{#if diubah === k.id}
								<form class="mt-5 space-y-5" onsubmit={(e) => { e.preventDefault(); router.put(`/app/integrasi-api/kunci/${k.id}`, { ...hakUbah }, opsi(k.id, () => (diubah = null))); }}>
									{@render pilihHak(hakUbah)}
									<div class="flex gap-2">
										<button type="submit" disabled={sibuk === k.id || hakUbah.kelompok.length === 0} class={utamaCls}>Simpan izin</button>
										<button type="button" onclick={() => (diubah = null)} class={aksiCls}>Batal</button>
									</div>
								</form>
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
		</section>

		<section aria-labelledby="webhook">
			<h2 id="webhook" class="text-lg font-semibold text-neutral-900 dark:text-white mb-1 flex items-center gap-2"><Webhook class="w-5 h-5 text-brand-600 dark:text-brand-400" />Webhook</h2>
			<p class="text-sm text-neutral-600 dark:text-neutral-400 mb-4 max-w-2xl">Dashboard memberi tahu platform lain dalam waktu sekitar satu menit setelah data dibuat, diubah, atau dihapus. Bila penerimanya mati, kiriman diulang sampai sekitar dua setengah hari.</p>

			{#if webhook.length > 0}
				<ul class="{kartuCls} mb-6 divide-y divide-neutral-200/80 dark:divide-white/[0.06]">
					{#each webhook as w (w.id)}
						{@const st = statusWebhook(w)}
						<li class="flex flex-wrap items-start justify-between gap-3 p-5">
							<div class="min-w-0 flex-1 basis-72">
								<p class="flex flex-wrap items-center gap-2 font-medium text-neutral-900 dark:text-white">{w.nama}<span class="rounded-full px-2.5 py-0.5 text-xs font-medium {st.cls}">{st.label}</span></p>
								<p class="mt-1 break-all font-mono text-xs text-neutral-700 dark:text-neutral-300">{w.url}</p>
								<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400">
									Kunci {kunci.find((k) => k.id === w.kunci_id)?.nama ?? "—"} · {w.sumber.length ? w.sumber.join(", ") : "semua data milik kunci"} · {w.sertakan_data ? "dengan isi data" : "hanya id"} · terakhir terkirim {tanggal(w.berhasil_at, true)}
								</p>
								{#if w.galat_terakhir}<p class="mt-1 text-xs text-red-700 dark:text-red-400">Penerima {w.galat_terakhir}</p>{/if}
							</div>
							<div class="flex shrink-0 flex-wrap gap-1">
								<button type="button" disabled={sibuk === w.id} onclick={() => router.post(`/app/integrasi-api/webhook/${w.id}/tes`, {}, opsi(w.id))} class={aksiCls}><Send class="w-3.5 h-3.5" />Kirim tes</button>
								<button type="button" disabled={sibuk === w.id} onclick={() => router.put(`/app/integrasi-api/webhook/${w.id}`, { aktif: !w.aktif }, opsi(w.id))} class={aksiCls}>{w.aktif ? "Matikan" : "Nyalakan"}</button>
								<button type="button" disabled={sibuk === w.id} onclick={() => hapusWebhook(w)} class={hapusCls}><Trash2 class="w-3.5 h-3.5" />Hapus</button>
							</div>
						</li>
					{/each}
				</ul>
			{/if}

			{#if kunciAktif.length === 0}
				<div class="rounded-2xl border border-dashed border-neutral-300 dark:border-white/[0.1] p-8 text-center">
					<Webhook class="w-8 h-8 mx-auto text-neutral-400 mb-2" />
					<p class="text-sm text-neutral-600 dark:text-neutral-400">Webhook memakai izin sebuah kunci. Buat kunci dulu.</p>
				</div>
			{:else}
				<div class="{kartuCls} p-5 sm:p-6">
					<form onsubmit={buatWebhook} class="space-y-4">
						<div class="grid gap-4 sm:grid-cols-2">
							<div>
								<label for="nama-webhook" class={labelCls}>Nama</label>
								<input id="nama-webhook" bind:value={formWebhook.nama} required minlength="3" maxlength="60" placeholder="contoh: Website pendaftaran" class={inputCls} />
							</div>
							<div>
								<label for="kunci-webhook" class={labelCls}>Kunci</label>
								<select id="kunci-webhook" bind:value={formWebhook.kunci_id} class={inputCls}>
									<option value={0} disabled>Pilih kunci</option>
									{#each kunciAktif as k (k.id)}<option value={k.id}>{k.nama}</option>{/each}
								</select>
							</div>
						</div>
						<div>
							<label for="url-webhook" class={labelCls}>Alamat penerima (https)</label>
							<input id="url-webhook" type="url" bind:value={formWebhook.url} required maxlength="500" placeholder="https://contoh.id/webhook/ruang-sanad" class={inputCls} />
						</div>
						<label class="flex items-start gap-3 text-sm text-neutral-700 dark:text-neutral-300">
							<input type="checkbox" bind:checked={formWebhook.sertakan_data} class="mt-0.5" />
							<span><span class="font-medium text-neutral-900 dark:text-white">Sertakan isi data</span><span class="block text-xs text-neutral-600 dark:text-neutral-400">Tanpa ini, penerima hanya mendapat nama data dan id, lalu mengambil isinya lewat API.</span></span>
						</label>
						<label class="flex items-start gap-3 text-sm text-neutral-700 dark:text-neutral-300">
							<input type="checkbox" bind:checked={formWebhook.semua} class="mt-0.5" />
							<span class="font-medium text-neutral-900 dark:text-white">Kirim semua perubahan yang boleh dibaca kunci ini</span>
						</label>
						{#if !formWebhook.semua}
							{#if kunciWebhook}
								<fieldset>
									<legend class={labelCls}>Hanya data ini</legend>
									<div class="grid max-h-64 gap-x-4 overflow-y-auto rounded-xl border border-neutral-200/80 dark:border-white/[0.06] p-3 sm:grid-cols-2 lg:grid-cols-3">
										{#each sumberWebhook as s (s.nama)}
											<label class="flex min-h-9 items-center gap-2 font-mono text-xs text-neutral-800 dark:text-neutral-200"><input type="checkbox" bind:group={formWebhook.sumber} value={s.nama} />{s.nama}</label>
										{/each}
									</div>
								</fieldset>
							{:else}
								<p class="text-sm text-neutral-600 dark:text-neutral-400">Pilih kunci dulu untuk melihat datanya.</p>
							{/if}
						{/if}
						<button type="submit" disabled={menyimpan || (!formWebhook.semua && formWebhook.sumber.length === 0)} class={utamaCls}>{menyimpan ? "Menyimpan…" : "Tambah webhook"}</button>
					</form>
					{@render rahasia("webhook", "Simpan kunci tanda tangan ini sekarang. Penerima memakainya untuk memastikan kiriman berasal dari dashboard ini.")}
				</div>
			{/if}
		</section>

		<section aria-labelledby="contoh">
			<h2 id="contoh" class="text-lg font-semibold text-neutral-900 dark:text-white mb-1">Untuk programmer</h2>
			<p class="text-sm text-neutral-600 dark:text-neutral-400 mb-3">Panduan lengkapnya ada di repositori: docs/panduan/api-integrasi.md. Simpan kunci di server, jangan di kode yang dibuka lewat browser.</p>
			<pre class="overflow-x-auto rounded-xl bg-neutral-900 text-neutral-100 p-4 text-xs leading-relaxed"><code>{contoh}</code></pre>
			<div class="mt-2">{@render tombolSalin(contoh, "contoh")}</div>
		</section>

		<section aria-labelledby="katalog">
			<h2 id="katalog" class="text-lg font-semibold text-neutral-900 dark:text-white mb-1 flex items-center gap-2"><Database class="w-5 h-5 text-brand-600 dark:text-brand-400" />Data yang tersedia</h2>
			<p class="text-sm text-neutral-600 dark:text-neutral-400 mb-4">Password, token, tautan rahasia, dan berkas tidak pernah keluar. Kolom bertanda kuning butuh izin data sensitif.</p>
			<div class="{kartuCls} divide-y divide-neutral-200/80 dark:divide-white/[0.06]">
				{#each kelompokKatalog as g (g.kode)}
					{@const isi = katalog.filter((s) => s.kelompok === g.kode)}
					<details class="group">
						<summary class="flex min-h-14 cursor-pointer list-none items-center justify-between gap-3 px-5 py-3 focus-visible:outline-2 focus-visible:outline-brand-400">
							<span>
								<span class="text-sm font-medium text-neutral-900 dark:text-white">{g.label}</span>
								<span class="block text-xs text-neutral-600 dark:text-neutral-400">{g.ket}</span>
							</span>
							<span class="flex shrink-0 items-center gap-2 text-xs tabular-nums text-neutral-600 dark:text-neutral-400">{isi.length} data<ChevronDown class="w-4 h-4 transition-transform group-open:rotate-180" /></span>
						</summary>
						<dl class="space-y-4 px-5 pb-5">
							{#each isi as s (s.nama)}
								<div>
									<dt class="text-sm"><code class="font-medium text-neutral-900 dark:text-white">{s.nama}</code> <span class="text-neutral-600 dark:text-neutral-400">{s.keterangan}</span></dt>
									<dd class="mt-1 font-mono text-xs leading-relaxed text-neutral-600 dark:text-neutral-400">
										{#each s.kolom as c, i (c.nama)}{i ? ", " : ""}{#if c.butuh_izin}<span class="text-amber-800 dark:text-amber-300" title="Butuh izin {labelIzin(c.butuh_izin)}">{c.nama}</span>{:else}{c.nama}{/if}{/each}
									</dd>
								</div>
							{/each}
						</dl>
					</details>
				{/each}
			</div>
		</section>
	</div>
</AppLayout>
