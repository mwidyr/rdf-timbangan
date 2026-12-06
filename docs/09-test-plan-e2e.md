# 09 — Rencana uji end-to-end

Tujuan: setiap aturan di dokumen 02–08 punya minimal satu uji otomatis, dan alur utama diuji dari browser sampai database. Daftar ini menjadi **checklist UAT** sekaligus sumber tes otomatis.

## Lapisan uji

| Lapisan | Alat | Mencakup |
|---|---|---|
| Unit | `go test`, `vitest` | Rumus (netto, durasi, shift, efisiensi), validasi, pemeriksaan izin edit, parser Excel, pembulatan |
| Database | `go test` dengan `TEST_DATABASE_URL` (Postgres sementara di Docker, tes dilewati bila variabel kosong) | Migrasi dari database kosong, query agregat, audit dalam transaksi, rollback |
| API | `go test` + `httptest` | Izin per peran (200/403), validasi (400/422), paginasi, ekspor |
| End-to-end browser | Playwright terhadap stack Docker (`docker compose up`) dengan data seed tetap | Alur pengguna lengkap, semua tab terbuka, angka dashboard cocok dengan seed |
| Operasional | Skrip shell | Deploy (`pull`/`build`/`restart`), backup dan restore |

**Data seed deterministik** (`scripts/seed_demo.sql`, dibuat di M0/M10): ±2 minggu transaksi buatan, mencakup semua kategori, ketiga shift, dua Line, dua offtaker, dan kasus tepi. Angka harapan dashboard dihitung terpisah dan ditulis di berkas tes, bukan diambil dari kode yang diuji. Jangan memakai data asli client di repo.

Kriteria lolos rilis: semua tes unit/DB/API hijau, seluruh skenario E2E di bawah lolos, `npm run build` dan `go vet` bersih.

## Skenario

Status kolom "Otomatis" diisi saat dikerjakan: `U` unit, `D` database, `A` API, `E` Playwright, `M` manual UAT. Skenario yang ditandai `E` saat ini diuji oleh tes komponen React (vitest) sampai Playwright dipasang di M10; lihat `10-implementation-plan.md` bagian Status.

### A. Akses dan navigasi

| ID | Skenario | Hasil yang diharapkan | Otomatis |
|---|---|---|---|
| A-01 | Login benar untuk tiap peran | Masuk, menu sesuai peran | E |
| A-02 | Login salah / akun nonaktif | Ditolak, tercatat di audit (`login`), tanpa bocor info akun | A, E |
| A-03 | Token kedaluwarsa | Diarahkan ke login, draf form tidak hilang diam-diam | E |
| A-04 | **Semua tab sidebar dibuka** untuk tiap peran | Setiap tab yang diizinkan tampil tanpa error; yang tidak diizinkan tidak ada di menu | E |
| A-05 | Akses URL tab terlarang langsung (mis. Pelihat ke `/penerimaan`) | Dialihkan; API 403 | A, E |
| A-06 | Pelihat memanggil endpoint tulis dan ekspor | 403 semua | A |
| A-07 | Refresh halaman di route dalam (`/tv/lama`) | Halaman tetap terbuka (fallback SPA) | E |

### B. Master data

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| B-01 | Admin menambah wilayah, asal (di bawah wilayah), kategori, lokasi, tujuan, pengemudi, Line | Muncul di dropdown form | A, E |
| B-02 | Ubah nama master yang sudah dipakai | Transaksi lama menampilkan nama baru, tercatat di audit | D |
| B-03 | Nonaktifkan master yang dipakai | Hilang dari dropdown baru, transaksi lama tetap utuh | D, E |
| B-04 | Tambah duplikat (beda spasi/huruf besar-kecil) | Ditolak sebagai duplikat | A |
| B-05 | Asal harus milik wilayah yang dipilih | Pilihan asal terfilter; API menolak kombinasi salah | A, E |
| B-06 | Admin Timbangan/Pelihat mengubah master di luar izin | 403 | A |
| B-07 | Seed master dari `dropdown-lists.md` | Jumlah nilai sesuai (8 wilayah, 71 asal, dst.), ejaan ganda ternormalisasi | D |

### C. Input transaksi

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| C-01 | Tambah penerimaan valid | Tersimpan; netto, durasi, shift terhitung; masuk audit; muncul di daftar dan dashboard | E, D |
| C-02 | Tambah produksi, residu, dual proses, pemindahan | Masuk daftar Produksi; stok dan total terhitung sesuai `flow` | E, D |
| C-03 | Tambah pengiriman ke offtaker (dengan No Struk, Nama Ekspenditur) | Masuk daftar Pengiriman dan agregat per offtaker | E, D |
| C-04 | Netto negatif / berat masuk < berat keluar | Ditolak dengan pesan jelas | U, A |
| C-04b | Berat masuk atau berat keluar 0 (atau lebih dari 200.000 kg) | Ditolak: berat harus lebih dari 0 dan paling besar 200.000 kg; berlaku juga untuk baris impor | U, A |
| C-05 | Jam keluar < jam masuk | Ditolak | U, A |
| C-06 | Netto/durasi/shift dikirim klien dengan nilai salah | Server mengabaikan dan menghitung sendiri | A |
| C-07 | Keterangan 255 vs 256 karakter | 255 diterima, 256 ditolak | U, A |
| C-08 | Nilai dropdown tak dikenal / nonaktif / spasi berlebih | Ditolak | A |
| C-09 | Kombinasi asal–wilayah salah | Ditolak | A |
| C-10 | Plat diketik huruf kecil/spasi ganda | Dinormalisasi | U |
| C-11 | Status verifikasi diubah (belum → benar / beda) | Tersimpan, audit mencatat perubahan | A, D |
| C-12 | Transaksi lintas tengah malam (masuk 23:50, keluar 00:20) | Shift dari jam masuk (Shift 2); tanggal sesuai tanggal masuk | U |
| C-13 | Dua pengguna menginput bersamaan | Keduanya tersimpan, tanpa data hilang | D |

### D. Shift dan agregat (batas waktu)

| ID | Jam masuk | Shift yang benar |
|---|---|---|
| D-01 | 07:59 | Shift 3 |
| D-02 | 08:00 | Shift 1 |
| D-03 | 15:59 | Shift 1 |
| D-04 | 16:00 | Shift 2 |
| D-05 | 23:59 | Shift 2 |
| D-06 | 00:00 | Shift 3 (tanggal kalender baru) |

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| D-07 | Total harian = jumlah ketiga shift pada tanggal kalender yang sama | Cocok dengan seed | D |
| D-08 | Zona waktu: server UTC vs Asia/Jakarta | Batas shift tetap benar | U, D |
| D-09 | Pembulatan kg → ton 2 desimal | Jumlah kartu = jumlah tabel | U |

### E. Izin edit dan persetujuan

Diuji untuk **setiap kombinasi** peran × hari edit relatif terhadap tanggal transaksi (H, H+1, H+2) dengan tanggal sistem yang dapat disetel di tes.

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| E-01 | Anggota edit di H | Boleh langsung | A, E |
| E-02 | Anggota edit di H+1 sampai H+5 | Tombol edit diganti "Ajukan permohonan"; API 403 untuk edit langsung | A, E |
| E-02b | Anggota edit atau mengajukan di H+6 atau lebih | API 403 tanpa `needs_request`; permohonan 422; UI menampilkan "Lewat H+5"; SPV tetap bisa mengajukan | A, E |
| E-02c | Riwayat perubahan satu transaksi | Anggota sampai H+5, SPV dan Pengawas tanpa batas, Pelihat 403; terbaru dulu | A, E |
| E-03 | SPV edit di H dan H+1 | Boleh langsung | A |
| E-04 | SPV edit di H+2 | Harus mengajukan ke Pengawas | A, E |
| E-05 | Pengawas edit kapan pun | Boleh | A |
| E-06 | Alur lengkap Anggota: ajukan → SPV setuju → Pengawas setuju → Anggota edit | Edit terjadi sekali sesuai jendela yang disepakati; audit mencatat setiap keputusan | E |
| E-07 | SPV menolak permohonan Anggota | Selesai ditolak; transaksi tidak berubah | A, E |
| E-08 | Pengawas menolak permohonan yang diteruskan SPV | Ditolak; pemohon melihat alasan | A, E |
| E-09 | Alur SPV: ajukan ke Pengawas → setuju → SPV edit | Berhasil, tercatat | E |
| E-10 | Permohonan disetujui tetapi jendela habis / sudah dipakai | Edit ditolak; permohonan `kedaluwarsa`/`selesai` | A |
| E-11 | Hapus transaksi mengikuti aturan edit | Sama; audit `delete` dengan nilai lama | A |
| E-12 | Persetujuan oleh peran yang salah / permohonan milik sendiri | 403 | A |
| E-13 | Pelihat mencoba mengajukan atau mengedit | 403 | A |
| E-14 | Lencana jumlah permohonan di menu | Sesuai jumlah menunggu keputusan pengguna | E |

### F. Audit log

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| F-01 | Create/update/delete transaksi dan master | Satu entri audit per perubahan dengan nilai lama dan baru | D |
| F-02 | Perubahan gagal (rollback) | Tidak ada entri audit yatim dan tidak ada perubahan data | D |
| F-03 | Tidak ada endpoint ubah/hapus audit log; upaya langsung ke tabel ditolak (trigger) | Ditolak | A, D |
| F-04 | Filter tanggal, pengguna, aksi, entitas; pencarian id | Hasil sesuai | A, E |
| F-05 | Detail menampilkan selisih lama → baru | Benar | E |
| F-06 | Audit tidak menyimpan password/token | Tidak ada di JSON | U |
| F-07 | Hanya Plant Manager dan Kepala Pelaksana melihat audit | Peran lain 403 | A |
| F-08 | Ekspor tercatat sebagai `export` | Ada entri | A |

### G. Impor Excel

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| G-01 | File template valid (Penerimaan) | Pratinjau → konfirmasi → semua baris masuk, audit batch | E, D |
| G-02 | File template valid (Hasil Produksi & Pengiriman) | Sama | E, D |
| G-03 | Nama master salah eja (`TAMANSARI`) | Baris bermasalah; bisa dipetakan lalu diimpor | U, E |
| G-04 | Netto di file ≠ berat masuk − berat keluar | Peringatan; nilai dihitung ulang server | U |
| G-05 | Puluhan ribu baris kosong di akhir | Diabaikan, tidak lambat/memori habis | U |
| G-06 | Tanggal/jam berupa serial Excel dan berupa teks | Keduanya terbaca benar | U |
| G-07 | **Impor ulang file yang sama** | Tidak menggandakan data | D |
| G-08 | Duplikat dengan data yang sudah ada | Dilaporkan dan dilewati | D |
| G-09 | File salah format / bukan template | Pesan error jelas, tanpa data masuk | U, E |
| G-10 | Sebagian baris gagal | Baris valid masuk; laporan baris gagal bisa diunduh | E |
| G-11 | Nilai `BLACKLIST`, `Keluar < Masuk` (selisih lebih dari 6 jam, bukan lewat tengah malam), berat negatif | Baris bermasalah dengan alasan; BLACKLIST juga memunculkan peringatan jumlah baris | U |
| G-13 | Impor ulang file bernama sama | Pratinjau menyebut impor sebelumnya dan jumlah barisnya; Impor meminta konfirmasi | U |
| G-12 | Batas ukuran file | Ditolak dengan pesan | A |

### H. Dashboard dan filter

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| H-01 | Beranda: empat kartu dan tabel per shift | Angka cocok dengan seed | E |
| H-02 | Monitoring: semua blok (KPI, tiga tren, efisiensi, ritase, kinerja shift, timbangan terbaru, kendaraan masuk, ringkasan produksi) | Angka cocok dengan seed | E |
| H-03 | Filter periode harian/mingguan/bulanan/tahunan | Agregasi benar | D, E |
| H-04 | Filter shift, jenis sampah, asal, offtaker, Line | Semua kartu, grafik, dan tabel ikut berubah | E |
| H-05 | Angka kartu = angka tabel = angka laporan untuk filter yang sama | Sama persis | D, E |
| H-06 | Efisiensi = RDF ÷ sampah diterima × 100, termasuk pembagi nol | Benar; periode tanpa penerimaan tidak error | U |
| H-07 | Target belum diisi | Kartu menampilkan "target belum diatur", bukan 0% atau error | E |
| H-08 | Data baru yang diinput muncul di dashboard pada refresh berikutnya | Muncul | E |
| H-09 | Periode tanpa data | Keadaan kosong yang jelas | E |
| H-10 | Dashboard dengan data banyak (±50 ribu transaksi) | Respons dalam batas wajar (<2 detik untuk filter bulanan) | D (uji beban) |
| H-11 | Catatan Harian: Pengawas dan SPV menambah dan menghapus; Anggota dan Pelihat hanya membaca (403 di API); catatan kosong atau lebih dari 255 karakter ditolak; setiap tulis masuk audit | Sesuai | A, E |
| H-12 | Quality Trend: skor 0–10 per tanggal dan plant, input ulang menggantikan nilai lama, hari tanpa data jadi celah, Gabungan = rata-rata, tanggal masa depan ditolak, SPV hanya H dan H+1, audit | Sesuai | A, E |
| H-13 | Filter Plant MSW / LFW / Gabungan: tiap kartu, tabel, tren, dan efisiensi hanya memuat kategori plant itu; kategori `umum` hanya di Gabungan; plant tidak dikenal 422; kontrol hanya tampil untuk Pengawas dan SPV | Sesuai | D, E |
| H-14 | Kartu Sampah Lama LFW, Residu, Hasil Produksi; kartu tanpa transaksi menampilkan "Belum Masuk Dashboard" | Sesuai | D, E |
| H-15 | KPI pengemudi: hanya pengemudi bertanda internal, diurutkan menurut ritase, mengikuti filter periode, shift, dan Plant; tanpa pengemudi internal tabel menampilkan petunjuk | Sesuai | D, E |

### I. Stok

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| I-01 | Stok = saldo awal + masuk per lokasi | Cocok dengan seed | D |
| I-02 | Ubah saldo awal | Stok ikut berubah, audit tercatat | A, D |
| I-03 | Pemindahan material antar lokasi | Tercatat dan terhitung sesuai keputusan Q2 | D |
| I-04 | Lokasi tanpa transaksi | Tampil 0 | E |
| I-05 | Saldo awal bertanggal setelah hari ini | Ditolak (422); kolom tanggal di form dibatasi sampai hari ini | U, E |

### J. Ekspor dan laporan

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| J-01 | Ekspor Excel daftar penerimaan sesuai filter | Baris dan kolom sesuai; tanggal/jam bertipe benar | A |
| J-02 | Ekspor hasil produksi dan pengiriman | Sama | A |
| J-03 | Laporan per kategori produk (penerimaan, produksi, pengiriman) | Dipisah per kategori; total cocok dengan dashboard | D, E |
| J-04 | Ekspor besar (puluhan ribu baris) | Selesai tanpa kehabisan memori | A |
| J-05 | Pelihat mencoba ekspor | 403; tombol tidak ada | A, E |
| J-06 | Setiap ekspor masuk audit | Ada entri | A |

### K. Videotron

> Tautan layar memakai token di fragmen (`/tv/{layar}#token=...`, dikirim sebagai header `X-Screen-Token`); K-01 sampai K-05 diterapkan sebagai tes API (`tv_test.go`) dan komponen (`TVScreen.test.jsx`). Belum ada uji E2E di browser pada resolusi 384×192.

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| K-01 | `/tv/lama` dan `/tv/baru` tanpa login | Tampil data jalurnya, read-only | E |
| K-02 | Token tidak valid | Ditolak | A |
| K-03 | Refresh otomatis sesuai interval | Data baru muncul tanpa reload manual | E |
| K-04 | API mati sementara | Data terakhir tampil dengan penanda "tidak terhubung" | E |
| K-05 | Layar tidak bisa dipakai untuk menulis data | Semua endpoint tulis menolak | A |

### L. Operasional

| ID | Skenario | Hasil | Otomatis |
|---|---|---|---|
| L-01 | Migrasi dari database kosong | Semua migrasi terterap, aplikasi hidup | D |
| L-02 | Restart backend | Tidak menjalankan ulang migrasi, data utuh | D |
| L-03 | `deploy.sh pull/build/restart` | Sesuai deskripsi di `DEPLOYMENT.md` | M |
| L-04 | Backup lalu restore | Data kembali utuh | M (sudah diuji pada kerangka awal) |
| L-05 | Server mati-hidup (listrik padam) | Stack naik sendiri (`restart: unless-stopped`), data utuh | M |
| L-06 | `.env` salah/placeholder | Script menolak jalan | M |

## Cara menjalankan (target)

```bash
cd backend  && go vet ./... && go test ./...                         # unit + API
TEST_DATABASE_URL=postgres://... go test ./...                        # + uji database
cd frontend && npm test && npm run build                              # unit frontend
docker compose up -d --build && cd e2e && npx playwright test         # E2E browser
```

Folder `e2e/` dan `scripts/seed_demo.sql` dibuat pada milestone M0 dan diperluas tiap milestone.
