# 08 — Halaman dan navigasi

Semua tab di sidebar harus **bisa dipilih dan berfungsi**; tidak ada menu kosong atau "segera hadir". Menu mengikuti mockup deck (Beranda, Monitoring, Penerimaan Sampah, Produksi, Pengiriman, Timbangan, Laporan, Pengaturan) ditambah halaman yang dibutuhkan kebutuhan client (stok, persetujuan, audit log, master, impor, pengguna).

Menu yang tidak diizinkan untuk suatu peran **tidak ditampilkan**, dan endpoint-nya tetap menolak (403) bila diakses langsung.

## Peta menu

| Tab | Route | Plant Manager | Kepala Pelaksana | Admin Timbangan | Pelihat |
|---|---|---|---|---|---|
| Beranda | `/` | ✔ | ✔ | ✔ | ✔ |
| Monitoring | `/monitoring` | ✔ | ✔ | ✔ | ✔ |
| Penerimaan Sampah | `/penerimaan` | ✔ | ✔ | ✔ | — |
| Produksi | `/produksi` | ✔ | ✔ | ✔ | — |
| Pengiriman | `/pengiriman` | ✔ | ✔ | ✔ | — |
| Timbangan | `/timbangan` | ✔ | ✔ | ✔ | — |
| Stok | `/stok` | ✔ | ✔ | ✔ | ✔ (ringkasan) |
| Laporan | `/laporan` | ✔ | ✔ | sesuai pengaturan | — |
| Menunggu Persetujuan | `/persetujuan` | ✔ | ✔ | ✔ (permohonan sendiri) | — |
| Pengaturan | `/pengaturan/*` | ✔ | sebagian | hanya Profil Saya | hanya Profil Saya |
| Layar videotron | `/tv/lama`, `/tv/baru` | tanpa login, read-only | | | |
| Login | `/login` | publik | | | |

Pelihat hanya mendapat Beranda, Monitoring, ringkasan Stok, dan Pengaturan → Profil Saya (setiap akun perlu bisa mengganti password sendiri). Pembatasan lebih lanjut mengikuti `open-questions.md` (Q4, Q5).

## Isi tiap tab

### Beranda (`/`)
Kartu hari ini dan ringkasan per shift. Detail: `05-dashboard-spec.md` bagian 1.

### Monitoring (`/monitoring`)
KPI vs target, tren, efisiensi, ritase, kinerja shift, data timbangan terbaru, stok, dan filter lengkap. Detail: `05-dashboard-spec.md` bagian 2.

### Penerimaan Sampah (`/penerimaan`)
- Daftar transaksi `receipts` (tabel, pencarian plat/no. pintu, filter tanggal, shift, kategori, wilayah, asal, status verifikasi), diurutkan terbaru dulu, paginasi di server.
- Ringkasan di atas tabel: total tonase dan ritase menurut filter aktif.
- **Tambah** (form): tanggal, kategori, tipe kendaraan, plat, no. pintu, wilayah → asal (dropdown bertingkat), jam masuk/keluar, berat masuk/keluar, keterangan (maks. 255), lokasi tujuan, petugas. Netto, durasi, dan shift tampil otomatis dan hanya-baca.
- **Ubah / hapus** sesuai aturan izin edit; tombol berubah menjadi "Ajukan permohonan edit" bila di luar batas.
- Ubah **status verifikasi** (Belum diverifikasi / Benar / Beda) oleh yang berwenang.
- Tombol **Impor Excel** dan **Ekspor** (sesuai peran).
- Rincian per wilayah/kecamatan (tonase, ritase, persentase) sebagai tab di halaman ini: "Ringkasan per Wilayah".

### Produksi (`/produksi`)
- Daftar `outputs` dengan `flow` = produksi, residu, humus soil, dual proses, pemindahan (bukan pengiriman ke offtaker).
- Filter: tanggal, shift, kategori, Line (A/B), tujuan, status verifikasi.
- Form tambah: tanggal, kategori, plat, pengemudi, tujuan/lokasi, jam, berat, Line, petugas, keterangan.
- Ringkasan: produksi RDF MSW, RDF LFW, residu, dual proses, per shift dan total; progres terhadap target.
- Aturan izin edit dan impor/ekspor sama dengan Penerimaan.

### Pengiriman (`/pengiriman`)
- Daftar `outputs` dengan tujuan bertanda offtaker.
- Filter: tanggal, shift, offtaker, produk/kategori, plat, pengemudi.
- Form tambah: seperti Produksi ditambah **No Struk** dan **Nama Ekspenditur**.
- Ringkasan: tonase dan ritase per offtaker dan per produk (LFW Coarse, Fine MSW, Product Metso, Fine Rorotan, RDF Fine, dst.), per shift dan total.

### Timbangan (`/timbangan`)
Tampilan gabungan **hanya-baca** semua transaksi timbang (penerimaan + produksi + pengiriman) dengan kolom: waktu, no. transaksi, jenis, kategori, asal/tujuan, plat, berat masuk, berat keluar, netto, operator, shift, status verifikasi. Tab: Semua / Penerimaan / Pengiriman (sama seperti panel "Data Timbangan Terbaru" di Monitoring, tetapi lengkap dengan paginasi dan filter). Pengisian data tetap lewat tab Penerimaan, Produksi, dan Pengiriman. *(Interpretasi dari mockup; konfirmasikan bila client membayangkan fungsi lain.)*

### Stok (`/stok`)
- Stok per lokasi (Gudang Baru, Gudang Lama, PLTSA, SDB LFW, Rorotan, Area Parkir Albert, dst.) per tanggal terpilih, dengan rincian saldo awal + masuk (± pemindahan).
- Form **saldo awal** per lokasi dan tanggal (Plant Manager, Kepala Pelaksana).
- Pencatatan **pemindahan material** (kategori `Move Material ...`).
- Pelihat hanya melihat ringkasan angka.

### Laporan (`/laporan`)
- Laporan **Penerimaan**, **Hasil Produksi**, dan **Pengiriman**, masing-masing dipisah per kategori produk; periode harian/mingguan/bulanan/tahunan; filter sama seperti dashboard.
- Pratinjau di layar dan ekspor Excel. Detail: `07-audit-and-export.md`.

### Menunggu Persetujuan (`/persetujuan`)
- **Inbox** permohonan edit untuk SPV (dari Anggota) dan Pengawas (dari SPV, atau yang diteruskan SPV).
- **Permohonan saya** untuk pemohon: status dan keputusan tiap jenjang.
- Tombol Setujui / Tolak dengan alasan; lencana jumlah di menu.
- Riwayat permohonan (selesai/ditolak/kedaluwarsa).

### Pengaturan (`/pengaturan/*`)

| Sub-halaman | Isi | Peran |
|---|---|---|
| Master Data | Wilayah, Asal/Kecamatan, Kategori penerimaan, Kategori produksi, Tipe kendaraan, Pengemudi, Lokasi & Tujuan (termasuk offtaker), Line | Plant Manager, Kepala Pelaksana |
| Target | Target harian/bulanan, ritase, kendaraan, hari operasi, efisiensi | Plant Manager, Kepala Pelaksana |
| Pengguna | Akun, peran, aktif/nonaktif, reset password | Plant Manager |
| Impor Excel | Unggah, pratinjau, konfirmasi, laporan baris gagal, riwayat batch | Plant Manager, Kepala Pelaksana |
| Audit Log | Daftar, filter, detail selisih, ekspor | Plant Manager, Kepala Pelaksana |
| Profil Saya | Ganti password, bahasa tampilan (Indonesia) | semua yang login |
| Layar Videotron | Daftar tautan layar, token, tes tampilan | Plant Manager |

### Beranda: tab plant dan Penerimaan Wilayah
Tab **MSW**, **LFW**, **Gabungan** (hanya Pengawas dan SPV) menampilkan blok Bahan Baku, Residu, Hasil Produksi per plant dan panel Pengiriman ITP dan SBI. Tab **Penerimaan Wilayah** (semua peran) menampilkan Fresh Waste dan TPS 3R per wilayah dan kecamatan, hanya hari ini. Detail: `12-perubahan-masukan-client-des-2026.md` bagian 9.

### Layar videotron (`/tv/lama`, `/tv/baru`, `/tv/kontrol`)
Detail: `05-dashboard-spec.md` bagian 4.

## Perilaku bersama semua halaman

- **Filter dan keadaan**: filter tanggal/shift yang dipilih bertahan saat pindah tab di sesi yang sama.
- **Keadaan kosong, memuat, dan error** ditampilkan jelas di setiap tabel dan kartu (bukan layar putih).
- **Responsif**: nyaman di PC kantor (utama) dan tablet; layar videotron diuji di resolusi layar penuh.
- **Logo mitra**: tiga logo (DLH, UPST, K3, urutan permintaan client) tampil berdampingan di atas kartu Login, di kiri judul pada header atas setiap halaman (disembunyikan di layar lebih sempit dari 560 px), dan di kiri header layar videotron. Tidak ada di sidebar yang navy. Semua header halaman berwarna putih (termasuk Monitoring), jadi logo dipasang apa adanya tanpa pelat. Di header videotron yang navy, logo berada di atas pelat putih karena logo UPST dan tulisan DLH gelap. Berkas ada di `frontend/src/assets/logos/` (latar sudah transparan, tinggi 240 px); komponennya `components/Logos.jsx`. Di panel fisik 384×192 logo setinggi 20 px terbaca sebagai lambang, bukan teks; perlu dilihat di panel asli.
- **Bahasa UI**: Indonesia. Teks UI di satu tempat (berkas teks/i18n) agar mudah diubah.
- **Zona waktu**: semua waktu ditampilkan Asia/Jakarta.
- **Pelihat**: tidak ada tombol tulis/unduh/pengaturan; boleh menyeleksi dan menyalin teks (keputusan pemilik); API tetap menjadi penegak aturan.
