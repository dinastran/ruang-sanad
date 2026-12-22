<script lang="ts">
	import { router } from "@inertiajs/svelte";
	import { fly } from "svelte/transition";

	// Pertemuan yang dibatalkan dihapus tanpa absensi; alasannya tercatat di
	// riwayat kelas. Guru memilih nasib jadwalnya: dibuka lagi (salah klik) atau
	// ikut batal (kelas libur), agar kelas libur tidak ditagih sebagai belum absen.
	interface Props { kelasId: number; pertemuanId: number; label: string; onclose: () => void; }
	let { kelasId, pertemuanId, label, onclose }: Props = $props();

	const pilihan = [
		{ value: "salah_klik", judul: "Salah klik Mulai", keterangan: "Jadwal tetap ada dan bisa dimulai lagi." },
		{ value: "libur", judul: "Kelas libur atau tidak jadi", keterangan: "Jadwal ikut dibatalkan dan Koordinator Guru diberi tahu." },
	] as const;

	let sebab = $state<"" | "salah_klik" | "libur">("");
	let alasan = $state("");
	let saving = $state(false);
	let siap = $derived(sebab !== "" && alasan.trim() !== "");

	function batalkan() {
		if (!siap) return;
		saving = true;
		router.post(`/app/guru/kelas/${kelasId}/pertemuan/${pertemuanId}/batal`, { alasan: alasan.trim(), kelas_libur: sebab === "libur" }, {
			preserveScroll: true,
			onSuccess: onclose,
			onFinish: () => { saving = false; },
		});
	}
</script>

<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
	<button class="absolute inset-0 h-full w-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Tutup" onclick={onclose}></button>
	<div class="relative w-full max-w-md rounded-2xl border border-neutral-200/80 bg-white p-6 shadow-xl dark:border-white/[0.06] dark:bg-neutral-925" in:fly={{ y: 20, duration: 200 }}>
		<h3 class="text-lg font-bold text-neutral-900 dark:text-white">Batalkan pertemuan?</h3>
		<p class="mt-1 text-sm leading-6 text-neutral-600 dark:text-neutral-400">{label}. Pertemuan dihapus tanpa absensi dan tanpa tagihan. Gunakan hanya bila kelas <strong>tidak</strong> berlangsung. Bila kelas benar berlangsung, isi absensi lalu selesaikan.</p>
		<fieldset class="mt-4">
			<legend class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Kenapa dibatalkan? <span class="text-red-500">*</span></legend>
			<div class="mt-1.5 space-y-2">
				{#each pilihan as item (item.value)}
					<label class="flex cursor-pointer items-start gap-3 rounded-xl border px-3 py-2.5 {sebab === item.value ? 'border-gold-500 bg-gold-500/5' : 'border-neutral-300 dark:border-neutral-700'}">
						<input type="radio" name="sebab-batal" value={item.value} bind:group={sebab} class="mt-1 accent-gold-500" />
						<span>
							<span class="block text-sm font-medium text-neutral-900 dark:text-white">{item.judul}</span>
							<span class="block text-xs leading-5 text-neutral-600 dark:text-neutral-400">{item.keterangan}</span>
						</span>
					</label>
				{/each}
			</div>
		</fieldset>
		<label class="mt-4 block">
			<span class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Alasan <span class="text-red-500">*</span></span>
			<textarea bind:value={alasan} rows="3" maxlength="500" placeholder={sebab === "libur" ? "Contoh: santri minta libur, guru sakit" : "Contoh: tertekan saat membuka jadwal"} class="mt-1.5 w-full rounded-xl border border-neutral-300 bg-white px-3 py-2.5 text-sm text-neutral-900 outline-none focus:border-gold-500 dark:border-neutral-700 dark:bg-neutral-800 dark:text-white"></textarea>
		</label>
		<div class="mt-5 flex gap-3">
			<button onclick={onclose} class="flex-1 rounded-xl border border-neutral-300 px-4 py-2.5 text-sm font-medium text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800">Kembali</button>
			<button onclick={batalkan} disabled={saving || !siap} class="flex-1 rounded-xl bg-red-600 px-4 py-2.5 text-sm font-semibold text-white hover:bg-red-700 disabled:cursor-not-allowed disabled:opacity-50">{saving ? "Membatalkan..." : "Batalkan pertemuan"}</button>
		</div>
	</div>
</div>
