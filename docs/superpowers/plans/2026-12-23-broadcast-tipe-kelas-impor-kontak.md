# Broadcast: filter tipe kelas dan impor kontak — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** CS bisa menyaring santri menurut tipe kelas dan mengirim broadcast ke daftar kontak hasil impor file.

**Architecture:** Kelompok penerima keempat (`impor`) di `BroadcastFilter`, sejajar dengan lead/santri/peserta, dibaca dari dua tabel baru. File dibaca di server dua kali (pratinjau, lalu simpan). Penerima tetap dibekukan oleh alur Jadwalkan yang ada.

**Tech Stack:** Go Fiber, SQLite (goose), excelize v2.9.1, Svelte 5, Inertia.

**Spec:** docs/superpowers/specs/2026-12-23-broadcast-tipe-kelas-impor-kontak-design.md

## Global Constraints

- Handler → Service → Query → DB; handler impor di file sendiri.
- Migrasi lama tidak diubah; satu file satu tabel.
- `fetch()` ke `/app/*` memakai header `X-XSRF-TOKEN`.
- Maksimal 5.000 baris data per file, ukuran file maksimal 5 MB.
- Dedupe: peserta > santri > lead > impor.
- Akses `cs` dan `super_admin`; tool AI menolak kelompok impor.

## Review Focus

- Excel menyimpan nomor sebagai angka: `6281234567890` dibaca utuh; di CSV `6,28E+12` ditolak sebagai nomor rusak, bukan dikirim ke nomor salah (Task 2).
- CSV dari Excel Indonesia memakai `;` dan BOM: tetap terbaca (Task 2).
- `0062812…` dan `6281….0`: jadi nomor yang benar (Task 2).
- Kalimat STOP di Pengaturan kosong: menjadwalkan dengan kontak impor ditolak (Task 3).
- Orang yang minta tidak dihubungi setelah broadcast dijadwalkan, dan dikirimi sebagai kontak impor (tanpa lead_id): dilewati saat giliran kirim (Task 3).

---

### Task 1: Filter tipe kelas santri

**Files:** Modify `app/models/broadcast.go`, `app/queries/broadcast.go`, `app/services/broadcast.go`, `app/services/ai_agent_broadcast.go`; Test `app/services/broadcast_tipe_test.go`

**Interfaces — Produces:** `BroadcastSantriFilter.Tipe []string` (`json:"tipe,omitempty"`), nilai `Reguler|Private|Semi Private|belum_diisi`.

- [ ] Test `TestBroadcastFilterTipeKelas`: santri Reguler, Private, Semi Private, tipe kosong → `Tipe:["Private"]` = 1; `["Private","belum_diisi"]` = 2; kosong = 4; nilai lain → `ErrBroadcastInvalid`. Program: "Tahsin Reguler", "Tahsin Private", "Tahsin Semi Private", "Tahsin".
- [ ] Jalankan, gagal; implementasi; lulus. Tambah `tipe` ke skema AI dan perbaiki keterangan `{program}`.
- [ ] Commit.

### Task 2: Tabel, pembaca file, dan daftar kontak

**Files:** Create `migrations/0196_create_broadcast_kontak_daftar_table.sql`, `0197_create_broadcast_kontak_table.sql`, `0198_add_impor_to_broadcast_penerima.sql`, `app/models/broadcast_kontak.go`, `app/queries/broadcast_kontak.go`, `app/services/broadcast_kontak.go`, `app/services/broadcast_kontak_file.go`; regenerate `app/queries/models.go` dengan sqlc 1.31.1; Test `app/services/broadcast_kontak_test.go`

**Interfaces — Produces:**
- `bacaKontakFile(data []byte) (models.BroadcastKontakBaca, error)`
- `(*BroadcastService) PratinjauKontak(ctx, data) (models.BroadcastKontakPratinjau, error)`
- `ImporKontak(ctx, data, daftarID int64, nama string, userID int64) (models.BroadcastKontakHasil, error)`
- `DaftarKontak(ctx) ([]models.BroadcastKontakDaftar, error)`, `IsiDaftarKontak(ctx, id, cari string, halaman int64) (models.BroadcastKontakDaftar, []models.BroadcastKontak, int64, error)`
- `HapusKontak(ctx, daftarID, kontakID)`, `HapusDaftarKontak(ctx, id)`, `TemplateKontak() ([]byte, error)`

- [ ] Test pembaca: XLSX angka dan teks, CSV `,` dan `;` + BOM, notasi ilmiah, `00…`, `….0`, dobel, nomor salah + nomor baris, baris kosong, header tidak dikenal, > 5.000 baris, `.xls` lama, template kosong bolak-balik (header terbaca, 0 kontak, contoh tidak ikut).
- [ ] Test daftar: impor baru, tambah ke daftar lama (nama kosong tidak menimpa), nama daftar dobel ditolak, hapus kontak, hapus daftar yang dipakai draf ditolak.
- [ ] Test migrasi 0198: baris penerima lama, indeks, dan urutan id tetap.
- [ ] Jalankan, gagal; implementasi; lulus; commit.

### Task 3: Kontak impor sebagai penerima dan pengaman

**Files:** Modify `app/models/broadcast.go`, `app/services/broadcast.go`, `broadcast_ai.go`, `ai_agent_broadcast.go`, `app/queries/broadcast.go`, pemanggil `Jadwalkan`/`Setujui`; Test `app/services/broadcast_kontak_test.go`

**Interfaces — Produces:**
- `BroadcastFilter.Impor BroadcastImporFilter{Aktif bool; DaftarIDs []int64}` (`json:"impor,omitzero"`)
- `BroadcastPratinjau.ImporBelumDikenal int` (`json:"impor_belum_dikenal"`)
- `Jadwalkan(ctx, id, userID int64, konfirmasiImpor bool) (int, error)`, `Setujui(ctx, id, userID int64, konfirmasiImpor bool) (int, error)`
- `ImporDraf(ctx, id) (models.BroadcastImporDraf{Aktif bool; BelumDikenal int}, error)`

- [ ] Test: dedupe prioritas, optout, belum dikenal, tanpa daftar ditolak, STOP wajib, teks STOP kosong ditolak, konfirmasi wajib hanya bila ada yang belum dikenal, dilewati saat kirim bila nomor diblokir lead, AI ditolak (cek audiens, buat, ubah) dan `referensi_broadcast` tidak memuat daftar.
- [ ] Jalankan, gagal; implementasi; lulus; commit.

### Task 4: Endpoint

**Files:** Create `app/handlers/broadcast_kontak.go`, test `app/handlers/broadcast_kontak_test.go`; Modify `routes/web.go`, `cmd/laju-go/main.go`, `app/handlers/broadcast.go`

Rute (sebelum `/broadcast/:id`): `GET /broadcast/kontak`, `GET /broadcast/kontak/template`, `POST /broadcast/kontak/pratinjau`, `POST /broadcast/kontak/impor`, `GET /broadcast/kontak/:id`, `POST /broadcast/kontak/:id/hapus`, `POST /broadcast/kontak/:id/hapus-kontak`. Jadwalkan/Setujui membaca `konfirmasi_impor`. Show menambah prop `impor`.

- [ ] Test: unggah multipart → JSON pratinjau dan simpan; template bertipe xlsx; file > 5 MB ditolak. Implementasi; lulus; commit.

### Task 5: Antarmuka dan panduan

**Files:** Create `frontend/src/components/broadcast/ImporKontak.svelte`, `frontend/src/pages/app/BroadcastKontak.svelte`, `BroadcastKontakDetail.svelte`; Modify `frontend/src/lib/broadcast.ts`, `BroadcastDetail.svelte`, `Broadcast.svelte`, `docs/panduan/broadcast-whatsapp.md`

- [ ] `npx vite build`, svelte-check untuk berkas yang diubah, lalu jalankan aplikasi dengan database sementara dan uji di browser: filter tipe, impor dari form tanpa kehilangan isian, konfirmasi, kelola daftar, tampilan HP dan mode gelap.
- [ ] Commit, jalankan seluruh test, push.
