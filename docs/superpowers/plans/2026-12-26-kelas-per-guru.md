# Kelas Per Guru Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tab "Per Guru" di menu Kelas: tabel guru, jumlah kelas, jumlah mahasantri; angka diklik membuka panel berisi kelas dan nama mahasantri.

**Architecture:** Satu query sqlc baru (santri ringkas per kelas) digabung di `KelasService.PerGuru` dengan query kelas, guru, dan level yang sudah ada. Handler sendiri merender halaman Inertia dengan seluruh data sekaligus (±240 kelas, ±900 nama), jadi panel terbuka tanpa permintaan tambahan.

**Tech Stack:** Go Fiber, sqlc v1.31.1, SQLite, Svelte 5, Inertia v3, Tailwind 4.

**Spec:** docs/superpowers/specs/2026-12-26-kelas-per-guru-design.md

## Global Constraints

- Handler → Service → Query → DB; `app/queries/` hanya lewat `sqlc generate`.
- Tidak ada migrasi. Akses `akRole` (admin_kelas, super_admin).
- Hitungan: kelas `is_aktif = 1`; santri status `aktif` dan `cuti`.
- Token warna dari `app.css`; link internal `use:inertia`.

## Review Focus

- Guru dihapus/nonaktif tetapi kelasnya masih aktif: baris tetap ada, total tetap cocok.
- Kelas tanpa tipe/frekuensi (3 kelas kode "A"): judul tetap terbaca, tanpa pemisah menggantung.
- `return_to` dari luar `/app/kelas` dan `/app/kelas/per-guru` ditolak.
- `/app/kelas/per-guru` tidak terbaca sebagai `/app/kelas/:id`.
- `?guru=` berisi id yang tidak ada: halaman terbuka tanpa panel, tidak error.

---

### Task 1: Data per guru (query + service)

**Files:**
- Modify: `queries/santri.sql` (tambah `ListSantriBerkelasRingkas`), regenerasi `app/queries/`
- Create: `app/models/kelas_per_guru.go`, `app/services/kelas_per_guru.go`
- Test: `app/services/kelas_per_guru_test.go`

**Interfaces:**
- Produces: `func (s *KelasService) PerGuru(ctx context.Context) (*models.KelasPerGuru, error)`
- `KelasPerGuru{Guru []KelasPerGuruBaris "guru"; KelasNonaktif []KelasPerGuruKelas "kelas_nonaktif"}`
- `KelasPerGuruBaris{GuruID int64 "guru_id" (0 = belum ada guru); Nama, Gelar string; IsAktif bool; JumlahKelas, JumlahSantri, JumlahCuti int; Kelas []KelasPerGuruKelas}`
- `KelasPerGuruKelas{ID int64; Judul, Jadwal, Angkatan, JenisKelamin, GuruNama string; Santri []KelasPerGuruSantri}`
- `KelasPerGuruSantri{ID int64; Nama, Status string}`

- [ ] Tes gagal dulu: hitungan aktif+cuti, guru tanpa kelas = 0, guru nonaktif, kelas tanpa guru di akhir, kelas nonaktif berisi santri terpisah (yang kosong tidak ikut), slice kosong bukan null.
- [ ] Tes `judulKelas` / `jadwalRapi`: "Private 1x · PT", "Talaqqi" saat tipe kosong, "PT & TQ" level campur, "Private 16x pertemuan · Talaqqi", "Kelas 2" saat sub_index > 1, "Selasa 05.00 & Kamis 05.00", "Senin & Kamis 19.30".
- [ ] Query, `sqlc generate`, service. `go test ./app/services -run 'KelasPerGuru|JudulKelas|JadwalRapi'` lulus. Commit.

### Task 2: Halaman di server (handler, route, tautan kembali)

**Files:**
- Create: `app/handlers/kelas_per_guru.go`; Test: `app/handlers/kelas_per_guru_test.go`
- Modify: `app/handlers/kelas.go` (`kelasListReturnURL`), `routes/web.go` (sebelum `/kelas/:id`), `cmd/laju-go/main.go`

**Interfaces:**
- Produces: `NewKelasPerGuruHandler(kelas *services.KelasService, store *session.Store, inertia *services.InertiaService)`, `Index`; halaman `app/KelasPerGuru` dengan props `user`, `data`, `filters{q, guru, urut}`.

- [ ] Tes gagal dulu: admin_kelas 200 dengan data; guru, cs, koordinator_guru ditolak; `kelasListReturnURL` menerima `/app/kelas/per-guru?guru=2`, menolak URL luar dan `/app/kelas/5`.
- [ ] Implementasi, `go test ./app/handlers ./routes` lulus. Commit.

### Task 3: Halaman dan panel

**Files:**
- Create: `frontend/src/pages/app/KelasPerGuru.svelte`, `frontend/src/components/kelas/KelasTabs.svelte`, `frontend/src/components/kelas/PanelKelasGuru.svelte`
- Modify: `frontend/src/pages/app/KelasList.svelte` (tab), `frontend/src/lib/types.ts`, `panduan-cs-admin-kelas.md`

- [ ] Bangun halaman, `npm run build` lulus.
- [ ] Cek di browser (desktop, HP, gelap): klik kedua angka, Escape, fokus kembali, pencarian, urutan, peringatan, kembali dari Detail Kelas. Commit.

### Task 4: Pemeriksaan akhir

- [ ] `go vet ./... && go test ./...`, `npm run build:all`, tinjau diff, push.
