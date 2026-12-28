<script lang="ts">
	import { inertia, router } from "@inertiajs/svelte";
	import { fly } from "svelte/transition";
	import AppLayout from "@layouts/AppLayout.svelte";
	import StatusBadge from "@components/StatusBadge.svelte";
	import SantriStatusModal from "@components/SantriStatusModal.svelte";
	import GenderBadge from "@components/GenderBadge.svelte";
	import type { Flash, User } from "@lib/types";
	import { Toast } from "@lib/notifications/toast";
	import {
		ArrowLeft, Users, BookOpen, UserCheck, MoveRight, Calendar, Clock, GraduationCap, ChevronDown, UserX, Power, Trash2,
		Layers, CalendarClock, History, ArrowUpCircle, Pencil, UserCog, Plus
	} from "lucide-svelte";

	interface KelasResponse {
		id: number;
		kunci_kelas: string;
		angkatan: string;
		tipe: string;
		jenis_kelamin: string;
		level: string;
		frekuensi: string;
		jadwal: string;
		sub_index: number;
		nama_kelas: string;
		guru_id: number | null;
		guru_nama?: string;
		kapasitas: number;
		jumlah_santri: number;
		pertemuan_terakhir: number;
		tanggal_pertemuan_terakhir: string;
		materi_terakhir: string;
		materi_individual: boolean;
		is_aktif: boolean;
		created_at: string;
		link_zoom: string;
		pengingat_pilot: boolean;
		level_label?: string;
		komposisi_level?: { level: string; jumlah: number }[];
	}

	interface SantriResponse {
		id: number;
		id_mahasantri: string;
		nama: string;
		status: string;
		status_alasan: string;
		cuti_mulai: string;
		cuti_selesai: string;
		jenis_kelamin: string;
		level: string;
		kelas_id?: number;
		total_hadir: number;
		total_izin: number;
		total_sakit: number;
		total_alpa: number;
		total_telat: number;
		persen_hadir: number;
	}

	interface Guru {
		id: number;
		nama: string;
		jenis_kelamin: string;
	}

	interface LevelOption {
		id: number;
		kode: string;
		nama: string;
		urutan: number;
	}

	interface JadwalOption {
		id: number;
		nama: string;
	}

	interface JadwalRutin {
		id: number;
		kelas_id: number;
		hari: number;
		jam_mulai: string;
		berlaku_mulai: string;
		is_aktif: boolean;
	}

	interface JadwalRutinDraft {
		hari: number;
		jam_mulai: string;
	}

	interface KelasPerubahan {
		id: number;
		jenis: "level_kelas" | "jadwal_kelas" | "jadwal_rutin" | "level_santri" | "koreksi_pertemuan" | "koreksi_pertemuan_level" | "batal_pertemuan";
		nilai_lama: string;
		nilai_baru: string;
		pertemuan_ke: number;
		alasan: string;
		santri_nama: string;
		kelas_asal_id: number | null;
		kelas_asal_nama: string;
		kelas_tujuan_id: number | null;
		kelas_tujuan_nama: string;
		dibuat_oleh_nama: string;
		created_at: string;
	}

	interface KoreksiPertemuanState {
		anchor_sebelum_sistem: number;
		jumlah_pertemuan: number;
		pertemuan_global_terakhir: number;
		ada_pertemuan_berlangsung: boolean;
	}

	interface KoreksiLevelState {
		level_nama: string;
		terakhir_global: number;
		level_awal: number;
		terakhir_sekarang: number;
		maks_terakhir: number;
		level_sebelum: string;
		offset_sebelum: number;
		pertemuan: { pertemuan_ke: number; tanggal: string; level_nama: string; level_ke: number }[];
		ada_pertemuan_berlangsung: boolean;
	}

	interface SantriStatusLog {
		id: number;
		santri_id: number;
		santri_nama: string;
		status_lama: string;
		status_baru: string;
		alasan: string;
		cuti_mulai: string;
		cuti_selesai: string;
		dibuat_oleh_nama: string;
		created_at: string;
	}

	interface Props {
		user?: User;
		kelas: KelasResponse;
		santri: SantriResponse[];
		gurus: Guru[];
		kelas_lain?: KelasResponse[];
		has_pertemuan?: boolean;
		koreksi_pertemuan?: KoreksiPertemuanState;
		koreksi_level?: KoreksiLevelState | null;
		levels?: LevelOption[];
		jadwals?: JadwalOption[];
		jadwal_rutin?: JadwalRutin[];
		riwayat_perubahan?: KelasPerubahan[];
		riwayat_status?: SantriStatusLog[];
		return_to?: string;
		kandidat_santri?: SantriResponse[];
		flash?: Flash;
		success?: string;
		error?: string;
	}

	let { user, kelas, santri = [], gurus = [], kelas_lain = [], has_pertemuan = false, koreksi_pertemuan, koreksi_level = null, levels = [], jadwals = [], jadwal_rutin = [], riwayat_perubahan = [], riwayat_status = [], return_to = "/app/kelas", kandidat_santri = [], flash, success, error }: Props = $props();

	// Kelas handlers report results via the session flash (props.flash); a failed
	// action still redirects, so Inertia calls onSuccess and we must inspect it.
	let pesanSukses = $derived(flash?.success ?? success);
	let pesanError = $derived(flash?.error ?? error);

	function flashError(p: { props: Record<string, unknown> }): string | undefined {
		return (p.props.flash as Flash | undefined)?.error;
	}

	let selectedGuruId = $state<number | null>(null);
	let isAssignLoading = $state(false);
	let showGuruDropdown = $state(false);
	let pertemuanTerakhir = $state(koreksi_pertemuan?.anchor_sebelum_sistem ?? kelas.pertemuan_terakhir);
	let isPertemuanLoading = $state(false);
	let koreksiModalOpen = $state(false);
	let koreksiAnchor = $state(koreksi_pertemuan?.anchor_sebelum_sistem ?? 0);
	let koreksiAlasan = $state("");
	let isKoreksiLoading = $state(false);
	let koreksiDelta = $derived(Number(koreksiAnchor) - (koreksi_pertemuan?.anchor_sebelum_sistem ?? 0));
	let koreksiGlobalBaru = $derived((koreksi_pertemuan?.pertemuan_global_terakhir ?? 0) + koreksiDelta);
	let koreksiFormValid = $derived(
		!!koreksi_pertemuan &&
		!koreksi_pertemuan.ada_pertemuan_berlangsung &&
		Number.isInteger(Number(koreksiAnchor)) &&
		Number(koreksiAnchor) >= 0 &&
		koreksiDelta !== 0 &&
		koreksiAlasan.trim().length > 0 &&
		koreksiAlasan.trim().length <= 500
	);
	let koreksiAnchorNegatif = $derived(Number(koreksiAnchor) < 0);

	// Koreksi nomor di level saat ini: memindahkan titik mulai level (admin
	// telat mengganti level). Nomor total & tagihan tidak berubah.
	let koreksiLevelOpen = $state(false);
	let levelTerakhir = $state(0);
	let levelAlasan = $state("");
	let isLevelKoreksiLoading = $state(false);
	let levelInputError = $derived.by(() => {
		if (!koreksi_level) return "";
		const v = Number(levelTerakhir);
		if (!Number.isInteger(v)) return "Isi dengan angka bulat.";
		if (v < 0) return "Nomor pertemuan tidak boleh negatif.";
		if (v > koreksi_level.maks_terakhir) {
			return koreksi_level.maks_terakhir === koreksi_level.terakhir_global
				? `Maksimal ke-${koreksi_level.maks_terakhir}, yaitu seluruh pertemuan kelas ini.`
				: `Maksimal ke-${koreksi_level.maks_terakhir}: level sebelumnya harus tetap punya minimal satu pertemuan.`;
		}
		return "";
	});
	let levelPerubahan = $derived.by(() => {
		if (!koreksi_level || levelInputError) return [];
		const k = koreksi_level;
		const awalBaru = k.terakhir_global - Number(levelTerakhir);
		return k.pertemuan
			.map((p) => {
				let nama = p.level_nama;
				let ke = p.level_ke;
				if (p.pertemuan_ke > awalBaru) { nama = k.level_nama; ke = p.pertemuan_ke - awalBaru; }
				else if (p.pertemuan_ke > k.level_awal) { nama = k.level_sebelum; ke = p.pertemuan_ke - k.offset_sebelum; }
				return { ...p, nama_baru: nama, ke_baru: ke };
			})
			.filter((p) => p.nama_baru !== p.level_nama || p.ke_baru !== p.level_ke);
	});
	let levelFormValid = $derived(
		!!koreksi_level &&
		!koreksi_level.ada_pertemuan_berlangsung &&
		!levelInputError &&
		Number(levelTerakhir) !== koreksi_level.terakhir_sekarang &&
		levelAlasan.trim().length > 0 &&
		levelAlasan.trim().length <= 500
	);
	let isMateriIndividualLoading = $state(false);
	let kapasitasBaru = $state(kelas.kapasitas);
	let isKapasitasLoading = $state(false);
	let linkZoomBaru = $state(kelas.link_zoom ?? "");
	let isLinkZoomLoading = $state(false);
	let isPilotLoading = $state(false);
	let linkZoomValid = $derived.by(() => {
		const v = linkZoomBaru.trim();
		if (!v) return true;
		try {
			const u = new URL(v);
			const h = u.hostname.toLowerCase();
			return u.protocol === "https:" && (h === "zoom.us" || h.endsWith(".zoom.us") || h === "meet.google.com");
		} catch {
			return false;
		}
	});

	let pindahModal = $state<{ open: boolean; santriId: number; santriNama: string }>({ open: false, santriId: 0, santriNama: "" });
	let pindahKelasId = $state<number | null>(null);
	let isPindahLoading = $state(false);

	let sortedLevels = $derived([...levels].sort((a, b) => a.urutan - b.urutan));
	let levelKelasNama = $derived(namaLevel(kelas.level));
	// Reguler level I/II classes may mix santri of level I and II (same gender
	// and jadwal); each santri keeps their own level.
	const LEVEL_CAMPUR = ["I", "II"];
	function bisaLevelCampur(tipe: string, levelKelas: string, levelSantri: string): boolean {
		return ["reguler", "regular"].includes(tipe.trim().toLowerCase()) && LEVEL_CAMPUR.includes(levelKelas) && LEVEL_CAMPUR.includes(levelSantri);
	}
	let kelasCampur = $derived((kelas.komposisi_level?.length ?? 0) > 1);

	function namaLevel(kode: string): string {
		return levels.find((l) => l.kode === kode)?.nama || kode;
	}

	// Level setelah level kelas saat ini (sesuai urutan master), untuk default pilihan.
	function levelBerikutnya(): string {
		const idx = sortedLevels.findIndex((l) => l.kode === kelas.level);
		const next = sortedLevels[idx + 1] ?? sortedLevels.find((l) => l.kode !== kelas.level);
		return next?.kode ?? "";
	}

	function withReturnTo(path: string): string {
		return `${path}?return_to=${encodeURIComponent(return_to)}`;
	}

	// --- Ganti level kelas ---
	let levelModalOpen = $state(false);
	let levelBaru = $state("");
	let isLevelLoading = $state(false);

	function openLevelModal() {
		levelBaru = levelBerikutnya();
		levelModalOpen = true;
	}

	function submitGantiLevel() {
		if (!levelBaru || levelBaru === kelas.level) return;
		isLevelLoading = true;
		router.put(withReturnTo(`/app/kelas/${kelas.id}/level`), { level: levelBaru }, {
			preserveScroll: true,
			preserveState: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				levelModalOpen = false;
			},
			onFinish: () => { isLevelLoading = false; },
		});
	}

	// --- Ganti jadwal kelas ---
	// Kelas 2x/pekan atau lebih memilih beberapa entri master; server
	// menggabungkannya (mis. "Senin & Rabu, Jam 05.00") dan menyinkronkan
	// jadwal rutin otomatis. Preview di bawah mengikuti aturan gabungJadwal.
	let jadwalModalOpen = $state(false);
	let jadwalDipilih = $state<string[]>([]);
	let isJadwalLoading = $state(false);

	const urutanHari: Record<string, number> = { senin: 1, selasa: 2, rabu: 3, kamis: 4, jumat: 5, "jum'at": 5, sabtu: 6, ahad: 7, minggu: 7 };

	function urutJadwal(teks: string): number {
		const hari = (teks.toLowerCase().match(/[a-z']+/g) || []).map((kata) => urutanHari[kata]).filter((n) => n !== undefined);
		return hari.length > 0 ? Math.min(...hari) : 8;
	}

	function gabungJadwal(entri: string[]): string {
		const list = [...entri].sort((a, b) => urutJadwal(a) - urutJadwal(b));
		if (list.length <= 1) return list[0] ?? "";
		const bagian = list.map((teks) => {
			const idx = teks.indexOf(",");
			return idx < 0 ? { teks, hari: "", jam: "" } : { teks, hari: teks.slice(0, idx).trim(), jam: teks.slice(idx + 1).trim() };
		});
		const samaJam = bagian.every((b) => b.hari && b.jam && b.jam === bagian[0].jam);
		return samaJam ? `${bagian.map((b) => b.hari).join(" & ")}, ${bagian[0].jam}` : bagian.map((b) => b.teks).join(" & ");
	}

	let jadwalBaru = $derived(gabungJadwal(jadwalDipilih));

	function openJadwalModal() {
		jadwalDipilih = [];
		jadwalModalOpen = true;
	}

	function toggleJadwal(nama: string) {
		jadwalDipilih = jadwalDipilih.includes(nama) ? jadwalDipilih.filter((j) => j !== nama) : [...jadwalDipilih, nama];
	}

	function submitGantiJadwal() {
		if (!jadwalBaru || jadwalBaru === kelas.jadwal) return;
		isJadwalLoading = true;
		router.put(withReturnTo(`/app/kelas/${kelas.id}/jadwal`), { jadwals: jadwalDipilih }, {
			preserveScroll: true,
			preserveState: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				jadwalModalOpen = false;
			},
			onFinish: () => { isJadwalLoading = false; },
		});
	}

	// --- Jadwal rutin otomatis ---
	const hariOptions = [
		{ value: 1, label: "Senin" },
		{ value: 2, label: "Selasa" },
		{ value: 3, label: "Rabu" },
		{ value: 4, label: "Kamis" },
		{ value: 5, label: "Jumat" },
		{ value: 6, label: "Sabtu" },
		{ value: 7, label: "Ahad" },
	];
	let routineModalOpen = $state(false);
	let routineDraft = $state<JadwalRutinDraft[]>([]);
	let isRoutineLoading = $state(false);
	let routineFormValid = $derived(routineDraft.every((slot) => slot.hari >= 1 && slot.hari <= 7 && !!slot.jam_mulai));

	function hariLabel(hari: number): string {
		return hariOptions.find((item) => item.value === hari)?.label || "Hari";
	}

	function openRoutineModal() {
		routineDraft = jadwal_rutin.length > 0
			? jadwal_rutin.map((slot) => ({ hari: slot.hari, jam_mulai: slot.jam_mulai }))
			: [{ hari: 1, jam_mulai: "19:30" }];
		routineModalOpen = true;
	}

	function addRoutineSlot() {
		routineDraft = [...routineDraft, { hari: 1, jam_mulai: "19:30" }];
	}

	function removeRoutineSlot(index: number) {
		routineDraft = routineDraft.filter((_, itemIndex) => itemIndex !== index);
	}

	function submitRoutineSchedule() {
		if (!routineFormValid || isRoutineLoading) return;
		isRoutineLoading = true;
		router.put(withReturnTo(`/app/kelas/${kelas.id}/jadwal-rutin`), { slots: routineDraft }, {
			preserveScroll: true,
			preserveState: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				routineModalOpen = false;
			},
			onFinish: () => { isRoutineLoading = false; },
		});
	}

	// --- Ganti level per santri ---
	let selectedSantri = $state<number[]>([]);
	let levelSantriModal = $state<{ open: boolean; santriIds: number[] }>({ open: false, santriIds: [] });
	let levelSantriTujuan = $state("");
	let levelSantriMode = $state<"kelas" | "baru" | "tetap">("kelas");
	let levelSantriKelasId = $state<number | null>(null);
	let isLevelSantriLoading = $state(false);

	let kelasTujuanLevel = $derived(
		kelas_lain.filter((k) => k.level === levelSantriTujuan && k.jenis_kelamin === kelas.jenis_kelamin)
	);
	let namaSantriTerpilih = $derived(
		levelSantriModal.santriIds.map((id) => santri.find((s) => s.id === id)?.nama).filter(Boolean).join(", ")
	);

	function toggleSantri(id: number) {
		selectedSantri = selectedSantri.includes(id) ? selectedSantri.filter((x) => x !== id) : [...selectedSantri, id];
	}

	function toggleSemuaSantri() {
		selectedSantri = selectedSantri.length === santriRoster.length ? [] : santriRoster.map((s) => s.id);
	}

	function openLevelSantriModal(ids: number[]) {
		levelSantriModal = { open: true, santriIds: ids };
		pilihLevelSantri(levelBerikutnya());
	}

	// Kelas Reguler level I/II: santri bisa naik/turun level I↔II tanpa pindah kelas.
	function bisaTetapDiKelas(kode: string): boolean {
		return bisaLevelCampur(kelas.tipe, kelas.level, kode);
	}

	function pilihLevelSantri(kode: string) {
		levelSantriTujuan = kode;
		levelSantriKelasId = null;
		if (bisaTetapDiKelas(kode)) levelSantriMode = "tetap";
		else levelSantriMode = kelas_lain.some((k) => k.level === kode && k.jenis_kelamin === kelas.jenis_kelamin) ? "kelas" : "baru";
	}

	function submitLevelSantri() {
		const buatBaru = levelSantriMode === "baru";
		const tetap = levelSantriMode === "tetap";
		if (!levelSantriTujuan || (!buatBaru && !tetap && !levelSantriKelasId)) return;
		isLevelSantriLoading = true;
		router.post(withReturnTo(`/app/kelas/${kelas.id}/ganti-level-santri`), {
			santri_ids: levelSantriModal.santriIds,
			kelas_tujuan_id: buatBaru || tetap ? 0 : levelSantriKelasId,
			buat_kelas_baru: buatBaru,
			tetap_di_kelas: tetap,
			level: levelSantriTujuan,
		}, {
			preserveScroll: true,
			preserveState: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				levelSantriModal = { open: false, santriIds: [] };
				selectedSantri = [];
			},
			onFinish: () => { isLevelSantriLoading = false; },
		});
	}

	function labelPerubahan(item: KelasPerubahan): string {
		if (item.jenis === "level_kelas") return "Ganti level kelas";
		if (item.jenis === "jadwal_kelas") return "Ganti jadwal kelas";
		if (item.jenis === "jadwal_rutin") return "Jadwal rutin otomatis";
		if (item.jenis === "koreksi_pertemuan") return "Koreksi nomor total pertemuan";
		if (item.jenis === "koreksi_pertemuan_level") return "Koreksi nomor pertemuan level";
		if (item.jenis === "batal_pertemuan") return "Pertemuan dibatalkan";
		return "Santri naik level";
	}

	let santriAktif = $derived(santri.filter((s) => s.status === "aktif"));
	let santriCuti = $derived(santri.filter((s) => s.status === "cuti"));
	let santriNonaktif = $derived(santri.filter((s) => s.status === "nonaktif"));
	let santriTidakLanjut = $derived(santri.filter((s) => s.status === "tidak_lanjut"));
	// Roster = santri holding a seat (aktif + cuti); nonaktif & tidak lanjut are
	// shown separately because they no longer count toward occupancy.
	let santriRoster = $derived(santri.filter((s) => s.status === "aktif" || s.status === "cuti"));
	let santriKeluar = $derived(santri.filter((s) => s.status === "nonaktif" || s.status === "tidak_lanjut"));

	function formatTanggal(iso: string): string {
		if (!iso) return "";
		const [y, m, d] = iso.split("-").map(Number);
		return new Date(y, m - 1, d).toLocaleDateString("id-ID", { day: "numeric", month: "short", year: "numeric" });
	}

	// --- Ubah status santri (aktif / cuti / nonaktif) ---
	let statusSantri = $state<SantriResponse | null>(null);

	function openStatusModal(s: SantriResponse) {
		statusSantri = s;
	}

	let capacityPercent = $derived(kelas.kapasitas > 0 ? Math.round((kelas.jumlah_santri / kelas.kapasitas) * 100) : 0);

	function capacityColor(pct: number): string {
		if (pct >= 90) return "bg-red-500";
		if (pct >= 75) return "bg-amber-500";
		return "bg-brand-500";
	}

	function handleAssignGuru() {
		if (!selectedGuruId) return;
		isAssignLoading = true;
		router.put(`/app/kelas/${kelas.id}/guru?return_to=${encodeURIComponent(return_to)}`, { guru_id: selectedGuruId }, {
			preserveScroll: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				Toast("Guru berhasil di-assign", "success");
				showGuruDropdown = false;
			},
			onError: () => {
				Toast("Gagal meng-assign guru", "error");
			},
			onFinish: () => {
				isAssignLoading = false;
			},
		});
	}

	function simpanPertemuanTerakhir() {
		if (pertemuanTerakhir < 0) return;
		isPertemuanLoading = true;
		router.put(`/app/kelas/${kelas.id}/pertemuan-terakhir?return_to=${encodeURIComponent(return_to)}`, { pertemuan_terakhir: pertemuanTerakhir }, {
			preserveScroll: true,
			onFinish: () => { isPertemuanLoading = false; },
		});
	}

	function openKoreksiPertemuan() {
		if (!koreksi_pertemuan || koreksi_pertemuan.ada_pertemuan_berlangsung) return;
		koreksiAnchor = koreksi_pertemuan.anchor_sebelum_sistem;
		koreksiAlasan = "";
		koreksiModalOpen = true;
	}

	function openKoreksiLevel() {
		if (!koreksi_level || koreksi_level.ada_pertemuan_berlangsung) return;
		levelTerakhir = koreksi_level.terakhir_sekarang;
		levelAlasan = "";
		koreksiModalOpen = false;
		koreksiLevelOpen = true;
	}

	function submitKoreksiLevel() {
		if (!levelFormValid) return;
		isLevelKoreksiLoading = true;
		router.put(withReturnTo(`/app/kelas/${kelas.id}/koreksi-pertemuan-level`), {
			terakhir_level: Number(levelTerakhir),
			alasan: levelAlasan.trim(),
		}, {
			preserveScroll: true,
			preserveState: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				koreksiLevelOpen = false;
				Toast("Nomor pertemuan level berhasil dikoreksi", "success");
			},
			onError: () => Toast("Gagal mengoreksi nomor pertemuan", "error"),
			onFinish: () => { isLevelKoreksiLoading = false; },
		});
	}

	function submitKoreksiPertemuan() {
		if (!koreksiFormValid) return;
		const value = Number(koreksiAnchor);
		isKoreksiLoading = true;
		router.put(withReturnTo(`/app/kelas/${kelas.id}/koreksi-pertemuan`), {
			pertemuan_terakhir: value,
			alasan: koreksiAlasan.trim(),
		}, {
			preserveScroll: true,
			preserveState: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				pertemuanTerakhir = value;
				koreksiModalOpen = false;
				Toast("Nomor pertemuan berhasil dikoreksi", "success");
			},
			onError: () => Toast("Gagal mengoreksi nomor pertemuan", "error"),
			onFinish: () => { isKoreksiLoading = false; },
		});
	}

	function simpanKapasitas() {
		const value = Number(kapasitasBaru);
		const minimum = Math.max(1, kelas.jumlah_santri);
		if (!Number.isInteger(value) || value < minimum) return;

		isKapasitasLoading = true;
		router.put(withReturnTo(`/app/kelas/${kelas.id}/kapasitas`), { kapasitas: value }, {
			preserveScroll: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				kapasitasBaru = value;
				Toast("Kapasitas kelas berhasil diperbarui", "success");
			},
			onError: () => Toast("Gagal memperbarui kapasitas kelas", "error"),
			onFinish: () => { isKapasitasLoading = false; },
		});
	}

	function simpanLinkZoom() {
		if (!linkZoomValid) return;
		const value = linkZoomBaru.trim();
		isLinkZoomLoading = true;
		router.put(withReturnTo(`/app/kelas/${kelas.id}/link-zoom`), { link_zoom: value }, {
			preserveScroll: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				linkZoomBaru = value;
				Toast(value ? "Link Zoom kelas disimpan" : "Link Zoom kelas dihapus", "success");
			},
			onError: () => Toast("Gagal menyimpan link Zoom", "error"),
			onFinish: () => { isLinkZoomLoading = false; },
		});
	}

	function togglePilot() {
		isPilotLoading = true;
		const next = !kelas.pengingat_pilot;
		router.put(withReturnTo(`/app/kelas/${kelas.id}/pengingat-pilot`), { aktif: next }, {
			preserveScroll: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				Toast(next ? "Kelas ikut pilot pengingat" : "Kelas dikeluarkan dari pilot pengingat", "success");
			},
			onError: () => Toast("Gagal mengubah pilot pengingat", "error"),
			onFinish: () => { isPilotLoading = false; },
		});
	}

	function toggleMateriIndividual() {
		isMateriIndividualLoading = true;
		router.put(`/app/kelas/${kelas.id}/materi-individual?return_to=${encodeURIComponent(return_to)}`, { materi_individual: !kelas.materi_individual }, {
			preserveScroll: true,
			onSuccess: (p) => {
				const err = flashError(p);
				Toast(err ?? "Pengaturan progres materi tersimpan", err ? "error" : "success");
			},
			onError: () => Toast("Gagal mengubah pengaturan progres materi", "error"),
			onFinish: () => { isMateriIndividualLoading = false; },
		});
	}

	// --- Tambah santri tanpa kelas ---
	let tambahSantriOpen = $state(false);
	let tambahSantriId = $state<number | null>(null);
	let isTambahSantriLoading = $state(false);
	let kandidatTerpilih = $derived(kandidat_santri.find((k) => k.id === tambahSantriId));

	function submitTambahSantri() {
		if (!tambahSantriId) return;
		isTambahSantriLoading = true;
		router.post(`/app/kelas/${kelas.id}/santri`, { santri_id: tambahSantriId }, {
			preserveScroll: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				tambahSantriOpen = false;
				tambahSantriId = null;
			},
			onFinish: () => { isTambahSantriLoading = false; },
		});
	}

	let pindahSantri = $derived(santri.find((x) => x.id === pindahModal.santriId));
	let pindahTujuan = $derived(kelas_lain.find((k) => k.id === pindahKelasId));
	let adaKelasPenuh = $derived(kelas_lain.some(kelasPenuh));

	// New closings are offered a Reguler level I/II class only up to this many
	// santri. Admin Kelas may go above it, up to the class's kapasitas.
	const BATAS_PENAWARAN = 10;
	type IsiKelas = { tipe: string; level: string; jumlah_santri: number; kapasitas: number };
	function kelasPenuh(k: IsiKelas): boolean {
		return k.jumlah_santri >= k.kapasitas;
	}
	function lewatBatasPenawaran(k: IsiKelas): boolean {
		return bisaLevelCampur(k.tipe, k.level, k.level) && k.jumlah_santri >= BATAS_PENAWARAN;
	}

	function openPindahModal(s: SantriResponse) {
		pindahModal = { open: true, santriId: s.id, santriNama: s.nama };
		pindahKelasId = null;
	}

	let isStatusLoading = $state(false);

	function toggleAktif() {
		isStatusLoading = true;
		const menjadiAktif = !kelas.is_aktif;
		router.put(`/app/kelas/${kelas.id}/status?from_detail=1&return_to=${encodeURIComponent(return_to)}`, { is_aktif: menjadiAktif }, {
			preserveScroll: true,
			onSuccess: (p) => {
				const err = flashError(p);
				Toast(err ?? (menjadiAktif ? "Kelas diaktifkan" : "Kelas dinonaktifkan"), err ? "error" : "success");
			},
			onError: () => Toast("Gagal mengubah status kelas", "error"),
			onFinish: () => { isStatusLoading = false; },
		});
	}

	function hapusKelas() {
		if (!confirm(`Hapus kelas "${kelas.nama_kelas}"?\nSantri di kelas ini akan dilepas (kelasnya dikosongkan).`)) return;
		router.delete(`/app/kelas/${kelas.id}?return_to=${encodeURIComponent(return_to)}`, {
			onError: () => Toast("Gagal menghapus kelas", "error"),
		});
	}

	function handlePindahkanSantri() {
		if (!pindahKelasId) return;
		isPindahLoading = true;
		router.post("/app/santri/" + pindahModal.santriId + "/pindah", { kelas_tujuan_id: pindahKelasId }, {
			preserveScroll: true,
			onSuccess: (p) => {
				const err = flashError(p);
				if (err) { Toast(err, "error"); return; }
				Toast("Santri berhasil dipindahkan", "success");
				pindahModal = { open: false, santriId: 0, santriNama: "" };
			},
			onError: () => {
				Toast("Gagal memindahkan santri", "error");
			},
			onFinish: () => {
				isPindahLoading = false;
			},
		});
	}

</script>

{#snippet isiSetelahMasuk(k: IsiKelas)}
	{#if kelasPenuh(k)}
		<p class="rounded-xl bg-amber-50 p-3 text-xs leading-5 text-amber-900 dark:bg-amber-500/10 dark:text-amber-200" role="status">
			Kelas penuh ({k.jumlah_santri}/{k.kapasitas}). Naikkan dulu kapasitasnya di Detail Kelas bila guru menyanggupi.
		</p>
	{:else if lewatBatasPenawaran(k)}
		<p class="rounded-xl bg-amber-50 p-3 text-xs leading-5 text-amber-900 dark:bg-amber-500/10 dark:text-amber-200" role="status">
			Kelas akan berisi <strong class="tabular-nums">{k.jumlah_santri + 1}</strong> dari {k.kapasitas} santri, di atas batas {BATAS_PENAWARAN} untuk closingan baru. Pastikan guru sudah menyanggupi.
		</p>
	{:else}
		<p class="text-xs text-neutral-600 dark:text-neutral-400" role="status">Kelas akan berisi <span class="tabular-nums">{k.jumlah_santri + 1}</span> dari {k.kapasitas} santri.</p>
	{/if}
{/snippet}

<AppLayout {user} group="dashboard">
	<div class="pt-8 pb-10 border-b border-neutral-200/80 dark:border-white/[0.04]">
		<div class="max-w-6xl mx-auto px-4 sm:px-6">
			<div class="flex items-center gap-2 text-sm text-neutral-500 dark:text-neutral-400 mb-4">
				<a href="/app" use:inertia class="hover:text-brand-600 dark:hover:text-brand-400 transition-colors">Dashboard</a>
				<svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
					<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7" />
				</svg>
				<a href={return_to} use:inertia class="hover:text-brand-600 dark:hover:text-brand-400 transition-colors">Kelas</a>
				<svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
					<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7" />
				</svg>
				<span class="text-neutral-700 dark:text-neutral-300">{kelas.nama_kelas}</span>
			</div>

			<a href={return_to} use:inertia class="inline-flex items-center gap-1.5 text-sm text-neutral-500 hover:text-brand-600 dark:hover:text-brand-400 transition-colors mb-4">
				<ArrowLeft class="w-4 h-4" />
				Kembali ke daftar kelas
			</a>

			<div class="flex items-start justify-between gap-4 flex-wrap">
				<div class="flex items-center gap-4 min-w-0">
					<div class="w-14 h-14 rounded-2xl bg-brand-400/15 flex items-center justify-center shrink-0">
						<BookOpen class="w-7 h-7 text-brand-600 dark:text-brand-400" />
					</div>
					<div class="min-w-0">
						<div class="flex items-center gap-2.5 flex-wrap mb-1">
							<h1 class="text-2xl sm:text-3xl font-semibold text-neutral-900 dark:text-white tracking-tight break-words">{kelas.nama_kelas}</h1>
							<GenderBadge gender={kelas.jenis_kelamin} />
							{#if kelas.is_aktif}
								<span class="px-2 py-0.5 rounded-md bg-green-500/10 text-green-700 dark:text-green-400 text-xs font-semibold">Aktif</span>
							{:else}
								<span class="px-2 py-0.5 rounded-md bg-neutral-200 dark:bg-neutral-800 text-neutral-500 dark:text-neutral-400 text-xs font-semibold">Nonaktif</span>
							{/if}
						</div>
						<p class="text-neutral-600 dark:text-neutral-400">
						Angkatan Kelas {kelas.angkatan} · {kelas.tipe}{kelas.sub_index > 0 ? ` · Sub ${kelas.sub_index}` : ""} · {levelKelasNama} · {kelas.frekuensi}
						</p>
					</div>
				</div>

				<div class="flex items-center gap-2 shrink-0">
					<button
						onclick={toggleAktif}
						disabled={isStatusLoading}
						class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-sm font-semibold transition-colors disabled:opacity-50 {kelas.is_aktif ? 'bg-neutral-100 dark:bg-neutral-800 text-neutral-700 dark:text-neutral-300 hover:bg-neutral-200 dark:hover:bg-neutral-700' : 'bg-green-600 hover:bg-green-700 text-white'}"
					>
						<Power class="w-4 h-4" />
						{kelas.is_aktif ? "Nonaktifkan" : "Aktifkan"}
					</button>
					<button
						onclick={hapusKelas}
						aria-label="Hapus kelas"
						class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-sm font-semibold bg-red-500/10 text-red-600 dark:text-red-400 hover:bg-red-500/20 transition-colors"
					>
						<Trash2 class="w-4 h-4" />
						<span class="hidden sm:inline">Hapus</span>
					</button>
				</div>
			</div>
		</div>
	</div>

	<div class="relative max-w-6xl mx-auto px-4 sm:px-6 py-8 space-y-6">
		{#if pesanSukses}
			<div class="bg-green-500/10 border border-green-500/20 text-green-700 dark:text-green-400 rounded-2xl p-4 flex items-center gap-3" in:fly={{ y: 20, duration: 300 }}>
				<p class="text-sm font-medium">{pesanSukses}</p>
			</div>
		{/if}

		{#if pesanError}
			<div class="bg-red-500/10 border border-red-500/20 text-red-600 dark:text-red-400 rounded-2xl p-4 flex items-center gap-3" in:fly={{ y: 20, duration: 300 }}>
				<p class="text-sm font-medium">{pesanError}</p>
			</div>
		{/if}

		<div class="grid lg:grid-cols-3 gap-6" in:fly={{ y: 20, duration: 600 }}>
			<div class="lg:col-span-2 rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-6">
				<div class="grid grid-cols-2 gap-6">
					<div>
						<div class="flex items-center gap-2">
							<span class="text-xs font-medium text-neutral-500 dark:text-neutral-400 uppercase tracking-wider">Level</span>
							<button onclick={openLevelModal} class="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-xs font-semibold text-brand-600 hover:bg-brand-400/10 dark:text-brand-400">
								<Pencil class="w-3 h-3" /> Ganti referensi
							</button>
						</div>
						<p class="text-lg font-semibold text-neutral-900 dark:text-white mt-1">{levelKelasNama}</p>
						{#if kelasCampur}
							<p class="mt-1 text-xs font-medium text-brand-700 dark:text-brand-300">Kelas campur · {kelas.level_label}</p>
						{/if}
					</div>
					<div>
						<span class="text-xs font-medium text-neutral-500 dark:text-neutral-400 uppercase tracking-wider">Frekuensi</span>
						<p class="text-lg font-semibold text-neutral-900 dark:text-white mt-1">{kelas.frekuensi}</p>
					</div>
					<div>
						<div class="flex items-center gap-2">
							<span class="text-xs font-medium text-neutral-500 dark:text-neutral-400 uppercase tracking-wider">Jadwal referensi</span>
							<button onclick={openJadwalModal} class="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-xs font-semibold text-brand-600 hover:bg-brand-400/10 dark:text-brand-400">
								<Pencil class="w-3 h-3" /> Ganti
							</button>
						</div>
						<p class="text-lg font-semibold text-neutral-900 dark:text-white mt-1">{kelas.jadwal}</p>
					</div>
					<div>
						<span class="text-xs font-medium text-neutral-500 dark:text-neutral-400 uppercase tracking-wider">Jenis Kelamin</span>
						<p class="mt-1"><GenderBadge gender={kelas.jenis_kelamin} /></p>
					</div>
				</div>

				<div class="mt-6 rounded-xl border border-brand-400/20 bg-brand-400/5 p-4">
					<div class="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
						<div>
							<div class="flex items-center gap-2">
								<CalendarClock class="h-4 w-4 text-brand-600 dark:text-brand-400" />
								<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Jadwal rutin otomatis</h3>
							</div>
							<p class="mt-1 max-w-2xl text-xs leading-5 text-neutral-600 dark:text-neutral-400">Slot di bawah menjadi sumber jadwal mingguan otomatis untuk Guru dan Monitoring Koordinator. Satu kelas boleh memiliki beberapa jadwal dalam satu pekan.</p>
						</div>
						<button onclick={openRoutineModal} class="shrink-0 rounded-xl bg-brand-700 px-3.5 py-2 text-sm font-semibold text-white hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400">
							{jadwal_rutin.length > 0 ? "Atur jadwal rutin" : "Aktifkan jadwal rutin"}
						</button>
					</div>
					{#if jadwal_rutin.length > 0}
						<div class="mt-4 flex flex-wrap gap-2">
							{#each jadwal_rutin as slot (slot.id)}
								<span class="inline-flex items-center gap-1.5 rounded-full border border-brand-400/20 bg-white px-3 py-1.5 text-xs font-semibold text-neutral-700 dark:bg-neutral-900/60 dark:text-neutral-200">
									<Calendar class="h-3.5 w-3.5 text-brand-500" /> {hariLabel(slot.hari)} <Clock class="ml-1 h-3.5 w-3.5 text-brand-500" /> {slot.jam_mulai}
								</span>
							{/each}
						</div>
						<p class="mt-3 text-xs text-neutral-500">Occurrence dibuat otomatis dan idempotent. Reschedule, badal, dan pembatalan tetap dilakukan pada pertemuan tertentu tanpa mengubah pola rutin lainnya.</p>
					{:else}
						<div class="mt-4 rounded-lg border border-amber-500/20 bg-amber-500/5 p-3 text-xs leading-5 text-amber-700 dark:text-amber-400">Belum aktif. Monitoring kelas masih bergantung pada jadwal manual atau pertemuan tambahan sampai slot rutin diatur.</div>
					{/if}
				</div>

				<div class="mt-6 pt-6 border-t border-neutral-200/80 dark:border-white/[0.04]">
					<div class="rounded-xl border border-brand-400/20 bg-brand-400/5 p-4">
						<div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
							<div>
								<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Progres materi per mahasantri</h3>
								<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400">Gunakan untuk kelas seperti Talaqqi ketika batas materi setiap mahasantri berbeda. Otomatis aktif untuk kelas level I (Pra Tahsin) dan II (Tahsinul Qiraah).</p>
							</div>
							<button onclick={toggleMateriIndividual} disabled={isMateriIndividualLoading} class="inline-flex items-center justify-center rounded-xl px-3.5 py-2 text-sm font-semibold transition-colors disabled:cursor-wait disabled:opacity-50 {kelas.materi_individual ? 'bg-brand-700 text-white hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400' : 'bg-neutral-100 text-neutral-700 hover:bg-neutral-200 dark:bg-neutral-800 dark:text-neutral-300 dark:hover:bg-neutral-700'}">
								{kelas.materi_individual ? "Aktif" : "Nonaktif"}
							</button>
						</div>
					</div>
				</div>

				{#if koreksi_level}
					<div class="mt-6 pt-6 border-t border-neutral-200/80 dark:border-white/[0.04]">
						<div class="rounded-xl border border-neutral-200/80 bg-white p-4 dark:border-white/[0.06] dark:bg-neutral-900/40">
							<div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
								<div>
									<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Nomor pertemuan di level {koreksi_level.level_nama}</h3>
									<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400">
										Pertemuan terakhir tercatat <span class="font-mono font-semibold text-neutral-900 dark:text-white">{koreksi_level.level_nama} ke-{koreksi_level.terakhir_sekarang}</span>.
										Bila level terlambat diganti sehingga nomornya mulai dari 1 lagi, koreksi di sini. Nomor total dan tagihan tidak berubah.
									</p>
								</div>
								<button onclick={openKoreksiLevel} disabled={koreksi_level.ada_pertemuan_berlangsung} class="shrink-0 rounded-xl bg-brand-700 px-3.5 py-2 text-sm font-semibold text-white hover:bg-brand-800 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400">Koreksi nomor level</button>
							</div>
							{#if koreksi_level.ada_pertemuan_berlangsung}
								<p class="mt-3 text-xs text-amber-700 dark:text-amber-400">Koreksi sementara diblokir karena ada pertemuan yang sedang berlangsung.</p>
							{/if}
						</div>
					</div>
				{/if}

				<div class="mt-6 pt-6 border-t border-neutral-200/80 dark:border-white/[0.04]">
					<div class="rounded-xl border border-brand-400/20 bg-brand-400/5 p-4">
						<div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
							<div>
								<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Pertemuan terakhir sebelum sistem</h3>
								<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400">Isi nomor pertemuan riil kelas lama. Pertemuan berikutnya akan menjadi {pertemuanTerakhir + 1}, dan periode tagihan tetap mengikuti nomor riil.</p>
							</div>
							<div class="flex items-center gap-2">
								<input type="number" min="0" bind:value={pertemuanTerakhir} disabled={has_pertemuan} aria-label="Pertemuan terakhir sebelum sistem" class="w-24 rounded-xl border border-neutral-300 bg-white px-3 py-2 text-sm tabular-nums lining-nums text-neutral-900 outline-none focus:border-gold-500 disabled:cursor-not-allowed disabled:opacity-50 dark:border-neutral-700 dark:bg-neutral-800 dark:text-white" />
								{#if has_pertemuan}
									<button onclick={openKoreksiPertemuan} disabled={!koreksi_pertemuan || koreksi_pertemuan.ada_pertemuan_berlangsung} class="rounded-xl border border-amber-500/30 bg-amber-500/10 px-3.5 py-2 text-sm font-semibold text-amber-700 hover:bg-amber-500/15 disabled:cursor-not-allowed disabled:opacity-50 dark:text-amber-400">Koreksi nomor total</button>
								{:else}
									<button onclick={simpanPertemuanTerakhir} disabled={isPertemuanLoading || pertemuanTerakhir < 0} class="rounded-xl bg-brand-700 px-3.5 py-2 text-sm font-semibold text-white hover:bg-brand-800 disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400">Simpan</button>
								{/if}
							</div>
						</div>
						{#if has_pertemuan && koreksi_pertemuan?.ada_pertemuan_berlangsung}
							<p class="mt-3 text-xs text-amber-700 dark:text-amber-400">Koreksi sementara diblokir karena ada pertemuan yang sedang berlangsung.</p>
						{:else if has_pertemuan}
							<p class="mt-3 text-xs text-amber-700 dark:text-amber-400">Anchor awal terkunci. Koreksi nomor total menggeser seluruh nomor pertemuan kelas beserta periode tagihan.{#if koreksi_level} Untuk nomor di level {koreksi_level.level_nama}, gunakan Koreksi nomor level di atas.{/if}</p>
						{:else}
							<p class="mt-3 text-xs text-amber-700 dark:text-amber-400">Pengaturan ini akan terkunci setelah pertemuan pertama dicatat di aplikasi.</p>
						{/if}
					</div>
				</div>

				<div class="mt-6 pt-6 border-t border-neutral-200/80 dark:border-white/[0.04]">
					<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Pertemuan Terakhir</h3>
					{#if kelas.tanggal_pertemuan_terakhir}
						<div class="mt-3 grid gap-3 sm:grid-cols-2">
							<div class="rounded-xl bg-neutral-50 p-3 dark:bg-neutral-900/50">
								<p class="text-xs font-medium uppercase tracking-wider text-neutral-500">Pertemuan</p>
								<p class="mt-1 text-sm font-semibold text-neutral-900 dark:text-white">Ke-{kelas.pertemuan_terakhir} · {kelas.tanggal_pertemuan_terakhir}</p>
								<p class="mt-0.5 text-xs text-neutral-500">Nomor dihitung sejak awal level {levelKelasNama}</p>
							</div>
							<div class="rounded-xl bg-neutral-50 p-3 dark:bg-neutral-900/50">
								<p class="text-xs font-medium uppercase tracking-wider text-neutral-500">Materi</p>
								<p class="mt-1 text-sm font-semibold text-neutral-900 dark:text-white">{kelas.materi_terakhir || "Belum diisi"}</p>
							</div>
						</div>
					{:else}
						<p class="mt-2 text-sm text-neutral-500 dark:text-neutral-400">Belum ada pertemuan selesai yang tercatat di aplikasi.</p>
					{/if}
				</div>

				<div class="mt-6 pt-6 border-t border-neutral-200/80 dark:border-white/[0.04]">
					<div class="flex items-center justify-between mb-2">
						<span class="text-sm font-medium text-neutral-700 dark:text-neutral-300">Kapasitas</span>
						<span class="text-sm tabular-nums lining-nums text-neutral-700 dark:text-neutral-300">
							{kelas.jumlah_santri} / {kelas.kapasitas}
							<span class="text-neutral-500 ml-1">({capacityPercent}%)</span>
						</span>
					</div>
					<div class="h-2 rounded-full bg-neutral-200/80 dark:bg-neutral-800 overflow-hidden">
						<div
							class="h-full rounded-full transition-all duration-500 {capacityColor(capacityPercent)}"
							style="width: {Math.min(capacityPercent, 100)}%"
						></div>
					</div>
					<div class="mt-3 flex flex-col gap-2 sm:flex-row sm:items-end">
						<label class="flex-1 text-xs font-medium text-neutral-600 dark:text-neutral-400">
							Kapasitas maksimal
							<input
								type="number"
								min={Math.max(1, kelas.jumlah_santri)}
								step="1"
								bind:value={kapasitasBaru}
								aria-label="Kapasitas maksimal kelas"
								class="mt-1.5 w-full rounded-xl border border-neutral-300 bg-white px-3 py-2 text-sm tabular-nums lining-nums text-neutral-900 outline-none focus:border-gold-500 dark:border-neutral-700 dark:bg-neutral-800 dark:text-white"
							/>
						</label>
						<button
							onclick={simpanKapasitas}
							disabled={isKapasitasLoading || !Number.isInteger(Number(kapasitasBaru)) || Number(kapasitasBaru) < Math.max(1, kelas.jumlah_santri) || Number(kapasitasBaru) === kelas.kapasitas}
							class="rounded-xl bg-brand-700 px-3.5 py-2 text-sm font-semibold text-white hover:bg-brand-800 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400"
						>
							{isKapasitasLoading ? "Menyimpan..." : "Simpan kapasitas"}
						</button>
					</div>
					<p class="mt-2 text-xs leading-5 text-neutral-500 dark:text-neutral-400">
						Kelas baru tetap default 15 peserta. Kapasitas kelas ini dapat diubah, tetapi tidak boleh lebih kecil dari {kelas.jumlah_santri} santri aktif/cuti yang sedang memakai kursi.
					</p>
				</div>

				<div class="mt-6 pt-6 border-t border-neutral-200/80 dark:border-white/[0.04]">
					<div class="flex items-center justify-between gap-3">
						<span class="text-sm font-medium text-neutral-700 dark:text-neutral-300">Link Zoom &amp; pengingat</span>
						{#if !kelas.link_zoom}<span class="rounded-full bg-warning/15 px-2 py-0.5 text-[11px] font-semibold text-warning">Link belum diisi</span>{/if}
					</div>
					<div class="mt-3 flex flex-col gap-2 sm:flex-row sm:items-end">
						<label class="flex-1 text-xs font-medium text-neutral-600 dark:text-neutral-400">
							Link Zoom kelas
							<input
								type="url"
								inputmode="url"
								placeholder="https://us02web.zoom.us/j/..."
								bind:value={linkZoomBaru}
								aria-invalid={!linkZoomValid}
								aria-describedby="link-zoom-bantuan"
								class="mt-1.5 w-full rounded-xl border bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-brand-400 dark:bg-neutral-800 dark:text-white {linkZoomValid ? 'border-neutral-300 dark:border-neutral-700' : 'border-error'}"
							/>
						</label>
						<button
							onclick={simpanLinkZoom}
							disabled={isLinkZoomLoading || !linkZoomValid || linkZoomBaru.trim() === (kelas.link_zoom ?? "")}
							class="rounded-xl bg-brand-600 px-3.5 py-2 text-sm font-semibold text-white hover:bg-brand-700 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-brand-500 dark:hover:bg-brand-400"
						>
							{isLinkZoomLoading ? "Menyimpan..." : "Simpan link"}
						</button>
					</div>
					<p id="link-zoom-bantuan" class="mt-2 text-xs leading-5 {linkZoomValid ? 'text-neutral-500 dark:text-neutral-400' : 'text-error'}">
						{#if linkZoomValid}Dikirim otomatis di pengingat WhatsApp ke setiap santri sebelum kelas. Bila kosong, pengingat tetap terkirim dengan tulisan "(link ada di grup kelas)".{:else}Gunakan link https dari zoom.us atau meet.google.com.{/if}
					</p>
					<label class="mt-3 inline-flex min-h-11 cursor-pointer items-center gap-3 text-sm text-neutral-800 dark:text-neutral-200">
						<input type="checkbox" class="h-4 w-4 accent-brand-600" checked={kelas.pengingat_pilot} disabled={isPilotLoading} onchange={togglePilot} />
						Ikut pilot pengingat otomatis
					</label>
					<p class="text-xs leading-5 text-neutral-500 dark:text-neutral-400">Saat pengingat masih mode pilot, hanya kelas yang dicentang yang menerima pengingat.</p>
				</div>
			</div>

			<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-6">
				<div class="flex items-center gap-3 mb-4">
					<div class="w-10 h-10 rounded-xl bg-brand-400/10 flex items-center justify-center">
						<GraduationCap class="w-5 h-5 text-brand-600 dark:text-brand-400" />
					</div>
					<div>
						<h3 class="text-sm font-semibold text-neutral-900 dark:text-white">Guru</h3>
						<p class="text-xs text-neutral-500 dark:text-neutral-400">Pengajar kelas ini</p>
					</div>
				</div>

				{#if kelas.guru_nama}
					<div class="flex items-center gap-3 p-3 rounded-xl bg-brand-400/5 border border-brand-400/15 mb-4">
						<div class="w-9 h-9 rounded-full bg-brand-700 dark:bg-gold-500 dark:text-neutral-950 flex items-center justify-center text-white font-bold text-sm shrink-0">
							{kelas.guru_nama.charAt(0).toUpperCase()}
						</div>
						<div class="min-w-0">
							<p class="text-sm font-semibold text-neutral-900 dark:text-white truncate">{kelas.guru_nama}</p>
							<p class="text-xs text-neutral-500">Guru</p>
						</div>
					</div>
				{:else}
					<div class="flex items-center gap-3 p-3 rounded-xl bg-amber-500/5 border border-amber-500/15 mb-4">
						<div class="w-9 h-9 rounded-full bg-amber-500/20 flex items-center justify-center text-amber-600 dark:text-amber-400 font-bold text-sm shrink-0">
							?
						</div>
						<p class="text-sm text-amber-700 dark:text-amber-400 font-medium">Belum ada guru</p>
					</div>
				{/if}

				<div class="relative">
					<button
						onclick={() => (showGuruDropdown = !showGuruDropdown)}
						class="w-full flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-brand-700 hover:bg-brand-800 text-white font-semibold transition-all dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 shadow-lg shadow-brand-600/25 text-sm"
					>
						<UserCheck class="w-4 h-4" />
						Assign Guru
						<ChevronDown class="w-4 h-4" />
					</button>

					{#if showGuruDropdown}
						<div class="absolute top-full left-0 right-0 mt-2 bg-white dark:bg-neutral-925 rounded-xl shadow-xl border border-neutral-200/80 dark:border-white/[0.06] overflow-hidden z-10 ring-1 ring-black/10 dark:ring-white/10">
							<div class="max-h-48 overflow-y-auto p-2 space-y-1">
								{#each gurus as guru}
									<button
										onclick={() => { selectedGuruId = guru.id; showGuruDropdown = false; handleAssignGuru(); }}
										class="w-full flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm text-left hover:bg-brand-400/10 transition-colors text-neutral-700 dark:text-neutral-300 hover:text-neutral-900 dark:hover:text-white"
									>
										<div class="w-7 h-7 rounded-full bg-neutral-200 dark:bg-neutral-800 flex items-center justify-center text-xs font-bold text-neutral-600 dark:text-neutral-400 shrink-0">
											{guru.nama.charAt(0).toUpperCase()}
										</div>
										<span>{guru.nama}</span>
									</button>
								{/each}
							</div>
							{#if gurus.length === 0}
								<div class="p-4 text-center text-sm text-neutral-500">Tidak ada guru tersedia</div>
							{/if}
						</div>
					{/if}
				</div>
			</div>
		</div>

		<div class="grid grid-cols-2 sm:grid-cols-4 gap-4" in:fly={{ y: 20, duration: 600, delay: 100 }}>
			<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-5">
				<p class="text-sm text-neutral-500 dark:text-neutral-400 mb-1">Aktif</p>
				<p class="text-3xl font-bold text-green-600 dark:text-green-400 tabular-nums lining-nums">{santriAktif.length}</p>
			</div>
			<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-5">
				<p class="text-sm text-neutral-500 dark:text-neutral-400 mb-1">Cuti</p>
				<p class="text-3xl font-bold text-amber-600 dark:text-amber-400 tabular-nums lining-nums">{santriCuti.length}</p>
			</div>
			<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-5">
				<p class="text-sm text-neutral-500 dark:text-neutral-400 mb-1">Nonaktif</p>
				<p class="text-3xl font-bold text-neutral-600 dark:text-neutral-300 tabular-nums lining-nums">{santriNonaktif.length}</p>
			</div>
			<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 p-5">
				<p class="text-sm text-neutral-500 dark:text-neutral-400 mb-1">Tidak Lanjut</p>
				<p class="text-3xl font-bold text-red-600 dark:text-red-400 tabular-nums lining-nums">{santriTidakLanjut.length}</p>
			</div>
		</div>

		<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 overflow-hidden" in:fly={{ y: 20, duration: 600, delay: 150 }}>
			<div class="flex items-center justify-between px-6 py-4 border-b border-neutral-200/80 dark:border-white/[0.04]">
				<div class="flex items-center gap-2.5">
					<Users class="w-5 h-5 text-neutral-500" />
					<h3 class="text-base font-semibold text-neutral-900 dark:text-white">Daftar Santri</h3>
					<span class="text-sm font-normal text-neutral-500">({santriAktif.length} aktif{santriCuti.length > 0 ? `, ${santriCuti.length} cuti` : ""})</span>
				</div>
				<div class="flex flex-wrap items-center gap-2">
				{#if kelas.is_aktif}
					<button onclick={() => { tambahSantriOpen = true; tambahSantriId = null; }} class="inline-flex items-center gap-1.5 rounded-xl border border-neutral-300 px-3.5 py-2 text-sm font-semibold text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700/80 dark:text-neutral-200 dark:hover:bg-neutral-800">
						<Plus class="w-4 h-4" />
						Tambah santri
					</button>
				{/if}
				{#if selectedSantri.length > 0}
					<button onclick={() => openLevelSantriModal(selectedSantri)} class="inline-flex items-center gap-1.5 rounded-xl bg-brand-700 px-3.5 py-2 text-sm font-semibold text-white hover:bg-brand-800 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400">
						<ArrowUpCircle class="w-4 h-4" />
						Ganti level ({selectedSantri.length} santri)
					</button>
				{/if}
				</div>
			</div>

			{#if santriRoster.length > 0}
				<div class="overflow-x-auto">
					<table class="w-full">
						<thead>
							<tr class="text-xs font-medium text-neutral-500 dark:text-neutral-400 uppercase tracking-wider bg-neutral-50 dark:bg-neutral-900/50">
								<th class="pl-6 py-3 w-10">
									<input type="checkbox" checked={santriRoster.length > 0 && selectedSantri.length === santriRoster.length} onchange={toggleSemuaSantri} aria-label="Pilih semua santri" class="h-4 w-4 rounded border-neutral-300 text-brand-600 focus:ring-gold-500 dark:border-neutral-600" />
								</th>
								<th class="text-left px-6 py-3 w-12">No</th>
								<th class="text-left px-6 py-3">ID Mahasantri</th>
								<th class="text-left px-6 py-3">Nama</th>
								<th class="text-left px-6 py-3">Status</th>
								<th class="text-center px-6 py-3">Hadir</th>
								<th class="text-center px-6 py-3">I/S/A/T</th>
								<th class="text-center px-6 py-3">%</th>
								<th class="text-right px-6 py-3">Aksi</th>
							</tr>
						</thead>
						<tbody class="divide-y divide-neutral-200/80 dark:divide-white/[0.04]">
							{#each santriRoster as s, i (s.id)}
								<tr class="hover:bg-neutral-50/50 dark:hover:bg-white/[0.015] transition-colors">
									<td class="pl-6 py-3.5">
										<input type="checkbox" checked={selectedSantri.includes(s.id)} onchange={() => toggleSantri(s.id)} aria-label={`Pilih ${s.nama}`} class="h-4 w-4 rounded border-neutral-300 text-brand-600 focus:ring-gold-500 dark:border-neutral-600" />
									</td>
									<td class="px-6 py-3.5 text-sm text-neutral-500 dark:text-neutral-400 tabular-nums lining-nums">{i + 1}</td>
									<td class="px-6 py-3.5 text-sm font-mono text-neutral-700 dark:text-neutral-300">{s.id_mahasantri}</td>
									<td class="px-6 py-3.5">
										<a href={"/app/santri/" + s.id} use:inertia class="text-sm font-medium text-neutral-900 dark:text-white hover:text-brand-600 dark:hover:text-brand-400 transition-colors">
											{s.nama}
										</a>
										{#if kelasCampur && s.level}
											<span class="ml-1.5 rounded bg-neutral-100 px-1.5 py-0.5 text-xs font-medium text-neutral-600 dark:bg-white/10 dark:text-neutral-300">L-{s.level}</span>
										{/if}
									</td>
									<td class="px-6 py-3.5">
										<StatusBadge status={s.status} />
										{#if s.status === "cuti" && s.cuti_selesai}
											<p class="mt-1 text-xs text-neutral-500 dark:text-neutral-400 whitespace-nowrap" title={s.status_alasan}>s/d {formatTanggal(s.cuti_selesai)}</p>
										{:else if s.status === "aktif" && s.cuti_mulai}
											<p class="mt-1 text-xs text-amber-600 dark:text-amber-400 whitespace-nowrap" title={s.status_alasan}>Cuti mulai {formatTanggal(s.cuti_mulai)}</p>
										{/if}
									</td>
									<td class="px-6 py-3.5 text-center text-sm tabular-nums lining-nums text-green-600 dark:text-green-400">{s.total_hadir}</td>
									<td class="px-6 py-3.5 text-center text-xs tabular-nums lining-nums text-neutral-500 dark:text-neutral-400">{s.total_izin}/{s.total_sakit}/{s.total_alpa}/{s.total_telat}</td>
									<td class="px-6 py-3.5 text-center text-sm tabular-nums lining-nums text-neutral-700 dark:text-neutral-300">{s.persen_hadir.toFixed(0)}%</td>
									<td class="px-6 py-3.5 text-right whitespace-nowrap">
										<button
											onclick={() => openStatusModal(s)}
											class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium text-neutral-600 dark:text-neutral-400 hover:bg-brand-400/10 hover:text-brand-600 dark:hover:text-brand-400 transition-colors"
										>
											<UserCog class="w-3.5 h-3.5" />
											Ubah Status
										</button>
										<button
											onclick={() => openLevelSantriModal([s.id])}
											class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium text-neutral-600 dark:text-neutral-400 hover:bg-brand-400/10 hover:text-brand-600 dark:hover:text-brand-400 transition-colors"
										>
											<ArrowUpCircle class="w-3.5 h-3.5" />
											Ganti Level
										</button>
										<button
											onclick={() => openPindahModal(s)}
											class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium text-neutral-600 dark:text-neutral-400 hover:bg-brand-400/10 hover:text-brand-600 dark:hover:text-brand-400 transition-colors"
										>
											<MoveRight class="w-3.5 h-3.5" />
											Pindahkan
										</button>
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{:else}
				<div class="p-12 text-center">
					<div class="w-12 h-12 rounded-xl bg-neutral-100 dark:bg-neutral-800 flex items-center justify-center mx-auto mb-3">
						<Users class="w-6 h-6 text-neutral-500" />
					</div>
					<p class="text-sm text-neutral-500 dark:text-neutral-400">Belum ada santri aktif di kelas ini</p>
				</div>
			{/if}
		</div>

		{#if santriKeluar.length > 0}
			<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 overflow-hidden" in:fly={{ y: 20, duration: 600, delay: 200 }}>
				<div class="flex items-center gap-2.5 px-6 py-4 border-b border-neutral-200/80 dark:border-white/[0.04]">
					<UserX class="w-5 h-5 text-red-500" />
					<h3 class="text-base font-semibold text-neutral-900 dark:text-white">Nonaktif & Tidak Lanjut</h3>
					<span class="text-sm font-normal text-neutral-500">({santriKeluar.length} santri · tidak mengisi kursi)</span>
				</div>
				<div class="overflow-x-auto">
					<table class="w-full">
						<thead>
							<tr class="text-xs font-medium text-neutral-500 dark:text-neutral-400 uppercase tracking-wider bg-neutral-50 dark:bg-neutral-900/50">
								<th class="text-left px-6 py-3 w-12">No</th>
								<th class="text-left px-6 py-3">ID Mahasantri</th>
								<th class="text-left px-6 py-3">Nama</th>
								<th class="text-left px-6 py-3">Status</th>
								<th class="text-left px-6 py-3">Alasan</th>
								<th class="text-right px-6 py-3">Aksi</th>
							</tr>
						</thead>
						<tbody class="divide-y divide-neutral-200/80 dark:divide-white/[0.04]">
							{#each santriKeluar as s, i (s.id)}
								<tr class="opacity-70 hover:opacity-100 hover:bg-neutral-50/50 dark:hover:bg-white/[0.015] transition-all">
									<td class="px-6 py-3.5 text-sm text-neutral-500 dark:text-neutral-400 tabular-nums lining-nums">{i + 1}</td>
									<td class="px-6 py-3.5 text-sm font-mono text-neutral-700 dark:text-neutral-300">{s.id_mahasantri}</td>
									<td class="px-6 py-3.5">
										<a href={"/app/santri/" + s.id} use:inertia class="text-sm font-medium text-neutral-700 dark:text-neutral-300 hover:text-brand-600 dark:hover:text-brand-400 transition-colors line-through decoration-neutral-400/60">
											{s.nama}
										</a>
									</td>
									<td class="px-6 py-3.5">
										<StatusBadge status={s.status} />
									</td>
									<td class="px-6 py-3.5 text-sm text-neutral-600 dark:text-neutral-400">{s.status_alasan || "-"}</td>
									<td class="px-6 py-3.5 text-right whitespace-nowrap">
										{#if s.status === "nonaktif"}
											<button
												onclick={() => openStatusModal(s)}
												class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium text-neutral-600 dark:text-neutral-400 hover:bg-brand-400/10 hover:text-brand-600 dark:hover:text-brand-400 transition-colors"
											>
												<UserCog class="w-3.5 h-3.5" />
												Ubah Status
											</button>
										{:else}
											<span class="text-xs text-neutral-400" title="Status Tidak Lanjut diatur oleh Keuangan">Diatur Keuangan</span>
										{/if}
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			</div>
		{/if}

		<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 overflow-hidden" in:fly={{ y: 20, duration: 600, delay: 225 }}>
			<div class="flex items-center gap-2.5 px-6 py-4 border-b border-neutral-200/80 dark:border-white/[0.04]">
				<UserCog class="w-5 h-5 text-neutral-500" />
				<h3 class="text-base font-semibold text-neutral-900 dark:text-white">Riwayat Status Santri</h3>
			</div>
			{#if riwayat_status.length > 0}
				<ul class="divide-y divide-neutral-200/80 dark:divide-white/[0.04] max-h-96 overflow-y-auto">
					{#each riwayat_status as log (log.id)}
						<li class="px-6 py-4">
							<p class="text-sm font-semibold text-neutral-900 dark:text-white">{log.santri_nama}</p>
							<p class="mt-0.5 flex flex-wrap items-center gap-1.5 text-sm">
								<StatusBadge status={log.status_lama} />
								<MoveRight class="w-3.5 h-3.5 text-neutral-400" />
								<StatusBadge status={log.status_baru} />
								{#if (log.status_baru === "cuti" || log.status_baru === "cuti_terjadwal") && log.cuti_mulai}
									<span class="text-xs text-neutral-500 dark:text-neutral-400">{formatTanggal(log.cuti_mulai)} – {formatTanggal(log.cuti_selesai)}</span>
								{/if}
							</p>
							{#if log.alasan}
								<p class="mt-1 text-sm text-neutral-600 dark:text-neutral-400">{log.alasan}</p>
							{/if}
							<p class="mt-1 text-xs text-neutral-400">{log.created_at} · oleh {log.dibuat_oleh_nama || "Sistem"}</p>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="px-6 py-8 text-center text-sm text-neutral-500 dark:text-neutral-400">Belum ada perubahan status santri di kelas ini.</p>
			{/if}
		</div>

		<div class="rounded-2xl border border-neutral-200/80 dark:border-white/[0.06] bg-white dark:bg-neutral-925/50 overflow-hidden" in:fly={{ y: 20, duration: 600, delay: 250 }}>
			<div class="flex items-center gap-2.5 px-6 py-4 border-b border-neutral-200/80 dark:border-white/[0.04]">
				<History class="w-5 h-5 text-neutral-500" />
				<h3 class="text-base font-semibold text-neutral-900 dark:text-white">Riwayat Perubahan Kelas</h3>
			</div>
			{#if riwayat_perubahan.length > 0}
				<ul class="divide-y divide-neutral-200/80 dark:divide-white/[0.04]">
					{#each riwayat_perubahan as item (item.id)}
						<li class="flex gap-3 px-6 py-4">
							<div class="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg {item.jenis === 'jadwal_kelas' || item.jenis === 'jadwal_rutin' ? 'bg-blue-500/10 text-blue-600 dark:text-blue-400' : 'bg-brand-400/10 text-brand-600 dark:text-brand-400'}">
								{#if item.jenis === "jadwal_kelas" || item.jenis === "jadwal_rutin"}<CalendarClock class="w-4 h-4" />{:else}<Layers class="w-4 h-4" />{/if}
							</div>
							<div class="min-w-0 flex-1">
								<p class="text-sm font-semibold text-neutral-900 dark:text-white">
									{labelPerubahan(item)}{item.santri_nama ? ` · ${item.santri_nama}` : ""}
								</p>
								<p class="mt-0.5 text-sm text-neutral-600 dark:text-neutral-400">
									{item.nilai_lama} <MoveRight class="inline w-3.5 h-3.5 mx-0.5" /> <span class="font-medium text-neutral-800 dark:text-neutral-200">{item.nilai_baru}</span>
								</p>
								{#if item.jenis === "level_kelas" && item.pertemuan_ke > 0}
									<p class="mt-0.5 text-xs text-neutral-500">Level lama selesai setelah {item.pertemuan_ke} pertemuan tercatat</p>
								{/if}
								{#if item.alasan}
									<p class="mt-1 text-xs text-neutral-600 dark:text-neutral-400">Alasan: {item.alasan}</p>
								{/if}
								{#if item.jenis === "level_santri"}
									<p class="mt-0.5 text-xs text-neutral-500">
										{#if item.kelas_tujuan_id && item.kelas_tujuan_id !== kelas.id}
											Ke kelas <a href={"/app/kelas/" + item.kelas_tujuan_id} use:inertia class="font-medium text-brand-600 hover:underline dark:text-brand-400">{item.kelas_tujuan_nama}</a>
										{:else if item.kelas_asal_id && item.kelas_asal_id !== kelas.id}
											Dari kelas <a href={"/app/kelas/" + item.kelas_asal_id} use:inertia class="font-medium text-brand-600 hover:underline dark:text-brand-400">{item.kelas_asal_nama}</a>
										{/if}
									</p>
								{/if}
								<p class="mt-1 text-xs text-neutral-400">{item.created_at} · oleh {item.dibuat_oleh_nama}</p>
							</div>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="px-6 py-8 text-center text-sm text-neutral-500 dark:text-neutral-400">Belum ada riwayat perubahan kelas ini.</p>
			{/if}
		</div>
	</div>
</AppLayout>

{#if koreksiModalOpen && koreksi_pertemuan}
	<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
		<button class="absolute inset-0 h-full w-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Tutup modal koreksi" onclick={() => { koreksiModalOpen = false; }}></button>
		<div class="relative w-full max-w-lg rounded-2xl border border-neutral-200/80 bg-white p-6 shadow-xl dark:border-white/[0.06] dark:bg-neutral-925" in:fly={{ y: 20, duration: 200 }}>
			<h3 class="text-lg font-bold text-neutral-900 dark:text-white">Koreksi Nomor Total Pertemuan</h3>
			<p class="mt-1 text-sm leading-6 text-neutral-600 dark:text-neutral-400">Menggeser nomor total seluruh pertemuan kelas dan periode tagihan. Absensi, materi, dan record pertemuan tidak dihapus.</p>
			{#if koreksi_level}
				<div class="mt-3 rounded-xl border border-sky-500/25 bg-sky-500/10 p-3 text-sm text-sky-800 dark:text-sky-300">
					Ingin nomor <span class="font-semibold">{koreksi_level.level_nama}</span> (sekarang ke-{koreksi_level.terakhir_sekarang}) menjadi angka lain karena level terlambat diganti?
					<button type="button" onclick={openKoreksiLevel} class="font-semibold underline">Gunakan Koreksi nomor level</button>. Tagihan tidak ikut bergeser.
				</div>
			{/if}

			<label class="mt-5 block">
				<span class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Pertemuan terakhir sebelum sistem yang benar</span>
				<input type="number" min="0" step="1" bind:value={koreksiAnchor} aria-invalid={koreksiAnchorNegatif} class="mt-1.5 w-full rounded-xl border {koreksiAnchorNegatif ? 'border-red-500' : 'border-neutral-300'} bg-white px-3 py-2.5 tabular-nums lining-nums text-sm text-neutral-900 outline-none focus:border-gold-500 dark:border-neutral-700 dark:bg-neutral-800 dark:text-white" />
				{#if koreksiAnchorNegatif}<span class="mt-1 block text-xs text-red-600 dark:text-red-400">Nomor tidak boleh negatif.</span>{/if}
			</label>

			{#if !koreksiAnchorNegatif}
			<div class="mt-4 grid grid-cols-2 gap-3 rounded-xl bg-neutral-50 p-4 text-sm dark:bg-neutral-900/60">
				<div>
					<p class="text-xs text-neutral-500">Anchor</p>
					<p class="mt-1 tabular-nums lining-nums font-semibold text-neutral-900 dark:text-white">{koreksi_pertemuan.anchor_sebelum_sistem} → {Number(koreksiAnchor)}</p>
				</div>
				<div>
					<p class="text-xs text-neutral-500">Pertemuan terdampak</p>
					<p class="mt-1 tabular-nums lining-nums font-semibold text-neutral-900 dark:text-white">{koreksi_pertemuan.jumlah_pertemuan}</p>
				</div>
				<div>
					<p class="text-xs text-neutral-500">Nomor global terakhir</p>
					<p class="mt-1 tabular-nums lining-nums font-semibold text-neutral-900 dark:text-white">{koreksi_pertemuan.pertemuan_global_terakhir} → {koreksiGlobalBaru}</p>
				</div>
				<div>
					<p class="text-xs text-neutral-500">Pertemuan berikutnya</p>
					<p class="mt-1 tabular-nums lining-nums font-semibold text-neutral-900 dark:text-white">Ke-{koreksiGlobalBaru + 1}</p>
				</div>
			</div>
			{/if}

			<label class="mt-4 block">
				<span class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Alasan koreksi <span class="text-red-500">*</span></span>
				<textarea bind:value={koreksiAlasan} maxlength="500" rows="3" placeholder="Contoh: nomor riil dari rekap admin sebelumnya adalah pertemuan ke-15" class="mt-1.5 w-full rounded-xl border border-neutral-300 bg-white px-3 py-2.5 text-sm text-neutral-900 outline-none focus:border-gold-500 dark:border-neutral-700 dark:bg-neutral-800 dark:text-white"></textarea>
				<p class="mt-1 text-right text-xs text-neutral-400">{koreksiAlasan.trim().length}/500</p>
			</label>

			<p class="mt-3 rounded-xl border border-amber-500/20 bg-amber-500/5 p-3 text-xs leading-5 text-amber-700 dark:text-amber-400">Snapshot nomor pertemuan pada tagihan yang terhubung akan disinkronkan. Nominal, status pembayaran, absensi, materi, dan identitas pertemuan tidak diubah.</p>

			<div class="mt-5 flex gap-3">
				<button onclick={() => { koreksiModalOpen = false; }} class="flex-1 rounded-xl border border-neutral-300 px-4 py-2.5 text-sm font-medium text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800">Batal</button>
				<button onclick={submitKoreksiPertemuan} disabled={!koreksiFormValid || isKoreksiLoading} class="flex-1 rounded-xl bg-brand-700 px-4 py-2.5 text-sm font-semibold text-white hover:bg-brand-800 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400">{isKoreksiLoading ? "Mengoreksi..." : "Terapkan koreksi"}</button>
			</div>
		</div>
	</div>
{/if}

{#if koreksiLevelOpen && koreksi_level}
	<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
		<button class="absolute inset-0 h-full w-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Tutup modal koreksi level" onclick={() => { koreksiLevelOpen = false; }}></button>
		<div class="relative flex max-h-[calc(100vh-2rem)] w-full max-w-lg flex-col overflow-y-auto rounded-2xl border border-neutral-200/80 bg-white p-6 shadow-xl dark:border-white/[0.06] dark:bg-neutral-925" role="dialog" tabindex="-1" aria-modal="true" aria-labelledby="judul-koreksi-level" in:fly={{ y: 20, duration: 200 }}>
			<h3 id="judul-koreksi-level" class="text-lg font-bold text-neutral-900 dark:text-white">Koreksi Nomor Pertemuan {koreksi_level.level_nama}</h3>
			<p class="mt-1 text-sm leading-6 text-neutral-600 dark:text-neutral-400">Untuk kelas yang levelnya terlambat atau terlalu cepat diganti. Pertemuan yang terlanjur tercatat dengan level lain ikut dipindahkan labelnya.</p>

			<label class="mt-5 block">
				<span class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Pertemuan {koreksi_level.level_nama} terakhir yang benar</span>
				<input type="number" min="0" max={koreksi_level.maks_terakhir} step="1" bind:value={levelTerakhir} aria-invalid={!!levelInputError} aria-describedby="hint-koreksi-level" class="mt-1.5 w-full rounded-xl border {levelInputError ? 'border-red-500' : 'border-neutral-300 dark:border-neutral-700'} bg-white px-3 py-2.5 tabular-nums lining-nums text-sm text-neutral-900 outline-none focus:border-gold-500 dark:bg-neutral-800 dark:text-white" />
				<span id="hint-koreksi-level" class="mt-1 block text-xs {levelInputError ? 'text-red-600 dark:text-red-400' : 'text-neutral-500'}">
					{levelInputError || `Sekarang tercatat ke-${koreksi_level.terakhir_sekarang}. Contoh: isi 6 bila pertemuan terakhir sebenarnya ${koreksi_level.level_nama} ke-6.`}
				</span>
			</label>

			{#if !levelInputError}
				<div class="mt-4 grid grid-cols-2 gap-3 rounded-xl bg-neutral-50 p-4 text-sm dark:bg-neutral-900/60">
					<div>
						<p class="text-xs text-neutral-500">Pertemuan terakhir</p>
						<p class="mt-1 tabular-nums lining-nums font-semibold text-neutral-900 dark:text-white">ke-{koreksi_level.terakhir_sekarang} → ke-{Number(levelTerakhir)}</p>
					</div>
					<div>
						<p class="text-xs text-neutral-500">Pertemuan berikutnya</p>
						<p class="mt-1 font-mono font-semibold text-neutral-900 dark:text-white">{koreksi_level.level_nama} ke-{Number(levelTerakhir) + 1}</p>
					</div>
				</div>
				{#if levelPerubahan.length > 0}
					<div class="mt-3">
						<p class="text-xs font-semibold text-neutral-500">{levelPerubahan.length} pertemuan berubah label</p>
						<ul class="mt-1.5 max-h-44 overflow-y-auto divide-y divide-neutral-100 rounded-xl border border-neutral-200/80 text-xs dark:divide-white/[0.04] dark:border-white/[0.06]">
							{#each levelPerubahan as p (p.pertemuan_ke)}
								<li class="flex items-center justify-between gap-3 px-3 py-2">
									<span class="text-neutral-500">{p.tanggal}</span>
									<span class="font-mono text-neutral-700 dark:text-neutral-300"><span class="text-neutral-400 line-through">{p.level_nama} ke-{p.level_ke}</span> → <span class="font-semibold text-neutral-900 dark:text-white">{p.nama_baru} ke-{p.ke_baru}</span></span>
								</li>
							{/each}
						</ul>
					</div>
				{/if}
			{/if}

			<label class="mt-4 block">
				<span class="text-xs font-semibold uppercase tracking-wider text-neutral-500">Alasan koreksi <span class="text-red-500">*</span></span>
				<textarea bind:value={levelAlasan} maxlength="500" rows="3" placeholder="Contoh: Talaqqi sudah dimulai 4 pertemuan sebelum level kelas diganti" class="mt-1.5 w-full rounded-xl border border-neutral-300 bg-white px-3 py-2.5 text-sm text-neutral-900 outline-none focus:border-gold-500 dark:border-neutral-700 dark:bg-neutral-800 dark:text-white"></textarea>
				<p class="mt-1 text-right text-xs text-neutral-400">{levelAlasan.trim().length}/500</p>
			</label>

			<p class="mt-3 rounded-xl border border-brand-400/20 bg-brand-400/5 p-3 text-xs leading-5 text-neutral-700 dark:text-neutral-300">Nomor total pertemuan, periode tagihan, absensi, dan materi tidak berubah. Guru kelas mendapat notifikasi, dan koreksi tercatat di riwayat perubahan kelas.</p>

			<div class="mt-5 flex gap-3">
				<button onclick={() => { koreksiLevelOpen = false; }} class="flex-1 rounded-xl border border-neutral-300 px-4 py-2.5 text-sm font-medium text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800">Batal</button>
				<button onclick={submitKoreksiLevel} disabled={!levelFormValid || isLevelKoreksiLoading} class="flex-1 rounded-xl bg-brand-700 px-4 py-2.5 text-sm font-semibold text-white hover:bg-brand-800 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400">{isLevelKoreksiLoading ? "Mengoreksi..." : "Terapkan koreksi"}</button>
			</div>
		</div>
	</div>
{/if}

{#if statusSantri}
	<SantriStatusModal
		santri={statusSantri}
		action={withReturnTo(`/app/kelas/${kelas.id}/santri/${statusSantri.id}/status`)}
		onclose={() => (statusSantri = null)}
		onsaved={() => {
			// preserveState keeps the selection; drop santri that left the roster.
			selectedSantri = selectedSantri.filter((id) => santriRoster.some((s) => s.id === id));
		}}
	/>
{/if}

{#if tambahSantriOpen}
	<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
		<button class="absolute inset-0 w-full h-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Tutup modal" onclick={() => (tambahSantriOpen = false)}></button>
		<div class="relative w-full max-w-md bg-white dark:bg-neutral-925 rounded-2xl shadow-xl border border-neutral-200/80 dark:border-white/[0.06] p-6" in:fly={{ y: 20, duration: 200 }}>
			<h3 class="text-lg font-bold text-neutral-900 dark:text-white mb-1">Tambah Santri</h3>
			<p class="text-sm text-neutral-600 dark:text-neutral-400 mb-4">Santri aktif yang belum punya kelas, jenis kelamin sama. Jadwal santri ikut jadwal kelas ini.</p>
			{#if kandidat_santri.length === 0}
				<p class="rounded-xl bg-neutral-100 p-3 text-sm text-neutral-600 dark:bg-white/5 dark:text-neutral-300">Tidak ada santri aktif tanpa kelas untuk jenis kelamin ini.</p>
			{:else}
				<label for="tambah-santri" class="block text-xs font-medium uppercase tracking-wider text-neutral-500 mb-1.5">Santri</label>
				<select id="tambah-santri" bind:value={tambahSantriId} class="w-full px-4 py-3 rounded-xl bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700/80 focus:ring-2 focus:ring-gold-500/35 focus:border-gold-500 text-neutral-900 dark:text-white outline-none text-sm">
					<option value={null} disabled>Pilih santri</option>
					{#each kandidat_santri as k (k.id)}
						<option value={k.id}>{k.nama}{k.id_mahasantri ? ` · ${k.id_mahasantri}` : ""} · {k.level ? namaLevel(k.level) : "Level belum diisi"}</option>
					{/each}
				</select>
				{#if kandidatTerpilih && kandidatTerpilih.level && kandidatTerpilih.level !== kelas.level}
					<p class="mt-2 text-xs text-neutral-600 dark:text-neutral-400">
						{#if bisaLevelCampur(kelas.tipe, kelas.level, kandidatTerpilih.level)}
							Level santri tetap {namaLevel(kandidatTerpilih.level)} (kelas campur level I & II).
						{:else}
							Level santri akan ikut kelas: {levelKelasNama}.
						{/if}
					</p>
				{/if}
				<div class="mt-3">{@render isiSetelahMasuk(kelas)}</div>
			{/if}
			<div class="mt-5 flex items-center gap-3">
				<button onclick={() => (tambahSantriOpen = false)} class="flex-1 px-4 py-2.5 rounded-xl border border-neutral-300 dark:border-neutral-700/80 text-sm font-medium text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors">Batal</button>
				<button onclick={submitTambahSantri} disabled={!tambahSantriId || isTambahSantriLoading || kelasPenuh(kelas)} class="flex-1 px-4 py-2.5 rounded-xl bg-brand-700 hover:bg-brand-800 text-white font-semibold transition-all dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 disabled:opacity-50 disabled:cursor-not-allowed text-sm">
					{isTambahSantriLoading ? "Memproses..." : "Masukkan ke kelas"}
				</button>
			</div>
		</div>
	</div>
{/if}

{#if pindahModal.open}
	<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
		<button class="absolute inset-0 w-full h-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Tutup modal" onclick={() => (pindahModal = { open: false, santriId: 0, santriNama: "" })}></button>
		<div class="relative w-full max-w-md bg-white dark:bg-neutral-925 rounded-2xl shadow-xl border border-neutral-200/80 dark:border-white/[0.06] p-6" in:fly={{ y: 20, duration: 200 }}>
			<h3 class="text-lg font-bold text-neutral-900 dark:text-white mb-2">Pindahkan Santri</h3>
			<p class="text-sm text-neutral-600 dark:text-neutral-400 mb-4">Pindahkan <strong>{pindahModal.santriNama}</strong> ke kelas lain</p>

			<select
				bind:value={pindahKelasId}
				class="w-full px-4 py-3 rounded-xl bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700/80 focus:ring-2 focus:ring-gold-500/35 focus:border-gold-500 text-neutral-900 dark:text-white outline-none text-sm mb-4"
			>
				<option value={null} disabled>Pilih kelas tujuan</option>
				{#each kelas_lain as kl}
					<option value={kl.id} disabled={kelasPenuh(kl)}>{kelasPenuh(kl) ? "Penuh " : ""}{kl.jumlah_santri}/{kl.kapasitas} · Angkatan {kl.angkatan} · {kl.nama_kelas} - {namaLevel(kl.level)} ({kl.jadwal})</option>
				{/each}
			</select>
			{#if adaKelasPenuh}
				<p class="-mt-2 mb-4 text-xs text-neutral-600 dark:text-neutral-400">Kelas bertanda Penuh bisa dipilih setelah kapasitasnya dinaikkan di Detail Kelas tersebut.</p>
			{/if}
			{#if pindahSantri && pindahTujuan && pindahSantri.level !== pindahTujuan.level}
				<p class="-mt-2 mb-4 text-xs text-neutral-600 dark:text-neutral-400">
					{#if bisaLevelCampur(pindahTujuan.tipe, pindahTujuan.level, pindahSantri.level)}
						Level santri tetap {namaLevel(pindahSantri.level)}: kelas Reguler level I & II boleh campur.
					{:else}
						Level santri ikut kelas tujuan: {namaLevel(pindahTujuan.level)}.
					{/if}
				</p>
			{/if}
			{#if pindahTujuan}
				<div class="mb-4">{@render isiSetelahMasuk(pindahTujuan)}</div>
			{/if}

			<div class="flex items-center gap-3">
				<button
					onclick={() => (pindahModal = { open: false, santriId: 0, santriNama: "" })}
					class="flex-1 px-4 py-2.5 rounded-xl border border-neutral-300 dark:border-neutral-700/80 text-sm font-medium text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors"
				>
					Batal
				</button>
				<button
					onclick={handlePindahkanSantri}
					disabled={!pindahTujuan || kelasPenuh(pindahTujuan) || isPindahLoading}
					class="flex-1 px-4 py-2.5 rounded-xl bg-brand-700 hover:bg-brand-800 text-white font-semibold transition-all dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 disabled:opacity-50 disabled:cursor-not-allowed text-sm flex items-center justify-center gap-2"
				>
					{#if isPindahLoading}
						<svg class="animate-spin h-4 w-4" fill="none" viewBox="0 0 24 24">
							<circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
							<path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
						</svg>
						Memindahkan...
					{:else}
						Pindahkan
					{/if}
				</button>
			</div>
		</div>
	</div>
{/if}

{#if levelModalOpen}
	<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
		<button class="absolute inset-0 w-full h-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Tutup modal" onclick={() => (levelModalOpen = false)}></button>
		<div class="relative w-full max-w-md bg-white dark:bg-neutral-925 rounded-2xl shadow-xl border border-neutral-200/80 dark:border-white/[0.06] p-6" in:fly={{ y: 20, duration: 200 }}>
			<h3 class="text-lg font-bold text-neutral-900 dark:text-white mb-1">Ganti Level Kelas</h3>
			<p class="text-sm text-neutral-600 dark:text-neutral-400 mb-4">{#if kelasCampur}Level dasar kelas pindah dari <strong>{levelKelasNama}</strong> ke level baru. Hanya santri level {levelKelasNama} yang ikut berubah; santri level lain tetap.{:else}Seluruh kelas (guru dan {santriRoster.length} santri) pindah dari level <strong>{levelKelasNama}</strong> ke level baru.{/if}</p>
			<label for="level-baru" class="block text-xs font-medium uppercase tracking-wider text-neutral-500 mb-1.5">Level baru</label>
			<select id="level-baru" bind:value={levelBaru} class="w-full px-4 py-3 rounded-xl bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700/80 focus:ring-2 focus:ring-gold-500/35 focus:border-gold-500 text-neutral-900 dark:text-white outline-none text-sm">
				<option value="" disabled>Pilih level</option>
				{#each sortedLevels as lv}
					<option value={lv.kode} disabled={lv.kode === kelas.level || (kelasCampur && !LEVEL_CAMPUR.includes(lv.kode))}>{lv.nama}{lv.kode === kelas.level ? " (saat ini)" : kelasCampur && !LEVEL_CAMPUR.includes(lv.kode) ? " (kelas campur: samakan level santri dulu)" : ""}</option>
				{/each}
			</select>
			<ul class="mt-4 space-y-1.5 rounded-xl bg-brand-400/5 border border-brand-400/15 p-3 text-xs text-neutral-600 dark:text-neutral-400">
				<li>• Pertemuan berikutnya dimulai lagi dari <strong>ke-1</strong> di level baru.</li>
				<li>• Riwayat absensi dan materi level lama tetap tersimpan.</li>
				<li>• Periode tagihan SPP tidak berubah.</li>
				<li>• Guru kelas mendapat notifikasi.</li>
			</ul>
			<div class="mt-5 flex items-center gap-3">
				<button onclick={() => (levelModalOpen = false)} class="flex-1 px-4 py-2.5 rounded-xl border border-neutral-300 dark:border-neutral-700/80 text-sm font-medium text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors">Batal</button>
				<button onclick={submitGantiLevel} disabled={!levelBaru || levelBaru === kelas.level || isLevelLoading} class="flex-1 px-4 py-2.5 rounded-xl bg-brand-700 hover:bg-brand-800 text-white font-semibold transition-all dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 disabled:opacity-50 disabled:cursor-not-allowed text-sm">
					{isLevelLoading ? "Menyimpan..." : "Ganti Level"}
				</button>
			</div>
		</div>
	</div>
{/if}

{#if jadwalModalOpen}
	<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
		<button class="absolute inset-0 w-full h-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Tutup modal" onclick={() => (jadwalModalOpen = false)}></button>
		<div class="relative w-full max-w-md bg-white dark:bg-neutral-925 rounded-2xl shadow-xl border border-neutral-200/80 dark:border-white/[0.06] p-6" in:fly={{ y: 20, duration: 200 }}>
			<h3 class="text-lg font-bold text-neutral-900 dark:text-white mb-1">Ganti Jadwal Kelas</h3>
			<p class="text-sm text-neutral-600 dark:text-neutral-400 mb-4">Jadwal saat ini: <strong>{kelas.jadwal || "-"}</strong>. Untuk kelas 2x/pekan atau lebih, centang satu entri master per hari.</p>
			<span class="block text-xs font-medium uppercase tracking-wider text-neutral-500 mb-1.5">Jadwal baru</span>
			<div class="max-h-60 overflow-y-auto rounded-xl border border-neutral-300 dark:border-neutral-700/80 divide-y divide-neutral-200/80 dark:divide-white/[0.05]">
				{#each jadwals as j (j.id)}
					<label class="flex items-center gap-3 px-4 py-2.5 text-sm text-neutral-900 dark:text-white cursor-pointer hover:bg-neutral-100/80 dark:hover:bg-neutral-800/50">
						<input type="checkbox" checked={jadwalDipilih.includes(j.nama)} onchange={() => toggleJadwal(j.nama)} class="h-4 w-4 rounded border-neutral-300 text-brand-600 focus:ring-gold-500/35 dark:border-neutral-600" />
						<span class="flex-1">{j.nama}</span>
						{#if j.nama === kelas.jadwal}<span class="text-xs text-neutral-500">saat ini</span>{/if}
					</label>
				{:else}
					<p class="px-4 py-3 text-sm text-neutral-500">Belum ada jadwal di master.</p>
				{/each}
			</div>
			{#if jadwalBaru}
				<p class="mt-3 text-sm text-neutral-600 dark:text-neutral-400">Akan disimpan sebagai: <strong class="text-neutral-900 dark:text-white">{jadwalBaru}</strong>{#if jadwalBaru === kelas.jadwal} <span class="text-amber-700 dark:text-amber-400">(sama dengan saat ini)</span>{/if}</p>
			{/if}
			<p class="mt-2 text-xs text-neutral-500">Jadwal belum ada? Tambahkan dulu di <a href="/app/master" use:inertia class="font-medium text-brand-600 hover:underline dark:text-brand-400">Master Data</a>.</p>
			<p class="mt-3 rounded-xl bg-amber-500/5 border border-amber-500/15 p-3 text-xs text-amber-700 dark:text-amber-400">Jadwal rutin otomatis ikut diganti sesuai hari dan jam yang dipilih{jadwal_rutin.length > 0 ? " (berlaku mulai besok)" : ""}. Sesi yang sudah dijadwalkan manual tidak diubah, tetapi diberi tanda "Jadwal kelas berubah" agar bisa dijadwalkan ulang. Guru kelas mendapat notifikasi.</p>
			<div class="mt-5 flex items-center gap-3">
				<button onclick={() => (jadwalModalOpen = false)} class="flex-1 px-4 py-2.5 rounded-xl border border-neutral-300 dark:border-neutral-700/80 text-sm font-medium text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors">Batal</button>
				<button onclick={submitGantiJadwal} disabled={!jadwalBaru || jadwalBaru === kelas.jadwal || isJadwalLoading} class="flex-1 px-4 py-2.5 rounded-xl bg-brand-700 hover:bg-brand-800 text-white font-semibold transition-all dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 disabled:opacity-50 disabled:cursor-not-allowed text-sm">
					{isJadwalLoading ? "Menyimpan..." : "Ganti jadwal"}
				</button>
			</div>
		</div>
	</div>
{/if}

{#if routineModalOpen}
	<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
		<button class="absolute inset-0 h-full w-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Tutup modal" onclick={() => (routineModalOpen = false)}></button>
		<div class="relative max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-neutral-200/80 bg-white p-6 shadow-xl dark:border-white/[0.06] dark:bg-neutral-925" in:fly={{ y: 20, duration: 200 }}>
			<h3 class="text-lg font-bold text-neutral-900 dark:text-white">Atur Jadwal Rutin Otomatis</h3>
			<p class="mt-1 text-sm leading-6 text-neutral-600 dark:text-neutral-400">Tambahkan semua hari dan jam rutin kelas. Cocok untuk reguler maupun privat yang belajar beberapa kali dalam satu pekan.</p>

			<div class="mt-5 space-y-3">
				{#each routineDraft as slot, index}
					<div class="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_40px] items-end gap-2 rounded-xl border border-neutral-200/80 bg-neutral-50 p-3 dark:border-white/[0.05] dark:bg-neutral-900/50">
						<label class="text-xs font-semibold text-neutral-600 dark:text-neutral-300">Hari
							<select bind:value={slot.hari} class="mt-1.5 w-full rounded-lg border border-neutral-300 bg-white px-3 py-2.5 text-sm dark:border-neutral-700 dark:bg-neutral-925 dark:text-white">
								{#each hariOptions as hari}<option value={hari.value}>{hari.label}</option>{/each}
							</select>
						</label>
						<label class="text-xs font-semibold text-neutral-600 dark:text-neutral-300">Jam
							<input type="time" bind:value={slot.jam_mulai} class="mt-1.5 w-full rounded-lg border border-neutral-300 bg-white px-3 py-2.5 text-sm dark:border-neutral-700 dark:bg-neutral-925 dark:text-white" />
						</label>
						<button type="button" onclick={() => removeRoutineSlot(index)} class="flex h-10 w-10 items-center justify-center rounded-lg text-red-600 hover:bg-red-500/10 dark:text-red-400" aria-label="Hapus slot"><Trash2 class="h-4 w-4" /></button>
					</div>
				{/each}
			</div>

			<button type="button" onclick={addRoutineSlot} class="mt-3 inline-flex items-center gap-1.5 rounded-lg px-3 py-2 text-sm font-semibold text-brand-600 hover:bg-brand-400/10 dark:text-brand-400"><Plus class="h-4 w-4" /> Tambah jadwal</button>

			<div class="mt-4 rounded-xl border border-blue-500/15 bg-blue-500/5 p-3 text-xs leading-5 text-neutral-600 dark:text-neutral-400">
				{#if jadwal_rutin.length > 0}
					Perubahan pola berlaku mulai besok. Jadwal hari ini dan exception yang sudah di-reschedule atau diberi badal tidak akan dihapus.
				{:else}
					Aktivasi pertama berlaku mulai hari ini dan tidak membuat histori jadwal ke belakang.
				{/if}
			</div>

			<div class="mt-5 flex items-center gap-3">
				<button onclick={() => (routineModalOpen = false)} class="flex-1 rounded-xl border border-neutral-300 px-4 py-2.5 text-sm font-medium text-neutral-700 hover:bg-neutral-100 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800">Batal</button>
				<button onclick={submitRoutineSchedule} disabled={!routineFormValid || isRoutineLoading || (jadwal_rutin.length === 0 && routineDraft.length === 0)} class="flex-1 rounded-xl bg-brand-700 px-4 py-2.5 text-sm font-semibold text-white hover:bg-brand-800 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400">
					{isRoutineLoading ? "Menyimpan..." : routineDraft.length === 0 ? "Nonaktifkan" : "Simpan jadwal rutin"}
				</button>
			</div>
		</div>
	</div>
{/if}

{#if levelSantriModal.open}
	<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
		<button class="absolute inset-0 w-full h-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Tutup modal" onclick={() => (levelSantriModal = { open: false, santriIds: [] })}></button>
		<div class="relative w-full max-w-lg bg-white dark:bg-neutral-925 rounded-2xl shadow-xl border border-neutral-200/80 dark:border-white/[0.06] p-6" in:fly={{ y: 20, duration: 200 }}>
			<h3 class="text-lg font-bold text-neutral-900 dark:text-white mb-1">Ganti Level Santri</h3>
			<p class="text-sm text-neutral-600 dark:text-neutral-400 mb-4">Ganti level <strong>{namaSantriTerpilih}</strong>. Santri lain tidak berubah.</p>

			<label for="level-santri" class="block text-xs font-medium uppercase tracking-wider text-neutral-500 mb-1.5">Level tujuan</label>
			<select id="level-santri" value={levelSantriTujuan} onchange={(e) => pilihLevelSantri(e.currentTarget.value)} class="w-full px-4 py-3 rounded-xl bg-neutral-100/80 dark:bg-neutral-800/50 border border-neutral-300 dark:border-neutral-700/80 focus:ring-2 focus:ring-gold-500/35 focus:border-gold-500 text-neutral-900 dark:text-white outline-none text-sm">
				<option value="" disabled>Pilih level</option>
				{#each sortedLevels as lv}
					<option value={lv.kode} disabled={lv.kode === kelas.level && !bisaTetapDiKelas(lv.kode)}>{lv.nama}{lv.kode === kelas.level ? " (level dasar kelas)" : ""}</option>
				{/each}
			</select>

			{#if levelSantriTujuan}
				<p class="mt-4 mb-2 text-xs font-medium uppercase tracking-wider text-neutral-500">Kelas tujuan</p>
				<div class="max-h-60 space-y-2 overflow-y-auto">
					{#if bisaTetapDiKelas(levelSantriTujuan)}
						<label class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 text-sm transition-colors {levelSantriMode === 'tetap' ? 'border-brand-400 bg-brand-400/5' : 'border-neutral-200 dark:border-neutral-700/80'}">
							<input type="radio" name="kelas-tujuan" checked={levelSantriMode === "tetap"} onchange={() => { levelSantriMode = "tetap"; levelSantriKelasId = null; }} class="mt-0.5 text-brand-600 focus:ring-gold-500" />
							<span class="min-w-0">
								<span class="block font-medium text-neutral-900 dark:text-white">Tetap di kelas ini</span>
								<span class="block text-xs text-neutral-500">Kelas Reguler level I & II boleh campur. Hanya level santri yang berubah; guru mencatat batas materi per santri.</span>
							</span>
						</label>
					{/if}
					{#each kelasTujuanLevel as kl (kl.id)}
						{@const sisa = kl.kapasitas - kl.jumlah_santri}
						<label class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 text-sm transition-colors {levelSantriMode === 'kelas' && levelSantriKelasId === kl.id ? 'border-brand-400 bg-brand-400/5' : 'border-neutral-200 dark:border-neutral-700/80'} {sisa < levelSantriModal.santriIds.length ? 'opacity-50' : ''}">
							<input type="radio" name="kelas-tujuan" checked={levelSantriMode === "kelas" && levelSantriKelasId === kl.id} disabled={sisa < levelSantriModal.santriIds.length} onchange={() => { levelSantriMode = "kelas"; levelSantriKelasId = kl.id; }} class="mt-0.5 text-brand-600 focus:ring-gold-500" />
							<span class="min-w-0">
								<span class="block font-medium text-neutral-900 dark:text-white">{kl.nama_kelas}</span>
								<span class="block text-xs text-neutral-500">{kl.jadwal} · {kl.guru_nama || "Belum ada guru"} · {kl.jumlah_santri}/{kl.kapasitas} santri</span>
							</span>
						</label>
					{/each}
					<label class="flex cursor-pointer items-start gap-3 rounded-xl border border-dashed p-3 text-sm transition-colors {levelSantriMode === 'baru' ? 'border-brand-400 bg-brand-400/5' : 'border-neutral-300 dark:border-neutral-700/80'}">
						<input type="radio" name="kelas-tujuan" checked={levelSantriMode === "baru"} onchange={() => { levelSantriMode = "baru"; levelSantriKelasId = null; }} class="mt-0.5 text-brand-600 focus:ring-gold-500" />
						<span class="min-w-0">
							<span class="block font-medium text-neutral-900 dark:text-white">Buat kelas baru level {namaLevel(levelSantriTujuan)}</span>
							<span class="block text-xs text-neutral-500">Jadwal, jenis kelamin, frekuensi, dan angkatan sama dengan kelas ini. Guru di-assign setelahnya.</span>
						</span>
					</label>
				</div>
				{#if kelasTujuanLevel.length === 0}
					<p class="mt-2 text-xs text-neutral-500">Belum ada kelas aktif level {namaLevel(levelSantriTujuan)} untuk jenis kelamin ini.</p>
				{/if}
			{/if}

			<div class="mt-5 flex items-center gap-3">
				<button onclick={() => (levelSantriModal = { open: false, santriIds: [] })} class="flex-1 px-4 py-2.5 rounded-xl border border-neutral-300 dark:border-neutral-700/80 text-sm font-medium text-neutral-700 dark:text-neutral-300 hover:bg-neutral-100 dark:hover:bg-neutral-800 transition-colors">Batal</button>
				<button onclick={submitLevelSantri} disabled={!levelSantriTujuan || (levelSantriMode === "kelas" && !levelSantriKelasId) || isLevelSantriLoading} class="flex-1 px-4 py-2.5 rounded-xl bg-brand-700 hover:bg-brand-800 text-white font-semibold transition-all dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400 disabled:opacity-50 disabled:cursor-not-allowed text-sm">
					{isLevelSantriLoading ? "Memproses..." : "Ganti Level"}
				</button>
			</div>
		</div>
	</div>
{/if}
