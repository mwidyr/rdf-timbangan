# RDF Plant Bantargebang — Dashboard Timbangan

Sistem pencatatan dan dashboard monitoring timbangan untuk **LM & RDF Plant Bantargebang** (UPST, Dinas Lingkungan Hidup DKI Jakarta). Menggantikan alur manual: scan RFID di timbangan → salin ke spreadsheet → rekap.

Dikerjakan untuk **DEA Global** (quotation `QUO-2026-011`). Server dipasang **lokal di plant**, diakses lewat LAN oleh PC kantor dan dua videotron (hanggar sampah lama dan sampah baru).

## Yang dilakukan sistem

- **Input** transaksi lewat UI: penerimaan sampah, hasil produksi, pengiriman RDF ke offtaker. Netto, durasi, dan shift dihitung otomatis.
- **Dashboard**: Beranda (ringkasan hari ini per shift) dan Monitoring (KPI vs target, tren, efisiensi, stok per lokasi, timbangan terbaru).
- **Master data** (wilayah, kecamatan/asal, kategori, tujuan, pengemudi, dll.) yang bisa dikelola admin lewat UI.
- **Impor Excel** dari template client untuk masa transisi.
- **Peran dan izin edit** berjenjang (Pengawas / SPV / Anggota + Pelihat), dengan permohonan edit bila lewat batas waktu.
- **Audit log** semua perubahan, **ekspor** Excel, dan **mode videotron**.

Tidak ada integrasi ke alat timbang atau RFID: semua data masuk lewat UI atau impor Excel.

**Tujuan akhir:** sistem berjalan end-to-end di server plant dengan semua tab sidebar berfungsi dan semua kasus di `docs/09-test-plan-e2e.md` lolos. Urutan kerja: `docs/10-implementation-plan.md`.

## Stack

| Bagian | Teknologi |
|---|---|
| Backend | Go 1.22, chi, pgx; migrasi SQL di-embed ke binary |
| Database | PostgreSQL 16 |
| Frontend | React 18, Vite, react-router, axios |
| Deploy | Docker Compose; nginx menyajikan build React dan mem-proxy `/api` |

Pola yang sama dengan project Ralulu Hub, supaya cara kerja dan deploy tetap familiar.

## Struktur repo

```
backend/         API Go (cmd/api, internal/server|config|db|handlers|auth|store|timeutil, migrasi di backend/migrations)
frontend/        React + Vite (Dockerfile = dev, Dockerfile.prod = nginx)
scripts/         deploy.sh (pull/build/restart), backup_db.sh
docs/            spesifikasi dan keputusan (mulai dari docs/00-overview.md)
docker-compose.yml        stack development
docker-compose.prod.yml   stack server plant
.env.example              template konfigurasi production
CLAUDE.md                 panduan untuk Claude Code di repo ini
```

## Menjalankan untuk development

```bash
docker compose up --build
# Frontend  http://localhost:5173
# API       http://localhost:8080/api/health
```

Atau tanpa Docker (butuh Postgres sendiri):

```bash
# backend
cd backend && DATABASE_URL=postgres://postgres:postgres@localhost:5432/timbangan?sslmode=disable go run ./cmd/api
# frontend
cd frontend && npm install && npm run dev
```

Tes: `cd backend && go test ./...` dan `cd frontend && npm test`.

## Deploy ke server

```bash
cp .env.example .env          # isi password dan JWT_SECRET asli, sekali saja
./scripts/deploy.sh pull      # git pull + build + start (update normal)
./scripts/deploy.sh build     # build dari file lokal tanpa git pull
./scripts/deploy.sh restart   # hanya restart tanpa build (setelah build manual / ubah .env)
```

Panduan lengkap, cron backup, dan restore: [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md).

## Dokumentasi

| Dokumen | Isi |
|---|---|
| [`docs/00-overview.md`](docs/00-overview.md) | Tujuan, alur data, istilah, keputusan utama |
| [`docs/01-client-requirements.md`](docs/01-client-requirements.md) | Sumber dokumen client dan jawaban client |
| [`docs/02-roles-permissions.md`](docs/02-roles-permissions.md) | Peran, hak akses, alur izin edit H / H+1 |
| [`docs/03-data-model.md`](docs/03-data-model.md) | Master data, transaksi, kolom turunan, stok |
| [`docs/04-modules-and-scope.md`](docs/04-modules-and-scope.md) | 15 modul sesuai quotation, urutan kerja, di luar cakupan |
| [`docs/05-dashboard-spec.md`](docs/05-dashboard-spec.md) | Spesifikasi Beranda, Monitoring, filter, mode videotron |
| [`docs/06-excel-import.md`](docs/06-excel-import.md) | Impor Excel template client dan aturan validasi |
| [`docs/07-audit-and-export.md`](docs/07-audit-and-export.md) | Audit log, ekspor, laporan per kategori |
| [`docs/11-end-to-end-flow.md`](docs/11-end-to-end-flow.md) | Alur input → validasi → audit → dashboard, mesin status izin edit, penelusuran angka |
| [`docs/08-pages-and-navigation.md`](docs/08-pages-and-navigation.md) | Semua tab sidebar: isi, peran, perilaku bersama |
| [`docs/09-test-plan-e2e.md`](docs/09-test-plan-e2e.md) | Rencana uji end-to-end dan checklist UAT |
| [`docs/10-implementation-plan.md`](docs/10-implementation-plan.md) | Rencana implementasi per milestone (M0–M10) |
| [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) | Instalasi server lokal, script deploy, backup |
| [`docs/open-questions.md`](docs/open-questions.md) | Pertanyaan terbuka dan asumsi yang perlu dikonfirmasi |
| [`docs/reference/dropdown-lists.md`](docs/reference/dropdown-lists.md) | Daftar dropdown dari template client (seed master data) |
| [`docs/reference/wilayah-kecamatan.md`](docs/reference/wilayah-kecamatan.md) | Pengelompokan wilayah → kecamatan dan produk per offtaker dari rekap Excel |
| [`docs/reference/images/`](docs/reference/images/README.md) | Gambar referensi dari client (mockup, alur, template) |
