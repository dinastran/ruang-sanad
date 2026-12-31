# Akses AI Agent (MCP)

AI agent (Claude, ChatGPT, Hermes, dan client MCP lain) terhubung ke dashboard Ruang Sanad lewat endpoint **`/mcp`**.
Aksesnya mengikuti **role** pemilik token. Bawaannya hanya membaca, tanpa nomor HP, email, dan domisili. Dua izin bisa dicentang saat membuat token atau menghubungkan:

- **Izin menulis**: hanya tindakan yang bisa dikoreksi (lihat "Batas wewenang").
- **Izin kontak**: nama lengkap, nomor WA, dan domisili ikut terkirim ke penyedia AI.

## Ringkasan teknis

| Bagian | Isi |
|---|---|
| Endpoint | `POST https://<domain>/mcp` (MCP Streamable HTTP, JSON, tanpa SSE, stateless) |
| Login | OAuth (claude.ai, ChatGPT, Gemini) atau header `Authorization: Bearer rsai_…` (token pribadi dari menu **Akses AI**) |
| Hak akses | Role user dibaca ulang dari database di setiap request. Role diturunkan → akses langsung hilang |
| Data kontak | Tanpa izin kontak: tidak disertakan, ditambah sensor otomatis untuk nomor HP/email/link WhatsApp di teks |
| Data kontak guru | `detail_guru` memberi no WA, email, tanggal lahir, status nikah, domisili, dan link foto profil guru (`foto_profil_url`) hanya untuk token berizin kontak |
| Selalu tertutup | Voice note, foto (selain foto profil guru di atas), berkas dokumen dan rekaman bacaan guru (hanya daftarnya), token link absensi dan ijazah, rekening, link Zoom, dan nominal ujroh/komisi per guru; juga untuk token berizin kontak |
| Audit | Setiap pemanggilan tool tercatat di tabel `ai_audit_log` (siapa, tool apa, argumen, berhasil/gagal, durasi). Isi jawaban tidak disimpan |
| Batas | 120 request/menit per token, token maks. 5 aktif per user, masa berlaku 1–365 hari |

Kode utama:

- `app/handlers/mcp.go` — protokol MCP (initialize, tools/list, tools/call, ping)
- `app/handlers/ai_akses.go` + `frontend/src/pages/app/AksesAI.svelte` — halaman buat/cabut token
- `app/services/ai_agent.go`, `ai_agent_tools.go` — pemanggilan tool, pembatasan role, ambang "perlu perhatian"
- `app/services/ai_agent_*.go` — tool per kelompok menu
- `app/services/ai_agent_cakupan.go` — peta setiap menu ke tool-nya, atau alasan tidak ada (`AICakupanMenu`)
- `app/services/ai_agent_instruksi.go` — petunjuk yang dikirim ke AI saat terhubung
- `app/services/ai_redact.go` — sensor data kontak
- `app/services/ai_token.go` — token (hanya hash SHA-256 yang disimpan)
- `app/queries/ai_agent.go`, `ai_token.go` — query read-only
- `migrations/0065_create_ai_tokens_table.sql`, `0066_create_ai_audit_log_table.sql`

## Setting saat deploy (sekali saja)

1. Deploy seperti biasa. Migrasi 0065 dan 0066 jalan otomatis saat aplikasi start.
2. Tambahkan di `.env` server (disarankan):
   ```
   APP_URL=https://dashboard.ruangsanad.com
   ```
   Dipakai untuk link balik ke dashboard di jawaban AI. Kalau kosong, alamat diambil dari request.
3. Kalau memakai Cloudflare: pastikan **Bot Fight Mode / WAF** tidak menantang (challenge) request `POST /mcp`.
   AI agent bukan browser, jadi tidak bisa menyelesaikan challenge. Bila perlu buat rule *Skip* untuk path `/mcp`.

## Setting per staf

1. Login dashboard → menu **Administrasi → Akses AI**.
2. Isi nama token (mis. "Claude Desktop laptop"), pilih masa berlaku, klik **Buat token**. Salin token — hanya tampil sekali.
3. Pasang di aplikasi AI (contoh juga tersedia di halaman Akses AI, token sudah terisi):

**Claude Desktop** — Settings → Developer → Edit Config (`claude_desktop_config.json`), butuh Node.js:
```json
{
  "mcpServers": {
    "ruang-sanad": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "https://dashboard.ruangsanad.com/mcp", "--header", "Authorization:${RS_AUTH}"],
      "env": { "RS_AUTH": "Bearer rsai_TOKEN_ANDA" }
    }
  }
}
```

**Claude Code**:
```
claude mcp add --transport http ruang-sanad https://dashboard.ruangsanad.com/mcp \
  --header "Authorization: Bearer rsai_TOKEN_ANDA"
```

**Hermes Agent** (`~/.hermes/config.yaml`; format bisa berbeda antar versi Hermes):
```yaml
mcp_servers:
  ruang_sanad:
    url: "https://dashboard.ruangsanad.com/mcp"
    headers:
      Authorization: "Bearer rsai_TOKEN_ANDA"
```

**claude.ai (web), ChatGPT, dan Gemini**: pakai custom connector dengan URL `/mcp`, lalu login dan pilih **Izinkan** (OAuth, tanpa token). Kosongkan Client ID/Secret; aplikasi mendaftar sendiri. Langkahnya ada di halaman Akses AI.

Catatan Gemini: alamat kembali Google (`https://oauth-redirect.googleusercontent.com`, `-sandbox`, `-test`, hanya path `/r/…` dan `/a/…`) sudah diizinkan di kode, tidak perlu diubah di `OAUTH_REDIRECT_HOSTS`. Sesuai panduan Google, refresh token koneksi Gemini tidak dirotasi: token yang sama diperpanjang 30 hari tiap dipakai. Koneksi tetap bisa dicabut kapan saja di halaman Akses AI.

## Tool per menu

Role yang boleh memakai sebuah tool sama dengan role yang boleh membuka menunya. Tool tulis juga butuh izin menulis.
Daftar yang berlaku untuk satu koneksi selalu bisa dilihat lewat tool `panduan_dashboard` (istilah, menu, tool, dan menu yang tidak dibuka).

| Menu | Tool baca | Tool tulis |
|---|---|---|
| Dashboard | `ringkasan_kondisi` |  |
| Analisis Santri | `analitik_santri` |  |
| Data Santri | `cari_santri`, `daftar_santri`, `detail_santri`, `rekap_alasan_nonaktif` |  |
| Kelas | `daftar_kelas`, `detail_kelas`, `kelas_perlu_perhatian`, `tren_program` |  |
| Kelas per Guru | `kelas_per_guru` |  |
| Todo Admin Kelas | `todo_admin_kelas` | `putuskan_izin`, `tinjau_kirim_gagal`, `kirim_ulang_pesan_gagal`, `kirim_rapor_sekarang` |
| Tindak Lanjut Alpa | `tindak_lanjut_alpa` | `selesaikan_tindak_lanjut_alpa` |
| Jadwal Penawaran | `jadwal_penawaran` |  |
| Onboarding | `ringkasan_onboarding`, `daftar_onboarding` |  |
| Kuota Kelas Onboarding | `kuota_kelas_onboarding` |  |
| Ijazah Program | `ijazah_program` |  |
| Sapa Mahasantri | `ringkasan_sapa`, `temuan_sapa` | `selesaikan_temuan_sapa`, `ubah_opt_out_santri` |
| Pengingat Kelas | `status_pesan_otomatis` |  |
| Riayah Santri | `ringkasan_riayah`, `santri_perlu_tindak_lanjut`, `rapor_riayah_santri`, `cari_catatan` | `tambah_catatan_riayah`, `catat_kontak_riayah` |
| Pusat CRM / Daftar Lead | `daftar_lead`, `detail_lead`, `referensi_crm` | `simpan_analisis_lead`, `tambah_label_lead`, `buat_label_lead`, `ubah_tahap_lead`, `tugaskan_lead`, `set_sumber_lead` |
| Prioritas Lead | `prioritas_lead` | `keluarkan_prioritas_lead`, `kembalikan_prioritas_lead`, `selesaikan_handoff_lead` |
| Follow-up | `antrean_followup`, `daftar_kandidat_followup` | `usulkan_followup` |
| Analisis CRM | `analisis_crm`, `closing_penanganan` |  |
| Laporan Leads | `laporan_funnel` |  |
| Sumber Lead | `daftar_sumber_lead` | `buat_sumber_lead`, `ubah_sumber_lead`, `tambah_teks_pemicu`, `hapus_teks_pemicu`, `cocokkan_ulang_sumber_lead` |
| Program | `daftar_program`, `detail_program` | `buat_sesi_program`, `ubah_sesi_program`, `catat_hadir_program` |
| Link Pendaftaran | `link_pendaftaran` |  |
| Affiliate | `ringkasan_affiliate` |  |
| Performa Iklan | `performa_iklan`, `atribusi_iklan` | `petakan_kampanye_iklan` |
| Meta CAPI | `status_meta_capi` |  |
| Broadcast WhatsApp | `referensi_broadcast`, `cek_audiens_broadcast`, `daftar_broadcast`, `laporan_broadcast`, `daftar_media_broadcast` | `buat_draf_broadcast`, `ubah_draf_broadcast`, `buat_rangkaian_followup`, `rencana_kampanye_broadcast`, `ajukan_broadcast`, `tarik_pengajuan_broadcast`, `hapus_draf_broadcast`, `kirim_tes_broadcast`, `jeda_broadcast` |
| Keuangan | `rekap_tunggakan` |  |
| Daftar Tagihan | `daftar_tagihan` |  |
| Ujroh Guru | `rekap_ujroh` |  |
| Laporan Keuangan | `laporan_keuangan` |  |
| Dashboard Koordinator | `guru_perlu_perhatian`, `daftar_agenda_koordinator` |  |
| Data Guru | `daftar_guru`, `detail_guru` |  |
| Monitoring Kelas | `monitoring_kelas` | `tambah_catatan_monitoring` |
| Kunjungan Kelas | `kunjungan_kelas` | `buat_jadwal_kunjungan`, `ubah_jadwal_kunjungan`, `tambah_tindak_lanjut_kunjungan`, `ubah_status_tindak_lanjut_kunjungan` |
| Pembinaan | `daftar_agenda_koordinator` | `buat_pembinaan`, `ubah_pembinaan` |
| Rapat Guru | `daftar_agenda_koordinator` | `buat_rapat`, `ubah_rapat` |
| Riwayat Absensi Guru | `riwayat_absensi_guru` |  |
| Penilaian TSI | `rekap_tsi` |  |
| Todo Koordinator | `daftar_agenda_koordinator` | `buat_todo_koordinator`, `ubah_todo_koordinator` |
| Template WA Koordinator | `daftar_agenda_koordinator` | `buat_template_wa`, `ubah_template_wa` |
| Produk & CRM | `daftar_produk_crm` | `buat_produk_crm`, `ubah_produk_crm` |
| Pesanan Produk | `pesanan_produk` |  |

Menu yang sengaja tidak punya tool dicatat beserta alasannya di `AICakupanMenu`, misalnya kotak masuk Sapa, daftar kontak impor, integrasi WhatsApp, dan kelola pengguna.

### Batas wewenang

AI tidak bisa membalas WhatsApp, menyetujui broadcast atau follow-up, memverifikasi pembayaran, mengubah won/lost, mengonversi lead jadi santri, mengubah tagihan/ujroh/komisi, menyetujui ijazah, mengisi nilai kunjungan atau TSI, dan menghapus data.
Pengecualian yang sudah ada: mengirim ulang pesan sistem yang gagal, mengirim rapor bulan lalu ke satu santri, tes broadcast ke nomor tes, dan menghapus draf broadcast buatan AI yang belum disetujui.

### Menambah tool untuk fitur baru

Ikuti bagian "Tool MCP" di `AGENTS.md`. Tes `routes/mcp_cakupan_test.go` gagal bila ada halaman baru yang belum punya tool atau alasan.

Setiap prioritas di `ringkasan_kondisi` membawa field `rincian` yang menyebut tool + argumen untuk melihat nama-nama di balik angkanya
(mis. "Santri aktif belum punya kelas aktif" → `daftar_santri {status: aktif, tanpa_kelas_aktif: true}`).

Role `guru` dan `user` belum mendapat akses (data guru dibatasi ke kelasnya sendiri; belum dimodelkan).

## Ambang "perlu perhatian" (bisa diubah)

Diatur di `DefaultAIAmbang` (`app/services/ai_agent.go`). Penanda santri memakai ambang riayah yang sudah ada (`app/services/riayah_santri.go`) supaya AI sama dengan halaman Riayah Santri.

| Ambang | Nilai awal |
|---|---|
| Kehadiran kelas 30 hari minimal | 70% (minimal 5 absensi tercatat) |
| Kelas tanpa pertemuan selesai | 14 hari |
| Porsi santri berpenanda di kelas/guru | ≥ 30% (minimal 2 santri) |
| Nilai TSI minimal | 70 ("Perlu Pembinaan") |
| Kehadiran pembinaan + rapat guru (90 hari) | 75% |
| Tunggakan dianggap prioritas | telat ≥ 30 hari |

## Keterbatasan yang perlu diketahui

- **Data kosong ≠ kondisi baik/buruk.** Kalau absensi/pembayaran tidak diinput, AI membacanya sebagai penurunan.
- **Tren program memakai level/tipe santri saat ini**, bukan riwayat perpindahan.
- **Petunjuk koneksi bisa terpotong.** Satu client Claude yang diuji hanya meneruskan sekitar 4.000 byte pertama. Aturan jawab dan batas wewenang ditaruh dalam 3.500 byte pertama; sisanya ada di `panduan_dashboard`.
- **Pencarian catatan** memakai pencocokan kata (semua kata harus ada), bukan pencarian makna.
- **Rekomendasi AI adalah interpretasi.** Hasil tool selalu menyertakan link dashboard untuk dicek.
- Nama santri/guru tetap terkirim ke penyedia AI (Anthropic/OpenAI/dll.) — pastikan sesuai kebijakan privasi lembaga (UU PDP).

## Cabut akses

- Staf: menu **Akses AI** → **Cabut** pada token.
- Super admin: ubah role user (mis. ke `user`) → semua tokennya langsung tidak berlaku.
