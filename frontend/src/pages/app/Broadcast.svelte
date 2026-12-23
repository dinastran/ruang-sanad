<script lang="ts">
	import { inertia } from "@inertiajs/svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import type { User } from "@lib/types";
	import { MEDIA_LABEL, labelStatus, kelasStatus, type BroadcastRingkas, type Perangkat, type Pengaturan } from "@lib/broadcast";
	import { Contact, Megaphone, Plus, Settings, Smartphone, MessageCircleReply } from "lucide-svelte";

	interface Props { user?: User; broadcasts: BroadcastRingkas[] | null; perangkat: Perangkat[] | null; pengaturan: Pengaturan }
	let props: Props = $props();
	let list = $derived(props.broadcasts ?? []);
	let perangkat = $derived(props.perangkat ?? []);
	let isAdmin = $derived(props.user?.role === "super_admin");

	const n = (b: BroadcastRingkas, k: string) => b.per_status?.[k] ?? 0;
	const btn = "inline-flex h-9 items-center gap-1.5 rounded-lg px-3 text-sm font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500";
</script>

<svelte:head><title>Broadcast WhatsApp · Ruang Sanad</title></svelte:head>
<AppLayout user={props.user}>
	<div class="mx-auto max-w-6xl space-y-5 p-4 sm:p-6">
		<header class="flex flex-wrap items-start justify-between gap-3">
			<div>
				<h1 class="flex items-center gap-2 text-xl font-bold text-neutral-900 dark:text-white"><Megaphone class="h-5 w-5" /> Broadcast WhatsApp</h1>
				<p class="mt-1 text-sm text-neutral-600 dark:text-neutral-400">
					Kirim pesan ke lead, santri, peserta program, atau kontak impor. Pesan keluar satu per satu dengan jeda acak
					{props.pengaturan.jeda_min_detik}–{props.pengaturan.jeda_max_detik} detik, maksimal {props.pengaturan.batas_harian} pesan per nomor per hari,
					pukul {props.pengaturan.jam_mulai}–{props.pengaturan.jam_selesai} WIB.
				</p>
			</div>
			<div class="flex flex-wrap gap-2">
				<a href="/app/broadcast/kontak" use:inertia class="{btn} border border-neutral-200 bg-white text-neutral-700 hover:bg-neutral-50 dark:border-white/10 dark:bg-neutral-900 dark:text-neutral-200"><Contact class="h-4 w-4" /> Daftar kontak</a>
				<a href="/app/broadcast/pengaturan" use:inertia class="{btn} border border-neutral-200 bg-white text-neutral-700 hover:bg-neutral-50 dark:border-white/10 dark:bg-neutral-900 dark:text-neutral-200"><Settings class="h-4 w-4" /> {isAdmin ? "Pengaturan" : "Nomor berhenti"}</a>
				{#if perangkat.length}
					<a href="/app/broadcast/baru" use:inertia class="{btn} bg-brand-700 text-white hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400"><Plus class="h-4 w-4" /> Broadcast baru</a>
				{/if}
			</div>
		</header>

		{#if !perangkat.length}
			<div class="rounded-xl border border-amber-300 bg-amber-50 p-4 text-sm text-amber-900 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200">
				Belum ada device GOWA untuk broadcast. Admin perlu mengisi <code>GOWA_BROADCAST_DEVICES</code> di server agar menu ini bisa mengirim.
			</div>
		{:else}
			<section class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
				{#each perangkat as d (d.device_id)}
					<div class="rounded-xl border border-neutral-200 bg-white p-3 dark:border-white/10 dark:bg-neutral-900">
						<div class="flex items-center gap-2 text-sm font-semibold text-neutral-800 dark:text-neutral-100"><Smartphone class="h-4 w-4" /> {d.label}</div>
						<div class="mt-1 text-xs text-neutral-600 dark:text-neutral-400">
							Hari ini {d.terkirim_hari_ini}/{props.pengaturan.batas_harian} terkirim · {d.antre} antre
						</div>
					</div>
				{/each}
			</section>
		{/if}

		<section class="overflow-hidden rounded-xl border border-neutral-200 bg-white dark:border-white/10 dark:bg-neutral-900">
			{#if !list.length}
				<p class="p-6 text-center text-sm text-neutral-500">Belum ada broadcast.</p>
			{:else}
				<div class="overflow-x-auto">
					<table class="w-full text-sm">
						<thead class="bg-neutral-50 text-left text-xs uppercase text-neutral-500 dark:bg-white/[0.03]">
							<tr>
								<th class="px-3 py-2">Judul</th>
								<th class="px-3 py-2">Status</th>
								<th class="px-3 py-2">Progres</th>
								<th class="px-3 py-2">Dibalas</th>
								<th class="px-3 py-2">Mulai</th>
							</tr>
						</thead>
						<tbody class="divide-y divide-neutral-100 dark:divide-white/5">
							{#each list as b (b.id)}
								<tr class="hover:bg-neutral-50 dark:hover:bg-white/[0.03]">
									<td class="px-3 py-2">
										<a href={`/app/broadcast/${b.id}`} use:inertia class="font-semibold text-neutral-900 hover:underline dark:text-white">{b.judul}</a>
										<div class="text-xs text-neutral-500">
											{b.device_id}{b.media_jenis ? ` · ${MEDIA_LABEL[b.media_jenis]}` : ""}{b.rangkaian_id ? ` · langkah ${b.langkah_ke}${b.langkah_ke > 1 ? ` (+${b.jeda_hari} hari)` : ""}` : ""} · oleh {b.pembuat || "-"}
										</div>
									</td>
									<td class="px-3 py-2"><span class="rounded-full px-2 py-0.5 text-xs font-semibold {kelasStatus(b)}">{labelStatus(b)}</span></td>
									<td class="px-3 py-2 text-xs text-neutral-700 dark:text-neutral-300">
										{#if b.jumlah}
											{n(b, "terkirim")}/{b.jumlah} terkirim
											{#if n(b, "gagal") + n(b, "tidak_pasti")}<span class="text-error"> · {n(b, "gagal") + n(b, "tidak_pasti")} perlu dicek</span>{/if}
										{:else}-{/if}
									</td>
									<td class="px-3 py-2 text-xs">{#if b.dibalas}<span class="inline-flex items-center gap-1"><MessageCircleReply class="h-3.5 w-3.5" /> {b.dibalas}</span>{:else}-{/if}</td>
									<td class="px-3 py-2 text-xs text-neutral-600 dark:text-neutral-400">{b.mulai_at || (b.status === "draf" ? "-" : "Secepatnya")}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{/if}
		</section>
	</div>
</AppLayout>
