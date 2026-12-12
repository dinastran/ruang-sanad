<script lang="ts">
 import { inertia, router } from "@inertiajs/svelte";
 import AppLayout from "@layouts/AppLayout.svelte";
 import RiayahDialog from "@components/riayah/RiayahDialog.svelte";
 import type { Flash, User } from "@lib/types";
 import { Toast } from "@lib/notifications/toast";
 import { STAGE_LABELS, relativeTime } from "@lib/leads";
 import { fmt, panel, type Priority, type DismissedPriority } from "@components/lead-dashboard/types";
 import { ArrowLeft, ArrowUpRight, Search, Inbox, ClipboardList, Headset, EyeOff, Undo2, Check } from "lucide-svelte";

 interface Queue {
  items: Priority[]; total: number; page: number; per_page: number; query: string; reason: string;
  view: string; dismissed: DismissedPriority[] | null; handoff_open: number;
 }
 interface Props { user?: User; queue: Queue; can_edit?: boolean; dismiss_reasons?: Record<string, string> }
 let props: Props = $props();
 let queue = $derived(props.queue);
 let canEdit = $derived(!!props.can_edit);
 let dismissedView = $derived(queue.view === "dikeluarkan");
 let search = $state(props.queue.query);
 let loading = $state(false);
 let busy = $state(false);

 const filters = [
  { key: "", title: "Semua prioritas" },
  { key: "handoff", title: "CS AI butuh admin" },
  { key: "verify", title: "Verifikasi pembayaran" },
  { key: "convert", title: "Konversi santri" },
  { key: "review", title: "Tinjau data" },
  { key: "reply", title: "Balas pesan" },
 ];
 const reasonOrder = ["iseng_spam", "salah_sambung", "ditangani_di_luar", "lainnya"];
 let reasonOptions = $derived(reasonOrder.filter((k) => props.dismiss_reasons?.[k]).map((k) => ({ key: k, label: props.dismiss_reasons![k] })));
 const color = (category: string) =>
  category === "handoff" ? "bg-error/10 text-error"
  : category === "verify" ? "bg-amber-500/10 text-amber-800 dark:text-amber-300"
  : category === "convert" ? "bg-emerald-500/10 text-emerald-800 dark:text-emerald-300"
  : category === "review" ? "bg-blue-500/10 text-blue-800 dark:text-blue-300"
  : "bg-neutral-100 text-neutral-700 dark:bg-white/10 dark:text-neutral-200";
 let pages = $derived(Math.max(1, Math.ceil(queue.total / queue.per_page)));
 const btnSmall = "inline-flex h-8 items-center gap-1.5 rounded-lg border border-neutral-200 bg-white px-2.5 text-xs font-semibold text-neutral-700 hover:bg-neutral-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50 dark:border-white/10 dark:bg-neutral-900 dark:text-neutral-200 dark:hover:bg-white/[0.06]";

 function go(reason = queue.reason, page = 1, q = search, view = queue.view) {
  const params = new URLSearchParams();
  if (q.trim()) params.set("q", q.trim());
  if (view) params.set("view", view);
  else if (reason) params.set("reason", reason);
  if (page > 1) params.set("page", String(page));
  router.get("/app/leads/prioritas?" + params.toString(), {}, {
   preserveScroll: true,
   onStart: () => (loading = true),
   onFinish: () => (loading = false),
  });
 }

 // Inertia POST, then a toast with the server's flash message.
 function post(url: string, data: Record<string, unknown>, onDone?: () => void) {
  busy = true;
  router.post(url, data, {
   preserveScroll: true,
   preserveState: true,
   onSuccess: (p: { props: Record<string, unknown> }) => {
    const flash = p.props.flash as Flash | undefined;
    if (flash?.error) { Toast(flash.error, "error"); return; }
    if (flash?.success) Toast(flash.success, "success");
    onDone?.();
   },
   onFinish: () => (busy = false),
  });
 }

 // --- Keluarkan dialog ---
 let target = $state<Priority | null>(null);
 let form = $state({ reason: "", note: "", spam: false });
 let noteNeeded = $derived(form.reason === "lainnya");
 let formValid = $derived(!!form.reason && (!noteNeeded || form.note.trim().length > 0));
 function openDismiss(lead: Priority) {
  target = lead;
  form = { reason: "", note: "", spam: false };
 }
 function pickReason(key: string) {
  form.reason = key;
  form.spam = key === "iseng_spam";
 }
 // Last lead taken out on this page, for the undo bar.
 let undo = $state<{ id: number; name: string } | null>(null);
 function submitDismiss() {
  if (!target || !formValid) return;
  const lead = target;
  post(`/app/leads/${lead.id}/prioritas/keluarkan`, { reason: form.reason, note: form.note.trim(), spam: form.spam }, () => {
   target = null;
   undo = { id: lead.id, name: lead.name || "Tanpa nama" };
  });
 }
 function restore(id: number) {
  post(`/app/leads/${id}/prioritas/kembalikan`, {}, () => { if (undo?.id === id) undo = null; });
 }
 function resolveHandoff(lead: Priority) {
  post(`/app/leads/${lead.id}/handoff/selesai`, {});
 }
</script>

<svelte:head><title>Prioritas Lead Aktif · Ruang Sanad</title></svelte:head>
<AppLayout user={props.user}>
 <div class="mx-auto max-w-7xl space-y-5 px-4 py-6 sm:px-6 lg:py-8">
  <header class="flex flex-wrap items-end justify-between gap-4">
   <div>
    <a href="/app/leads/dashboard" use:inertia class="inline-flex items-center gap-1 text-xs font-medium text-neutral-500 hover:text-brand-700 dark:text-neutral-400"><ArrowLeft size={14}/> Dashboard CRM</a>
    <p class="mt-4 text-[11px] font-semibold uppercase tracking-[0.12em] text-gold-700 dark:text-gold-300">Antrean kerja CS</p>
    <h1 class="mt-1 text-[28px] font-semibold tracking-tight text-neutral-950 dark:text-white">Prioritas lead aktif</h1>
    <p class="mt-1 max-w-2xl text-sm text-neutral-500 dark:text-neutral-400">Lead yang memerlukan tindakan sekarang, di seluruh periode. Prioritas berdasarkan tahap dan kondisi percakapan, bukan prediksi closing.</p>
   </div>
   <a href="/app/leads?view=list" use:inertia class="inline-flex h-10 items-center gap-2 rounded-lg border border-neutral-200 bg-white px-3 text-sm font-medium text-neutral-700 hover:bg-neutral-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 dark:border-white/10 dark:bg-neutral-900 dark:text-neutral-200"><ClipboardList size={16}/> Semua leads <ArrowUpRight size={14}/></a>
  </header>

  {#if queue.handoff_open > 0 && queue.reason !== "handoff" && !dismissedView}
   <button type="button" onclick={() => go("handoff", 1, search, "")} disabled={loading}
    class="flex w-full items-center gap-3 rounded-xl border border-error/25 bg-error/[0.06] px-4 py-3 text-left transition-colors hover:bg-error/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50">
    <span class="rounded-lg bg-error/10 p-2 text-error"><Headset size={18}/></span>
    <span class="min-w-0 flex-1">
     <span class="block text-sm font-semibold text-neutral-950 dark:text-white">{fmt(queue.handoff_open)} lead menunggu admin</span>
     <span class="block text-xs text-neutral-600 dark:text-neutral-400">CS AI tidak bisa menjawab dan sudah dijeda. Balas dari HP CS, atau tandai Selesai.</span>
    </span>
    <ArrowUpRight size={17} class="shrink-0 text-error"/>
   </button>
  {/if}

  <section class={panel+" overflow-hidden"} aria-label="Filter prioritas lead">
   <div class="flex flex-wrap items-center justify-between gap-3 border-b border-neutral-100 px-5 py-4 dark:border-white/[0.07]">
    <div>
     <p class="text-sm font-medium text-neutral-500 dark:text-neutral-400">{dismissedView ? "Lead yang dikeluarkan" : "Total antrean sesuai filter"}</p>
     <p class="mt-0.5 text-3xl font-semibold tracking-tight tabular-nums text-neutral-950 dark:text-white">{fmt(queue.total)} <span class="text-sm font-normal text-neutral-500">lead</span></p>
    </div>
    <form onsubmit={(e) => {e.preventDefault();go(queue.reason,1);}} class="flex w-full max-w-sm gap-2 sm:w-auto" role="search">
     <label for="priority-search" class="sr-only">Cari nama atau ID lead</label>
     <div class="relative min-w-0 flex-1">
      <Search size={16} class="pointer-events-none absolute left-3 top-3 text-neutral-400"/>
      <input id="priority-search" type="search" placeholder="Nama atau ID lead" bind:value={search} class="h-10 w-full rounded-lg border border-neutral-200 bg-white pl-9 pr-3 text-sm text-neutral-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 dark:border-white/10 dark:bg-neutral-900 dark:text-white" />
     </div>
     <button type="submit" disabled={loading} class="rounded-lg bg-brand-700 px-4 text-sm font-semibold text-white hover:bg-brand-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50">Cari</button>
    </form>
   </div>
   <div class="flex gap-2 overflow-x-auto p-3 sm:px-5" role="group" aria-label="Filter alasan tindakan">
    {#each filters as f}
     {@const active = !dismissedView && queue.reason===f.key}
     <button type="button" onclick={() => go(f.key,1,search,"")} aria-pressed={active} disabled={loading}
      class={"inline-flex shrink-0 items-center gap-1.5 rounded-lg border px-3 py-2 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50 "+(active?"border-brand-500/30 bg-brand-500/10 text-brand-800 dark:text-brand-300":"border-neutral-200 bg-white text-neutral-600 hover:bg-neutral-50 dark:border-white/10 dark:bg-neutral-900 dark:text-neutral-300")}>
      {f.title}
      {#if f.key === "handoff" && queue.handoff_open > 0}<span class="rounded bg-error/15 px-1.5 text-[11px] tabular-nums text-error">{fmt(queue.handoff_open)}</span>{/if}
     </button>
    {/each}
    <span class="mx-1 w-px shrink-0 bg-neutral-200 dark:bg-white/10" aria-hidden="true"></span>
    <button type="button" onclick={() => go("",1,search,"dikeluarkan")} aria-pressed={dismissedView} disabled={loading}
     class={"inline-flex shrink-0 items-center gap-1.5 rounded-lg border px-3 py-2 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50 "+(dismissedView?"border-brand-500/30 bg-brand-500/10 text-brand-800 dark:text-brand-300":"border-neutral-200 bg-white text-neutral-600 hover:bg-neutral-50 dark:border-white/10 dark:bg-neutral-900 dark:text-neutral-300")}>
     <EyeOff size={13}/> Dikeluarkan
    </button>
   </div>
  </section>

  {#if undo && !dismissedView}
   <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-neutral-200 bg-neutral-50 px-4 py-3 text-sm text-neutral-700 dark:border-white/10 dark:bg-white/[0.04] dark:text-neutral-200" role="status">
    <span><strong>{undo.name}</strong> (L-{undo.id}) dikeluarkan dari prioritas. Bila lead chat lagi, lead otomatis masuk antrean lagi.</span>
    <button type="button" class={btnSmall} disabled={busy} onclick={() => undo && restore(undo.id)}><Undo2 size={14}/> Batalkan</button>
   </div>
  {/if}

  <section class={panel+" overflow-hidden"} aria-labelledby="priority-list-heading" aria-busy={loading}>
   <div class="flex flex-wrap items-center justify-between gap-2 border-b border-neutral-100 px-5 py-4 dark:border-white/[0.07]">
    <h2 id="priority-list-heading" class="text-sm font-semibold text-neutral-950 dark:text-white">{dismissedView ? "Dikeluarkan dari prioritas" : "Daftar tindakan"}</h2>
    <span class="text-xs text-neutral-500 dark:text-neutral-400">{dismissedView ? "Lead yang chat lagi otomatis kembali ke antrean. Lead spam tidak dihitung di laporan funnel." : "Urutan: handoff admin, verifikasi, konversi, peninjauan, balas pesan. Yang lebih lama didahulukan."}</span>
   </div>

   {#if dismissedView}
    {@const rows = queue.dismissed ?? []}
    {#if rows.length===0}
     <div class="flex flex-col items-center gap-2 px-5 py-16 text-center">
      <Inbox size={24} class="text-neutral-400"/>
      <p class="text-sm font-semibold text-neutral-800 dark:text-neutral-200">Belum ada lead yang dikeluarkan</p>
     </div>
    {:else}
     <div class="divide-y divide-neutral-100 dark:divide-white/[0.06]">
      {#each rows as lead (lead.id)}
       <div class="flex flex-col gap-2 px-5 py-4 sm:flex-row sm:items-center sm:justify-between">
        <a href={"/app/leads/"+lead.id} use:inertia class="group min-w-0 rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500">
         <p class="flex flex-wrap items-center gap-2 text-sm font-semibold text-neutral-950 group-hover:text-brand-700 dark:text-white">
          <span class="truncate">{lead.name || "Tanpa nama"}</span><span class="text-xs font-normal tabular-nums text-neutral-400">L-{lead.id}</span>
         </p>
         <div class="mt-1.5 flex flex-wrap items-center gap-2">
          <span class="rounded-md bg-neutral-100 px-2 py-0.5 text-xs font-medium text-neutral-700 dark:bg-white/10 dark:text-neutral-200">{lead.reason_label || lead.reason}</span>
          {#if lead.spam}<span class="rounded-md bg-error/10 px-2 py-0.5 text-xs font-medium text-error">Spam</span>{/if}
          <span class="text-xs text-neutral-500 dark:text-neutral-400">{STAGE_LABELS[lead.stage] || lead.stage} · dikeluarkan {relativeTime(lead.dismissed_at)}</span>
         </div>
        </a>
        {#if canEdit}
         <button type="button" class={btnSmall+" shrink-0 self-start sm:self-center"} disabled={busy} onclick={() => restore(lead.id)}><Undo2 size={14}/> Kembalikan</button>
        {/if}
       </div>
      {/each}
     </div>
    {/if}
   {:else if queue.items.length===0}
    <div class="flex flex-col items-center gap-2 px-5 py-16 text-center">
     <Inbox size={24} class="text-neutral-400"/>
     <p class="text-sm font-semibold text-neutral-800 dark:text-neutral-200">Tidak ada lead yang cocok</p>
     <p class="text-xs text-neutral-500 dark:text-neutral-400">Coba ganti filter atau kata pencarian.</p>
     <button type="button" onclick={() => {search="";go("",1,"","");}} class="mt-2 text-sm font-medium text-brand-700 hover:underline dark:text-brand-400">Hapus filter</button>
    </div>
   {:else}
    <div class="divide-y divide-neutral-100 dark:divide-white/[0.06]">
     {#each queue.items as lead (lead.id)}
      <div class="flex flex-col gap-3 px-5 py-4 sm:flex-row sm:items-center sm:justify-between">
       <a href={"/app/leads/"+lead.id} use:inertia class="group min-w-0 flex-1 rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500">
        <p class="flex flex-wrap items-center gap-2 text-sm font-semibold text-neutral-950 group-hover:text-brand-700 dark:text-white">
         <span class="truncate">{lead.name || "Tanpa nama"}</span><span class="text-xs font-normal tabular-nums text-neutral-400">L-{lead.id}</span>
        </p>
        <div class="mt-1.5 flex flex-wrap items-center gap-2">
         <span class={"rounded-md px-2 py-0.5 text-xs font-medium "+color(lead.category)}>{lead.reason}</span>
         {#if lead.spam}<span class="rounded-md bg-error/10 px-2 py-0.5 text-xs font-medium text-error">Spam</span>{/if}
         <span class="text-xs text-neutral-500 dark:text-neutral-400">{STAGE_LABELS[lead.stage] || lead.stage} · aktivitas {relativeTime(lead.activity_at)}</span>
        </div>
        {#if lead.category === "handoff" && (lead.handoff_reason || lead.handoff_summary)}
         <div class="mt-2 max-w-2xl rounded-lg border border-error/15 bg-error/[0.04] px-3 py-2 text-xs text-neutral-700 dark:text-neutral-300">
          {#if lead.handoff_reason}<p><span class="font-semibold">Alasan:</span> {lead.handoff_reason}</p>{/if}
          {#if lead.handoff_summary}<p class="mt-0.5 line-clamp-3 whitespace-pre-wrap break-words"><span class="font-semibold">Ringkasan CS AI:</span> {lead.handoff_summary}</p>{/if}
         </div>
        {/if}
       </a>
       {#if canEdit}
        <div class="flex shrink-0 gap-2">
         {#if lead.category === "handoff"}
          <button type="button" class={btnSmall} disabled={busy} onclick={() => resolveHandoff(lead)}><Check size={14}/> Selesai</button>
         {/if}
         <button type="button" class={btnSmall} disabled={busy} onclick={() => openDismiss(lead)}><EyeOff size={14}/> Keluarkan</button>
        </div>
       {/if}
      </div>
     {/each}
    </div>
   {/if}
   <footer class="flex flex-wrap items-center justify-between gap-3 border-t border-neutral-100 px-5 py-4 text-xs text-neutral-500 dark:border-white/[0.07] dark:text-neutral-400">
    <span>Halaman {queue.page} dari {pages} · {fmt(queue.total)} lead</span>
    <div class="flex gap-2">
     <button type="button" onclick={() => go(queue.reason,queue.page-1,queue.query)} disabled={queue.page<=1||loading} class="rounded-md border border-neutral-200 px-3 py-1.5 text-sm disabled:opacity-40 dark:border-white/10">Sebelumnya</button>
     <button type="button" onclick={() => go(queue.reason,queue.page+1,queue.query)} disabled={queue.page>=pages||loading} class="rounded-md border border-neutral-200 px-3 py-1.5 text-sm disabled:opacity-40 dark:border-white/10">Berikutnya</button>
    </div>
   </footer>
  </section>
 </div>
</AppLayout>

{#if target}
 <RiayahDialog title="Keluarkan dari prioritas" subtitle={`${target.name || "Tanpa nama"} · L-${target.id}`} busy={busy} onclose={() => (target = null)}>
  <p class="text-sm text-neutral-600 dark:text-neutral-400">Lead disembunyikan dari antrean. Bila lead chat lagi, lead otomatis masuk antrean lagi. Tercatat di riwayat lead dan bisa dibatalkan.</p>
  <fieldset class="mt-4">
   <legend class="text-sm font-medium text-neutral-800 dark:text-neutral-200">Alasan <span class="text-error">*</span></legend>
   <div class="mt-2 grid gap-2 sm:grid-cols-2">
    {#each reasonOptions as r}
     <label class={"flex cursor-pointer items-center rounded-lg border px-3 py-2 text-sm "+(form.reason===r.key?"border-brand-500 bg-brand-500/10 text-brand-700 dark:text-brand-300":"border-neutral-300 text-neutral-700 dark:border-neutral-700 dark:text-neutral-300")}>
      <input type="radio" class="sr-only" name="dismiss-reason" value={r.key} checked={form.reason===r.key} onchange={() => pickReason(r.key)} />{r.label}
     </label>
    {/each}
   </div>
  </fieldset>
  <label class="mt-4 block text-sm font-medium text-neutral-800 dark:text-neutral-200">Catatan {#if noteNeeded}<span class="text-error">*</span>{:else}<span class="font-normal text-neutral-500">(opsional)</span>{/if}
   <textarea rows="2" maxlength="300" bind:value={form.note} class="mt-1 w-full rounded-lg border border-neutral-300 bg-white px-3 py-2 text-sm text-neutral-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 dark:border-neutral-700 dark:bg-neutral-900 dark:text-white"></textarea>
  </label>
  <label class="mt-3 flex items-start gap-2 text-sm text-neutral-700 dark:text-neutral-300">
   <input type="checkbox" bind:checked={form.spam} class="mt-0.5 rounded border-neutral-300 text-brand-700 focus:ring-gold-500" />
   <span>Tandai sebagai spam <span class="block text-xs text-neutral-500">Lead spam tidak dihitung di laporan funnel, dashboard, dan export.</span></span>
  </label>
  <div class="mt-5 flex gap-2">
   <button type="button" class={btnSmall+" h-10 flex-1 justify-center text-sm"} disabled={busy} onclick={() => (target = null)}>Batal</button>
   <button type="button" class="inline-flex h-10 flex-1 items-center justify-center rounded-lg bg-brand-700 px-4 text-sm font-semibold text-white hover:bg-brand-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 disabled:opacity-50" disabled={busy || !formValid} onclick={submitDismiss}>Keluarkan</button>
  </div>
 </RiayahDialog>
{/if}
