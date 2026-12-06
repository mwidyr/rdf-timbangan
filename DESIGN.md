# DESIGN.md

Arah visual frontend RDF Plant Bantargebang. Sumber: mockup client di `docs/reference/images/` (Beranda dan Monitoring), disederhanakan setelah audit antislop 001 (`anti-slop/audit-001-2026-11-22.md`).

Dial: ENERGY 2 / RHYTHM 1 / MOTION 1.
Dasbor operasional yang dibaca berulang oleh petugas dan manajer plant. Susunan yang seragam sengaja dipilih supaya angka mudah dibandingkan antarhari. Gerak hanya untuk umpan balik (hover, menu geser, kerangka memuat), tidak ada animasi dekoratif, dan semuanya berhenti saat `prefers-reduced-motion`.

## Palet
- **Navy** `#071e3d` / `#123a63`: struktur (sidebar, header Monitoring) dan kategori produksi. Alasan: warna identitas di mockup client.
- **Hijau** `#1b7a34`: merek dan sampah masuk. Alasan: logo client berdaun hijau, dan fresh waste adalah sumber datanya.
- **Oranye** `#c2410c`: satu-satunya aksen, dipakai untuk pengiriman dan untuk "di bawah target". Alasan: perhatian petugas perlu tertuju ke selisih.
- Netral: abu-abu biru untuk garis dan teks sekunder. `--muted` `#566175` (5,77:1 di latar halaman).
- Kategori dibedakan oleh **ikon dan label**, bukan oleh warna tambahan. Keputusan pemilik repo pada audit N-12 (menyederhanakan dari enam warna).

## Tipografi
Font sistem (`system-ui`). Alasan: dipasang di PC kantor plant dan videotron lewat LAN tanpa akses internet, jadi tidak memuat font eksternal. Angka memakai `tabular-nums` supaya kolom sejajar. Huruf kapital semua hanya dipakai di label teknis yang sangat pendek, judul dibiarkan sentence case.

## Logo dan ikon
- Logo daun adalah gambar buatan (bukan file asli client). Keputusan pemilik repo pada audit N-03: dipakai sementara. Ganti dengan file logo asli bila client mengirimkannya (satu tempat: ikon `leaf` di `components/Icon.jsx`, dipakai Layout dan Login).
- Ikon: SVG inline, goresan 2px, dipilih dari objek nyata plant (truk, timbangan, pabrik, stok, shift pagi/sore/malam). Tidak ada paket ikon, supaya jalan offline.

## Komponen
- Kartu: bergaris, tanpa bayangan, radius 8px. Bayangan hanya untuk elemen yang benar-benar terangkat.
- Kartu Fresh Waste lebih lebar karena memuat dua angka (tonase dan ritase); tiga kartu lain satu angka.
- Pencapaian target dikatakan dengan kata ("Target tercapai", "Di bawah target"), tidak hanya warna.
- Filter berada di sidebar pada layar lebar, dan di dalam halaman pada layar sempit.

## Interaksi dan aksesibilitas
- Semua kontrol: `cursor: pointer`, cincin fokus 3px (`:focus-visible`), state hover/active/disabled, target sentuh minimal 44px.
- Menu mobile berupa sheet: tombol dengan `aria-expanded`, tutup dengan Escape, klik di luar, fokus kembali ke tombol.
- Memuat, kosong, dan galat punya tampilan sendiri (`components/States.jsx`); galat menyediakan tombol "Coba lagi".

## Data contoh
Data demo dibuat `scripts/seed_demo.py` dan hanya untuk lingkungan lokal: skrip menolak API selain localhost kecuali `--allow-remote`.
