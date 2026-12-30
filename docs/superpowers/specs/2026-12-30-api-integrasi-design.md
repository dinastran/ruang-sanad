# API Integrasi: data dashboard untuk aplikasi lain

Status: disetujui 2026-12-30 (keputusan lewat tanya jawab, lihat bawah).

## Tujuan

Aplikasi dan website Ruang Sanad yang lain bisa mengambil semua data dashboard, tahu bila data berubah, dan otomatis ikut mendapat data fitur baru.

Bukan tujuan: menulis ke dashboard lewat API, dipanggil langsung dari browser pengunjung, format CSV, mengirim file (foto, bukti bayar, dokumen).

## Keputusan pemilik

- Pemakai pertama: aplikasi/website sendiri. Format JSON dan dokumentasi untuk programmer.
- Cara mendapat perubahan: API + webhook.
- Data sensitif: izin per kunci, mati secara bawaan, dinyalakan super admin satu per satu. Password, token, dan kunci rahasia tidak pernah keluar.

## Yang ditemukan

- 155 tabel; 76 punya `updated_at`, 55 hanya `created_at`, 24 tanpa keduanya. Sekitar 55 tabel punya penghapusan permanen. "Apa yang berubah sejak X" tidak bisa dijawab dari kolom waktu saja.
- Aplikasi memakai satu koneksi SQLite. Tarikan besar ikut memperlambat dashboard, jadi ukuran halaman dan laju permintaan dibatasi.
- Beberapa migrasi membangun ulang tabel. Pemicu (trigger) di tabel lama ikut hilang tanpa peringatan.

## Pendekatan

- **A. Endpoint tulis tangan per fitur.** Bentuk JSON bisa dirancang satu per satu, tetapi ±110 sumber data butuh ribuan baris dan fitur baru mudah terlupa.
- **B. Katalog kolom + satu pembaca umum (dipilih).** Satu daftar menyatakan tabel dan kolom mana yang keluar, kelompoknya, dan izin sensitifnya. Tes membandingkan daftar itu dengan skema database. Kekurangannya: bentuk data mengikuti tabel, jadi mengganti nama kolom adalah perubahan yang memutus aplikasi lain. Tes menahan hal itu supaya disadari.
- **C. Salin database (replika) ke platform lain.** Paling sederhana, tetapi tidak bisa menyaring data sensitif dan membocorkan password hash serta token.

## Rancangan

### Katalog (`app/services/api_katalog.go`)

- `APISumber`: nama sumber (sama dengan nama tabel), kelompok, keterangan, kolom, kolom tertutup beserta alasannya.
- Penanda kolom: `:kontak`, `:chat`, `:honor`, `:rekening` butuh izin itu. Nomor WA, email, dan tautan WhatsApp yang tertulis di dalam teks lain disamarkan untuk kunci tanpa izin kontak.
- Kolom utama (primary key) yang sensitif membuat seluruh sumber butuh izin itu.
- `APITabelTutup`: tabel yang tidak keluar beserta alasannya.
- Hanya kolom yang ditulis di katalog yang keluar. Kolom baru yang belum ditulis tidak bocor; tesnya gagal sampai diputuskan.

### Catatan perubahan (`api_perubahan`)

- Pemicu database untuk INSERT, UPDATE, dan DELETE di setiap tabel katalog. Penghapusan berantai (foreign key) ikut tercatat.
- Hanya catatan terakhir per baris yang disimpan, jadi ukurannya terbatas dan kursor lama tidak pernah kedaluwarsa.
- Pemicu dipasang aplikasi setiap kali menyala, bukan lewat migrasi, supaya tabel baru dan tabel yang dibangun ulang ikut tercatat. Pemicu hanya menyebut kolom utama supaya `DROP COLUMN` di migrasi tidak gagal.
- Migrasi turun tidak menghapus tabel ini, karena pemicu yang menunjuk tabel hilang akan menggagalkan semua penyimpanan data.

### Endpoint (`/api/v1`, header `Authorization: Bearer rsapi_…`)

| Endpoint | Isi |
|---|---|
| `GET /api/v1` | Kunci ini, izinnya, versi katalog |
| `GET /api/v1/sumber` | Sumber data yang boleh dibaca, kolom, tipe, relasi |
| `GET /api/v1/data/:sumber` | Baris, dengan saringan per kolom, `batas` (maks 500), `setelah` |
| `GET /api/v1/data/:sumber/:id` | Satu baris |
| `GET /api/v1/perubahan` | Yang berubah atau dihapus setelah sebuah kursor |
| `GET /api/v1/laporan`, `/laporan/:nama` | Angka hitungan dashboard (memakai layanan yang sama dengan tool MCP) |
| `GET /api/v1/openapi.json` | Kontrak OpenAPI sesuai izin kunci |

Batas 120 permintaan per menit per kunci. Saringan pada kolom yang tidak diizinkan ditolak, supaya isinya tidak bisa ditebak lewat saringan. Parameter yang tidak dikenal ditolak, supaya salah ketik tidak mengembalikan semua data.

### Webhook

- Terikat ke satu kunci dan mengikuti izinnya. Dikirim sekitar tiap 30 detik, paling banyak 100 perubahan per kiriman, berurutan.
- Bawaan hanya mengirim sumber, id, dan aksi. Isi data bisa disertakan per webhook.
- Ditandatangani HMAC-SHA256. Kunci tanda tangan diturunkan dari `SESSION_SECRET`, tidak disimpan.
- Gagal → diulang 1 menit, 5 menit, 15 menit, 1 jam, lalu tiap 3 jam. Setelah 24 kali gagal berturut-turut, webhook dimatikan dan super admin diberi tahu. Tidak ada perubahan yang hilang karena kursornya tidak maju.
- Hanya https ke alamat publik. Alamat lokal harus didaftarkan di `API_WEBHOOK_HOST_LOKAL`.

### Dashboard

Halaman `/app/integrasi-api`, hanya super admin: buat, ubah izin, dan cabut kunci; webhook; pemakaian per sumber; katalog.

### Fitur baru

Aturan di `AGENTS.md` dan tes `TestAPIKatalog…` yang gagal bila ada tabel **atau kolom** baru yang belum diputuskan.
