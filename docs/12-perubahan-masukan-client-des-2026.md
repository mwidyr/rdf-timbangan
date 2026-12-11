# 12 — Perubahan dari masukan client (Desember 2026)

Sumber: pesan client dan mockup `WhatsApp Image 2026-12-02 at 12.15.10 PM.jpeg` (Monitoring Produksi, Plant: MSW / LFW / Gabungan), serta percakapan WhatsApp soal videotron (3 Des 2026). Status: **#1 sampai #8 sudah diimplementasikan, belum di-commit.** Pertanyaan yang tersisa ada di `open-questions.md` (Q16–Q22).

Penanda: **[Keputusan pemilik repo]** sudah diputuskan; **[Rekomendasi Claude]** usulan yang belum disetujui client dan boleh diubah.

## Ringkasan perubahan

| # | Perubahan | Bentuk | Ukuran |
|---|---|---|---|
| 1 | Riwayat perubahan per transaksi | Tombol "Riwayat" di Penerimaan, Produksi, Pengiriman; sumber `audit_logs` | Kecil–sedang |
| 2 | Batas edit sampai H+5 | Ubah `editrules.go`, `editWindow.js`, tes, `02-roles-permissions.md` | Kecil (aturan domain) |
| 3 | KPI pengemudi internal | Penanda kendaraan internal, agregat ritase per pengemudi | Sedang |
| 4 | Data lama LFW, Residu, Hasil Produksi di Dashboard Produksi | Cek data historis, tiga kartu dari agregat yang sama | Sedang |
| 5 | Quality Trend 7 hari | Tabel `quality_trends`, form input, grafik | Sedang |
| 6 | Filter Plant MSW / LFW / Gabungan | Atribut `plant` pada master kategori, parameter `plant` di `GET /api/dashboard` | Sedang–besar |
| 7 | Panel Catatan Harian | Tabel `daily_notes`, panel di samping Hasil Produksi Harian | Sedang |
| 8 | Layar videotron 384×192 px | Ganti placeholder `/tv/lama` dan `/tv/baru` | Sedang |
| 9 | Beranda per plant, panel Pengiriman, tab Penerimaan Wilayah, videotron penerimaan wilayah | Lihat bagian 9 | Sedang–besar |

## 1. Riwayat perubahan

- **[Keputusan pemilik repo]** Anggota boleh melihat riwayat perubahan.
- Riwayat per transaksi memakai `audit_logs` yang sudah ada (nilai lama dan baru). Endpoint baru: riwayat per `entity` + `entity_id`, bukan halaman Audit Log penuh (itu tetap PM dan SPV).
- **[Rekomendasi Claude]** Anggota melihat riwayat transaksi yang berada dalam jangkauan H+5 (sesuai permintaan client); PM dan SPV tanpa batas. Pelihat tidak melihat (403 di API).

## 2. Batas edit H+5

- **[Keputusan pemilik repo]** Q16 tafsir (b): alur permohonan tetap dipakai, bukan edit langsung. Rincian di bawah dikonfirmasi pemilik repo pada 3 Des 2026; yang belum dikonfirmasi client: apakah SPV juga dibatasi H+5 (Q16).
- Rincian:
  - Anggota langsung edit hanya di H (tidak berubah).
  - H+1 sampai H+5: Anggota mengajukan permohonan ke SPV, lalu Pengawas (alur yang ada).
  - Lewat H+5: Anggota tidak bisa mengedit maupun mengajukan; hal mendesak diajukan oleh SPV ke Pengawas, atau Pengawas mengedit langsung.
  - SPV tetap langsung edit di H dan H+1; Pengawas tanpa batas.
- Pemeriksaan tetap di backend (403), UI hanya menyembunyikan tombol. Semua keputusan tetap masuk `audit_logs`.

## 3. KPI pengemudi

**Status: sudah diimplementasikan** (migrasi `011_driver_internal.sql`, `by_driver` di `GET /api/dashboard`, tabel "KPI Pengemudi Internal" di Monitoring). Penanda internal ada di **pengemudi** (Master Data → Pengemudi → "Internal (KPI)"), bukan di kendaraan, karena transaksi menyimpan pengemudi sebagai referensi dan plat sebagai teks bebas. Semua pengemudi lama default bukan internal: **admin harus menandai pengemudi internal dulu**, kalau tidak tabel kosong. Yang dihitung: semua baris produksi dan pengiriman (`outputs`) milik pengemudi internal pada periode dan filter dashboard (termasuk Plant), diurutkan menurut ritase; kolom ritase, ton, dan porsi ritase. Belum ada target per pengemudi maupun ekspor Excel (Q17).

- **Terjawab dari pesan client:** hanya mobil produksi internal, metrik = ritase, tampil dengan nama pengemudi.
- Perlu penanda "kendaraan internal": kolom baru di master `drivers` atau kendaraan (migrasi baru). Yang dihitung: baris `outputs` milik kendaraan internal.
- Masih terbuka: periode, target per pengemudi, tempat tampil, ekspor (Q17).

## 4. Data lama LFW, Residu, Hasil Produksi

- **Hasil pengecekan (3 Des 2026):** database development hanya berisi data demo (80 penerimaan dan 66 produksi, 1 Okt–22 Nov 2026) dengan kategori RDF MSW dan RDF LFW saja. Tidak ada transaksi BAHAN BAKU LFW maupun residu, jadi kartu itu kosong karena **datanya belum masuk, bukan karena query salah**. Data lama client harus diimpor lewat Impor Excel (M3); database production plant belum diperiksa.
- **Status: sudah diimplementasikan.** Tiga kartu di Beranda: Sampah Lama LFW (= kategori BAHAN BAKU LFW), Residu (= semua kategori berjenis alur residu), Hasil Produksi (= RDF MSW + RDF LFW). Semuanya bukan yang menuju offtaker dan mengikuti filter Plant. Definisi tiga kartu ini asumsi Claude (Q20/Q22).
- Kemungkinan penyebab: data historis belum diimpor lewat Impor Excel (M3), atau kategorinya belum masuk perhitungan dashboard. **Langkah pertama: periksa isi database**, bukan langsung mengubah query.
- Kartu Sampah Lama LFW, Residu, dan Hasil Produksi memakai agregat `GET /api/dashboard` yang sama dengan Beranda dan Monitoring (satu sumber angka).
- Badge "Sync Pending / Belum Masuk Dashboard" di mockup:
  - **[Rekomendasi Claude]** dihitung, bukan disimpan: badge muncul bila kartu itu tidak punya satu pun transaksi pada tanggal terpilih (mis. LFW belum diinput). Tidak perlu tabel status atau cron khusus.
  - Dashboard sudah membaca langsung dari tabel transaksi. Penyegaran papan cukup polling di frontend (`TV_REFRESH_SECONDS` untuk videotron, interval yang sama untuk dashboard).

## 5. Quality Trend (7 hari terakhir)

**Status: sudah diimplementasikan** (migrasi `009_notes_quality.sql`, `handlers/quality.go`, `components/QualityTrend.jsx` di Monitoring). Pemilih plant di kartu ini bersifat lokal sampai filter Plant global (#6) dibuat. **Rentang 7, 14, atau 30 hari (5 Des 2026):** bawaan tetap 7 hari sesuai permintaan client; 14 dan 30 hari adalah tambahan dari pengembang (parameter `days` 1–31 di `GET /api/quality-trends/`). Grafik selebar kartu. Batas edit SPV mengikuti aturan transaksi (H dan H+1); tanggal di masa depan ditolak.

**[Rekomendasi Claude]**, bukan ketentuan client; ganti bila client punya definisi sendiri (Q18):

- Satu metrik: **Skor Kualitas RDF**, skala **0,0–10,0** (1 desimal), sesuai sumbu grafik di mockup.
- Satu nilai per **tanggal + plant** (MSW atau LFW); input ulang di tanggal dan plant yang sama = ubah nilai lama. Tampilan Gabungan = rata-rata kedua plant yang punya data.
- Tabel `quality_trends` (`tx_date`, `plant`, `score`, `created_by`, ...); setiap input/ubah/hapus masuk `audit_logs` dalam transaksi yang sama.
- Yang boleh input: Pengawas dan SPV (tombol "Input Quality Trend" di dashboard sesuai mockup). Anggota dan Pelihat hanya melihat. Aturan batas edit H/H+1 mengikuti transaksi lain.
- Grafik garis 7 hari terakhir; garis datar di mockup dibaca sebagai rata-rata 7 hari. Hari tanpa data = celah di garis, bukan angka 0.
- Tidak ada kolom teks bebas selain keterangan maks. 255 karakter.

## 6. Filter Plant dan pemetaan MSW / LFW

**Status: sudah diimplementasikan** (migrasi `010_category_plant.sql`, parameter `plant` di `GET /api/dashboard`, kontrol Plant di Beranda untuk Pengawas dan SPV, kolom Plant di Master Data). Nilai kolom: `msw`, `lfw`, atau `umum` (menggantikan NULL di tabel di bawah). Di bawah filter LFW, efisiensi dibagi Sampah Lama LFW karena LFW tidak punya kategori penerimaan; Gabungan tetap memakai rumus lama. Stok, Hari Operasi, dan Timbangan Terbaru belum mengikuti filter Plant.

- Parameter `plant` = `msw` | `lfw` | `gabungan` (default gabungan) di `GET /api/dashboard`. Kontrol segmented di Beranda untuk Pengawas dan SPV; Pelihat mengikuti keputusan Q4.
- Cara: tambah kolom `plant` (`msw` | `lfw` | NULL) pada `receipt_categories` dan `output_categories`, dapat diubah admin lewat Master Data. Tidak dihardcode di query.
- **[Rekomendasi Claude]** pemetaan awal (bisa diubah di Master Data; menunggu konfirmasi client, Q11/Q19):

| Master | Kategori | Plant |
|---|---|---|
| Penerimaan | Fresh Waste, TPS 3R | MSW (sampah masuk MSW) |
| Penerimaan | Produk, Bahan Baku PLTSA, Bahan Baku/Produk/Residu Rorotan, Wood Chip (TB Simatupang) | NULL: bukan sampah masuk, hanya tampil di Gabungan |
| Produksi | BAHAN BAKU LFW | LFW (dibaca sebagai sampah lama yang masuk LFW) |
| Produksi | RDF LFW, LFW COARSE, RESIDU LFW (INCOMBUST), RESIDU LFW to ZONA LANDFILL, LFW DUAL PROSES, RESIDU HUMUSOIL | LFW |
| Produksi | RDF MSW, FINE MSW, RESIDU MSW (INCOMBUST), RESIDU MSW to ZONA LANDFILL, MANUAL SORTING, SUN DRY BAY, MSW DUAL PROSES | MSW |
| Produksi | RDF MEDIUM, RDF COARSE, RDF FINE, P11 RDF FINE, P14 (MIX) RDF FINE, FINE ROROTAN, FINE DUAL PROSES, PRODUCT METSO, HASIL METSO, RESIDU PLTSA, WOOD CHIP (BADAN AIR), WOOD CHIP (TB SIMATUPANG) | NULL: tidak jelas milik MSW atau LFW; hanya tampil di Gabungan |
| Produksi | Move Material ... | NULL (pemindahan, bukan produksi) |

- Alasan: template client tidak memisahkan MSW/LFW pada penerimaan; LFW masuk lewat "BAHAN BAKU LFW" di sisi produksi. Kategori yang ambigu sengaja NULL agar tidak salah masuk plant diam-diam.
- Efisiensi per plant = RDF plant itu ÷ sampah masuk plant itu × 100%.

## 7. Catatan Harian

**Status: sudah diimplementasikan** (`handlers/notes.go`, `components/NotesPanel.jsx`, di samping Tren Produksi RDF pada Monitoring). Yang ada: tambah dan hapus oleh Pengawas dan SPV, semua pengguna dashboard membaca. Belum ada: ubah catatan, pilihan plant pada form (kolom `plant` sudah ada, kosong = seluruh fasilitas). Catatan: Beranda belum memuat panel ini; panel hanya di Monitoring.

- Tabel `daily_notes` (`note_date`, `plant` nullable, `body` maks. 255 karakter, `created_by`, `created_at`); setiap tambah/ubah/hapus masuk `audit_logs`.
- Panel di samping Hasil Produksi Harian (grid dua kolom di Beranda): textarea, tombol Simpan Catatan, daftar catatan terbaru (tanggal + isi).
- Pengawas dan SPV menambah; Pelihat hanya membaca (tulis = 403 di API).
- Catatan bersifat teks bebas yang tampil apa adanya; dirender sebagai teks, bukan HTML.

## 8. Layar videotron 384×192 px

**Status: sudah diimplementasikan** (migrasi `012_tv_screens.sql`, `handlers/tv.go`, `pages/TVScreen.jsx`, `pages/VideotronSettings.jsx`).

- Tiga layar: `/tv/lama` (LFW), `/tv/baru` (MSW), `/tv/kontrol` (Gabungan, terkaan Claude). Tautan berbentuk `/tv/{layar}#token=...`: token ada di fragmen URL (tidak pernah dikirim browser ke server, jadi tidak masuk log nginx) dan dikirim ke API lewat header `X-Screen-Token`; token di query string sengaja tidak diterima karena log backend mencatat seluruh URL. Token hanya membuka satu endpoint ringkasan read-only (`GET /api/tv/{layar}`), tidak pernah membuat sesi login, dan tautan salah dijawab 403 yang sama untuk layar yang tidak ada.
- Tiga angka hari ini (zona Jakarta), dalam ton dan ritase: **Bahan baku masuk** (penerimaan berkategori sampah masuk milik plant itu, ditambah kategori BAHAN BAKU LFW), **Proses** dan **Hasil akhir** (RDF MSW dan RDF LFW yang tidak menuju offtaker). Pengiriman tidak ditampilkan. Definisi "Proses" adalah asumsi Claude (Q23).
- Layout digambar tepat 384×192 px dan diskalakan mengikuti jendela, jadi di panel asli skalanya 1 dan di PC bisa dicoba. Data terakhir tetap tampil dengan penanda "TIDAK TERHUBUNG" bila server tidak terjangkau; tautan salah menampilkan "Tautan layar tidak valid".
- Pengaturan → Layar Videotron (Pengawas): daftar tautan, tes tampilan, salin tautan, dan ganti token (tautan lama langsung mati). Audit hanya mencatat bahwa token diganti, bukan isinya.
- Dicoba di browser (3 Des 2026, stack Docker development: Vite 5173, backend 8080) dengan akun admin development: Beranda (kontrol Plant, kartu, badge), Monitoring (Catatan Harian, Quality Trend), Pengaturan → Layar Videotron, dan `/tv/lama` (tampilan normal, tautan salah). Stage diukur tepat 384×192 px, kolom 128 px; angka "1.234,5" (109 px) dan label terpanjang (117 px) muat. Belum dicoba: nginx production, panel fisik, dan tampilan dengan data hari ini (data demo berakhir 22 Nov).
- Interval refresh memakai `TV_REFRESH_SECONDS` (default 600 detik). Client menyebut "realtime", jadi nilai yang lebih kecil (mis. 30 sampai 60) sebaiknya dipasang di server plant.

- **[Keputusan pemilik repo]** 384×192 adalah piksel asli panel. Isi **dibedakan per hanggar**.
- Dari client: hanya menu produksi, real time, seperti nomor antrian: bahan baku sampah masuk, proses pengolahan, hasil akhir.
- Ada 3 layar: 1 LED di control room dan 2 videotron di hanggar produksi sampah. LED control room: **[Rekomendasi Claude]** memakai layout yang sama dengan videotron, plant Gabungan, rute `/tv/kontrol`, dengan resolusi mengikuti panel LED (belum diketahui, Q21).
- Rute: `/tv/lama` (hanggar LFW) dan `/tv/baru` (hanggar MSW), tanpa login, read-only lewat token, tanpa navigasi.
- Tata letak tetap 384×192 (rasio 2:1), bukan responsif: tiga angka besar (masuk, proses, hasil akhir) memakai plant hanggar itu. Teks tidak boleh lebih kecil dari yang masih terbaca di panel sekecil itu; tidak ada grafik rumit.
- Refresh otomatis `TV_REFRESH_SECONDS`; penanda "tidak terhubung" bila API mati, menampilkan data terakhir.
- Uji dengan viewport 384×192 di Playwright (K-01 sampai K-05 di `09-test-plan-e2e.md`).

## 9. Revisi Beranda dan videotron (10 Des 2026)

Sumber: `notes dashboard produksi.docx` dan jawaban client lewat WhatsApp (10 Des 2026). Pembanding tampilan: `docs/usulan-beranda/usulan-tampilan-beranda-opsi-a-b.pdf`. **Status: diimplementasikan, belum di-commit.** Tanpa migrasi baru.

Jawaban client yang dipakai:
- Panel **Pengiriman** (ITP dan SBI, tonase dan ritase) muncul di tab MSW, LFW, dan Gabungan, "seperti di gambar".
- **Bahan Baku MSW** = Fresh Waste + TPS 3R (TPS 3R masuk bahan baku MSW, dipakai untuk memastikan wilayah sudah memenuhi kapasitas). **Bahan Baku LFW** = kategori BAHAN BAKU LFW.
- Beranda hanya mengikuti **hari ini**; tanggal lain dicek lewat Laporan.
- Videotron (poin 4) belum dijawab client: dikerjakan sesuai **[Rekomendasi Claude]**, lihat di bawah.

Yang dibangun:
- **Tab MSW / LFW**: satu blok (Bahan Baku, Residu, Hasil Produksi) dan panel Pengiriman. Baris lama "Hasil Produksi (plant)" diganti.
- **Tab Gabungan** **[Keputusan Claude, client belum memilih A atau B]**: memakai Opsi A: tiga kartu gabungan bernama "Bahan Baku / Residu / Hasil Produksi MSW dan LFW", lalu blok MSW, blok LFW, dan satu panel Pengiriman (total ITP dan SBI). Menjadi Opsi B cukup dengan menghapus tiga kartu gabungan di `Beranda.jsx`. Kartu gabungan adalah penjumlahan blok MSW dan LFW.
- **Tab Penerimaan Wilayah** (tampilan Beranda, bukan filter plant, terbuka untuk semua peran termasuk Pelihat): Fresh Waste dan TPS 3R dipisah, per wilayah dan kecamatan, tonase dan ritase, persentase Fresh Waste per wilayah. Endpoint `GET /api/dashboard/regions` (`date_from`/`date_to`, bawaan hari ini).
- **API**: `GET /api/dashboard` mendapat `plants.msw` dan `plants.lfw` (`raw_material`, `residue`, `rdf`). Panel Pengiriman memakai `deliveries_by_offtaker` yang sudah ada; offtaker bernama INDOCEMENT ditampilkan "ITP", SOLUSI BANGUN "SBI", offtaker lain memakai namanya sendiri; ITP dan SBI selalu tampil walau 0.
- **Videotron** **[Rekomendasi Claude]**: `GET /api/tv/{layar}` kini hanya memuat penerimaan **Fresh Waste dan TPS 3R hari ini**, masing-masing total, ritase, dan rincian per wilayah (lima wilayah pertama, sisanya digabung "Lainnya" bila lebih dari enam). **Ketiga layar berisi sama** (data penerimaan tidak terikat hanggar); layar kontrol ikut. Kolom lama bahan baku/proses/hasil akhir dihapus dari respons.
- Tes: `TestDashboardPlantBlocks`, `TestDashboardRegions`, `TestTVScreensFiguresAndToken` (diperbarui), tes Beranda dan TVScreen di frontend.

## Dampak ke dokumen dan skema

- Migrasi baru (append-only): penanda kendaraan internal, `quality_trends`, `daily_notes`, kolom `plant` di dua tabel kategori.
- Perbarui `02`, `05`, `08`, `09` setelah rencana disetujui; tambah skenario uji H+5, riwayat, KPI pengemudi, catatan, quality trend, filter plant, dan layar 384×192.
