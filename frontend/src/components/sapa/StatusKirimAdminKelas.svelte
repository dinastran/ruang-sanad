<script lang="ts">
	import { OctagonX, Play, TriangleAlert, Wifi, WifiOff } from "lucide-svelte";

	export interface StatusKirim {
		kirim_aktif: boolean;
		nomor_terhubung: boolean;
		nomor_dicek: boolean;
		catatan: string;
		terkirim_hari_ini: number;
		terkirim_jam_ini: number;
		kuota_per_jam: number;
		kuota_harian_total: number;
		kuota_harian_keras: number;
		gagal: number;
		tidak_pasti: number;
		antre: number;
		key_kedaluwarsa_hari: number | null;
	}
	interface Props {
		status: StatusKirim;
		busy: boolean;
		onSaklar: (aktif: boolean) => void;
	}
	let { status, busy, onSaklar }: Props = $props();

	let persen = $derived(status.kuota_harian_total ? Math.min(100, Math.round((status.terkirim_hari_ini / status.kuota_harian_total) * 100)) : 0);
	let keyHampir = $derived(status.key_kedaluwarsa_hari !== null && status.key_kedaluwarsa_hari <= 14);

	function saklar() {
		const next = !status.kirim_aktif;
		const msg = next
			? "Jalankan lagi semua kiriman dari nomor Admin Kelas? Antrean yang tertahan akan dikirim bertahap."
			: "Hentikan SEMUA kiriman dari nomor Admin Kelas sekarang? Sapaan, pengingat kelas, dan balasan tidak terkirim sampai dijalankan lagi.";
		if (confirm(msg)) onSaklar(next);
	}
</script>

<section class="rounded-xl border p-4 sm:p-5 {status.kirim_aktif ? 'border-neutral-200/80 bg-white dark:border-white/[0.06] dark:bg-neutral-925/50' : 'border-error/40 bg-error/5'}" aria-label="Status kiriman nomor Admin Kelas">
	<div class="flex flex-wrap items-start justify-between gap-4">
		<div class="min-w-0">
			<p class="text-[11px] font-medium uppercase tracking-wider text-neutral-500">Nomor Admin Kelas</p>
			<p class="mt-1 flex items-center gap-2 text-sm font-semibold text-neutral-900 dark:text-white">
				{#if !status.kirim_aktif}
					<OctagonX class="h-4 w-4 text-error" />Semua kiriman dihentikan
				{:else if status.nomor_terhubung}
					<Wifi class="h-4 w-4 text-success" />Nomor terhubung, kiriman berjalan
				{:else}
					<WifiOff class="h-4 w-4 text-error" />Kiriman tertahan
				{/if}
			</p>
			{#if status.catatan}<p class="mt-1 max-w-xl text-xs text-neutral-600 dark:text-neutral-400" style="text-wrap: pretty">{status.catatan}</p>{/if}
		</div>
		<button type="button" disabled={busy} onclick={saklar} class="inline-flex min-h-11 items-center gap-2 rounded-lg px-4 py-2 text-sm font-semibold transition-colors active:scale-[0.97] disabled:opacity-50 {status.kirim_aktif ? 'border border-error/50 text-error hover:bg-error/10' : 'bg-brand-600 text-white hover:bg-brand-700 dark:bg-brand-500'}">
			{#if status.kirim_aktif}<OctagonX class="h-4 w-4" />Hentikan semua kiriman{:else}<Play class="h-4 w-4" />Jalankan lagi{/if}
		</button>
	</div>

	<dl class="mt-4 grid grid-cols-2 gap-x-4 gap-y-3 text-sm sm:grid-cols-4">
		<div>
			<dt class="text-xs text-neutral-500">Terkirim hari ini</dt>
			<dd class="font-semibold tabular-nums text-neutral-900 dark:text-white">{status.terkirim_hari_ini}<span class="font-normal text-neutral-500"> / {status.kuota_harian_total}</span></dd>
			<div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-neutral-200/80 dark:bg-neutral-800" role="img" aria-label="{persen}% kuota harian terpakai">
				<div class="h-full rounded-full {persen >= 100 ? 'bg-warning' : 'bg-brand-500'}" style="width: {persen}%"></div>
			</div>
		</div>
		<div>
			<dt class="text-xs text-neutral-500">Jam ini</dt>
			<dd class="font-semibold tabular-nums text-neutral-900 dark:text-white">{status.terkirim_jam_ini}<span class="font-normal text-neutral-500"> / {status.kuota_per_jam}</span></dd>
		</div>
		<div>
			<dt class="text-xs text-neutral-500">Menunggu dikirim</dt>
			<dd class="font-semibold tabular-nums text-neutral-900 dark:text-white">{status.antre}</dd>
		</div>
		<div>
			<dt class="text-xs text-neutral-500">Gagal / tidak pasti hari ini</dt>
			<dd class="font-semibold tabular-nums {status.gagal + status.tidak_pasti ? 'text-error' : 'text-neutral-900 dark:text-white'}">{status.gagal} / {status.tidak_pasti}</dd>
		</div>
	</dl>
	{#if status.tidak_pasti > 0}
		<p class="mt-3 text-xs text-neutral-600 dark:text-neutral-400">"Tidak pasti" berarti GOWA tidak bisa memastikan pesan sampai. Pesan itu tidak dikirim ulang otomatis; cek WhatsApp Admin Kelas sebelum mengirim ulang.</p>
	{/if}
	{#if keyHampir}
		<p class="mt-3 flex items-start gap-2 rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 text-xs font-medium text-neutral-800 dark:text-neutral-200">
			<TriangleAlert class="mt-0.5 h-4 w-4 shrink-0 text-warning" />
			{#if (status.key_kedaluwarsa_hari ?? 0) < 0}API key GOWA Admin Kelas sudah kedaluwarsa. Buat key baru dan ganti GOWA_ADMIN_KELAS_API_KEY.{:else}API key GOWA Admin Kelas habis dalam {status.key_kedaluwarsa_hari} hari. Buat key baru sebelum tanggal itu.{/if}
		</p>
	{/if}
</section>
