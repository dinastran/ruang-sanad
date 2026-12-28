# Kelas Level Campur (Reguler Level I & II)

## Intent
Mahasantri baru harus bisa langsung masuk kelas yang sudah berjalan (target H+7)
tanpa menunggu kuota kelas baru. Syaratnya cukup jadwal dan gender sama; level
I dan II boleh dicampur dalam satu kelas. Ikhwan dan akhwat tetap terpisah.

Sudah ada (commit 7b8d0b3): slot `kelas_berjalan` di Jadwal Penawaran, maks 10
santri/kelas, dan saran kelas di kartu onboarding. Yang belum: data dan engine
masih mengunci satu level per kelas.

## Masalah saat ini
1. `KelasEngineService.PindahkanSantri` menimpa `santri.level` dengan `kelas.level`.
2. `ProcessSantriDenganGuru` memakai kunci kelas yang memuat level, sehingga edit
   profil santri berlevel beda bisa memindahkannya otomatis keluar kelas.
3. `GantiLevelSantri` memindah santri ke kelas lain saat levelnya naik.
4. Level kelas tunggal tampil di nama, jadi kelas campuran tidak terlihat.

## Keputusan pengguna
- Tiap santri tetap memegang levelnya; guru mengajar sesuai level masing-masing.
- Cakupan: kelas Reguler level dasar I/II saja. Level lain dan private tetap satu level.
- Label level kelas dihitung otomatis dari isi kelas; nama resmi kelas tidak diubah.
- Tiga pintu masuk: tombol di kartu onboarding, pindah kelas di data santri,
  tambah santri dari halaman kelas.
- (2026-12-28) Batas 10 santri hanya untuk jalur otomatis: penawaran jadwal CS AI
  dan saran kelas di kartu onboarding. Kelas yang dipilih sendiri oleh Admin Kelas
  (Pindahkan, Tambah Santri) dan tahap onboarding sesudahnya ikut `kelas.kapasitas`,
  dengan peringatan di layar saat melewati 10. Penempatan otomatis dari data santri
  (level + jadwal) tetap mengisi sampai `kelas.kapasitas`.

## Approaches
- **A (dipilih): level santri dilepas dari level kelas lewat aturan.** `kelas.level`
  jadi level dasar. Tanpa migrasi; kunci/nama kelas lama aman.
- B: kelas menyimpan banyak level + kunci Reguler I/II tanpa level. Butuh migrasi,
  rebuild nama/kunci, menyentuh class planning. Ditolak: risiko tinggi, hasil sama.

## Desain
1. `bisaLevelCampur(kelas, levelSantri)`: kelas aktif, tipe Reguler, `kelas.level`
   ∈ {I, II}, level santri ∈ {I, II}. Gender harus sama (dicek terpisah).
2. `PindahkanSantri`: bila kelas tujuan memenuhi aturan, level santri dipertahankan;
   jadwal/frekuensi/angkatan/kode tetap ikut kelas. Kapasitas dan blokir pertemuan
   berlangsung tetap berlaku.
3. `ProcessSantriDenganGuru`: santri yang ada di kelas aktif yang memenuhi aturan
   dan jadwal/gender/frekuensi/tipe cocok tidak dipindah otomatis meski level beda.
4. `GantiLevelSantri` ke level I/II di kelas yang memenuhi aturan: cukup ubah
   level santri, tidak pindah kelas.
5. Materi individual otomatis aktif ketika kelas berisi >1 level (keputusan builder:
   tanpa itu progres per level tidak terbedakan). Tidak dimatikan otomatis.
6. Label: `Level I & II · 6 L-I · 3 L-II` (atau satu level bila seragam) di daftar
   kelas, detail kelas, jadwal guru, saran onboarding.
7. Pintu masuk:
   - Kartu onboarding: tombol "Masukkan ke kelas ini" pada saran kelas.
   - Pindah kelas santri: opsi tujuan mencakup kelas level campur dengan jadwal & gender sama.
   - Detail kelas: "Tambah santri" dari santri aktif tanpa kelas, gender sama.
8. `GantiLevelKelas` pada kelas campur: ubah level dasar; hanya santri yang levelnya
   sama dengan level dasar lama ikut berubah (keputusan builder).

## Non-goals
- Level III ke atas, kelas private, campur gender.
- Mengubah kunci/nama kelas lama, migrasi skema.

## Tes
Unit test service untuk poin 2, 3, 4, 5, 8; jalankan `go test ./...`.
