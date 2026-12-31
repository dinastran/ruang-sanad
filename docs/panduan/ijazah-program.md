# Panduan: Ijazah Peserta Program (mis. SBF)

Tiap peserta yang lulus mendapat dua ijazah PDF: **Ijazah Samai** (1 halaman) dan **Ijazah Qiroah IWQ** (2 halaman; foto peserta, guru, dan syaikh di halaman 1). Ada dua tempat untuk mengurusnya:

| Halaman | Peran | Isi |
|---|---|---|
| **Akademik → Ijazah Program** (`/app/ijazah-program`) | admin kelas, CS, super admin | Data guru, periksa & setujui data peserta, unduh ijazah. Tanpa lead, pembayaran, atau nomor WhatsApp. |
| **CRM → Program → (program pendek) → tab batch**, bagian Guru di ijazah dan Ijazah | CS, super admin | Semua di atas, ditambah tandai/batalkan lulus, broadcast link, dan ZIP data & foto. |

## Alur

1. **Lulus otomatis.** Peserta yang hadir **3 sesi berturut-turut** di batch-nya (urut nomor sesi, mis. S1–S2–S3 atau S2–S3–S4) langsung ditandai lulus saat absen ke-3 tercatat, baik lewat link absensi maupun centang admin. Di daftar Ijazah mereka diberi label *otomatis*. Peserta yang absennya tercatat sebelum fitur ini ikut diperiksa saat halaman program dibuka.
   - Admin/CS tetap bisa menandai lulus manual lewat **Tandai lulus** (centang peserta, lalu **Tandai N lulus**).
   - Bila centang kehadiran dikoreksi sehingga syarat tidak terpenuhi lagi, tanda lulus otomatis dicabut, selama peserta belum mengisi data dan link-nya belum dikirim.
   - Peserta yang tanda lulusnya dibatalkan admin (**×**) tidak ditandai lulus otomatis lagi. Admin masih bisa menandainya manual.
2. **Kirim link ke peserta.** Begitu ada peserta yang baru lulus, sistem menyiapkan **draf broadcast** "Link ijazah [program] · [batch]" berisi semua peserta lulus di batch itu yang belum dikirimi link, masing-masing dengan link pribadinya (`{link_ijazah}`). Tombol **Cek & kirim link isi data** membuka draf itu; admin/CS mengecek teks, boleh mengubahnya, lalu menekan Kirim seperti broadcast biasa. Tidak ada pesan yang terkirim sebelum tombol Kirim ditekan.
   - Bila draf belum ada (mis. sudah terkirim lalu ada peserta lulus baru yang belum masuk), tombol **Broadcast link isi data (N)** membuat draf baru untuk peserta yang belum dikirimi.
   - Peserta yang sudah dikirimi link tidak masuk broadcast berikutnya. Nomor yang minta berhenti (STOP) atau dua peserta dengan nomor WA yang sama dilewati broadcast; kirim link mereka lewat **Salin link** / **Salin pesan**.
   - Di menu Broadcast, pilihan penerima **Peserta program → Lulus, belum isi data ijazah** bisa dipakai manual juga; format pesannya terisi otomatis. Tiap variasi pesan wajib memuat `{link_ijazah}`.
3. **Peserta mengisi** nama lengkap (huruf Latin, tanpa bin/binti), nama ayah, nama dalam huruf Arab, dan pas foto 3x4. Bin/binti mengikuti jenis kelamin yang tercatat; bila belum tercatat, peserta memilih sendiri. Foto dipotong 3:4 langsung di form (JPEG, minimal 300×400 px). Peserta mencentang **Data sudah benar** sebelum kirim, dan masih bisa mengubah data selama belum disetujui.
4. **Periksa.** Status di dashboard: *Belum isi*, *Perlu dicek*, *Perlu perbaikan*, *Disetujui*.
   - **Setujui** mengunci data; form peserta jadi hanya-baca dan ijazah bisa diunduh (bila data guru lengkap).
   - **Minta perbaikan** membuka kunci, menutup unduhan peserta itu sampai disetujui lagi, dan menampilkan alasan di form peserta. Salin pesan lagi untuk memberi tahu peserta.
   - **×** membatalkan status lulus (tidak bisa untuk yang sudah disetujui; minta perbaikan dulu). Link lama tidak berlaku, foto dihapus, dan peserta itu tidak ditandai lulus otomatis lagi.
5. **Isi data guru** (sekali per batch, bisa kapan saja). Samai dan IWQ boleh beda guru.
   - Samai: nama Arab, nama Latin, tanggal, tanda tangan. IWQ: sama, ditambah foto 3x4 guru dan **syaikh** (guru dari mujiz, yaitu Syaikh Arif Abu Fath sesuai sanad di template). Foto dicetak tanpa nama di bawahnya; nama Latin guru dan nama syaikh hanya catatan admin.
   - Batch yang data IWQ-nya sudah diisi sebelum kolom syaikh ada akan kembali *Belum lengkap* sampai foto syaikh diisi. Selama itu Ijazah Qiroah IWQ batch tersebut belum bisa diunduh.
   - Di kedua ijazah, cap Ruang Al-Fatihah dan nama Arab guru tercetak bersama tanda tangan, dan nama hari pada tanggal (mis. يوم الثلاثاء) dihitung otomatis.
   - Tanda tangan boleh berupa foto tinta gelap di kertas putih polos; latar kertasnya dihapus otomatis. PNG transparan juga bisa.
   - Tanggal terisi sendiri dengan tanggal sesi terakhir batch itu (atau tanggal mulai batch bila belum ada sesi), dan bisa diubah.
   - **Pakai guru dari (batch lain)** menyalin nama, foto, syaikh, dan tanda tangan dari batch terakhir yang sudah diisi; tanggalnya mengikuti batch ini.
   - **Lihat contoh** membuka ijazah dengan data guru saat ini dan nama peserta contoh.
   - Sanad di template sudah tetap: di Samai guru mengambil langsung dari Syaikh Muhammad bin Adham, di IWQ lewat Syaikh Arif Abu Fath. Isi guru yang sesuai sanad itu.
6. **Unduh ijazah.** Begitu data peserta disetujui dan data guru lengkap:
   - Peserta mengunduh sendiri di link pribadinya (link yang sama dengan form data). **Salin pesan** di baris peserta berisi link itu.
   - **Broadcast link unduh ijazah (N)** (halaman CRM) membuat draf broadcast untuk semua peserta batch itu yang ijazahnya sudah bisa diunduh dan belum dikirimi link unduh, masing-masing dengan link pribadinya. Cek drafnya, lalu Kirim. Peserta yang dulu sudah dikirimi link isi data tetap masuk, karena yang dihitung hanya broadcast link unduh.
   - Di menu Broadcast, pilih **Peserta program → Lulus, ijazah sudah jadi: kirim link unduh** untuk membuatnya manual. Format pesannya terisi otomatis dan boleh diubah selama `{link_ijazah}` tetap ada.
   - Admin mengunduh per peserta (**Samai**, **Qiroah IWQ**) atau **Unduh semua ijazah** (ZIP satu batch, dua folder). Bila batch berisi ikhwan dan akhwat, ada juga **Unduh ijazah akhwat** dan **Unduh ijazah ikhwan** yang hanya memuat kelompok itu, menurut bin/binti di data ijazah.
   - PDF dibuat saat diunduh. Bila data guru atau peserta diubah, unduhan berikutnya ikut berubah; file yang sudah terlanjur diunduh tidak.
7. **Cari peserta.** Kotak pencarian di tabel Peserta & kehadiran dan di bagian Ijazah menyaring berdasarkan nama, nomor WhatsApp (boleh tanpa 0/62, spasi, atau tanda hubung), atau nomor pesanan.
8. **Ekspor data mentah** (halaman CRM saja). **ZIP data & foto** berisi `data.csv` (nama ijazah, nama lengkap, bin/binti, nama ayah, nama Arab, ikhwan/akhwat, batch, no. pesanan, file foto) dan folder `foto/` dengan nama file yang sama seperti di CSV. Hanya data yang disetujui, kecuali memakai **ZIP data + belum dicek**. Nomor WhatsApp tidak ikut diekspor. CSV memakai UTF-8 BOM agar huruf Arab terbaca di Excel.

## Catatan teknis

- Migrasi `0189_create_program_ijazah_table.sql`, `0190_add_sumber_to_program_ijazah.sql`, `0191_create_program_ijazah_kecuali_table.sql`, `0195_create_program_ijazah_guru_table.sql`, dan `0199_add_syaikh_to_program_ijazah_guru.sql` jalan otomatis saat aplikasi start.
- Link di broadcast memakai `APP_URL` (mis. `https://dashboard.ruangsanad.com`). Bila `APP_URL` kosong atau broadcast WhatsApp belum diatur, draf tidak dibuat dan link tetap bisa dikirim lewat Salin pesan.
- Aturan lulus otomatis berlaku untuk semua program pendek (jenis program).
- Template dan font ijazah ada di `app/ijazahpdf/aset/` (ikut tertanam di binary) dan posisi isian di `app/ijazahpdf/ijazahpdf.go`. Mengganti desain: timpa `samai.pdf` atau `iwq.pdf` dengan ekspor PDF A4 dari Canva **tanpa** isian contoh (di `iwq.pdf` juga tanpa teks "تحريرا في"; baris itu ditulis aplikasi), jalankan `IJAZAH_CONTOH=/folder/tujuan go test ./app/ijazahpdf` untuk melihat hasilnya, geser posisi bila perlu, lalu build ulang.
- Template dipakai untuk semua program pendek, padahal teksnya khusus Surat Al-Fatihah. Untuk program lain, jangan isi data gurunya sampai ada template sendiri.
- Foto peserta, foto guru dan syaikh, dan tanda tangan guru disimpan privat di folder `ijazah-foto/` di samping file database (mis. `data/ijazah-foto/`), tidak bisa dibuka tanpa login atau token peserta. Folder `data/` sudah termasuk `ReadWritePaths` service.
- Link hanya berlaku selama pesanan peserta aktif. Pengiriman form dibatasi 20 kali, dan unduhan ijazah 60 kali, per 10 menit per IP.
