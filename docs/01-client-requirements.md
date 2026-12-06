# 01 — Kebutuhan client

## Dokumen sumber (disimpan di luar repo)

| File | Isi |
|---|---|
| `Draft Dashboard timbangan.docx` | Draf awal kebutuhan dashboard |
| `TEMPLATE TIMBANGAN RDF BANTARGEBANG.xlsx` | Template input dan rekap existing: sheet `Penerimaan`, `Hasil Produksi & Pengiriman`, dan tiga sheet summary (produksi harian, penerimaan fresh waste, pengiriman harian) |
| `Hak akses kewenangan Sistem timbangan RDF Plant Bantargebang.docx` | Peran, kewenangan, dan diagram alur edit/persetujuan |
| `KEMENTERIAN LINGKUNGAN HIDUP - DMS TPS BANTAR GEBANG.pptx` | Proposal dashboard (31 slide): mockup Beranda dan Monitoring, alur input, kewenangan, BoQ, lokasi videotron |
| `Profile RDF Plant Bantargebang 2026 for dashboard produksi.pptx` | Profil fasilitas, alur pengolahan MSW dan LFW |

File ini milik client dan besar; jangan masukkan ke repo.

## Jawaban client (rapat awal)

1. Flow: pengelolaan → penimbangan → pengeluaran.
2. Pengelolaan sampah lama dan sampah baru.
3. Ada monitoring/dashboard, bisa tampil di 2 hanggar/videotron.
4. Ingin tahu sudah produksi/menerima sampah berapa.
5. Sekarang: dari timbangan → scan kartu RFID (asal) → data diketik manual di spreadsheet. Ingin diimplementasikan ke dashboard.
6. Ingin input via dashboard, data masuk ke kategori yang sesuai.
7. Fresh waste dan MSW bisa berbeda.
8. Server lokal di plant.
9. Peran: Plant Manager, Kepala Pelaksana, Admin Timbangan, Pelihat.
10. Upload Excel existing ke dashboard supaya masa transisi terlihat.
11. Master data seperti kecamatan, wilayah bisa ditambah (ada tampilannya).
12. BoQ sudah ada (hanya daftar kebutuhan instalasi; tidak dibutuhkan untuk pengembangan dashboard).

## Klarifikasi yang sudah dijawab

| Topik | Keputusan |
|---|---|
| Master data "boleh ketik bebas" | Maksudnya **admin boleh menambah master lewat UI**. Operator tetap memilih dari dropdown (slide 28: tanda baca/format tidak boleh diketik bebas) |
| Shift 3 | Dicatat di **hari yang sama**: satu hari kalender 24 jam, Shift 3 = 00:00–08:00 |
| Peran | Mengikuti dokumen hak akses; pemetaan di `02-roles-permissions.md` |
| Rumus efisiensi | Client belum punya rumus pasti → pakai **rekomendasi**: RDF diproduksi ÷ sampah diterima × 100% |
| Stok per lokasi | **Diinput manual** seperti contoh Excel (lihat `03-data-model.md`) |
| Kolom `Keterangan` | Teks bebas, maks. 255 karakter. `Kategori` yang berupa dropdown |
| Integrasi eksternal | Tidak ada untuk saat ini; input manual lewat UI |
| Kolom verifikasi (`BENAR` / `BEDA`) | Disediakan kolom **status verifikasi**, diisi manual; pembandingan otomatis tidak dikerjakan sekarang |
| `No Struk`, `Nama Ekspenditur` | Kolom teks biasa di form pengiriman; tidak ada impor file mentah timbangan |
| BoQ | Hanya daftar; tidak dibutuhkan untuk pengembangan |

## Contoh sumber data yang dipakai client saat ini

Kolom `BENAR` / `BEDA BUANGATT` di bawah adalah pengecekan manual yang dasar kolom **status verifikasi** di sistem ini; kolom `No Struk` dan `Nama Ekspenditur` di gambar kedua adalah dasar dua kolom teks di form pengiriman.

![Contoh sumber data penerimaan](reference/images/sumber-data-penerimaan-contoh.png)

![Contoh sumber data pengiriman](reference/images/sumber-data-pengiriman-contoh.png)

## Kebutuhan dari proposal (deck Kementerian)

- Dua halaman dashboard: **Beranda** dan **Monitoring** (detail di `05-dashboard-spec.md`).
- Penyaring: periode/tanggal, shift, jenis sampah, kecamatan asal, offtaker, line produksi.
- Tampilan harian, mingguan, bulanan, tahunan; semua kartu, grafik, dan tabel terhubung ke filter yang sama.
- Data penerimaan memakai **netto**; pengiriman memakai netto RDF yang keluar.
- Pembaruan otomatis (di mockup: tiap 10 menit).
- Laporan hasil produksi dan penerimaan **dipisah per kategori produk** (slide 29).
- Penempatan videotron: hanggar sampah lama dan hanggar sampah baru.
- Tanda baca tidak boleh diketik operator di kolom kecamatan/wilayah; input harus terkontrol, terbatas pilihan, dan tervalidasi (slide 28).

## Di luar cakupan

Integrasi alat timbang/RFID, pembandingan otomatis kolom verifikasi, notifikasi email/WhatsApp, hosting dan perangkat keras (server, jaringan, videotron), pelatihan pengguna, migrasi data selain impor Excel format template.
