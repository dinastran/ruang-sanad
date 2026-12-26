# Broadcast WhatsApp: hapus nomor dari daftar penerima

Status: disetujui 2026-12-26.

## Tujuan

CS sering tahu ada beberapa orang yang sudah mendapat info lebih dulu (lewat chat biasa). Nomor mereka perlu dikeluarkan dari satu broadcast tanpa mengubah filter dan tanpa memasukkannya ke daftar berhenti.

Bukan tujuan: menebak otomatis siapa yang sudah dapat info; mengingat nomor untuk broadcast lain; daftar hapus untuk AI (MCP).

## Cara yang dipertimbangkan

- **A. Klik + tempel, juga saat antre (dipilih).** Hapus per baris atau tempel banyak nomor dari CS. Setelah dijadwalkan, nomor yang masih antre tetap bisa dihapus.
- **B. Klik + tempel, hanya sebelum dijadwalkan.** Lebih sedikit kode, tetapi nomor yang terlewat hanya bisa dicegah dengan membatalkan seluruh broadcast.
- **C. Klik saja.** Lambat bila CS memberi daftar panjang.

Berlaku hanya untuk broadcast itu (dipilih), bukan untuk semua broadcast program yang sama, supaya orangnya tidak terlewat di batch berikutnya.

## Draf

- Nomor yang dihapus disimpan di JSON filter broadcast (`kecuali`, format 62…), jadi tidak perlu migrasi. Penerima tetap dihitung ulang saat dijadwalkan dan nomor di `kecuali` selalu dikeluarkan, juga bila baru masuk filter belakangan.
- **Cek penerima** menampilkan semua penerima (bukan 50 pertama), bisa dicari, 50 per halaman, dengan tombol Hapus per baris. Nomor yang dihapus tampil di bawahnya dengan tombol Kembalikan.
- Tempel: satu nomor per baris atau dipisah koma; nama dan nomor urut boleh ikut. Yang tidak terbaca dan yang tidak ada di daftar penerima ditampilkan, tidak diabaikan diam-diam.
- Tombol Jadwalkan dan Setujui mati selama ada perubahan yang belum disimpan, karena yang dikirim adalah draf tersimpan. Tanpa ini, nomor yang baru dihapus bisa tetap terkirim.

## Setelah dijadwalkan

- Tombol Hapus per baris dan tempel nomor, hanya untuk status `antre`. Baris menjadi `dibatalkan` dengan alasan "dihapus dari daftar oleh <nama>"; pesan yang sudah terkirim tidak berubah.
- Daftar penerima bisa dicari menurut nama atau nomor.
- Pada rangkaian follow-up, langkah berikutnya untuk orang itu ikut berhenti (aturan rangkaian yang sudah ada).

## AI (MCP)

- Laporan broadcast hanya memberi jumlah nomor yang dihapus, bukan nomornya.
- AI yang mengubah filter draf tidak menghapus daftar `kecuali` buatan manusia.
