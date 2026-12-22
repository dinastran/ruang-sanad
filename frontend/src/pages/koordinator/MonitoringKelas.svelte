<script lang="ts">
	import { tick } from "svelte";
	import { inertia, router } from "@inertiajs/svelte";
	import AppLayout from "@layouts/AppLayout.svelte";
	import PertemuanBelumDitutupList from "@components/PertemuanBelumDitutup.svelte";
	import { formatJadwalSemula, formatTanggalJam } from "@lib/utils/jadwal";
	import type {
		Flash,
		GuruRingkas,
		KelasSimple,
		MonitoringKelasData,
		MonitoringKelasFilters,
		MonitoringKelasItem,
		MonitoringKelasDipindah,
		User,
		PertemuanBelumDitutup,
	} from "@lib/types";
	import {
		AlertTriangle,
		ArrowLeft,
		Ban,
		BellRing,
		BookOpen,
		CalendarClock,
		CheckCircle2,
		ChevronDown,
		Clock3,
		Filter,
		History,
		MessageSquarePlus,
		PlayCircle,
		RotateCcw,
		Send,
		UserRoundCheck,
		UsersRound,
		X,
	} from "lucide-svelte";

	type ActionType = "reminder_teacher" | "reminder_students" | "note" | "reschedule" | "substitute" | "cancel";
	type ActionModal = { type: ActionType; item: MonitoringKelasItem };
	type TeacherPerformance = {
		guruID: number | null;
		nama: string;
		dinilai: number;
		terlaksana: number;
		sesuai: number;
		reschedule: number;
		badal: number;
		tidakTerlaksana: number;
		belumFinal: number;
		dibatalkan: number;
		perubahan: number;
		keterlaksanaan: number;
		ketepatan: number;
	};
	type WeeklyAnalysis = {
		index: number;
		label: string;
		total: number;
		sesuai: number;
		reschedule: number;
		badal: number;
		tidakTerlaksana: number;
	};

	interface Props {
		user?: User;
		flash?: Flash;
		error?: string;
		monitoring?: MonitoringKelasData;
		guru?: GuruRingkas[];
		kelas?: KelasSimple[];
		filters?: MonitoringKelasFilters;
		belum_ditutup?: PertemuanBelumDitutup[];
	}

	let { user, flash, error, monitoring, guru = [], kelas = [], filters, belum_ditutup = [] }: Props = $props();

	const emptySummary = {
		total: 0,
		belum_mulai: 0,
		berlangsung: 0,
		selesai: 0,
		dibatalkan: 0,
		perlu_tindakan: 0,
		total_jadwal: 0,
		dinilai: 0,
		terlaksana: 0,
		terlaksana_sesuai_jadwal: 0,
		reschedule: 0,
		badal: 0,
		tidak_terlaksana: 0,
		belum_final: 0,
		jadwal_dibatalkan: 0,
		kelas_berhenti: 0,
		keterlaksanaan_jadwal: 0,
		ketepatan_jadwal: 0,
	};
	const inputClass = "mt-1.5 w-full rounded-xl border border-neutral-300 bg-neutral-50 px-3 py-2.5 text-sm text-neutral-900 dark:border-neutral-700 dark:bg-neutral-800/60 dark:text-white";
	const activityLabel: Record<string, string> = {
		jadwal_dibatalkan: "Jadwal dibatalkan",
		pertemuan_dibatalkan: "Pertemuan dibatalkan, jadwal dibuka lagi",
		absen_susulan: "Absen diisi susulan",
		jadwal_diubah: "Jadwal diubah",
		guru_pengganti_ditetapkan: "Guru pengganti ditetapkan",
		pengingat_dikirim: "Pengingat dikirim",
	};

	const statusLabel: Record<string, string> = {
		belum_mulai: "Belum mulai",
		berlangsung: "Berlangsung",
		selesai: "Selesai",
		dibatalkan: "Dibatalkan",
		terlambat: "Terlambat",
		tidak_terlaksana: "Tidak terlaksana",
		kelas_berhenti: "Kelas berhenti/cuti",
	};
	const attendanceLabel: Record<string, string> = {
		belum_hadir: "Belum hadir",
		hadir: "Hadir",
		terlambat: "Terlambat",
		tidak_berlaku: "Tidak berlaku",
		belum_tersedia: "Belum tersedia",
		belum_lengkap: "Belum lengkap",
		lengkap: "Lengkap",
		izin: "Izin",
		sakit: "Sakit",
		alpa: "Alpa",
		telat: "Terlambat",
	};

	function initialFilters() {
		return {
			startDate: filters?.StartDate ?? "",
			endDate: filters?.EndDate ?? "",
			guruID: filters?.GuruID ? String(filters.GuruID) : "",
			kelasID: filters?.KelasID ? String(filters.KelasID) : "",
			status: filters?.Status ?? "",
		};
	}

	const initial = initialFilters();
	let data = $derived(monitoring ?? { summary: emptySummary, items: [], dipindah: [] });
	type ListEntry = { kind: "sesi"; key: string; sortKey: string; item: MonitoringKelasItem } | { kind: "dipindah"; key: string; sortKey: string; moved: MonitoringKelasDipindah };
	// Penanda "Dipindah" disisipkan pada tanggal & jam asalnya di antara sesi.
	let listEntries = $derived(
		[
			...data.items.map((item): ListEntry => ({ kind: "sesi", key: item.tanpa_jadwal ? `p-${item.pertemuan_id}` : `j-${item.schedule_id}`, sortKey: `${item.tanggal} ${item.jam_mulai}`, item })),
			...(data.dipindah ?? []).map((moved): ListEntry => ({ kind: "dipindah", key: `m-${moved.schedule_id}`, sortKey: `${moved.tanggal_semula} ${moved.jam_semula}`, moved })),
		].sort((a, b) => a.sortKey.localeCompare(b.sortKey)),
	);

	function lihatJadwalBaru(moved: MonitoringKelasDipindah) {
		startDate = moved.tanggal_baru;
		endDate = moved.tanggal_baru;
		runFilter();
	}
	let startDate = $state(initial.startDate);
	let endDate = $state(initial.endDate);
	let guruID = $state(initial.guruID);
	let kelasID = $state(initial.kelasID);
	let status = $state(initial.status);
	let filtering = $state(false);
	let action = $state<ActionModal | null>(null);
	let actionBusy = $state(false);
	let dialogElement = $state<HTMLDivElement>();
	let message = $state("");
	let note = $state("");
	let tanggalBaru = $state("");
	let jamBaru = $state("");
	let alasan = $state("");
	let guruPenggantiID = $state("");
	let reason = $state("");

	let availableGuru = $derived(guru.filter((item) => item.id !== action?.item.guru_utama_id));

	function formatDate(value: string): string {
		if (!value) return "Tanggal belum tersedia";
		const date = new Date(`${value.slice(0, 10)}T00:00:00`);
		if (Number.isNaN(date.getTime())) return value;
		return new Intl.DateTimeFormat("id-ID", { weekday: "short", day: "numeric", month: "short", year: "numeric" }).format(date);
	}

	function formatDateTime(value: string): string {
		if (!value) return "-";
		const date = new Date(value.replace(" ", "T"));
		if (Number.isNaN(date.getTime())) return value;
		return new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" }).format(date);
	}

	function statusClass(value: string): string {
		if (value === "selesai") return "bg-success/10 text-emerald-700 dark:text-emerald-400";
		if (value === "berlangsung") return "bg-info/10 text-blue-700 dark:text-blue-400";
		if (value === "terlambat") return "bg-warning/10 text-amber-700 dark:text-amber-400";
		if (value === "dibatalkan" || value === "tidak_terlaksana") return "bg-error/10 text-red-700 dark:text-red-400";
		return "bg-neutral-200/70 text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300";
	}

	function attendanceClass(value: string): string {
		if (value === "hadir" || value === "lengkap") return "bg-success/10 text-emerald-700 dark:text-emerald-400";
		if (value === "terlambat" || value === "telat" || value === "belum_lengkap") return "bg-warning/10 text-amber-700 dark:text-amber-400";
		if (value === "alpa" || value === "belum_hadir") return "bg-error/10 text-red-700 dark:text-red-400";
		return "bg-neutral-200/70 text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300";
	}

	function teacherName(item: MonitoringKelasItem): string {
		return item.guru_pengganti_nama || item.guru_utama_nama || "Belum ditetapkan";
	}

	function badalTitle(item: MonitoringKelasItem): string {
		const parts = [`Menggantikan ${item.guru_utama_nama || "guru kelas"}`];
		if (item.alasan_badal) parts.push(`Alasan: ${item.alasan_badal}`);
		return parts.join(" · ");
	}

	function displayClassName(item: MonitoringKelasItem): string {
		let name = (item.nama_kelas || "").trim();
		const schedule = (item.jadwal_kelas || "").trim();

		if (schedule && name.includes(schedule)) {
			name = name.replace(schedule, "");
		}

		name = name
			.replace(/[|/·•,&\s-]+$/g, "")
			.replace(/\s{2,}/g, " ")
			.trim();

		return name || item.nama_kelas || "Kelas tanpa nama";
	}

	function scheduleSummary(value: string): string {
		const schedule = (value || "").trim();
		if (!schedule) return "Belum tersedia";
		if (schedule.length <= 58) return schedule;

		const dayPattern = /Senin|Selasa|Rabu|Kamis|Jumat|Sabtu|Ahad/gi;
		const days = schedule.match(dayPattern) ?? [];
		const uniqueDays = new Set(days.map((day) => day.toLowerCase())).size;

		if (uniqueDays > 0) return `${uniqueDays} hari / pekan`;
		return "Jadwal kelas tersedia";
	}


	function formatPercent(value: number): string {
		return new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 }).format(value || 0) + "%";
	}

	function isBadal(item: MonitoringKelasItem): boolean {
		return Boolean(item.guru_pengganti_id);
	}

	// Dipindah lewat Reschedule, atau dilaksanakan di hari lain tanpa reschedule.
	function isBedaHari(item: MonitoringKelasItem): boolean {
		return item.is_reschedule || Boolean(item.terlaksana_tanggal);
	}

	function isSesuaiJadwal(item: MonitoringKelasItem): boolean {
		return item.status === "selesai" && !isBedaHari(item) && !isBadal(item);
	}

	// Guru sempat memulai lalu membatalkan pertemuannya; jadwalnya terbuka lagi.
	// Koordinator perlu melihat alasannya sebelum mengingatkan guru.
	function alasanBatalMulai(item: MonitoringKelasItem): string {
		if (item.status !== "terlambat" && item.status !== "tidak_terlaksana") return "";
		return item.activities.find((entry) => entry.action === "pertemuan_dibatalkan")?.details ?? "";
	}

	// Mengikuti aturan KPI backend (kpi_status): hanya jadwal yang sudah final
	// yang dinilai. Dibatalkan dan belum final ditampilkan, tetapi tidak
	// menurunkan nilai. Badal tetap dinilai pada guru PIC kelas.
	function buildTeacherPerformance(items: MonitoringKelasItem[]): TeacherPerformance[] {
		const grouped = new Map<string, TeacherPerformance>();
		for (const item of items) {
			if (item.kpi_status === "di_luar_kpi") continue;
			const key = item.guru_utama_id ? String(item.guru_utama_id) : `nama:${item.guru_utama_nama || "belum-ditetapkan"}`;
			let row = grouped.get(key);
			if (!row) {
				row = {
					guruID: item.guru_utama_id ?? null,
					nama: item.guru_utama_nama || "Belum ditetapkan",
					dinilai: 0,
					terlaksana: 0,
					sesuai: 0,
					reschedule: 0,
					badal: 0,
					tidakTerlaksana: 0,
					belumFinal: 0,
					dibatalkan: 0,
					perubahan: 0,
					keterlaksanaan: 0,
					ketepatan: 0,
				};
				grouped.set(key, row);
			}
			if (isBedaHari(item) || isBadal(item)) row.perubahan++;
			if (item.kpi_status === "belum_final") row.belumFinal++;
			if (item.kpi_status === "dibatalkan") row.dibatalkan++;
			if (item.kpi_status !== "terlaksana" && item.kpi_status !== "tidak_terlaksana") continue;
			row.dinilai++;
			if (item.kpi_status === "terlaksana") row.terlaksana++;
			else row.tidakTerlaksana++;
			if (isSesuaiJadwal(item)) row.sesuai++;
			if (isBedaHari(item)) row.reschedule++;
			if (isBadal(item)) row.badal++;
		}
		return Array.from(grouped.values())
			.map((row) => ({
				...row,
				keterlaksanaan: row.dinilai > 0 ? (row.terlaksana / row.dinilai) * 100 : 0,
				ketepatan: row.dinilai > 0 ? (row.sesuai / row.dinilai) * 100 : 0,
			}))
			.sort((a, b) => {
				if (a.dinilai === 0 && b.dinilai > 0) return 1;
				if (b.dinilai === 0 && a.dinilai > 0) return -1;
				return a.keterlaksanaan - b.keterlaksanaan || a.ketepatan - b.ketepatan || b.dinilai - a.dinilai || a.nama.localeCompare(b.nama);
			});
	}

	function percentClass(value: number): string {
		if (value >= 90) return "text-emerald-600 dark:text-emerald-400";
		if (value >= 75) return "text-amber-600 dark:text-amber-400";
		return "text-red-600 dark:text-red-400";
	}

	function buildWeeklyAnalysis(items: MonitoringKelasItem[], selectedStart: string): WeeklyAnalysis[] {
		// Sama dengan aturan KPI: hanya jadwal yang sudah final yang dihitung.
		const scheduled = items.filter((item) => (item.kpi_status === "terlaksana" || item.kpi_status === "tidak_terlaksana") && item.tanggal);
		if (scheduled.length === 0) return [];
		const sortedDates = scheduled.map((item) => item.tanggal.slice(0, 10)).sort();
		const baseValue = selectedStart || sortedDates[0];
		const base = new Date(`${baseValue}T00:00:00`);
		if (Number.isNaN(base.getTime())) return [];
		const grouped = new Map<number, WeeklyAnalysis>();

		for (const item of scheduled) {
			const current = new Date(`${item.tanggal.slice(0, 10)}T00:00:00`);
			if (Number.isNaN(current.getTime())) continue;
			const diffDays = Math.max(0, Math.floor((current.getTime() - base.getTime()) / 86_400_000));
			const index = Math.floor(diffDays / 7);
			let row = grouped.get(index);
			if (!row) {
				row = { index, label: `Pekan ${index + 1}`, total: 0, sesuai: 0, reschedule: 0, badal: 0, tidakTerlaksana: 0 };
				grouped.set(index, row);
			}
			row.total++;
			if (isSesuaiJadwal(item)) row.sesuai++;
			if (isBedaHari(item)) row.reschedule++;
			if (isBadal(item)) row.badal++;
			if (item.status === "tidak_terlaksana") row.tidakTerlaksana++;
		}
		return Array.from(grouped.values()).sort((a, b) => a.index - b.index);
	}

	// Dengan filter guru, daftar juga memuat kelas tempat guru itu menjadi badal;
	// baris tabel dibatasi ke guru terpilih agar sama dengan kartu KPI (dinilai pada PIC).
	let teacherPerformance = $derived(
		buildTeacherPerformance(data.items).filter((row) => !filters?.GuruID || row.guruID === filters.GuruID),
	);
	let weeklyAnalysis = $derived(buildWeeklyAnalysis(data.items, startDate));
	let weeklyMax = $derived(Math.max(1, ...weeklyAnalysis.flatMap((week) => [week.sesuai, week.reschedule, week.badal, week.tidakTerlaksana])));
	let missedItems = $derived(data.items.filter((item) => item.status === "tidak_terlaksana"));
	let incompleteAttendanceItems = $derived(data.items.filter((item) => item.status === "selesai" && item.student_attendance !== "lengkap"));
	let lateTodayItems = $derived(data.items.filter((item) => item.status === "terlambat"));
	let repeatedTeacherAlerts = $derived(teacherPerformance.filter((item) => item.perubahan >= 2));

	function filterByStatus(value: string) {
		status = value;
		runFilter();
	}

	function filterByGuru(id: number | null) {
		if (!id) return;
		guruID = String(id);
		runFilter();
	}

	function runFilter(reset = false) {
		if (reset) {
			startDate = "";
			endDate = "";
			guruID = "";
			kelasID = "";
			status = "";
		}
		const params = new URLSearchParams();
		if (!reset && startDate) params.set("start_date", startDate);
		if (!reset && endDate) params.set("end_date", endDate);
		if (!reset && guruID) params.set("guru_id", guruID);
		if (!reset && kelasID) params.set("kelas_id", kelasID);
		if (!reset && status) params.set("status", status);
		const query = params.toString();
		filtering = true;
		router.get(`/app/koordinator-guru/monitoring-kelas${query ? `?${query}` : ""}`, {}, {
			replace: true,
			onFinish: () => (filtering = false),
		});
	}

	async function openAction(type: ActionType, item: MonitoringKelasItem) {
		action = { type, item };
		message = "";
		note = "";
		tanggalBaru = item.tanggal;
		jamBaru = item.jam_mulai;
		alasan = type === "reschedule" ? item.alasan_reschedule : type === "substitute" ? item.alasan_badal : "";
		guruPenggantiID = item.guru_pengganti_id ? String(item.guru_pengganti_id) : "";
		reason = "";
		await tick();
		dialogElement?.focus();
	}

	function closeAction() {
		if (!actionBusy) action = null;
	}

	function actionTitle(type: ActionType): string {
		return {
			reminder_teacher: "Ingatkan Presensi Guru",
			reminder_students: "Ingatkan Absensi Peserta",
			note: "Tambah Catatan Koordinator",
			reschedule: "Jadwalkan Ulang Sesi",
			substitute: "Tetapkan Guru Pengganti",
			cancel: "Batalkan Jadwal Kelas",
		}[type];
	}

	function canSubmit(): boolean {
		if (!action) return false;
		if ((action.type === "reminder_teacher" || action.type === "reminder_students") && !action.item.assigned_user_id) return false;
		if (action.type === "note") return note.trim().length > 0;
		if (action.type === "reschedule") return Boolean(tanggalBaru && jamBaru);
		if (action.type === "substitute") return Boolean(guruPenggantiID);
		if (action.type === "cancel") return reason.trim().length > 0;
		return true;
	}

	function submitAction() {
		if (!action || !canSubmit()) return;
		const base = `/app/koordinator-guru/monitoring-kelas/${action.item.kelas_id}/schedules/${action.item.schedule_id}`;
		let endpoint = "";
		let payload: Record<string, string | number> = {};
		if (action.type === "reminder_teacher" || action.type === "reminder_students") {
			endpoint = "reminder";
			payload = { kind: action.type === "reminder_teacher" ? "presensi_guru" : "absensi_peserta", message };
		} else if (action.type === "note") {
			endpoint = "notes";
			payload = { note: note.trim() };
		} else if (action.type === "reschedule") {
			endpoint = "reschedule";
			payload = { tanggal_baru: tanggalBaru, jam_baru: jamBaru, alasan };
		} else if (action.type === "substitute") {
			endpoint = "substitute";
			payload = { guru_pengganti_id: Number(guruPenggantiID), alasan };
		} else {
			endpoint = "cancel";
			payload = { reason: reason.trim() };
		}

		actionBusy = true;
		router.post(`${base}/${endpoint}`, payload, {
			preserveScroll: true,
			// Keep the modal (and typed input) mounted so a server error can be fixed and resubmitted.
			preserveState: true,
			onSuccess: (page) => {
				const responseFlash = page.props.flash as Flash | undefined;
				if (!responseFlash?.error) action = null;
			},
			onFinish: () => (actionBusy = false),
		});
	}
</script>

<svelte:window onkeydown={(event) => event.key === "Escape" && closeAction()} />

<AppLayout {user} group="koordinator-monitoring">
	<header class="border-b border-neutral-200/80 pt-8 pb-9 dark:border-white/[0.04]">
		<div class="mx-auto max-w-7xl px-4 sm:px-6">
			<a href="/app/koordinator-guru" use:inertia class="mb-4 inline-flex items-center gap-1.5 text-sm text-neutral-500 hover:text-brand-600 dark:hover:text-brand-400">
				<ArrowLeft class="h-4 w-4" /> Dashboard koordinator
			</a>
			<h1 class="text-2xl font-semibold tracking-tight text-neutral-900 sm:text-3xl dark:text-white">Monitoring Kelas</h1>
			<p class="mt-2 max-w-2xl text-neutral-600 dark:text-neutral-400">Pantau kesiapan guru, pelaksanaan sesi, dan kelengkapan absensi dalam satu tampilan operasional.</p>
		</div>
	</header>

	<div class="mx-auto max-w-7xl space-y-6 px-4 py-7 sm:px-6">
		{#if flash?.success}
			<div role="status" class="rounded-xl border border-success/20 bg-success/10 p-4 text-sm font-medium text-emerald-700 dark:text-emerald-400">{flash.success}</div>
		{/if}
		{#if error || flash?.error}
			<div role="alert" class="rounded-xl border border-error/20 bg-error/10 p-4 text-sm font-medium text-red-700 dark:text-red-400">{error || flash?.error}</div>
		{/if}
		<PertemuanBelumDitutupList items={belum_ditutup} showGuru />


		<section aria-labelledby="kpi-title">
			<div class="mb-3 flex flex-wrap items-end justify-between gap-3">
				<div>
					<h2 id="kpi-title" class="text-sm font-semibold text-neutral-900 dark:text-white">KPI pelaksanaan kelas</h2>
					<p class="mt-1 text-xs text-neutral-500">Hanya jadwal resmi yang sudah final (terlaksana atau tidak terlaksana) yang dinilai. Jadwal dibatalkan, kelas berhenti atau cuti, sesi yang belum ditutup, kelas hari ini yang belum dimulai, sesi spontan, dan sesi tambahan tidak menurunkan KPI.</p>
				</div>
				<p class="text-xs text-neutral-500">{data.summary.total_jadwal} jadwal · {data.summary.belum_final} belum final · {data.summary.jadwal_dibatalkan} dibatalkan{data.summary.kelas_berhenti > 0 ? ` · ${data.summary.kelas_berhenti} sesi kelas berhenti/cuti, tidak dinilai` : ""}</p>
			</div>
			<div class="grid grid-cols-2 gap-3 md:grid-cols-4 xl:grid-cols-7">
				<div class="rounded-xl border border-neutral-200/80 bg-white p-4 dark:border-white/[0.06] dark:bg-neutral-925/50"><CalendarClock class="h-4 w-4 text-neutral-500" /><p class="mt-3 text-2xl font-bold text-neutral-900 dark:text-white">{data.summary.dinilai}</p><p class="text-xs text-neutral-500">Jadwal dinilai</p></div>
				<div class="rounded-xl border border-success/20 bg-success/5 p-4"><CheckCircle2 class="h-4 w-4 text-emerald-600 dark:text-emerald-400" /><p class="mt-3 text-2xl font-bold text-emerald-700 dark:text-emerald-300">{data.summary.terlaksana_sesuai_jadwal}</p><p class="text-xs font-medium text-emerald-700 dark:text-emerald-300">Sesuai jadwal</p></div>
				<div class="rounded-xl border border-warning/20 bg-warning/5 p-4"><RotateCcw class="h-4 w-4 text-amber-600 dark:text-amber-400" /><p class="mt-3 text-2xl font-bold text-neutral-900 dark:text-white">{data.summary.reschedule}</p><p class="text-xs text-neutral-500">Reschedule</p></div>
				<div class="rounded-xl border border-info/20 bg-info/5 p-4"><UserRoundCheck class="h-4 w-4 text-blue-600 dark:text-blue-400" /><p class="mt-3 text-2xl font-bold text-neutral-900 dark:text-white">{data.summary.badal}</p><p class="text-xs text-neutral-500">Badal</p></div>
				<div class="rounded-xl border border-error/25 bg-error/5 p-4"><Ban class="h-4 w-4 text-red-600 dark:text-red-400" /><p class="mt-3 text-2xl font-bold text-red-700 dark:text-red-300">{data.summary.tidak_terlaksana}</p><p class="text-xs font-medium text-red-700 dark:text-red-300">Tidak terlaksana</p></div>
				<div class="rounded-xl border border-brand-400/25 bg-brand-400/10 p-4" title="Jadwal terlaksana (termasuk reschedule dan badal) dibagi jadwal dinilai"><CheckCircle2 class="h-4 w-4 text-brand-600 dark:text-brand-400" /><p class="mt-3 text-2xl font-bold text-brand-700 dark:text-brand-300">{data.summary.dinilai ? formatPercent(data.summary.keterlaksanaan_jadwal) : "-"}</p><p class="text-xs font-medium text-brand-700 dark:text-brand-300">Keterlaksanaan</p></div>
				<div class="rounded-xl border border-brand-400/25 bg-brand-400/10 p-4" title="Jadwal terlaksana sesuai jadwal asli tanpa badal dibagi jadwal dinilai"><Clock3 class="h-4 w-4 text-brand-600 dark:text-brand-400" /><p class="mt-3 text-2xl font-bold text-brand-700 dark:text-brand-300">{data.summary.dinilai ? formatPercent(data.summary.ketepatan_jadwal) : "-"}</p><p class="text-xs font-medium text-brand-700 dark:text-brand-300">Ketepatan jadwal</p></div>
			</div>
		</section>

		<section aria-labelledby="attention-title" class="rounded-xl border border-neutral-200/80 bg-white p-5 dark:border-white/[0.06] dark:bg-neutral-925/50">
			<div class="flex flex-wrap items-start justify-between gap-3">
				<div>
					<div class="flex items-center gap-2"><AlertTriangle class="h-4 w-4 text-amber-600 dark:text-amber-400" /><h2 id="attention-title" class="text-sm font-semibold text-neutral-900 dark:text-white">Pusat perhatian koordinator</h2></div>
					<p class="mt-1 text-xs text-neutral-500">Masalah yang perlu dilihat sebelum masuk ke daftar sesi satu per satu.</p>
				</div>
				<span class="rounded-full bg-neutral-100 px-2.5 py-1 text-xs font-semibold text-neutral-600 dark:bg-neutral-800 dark:text-neutral-300">{missedItems.length + incompleteAttendanceItems.length + lateTodayItems.length} isu sesi</span>
			</div>

			{#if missedItems.length === 0 && incompleteAttendanceItems.length === 0 && lateTodayItems.length === 0 && repeatedTeacherAlerts.length === 0}
				<div class="mt-4 rounded-lg border border-success/20 bg-success/5 p-4 text-sm text-emerald-700 dark:text-emerald-300">Tidak ada peringatan utama pada rentang yang dipilih.</div>
			{:else}
				<div class="mt-4 grid gap-3 md:grid-cols-2">
					{#if missedItems.length > 0}
						<button type="button" onclick={() => filterByStatus("tidak_terlaksana")} class="rounded-lg border border-error/20 bg-error/5 p-4 text-left hover:border-error/35">
							<p class="font-semibold text-red-700 dark:text-red-300">{missedItems.length} kelas tidak terlaksana</p>
							<p class="mt-1 text-xs leading-5 text-neutral-600 dark:text-neutral-400">Tanggal jadwal sudah lewat dan belum pernah ada pertemuan. Klik untuk memfilter.</p>
						</button>
					{/if}
					{#if incompleteAttendanceItems.length > 0}
						<div class="rounded-lg border border-error/20 bg-error/5 p-4">
							<p class="font-semibold text-red-700 dark:text-red-300">{incompleteAttendanceItems.length} sesi selesai dengan absensi belum lengkap</p>
							<p class="mt-1 text-xs leading-5 text-neutral-600 dark:text-neutral-400">Periksa sesi selesai di daftar bawah dan kirim pengingat bila diperlukan.</p>
						</div>
					{/if}
					{#if lateTodayItems.length > 0}
						<button type="button" onclick={() => filterByStatus("terlambat")} class="rounded-lg border border-warning/20 bg-warning/5 p-4 text-left hover:border-warning/35">
							<p class="font-semibold text-amber-700 dark:text-amber-300">{lateTodayItems.length} kelas hari ini terlambat mulai</p>
							<p class="mt-1 text-xs leading-5 text-neutral-600 dark:text-neutral-400">Jam jadwal sudah lewat, tetapi hari belum berganti. Klik untuk memfilter.</p>
						</button>
					{/if}
					{#if repeatedTeacherAlerts.length > 0}
						<div class="rounded-lg border border-warning/20 bg-warning/5 p-4">
							<p class="font-semibold text-amber-700 dark:text-amber-300">{repeatedTeacherAlerts.length} guru memiliki perubahan jadwal berulang</p>
							<div class="mt-2 flex flex-wrap gap-2">
								{#each repeatedTeacherAlerts.slice(0, 5) as item}
									<button type="button" disabled={!item.guruID} onclick={() => filterByGuru(item.guruID)} class="rounded-full bg-white/80 px-2.5 py-1 text-xs font-medium text-neutral-700 disabled:cursor-default dark:bg-neutral-900/60 dark:text-neutral-300">{item.nama}: {item.perubahan}x</button>
								{/each}
							</div>
						</div>
					{/if}
				</div>
			{/if}
		</section>

		<section aria-labelledby="summary-title">
			<div class="mb-3 flex items-center justify-between gap-3">
				<h2 id="summary-title" class="text-sm font-semibold text-neutral-900 dark:text-white">Ringkasan operasional</h2>
				<p class="text-xs text-neutral-500">{startDate || "Hari ini"}{#if endDate && endDate !== startDate} sampai {endDate}{/if}</p>
			</div>
			<div class="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
				<div class="rounded-xl border border-neutral-200/80 bg-white p-4 dark:border-white/[0.06] dark:bg-neutral-925/50"><CalendarClock class="h-4 w-4 text-neutral-500" /><p class="mt-3 text-2xl font-bold text-neutral-900 dark:text-white">{data.summary.total}</p><p class="text-xs text-neutral-500">Total sesi</p></div>
				<div class="rounded-xl border border-error/25 bg-error/5 p-4"><AlertTriangle class="h-4 w-4 text-red-600 dark:text-red-400" /><p class="mt-3 text-2xl font-bold text-red-700 dark:text-red-300">{data.summary.perlu_tindakan}</p><p class="text-xs font-medium text-red-700 dark:text-red-300">Perlu tindakan</p></div>
				<div class="rounded-xl border border-neutral-200/80 bg-white p-4 dark:border-white/[0.06] dark:bg-neutral-925/50"><Clock3 class="h-4 w-4 text-neutral-500" /><p class="mt-3 text-2xl font-bold text-neutral-900 dark:text-white">{data.summary.belum_mulai}</p><p class="text-xs text-neutral-500">Belum mulai</p></div>
				<div class="rounded-xl border border-info/20 bg-info/5 p-4"><PlayCircle class="h-4 w-4 text-blue-600 dark:text-blue-400" /><p class="mt-3 text-2xl font-bold text-neutral-900 dark:text-white">{data.summary.berlangsung}</p><p class="text-xs text-neutral-500">Berlangsung</p></div>
				<div class="rounded-xl border border-success/20 bg-success/5 p-4"><CheckCircle2 class="h-4 w-4 text-emerald-600 dark:text-emerald-400" /><p class="mt-3 text-2xl font-bold text-neutral-900 dark:text-white">{data.summary.selesai}</p><p class="text-xs text-neutral-500">Selesai</p></div>
				<div class="rounded-xl border border-neutral-200/80 bg-white p-4 dark:border-white/[0.06] dark:bg-neutral-925/50"><Ban class="h-4 w-4 text-neutral-500" /><p class="mt-3 text-2xl font-bold text-neutral-900 dark:text-white">{data.summary.dibatalkan}</p><p class="text-xs text-neutral-500">Dibatalkan</p></div>
			</div>
		</section>

		<form onsubmit={(event) => { event.preventDefault(); runFilter(); }} class="rounded-xl border border-neutral-200/80 bg-white p-4 dark:border-white/[0.06] dark:bg-neutral-925/50" aria-label="Filter monitoring kelas">
			<div class="mb-4 flex items-center gap-2"><Filter class="h-4 w-4 text-brand-600 dark:text-brand-400" /><h2 class="text-sm font-semibold text-neutral-900 dark:text-white">Filter sesi</h2></div>
			<div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
				<label class="text-xs font-medium text-neutral-600 dark:text-neutral-300">Tanggal mulai<input type="date" bind:value={startDate} class={inputClass} /></label>
				<label class="text-xs font-medium text-neutral-600 dark:text-neutral-300">Tanggal selesai<input type="date" min={startDate || undefined} bind:value={endDate} class={inputClass} /></label>
				<label class="text-xs font-medium text-neutral-600 dark:text-neutral-300">Guru<select bind:value={guruID} class={inputClass}><option value="">Semua guru</option>{#each guru as item (item.id)}<option value={String(item.id)}>{item.nama}</option>{/each}</select></label>
				<label class="text-xs font-medium text-neutral-600 dark:text-neutral-300">Kelas<select bind:value={kelasID} class={inputClass}><option value="">Semua kelas</option>{#each kelas as item (item.id)}<option value={String(item.id)}>{item.nama_kelas}</option>{/each}</select></label>
				<label class="text-xs font-medium text-neutral-600 dark:text-neutral-300">Status<select bind:value={status} class={inputClass}><option value="">Semua status</option><option value="belum_mulai">Belum mulai</option><option value="berlangsung">Berlangsung</option><option value="selesai">Selesai</option><option value="dibatalkan">Dibatalkan</option><option value="terlambat">Terlambat</option><option value="tidak_terlaksana">Tidak terlaksana</option><option value="kelas_berhenti">Kelas berhenti/cuti</option></select></label>
			</div>
			<div class="mt-4 flex flex-wrap justify-end gap-2 border-t border-neutral-200/70 pt-4 dark:border-white/[0.05]">
				<button type="button" onclick={() => runFilter(true)} disabled={filtering} class="rounded-lg px-4 py-2 text-sm font-medium text-neutral-600 hover:bg-neutral-100 disabled:opacity-50 dark:text-neutral-300 dark:hover:bg-neutral-800">Reset</button>
				<button type="submit" disabled={filtering} class="rounded-lg bg-brand-700 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-800 disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400">{filtering ? "Memuat..." : "Terapkan filter"}</button>
			</div>
		</form>


		<section aria-labelledby="analytics-title">
			<div class="mb-3">
				<h2 id="analytics-title" class="text-sm font-semibold text-neutral-900 dark:text-white">Analisis pelaksanaan</h2>
				<p class="mt-1 text-xs text-neutral-500">Frekuensi masalah per pekan dan performa jadwal per guru pada filter aktif.</p>
			</div>
			<div class="grid grid-cols-[minmax(0,1fr)] gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)]">
				<div class="rounded-xl border border-neutral-200/80 bg-white p-5 dark:border-white/[0.06] dark:bg-neutral-925/50">
					<div class="flex items-center justify-between gap-3">
						<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Frekuensi per pekan</h3>
						<span class="text-xs text-neutral-500">{weeklyAnalysis.length} pekan</span>
					</div>
					{#if weeklyAnalysis.length === 0}
						<p class="mt-6 text-sm text-neutral-500">Belum ada jadwal untuk dianalisis.</p>
					{:else}
						<div class="mt-5 space-y-5">
							{#each weeklyAnalysis as week}
								<div>
									<div class="mb-2 flex items-center justify-between gap-3"><p class="text-sm font-semibold text-neutral-800 dark:text-neutral-200">{week.label}</p><span class="text-xs text-neutral-500">{week.total} jadwal dinilai</span></div>
									<div class="space-y-2">
										<div class="grid grid-cols-[112px_minmax(0,1fr)_28px] items-center gap-2 text-xs"><span class="text-neutral-500">Sesuai jadwal</span><div class="h-2 overflow-hidden rounded-full bg-neutral-100 dark:bg-neutral-800"><div class="h-full rounded-full bg-emerald-500" style={"width: " + ((week.sesuai / weeklyMax) * 100) + "%"}></div></div><span class="text-right tabular-nums lining-nums text-neutral-600 dark:text-neutral-300">{week.sesuai}</span></div>
										<div class="grid grid-cols-[112px_minmax(0,1fr)_28px] items-center gap-2 text-xs"><span class="text-neutral-500">Reschedule</span><div class="h-2 overflow-hidden rounded-full bg-neutral-100 dark:bg-neutral-800"><div class="h-full rounded-full bg-amber-500" style={"width: " + ((week.reschedule / weeklyMax) * 100) + "%"}></div></div><span class="text-right tabular-nums lining-nums text-neutral-600 dark:text-neutral-300">{week.reschedule}</span></div>
										<div class="grid grid-cols-[112px_minmax(0,1fr)_28px] items-center gap-2 text-xs"><span class="text-neutral-500">Badal</span><div class="h-2 overflow-hidden rounded-full bg-neutral-100 dark:bg-neutral-800"><div class="h-full rounded-full bg-blue-500" style={"width: " + ((week.badal / weeklyMax) * 100) + "%"}></div></div><span class="text-right tabular-nums lining-nums text-neutral-600 dark:text-neutral-300">{week.badal}</span></div>
										<div class="grid grid-cols-[112px_minmax(0,1fr)_28px] items-center gap-2 text-xs"><span class="text-neutral-500">Tidak terlaksana</span><div class="h-2 overflow-hidden rounded-full bg-neutral-100 dark:bg-neutral-800"><div class="h-full rounded-full bg-red-500" style={"width: " + ((week.tidakTerlaksana / weeklyMax) * 100) + "%"}></div></div><span class="text-right tabular-nums lining-nums text-neutral-600 dark:text-neutral-300">{week.tidakTerlaksana}</span></div>
									</div>
								</div>
							{/each}
						</div>
					{/if}
				</div>

				<div class="min-w-0 overflow-hidden rounded-xl border border-neutral-200/80 bg-white dark:border-white/[0.06] dark:bg-neutral-925/50">
					<div class="border-b border-neutral-200/70 px-5 py-4 dark:border-white/[0.05]">
						<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Performa per guru</h3>
						<p class="mt-1 text-xs text-neutral-500">Diurutkan dari keterlaksanaan terendah. Hanya jadwal yang sudah final yang dinilai; badal dinilai pada guru PIC kelas. Keterlaksanaan = terlaksana (termasuk reschedule/badal) ÷ dinilai. Ketepatan = sesuai jadwal asli ÷ dinilai.</p>
					</div>
					{#if teacherPerformance.length === 0}
						<p class="p-5 text-sm text-neutral-500">Belum ada data guru untuk periode ini.</p>
					{:else}
						<div class="max-h-[420px] overflow-auto">
							<table class="min-w-[860px] w-full text-sm">
								<thead class="sticky top-0 bg-neutral-50 text-xs text-neutral-500 dark:bg-neutral-900"><tr><th class="px-4 py-3 text-left font-semibold">Guru</th><th class="px-3 py-3 text-right font-semibold" title="Jadwal yang sudah final: terlaksana atau tidak terlaksana">Dinilai</th><th class="px-3 py-3 text-right font-semibold">Sesuai</th><th class="px-3 py-3 text-right font-semibold">Reschedule</th><th class="px-3 py-3 text-right font-semibold">Badal</th><th class="px-3 py-3 text-right font-semibold">Tidak terlaksana</th><th class="px-3 py-3 text-right font-semibold" title="Sesi belum ditutup atau kelas hari ini yang belum dimulai. Belum dinilai.">Belum final</th><th class="px-3 py-3 text-right font-semibold" title="Jadwal dibatalkan. Tidak dinilai.">Dibatalkan</th><th class="px-3 py-3 text-right font-semibold">Keterlaksanaan</th><th class="px-4 py-3 text-right font-semibold">Ketepatan</th></tr></thead>
								<tbody class="divide-y divide-neutral-100 dark:divide-white/[0.04]">
									{#each teacherPerformance as item (item.guruID ?? item.nama)}
										<tr class="hover:bg-neutral-50/70 dark:hover:bg-white/[0.02]">
											<td class="px-4 py-3 font-medium text-neutral-800 dark:text-neutral-200">{#if item.guruID}<button type="button" onclick={() => filterByGuru(item.guruID)} class="text-left hover:text-brand-600 dark:hover:text-brand-400">{item.nama}</button>{:else}{item.nama}{/if}</td>
											<td class="px-3 py-3 text-right tabular-nums lining-nums text-neutral-600 dark:text-neutral-300">{item.dinilai}</td>
											<td class="px-3 py-3 text-right tabular-nums lining-nums text-neutral-600 dark:text-neutral-300">{item.sesuai}</td>
											<td class="px-3 py-3 text-right tabular-nums lining-nums text-neutral-600 dark:text-neutral-300">{item.reschedule}</td>
											<td class="px-3 py-3 text-right tabular-nums lining-nums text-neutral-600 dark:text-neutral-300">{item.badal}</td>
											<td class="px-3 py-3 text-right tabular-nums lining-nums {item.tidakTerlaksana > 0 ? 'font-semibold text-red-600 dark:text-red-400' : 'text-neutral-600 dark:text-neutral-300'}">{item.tidakTerlaksana}</td>
											<td class="px-3 py-3 text-right tabular-nums lining-nums {item.belumFinal > 0 ? 'text-amber-600 dark:text-amber-400' : 'text-neutral-400'}">{item.belumFinal}</td>
											<td class="px-3 py-3 text-right tabular-nums lining-nums text-neutral-400">{item.dibatalkan}</td>
											<td class="px-3 py-3 text-right">{#if item.dinilai > 0}<span class="font-semibold {percentClass(item.keterlaksanaan)}">{formatPercent(item.keterlaksanaan)}</span>{:else}<span class="text-neutral-400">-</span>{/if}</td>
											<td class="px-4 py-3 text-right">{#if item.dinilai > 0}<span class="font-semibold {percentClass(item.ketepatan)}">{formatPercent(item.ketepatan)}</span>{:else}<span class="text-neutral-400">-</span>{/if}</td>
										</tr>
									{/each}
								</tbody>
							</table>
						</div>
					{/if}
				</div>
			</div>
		</section>

		<section aria-labelledby="session-list-title" aria-busy={filtering}>
			<div class="mb-3 flex items-center justify-between gap-3">
				<h2 id="session-list-title" class="text-sm font-semibold text-neutral-900 dark:text-white">Daftar sesi</h2>
				<span class="text-xs text-neutral-500">{data.items.length} sesi ditampilkan</span>
			</div>

			{#if filtering}
				<div class="space-y-3" aria-label="Memuat sesi">
					{#each [1, 2, 3] as row}
						<div class="animate-pulse rounded-xl border border-neutral-200/80 bg-white p-5 dark:border-white/[0.06] dark:bg-neutral-925/50"><div class="h-4 w-1/3 rounded bg-neutral-200 dark:bg-neutral-800"></div><div class="mt-3 h-3 w-2/3 rounded bg-neutral-100 dark:bg-neutral-800/70"></div><div class="mt-5 h-9 rounded bg-neutral-100 dark:bg-neutral-800/70"></div></div>
					{/each}
				</div>
			{:else if listEntries.length === 0}
				<div class="rounded-xl border border-dashed border-neutral-300 bg-white p-10 text-center dark:border-neutral-700 dark:bg-neutral-925/40">
					<CalendarClock class="mx-auto h-8 w-8 text-neutral-400" />
					<h3 class="mt-3 font-semibold text-neutral-900 dark:text-white">Tidak ada sesi pada rentang ini</h3>
					<p class="mt-1 text-sm text-neutral-500">Ubah tanggal atau longgarkan filter guru, kelas, dan status.</p>
				</div>
			{:else}
				<div class="space-y-3">
					{#each listEntries as entry (entry.key)}
						{#if entry.kind === "dipindah"}
							{@const moved = entry.moved}
							<article class="rounded-xl border border-dashed border-amber-500/40 bg-amber-500/[0.04] px-4 py-3 sm:px-5" aria-label={`${moved.nama_kelas} dipindah`}>
								<div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
									<div class="min-w-0">
										<div class="flex flex-wrap items-center gap-2">
											<h3 class="min-w-0 break-words text-sm font-semibold text-neutral-900 dark:text-white">{moved.nama_kelas}</h3>
											<span class="inline-flex shrink-0 items-center gap-1 rounded-full bg-amber-500/10 px-2.5 py-1 text-xs font-semibold text-amber-700 dark:text-amber-400"><RotateCcw class="h-3.5 w-3.5" /> Dipindah</span>
											{#if moved.schedule_status === "dibatalkan"}<span class="shrink-0 rounded-full bg-neutral-200/70 px-2.5 py-1 text-xs font-semibold text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300">Jadwal baru dibatalkan</span>{/if}
										</div>
										<p class="mt-1 text-sm text-neutral-600 dark:text-neutral-400">Jadwal {formatTanggalJam(moved.tanggal_semula, moved.jam_semula)} dipindah ke <span class="font-medium text-neutral-800 dark:text-neutral-200">{formatTanggalJam(moved.tanggal_baru, moved.jam_baru)}</span></p>
										<p class="mt-0.5 text-xs text-neutral-500">{moved.guru_utama_nama || "Belum ada guru"}{#if moved.guru_pengganti_nama} · badal {moved.guru_pengganti_nama}{/if}{#if moved.alasan_reschedule} · Alasan: {moved.alasan_reschedule}{/if}</p>
									</div>
									<button type="button" onclick={() => lihatJadwalBaru(moved)} class="inline-flex shrink-0 items-center justify-center gap-1.5 rounded-lg border border-neutral-200 px-3 py-2 text-xs font-medium text-neutral-700 hover:border-brand-400/40 hover:text-brand-700 dark:border-neutral-700 dark:text-neutral-300 dark:hover:text-brand-300"><CalendarClock class="h-3.5 w-3.5" /> Lihat jadwal baru</button>
								</div>
							</article>
						{:else}
						{@const item = entry.item}
						<article class="overflow-hidden rounded-xl border bg-white dark:bg-neutral-925/50 {item.needs_action ? 'border-error/35' : 'border-neutral-200/80 dark:border-white/[0.06]'}">
							<div class="p-4 sm:p-5">
								<div class="grid min-w-0 gap-5 xl:grid-cols-[minmax(0,1.35fr)_minmax(440px,0.9fr)] xl:items-start">
									<div class="min-w-0">
										<div class="flex flex-wrap items-center gap-2">
											<h3 class="min-w-0 max-w-full break-words text-base font-semibold leading-6 text-neutral-900 dark:text-white" title={item.nama_kelas}>{displayClassName(item)}</h3>
											<span class="shrink-0 rounded-full px-2.5 py-1 text-xs font-semibold {statusClass(item.status)}">{statusLabel[item.status] ?? item.status}</span>
											{#if item.is_reschedule}<span class="inline-flex shrink-0 items-center gap-1 rounded-full bg-amber-500/10 px-2.5 py-1 text-xs font-semibold text-amber-700 dark:text-amber-400" title={item.alasan_reschedule ? `Alasan: ${item.alasan_reschedule}` : "Jadwal ini dipindah dari jadwal asalnya"}><RotateCcw class="h-3.5 w-3.5" /> Reschedule{#if item.jadwal_semula} · dari {formatJadwalSemula(item.jadwal_semula)}{/if}</span>{/if}
											{#if item.terlaksana_tanggal}<span class="inline-flex shrink-0 items-center gap-1 rounded-full bg-amber-500/10 px-2.5 py-1 text-xs font-semibold text-amber-700 dark:text-amber-400" title="Guru melaksanakan kelas ini di hari lain tanpa mencatat reschedule"><RotateCcw class="h-3.5 w-3.5" /> Dilaksanakan {formatTanggalJam(item.terlaksana_tanggal)}</span>{/if}
											{#if item.guru_pengganti_id}<span class="inline-flex shrink-0 items-center gap-1 rounded-full bg-secondary-500/10 px-2.5 py-1 text-xs font-semibold text-secondary-700 dark:text-secondary-300" title={badalTitle(item)}><UserRoundCheck class="h-3.5 w-3.5" /> Badal · {item.guru_pengganti_nama}</span>{/if}
											{#if item.is_susulan}<span class="shrink-0 rounded-full bg-amber-500/10 px-2.5 py-1 text-xs font-semibold text-amber-700 dark:text-amber-400" title={item.alasan_susulan ? `Absen diisi setelah tanggal jadwal. Alasan: ${item.alasan_susulan}` : "Absen diisi setelah tanggal jadwal"}>Susulan</span>{/if}
											{#if item.tanpa_jadwal}<span class="shrink-0 rounded-full bg-neutral-200/70 px-2.5 py-1 text-xs font-semibold text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300" title="Guru memulai sesi langsung tanpa jadwal pertemuan yang dibuat sebelumnya">Sesi spontan</span>{/if}
											{#if item.is_tambahan}<span class="shrink-0 rounded-full bg-blue-500/10 px-2.5 py-1 text-xs font-semibold text-blue-700 dark:text-blue-400" title="Sesi tambahan di luar pola jadwal rutin. Tidak masuk perhitungan KPI.">Sesi tambahan</span>{/if}
											{#if item.needs_action}<span class="inline-flex shrink-0 items-center gap-1 rounded-full bg-error/10 px-2.5 py-1 text-xs font-semibold text-red-700 dark:text-red-400"><AlertTriangle class="h-3.5 w-3.5" /> Perlu tindakan</span>{/if}
										</div>

										<div class="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-sm">
											<p class="font-medium text-neutral-700 dark:text-neutral-200">{formatDate(item.tanggal)} · {item.jam_mulai || "Jam belum tersedia"}</p>
											<p class="text-neutral-500">{item.frekuensi || "Frekuensi belum tersedia"}</p>
										</div>
										<p class="mt-1 text-xs text-neutral-500">{item.angkatan || "Angkatan belum tersedia"} · {item.level || "Level belum tersedia"}</p>
									</div>

									<div class="grid min-w-0 grid-cols-2 gap-x-5 gap-y-3 text-xs sm:grid-cols-4 xl:grid-cols-2">
										<div class="min-w-0">
											<p class="text-neutral-500">Guru kelas</p>
											<p class="mt-0.5 truncate font-medium text-neutral-800 dark:text-neutral-200" title={item.guru_utama_nama || "Belum ada guru"}>{item.guru_utama_nama || "Belum ada guru"}</p>
										</div>
										{#if item.guru_pengganti_id}
											<div class="min-w-0">
												<p class="text-neutral-500">Badal</p>
												<p class="mt-0.5 truncate font-medium text-secondary-700 dark:text-secondary-300" title={item.guru_pengganti_nama}>{item.guru_pengganti_nama}</p>
											</div>
										{/if}
										<div>
											<p class="text-neutral-500">Presensi guru</p>
											<span class="mt-0.5 inline-flex rounded-full px-2 py-0.5 font-medium {attendanceClass(item.teacher_attendance)}">{attendanceLabel[item.teacher_attendance] ?? item.teacher_attendance}</span>
										</div>
										<div>
											<p class="text-neutral-500">Absensi peserta</p>
											<span class="mt-0.5 inline-flex rounded-full px-2 py-0.5 font-medium {attendanceClass(item.student_attendance)}">{attendanceLabel[item.student_attendance] ?? item.student_attendance}</span>
										</div>
										<div>
											<p class="text-neutral-500">Peserta tercatat</p>
											<p class="mt-0.5 font-medium text-neutral-800 dark:text-neutral-200">{item.attendance_count} / {item.active_student_count}</p>
										</div>
									</div>
								</div>

								<div class="mt-4 border-t border-neutral-200/70 pt-3 dark:border-white/[0.05]">
									<div class="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
										<div class="flex min-w-0 items-center gap-2">
											<CalendarClock class="h-4 w-4 shrink-0 text-neutral-400" />
											<div class="min-w-0">
												<p class="text-[11px] font-medium uppercase tracking-wide text-neutral-400">Jadwal kelas</p>
												<p class="truncate text-xs font-medium text-neutral-700 dark:text-neutral-300" title={item.jadwal_kelas || "Belum tersedia"}>{scheduleSummary(item.jadwal_kelas)}</p>
											</div>
										</div>
									</div>
									{#if item.jadwal_kelas && item.jadwal_kelas.length > 58}
										<details class="group mt-2">
											<summary class="inline-flex cursor-pointer list-none items-center gap-1 text-xs font-semibold text-brand-600 hover:text-brand-700 dark:text-brand-400 dark:hover:text-brand-300">
												Lihat jadwal lengkap
												<ChevronDown class="h-3.5 w-3.5 transition-transform group-open:rotate-180" />
											</summary>
											<div class="mt-2 rounded-lg bg-neutral-50 p-3 text-xs leading-5 text-neutral-600 dark:bg-neutral-900/60 dark:text-neutral-300">
												{item.jadwal_kelas}
											</div>
										</details>
									{/if}
								</div>

								{#if item.status === "kelas_berhenti"}
									<p class="mt-3 text-xs text-neutral-500">Kelas ini nonaktif atau tidak punya santri aktif pada tanggal jadwal. Guru tidak perlu diingatkan dan sesi ini tidak dinilai.</p>
								{:else if alasanBatalMulai(item)}
									<p class="mt-3 rounded-lg bg-warning/10 px-3 py-2 text-xs leading-5 text-amber-800 dark:text-amber-300">Guru sempat memulai lalu membatalkan pertemuan ini: {alasanBatalMulai(item)}. Bila kelas memang libur, klik Batalkan agar tidak terhitung tidak terlaksana.</p>
								{/if}

								{#if item.tanpa_jadwal}
									<p class="mt-3 text-xs text-neutral-500">Sesi ini dimulai langsung oleh guru tanpa jadwal sesi yang dibuat sebelumnya, sehingga pengingat, catatan koordinator, dan perubahan jadwal tidak tersedia.</p>
								{:else}
								<div class="mt-4 flex flex-wrap gap-2 border-t border-neutral-200/70 pt-4 dark:border-white/[0.05]">
									<button onclick={() => openAction("reminder_teacher", item)} disabled={!item.assigned_user_id || (item.status !== "belum_mulai" && item.status !== "terlambat")} title={!item.assigned_user_id ? "Akun guru belum terhubung" : item.status !== "belum_mulai" && item.status !== "terlambat" ? "Tidak perlu pengingat untuk status ini" : "Kirim pengingat presensi guru"} class="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 px-3 py-2 text-xs font-medium text-neutral-700 hover:border-brand-400/40 hover:text-brand-700 disabled:opacity-40 dark:border-neutral-700 dark:text-neutral-300 dark:hover:text-brand-300"><BellRing class="h-3.5 w-3.5" /> Presensi guru</button>
									<button onclick={() => openAction("reminder_students", item)} disabled={!item.assigned_user_id || item.status === "dibatalkan" || item.status === "kelas_berhenti"} title={!item.assigned_user_id ? "Akun guru belum terhubung" : item.status === "dibatalkan" ? "Jadwal sudah dibatalkan" : item.status === "kelas_berhenti" ? "Tidak ada santri aktif pada jadwal ini" : "Kirim pengingat absensi peserta"} class="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 px-3 py-2 text-xs font-medium text-neutral-700 hover:border-brand-400/40 hover:text-brand-700 disabled:opacity-40 dark:border-neutral-700 dark:text-neutral-300 dark:hover:text-brand-300"><UsersRound class="h-3.5 w-3.5" /> Absensi peserta</button>
									<button onclick={() => openAction("note", item)} class="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 px-3 py-2 text-xs font-medium text-neutral-700 hover:border-brand-400/40 hover:text-brand-700 dark:border-neutral-700 dark:text-neutral-300 dark:hover:text-brand-300"><MessageSquarePlus class="h-3.5 w-3.5" /> Tambah catatan</button>
									{#if item.schedule_status === "dijadwalkan" && !item.pertemuan_id}
										<button onclick={() => openAction("reschedule", item)} class="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 px-3 py-2 text-xs font-medium text-neutral-700 hover:border-brand-400/40 hover:text-brand-700 dark:border-neutral-700 dark:text-neutral-300 dark:hover:text-brand-300"><RotateCcw class="h-3.5 w-3.5" /> Jadwal ulang</button>
										<button onclick={() => openAction("substitute", item)} class="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 px-3 py-2 text-xs font-medium text-neutral-700 hover:border-brand-400/40 hover:text-brand-700 dark:border-neutral-700 dark:text-neutral-300 dark:hover:text-brand-300"><UserRoundCheck class="h-3.5 w-3.5" /> Guru pengganti</button>
										<button onclick={() => openAction("cancel", item)} class="inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-xs font-medium text-red-700 hover:bg-error/10 dark:text-red-400"><Ban class="h-3.5 w-3.5" /> Batalkan</button>
									{/if}
								</div>
								{#if !item.assigned_user_id}<p class="mt-2 text-xs text-amber-700 dark:text-amber-400">Pengingat tidak tersedia karena guru belum memiliki akun yang terhubung.</p>{/if}
								{/if}
							</div>

							<details class="group border-t border-neutral-200/70 dark:border-white/[0.05]">
								<summary class="flex min-h-11 items-center justify-between px-4 py-3 text-sm font-medium text-neutral-700 hover:bg-neutral-50 dark:text-neutral-300 dark:hover:bg-neutral-900/40 sm:px-5">
									Lihat detail sesi
									<ChevronDown class="h-4 w-4 transition-transform group-open:rotate-180" />
								</summary>
								<div class="grid grid-cols-[minmax(0,1fr)] gap-6 border-t border-neutral-200/70 px-4 py-5 dark:border-white/[0.05] sm:px-5 xl:grid-cols-[repeat(2,minmax(0,1fr))]">
									<section aria-label="Waktu pelaksanaan">
										<h4 class="text-xs font-bold uppercase tracking-wide text-neutral-500">Pelaksanaan</h4>
										<dl class="mt-3 grid grid-cols-2 gap-3 text-sm">
											<div><dt class="text-xs text-neutral-500">Mulai aktual</dt><dd class="mt-0.5 text-neutral-800 dark:text-neutral-200">{formatDateTime(item.actual_start_time)}</dd></div>
											<div><dt class="text-xs text-neutral-500">Selesai aktual</dt><dd class="mt-0.5 text-neutral-800 dark:text-neutral-200">{formatDateTime(item.actual_end_time)}</dd></div>
											<div><dt class="text-xs text-neutral-500">Check-in guru</dt><dd class="mt-0.5 text-neutral-800 dark:text-neutral-200">{formatDateTime(item.teacher_checked_in_at)}</dd></div>
											<div><dt class="text-xs text-neutral-500">Mode materi</dt><dd class="mt-0.5 text-neutral-800 dark:text-neutral-200">{item.materi_individual ? "Individual" : "Kelas"}</dd></div>
											<div><dt class="text-xs text-neutral-500">Guru kelas</dt><dd class="mt-0.5 text-neutral-800 dark:text-neutral-200">{item.guru_utama_nama || "Belum ada guru"}</dd></div>
											{#if item.guru_pengganti_id}<div><dt class="text-xs text-neutral-500">Badal</dt><dd class="mt-0.5 text-neutral-800 dark:text-neutral-200">{item.guru_pengganti_nama}</dd></div>{/if}
										</dl>
									</section>
									<section aria-label="Materi dan catatan pertemuan">
										<h4 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wide text-neutral-500"><BookOpen class="h-3.5 w-3.5" /> Materi dan catatan</h4>
										<div class="mt-3 space-y-3 text-sm text-neutral-700 dark:text-neutral-300">
											<div><p class="text-xs text-neutral-500">Materi</p><p class="mt-0.5 whitespace-pre-wrap">{item.materi || "Belum dicatat"}</p></div>
											<div><p class="text-xs text-neutral-500">Catatan jadwal</p><p class="mt-0.5 whitespace-pre-wrap">{item.schedule_note || "Tidak ada"}</p></div>
											<div><p class="text-xs text-neutral-500">Catatan pertemuan</p><p class="mt-0.5 whitespace-pre-wrap">{item.meeting_note || "Tidak ada"}</p></div>
											{#if item.is_reschedule}<div><p class="text-xs text-neutral-500">Perubahan jadwal</p><p class="mt-0.5">Dari {item.jadwal_semula ? formatJadwalSemula(item.jadwal_semula) : "jadwal sebelumnya"}{#if item.alasan_reschedule}: {item.alasan_reschedule}{/if}</p></div>{/if}
											{#if item.status === "dibatalkan"}<div><p class="text-xs text-neutral-500">Alasan pembatalan</p><p class="mt-0.5 whitespace-pre-wrap">{item.alasan_batal || "Tidak dicatat"}</p></div>{/if}
											{#if item.is_susulan}<div><p class="text-xs text-neutral-500">Absen susulan</p><p class="mt-0.5 whitespace-pre-wrap">Diisi setelah tanggal jadwal{#if item.teacher_checked_in_at} ({formatDateTime(item.teacher_checked_in_at)}){/if}{#if item.alasan_susulan}: {item.alasan_susulan}{/if}</p></div>{/if}
											{#if item.guru_pengganti_id}<div><p class="text-xs text-neutral-500">Alasan badal</p><p class="mt-0.5">{item.guru_pengganti_nama} menggantikan {item.guru_utama_nama || "guru kelas"}{#if item.alasan_badal}: {item.alasan_badal}{/if}</p></div>{/if}
										</div>
									</section>

									<section class="min-w-0 xl:col-span-2" aria-label="Absensi peserta">
										<div class="flex items-center justify-between gap-3"><h4 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wide text-neutral-500"><UsersRound class="h-3.5 w-3.5" /> Absensi peserta</h4><span class="text-xs text-neutral-500">{item.attendance_count} dari {item.active_student_count} tercatat</span></div>
										{#if item.attendance.length > 0}
											<div class="mt-3 max-w-full overflow-x-auto overscroll-x-contain rounded-lg border border-neutral-200/80 [-webkit-overflow-scrolling:touch] dark:border-white/[0.06]">
												<table class="w-max min-w-full text-left text-sm">
													<thead class="bg-neutral-50 text-xs text-neutral-500 dark:bg-neutral-900/60"><tr><th scope="col" class="px-3 py-2.5 font-medium">Peserta</th><th scope="col" class="px-3 py-2.5 font-medium">Status</th><th scope="col" class="px-3 py-2.5 font-medium">Batas materi</th><th scope="col" class="px-3 py-2.5 font-medium">Catatan</th></tr></thead>
													<tbody class="divide-y divide-neutral-200/70 dark:divide-white/[0.05]">
														{#each item.attendance as row (row.santri_id)}<tr><td class="min-w-40 px-3 py-2.5"><p class="font-medium text-neutral-800 dark:text-neutral-200">{row.santri_nama}</p><p class="text-xs text-neutral-500">{row.id_mahasantri || "-"}</p></td><td class="whitespace-nowrap px-3 py-2.5"><span class="rounded-full px-2 py-1 text-xs font-medium {attendanceClass(row.attendance_status)}">{attendanceLabel[row.attendance_status] ?? row.attendance_status}</span></td><td class="min-w-40 px-3 py-2.5 text-neutral-600 dark:text-neutral-300">{row.batas_materi || "-"}</td><td class="min-w-48 px-3 py-2.5 text-neutral-600 dark:text-neutral-300">{row.attendance_note || "-"}</td></tr>{/each}
													</tbody>
												</table>
											</div>
										{:else}<p class="mt-3 rounded-lg bg-neutral-100/70 p-3 text-sm text-neutral-500 dark:bg-neutral-800/40">Absensi peserta belum tersedia untuk sesi ini.</p>{/if}
									</section>

									{#if !item.tanpa_jadwal}
									<section aria-label="Catatan koordinator">
										<div class="flex items-center justify-between gap-3"><h4 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wide text-neutral-500"><MessageSquarePlus class="h-3.5 w-3.5" /> Catatan koordinator</h4><button onclick={() => openAction("note", item)} class="text-xs font-semibold text-brand-700 hover:text-brand-600 dark:text-brand-300">Tambah catatan</button></div>
										<div class="mt-3 space-y-3">{#each item.notes as entry (entry.id)}<article class="rounded-xl border border-neutral-200 bg-neutral-50 dark:border-white/[0.07] dark:bg-white/[0.03] px-3 py-2.5"><p class="whitespace-pre-wrap text-sm text-neutral-700 dark:text-neutral-300">{entry.note}</p><p class="mt-1 text-xs text-neutral-500">{entry.author_name || "Koordinator"} / {formatDateTime(entry.created_at)}</p></article>{:else}<p class="rounded-lg bg-neutral-100/70 p-3 text-sm text-neutral-500 dark:bg-neutral-800/40">Belum ada catatan tindak lanjut.</p>{/each}</div>
									</section>

									<section aria-label="Riwayat perubahan">
										<h4 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wide text-neutral-500"><History class="h-3.5 w-3.5" /> Riwayat perubahan</h4>
										<div class="mt-3 space-y-3">{#each item.activities as entry (entry.id)}<article class="border-l border-neutral-300 pl-3 dark:border-neutral-700"><p class="text-sm font-medium text-neutral-800 dark:text-neutral-200">{activityLabel[entry.action] ?? entry.action}</p>{#if entry.details}<p class="mt-0.5 text-sm text-neutral-600 dark:text-neutral-400">{entry.details}</p>{/if}<p class="mt-1 text-xs text-neutral-500">{entry.actor_name || "Sistem"} / {formatDateTime(entry.created_at)}</p></article>{:else}<p class="rounded-lg bg-neutral-100/70 p-3 text-sm text-neutral-500 dark:bg-neutral-800/40">Belum ada perubahan pada jadwal ini.</p>{/each}</div>
									</section>
									{/if}
								</div>
							</details>
						</article>
						{/if}
					{/each}
				</div>
			{/if}
		</section>
	</div>

	{#if action}
		<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
			<button class="absolute inset-0 bg-neutral-950/65" aria-label="Tutup dialog" onclick={closeAction}></button>
			<div bind:this={dialogElement} class="relative max-h-[90dvh] w-full max-w-md overflow-y-auto rounded-2xl border border-neutral-200 bg-white shadow-xl dark:border-white/[0.08] dark:bg-neutral-925" role="dialog" aria-modal="true" aria-labelledby="monitoring-action-title" tabindex="-1">
				<div class="flex items-start justify-between gap-4 border-b border-neutral-200/80 px-5 py-4 dark:border-white/[0.05]">
					<div><h2 id="monitoring-action-title" class="text-lg font-semibold text-neutral-900 dark:text-white">{actionTitle(action.type)}</h2><p class="mt-1 text-sm text-neutral-500">{action.item.nama_kelas} / {formatDate(action.item.tanggal)} / {action.item.jam_mulai}</p></div>
					<button onclick={closeAction} disabled={actionBusy} class="rounded-lg p-1.5 text-neutral-500 hover:bg-neutral-100 disabled:opacity-50 dark:hover:bg-neutral-800" aria-label="Tutup dialog"><X class="h-5 w-5" /></button>
				</div>

				<form onsubmit={(event) => { event.preventDefault(); submitAction(); }} class="space-y-4 p-5">
					{#if action.type === "reminder_teacher" || action.type === "reminder_students"}
						<div class="rounded-lg bg-brand-400/10 p-3 text-sm text-neutral-700 dark:text-neutral-300">Pengingat akan dikirim ke akun {teacherName(action.item)} untuk {action.type === "reminder_teacher" ? "melakukan presensi guru" : "melengkapi absensi peserta"}.</div>
						<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300">Pesan tambahan <span class="font-normal text-neutral-400">(opsional)</span><textarea bind:value={message} rows="3" placeholder="Tambahkan konteks jika diperlukan" class={`${inputClass} resize-none`}></textarea></label>
					{:else if action.type === "note"}
						<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300">Catatan tindak lanjut<textarea bind:value={note} required rows="4" placeholder="Tuliskan temuan atau tindak lanjut yang diperlukan" class={`${inputClass} resize-none`}></textarea></label>
					{:else if action.type === "reschedule"}
						<div class="grid grid-cols-2 gap-3"><label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300">Tanggal baru<input type="date" bind:value={tanggalBaru} required class={inputClass} /></label><label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300">Jam baru<input type="time" bind:value={jamBaru} required class={inputClass} /></label></div>
						<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300">Alasan perubahan <span class="font-normal text-neutral-400">(opsional)</span><textarea bind:value={alasan} rows="3" class={`${inputClass} resize-none`}></textarea></label>
					{:else if action.type === "substitute"}
						<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300">Guru pengganti<select bind:value={guruPenggantiID} required class={inputClass}><option value="">Pilih guru</option>{#each availableGuru as item (item.id)}<option value={String(item.id)}>{item.nama}</option>{/each}</select></label>
						<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300">Alasan penugasan <span class="font-normal text-neutral-400">(opsional)</span><textarea bind:value={alasan} rows="3" class={`${inputClass} resize-none`}></textarea></label>
					{:else}
						<div class="rounded-lg border border-error/20 bg-error/5 p-3 text-sm text-red-700 dark:text-red-300">Jadwal yang dibatalkan tidak dapat dimulai oleh guru. Pastikan alasan sudah dikonfirmasi.</div>
						<label class="block text-sm font-medium text-neutral-700 dark:text-neutral-300">Alasan pembatalan<textarea bind:value={reason} required rows="3" placeholder="Jelaskan alasan pembatalan" class={`${inputClass} resize-none`}></textarea></label>
					{/if}

					<div class="flex justify-end gap-2 border-t border-neutral-200/80 pt-4 dark:border-white/[0.05]">
						<button type="button" onclick={closeAction} disabled={actionBusy} class="rounded-lg px-4 py-2.5 text-sm font-medium text-neutral-600 hover:bg-neutral-100 disabled:opacity-50 dark:text-neutral-300 dark:hover:bg-neutral-800">Batal</button>
						<button type="submit" disabled={actionBusy || !canSubmit()} class="inline-flex items-center gap-2 rounded-lg px-4 py-2.5 text-sm font-semibold text-white disabled:opacity-50 {action.type === 'cancel' ? 'bg-error hover:bg-red-600' : 'bg-brand-700 hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400'}"><Send class="h-4 w-4" /> {actionBusy ? "Memproses..." : action.type === "cancel" ? "Batalkan jadwal" : action.type === "note" ? "Simpan catatan" : action.type.startsWith("reminder") ? "Kirim pengingat" : "Simpan perubahan"}</button>
					</div>
				</form>
			</div>
		</div>
	{/if}
</AppLayout>
