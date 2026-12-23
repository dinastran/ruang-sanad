# Broadcast WhatsApp: filter tipe kelas santri dan impor kontak

Status: disetujui 2026-12-23.

## Tujuan

1. CS bisa mengirim broadcast hanya ke santri dengan tipe kelas tertentu (Reguler, Private, Semi Private).
2. CS bisa mengirim broadcast ke kontak dari file (alumni, pendaftar lama, peserta acara, atau data luar) tanpa mencampurnya ke data lead.

Bukan tujuan: filter frekuensi, level, kelas, atau guru; riwayat tipe kelas; daftar impor untuk AI (MCP); batas harian khusus kontak impor.

## Cara yang dipertimbangkan

- **A. Daftar kontak terpisah (dipilih).** Tabel sendiri dan kelompok penerima keempat. Data lead tetap bersih dan daftar bisa dipakai ulang; butuh halaman kelola.
- **B. Impor sebagai lead berlabel.** Lebih cepat karena filter label sudah ada, tetapi orang yang belum pernah chat ikut terhitung di funnel dan antrean follow-up.
- Menyimpan kontak di JSON filter broadcast gugur karena daftar harus bernama dan bisa dipakai ulang.

## Filter tipe kelas

- Sumber: `santri.tipe` saat ini. Pilihan: Reguler, Private, Semi Private, Belum diisi. Kosong = semua.
- `{program}` untuk santri mengikuti tipe: "Tahsin Reguler" / "Tahsin Private" / "Tahsin Semi Private"; belum diisi = "Tahsin".
- Filter tersedia juga untuk tool broadcast AI.

## Impor kontak

- File Excel (.xlsx) atau CSV, maksimal 5.000 baris data. Kolom `nomor_wa` (wajib), `nama`, `program` (opsional). Template Excel bisa diunduh; kolom nomor berformat teks.
- Alur: pilih file → hasil baca (valid, dobel, nomor salah beserta barisnya) → nama daftar → simpan. File dibaca ulang di server saat simpan. Dilakukan dari dalam form broadcast tanpa kehilangan isian, atau dari halaman kelola.
- Kelola: lihat isi, tambah dari file baru, hapus satu kontak, hapus daftar. Daftar yang dipakai draf tidak bisa dihapus. Broadcast yang sudah dijadwalkan tidak terpengaruh karena penerimanya dibekukan.
- Dedupe nomor lintas kelompok: peserta > santri > lead > impor. Daftar STOP dan lead yang minta tidak dihubungi selalu dikeluarkan.
- Akses: CS dan Super Admin. AI tidak bisa memakai daftar impor.

## Pengaman

- "Belum dikenal" = nomor kontak impor yang tidak ada di lead, santri, atau peserta. Jumlahnya tampil di Cek penerima.
- Bila ada yang belum dikenal, menjadwalkan wajib disertai konfirmasi. Diperiksa di server.
- Kalimat STOP wajib aktif bila memakai kontak impor. Diperiksa di server.

## Diserahkan ke pelaksana

Bentuk tabel, nama endpoint, dan tata letak detail, mengikuti pola menu Broadcast yang ada. `broadcast_penerima.jenis` punya CHECK, jadi perlu migrasi baru untuk menerima jenis `impor`.
