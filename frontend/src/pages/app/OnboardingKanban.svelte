<script lang="ts">
    import { inertia, router } from "@inertiajs/svelte";
    import AppLayout from "@layouts/AppLayout.svelte";
    import OnboardingWorkspaceHeader from "@components/OnboardingWorkspaceHeader.svelte";
    import OnboardingCaseTable, { type OnboardingListCase, type OnboardingSortKey } from "@components/OnboardingCaseTable.svelte";
    import type { User, Flash } from "@lib/types";
    import { CalendarClock, History, ArrowLeft, ArrowRight, Ban, Search, X, Kanban, List, ChevronDown, ChevronUp } from "lucide-svelte";

    type Stage = "onboarding_baru" | "matching_kelas" | "waiting_kuota" | "siap_mulai" | "masuk_kelas";
    interface PIC { id: number; name: string; email: string }
    type Case = OnboardingListCase;
    interface Filters { q:string; pic:string; sla:string; class_id:string; angkatan:string; view?:string; sort?:string; dir?:string }
    interface Activity { id: number; event_type: string; from_stage: string; to_stage: string; note: string; actor_name: string; created_at: string }
    interface Board { cases: Case[]; counts: Record<string, number>; pics: PIC[]; class_options: {id:number; name:string}[]; total: number; page: number; page_size: number }
    interface Props { user?: User; board: Board; filters?: Filters; flash?: Flash; summary: {total:number;at_risk:number;overdue:number;alert_pending:number}; notices: {id:number;type:string;title:string;message:string;action_url:string;read:boolean;created_at:string}[] }

    let props: Props = $props();
    let board = $derived(props.board);
    let user = $derived(props.user);
    let busy = $state(false);
    let feedback = $state("");
    let errorMessage = $state("");
    let dragged = $state<number | null>(null);
    let hovering = $state<string | null>(null);
    let pending = $state<{ card: Case; target: string } | null>(null);
    let reason = $state("");
    let actualStartedAt = $state("");
    let historyId = $state<number | null>(null);
    let history = $state<Activity[]>([]);
    let historyLoading = $state(false);
    // Cards start collapsed (name + ID only); details open per card or per column.
    let terbuka = $state<Record<number, boolean>>({});
    const isOpen = (id:number) => terbuka[id] === true;
    function toggleCard(id:number) { terbuka[id] = !terbuka[id]; }
    function setColumn(cards:Case[], open:boolean) { for (const c of cards) terbuka[c.id] = open; }
    let filterQ = $state(props.filters?.q ?? "");
    let filterPIC = $state(props.filters?.pic ?? "");
    let filterSLA = $state(props.filters?.sla ?? "");
    let filterClass = $state(props.filters?.class_id ?? "");
    let filterAngkatan = $state(props.filters?.angkatan ?? "");
    let filterActive = $derived(Boolean(props.filters?.q || props.filters?.pic || props.filters?.sla || props.filters?.class_id || props.filters?.angkatan));
    // View and sort live in the URL so filters, paging, and refresh keep them.
    let view = $derived(props.filters?.view==="list" ? "list" : "kanban");
    let sort = $derived(props.filters?.sort ?? "");
    let dir = $derived(props.filters?.dir ?? "");
    function buildURL(fields:Record<string,string|undefined>, page=1): string {
        const params = new URLSearchParams();
        for (const [key,value] of Object.entries(fields)) if(value) params.set(key,value);
        if(page>1) params.set("page",String(page));
        return "/app/onboarding" + (params.size?"?"+params.toString():"");
    }
    const listParams = (v=view, s=sort, d=dir) => v==="list" ? {view:"list",sort:s,dir:s?d:""} : {};
    function applyFilters() {
        dragged=null;hovering=null;
        router.get(buildURL({q:filterQ.trim(),pic:filterPIC,sla:filterSLA,class_id:filterClass,angkatan:filterAngkatan.trim(),...listParams()}),{}, {preserveScroll:true});
    }
    function pageURL(page:number): string {
        const f = props.filters ?? {q:"",pic:"",sla:"",class_id:"",angkatan:""};
        return buildURL({q:f.q,pic:f.pic,sla:f.sla,class_id:f.class_id,angkatan:f.angkatan,...listParams()}, page);
    }
    function viewURL(v:"kanban"|"list"): string {
        const f = props.filters ?? {q:"",pic:"",sla:"",class_id:"",angkatan:""};
        return buildURL({q:f.q,pic:f.pic,sla:f.sla,class_id:f.class_id,angkatan:f.angkatan,...listParams(v)});
    }
    const sortDefaultDir: Record<OnboardingSortKey,string> = {nama:"asc",angkatan:"asc",registered:"desc",stage:"asc",deadline:"asc"};
    function changeSort(key:OnboardingSortKey) {
        const nextDir = sort===key ? (dir==="desc"?"asc":"desc") : sortDefaultDir[key];
        const f = props.filters ?? {q:"",pic:"",sla:"",class_id:"",angkatan:""};
        router.get(buildURL({q:f.q,pic:f.pic,sla:f.sla,class_id:f.class_id,angkatan:f.angkatan,...listParams("list",key,nextDir)}),{}, {preserveScroll:true,preserveState:true});
    }

    const stages: {key:Stage; label:string; help:string}[] = [
        {key:"onboarding_baru",label:"Onboarding Baru",help:"Santri baru terdaftar"},
        {key:"matching_kelas",label:"Matching Kelas",help:"Lengkapi profil dan kelas"},
        {key:"waiting_kuota",label:"Waiting Kuota",help:"Menunggu kelas siap"},
        {key:"siap_mulai",label:"Siap Mulai",help:"Guru dan jadwal dikonfirmasi"},
        {key:"masuk_kelas",label:"Masuk Kelas",help:"Tanggal mulai kelas tercatat"}
    ];
    const stageLabels: Record<string,string> = Object.fromEntries(stages.map(x=>[x.key,x.label]));
    const eventLabels: Record<string,string> = {
        "onboarding.created":"Kasus dibuat","onboarding.stage_changed":"Tahap dipindah",
        "onboarding.cancelled":"Dibatalkan","onboarding.pic_changed":"PIC diubah",
    };
    const index = (stage:string) => stages.findIndex(s => s.key===stage);
    const canMove = (card:Case, target:string) => index(card.stage)>=0 && Math.abs(index(target)-index(card.stage))===1;
    // Backend rejects forward progress without a designated PIC. Reflect that
    // prerequisite in the confirmation UI without changing backward/cancel flow.
    const needsPIC = (card:Case,target:string):boolean =>
        target!=="batal" && index(target)>index(card.stage) && card.pic_user_id<=0;

    // deadline_at is the exclusive midnight after the last allowed day.
    function lastDay(deadline:string):string { return deadline ? new Date(new Date(deadline).getTime()-1).toISOString() : ""; }
    function dateWIB(value:string):string {
        if (!value) return "-";
        return new Date(value).toLocaleDateString("id-ID",{timeZone:"Asia/Jakarta",day:"numeric",month:"short",year:"numeric"});
    }
    function daysRemaining(value:string):number {
        return Math.ceil((new Date(value).getTime()-Date.now())/86400000);
    }
    // Left accent on a collapsed card so SLA stays visible without extra text.
    function slaTone(card:Case):string {
        if (card.stage==="masuk_kelas"||card.stage==="batal") return "border-l-emerald-500";
        const d=daysRemaining(card.deadline_at);
        if (d<=0) return "border-l-red-500";
        if (d<=3) return "border-l-amber-500";
        return "border-l-transparent";
    }
    function slaLabel(card:Case):string {
        if (card.stage==="masuk_kelas") return "selesai";
        const d=daysRemaining(card.deadline_at);
        return d<=0?"lewat SLA":d<=3?"mendekati batas SLA":"dalam target";
    }
    function beginMove(card:Case,target:string) {
        if (busy || (target!=="batal" && !canMove(card,target))) return;
        pending={card,target};
        reason="";
        actualStartedAt="";
        errorMessage="";
    }

    function csrfToken():string {
        const cookie=document.cookie.split("; ").find(c=>c.startsWith("XSRF-TOKEN="));
        return cookie ? decodeURIComponent(cookie.split("=").slice(1).join("=")) : "";
    }
    async function updateCase(url:string,body:Record<string,string|number>):Promise<boolean> {
        if(busy) return false;
        busy=true; errorMessage="";
        try {
            const res=await fetch(url,{
                method:"PUT", credentials:"same-origin",
                headers:{"Content-Type":"application/json","Accept":"application/json","X-XSRF-TOKEN":csrfToken()},
                body:JSON.stringify(body)
            });
            const data: {error?:string;ok?:boolean}=await res.json().catch(()=>({}));
            if (!res.ok || !data.ok) throw new Error(data.error ?? "Permintaan gagal. Silakan muat ulang.");
            pending=null; feedback="Perubahan onboarding berhasil disimpan.";
            router.reload({preserveScroll:true});
            return true;
        } catch (e) {
            errorMessage=e instanceof Error ? e.message : "Terjadi kesalahan";
            return false;
        } finally { busy=false; }
    }
    async function assignPIC(card:Case,e:Event) {
        const select=e.currentTarget as HTMLSelectElement;
        const id=Number(select.value);
        if(id===card.pic_user_id) return;
        const saved=await updateCase(`/app/onboarding/cases/${card.id}/pic`,{pic_user_id:id});
        // If the API rejects the update, restore the server-confirmed PIC.
        if(!saved) select.value=String(card.pic_user_id);
    }
    // Masukkan santri ke kelas berjalan yang disarankan. Level santri tetap
    // (kelas Reguler level I & II boleh campur); tahap kartu diatur terpisah.
    function masukkanKeKelas(card:Case,k:{kelas_id:number;nama:string}) {
        if(busy) return;
        if(!confirm(`Masukkan ${card.nama} ke ${k.nama}?`)) return;
        busy=true; errorMessage="";
        router.post(`/app/kelas/${k.kelas_id}/santri`,{santri_id:card.santri_id},{
            preserveScroll:true,
            onSuccess:(p)=>{
                const f=(p.props as {flash?:Flash}).flash;
                if(f?.error) errorMessage=f.error;
                else feedback=`${card.nama} dimasukkan ke ${k.nama}. Pindahkan kartu ke tahap berikutnya bila sudah siap.`;
            },
            onFinish:()=>{busy=false;},
        });
    }
    function saveMove() {
        if(!pending) return;
        if(needsPIC(pending.card,pending.target)) {
            errorMessage="Tetapkan PIC Admin Kelas pada kartu atau baris sebelum melanjutkan.";
            return;
        }
        void updateCase(`/app/onboarding/cases/${pending.card.id}/stage`,{
            stage:pending.target,reason,actual_started_at:actualStartedAt
        });
    }
    function dropOn(stage:string) {
        const card=board.cases.find(c=>c.id===dragged);
        dragged=null;hovering=null;
        if(card && canMove(card,stage)) beginMove(card,stage);
    }
    async function showHistory(card:Case) {
        historyId=card.id;history=[];historyLoading=true;errorMessage="";
        try {
            const res=await fetch(`/app/onboarding/cases/${card.id}/activity`, {credentials:"same-origin",headers:{Accept:"application/json"}});
            if(!res.ok) throw new Error("Gagal memuat riwayat");
            const data:{items:Activity[]}=await res.json();
            history=data.items??[];
        } catch (e) {errorMessage=e instanceof Error?e.message:"Gagal memuat riwayat";}
        finally {historyLoading=false;}
    }
    const cardClass="rounded-xl border border-neutral-200 bg-white p-3 shadow-sm dark:border-white/10 dark:bg-neutral-900";
    const btnClass="inline-flex items-center gap-1 rounded-md border border-neutral-200 px-2.5 py-1.5 text-xs font-medium hover:bg-neutral-100 disabled:opacity-40 dark:border-white/10 dark:hover:bg-white/10";
</script>

<AppLayout {user}>
  <div class="mx-auto max-w-[1700px] space-y-5 px-4 py-6 sm:px-6">
    <OnboardingWorkspaceHeader role={user?.role??""} active="kanban" summary={props.summary} notices={props.notices??[]}/>
    <p class="text-sm text-neutral-500 dark:text-neutral-400">Status onboarding dipindahkan manual. SLA H+7 dihitung dari registrasi (kasus lama tetap H+14) dan tidak berubah ketika kartu dipindah.</p>
    <form class="rounded-xl border border-neutral-200 bg-white p-4 dark:border-white/10 dark:bg-neutral-900" onsubmit={(e)=>{e.preventDefault();applyFilters();}}>
      <div class="flex flex-wrap items-end gap-3">
        <label class="min-w-[220px] flex-1 text-xs font-medium text-neutral-600 dark:text-neutral-300">Cari mahasantri atau kelas
          <div class="mt-1 flex items-center gap-2 rounded-lg border border-neutral-200 px-3 dark:border-white/15"><Search size={16}/><input type="search" aria-label="Cari onboarding" maxlength="100" bind:value={filterQ} placeholder="Nama, ID mahasantri, nama kelas" class="w-full bg-transparent py-2.5 text-sm outline-none"/></div>
        </label>
        <label class="text-xs font-medium text-neutral-600 dark:text-neutral-300">PIC
          <select bind:value={filterPIC} class="mt-1 block w-full rounded-lg border border-neutral-200 bg-white p-2.5 text-sm dark:border-white/15 dark:bg-neutral-800">
            <option value="">Semua PIC</option><option value="unassigned">Belum ada PIC</option>
            {#each board.pics as pic (pic.id)}<option value={String(pic.id)}>{pic.name}</option>{/each}
          </select>
        </label>
        <label class="text-xs font-medium text-neutral-600 dark:text-neutral-300">SLA
          <select bind:value={filterSLA} class="mt-1 block w-full rounded-lg border border-neutral-200 bg-white p-2.5 text-sm dark:border-white/15 dark:bg-neutral-800">
            <option value="">Semua SLA</option><option value="at_risk">Mendekati SLA</option><option value="overdue">Lewat SLA</option>
          </select>
        </label>
        <label class="text-xs font-medium text-neutral-600 dark:text-neutral-300">Kelas
          <select bind:value={filterClass} class="mt-1 block w-full max-w-[220px] rounded-lg border border-neutral-200 bg-white p-2.5 text-sm dark:border-white/15 dark:bg-neutral-800">
            <option value="">Semua kelas</option>
            {#each board.class_options??[] as c (c.id)}<option value={String(c.id)}>{c.name}</option>{/each}
          </select>
        </label>
        <label class="text-xs font-medium text-neutral-600 dark:text-neutral-300">Angkatan
          <input type="text" maxlength="60" bind:value={filterAngkatan} placeholder="Semua angkatan" class="mt-1 block w-36 rounded-lg border border-neutral-200 p-2.5 text-sm dark:border-white/15 dark:bg-neutral-800"/>
        </label>
        <button type="submit" class="rounded-lg bg-brand-700 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 px-4 py-2.5 text-sm font-semibold text-white">Terapkan</button>
        {#if filterActive}<a href={view==="list"?"/app/onboarding?view=list":"/app/onboarding"} use:inertia class="flex items-center gap-1 rounded-lg border border-neutral-200 px-3 py-2.5 text-sm dark:border-white/15"><X size={14}/> Reset</a>{/if}
      </div>
      <div class="mt-3 flex flex-wrap items-center justify-between gap-3">
        <p class="text-xs text-neutral-500" aria-live="polite">{board.total} kasus cocok di seluruh halaman{filterActive?" · Filter aktif":""}.{view==="kanban"?" Jumlah tiap kolom mengikuti filter.":""}</p>
        <div role="group" aria-label="Tampilan" class="inline-flex rounded-lg border border-neutral-200 p-0.5 dark:border-white/15">
          <a href={viewURL("kanban")} use:inertia aria-current={view==="kanban"?"page":undefined} class={"inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium "+(view==="kanban"?"bg-neutral-900 text-white dark:bg-white dark:text-neutral-900":"text-neutral-600 hover:bg-neutral-100 dark:text-neutral-300 dark:hover:bg-white/10")}><Kanban size={14}/> Kanban</a>
          <a href={viewURL("list")} use:inertia aria-current={view==="list"?"page":undefined} class={"inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium "+(view==="list"?"bg-neutral-900 text-white dark:bg-white dark:text-neutral-900":"text-neutral-600 hover:bg-neutral-100 dark:text-neutral-300 dark:hover:bg-white/10")}><List size={14}/> Daftar</a>
        </div>
      </div>
    </form>
    {#if view==="list" && board.total>0}
      <div class="flex flex-wrap gap-2 text-xs" aria-label="Jumlah per tahapan">
        {#each stages as st (st.key)}<span class="rounded-md border border-neutral-200 px-2 py-1 dark:border-white/10">{st.label} <b class="tabular-nums">{board.counts[st.key]??0}</b></span>{/each}
        {#if (board.counts.batal??0)>0}<span class="rounded-md border border-neutral-200 px-2 py-1 text-neutral-500 dark:border-white/10">Batal <b class="tabular-nums">{board.counts.batal}</b></span>{/if}
      </div>
    {/if}
    {#if board.total===0}
      <div class="rounded-xl border border-dashed border-neutral-300 bg-white p-6 text-sm dark:border-white/15 dark:bg-neutral-900">
        <p class="font-semibold">{filterActive?"Tidak ada kasus yang cocok dengan filter":"Belum ada kasus onboarding"}</p>
        <p class="mt-1 text-neutral-500">{filterActive?"Ubah kata kunci atau reset filter untuk melihat kasus lain.":"Kasus baru muncul setelah pendaftaran santri baru atau konversi lead CRM. Data santri lama tidak dimasukkan otomatis."}</p>
        <a href="/app/santri" use:inertia class="mt-3 inline-flex font-medium text-brand-700 hover:underline dark:text-brand-300">Lihat Data Santri</a>
      </div>
    {/if}


    {#if feedback}<p role="status" class="rounded-lg border border-emerald-200 px-3 py-2 text-sm text-emerald-700 dark:text-emerald-300">{feedback}</p>{/if}
    {#if props.flash?.success}<p role="status" class="text-sm text-emerald-700">{props.flash.success}</p>{/if}
    {#if errorMessage}<p role="alert" class="rounded-lg border border-red-200 px-3 py-2 text-sm text-red-700 dark:text-red-300">{errorMessage}</p>{/if}

    {#if view==="list"}
      {#if board.total>0}
        <OnboardingCaseTable cases={board.cases} pics={board.pics} {stages} {busy} {sort} {dir}
          onSort={changeSort} onAssignPIC={assignPIC} onMove={beginMove} onHistory={showHistory}/>
      {/if}
    {:else}
    <div class="flex gap-3 overflow-x-auto pb-4">
      {#each stages as stage}
        {@const cards=board.cases.filter(card=>card.stage===stage.key)}
        <section aria-label={stage.label}
          class={"flex w-[272px] shrink-0 flex-col rounded-xl border bg-neutral-50 dark:bg-neutral-950 "+(hovering===stage.key?"border-brand-500":"border-neutral-200 dark:border-white/10")}
          ondragover={(e)=>{const c=board.cases.find(c=>c.id===dragged);if(c&&canMove(c,stage.key)){e.preventDefault();hovering=stage.key;}}}
          ondragleave={()=>{if(hovering===stage.key)hovering=null;}}
          ondrop={(e)=>{e.preventDefault();dropOn(stage.key);}}>
          <div class="border-b border-neutral-200 px-3 py-3 dark:border-white/10">
            <div class="flex items-center justify-between gap-2"><h2 class="text-sm font-semibold">{stage.label}</h2><span class="rounded-md bg-white px-2 py-0.5 text-xs font-medium tabular-nums dark:bg-white/10">{board.counts[stage.key]??0}</span></div>
            <div class="mt-1 flex items-center justify-between gap-2">
              <p class="text-xs text-neutral-500">{stage.help}</p>
              {#if cards.length>0}
                {@const semuaTerbuka=cards.every(c=>isOpen(c.id))}
                <button type="button" class="shrink-0 text-xs font-medium text-brand-700 hover:underline dark:text-brand-300" aria-expanded={semuaTerbuka} onclick={()=>setColumn(cards,!semuaTerbuka)}>{semuaTerbuka?"Tutup semua":"Buka semua"}</button>
              {/if}
            </div>
          </div>
          <div class="min-h-40 flex-1 space-y-2 p-2">
            {#each cards as card (card.id)}
              <article class={cardClass+" border-l-4 "+slaTone(card)} draggable={card.stage!=="masuk_kelas"&&!busy}
                ondragstart={()=>{dragged=card.id;}} ondragend={()=>{dragged=null;hovering=null;}}>
                <div class="flex items-start gap-2">
                  <div class="min-w-0 flex-1">
                    <a href={`/app/santri/${card.santri_id}`} use:inertia class="block truncate text-sm font-semibold text-neutral-900 hover:text-brand-600 dark:text-white">{card.nama}</a>
                    <p class="mt-0.5 truncate text-xs text-neutral-500">{card.id_mahasantri||"Belum ada ID"}<span class="sr-only"> · {slaLabel(card)}</span></p>
                  </div>
                  <button type="button" class="-mr-1 -mt-1 inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-md text-neutral-500 hover:bg-neutral-100 hover:text-neutral-800 dark:hover:bg-white/10 dark:hover:text-white"
                    aria-expanded={isOpen(card.id)} aria-controls={`detail-${card.id}`} aria-label={isOpen(card.id)?`Sembunyikan detail ${card.nama}`:`Tampilkan detail ${card.nama}`} onclick={()=>toggleCard(card.id)}>
                    {#if isOpen(card.id)}<ChevronUp size={16}/>{:else}<ChevronDown size={16}/>{/if}
                  </button>
                </div>
                {#if isOpen(card.id)}
                <div id={`detail-${card.id}`}>
                {#if card.kelas_nama}<p class="mt-1 truncate text-xs text-neutral-600 dark:text-neutral-300">{card.kelas_nama}</p>{/if}
                {#if !card.kelas_id && card.saran_kelas?.length}
                  <div class="mt-2 rounded-md bg-brand-400/10 p-2 text-xs" aria-label="Saran kelas berjalan">
                    <p class="font-medium text-neutral-800 dark:text-neutral-200">Saran kelas berjalan</p>
                    <ul class="mt-1 space-y-0.5">
                      {#each card.saran_kelas as k (k.kelas_id)}
                        <li class="rounded border border-transparent py-0.5">
                          <div class="flex justify-between gap-2"><a href={`/app/kelas/${k.kelas_id}`} use:inertia class="truncate text-brand-700 hover:underline dark:text-brand-300">{k.nama}</a><span class="shrink-0 tabular-nums text-neutral-500">{k.terisi}/10</span></div>
                          <div class="mt-0.5 flex items-center justify-between gap-2">
                            <span class="truncate text-neutral-500">{k.level_label || `Level ${k.level}`}</span>
                            <button type="button" class="shrink-0 rounded border border-brand-400/40 px-1.5 py-0.5 font-medium text-brand-700 hover:bg-brand-400/10 disabled:opacity-50 dark:text-brand-300" disabled={busy} onclick={()=>masukkanKeKelas(card,k)}>Masukkan</button>
                          </div>
                        </li>
                      {/each}
                    </ul>
                    <p class="mt-1 text-neutral-500">Level santri tetap; kelas Reguler level I & II boleh campur.</p>
                  </div>
                {/if}
                <div class="mt-2 flex flex-wrap gap-1.5 text-xs">
                  <span class="flex items-center gap-1 text-neutral-500"><CalendarClock size={12}/>{dateWIB(card.registered_at)}</span>
                  <span class={"rounded px-1.5 py-0.5 font-medium "+(card.stage!=="masuk_kelas"&&daysRemaining(card.deadline_at)<=0?"bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300":"bg-neutral-100 text-neutral-600 dark:bg-white/10 dark:text-neutral-300")}>
                    {card.stage==="masuk_kelas"?(card.actual_started_at?`Mulai ${dateWIB(card.actual_started_at)}`:"Selesai"):daysRemaining(card.deadline_at)<=0?"Lewat SLA":`Batas ${dateWIB(lastDay(card.deadline_at))}`}
                  </span>
                </div>
                {#if card.stage!=="masuk_kelas" && card.stage!=="batal" && (!card.pic_user_id || (index(card.stage)>=1 && !card.kelas_id))}
                  <div class="mt-2 rounded-md bg-amber-50 p-2 text-xs text-amber-800 dark:bg-amber-500/10 dark:text-amber-200" aria-label="Penghambat progres">
                    {#if !card.pic_user_id}<p>PIC belum ditetapkan</p>{/if}
                    {#if index(card.stage)>=1 && !card.kelas_id}<p>Penempatan kelas belum ada</p>{/if}
                  </div>
                {/if}
                <label class="mt-3 block text-xs text-neutral-500" for={`pic-${card.id}`}>PIC Admin Kelas</label>
                <select id={`pic-${card.id}`} value={card.pic_user_id} disabled={busy||card.stage==="masuk_kelas"}
                  onchange={(e)=>assignPIC(card,e)}
                  class="mt-1 w-full rounded-md border border-neutral-200 bg-white px-2 py-1.5 text-xs text-neutral-900 disabled:opacity-50 dark:border-white/15 dark:bg-neutral-800 dark:text-white">
                  <option value={0}>Belum ditetapkan</option>
                  {#each board.pics as pic (pic.id)}
                    <option value={pic.id}>{pic.name} ({pic.email})</option>
                  {/each}
                </select>
                <div class="mt-3 flex flex-wrap gap-1">
                  {#if index(card.stage)>0&&card.stage!=="masuk_kelas"}
                    <button class={btnClass} type="button" disabled={busy} title="Kembali satu tahap" onclick={()=>beginMove(card,stages[index(card.stage)-1].key)}><ArrowLeft size={12}/> Mundur</button>
                  {/if}
                  {#if index(card.stage)>=0&&index(card.stage)<stages.length-1}
                    <button class={btnClass} type="button" disabled={busy} onclick={()=>beginMove(card,stages[index(card.stage)+1].key)}>Lanjut <ArrowRight size={12}/></button>
                  {/if}
                  {#if card.stage!=="masuk_kelas"}
                    <button class={btnClass} type="button" disabled={busy} onclick={()=>beginMove(card,"batal")}><Ban size={12}/> Batal</button>
                  {/if}
                  <button class={btnClass} type="button" onclick={()=>showHistory(card)}><History size={12}/> Riwayat</button>
                </div>
                </div>
                {/if}
              </article>
            {/each}
            {#if cards.length===0}<p class="py-8 text-center text-xs text-neutral-400">Belum ada kartu di halaman ini</p>{/if}
          </div>
        </section>
      {/each}
    </div>

    {#if (board.counts.batal??0)>0}
      <section class="rounded-xl border border-neutral-200 p-4 dark:border-white/10">
        <h2 class="text-sm font-semibold">Batal ({board.counts.batal})</h2>
        <p class="mb-3 text-xs text-neutral-500">Status terminal, di luar lima kolom aktif.</p>
        <div class="flex flex-wrap gap-2">
          {#each board.cases.filter(c=>c.stage==="batal") as card (card.id)}
            <button type="button" class={btnClass} onclick={()=>showHistory(card)}>{card.nama} · Riwayat</button>
          {/each}
        </div>
      </section>
    {/if}
    {/if}

    {#if board.total>board.page_size}
      <nav class="flex items-center justify-center gap-3 text-sm" aria-label="Halaman onboarding">
        <a href={pageURL(board.page-1)} use:inertia aria-disabled={board.page<=1} class={btnClass+(board.page<=1?" pointer-events-none opacity-40":"")}>Sebelumnya</a>
        <span>Halaman {board.page} dari {Math.ceil(board.total/board.page_size)} · 100 kasus per halaman</span>
        <a href={pageURL(board.page+1)} use:inertia aria-disabled={board.page>=Math.ceil(board.total/board.page_size)} class={btnClass+(board.page>=Math.ceil(board.total/board.page_size)?" pointer-events-none opacity-40":"")}>Berikutnya</a>
      </nav>
    {/if}

    <p class="text-xs text-neutral-500">{view==="list"?"Gunakan tombol Lanjut/Mundur per baris; klik judul kolom untuk mengurutkan.":"Seret kartu ke kolom bersebelahan atau gunakan tombol Lanjut/Mundur."} Perpindahan ke Siap Mulai memerlukan target kuota dan kesiapan kelas; atur target melalui tab Kelas & Kuota.</p>
  </div>

  {#if pending}
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" role="presentation">
      <div class="w-full max-w-md rounded-xl bg-white p-5 shadow-2xl dark:bg-neutral-900" role="dialog" aria-modal="true" aria-label="Konfirmasi perpindahan onboarding">
        <h2 class="text-lg font-semibold">Konfirmasi {pending.target==="batal"?"pembatalan":stageLabels[pending.target]}</h2>
        <p class="mt-1 text-sm text-neutral-500">{pending.card.nama} · {stageLabels[pending.card.stage]} → {stageLabels[pending.target]??"Batal"}</p>
        {#if needsPIC(pending.card,pending.target)}
          <p role="status" class="mt-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-900 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200">
            PIC belum ditetapkan. Tutup dialog ini, lalu pilih PIC Admin Kelas pada kartu atau baris sebelum melanjutkan.
          </p>
        {/if}
        {#if pending.target==="masuk_kelas"}
          <label for="actual-start" class="mt-4 block text-sm font-medium">Tanggal mulai kelas (WIB)</label>
          <input id="actual-start" type="date" bind:value={actualStartedAt} min={pending.card.registered_at?.slice(0,10)} required class="mt-1 w-full rounded-md border border-neutral-300 p-2 text-sm dark:border-white/20 dark:bg-neutral-800"/>
          <p class="mt-1 text-xs text-neutral-500">Boleh tanggal ke depan bila kelas baru mulai nanti; tidak boleh sebelum tanggal daftar. SLA dihitung dari tanggal ini: batas terakhirnya {dateWIB(lastDay(pending.card.deadline_at))}.</p>
        {/if}
        <label for="move-reason" class="mt-4 block text-sm font-medium">Alasan {pending.target==="batal"||index(pending.target)<index(pending.card.stage)?"(wajib)":"(opsional)"}</label>
        <textarea id="move-reason" bind:value={reason} maxlength="300" rows="3" class="mt-1 w-full rounded-md border border-neutral-300 p-2 text-sm dark:border-white/20 dark:bg-neutral-800" placeholder="Catatan aktivitas onboarding"></textarea>
        {#if errorMessage}<p role="alert" class="mt-2 text-sm text-red-600">{errorMessage}</p>{/if}
        <div class="mt-4 flex justify-end gap-2">
          <button type="button" disabled={busy} class={btnClass} onclick={()=>{pending=null;errorMessage="";}}>Tutup</button>
          <button type="button" disabled={busy||needsPIC(pending.card,pending.target)||(pending.target==="masuk_kelas"&&!actualStartedAt)||((pending.target==="batal"||index(pending.target)<index(pending.card.stage))&&!reason.trim())} class="rounded-md bg-brand-700 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 px-4 py-2 text-sm font-medium text-white disabled:opacity-40" onclick={saveMove}>{busy?"Menyimpan…":"Konfirmasi"}</button>
        </div>
      </div>
    </div>
  {/if}

  {#if historyId!==null}
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" role="presentation">
      <div class="max-h-[80vh] w-full max-w-lg overflow-y-auto rounded-xl bg-white p-5 shadow-2xl dark:bg-neutral-900" role="dialog" aria-modal="true" aria-label="Riwayat onboarding">
        <div class="flex items-center justify-between"><h2 class="font-semibold">Riwayat onboarding #{historyId}</h2><button class={btnClass} type="button" onclick={()=>{historyId=null;errorMessage="";}}>Tutup</button></div>
        {#if historyLoading}<p class="mt-4 text-sm text-neutral-500">Memuat riwayat…</p>{:else}
          <ol class="mt-4 space-y-3">
            {#each history as item (item.id)}
              <li class="rounded-xl border border-neutral-200 bg-neutral-50 dark:border-white/[0.07] dark:bg-white/[0.03] px-3 py-2.5 text-sm">
                <p class="font-medium">{eventLabels[item.event_type]??item.event_type}</p>
                <p class="text-xs text-neutral-500">{item.actor_name} · {dateWIB(item.created_at)}</p>
                {#if item.from_stage!==item.to_stage}<p class="text-xs">{stageLabels[item.from_stage]??item.from_stage} → {stageLabels[item.to_stage]??item.to_stage}</p>{/if}
                {#if item.note}<p class="mt-1 text-sm">{item.note}</p>{/if}
              </li>
            {/each}
            {#if !history.length}<p class="text-xs text-neutral-500">Belum ada riwayat</p>{/if}
          </ol>
        {/if}
      </div>
    </div>
  {/if}
</AppLayout>
