<script lang="ts">
	import Logo from "@components/Logo.svelte";
	import GuruFotoCrop from "@components/guru/GuruFotoCrop.svelte";
	import { CircleAlert, CircleCheck, Download, ImagePlus, Lock, Pencil } from "lucide-svelte";

	interface DataIjazah {
		nama_lengkap: string;
		jenis_kelamin: string;
		nama_ayah: string;
		nama_arab: string;
	}
	interface Info {
		program: string;
		batch: string;
		nama: string;
		status: "belum_isi" | "sudah_isi" | "disetujui" | "perlu_perbaikan";
		terkunci: boolean;
		alasan: string;
		data: DataIjazah;
		jenis_kelamin_tercatat: string;
		ada_foto: boolean;
		foto_versi: number;
		nama_ijazah: string;
		// Ijazah yang sudah bisa diunduh; kosong = belum disetujui atau belum siap.
		unduhan?: { jenis: string; label: string }[];
	}
	interface Props { token: string; data?: Info; galat?: string }

	let { token, data, galat = "" }: Props = $props();

	// Salinan lokal agar halaman bisa diperbarui setelah kirim tanpa reload.
	// svelte-ignore state_referenced_locally
	let info = $state<Info | undefined>(data);
	// svelte-ignore state_referenced_locally
	let form = $state<DataIjazah>({ nama_lengkap: "", jenis_kelamin: "", nama_ayah: "", nama_arab: "", ...(data?.data ?? {}) });
	let ubah = $state(false);
	let konfirmasi = $state(false);
	let mengirim = $state(false);
	let pesanError = $state("");
	let berhasil = $state(false);

	let fileDipilih = $state<File | null>(null);
	let fotoBaru = $state<Blob | null>(null);
	let fotoBaruURL = $state("");
	let inputFoto: HTMLInputElement | undefined = $state();

	const tampilForm = $derived(!!info && !info.terkunci && (ubah || info.status === "belum_isi" || info.status === "perlu_perbaikan"));
	const jkTetap = $derived(info?.jenis_kelamin_tercatat ?? "");
	const jk = $derived(jkTetap || form.jenis_kelamin);
	const binBinti = $derived(jk === "L" ? "bin" : jk === "P" ? "binti" : "bin/binti");
	const pratinjauNama = $derived(
		[form.nama_lengkap.trim().replace(/\s+/g, " "), form.nama_ayah.trim() ? `${binBinti} ${form.nama_ayah.trim().replace(/\s+/g, " ")}` : ""].filter(Boolean).join(" "),
	);
	const fotoLama = $derived(info?.ada_foto ? `/ijazah/${encodeURIComponent(token)}/foto?v=${info.foto_versi}` : "");
	const fotoTampil = $derived(fotoBaruURL || fotoLama);
	const lengkap = $derived(
		form.nama_lengkap.trim().length >= 2 && form.nama_ayah.trim().length >= 2 && form.nama_arab.trim().length >= 2 && !!jk && !!fotoTampil,
	);

	$effect(() => {
		if (!fotoBaru) return;
		const url = URL.createObjectURL(fotoBaru);
		fotoBaruURL = url;
		return () => URL.revokeObjectURL(url);
	});

	function pilihFoto(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const f = input.files?.[0];
		input.value = "";
		if (!f) return;
		if (!f.type.startsWith("image/")) {
			pesanError = "Pilih file gambar (JPG, PNG, atau WEBP).";
			return;
		}
		pesanError = "";
		fileDipilih = f;
	}

	function fotoJadi(b: Blob) {
		fotoBaru = b;
		fileDipilih = null;
		konfirmasi = false;
	}

	function mulaiUbah() {
		if (info) form = { ...info.data };
		ubah = true;
		berhasil = false;
		konfirmasi = false;
	}

	async function kirim(e: Event) {
		e.preventDefault();
		if (mengirim || !lengkap || !konfirmasi) return;
		pesanError = "";
		mengirim = true;
		const fd = new FormData();
		fd.set("nama_lengkap", form.nama_lengkap);
		fd.set("jenis_kelamin", jk);
		fd.set("nama_ayah", form.nama_ayah);
		fd.set("nama_arab", form.nama_arab);
		fd.set("konfirmasi", "1");
		if (fotoBaru) fd.set("foto", fotoBaru, "foto.jpg");
		try {
			const res = await fetch(`/ijazah/${encodeURIComponent(token)}`, { method: "POST", headers: { Accept: "application/json" }, body: fd });
			const hasil = await res.json().catch(() => ({}));
			if (!res.ok) {
				pesanError = hasil.error || "Data belum terkirim. Coba lagi.";
				return;
			}
			if (hasil.data) {
				info = hasil.data;
				form = { ...hasil.data.data };
			} else if (info) {
				info = { ...info, status: "sudah_isi" };
			}
			fotoBaru = null;
			fotoBaruURL = "";
			ubah = false;
			konfirmasi = false;
			berhasil = true;
			window.scrollTo({ top: 0, behavior: "smooth" });
		} catch {
			pesanError = "Koneksi terputus. Periksa internet lalu coba lagi.";
		} finally {
			mengirim = false;
		}
	}

	const inputCls =
		"mt-1.5 w-full rounded-xl border border-neutral-300 bg-white px-4 py-3 text-base text-neutral-900 outline-none focus:border-gold-500 focus:ring-2 focus:ring-gold-500/35 dark:border-white/10 dark:bg-neutral-900 dark:text-white";
</script>

<svelte:head><title>Data ijazah {info?.program ?? ""} · Ruang Sanad</title></svelte:head>

<main class="min-h-screen bg-neutral-50 px-4 py-10 dark:bg-neutral-950 sm:py-16">
	<div class="mx-auto w-full max-w-md">
		<div class="mb-6 flex items-center gap-2.5">
			<Logo size={32} />
			<span class="font-semibold text-neutral-900 dark:text-white">Ruang Sanad</span>
		</div>

		{#if galat || !info}
			<section class="rounded-2xl border border-red-500/25 bg-white p-6 dark:bg-neutral-925/50" role="alert">
				<div class="flex gap-3">
					<CircleAlert class="mt-0.5 h-5 w-5 shrink-0 text-red-600 dark:text-red-400" />
					<p class="text-sm text-neutral-700 dark:text-neutral-300">{galat || "Link data ijazah tidak dikenal."}</p>
				</div>
			</section>
		{:else}
			<section class="rounded-2xl border border-neutral-200/80 bg-white shadow-sm dark:border-white/[0.06] dark:bg-neutral-925/50" aria-labelledby="judul-ijazah">
				<div class="border-b border-neutral-200/80 p-6 dark:border-white/[0.05]">
					<p class="text-sm font-medium text-brand-700 dark:text-brand-400">Data ijazah</p>
					<h1 id="judul-ijazah" class="mt-1 text-xl font-semibold tracking-tight text-neutral-900 dark:text-white">{info.program}</h1>
					<p class="mt-1 text-sm text-neutral-600 dark:text-neutral-400">{info.batch ? `${info.batch} · ` : ""}{info.nama}</p>
				</div>

				<div class="space-y-5 p-6">
					{#if berhasil}
						<div class="flex gap-3 rounded-xl bg-green-500/10 p-4 text-sm text-green-800 dark:text-green-300" role="status">
							<CircleCheck class="h-5 w-5 shrink-0" />
							<p>Jazakumullahu khairan, data Anda sudah terkirim. Admin akan memeriksanya, lalu ijazah bisa diunduh di link ini.</p>
						</div>
					{/if}

					{#if info.status === "perlu_perbaikan" && info.alasan}
						<div class="flex gap-3 rounded-xl bg-amber-500/10 p-4 text-sm text-amber-800 dark:text-amber-300" role="alert">
							<CircleAlert class="h-5 w-5 shrink-0" />
							<div>
								<p class="font-semibold">Mohon perbaiki data Anda</p>
								<p class="mt-0.5">{info.alasan}</p>
							</div>
						</div>
					{/if}

					{#if tampilForm}
						<form onsubmit={kirim} class="space-y-5">
							<p class="text-sm text-neutral-600 dark:text-neutral-400">Nama dan foto ini akan dicetak di ijazah, jadi mohon diisi dengan teliti.</p>

							<label class="block">
								<span class="text-sm font-medium text-neutral-800 dark:text-neutral-200">Nama lengkap (huruf Latin)</span>
								<input type="text" required maxlength="80" autocomplete="name" bind:value={form.nama_lengkap} oninput={() => (konfirmasi = false)} placeholder="Contoh: Muhammad Fatih" class={inputCls} />
								<span class="mt-1 block text-xs text-neutral-500">Sesuai KTP atau akta lahir, tanpa bin/binti dan tanpa gelar.</span>
							</label>

							{#if jkTetap}
								<p class="text-sm text-neutral-700 dark:text-neutral-300">Di ijazah tertulis <span class="font-semibold">{binBinti}</span> ({jkTetap === "L" ? "ikhwan" : "akhwat"}).</p>
							{:else}
								<fieldset>
									<legend class="text-sm font-medium text-neutral-800 dark:text-neutral-200">Anda</legend>
									<div class="mt-1.5 grid grid-cols-2 gap-2">
										{#each [["L", "Ikhwan (bin)"], ["P", "Akhwat (binti)"]] as [v, label] (v)}
											<label class="flex min-h-11 cursor-pointer items-center gap-2 rounded-xl border px-3 text-sm {form.jenis_kelamin === v ? 'border-gold-500 bg-gold-500/10 text-neutral-900 dark:text-white' : 'border-neutral-300 text-neutral-700 dark:border-white/10 dark:text-neutral-300'}">
												<input type="radio" name="jenis_kelamin" value={v} bind:group={form.jenis_kelamin} onchange={() => (konfirmasi = false)} class="accent-brand-700" required />
												{label}
											</label>
										{/each}
									</div>
								</fieldset>
							{/if}

							<label class="block">
								<span class="text-sm font-medium text-neutral-800 dark:text-neutral-200">Nama ayah (huruf Latin)</span>
								<input type="text" required maxlength="80" bind:value={form.nama_ayah} oninput={() => (konfirmasi = false)} placeholder="Contoh: Abdullah" class={inputCls} />
							</label>

							<label class="block">
								<span class="text-sm font-medium text-neutral-800 dark:text-neutral-200">Nama dalam huruf Arab</span>
								<input type="text" required maxlength="120" dir="rtl" lang="ar" bind:value={form.nama_arab} oninput={() => (konfirmasi = false)} placeholder="مُحَمَّد فَاتِح بن عبد الله" class="{inputCls} text-right font-[system-ui] text-xl" />
								<span class="mt-1 block text-xs text-neutral-500">Tulis nama Anda, {binBinti === "binti" ? "بنت" : binBinti === "bin" ? "بن" : "بن/بنت"}, dan nama ayah. Bila ragu, minta bantuan ustadz/ustadzah.</span>
							</label>

							<div>
								<span class="text-sm font-medium text-neutral-800 dark:text-neutral-200">Pas foto 3x4</span>
								<div class="mt-2 flex gap-4">
									<div class="w-24 shrink-0">
										{#if fotoTampil}
											<img src={fotoTampil} alt="Pas foto Anda" class="aspect-[3/4] w-24 rounded-lg border border-neutral-200 object-cover dark:border-white/10" />
										{:else}
											<!-- Contoh pas foto: latar polos, wajah dan bahu di tengah. -->
											<svg viewBox="0 0 30 40" class="aspect-[3/4] w-24 rounded-lg border border-dashed border-neutral-300 dark:border-white/15" role="img" aria-label="Contoh pas foto 3x4">
												<rect width="30" height="40" class="fill-sky-100 dark:fill-sky-900/40" />
												<circle cx="15" cy="15" r="6.5" class="fill-neutral-400 dark:fill-neutral-500" />
												<path d="M3 40c0-8 5.5-13 12-13s12 5 12 13z" class="fill-neutral-400 dark:fill-neutral-500" />
											</svg>
										{/if}
									</div>
									<ul class="list-disc space-y-1 pl-4 text-xs text-neutral-600 dark:text-neutral-400">
										<li>Foto formal, latar polos (putih, biru, atau merah).</li>
										<li>Wajah menghadap depan, terang, dan tidak buram.</li>
										<li>Pakaian rapi dan sopan, tanpa kacamata hitam atau filter.</li>
									</ul>
								</div>
								<input bind:this={inputFoto} type="file" accept="image/*" class="sr-only" onchange={pilihFoto} aria-label="Pilih pas foto" />
								<button type="button" onclick={() => inputFoto?.click()} class="mt-3 inline-flex min-h-11 items-center gap-2 rounded-xl border border-neutral-300 px-4 text-sm font-medium text-neutral-800 hover:bg-neutral-100 dark:border-white/10 dark:text-neutral-200 dark:hover:bg-white/5">
									<ImagePlus class="h-4 w-4" />{fotoTampil ? "Ganti foto" : "Pilih foto"}
								</button>
							</div>

							{#if lengkap}
								<div class="rounded-xl bg-neutral-100 p-4 dark:bg-white/[0.04]">
									<p class="text-xs font-medium uppercase tracking-wide text-neutral-500">Akan tertulis di ijazah</p>
									<p class="mt-1 text-base font-semibold text-neutral-900 dark:text-white">{pratinjauNama}</p>
									<p class="mt-1 text-right text-xl text-neutral-900 dark:text-white" dir="rtl" lang="ar">{form.nama_arab.trim()}</p>
								</div>
								<label class="flex items-start gap-3 text-sm text-neutral-800 dark:text-neutral-200">
									<input type="checkbox" bind:checked={konfirmasi} class="mt-0.5 h-5 w-5 shrink-0 accent-brand-700" />
									<span>Data sudah benar. Saya sudah memeriksa ejaan nama dan foto.</span>
								</label>
							{/if}

							{#if pesanError}<p class="rounded-lg bg-red-500/10 px-3 py-2 text-sm text-red-700 dark:text-red-300" role="alert">{pesanError}</p>{/if}

							<div class="flex gap-3">
								{#if ubah}
									<button type="button" onclick={() => { ubah = false; fotoBaru = null; fotoBaruURL = ""; pesanError = ""; }} class="min-h-12 flex-1 rounded-xl border border-neutral-300 text-sm font-medium text-neutral-700 hover:bg-neutral-100 dark:border-white/10 dark:text-neutral-300 dark:hover:bg-white/5">Batal</button>
								{/if}
								<button type="submit" disabled={mengirim || !lengkap || !konfirmasi}
									class="min-h-12 flex-[2] rounded-xl bg-brand-700 text-base font-semibold text-white transition hover:bg-brand-800 active:scale-[0.98] disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-500 dark:bg-gold-500 dark:text-neutral-950">
									{mengirim ? "Mengirim…" : "Kirim data"}
								</button>
							</div>
						</form>
					{:else}
						<div class="flex gap-4">
							{#if fotoLama}
								<img src={fotoLama} alt="Pas foto Anda" class="aspect-[3/4] w-24 shrink-0 rounded-lg border border-neutral-200 object-cover dark:border-white/10" />
							{/if}
							<div class="min-w-0">
								<p class="text-xs font-medium uppercase tracking-wide text-neutral-500">Tertulis di ijazah</p>
								<p class="mt-1 font-semibold text-neutral-900 dark:text-white">{info.nama_ijazah}</p>
								<p class="mt-1 text-right text-xl text-neutral-900 dark:text-white" dir="rtl" lang="ar">{info.data.nama_arab}</p>
							</div>
						</div>
						{#if info.terkunci && info.unduhan?.length}
							<div class="space-y-2.5">
								<p class="text-sm font-medium text-neutral-900 dark:text-white">Ijazah Anda sudah bisa diunduh.</p>
								{#each info.unduhan as u (u.jenis)}
									<a href={`/ijazah/${encodeURIComponent(token)}/unduh/${u.jenis}`}
										class="flex min-h-12 items-center justify-center gap-2 rounded-xl bg-brand-700 px-4 text-base font-semibold text-white transition hover:bg-brand-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-500 dark:bg-gold-500 dark:text-neutral-950"><Download class="h-5 w-5" /> Unduh {u.label}</a>
								{/each}
								<p class="text-xs text-neutral-600 dark:text-neutral-400">File PDF. Simpan link ini; ijazah bisa diunduh lagi kapan saja. Bila ada nama yang keliru, hubungi admin Ruang Sanad.</p>
							</div>
						{:else if info.terkunci}
							<div class="flex gap-3 rounded-xl bg-neutral-100 p-4 text-sm text-neutral-700 dark:bg-white/[0.04] dark:text-neutral-300">
								<Lock class="h-5 w-5 shrink-0" />
								<p>Data sudah disetujui admin. Ijazah sedang disiapkan dan bisa diunduh di halaman ini begitu selesai. Bila ada yang perlu diubah, hubungi admin Ruang Sanad.</p>
							</div>
						{:else}
							{#if !berhasil}
								<p class="text-sm text-neutral-600 dark:text-neutral-400">Data Anda sudah terkirim dan sedang menunggu pemeriksaan admin.</p>
							{/if}
							<button type="button" onclick={mulaiUbah} class="inline-flex min-h-11 items-center gap-2 rounded-xl border border-neutral-300 px-4 text-sm font-medium text-neutral-800 hover:bg-neutral-100 dark:border-white/10 dark:text-neutral-200 dark:hover:bg-white/5">
								<Pencil class="h-4 w-4" />Ubah data
							</button>
						{/if}
					{/if}
				</div>
			</section>
		{/if}
	</div>
</main>

{#if fileDipilih}
	<GuruFotoCrop
		file={fileDipilih}
		rasio={3 / 4}
		lebarMaks={900}
		lebarMin={300}
		judul="Atur pas foto 3x4"
		keterangan="Geser dan atur zoom sampai kepala dan bahu pas di tengah bingkai."
		labelSimpan="Pakai foto ini"
		onconfirm={fotoJadi}
		oncancel={() => (fileDipilih = null)}
	/>
{/if}
