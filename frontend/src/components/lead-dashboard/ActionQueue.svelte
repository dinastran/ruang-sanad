<script lang="ts">
 import { inertia } from "@inertiajs/svelte";
 import { ArrowUpRight, ChevronRight, ClipboardList, Headset } from "lucide-svelte";
 import { relativeTime } from "@lib/leads";
 import { fmt, panel, type Dashboard } from "./types";

 interface Props { d: Dashboard; canApproveFollowup: boolean; onreview: () => void }
 let { d, canApproveFollowup, onreview }: Props = $props();
 let counters = $derived([
  { label: "Perlu ditinjau", hint: "lead masuk pada periode", value: d.review_count, go: onreview, href: "" },
  { label: "Menunggu approval", hint: "follow-up", value: d.followup_pending, go: null, href: canApproveFollowup ? "/app/leads/followups" : "" },
  { label: "Gagal dikirim", hint: "follow-up", value: d.followup_failed, go: null, href: canApproveFollowup ? "/app/leads/followups" : "" },
 ]);
 let handoff = $derived(d.handoff ?? { open: 0, oldest_at: "", items: [] });
 const clickable = "flex w-full items-center justify-between gap-3 rounded-lg px-3 py-3 text-left transition-colors hover:bg-neutral-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 dark:hover:bg-white/[0.04]";
</script>

<section class={panel+" flex h-full flex-col overflow-hidden"} aria-labelledby="tindakan-title">
 <div class="px-5 pb-3 pt-5">
  <p class="text-[11px] font-semibold uppercase tracking-[0.09em] text-gold-700 dark:text-gold-300">Operasional CS</p>
  <h2 id="tindakan-title" class="mt-1 text-base font-semibold text-neutral-950 dark:text-white">Perlu tindakan</h2>
  <p class="mt-1 text-xs leading-relaxed text-neutral-500 dark:text-neutral-400">Antrean saat ini. Angka follow-up tidak terikat periode akuisisi.</p>
 </div>
 <div class="px-4 pb-2">
  {#if handoff.open > 0}
   <div class="rounded-xl border border-error/25 bg-error/[0.05] p-3">
    <a href="/app/leads/prioritas?reason=handoff" use:inertia class="group flex items-start gap-3 rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500">
     <span class="rounded-lg bg-error/10 p-2 text-error"><Headset size={18}/></span>
     <span class="min-w-0 flex-1">
      <span class="block text-sm font-semibold text-neutral-950 dark:text-white">{fmt(handoff.open)} lead menunggu admin</span>
      <span class="block text-xs text-neutral-600 dark:text-neutral-400">CS AI tidak bisa menjawab{handoff.oldest_at ? ` · terlama sejak ${relativeTime(handoff.oldest_at)}` : ""}</span>
     </span>
     <ArrowUpRight size={16} class="mt-1 shrink-0 text-error"/>
    </a>
    {#if handoff.items?.length}
     <ul class="mt-2 space-y-0.5 border-t border-error/15 pt-2">
      {#each handoff.items as lead (lead.id)}
       <li><a href={"/app/leads/"+lead.id} use:inertia class="flex items-center justify-between gap-2 rounded-md px-2 py-1.5 text-xs hover:bg-error/[0.06] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500">
        <span class="min-w-0 truncate"><span class="font-medium text-neutral-900 dark:text-neutral-100">{lead.name || "Tanpa nama"}</span>{#if lead.handoff_reason}<span class="text-neutral-500"> · {lead.handoff_reason}</span>{/if}</span>
        <span class="shrink-0 text-neutral-500">{relativeTime(lead.activity_at)}</span>
       </a></li>
      {/each}
     </ul>
    {/if}
   </div>
  {:else}
   <p class="flex items-center gap-2 rounded-lg px-3 py-2 text-xs text-neutral-500 dark:text-neutral-400"><Headset size={14}/> Tidak ada handoff CS AI yang menunggu admin.</p>
  {/if}
 </div>
 <div class="space-y-0.5 px-2">
  {#each counters as item}
   {#snippet content()}
    <span class="min-w-0"><span class="block text-sm font-medium text-neutral-800 dark:text-neutral-200">{item.label}</span><span class="block text-[11px] text-neutral-500">{item.hint}</span></span>
    <span class="flex shrink-0 items-center gap-2"><span class="rounded-md bg-neutral-100 px-2 py-0.5 text-sm font-semibold tabular-nums text-neutral-800 dark:bg-white/10 dark:text-neutral-200">{fmt(item.value)}</span><ChevronRight size={14} class="text-neutral-400"/></span>
   {/snippet}
   {#if item.go}<button type="button" onclick={item.go} class={clickable}>{@render content()}</button>
   {:else if item.href}<a href={item.href} use:inertia class={clickable}>{@render content()}</a>
   {:else}<div class={clickable.replace("hover:bg-neutral-50","")}>{@render content()}</div>{/if}
  {/each}
 </div>
 <div class="mt-auto p-4 pt-5">
  <a href="/app/leads/prioritas" use:inertia class="group flex items-center gap-3 rounded-xl border border-brand-600/20 bg-brand-700/[0.06] p-4 transition-colors hover:bg-brand-700/[0.10] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-gold-500 dark:border-brand-400/15">
   <span class="rounded-lg bg-brand-700/10 p-2 text-brand-700 dark:text-brand-400"><ClipboardList size={19}/></span>
   <span class="min-w-0 flex-1"><span class="block text-sm font-semibold text-neutral-950 dark:text-white">Prioritas lead aktif</span><span class="mt-0.5 block text-xs text-neutral-600 dark:text-neutral-400">Buka semua tindakan dan filter antrean</span></span>
   <ArrowUpRight size={17} class="shrink-0 text-brand-700 dark:text-brand-400"/>
  </a>
 </div>
</section>
