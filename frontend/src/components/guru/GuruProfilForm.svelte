<script lang="ts">
	import { router } from "@inertiajs/svelte";
	import type { GuruBahasa, GuruFieldTambahan, GuruProfil } from "@lib/types";
	import { ArrowDown, ArrowUp, IdCard, Plus, Save, Trash2, X } from "lucide-svelte";
	import { ringkasJuz } from "@lib/utils/juz";

	interface Props {
		profil: GuruProfil;
		/** PUT endpoint that saves the whole profile. */
		action: string;
		title?: string;
		hint?: string;
		/** Nama field tambahan yang sudah dipakai di profil guru lain, untuk saran. */
		labelField?: string[];
	}
	let { profil, action, title = "Profil Lengkap", hint = "", labelField = [] }: Props = $props();

	// The form keeps its own copy; the page reloads it after saving.
	let form = $state({
		tempat_lahir: profil.tempat_lahir ?? "",
		tanggal_lahir: profil.tanggal_lahir ?? "",
		status_nikah: profil.status_nikah ?? "",
		domisili: profil.domisili ?? "",
		ringkasan: profil.ringkasan ?? "",
		pengalaman_mengajar: profil.pengalaman_mengajar ?? "",
		riwayat_pendidikan: profil.riwayat_pendidikan ?? "",
		sanad: profil.sanad ?? "",
		bahasa: (profil.bahasa ?? []).map((b) => ({ ...b })) as GuruBahasa[],
		field_tambahan: (profil.field_tambahan ?? []).map((f) => ({ ...f })) as GuruFieldTambahan[],
	});
	// Hafalan per juz. A count saved before juz were listed is kept (and shown)
	// until juz are picked or it is cleared, since a number alone does not say which juz.
	const JUZ = Array.from({ length: 30 }, (_, i) => i + 1);
	let juz = $state<number[]>([...(profil.hafalan_juz_daftar ?? [])]);
	let angkaLama = $state<number | null>((profil.hafalan_juz_daftar ?? []).length === 0 ? (profil.hafalan_juz ?? null) : null);
	const juzTerpilih = $derived(new Set(juz));
	const ringkasanJuz = $derived(ringkasJuz(juz));
	function toggleJuz(n: number) {
		juz = juzTerpilih.has(n) ? juz.filter((j) => j !== n) : [...juz, n].sort((a, b) => a - b);
	}
	let saving = $state(false);
	let localError = $state("");
	const today = new Date().toISOString().slice(0, 10);

	const inputBase =
		"px-3.5 py-2.5 rounded-xl bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700 text-sm text-neutral-900 dark:text-white outline-none focus:border-gold-500";
	const inputClass =
		"w-full px-3.5 py-2.5 rounded-xl bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700 text-sm text-neutral-900 dark:text-white outline-none focus:border-gold-500";
	const labelClass = "block text-sm font-medium text-neutral-700 dark:text-neutral-300";
	const iconBtn = "shrink-0 inline-flex items-center justify-center w-11 min-h-11 rounded-xl text-neutral-500";

	function tambahBahasa() {
		form.bahasa = [...form.bahasa, { bahasa: "", tingkat: "pasif" }];
	}
	function hapusBahasa(i: number) {
		form.bahasa = form.bahasa.filter((_, j) => j !== i);
	}

	// Field tambahan: nama bebas, disarankan dari guru lain agar seragam.
	const FIELD_MAKS = 20;
	const uid = $props.id();
	const saranLabel = $derived(labelField.filter((l) => !form.field_tambahan.some((f) => f.label.trim().toLowerCase() === l.toLowerCase())));
	function tambahField(label = "") {
		if (form.field_tambahan.length >= FIELD_MAKS) return;
		form.field_tambahan = [...form.field_tambahan, { label, isi: "" }];
	}
	function hapusField(i: number) {
		form.field_tambahan = form.field_tambahan.filter((_, j) => j !== i);
	}
	function geserField(i: number, arah: -1 | 1) {
		const j = i + arah;
		if (j < 0 || j >= form.field_tambahan.length) return;
		const list = [...form.field_tambahan];
		[list[i], list[j]] = [list[j], list[i]];
		form.field_tambahan = list;
	}

	function save() {
		localError = "";
		saving = true;
		router.put(
			action,
			{
				...form,
				hafalan_juz_daftar: juz,
				hafalan_juz: juz.length > 0 ? juz.length : angkaLama,
				bahasa: form.bahasa.filter((b) => b.bahasa.trim() !== "").map((b): Record<string, string> => ({ bahasa: b.bahasa, tingkat: b.tingkat })),
				field_tambahan: form.field_tambahan
					.filter((f) => f.label.trim() !== "" || f.isi.trim() !== "")
					.map((f): Record<string, string> => ({ label: f.label, isi: f.isi })),
			},
			{ preserveScroll: true, onFinish: () => (saving = false) },
		);
	}

	const sumberLabel = $derived(profil.sumber === "impor_form" ? "diimpor dari Google Form" : profil.sumber ? "diisi manual" : "");
</script>

<form
	onsubmit={(e) => {
		e.preventDefault();
		save();
	}}
	class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-5 sm:p-6 space-y-5"
>
	<div class="flex flex-wrap items-start justify-between gap-2">
		<div class="flex items-center gap-2">
			<IdCard class="w-5 h-5 text-brand-600 dark:text-brand-300" />
			<h2 class="font-semibold text-neutral-900 dark:text-white">{title}</h2>
		</div>
		{#if profil.updated_at}
			<p class="text-xs text-neutral-500">Terakhir diperbarui {profil.updated_at}{sumberLabel ? ` · ${sumberLabel}` : ""}</p>
		{/if}
	</div>
	{#if hint}<p class="text-sm text-neutral-600 dark:text-neutral-400">{hint}</p>{/if}

	<div class="grid sm:grid-cols-2 gap-4">
		<label class={labelClass}>Tempat lahir<input bind:value={form.tempat_lahir} maxlength="100" class={`${inputClass} mt-1.5`} /></label>
		<label class={labelClass}>Tanggal lahir<input bind:value={form.tanggal_lahir} type="date" min="1930-01-01" max={today} class={`${inputClass} mt-1.5`} /></label>
		<label class={labelClass}
			>Status pernikahan<select bind:value={form.status_nikah} class={`${inputClass} mt-1.5`}>
				<option value="">Belum diisi</option>
				<option value="lajang">Lajang</option>
				<option value="menikah">Menikah</option>
				<option value="cerai">Cerai (janda/duda)</option>
			</select></label
		>
		<label class={labelClass}>Domisili<input bind:value={form.domisili} maxlength="200" placeholder="Kota / provinsi" class={`${inputClass} mt-1.5`} /></label>
	</div>

	<fieldset class="space-y-2 min-w-0">
		<legend class={labelClass}>Hafalan Al-Qur'an</legend>
		<p class="text-sm text-neutral-600 dark:text-neutral-400">Pilih setiap juz yang sudah dihafal.</p>
		{#if angkaLama != null && juz.length === 0}
			<div class="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-xl border border-gold-500/40 bg-gold-500/10 px-3.5 py-2.5 text-sm text-neutral-800 dark:text-neutral-200" role="status">
				<span>Data lama mencatat <strong>{String(angkaLama).replace(".", ",")} juz</strong> tanpa rincian juz mana. Pilih juznya di bawah untuk menggantinya.</span>
				<button type="button" onclick={() => (angkaLama = null)} class="font-semibold text-brand-700 dark:text-brand-300 hover:underline min-h-11">Hapus angka lama</button>
			</div>
		{/if}
		<div class="grid grid-cols-6 sm:grid-cols-10 gap-1.5" role="group" aria-label="Juz yang sudah dihafal">
			{#each JUZ as n (n)}
				{@const aktif = juzTerpilih.has(n)}
				<button
					type="button"
					onclick={() => toggleJuz(n)}
					aria-pressed={aktif}
					aria-label="Juz {n}"
					class="min-h-11 rounded-lg border text-sm font-semibold tabular-nums transition-colors {aktif
						? 'border-brand-700 bg-brand-700 text-white dark:border-gold-500 dark:bg-gold-500 dark:text-neutral-950'
						: 'border-neutral-300 dark:border-neutral-700 bg-neutral-100/80 dark:bg-neutral-800/50 text-neutral-700 dark:text-neutral-300 hover:border-gold-500'}">{n}</button
				>
			{/each}
		</div>
		<div class="flex flex-wrap items-center justify-between gap-2">
			<p class="text-sm text-neutral-700 dark:text-neutral-300" aria-live="polite">
				{#if juz.length === 30}Hafal 30 juz{:else if juz.length}{juz.length} juz: juz {ringkasanJuz}{:else}Belum ada juz dipilih{/if}
			</p>
			<div class="flex gap-3">
				<button type="button" onclick={() => (juz = [...JUZ])} class="text-sm font-semibold text-brand-700 dark:text-brand-300 hover:underline min-h-11">Pilih semua</button>
				<button type="button" onclick={() => (juz = [])} disabled={juz.length === 0} class="text-sm font-semibold text-neutral-600 dark:text-neutral-400 hover:underline min-h-11 disabled:opacity-40 disabled:no-underline">Kosongkan</button>
			</div>
		</div>
	</fieldset>

	<fieldset class="space-y-2 min-w-0">
		<legend class={labelClass}>Bahasa</legend>
		{#each form.bahasa as b, i (i)}
			<div class="flex gap-2">
				<input bind:value={b.bahasa} maxlength="30" placeholder="Arab, Inggris, ..." aria-label="Bahasa" class="{inputBase} min-w-0 flex-1" />
				<select bind:value={b.tingkat} aria-label="Tingkat" class="{inputBase} w-28 shrink-0">
					<option value="pasif">Pasif</option>
					<option value="aktif">Aktif</option>
				</select>
				<button
					type="button"
					onclick={() => hapusBahasa(i)}
					aria-label="Hapus bahasa"
					class="shrink-0 inline-flex items-center justify-center w-11 rounded-xl text-neutral-500 hover:bg-red-500/10 hover:text-red-600"><X class="w-4 h-4" /></button
				>
			</div>
		{/each}
		<button type="button" onclick={tambahBahasa} class="inline-flex items-center gap-1.5 text-sm font-semibold text-brand-700 dark:text-brand-300 hover:underline min-h-11"
			><Plus class="w-4 h-4" /> Tambah bahasa</button
		>
	</fieldset>

	<label class={labelClass}
		>Profil profesional singkat<textarea bind:value={form.ringkasan} rows="4" maxlength="2000" class={`${inputClass} mt-1.5 resize-y`}></textarea></label
	>
	<label class={labelClass}
		>Pengalaman mengajar<textarea bind:value={form.pengalaman_mengajar} rows="4" maxlength="4000" placeholder="Satu baris per pengalaman" class={`${inputClass} mt-1.5 resize-y`}
		></textarea></label
	>
	<label class={labelClass}
		>Riwayat pendidikan<textarea bind:value={form.riwayat_pendidikan} rows="4" maxlength="4000" placeholder="Formal dan non formal" class={`${inputClass} mt-1.5 resize-y`}
		></textarea></label
	>
	<label class={labelClass}
		>Sanad dan riwayat Al-Qur'an<textarea bind:value={form.sanad} rows="3" maxlength="4000" placeholder="Riwayat, thariq, dan guru sanad" class={`${inputClass} mt-1.5 resize-y`}
		></textarea></label
	>

	<fieldset class="space-y-3 min-w-0">
		<legend class={labelClass}>Field tambahan</legend>
		<p class="text-sm text-neutral-600 dark:text-neutral-400">Tambahkan isian lain yang dibutuhkan, misalnya Prestasi atau Pendidikan non formal. Field kosong tidak disimpan.</p>
		{#each form.field_tambahan as f, i (i)}
			<div class="rounded-xl border border-neutral-200 dark:border-neutral-800 p-3 space-y-2">
				<div class="flex gap-2">
					<input
						bind:value={f.label}
						maxlength="60"
						list="{uid}-label"
						placeholder="Nama field, mis. Prestasi"
						aria-label="Nama field tambahan {i + 1}"
						class="{inputBase} min-w-0 flex-1 font-medium"
					/>
					<button type="button" onclick={() => geserField(i, -1)} disabled={i === 0} aria-label="Naikkan field" class="{iconBtn} hover:bg-neutral-500/10 disabled:opacity-30"
						><ArrowUp class="w-4 h-4" /></button
					>
					<button
						type="button"
						onclick={() => geserField(i, 1)}
						disabled={i === form.field_tambahan.length - 1}
						aria-label="Turunkan field"
						class="{iconBtn} hover:bg-neutral-500/10 disabled:opacity-30"><ArrowDown class="w-4 h-4" /></button
					>
					<button type="button" onclick={() => hapusField(i)} aria-label="Hapus field" class="{iconBtn} hover:bg-red-500/10 hover:text-red-600"><Trash2 class="w-4 h-4" /></button>
				</div>
				<textarea bind:value={f.isi} rows="3" maxlength="4000" aria-label="Isi {f.label || `field tambahan ${i + 1}`}" class={`${inputClass} resize-y`}></textarea>
			</div>
		{/each}
		<datalist id="{uid}-label">
			{#each saranLabel as l (l)}<option value={l}></option>{/each}
		</datalist>
		{#if form.field_tambahan.length < FIELD_MAKS}
			<div class="flex flex-wrap items-center gap-2">
				<button type="button" onclick={() => tambahField()} class="inline-flex items-center gap-1.5 text-sm font-semibold text-brand-700 dark:text-brand-300 hover:underline min-h-11"
					><Plus class="w-4 h-4" /> Tambah field</button
				>
				{#each saranLabel.slice(0, 6) as l (l)}
					<button
						type="button"
						onclick={() => tambahField(l)}
						class="inline-flex items-center gap-1 min-h-11 px-3 rounded-full border border-neutral-300 dark:border-neutral-700 text-sm text-neutral-700 dark:text-neutral-300 hover:border-gold-500"
						><Plus class="w-3.5 h-3.5" /> {l}</button
					>
				{/each}
			</div>
		{:else}
			<p class="text-sm text-neutral-500">Maksimal {FIELD_MAKS} field tambahan.</p>
		{/if}
	</fieldset>

	{#if localError}<p class="text-sm font-medium text-red-600 dark:text-red-400" role="alert">{localError}</p>{/if}
	<div class="pt-4 border-t border-neutral-200/80 dark:border-white/[0.04] flex justify-end">
		<button
			type="submit"
			disabled={saving}
			class="inline-flex items-center gap-2 px-5 py-2.5 min-h-11 rounded-xl bg-brand-700 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 hover:bg-brand-800 text-white text-sm font-semibold disabled:opacity-50"
			><Save class="w-4 h-4" /> {saving ? "Menyimpan..." : "Simpan profil"}</button
		>
	</div>
</form>
