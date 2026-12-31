# Panduan Server: Menu Broadcast WhatsApp (GOWA)

Panduan ini untuk admin server, dipakai setelah menu **CRM → Broadcast WhatsApp** (PR #168) di-deploy. Contoh perintah memakai nama service `rs-nurdin`, folder `/opt/rs-nurdin`, dan IP server dari [PANDUAN-DEPLOY.md](../../PANDUAN-DEPLOY.md). Ganti bila server kamu berbeda.

> **Keamanan:** API key GOWA hanya disimpan di `.env` server. Jangan tulis key di chat, tiket, commit, atau dokumen ini.

---

## Ringkasan yang perlu diatur

| Yang diatur | Wajib? | Untuk apa |
|---|---|---|
| `GOWA_URL` | Wajib (biasanya sudah ada) | Alamat server GOWA, sama dengan yang dipakai Admin Kelas |
| `GOWA_BROADCAST_DEVICES` | Wajib | Daftar device GOWA yang boleh dipakai broadcast, beserta API key-nya |
| `GOWA_BROADCAST_WEBHOOK_SECRET` | Wajib bila memakai device selain CS AI dan Admin Kelas | Kunci untuk memeriksa webhook balasan dan STOP |
| Webhook GOWA ke `/integrations/gowa/broadcast` | Sama seperti di atas | Supaya balasan dan STOP dari device itu tercatat |
| API key dengan izin REST Tools | Wajib bila mau kirim gambar, video, atau file | Teks saja cukup dengan izin bawaan |
| Migrasi database 0183–0186 dan 0196–0198 | Otomatis | Jalan sendiri saat aplikasi start |
| Folder lampiran `data/broadcast-media/` | Otomatis | Dibuat sendiri saat lampiran pertama diunggah |

Tanpa `GOWA_BROADCAST_DEVICES`, menu Broadcast tetap tampil tetapi tidak bisa membuat atau mengirim broadcast. Halamannya menampilkan pesan bahwa device belum diatur.

---

## Langkah 1: Siapkan API key GOWA untuk tiap device

Setiap device yang dipakai broadcast butuh satu API key privat GOWA. Satu key hanya berlaku untuk satu device.

1. Buka dashboard GOWA (`/integrations?tab=api`) dan buat API key untuk device yang ingin dipakai, misalnya `cs-ai` atau device baru khusus broadcast.
2. Centang izin **REST Tools** bila broadcast akan mengirim gambar, video, atau file. Tanpa izin ini hanya teks yang bisa terkirim, dan kiriman media akan tercatat gagal dengan alasan `REST_TOOLS_NOT_GRANTED`.
3. Catat **device ID** persis seperti di GOWA (huruf kecil dan tanda hubung ikut dihitung). Device ID di `.env` harus sama persis, karena dashboard mengirim header `X-Device-Id` dengan nilai itu.
4. Catat tanggal kedaluwarsa key. Key GOWA berlaku 90 hari. Setelah lewat, kiriman berhenti dengan error 401 dan broadcast yang berjalan otomatis dijeda.

## Langkah 2: Isi `GOWA_BROADCAST_DEVICES`

Format tiap device: `device_id|Label=api_key`. Pisahkan beberapa device dengan koma.

```env
GOWA_BROADCAST_DEVICES=cs-ai|CS AI=gwa_xxxxxxxx,broadcast-1|Nomor Broadcast=gwa_yyyyyyyy
```

Aturan formatnya:

- `device_id` wajib dan harus sama dengan device ID di GOWA.
- `Label` boleh dikosongkan. Bila kosong, label memakai device ID. Label inilah yang dilihat CS di pilihan "Kirim dari device".
- Label tidak boleh memuat koma, titik koma, atau tanda `=`, karena tanda itu dipakai sebagai pemisah.
- Device ID yang ditulis dua kali hanya dipakai yang pertama.
- Entri tanpa `=` atau tanpa key diabaikan diam-diam. Bila sebuah device tidak muncul di menu, cek dulu penulisan entrinya.

`GOWA_URL` harus sudah terisi, misalnya `GOWA_URL=http://127.0.0.1:3000` bila GOWA berjalan di server yang sama. Tanpa `GOWA_URL`, semua device broadcast diabaikan.

## Langkah 3: Buat `GOWA_BROADCAST_WEBHOOK_SECRET`

Secret ini dipakai untuk memeriksa bahwa webhook balasan benar dari GOWA. Buat nilai acak yang panjang di server:

```bash
openssl rand -hex 32
```

Lalu isi di `.env`:

```env
GOWA_BROADCAST_WEBHOOK_SECRET=<hasil perintah di atas>
```

Bila secret kosong, endpoint webhook menolak semua permintaan (HTTP 401). Ini sengaja, supaya tidak ada yang bisa memasukkan balasan palsu.

## Langkah 4: Simpan `.env` dan restart aplikasi

```bash
ssh addins@103.126.117.185 "sudo nano /opt/rs-nurdin/.env"
ssh addins@103.126.117.185 "sudo systemctl restart rs-nurdin"
```

Restart wajib. Daftar device dan worker kirim hanya dibaca saat aplikasi start. Worker kirim tidak berjalan sama sekali bila saat start belum ada device yang valid.

Setelah restart, cek log:

```bash
ssh addins@103.126.117.185 "sudo journalctl -u rs-nurdin -n 50 --no-pager"
```

Pastikan tidak ada error migrasi. Migrasi 0183–0186 membuat empat tabel baru: pengaturan broadcast, broadcasts, penerima broadcast, dan daftar nomor berhenti. Pengaturan awalnya: jeda 45–180 detik, maksimal 150 pesan per device per hari, dan jam kirim 08.00–20.00 WIB.

## Langkah 5: Pasang webhook GOWA untuk balasan dan STOP

Webhook ini mencatat siapa yang membalas broadcast, dan memasukkan nomor yang membalas STOP ke daftar berhenti.

**Device yang tidak perlu webhook baru:**

- **CS AI.** Balasan ke device ini sudah masuk lewat jalur lead yang ada. Balasan STOP dari lead membuat lead itu berstatus tidak boleh di-follow-up, sehingga otomatis dilewati broadcast berikutnya.
- **Admin Kelas.** Balasan sudah masuk lewat webhook Sapa Mahasantri (`/integrations/gowa/admin-kelas`) dan diteruskan ke catatan broadcast, termasuk STOP.

**Untuk device lain**, atur webhook device itu di dashboard GOWA:

- `webhook_url` = `https://<alamat-dashboard>/integrations/gowa/broadcast`. Pakai domain dashboard yang sama dengan webhook Admin Kelas.
- `webhook_secret` = nilai `GOWA_BROADCAST_WEBHOOK_SECRET` dari Langkah 3.
- Event yang dibutuhkan hanya event pesan masuk (`message`).

Cara dashboard memeriksa webhook:

- GOWA mengirim header `X-Hub-Signature-256: sha256=<hex>`. Nilainya adalah HMAC-SHA256 isi request dengan secret tadi.
- Tanda tangan salah atau kosong dijawab HTTP 401.
- Event selain `message`, pesan dari device sendiri, pesan grup, dan event dari device yang tidak ada di `GOWA_BROADCAST_DEVICES` diabaikan, tetapi tetap dijawab HTTP 200.
- Balasan dicatat untuk kiriman broadcast ke nomor itu dalam 7 hari terakhir.
- Kata yang dianggap STOP (huruf besar kecil tidak dibedakan): stop, berhenti, jangan hubungi, jangan chat lagi, unsubscribe, tidak usah dihubungi, jangan kirim pesan lagi. Kata itu harus ada di awal pesan.

## Langkah 6: Cek webhook tanpa mengirim pesan WhatsApp

Jalankan di server dashboard. Perintah ini mengirim event uji ke dashboard sendiri, bukan ke WhatsApp. Port 8080 sesuai PANDUAN-DEPLOY.md.

```bash
SECRET=$(sudo grep '^GOWA_BROADCAST_WEBHOOK_SECRET=' /opt/rs-nurdin/.env | cut -d= -f2-)
BODY='{"event":"ping"}'
SIG=$(printf '%s' "$BODY" | openssl dgst -sha256 -hmac "$SECRET" | sed 's/^.* //')
curl -sS -X POST http://127.0.0.1:8080/integrations/gowa/broadcast \
  -H 'Content-Type: application/json' \
  -H "X-Hub-Signature-256: sha256=$SIG" -d "$BODY"
```

Hasil yang benar: `{"catatan":"bukan event pesan","ok":true}`. Bila hasilnya "tanda tangan webhook tidak valid", secret di `.env` dan di perintah tidak sama, atau aplikasi belum direstart.

## Langkah 7: Uji dari dashboard dengan nomor sendiri

1. Masuk sebagai CS atau super admin, lalu buka **CRM → Broadcast WhatsApp**. Kartu device harus tampil dengan label dari Langkah 2.
2. Klik **Broadcast baru**, isi judul, pilih device, pilih penerima, tulis pesan, lalu **Simpan dan lanjut**. Draf belum mengirim apa pun.
3. Klik **Cek penerima** untuk melihat jumlah dan daftar lengkap penerima. Ini hanya menghitung, tidak mengirim.
   Bila ada orang yang sudah dapat infonya dari CS, keluarkan dari daftar: cari nama atau nomornya lalu klik **Hapus**, atau tempel banyak nomor sekaligus di **Tempel nomor dari CS**. Nomor yang dikeluarkan tampil di **Dihapus manual** dan bisa dikembalikan. Klik **Simpan draf** sesudahnya. Ini hanya berlaku untuk broadcast itu, tidak untuk broadcast lain.
   Untuk lead, filter **Tanggal lead masuk / chat pertama** membatasi penerima ke lead yang pertama kali chat pada tanggal tertentu (WIB). Contoh: iklan tanggal 20 Desember, isi Dari dan Sampai dengan 20 Desember. Tombol cepat **Hari ini**, **Kemarin**, dan **7 hari terakhir** mengisi kedua tanggal. Filter ini bisa dipakai bersama **Chat terakhir dalam N hari**.
   Untuk santri, filter **Tipe kelas** membatasi penerima ke Reguler, Private, Semi Private, atau yang tipenya belum diisi. Kosong berarti semua. Isi `{program}` santri mengikuti tipenya, misalnya "Tahsin Private".
4. Bila memakai lampiran, unggah filenya. Batasnya: gambar JPG atau PNG maksimal 5 MB, video MP4, atau file PDF, DOC, XLS, PPT, TXT, CSV, atau ZIP maksimal 16 MB.
5. Di bagian **Kirim tes**, isi nomor WhatsApp kamu sendiri, lalu klik **Kirim tes**. Ini pesan WhatsApp sungguhan, hanya ke nomor itu. Pesan tes memakai variasi 1, lampiran yang tersimpan, dan kalimat STOP bila dicentang.
6. Pastikan pesan tes masuk ke HP kamu dan lampirannya terbuka.
7. Bila webhook dari Langkah 5 dipasang, balas pesan tes itu dengan STOP dari HP kamu. Nomor kamu akan muncul di **Pengaturan → Nomor yang tidak menerima broadcast** dengan sumber "Balas STOP". Super admin lalu bisa klik **Izinkan lagi**.
8. Hapus draf uji bila tidak dipakai. Jangan klik **Jadwalkan broadcast** saat uji, karena tombol itu mengirim ke semua penerima yang cocok.

**Setelah dijadwalkan**, penerima yang masih **Antre** tetap bisa dihapus dari halaman broadcast, satu per satu atau dengan menempel nomor. Yang sudah terkirim tidak berubah, dan yang dihapus dari antrean tidak bisa dikembalikan. Di rangkaian follow-up, langkah berikutnya untuk orang itu ikut berhenti.

Tombol **Jadwalkan** dan **Setujui** tidak aktif selama ada perubahan yang belum disimpan, karena yang dikirim adalah draf yang tersimpan.

## Langkah 8: Sesuaikan batas kirim (opsional)

Super admin bisa mengubah batas di **Broadcast → Pengaturan**:

- **Jeda minimal dan maksimal** (10–3.600 detik). Tiap pesan menunggu jeda acak di antara dua angka ini, sampai ke detiknya.
- **Maksimal pesan per nomor per hari** (1–1.000). Bila batas tercapai, sisa antrean lanjut besok pagi.
- **Jam mulai dan berhenti kirim** (WIB). Di luar jam ini antrean menunggu.
- **Kalimat berhenti** yang ditambahkan di akhir pesan.

Perubahan berlaku langsung, termasuk untuk broadcast yang sedang berjalan.

---

## Kontak impor dari Excel atau CSV

Kontak di luar data dashboard, misalnya peserta webinar, bisa diimpor sebagai **daftar kontak** lalu dipakai sebagai penerima. Kontak ini tidak masuk ke data lead. Aksesnya untuk CS dan super admin.

1. Di form broadcast, centang **Kontak impor**, lalu klik **Unduh template**. Isi lembar **Kontak** mulai baris 2. Kolom `nomor_wa` wajib; `nama` dan `program` opsional. Contoh pengisian ada di lembar **Petunjuk** dan tidak ikut terkirim.
2. Klik **Import kontak** dan pilih filenya (.xlsx atau .csv, maksimal 5.000 kontak dan 5 MB). Dashboard menampilkan jumlah nomor yang bisa dipakai, yang dobel, dan yang salah beserta nomor barisnya. Belum ada yang tersimpan sampai kamu klik **Simpan**.
3. Simpan sebagai daftar baru atau tambahkan ke daftar yang ada. Untuk nomor yang sudah ada di daftar, nama dan program yang terisi menggantikan yang lama.
4. Kelola daftar di **Broadcast → Daftar kontak**: cari, tambah dari file, hapus satu kontak, atau hapus daftar. Daftar yang masih dipakai draf tidak bisa dihapus. Broadcast yang sudah dijadwalkan tidak berubah bila daftarnya diubah atau dihapus.

Aturan yang berlaku otomatis:

- Nomor yang sama hanya dikirimi satu kali, dengan urutan data: peserta program, santri, lead, lalu kontak impor. Nomor yang pernah membalas STOP atau minta tidak dihubungi dilewati.
- Kalimat berhenti selalu ikut di pesan bila kontak impor dipakai, dan teksnya di Pengaturan tidak boleh kosong.
- Bila ada nomor yang belum ada di data lead, santri, atau peserta program, tombol **Jadwalkan** baru aktif setelah kamu mencentang bahwa mereka sudah setuju dihubungi. Centang ini tidak menghilangkan risiko: kiriman massal ke orang yang tidak mengenal nomor pengirim bisa membuat nomor itu diblokir WhatsApp. Pakai device khusus broadcast, bukan nomor CS utama, untuk daftar seperti ini.
- Nomor yang dirusak Excel (tampil seperti `6,28E+12`) ditolak karena angka belakangnya hilang. Ubah kolomnya ke format Teks lalu isi ulang, atau pakai template.
- AI lewat MCP tidak bisa melihat atau memakai daftar kontak impor.

## Broadcast yang dibuat AI lewat MCP

Token MCP milik role CS atau Admin yang punya izin tulis bisa merencanakan broadcast: menulis copy dan variasinya, memilih penerima dengan filter yang sama seperti di form (sumber, program, tahap, status, label, gender, tanggal lead masuk, santri termasuk tipe kelasnya, peserta program, termasuk peserta lulus yang perlu dikirimi link isi data atau link unduh ijazah), mengatur jadwal, melampirkan media yang sudah pernah diunggah, dan membuat rangkaian follow-up berjenjang. Tidak ada yang perlu diatur di server; tool muncul sendiri setelah deploy.

Yang perlu diketahui tim:

1. **Draf AI tidak pernah terkirim sendiri.** Yang diajukan AI berstatus **Menunggu persetujuan** di menu Broadcast. Buka draf itu, periksa penerima, isi, lampiran, dan jadwal, lalu klik **Setujui dan jadwalkan** atau **Tolak** (alasan boleh diisi supaya AI bisa memperbaikinya). Nama token dan pengguna yang membuatnya tampil di halaman itu.
2. **Rangkaian follow-up.** Satu rangkaian berisi 2 sampai 8 langkah ke penerima yang sama, misalnya hari ke-0, ke-2, dan ke-5. Penerima ditentukan dari filter langkah 1 saat disetujui. Langkah berikutnya dikirim sekian hari setelah langkah sebelumnya benar-benar terkirim ke orang itu, dan berhenti untuk orang yang membalas, pindah tahap atau status lead, sudah closing, atau membalas STOP (sesuai pilihan di rangkaian). Satu klik **Setujui** di langkah mana pun menjadwalkan seluruh rangkaian; **Hapus rangkaian** menghapus semua langkah yang masih draf.
3. **Yang tidak bisa dilakukan AI:** menyetujui broadcast, melanjutkan broadcast yang dijeda, mengirim ulang yang gagal, mengubah jeda, batas harian, jam kirim, atau teks STOP, dan mengeluarkan nomor dari daftar berhenti. AI boleh menjeda atau membatalkan broadcast yang sedang berjalan bila diminta.
4. **Kirim tes lewat AI** hanya ke nomor tes milik pemilik token, yaitu nomor terakhir yang ia pakai di tombol **Kirim tes** dashboard, maksimal 10 kali per jam. Pemilik token perlu mengirim tes sekali dari dashboard supaya nomornya tersimpan.
5. **Nomor yang dihapus manual** di draf buatan AI tetap terhapus walaupun AI mengubah draf itu lagi. AI hanya melihat jumlahnya, bukan nomornya.
6. Semua pemanggilan tool tercatat di audit AI dengan nama token.

## Perawatan rutin

- **Ganti API key sebelum 90 hari.** Buat key baru di GOWA, ganti di `GOWA_BROADCAST_DEVICES`, lalu restart. Broadcast yang sempat dijeda karena key habis bisa dilanjutkan dengan tombol **Lanjutkan**.
- **Backup folder `data/broadcast-media/`** bersama `data/app.db`. Lampiran broadcast disimpan di sana dengan nama acak dan hanya bisa dibaca aplikasi.
- **Menambah atau menghapus device** selalu lewat `.env` lalu restart. API key tidak pernah disimpan di database.

## Kalau ada masalah

| Gejala | Penyebab yang paling mungkin | Yang dicek |
|---|---|---|
| Menu bilang belum ada device GOWA | `GOWA_BROADCAST_DEVICES` kosong atau salah format, `GOWA_URL` kosong, atau aplikasi belum direstart | Format di Langkah 2, lalu restart |
| Device tidak muncul di pilihan | Entri device salah ketik, tanpa `=`, atau tanpa key | Penulisan entri device itu |
| Broadcast terjadwal tetapi tidak ada yang terkirim | Di luar jam kirim, batas harian tercapai, belum lewat jam mulai, atau device GOWA tidak terhubung | Jam di Pengaturan, angka "hari ini x/150", status device di dashboard GOWA |
| Broadcast tiba-tiba berstatus Dijeda | API key ditolak (401): kedaluwarsa, dicabut, atau salah | Buat key baru, ganti di `.env`, restart, lalu klik Lanjutkan |
| Kiriman gambar, video, atau file gagal, teks berhasil | Key tidak punya izin REST Tools | Buat key dengan izin REST Tools |
| Status penerima "Belum pasti" | GOWA tidak memberi jawaban pasti, biasanya karena timeout | Cek chat penerima di WhatsApp. Status ini sengaja tidak dikirim ulang otomatis supaya tidak dobel |
| Status "Gagal" dengan alasan `RATE_LIMITED` | Kuota GOWA 30 pesan per menit per key terpakai proses lain | Biasanya pulih sendiri. Gunakan **Kirim ulang yang gagal** bila perlu |
| Balasan dan STOP tidak tercatat | Webhook belum dipasang untuk device itu, secret berbeda, atau URL salah | Langkah 5 dan uji di Langkah 6 |
| Webhook dijawab 401 | Secret kosong, berbeda, atau header tanda tangan tidak dikirim | Samakan `webhook_secret` di GOWA dengan `.env`, lalu restart |
| Unggah lampiran gagal | File melebihi batas, jenis file tidak didukung, atau folder data tidak bisa ditulis | Ukuran dan jenis file. Folder `data/` harus bisa ditulis (systemd mengizinkan `/opt/rs-nurdin/data`) |

Untuk melihat error kirim di log:

```bash
ssh addins@103.126.117.185 "sudo journalctl -u rs-nurdin --since '1 hour ago' --no-pager | grep -i broadcast"
```
