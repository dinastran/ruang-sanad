# PRD — Riayah Mahasantri oleh Admin Kelas, Otomatis lewat GOWA

| Metadata | Keterangan |
|---|---|
| Status | **DISETUJUI** pemilik produk (5 Des 2026); implementasi bertahap per fase. Fase 1 (mesin kirim bersama + API key + W-01 GOWA) dan Fase 2 (pengingat pertemuan + link Zoom) **terimplementasi** di branch `claude/blissful-fermat-158zg7`, belum diuji runtime dengan GOWA sungguhan. Fase 3 (usulan izin dari balasan santri, Todo Admin Kelas `/app/kelas/todo`, tindakan kirim gagal/tidak pasti F-07) **terimplementasi** di branch `claude/riayah-fase-3-izin-todo`. Fase 4 (rapor bulanan otomatis, kontak `percakapan`, batas 45 hari, cakupan kontak Admin Kelas) **terimplementasi** di branch `claude/riayah-fase-4-rapor-kontak`; rapor mati secara bawaan. Fase 5 (guru baca saja, riayah di `/app/riayah`, koordinator & MCP tanpa kriteria cakupan riayah guru, tombol opt-out rapor) **terimplementasi** di branch `claude/riayah-fase-5-guru`. Penutup (opt-out pengingat, rapor disebar tgl 1–10) juga di `claude/riayah-fase-5-guru`. Ceklis per butir: §15. |
| Tanggal | 5 Desember 2026 |
| Repo utama | `dinastran/ruang-sanad` (Dashboard) |
| Repo pendamping | `ruangsanadindonesia-art/go-whatsapp-web-multidevice` (GOWA). MVP cukup konfigurasi API key; satu perubahan kecil GOWA disarankan (§7.9). |
| Baseline | Dashboard `7ebb7ba`, GOWA `de5f883` |
| PRD terkait | [Integrasi WhatsApp Dashboard–GOWA](./prd-integrasi-whatsapp-dashboard-gowa-mcp.md) (arah `wa_outbox` per channel device), [CRM Leads CS AI](./prd-crm-leads-cs-ai.md) (pemilik channel `bridge_cs`) |
| Bukti | Pembacaan source code kedua repo + data produksi via MCP Dashboard per 2026-12-05 12:38 WIB. Belum ada uji runtime. |

**Istilah status:** **ADA** = sudah ada di kode `main`. **BARU** = dibuat oleh PRD ini. **KEPUTUSAN PEMILIK** = diputuskan pemilik produk dalam diskusi 5 Des 2026. **KEPUTUSAN PERANCANG** = diputuskan perancang; boleh dikoreksi pemilik.

---

## 1. Masalah dan alasan

Riayah (pendampingan santri: sapaan, catatan, rapor bulanan) saat ini adalah tugas guru. Guru tidak menjalankannya. Penyebab menurut pemilik: sebagian besar guru tidak cakap teknologi dan sulit dilatih.

Data produksi mendukung ini (MCP `ringkasan_kondisi`, 2026-12-05):

| Indikator | Nilai |
|---|---|
| Santri aktif | 870 (231 kelas aktif, 48 guru aktif) |
| Cakupan riayah guru teratas yang ditandai | 0% (mis. guru 41 santri, 0 pernah disapa) |
| Rapor bulanan periode 2026-11 terkirim | 0 dari 870 |
| Santri berpenanda riayah | 815 |
| Guru ditandai "perlu perhatian" | 46, sebagian besar karena cakupan riayah < 50% |

**Keputusan:** riayah dipindahkan ke **Admin Kelas** (karyawan) sebagai daftar tugas, dan bagian yang bisa diotomatiskan dikirim otomatis lewat GOWA. Guru **tidak lagi mengisi apa pun** untuk riayah (KEPUTUSAN PEMILIK, opsi a). Guru tetap mengisi absensi dan progres materi saat menutup pertemuan, karena itu bagian dari proses mengajar, bukan riayah.

Fitur baru yang ikut diminta: **pengingat kelas otomatis ke setiap mahasantri sebelum setiap pertemuan**, dikirim japri (pesan pribadi).

## 2. Kondisi sekarang (ADA)

| Bagian | Lokasi | Catatan |
|---|---|---|
| Catatan riayah | `catatan_riayah`; `app/services/riayah.go`, `riayah_santri.go`; route `/guru/riayah`, `/guru/santri/:sid/*` | Ditulis guru (juga admin_kelas/super_admin). |
| Kontak riayah | `riayah_kontak` (`jenis` sapa/rapor/sapa_otomatis) | Guru mencatat manual setelah buka link `wa.me`. Sapa Mahasantri mencatat `sapa_otomatis`. |
| Penanda riayah | `RiayahSantriService.ListPerhatian` (`riayah_santri.go`) | Kehadiran (merah), kontak (oranye), progres (kuning). |
| Rapor bulanan | `RiayahSantriService.GetRapor` | Angka dari absensi + progres; **wajib pesan pribadi guru ≥ 20 karakter** (`riayahPesanRaporMinimal`); dikirim guru via `wa.me`. |
| Tindak lanjut alpa | `riayah_tindak_lanjut.go`; `/app/kelas/tindak-lanjut-alpa` | Sudah milik Admin Kelas. |
| Sapa Mahasantri | `app/services/sapa*.go`; tabel `sapa_*` (migrasi 0151–0159); `/app/sapa-mahasantri` | Antrean sapaan harian berprioritas, template, kuota (default 10/hari), jendela jam, jeda acak, opt-out, nomor uji; kotak masuk dari webhook GOWA; draf balasan Hermes; analisis percakapan; dashboard; tool MCP. |
| Worker Sapa | `startSapaWorker` (`cmd/laju-go/main.go:575-582`) | Ticker 1 menit, maksimal 1 pesan per tick (≤ 60/jam). |
| Pengiriman Sapa | `GowaSender` (`sapa.go:74-110`) | **Basic Auth** ke `POST /send/message` + `X-Device-Id`. Tanpa idempotency. Timeout 30 dtk dianggap gagal lalu diulang tiap 5 menit sampai 3x → **risiko pesan ganda**. |
| Jadwal pertemuan | `jadwal_pertemuan`, `kelas_jadwal_rutin`; `JadwalPertemuanService` | Status `dijadwalkan`/batal; reschedule, badal. Kejadian (occurrence) dari jadwal rutin **dibuat malas** (`EnsureRoutineOccurrences`) saat halaman dibuka/monitoring koordinator. |
| Absensi | `absensi(pertemuan_id, santri_id, status)` UNIQUE, default `hadir` | Ditulis **sekaligus saat guru menutup pertemuan** dari form guru (`pertemuan.go:194-231`, `CreateOrUpdateAbsensi`). `start()` tidak membuat baris absensi. Tidak ada penanda apakah guru mengubah nilai default. |
| Antrean WA bisnis | `wa_outbox` (migrasi 0076); `WAOutboxService` | Hanya channel `bridge_cs` (follow-up lead CS). Worker CS memfilter `channel = 'bridge_cs'`. |
| Device mapping | `crm_settings.gowa_devices` | Default `{"admin_kelas":"admin-kelas", ...}`. |
| GOWA private API | GOWA `src/cmd/private_api_*.go`; `docs/private-api-keys.md` | `POST /api/v1/messages`, Bearer key terikat **satu device**, `Idempotency-Key` wajib, batas 30 kirim/menit per key, `GET /api/v1/messages/{request_id}`, `GET /api/v1/devices/{id}/status`. Teks saja. Sukses → HTTP 200 `state: SENT`. **Error kirim apa pun (termasuk device putus) → HTTP 202 `state: UNCERTAIN`, dan status itu final** (`private_api_routes.go:170-198`); kirim ulang dengan key sama mengembalikan status tersimpan + `replayed: true`. **Key kedaluwarsa 90 hari** (`private_api_keys.go:164`); idempotency dan `GET /messages/{id}` berlaku per key. |
| Metrik guru | `ai_agent_tools.go:1006` (`GuruCoverageRiayahMin` = 50%), `RiayahSantriService.MonitoringGuru` | Guru ditandai bila cakupan riayah < 50%. |

**Data Sapa 5 hari pertama (1–5 Des 2026):** 50 sapaan → 410 pesan santri masuk → 386 balasan Admin; 60% santri membalas; median waktu balas 3,6 menit. Artinya **beban kerja Admin ditentukan oleh balasan santri, bukan oleh pengiriman**. Angka ini dari 5 hari dan didominasi santri baru; jangan diekstrapolasi tanpa pemantauan.

## 3. Tujuan, bukan tujuan, dan kegagalan

### Tujuan
1. Setiap santri aktif menerima **pengingat japri sebelum setiap pertemuan** kelasnya.
2. **Rapor bulanan otomatis** dari data terkirim ke setiap santri aktif, tanpa input guru.
3. Sapaan berkala tetap berjalan, dengan pengingat diprioritaskan.
4. Admin Kelas punya **satu daftar tugas** berisi semua yang butuh manusia.
5. Balasan "izin/sakit/tidak bisa hadir" menjadi isian absensi tanpa guru mengetik.
6. Guru tidak melihat dan tidak dinilai atas riayah.

### Bukan tujuan (MVP)
- Pesan ke **grup** kelas. Grup tetap dikelola Admin Kelas secara manual (KEPUTUSAN PEMILIK).
- Penilaian kualitatif bacaan/tajwid di rapor.
- Media (gambar/PDF) di rapor. Private API GOWA hanya teks.
- Perubahan device `cs-ai`, CS Bridge, atau channel `bridge_cs`.
- Pengingat untuk program pendek (`program_kelas`/`program_sesi`); punya alur absensi publik sendiri.

### Kegagalan walaupun "berjalan"
- Pengingat terkirim untuk pertemuan yang sudah dibatalkan/dipindah, atau ke santri cuti/nonaktif.
- Santri menerima pesan yang sama dua kali.
- Nomor `admin_kelas` diblokir WhatsApp sehingga kotak masuk Sapa ikut mati.
- Daftar tugas membengkak tanpa batas sehingga Admin Kelas berhenti membukanya.
- Izin terisi otomatis tanpa konfirmasi manusia, lalu salah.

## 4. Keputusan yang dikunci

| # | Keputusan | Sumber |
|---|---|---|
| K1 | Guru tidak mengisi apa pun untuk riayah. | PEMILIK |
| K2 | Pengingat untuk **setiap pertemuan**, japri lewat GOWA. | PEMILIK |
| K3 | Pengingat dikirim **beberapa jam sebelum** mulai; kelas subuh dikirim malam sebelumnya. | PEMILIK (rekomendasi diterima) |
| K4 | Pengingat **menyertakan link Zoom kelas**. Link disimpan **per kelas** (kolom baru), diisi Admin Kelas. Link kosong → pengingat tetap dikirim dengan arahan "link ada di grup kelas", dan kelas masuk Todo "Data kurang: link Zoom kosong". | PEMILIK |
| K5 | Rapor bulanan **otomatis dari data**, tanpa komentar guru. | PEMILIK |
| K6 | Semua pesan otomatis lewat **satu nomor `admin_kelas`**. | PEMILIK (risiko blokir diterima; lihat §10) |
| K7 | Balasan izin → **usulan** izin, dikonfirmasi Admin Kelas 1 klik, lalu absensi terisi otomatis untuk guru. | PEMILIK |
| K8 | Todo Admin Kelas berisi: pesan perlu dibalas, tindak lanjut alpa, temuan AI berisiko, kirim gagal / data kurang. | PEMILIK |
| K9 | Pendekatan A: perluas Sapa Mahasantri dengan **satu mesin kirim bersama** untuk nomor `admin_kelas`. | PEMILIK |
| K10 | Kontak riayah = sapaan + rapor + percakapan Admin. **Pengingat tidak dihitung.** Batas "lama tidak dikontak" 14 → 45 hari; kuota sapaan naik bertahap 10 → 25/hari. | PEMILIK (rekomendasi diterima) |

## 5. Pendekatan yang dipertimbangkan

| Pendekatan | Ringkas | Hasil |
|---|---|---|
| **A. Satu mesin kirim bersama** (dipilih) | Sapa, pengingat, rapor, balasan Admin masuk ke satu antrean `wa_outbox` channel Admin Kelas; satu pengatur ritme dan kuota untuk satu nomor; kirim via API key GOWA. | Dipilih: satu-satunya cara menegakkan batas aman satu nomor dan menghapus risiko pesan ganda di satu tempat. Biaya: Sapa yang sudah berjalan ikut diubah. |
| B. Tiga modul terpisah | Pengingat, rapor, sapa punya antrean dan worker masing-masing. | Ditolak: tiga penjadwal di satu nomor tanpa saling tahu; batas per nomor tidak bisa ditegakkan; logika retry ganda tersalin tiga kali. |
| C. Jadwal di GOWA (Schedule/Campaign) | Dashboard menyalin jadwal ke penjadwal GOWA. | Ditolak: jadwal sering berubah (batal/reschedule/badal/cuti) dan harus dicek ulang tepat sebelum kirim; PRD integrasi melarang satu jadwal bisnis dimiliki dua sistem. |

## 6. Arsitektur

```
                 ┌───────────── Dashboard (pemilik aturan & jadwal bisnis) ─────────────┐
 jadwal_pertemuan│  PerencanaPengingat ─┐                                                │
 kelas_jadwal_   │  PerencanaRapor ─────┼─► wa_outbox (channel 'gowa_admin_kelas') ──┐   │
 rutin, santri,  │  PerencanaSapa ──────┤      prioritas, kirim_paling_lambat,       │   │
 absensi         │  Balas (Admin) ──────┘      idempotency_key, status               │   │
                 │                                                                    ▼   │
                 │                        PengirimAdminKelas (worker, 1 nomor)           │
                 │                        cek ulang data → ritme/kuota → kirim           │
                 └───────────────────────────────────────┬──────────────────────────────┘
                                                         │ POST /api/v1/messages
                                                         │ Bearer key (device admin-kelas) + Idempotency-Key
                                                         ▼
                                                  GOWA device admin-kelas ──► santri (japri)
                                                         │
                     webhook HMAC (ADA) /integrations/gowa/admin-kelas
                                                         ▼
                 Kotak masuk Sapa (ADA) → deteksi izin (BARU) → Todo Admin Kelas (BARU)
```

Prinsip:
- **Dashboard memiliki jadwal dan aturan.** GOWA hanya transport. Tidak ada jadwal di penjadwal GOWA.
- **Satu worker per nomor.** Semua pesan otomatis ke santri dari nomor `admin_kelas` lewat `PengirimAdminKelas`. Tidak ada jalur kirim lain di Dashboard untuk device ini setelah migrasi (termasuk `Balas` di kotak masuk).
- **Cek ulang tepat sebelum kirim**, bukan hanya saat antre.

## 7. Kebutuhan fungsional

### 7.1 Mesin kirim bersama (fondasi) — BARU

| ID | Kebutuhan | Prioritas |
|---|---|---|
| F-01 | Perluas `wa_outbox` dengan migrasi baru (aditif, tidak mengedit 0076): `prioritas INTEGER`, `kirim_paling_lambat DATETIME NULL`, `idempotency_key TEXT` (UNIQUE bila tidak kosong), `request_id TEXT` (dari GOWA), `santri_id INTEGER NULL`, `uji INTEGER DEFAULT 0`. Channel baru: `gowa_admin_kelas`. Status tambahan: `uncertain`, `expired`. | P0 |
| F-02 | Worker `CS` yang ada tetap hanya memproses `bridge_cs`. Tidak ada perubahan perilaku CS (uji regresi wajib). | P0 |
| F-03 | `PengirimAdminKelas` berjalan di goroutine sendiri dengan loop **5 detik** (bukan ticker 1 menit Sapa). Tiap putaran: bila jeda acak sejak kirim terakhir sudah lewat, ambil 1 item `queued` dengan `not_before <= now` dan `kirim_paling_lambat` belum lewat, urut `prioritas ASC, not_before ASC`; klaim atomik (`queued → sending`). Perencanaan (Sapa, pengingat, rapor) tetap di ticker 1 menit/15 menit. (KEPUTUSAN PERANCANG) | P0 |
| F-04 | Sebelum kirim, panggil **validator per `purpose`** (§7.2–7.5). Bila tidak valid → `cancelled` + alasan. Bila `kirim_paling_lambat` lewat → `expired`. | P0 |
| F-05 | Kirim lewat GOWA `POST /api/v1/messages` dengan Bearer key (env baru `GOWA_ADMIN_KELAS_API_KEY`), `X-Device-Id` dari `crm_settings.gowa_devices.admin_kelas`, `Idempotency-Key` = `idempotency_key` baris outbox. | P0 |
| F-05a | **Cek device sebelum kirim.** Worker memanggil `GET /api/v1/devices/{id}/status` paling lama tiap 60 detik (di-cache). Bila device tidak terhubung/login: **jeda seluruh antrean** (tidak ada percobaan kirim), tampilkan status "Nomor terputus" di ringkasan Todo, dan lanjut otomatis saat tersambung. Item yang lewat `kirim_paling_lambat` selama jeda menjadi `expired`. | P0 |
| F-06 | Hasil dibaca dari **field `state` JSON**, bukan hanya kode HTTP. `state: SENT` → `sent` + `wa_message_id` + `request_id`. `state: UNCERTAIN` (HTTP 202) → `uncertain`. 400/401/403/409 → `failed` permanen (masuk Todo; 401 juga memicu peringatan key §F-14). 429/503 → kembali `queued` dengan `not_before` +1–5 menit, idempotency key **sama**. Timeout/putus koneksi tanpa respons → `uncertain`. Tidak ada kirim ulang otomatis dari `uncertain`. | P0 |
| F-07 | Rekonsiliasi: bila `request_id` diketahui dan statusnya `PENDING`, worker menanyakan `GET /api/v1/messages/{request_id}`; `SENT` → `sent`. `UNCERTAIN` dari GOWA bersifat final, jadi: (a) pengingat `uncertain` yang sudah lewat `kirim_paling_lambat` → otomatis `expired`, **tidak** menjadi tugas; (b) selain itu → Todo "Kirim tidak pasti" dengan aksi per item dan **aksi massal** (tandai terkirim / kirim ulang dengan key baru `…:r{n}` / batalkan). | P0 |
| F-08 | `sending` macet > 10 menit → `uncertain` (bukan `failed`), mengikuti F-07. | P0 |
| F-09 | **Ritme & kuota** dari pengaturan (memperluas `sapa_pengaturan`, migrasi aditif): `kuota_harian_total`, `kuota_per_jam`, `jeda_min_detik`, `jeda_max_detik`, jendela kirim umum, `kirim_aktif` (saklar darurat). Pengingat mengikuti jendelanya sendiri (§7.2) tetapi tetap tunduk pada saklar darurat, jeda, dan kuota per jam. | P0 |
| F-10 | Bila kuota hari itu habis: pengingat dan balasan Admin tetap boleh jalan sampai batas keras `kuota_harian_keras`; sapaan ditunda ke hari berikut; rapor memakai jatahnya sendiri (`kuota_rapor_harian`, R-01) dan sisanya bergeser ke hari berikut. | P0 |
| F-11 | **Saklar darurat** `kirim_aktif = 0` menghentikan semua pengiriman channel ini dalam satu tick; item `queued` tetap tersimpan. Dapat diubah super_admin dan admin_kelas. | P0 |
| F-12 | Mode uji **per jenis pesan** (sapa / pengingat / rapor), masing-masing dapat diaktifkan sendiri; `no_uji` tetap satu nomor. Item jenis yang sedang mode uji dikirim ke `no_uji`, ditandai `uji = 1`, tidak membuat `riayah_kontak`. Jenis lain tetap ke santri. (KEPUTUSAN PERANCANG: agar uji rapor tidak membelokkan pengingat yang sudah live.) | P0 |
| F-13 | `SapaService.Tick`/`kirim` beralih menulis ke `wa_outbox` alih-alih memanggil `GowaSender` langsung. `sapa_antrean` tetap menjadi perencana sapaan; status terkirim disinkronkan dari `wa_outbox`. `GowaSender` dan Basic Auth dihapus untuk device ini setelah transisi (§11). | P0 |
| F-13a | **Balas Admin tetap terasa langsung.** `Balas` membuat baris `wa_outbox` (`purpose = 'balasan_admin'`, prioritas 10, key `balas:{pesan_id}`) lalu langsung memanggil fungsi kirim yang sama di dalam request, **tanpa** jeda acak, sehingga Admin menerima hasil seketika seperti sekarang (`sapa_inbox.go:513`). Tetap tunduk pada saklar darurat dan status device. (KEPUTUSAN PERANCANG) | P0 |
| F-14 | **Rotasi API key.** Simpan tanggal kedaluwarsa key di pengaturan; Todo menampilkan peringatan 14 hari sebelum kedaluwarsa dan saat GOWA membalas 401. Prosedur rotasi: aktifkan saklar darurat → tunggu tidak ada item `sending`/`PENDING` → ganti key → nyalakan lagi. Perlindungan ganda tetap terjaga karena `wa_outbox.idempotency_key` UNIQUE di Dashboard; item `sent` tidak pernah dikirim lagi walau key berganti. | P0 |

**Prioritas** (angka kecil = lebih dulu): 10 balasan Admin, 20 pengingat, 30 konfirmasi izin ke santri (bila diaktifkan), 50 rapor, 60 sapaan.

### 7.2 Pengingat pertemuan — BARU

| ID | Kebutuhan | Prioritas |
|---|---|---|
| P-01 | Perencana berjalan tiap 15 menit: panggil `EnsureRoutineOccurrences(hari ini, +2 hari, semua kelas)` lalu ambil `jadwal_pertemuan` berstatus `dijadwalkan` yang mulai dalam 36 jam ke depan. | P0 |
| P-02 | Untuk tiap pertemuan × santri aktif di kelas itu (`santri.kelas_id`, status `aktif`, tidak dalam rentang cuti, punya `no_wa` valid, tidak opt-out pengingat): buat satu baris `wa_outbox` `purpose = 'pengingat_kelas'`, `reference_type = 'jadwal_pertemuan'`, `reference_id = jadwal.id`, `santri_id`. | P0 |
| P-03 | `idempotency_key = pengingat:{jadwal_id}:{santri_id}:{tanggal}T{jam_mulai}`. Reschedule menghasilkan key baru; key lama dibatalkan. Tidak ada dua pengingat aktif untuk pasangan (jadwal, santri). | P0 |
| P-04 | Waktu kirim: `not_before = mulai − 4 jam`, `kirim_paling_lambat = mulai − 1 jam`. Untuk pertemuan yang mulai sebelum 07.00 WIB: `not_before` = 20.00 WIB malam sebelumnya, `kirim_paling_lambat` = 21.30 WIB malam sebelumnya. Item dalam satu jendela disebar dengan jeda acak (F-09). | P0 |
| P-05 | Validator sebelum kirim: jadwal masih `dijadwalkan`, tanggal & jam sama dengan saat antre, santri masih aktif & di kelas yang sama & tidak cuti, tidak opt-out, belum ada izin terkonfirmasi untuk pertemuan ini. | P0 |
| P-06 | Saat jadwal dibatalkan / di-reschedule / santri pindah kelas atau berubah status: item `queued` terkait dibatalkan segera (hook di `JadwalPertemuanService.cancel`/`reschedule` dan perubahan status santri), selain dicek ulang di P-05. | P0 |
| P-07 | Isi pesan dari template bertema `pengingat` (memakai mekanisme `sapa_template` + variabel). Variabel minimal: `{panggilan}`, `{nama}`, `{kelas}`, `{guru}` (dengan sapaan Ustadz/Ustadzah, mengikuti #144), `{hari}`, `{tanggal}`, `{jam}`, `{link_zoom}`, `{pengirim}`. `{link_zoom}` = link Zoom kelas; bila kosong diganti "(link ada di grup kelas)". Penanda badal: bila `guru_pengganti_id` terisi, `{guru}` = guru pengganti (link tetap link kelas). Kalimat penutup meminta balasan bila berhalangan. Beberapa variasi template dipilih bergiliran. | P0 |
| P-07a | Kolom baru `kelas.link_zoom` (migrasi aditif), divalidasi sebagai URL `https://` (host berakhiran `zoom.us` atau domain lain yang diizinkan, mis. `meet.google.com`). Diisi/diubah Admin Kelas dan super_admin di halaman detail kelas. Link dibaca **saat kirim** (bukan saat antre), sehingga perubahan link langsung berlaku. | P0 |
| P-07b | Kelas aktif dengan santri aktif tetapi `link_zoom` kosong → Todo "Data kurang: link Zoom kosong" (dikelompokkan, T-04). | P0 |
| P-08 | Pengingat **tidak** dicatat sebagai `riayah_kontak` dan tidak menutup penanda "lama tidak dikontak" (KEPUTUSAN PERANCANG: pengingat bukan pendampingan). | P1 |
| P-09 | Kelas aktif yang punya santri aktif tetapi tidak punya `kelas_jadwal_rutin` aktif → masuk Todo "Data kurang: kelas tanpa jadwal rutin", maksimal satu item per kelas. | P0 |

### 7.3 Usulan izin dari balasan santri — BARU

| ID | Kebutuhan | Prioritas |
|---|---|---|
| I-01 | Pesan masuk dari santri (webhook yang ADA) dalam rentang `pengingat terkirim → mulai pertemuan + 30 menit` diperiksa apakah menyatakan tidak bisa hadir. Klasifikasi: AI (Hermes, jalur draf yang ADA) dengan aturan kata kunci sebagai cadangan bila Hermes mati (izin, sakit, berhalangan, tidak bisa hadir, gak bisa ikut, dll.). | P0 |
| I-02 | Hasil positif membuat **usulan izin** (tabel baru `izin_usulan`: `jadwal_pertemuan_id`, `santri_id`, `status_usulan` izin/sakit, `pesan_id`, `status` usulan/dikonfirmasi/ditolak, `diputuskan_oleh`, waktu). Unik per (jadwal, santri). | P0 |
| I-03 | Usulan muncul di Todo Admin Kelas dengan kutipan pesan santri; tombol **Konfirmasi izin**, **Konfirmasi sakit**, **Tolak**. | P0 |
| I-04 | Saat guru membuka **form tutup pertemuan**, nilai awal untuk santri dengan izin terkonfirmasi adalah `izin`/`sakit` (bukan `hadir`), dengan label "izin via Admin Kelas". Ini hanya pengisian awal form; yang tersimpan adalah isian guru saat menutup. Guru tetap bisa mengubah (tidak dikunci). Butuh perubahan di data form tutup pertemuan dan komponen form guru. (KEPUTUSAN PERANCANG) | P0 |
| I-05 | Bila pertemuan sudah ditutup saat Admin mengonfirmasi: ubah baris `absensi` santri itu **hanya jika statusnya `alpa`**; status lain (`hadir`, `telat`, `izin`, `sakit`) tidak ditimpa, dan usulan ditandai "tidak diterapkan: guru mencatat {status}". (KEPUTUSAN PERANCANG) | P1 |
| I-06 | Izin terkonfirmasi tidak dihitung sebagai alpa di tindak lanjut alpa (perilaku yang ADA mengikuti status absensi). | P0 |
| I-08 | **Balasan ucapan** ("siap", "terima kasih", "ok", emoji) atas pengingat/rapor diklasifikasi bersama I-01; percakapan otomatis ditandai selesai dan **tidak** masuk "Pesan perlu dibalas". Pesan yang berisi pertanyaan, keluhan, atau ragu tetap masuk. Saat Hermes tidak tersedia, semua pesan masuk ke daftar (aman ke arah lebih banyak tugas). (KEPUTUSAN PERANCANG) | P0 |
| I-07 | Konfirmasi balik ke santri ("Baik, izinnya sudah kami catat") **default mati** (KEPUTUSAN PERANCANG: menambah volume); dapat diaktifkan di pengaturan. | P2 |

### 7.4 Rapor bulanan otomatis — BARU (mengganti alur guru)

| ID | Kebutuhan | Prioritas |
|---|---|---|
| R-01 | Pada tanggal 1 tiap bulan, perencana membuat satu item rapor per santri aktif untuk periode bulan lalu, disebar ke tanggal **1–10** dengan **jatah harian rapor tersendiri** (`kuota_rapor_harian`, awal 100) yang tidak diambil sapaan. Rapor boleh selesai lewat tanggal 10 bila jatah terpakai pengingat; tidak ada rapor yang dibuang karena kuota. (KEPUTUSAN PERANCANG) | P0 |
| R-02 | Santri dilewati bila: < 1 pertemuan tercatat pada periode, baru terdaftar setelah tanggal 20 periode itu, opt-out rapor, atau tidak punya `no_wa` (→ Todo "data kurang"). | P0 |
| R-03 | Isi dari data `GetRapor` yang ADA (rekap hadir/telat/izin/sakit/alpa, persentase kehadiran, materi/progres yang dicatat guru) dirender ke teks pendek dari template bertema `rapor`. **Tanpa** syarat pesan pribadi guru. | P0 |
| R-04 | `idempotency_key = rapor:{santri_id}:{periode}`. Satu rapor per santri per periode. | P0 |
| R-05 | Setelah terkirim: catat `riayah_kontak` `jenis = 'rapor'`, `periode`, `media = 'wa'`, `author_user_id` NULL (sistem). Ini menjaga metrik "rapor terkirim" yang ADA. | P0 |
| R-06 | Validator: santri masih aktif, belum ada rapor terkirim untuk periode itu. | P0 |

### 7.5 Sapaan (Sapa Mahasantri) — ADA, diubah

| ID | Kebutuhan | Prioritas |
|---|---|---|
| S-01 | Perencanaan antrean sapaan tetap seperti sekarang (prioritas santri baru/perhatian/lama/momen/manual, template, opt-out). | — |
| S-02 | Pengiriman lewat mesin bersama (F-13), `purpose = 'sapa'`, `prioritas = 60`, `idempotency_key = sapa:{sapa_antrean.id}`. | P0 |
| S-03 | `kuota_harian` Sapa menjadi kuota khusus sapaan di bawah `kuota_harian_total`. Dinaikkan bertahap 10 → 25/hari (K10), dipantau terhadap beban balasan (§8). | P0 |

### 7.6 Todo Admin Kelas — BARU

Satu halaman `/app/kelas/todo` (role `admin_kelas`, `super_admin`), dengan jumlah di menu. Tugas dibentuk dari data, bukan diketik.

| Jenis | Sumber | Selesai bila |
|---|---|---|
| Pesan perlu dibalas | Percakapan Sapa berstatus perlu dibalas (ADA) | Admin membalas atau menandai selesai |
| Usulan izin | `izin_usulan` status usulan (BARU) | Dikonfirmasi/ditolak |
| Tindak lanjut alpa | `ListTindakLanjutAlpa` (ADA) | Diselesaikan dengan alasan (ADA) |
| Temuan AI berisiko | `sapa_analisis` tindak lanjut terbuka, sentimen perlu perhatian / risiko tinggi (ADA) | `SelesaikanTindakLanjut` (ADA) |
| Kirim gagal / tidak pasti | `wa_outbox` channel ini status `failed`/`uncertain` | Admin memilih tindakan (F-07) |
| Data kurang | Santri aktif tanpa `no_wa` valid; kelas tanpa jadwal rutin (P-09) | Data dilengkapi (hilang sendiri) |

| ID | Kebutuhan | Prioritas |
|---|---|---|
| T-01 | Urutan: usulan izin untuk pertemuan hari ini → pesan perlu dibalas (terlama dulu) → kirim gagal/tidak pasti → tindak lanjut alpa → temuan AI → data kurang. | P0 |
| T-02 | Tiap tugas menampilkan santri, kelas, guru, umur tugas, dan satu tombol aksi utama yang langsung menyelesaikan atau membuka konteksnya. | P0 |
| T-03 | Tugas dikerjakan bersama oleh semua akun admin_kelas (antrean bersama). Penanda "sedang ditangani oleh X" berlaku 15 menit untuk mencegah dua Admin membalas santri yang sama (KEPUTUSAN PERANCANG). | P1 |
| T-04 | Batas tampilan: tugas "data kurang" dikelompokkan per jenis, bukan satu baris per santri, agar daftar tetap bisa dikerjakan. | P1 |
| T-05 | Ringkasan di atas: jumlah per jenis, tugas tertua, status nomor (`kirim_aktif`, terkirim hari ini vs kuota, gagal/tidak pasti). | P1 |

### 7.7 Pembersihan sisi guru — BARU

| ID | Kebutuhan | Prioritas |
|---|---|---|
| G-01 | Role `guru` tidak lagi punya akses tulis riayah: hapus `guru` dari `riayahWriteRole` dan route `POST/PUT/DELETE /guru/kelas/:id/santri/:sid/riayah*` untuk guru. Menu riayah disembunyikan dari guru. | P0 |
| G-02 | Halaman riayah santri (profil, timeline, rapor) dipindah/dibuka untuk `admin_kelas` & `super_admin` (`koordinator_guru` baca saja), mis. `/app/riayah` dan `/app/santri/:sid/riayah`; route `/guru/...` lama diarahkan. | P1 |
| G-03 | Hapus kriteria "cakupan riayah" dari `guru_perlu_perhatian` (`ai_agent_tools.go:1006`) dan dari `MonitoringGuru` di halaman Koordinator. Ganti dengan **Cakupan kontak Admin Kelas** (§7.8, §8). | P0 |
| G-04 | Data `catatan_riayah` dan `riayah_kontak` lama tidak dihapus; tetap tampil di timeline santri (baca saja). | P0 |
| G-05 | Penanda riayah "kontak" dan "rapor belum" di daftar perhatian dinilai terhadap Admin Kelas, bukan guru. | P1 |

### 7.8 Definisi kontak riayah — BARU (K10)

| ID | Kebutuhan | Prioritas |
|---|---|---|
| K-01 | Kontak riayah = `riayah_kontak` jenis `sapa_otomatis`, `rapor`, dan **`percakapan`** (BARU: satu baris per santri per hari saat balasan Admin terkirim). Pengingat tidak membuat `riayah_kontak`. | P0 |
| K-02 | Ubah `riayahBelumDisapaHari` (`riayah_santri.go:24`) dari 14 menjadi **45**. | P0 |
| K-03 | **Cakupan kontak Admin Kelas** = santri aktif dengan kontak riayah ≤ 45 hari ÷ santri aktif. Tampil di ringkasan Todo, halaman Sapa, dan MCP (`ringkasan_kondisi`) menggantikan cakupan riayah guru. | P0 |
| K-04 | Catatan riayah tertulis (`catatan_riayah`) tetap bisa dibuat Admin Kelas di profil santri; tidak wajib. | P1 |

### 7.9 Perubahan GOWA yang disarankan — BARU (repo pendamping)

| ID | Kebutuhan | Prioritas |
|---|---|---|
| W-01 | Di `POST /api/v1/messages`, kegagalan yang **pasti terjadi sebelum** pesan diserahkan ke WhatsApp (device tidak terhubung/tidak login, `backend.Resolve` gagal) dikembalikan sebagai `state: FAILED` (HTTP 503, aman dikirim ulang dengan key yang sama setelah reservasi dilepas), bukan `UNCERTAIN`. `UNCERTAIN` disisakan untuk kegagalan setelah pesan mungkin terkirim. Mengurangi tugas "tidak pasti" saat nomor putus. Bukan prasyarat MVP karena F-05a sudah mencegah sebagian besar kasus. | P1 |

## 8. Metrik

| Metrik | Definisi | Target awal |
|---|---|---|
| Cakupan pengingat | pengingat `sent` ÷ (pertemuan × santri aktif yang layak), per pekan | ≥ 95% |
| Pengingat batal benar | pengingat untuk pertemuan batal/dipindah yang **terkirim** | 0 |
| Pesan ganda | santri menerima >1 pengingat untuk pertemuan sama / >1 rapor per periode | 0 |
| Kehadiran | (hadir+telat) ÷ absensi, 30 hari, dibanding 30 hari sebelum peluncuran | Dipantau; **bukan bukti sebab-akibat** (banyak faktor lain) |
| Izin tercatat lewat Admin | izin terkonfirmasi ÷ total izin | Dipantau |
| Rapor terkirim | santri dengan rapor `sent` ÷ santri layak, per periode | ≥ 90% (dari 0%) |
| Beban Admin | pesan masuk/hari, median waktu balas, tugas terbuka > 24 jam | Waktu balas ≤ 60 menit di jam kerja; dipantau |
| Kesehatan nomor | kirim/hari, gagal, tidak pasti, kejadian logout/blokir device | 0 blokir |

## 9. Volume dan kuota (perkiraan, untuk menyetel awal)

| Jenis | Perkiraan | Dasar |
|---|---|---|
| Pengingat | ±1.000/pekan; puncak di malam hari kerja | 870 santri, frekuensi 1–2x/pekan |
| Rapor | ±125/hari selama tanggal 1–7 | 870 ÷ 7 |
| Sapaan | 10/hari sekarang | `sapa_pengaturan.kuota_harian` |
| Balasan Admin | ±80/hari pada 10 sapaan/hari | data 1–5 Des |

Dengan loop 5 detik (F-03) dan jeda acak 20–60 detik, kapasitas nyata ±60–180 pesan/jam. Pengingat kelas 19.30–20.00 dikirim di jendela 15.30–18.30 (3 jam) → kapasitas ±180–540 pesan per jendela. Hari 1–10 bulan: ±143 pengingat + ±100 rapor + 25 sapaan + ±80 balasan ≈ 350/hari.

Nilai awal (KEPUTUSAN PERANCANG, disetel saat pilot): `jeda 20–60 dtk`, `kuota_per_jam 120`, `kuota_harian_total 400`, `kuota_harian_keras 500`, `kuota_rapor_harian 100`, sapaan 25. Perencana pengingat menghitung jumlah pengingat per jendela; bila melebihi kapasitas pada jeda minimum, item paling akhir dimajukan `not_before`-nya sampai 6 jam sebelum mulai, dan bila tetap tidak cukup, dilaporkan ke Todo. Fase 0 mengukur puncak sebenarnya.

## 10. Risiko

| Risiko | Dampak | Mitigasi |
|---|---|---|
| **Nomor `admin_kelas` diblokir** (WhatsApp Web, satu nomor, ribuan pesan/pekan; K6) | Pengingat, rapor, sapaan, **dan kotak masuk** berhenti | Jeda acak, variasi template, kuota per jam/hari, penyebaran rapor, saklar darurat, peluncuran bertahap (§11), pantau kesehatan device. Siapkan rencana cadangan: nomor kedua siap pakai. Untuk skala lebih besar, WhatsApp Business Platform resmi patut dipertimbangkan. |
| Pesan ganda | Kesan tidak profesional | Idempotency key per pesan logis (F-05), `uncertain` tanpa retry otomatis (F-06–F-08). |
| Nomor terputus/logout | Ratusan item "tidak pasti" | Cek device sebelum kirim dan jeda antrean (F-05a); pengingat basi kedaluwarsa otomatis (F-07); W-01. |
| API key kedaluwarsa (90 hari) | Semua kirim gagal 401 | Peringatan 14 hari sebelumnya + prosedur rotasi (F-14). |
| Pengingat untuk jadwal basi | Santri datang ke kelas yang batal | Cek ulang sebelum kirim (P-05) + pembatalan langsung (P-06). |
| Banjir balasan | Admin kewalahan, waktu balas memburuk | Pengingat ditulis agar tidak memancing balasan kecuali berhalangan; pantau metrik beban; Todo terurut. |
| Salah tafsir izin oleh AI | Absensi keliru | Selalu konfirmasi manusia (I-03); guru tetap bisa ubah (I-04). |
| Data jadwal tidak lengkap | Santri tidak diingatkan | Todo "kelas tanpa jadwal rutin" (P-09); audit fase 0. |
| Rapor tanpa nilai kualitatif terasa hambar | Nilai rapor turun | Diterima (K5). Bisa ditambah kemudian. |

## 11. Tahapan

| Fase | Isi | Gerbang lolos |
|---|---|---|
| 0. Audit data | Hitung kelas aktif tanpa `kelas_jadwal_rutin` aktif; santri aktif tanpa `no_wa` valid; jumlah pertemuan per jam per hari (puncak). Buat API key GOWA untuk device `admin-kelas` di `/integrations`. | Angka tercatat; key ada |
| 1. Mesin kirim bersama | F-01–F-13; Sapa dan Balas pindah ke `wa_outbox` + API key. | Uji: idempotency, `uncertain` tanpa retry, saklar darurat, regresi CS `bridge_cs` lulus; Sapa berjalan 3 hari tanpa ganda |
| 2. Pengingat (pilot) | P-01–P-09 untuk **5–10 kelas** dipilih; lalu bertahap ke semua kelas. | 1 pekan pilot: 0 pengingat untuk jadwal basi, 0 ganda, device sehat |
| 3. Izin & Todo | I-01–I-06, T-01–T-05. | Uji alur izin → absensi terisi untuk guru |
| 4. Rapor otomatis + kontak | R-01–R-06, K-01–K-04; periode pertama dengan mode uji **rapor saja** (F-12) lalu penuh. | Rapor periode berjalan terkirim ≥ 90% |
| 5. Pembersihan guru | G-01–G-05. | Guru tidak melihat menu riayah; koordinator tidak lagi menandai guru karena riayah |

Setiap fase satu PR terfokus di `ruang-sanad`. Ikuti aturan repo: Handler → Service → sqlc Query; migrasi baru, tidak mengedit yang ada; satu tabel per migrasi.

## 12. Kriteria penerimaan

| ID | Uji | Hasil minimal |
|---|---|---|
| AC-01 | Pertemuan dijadwalkan besok 19.30 di kelas berisi 3 santri aktif + 1 cuti | 3 pengingat dibuat, `not_before` 15.30, `kirim_paling_lambat` 18.30; santri cuti tidak dibuat |
| AC-02 | Pertemuan 05.30 | Pengingat dikirim 20.00–21.30 malam sebelumnya |
| AC-03 | Jadwal dibatalkan setelah pengingat antre | Item `cancelled`, tidak terkirim |
| AC-04 | Jadwal di-reschedule | Pengingat lama batal; pengingat baru dengan key baru |
| AC-05 | GOWA timeout saat kirim | Status `uncertain`; tidak ada kirim kedua tanpa tindakan Admin |
| AC-06 | Kirim ulang dengan key sama (mis. restart worker) | GOWA mengembalikan hasil asli; satu pesan di WhatsApp |
| AC-07 | Saklar darurat dimatikan | Tick berikut tidak mengirim apa pun |
| AC-08 | Santri balas "maaf ustadz saya izin malam ini" | Usulan izin muncul di Todo; setelah konfirmasi, absensi santri terisi `izin` saat guru memulai pertemuan |
| AC-09 | Kuota harian habis | Sapaan & rapor tertunda; pengingat tetap terkirim sampai batas keras |
| AC-10 | Rapor tanggal 1–7 | Satu rapor per santri layak per periode; `riayah_kontak` jenis rapor tercatat |
| AC-11 | Login sebagai guru | Tidak ada menu riayah; POST riayah ditolak 403 |
| AC-12 | `guru_perlu_perhatian` | Tidak ada alasan "cakupan riayah" |
| AC-13 | Regresi CS | Follow-up lead `bridge_cs` tetap terkirim via CS Bridge seperti sebelumnya |
| AC-14 | Mode uji rapor aktif, pengingat live | Rapor ke `no_uji` tanpa `riayah_kontak`; pengingat tetap ke santri |
| AC-15 | Device `admin-kelas` diputus saat antrean berisi 50 pengingat | Tidak ada panggilan kirim; status "Nomor terputus"; setelah tersambung antrean lanjut; pengingat lewat batas `expired` tanpa tugas |
| AC-16 | Santri balas "siap ustadz, terima kasih" ke pengingat | Tidak muncul di "Pesan perlu dibalas" |
| AC-17 | Izin dikonfirmasi setelah guru menutup pertemuan dengan status `alpa` | Absensi berubah ke `izin`; bila guru mencatat `hadir`, tidak berubah |
| AC-18 | Admin klik Balas | Hasil kirim tampil di request yang sama; tercatat di `wa_outbox` dan `riayah_kontak` jenis `percakapan` |

**Aturan verifikasi:** lulus hanya dengan bukti dari uji yang benar-benar dijalankan. HTTP 200 dari GOWA bukan bukti pesan terbaca.

## 13. Yang diserahkan ke pembangun

- Nama tabel/kolom/route final, selama mengikuti PRD ini dan konvensi repo.
- Teks template awal (pengingat, rapor) — draf dari pembangun, disetujui Admin Kelas sebelum fase 2/4 aktif.
- Cara render rapor menjadi teks pendek dari model `RiayahRapor` yang ada.
- Detail tampilan halaman Todo, mengikuti komponen dan token yang ada di `frontend/src`.

## 14. Keputusan terbuka

| ID | Pertanyaan | Default bila belum diputuskan |
|---|---|---|
| OD-1 | Apakah perlu nomor cadangan disiapkan sejak awal? | Tidak di MVP; rencana darurat tertulis |

**Diputuskan:** OD-2 — template pengingat & rapor disetujui **Admin Kelas** (PEMILIK, 5 Des 2026). W-01 (GOWA) ikut dikerjakan. Pengerjaan bertahap, satu PR per fase.

## 15. Ceklis implementasi

Diperiksa terhadap kode, 5 Des 2026. Tanda: ✅ terimplementasi dan ada uji otomatis · 🟡 sebagian / berbeda dari teks (lihat catatan) · ⬜ belum. Semua butir **belum diuji runtime** dengan GOWA dan nomor WhatsApp sungguhan.

Branch: fase 1–2 `claude/blissful-fermat-158zg7` (dan GOWA `ruangsanadindonesia-art/go-whatsapp-web-multidevice`), fase 3 `claude/riayah-fase-3-izin-todo`, fase 4 `claude/riayah-fase-4-rapor-kontak`, fase 5 dan penutup `claude/riayah-fase-5-guru`.

### Mesin kirim bersama (fase 1)
- ✅ F-01 kolom `wa_outbox` baru, channel `gowa_admin_kelas`, status `uncertain`/`expired`
- ✅ F-02 worker CS tetap hanya `bridge_cs` (uji `TestCSChannelUntouched`)
- ✅ F-03 pengirim loop 5 detik, satu pesan per putaran, jeda acak
- ✅ F-04 validator per `purpose`; lewat `kirim_paling_lambat` → `expired`
- ✅ F-05 `POST /api/v1/messages` dengan API key, `X-Device-Id`, `Idempotency-Key`
- ✅ F-06 hasil dibaca dari `state` JSON
- ✅ F-07 rekonsiliasi `GET /api/v1/messages/{request_id}`; uncertain ke Todo; kirim ulang dengan key baru
- ✅ F-08 `sending` macet → `uncertain`
- ✅ F-09 kuota total/per jam, jeda, jendela kirim, `kirim_aktif`
- ✅ F-10 kuota habis: pengingat sampai batas keras, sapaan ditunda, rapor jatah sendiri
- ✅ F-11 saklar darurat
- ✅ F-12 mode uji per jenis (sapa/pengingat/rapor), satu `no_uji`
- ✅ F-13 Sapa menulis ke `wa_outbox`
- ✅ F-14 tanggal kedaluwarsa API key; peringatan di Todo/Sapa 14 hari sebelum kedaluwarsa; GOWA membalas 401 → pesan tetap antre (tidak ada yang terkirim), antrean ditahan, peringatan "key ditolak" tampil sampai pengecekan berikut lulus (penutup). Catatan: F-06 menyebut 401 sebagai gagal permanen; diputuskan ditahan karena 401 berarti pesan pasti belum terkirim
- ✅ W-01 (GOWA) kegagalan sebelum pesan diserahkan → `state: FAILED`, key idempotensi dibebaskan

### Pengingat pertemuan (fase 2, penutup)
- ✅ P-01 perencana tiap 15 menit, 36 jam ke depan
- ✅ P-02 satu baris per pertemuan × santri layak, termasuk **opt-out pengingat** (penutup: kolom `santri.pengingat_opt_out`, centang di profil santri)
- ✅ P-03 key per jadwal/santri/waktu; reschedule membuat key baru
- ✅ P-04 `not_before`/`kirim_paling_lambat`, aturan kelas subuh
- ✅ P-05 validator sebelum kirim, termasuk opt-out (penutup)
- ✅ P-06 jadwal batal/reschedule membatalkan antrean
- ✅ P-07 template pengingat dengan variabel, link Zoom per kelas
- ✅ P-08 pengingat tidak dicatat sebagai `riayah_kontak`
- ✅ P-09 kelas tanpa jadwal rutin → Todo "data kurang"

### Izin dari balasan santri (fase 3)
- 🟡 I-01 deteksi izin memakai **aturan kata kunci**, bukan AI Hermes (keputusan: webhook harus cepat, izin tetap dikonfirmasi manusia; pesan tak dikenali tetap masuk "perlu dibalas")
- ✅ I-02 tabel `izin_usulan`
- ✅ I-03 usulan di Todo dengan tombol konfirmasi izin/sakit/tolak
- ✅ I-04 form tutup pertemuan terisi izin/sakit, label "izin via Admin Kelas"
- ✅ I-05 konfirmasi setelah pertemuan ditutup hanya mengubah `alpa`
- ✅ I-06 izin tidak dihitung alpa
- ⬜ I-07 konfirmasi balik ke santri (P2, bawaan mati) — **sengaja tidak dibuat**
- ✅ I-08 balasan ucapan atas pengingat/rapor tidak masuk "perlu dibalas"

### Rapor bulanan (fase 4, penutup)
- ✅ R-01 rapor bulan lalu dengan jatah harian sendiri, **disebar ke tanggal 1–10** (penutup: tiap hari hanya bagian dari sisa ÷ hari tersisa sampai tgl 10, minimal 10/hari; lewat tgl 10 sisa tetap dikirim dalam jatah, tidak ada yang dibuang); bawaan mati (`rapor_mode`)
- ✅ R-02 santri dilewati: tanpa pertemuan, daftar setelah tgl 20, opt-out rapor, tanpa nomor WA
- ✅ R-03 isi dari data rapor (rekap kehadiran, persentase, materi) dengan template
- ✅ R-04 key `rapor:{santri}:{periode}`
- ✅ R-05 terkirim → `riayah_kontak` jenis `rapor`
- ✅ Tambahan (permintaan 5 Des): Todo Admin Kelas menampilkan kartu progres rapor periode berjalan (terkirim/antre/gagal/belum, mode) dan bagian "Rapor belum terkirim" (hanya mode aktif, lewat tgl 10, nomor WA valid) dengan tombol "Kirim rapor sekarang"
- ✅ R-06 validator sebelum kirim

### Sapaan (fase 1)
- ✅ S-01 perencanaan sapaan tidak berubah
- ✅ S-02 sapaan lewat mesin bersama, prioritas 60
- 🟡 S-03 kuota sapaan di bawah kuota total ✅; kenaikan bertahap 10 → 25/hari adalah **langkah operasional**, bukan kode

### Todo Admin Kelas (fase 3)
- ✅ T-01 urutan tugas
- ✅ T-02 santri, kelas, guru, umur tugas, satu tombol aksi
- ✅ T-03 penanda "sedang ditangani" 15 menit
- ✅ T-04 "data kurang" dikelompokkan per jenis
- ✅ T-05 ringkasan jumlah, tugas tertua, status nomor

### Pembersihan guru (fase 5)
- ✅ G-01 guru tanpa akses tulis riayah, menu disembunyikan
- ✅ G-02 halaman riayah di `/app/riayah`, route lama diarahkan (guru masih bisa **membaca** santri kelasnya — keputusan)
- ✅ G-03 kriteria cakupan riayah dihapus dari `guru_perlu_perhatian` dan monitoring koordinator
- ✅ G-04 data riayah lama tetap tampil
- ✅ G-05 penanda kontak/rapor dinilai terhadap Admin Kelas

### Kontak dan cakupan (fase 4)
- ✅ K-01 kontak riayah: `sapa_otomatis`, `rapor`, `percakapan`
- ✅ K-02 batas 45 hari
- ✅ K-03 cakupan kontak Admin Kelas di Todo, Sapa, MCP, halaman koordinator
- ✅ K-04 Admin Kelas tetap bisa menulis catatan riayah

### Kriteria penerimaan (§12)
AC-01–AC-18 punya uji otomatis untuk logika Dashboard (dengan GOWA tiruan). **Belum diuji di lapangan:** AC-05 (timeout GOWA sungguhan), AC-06 (idempotensi di GOWA sungguhan), AC-13 (regresi CS Bridge end-to-end), AC-15 (device diputus).
