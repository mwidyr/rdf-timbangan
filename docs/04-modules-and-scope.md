# 04 — Modul dan cakupan

Mengikuti `QUO-2026-011` (15 modul, Rp 8.000.000; opsi percepatan 2 minggu Rp 10.000.000). Estimasi usaha internal sekitar 55–60 hari kerja untuk cakupan penuh; opsi percepatan hanya realistis dengan prioritas dan respons client yang cepat.

## Daftar modul

| # | Modul | Isi | Dokumen |
|---|---|---|---|
| 1 | Master Data Bertingkat | Wilayah → asal/kecamatan, kategori, tujuan, kendaraan, pengemudi, Line, lokasi; admin tambah/ubah lewat UI | `03-data-model.md` |
| 2 | Form Input Penerimaan, Produksi & Pengiriman | Dropdown terkontrol; netto, durasi, shift otomatis; No Struk, Nama Ekspenditur, Keterangan (255), status verifikasi | `03-data-model.md` |
| 3 | Impor Excel (Masa Transisi) | Template client, validasi ke master, pembersihan data, laporan baris gagal | `06-excel-import.md` |
| 4 | Dashboard Beranda | Kartu hari ini dan ringkasan per 3 shift | `05-dashboard-spec.md` |
| 5 | Dashboard Monitoring | KPI vs target, tren, efisiensi, ritase, kinerja shift, timbangan terbaru, filter | `05-dashboard-spec.md` |
| 6 | Stok per Lokasi | Stok per lokasi, saldo awal, pemindahan material | `03-data-model.md` |
| 7 | Pengaturan Target | Target harian, bulanan, ritase, hari operasi, efisiensi | `03-data-model.md` |
| 8 | Login & Manajemen Pengguna | Autentikasi, akun, profil | `02-roles-permissions.md` |
| 9 | Role & Hak Akses | Empat peran; Pelihat tanpa transaksi/unduh/salin | `02-roles-permissions.md` |
| 10 | Alur Izin Edit & Persetujuan | H / H+1 / permohonan berjenjang | `02-roles-permissions.md` |
| 11 | Audit Log | Siapa mengubah apa dan kapan, nilai lama/baru, filter, ekspor | `07-audit-and-export.md` |
| 12 | Ekspor & Laporan | Excel per periode; laporan dipisah per kategori produk | `07-audit-and-export.md` |
| 13 | Mode Videotron | Layar penuh, refresh otomatis, tanpa login, per hanggar | `05-dashboard-spec.md` |
| 14 | Instalasi Server Lokal & Serah Terima | Pasang di server plant, backup, dokumentasi | `DEPLOYMENT.md` |
| 15 | Pengujian & UAT | Uji menyeluruh bersama client | — |

> Rencana kerja rinci per milestone (M0–M10), kapan tiap tab hidup, dan opsi percepatan: `10-implementation-plan.md`. Peta tab dan isinya: `08-pages-and-navigation.md`. Kasus uji: `09-test-plan-e2e.md`.

## Urutan kerja yang disarankan

Urutan mengikuti ketergantungan data, supaya dashboard selalu ada isinya untuk dicoba:

1. **Fondasi**: login, peran (8, 9), kerangka audit log (11) karena semua tulis data harus lewat audit sejak awal.
2. **Master data** (1) dengan seed dari `docs/reference/dropdown-lists.md`.
3. **Form input** (2) dengan kolom turunan dan validasi.
4. **Impor Excel** (3) supaya data uji dan data transisi bisa masuk besar-besaran.
5. **Dashboard** Beranda dan Monitoring (4, 5) dengan Pengaturan Target (7) dan Stok (6).
6. **Alur izin edit** (10) di atas aturan peran dan audit yang sudah ada.
7. **Ekspor/laporan** (12), **mode videotron** (13).
8. **Server lokal dan serah terima** (14), lalu **UAT** (15).

## Definisi selesai per modul

- Endpoint dan UI berfungsi, validasi di server, izin peran ditegakkan di API.
- Semua perubahan data masuk `audit_logs`.
- Tes backend (`go test`) untuk aturan hitung dan izin; tes frontend untuk logika murni; build produksi lolos.
- Dokumen terkait di `docs/` diperbarui.

## Di luar cakupan

Integrasi alat timbang atau RFID, pembandingan otomatis status verifikasi, notifikasi email/WhatsApp, hosting, perangkat keras (server, jaringan, videotron), pelatihan, migrasi data selain impor Excel format template, maintenance setelah masa gratis 2 minggu (ditawarkan terpisah). Perubahan rumus efisiensi, peran, atau alur persetujuan setelah UAT dihitung terpisah.
