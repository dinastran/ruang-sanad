<script lang="ts" module>
	export interface Ijazah {
		order_id: number;
		token: string;
		status: "belum_isi" | "sudah_isi" | "disetujui" | "perlu_perbaikan";
		nama_lengkap: string;
		jenis_kelamin: string;
		nama_ayah: string;
		nama_arab: string;
		alasan_perbaikan: string;
		ada_foto: boolean;
		foto_versi: number;
		nama_ijazah: string;
		sumber: "manual" | "otomatis";
	}
	/** One link broadcast: its draft (0 = none), or how many a new draft would reach. */
	interface BroadcastBatch { draf: number; penerima: number }
	/** isi: link to fill in the data; unduh: link to download the certificate. */
	export interface BroadcastIjazah { siap: boolean; isi: BroadcastBatch; unduh: BroadcastBatch }
</script>

<script lang="ts">
	import { inertia, router } from "@inertiajs/svelte";
	import { Toast } from "@lib/notifications/toast";
	import { cocokPeserta } from "@lib/utils/cariPeserta";
	import { Check, Download, FileArchive, GraduationCap, Link2, MessageSquareText, RotateCcw, Search, Send, X } from "lucide-svelte";
	import type { GuruBatchIjazah } from "./IjazahGuru.svelte";

	// Ijazah for graduates of a short program: participants who attend 3
	// sessions in a row are marked lulus automatically (staff can also mark or
	// cancel by hand), the private form links go out as a draft broadcast that
	// staff check and send, staff review and approve the data, then the two
	// certificates (Samai, IWQ) can be downloaded here and by the participant.
	interface PesertaIjazah { order_id: number; order_no: string; nama: string; no_wa?: string; ijazah?: Ijazah | null }
	interface Props {
		// Path of the ijazah actions: the CRM program page or the Ijazah
		// Program page, which has no marking, broadcast, or raw data export.
		base: string;
		cetakSaja?: boolean;
		guru: GuruBatchIjazah;
		programNama: string;
		batchNama: string;
		batchID: number;
		peserta: PesertaIjazah[];
		canEdit: boolean;
		// This batch's link broadcasts (CRM program page only).
		broadcast?: BroadcastIjazah;
	}
	let { base, cetakSaja = false, guru, programNama, batchNama, batchID, peserta, canEdit, broadcast }: Props = $props();

	let busy = $state(false);
	const opts = (onSuccess?: () => void) => ({ preserveScroll: true, onFinish: () => (busy = false), onSuccess });
	const qBatch = $derived(`batch=${batchID}`);
	const siapCetak = $derived(guru.ijazah.filter((g) => g.lengkap));
	const semuaSiap = $derived(guru.ijazah.length > 0 && siapCetak.length === guru.ijazah.length);

	const lulus = $derived(peserta.filter((p) => p.ijazah));
	const belumLulus = $derived(peserta.filter((p) => !p.ijazah));
	let cari = $state("");
	const cocok = (p: PesertaIjazah) => cocokPeserta(cari, p, p.ijazah?.nama_ijazah);
	const lulusTampil = $derived(lulus.filter(cocok));
	const belumLulusTampil = $derived(belumLulus.filter(cocok));
	const hitung = $derived({
		belum_isi: lulus.filter((p) => p.ijazah!.status === "belum_isi").length,
		sudah_isi: lulus.filter((p) => p.ijazah!.status === "sudah_isi").length,
		perlu_perbaikan: lulus.filter((p) => p.ijazah!.status === "perlu_perbaikan").length,
		disetujui: lulus.filter((p) => p.ijazah!.status === "disetujui").length,
	});

	// Approved participants per group; the ZIP is split when a batch has both.
	const disetujuiJK = $derived({
		P: lulus.filter((p) => p.ijazah!.status === "disetujui" && p.ijazah!.jenis_kelamin === "P").length,
		L: lulus.filter((p) => p.ijazah!.status === "disetujui" && p.ijazah!.jenis_kelamin === "L").length,
	});

	const STATUS: Record<Ijazah["status"], { label: string; cls: string }> = {
		belum_isi: { label: "Belum isi", cls: "bg-neutral-100 text-neutral-700 dark:bg-white/[0.06] dark:text-neutral-300" },
		sudah_isi: { label: "Perlu dicek", cls: "bg-sky-500/10 text-sky-800 dark:text-sky-300" },
		perlu_perbaikan: { label: "Perlu perbaikan", cls: "bg-amber-500/15 text-amber-800 dark:text-amber-300" },
		disetujui: { label: "Disetujui", cls: "bg-emerald-500/10 text-emerald-800 dark:text-emerald-300" },
	};

	const URUTAN: Ijazah["status"][] = ["sudah_isi", "perlu_perbaikan", "belum_isi", "disetujui"];

	// --- Mark as lulus ---
	let memilih = $state(false);
	let perbaikan = $state<{ order_id: number; alasan: string } | null>(null);
	let dipilih = $state<number[]>([]);
	$effect.pre(() => {
		void batchID;
		memilih = false;
		dipilih = [];
		perbaikan = null;
		cari = "";
	});
	function siapkanBroadcast(jenis: "isi" | "unduh") {
		busy = true;
		router.post(`${base}/broadcast?${qBatch}&jenis=${jenis}`, {}, opts());
	}
	function tandaiLulus() {
		if (!dipilih.length) return;
		busy = true;
		router.post(`${base}/lulus?${qBatch}`, { order_ids: dipilih }, opts(() => ((memilih = false), (dipilih = []))));
	}

	// --- Review ---
	function setujui(p: PesertaIjazah) {
		busy = true;
		router.put(`${base}/${p.order_id}/setujui?${qBatch}`, {}, opts());
	}
	function kirimPerbaikan(e: Event) {
		e.preventDefault();
		if (!perbaikan) return;
		busy = true;
		router.put(`${base}/${perbaikan.order_id}/perbaikan?${qBatch}`, { alasan: perbaikan.alasan }, opts(() => (perbaikan = null)));
	}
	function batalLulus(p: PesertaIjazah) {
		if (!confirm(`Batalkan status lulus ${p.nama}? Link data ijazahnya tidak berlaku lagi, data yang sudah diisi ikut terhapus, dan sistem tidak akan menandainya lulus otomatis lagi.`)) return;
		busy = true;
		router.delete(`${base}/${p.order_id}?${qBatch}`, opts());
	}

	// --- Copy link / message (nothing is sent from here) ---
	const linkIjazah = (x: Ijazah) => `${window.location.origin}/ijazah/${x.token}`;
	function pesanWA(p: PesertaIjazah) {
		const x = p.ijazah!;
		const sapa = `Assalamu'alaikum ${p.nama},`;
		const isi =
			x.status === "disetujui"
				? `alhamdulillah ijazah ${programNama} Anda sudah jadi dan bisa diunduh lewat link berikut`
				: x.status === "perlu_perbaikan" && x.alasan_perbaikan
				? `mohon perbaiki data ijazah ${programNama} Anda: ${x.alasan_perbaikan}`
				: `alhamdulillah Anda lulus ${programNama}. Mohon isi data untuk ijazah (nama lengkap, bin/binti, nama dalam huruf Arab, dan pas foto 3x4) lewat link berikut`;
		return `${sapa}\n${isi}\n${linkIjazah(x)}\n\nLink ini khusus untuk Anda, mohon tidak dibagikan.`;
	}
	let tersalin = $state("");
	async function salin(teks: string, kunci: string) {
		try {
			await navigator.clipboard.writeText(teks);
			tersalin = kunci;
			setTimeout(() => (tersalin === kunci ? (tersalin = "") : null), 2000);
		} catch {
			Toast("Gagal menyalin. Coba lagi.", "error");
		}
	}

	const fotoURL = (p: PesertaIjazah) => `${base}/${p.order_id}/foto?v=${p.ijazah!.foto_versi}`;

	const panel = "rounded-xl border border-neutral-200/80 bg-white dark:border-white/[0.07] dark:bg-neutral-925/60";
	const btn = "inline-flex h-8 items-center justify-center gap-1.5 whitespace-nowrap rounded-md px-2.5 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50";
	const btnPrimary = btn + " bg-brand-700 text-white hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950";
	const btnGhost = btn + " border border-neutral-200 text-neutral-700 hover:bg-neutral-50 dark:border-white/10 dark:text-neutral-300 dark:hover:bg-white/[0.04]";
</script>

<section class={panel + " overflow-hidden"} aria-labelledby="ijazah-title">
	<div class="flex flex-wrap items-start justify-between gap-3 p-4 sm:p-5">
		<div class="min-w-0">
			<h2 id="ijazah-title" class="flex items-center gap-2 text-base font-semibold text-neutral-950 dark:text-white"><GraduationCap size={18} aria-hidden="true" /> Ijazah <span class="text-sm font-normal text-neutral-500">({lulus.length} lulus{batchNama ? ` · ${batchNama}` : ""})</span></h2>
			<p class="mt-0.5 text-xs text-neutral-500 dark:text-neutral-400">{#if cetakSaja}Peserta mengisi nama, bin/binti, nama Arab, dan pas foto lewat link pribadinya. Periksa datanya lalu setujui; setelah itu ijazah bisa diunduh di sini dan oleh peserta di link yang sama.{:else}Peserta yang hadir 3 sesi berturut-turut di batch ini otomatis ditandai lulus; admin tetap bisa menandai atau membatalkan. Link data ijazah disiapkan sebagai draf broadcast yang tinggal dicek lalu dikirim. Setelah datanya disetujui, ijazah bisa diunduh di sini dan oleh peserta di link yang sama.{/if}</p>
			{#if lulus.length}
				<p class="mt-2 flex flex-wrap gap-1.5 text-[11px] font-medium">
					{#each URUTAN as s (s)}
						{#if hitung[s]}<span class="rounded-full px-2 py-0.5 {STATUS[s].cls}">{STATUS[s].label} <span class="tabular-nums">{hitung[s]}</span></span>{/if}
					{/each}
				</p>
			{/if}
		</div>
		{#if canEdit}
			<div class="flex flex-wrap gap-2">
				{#if hitung.disetujui && siapCetak.length}
					{#if disetujuiJK.P && disetujuiJK.L}
						<a href={`${base}/pdf-zip?${qBatch}&jk=P`} class={btnPrimary}><Download size={13} /> Unduh ijazah akhwat ({disetujuiJK.P})</a>
						<a href={`${base}/pdf-zip?${qBatch}&jk=L`} class={btnPrimary}><Download size={13} /> Unduh ijazah ikhwan ({disetujuiJK.L})</a>
					{/if}
					<a href={`${base}/pdf-zip?${qBatch}`} class={disetujuiJK.P && disetujuiJK.L ? btnGhost : btnPrimary}><Download size={13} /> Unduh semua ijazah ({hitung.disetujui} peserta)</a>
				{/if}
				{#if cetakSaja}
					<!-- Marking, broadcast, and raw data stay on the CRM program page. -->
				{:else if broadcast?.siap}
					{#if broadcast.unduh.draf}
						<a href={`/app/broadcast/${broadcast.unduh.draf}`} use:inertia class={btnGhost}><Send size={13} /> Cek & kirim link unduh ijazah</a>
					{:else if broadcast.unduh.penerima}
						<button type="button" class={btnGhost} disabled={busy} onclick={() => siapkanBroadcast("unduh")} title="Draf berisi link unduh pribadi tiap peserta yang ijazahnya sudah jadi"><Send size={13} /> Broadcast link unduh ijazah ({broadcast.unduh.penerima})</button>
					{/if}
					{#if broadcast.isi.draf}
						<a href={`/app/broadcast/${broadcast.isi.draf}`} use:inertia class={btnGhost}><Send size={13} /> Cek & kirim link isi data</a>
					{:else if broadcast.isi.penerima}
						<button type="button" class={btnGhost} disabled={busy} onclick={() => siapkanBroadcast("isi")} title="Draf untuk peserta lulus yang belum mengisi data dan belum dikirimi link"><Send size={13} /> Broadcast link isi data ({broadcast.isi.penerima})</button>
					{/if}
				{/if}
				{#if !cetakSaja && belumLulus.length && !memilih}
					<button type="button" class={btnGhost} onclick={() => (memilih = true)}><GraduationCap size={13} /> Tandai lulus</button>
				{/if}
				{#if !cetakSaja && hitung.disetujui}
					<a href={`${base}/ekspor?${qBatch}`} class={btnGhost} title="Daftar nama dan foto peserta yang disetujui, tanpa ijazah"><FileArchive size={13} /> ZIP data &amp; foto</a>
				{/if}
				{#if !cetakSaja && hitung.sudah_isi}
					<a href={`${base}/ekspor?${qBatch}&semua=1`} class={btnGhost} title="Daftar nama dan foto, termasuk data yang belum dicek">ZIP data + belum dicek</a>
				{/if}
			</div>
		{/if}
	</div>

	{#if canEdit && hitung.disetujui && !semuaSiap}
		<p class="border-t border-neutral-100 bg-amber-500/5 px-4 py-2.5 text-xs text-amber-800 sm:px-5 dark:border-white/[0.05] dark:text-amber-300">{hitung.disetujui} peserta sudah disetujui, tetapi {guru.ijazah.filter((g) => !g.lengkap).map((g) => g.label).join(" dan ")} belum bisa diunduh karena data gurunya belum lengkap.</p>
	{/if}

	{#if canEdit && broadcast?.siap}
		{@const unduhHabis = hitung.disetujui > 0 && siapCetak.length > 0 && !broadcast.unduh.draf && !broadcast.unduh.penerima}
		{@const isiHabis = hitung.belum_isi > 0 && !broadcast.isi.draf && !broadcast.isi.penerima}
		{#if unduhHabis || isiHabis}
			<p class="border-t border-neutral-100 px-4 py-2.5 text-xs text-neutral-600 sm:px-5 dark:border-white/[0.05] dark:text-neutral-400">Tidak ada lagi penerima broadcast {[unduhHabis && "link unduh ijazah", isiHabis && "link isi data"].filter(Boolean).join(" dan ")}: semua sudah dikirimi, atau nomornya minta berhenti atau tidak valid. Untuk mengirim ulang ke satu orang, pakai Salin pesan.</p>
		{/if}
	{/if}

	{#if memilih}
		<div class="border-t border-neutral-100 bg-neutral-50/60 p-4 sm:px-5 dark:border-white/[0.05] dark:bg-white/[0.02]">
			<div class="flex flex-wrap items-center justify-between gap-2">
				<p class="text-sm font-medium text-neutral-800 dark:text-neutral-200">Pilih peserta yang lulus{#if cari.trim()} <span class="font-normal text-neutral-500">(hasil pencarian)</span>{/if}</p>
				<div class="flex gap-2">
					<button type="button" class={btnGhost} onclick={() => (dipilih = belumLulusTampil.every((p) => dipilih.includes(p.order_id)) ? dipilih.filter((id) => !belumLulusTampil.some((p) => p.order_id === id)) : [...new Set([...dipilih, ...belumLulusTampil.map((p) => p.order_id)])])}>{belumLulusTampil.length && belumLulusTampil.every((p) => dipilih.includes(p.order_id)) ? "Kosongkan" : "Pilih semua"}</button>
					<button type="button" class={btnGhost} onclick={() => ((memilih = false), (dipilih = []))}>Batal</button>
					<button type="button" class={btnPrimary} disabled={busy || !dipilih.length} onclick={tandaiLulus}>Tandai {dipilih.length || ""} lulus</button>
				</div>
			</div>
			<ul class="mt-3 grid gap-1.5 sm:grid-cols-2">
				{#each belumLulusTampil as p (p.order_id)}
					<li>
						<label class="flex min-h-10 cursor-pointer items-center gap-2.5 rounded-md border border-neutral-200 bg-white px-3 text-sm dark:border-white/10 dark:bg-neutral-950">
							<input type="checkbox" class="h-4 w-4 accent-brand-600" value={p.order_id} bind:group={dipilih} />
							<span class="min-w-0 truncate text-neutral-900 dark:text-white">{p.nama}</span>
							<span class="ml-auto shrink-0 text-xs text-neutral-500">{p.order_no}</span>
						</label>
					</li>
				{/each}
			</ul>
		</div>
	{/if}

	{#if lulus.length > 1 || memilih}
		<div class="border-t border-neutral-100 px-4 py-3 sm:px-5 dark:border-white/[0.05]">
			<label class="relative block sm:max-w-sm">
				<span class="sr-only">Cari peserta ijazah</span>
				<Search size={15} class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-neutral-400" aria-hidden="true" />
				<input type="search" bind:value={cari} placeholder={cetakSaja ? "Cari nama atau nomor pesanan" : "Cari nama, nomor WA, atau nomor pesanan"}
					class="h-9 w-full rounded-md border border-neutral-200 bg-white pl-8 pr-2.5 text-sm text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/35 dark:border-white/10 dark:bg-neutral-950 dark:text-white" />
			</label>
		</div>
	{/if}

	{#if lulus.length === 0}
		{#if !memilih}<p class="border-t border-neutral-100 px-4 py-6 text-center text-sm text-neutral-500 dark:border-white/[0.05]">Belum ada peserta yang ditandai lulus{cetakSaja ? " di batch ini. Peserta yang hadir 3 sesi berturut-turut ditandai otomatis." : "."}</p>{/if}
	{:else}
		<ul class="divide-y divide-neutral-100 border-t border-neutral-100 dark:divide-white/[0.05] dark:border-white/[0.05]">
			{#if lulusTampil.length === 0}
				<li class="px-4 py-6 text-center text-sm text-neutral-500">Tidak ada peserta lulus yang cocok dengan "{cari.trim()}".</li>
			{/if}
			{#each lulusTampil as p (p.order_id)}
				{@const x = p.ijazah!}
				<li class="flex flex-col gap-3 px-4 py-3 sm:flex-row sm:items-start sm:px-5">
					<div class="flex min-w-0 flex-1 gap-3">
						{#if x.ada_foto}
							<a href={fotoURL(p)} target="_blank" rel="noopener noreferrer" class="shrink-0" aria-label={`Lihat foto ${p.nama}`}>
								<img src={fotoURL(p)} alt="" loading="lazy" class="aspect-[3/4] w-12 rounded border border-neutral-200 object-cover dark:border-white/10" />
							</a>
						{:else}
							<div class="aspect-[3/4] w-12 shrink-0 rounded border border-dashed border-neutral-300 dark:border-white/15" aria-hidden="true"></div>
						{/if}
						<div class="min-w-0">
							<p class="flex flex-wrap items-center gap-1.5 text-sm font-medium text-neutral-900 dark:text-white">
								{x.nama_ijazah || p.nama}
								<span class="rounded-full px-2 py-0.5 text-[11px] font-medium {STATUS[x.status].cls}">{STATUS[x.status].label}</span>
								{#if x.sumber === "otomatis"}<span class="rounded-full border border-neutral-200 px-2 py-0.5 text-[11px] font-normal text-neutral-500 dark:border-white/10" title="Ditandai lulus otomatis: hadir 3 sesi berturut-turut">otomatis</span>{/if}
							</p>
							{#if x.nama_arab}<p class="text-base text-neutral-800 dark:text-neutral-200" dir="rtl" lang="ar">{x.nama_arab}</p>{/if}
							<p class="text-xs text-neutral-500">{x.nama_ijazah ? `${p.nama} · ` : ""}{p.order_no}</p>
							{#if x.status === "perlu_perbaikan" && x.alasan_perbaikan}<p class="mt-0.5 text-xs text-amber-700 dark:text-amber-400">Alasan: {x.alasan_perbaikan}</p>{/if}
						</div>
					</div>
					{#if canEdit}
						<div class="flex flex-wrap gap-1.5 sm:max-w-[22rem] sm:justify-end">
							{#if x.status === "disetujui"}
								{#each siapCetak as g (g.jenis)}
									<a href={`${base}/${p.order_id}/pdf/${g.jenis}?${qBatch}`} class={btnGhost} aria-label={`Unduh ${g.label} ${p.nama}`}><Download size={13} /> {g.label.replace(/^Ijazah /, "")}</a>
								{/each}
								{#if siapCetak.length}
									<button type="button" class={btnGhost} title="Pesan berisi link unduh ijazah peserta" onclick={() => salin(pesanWA(p), `m${p.order_id}`)}>{#if tersalin === `m${p.order_id}`}<Check size={13} /> Tersalin{:else}<MessageSquareText size={13} /> Salin pesan{/if}</button>
								{/if}
							{/if}
							{#if x.status !== "disetujui"}
								<button type="button" class={btnGhost} onclick={() => salin(linkIjazah(x), `l${p.order_id}`)}>{#if tersalin === `l${p.order_id}`}<Check size={13} /> Tersalin{:else}<Link2 size={13} /> Salin link{/if}</button>
								<button type="button" class={btnGhost} onclick={() => salin(pesanWA(p), `m${p.order_id}`)}>{#if tersalin === `m${p.order_id}`}<Check size={13} /> Tersalin{:else}<MessageSquareText size={13} /> Salin pesan{/if}</button>
							{/if}
							{#if x.status === "sudah_isi" && x.ada_foto}
								<button type="button" class={btnPrimary} disabled={busy} onclick={() => setujui(p)}><Check size={13} /> Setujui</button>
							{/if}
							{#if x.status === "sudah_isi" || x.status === "disetujui"}
								<button type="button" class={btnGhost} disabled={busy} onclick={() => (perbaikan = { order_id: p.order_id, alasan: "" })}><RotateCcw size={13} /> Minta perbaikan</button>
							{/if}
							{#if !cetakSaja && x.status !== "disetujui"}
								<button type="button" class={btnGhost + " px-2 !text-red-600"} disabled={busy} aria-label={`Batalkan lulus ${p.nama}`} title="Batalkan lulus" onclick={() => batalLulus(p)}><X size={13} /></button>
							{/if}
						</div>
					{/if}
				</li>
				{#if perbaikan?.order_id === p.order_id}
					<li class="bg-amber-500/5 px-4 py-3 sm:px-5">
						<form class="flex flex-col gap-2 sm:flex-row" onsubmit={kirimPerbaikan}>
							<label class="sr-only" for={`alasan-${p.order_id}`}>Alasan perbaikan</label>
							<input id={`alasan-${p.order_id}`} class="h-9 flex-1 rounded-md border border-neutral-200 bg-white px-2.5 text-sm text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/35 dark:border-white/10 dark:bg-neutral-950 dark:text-white"
								bind:value={perbaikan.alasan} required minlength="3" maxlength="300" placeholder="mis. Foto kurang jelas, mohon pakai latar polos" />
							<div class="flex gap-2">
								<button type="button" class={btnGhost + " h-9"} onclick={() => (perbaikan = null)}>Batal</button>
								<button type="submit" class={btnPrimary + " h-9"} disabled={busy || perbaikan.alasan.trim().length < 3}>Kirim ke form</button>
							</div>
						</form>
						<p class="mt-1.5 text-xs text-neutral-500">Alasan tampil di form peserta. Salin pesan setelahnya untuk memberi tahu peserta lewat WhatsApp.</p>
					</li>
				{/if}
			{/each}
		</ul>
	{/if}
</section>
