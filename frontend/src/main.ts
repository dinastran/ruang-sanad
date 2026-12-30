import { createInertiaApp, router } from "@inertiajs/svelte";
import { kirimUser, mulaiPWA } from "./lib/pwa.svelte";
import GuruDashboard from "./pages/guru/Dashboard.svelte";
import GuruKelasList from "./pages/guru/KelasList.svelte";
import GuruKelasDetail from "./pages/guru/KelasDetail.svelte";
import GuruPertemuanMulai from "./pages/guru/PertemuanMulai.svelte";
import GuruPertemuanSelesai from "./pages/guru/PertemuanSelesai.svelte";
import GuruRekapAbsensi from "./pages/guru/RekapAbsensi.svelte";
import GuruTSI from "./pages/guru/TSISaya.svelte";

const APP_NAME = "Ruang Sanad";
const DEFAULT_DESC =
	"Sistem pengelolaan mahasantri Ruang Sanad — pendaftaran, pembagian kelas, jadwal, dan laporan keuangan.";

// Per-page browser tab title (component name -> label).
const PAGE_TITLES: Record<string, string> = {
	"auth/Login": "Masuk",
	"app/LeadPrograms": "Program CRM",
	"app/LeadProgramDetail": "Program CRM",
	"app/IjazahPrograms": "Ijazah Program",
	"app/IjazahProgramDetail": "Ijazah Program",
	"public/HadirProgram": "Absensi",
	"public/IjazahProgram": "Data Ijazah",
	"oauth/Authorize": "Hubungkan Aplikasi AI",
	"auth/Register": "Daftar",
	"auth/ForgotPassword": "Lupa Password",
	"auth/ResetPassword": "Reset Password",
	"app/Dashboard": "Dashboard",
	"app/SantriAnalytics": "Analisis Santri",
	"app/SantriList": "Data Santri",
	"app/Leads": "Daftar Lead",
	"app/LeadHome": "Pusat CRM",
	"app/LeadDetail": "Detail Lead",
	"app/LeadDashboard": "Analisis CRM",
	"app/LeadPriorities": "Prioritas Lead Aktif",
	"app/LeadLaporan": "Laporan Leads",
	"app/LeadFollowups": "Follow-up Leads",
	"app/IntegrasiWhatsApp": "Integrasi WhatsApp",
	"app/IntegrasiAPI": "Integrasi API",
	"app/SantriForm": "Form Santri",
	"app/PerluDilengkapi": "Perlu Dilengkapi",
	"app/KelasList": "Daftar Kelas",
	"app/KelasDetail": "Detail Kelas",
	"app/MasterData": "Data Master",
	"app/Keuangan": "Keuangan",
	"app/LaporanKeuangan": "Laporan Keuangan",
	"keuangan/Dashboard": "Dashboard Tagihan",
	"keuangan/Tagihan": "Daftar Tagihan",
	"keuangan/DetailTagihan": "Detail Tagihan",
	"keuangan/Ujroh": "Ujroh Guru",
	"app/ImportCSV": "Import CSV",
	"app/tasbih/Index": "Tasbih",
	"app/tasbih/Dashboard": "Dashboard Tasbih",
	"app/Profile": "Profil",
	"app/UploadTest": "Upload",
	"admin/Users": "Kelola User",
	"guru/Dashboard": "Dashboard Guru",
	"guru/KelasList": "Kelas Saya",
	"guru/KelasDetail": "Detail Kelas",
	"guru/PertemuanMulai": "Mulai Pertemuan",
	"guru/PertemuanSelesai": "Selesai Pertemuan",
	"guru/RekapAbsensi": "Rekap Absensi",
	"guru/TSISaya": "Nilai TSI",
	"guru/Kunjungan": "Hasil Kunjungan",
	"guru/KunjunganDetail": "Hasil Kunjungan",
	"koordinator/Dashboard": "Dashboard Koordinator",
	"koordinator/MonitoringKelas": "Monitoring Kelas",
	"koordinator/GuruList": "Data Guru",
	"koordinator/GuruDetail": "Detail Guru",
	"koordinator/Pembinaan": "Pembinaan",
	"koordinator/PembinaanAbsen": "Absensi Pembinaan",
	"koordinator/Rapat": "Rapat Guru",
	"koordinator/RapatAbsen": "Absensi Rapat",
	"koordinator/RiwayatAbsensi": "Riwayat Absensi Guru",
	"koordinator/Kunjungan": "Kunjungan Kelas",
	"koordinator/KunjunganDetail": "Detail Kunjungan",
	"koordinator/Kalam": "Kalam Bersanad",
	"koordinator/KalamShare": "Share Kalam",
	"koordinator/WaTemplate": "Template WA",
	"koordinator/TSIRekap": "Rekap TSI",
	"koordinator/TSIPenilaian": "Penilaian TSI",
	"koordinator/Todo": "Todo Koordinator",
};

// Per-page meta description.
const PAGE_DESC: Record<string, string> = {
	"auth/Login": "Masuk ke dashboard pengelolaan mahasantri Ruang Sanad.",
	"auth/Register": "Buat akun untuk mengakses dashboard Ruang Sanad.",
	"auth/ForgotPassword": "Atur ulang kata sandi akun Ruang Sanad Anda.",
	"auth/ResetPassword": "Setel kata sandi baru untuk akun Ruang Sanad.",
	"app/Dashboard": "Ringkasan santri, kelas, dan keuangan Ruang Sanad.",
	"app/SantriAnalytics": "Analisis demografi, pertumbuhan, dan status santri Ruang Sanad.",
	"app/SantriList": "Kelola dan cari data mahasantri Ruang Sanad.",
	"app/SantriForm": "Tambah atau perbarui data mahasantri.",
	"app/PerluDilengkapi": "Santri yang data kelasnya perlu dilengkapi.",
	"app/KelasList": "Daftar kelas beserta kapasitas dan jadwalnya.",
	"app/KelasDetail": "Detail kelas, guru, dan daftar santri.",
	"app/MasterData": "Kelola angkatan, level, kode kelas, jadwal, dan guru.",
	"app/Keuangan": "Catat infaq bulanan dan status pembayaran santri.",
	"app/LaporanKeuangan": "Rekap pembayaran, infaq, dan santri tidak lanjut.",
	"keuangan/Dashboard": "Ringkasan kolektibilitas dan tagihan SPP Ruang Sanad.",
	"keuangan/Tagihan": "Daftar, pelunasan, dan tindak lanjut tagihan SPP.",
	"keuangan/DetailTagihan": "Rincian tagihan dan riwayat tindak lanjut SPP.",
	"keuangan/Ujroh": "Rekap dan pembayaran ujroh guru per bulan.",
	"app/ImportCSV": "Impor data santri massal dari berkas CSV.",
	"app/tasbih/Index": "Tasbih digital untuk dzikir harian.",
	"app/tasbih/Dashboard": "Progres, riwayat, dan pencapaian dzikir harian.",
	"app/Profile": "Kelola profil dan kata sandi akun Anda.",
	"admin/Users": "Kelola pengguna dan peran akses aplikasi.",
	"guru/Dashboard": "Ringkasan kelas dan aktivitas mengajar.",
	"guru/KelasList": "Daftar kelas yang diajar.",
	"guru/KelasDetail": "Detail kelas, santri, dan absensi.",
	"guru/PertemuanMulai": "Mulai pertemuan baru.",
	"guru/PertemuanSelesai": "Catat absensi dan selesaikan pertemuan.",
	"guru/RekapAbsensi": "Rekap absensi santri per kelas.",
	"guru/TSISaya": "Nilai TSI santri.",
	"koordinator/Dashboard": "Pengelolaan guru, penilaian TSI, dan monitoring aktivitas.",
	"koordinator/MonitoringKelas": "Pantau pelaksanaan kelas, kehadiran, dan tindak lanjut sesi belajar.",
	"koordinator/RiwayatAbsensi": "Rekap kehadiran guru pada pembinaan, rapat, dan kunjungan kelas.",
};

function applyMeta(component?: string) {
	const label = component ? PAGE_TITLES[component] : undefined;
	document.title = label ? `${label} — ${APP_NAME}` : `${APP_NAME} — Pengelolaan Mahasantri`;

	const desc = (component && PAGE_DESC[component]) || DEFAULT_DESC;
	let meta = document.querySelector('meta[name="description"]');
	if (!meta) {
		meta = document.createElement("meta");
		meta.setAttribute("name", "description");
		document.head.appendChild(meta);
	}
	meta.setAttribute("content", desc);
}

// PWA Tasbih: service worker + ajakan pasang (event install bisa datang lebih awal).
mulaiPWA();

createInertiaApp();

// Initial title from the server-rendered page payload.
try {
	const el = document.querySelector("script[data-page]");
	if (el?.textContent) {
		const page = JSON.parse(el.textContent);
		applyMeta(page.component);
		kirimUser(page.props?.user?.id);
	}
} catch {
	/* ignore malformed payload */
}

// Update title/description on every Inertia navigation.
router.on("navigate", (event: unknown) => {
	const detail = (event as CustomEvent<{ page?: { component?: string; props?: { user?: { id?: number } } } }>)?.detail;
	applyMeta(detail?.page?.component);
	kirimUser(detail?.page?.props?.user?.id);
});
