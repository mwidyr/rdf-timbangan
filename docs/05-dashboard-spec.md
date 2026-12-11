# 05 — Spesifikasi dashboard

Sumber: deck proposal Kementerian (slide 12–24, 30), mockup `Beranda` dan `Monitoring`, dan rekap Excel existing. Angka di mockup adalah contoh.

Halaman lain di sidebar (Penerimaan Sampah, Produksi, Pengiriman, Timbangan, Stok, Laporan, Menunggu Persetujuan, Pengaturan) dijelaskan di `08-pages-and-navigation.md`.

Penelusuran tiap angka ke kolom input, termasuk rumus Excel yang digantikan: `11-end-to-end-flow.md` bagian 5.

Aturan umum untuk semua tampilan:

- Satuan **ton** (kg ÷ 1000, 2 desimal); ritase = jumlah transaksi.
- Penerimaan memakai **netto** transaksi timbang; pengiriman memakai netto RDF keluar.
- Total harian dihitung dari data tiap shift, **tanggal kalender**, zona Asia/Jakarta.
- Semua kartu, grafik, dan tabel membaca filter yang sama.
- Setiap perubahan data tercermin otomatis (polling berkala; default 10 menit untuk layar publik, lebih cepat untuk halaman operator bila diperlukan).
- Peran Pelihat melihat tampilan ini tanpa tombol transaksi, ekspor, atau pengaturan.

## Definisi angka yang dipakai sistem (M4)

Sampai client menjawab Q11-Q14, dashboard memakai definisi berikut. Semuanya dihitung di `GET /api/dashboard` sehingga kartu, tabel, dan grafik selalu sama.

| Angka | Definisi |
|---|---|
| Fresh Waste | Penerimaan berkategori "Fresh Waste" |
| Sampah Masuk | Penerimaan yang kategorinya bertanda "dihitung sebagai sampah masuk" di master (default: Fresh Waste dan TPS 3R) |
| RDF MSW / RDF LFW diproduksi | Hasil berkategori "RDF MSW" / "RDF LFW" yang **tidak** menuju offtaker |
| RDF Terkirim | Semua hasil yang tujuannya offtaker |
| Efisiensi | (RDF MSW + RDF LFW) / Sampah Masuk x 100; kosong ("-") bila tidak ada sampah masuk. Bisa lebih dari 100% bila RDF berasal dari stok hari sebelumnya |
| Hari operasi | Jumlah tanggal berbeda yang punya transaksi (y belum ada sampai Q13 dijawab) |
| Stok per lokasi | Saldo awal terbaru (tanggal ≤ hari yang dilihat) + semua penerimaan dan hasil bertujuan lokasi itu sejak tanggal saldo awal. Hanya lokasi bertanda penyimpanan. Tanpa saldo awal, dihitung dari transaksi pertama. **Tidak ada pengurang** (Q2); "Move Material" dihitung masuk di lokasi tujuan dan ditampilkan terpisah |
| Target periode | Target bulanan dibagi sebanding hari (10 dari 30 hari = sepertiga); target harian dikali jumlah hari; periode melewati bulan tanpa target = "belum diatur" (bukan jumlah sebagian). Efisiensi: nilai bulan terakhir, default 90% |
| Tren penerimaan | Satu garis per kategori sampah masuk (pemisahan MSW/LFW menunggu Q11) |

Filter: periode dan shift berlaku untuk semua blok. Jenis sampah, wilayah, dan asal hanya menyaring penerimaan; offtaker dan Line hanya menyaring produksi dan pengiriman. Tabel "Data Timbangan Terbaru" tidak dikirim untuk peran Pelihat.

## 1. Beranda — Ringkasan operasional hari ini

Mockup dari client (angka contoh):

![Mockup Beranda](reference/images/mockup-beranda.png)


Empat kartu hari berjalan:

| Kartu | Isi |
|---|---|
| Total Fresh Waste dari Wilayah | Tonase dan ritase penerimaan Fresh Waste hari ini |
| Total Hasil Produksi RDF MSW | Ton |
| Total Hasil Produksi RDF LFW | Ton |
| Total RDF Terkirim | Ton ke offtaker |

Tabel **Ringkasan per Shift** (Shift 1 08:00–16:00, Shift 2 16:00–24:00, Shift 3 00:00–08:00) dengan kolom: Fresh Waste (tonase, ritase), RDF MSW, RDF LFW, RDF Terkirim, dan baris **Total Hari Ini**.

Filter: tanggal dan shift ("Semua Shift").

## 2. Monitoring — Dashboard operasional

Mockup dari client (angka contoh):

![Mockup Monitoring](reference/images/mockup-monitoring.png)


Satu halaman, bagian dari atas ke bawah:

1. **KPI** (4 kartu): Sampah Masuk (ton), RDF Diproduksi (ton), RDF Terkirim (ton), Hari Operasi (x / y). Masing-masing menampilkan realisasi, target, dan persentase pencapaian.
2. **Tren Penerimaan Sampah**: grafik per tanggal, dipisah MSW dan LFW, dengan ringkasan total.
3. **Tren Produksi RDF**: grafik batang per tanggal, dengan jumlah produksi dan total periode.
4. **Tren Pengiriman RDF ke Offtaker**: per tanggal dan per offtaker, dengan total ritase, total terkirim, dan sisa stok.
5. **Efisiensi Produksi**: persentase = RDF diproduksi ÷ sampah diterima × 100, dibanding target (default 90%, diubah di pengaturan). Rumus ditampilkan di kartu. Ini rumus rekomendasi sampai client memberi rumus resmi.
6. **Ritase Harian**: jumlah ritase hari berjalan dan pencapaian terhadap target ritase.
7. **Kinerja Shift Hari Ini**: tabel per shift: sampah masuk, RDF diproduksi, RDF terkirim, ritase, persentase kinerja, dan total.
8. **Data Timbangan Terbaru**: tab Penerimaan / Pengiriman / Semua; kolom: waktu, no. transaksi, jenis sampah, asal/kecamatan, no. polisi, berat masuk, berat keluar, netto, operator, shift. Tautan "Lihat Semua Data".
9. **Kendaraan Masuk Hari Ini**: jumlah dan pencapaian terhadap target kendaraan.
10. **Ringkasan Hasil Produksi Hari Ini**: RDF hari ini dan total output.

Tambahan dari rekap Excel yang perlu tampil (belum ada di mockup):

- **Penerimaan per wilayah dan kecamatan** (tonase, ritase, persentase tonase per wilayah) dari sheet `summary penerimaan fresh waste`.
- **Produksi per shift** termasuk residu, humus soil, dan dual proses dari `summary produksi (daily)`.
- **Stok per lokasi** (Gudang Baru, Gudang Lama, PLTSA, SDB LFW, Rorotan, Area Parkir Albert).
- **Pengiriman per offtaker dan produk** (LFW Coarse, Fine MSW, Product Metso, Fine Rorotan, RDF Fine, ...) dari `summary delivery (daily)`.

### Filter

Periode/tanggal (rentang), **tampilan harian, mingguan, bulanan, tahunan**, shift, jenis sampah, kecamatan/asal, offtaker, dan line produksi. Filter tidak berpindah antar halaman bila tidak diubah.

## 3. Halaman Laporan

Laporan penerimaan dan produksi **dipisah per kategori produk** (slide 29). Detail dan ekspor di `07-audit-and-export.md`.

## 4. Mode videotron

> Diperbarui 10 Des 2026: isi layar menjadi penerimaan Fresh Waste dan TPS 3R per wilayah hari ini (sama untuk ketiga layar); lihat `12-perubahan-masukan-client-des-2026.md` bagian 9. Catatan 3 Des di bawah tentang tiga angka produksi sudah tidak berlaku.
>
> Diperbarui 3 Des 2026: layar menjadi 384×192 px, tiga layar (`lama`, `baru`, `kontrol`), hanya tiga angka produksi hari ini, tautan bertoken. Rincian terbaru ada di `12-perubahan-masukan-client-des-2026.md` bagian 8; teks di bawah ini adalah rencana awal.

Dua layar: **hanggar sampah lama (LFW)** dan **hanggar sampah baru (MSW)**.

- URL khusus tanpa login, read-only: mis. `/tv/lama` dan `/tv/baru` (tautan tertutup yang tidak dapat dipakai untuk menulis data).
- Layar penuh, huruf besar, kontras tinggi, tanpa menu navigasi.
- Refresh otomatis sesuai `TV_REFRESH_SECONDS` (default 600 detik); tampilkan "terakhir diperbarui".
- Isi tiap layar mengikuti jalurnya (LFW: Line A/B; MSW: bunker, sun dry bay, RDF), memakai kartu dan grafik dari Beranda/Monitoring.
- Bila API tidak terjangkau, layar menampilkan data terakhir dengan penanda "tidak terhubung", bukan layar kosong.

## 5. Visual

Mockup: sidebar biru tua dengan menu Beranda, Monitoring, Penerimaan Sampah, Produksi, Pengiriman, Timbangan, Laporan, Pengaturan; warna hijau (penerimaan), biru (RDF MSW), ungu (RDF LFW), oranye (terkirim). Panel filter di sidebar kiri.
