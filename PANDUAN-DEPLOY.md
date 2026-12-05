# 🚀 Panduan Deploy RuangSanad ke Server (Bahasa Super Simpel)

Panduan ini menuntun kamu **dari nol** sampai aplikasi bisa dibuka di
**https://rs.nurdin.digital**. Ikuti urut dari atas ke bawah, jangan loncat. 🙂

> Server kamu: **Ubuntu, RAM 1 GB, Hardisk 60 GB, sudah ada 2 website aktif.**
> Aplikasi kita cuma **1 file program kecil** yang jalan di **port 8080**, jadi
> tidak mengganggu 2 website yang sudah ada.

---

## 🧠 Gambaran besar (baca dulu 30 detik)

Cara kerjanya begini:

1. **Di laptop kamu** (Mac): kita "masak" aplikasinya jadi 1 file program +
   file tampilan (namanya *build*).
2. File itu **dikirim ke server** lewat internet (SSH).
3. Di server, program dijalankan otomatis oleh **systemd** (biar hidup terus,
   auto-nyala lagi kalau server restart).
4. Program mendengarkan di **port 8080**.
5. **Cloudflare** yang memegang domain `rs.nurdin.digital` akan meneruskan
   pengunjung ke server kamu di **port 8080**.

Enaknya: **server tidak perlu install apa-apa** (tidak perlu Go, Node, dll).
Semua "masak-memasak" terjadi di laptop kamu. Server cuma menjalankan 1 file.
Ini penting karena RAM server cuma 1 GB. 👍

---

## ✅ Bagian 0 — Yang harus sudah ada

**Di laptop kamu (Mac):**
- Sudah bisa menjalankan aplikasi ini secara lokal (Go & Node/npm terpasang).
- Terminal.

**Di server:**
- IP server kamu: **103.126.117.185**.
- Kamu login sebagai user **addins** (sudah bisa SSH tanpa password), dan addins
  punya **sudo tanpa password** (sudah dicek ✅).

**Di Cloudflare:**
- Domain `nurdin.digital` sudah ada di akun Cloudflare kamu. ✔️ (kata kamu sudah)

---

## 🔑 Bagian 1 — Pastikan bisa masuk server tanpa password (SSH key)

Script deploy butuh SSH **tanpa ketik password** (pakai kunci). Cek dulu:

```bash
ssh addins@103.126.117.185 "echo berhasil-masuk"
```

- Kalau muncul `berhasil-masuk` **tanpa diminta password** → ✅ lanjut ke Bagian 2.
- Kalau **diminta password**, pasang kunci dulu (sekali saja):

```bash
# Kalau belum punya kunci SSH, bikin dulu (tekan Enter terus):
ls ~/.ssh/id_ed25519.pub || ssh-keygen -t ed25519

# Kirim kunci ke server (nanti diminta password server 1x terakhir kali):
ssh-copy-id addins@103.126.117.185

# Tes lagi, harusnya sekarang tidak minta password:
ssh addins@103.126.117.185 "echo berhasil-masuk"
```

> Ganti `103.126.117.185` dengan IP server kamu yang asli, di semua perintah.

---

## ⚙️ Bagian 2 — Siapkan file konfigurasi `.deploy`

Di folder project (di laptop), buat file `.deploy` dari contohnya:

```bash
cd /Users/nurdiansyahdisastra/ruang-sanad
cp .deploy.example .deploy
```

Lalu buka `.deploy` (pakai editor apa saja) dan isi seperti ini:

```bash
APP_NAME=rs-nurdin
SERVER_USER=addins
SERVER_HOST=103.126.117.185
SERVER_PATH=/opt/rs-nurdin
```

Penjelasan bayi:
- `APP_NAME=rs-nurdin` → nama program kita di server (biar beda dari 2 web lain).
- `SERVER_USER=addins` → kamu login sebagai **addins** (root langsung ditolak
  server). Tidak apa-apa: addins punya **sudo tanpa password**, jadi script tetap
  bisa memasang service. ✅
- `SERVER_HOST` → IP server kamu.
- `SERVER_PATH=/opt/rs-nurdin` → folder rumah aplikasi di server.

> ℹ️ File `.deploy` di project kamu **sudah saya isikan** dengan nilai di atas.
> Jadi kamu tidak perlu mengetik ulang — tinggal lanjut.

> File `.deploy` **rahasia** dan sudah otomatis di-*ignore* git (tidak akan
> ikut ter-upload ke GitHub). Aman.

---

## 🔍 Bagian 3 — Cek port 8080 masih kosong di server

Biar tidak tabrakan dengan 2 website yang sudah ada:

```bash
ssh addins@103.126.117.185 "sudo ss -tlnp | grep ':8080' || echo 'PORT 8080 KOSONG, aman'"
```

- Kalau muncul **`PORT 8080 KOSONG, aman`** → ✅ lanjut.
- Kalau ada tulisan lain (berarti port 8080 dipakai), kabari saya — nanti kita
  ganti ke port lain (misal 8090) dan sesuaikan.

---

## 🚀 Bagian 4 — Jalankan deploy pertama kali

Ini langkah utamanya. Dari folder project di laptop:

```bash
cd /Users/nurdiansyahdisastra/ruang-sanad
./scripts/deploy.sh
```

Script ini akan otomatis:
1. Build tampilan (frontend) + program (Go) di laptop kamu.
2. Kirim file ke server.
3. Karena belum pernah dideploy, dia jalan **mode first-deploy** dan akan
   **bertanya 2 hal**:

   - **Application Port (default: 8080):** → langsung tekan **Enter** (biar 8080).
   - **Application URL:** → ketik persis:
     ```
     https://rs.nurdin.digital
     ```
     lalu Enter.

4. Script akan membuat file `.env`, memasang systemd service, dan
   **menyalakan aplikasi**. Di akhir muncul:
   ```
   ✓ Service is running
   ═══ FIRST DEPLOY COMPLETE ═══
   ```

🎉 Aplikasi sudah hidup di server (di port 8080), tapi belum bisa diakses dari
internet sampai kita atur firewall + Cloudflare (bagian berikutnya).

> **Kalau nanti mau update aplikasi** (setelah ada perubahan kode), cukup jalankan
> `./scripts/deploy.sh` lagi. Dia otomatis tahu ini "update" dan hanya menimpa
> file + restart. Gampang. (lihat Bagian 8)

---

## 🧱 Bagian 5 — Buka port 8080 di firewall server

Cloudflare perlu bisa "menelepon" server kamu di port 8080. Buka portnya:

```bash
# Cek dulu firewall aktif atau tidak:
ssh addins@103.126.117.185 "sudo ufw status"
```

- Kalau hasilnya **`Status: active`**, buka port 8080:
  ```bash
  ssh addins@103.126.117.185 "sudo ufw allow 8080/tcp && sudo ufw reload"
  ```
- Kalau hasilnya **`Status: inactive`**, port sudah terbuka, **lewati** langkah ini.

Sekarang tes dari laptop, apakah aplikasi kebuka lewat IP langsung:

```bash
curl -I http://103.126.117.185:8080/login
```

Kalau muncul `HTTP/1.1 200 OK` → ✅ mantap, aplikasi hidup & port terbuka.
Lanjut ke Cloudflare.

> 🔒 **Lebih aman (opsional):** daripada membuka 8080 ke seluruh dunia, kamu bisa
> membuka 8080 **hanya untuk IP milik Cloudflare**. Lihat "Bagian Bonus A" di bawah.

---

## ☁️ Bagian 6 — Setting Cloudflare (3 langkah)

Buka https://dash.cloudflare.com → klik domain **nurdin.digital**.

### Langkah 6.1 — Arahkan subdomain `rs` ke server (DNS)

1. Menu kiri: **DNS → Records**.
2. Klik **Add record**, isi:
   - **Type:** `A`
   - **Name:** `rs`   *(ini yang bikin jadi rs.nurdin.digital)*
   - **IPv4 address:** `103.126.117.185`
   - **Proxy status:** **Proxied** (awan **oranye** 🟠 — WAJIB oranye, jangan abu-abu)
3. **Save**.

### Langkah 6.2 — Suruh Cloudflare pakai port 8080 (Origin Rule)

Ini inti permintaan kamu: arahkan hostname ke port 8080.

1. Menu kiri: **Rules → Origin Rules** → **Create rule**.
2. **Rule name:** `rs ke port 8080`
3. Bagian **When incoming requests match…** (If):
   - Field: **Hostname**
   - Operator: **equals**
   - Value: `rs.nurdin.digital`
4. Bagian **Then… / Rewrite to:**
   - Centang **Destination Port**
   - Isi: **8080**
5. **Deploy** / Save.

Artinya: setiap pengunjung `rs.nurdin.digital`, Cloudflare akan meneruskan ke
server kamu **di port 8080**. ✔️

### Langkah 6.3 — Atur mode SSL khusus subdomain ini (penting!)

Aplikasi kita di port 8080 berbicara **HTTP biasa** (tanpa sertifikat). Jadi
Cloudflare harus "ngobrol HTTP" ke server. Caranya: set mode **Flexible**, tapi
**HANYA untuk rs.nurdin.digital** supaya **2 website lama kamu tidak terganggu**.

1. Menu kiri: **Rules → Configuration Rules** → **Create rule**.
2. **Rule name:** `rs SSL flexible`
3. **When incoming requests match…** (If):
   - Field: **Hostname**, Operator: **equals**, Value: `rs.nurdin.digital`
4. **Then the settings are…**: cari **SSL** → pilih **Flexible**.
5. **Deploy** / Save.

> ❓ *Kenapa tidak ubah SSL global?* Karena mode SSL global berlaku ke SEMUA
> subdomain. Kalau diubah ke Flexible, 2 website lama kamu (yang pakai HTTPS
> beneran) bisa rusak. Pakai **Configuration Rule** = ubah hanya untuk `rs`. Aman. 🛡️
>
> Kalau menu **Configuration Rules** tidak ada di plan kamu, kabari saya — ada
> cara alternatif (pakai Cloudflare Tunnel, lihat Bagian Bonus B, malah lebih aman).

---

## 🎉 Bagian 7 — Tes buka di browser

Tunggu ~1–2 menit biar Cloudflare menyebar, lalu buka:

```
https://rs.nurdin.digital
```

Harusnya muncul halaman **login RuangSanad**. **SELESAI!** 🥳

Kalau belum muncul, sabar 2–3 menit (DNS/Cloudflare kadang butuh waktu), lalu
coba **hard refresh** (Cmd+Shift+R) atau buka di jendela **incognito**.

---

## 🔁 Bagian 8 — Cara UPDATE aplikasi ke depannya

Setiap kali ada perubahan kode dan mau memperbarui yang di server, cukup:

```bash
cd /Users/nurdiansyahdisastra/ruang-sanad
./scripts/deploy.sh
```

Karena aplikasi sudah pernah dideploy, script otomatis masuk **mode update**:
build ulang di laptop → kirim → restart. Data (database santri, dll) **tidak
hilang** karena disimpan di folder `data/` yang tidak ditimpa. ✔️

---

## 🛠️ Bagian 9 — Perintah berguna (copy-paste kalau perlu)

```bash
# Lihat log aplikasi secara live (Ctrl+C untuk keluar):
ssh addins@103.126.117.185 "sudo journalctl -u rs-nurdin -f"

# Cek status aplikasi (hidup/mati):
ssh addins@103.126.117.185 "systemctl status rs-nurdin"

# Restart aplikasi:
ssh addins@103.126.117.185 "sudo systemctl restart rs-nurdin"

# Nyalakan aplikasi (kalau mati):
ssh addins@103.126.117.185 "sudo systemctl start rs-nurdin"

# Matikan aplikasi:
ssh addins@103.126.117.185 "sudo systemctl stop rs-nurdin"
```

---

## 🩹 Bagian 10 — Kalau ada masalah (Troubleshooting)

**A. Buka rs.nurdin.digital muncul error 502 / 521 / "Web server is down".**
- Berarti Cloudflare tidak bisa menjangkau aplikasi di port 8080. Cek:
  1. Aplikasi hidup? `ssh addins@103.126.117.185 "systemctl status rs-nurdin"`
  2. Port 8080 terbuka? `ssh addins@103.126.117.185 "sudo ufw status"` → pastikan `8080/tcp ALLOW`.
  3. Tes langsung: `curl -I http://103.126.117.185:8080/login` → harus `200 OK`.
  4. Origin Rule port 8080 sudah "Deploy"? DNS `rs` sudah **Proxied (oranye)**?

**B. Muncul "redirect loop" / halaman berputar-putar.**
- Biasanya mode SSL. Pastikan Configuration Rule untuk `rs.nurdin.digital` = **Flexible**.

**C. Deploy gagal "Cannot connect to server via SSH".**
- Ulangi **Bagian 1** (SSH key). Pastikan `ssh addins@103.126.117.185 "echo ok"` jalan tanpa password.

**D. Aplikasi mati sendiri / kehabisan RAM (server cuma 1 GB).**
- Cek pemakaian: `ssh addins@103.126.117.185 "free -h"`.
- Aplikasi ini ringan (~30–80 MB), tapi kalau server sudah mepet karena 2 web
  lain, pertimbangkan tambah **swap** 1 GB:
  ```bash
  ssh addins@103.126.117.185 "sudo fallocate -l 1G /swapfile && sudo chmod 600 /swapfile && sudo mkswap /swapfile && sudo swapon /swapfile && echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab"
  ```

**E. Lihat error detail aplikasi:**
```bash
ssh addins@103.126.117.185 "sudo journalctl -u rs-nurdin -n 50 --no-pager"
```

---

## ➕ Bagian 11 — (Opsional) Aktifkan Login Google & Email

Aplikasi tetap jalan tanpa ini. Kalau mau mengaktifkan, edit `.env` di server:

```bash
ssh addins@103.126.117.185 "nano /opt/rs-nurdin/.env"
```

Isi (contoh):
```
GOOGLE_CLIENT_ID=xxx
GOOGLE_CLIENT_SECRET=xxx
GOOGLE_REDIRECT_URL=https://rs.nurdin.digital/auth/google/callback

SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USER=email-kamu@gmail.com
SMTP_PASS=app-password-gmail
FROM_EMAIL=noreply@nurdin.digital
```
Lalu restart: `ssh addins@103.126.117.185 "sudo systemctl restart rs-nurdin"`.

---

## 🎁 Bagian Bonus A — (Opsional, LEBIH AMAN) Kunci port 8080 hanya untuk Cloudflare

Supaya orang tidak bisa mengakses `http://IP_SERVER:8080` langsung (bypass
Cloudflare), izinkan port 8080 **hanya dari IP Cloudflare**:

```bash
ssh addins@103.126.117.185 'bash -s' <<"EOF"
# Hapus izin 8080 yang terbuka umum (kalau tadi sudah dibuka):
sudo ufw delete allow 8080/tcp 2>/dev/null || true
# Izinkan 8080 hanya dari rentang IP Cloudflare:
for ip in $(curl -s https://www.cloudflare.com/ips-v4); do sudo ufw allow from $ip to any port 8080 proto tcp; done
for ip in $(curl -s https://www.cloudflare.com/ips-v6); do sudo ufw allow from $ip to any port 8080 proto tcp; done
sudo ufw reload
echo "OK: port 8080 sekarang hanya untuk Cloudflare"
EOF
```

---

## 🎁 Bagian Bonus B — (Alternatif paling aman) Cloudflare Tunnel

Kalau kamu **tidak mau membuka port sama sekali** dan tidak mau ribet SSL,
Cloudflare Tunnel adalah cara paling aman & simpel (server "menelepon keluar"
ke Cloudflare, jadi tidak ada port yang dibuka). Kabari saya kalau mau pakai ini —
saya buatkan panduannya. (Untuk sekarang, panduan utama di atas sudah cukup dan
sesuai permintaan kamu: Origin Rule → port 8080.)

---

## 📌 Catatan teknis penting (untuk kamu simpan)

- **Aplikasi dibangun di laptop, bukan di server.** Jadi server tidak butuh Go/
  Node — cocok untuk RAM 1 GB. Yang di-upload cuma: 1 file program + folder
  `dist/` (tampilan) + folder `migrations/` (struktur database).
- **Database** = SQLite, 1 file di `/opt/rs-nurdin/data/app.db`. Migrasi
  (perubahan struktur tabel) **jalan otomatis** setiap aplikasi start. Kamu tidak
  perlu menjalankan migrasi manual.
- **Program jalan sebagai `root`** lewat systemd (paling simpel untuk 1 server
  pribadi). Bisa diperketat nanti kalau perlu.
- **Perubahan yang saya lakukan agar deploy mulus di laptop Mac → server Linux:**
  driver SQLite diganti ke versi **pure-Go (`modernc.org/sqlite`)**, sehingga
  program bisa dibuild jadi 1 file statis untuk Linux **tanpa CGO/compiler C**.
  Program lokal kamu sudah dites dan tetap jalan normal. ✔️

---

---
🔁 Cara push perubahan dari LOCAL ke SERVER

Alurnya simpel — cukup 1 perintah:

1. Edit + tes di local seperti biasa:
npm run dev:all      # atau: npm run dev + go run ./cmd/laju-go

2. (Opsional tapi disarankan) commit ke git dulu:
git add -A && git commit -m "pesan perubahan"

3. Push ke server — 1 perintah:
./scripts/deploy.sh
Itu saja. Karena service sudah ada, dia jalan mode update otomatis (tidak tanya-tanya): build di laptop → stop service → upload binary + dist + migrations + public → start lagi.

Yang otomatis terjaga:
- ✅ Data aman — folder data/ (DB santri, user, dll) tidak ditimpa.
- ✅ Migrasi DB otomatis — kalau kamu tambah file di migrations/, migrasi jalan sendiri saat service start (goose). Tidak perlu perintah manual.
- ✅ Auto-restart kalau server reboot (systemd enabled).

Cek setelah deploy:
ssh addins@103.126.117.185 'sudo journalctl -u rs-nurdin -n 20 --no-pager' lihat log
 lalu buka https://rs.nurdin.digital (hard refresh)

▎ 💡 Kalau perubahan hanya di frontend (Svelte), setelah deploy kadang perlu hard refresh (Cmd+Shift+R) karena hash file berubah. Kalau berubah kode Go, service otomatis pakai binary baru.

---
Ringkasnya: edit → ./scripts/deploy.sh → selesai. 🚀
## Pembayaran online (Xendit) untuk Link Pendaftaran

1. Di dashboard Xendit (akun yayasan, sudah lolos verifikasi), buat **Secret API key** dengan izin *Money-in* write.
2. Settings → Webhooks: isi URL **Payment Session** (`completed` dan `expired`) dengan `<APP_URL>/webhooks/xendit` (mis. `https://dashboard.ruangsanad.com/webhooks/xendit`), lalu salin **Verification token**.
3. Isi `.env` lalu restart:
   ```
   XENDIT_SECRET_KEY=xnd_production_...
   XENDIT_CALLBACK_TOKEN=<verification token>
   APP_URL=https://dashboard.ruangsanad.com
   ```
   Gateway hanya aktif bila dua variabel Xendit terisi dan `APP_URL` memakai https. Tanpa itu halaman bayar memakai transfer manual saja.
4. Uji dulu dengan key **test mode** (`xnd_development_...`): bayar memakai simulator di halaman checkout Xendit, pastikan lead berubah ke *Terverifikasi* dan muncul notifikasi keuangan.
5. Bukti transfer manual disimpan di `data/payment_proofs/` — sertakan folder ini dalam backup.

## Nomor Admin Kelas lewat API key GOWA (Sapa, pengingat kelas, balasan)

Semua pesan otomatis dari nomor Admin Kelas sekarang dikirim lewat **satu mesin kirim** di dashboard
yang memakai API key privat GOWA. Tanpa key ini, sapaan, pengingat, dan balasan dari dashboard tidak terkirim.

1. Di server GOWA (versi yang sudah memuat perubahan W-01), buat API key untuk device `admin-kelas`
   sesuai `docs/private-api-keys.md` di repo GOWA. Key berlaku 90 hari.
2. Isi di `.env` dashboard, lalu restart aplikasi:
   ```
   GOWA_URL=http://127.0.0.1:3000
   GOWA_ADMIN_KELAS_API_KEY=<key dari langkah 1>
   ```
3. Di halaman **Sapa Mahasantri → Pengaturan**, isi tanggal kedaluwarsa key. Dashboard akan memberi
   peringatan 14 hari sebelum key habis. Buat key baru sebelum tanggal itu, ganti di `.env`, lalu restart.
4. Cek kartu status di halaman yang sama: harus tertulis "Nomor terhubung".

Catatan:
- **Saklar darurat** di halaman Sapa Mahasantri menghentikan semua kiriman nomor Admin Kelas seketika.
- Bila GOWA tidak menjawab (timeout), pesan dicoba ulang dengan kunci yang sama, sehingga GOWA tidak
  mengirimnya dua kali. Setelah 5 kali tanpa kepastian, pesan ditandai "tidak pasti" dan tidak dikirim ulang.
- Worker CS (`bridge_cs`) tidak berubah.

### Pengingat kelas (japri sebelum pertemuan)

Halaman **Sapa Mahasantri → Pengingat kelas**. Bawaan: **Mati**.

1. Di detail tiap kelas, isi **Link Zoom** (https, zoom.us atau meet.google.com). Kelas tanpa link tetap
   diingatkan dengan tulisan "(link ada di grup kelas)" dan muncul di daftar **Data kurang**.
2. Centang **Ikut pilot pengingat** di 1–2 kelas, lalu set mode ke **Pilot**. Pantau ringkasan hari ini
   beberapa hari sebelum mengganti ke **Semua kelas**.
3. Periksa dan setujui isi template. Template wajib memuat `{jam}`.
4. Pengingat dijadwalkan tiap 15 menit untuk pertemuan 2 hari ke depan. Kelas yang mulai sebelum 07.00
   diingatkan pukul 20.00–21.30 malam sebelumnya. Jadwal yang dibatalkan/dipindah membatalkan
   pengingatnya; santri cuti, nonaktif, atau pindah kelas dicek ulang tepat sebelum kirim.

### Todo Admin Kelas dan usulan izin

Menu **Todo Admin Kelas** (`/app/kelas/todo`) mengumpulkan semua yang perlu ditangani manusia:
usulan izin, pesan perlu dibalas, kirim gagal/tidak pasti, tindak lanjut alpa, temuan AI, dan data kurang.

- Balasan santri atas pengingat (sampai 30 menit setelah kelas mulai) yang berbunyi izin/sakit/tidak bisa
  hadir menjadi **usulan izin**. Admin mengonfirmasi (izin/sakit) atau menolak. Setelah dikonfirmasi,
  form tutup pertemuan guru terisi awal "izin"/"sakit"; guru tetap bisa mengubahnya. Bila pertemuan sudah
  ditutup, hanya status **alpa** yang diganti.
- Balasan ucapan saja ("siap", "terima kasih", emoji) atas pengingat tidak masuk "pesan perlu dibalas".
- Pembacaan izin memakai aturan kata kunci; kalimat yang tidak dikenali tetap muncul sebagai pesan biasa.
- Kirim tidak pasti: cek dulu di WhatsApp Admin Kelas, lalu pilih *Tandai sampai*, *Batalkan*, atau
  *Kirim ulang* (kunci baru). Pengingat tidak pasti yang lewat batas otomatis "lewat batas".

### Rapor bulanan otomatis dan cakupan kontak

Tab **Rapor bulanan** di Sapa Mahasantri. Bawaan: **mati** (migrasi 0172).

1. Isi nomor uji di tab Pengaturan, lalu di tab Rapor centang *Mode uji* dan pilih *Aktif*. Rapor bulan
   lalu dikirim ke nomor uji, maksimal 5 per hari, tanpa mencatat kontak riayah. Cek isinya.
2. Matikan mode uji. Mulai tanggal 1 tiap bulan, rapor bulan lalu diantrekan di jam kirim sapaan dan
   disebar ke tanggal 1–10: tiap hari sisa ÷ hari tersisa sampai tgl 10 (minimal 10/hari), dibatasi
   jatah harian (bawaan 100). Yang belum terkirim sampai tgl 10 tetap dikirim sesudahnya; tidak ada yang dibuang.
3. Dilewati: santri tanpa pertemuan selesai di bulan itu, terdaftar setelah tanggal 20, `santri.rapor_opt_out = 1`
   (centang *Kirim rapor bulanan otomatis* di profil santri `/app/riayah/santri/:id`), tanpa nomor WA, atau rapornya sudah dicatat guru.
4. Rapor terkirim dicatat di `riayah_kontak` jenis `rapor` dan muncul di percakapan Sapa santri.

Kontak riayah sekarang: sapaan otomatis, rapor, dan balasan Admin (jenis `percakapan`, sekali per santri
per hari). Penanda "lama tidak dikontak" memakai batas **45 hari**. *Cakupan kontak* (santri aktif yang
dikontak dalam 45 hari) tampil di Todo, Sapa Mahasantri, dan `ringkasan_kondisi` MCP.

### Rotasi API key GOWA Admin Kelas (F-14)

Isi tanggal kedaluwarsa key di pengaturan; Todo dan Sapa menampilkan peringatan mulai 14 hari sebelumnya.
Bila GOWA membalas 401 (key salah/dicabut), pesan tidak dibuang: antrean ditahan dan muncul peringatan
"API key ... ditolak". Rotasi: aktifkan saklar darurat → tunggu tidak ada pesan `sending` → ganti
`GOWA_ADMIN_KELAS_API_KEY` dan tanggal kedaluwarsa → mulai ulang aplikasi → nyalakan saklar lagi.

### Opt-out pengingat (migrasi 0173)

Profil santri (`/app/riayah/santri/:id`) punya centang *Kirim pengingat pertemuan*. Bila dimatikan
(`santri.pengingat_opt_out = 1`), santri tidak diantrekan pengingat, dan pengingat yang sudah antre
dibatalkan saat akan dikirim.

### Riayah pindah ke Admin Kelas (guru baca saja)

- Halaman riayah sekarang `/app/riayah` dan `/app/riayah/santri/:id` (menu *Akademik → Riayah Santri*,
  hanya Admin Kelas/Super Admin; Koordinator Guru lewat menunya sendiri). Link lama `/app/guru/riayah`
  dan `/app/guru/santri/:id` diarahkan (301).
- Guru tidak lagi bisa menulis catatan/kontak riayah dan tidak melihat menu riayah. Guru masih bisa
  membuka profil santri kelasnya (baca saja). Data riayah lama tetap tampil di timeline.
- Koordinator: "perlu perhatian" per guru hanya dari penanda kehadiran dan progres; kartu cakupan
  sapaan per guru diganti *Cakupan kontak Admin Kelas*. MCP `guru_perlu_perhatian` tidak lagi menandai
  guru karena cakupan riayah.
