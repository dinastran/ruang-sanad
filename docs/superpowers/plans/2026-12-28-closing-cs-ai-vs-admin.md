# Closing: CS AI vs Admin Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Bagian baru di Analisis CRM yang menunjukkan porsi dan tingkat closing CS AI vs admin, dengan setiap jumlah bisa dibuka di Daftar lead.

**Architecture:** Query mengambil lead, pengirim pesan, dan kejadian penting pada periode. Satu fungsi Go mengelompokkan tiap lead; hasilnya dipakai oleh ringkasan di Analisis CRM dan oleh filter Daftar lead, sehingga keduanya selalu sama.

**Tech Stack:** Go Fiber, SQLite, Inertia, Svelte 5.

**Spec:** `docs/superpowers/specs/2026-12-28-closing-cs-ai-vs-admin-design.md`

## Global Constraints

- Handler → Service → Query → DB. Query dinamis CRM ditulis tangan di `app/queries/leads_*.go`, mengikuti pola yang ada.
- Tidak ada migrasi. Akses sama dengan Analisis CRM.
- Pengelompokan memakai pesan **sebelum** batas waktu (`<`, bukan `<=`).
- Kelompok kecil: penyebut < 30 lead diberi tanda "data sedikit".
- Token warna dari `app.css`; tidak ada warna baru.

## Review Focus

- Pesan admin pada detik yang sama dengan bukti transfer: tidak dihitung sebagai bantuan.
- Lead closing tanpa pesan sama sekali: masuk "Tanpa chat CS AI", tidak error.
- Periode tanpa lead: bagian tampil kosong, bukan "NaN%".
- Nilai filter yang tidak dikenal di URL Daftar lead: diabaikan.
- Lead spam yang tidak closing: tidak masuk ringkasan maupun daftar yang dibuka dari ringkasan.

---

### Task 1: Pengelompokan dan ringkasan

**Files:**
- Create: `app/queries/leads_penanganan.go`, `app/services/lead_penanganan.go`
- Modify: `app/models/lead_dashboard.go`
- Test: `app/services/lead_penanganan_test.go`

**Interfaces:**
- Produces: `func (s *LeadService) ClosingPenanganan(ctx context.Context, from, to string) (*models.LeadClosingPenanganan, error)` (rentang sama dengan `Dashboard`)
- Produces: `func (s *LeadService) leadPenanganan(ctx context.Context, from, to time.Time) ([]leadPenanganan, error)`; waktu nol = tanpa batas
- `leadPenanganan{LeadID, ProgramID int64; Won, DilayaniAI, DibantuAdmin bool; Kelompok, TahapAdmin string}`
- Kelompok: `ai`, `admin_sapa`, `admin_balas`, `form`, `tanpa_ai`
- `LeadClosingPenanganan{Closing, AI, AdminSapa, AdminBalas, Form, TanpaAI, DilayaniAI, DibantuAdmin int64; Program []{ID, Nama, Dilayani, Closing}; Tahap []{Stage, Dimasuki, Closing}}` dengan json snake_case

- [ ] Tes gagal dulu, satu kasus per baris: tiap kelompok; admin setelah bukti; admin sedetik dengan bukti; bukti kosong memakai gambar terakhir; follow-up otomatis tetap `ai`; admin menjawab handoff = `admin_balas`; lead dibuka lagi; transkrip terhapus; closing tanpa pesan; spam.
- [ ] Tes ringkasan: jumlah lima kelompok = `Closing`; `DilayaniAI` mencakup lead yang dimasuki admin; closing manual tidak masuk angka admin; per program; per tahap; periode kosong memberi slice kosong.
- [ ] Implementasi sampai `go test ./app/services -run LeadPenanganan` lulus. Commit.

### Task 2: Filter Daftar lead

**Files:**
- Modify: `app/models/lead.go` (`LeadListParams`), `app/services/lead_crm.go` (`List`), `app/queries/leads_list.go` (`LeadListFilter`)
- Test: `app/services/lead_penanganan_test.go`

**Interfaces:**
- Consumes: `leadPenanganan`
- Produces: query `penanganan` = lima kelompok, `dilayani_ai`, atau `dibantu_admin`; query `tahap_admin` = tahap lead. `LeadListFilter.OnlyIDs []int64` (nil = tidak dipakai, kosong = tidak ada hasil).

- [ ] Tes gagal dulu: untuk setiap angka ringkasan, `List(...).Total` sama; nilai tak dikenal diabaikan; halaman kedua tetap tersaring.
- [ ] Implementasi, tes lulus. Commit.

### Task 3: Tampilan

**Files:**
- Modify: `app/handlers/lead_laporan.go` (prop `penanganan`), `frontend/src/pages/app/LeadDashboard.svelte`, `frontend/src/components/lead-dashboard/types.ts`, `frontend/src/components/leads/types.ts`, `frontend/src/components/leads/LeadFilters.svelte`, `frontend/src/lib/leads.ts`, `docs/panduan/crm-followup.md` bila relevan
- Create: `frontend/src/components/lead-dashboard/ClosingPenanganan.svelte`
- Test: tes handler untuk prop bila fixture yang ada mendukung

- [ ] Bangun bagian "Closing: CS AI vs Admin" tepat di atas Sumber lead, dan chip filter di Daftar lead.
- [ ] `npm run build` lulus; cek di browser desktop, HP, gelap, periode kosong, dan klik angka membuka daftar dengan jumlah yang sama. Commit.

### Task 4: Pemeriksaan akhir

- [ ] `go vet`, seluruh tes Go, build frontend, ukur waktu hitung dengan data sebesar produksi, tinjau diff, push.
