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
		IdCard,
		Bot,
		MessageCircle,
		Send,
		ChartColumn,
		Plug,
		Webhook,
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
		ScrollText,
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
		{ href: "/app/ijazah-program", label: "Ijazah Program", group: "ijazah-program", category: "Akademik", show: isCS || isAdminKelas, icon: ScrollText },
		{ href: "/app/sapa-mahasantri", label: "Sapa Mahasantri", group: "sapa-mahasantri", category: "Akademik", show: isAdminKelas, icon: MessageCircleHeart },
		// Fase 5: riayah ditangani Admin Kelas; guru tidak punya menu riayah (G-01).
		{ href: "/app/riayah", label: "Riayah Santri", group: "guru-riayah", category: "Akademik", show: isAdminKelas, icon: HeartHandshake },
		// CRM: satu dropdown, dikelompokkan per section (judul kecil di menu).
		{ href: "/app/leads", label: "Ringkasan CRM", group: "leads", category: "CRM", section: "Lead", show: canLeads, icon: LayoutDashboard },
		{ href: "/app/leads?view=list", label: "Daftar Lead", group: "leads-daftar", category: "CRM", section: "Lead", show: canLeads, icon: List },
		{ href: "/app/leads/prioritas", label: "Prioritas Lead", group: "leads-prioritas", category: "CRM", section: "Lead", show: canLeads, icon: ClipboardList },
		{ href: "/app/leads/followups", label: "Follow-up", group: "leads-followups", category: "CRM", section: "Lead", show: canApproveFollowup, icon: Send },
		{ href: "/app/leads/dashboard", label: "Analisis CRM", group: "leads-dashboard", category: "CRM", section: "Analisis", show: canLeads, icon: ChartPie },
		{ href: "/app/leads/laporan", label: "Laporan Leads", group: "leads-laporan", category: "CRM", section: "Analisis", show: canLeads, icon: ChartColumn },
		{ href: "/app/broadcast", label: "Broadcast WhatsApp", group: "broadcast", category: "CRM", section: "Broadcast", show: isCS, icon: Megaphone },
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
		{ href: "/app/integrasi-api", label: "Integrasi API", group: "integrasi-api", category: "Administrasi", show: isSuperAdmin, icon: Webhook },
		{ href: "/app/ai-akses", label: "Akses AI", group: "ai-akses", category: "Administrasi", show: canAIAkses, icon: Bot },
		{ href: "/app/guru", label: "Dashboard", group: "guru-dashboard", category: "Guru", show: isGuruWorkflow, icon: GraduationCap },
		{ href: "/app/guru/jadwal-pertemuan", label: "Agenda Mengajar", group: "guru-jadwal", category: "Guru", show: isGuruWorkflow, icon: CalendarClock },
		{ href: "/app/guru/riwayat-mengajar", label: "Riwayat Mengajar", group: "guru-riwayat-mengajar", category: "Guru", show: isGuruWorkflow, icon: History },
		{ href: "/app/guru/kelas", label: "Kelas Saya", group: "guru-kelas", category: "Guru", show: isGuruWorkflow, icon: ClipboardList },
		{ href: "/app/guru/tsi", label: "Nilai TSI Saya", group: "guru-tsi", category: "Guru", show: isGuru, icon: Award },
		{ href: "/app/guru/kunjungan", label: "Hasil Kunjungan", group: "guru-kunjungan", category: "Guru", show: isGuru, icon: ClipboardCheck },
		{ href: "/app/guru/profil", label: "Profil Saya", group: "guru-profil", category: "Guru", show: isGuru, icon: IdCard },
		{ href: "/app/koordinator-guru", label: "Dashboard Koordinator", group: "koordinator", category: "Koordinator Guru", show: isKoordinator, icon: UserCheck },
		{ href: "/app/riayah", label: "Riayah Santri", group: "guru-riayah", category: "Koordinator Guru", show: role === "koordinator_guru", icon: HeartHandshake },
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
		if (path.startsWith("/app/broadcast")) return "broadcast";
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
		if (path.startsWith("/app/ijazah-program")) return "ijazah-program";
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
		if (path.startsWith("/app/integrasi-api")) return "integrasi-api";
		if (path.startsWith("/app/guru/jadwal-pertemuan")) return "guru-jadwal";
		if (path.startsWith("/app/guru/riwayat-mengajar")) return "guru-riwayat-mengajar";
		if (path.startsWith("/app/guru/kelas")) return "guru-kelas";
		if (path.startsWith("/app/guru/tsi")) return "guru-tsi";
		if (path.startsWith("/app/guru/kunjungan")) return "guru-kunjungan";
		if (path.startsWith("/app/guru/profil")) return "guru-profil";
		if (path.startsWith("/app/riayah")) return "guru-riayah";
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

	let roleLabel = $derived((user?.role ?? "").replace(/_/g, " "));
	let menuButtonEl = $state<HTMLButtonElement>();
	let drawerCloseEl = $state<HTMLButtonElement>();

	function closeDrawer() {
		isMenuOpen = false;
		menuButtonEl?.focus();
	}

	$effect(() => {
		if (isMenuOpen) drawerCloseEl?.focus();
	});

	function onKeydown(e: KeyboardEvent) {
		if (e.key !== "Escape") return;
		if (isMenuOpen) closeDrawer();
		isDesktopUserMenuOpen = false;
		isUserMenuOpen = false;
		openNavCategory = null;
	}

	// Kelas bersama untuk baris navigasi: penanda aktif = isian emas + garis emas,
	// tetap terlihat saat sidebar diciutkan menjadi ikon.
	const navActive = "bg-gold-100/70 text-neutral-900 border-gold-500/45 dark:bg-gold-500/10 dark:text-gold-100 dark:border-gold-500/30";
	const navIdle = "text-neutral-600 border-transparent hover:bg-neutral-100 hover:text-neutral-900 dark:text-neutral-300 dark:hover:bg-white/[0.05] dark:hover:text-neutral-50";
	const eyebrow = "text-[11px] font-semibold uppercase tracking-[0.16em] text-gold-700 dark:text-gold-300";
</script>

<svelte:window onkeydown={onKeydown} />

{#if appMode}
<TasbihShell {user} onlogout={handleLogout}>
	{@render children()}
</TasbihShell>
{:else}

{#snippet brand(size: number, caption: boolean)}
	<span class="flex shrink-0 items-center justify-center rounded-xl bg-white ring-1 ring-gold-500/30 dark:bg-neutral-50" style="width:{size + 10}px;height:{size + 10}px">
		<Logo {size} />
	</span>
	{#if caption}
		<span class="min-w-0 leading-tight">
			<span class="block whitespace-nowrap font-display text-[21px] font-semibold text-neutral-900 dark:text-neutral-50">Ruang <em class="font-medium text-gold-600 dark:text-gold-300">Sanad</em></span>
			<span class="block truncate text-xs capitalize text-neutral-500 dark:text-neutral-400">Dashboard {roleLabel}</span>
		</span>
	{/if}
{/snippet}

{#snippet avatar(px: number)}
	{#if user?.avatar}
		<img src={user.avatar} alt="" width={px} height={px} class="rounded-full object-cover ring-2 ring-gold-500/50 shrink-0" style="width:{px}px;height:{px}px" />
	{:else}
		<span class="flex shrink-0 items-center justify-center rounded-full bg-neutral-800 font-display text-sm font-semibold text-gold-200 ring-2 ring-gold-500/50" style="width:{px}px;height:{px}px" aria-hidden="true">
			{user?.name.charAt(0).toUpperCase()}
		</span>
	{/if}
{/snippet}

{#snippet badge(n: number)}
	<span class="ml-auto rounded-full bg-red-700 px-1.5 text-[11px] font-semibold leading-5 text-white tabular-nums dark:bg-red-400 dark:text-neutral-950" aria-label="{n} perlu dihubungi">{n}</span>
{/snippet}

<header
	class="hidden lg:flex fixed top-0 right-0 h-16 z-40 items-center justify-between gap-3 px-4 border-b border-neutral-200 bg-neutral-50/85 backdrop-blur-md dark:border-white/[0.06] dark:bg-neutral-950/85 transition-[left] duration-300 ease-[cubic-bezier(.22,.61,.36,1)]"
	style="left: {sidebarCollapsed ? '4.5rem' : '17rem'}"
>
	<button onclick={toggleSidebar}
		class="flex h-10 w-10 items-center justify-center rounded-lg text-neutral-500 hover:bg-neutral-100 hover:text-neutral-900 dark:text-neutral-400 dark:hover:bg-white/[0.05] dark:hover:text-neutral-50 transition-colors"
		aria-label={sidebarCollapsed ? "Lebarkan sidebar" : "Ciutkan sidebar"}
		aria-expanded={!sidebarCollapsed}
	>
		{#if sidebarCollapsed}<PanelLeft class="w-5 h-5" />{:else}<PanelLeftClose class="w-5 h-5" />{/if}
	</button>
	<nav bind:this={desktopNavEl} class="flex min-w-0 items-center gap-0.5" aria-label="Navigasi kategori">
		{#each menuCategories as category}
			{#if category.items.length === 1}
				{@const item = category.items[0]}
				<a href={item.href} use:inertia aria-current={item.group === activeGroup ? "page" : undefined} class="inline-flex items-center gap-1.5 rounded-lg border px-3 py-2 text-sm font-medium transition-colors {item.group === activeGroup ? navActive : navIdle}">
					{item.label}
					{#if item.badge}{@render badge(item.badge)}{/if}
				</a>
			{:else}
				<div class="relative">
					<button
						onclick={() => (openNavCategory = openNavCategory === category.label ? null : category.label)}
						class="flex items-center gap-1 rounded-lg border px-3 py-2 text-sm font-medium transition-colors {category.items.some((item) => item.group === activeGroup) ? navActive : navIdle}"
						aria-expanded={openNavCategory === category.label}
					>
						{category.label}
						<ChevronDown size="15" class="transition-transform duration-200 {openNavCategory === category.label ? 'rotate-180' : ''}" />
					</button>
					{#if openNavCategory === category.label}
						<div class="absolute left-0 mt-2 w-64 max-h-[calc(100vh-5rem)] overflow-y-auto rounded-2xl border border-neutral-200 bg-white p-2 shadow-raised dark:border-white/[0.08] dark:bg-neutral-900"
							transition:fly={{ y: 6, duration: 180 }}
						>
							{#each category.items as item, i}
								{@const Icon = item.icon}
								{#if item.section && item.section !== category.items[i - 1]?.section}
									<p class="px-3 pb-1 {eyebrow} {i > 0 ? 'mt-2 border-t border-neutral-200 pt-3 dark:border-white/[0.06]' : 'pt-1'}">{item.section}</p>
								{/if}
								<a href={item.href} use:inertia onclick={() => (openNavCategory = null)} aria-current={item.group === activeGroup ? "page" : undefined} class="flex items-center gap-2.5 rounded-lg border px-3 py-2 text-sm transition-colors {item.group === activeGroup ? navActive : navIdle}">
									<Icon size="16" class={item.group === activeGroup ? "text-gold-700 dark:text-gold-300" : ""} />
									{item.label}
									{#if item.badge}{@render badge(item.badge)}{/if}
								</a>
							{/each}
						</div>
					{/if}
				</div>
			{/if}
		{/each}
	</nav>

	<div class="ml-auto flex items-center gap-2">
		<DarkModeToggle />
		{#if user && user.id}
			<div bind:this={desktopMenuEl} class="relative">
				<button
					onclick={() => (isDesktopUserMenuOpen = !isDesktopUserMenuOpen)}
					aria-expanded={isDesktopUserMenuOpen}
					aria-haspopup="menu"
					class="flex items-center gap-2.5 rounded-full py-1 pl-1 pr-3 hover:bg-neutral-100 dark:hover:bg-white/[0.05] transition-colors"
				>
					{@render avatar(32)}
					<span class="text-sm font-semibold text-neutral-900 dark:text-neutral-50">{user.name}</span>
					<ChevronDown size="15" class="text-neutral-500" />
				</button>
				{#if isDesktopUserMenuOpen}
					<div
						class="absolute right-0 mt-2 w-60 overflow-hidden rounded-2xl border border-neutral-200 bg-white shadow-raised dark:border-white/[0.08] dark:bg-neutral-900"
						role="menu"
						transition:fly={{ y: 6, duration: 180 }}
					>
						<div class="border-b border-neutral-200 px-4 py-3 dark:border-white/[0.06]">
							<p class={eyebrow}>Masuk sebagai</p>
							<p class="mt-1 font-display text-base font-semibold text-neutral-900 dark:text-neutral-50">{user.name}</p>
							<p class="truncate text-xs text-neutral-500 dark:text-neutral-400">{user.email}</p>
							<p class="mt-0.5 text-xs capitalize text-neutral-500 dark:text-neutral-400">{roleLabel}</p>
						</div>
						<div class="p-2">
							<a href="/app/profile" use:inertia role="menuitem" onclick={() => (isDesktopUserMenuOpen = false)}
								class="flex items-center gap-2 rounded-lg px-3 py-2 text-sm text-neutral-700 hover:bg-neutral-100 dark:text-neutral-300 dark:hover:bg-white/[0.05] transition-colors"
							><User size="16" /> Profil</a>
						</div>
						<div class="border-t border-neutral-200 p-2 dark:border-white/[0.06]">
							<button role="menuitem" onclick={() => { isDesktopUserMenuOpen = false; handleLogout(); }}
								class="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-sm text-red-700 hover:bg-red-500/10 dark:text-red-300 transition-colors"
							><LogOut size="16" /> Keluar</button>
						</div>
					</div>
				{/if}
			</div>
		{/if}
	</div>
</header>

<aside
	class="hidden lg:flex flex-col fixed left-0 top-0 z-30 h-full border-r border-neutral-200 bg-white dark:border-white/[0.06] dark:bg-neutral-925 transition-[width] duration-300 ease-[cubic-bezier(.22,.61,.36,1)]"
	style="width: {sidebarCollapsed ? '4.5rem' : '17rem'}"
	aria-label="Navigasi utama"
>
	<a href={homeHref} use:inertia class="flex min-h-[88px] items-center gap-3 px-4 py-5 no-underline" aria-label="Ruang Sanad, beranda">
		{@render brand(30, showLabel)}
	</a>
	{#if showLabel}<div class="ornament mx-5 -mt-1 mb-2" aria-hidden="true"><span class="block h-1.5 w-1.5 rotate-45 bg-gold-500"></span></div>{/if}

	<nav class="flex-1 space-y-5 overflow-y-auto px-3 py-3">
		{#each menuCategories as category}
			<div class="space-y-0.5">
				{#if showLabel}<p class="px-3 pb-1.5 {eyebrow}">{category.label}</p>{:else}<div class="mx-auto mb-2 h-px w-6 bg-gold-500/40" aria-hidden="true"></div>{/if}
				{#each category.items as item, i}
					{@const Icon = item.icon}
					{#if showLabel && item.section && item.section !== category.items[i - 1]?.section}
						<p class="px-3 pt-2.5 pb-0.5 text-[11px] font-medium text-neutral-500 dark:text-neutral-400">{item.section}</p>
					{/if}
					<a
						href={item.href}
						use:inertia
						aria-current={item.group === activeGroup ? "page" : undefined}
						aria-label={!showLabel ? item.label : undefined}
						title={!showLabel ? item.label : undefined}
						class="relative flex min-h-10 items-center gap-3 rounded-xl border px-3 py-2 text-sm font-medium transition-colors duration-150 {showLabel ? '' : 'justify-center px-0'} {item.group === activeGroup ? navActive : navIdle}"
					>
						<Icon size="19" class="shrink-0 {item.group === activeGroup ? 'text-gold-700 dark:text-gold-300' : 'text-neutral-500 dark:text-neutral-400'}" />
						{#if showLabel}
							<span class="truncate">{item.label}</span>
							{#if item.badge}{@render badge(item.badge)}{/if}
						{:else if item.badge}
							<span class="absolute right-1.5 top-1.5 h-2 w-2 rounded-full bg-red-700 dark:bg-red-400" aria-hidden="true"></span>
						{/if}
					</a>
				{/each}
			</div>
		{/each}
	</nav>

	{#if user && user.id}
		<div class="border-t border-neutral-200 p-3 dark:border-white/[0.06]">
			<button onclick={handleLogout}
				class="flex min-h-11 w-full items-center gap-2 rounded-xl px-3 text-sm font-medium text-red-700 hover:bg-red-500/10 dark:text-red-300 transition-colors {showLabel ? '' : 'justify-center px-0'}"
				aria-label="Keluar"
			>
				<LogOut size="17" class="shrink-0" />
				{#if showLabel}<span>Keluar</span>{/if}
			</button>
		</div>
	{/if}
</aside>

<header class="lg:hidden fixed top-0 left-0 right-0 z-40 border-b border-neutral-200 bg-neutral-50/85 backdrop-blur-md dark:border-white/[0.06] dark:bg-neutral-950/85">
	<div class="flex h-16 items-center justify-between gap-3 px-4">
		<a href={homeHref} use:inertia class="flex min-h-11 min-w-0 items-center gap-2.5" aria-label="Ruang Sanad, beranda">
			{@render brand(24, false)}
			<span class="font-display text-lg font-semibold text-neutral-900 dark:text-neutral-50">Ruang <em class="font-medium text-gold-600 dark:text-gold-300">Sanad</em></span>
		</a>
		<div class="flex items-center gap-2">
			{#if user && user.id}
				<div class="relative">
					<button onclick={() => (isUserMenuOpen = !isUserMenuOpen)} aria-expanded={isUserMenuOpen} aria-haspopup="menu" aria-label="Menu akun"
						class="flex h-11 w-11 items-center justify-center rounded-full"
					>{@render avatar(36)}</button>
					{#if isUserMenuOpen}
						<div class="fixed inset-0 z-10" role="presentation" onclick={() => (isUserMenuOpen = false)}></div>
						<div class="absolute right-0 z-20 mt-2 w-56 overflow-hidden rounded-2xl border border-neutral-200 bg-white shadow-raised dark:border-white/[0.08] dark:bg-neutral-900"
							role="menu"
							transition:fly={{ y: 6, duration: 180 }}
						>
							<div class="border-b border-neutral-200 p-3 dark:border-white/[0.06]">
								<p class={eyebrow}>Masuk sebagai</p>
								<p class="mt-1 truncate font-display text-base font-semibold text-neutral-900 dark:text-neutral-50">{user.name}</p>
							</div>
							<div class="p-2">
								<a href="/app/profile" use:inertia role="menuitem" onclick={() => (isUserMenuOpen = false)}
									class="flex min-h-11 items-center gap-2 rounded-lg px-3 text-sm text-neutral-700 hover:bg-neutral-100 dark:text-neutral-300 dark:hover:bg-white/[0.05] transition-colors"
								><User size="16" /> Profil</a>
							</div>
							<div class="border-t border-neutral-200 p-2 dark:border-white/[0.06]">
								<button role="menuitem" onclick={handleLogout}
									class="flex min-h-11 w-full items-center gap-2 rounded-lg px-3 text-sm text-red-700 hover:bg-red-500/10 dark:text-red-300 transition-colors"
								><LogOut size="16" /> Keluar</button>
							</div>
						</div>
					{/if}
				</div>
			{/if}
			<button bind:this={menuButtonEl} onclick={() => (isMenuOpen = !isMenuOpen)}
				class="flex h-11 items-center gap-1.5 rounded-full border border-neutral-300 bg-white px-3.5 text-sm font-semibold text-neutral-800 hover:border-gold-500 dark:border-white/[0.1] dark:bg-neutral-900 dark:text-neutral-100 transition-colors"
				aria-expanded={isMenuOpen}
				aria-controls="drawer-menu"
			>
				<Menu size="18" /> Menu
			</button>
		</div>
	</div>
</header>

{#if isMenuOpen}
	<div class="lg:hidden fixed inset-0 z-50">
		<button class="absolute inset-0 h-full w-full bg-neutral-950/45" aria-label="Tutup menu" tabindex="-1"
			transition:fade={{ duration: 200 }} onclick={closeDrawer}
		></button>
		<div id="drawer-menu" role="dialog" aria-modal="true" aria-label="Menu navigasi"
			class="absolute right-0 top-0 flex h-full w-[86%] max-w-[340px] flex-col border-l border-neutral-200 bg-white shadow-raised dark:border-white/[0.06] dark:bg-neutral-925"
			transition:fly={{ x: 340, duration: 320, opacity: 1, easing: (t) => 1 - Math.pow(1 - t, 3) }}
		>
			<div class="flex items-center justify-between gap-3 border-b border-neutral-200 px-4 py-3 dark:border-white/[0.06]">
				<div class="flex min-w-0 items-center gap-3">{@render brand(24, true)}</div>
				<button bind:this={drawerCloseEl} onclick={closeDrawer}
					class="flex h-11 w-11 items-center justify-center rounded-full text-neutral-600 hover:bg-neutral-100 dark:text-neutral-300 dark:hover:bg-white/[0.05] transition-colors"
					aria-label="Tutup menu"
				><X size="20" /></button>
			</div>
			<nav class="flex-1 space-y-1 overflow-y-auto p-3" aria-label="Navigasi utama">
				{#each menuCategories as category}
					{@const terbuka = openMobileCategory === category.label || category.items.some((item) => item.group === activeGroup)}
					<button onclick={() => (openMobileCategory = openMobileCategory === category.label ? null : category.label)}
						aria-expanded={terbuka}
						class="flex min-h-11 w-full items-center justify-between rounded-xl px-3 text-left {eyebrow} hover:bg-neutral-100 dark:hover:bg-white/[0.05]"
					>
						{category.label}
						<ChevronDown size="17" class="text-neutral-500 transition-transform duration-200 {terbuka ? 'rotate-180' : ''}" />
					</button>
					{#if terbuka}
						<div class="space-y-0.5 pb-2" transition:fly={{ y: -4, duration: 160 }}>
							{#each category.items as item, i}
								{@const Icon = item.icon}
								{#if item.section && item.section !== category.items[i - 1]?.section}
									<p class="px-3 pt-2 pb-0.5 text-[11px] font-medium text-neutral-500 dark:text-neutral-400">{item.section}</p>
								{/if}
								<a href={item.href} use:inertia onclick={() => (isMenuOpen = false)} aria-current={item.group === activeGroup ? "page" : undefined}
									class="flex min-h-11 items-center gap-3 rounded-xl border px-3 text-sm font-medium transition-colors {item.group === activeGroup ? navActive : navIdle}"
								>
									<Icon size="19" class="shrink-0 {item.group === activeGroup ? 'text-gold-700 dark:text-gold-300' : 'text-neutral-500 dark:text-neutral-400'}" />
									{item.label}
									{#if item.badge}{@render badge(item.badge)}{/if}
								</a>
							{/each}
						</div>
					{/if}
				{/each}
			</nav>
			<div class="flex items-center justify-between gap-3 border-t border-neutral-200 px-4 py-3 dark:border-white/[0.06]">
				<span class="text-sm text-neutral-600 dark:text-neutral-300">Tampilan</span>
				<DarkModeToggle />
			</div>
		</div>
	</div>
{/if}

<div class="h-16"></div>

<main class="min-h-screen bg-neutral-50 dark:bg-neutral-950 transition-[margin] duration-300 ease-[cubic-bezier(.22,.61,.36,1)] {sidebarCollapsed ? 'lg:ml-[4.5rem]' : 'lg:ml-[17rem]'}">
	{@render children()}
</main>
{/if}
