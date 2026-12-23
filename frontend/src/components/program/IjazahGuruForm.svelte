<script lang="ts" module>
	export interface GuruIjazah {
		jenis: "samai" | "iwq";
		label: string;
		nama: string;
		nama_arab: string;
		tanggal: string;
		perlu_foto: boolean;
		ada_foto: boolean;
		ada_ttd: boolean;
		/** Guru dari mujiz, hanya di IWQ. */
		nama_syaikh: string;
		ada_foto_syaikh: boolean;
		versi: number;
		lengkap: boolean;
		kurang: string[];
	}
</script>

<script lang="ts">
	import { router } from "@inertiajs/svelte";
	import GuruFotoCrop from "@components/guru/GuruFotoCrop.svelte";
	import { Toast } from "@lib/notifications/toast";
	import { getCSRFToken } from "@lib/utils/csrf";
	import { siapkanGambarTTD } from "@lib/utils/siapkanGambar";
	import { ImagePlus, PenLine } from "lucide-svelte";

	// Edit form for the teacher printed on one kind of certificate. Fields may
	// be saved half filled; the certificate opens once everything is there.
	// Mounted fresh each time it opens, so the state starts from the props.
	interface Props { guru: GuruIjazah; base: string; batchID: number; ontutup: () => void }
	let { guru, base, batchID, ontutup }: Props = $props();

	// svelte-ignore state_referenced_locally
	let form = $state({ nama: guru.nama, nama_arab: guru.nama_arab, tanggal: guru.tanggal, nama_syaikh: guru.nama_syaikh });
	let foto = $state<Blob | null>(null);
	let fotoSyaikh = $state<Blob | null>(null);
	let ttd = $state<Blob | null>(null);
	let crop = $state<{ file: File; untuk: "guru" | "syaikh" } | null>(null);
	let inputFoto: HTMLInputElement | undefined = $state();
	let inputFotoSyaikh: HTMLInputElement | undefined = $state();
	let inputTTD: HTMLInputElement | undefined = $state();
	let menyimpan = $state(false);
	let galat = $state("");

	const fotoBaruURL = $derived(foto ? URL.createObjectURL(foto) : "");
	const fotoSyaikhBaruURL = $derived(fotoSyaikh ? URL.createObjectURL(fotoSyaikh) : "");
	const ttdBaruURL = $derived(ttd ? URL.createObjectURL(ttd) : "");
	$effect(() => {
		const url = fotoBaruURL;
		return () => url && URL.revokeObjectURL(url);
	});
	$effect(() => {
		const url = fotoSyaikhBaruURL;
		return () => url && URL.revokeObjectURL(url);
	});
	$effect(() => {
		const url = ttdBaruURL;
		return () => url && URL.revokeObjectURL(url);
	});
	const berkas = (nama: "foto" | "foto-syaikh" | "ttd") => `${base}/guru/${guru.jenis}/${nama}?batch=${batchID}&v=${guru.versi}`;
	const fotoTampil = $derived(fotoBaruURL || (guru.ada_foto ? berkas("foto") : ""));
	const fotoSyaikhTampil = $derived(fotoSyaikhBaruURL || (guru.ada_foto_syaikh ? berkas("foto-syaikh") : ""));
	const ttdTampil = $derived(ttdBaruURL || (guru.ada_ttd ? berkas("ttd") : ""));
	const id = $derived(`guru-${guru.jenis}`);

	function ambil(e: Event): File | null {
		const input = e.currentTarget as HTMLInputElement;
		const f = input.files?.[0] ?? null;
		input.value = "";
		if (f && !f.type.startsWith("image/")) {
			galat = "Pilih file gambar (JPG atau PNG).";
			return null;
		}
		if (f) galat = "";
		return f;
	}
	function pilihFoto(e: Event, untuk: "guru" | "syaikh") {
		const file = ambil(e);
		if (file) crop = { file, untuk };
	}
	async function pilihTTD(e: Event) {
		const f = ambil(e);
		if (!f) return;
		try {
			ttd = await siapkanGambarTTD(f);
		} catch {
			galat = "Gambar tanda tangan tidak bisa dibuka. Simpan sebagai JPG atau PNG lalu coba lagi.";
		}
	}

	async function simpan(e: Event) {
		e.preventDefault();
		if (menyimpan) return;
		galat = "";
		menyimpan = true;
		const fd = new FormData();
		fd.set("nama", form.nama);
		fd.set("nama_arab", form.nama_arab);
		fd.set("tanggal", form.tanggal);
		fd.set("nama_syaikh", form.nama_syaikh);
		if (foto) fd.set("foto", foto, "foto.jpg");
		if (fotoSyaikh) fd.set("foto_syaikh", fotoSyaikh, "foto-syaikh.jpg");
		if (ttd) fd.set("ttd", ttd, ttd.type === "image/png" ? "ttd.png" : "ttd.jpg");
		try {
			const res = await fetch(`${base}/guru/${guru.jenis}?batch=${batchID}`, {
				method: "POST",
				headers: { Accept: "application/json", "X-XSRF-TOKEN": getCSRFToken() },
				body: fd,
			});
			if (!res.ok) {
				const hasil = await res.json().catch(() => ({}));
				galat = hasil.error || "Data guru belum tersimpan. Coba lagi.";
				return;
			}
			router.reload({ onSuccess: () => { Toast(`Data guru ${guru.label} tersimpan.`, "success"); ontutup(); } });
		} catch {
			galat = "Koneksi terputus. Periksa internet lalu coba lagi.";
		} finally {
			menyimpan = false;
		}
	}

	const lbl = "block text-xs font-medium text-neutral-700 dark:text-neutral-300";
	const hint = "mt-1 block text-xs font-normal text-neutral-500 dark:text-neutral-400";
	const field = "mt-1 h-10 w-full rounded-md border border-neutral-200 bg-white px-2.5 text-sm text-neutral-900 placeholder:text-neutral-400 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/35 dark:border-white/10 dark:bg-neutral-950 dark:text-white";
	const btn = "inline-flex h-9 items-center justify-center gap-1.5 whitespace-nowrap rounded-md px-3 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50";
	const btnPrimary = btn + " bg-brand-700 text-white hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950";
	const btnGhost = btn + " border border-neutral-200 text-neutral-700 hover:bg-neutral-50 dark:border-white/10 dark:text-neutral-300 dark:hover:bg-white/[0.04]";
</script>

<form class="mt-3 space-y-3.5" onsubmit={simpan}>
	<label class={lbl}>Nama guru, huruf Arab
		<input class={field + " text-right !text-lg"} dir="rtl" lang="ar" bind:value={form.nama_arab} maxlength="120" placeholder="عبد الله بن أحمد" />
	</label>
	<label class={lbl}>Nama guru, huruf Latin
		<input class={field} bind:value={form.nama} maxlength="80" placeholder="mis. Ustadz Abdullah bin Ahmad" />
		{#if guru.perlu_foto}<span class={hint}>Tertulis di bawah foto guru, halaman 1.</span>{:else}<span class={hint}>Untuk catatan admin; di ijazah ini hanya nama Arab yang tercetak.</span>{/if}
	</label>
	<label class={lbl}>Tanggal di ijazah
		<input type="date" class={field} bind:value={form.tanggal} />
	</label>

	<div class="flex flex-wrap gap-4">
		{#if guru.perlu_foto}
			<div>
				<p class={lbl}>Foto guru 3x4</p>
				<div class="mt-1.5 flex items-end gap-2.5">
					{#if fotoTampil}
						<img src={fotoTampil} alt="Foto guru" class="aspect-[3/4] w-16 rounded border border-neutral-200 object-cover dark:border-white/10" />
					{:else}
						<div class="aspect-[3/4] w-16 rounded border border-dashed border-neutral-300 dark:border-white/15" aria-hidden="true"></div>
					{/if}
					<button type="button" class={btnGhost} onclick={() => inputFoto?.click()}><ImagePlus size={14} /> {fotoTampil ? "Ganti" : "Pilih foto"}</button>
				</div>
				<input bind:this={inputFoto} type="file" accept="image/*" class="sr-only" tabindex="-1" aria-label={`Pilih foto guru ${guru.label}`} onchange={(e) => pilihFoto(e, "guru")} />
			</div>
		{/if}
		<div class="min-w-0 flex-1 basis-52">
			<p class={lbl} id={`${id}-ttd`}>Tanda tangan</p>
			<div class="mt-1.5 flex items-end gap-2.5">
				<!-- Kotak selalu putih: tinta gelap tetap terbaca di mode gelap. -->
				<div class="flex h-[85px] w-32 items-center justify-center rounded border bg-white p-1.5 {ttdTampil ? 'border-neutral-200 dark:border-white/10' : 'border-dashed border-neutral-300 dark:bg-transparent dark:border-white/15'}">
					{#if ttdTampil}<img src={ttdTampil} alt="Tanda tangan guru" class="max-h-full max-w-full object-contain" />{/if}
				</div>
				<button type="button" class={btnGhost} aria-describedby={`${id}-ttd`} onclick={() => inputTTD?.click()}><PenLine size={14} /> {ttdTampil ? "Ganti" : "Pilih gambar"}</button>
			</div>
			<input bind:this={inputTTD} type="file" accept="image/png,image/jpeg,image/*" class="sr-only" tabindex="-1" aria-label={`Pilih tanda tangan guru ${guru.label}`} onchange={pilihTTD} />
			<span class={hint}>Foto tanda tangan di kertas putih polos boleh; latar kertasnya dihapus otomatis saat disimpan.</span>
		</div>
	</div>

	{#if guru.perlu_foto}
		<fieldset class="border-t border-neutral-100 pt-3 dark:border-white/[0.05]">
			<legend class="sr-only">Syaikh, guru dari mujiz</legend>
			<div class="flex flex-wrap gap-4">
				<div>
					<p class={lbl}>Foto syaikh 3x4</p>
					<div class="mt-1.5 flex items-end gap-2.5">
						{#if fotoSyaikhTampil}
							<img src={fotoSyaikhTampil} alt="Foto syaikh" class="aspect-[3/4] w-16 rounded border border-neutral-200 object-cover dark:border-white/10" />
						{:else}
							<div class="aspect-[3/4] w-16 rounded border border-dashed border-neutral-300 dark:border-white/15" aria-hidden="true"></div>
						{/if}
						<button type="button" class={btnGhost} onclick={() => inputFotoSyaikh?.click()}><ImagePlus size={14} /> {fotoSyaikhTampil ? "Ganti" : "Pilih foto"}</button>
					</div>
					<input bind:this={inputFotoSyaikh} type="file" accept="image/*" class="sr-only" tabindex="-1" aria-label={`Pilih foto syaikh ${guru.label}`} onchange={(e) => pilihFoto(e, "syaikh")} />
				</div>
				<label class="{lbl} min-w-0 flex-1 basis-52">Nama syaikh, huruf Latin
					<input class={field} bind:value={form.nama_syaikh} maxlength="80" placeholder="mis. Syaikh Arif Abu Fath" />
					<span class={hint}>Guru dari mujiz (gurunya guru). Foto dan namanya dicetak di samping foto guru.</span>
				</label>
			</div>
		</fieldset>
	{/if}

	{#if galat}<p class="rounded-md bg-red-500/10 px-3 py-2 text-xs text-red-700 dark:text-red-300" role="alert">{galat}</p>{/if}
	<div class="flex justify-end gap-2">
		<button type="button" class={btnGhost} onclick={ontutup} disabled={menyimpan}>Batal</button>
		<button type="submit" class={btnPrimary} disabled={menyimpan}>{menyimpan ? "Menyimpan…" : "Simpan"}</button>
	</div>
</form>

{#if crop}
	<GuruFotoCrop file={crop.file} rasio={3 / 4} lebarMaks={900} lebarMin={300} judul={`Atur foto ${crop.untuk} 3x4`}
		keterangan="Geser dan atur zoom sampai kepala dan bahu pas di tengah bingkai." labelSimpan="Pakai foto ini"
		onconfirm={(b) => { if (crop?.untuk === "syaikh") fotoSyaikh = b; else foto = b; crop = null; }} oncancel={() => (crop = null)} />
{/if}
