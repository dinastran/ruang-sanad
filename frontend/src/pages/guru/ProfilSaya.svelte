<script lang="ts">
	import AppLayout from "@layouts/AppLayout.svelte";
	import GuruProfilForm from "@components/guru/GuruProfilForm.svelte";
	import GuruFotoUpload from "@components/guru/GuruFotoUpload.svelte";
	import GuruDokumenList from "@components/guru/GuruDokumenList.svelte";
	import type { GuruDokumen, GuruProfil, User } from "@lib/types";

	interface GuruSaya {
		id: number;
		nama: string;
		gelar: string;
		no_wa: string;
		email: string;
		foto: string;
	}
	interface Props {
		user?: User;
		guru: GuruSaya;
		profil: GuruProfil;
		dokumen?: GuruDokumen[];
		labelField?: string[];
		success?: string;
		error?: string;
	}
	let { user, guru, profil, dokumen = [], labelField = [], success, error }: Props = $props();
</script>

<AppLayout {user} group="guru-profil">
	<div class="pt-8 pb-10 border-b border-neutral-200/80 dark:border-white/[0.04]">
		<div class="max-w-4xl mx-auto px-4 sm:px-6">
			<h1 class="text-2xl sm:text-3xl font-semibold text-neutral-900 dark:text-white">Profil Saya</h1>
			<p class="mt-2 text-neutral-600 dark:text-neutral-400">Lengkapi profil, foto, dan dokumen pendukung Anda. Data ini dilihat Koordinator Guru.</p>
		</div>
	</div>
	<div class="max-w-4xl mx-auto px-4 sm:px-6 py-8 space-y-6">
		{#if success}<div class="rounded-xl bg-green-500/10 border border-green-500/20 p-4 text-sm font-medium text-green-700 dark:text-green-400">{success}</div>{/if}
		{#if error}<div class="rounded-xl bg-red-500/10 border border-red-500/20 p-4 text-sm font-medium text-red-700 dark:text-red-400">{error}</div>{/if}

		<section class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-5 sm:p-6 space-y-5">
			<GuruFotoUpload foto={guru.foto} nama={guru.nama} action="/app/guru/profil/foto" />
			<dl class="grid sm:grid-cols-3 gap-4 text-sm">
				<div><dt class="text-neutral-500">Nama</dt><dd class="mt-0.5 font-medium text-neutral-900 dark:text-white break-words">{guru.nama}{guru.gelar ? `, ${guru.gelar}` : ""}</dd></div>
				<div><dt class="text-neutral-500">No. WhatsApp</dt><dd class="mt-0.5 font-medium text-neutral-900 dark:text-white break-words">{guru.no_wa || "—"}</dd></div>
				<div><dt class="text-neutral-500">Email</dt><dd class="mt-0.5 font-medium text-neutral-900 dark:text-white break-words">{guru.email || "—"}</dd></div>
			</dl>
			<p class="text-xs text-neutral-500">Nama, nomor WhatsApp, dan email diubah oleh Koordinator Guru. Hubungi koordinator bila ada yang salah.</p>
		</section>

		<GuruProfilForm {profil} {labelField} action="/app/guru/profil" />
		<GuruDokumenList {dokumen} base="/app/guru/profil/dokumen" />
	</div>
</AppLayout>
