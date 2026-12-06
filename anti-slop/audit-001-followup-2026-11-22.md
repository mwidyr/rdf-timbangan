# Laporan perbaikan audit 001, 2026-11-22

Keputusan pemilik repo: N-11 dan N-12 disederhanakan; N-03 logo daun buatan dipakai (override tercatat di `DESIGN.md`); sisanya diperbaiki.

| No | Status | Bukti |
|---|---|---|
| N-01 | Selesai | `--muted` `#566175` di `#f3f6fb` = 5,77:1 |
| N-02 | Selesai | isi bar `#1b7a34` di trek `#cfd6e4` = 3,71:1 (butuh 3:1 untuk objek grafis) |
| N-03 | Override pemilik | logo daun tetap; tercatat di `DESIGN.md`, satu tempat untuk diganti |
| N-04 | Selesai | `:focus-visible` 3px; diuji di browser: cincin terlihat saat Tab |
| N-05 | Selesai | `cursor: pointer` di lapisan dasar; diuji di browser pada `.nav-link` |
| N-06 | Selesai | uji browser mobile: `aria-expanded`, Escape menutup dan fokus kembali, klik scrim menutup, filter tetap di halaman |
| N-07 | Selesai | `components/States.jsx`: skeleton, empty state dengan langkah, galat dengan tombol "Coba lagi" |
| N-08 | Selesai | glyph teks diganti ikon SVG matahari, matahari terbenam, bulan |
| N-09 | Selesai | huruf kapital semua dikurangi ke label tabel total dan satu baris footer |
| N-10 | Selesai | goresan 2px, alasan pemilihan ikon tertulis di `Icon.jsx` dan `DESIGN.md` |
| N-11 | Selesai | kartu Fresh Waste lebih lebar (1,7fr) di layar 1200px ke atas |
| N-12 | Selesai | palet: navy, hijau, satu aksen oranye; kategori dibedakan ikon dan label |
| N-13 | Selesai | gauge dan cincin berwarna hijau hanya saat target tercapai, oranye di bawah target, plus teks status |
| N-14 | Selesai | kartu bergaris tanpa bayangan, radius 8px |
| N-15 | Sebagian | skrip seed menolak API non-localhost tanpa `--allow-remote`. Banner "Data contoh" di UI belum dibuat |
| N-16 | Dicatat | pilihan sadar RHYTHM 1, tertulis di `DESIGN.md` |
| N-17 | Selesai | lencana `#b45309` dengan teks putih = 5,02:1 |
| N-18 | Selesai | tombol mata dan hamburger 44x44px (diuji di browser) |
| N-19 | Selesai | `DESIGN.md` di root repo |

## Verifikasi (R-35)
- `npm test`: 141 dari 141 lulus. `npm run build`: berhasil.
- Dijalankan di Chrome terhadap stack Docker: 29 pemeriksaan klik lolos dan konsol bersih (tanpa galat). Mencakup tombol mata, login, filter di sidebar, 11 halaman (Penerimaan sampai Profil), preset "Bulan ini", dan menu mobile.
- Overflow horizontal di 390px: tidak ada, di Beranda dan Monitoring.
- Galat konsol 404 `favicon.ico` ditemukan dan diperbaiki dengan favicon inline.

## Belum diperiksa
- Kontras teks di setiap halaman lain (Penerimaan, Laporan, Audit Log) belum diukur satu per satu; hanya token warna dasar yang diukur.
- Tema gelap tidak ada, jadi tidak relevan (R-34).
- Pembaca layar belum diuji; nama aksesibel diperiksa lewat kode.
