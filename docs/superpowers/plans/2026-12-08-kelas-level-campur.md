# Kelas Level Campur Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Santri Level I/II bisa ditempatkan di kelas Reguler level I/II yang jadwal & gendernya sama, tanpa level santri ditimpa atau dipindah otomatis.

**Architecture:** `kelas.level` menjadi level dasar. Satu aturan `bisaLevelCampur` dipakai engine (pindah, proses ulang, ganti level). Komposisi level per kelas dihitung dari santri aktif/cuti dan ditampilkan sebagai label. Satu endpoint baru menempatkan santri ke kelas dan dipakai halaman kelas dan kartu onboarding.

**Tech Stack:** Go Fiber, sqlc (v1.31.1, `$(go env GOPATH)/bin/sqlc generate`), SQLite, Svelte 5 + Inertia.

**Spec:** `docs/superpowers/specs/2026-12-08-kelas-level-campur-design.md`

## Global Constraints

- Handler → Service → Query. SQL baru hanya di `queries/*.sql` lalu `sqlc generate`; jangan edit `app/queries/*.go` manual.
- Tanpa migrasi; tanpa perubahan `kunci_kelas`/`nama_kelas` kelas lama.
- Kode level produksi: `I`, `II` (lainnya `III`, …). Tipe Reguler: `LOWER(tipe) IN ('reguler','regular')`.
- Santri yang levelnya beda dari level dasar hanya boleh masuk bila santri aktif+cuti kelas < `kelasBerjalanMaks` (10).
- Gender wajib sama; kapasitas kelas dan blokir pertemuan berlangsung tetap berlaku.
- Frontend: token warna dari `app.css`, internal link `use:inertia`, mutasi via `router.post/put`.

## Review Focus

1. Santri Level III dipindah ke kelas Level II → perilaku lama (level ikut kelas), bukan campur.
2. Kelas Private Level I + santri Level II → perilaku lama.
3. Ganti jadwal kelas campur → level tiap santri tidak berubah (hanya jadwal).
4. Kelas campur penuh 10 → santri level beda ditolak dengan pesan jelas; santri level sama masih ikut aturan kapasitas biasa.
5. Edit profil santri Level I di kelas Level II (tanpa ubah jadwal) → tetap di kelas itu.

---

### Task 1: Aturan level campur + PindahkanSantri mempertahankan level

**Files:**
- Create: `app/services/kelas_level_campur.go`
- Modify: `app/services/kelas_engine.go` (`PindahkanSantri`)
- Modify: `queries/kelas.sql` (query baru), regenerate
- Test: `app/services/kelas_level_campur_test.go`

**Interfaces:**
- Produces:
  - `func bisaLevelCampur(kelasTipe, kelasLevel, santriLevel string) bool` (true bila tipe Reguler, kelasLevel ∈ {I,II}, santriLevel ∈ {I,II}).
  - `func sinkronMateriIndividual(ctx context.Context, q *queries.Querier, kelasID int64) error`: bila santri aktif/cuti di kelas punya >1 level berbeda, set `materi_individual = 1` (tidak pernah mematikan).
  - Query `CountLevelBerbedaKelas :one` → `COUNT(DISTINCT level)` santri `kelas_id = ? AND status IN ('aktif','cuti') AND level != ''`.
  - Query `CountSantriAktifCutiKelas :one`.

- [ ] **Step 1: Tulis tes gagal** (fixture: in-memory DB + migrations, level `I`,`II`,`III`; kelas Reguler L level `II`; kelas Private L level `I`):
  - `TestPindahkanSantri_LevelCampurMempertahankanLevel`: santri L level `I` tanpa kelas → `PindahkanSantri` ke kelas Reguler II → `santri.level == "I"`, `kelas_id` = tujuan, `jadwal` = jadwal kelas, `kelas.materi_individual == 1`.
  - `TestPindahkanSantri_LevelTigaTetapIkutKelas`: santri level `III` → level jadi `II`.
  - `TestPindahkanSantri_PrivateTidakCampur`: santri level `II` ke kelas Private I → level jadi `I`.
  - `TestPindahkanSantri_LevelCampurPenuhSepuluh`: kelas Reguler II berisi 10 santri aktif level II, kapasitas 15 → santri level I ditolak, error memuat "maksimal 10".
  - `TestPindahkanSantri_LevelSamaTidakAktifkanMateriIndividual`: santri II ke kelas II → `materi_individual` tetap 0.
- [ ] **Step 2:** `go test ./app/services -run 'TestPindahkanSantri_' -v` → FAIL.
- [ ] **Step 3:** Tambah query, `sqlc generate`, implementasi helper. Di `PindahkanSantri`: bila `santri.Level != kelasTujuan.Level && bisaLevelCampur(...)` → cek `CountSantriAktifCutiKelas < kelasBerjalanMaks` (kecuali santri sudah di kelas itu), `UpdateSantriKelasParams.Level = santri.Level`; setelah update panggil `sinkronMateriIndividual` untuk kelas tujuan. Error: `fmt.Errorf("kelas campur level sudah maksimal %d santri", kelasBerjalanMaks)`.
- [ ] **Step 4:** Tes di Step 2 + `go test ./app/services` → PASS.
- [ ] **Step 5:** Commit `feat(kelas): santri level I/II mempertahankan level saat masuk kelas Reguler campur`.

### Task 2: Proses ulang santri tidak memindah santri kelas campur

**Files:** Modify `app/services/kelas_engine.go` (`ProcessSantriDenganGuru`); Test `app/services/kelas_level_campur_test.go`

**Interfaces:** Consumes `bisaLevelCampur`.

- [ ] **Step 1: Tes gagal**
  - `TestProcessSantri_KelasCampurTidakDipindah`: santri level `I` sudah di kelas Reguler II (jadwal, gender, kelas_kode, angkatan sama dengan kelas) → `ProcessSantri` → `kelas_id` tidak berubah, `jumlah_santri` kelas tidak berubah, tak ada kelas baru.
  - `TestProcessSantri_KelasCampurJadwalBedaDipindah`: sama, tapi `santri.jadwal` diubah ke jadwal lain → santri keluar dari kelas itu (perilaku lama).
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** Sebelum perhitungan kunci: bila kelas saat ini aktif, `guruCocok`, `bisaLevelCampur(kelas.Tipe, kelas.Level, santri.Level)`, gender/jadwal/frekuensi sama dan `strings.EqualFold(kelas.Tipe, tipe)`, maka bandingkan kunci memakai `kelas.Level` sebagai level (bukan level santri) sehingga `oldClassKey == kunciKelas`. Terapkan juga pada cabang kelas planning (perbandingan `class.Level != santri.Level` dilonggarkan dengan aturan yang sama).
- [ ] **Step 4:** run + `go test ./app/services` → PASS.
- [ ] **Step 5:** Commit `fix(kelas): edit santri di kelas level campur tidak memindah kelas`.

### Task 3: Ganti level santri/kelas & ganti jadwal menghormati level per santri

**Files:**
- Modify: `app/models/kelas.go` (`GantiLevelSantriRequest` + `TetapDiKelas bool \`json:"tetap_di_kelas"\``)
- Modify: `app/services/kelas_perubahan.go` (`GantiLevelSantri`, `updateIdentitas`)
- Modify: `queries/kelas_perubahan.sql`, regenerate
- Test: `app/services/kelas_level_campur_test.go`

**Interfaces:**
- Produces queries: `SyncSantriJadwalByKelas :exec` (`UPDATE santri SET jadwal=?, updated_at=? WHERE kelas_id=?`), `SyncSantriLevelByKelasLevel :exec` (`UPDATE santri SET level=?, updated_at=? WHERE kelas_id=? AND level=?`), `UpdateSantriLevel :exec` (`level`, `updated_at`, `id`).
- `updateIdentitas` gains param `levelLama string`: jadwal disinkron ke semua santri; level hanya ke santri yang `level = levelLama`. Ganti jadwal memanggil dengan `levelLama = kelas.Level` dan level baru sama → efek level nol.

- [ ] **Step 1: Tes gagal**
  - `TestGantiLevelSantri_TetapDiKelas`: kelas Reguler II, santri level I, request `{SantriIDs:[id], Level:"II", TetapDiKelas:true}` → level santri `II`, `kelas_id` sama, ada `kelas_perubahan` jenis `level_santri` dengan `kelas_tujuan_id = kelas asal`.
  - `TestGantiLevelSantri_TetapDiKelasDitolakDiLuarAturan`: Level `III` dengan `TetapDiKelas` → error.
  - `TestGantiJadwalKelas_KelasCampurLevelTidakBerubah`: santri I & II di kelas Reguler II, ganti jadwal → keduanya jadwal baru, level tetap I dan II.
  - `TestGantiLevelKelas_KelasCampurHanyaLevelDasar`: kelas Reguler I berisi santri I dan II → ganti ke II → santri I jadi II, santri II tetap II; sebaliknya kelas II berisi I & II ganti ke III → hanya santri II jadi III, santri I tetap I.
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** Implementasi. `TetapDiKelas`: validasi tiap santri di kelas asal dan `bisaLevelCampur(kelasAsal.Tipe, kelasAsal.Level, req.Level)` dan level ada di master; `UpdateSantriLevel`; catat riwayat; `sinkronMateriIndividual`; notifikasi guru "Santri naik level" dengan teks "tetap di kelas ini"; return `kelasAsalID`.
- [ ] **Step 4:** run + `go test ./app/services` → PASS.
- [ ] **Step 5:** Commit `feat(kelas): naik level di kelas campur tanpa pindah kelas`.

### Task 4: Komposisi level & label

**Files:**
- Modify: `queries/kelas.sql` (`ListKomposisiLevelKelas :many` → `kelas_id, level, COUNT(*) jumlah` santri aktif/cuti, `GROUP BY kelas_id, level ORDER BY kelas_id, level`), regenerate
- Create: `app/services/kelas_komposisi.go`
- Modify: `app/models/kelas.go` (`KelasResponse` + `KomposisiLevel []LevelJumlah \`json:"komposisi_level"\``, `LevelLabel string \`json:"level_label"\``; `type LevelJumlah struct{Level string \`json:"level"\`; Jumlah int64 \`json:"jumlah"\`}`), `app/models/jadwal_penawaran.go` (`JadwalKelasBerjalanItem.LevelLabel`), `KelasGuruResponse` (+ `LevelLabel`)
- Modify: `app/services/kelas.go` (`ListAll`, `GetDetail`), `app/services/guru.go` (detail kelas guru), `app/services/jadwal_kelas_berjalan.go` (isi `LevelLabel`)
- Test: `app/services/kelas_komposisi_test.go`

**Interfaces:**
- Produces: `func labelLevel(levelDasar string, komposisi []models.LevelJumlah) string`; `func (s *KelasService) komposisiLevel(ctx) (map[int64][]models.LevelJumlah, error)`.
- Format label (pakai kode level): satu level/kosong → `"Level II"`; campur → `"Level I & II · 6 L-I · 3 L-II"` (urut level sesuai master `urutan`, fallback string).

- [ ] **Step 1: Tes gagal** `TestLabelLevel` (tabel: kosong+dasar II → "Level II"; {II:4} → "Level II"; {I:6, II:3} → "Level I & II · 6 L-I · 3 L-II") dan `TestListAll_KomposisiLevel` (kelas campur punya `KomposisiLevel` 2 entri dan label campur).
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** Implementasi + isi di keempat tempat.
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5:** Commit `feat(kelas): label komposisi level kelas campur`.

### Task 5: Endpoint tambah santri ke kelas

**Files:**
- Modify: `queries/santri.sql` (`ListSantriTanpaKelasByGender :many`: `status = 'aktif' AND kelas_id IS NULL AND jenis_kelamin = ?` ORDER BY nama), regenerate
- Modify: `app/services/kelas.go` (`ListKandidatTambahSantri(kelasID int64) ([]models.SantriResponse, error)`), `app/services/santri.go` (pakai `PindahkanKelas` yang ada)
- Modify: `app/handlers/kelas.go` (`TambahSantri`, prop `kandidat_santri` di `Show`), `routes/web.go` (`protected.Post("/kelas/:id/santri", akRole, h.Kelas.TambahSantri)` sebelum `/kelas/:id` delete-route group sesuai pola)
- Test: `app/handlers/kelas_tambah_santri_test.go` atau tes service di `kelas_level_campur_test.go`

**Interfaces:** request JSON `{ "santri_id": number }`; sukses → flash success "Santri dimasukkan ke kelas" + `h.inertiaService.Back(c, "/app/kelas/"+id)`; error → flash error pesan service + Back.

- [ ] **Step 1: Tes gagal** `TestListKandidatTambahSantri` (hanya aktif, tanpa kelas, gender sama).
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** Implementasi.
- [ ] **Step 4:** `go test ./...` + `go build ./...` → PASS.
- [ ] **Step 5:** Commit `feat(kelas): tambah santri tanpa kelas dari halaman kelas`.

### Task 6: Frontend

**Files:** `frontend/src/pages/app/KelasList.svelte`, `frontend/src/pages/app/KelasDetail.svelte`, `frontend/src/pages/app/OnboardingKanban.svelte`, `frontend/src/components/OnboardingCaseTable.svelte` (tipe), `frontend/src/pages/guru/KelasDetail.svelte`, `frontend/src/lib/types.ts` bila tipe kelas ada di sana.

- [ ] **Step 1:** KelasList & KelasDetail: tampilkan `level_label` di samping/ganti level tunggal.
- [ ] **Step 2:** KelasDetail: tombol "Tambah santri" (modal pilih dari `kandidat_santri`, `router.post(/app/kelas/{id}/santri)`); modal Pindahkan: hint "Level santri tetap (kelas campur Level I & II)" bila tujuan Reguler I/II dan santri I/II; modal Ganti level santri: bila kelas Reguler I/II dan level tujuan I/II, mode default "Tetap di kelas ini" (kirim `tetap_di_kelas: true`); teks modal Ganti Level Kelas pada kelas campur menyebut hanya santri level dasar yang ikut berubah.
- [ ] **Step 3:** OnboardingKanban: tiap saran kelas dapat tombol "Masukkan" → `router.post('/app/kelas/'+k.kelas_id+'/santri', {santri_id: card.santri_id}, {preserveScroll:true})`, label `L{level}` diganti `level_label`; hapus teks "Tetapkan kelas di data santri."
- [ ] **Step 4:** Guru KelasDetail: badge level per santri bila `kelas.level_label` campur.
- [ ] **Step 5:** `npx svelte-check` (atau `npm run build`) tanpa error baru; `go build ./...`.
- [ ] **Step 6:** Commit `feat(ui): kelas level campur di detail kelas, onboarding, dan guru`.

### Task 7: Verifikasi akhir

- [ ] `go test ./...` PASS; `npm run build:all` sukses; push ke `claude/youthful-lamport-n7npuj`.
