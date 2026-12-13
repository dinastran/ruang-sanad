# Panduan: Data Ijazah Peserta Program (mis. SBF)

Fitur ini ada di halaman **CRM → Program → (program pendek) → tab batch**, bagian **Ijazah** di bawah tabel Peserta & kehadiran.

## Alur

1. **Lulus otomatis.** Peserta yang hadir **3 sesi berturut-turut** di batch-nya (urut nomor sesi, mis. S1–S2–S3 atau S2–S3–S4) langsung ditandai lulus saat absen ke-3 tercatat, baik lewat link absensi maupun centang admin. Di daftar Ijazah mereka diberi label *otomatis*. Peserta yang absennya tercatat sebelum fitur ini ikut diperiksa saat halaman program dibuka.
   - Admin/CS tetap bisa menandai lulus manual lewat **Tandai lulus** (centang peserta, lalu **Tandai N lulus**).
   - Bila centang kehadiran dikoreksi sehingga syarat tidak terpenuhi lagi, tanda lulus otomatis dicabut, selama peserta belum mengisi data dan link-nya belum dikirim.
   - Peserta yang tanda lulusnya dibatalkan admin (**×**) tidak ditandai lulus otomatis lagi. Admin masih bisa menandainya manual.
2. **Kirim link ke peserta.** Begitu ada peserta yang baru lulus, sistem menyiapkan **draf broadcast** "Link ijazah [program] · [batch]" berisi semua peserta lulus di batch itu yang belum dikirimi link, masing-masing dengan link pribadinya (`{link_ijazah}`). Tombol **Cek & kirim broadcast link** membuka draf itu; admin/CS mengecek teks, boleh mengubahnya, lalu menekan Kirim seperti broadcast biasa. Tidak ada pesan yang terkirim sebelum tombol Kirim ditekan.
   - Bila draf belum ada (mis. sudah terkirim lalu ada peserta lulus baru yang belum masuk), tombol **Siapkan broadcast link** membuat draf baru untuk peserta yang belum dikirimi.
   - Peserta yang sudah dikirimi link tidak masuk broadcast berikutnya. Nomor yang minta berhenti (STOP) atau dua peserta dengan nomor WA yang sama dilewati broadcast; kirim link mereka lewat **Salin link** / **Salin pesan**.
   - Di menu Broadcast, pilihan penerima **Peserta program → Hanya peserta lulus yang belum dikirimi link data ijazah** bisa dipakai manual juga. Tiap variasi pesan wajib memuat `{link_ijazah}`.
3. **Peserta mengisi** nama lengkap (huruf Latin, tanpa bin/binti), nama ayah, nama dalam huruf Arab, dan pas foto 3x4. Bin/binti mengikuti jenis kelamin yang tercatat; bila belum tercatat, peserta memilih sendiri. Foto dipotong 3:4 langsung di form (JPEG, minimal 300×400 px). Peserta mencentang **Data sudah benar** sebelum kirim, dan masih bisa mengubah data selama belum disetujui.
4. **Periksa.** Status di dashboard: *Belum isi*, *Perlu dicek*, *Perlu perbaikan*, *Disetujui*.
   - **Setujui** mengunci data; form peserta jadi hanya-baca.
   - **Minta perbaikan** membuka kunci dan menampilkan alasan di form peserta. Salin pesan lagi untuk memberi tahu peserta.
   - **×** membatalkan status lulus (tidak bisa untuk yang sudah disetujui; minta perbaikan dulu). Link lama tidak berlaku, foto dihapus, dan peserta itu tidak ditandai lulus otomatis lagi.
5. **Cari peserta.** Kotak pencarian di tabel Peserta & kehadiran dan di bagian Ijazah menyaring berdasarkan nama, nomor WhatsApp (boleh tanpa 0/62, spasi, atau tanda hubung), atau nomor pesanan.
6. **Ekspor untuk desainer.** **Unduh ZIP** berisi `data.csv` (nama ijazah, nama lengkap, bin/binti, nama ayah, nama Arab, ikhwan/akhwat, batch, no. pesanan, file foto) dan folder `foto/` dengan nama file yang sama seperti di CSV. Hanya data yang disetujui, kecuali memakai **ZIP + belum dicek**. Nomor WhatsApp tidak ikut diekspor. CSV memakai UTF-8 BOM agar huruf Arab terbaca di Excel.

## Catatan teknis

- Migrasi `0189_create_program_ijazah_table.sql`, `0190_add_sumber_to_program_ijazah.sql`, dan `0191_create_program_ijazah_kecuali_table.sql` jalan otomatis saat aplikasi start.
- Link di broadcast memakai `APP_URL` (mis. `https://dashboard.ruangsanad.com`). Bila `APP_URL` kosong atau broadcast WhatsApp belum diatur, draf tidak dibuat dan link tetap bisa dikirim lewat Salin pesan.
- Aturan lulus otomatis berlaku untuk semua program pendek (jenis program).
- Foto disimpan privat di folder `ijazah-foto/` di samping file database (mis. `data/ijazah-foto/`), tidak bisa dibuka tanpa login atau token peserta. Folder `data/` sudah termasuk `ReadWritePaths` service.
- Link hanya berlaku selama pesanan peserta aktif. Pengiriman form dibatasi 20 kali per 10 menit per IP.
