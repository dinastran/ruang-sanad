# Cetak ijazah program pendek (Samai & Qiroah IWQ)

## Tujuan
Peserta program pendek yang lulus dan datanya sudah disetujui mendapat 2 file PDF
siap cetak: **Ijazah Samai** (1 halaman) dan **Ijazah Qiroah IWQ** (2 halaman).
Sebelumnya data diekspor sebagai ZIP lalu dikerjakan desainer satu per satu.

## Keputusan pemilik produk (22 Des 2026)
- Guru diatur **per ijazah per batch** (Samai dan IWQ boleh beda orang): nama, foto
  (IWQ saja), tanda tangan, tanggal.
- Foto mahasantri dan guru di **halaman 2 IWQ**, mengapit kotak teratas bagan sanad.
- Role `admin_kelas` mendapat **halaman Ijazah Program saja**, tanpa lead, nomor WA,
  sesi, dan pembayaran. CS dan super admin juga bisa dari halaman program.
- Peserta **mengunduh sendiri** dari link pribadi yang sudah ada; admin bisa unduh
  satuan dan ZIP satu batch.

## Pendekatan
1. **PDF dibuat di server Go di atas template Canva asli (dipilih).** Halaman template
   diimpor sebagai vektor (`go-pdf/fpdf` + `gofpdi`), huruf Arab disusun dengan
   HarfBuzz (`go-text/typesetting`) dan digambar sebagai outline. Tidak perlu
   Chrome/LibreOffice di server; hasil uji sekitar 40 ms per file.
2. Dibuat di browser: beban ZIP satu batch pindah ke HP/laptop admin dan hasil bisa
   berbeda antarperangkat.
3. Chrome headless di server: mudah ditulis, tetapi menambah ratusan MB dan proses
   baru di server yang sekarang hanya menjalankan satu file.

## Aturan
- PDF dibuat saat diminta, tidak disimpan. Mengubah data guru mengubah unduhan
  berikutnya; file yang telanjur diunduh tidak berubah.
- Unduhan terbuka bila data peserta `disetujui` dan data guru ijazah itu lengkap.
- Tanggal bawaan = sesi terakhir batch; admin boleh mengubahnya. Dicetak Masehi
  dengan angka dan nama bulan Arab.
- Nama dicetak dalam huruf Arab; nama Latin kecil di Samai dan di bawah foto IWQ.
  Nama panjang dikecilkan, lalu dipecah dua baris.
- Latar kertas pada foto tanda tangan dihapus otomatis. Foto dan tanda tangan guru
  disimpan privat bersama foto peserta.
- Data guru bisa disalin dari batch sebelumnya (batch dibuka tiap pekan).
- Admin bisa membuka contoh ijazah dengan nama contoh sebelum menyetujui peserta.

## Di luar cakupan
Koreksi teks Arab template, pilihan kata sesuai jenis kelamin (teks template tetap
"الأخ/ت"), kode verifikasi/QR, dan pengiriman WhatsApp otomatis.
