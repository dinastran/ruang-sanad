# Closing: CS AI vs Admin di Analisis CRM

Status: menunggu persetujuan.

## Tujuan

Mengetahui berapa closing yang diselesaikan CS AI sendiri dan berapa yang dibantu admin. Dipakai untuk dua keputusan: menilai CS AI, dan mengatur lead mana yang layak dimasuki admin.

Bukan tujuan: menilai kinerja tiap admin (balasan dari HP CS tercatat sebagai "Admin" tanpa nama), membuktikan bahwa admin penyebab closing, dan mengubah tool analisis untuk asisten AI.

Gagal bila: angka tidak bisa ditelusuri ke lead-nya, atau CS AI terlihat unggul hanya karena cara menghitungnya.

## Temuan dari data asli (28 Des 2026)

- 30 hari terakhir: 1.386 lead, 76 closing.
- Di semua closing lewat chat yang diperiksa, admin mengirim ucapan dan link grup setelah bukti transfer. Menghitung semua pesan admin membuat full CS AI mendekati 0%.
- Lead yang diam sering disapa admin besoknya (L-4999, L-5000, L-5010). Kalau tingkat closing dihitung per kelompok akhir, lead sulit pindah ke kelompok admin dan CS AI terlihat terlalu bagus.
- 25 closing tidak punya sumber. Contoh L-5131: admin menulis pukul 11.30, staf mencatat closing pukul 11.31, tidak pernah ada chat CS AI.

## Cara yang dipertimbangkan

- **A. Dihitung langsung dari riwayat chat (dipilih).** Data lama langsung ikut dan aturan bisa diubah tanpa mengisi ulang. Sedikit lebih berat saat halaman dibuka.
- **B. Label disimpan di lead saat closing.** Halaman lebih ringan, tetapi data lama harus diisi ulang dan setiap perubahan aturan perlu hitung ulang.
- **C. CS menandai manual.** Menambah kerja CS dan mudah terlewat.

Letak: bagian baru di Analisis CRM (dipilih), bukan halaman tersendiri.

## Aturan hitung

Lead yang dihitung sama dengan bagian Sumber lead: lead yang masuk pada periode terpilih, tanpa spam kecuali yang closing.

**Batas waktu bantuan.** Hanya pesan sebelum batas ini yang dihitung:
1. waktu bukti transfer diterima; kalau kosong
2. gambar atau dokumen terakhir dari lead sebelum pembayaran diverifikasi; kalau tidak ada
3. waktu pembayaran diverifikasi, lalu waktu closing.

Lead yang belum sampai tahap itu dihitung sampai sekarang.

**Kelompok closing**, setiap closing masuk tepat satu:

| Kelompok | Syarat sebelum batas waktu |
|---|---|
| Full CS AI | Ada pesan CS AI, tidak ada pesan admin |
| Dibantu admin: ikut membalas | Ada pesan CS AI, dan admin minimal sekali menjawab pesan lead yang belum dijawab CS AI atau menjawab permintaan bantuan dari CS AI |
| Dibantu admin: menyapa ulang | Ada pesan CS AI dan pesan admin, tetapi admin tidak pernah ikut membalas |
| Lewat form | Tidak ada pesan CS AI, lead mengisi form pendaftaran |
| Tanpa chat CS AI | Sisanya, termasuk closing yang dicatat manual |

Follow-up otomatis dan pesan otomatis dashboard bukan bantuan admin. Pesan otomatis itu juga tidak dihitung sebagai pesan CS AI.

**Rumus:**
- Porsi closing = closing kelompok itu ÷ semua closing pada periode.
- Tingkat closing CS AI = closing Full CS AI ÷ semua lead yang dilayani CS AI, termasuk yang kemudian dimasuki admin.
- Tingkat closing admin = closing Dibantu admin ÷ lead yang dilayani CS AI lalu dimasuki admin. Closing tanpa chat CS AI tidak masuk, supaya catatan manual tidak menaikkan angka admin.

**Kasus khusus:**
- Lead peserta program yang dibuka lagi untuk kelas Reguler dihitung sejak dibuka lagi; bukti transfer lama diabaikan.
- Transkrip lead lost dan "jangan dihubungi" dihapus setelah masa simpan (bawaan 180 hari). Pengirim pesannya masih ada di riwayat lead dan dipakai sebagai cadangan.

## Tampilan

Bagian "Closing: CS AI vs Admin" tepat di atas "Sumber lead", mengikuti pilihan periode yang ada. Angka di bawah hanya ilustrasi.

```
Closing: CS AI vs Admin
Lead masuk periode ini dan status terkininya.

Porsi closing (50)
  Full CS AI              30   60%
  Dibantu admin           12   24%
    menyapa ulang          7
    ikut membalas          5
  Lewat form               3    6%
  Tanpa chat CS AI         5   10%

Tingkat closing
  CS AI   30 dari 1.000 lead dilayani    3,0%
  Admin   12 dari   400 lead dimasuki    3,0%

Per program             Dilayani  Full CS AI  Tingkat
  Tahsin Reguler             700          14     2,0%
  Sepekan Al-Fatihah         300          16     5,3%

Tahap saat admin masuk  Dimasuki     Closing  Tingkat
  Baru                       250           4     1,6%
  Info bayar dikirim          40           6    15,0%
```

- Setiap jumlah closing dan jumlah lead bisa diklik dan membuka daftar lead yang sama persis.
- "Tahap saat admin masuk" = tahap lead ketika admin pertama kali menulis. Tahap tanpa lead tidak ditampilkan.
- Kelompok dengan kurang dari 30 lead diberi tanda "data sedikit".
- Catatan tetap di bawah tabel: angka ini menunjukkan siapa yang terlibat, bukan penyebab closing, dan lead yang baru masuk masih bisa closing.
- Akses sama dengan Analisis CRM.

## Uji yang wajib ada

Satu uji untuk tiap kelompok, ditambah: pesan admin setelah bukti transfer, bukti transfer kosong, follow-up otomatis lalu closing, admin menjawab permintaan bantuan CS AI, lead yang dibuka lagi, dan transkrip yang sudah dihapus. Jumlah semua kelompok harus sama dengan total closing, dan jumlah di tabel harus sama dengan jumlah di daftar lead.

## Diserahkan ke pelaksana

Bentuk query, nama filter di daftar lead, dan tata letak detail, mengikuti pola halaman yang ada dan DESIGN.md. Aturan kelompok ditulis satu kali dan dipakai bersama oleh tabel dan daftar lead.
