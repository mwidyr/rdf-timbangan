# 06 — Impor Excel (masa transisi)

Tujuan: memasukkan data Excel existing ke sistem supaya masa transisi terlihat di dashboard (jawaban client no. 10).

## Tampilan template existing

![Template existing: penerimaan](reference/images/template-existing-penerimaan.png)

![Template existing: hasil produksi dan pengiriman](reference/images/template-existing-hasil-produksi-pengiriman.png)

Contoh data yang tidak seragam di lapangan (nomor pintu/plat dengan titik dan huruf berbeda), alasan slide 28 meminta input terkontrol dan pembersihan saat impor:

![Contoh data tidak konsisten](reference/images/contoh-data-tidak-konsisten.png)

## Format yang didukung

Hanya **template client**: `TEMPLATE TIMBANGAN RDF BANTARGEBANG.xlsx`. Tidak ada impor file mentah dari alat timbang.

| Sheet | Dipetakan ke | Baris header | Baris data mulai |
|---|---|---|---|
| `Penerimaan` | `receipts` | baris 11 (nama kolom: `Bulan`, `Tanggal`, `Shift`, `Jenis_Produk`, `Jenis Kendaraan`, `Plat Kendaraan`, `No. Pintu`, `Wilayah Kota`, `Kecamatan`, `Masuk`, `Keluar`, `Durasi`, `Berat Masuk`, `Berat Keluar`, `Netto`, `Keterangan`, `Lokasi Tujuan`, `Nama Petugas IN`, `Nama Petugas OUT`) | 12 |
| `Hasil Produksi & Pengiriman` | `outputs` | baris 11 (`Bulan`, `Tanggal`, `Shift`, `Jenis_Produk`, `Plat Kendaraan`, `Pengemudi`, `Lokasi Tujuan`, `Masuk`, `Keluar`, `Durasi`, `Berat Masuk`, `Berat Keluar`, `Netto`, `Line`, `Nama Petugas IN`, `Nama Petugas OUT`) | 12 |

Sheet summary (`summary produksi (daily)`, `summary penerimaan fresh waste`, `summary delivery (daily)`) **diabaikan**: itu hasil rumus, dashboard menghitungnya sendiri.

Catatan teknis dari template:

- Header ada di baris 11 (dua baris judul di atasnya: baris 9 dan 10 memuat judul bertingkat seperti `UNLOADING` → `IN/OUT/DURATION` dan `WEIGHT` → `GROSS/TARE/NETT`). Baca dengan **nama kolom pada baris 11**, bukan huruf kolom.
- Rentang data di sheet bisa sampai puluhan ribu baris kosong (24.463 / 31.509). Abaikan baris tanpa tanggal dan berat; jangan mengandalkan `<dimension>` file.
- Kolom `Bulan`, `Durasi`, dan `Netto` adalah rumus di Excel; sistem **menghitung ulang** sendiri dan membandingkan dengan nilai file (selisih dilaporkan sebagai peringatan).
- Tanggal/jam bisa berupa angka serial Excel atau teks; normalisasi ke tanggal kalender dan `timestamptz` Asia/Jakarta.

## Perilaku yang diimplementasikan (M3)

Diuji terhadap file template asli client (yang diisi), bukan hanya file buatan.

- **Pembacaan:** header dicari berdasarkan nama di 40 baris pertama (baris 11 di template), kolom dikenali dari nama, bukan huruf. Nilai dibaca mentah: tanggal dan jam sebagai angka serial Excel atau teks (`12/11/2026`, `2026-11-12`, `12-Nov-2026`, `14:20`, `14.20`), berat sebagai bilangan bulat kg (`12.480` dianggap pemisah ribuan). Baris tanpa tanggal, plat, jam, dan berat dilewati, termasuk baris yang hanya berisi rumus (`Bulan`, `Durasi`).
- **Jam keluar** tidak punya tanggal sendiri di template: bila lebih awal dari jam masuk, dianggap hari berikutnya (truk yang keluar lewat tengah malam, mis. 23:50 → 00:20). Bila hasilnya lebih dari 6 jam (mis. masuk 09:00, keluar 07:00 = 22 jam) baris ditolak dengan alasan "Jam keluar lebih awal dari jam masuk dan bukan lewat tengah malam". Tanggal transaksi = kolom `Tanggal`.
- **Asal BLACKLIST** tidak pernah diimpor: barisnya bermasalah ("Asal BLACKLIST tidak diimpor"), pratinjau menampilkan peringatan jumlah barisnya, dan BLACKLIST tidak muncul sebagai pilihan padanan nilai tidak dikenal.
- **Impor ulang dengan nama atau isi file yang sama:** pratinjau menampilkan impor-impor sebelumnya (waktu, jumlah baris yang masuk) dan tombol Impor meminta konfirmasi sebelum lanjut. Data tetap tidak ganda karena baris yang sudah ada dilewati.
- **Tidak ada baris yang bisa diimpor:** tombol Impor nonaktif dan alasan penolakan baris ditampilkan di bawahnya.
- **Pencocokan master** memakai kunci huruf-dan-angka saja, tanpa spasi, tanda baca, dan huruf besar/kecil: `TAMANSARI` = `TAMAN SARI`, `KRAMAT JATI` = `KRAMATJATI`, `TPS 3R  Cakung` = `TPS 3R Cakung`. Nilai yang tetap tidak cocok menjadi masalah baris dan masuk daftar "nilai tidak dikenal" untuk dipetakan admin ke master (atau dikosongkan bila kolomnya opsional). Master yang nonaktif ditolak. `-` dan sel kosong pada kolom opsional berarti kosong.
- **Netto, Shift, Durasi, Bulan di file diabaikan**; server menghitung ulang. Netto atau shift di file yang berbeda dari hasil hitung hanya memunculkan peringatan.
- **Duplikat** = jam masuk, plat, berat masuk, dan berat keluar yang sama dengan transaksi yang sudah ada di database atau baris sebelumnya di file. Dilewati, tidak pernah ditulis dua kali. Mengimpor ulang file yang sama menghasilkan 0 baris dan ditolak dengan pesan jelas; sistem juga menyebut impor sebelumnya.
- **Batas:** `.xlsx` saja, maks. 20 MB dan 20.000 baris data per impor. nginx mengizinkan upload sampai 25 MB (template kosong saja sudah 3,5 MB).
- **Hanya Plant Manager dan Kepala Pelaksana** yang boleh mengimpor; impor tidak dibatasi tanggal (data historis).

### Endpoint

| Endpoint | Fungsi |
|---|---|
| `POST /api/imports/` (multipart `kind`, `file`) | Membaca file, menyimpan pratinjau, mengembalikan ringkasan, nilai tidak dikenal, masalah, contoh baris. **Tidak menulis transaksi** |
| `POST /api/imports/{id}/evaluate` `{mapping}` | Memeriksa ulang dengan pemetaan nilai, tanpa menulis |
| `POST /api/imports/{id}/confirm` `{mapping}` | Menulis baris valid dalam satu transaksi + satu entri audit untuk batch |
| `POST /api/imports/{id}/problems` `{mapping}` | Laporan baris bermasalah dan peringatan (CSV, terbuka di Excel) |
| `POST /api/imports/{id}/cancel` | Membuang pratinjau |
| `GET /api/imports/` | Riwayat impor |

Pratinjau yang tidak dikonfirmasi dibersihkan otomatis setelah 24 jam. Setelah konfirmasi, baris mentah dibuang dan tiap transaksi menyimpan `import_batch_id`.

## Alur impor

1. Pilih jenis (penerimaan atau hasil produksi/pengiriman) dan unggah `.xlsx`.
2. **Pratinjau**: jumlah baris terbaca, baris valid, baris bermasalah, dan 20 baris contoh. Belum ada data yang disimpan.
3. Admin memperbaiki file atau memilih **pemetaan nilai** untuk nama yang tidak dikenal (mis. `TAMANSARI` → `TAMAN SARI`) atau menambah master baru.
4. **Konfirmasi**: baris valid disimpan dalam satu transaksi database, dicatat di audit log (satu entri impor + id batch), dan setiap baris menyimpan `import_batch_id`.
5. **Laporan baris gagal** dapat diunduh (nomor baris, kolom, alasan) untuk diperbaiki dan diunggah ulang.

## Aturan validasi dan pembersihan

- Nilai dropdown dibandingkan setelah normalisasi (huruf besar/kecil, spasi ganda, spasi ujung) dengan master aktif. Nilai tidak dikenal = baris bermasalah, bukan dibuat diam-diam.
- `Kecamatan` harus milik `Wilayah` pada baris yang sama.
- `Keluar ≥ Masuk`; berat tidak negatif; `Netto ≈ Berat Masuk − Berat Keluar` (toleransi 0 kg; selisih = peringatan).
- Nilai `BLACKLIST` pada `Kecamatan` diperlakukan sebagai baris bermasalah yang perlu keputusan client.
- Spasi berlebih, karakter tambahan, dan format tanggal/jam tidak sesuai dibersihkan atau ditolak sesuai aturan slide 28.
- Duplikat: baris dengan kombinasi tanggal, jam masuk, plat, dan berat yang sama dengan data yang sudah ada dilaporkan sebagai kemungkinan duplikat; default **dilewati**. Impor ulang file yang sama tidak boleh melipatgandakan data (simpan hash file dan `import_batch_id`).
- Batas ukuran file dan jumlah baris per impor ditetapkan agar server lokal tidak kehabisan memori; proses dalam potongan (chunk).

## Pengujian

Fixture uji dibuat dari template dengan data buatan (jangan memakai data client asli di repo). Cakup: file normal, nama master salah eja, kolom `Netto` tidak sesuai, baris kosong ribuan, tanggal berupa teks dan serial, duplikat, file salah format.
