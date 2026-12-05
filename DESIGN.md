# DESIGN.md: Dashboard Ruang Sanad

Sumber kebenaran visual: design system Ruang Sanad (artifact Claude Design, "Ruang Sanad Design System"). File ini mencatat cara design system itu diterapkan di dashboard. Implementasinya ada di `frontend/src/app.css`.

## Arah

Dashboard operasional lembaga tahsin. Nuansanya tenang, rapi, dan hangat, seperti kertas krem dengan tinta teal tua dan aksen emas kaligrafi. Kesan premium dibangun dari tipografi, ornamen, dan ritme, bukan dari efek.

Dial: ENERGY 1 / RHYTHM 2 / MOTION 2.

Aturan yang dipatuhi dari design system:
- Tanpa gradient, tekstur, atau pola latar.
- Blur hanya untuk chrome tetap: topbar desktop dan header mobile (krem 85% + blur).
- Gerak lembut `cubic-bezier(.22,.61,.36,1)`, berupa fade dan angkat pendek, tanpa bounce.

## Warna

Nama skala Tailwind lama dipertahankan agar 101 halaman ikut berganti tanpa mengubah class:

| Skala | Isi | Catatan |
|---|---|---|
| `neutral-*` | krem `#fcf6ea` → teal tinta `#0f3537` → teal tua gelap | Lightness tiap langkah disamakan dengan skala slate lama, jadi pasangan kontras yang sudah ada tetap berlaku |
| `brand-*` | teal; `brand-700` = `#16484a` (tombol utama) | |
| `gold-*`, `secondary-*`, `primary-*` | emas; `gold-500` = `#b79947` (warna logo) | `gold-700` untuk teks emas kecil (5.4:1 di krem) |
| `white` | `#fefbf7` (krem-50) | Permukaan kartu |
| merah, hijau, amber, biru, dan seterusnya | lightness Tailwind dipertahankan, chroma diredam, hue dihangatkan | Status tetap bisa dibedakan, tetapi tidak mencolok |

Mode gelap memakai permukaan teal tua (`neutral-950` `#061d1f`, kartu `neutral-900`). Di bawah `.dark`, `neutral-400` dan `neutral-500` dinaikkan supaya teks pendukung tetap ≥ 4.5:1.

## Tipografi

- Playfair Display: `h1`, `h2` (kecuali label berhuruf kapital), dan angka sorotan (`font-display`). Selalu `lining-nums`, karena angka oldstyle bawaan membuat "0" terbaca seperti "o".
- Inter: UI dan isi. Dipakai karena ditetapkan design system.
- Pola judul: frasa kunci terakhir ditulis miring emas, misalnya "Kondisi *lembaga*".
- Label kategori (eyebrow): 11px, 600, huruf kapital, tracking 0.16em, `gold-700` / gelap `gold-300`.

## Motif dan komponen

- Ornamen: utilitas `.ornament`, garis emas, belah ketupat, garis emas. Dipakai di bawah judul halaman dan di bawah merek sidebar.
- Navigasi aktif: isian `gold-100` + border emas, ikon `gold-700`. Penanda ini tetap terlihat saat sidebar diciutkan.
- Kartu: radius 16px, border hairline, `shadow-soft` (bernada teal) hanya di mode terang.
- Tombol utama: pill `brand-700` + `shadow-button`. Di mode gelap: pill `gold-500` dengan teks teal tua.
- Input: radius 8px, fokus berupa border emas + ring emas 30%.
- Fokus keyboard global: outline emas `gold-600`.

## Gerak

Satu momen per halaman: blok konten naik berurutan (`rise`, 520ms, jeda 70ms) saat halaman dibuka. `animation-fill-mode: backwards` dipakai supaya tidak ada `transform` yang tertinggal pada elemen. `prefers-reduced-motion` mematikan semua gerak.

## Catatan terbuka

- Logo hanya tersedia versi untuk latar terang, jadi di mode gelap logo diletakkan di petak krem.
- Angka dan rupiah memakai Inter `tabular-nums lining-nums`, bukan monospace. `font-mono` hanya untuk kode, slug, ID, nama field, dan nama event.
- Garis kiri berwarna sudah diganti kotak bertepi penuh. Fokus, tombol utama, dan bobot judul di semua halaman sudah diseragamkan.
- Belum dipoles satu per satu: tata letak internal halaman CRM, Onboarding, dan Master Data. Halaman itu ikut lewat token dan pola bersama, tetapi susunan dan copy-nya belum ditinjau.
- Eyebrow lama di beberapa halaman (misalnya "Keuangan", "CRM Leads") masih ada; warnanya sudah emas sesuai DS.
