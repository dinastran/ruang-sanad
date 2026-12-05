# Riayah Admin Kelas — Fase 1 & 2 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Satu mesin kirim untuk nomor `admin_kelas` (via API key GOWA, anti-ganda, saklar darurat, cek device), Sapa & Balas dipindah ke mesin itu, lalu pengingat japri sebelum setiap pertemuan dengan link Zoom per kelas.

**Architecture:** `wa_outbox` diperluas dengan channel `gowa_admin_kelas`. `AdminKelasOutboxService` (worker 5 dtk) mengambil item berprioritas, memanggil validator per `purpose` tepat sebelum kirim, mengirim lewat `GowaAPIClient` (`POST /api/v1/messages` + `Idempotency-Key`), lalu memanggil hook per `purpose`. Sapa dan pengingat hanya *merencanakan* dan *enqueue*; tidak ada yang memanggil GOWA langsung.

**Tech Stack:** Go 1.26, Fiber, sqlc (`~/go/bin/sqlc generate`), goose migrations, SQLite (modernc), Svelte 5 + Inertia. GOWA: Go Fiber v3.

**Spec:** `docs/prd/prd-riayah-admin-kelas-otomatis.md` (fase 1 = §7.1, §7.5, §7.9; fase 2 = §7.2).

## Global Constraints

- Handler → Service → sqlc Query → DB. Handler tidak memanggil query. Test boleh.
- Migrasi baru saja (mulai `0164`), satu tabel per file, jangan edit migrasi lama.
- `app/queries/*` hanya dari `sqlc generate`; edit `queries/*.sql`.
- Channel `bridge_cs` dan `WAOutboxService` tidak berubah perilaku.
- Semua teks UI Bahasa Indonesia; waktu WIB (`wib` di `santri_status.go:55`).
- Tidak ada fallback ke Basic Auth untuk mengirim dari device `admin_kelas`.
- Jangan commit `go.mod` hasil `go mod tidy` lokal kecuali ada dependensi baru.
- Prioritas: balasan_admin 10, pengingat 20, sapa 60.
- Idempotency key: `sapa:{sapa_antrean.id}`, `balas:{uuid}`, `pengingat:{jadwal_id}:{santri_id}:{YYYY-MM-DD}T{HH:MM}`.

## Review Focus

1. Worker restart di tengah kirim (`sending` lalu proses mati) → item jadi `uncertain`, tidak pernah terkirim dua kali. Test di Task 4.
2. Jadwal dibatalkan/di-reschedule setelah pengingat antre → tidak terkirim; reschedule menghasilkan pengingat baru. Test di Task 9.
3. Device terputus dengan antrean penuh → nol panggilan `Send`, antrean lanjut setelah tersambung, pengingat lewat batas jadi `expired`. Test di Task 4 & 9.
4. Santri cuti terjadwal (`cuti_mulai ≤ tanggal ≤ cuti_selesai`) atau pindah kelas setelah antre → tidak menerima pengingat kelas lama. Test di Task 9.
5. Link Zoom diubah setelah pengingat antre → pesan memakai link terbaru; link kosong → kalimat "(link ada di grup kelas)". Test di Task 9.

---

## FASE 1 — Mesin kirim bersama

### Task 1: GOWA W-01 — device putus = FAILED, bukan UNCERTAIN (repo GOWA)

**Files:**
- Modify: `go-whatsapp-web-multidevice/src/cmd/private_api_routes.go` (handler `POST .../messages`, ±baris 160–200)
- Modify: `go-whatsapp-web-multidevice/src/cmd/private_api_keys.go` (tambah `ReleaseSend`)
- Modify: `go-whatsapp-web-multidevice/docs/private-api-keys.md` (bagian HTTP errors)
- Test: `go-whatsapp-web-multidevice/src/cmd/private_api_keys_test.go`

**Interfaces:**
- Produces: respons `503 {"code":"DEVICE_NOT_CONNECTED","state":"FAILED"}`; reservasi idempotency dilepas sehingga key sama boleh dipakai ulang.

- [ ] **Step 1: Test gagal** `TestPrivateAPISendDeviceNotConnectedIsFailedAndReleasesKey`: backend `Status` → `(false,false,nil)`; POST dengan key `idem-dev-off-1` → 503, body `state == "FAILED"`, `Send` tidak dipanggil; lalu `Status` → `(true,true,nil)`, POST ulang key sama → 200 `SENT`, `Send` dipanggil tepat 1x.
- [ ] **Step 2:** `cd src && go test ./cmd -run DeviceNotConnected` → FAIL.
- [ ] **Step 3:** Tambah `func (s *privateAPIStore) ReleaseSend(ctx context.Context, id string) error` (DELETE baris `id` dengan `state='PENDING'`). Di handler, setelah `ReserveSend` baru dan `Resolve` sukses: bila `backend.Status != nil`, panggil; error, `!connected` atau `!loggedIn` → `ReleaseSend` lalu 503 `DEVICE_NOT_CONNECTED` + `state: FAILED`. Kegagalan `Resolve` juga diperlakukan sama. Error dari `Send` tetap `UNCERTAIN`.
- [ ] **Step 4:** `go test ./cmd/... && go vet ./cmd/` → PASS.
- [ ] **Step 5:** Perbarui docs; commit `fix(api): device not connected returns FAILED and frees the idempotency key`.

### Task 2: Skema — wa_outbox & pengaturan ritme

**Files:**
- Create: `migrations/0164_extend_wa_outbox_admin_kelas.sql`
- Create: `migrations/0165_add_ritme_to_sapa_pengaturan.sql`
- Create: `queries/admin_kelas_outbox.sql`
- Modify: `queries/sapa.sql` (`UpdateSapaPengaturan` ikut kolom baru; `FailStuckSapa` kecualikan baris yang punya outbox aktif)
- Generated: `app/queries/*`

**Interfaces — Produces (kolom):**
- `wa_outbox` + `prioritas INTEGER NOT NULL DEFAULT 50`, `kirim_paling_lambat DATETIME`, `idempotency_key TEXT NOT NULL DEFAULT ''`, `request_id TEXT NOT NULL DEFAULT ''`, `santri_id INTEGER`, `uji INTEGER NOT NULL DEFAULT 0`, `dibuat_oleh INTEGER`; `CREATE UNIQUE INDEX uq_wa_outbox_idem ON wa_outbox(idempotency_key) WHERE idempotency_key <> ''`; `CREATE INDEX idx_wa_outbox_channel_due ON wa_outbox(channel, status, prioritas, not_before)`.
- `sapa_pengaturan` + `kirim_aktif INTEGER NOT NULL DEFAULT 1`, `kuota_per_jam INTEGER NOT NULL DEFAULT 120`, `kuota_harian_total INTEGER NOT NULL DEFAULT 400`, `kuota_harian_keras INTEGER NOT NULL DEFAULT 500`, `uji_sapa INTEGER NOT NULL DEFAULT 0`, `uji_pengingat INTEGER NOT NULL DEFAULT 0`, `api_key_kedaluwarsa TEXT NOT NULL DEFAULT ''`. Data: `UPDATE ... SET uji_sapa = CASE WHEN no_uji <> '' THEN 1 ELSE 0 END`.
- Queries (nama tepat): `EnqueueAdminKelasOutbox :one` (INSERT … `ON CONFLICT(idempotency_key) WHERE idempotency_key <> '' DO NOTHING RETURNING id`), `GetWaOutboxByIdem :one`, `NextAdminKelasDue :one` (channel, `status='queued'`, `not_before<=?`, `(kirim_paling_lambat IS NULL OR kirim_paling_lambat > ?)`, `ORDER BY prioritas, not_before, id LIMIT 1`), `ClaimWaOutboxRow :execrows` (`queued→sending`, `attempts+1`), `MarkWaOutboxHasil :exec` (status, request_id, wa_message_id, last_error, sent_at), `RequeueWaOutbox :exec`, `ExpireAdminKelasLewat :execrows` (queued yang lewat `kirim_paling_lambat` → `expired`), `UncertainStuckAdminKelas :execrows` (`sending` > ? → `uncertain`), `CountAdminKelasSentSince :one`, `LastAdminKelasSentAt :one`, `CancelOutboxByReference :execrows` (reference_type, reference_id, status queued → cancelled + alasan), `CountActiveOutboxPurpose :one` (purpose, status in queued/sending), `ListAdminKelasMasalah :many` (failed/uncertain, terbaru dulu, limit ?).
- [ ] **Step 1:** Tulis kedua migrasi (Up + Down) dan query.
- [ ] **Step 2:** `~/go/bin/sqlc generate && go build ./...` → sukses.
- [ ] **Step 3:** `go test ./app/services/ -run 'Outbox|Sapa' -count=1` → PASS (regresi CS & Sapa lama).
- [ ] **Step 4:** Commit `feat(db): wa_outbox channel Admin Kelas dan pengaturan ritme`.

### Task 3: Klien API GOWA

**Files:**
- Create: `app/services/gowa_api.go`
- Test: `app/services/gowa_api_test.go`

**Interfaces — Produces:**
```go
type GowaSendRequest struct{ DeviceID, Phone, Text, IdempotencyKey string }
type GowaSendResult struct{ State, RequestID, MessageID string } // State: SENT|UNCERTAIN|PENDING|FAILED
type GowaGateway interface {
    Send(ctx context.Context, r GowaSendRequest) (GowaSendResult, error)
    RequestState(ctx context.Context, requestID string) (GowaSendResult, error)
    DeviceReady(ctx context.Context, deviceID string) (bool, error)
}
type GowaAPIError struct{ Status int; Code, Msg string; Permanent, Retryable bool }
func NewGowaAPIClient(baseURL, apiKey string) *GowaAPIClient // nil bila salah satu kosong
```
Kontrak: `Send` → `POST {base}/api/v1/messages`, header `Authorization: Bearer`, `X-Device-Id`, `Idempotency-Key`, body `{"phone":"<digits>@s.whatsapp.net","message":…}`, timeout 30 dtk. Baca `state` dari JSON. 200/202 → result tanpa error. 400/401/403/404/409 → `GowaAPIError{Permanent:true}`. 429/503 → `Retryable:true` (503 dengan `state:"FAILED"` juga Retryable). Error jaringan/timeout → error biasa (pemanggil menganggap tidak pasti). `DeviceReady` → `GET /api/v1/devices/{id}/status`, true hanya bila `is_connected && is_logged_in`.

- [ ] **Step 1:** Test httptest: `TestGowaAPISendSent` (header & body tepat, hasil SENT+message_id), `TestGowaAPISendUncertain202`, `TestGowaAPIPermanent409`, `TestGowaAPIRetryable503Failed`, `TestGowaAPIDeviceReady`.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** Run → PASS.
- [ ] **Step 5:** Commit `feat(gowa): klien private API GOWA untuk device Admin Kelas`.

### Task 4: AdminKelasOutboxService (mesin kirim)

**Files:**
- Create: `app/services/admin_kelas_outbox.go`
- Test: `app/services/admin_kelas_outbox_test.go`

**Interfaces — Produces:**
```go
const ChannelAdminKelas = "gowa_admin_kelas"
type AKEnqueue struct{ Purpose, ToPhone, Body, RefType, IdempotencyKey string; RefID, SantriID, DibuatOleh int64; Prioritas int64; NotBefore time.Time; KirimPalingLambat *time.Time; Uji bool }
type AKCek struct{ Kirim bool; Alasan string; Body string } // Body != "" menimpa isi tersimpan
type AKHandler struct {
    Cek    func(ctx context.Context, row queries.WaOutbox) (AKCek, error)
    Sent   func(ctx context.Context, q *queries.Querier, row queries.WaOutbox, messageID string) error
    Batal  func(ctx context.Context, row queries.WaOutbox, status, alasan string) error // cancelled|failed|expired|uncertain
}
func NewAdminKelasOutboxService(q *queries.Querier, gw GowaGateway) *AdminKelasOutboxService
func (s *AdminKelasOutboxService) Daftar(purpose string, h AKHandler)
func (s *AdminKelasOutboxService) Enqueue(ctx context.Context, q *queries.Querier, in AKEnqueue) (id int64, baru bool, err error)
func (s *AdminKelasOutboxService) Tick(ctx context.Context) (AKTickResult, error)
func (s *AdminKelasOutboxService) KirimSekarang(ctx context.Context, id int64) (queries.WaOutbox, error) // tanpa jeda; tetap cek saklar & device
func (s *AdminKelasOutboxService) Status(ctx context.Context) (models.AdminKelasKirimStatus, error)
```
Perilaku Tick (urut): `UncertainStuckAdminKelas` (sending > 10 mnt) → `ExpireAdminKelasLewat` (+ hook `Batal`) → baca pengaturan; `kirim_aktif=0` → catatan "saklar darurat" → device dari `crm_settings.gowa_devices.admin_kelas`; `DeviceReady` di-cache 60 dtk, false → catatan "nomor terputus" (tanpa Send) → jeda acak `[jeda_min, jeda_max]` sejak `LastAdminKelasSentAt` (seed dari id terakhir seperti `sapaJeda`) → kuota: terkirim 60 mnt terakhir < `kuota_per_jam`; terkirim sejak 00.00 WIB < `kuota_harian_total`, atau < `kuota_harian_keras` bila prioritas item ≤ 20 → `NextAdminKelasDue` → claim → handler.Cek (tidak ada handler = `cancelled` "purpose tidak dikenal") → mode uji (`uji_sapa`/`uji_pengingat` sesuai purpose & `no_uji`) → `Send` → hasil:
SENT → `sent` + `Sent` hook dalam tx; UNCERTAIN/err jaringan → `uncertain` + `Batal`; `Permanent` → `failed` + `Batal`; `Retryable` → `RequeueWaOutbox` `not_before = now + 2 mnt` (key sama).
Rekonsiliasi: item `uncertain` dengan `request_id` dan dari GOWA `PENDING` → `RequestState`; SENT → `sent` + hook. `KirimSekarang` melewati jeda & kuota per jam tetapi tidak saklar/device.

- [ ] **Step 1: Test gagal** (fake gateway menghitung panggilan):
  - `TestAKSentRunsHookOnce` — 1 item → 1 Send, status sent, hook Sent 1x; Tick kedua tidak mengirim.
  - `TestAKPriorityOrder` — sapa (60) dan pengingat (20) due → pengingat dulu.
  - `TestAKEnqueueIdempotent` — Enqueue key sama 2x → 1 baris, `baru=false` kedua.
  - `TestAKUncertainNoRetry` — gateway error jaringan → `uncertain`; 3 Tick lagi → Send tetap 1x.
  - `TestAKStuckSendingBecomesUncertain` — baris `sending` umur 11 mnt → `uncertain`, bukan dikirim.
  - `TestAKDeviceDownPausesQueue` — DeviceReady false → 0 Send; item dengan `kirim_paling_lambat` lewat → `expired`; DeviceReady true (cache kadaluarsa) → terkirim.
  - `TestAKSaklarDarurat` — `kirim_aktif=0` → 0 Send.
  - `TestAKKuotaKerasUntukPrioritasTinggi` — terkirim hari ini = total → sapa tidak terkirim, pengingat terkirim; = keras → keduanya tidak.
  - `TestAKCekBatal` — Cek `{Kirim:false}` → `cancelled` + alasan, 0 Send.
  - `TestAKRetryableRequeuesSameKey` — 503 → queued lagi, Send berikutnya memakai idempotency key sama.
  - `TestAKUjiPerJenis` — `uji_pengingat=1`, `no_uji` terisi → pengingat ke no_uji, `uji=1`; sapa tetap ke santri.
  - `TestCSChannelUntouched` — baris `bridge_cs` queued tidak disentuh Tick ini.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** `go test ./app/services/ -run 'AK|Outbox' -count=1` → PASS.
- [ ] **Step 5:** Commit `feat(wa): mesin kirim bersama nomor Admin Kelas`.

### Task 5: Sapa & Balas lewat mesin kirim + wiring

**Files:**
- Modify: `app/services/sapa.go` (`Tick`, `kirim`; hapus `SapaSender`/`GowaSender` dari jalur kirim)
- Modify: `app/services/sapa_inbox.go` (`Balas`)
- Modify: `app/services/sapa_test.go`, `sapa_inbox_test.go` (fixture memakai fake `GowaGateway` + `AdminKelasOutboxService`; helper `f.tick()` = `svc.Tick` lalu `outbox.Tick`)
- Modify: `app/config/config.go` (`GowaAdminKelasAPIKey` dari env `GOWA_ADMIN_KELAS_API_KEY`), `.env.example`, `PANDUAN-DEPLOY.md`
- Modify: `cmd/laju-go/main.go` (buat `GowaAPIClient`, `AdminKelasOutboxService`, `startAdminKelasOutboxWorker` ticker 5 dtk; `NewSapaService(q, riayah, outbox)`)

**Interfaces:**
- Consumes: Task 4.
- Produces: `NewSapaService(q *queries.Querier, riayah *RiayahSantriService, outbox *AdminKelasOutboxService) *SapaService`; handler purpose `sapa` dan `balasan_admin` didaftarkan di konstruktor.

Perilaku: `SapaService.Tick` tetap merencanakan dan menegakkan aktif/jam/kuota harian sapaan, tetapi alih-alih `sender.SendText`: bila `CountActiveOutboxPurpose('sapa') == 0`, claim satu `sapa_antrean` (status `mengirim`) dan `Enqueue` purpose `sapa`, prioritas 60, `kirim_paling_lambat` = jam selesai hari itu. Pengecekan santri (aktif/opt-out/nomor/lewati_hari) pindah ke `Cek`. Hook `Sent` = isi tx lama (riayah_kontak `sapa_otomatis`, `MarkSapaTerkirim`, `simpanPesan`). Hook `Batal` → `sapa_antrean` `gagal`/`dilewati` dengan alasan. `FailStuckSapa` tidak menyentuh antrean yang outbox-nya aktif. `Balas`: Enqueue `balasan_admin` (prioritas 10, key `balas:{uuid}`, `dibuat_oleh`) lalu `KirimSekarang`; `sent` → simpan seperti sekarang; selain itu kembalikan `sapaInputErr("pesan belum pasti terkirim: …")`.

- [ ] **Step 1:** Ubah fixture test; tambah `TestSapaTidakDobelSaatTimeout` (gateway error → `uncertain`, antrean sapa `gagal` dengan alasan "tidak pasti", Tick berikut tidak mengirim ulang) dan `TestBalasLewatOutbox` (Balas → 1 baris `balasan_admin` sent, pesan & riayah_kontak tercatat).
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement + wiring. **Step 4:** `go build ./... && go test ./... -count=1` → PASS.
- [ ] **Step 5:** Commit `feat(sapa): kirim lewat mesin Admin Kelas dan API key GOWA`.

### Task 6: Pengaturan & status kirim di halaman Sapa

**Files:**
- Modify: `app/models/sapa.go` (`SapaPengaturan` + `KirimAktif bool, KuotaPerJam, KuotaHarianTotal, KuotaHarianKeras int64, UjiSapa, UjiPengingat bool, APIKeyKedaluwarsa string`; `AdminKelasKirimStatus{KirimAktif, NomorTerhubung bool; TerkirimHariIni, KuotaHarianTotal, Gagal, TidakPasti, Antre int64; KeyKedaluwarsaHari *int64}`)
- Modify: `app/services/sapa.go` (`SimpanPengaturan` validasi: kuota_per_jam 1–600, total ≥ 1, keras ≥ total, tanggal key `YYYY-MM-DD` atau kosong), `Halaman` menyertakan `Status`
- Modify: `app/handlers/sapa.go`, `routes/web.go` (`PUT /app/sapa-mahasantri/saklar` → `SetSaklar(aktif bool)`, role admin_kelas+super_admin)
- Modify: `frontend/src/pages/app/SapaMahasantri.svelte` (+ komponen di `frontend/src/components/sapa/`): kartu status (saklar darurat besar, nomor terhubung, terkirim/kuota, gagal/tidak pasti, peringatan key ≤ 14 hari), field pengaturan baru.
- Test: `app/services/sapa_test.go` (`TestSimpanPengaturanRitme`), `routes` bila ada pola test role.

- [ ] **Step 1:** Test validasi gagal. **Step 2:** Implement service/handler/route. **Step 3:** UI. **Step 4:** `go test ./... && npm run build` → PASS; cek visual di `npm run build` saja (jangan jalankan dev server).
- [ ] **Step 5:** Commit `feat(sapa): saklar darurat, ritme kirim, dan status nomor Admin Kelas`.

## FASE 2 — Pengingat pertemuan

### Task 7: Skema pengingat & link Zoom

**Files:**
- Create: `migrations/0166_add_link_zoom_to_kelas.sql` (`link_zoom TEXT NOT NULL DEFAULT ''`, `pengingat_pilot INTEGER NOT NULL DEFAULT 0`)
- Create: `migrations/0167_create_pengingat_template_table.sql` (`id, nama, isi, is_aktif, created_at, updated_at`; seed 3 variasi, lihat Step 1)
- Create: `migrations/0168_add_pengingat_to_sapa_pengaturan.sql` (`pengingat_mode TEXT NOT NULL DEFAULT 'mati' CHECK (pengingat_mode IN ('mati','pilot','semua'))`, `pengingat_jam_sebelum INTEGER NOT NULL DEFAULT 4`, `pengingat_batas_jam INTEGER NOT NULL DEFAULT 1`)
- Create: `queries/pengingat.sql`: `ListPertemuanAkanDatang :many` (jadwal_pertemuan `dijadwalkan` dengan `tanggal` antara ?..? join kelas aktif, filter mode: `(? = 'semua' OR k.pengingat_pilot = 1)`), `ListSantriPengingatKelas :many` (santri `aktif`, `kelas_id = ?`, bukan dalam rentang cuti pada tanggal ?), `GetPengingatKonteks :one` (jadwal + kelas nama/link_zoom/status + guru/guru_pengganti nama & jenis_kelamin + santri status/kelas_id/no_wa/nama/cuti), `ListPengingatTemplateAktif`, CRUD template, `SetKelasLinkZoom :exec`, `SetKelasPengingatPilot :exec`, `ListKelasDataKurangPengingat :many` (kelas aktif dengan santri aktif tanpa `link_zoom` ATAU tanpa `kelas_jadwal_rutin` aktif; kolom `alasan`).
- [ ] **Step 1:** Seed template (Admin Kelas menyetujui/mengubah lewat UI Task 10). `{kapan}` = "hari ini" atau "besok" (kelas subuh):
  - "Pengingat standar": `Assalamu'alaikum {panggilan} 😊\nPengingat kelas {kelas} {kapan}, {hari} {tanggal} pukul {jam} WIB bersama {guru}.\nLink Zoom: {link_zoom}\nKalau berhalangan hadir, cukup balas pesan ini ya. Barakallahu fiikum 🙏🏻\n— {pengirim}`
  - "Pengingat singkat": `{panggilan}, jangan lupa kelas {kelas} {kapan} pukul {jam} WIB ya 😊\nZoom: {link_zoom}\nBila izin, balas pesan ini. — {pengirim}`
  - "Pengingat semangat": `Assalamu'alaikum {panggilan}, semoga sehat selalu. Sampai jumpa di kelas {kelas} bersama {guru}, {kapan} {hari} {tanggal} pukul {jam} WIB.\n{link_zoom}\nKabari kami bila tidak bisa hadir ya 🙏🏻 — {pengirim}`
- [ ] **Step 2:** `sqlc generate && go build ./... && go test ./app/... -count=1` → PASS. **Step 3:** Commit `feat(db): link Zoom kelas dan template pengingat`.

### Task 8: Link Zoom & pilot di detail kelas

**Files:**
- Modify: `app/services/kelas.go` (`SetLinkZoom(kelasID int64, link string) error`, `SetPengingatPilot(kelasID int64, on bool) error`)
- Modify: `app/handlers/kelas.go`, `app/models/*` (request structs), `routes/web.go` (`PUT /app/kelas/:id/link-zoom`, `PUT /app/kelas/:id/pengingat-pilot`, role `akRole`)
- Modify: `frontend/src/pages/app/KelasDetail.svelte` (field link Zoom + simpan, toggle pilot; ikuti pola kapasitas `:566-580`)
- Test: `app/services/kelas_test.go` (atau file test kelas yang ada)

Validasi `SetLinkZoom`: kosong boleh (menghapus); selain itu `url.Parse` sukses, skema `https`, host berakhiran `zoom.us` atau sama dengan `meet.google.com`; panjang ≤ 500.
- [ ] **Step 1:** `TestSetLinkZoomValidasi` (tabel: https zoom OK, `us02web.zoom.us/j/…` OK, http ditolak, `evil.com` ditolak, kosong OK). **Step 2–4:** implement → PASS + `npm run build`.
- [ ] **Step 5:** Commit `feat(kelas): link Zoom dan pilot pengingat per kelas`.

### Task 9: PengingatService (perencana + validator + render)

**Files:**
- Create: `app/services/pengingat.go`
- Modify: `app/services/sapa.go` (ekstrak `sapaRender` agar menerima peta variabel tambahan; tambahkan `{hari}`, `{tanggal}`, `{jam}`, `{link_zoom}`, `{kapan}` khusus pengingat — `SapaVariabel` untuk Sapa tidak berubah)
- Modify: `app/services/jadwal_pertemuan.go` (`cancel` dan `reschedule`: `CancelOutboxByReference('jadwal_pertemuan', id)` di dalam querier tx yang sama)
- Modify: `cmd/laju-go/main.go` (ticker 15 mnt → `pengingat.Rencanakan`)
- Test: `app/services/pengingat_test.go`

**Interfaces:**
- Consumes: `AdminKelasOutboxService.Enqueue/Daftar` (Task 4), `JadwalPertemuanService.EnsureRoutineOccurrences(start, end time.Time, nil)`.
- Produces: `NewPengingatService(q *queries.Querier, jadwal *JadwalPertemuanService, outbox *AdminKelasOutboxService) *PengingatService`; `Rencanakan(ctx) (PengingatRencanaResult{Dibuat, Batal, DataKurang int}, error)`; `DataKurang(ctx) ([]models.PengingatDataKurang, error)`; handler purpose `pengingat_kelas` didaftarkan di konstruktor.

Aturan waktu (WIB): `mulai = tanggal + jam_mulai`. Bila `jam_mulai < 07:00`: `not_before` = 20:00 hari sebelumnya, batas = 21:30 hari sebelumnya, `{kapan}`="besok". Selain itu `not_before = mulai − pengingat_jam_sebelum` jam, batas = `mulai − pengingat_batas_jam` jam, `{kapan}`="hari ini". Bila `not_before` sudah lewat dan batas belum, `not_before = now`. Kapasitas: untuk setiap batas yang sama, bila jumlah item > (detik jendela ÷ `jeda_max_detik`), majukan `not_before` item ke `mulai − 6 jam` (tidak sebelum now).
Rencanakan: mode `mati` → no-op. `EnsureRoutineOccurrences(today, today+2)`; pertemuan dalam 36 jam; per santri → `Enqueue` (key §Global; body render awal). Cek (saat kirim): `GetPengingatKonteks`; batal bila jadwal ≠ `dijadwalkan`, tanggal/jam berubah dari key, santri ≠ aktif, santri pindah kelas, sedang cuti, nomor kosong/tidak valid, kelas nonaktif, mode `mati`, atau kelas bukan pilot saat mode `pilot`; jika lolos, render ulang body (link Zoom terbaru; `{guru}` = guru pengganti bila ada; kosong → "(link ada di grup kelas)"). Template dipilih bergiliran `(jadwal_id + santri_id) % n`. Pengingat tidak membuat `riayah_kontak`; hook `Sent` menyimpan pesan keluar di kotak masuk Sapa (`simpanPesan`, sumber `otomatis`) agar balasan santri punya konteks.

- [ ] **Step 1: Test gagal** (clock tetap; kelas pilot; 3 santri aktif + 1 cuti terjadwal):
  - `TestPengingatDibuatUntukSantriLayak` — pertemuan besok 19:30 → 3 baris, `not_before` 15:30 WIB, batas 18:30 WIB.
  - `TestPengingatKelasSubuh` — 05:30 → `not_before` 20:00 malam sebelumnya, batas 21:30, body berisi "besok".
  - `TestPengingatIdempotenSaatRencanakanUlang` — Rencanakan 2x → tetap 3 baris.
  - `TestPengingatBatalSaatJadwalDibatalkan` — `JadwalPertemuanService.Cancel` → baris `cancelled`; Tick → 0 Send.
  - `TestPengingatRescheduleBuatBaru` — reschedule jam → lama `cancelled`, Rencanakan → baris baru key baru.
  - `TestPengingatSantriPindahKelasTidakDikirim` — ubah `kelas_id` setelah antre → `cancelled` saat Tick.
  - `TestPengingatLinkZoomTerbaru` — ubah link setelah antre → pesan terkirim memuat link baru; link kosong → "(link ada di grup kelas)".
  - `TestPengingatBadalPakaiGuruPengganti` — `guru_pengganti_id` → nama guru pengganti di pesan.
  - `TestPengingatModePilot` — kelas non-pilot tidak dibuat saat mode `pilot`.
  - `TestPengingatDeviceDownExpired` — device mati melewati batas → `expired`, tidak ada tugas/Send.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. **Step 4:** `go test ./... -count=1` → PASS.
- [ ] **Step 5:** Commit `feat(pengingat): pengingat japri sebelum setiap pertemuan`.

### Task 10: UI Pengingat (Admin Kelas)

**Files:**
- Modify: `app/handlers/sapa.go` (atau `app/handlers/pengingat.go` baru — satu handler per fitur), `routes/web.go`: `GET /app/sapa-mahasantri?tab=pengingat` data, `PUT /app/pengingat/pengaturan` (mode, jam_sebelum 2–8, batas_jam 0–3, batas < jam_sebelum), `POST/PUT /app/pengingat/template[/:id]` (validasi variabel: `{panggilan} {nama} {kelas} {guru} {hari} {tanggal} {jam} {kapan} {link_zoom} {pengirim}`; wajib mengandung `{jam}`)
- Modify: `frontend/src/pages/app/SapaMahasantri.svelte` + `frontend/src/components/sapa/PengingatTab.svelte` (baru): mode (Mati / Pilot / Semua kelas), jam sebelum & batas, daftar template (edit = persetujuan Admin Kelas), pratinjau render, ringkasan hari ini (dijadwalkan/terkirim/batal/kedaluwarsa), daftar "Data kurang" (kelas tanpa link Zoom / tanpa jadwal rutin, link ke detail kelas).
- Test: `app/services/pengingat_test.go` (`TestSimpanPengaturanPengingatValidasi`, `TestTemplatePengingatWajibJam`)

- [ ] **Step 1:** Test gagal. **Step 2:** Service + handler + route. **Step 3:** UI. **Step 4:** `go test ./... && npm run build` → PASS.
- [ ] **Step 5:** Commit `feat(pengingat): halaman pengaturan, template, dan data kurang`.

### Task 11: Verifikasi akhir & dokumen

- [ ] `go vet ./... && go test ./... -count=1` (ruang-sanad) dan `cd src && go test ./cmd/... ./usecase/...` (GOWA) → PASS.
- [ ] `npm run build` → sukses.
- [ ] Perbarui PRD §2 baris "Pengiriman Sapa" & "Worker Sapa" menjadi status baru; tambahkan catatan deploy (env `GOWA_ADMIN_KELAS_API_KEY`, buat key di GOWA `/integrations` untuk device `admin-kelas`, isi tanggal kedaluwarsa di pengaturan, set jeda 20–60 dtk sebelum pilot).
- [ ] Push branch `claude/blissful-fermat-158zg7` di kedua repo.
