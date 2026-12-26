# Tab "Per Guru" di menu Kelas

Status: disetujui 2026-12-26.

## Tujuan

Permintaan Admin Kelas: satu tabel berisi semua guru, jumlah kelas, dan jumlah mahasantrinya. Setiap angka bisa diklik dan menampilkan nama kelas beserta nama mahasantri guru itu.

Bukan tujuan: unduh atau cetak daftar, mengubah data dari tabel ini, membuka tabel untuk Koordinator Guru atau CS, dan kelas program pendek (pengajarnya teks bebas, tidak terhubung ke data guru).

## Letak

Tab di menu Kelas: "Daftar Kelas" dan "Per Guru" (`/app/kelas/per-guru`). Halaman masuk Admin Kelas adalah menu Kelas; mereka tidak punya menu Dashboard. Akses: Admin Kelas dan Super Admin, sama dengan menu Kelas.

## Cara yang dipertimbangkan

- **A. Panel samping (dipilih).** Tabel tetap di tempat, daftar muncul di panel kanan (layar penuh di HP). Cepat pindah guru; lebar panel terbatas.
- **B. Baris melebar di tabel.** Paling mirip sketsa, tetapi guru dengan 14 kelas mendorong baris lain jauh ke bawah.
- **C. Halaman per guru.** Paling lega, tetapi harus bolak-balik antar guru.

## Aturan hitung

- Jumlah kelas = kelas aktif guru itu. Jumlah mahasantri = santri aktif dan cuti di kelas aktif, sama dengan kartu di Daftar Kelas. Santri cuti diberi tanda.
- Semua guru aktif tampil, termasuk yang belum punya kelas (0). Guru nonaktif hanya tampil bila masih memegang kelas aktif, dengan tanda "Nonaktif".
- Kelas aktif tanpa guru masuk baris "Belum ada guru" di urutan paling akhir.
- Santri di kelas nonaktif tidak masuk angka tabel. Bila ada, muncul peringatan di atas tabel yang bisa diklik untuk melihat kelas dan namanya.

## Tampilan

- Kolom: nomor, nama pengajar, jumlah kelas, jumlah mahasantri. Bisa cari nama guru dan urut menurut tiap kolom. Awalnya urut nama.
- Kedua angka membuka panel yang sama: daftar kelas, dan di bawah tiap kelas nama mahasantrinya. Guru tanpa kelas tampil 0 dan angkanya tidak bisa diklik.
- Nama kelas rapi disusun dari data kelas: "Private 1x · PT", lalu "Sabtu 08.30 · Angkatan 40 · Akhwat". Bagian yang kosong dilewati. Kelas dengan level campur menampilkan semua levelnya ("PT & TQ").
- Nama kelas membuka Detail Kelas; tombol kembali di sana kembali ke tabel dengan panel guru yang sama masih terbuka.
- Nama mahasantri membuka datanya.

## Diserahkan ke pelaksana

Bentuk data dari server, nama komponen, dan tata letak detail, mengikuti pola halaman yang ada dan DESIGN.md.
