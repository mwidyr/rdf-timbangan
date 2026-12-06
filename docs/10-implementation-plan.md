# 10 — Rencana implementasi

Tujuan akhir: sistem yang **berjalan end-to-end di server plant** — operator menginput lewat UI, data tervalidasi dan tercatat di audit, dashboard dan videotron ter-update otomatis, laporan dan ekspor tersedia, dan **semua tab di sidebar bisa dipilih dan berfungsi**. Cakupan mengikuti `QUO-2026-011` (15 modul).

Dokumen ini adalah urutan kerja. Spesifikasi ada di `02`–`08`, kasus uji di `09-test-plan-e2e.md`, pertanyaan yang masih menunggu client di `open-questions.md`.

## Status pengerjaan

Diperbarui setiap milestone selesai. "Selesai" berarti skenario terkait di `09-test-plan-e2e.md` otomatis hijau **dan** alurnya sudah dicoba di stack Docker lewat nginx.

| Milestone | Status | Catatan |
|---|---|---|
| M0 Fondasi | Selesai | Login, 4 peran, `WithAudit`, trigger audit append-only, `timeutil` (shift), kerangka UI dengan semua tab dan guard rute per peran |
| M1 Master data | Selesai | 8 jenis master, seed dari template client (8 wilayah, 71 asal, dst.), halaman Master Data |
| M2 Input dan daftar transaksi | Selesai | Penerimaan, Produksi, Pengiriman, Timbangan (gabungan); netto/durasi/shift di server; aturan izin edit H/H+1 di backend; verifikasi manual |
| M3 Impor Excel | Selesai | Pratinjau → pemetaan nilai → konfirmasi; anti-duplikat; laporan CSV; diuji pada template asli client yang diisi. Menemukan dan memperbaiki batas upload nginx 1 MB |
| M4 Dashboard | Selesai | `GET /api/dashboard` satu query set untuk Beranda dan Monitoring; filter lengkap; tren harian/mingguan/bulanan/tahunan |
| M5 Stok dan Target | Selesai | Tab Stok (stok per lokasi, saldo awal), Pengaturan → Target (per bulan), target tersambung ke KPI/ritase/kendaraan/efisiensi/progres produksi, blok stok di Monitoring. Stok belum dikurangi pengeluaran (Q2) |
| M6 Izin edit dan persetujuan | Selesai | Alur Anggota → SPV → Pengawas dan SPV → Pengawas; izin sekali pakai 24 jam (asumsi Q3); tab Menunggu Persetujuan dengan lencana; tombol di tiga tab transaksi; semua langkah masuk audit log |
| M7 Audit log, ekspor, laporan | Selesai | Halaman Audit Log (filter, selisih nilai, ekspor) termasuk jejak M6; ekspor Excel streaming untuk Penerimaan, Produksi, Pengiriman; tab Laporan per kategori (angka = dashboard); setiap ekspor tercatat |
| M8 Videotron | Selesai (uji di stack Docker/nginx dan panel asli belum) | Tiga layar `/tv/lama`, `/tv/baru`, `/tv/kontrol` 384×192 px dengan token read-only, halaman Pengaturan → Layar Videotron (tautan, tes, ganti token); lihat `12-perubahan-masukan-client-des-2026.md` bagian 8 |
| M9 Server lokal dan serah terima | Sebagian | `deploy.sh`, backup/restore, dan bootstrap akun admin sudah diuji di Docker lokal; belum dicoba di server plant |
| M10 E2E menyeluruh dan UAT | Belum | Playwright belum dipasang; pengujian saat ini: unit, database, API, dan komponen React |
| M11 Masukan client Des 2026 | Rencana | Riwayat per transaksi, batas H+5, KPI pengemudi, data lama LFW, Quality Trend, filter Plant, Catatan Harian, layar 384×192. Lihat `12-perubahan-masukan-client-des-2026.md` |

Cakupan uji saat ini: backend 109 tes (unit, database, API; 2 tes tambahan memakai template asli client dan hanya jalan bila `IMPORT_TEMPLATE_PATH` diisi) dan frontend 141 tes (helper, guard rute, halaman master, transaksi, impor, dashboard, stok, target, persetujuan, audit log, laporan, dan unduhan). Aturan kritis diuji dengan uji mutasi: merusak jendela edit, rumus netto, atau deteksi duplikat impor membuat tes gagal.

## Prinsip

1. **Irisan vertikal.** Setiap milestone menghasilkan sesuatu yang dapat dipakai dari UI sampai database, bukan lapisan setengah jadi.
2. **Audit dan izin sejak awal.** Setiap penulisan data lewat satu helper yang menulis perubahan **dan** audit dalam satu transaksi, dan setiap endpoint punya pemeriksaan peran. Menambahnya belakangan hampir pasti ada yang terlewat.
3. **Server yang menghitung.** Netto, durasi, shift, dan semua agregat dihitung di backend; frontend hanya menampilkan.
4. **Satu sumber angka.** Dashboard, tabel, laporan, dan ekspor memakai query agregat yang sama.
5. **Selalu bisa dicoba.** Data seed (`scripts/seed_demo.sql`) tersedia sejak M0 supaya dashboard punya isi di setiap milestone.
6. **Tes ikut modul.** Skenario di `09` untuk modul itu ditulis dan hijau sebelum milestone dianggap selesai.

## Konvensi teknis (ditetapkan di M0)

| Hal | Keputusan |
|---|---|
| Rute API | `/api/...`; satu file handler per modul di `backend/internal/handlers/` |
| Auth | Login username + password, token JWT; middleware memuat pengguna dan peran; helper `RequireRole(...)` per rute |
| Penulisan data | `store.WithAudit(ctx, tx, entry, fn)`: menjalankan perubahan dan insert `audit_logs` dalam satu transaksi |
| Respons error | JSON `{ "error": "pesan", "field": "nama_kolom" }` dengan status 400/403/404/409/422 yang konsisten |
| Daftar | Paginasi di server (`page`, `page_size`), `sort`, filter lewat query string |
| Waktu | `timestamptz` di database; konversi tanggal/shift selalu lewat satu paket `timeutil` (zona Asia/Jakarta) |
| Migrasi | `NNN_nama.sql`, append-only; diuji dari database kosong |
| Frontend | Satu `api.js`; halaman per tab di `src/pages/`; komponen tabel/form/filter dipakai ulang |
| Teks UI | Bahasa Indonesia, dikumpulkan di satu berkas |

## Milestone

Estimasi hari kerja penuh untuk cakupan quotation. Total ≈ **60 hari** (sekitar 55 bila banyak komponen dipakai ulang dari Ralulu Hub: login, ekspor Excel, tabel).

### M0 — Fondasi (5 hari) · modul 8, 9, 11 (kerangka)
- Login, token, profil, ganti password; empat peran dan helper `RequireRole`.
- `store.WithAudit` dan `audit_logs` sudah dipakai oleh semua penulisan berikutnya.
- Kerangka UI: layout, sidebar dengan **seluruh 8 tab + sub-halaman yang bisa dipilih**, guard rute per peran, halaman placeholder fungsional untuk tab yang belum jadi (menampilkan "dalam pengerjaan" hanya selama pengembangan; **tidak boleh tersisa saat rilis**).
- `scripts/seed_demo.sql`, folder `e2e/` dengan Playwright, tes login dan navigasi.
- Paket `timeutil` (shift, tanggal kalender, zona waktu) dengan tes batas D-01…D-09.
- **Selesai bila:** A-01…A-07 hijau; semua tab terbuka untuk peran yang berhak.

### M1 — Master data (5 hari) · modul 1
- Tabel dan CRUD: wilayah, asal (bertingkat ke wilayah, tipe `kecamatan`/`tps3r`/`facility`/`blacklist`), kategori penerimaan, kategori produksi (dengan `flow`), tipe kendaraan, pengemudi, lokasi & tujuan (satu tabel `locations` dengan penanda stok dan offtaker), Line.
- Seed dari `docs/reference/dropdown-lists.md` dengan normalisasi (ejaan ganda, spasi).
- Halaman Pengaturan → Master Data; nonaktifkan, bukan hapus, bila sudah dipakai.
- **Selesai bila:** B-01…B-07 hijau. Seed wilayah→asal dari `reference/wilayah-kecamatan.md`; sisa yang belum terpetakan menunggu Q1.

### M2 — Input dan daftar transaksi (9 hari) · modul 2
- Tabel `receipts` dan `outputs`; endpoint tambah/ubah/hapus/daftar/detail dengan validasi dan kolom turunan di server.
- Tab **Penerimaan Sampah**, **Produksi**, **Pengiriman**, dan **Timbangan** (gabungan hanya-baca), masing-masing dengan filter, ringkasan, form, status verifikasi.
- Dropdown bertingkat wilayah→asal; field `Keterangan` maks. 255 karakter; No Struk dan Nama Ekspenditur di Pengiriman.
- Aturan izin edit versi sederhana (Anggota hanya H) dipasang di sini agar aturan lengkap M6 tinggal memperluas.
- **Selesai bila:** C-01…C-13 dan D-01…D-09 hijau.

### M3 — Impor Excel (4 hari) · modul 3
- Parser template (baca dengan nama kolom di baris 11), normalisasi tanggal/jam, pratinjau, pemetaan nilai tak dikenal, konfirmasi dalam satu transaksi, laporan baris gagal, `import_batch_id`, anti-duplikat dan hash file.
- Halaman Pengaturan → Impor Excel dan tombol Impor di tab Penerimaan/Produksi/Pengiriman.
- **Selesai bila:** G-01…G-12 hijau. Butuh contoh file terisi dari client (lihat risiko).

### M4 — Dashboard Beranda dan Monitoring (10 hari) · modul 4, 5
- Query agregat tunggal (per tanggal, shift, kategori, wilayah/asal, offtaker, Line) dan endpoint dashboard.
- Beranda: 4 kartu + ringkasan 3 shift. Monitoring: KPI vs target, tiga tren, efisiensi, ritase, kinerja shift, timbangan terbaru, kendaraan masuk, ringkasan produksi, ringkasan per wilayah/kecamatan.
- Filter lengkap, tampilan harian/mingguan/bulanan/tahunan; state kosong, loading, error.
- **Selesai bila:** H-01…H-10 hijau dan angka cocok dengan seed.

### M5 — Stok dan Target (4 hari) · modul 6, 7
- Saldo awal, stok per lokasi, pemindahan material (keputusan Q2 menentukan pengurang stok); tab **Stok**.
- Pengaturan Target dan penyambungan ke kartu KPI, efisiensi, ritase.
- **Selesai bila:** I-01…I-04 dan H-07 hijau.

### M6 — Izin edit dan persetujuan (6 hari) · modul 10
- `edit_requests`, alur Anggota → SPV → Pengawas dan SPV → Pengawas, jendela edit, kedaluwarsa, penegakan di backend untuk semua kombinasi peran × hari.
- Tab **Menunggu Persetujuan**: inbox, permohonan saya, keputusan dengan alasan, lencana.
- **Selesai bila:** E-01…E-14 hijau (Q3 menentukan jendela edit).

### M7 — Audit log, ekspor, dan laporan (6 hari) · modul 11, 12
- Halaman Audit Log (filter, detail selisih, ekspor); trigger/penjaga append-only.
- Ekspor Excel streaming untuk semua daftar; tab **Laporan** (penerimaan, produksi, pengiriman per kategori produk, semua periode).
- **Selesai bila:** F-01…F-08 dan J-01…J-06 hijau; angka laporan = dashboard.

### M8 — Mode videotron (2 hari) · modul 13
- `/tv/lama` dan `/tv/baru`: tanpa login, token tertutup read-only, layar penuh, refresh otomatis, penanda "terakhir diperbarui" dan "tidak terhubung".
- **Selesai bila:** K-01…K-05 hijau; dicoba di layar besar.

### M9 — Server lokal dan serah terima (3 hari) · modul 14
- Pasang di server plant dengan `deploy.sh`, `.env`, firewall LAN, cron backup, uji restore, uji mati-hidup listrik.
- Dokumentasi penggunaan singkat untuk tiap peran; `DEPLOYMENT.md` diperbarui dengan langkah buat akun admin pertama.
- **Selesai bila:** L-01…L-06 lolos di server sungguhan.

### M10 — E2E menyeluruh dan UAT (6 hari) · modul 15
- Seluruh skenario `09` dijalankan; celah diperbaiki; uji beban H-10 dan J-04.
- UAT bersama client memakai checklist `09`; temuan dicatat dan dikerjakan; go-live.
- **Selesai bila:** semua skenario lolos dan client menandatangani UAT.

## Ketergantungan

```
M0 ─ M1 ─ M2 ─┬─ M3
              ├─ M4 ─ M5 ─ M8
              ├─ M6
              └─ M7
                         └──→ M9 ─ M10
```

M3, M6, dan M7 bisa digeser urutannya setelah M2 selama M0 (audit, izin) sudah ada. M4 dan M5 butuh data dari M2/M3 untuk bermakna.

## Pembagian per tab (kapan setiap tab hidup)

| Tab | Mulai berfungsi |
|---|---|
| Beranda, Monitoring | M4 (kerangka kosong sejak M0) |
| Penerimaan Sampah, Produksi, Pengiriman, Timbangan | M2 |
| Stok | M5 |
| Laporan | M7 |
| Menunggu Persetujuan | M6 |
| Pengaturan: Master Data | M1 |
| Pengaturan: Target | M5 |
| Pengaturan: Pengguna, Profil | M0 |
| Pengaturan: Impor Excel | M3 |
| Pengaturan: Audit Log | M7 |
| Pengaturan: Layar Videotron, `/tv/*` | M8 |

## Opsi percepatan (2 minggu)

Quotation menawarkan opsi selesai dalam 2 minggu. Estimasi kerja penuh ±60 hari, jadi 10 hari kerja hanya mungkin dengan kombinasi:

- **Paralel** (Claude Code + anti-slop) dan **pemakaian ulang komponen** dari Ralulu Hub (login, ekspor Excel, tabel, filter).
- **Kunci keputusan di awal**: jawaban Q1–Q10 sebelum M2, supaya tidak ada pengerjaan ulang.
- **Urutan prioritas bila waktu habis** (tidak ada yang dihapus dari cakupan, hanya urutan): M0 → M1 → M2 → M4 → M3 → M7 → M5 → M6 → M8 → M9 → M10.
- Sampaikan risiko ini ke client bersama syarat respons tepat waktu (butir 7 di quotation) dan jadikan UAT bertahap per milestone.

Bila setelah M2 ternyata jadwal tidak terkejar, jangan memangkas validasi, izin, atau audit; geser modul dengan ketergantungan paling rendah (M8, M6) dan komunikasikan.

## Risiko dan penanganan

| Risiko | Penanganan |
|---|---|
| Pertanyaan Q1–Q10 belum dijawab | Tetapkan asumsi (`open-questions.md`), implementasikan di balik konfigurasi/konstanta tunggal agar murah diubah |
| Tidak ada contoh file Excel terisi | Minta sebelum M3; sementara bangun fixture buatan dengan pola template |
| Performa agregat saat data besar | Indeks `(tx_date, shift_id, category_id)`, uji beban H-10 di M4, pertimbangkan tabel ringkasan harian bila perlu |
| Aturan izin edit salah tafsir | Tunjukkan matriks di `02` ke client sebelum M6; uji semua kombinasi |
| Server plant tidak sesuai harapan | Spesifikasi diminta sebelum M9; `deploy.sh` mendukung build di luar server |
| Larangan salin/screenshot Pelihat | Sampaikan batas teknis web sejak awal |

## Definisi selesai (per milestone dan rilis)

- Fitur berfungsi dari UI sampai database, validasi di server, izin ditegakkan di API.
- Setiap penulisan data tercatat di audit dalam transaksi yang sama.
- Skenario `09` milestone itu otomatis hijau; `go vet`, `go test`, `npm test`, `npm run build` bersih.
- Dokumen terkait diperbarui; tidak ada halaman placeholder yang tersisa.
- **Rilis:** semua skenario A–L lolos, UAT ditandatangani, backup dan restore terbukti di server plant, `DEPLOYMENT.md` mutakhir.
