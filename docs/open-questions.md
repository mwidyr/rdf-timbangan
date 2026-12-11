# Pertanyaan terbuka dan asumsi

Daftar ini memisahkan **asumsi yang sudah dipakai** (bisa jalan, tapi sebaiknya dikonfirmasi) dari **pertanyaan yang benar-benar menunggu client**. Perbarui saat ada jawaban; pindahkan yang sudah pasti ke `01-client-requirements.md`.

## Asumsi yang dipakai (konfirmasi dengan client)

| # | Asumsi | Dampak bila salah |
|---|---|---|
| A1 | Pemetaan peran: Pengawas = Plant Manager, SPV = Kepala Pelaksana, Anggota = Admin Timbangan (`02-roles-permissions.md`) | Aturan izin edit tertukar |
| A2 | Kewenangan Admin Timbangan diturunkan dari diagram (dokumen client kosong): input, edit hari H, kelola master yang dipakai input, tidak unduh massal | Hak akses harus diubah |
| A3 | "H" = tanggal transaksi; SPV boleh edit sampai H+1, Anggota hanya di H, dihitung dari tanggal saat edit dilakukan | Aturan di backend berubah |
| A4 | Efisiensi = RDF diproduksi ÷ sampah diterima × 100% (rekomendasi; client belum punya rumus) | Angka efisiensi di dashboard berubah |
| A5 | Shift ditentukan dari **jam masuk**: Shift 1 08:00–16:00, Shift 2 16:00–24:00, Shift 3 00:00–08:00, tanggal kalender yang sama | Rekap per shift bergeser |
| A6 | Pelihat hanya melihat dashboard (tanpa tabel transaksi detail dan tanpa ekspor; seleksi dan salin teks boleh, keputusan pemilik 6 Des 2026) | Cakupan data Pelihat berubah |
| A7 | Satu baris transaksi = satu ritase | Hitungan ritase berubah |
| A8 | Pengiriman = baris `outputs` dengan tujuan bertanda offtaker; kategori produksi diklasifikasi `flow` seperti di `03-data-model.md` | Total produksi dan pengiriman salah kelompok |

## Menunggu client

| # | Pertanyaan | Mengapa penting |
|---|---|---|
| Q1 | **Pemetaan wilayah → kecamatan/asal, sebagian sudah ada** di rekap Excel (`reference/wilayah-kecamatan.md`). Yang belum jelas: wilayah untuk seluruh TPS 3R, PSLB 3, TB Simatupang; apakah `TEBET` di blok Jakarta Barat salah ketik; apakah `Koja` di UPST sama dengan `KOJA` di Jakarta Utara; arti nilai `BLACKLIST`. | Master bertingkat dan rekap per wilayah |
| Q2 | **Pengurang stok.** Template hanya punya "lokasi tujuan". Stok keluar dari gudang (pengiriman ke offtaker, pemindahan antar lokasi) tidak punya "lokasi asal". Apakah stok = saldo awal + masuk saja, atau perlu "lokasi asal" pada pengiriman/pemindahan? | Angka stok dan "sisa stok" di Monitoring |
| Q3 | **Jendela edit setelah persetujuan.** Setelah permohonan disetujui, edit boleh berapa lama atau berapa kali? (Sementara: satu kali, 24 jam.) | Perilaku modul izin edit |
| Q4 | **Batas data per Pelihat.** Apakah Pelihat dibedakan per hanggar atau semua melihat semua? | Cakupan data dan mode videotron |
| Q5 | **Admin Timbangan boleh apa saja**, terutama ekspor, kelola master, dan koreksi. | Matriks hak akses |
| Q6 | **Target.** Nilai awal target harian/bulanan (mockup memakai angka contoh; Excel memuat 500 ton MSW dan 400 ton LFW per hari). Siapa yang mengisinya? | Kartu KPI dan progres |
| Q7 | **Sisa stok di Monitoring** ("Sisa Stok 15.000") dihitung dari lokasi mana saja? | Definisi kartu |
| Q8 | **Penomoran transaksi** (`IN-260806-0078` di mockup): format dan siapa yang membuat. Atau cukup id internal? | Kolom "No. Transaksi" |
| Q9 | **Satuan dan pembulatan** di laporan resmi (ton dengan berapa desimal). | Angka laporan |
| Q10 | **Dual proses** (MSW/LFW/Fine Dual Proses) dan "Move Material": masuk produksi atau hanya pemindahan? | Total produksi RDF |
| Q11 | **Penerimaan MSW vs LFW.** Dashboard memisahkan "MSW" dan "LFW" pada tren penerimaan, tetapi kategori penerimaan di template hanya Fresh Waste, TPS 3R, Produk, Bahan Baku PLTSA, dst.; "LFW" muncul sebagai kategori produksi (`BAHAN BAKU LFW`). Kategori mana yang dihitung sebagai MSW, mana sebagai LFW, dan mana yang dihitung "Sampah Masuk"? | Kartu Sampah Masuk, tren penerimaan, efisiensi |
| Q12 | **"% Kinerja" per shift** di tabel Kinerja Shift: dibandingkan dengan apa (target per shift, atau efisiensi per shift)? | Kolom di tabel Kinerja Shift |
| Q13 | **"Hari Operasi" (x / y):** hari operasi = hari ada transaksi, atau hari kerja terjadwal? Siapa menetapkan y? | Kartu Hari Operasi |
| Q14 | **Rumus netto pengiriman/produksi.** Template tidak memuat rumus netto (kolom `Netto` kosong, hanya judul `GROSS − TARE` di atas `Berat Masuk`/`Berat Keluar`). Untuk penerimaan masuk (penuh) lalu keluar (kosong), jadi netto = masuk − keluar. Untuk pengiriman truk bisa masuk kosong dan keluar penuh. Sistem sekarang memakai **selisih absolut** untuk produksi/pengiriman. Apakah itu benar, dan perlu kolom penanda arah? | Netto semua laporan produksi dan pengiriman |
| Q15 | **Input susulan (back-dating).** (Anggota yang memasukkan transaksi lebih lama dari H-1 kini ditolak dengan pesan "data lama hanya dapat dimasukkan oleh SPV atau Pengawas", bukan ditawari permohonan, karena belum ada transaksi untuk diajukan.) Aturan client mengatur *edit*, bukan memasukkan transaksi baru untuk tanggal lampau. Sekarang Anggota boleh memasukkan transaksi untuk hari ini dan kemarin (truk malam sering diinput setelah lewat tengah malam), SPV dan Pengawas bebas, lebih lama dari itu harus lewat permohonan. Apakah sesuai? | Aturan input di tab Penerimaan/Produksi/Pengiriman |
| Q16 | **Revisi data sampai H+5** (masukan tim timbangan, 25 Nov 2026). **Diputuskan pemilik repo (3 Des 2026): tafsir (b), alur permohonan tetap dipakai.** **Pembacaan Claude dikonfirmasi pemilik repo (3 Des 2026):** Anggota langsung edit di H; H+1 sampai H+5 lewat permohonan Anggota → SPV → Pengawas; lewat H+5 Anggota tidak bisa mengedit atau mengajukan, hanya SPV (ke Pengawas) atau Pengawas langsung. Masih perlu dikonfirmasi ke client: apakah SPV juga dibatasi H+5. Belum diterapkan di kode. Jawaban ini juga menjawab Q3 dan Q15. | Aturan di `editrules.go`, `editWindow.js`, tes, dan `02-roles-permissions.md` |
| Q17 | **KPI pengemudi internal.** Terjawab sebagian (pesan client): hanya mobil produksi internal, metrik = ritase, tampil dengan nama pengemudi. **Sudah diterapkan (3 Des 2026)** dengan penanda internal per pengemudi, tampil di Monitoring, menghitung semua produksi dan pengiriman. Masih terbuka: (1) periode harian/mingguan/bulanan; (2) target per pengemudi dan siapa yang mengisi; (3) tampil di Monitoring atau Laporan; (4) perlu ekspor Excel; (5) cara menandai kendaraan internal. Belum diterapkan. | Agregasi backend, tampilan, ekspor |
| Q18 | **Quality Trend.** **Rekomendasi Claude, belum disetujui client:** Skor Kualitas RDF 0,0–10,0, satu nilai per tanggal + plant, input oleh Pengawas dan SPV (`12-perubahan-masukan-client-des-2026.md` bagian 5). Client perlu menetapkan apa yang diukur (mis. kalori, kadar air), skalanya, dan siapa yang menginput. | Tabel `quality_trends`, form, grafik |
| Q19 | **Pemetaan kategori ke MSW / LFW untuk filter Plant.** **Rekomendasi Claude, dapat diubah lewat Master Data:** Fresh Waste dan TPS 3R = MSW; BAHAN BAKU LFW sebagai sampah masuk LFW; kategori RDF/residu dipetakan menurut namanya; kategori ambigu (RDF Fine/Medium/Coarse, Metso, PLTSA, Rorotan, Wood Chip, Move Material) NULL dan hanya tampil di Gabungan (bagian 6 dokumen 12). Memperluas Q11. | Angka per plant, efisiensi per plant |
| Q20 | **Badge "Sync Pending / Belum Masuk Dashboard".** **Rekomendasi Claude, sudah diterapkan:** tampil bila kartu tidak punya transaksi pada tanggal terpilih; dihitung saat query, tanpa cron atau tabel status. Perlu dikonfirmasi apakah client mengharapkan arti lain (mis. status impor). | Kartu Sampah Lama LFW, Residu, Hasil Produksi |
| Q21 | **Layar videotron.** Diputuskan: 384×192 px asli panel. (Isi per hanggar diganti 10 Des 2026: ketiga layar kini sama, lihat Q23.) **Sudah diterapkan (3 Des 2026).** **Terkaan Claude (pemilik repo: kemungkinan benar), belum dikonfirmasi client:** layar LED control room memakai layout yang sama dengan videotron, plant Gabungan, rute `/tv/kontrol`. Belum diketahui: resolusi asli panel LED, isi pasti tiap hanggar (bahan baku masuk, proses, hasil akhir: angka apa saja), dan apakah satu videotron hanya menampilkan satu plant. | Desain `/tv/*`, M8 |
| Q23 | **Isi layar videotron.** Client (notes 9 Des 2026): hanya penerimaan Fresh Waste dan TPS 3R dari wilayah. **Asumsi Claude, diterapkan 10 Des 2026, client belum menjawab:** dua kolom (Fresh Waste, TPS 3R) berisi total, ritase, dan rincian per wilayah (bukan per kecamatan, tidak muat di 384×192); ketiga layar (lama, baru, kontrol) berisi sama. Menunggu client: tonase saja atau dengan ritase, apakah layar berbeda per hanggar, dan interval refresh (default 600 detik, client menyebut realtime). | Angka layar, `TV_REFRESH_SECONDS` |
| Q22 | **Data lama LFW, Residu, Hasil Produksi tidak tampil di Dashboard Produksi.** Dicek 3 Des 2026: database development hanya data demo tanpa BAHAN BAKU LFW dan residu, jadi penyebabnya data belum diimpor, bukan query. Masih perlu: periksa database production dan impor data lama client. Pertanyaan awal: apakah datanya sudah ada di database atau belum diimpor lewat Impor Excel, dan apakah kategorinya terhitung di agregat dashboard. | Pekerjaan #4 dokumen 12 |

## Risiko

- **Tenggat 2 minggu (opsi percepatan)** untuk 15 modul sangat ketat; syarat respons client tepat waktu ada di quotation (butir 7). Prioritaskan urutan di `04-modules-and-scope.md`.
- **Slide BoQ** (`.emf`) tidak dibaca; tidak dibutuhkan untuk pengembangan. Spesifikasi server ditanyakan saat mendekati instalasi.
- **Screenshot** oleh Pelihat tidak dapat dicegah di web; seleksi dan salin teks sengaja dibolehkan (keputusan pemilik, 6 Des 2026), yang dijaga adalah larangan mengubah dan mengunduh data (lihat `02-roles-permissions.md`).
- **Template Excel tanpa data nyata**: aturan impor dan pola data (jam, format tanggal, nama) belum teruji pada data lapangan. Minta contoh file yang sudah terisi sebelum modul impor dikerjakan.
- **Server lokal**: belum ada spesifikasi, UPS, dan prosedur backup di sisi client.
