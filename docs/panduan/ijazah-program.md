# Panduan: Data Ijazah Peserta Program (mis. SBF)

Fitur ini ada di halaman **CRM → Program → (program pendek) → tab batch**, bagian **Ijazah** di bawah tabel Peserta & kehadiran.

## Alur

1. **Tandai lulus.** Admin/CS menekan **Tandai lulus**, mencentang peserta yang lulus, lalu **Tandai N lulus**. Tiap peserta yang lulus mendapat link pribadi `/ijazah/<token>`.
2. **Kirim link ke peserta.** Tombol **Salin link** atau **Salin pesan** (pesan WhatsApp siap tempel). Dashboard tidak mengirim pesan sendiri; kirim dari WhatsApp seperti biasa.
3. **Peserta mengisi** nama lengkap (huruf Latin, tanpa bin/binti), nama ayah, nama dalam huruf Arab, dan pas foto 3x4. Bin/binti mengikuti jenis kelamin yang tercatat; bila belum tercatat, peserta memilih sendiri. Foto dipotong 3:4 langsung di form (JPEG, minimal 300×400 px). Peserta mencentang **Data sudah benar** sebelum kirim, dan masih bisa mengubah data selama belum disetujui.
4. **Periksa.** Status di dashboard: *Belum isi*, *Perlu dicek*, *Perlu perbaikan*, *Disetujui*.
   - **Setujui** mengunci data; form peserta jadi hanya-baca.
   - **Minta perbaikan** membuka kunci dan menampilkan alasan di form peserta. Salin pesan lagi untuk memberi tahu peserta.
   - **×** membatalkan status lulus (tidak bisa untuk yang sudah disetujui; minta perbaikan dulu). Link lama tidak berlaku dan foto dihapus.
5. **Ekspor untuk desainer.** **Unduh ZIP** berisi `data.csv` (nama ijazah, nama lengkap, bin/binti, nama ayah, nama Arab, ikhwan/akhwat, batch, no. pesanan, file foto) dan folder `foto/` dengan nama file yang sama seperti di CSV. Hanya data yang disetujui, kecuali memakai **ZIP + belum dicek**. Nomor WhatsApp tidak ikut diekspor. CSV memakai UTF-8 BOM agar huruf Arab terbaca di Excel.

## Catatan teknis

- Migrasi `0189_create_program_ijazah_table.sql` jalan otomatis saat aplikasi start.
- Foto disimpan privat di folder `ijazah-foto/` di samping file database (mis. `data/ijazah-foto/`), tidak bisa dibuka tanpa login atau token peserta. Folder `data/` sudah termasuk `ReadWritePaths` service.
- Link hanya berlaku selama pesanan peserta aktif. Pengiriman form dibatasi 20 kali per 10 menit per IP.
