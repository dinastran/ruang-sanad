<script lang="ts">
	import type { Snippet } from "svelte";
	import { fly, fade } from "svelte/transition";
	import { inertia, router } from "@inertiajs/svelte";
	import {
		Share2,
		LayoutDashboard,
		Users,
		BookOpen,
		Wallet,
		HandCoins,
		Upload,
		Settings,
		Shield,
		LogOut,
		Menu,
		X,
		User,
		AlertCircle,
		FileSpreadsheet,
		Database,
		Receipt,
		PanelLeftClose,
		PanelLeft,
		GraduationCap,
		CalendarClock,
		ClipboardList,
		UserCheck,
		ChevronDown,
		Award,
		Boxes,
		HeartHandshake,
		MessageCircleHeart,
		History,
		ClipboardCheck,
		Bot,
		MessageCircle,
		Send,
		ChartColumn,
		Plug,
		PhoneCall,
		Kanban,
		CircleDot,
		List,
		ChartPie,
		Megaphone,
		CalendarRange,
		Link2,
		BadgeDollarSign,
		Activity,
		ListTodo,
} from "lucide-svelte";
	import DarkModeToggle from "@components/DarkModeToggle.svelte";
	import Logo from "@components/Logo.svelte";
	import TasbihShell from "@components/pwa/TasbihShell.svelte";
	import { hapusCacheHalaman, pwa } from "@lib/pwa.svelte";

	interface Props {
		user?: { id: number; name: string; email: string; avatar: string; role: string };
		children: Snippet;
	}

	let { user, children }: Props = $props();

	let sidebarCollapsed = $state(false);
	let isMenuOpen = $state(false);
	let isDesktopUserMenuOpen = $state(false);
	let isUserMenuOpen = $state(false);
	let openNavCategory = $state<string | null>(null);
	let openMobileCategory = $state<string | null>(null);

	let role = $derived(user?.role || "");
	let isSuperAdmin = $derived(role === "super_admin");
	let isCS = $derived(role === "cs" || isSuperAdmin);
	let isAdminKelas = $derived(role === "admin_kelas" || isSuperAdmin);
	let isKeuangan = $derived(role === "keuangan" || isSuperAdmin);

	// Badge menu Tindak Lanjut Alpa: santri alpa berturut-turut yang belum dihubungi.
	let jumlahAlpa = $state(0);
	$effect(() => {
		if (!isAdminKelas) return;
		let batal = false;
		fetch("/app/kelas/tindak-lanjut-alpa/jumlah", { headers: { Accept: "application/json" } })
			.then((r) => (r.ok ? r.json() : null))
			.then((d: { perlu?: number } | null) => {
				if (!batal && d) jumlahAlpa = d.perlu ?? 0;
			})
			.catch(() => {});
		return () => {
			batal = true;
		};
	});
	// Badge menu Todo Admin Kelas: semua tugas terbuka.
	let jumlahTodo = $state(0);
	$effect(() => {
		if (!isAdminKelas) return;
		let batal = false;
		fetch("/app/kelas/todo/jumlah", { headers: { Accept: "application/json" } })
			.then((r) => (r.ok ? r.json() : null))
			.then((d: { total?: number } | null) => {
				if (!batal && d) jumlahTodo = d.total ?? 0;
			})
			.catch(() => {});
		return () => {
			batal = true;
		};
	});
	let canViewKeuangan = $derived(isKeuangan || role === "admin");
	let isGuru = $derived(role === "guru" || isSuperAdmin);
	let isGuruWorkflow = $derived(isGuru || role === "admin_kelas");
	let isKoordinator = $derived(role === "koordinator_guru" || isSuperAdmin);
	// Roles allowed to connect an AI agent (services.AIRoleAllowed).
	// CRM Leads: cs, keuangan, super_admin (admin_kelas only gets notifications).
	let canLeads = $derived(role === "cs" || role === "keuangan" || isSuperAdmin);
	// Follow-up approval: cs, super_admin (services.FollowupApproverRoles).
	let canApproveFollowup = $derived(role === "cs" || isSuperAdmin);
	let canAIAkses = $derived(["super_admin", "admin", "keuangan", "cs", "admin_kelas", "koordinator_guru"].includes(role));
	let homeHref = $derived(role === "guru" ? "/app/guru" : role === "koordinator_guru" ? "/app/koordinator-guru" : role === "user" ? "/app/tasbih" : role === "affiliate" ? "/app/affiliate" : "/app");

	let sidebarW = $derived(sidebarCollapsed ? "w-16" : "w-72");
	let headerLeft = $derived(sidebarCollapsed ? "left-16" : "left-72");
	let showLabel = $derived(!sidebarCollapsed);

	let menuLinks = $derived([
		// Tasbih: menu hanya untuk role user; role lain mengakses lewat link /app/tasbih.
		{ href: "/app/tasbih", label: "Tasbih", group: "tasbih", category: "Ibadah", show: role === "user", icon: CircleDot },
		{ href: "/app/tasbih/dashboard", label: "Dashboard Tasbih", group: "tasbih-dashboard", category: "Ibadah", show: role === "user", icon: ChartColumn },
		{ href: "/app", label: "Dashboard", group: "dashboard", category: "Utama", show: role !== "guru" && role !== "koordinator_guru" && role !== "user" && role !== "cs" && role !== "admin_kelas", icon: LayoutDashboard },
		{ href: "/app/analitik-santri", label: "Analisis Santri", group: "analitik-santri", category: "Utama", show: isSuperAdmin || isAdminKelas, icon: Users },
		{ href: "/app/santri", label: "Data Santri", group: "santri", category: "Akademik", show: isCS || isAdminKelas, icon: Users },
		{ href: "/app/perlu-dilengkapi", label: "Perlu Dilengkapi", group: "perlu-dilengkapi", category: "Akademik", show: isAdminKelas, icon: AlertCircle },
		{ href: isAdminKelas ? "/app/onboarding" : "/app/onboarding/classes", label: "Onboarding", group: "onboarding", category: "Akademik", show: isCS || isAdminKelas, icon: Kanban },
		{ href: "/app/kelas/todo", label: "Todo Admin Kelas", group: "todo-admin-kelas", category: "Akademik", show: isAdminKelas, icon: ListTodo, badge: jumlahTodo },
		{ href: "/app/kelas", label: "Kelas", group: "kelas", category: "Akademik", show: isAdminKelas, icon: BookOpen },
		{ href: "/app/kelas/tindak-lanjut-alpa", label: "Tindak Lanjut Alpa", group: "tindak-lanjut-alpa", category: "Akademik", show: isAdminKelas, icon: PhoneCall, badge: jumlahAlpa },
		{ href: "/app/jadwal-penawaran", label: "Jadwal Penawaran", group: "jadwal-penawaran", category: "Akademik", show: isCS || isAdminKelas, icon: CalendarClock },
		{ href: "/app/sapa-mahasantri", label: "Sapa Mahasantri", group: "sapa-mahasantri", category: "Akademik", show: isAdminKelas, icon: MessageCircleHeart },
		// CRM: satu dropdown, dikelompokkan per section (judul kecil di menu).
		{ href: "/app/leads", label: "Ringkasan CRM", group: "leads", category: "CRM", section: "Lead", show: canLeads, icon: LayoutDashboard },
		{ href: "/app/leads?view=list", label: "Daftar Lead", group: "leads-daftar", category: "CRM", section: "Lead", show: canLeads, icon: List },
		{ href: "/app/leads/prioritas", label: "Prioritas Lead", group: "leads-prioritas", category: "CRM", section: "Lead", show: canLeads, icon: ClipboardList },
		{ href: "/app/leads/followups", label: "Follow-up", group: "leads-followups", category: "CRM", section: "Lead", show: canApproveFollowup, icon: Send },
		{ href: "/app/leads/dashboard", label: "Analisis CRM", group: "leads-dashboard", category: "CRM", section: "Analisis", show: canLeads, icon: ChartPie },
		{ href: "/app/leads/laporan", label: "Laporan Leads", group: "leads-laporan", category: "CRM", section: "Analisis", show: canLeads, icon: ChartColumn },
		{ href: "/app/leads/sumber", label: "Sumber Lead", group: "leads-sumber", category: "CRM", section: "Akuisisi", show: canLeads, icon: Megaphone },
		{ href: "/app/leads/program", label: "Program", group: "leads-program", category: "CRM", section: "Akuisisi", show: canLeads, icon: CalendarRange },
		{ href: "/app/leads/link-pendaftaran", label: "Link Pendaftaran", group: "leads-link", category: "CRM", section: "Akuisisi", show: canLeads, icon: Link2 },
		{ href: "/app/leads/affiliate", label: "Affiliate", group: "leads-affiliate", category: "CRM", section: "Akuisisi", show: isSuperAdmin, icon: Share2 }, // sementara hanya super admin
		{ href: "/app/leads/iklan", label: "Performa Iklan", group: "leads-iklan", category: "CRM", section: "Iklan", show: role === "cs" || isSuperAdmin, icon: BadgeDollarSign },
		{ href: "/app/leads/meta-capi", label: "Meta CAPI", group: "leads-capi", category: "CRM", section: "Iklan", show: isSuperAdmin, icon: Activity },
		// Affiliate Saya: sementara hanya affiliate eksternal (belum dibuka ke guru).
		{ href: "/app/affiliate", label: "Affiliate Saya", group: "affiliate-saya", category: "Utama", show: role === "affiliate", icon: Share2 },
		{ href: "/app/keuangan", label: "Tagihan", group: "keuangan", category: "Keuangan", show: canViewKeuangan, icon: Wallet },
		{ href: "/app/keuangan/tagihan", label: "Daftar Tagihan", group: "tagihan", category: "Keuangan", show: canViewKeuangan, icon: Receipt },
		{ href: "/app/keuangan/ujroh", label: "Ujroh Guru", group: "ujroh", category: "Keuangan", show: canViewKeuangan, icon: HandCoins },
		{ href: "/app/laporan/keuangan", label: "Laporan Keuangan", group: "laporan-keuangan", category: "Keuangan", show: isKeuangan, icon: Receipt },
		{ href: "/app/master", label: "Data Master", group: "master", category: "Administrasi", show: isAdminKelas, icon: Database },
		{ href: "/app/produk-crm", label: "Produk & CRM", group: "produk-crm", category: "Administrasi", show: isAdminKelas, icon: Boxes },
		{ href: "/admin/import", label: "Import CSV", group: "import", category: "Administrasi", show: isSuperAdmin, icon: FileSpreadsheet },
		{ href: "/admin/users", label: "Kelola User", group: "users", category: "Administrasi", show: isSuperAdmin, icon: Shield },
		{ href: "/app/integrasi-whatsapp", label: "Integrasi WhatsApp", group: "integrasi-whatsapp", category: "Administrasi", show: isSuperAdmin, icon: Plug },
		{ href: "/app/ai-akses", label: "Akses AI", group: "ai-akses", category: "Administrasi", show: canAIAkses, icon: Bot },
		{ href: "/app/guru", label: "Dashboard", group: "guru-dashboard", category: "Guru", show: isGuruWorkflow, icon: GraduationCap },
		{ href: "/app/guru/jadwal-pertemuan", label: "Agenda Mengajar", group: "guru-jadwal", category: "Guru", show: isGuruWorkflow, icon: CalendarClock },
		{ href: "/app/guru/riwayat-mengajar", label: "Riwayat Mengajar", group: "guru-riwayat-mengajar", category: "Guru", show: isGuruWorkflow, icon: History },
		{ href: "/app/guru/kelas", label: "Kelas Saya", group: "guru-kelas", category: "Guru", show: isGuruWorkflow, icon: ClipboardList },
		// Sementara disembunyikan dari Guru & Admin Kelas (halaman tetap bisa dibuka lewat link).
		{ href: "/app/guru/riayah", label: "Riayah Santri", group: "guru-riayah", category: "Guru", show: isSuperAdmin, icon: HeartHandshake },
		{ href: "/app/guru/tsi", label: "Nilai TSI Saya", group: "guru-tsi", category: "Guru", show: isGuru, icon: Award },
		{ href: "/app/guru/kunjungan", label: "Hasil Kunjungan", group: "guru-kunjungan", category: "Guru", show: isGuru, icon: ClipboardCheck },
		{ href: "/app/koordinator-guru", label: "Dashboard Koordinator", group: "koordinator", category: "Koordinator Guru", show: isKoordinator, icon: UserCheck },
		{ href: "/app/guru/riayah", label: "Riayah Santri", group: "guru-riayah", category: "Koordinator Guru", show: role === "koordinator_guru", icon: HeartHandshake },
		{ href: "/app/koordinator-guru/monitoring-kelas", label: "Monitoring Kelas", group: "koordinator-monitoring", category: "Koordinator Guru", show: isKoordinator, icon: CalendarClock },
		{ href: "/app/koordinator-guru/guru", label: "Data Guru", group: "koordinator-guru", category: "Koordinator Guru", show: isKoordinator, icon: Users },
		{ href: "/app/koordinator-guru/pembinaan", label: "Pembinaan", group: "koordinator-pembinaan", category: "Koordinator Guru", show: isKoordinator, icon: GraduationCap },
		{ href: "/app/koordinator-guru/rapat", label: "Rapat Guru", group: "koordinator-rapat", category: "Koordinator Guru", show: isKoordinator, icon: ClipboardList },
		{ href: "/app/koordinator-guru/riwayat-absensi", label: "Riwayat Absensi", group: "koordinator-riwayat-absensi", category: "Koordinator Guru", show: isKoordinator, icon: ClipboardList },
		{ href: "/app/koordinator-guru/kunjungan", label: "Kunjungan Kelas", group: "koordinator-kunjungan", category: "Koordinator Guru", show: isKoordinator, icon: BookOpen },
		{ href: "/app/koordinator-guru/kalam", label: "Kalam Bersanad", group: "koordinator-kalam", category: "Koordinator Guru", show: isKoordinator, icon: BookOpen },
		{ href: "/app/koordinator-guru/tsi", label: "Penilaian TSI", group: "koordinator-tsi", category: "Koordinator Guru", show: isKoordinator, icon: Award },
		{ href: "/app/koordinator-guru/todo", label: "Todo Koordinator", group: "koordinator-todo", category: "Koordinator Guru", show: isKoordinator, icon: ClipboardList },
		{ href: "/app/koordinator-guru/wa-template", label: "Template WA", group: "koordinator-wa", category: "Koordinator Guru", show: isKoordinator, icon: ClipboardList },
	].filter((item) => item.show));

	let menuCategories = $derived(
		["Ibadah", "Utama", "CRM", "Akademik", "Keuangan", "Administrasi", "Guru", "Koordinator Guru"]
			.map((label) => ({ label, items: menuLinks.filter((item) => item.category === label) }))
			.filter((category) => category.items.length > 0),
	);

	// Cermin handlers.leadOverviewRequested: /app/leads tanpa filter = Ringkasan, selain itu Daftar Lead.
	function leadOverview(q: URLSearchParams): boolean {
		const view = q.get("view");
		if (view === "list") return false;
		for (const key of q.keys()) {
			if (key === "summary_days" || key === "view") continue;
			if (view === "overview" && (key === "from" || key === "to")) continue;
			return false;
		}
		return true;
	}

	let activeGroup = $derived(activeGroupFromPath());
	function activeGroupFromPath(): string {
		if (typeof window === "undefined") return "";
		const path = window.location.pathname;
		if (path === "/app" || path === "/app/") return "dashboard";
		if (path.startsWith("/app/tasbih/dashboard")) return "tasbih-dashboard";
		if (path.startsWith("/app/tasbih")) return "tasbih";
		if (path.startsWith("/app/analitik-santri")) return "analitik-santri";
		if (path.startsWith("/app/leads/dashboard")) return "leads-dashboard";
		if (path.startsWith("/app/leads/prioritas")) return "leads-prioritas";
		if (path.startsWith("/app/leads/laporan")) return "leads-laporan";
		if (path.startsWith("/app/leads/followups")) return "leads-followups";
		if (path.startsWith("/app/leads/affiliate")) return "leads-affiliate";
		if (path.startsWith("/app/leads/sumber")) return "leads-sumber";
		if (path.startsWith("/app/leads/program")) return "leads-program";
		if (path.startsWith("/app/leads/link-pendaftaran")) return "leads-link";
		if (path.startsWith("/app/leads/iklan")) return "leads-iklan";
		if (path.startsWith("/app/leads/meta-capi")) return "leads-capi";
		if (path.startsWith("/app/affiliate")) return "affiliate-saya";
		if (path === "/app/leads" || path === "/app/leads/") return leadOverview(new URLSearchParams(window.location.search)) ? "leads" : "leads-daftar";
		if (path.startsWith("/app/leads")) return "leads-daftar"; // detail lead
		if (path.startsWith("/app/integrasi-whatsapp")) return "integrasi-whatsapp";
		if (path.startsWith("/app/santri")) return "santri";
		if (path.startsWith("/app/perlu-dilengkapi")) return "perlu-dilengkapi";
		if (path === "/app/onboarding" || path.startsWith("/app/onboarding/")) return "onboarding";
		if (path.startsWith("/app/kelas/tindak-lanjut-alpa")) return "tindak-lanjut-alpa";
		if (path.startsWith("/app/kelas/todo")) return "todo-admin-kelas";
		if (path.startsWith("/app/kelas")) return "kelas";
		if (path.startsWith("/app/jadwal-penawaran")) return "jadwal-penawaran";
		if (path.startsWith("/app/sapa-mahasantri")) return "sapa-mahasantri";
		if (path.startsWith("/app/laporan/keuangan")) return "laporan-keuangan";
		if (path.startsWith("/app/keuangan/tagihan")) return "tagihan";
		if (path.startsWith("/app/keuangan/ujroh")) return "ujroh";
		if (path.startsWith("/app/keuangan")) return "keuangan";
		if (path.startsWith("/app/produk-crm")) return "produk-crm";
		if (path.startsWith("/app/master")) return "master";
		if (path.startsWith("/admin/import")) return "import";
		if (path.startsWith("/admin/users")) return "users";
		if (path.startsWith("/app/profile")) return "profile";
		if (path.startsWith("/app/ai-akses")) return "ai-akses";
		if (path.startsWith("/app/guru/jadwal-pertemuan")) return "guru-jadwal";
		if (path.startsWith("/app/guru/riwayat-mengajar")) return "guru-riwayat-mengajar";
		if (path.startsWith("/app/guru/kelas")) return "guru-kelas";
		if (path.startsWith("/app/guru/tsi")) return "guru-tsi";
		if (path.startsWith("/app/guru/kunjungan")) return "guru-kunjungan";
		if (path.startsWith("/app/guru/riayah") || path.startsWith("/app/guru/santri")) return "guru-riayah";
		if (path === "/app/guru" || path === "/app/guru/") return "guru-dashboard";
		if (path.startsWith("/app/koordinator-guru/monitoring-kelas")) return "koordinator-monitoring";
		if (path.startsWith("/app/koordinator-guru/tsi")) return "koordinator-tsi";
		if (path.startsWith("/app/koordinator-guru/todo")) return "koordinator-todo";
		if (path.startsWith("/app/koordinator-guru/guru")) return "koordinator-guru";
		if (path.startsWith("/app/koordinator-guru/pembinaan")) return "koordinator-pembinaan";
		if (path.startsWith("/app/koordinator-guru/rapat")) return "koordinator-rapat";
		if (path.startsWith("/app/koordinator-guru/riwayat-absensi")) return "koordinator-riwayat-absensi";
		if (path.startsWith("/app/koordinator-guru/kunjungan")) return "koordinator-kunjungan";
		if (path.startsWith("/app/koordinator-guru/kalam")) return "koordinator-kalam";
		if (path.startsWith("/app/koordinator-guru/wa-template")) return "koordinator-wa";
		if (path.startsWith("/app/koordinator-guru")) return "koordinator";
		return "";
	}

	$effect(() => {
		if (typeof localStorage === "undefined") return;
		const saved = localStorage.getItem("sidebarCollapsed");
		if (saved === "true") sidebarCollapsed = true;
	});

	function toggleSidebar() {
		sidebarCollapsed = !sidebarCollapsed;
		localStorage.setItem("sidebarCollapsed", String(sidebarCollapsed));
	}

	let desktopMenuEl = $state<HTMLDivElement>();
	let desktopNavEl = $state<HTMLElement>();

	async function handleLogout() {
		// perangkat bersama: buang halaman tasbih yang tersimpan offline sebelum keluar
		await hapusCacheHalaman();
		router.post("/logout");
	}

	// Mode aplikasi Tasbih: role user selalu; role lain hanya saat dibuka sebagai aplikasi terpasang.
	const pathAwal = typeof window !== "undefined" ? window.location.pathname : "";
	let appMode = $derived(role === "user" || (pwa.standalone && pathAwal.startsWith("/app/tasbih")));

	$effect(() => {
		if ((!isDesktopUserMenuOpen && !openNavCategory) || typeof document === "undefined") return;
		const timer = setTimeout(() => {
			document.addEventListener("click", onDocumentClick);
		}, 0);
		return () => {
			clearTimeout(timer);
			document.removeEventListener("click", onDocumentClick);
		};
	});

	function onDocumentClick(e: MouseEvent) {
		const target = e.target as Node;
		if (desktopMenuEl && !desktopMenuEl.contains(target)) {
			isDesktopUserMenuOpen = false;
		}
		if (desktopNavEl && !desktopNavEl.contains(target)) {
			openNavCategory = null;
		}
	}

	$effect(() => {
		if (typeof document !== "undefined") {
			document.body.style.overflow = isMenuOpen ? "hidden" : "unset";
		}
	});
</script>

{#if appMode}
<TasbihShell {user} onlogout={handleLogout}>
	{@render children()}
</TasbihShell>
{:else}

<header
	class="hidden lg:flex fixed top-0 right-0 h-16 z-40 bg-white/95 dark:bg-neutral-950/95 backdrop-blur-xl border-b border-neutral-200/80 dark:border-white/[0.04] items-center justify-between px-4 gap-3 transition-all duration-300"
	style="left: {sidebarCollapsed ? '4rem' : '18rem'}"
>
	<button onclick={toggleSidebar}
		class="p-2 rounded-lg hover:bg-neutral-100 dark:hover:bg-neutral-800 text-neutral-500 dark:text-neutral-400 transition-colors"
		aria-label={sidebarCollapsed ? "Buka sidebar" : "Tutup sidebar"}
	>
		{#if sidebarCollapsed}
			<PanelLeft class="w-5 h-5" />
		{:else}
			<PanelLeftClose class="w-5 h-5" />
		{/if}
	</button>
	<nav bind:this={desktopNavEl} class="flex items-center gap-1" aria-label="Navigasi utama">
		{#each menuCategories as category}
			{#if category.items.length === 1}
				{@const item = category.items[0]}
				<a href={item.href} use:inertia class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-sm font-medium transition-colors {item.group === activeGroup ? 'bg-brand-400/10 text-brand-600 dark:text-brand-400' : 'text-neutral-600 dark:text-neutral-400 hover:bg-neutral-100 dark:hover:bg-neutral-800 hover:text-neutral-900 dark:hover:text-white'}">
					{item.label}
					{#if item.badge}<span class="ml-auto rounded-full bg-red-500 px-1.5 text-[11px] font-semibold leading-5 text-white tabular-nums" aria-label="{item.badge} perlu dihubungi">{item.badge}</span>{/if}
				</a>
			{:else}
				<div class="relative">
					<button
						onclick={() => (openNavCategory = openNavCategory === category.label ? null : category.label)}
						class="flex items-center gap-1 px-3 py-2 rounded-lg text-sm font-medium transition-colors {category.items.some((item) => item.group === activeGroup) ? 'bg-brand-400/10 text-brand-600 dark:text-brand-400' : 'text-neutral-600 dark:text-neutral-400 hover:bg-neutral-100 dark:hover:bg-neutral-800 hover:text-neutral-900 dark:hover:text-white'}"
						aria-expanded={openNavCategory === category.label}
					>
						{category.label}
						<ChevronDown size="15" class="transition-transform {openNavCategory === category.label ? 'rotate-180' : ''}" />
					</button>
					{#if openNavCategory === category.label}
						<div class="absolute left-0 mt-2 w-60 max-h-[calc(100vh-5rem)] overflow-y-auto rounded-xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925 shadow-xl p-2">
							{#each category.items as item, i}
								{@const Icon = item.icon}
								{#if item.section && item.section !== category.items[i - 1]?.section}
									<p class="px-3 pb-1 text-[11px] font-semibold uppercase tracking-wider text-neutral-400 dark:text-neutral-500 {i > 0 ? 'mt-2 border-t border-neutral-100 pt-3 dark:border-white/[0.06]' : 'pt-1'}">{item.section}</p>
								{/if}
								<a href={item.href} use:inertia onclick={() => (openNavCategory = null)} class="flex items-center gap-2.5 px-3 py-2 rounded-lg text-sm transition-colors {item.group === activeGroup ? 'bg-brand-400/10 text-brand-600 dark:text-brand-400' : 'text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800'}">
									<Icon size="16" />
									{item.label}
									{#if item.badge}<span class="ml-auto rounded-full bg-red-500 px-1.5 text-[11px] font-semibold leading-5 text-white tabular-nums" aria-label="{item.badge} perlu dihubungi">{item.badge}</span>{/if}
								</a>
							{/each}
						</div>
					{/if}
				</div>
			{/if}
		{/each}
	</nav>

	<div class="flex items-center gap-3 ml-auto">
		<DarkModeToggle />
		{#if user && user.id}
			<div bind:this={desktopMenuEl} class="relative" role="menu">
				<button
					onclick={() => (isDesktopUserMenuOpen = !isDesktopUserMenuOpen)}
					class="flex items-center gap-2.5 px-3 py-1.5 rounded-lg hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
				>
					{#if user.avatar}
						<img src={user.avatar} alt={user.name} class="w-8 h-8 rounded-full object-cover ring-2 ring-neutral-300 dark:ring-neutral-700 shrink-0" />
					{:else}
						<div class="w-8 h-8 rounded-full bg-brand-600 dark:bg-brand-500 flex items-center justify-center text-white font-bold text-sm ring-2 ring-neutral-300 dark:ring-neutral-700 shrink-0">
							{user.name.charAt(0).toUpperCase()}
						</div>
					{/if}
					<span class="text-sm font-semibold text-neutral-900 dark:text-white">{user.name}</span>
				</button>
				{#if isDesktopUserMenuOpen}
					<div
						class="absolute right-0 mt-2 w-56 bg-white dark:bg-neutral-925 rounded-xl shadow-xl border border-neutral-200/80 dark:border-white/[0.06] overflow-hidden ring-1 ring-black/10 dark:ring-white/10"
						transition:fly={{ y: 10, duration: 200 }}
					>
						<div class="px-4 py-3 border-b border-neutral-200/80 dark:border-white/[0.04]">
							<p class="text-xs font-medium text-neutral-500 dark:text-neutral-400 uppercase tracking-wider">Masuk sebagai</p>
							<p class="text-sm font-semibold text-neutral-900 dark:text-white mt-0.5">{user.name}</p>
							<p class="text-xs text-neutral-500 dark:text-neutral-400 truncate">{user.email}</p>
							<p class="text-xs text-neutral-500 dark:text-neutral-400 mt-1 capitalize">{user.role?.replace('_', ' ')}</p>
						</div>
						<div class="p-2">
							<a href="/app/profile" use:inertia onclick={() => (isDesktopUserMenuOpen = false)}
								class="flex items-center gap-2 px-3 py-2 rounded-lg text-sm text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
							>
								<User size="16" />
								Profil
							</a>
						</div>
						<div class="p-2 border-t border-neutral-200/80 dark:border-white/[0.04]">
							<button onclick={() => { isDesktopUserMenuOpen = false; handleLogout(); }}
								class="w-full flex items-center gap-2 px-3 py-2 rounded-lg text-sm text-red-500 dark:text-red-400 hover:bg-red-500/10 transition-colors"
							>
								<LogOut size="16" />
								Keluar
							</button>
						</div>
					</div>
				{/if}
			</div>
		{/if}
	</div>
</header>

<aside
	class="hidden lg:flex flex-col fixed left-0 top-0 h-full bg-white/95 dark:bg-neutral-950/95 backdrop-blur-xl border-r border-neutral-200/80 dark:border-white/[0.04] z-30 transition-all duration-300"
	style="width: {sidebarCollapsed ? '4rem' : '18rem'}"
>
	<a href={homeHref} use:inertia class="flex items-center gap-3 px-4 py-6 hover:opacity-80 transition-opacity no-underline min-h-[88px]">
		<Logo size={36} />
		{#if showLabel}
			<div class="overflow-hidden">
				<h1 class="text-xl font-black italic text-neutral-900 dark:text-white whitespace-nowrap">
					Ruang<span class="text-brand-400">Sanad</span>
				</h1>
				<p class="text-xs text-neutral-500 dark:text-neutral-400 truncate">Dashboard {user?.role?.replace('_', ' ') || ''}</p>
			</div>
		{/if}
	</a>

	<nav class="flex-1 px-2 py-4 space-y-4 overflow-y-auto">
		{#each menuCategories as category}
			<div class="space-y-1">
				{#if showLabel}<p class="px-3 text-[11px] font-bold uppercase tracking-wider text-neutral-400 dark:text-neutral-500">{category.label}</p>{/if}
				{#each category.items as item, i}
					{@const Icon = item.icon}
					{#if showLabel && item.section && item.section !== category.items[i - 1]?.section}
						<p class="px-3 pt-2 text-[11px] font-medium text-neutral-400 dark:text-neutral-500">{item.section}</p>
					{/if}
					<a
						href={item.href}
						use:inertia
						class="flex items-center gap-3 px-3 py-2.5 rounded-xl text-sm font-medium transition-all duration-200 group {item.group === activeGroup
							? 'bg-brand-400/10 text-brand-600 dark:text-brand-400 border border-brand-400/20'
							: 'text-neutral-600 dark:text-neutral-400 hover:text-neutral-900 dark:hover:text-white hover:bg-neutral-100 dark:hover:bg-neutral-800/50 border border-transparent'}"
						title={!showLabel ? item.label : ''}
					>
						<Icon size="20" class={item.group === activeGroup ? 'text-brand-400 shrink-0' : 'text-neutral-500 dark:text-neutral-400 group-hover:text-neutral-900 dark:group-hover:text-white shrink-0'} />
						{#if showLabel}
							<span class="truncate">{item.label}</span>
							{#if item.badge}<span class="ml-auto rounded-full bg-red-500 px-1.5 text-[11px] font-semibold leading-5 text-white tabular-nums" aria-label="{item.badge} perlu dihubungi">{item.badge}</span>{/if}
							{#if item.group === activeGroup && !item.badge}<div class="ml-auto w-1.5 h-1.5 rounded-full bg-brand-400 shrink-0"></div>{/if}
						{/if}
					</a>
				{/each}
			</div>
		{/each}
	</nav>

	{#if user && user.id}
		<div class="p-2 border-t border-neutral-200/80 dark:border-white/[0.04]">
			<button onclick={handleLogout}
				class="w-full flex items-center justify-center gap-1.5 px-2 py-2 rounded-lg text-[11px] font-medium text-red-500 dark:text-red-400 hover:bg-red-500/10 transition-colors"
				title="Keluar"
			>
				<LogOut size="14" class="shrink-0" />
				{#if showLabel}<span>Keluar</span>{/if}
			</button>
		</div>
	{/if}
</aside>

<header class="lg:hidden fixed top-0 left-0 right-0 z-50 bg-white dark:bg-neutral-950 backdrop-blur-xl border-b border-neutral-200/80 dark:border-white/[0.04]">
	<div class="flex items-center justify-between px-4 h-16">
		<a href={homeHref} use:inertia class="flex items-center gap-2">
			<Logo size={28} />
			<span class="text-lg font-black italic text-neutral-900 dark:text-white">
				Ruang<span class="text-brand-400">Sanad</span>
			</span>
		</a>
		<div class="flex items-center gap-2">
			{#if user && user.id}
				<div class="relative" role="menu">
					<button onclick={() => (isUserMenuOpen = !isUserMenuOpen)}
						class="w-9 h-9 rounded-full ring-2 ring-neutral-300 dark:ring-neutral-700 overflow-hidden"
					>
						{#if user.avatar}
							<img src={user.avatar} alt={user.name} class="w-full h-full object-cover" />
						{:else}
							<div class="w-full h-full bg-brand-600 dark:bg-brand-500 flex items-center justify-center text-white font-bold text-sm">
								{user.name.charAt(0).toUpperCase()}
							</div>
						{/if}
					</button>
					{#if isUserMenuOpen}
						<div class="fixed inset-0 z-10" role="presentation" onclick={() => (isUserMenuOpen = false)}></div>
						<div class="absolute z-20 right-0 mt-2 w-48 bg-white dark:bg-neutral-925 rounded-xl shadow-xl border border-neutral-200/80 dark:border-white/[0.06] overflow-hidden"
							transition:fly={{ y: 10, duration: 200 }}
						>
							<div class="p-3 border-b border-neutral-200/80 dark:border-white/[0.04]">
								<p class="text-xs font-medium text-neutral-500 dark:text-neutral-400 uppercase">Masuk sebagai</p>
								<p class="text-sm font-semibold text-neutral-900 dark:text-white truncate">{user.name}</p>
							</div>
							<div class="p-2">
								<a href="/app/profile" use:inertia
									class="flex items-center gap-2 px-3 py-2 rounded-lg text-sm text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
								><User size="16" /> Profil</a>
							</div>
							<div class="p-2 border-t border-neutral-200/80 dark:border-white/[0.04]">
								<button onclick={handleLogout}
									class="w-full flex items-center gap-2 px-3 py-2 rounded-lg text-sm text-red-500 dark:text-red-400 hover:bg-red-500/10 transition-colors"
								><LogOut size="16" /> Keluar</button>
							</div>
						</div>
					{/if}
				</div>
			{/if}
			<button onclick={() => (isMenuOpen = !isMenuOpen)}
				class="p-2 rounded-lg bg-neutral-200/80 dark:bg-neutral-800 text-neutral-600 dark:text-neutral-400 hover:text-neutral-900 dark:hover:text-white transition-colors"
				aria-label="Menu"
			>
				{#if isMenuOpen}<X size="20" />{:else}<Menu size="20" />{/if}
			</button>
		</div>
	</div>
</header>

{#if isMenuOpen}
	<div class="lg:hidden fixed inset-0 z-50">
		<button class="absolute inset-0 w-full h-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Tutup menu"
			transition:fade={{ duration: 200 }} onclick={() => (isMenuOpen = false)}
		></button>
		<div class="absolute right-0 top-0 h-full w-[85%] max-w-[320px] bg-white dark:bg-neutral-925 shadow-2xl border-l border-neutral-200/80 dark:border-white/[0.04] flex flex-col"
			transition:fly={{ x: 300, duration: 400, opacity: 1 }}
		>
			<div class="flex items-center justify-between p-4 border-b border-neutral-200/80 dark:border-white/[0.04]">
				<span class="text-base font-bold text-neutral-900 dark:text-white">Menu</span>
				<button onclick={() => (isMenuOpen = false)}
					class="p-2 rounded-lg hover:bg-neutral-200/80 dark:hover:bg-neutral-800 text-neutral-600 dark:text-neutral-400 transition-colors"
				><X size="20" /></button>
			</div>
			<div class="flex-1 overflow-y-auto p-4 space-y-2">
				{#each menuCategories as category}
					<button onclick={() => (openMobileCategory = openMobileCategory === category.label ? null : category.label)} class="w-full flex items-center justify-between px-4 py-3 rounded-xl text-sm font-semibold text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800">
						{category.label}
						<ChevronDown size="18" class="transition-transform {openMobileCategory === category.label ? 'rotate-180' : ''}" />
					</button>
					{#if openMobileCategory === category.label || category.items.some((item) => item.group === activeGroup)}
						<div class="space-y-1 pb-2">
							{#each category.items as item, i}
								{@const Icon = item.icon}
								{#if item.section && item.section !== category.items[i - 1]?.section}
									<p class="ml-2 px-4 pt-2 text-[11px] font-semibold uppercase tracking-wider text-neutral-400 dark:text-neutral-500">{item.section}</p>
								{/if}
								<a href={item.href} use:inertia class="flex items-center gap-3 ml-2 px-4 py-3 rounded-xl text-sm font-medium transition-all {item.group === activeGroup ? 'bg-brand-400/10 text-brand-600 dark:text-brand-400' : 'text-neutral-700 dark:text-neutral-400 hover:bg-neutral-100 dark:hover:bg-neutral-800'}" onclick={() => (isMenuOpen = false)}>
									<Icon size="20" />
									{item.label}
									{#if item.badge}<span class="ml-auto rounded-full bg-red-500 px-1.5 text-[11px] font-semibold leading-5 text-white tabular-nums" aria-label="{item.badge} perlu dihubungi">{item.badge}</span>{/if}
								</a>
							{/each}
						</div>
					{/if}
				{/each}
			</div>
			<div class="p-4 border-t border-neutral-200/80 dark:border-white/[0.04]">
				<DarkModeToggle />
			</div>
		</div>
	</div>
{/if}

<div class="hidden lg:block h-16"></div>
<div class="lg:hidden h-16"></div>

<div class="min-h-screen bg-neutral-50 dark:bg-neutral-950 transition-all duration-300 {sidebarCollapsed ? 'lg:ml-16' : 'lg:ml-72'}">
	{@render children()}
</div>
{/if}
