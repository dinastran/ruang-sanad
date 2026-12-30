# Tool MCP untuk fitur baru dan aturan bawaan

Status: disetujui 30 Des 2026 (hak AI, batas data ujroh, dan cara penjagaan dipilih pemilik lewat pertanyaan pilihan).

## Tujuan

AI yang tersambung ke dashboard (Claude, ChatGPT, Hermes) bisa membaca semua fitur yang ada sekarang, dan setiap fitur baru otomatis ditagih tool MCP-nya, bukan menunggu diminta.

## Keadaan sebelumnya

- 85 tool untuk super admin, tetapi 14 fitur yang lebih baru belum punya tool: closing CS AI vs Admin, program pendek, ijazah program, link pendaftaran, affiliate, monitoring kelas, kunjungan kelas, rekap TSI, riwayat absensi guru, kelas per guru, ujroh, laporan keuangan, analitik santri, dan pesan otomatis.
- Petunjuk server (`Instructions`) panjangnya 8.504 byte untuk super admin. Client Claude memotongnya di sekitar 4.000 byte, jadi "Aturan menjawab" (mulai byte 4.656) tidak pernah sampai ke AI.

## Keputusan pemilik

1. Hak AI: semua fitur bisa dibaca. Tulis hanya yang bisa dikoreksi: sesi dan kehadiran program, jadwal dan tindak lanjut kunjungan, catatan monitoring, keluarkan/kembalikan lead dari prioritas, tandai handoff selesai. Kirim WA, uang, verifikasi bayar, setujui ijazah, dan hapus data tetap manusia.
2. Ujroh: total per bulan saja, tanpa nominal per guru, hanya untuk role yang bisa membuka menu Ujroh.
3. Penjagaan: aturan tertulis di `AGENTS.md` dan tes otomatis yang juga jalan di pull request.

## Pendekatan yang dipertimbangkan

| Pendekatan | Untung | Rugi |
|---|---|---|
| Satu tool umum "baca halaman X" | Tidak perlu menambah tool | Semua isi halaman ikut keluar (nomor HP, token link pribadi, rekening); AI sulit memilih |
| Tool per fitur, dirakit dari layanan yang sama dengan halamannya (**dipilih**) | Aturan dan angka sama dengan halaman; isi dipilih satu per satu | Perlu ditulis per fitur |
| Aturan tertulis saja | Paling murah | Mudah terlewat; inilah yang terjadi sekarang |

## Tool baru

Baca:

| Tool | Halaman | Role |
|---|---|---|
| `panduan_dashboard` | Istilah dan peta menu ke tool | semua role yang punya akses AI |
| `closing_penanganan` | Closing CS AI vs Admin | super_admin, keuangan, cs |
| `daftar_program`, `detail_program` | Program | super_admin, keuangan, cs |
| `ijazah_program` | Ijazah Program | super_admin, admin_kelas, cs |
| `link_pendaftaran` | Link Pendaftaran | super_admin, keuangan, cs |
| `ringkasan_affiliate` | Affiliate | super_admin, keuangan |
| `monitoring_kelas` | Monitoring Kelas | super_admin, koordinator_guru |
| `kunjungan_kelas` | Kunjungan Kelas | super_admin, koordinator_guru |
| `rekap_tsi` | TSI | super_admin, koordinator_guru |
| `riwayat_absensi_guru` | Riwayat Absensi | super_admin, koordinator_guru |
| `kelas_per_guru` | Kelas > Per Guru | super_admin, admin_kelas |
| `analitik_santri` | Analitik Santri | super_admin, admin_kelas |
| `pesanan_produk` | Pesanan Produk | super_admin, admin_kelas |
| `status_pesan_otomatis` | Pengingat dan Rapor Otomatis | super_admin, admin_kelas |
| `rekap_ujroh` | Ujroh | super_admin, admin, keuangan |
| `laporan_keuangan` | Laporan Keuangan | super_admin, keuangan |

Tulis: `buat_sesi_program`, `ubah_sesi_program`, `catat_hadir_program`, `keluarkan_prioritas_lead`, `kembalikan_prioritas_lead`, `selesaikan_handoff_lead`, `buat_jadwal_kunjungan`, `ubah_jadwal_kunjungan`, `tambah_tindak_lanjut_kunjungan`, `ubah_status_tindak_lanjut_kunjungan`, `tambah_catatan_monitoring`.

Diperluas: `prioritas_lead` (lead yang dikeluarkan, ringkasan handoff), `daftar_lead` (saring per penanganan), `daftar_agenda_koordinator` (Kalam Bersanad).

## Aturan isi

- Tidak pernah keluar, juga untuk token dengan izin kontak: token link absensi, token link ijazah, rekening affiliate, link Zoom, dan path foto/bukti.
- Nama lengkap calon santri, nomor, dan domisili hanya untuk token dengan izin kontak.
- Komisi affiliate bertipe guru hanya masuk total, tidak per orang. Alasannya sama dengan ujroh: dibayar lewat ujroh.
- Tool baca tidak mengubah data. Halaman Program dan Ijazah menempatkan peserta ke kelas dan menandai lulus saat dibuka; tool-nya memakai jalur baca tanpa langkah itu. Pengecualian: `monitoring_kelas` membuat baris jadwal rutin seperti halamannya, karena tanpa itu jadwal yang belum pernah dibuka tidak terlihat.
- AI hanya menjadwalkan kunjungan (dijadwalkan, ditunda, batal). Nilai rubrik, status terlaksana, dan kirim ke guru tetap Koordinator.

## Petunjuk server

Aturan menjawab dan batas wewenang pindah ke depan dan muat dalam 3.500 byte pertama untuk setiap role; istilah menyusul setelahnya dan juga tersedia lewat `panduan_dashboard`. Ada tes untuk batas ini.

## Penjagaan

`app/services/ai_agent_cakupan.go` mencatat setiap menu: nama tool-nya, atau alasan kenapa tidak ada. Tes di `routes/` membaca daftar halaman yang benar-benar terdaftar dan gagal bila:

- ada halaman baru di `/app` atau `/admin` yang belum tercatat;
- catatan menyebut tool yang tidak ada, atau halaman yang sudah dihapus;
- ada tool yang tidak tercatat di menu mana pun.

Keterbatasan: tambahan kecil di dalam menu lama (tab, kolom, tombol) tidak tertangkap tes. Itu tetap mengandalkan aturan tertulis di `AGENTS.md`.

## Tidak dikerjakan

Kirim WA, uang, verifikasi bayar, setujui ijazah, hapus data, nominal per guru, tool untuk role guru dan user, dan perubahan tampilan dashboard selain teks.
