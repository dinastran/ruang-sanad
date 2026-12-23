<script lang="ts" module>
	import type { GuruIjazah } from "./IjazahGuruForm.svelte";
	export interface GuruBatchIjazah { ijazah: GuruIjazah[]; salin_dari: string }
</script>

<script lang="ts">
	import { router } from "@inertiajs/svelte";
	import { Check, Copy, Eye, Pencil, TriangleAlert } from "lucide-svelte";
	import IjazahGuruForm from "./IjazahGuruForm.svelte";

	// The teacher (mujiz) printed on each kind of certificate, once per batch.
	// `lulusDisetujui`: participants already able to download with this data.
	interface Props { base: string; batchID: number; batchNama: string; guru: GuruBatchIjazah; lulusDisetujui: number }
	let { base, batchID, batchNama, guru, lulusDisetujui }: Props = $props();

	const SANAD: Record<GuruIjazah["jenis"], string> = {
		samai: "Guru mengambil sanad langsung dari Syaikh Muhammad bin Adham.",
		iwq: "Guru mengambil sanad lewat Syaikh Arif Abu Fath.",
	};

	let dibuka = $state("");
	let menyalin = $state(false);
	$effect.pre(() => {
		void batchID;
		dibuka = "";
	});
	function salin() {
		menyalin = true;
		router.post(`${base}/guru/salin?batch=${batchID}`, {}, { preserveScroll: true, onFinish: () => (menyalin = false) });
	}
	const fmtTanggal = (t: string) => {
		const d = new Date(t + "T00:00:00");
		return !t || Number.isNaN(d.getTime()) ? "Belum diisi" : d.toLocaleDateString("id-ID", { day: "numeric", month: "long", year: "numeric" });
	};
	const berkas = (g: GuruIjazah, nama: "foto" | "foto-syaikh" | "ttd") => `${base}/guru/${g.jenis}/${nama}?batch=${batchID}&v=${g.versi}`;

	const panel = "rounded-xl border border-neutral-200/80 bg-white dark:border-white/[0.07] dark:bg-neutral-925/60";
	const btn = "inline-flex h-8 items-center justify-center gap-1.5 whitespace-nowrap rounded-md px-2.5 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50";
	const btnPrimary = btn + " bg-brand-700 text-white hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950";
	const btnGhost = btn + " border border-neutral-200 text-neutral-700 hover:bg-neutral-50 dark:border-white/10 dark:text-neutral-300 dark:hover:bg-white/[0.04]";
</script>

<section class={panel + " overflow-hidden"} aria-labelledby="guru-ijazah-title">
	<div class="flex flex-wrap items-start justify-between gap-3 p-4 sm:p-5">
		<div class="min-w-0 max-w-2xl">
			<h2 id="guru-ijazah-title" class="text-base font-semibold text-neutral-950 dark:text-white">Guru di ijazah{#if batchNama}<span class="ml-1.5 text-sm font-normal text-neutral-500">({batchNama})</span>{/if}</h2>
			<p class="mt-0.5 text-xs text-neutral-500 dark:text-neutral-400">Sekali isi untuk semua peserta batch ini. Ijazah baru bisa diunduh setelah data gurunya lengkap.{#if lulusDisetujui}{" "}Bila data diubah, unduhan berikutnya ikut berubah; file yang sudah diunduh peserta tidak.{/if}</p>
		</div>
		{#if guru.salin_dari}
			<button type="button" class={btnGhost} disabled={menyalin} onclick={salin}><Copy size={13} /> Pakai guru dari {guru.salin_dari}</button>
		{/if}
	</div>
	<div class="grid divide-y divide-neutral-100 border-t border-neutral-100 md:grid-cols-2 md:divide-x md:divide-y-0 dark:divide-white/[0.05] dark:border-white/[0.05]">
		{#each guru.ijazah as g (g.jenis)}
			<div class="min-w-0 p-4 sm:p-5">
				<div class="flex flex-wrap items-center justify-between gap-2">
					<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">{g.label}</h3>
					{#if g.lengkap}
						<span class="inline-flex items-center gap-1 rounded-full bg-emerald-500/10 px-2 py-0.5 text-[11px] font-medium text-emerald-800 dark:text-emerald-300"><Check size={12} /> Lengkap</span>
					{:else}
						<span class="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[11px] font-medium text-amber-800 dark:text-amber-300"><TriangleAlert size={12} /> Belum lengkap</span>
					{/if}
				</div>
				<p class="mt-0.5 text-xs text-neutral-500 dark:text-neutral-400">{SANAD[g.jenis]}</p>

				{#if dibuka === g.jenis}
					<IjazahGuruForm guru={g} {base} {batchID} ontutup={() => (dibuka = "")} />
				{:else}
					<div class="mt-3 flex gap-3">
						{#if g.perlu_foto}
							{#if g.ada_foto}
								<img src={berkas(g, "foto")} alt="Foto guru" class="aspect-[3/4] w-14 shrink-0 rounded border border-neutral-200 object-cover dark:border-white/10" />
							{:else}
								<div class="aspect-[3/4] w-14 shrink-0 rounded border border-dashed border-neutral-300 dark:border-white/15" aria-hidden="true"></div>
							{/if}
						{/if}
						<div class="min-w-0 flex-1">
							{#if g.nama_arab}<p class="break-words text-left text-lg leading-snug text-neutral-900 dark:text-white" dir="rtl" lang="ar">{g.nama_arab}</p>{/if}
							<p class="text-sm {g.nama ? 'text-neutral-900 dark:text-white' : 'text-neutral-500'}">{g.nama || "Nama guru belum diisi"}</p>
							<p class="mt-0.5 text-xs text-neutral-500">Tanggal: {fmtTanggal(g.tanggal)}</p>
						</div>
						{#if g.ada_ttd}
							<div class="flex h-[74px] w-24 shrink-0 items-center justify-center rounded border border-neutral-200 bg-white p-1.5 dark:border-white/10"><img src={berkas(g, "ttd")} alt="Tanda tangan guru" class="max-h-full max-w-full object-contain" /></div>
						{/if}
					</div>
					{#if g.perlu_foto && (g.ada_foto_syaikh || g.nama_syaikh)}
						<div class="mt-3 flex items-center gap-3">
							{#if g.ada_foto_syaikh}<img src={berkas(g, "foto-syaikh")} alt="Foto syaikh" class="aspect-[3/4] w-14 shrink-0 rounded border border-neutral-200 object-cover dark:border-white/10" />{/if}
							<div class="min-w-0">
								<p class="text-xs text-neutral-500">Syaikh (guru dari mujiz)</p>
								<p class="text-sm {g.nama_syaikh ? 'text-neutral-900 dark:text-white' : 'text-neutral-500'}">{g.nama_syaikh || "Nama belum diisi"}</p>
							</div>
						</div>
					{/if}
					{#if !g.lengkap}<p class="mt-2 text-xs text-amber-700 dark:text-amber-400">Belum ada: {g.kurang.join(", ")}.</p>{/if}
					<div class="mt-3 flex flex-wrap gap-2">
						<button type="button" class={g.lengkap ? btnGhost : btnPrimary} onclick={() => (dibuka = g.jenis)}><Pencil size={13} /> {g.nama || g.nama_arab ? "Ubah" : "Isi data guru"}</button>
						<a href={`${base}/contoh/${g.jenis}?batch=${batchID}`} target="_blank" rel="noopener" class={btnGhost}><Eye size={13} /> Lihat contoh</a>
					</div>
				{/if}
			</div>
		{/each}
	</div>
</section>
