<script lang="ts">
	import { inertia, router } from "@inertiajs/svelte";
	import { untrack } from "svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import type { Flash, User } from "@lib/types";
	import { Toast } from "@lib/notifications/toast";
	import type { Optout, Pengaturan, Perangkat } from "@lib/broadcast";
	import { ArrowLeft, Save, Smartphone, Ban } from "lucide-svelte";

	interface Props { user?: User; pengaturan: Pengaturan; optout: Optout[] | null; optoutTotal: number; perangkat: Perangkat[] | null }
	let props: Props = $props();
	let set = $state(untrack(() => ({ ...props.pengaturan })));
	let baru = $state({ nomor: "", alasan: "" });
	let busy = $state(false);
	let optout = $derived(props.optout ?? []);
	let isAdmin = $derived(props.user?.role === "super_admin");

	const input = "w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 focus:border-gold-500 focus:outline-none focus:ring-2 focus:ring-gold-500/30 dark:border-white/10 dark:bg-neutral-950 dark:text-neutral-100";
	const card = "rounded-xl border border-neutral-200 bg-white p-4 dark:border-white/10 dark:bg-neutral-900";
	const label = "mb-1 block text-xs font-semibold text-neutral-600 dark:text-neutral-400";
	const btnUtama = "inline-flex h-9 items-center gap-1.5 rounded-lg bg-brand-700 px-3 text-sm font-semibold text-white hover:bg-brand-800 disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400";
	const SUMBER: Record<string, string> = { balasan: "Balas STOP", manual: "Ditambah admin" };

	function post(url: string, data: Record<string, unknown>, onDone?: () => void) {
		busy = true;
		router.post(url, data, {
			preserveScroll: true,
			onSuccess: (p: { props: Record<string, unknown> }) => {
				const flash = p.props.flash as Flash | undefined;
				if (flash?.error) { Toast(flash.error, "error"); return; }
				if (flash?.success) Toast(flash.success, "success");
				onDone?.();
			},
			onFinish: () => (busy = false),
		});
	}

	function hapus(o: Optout) {
		if (!confirm(`Izinkan ${o.phone} menerima broadcast lagi? Lakukan hanya bila orangnya sendiri yang meminta.`)) return;
		post("/app/broadcast/optout/hapus", { nomor: o.phone });
	}
</script>

<svelte:head><title>Pengaturan Broadcast · Ruang Sanad</title></svelte:head>
<AppLayout user={props.user}>
	<div class="mx-auto max-w-4xl space-y-4 p-4 sm:p-6">
		<a href="/app/broadcast" use:inertia class="inline-flex items-center gap-1 text-sm text-neutral-600 hover:underline dark:text-neutral-400"><ArrowLeft class="h-4 w-4" /> Broadcast</a>
		<h1 class="text-xl font-bold text-neutral-900 dark:text-white">Pengaturan broadcast</h1>

		<form class="{card} space-y-3" onsubmit={(e) => { e.preventDefault(); post("/app/broadcast/pengaturan", set); }}>
			<h2 class="font-semibold text-neutral-900 dark:text-white">Batas pengiriman</h2>
			<p class="text-xs text-neutral-600 dark:text-neutral-400">Berlaku untuk semua broadcast, termasuk yang sedang berjalan. Jeda yang terlalu pendek atau jumlah harian yang terlalu besar membuat nomor lebih mudah diblokir WhatsApp.</p>
			<div class="grid gap-3 sm:grid-cols-3">
				<div><label class={label} for="jmin">Jeda minimal (detik)</label><input id="jmin" type="number" min="10" max="3600" class={input} disabled={!isAdmin} bind:value={set.jeda_min_detik} /></div>
				<div><label class={label} for="jmax">Jeda maksimal (detik)</label><input id="jmax" type="number" min="10" max="3600" class={input} disabled={!isAdmin} bind:value={set.jeda_max_detik} /></div>
				<div><label class={label} for="bh">Maksimal pesan per nomor per hari</label><input id="bh" type="number" min="1" max="1000" class={input} disabled={!isAdmin} bind:value={set.batas_harian} /></div>
				<div><label class={label} for="jm">Mulai kirim (WIB)</label><input id="jm" type="time" class={input} disabled={!isAdmin} bind:value={set.jam_mulai} /></div>
				<div><label class={label} for="js">Berhenti kirim (WIB)</label><input id="js" type="time" class={input} disabled={!isAdmin} bind:value={set.jam_selesai} /></div>
			</div>
			<div><label class={label} for="ts">Kalimat berhenti di akhir pesan</label>
				<input id="ts" class={input} maxlength="300" disabled={!isAdmin} bind:value={set.teks_stop} /></div>
			{#if isAdmin}<button type="submit" class={btnUtama} disabled={busy}><Save class="h-4 w-4" /> Simpan pengaturan</button>{:else}<p class="text-xs text-neutral-500">Hanya super admin yang bisa mengubah batas ini.</p>{/if}
		</form>

		<section class="{card} space-y-2">
			<h2 class="font-semibold text-neutral-900 dark:text-white">Device broadcast</h2>
			{#each props.perangkat ?? [] as d (d.device_id)}
				<div class="flex items-center gap-2 text-sm"><Smartphone class="h-4 w-4" /> {d.label} <span class="text-xs text-neutral-500">({d.device_id}) · hari ini {d.terkirim_hari_ini} terkirim · {d.antre} antre</span></div>
			{:else}
				<p class="text-sm text-neutral-600 dark:text-neutral-400">Belum ada device.</p>
			{/each}
			<p class="text-xs text-neutral-600 dark:text-neutral-400">Device dan API key diatur di server lewat <code>GOWA_BROADCAST_DEVICES</code>, tidak disimpan di database. Kirim gambar, video, atau file butuh API key dengan izin REST Tools.</p>
		</section>

		<section class="{card} space-y-3">
			<h2 class="flex items-center gap-2 font-semibold text-neutral-900 dark:text-white"><Ban class="h-4 w-4" /> Nomor yang tidak menerima broadcast ({props.optoutTotal})</h2>
			<form class="grid gap-2 sm:grid-cols-[1fr_1fr_auto]" onsubmit={(e) => { e.preventDefault(); post("/app/broadcast/optout", baru, () => (baru = { nomor: "", alasan: "" })); }}>
				<input class={input} placeholder="Nomor WA, mis. 0812..." bind:value={baru.nomor} />
				<input class={input} placeholder="Alasan (opsional)" maxlength="200" bind:value={baru.alasan} />
				<button type="submit" class={btnUtama} disabled={busy || !baru.nomor.trim()}>Tambah</button>
			</form>
			<div class="overflow-x-auto">
				<table class="w-full text-sm">
					<thead class="text-left text-xs uppercase text-neutral-500"><tr><th class="py-2 pr-3">Nomor</th><th class="py-2 pr-3">Sumber</th><th class="py-2 pr-3">Sejak</th><th class="py-2"></th></tr></thead>
					<tbody class="divide-y divide-neutral-100 dark:divide-white/5">
						{#each optout as o (o.phone)}
							<tr>
								<td class="py-2 pr-3">{o.phone}{#if o.alasan}<div class="text-xs text-neutral-500">{o.alasan}</div>{/if}</td>
								<td class="py-2 pr-3 text-xs">{SUMBER[o.sumber] ?? o.sumber}</td>
								<td class="py-2 pr-3 text-xs text-neutral-600 dark:text-neutral-400">{o.created_at}</td>
								<td class="py-2 text-right">{#if isAdmin}<button type="button" class="text-xs text-error hover:underline" disabled={busy} onclick={() => hapus(o)}>Izinkan lagi</button>{/if}</td>
							</tr>
						{:else}
							<tr><td colspan="4" class="py-4 text-center text-neutral-500">Belum ada nomor.</td></tr>
						{/each}
					</tbody>
				</table>
			</div>
			{#if props.optoutTotal > optout.length}<p class="text-xs text-neutral-500">Menampilkan {optout.length} terbaru dari {props.optoutTotal}.</p>{/if}
		</section>
	</div>
</AppLayout>
