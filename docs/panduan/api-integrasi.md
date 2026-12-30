# API Integrasi

Aplikasi dan website lain bisa mengambil data dashboard lewat **`/api/v1`**, dan diberi tahu lewat **webhook** saat data berubah. API ini hanya membaca.

Kunci dan webhook dikelola super admin di menu **Administrasi → Integrasi API**.

## Mulai

1. Super admin membuat kunci untuk platform itu dan mencentang kelompok data yang dibutuhkan. Kunci tampil sekali.
2. Simpan kunci di server platform (variabel lingkungan). Jangan menaruhnya di kode browser atau aplikasi HP: siapa pun bisa mengambilnya dari sana. Panggilan dari browser di alamat lain juga ditolak (CORS hanya untuk alamat di `ALLOWED_ORIGINS`).
3. Cek kunci:

```bash
curl -H "Authorization: Bearer $KUNCI_API" https://dashboard.ruangsanad.com/api/v1
```

Kunci berlaku paling lama satu tahun; super admin diingatkan 14 dan 3 hari sebelum habis. Cara mengganti tanpa kehilangan data: buat kunci baru dan webhook baru untuk kunci itu, ganti keduanya di platform, lalu cabut kunci lama.

## Endpoint

| Endpoint | Isi |
|---|---|
| `GET /api/v1` | Nama kunci, izinnya, masa berlaku, `versi_katalog`, `kursor_perubahan` |
| `GET /api/v1/sumber` | Semua sumber data yang boleh dibaca kunci ini: kolom, tipe, dan relasinya |
| `GET /api/v1/data/{sumber}` | Baris, per halaman |
| `GET /api/v1/data/{sumber}/{id}` | Satu baris. `id` adalah nilai `_id` (encode bila berisi karakter khusus) |
| `GET /api/v1/perubahan` | Baris yang dibuat, diubah, atau dihapus setelah sebuah kursor |
| `GET /api/v1/laporan` | Laporan yang tersedia dan parameternya |
| `GET /api/v1/laporan/{nama}` | Angka hitungan, sama dengan yang tampil di dashboard |
| `GET /api/v1/openapi.json` | Kontrak OpenAPI 3.1 sesuai izin kunci; bisa diimpor ke Postman atau pembuat kode |

### Parameter `/data/{sumber}`

| Parameter | Arti |
|---|---|
| `batas` | Baris per halaman, 1–500, bawaan 100 |
| `setelah` | Isi dengan `setelah_berikutnya` dari halaman sebelumnya |
| `urut` | `naik` (bawaan) atau `turun`, menurut kunci utama |
| `kolom` | Hanya kolom ini, dipisah koma |
| `<kolom>=nilai` | Sama persis, mis. `status=aktif` |
| `<kolom>.min`, `<kolom>.maks` | Rentang, termasuk batasnya, mis. `tanggal_daftar.min=2026-12-01` |

Parameter yang tidak dikenal ditolak dengan 400, supaya salah ketik tidak diam-diam mengembalikan semua data.

### Bentuk data

- Kolom sama dengan kolom database. `_id` ditambahkan di setiap baris; untuk tabel dengan kunci gabungan nilainya digabung dengan `~`.
- `waktu` selalu UTC (`2026-12-30T04:00:00Z`); `tanggal` berbentuk `2026-12-30`. Saringan tanggal tanpa jam pada kolom waktu memakai hari WIB.
- Penanda ya/tidak berupa `0` atau `1`. Uang dalam rupiah utuh.
- Tanpa izin kontak, nomor WA, email, dan tautan WhatsApp yang tertulis di dalam teks lain disamarkan.

### Kesalahan

```json
{"error": "tanpa_izin", "pesan": "kunci ini tidak punya kelompok data \"keuangan\" untuk membaca tagihan"}
```

| Status | Arti |
|---|---|
| 400 | Parameter salah |
| 401 | Kunci tidak ada, salah, kedaluwarsa, atau dicabut |
| 403 | Kunci tidak punya kelompok atau izin untuk data itu |
| 404 | Sumber, baris, atau laporan tidak ada |
| 405 | Bukan `GET` |
| 429 | Lebih dari 120 permintaan per menit per kunci. Tunggu sebanyak detik di header `Retry-After` |

## Menyalin data dan menjaganya tetap sama

1. Tarik setiap sumber: panggil `/data/{sumber}?batas=500`, simpan `kursor_perubahan` dari halaman **pertama**, lalu ikuti `setelah_berikutnya` sampai `null`.
2. Ambil perubahan dari kursor terkecil yang disimpan: `/perubahan?setelah=<kursor>&batas=500`.
   - `dibuat` dan `diubah`: simpan `data` dengan kunci `sumber` + `id` (timpa bila sudah ada).
   - `dihapus`: hapus baris itu.
3. Simpan `kursor` dari jawaban itu. Ulangi selama `masih_ada` bernilai `true`, lalu ulangi berkala atau saat webhook masuk.

Hal yang perlu diketahui:

- Yang dicatat adalah **keadaan terakhir** setiap baris, bukan setiap langkahnya. Baris yang diubah tiga kali sebelum diambil muncul sekali dengan isi terbaru. Karena itu kursor lama tidak pernah kedaluwarsa.
- Pencatatan dimulai saat versi ini pertama kali menyala. Data sebelum itu diambil lewat langkah 1.
- Bila izin kunci ditambah, tarik ulang sumber yang baru terbuka lewat langkah 1.
- `sertakan_data=0` mengembalikan perubahan tanpa isi baris; `sumber=santri,kelas` membatasi sumbernya.

## Webhook

Dashboard mengirim `POST` ke alamat yang didaftarkan, biasanya kurang dari satu menit setelah data berubah:

```json
{
  "jenis": "perubahan",
  "webhook_id": 1,
  "data": [{"kursor": 812, "sumber": "santri", "id": "45", "aksi": "diubah", "waktu": "2026-12-30T04:00:00Z"}],
  "kursor": 812,
  "masih_ada": false,
  "versi_katalog": "3f9a1c2b"
}
```

- `data[].data` berisi baris itu bila **Sertakan isi data** dicentang.
- `jenis` bernilai `tes` untuk tombol **Kirim tes**; `data`-nya kosong.
- Balas dengan status 2xx dalam 10 detik. Kerjakan proses yang lama setelah membalas.
- Gagal → diulang setelah 1 menit, 5 menit, 15 menit, 1 jam, lalu tiap 3 jam. Setelah 24 kali gagal berturut-turut webhook dimatikan dan super admin mendapat notifikasi. Setelah dinyalakan lagi, perubahan yang tertunda tetap dikirim.
- Kiriman yang sama bisa datang lebih dari sekali. Menyimpan berdasarkan `sumber` + `id` membuat pengulangan tidak berpengaruh.
- Kunci yang dicabut atau kedaluwarsa menghentikan webhook-nya.

### Memeriksa tanda tangan

Header `X-RuangSanad-Signature` berisi `t=<detik unix>,v1=<hex>`. `v1` adalah HMAC-SHA256 dari `<t>.<body mentah>` dengan kunci `whsec_…` yang tampil saat webhook dibuat. Tolak kiriman yang tidak cocok atau lebih tua dari 5 menit.

```js
// Node.js. `body` harus teks mentah, sebelum JSON.parse.
const crypto = require("node:crypto");

function sah(body, header, kunci) {
  const { t, v1 } = Object.fromEntries((header || "").split(",").map((x) => x.split("=")));
  if (!t || !v1 || Math.abs(Date.now() / 1000 - Number(t)) > 300) return false;
  const harap = crypto.createHmac("sha256", kunci).update(`${t}.${body}`).digest();
  const dapat = Buffer.from(v1, "hex");
  return dapat.length === harap.length && crypto.timingSafeEqual(dapat, harap);
}
```

## Yang tidak keluar

- Password, token, tautan rahasia (absensi, ijazah, pembayaran), link Zoom, alamat IP, dan isi mentah webhook pembayaran.
- Berkas: foto, bukti bayar, dokumen, voice note.
- Tabel teknis. Daftar dan alasannya ada di `APITabelTutup` dan `Tutup` pada `app/services/api_katalog.go`.

Data sensitif berikut hanya keluar bila izinnya dinyalakan pada kunci itu: `kontak`, `chat`, `honor`, `rekening`.

Nama dan role pengguna dashboard, level, angkatan, dan jadwal termasuk kelompok `referensi` yang terbuka untuk semua kunci, supaya id di data lain bisa diterjemahkan.

## Fitur baru

Tabel dan kolom baru masuk lewat `app/services/api_katalog.go` (aturannya di `AGENTS.md`). `versi_katalog` berubah setiap kali ada sumber atau kolom yang ditambah atau hilang; pakai sebagai tanda untuk membaca ulang `/sumber`. Kolom yang diganti nama atau dihapus akan memutus aplikasi yang memakainya, jadi beri tahu pengelolanya dulu.

## Setting server

- Migrasi 0200–0203 jalan otomatis saat aplikasi menyala. Pemicu pencatat perubahan dipasang setelahnya.
- `API_WEBHOOK_HOST_LOKAL` di `.env`: host yang boleh menerima webhook lewat http atau alamat lokal, dipisah koma, mis. `127.0.0.1`. Kosong berarti hanya https ke alamat publik.
- Mengganti `SESSION_SECRET` mengubah semua kunci tanda tangan webhook. Buat ulang webhook setelahnya.
- Bila memakai Cloudflare, Bot Fight Mode atau WAF tidak boleh menantang (challenge) permintaan ke `/api/v1`. Bila perlu buat rule *Skip*.

Kode: `app/handlers/api_v1.go`, `app/handlers/integrasi_api.go`, `app/services/api_{katalog,data,openapi,kunci,webhook}.go`, `app/queries/api_{data,kunci}.go`, `frontend/src/pages/app/IntegrasiAPI.svelte`.
