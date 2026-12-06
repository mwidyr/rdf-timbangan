# 03 — Model data

Status: **usulan**, diturunkan dari template Excel client. Tabel baru ditambahkan lewat migrasi append-only di `backend/migrations/`. Migrasi `001_init.sql` baru memuat `users` dan `audit_logs`.

Konvensi: nama tabel/kolom bahasa Inggris, berat disimpan dalam **kg** (integer atau numeric), waktu dalam `timestamptz`, tanggal transaksi dalam `date` zona Asia/Jakarta.

## Master data (dikelola admin lewat UI)

Seed awal dari `docs/reference/dropdown-lists.md`. Setiap master punya `id`, `name`, `is_active` (nonaktifkan, jangan hapus bila sudah dipakai transaksi), dan `sort_order`.

| Tabel | Isi | Catatan |
|---|---|---|
| `regions` | Wilayah: Jakarta Selatan/Timur/Utara/Barat/Pusat, UPST, Kepulauan Seribu, Pasar - Jakarta Barat | 8 nilai di template |
| `origins` | Asal sampah (kolom "Kecamatan" di Excel) | `region_id` → `regions`; `kind`: `kecamatan` / `tps3r` / `facility` (JRC, RDF Rorotan, TB Simatupang) / `blacklist`. 71 nilai di template |
| `receipt_categories` | Kategori penerimaan: Fresh Waste, TPS 3R, Produk, Bahan Baku PLTSA, Bahan Baku/Produk/Residu Rorotan, Wood Chip (TB Simatupang) | 8 nilai |
| `output_categories` | Kategori hasil produksi/pengiriman: RDF MSW, RDF LFW, RDF Fine, Residu, Humus Soil, Move Material, dst. | 32 nilai; kolom `flow`: `production` / `residue` / `dual_process` / `movement` (pengiriman **bukan** nilai `flow`: ditentukan oleh `locations.is_offtaker`). Klasifikasi awal adalah asumsi; admin dapat mengubahnya |
| `vehicle_types` | Compactor Besar/Kecil, Mercy, Typer Kecil/Besar | 5 nilai |
| `drivers` | Pengemudi | 31 nilai |
| `locations` | Lokasi tujuan/penyimpanan **dan tujuan pengiriman** dalam satu tabel, karena template memakai satu daftar "Lokasi Tujuan": Gudang Baru/Lama, SDB LFW, Zona Landfill, Bunker MSW, Area Parkir Albert, PLTSA, Rorotan, offtaker, dst. | 18 nilai di seed. `is_storage` menandai lokasi yang dihitung stoknya (6 lokasi di rekap produksi); `is_offtaker` menandai Indocement dan SBI, sehingga pengiriman = baris `outputs` ke lokasi ber-`is_offtaker`. `Zona Landfill` dan `Landfill (Zona)` ada ganda di template; keduanya disimpan apa adanya |
| `production_lines` | Line A, Line B | |
| `shifts` | Shift 1/2/3 beserta jam mulai/selesai | Konfigurasi, bukan input operator |

Pengelompokan `origins` → `regions` dipakai rekap "per wilayah". Pengelompokan dari rekap Excel sudah diekstrak ke `reference/wilayah-kecamatan.md` (termasuk temuan yang perlu dikonfirmasi); asal yang tidak ada di rekap (TPS 3R, PSLB 3, TB Simatupang) belum punya wilayah (`open-questions.md`, Q1).

## Transaksi

### `receipts` (penerimaan sampah)

Padanan sheet `Penerimaan` (19 kolom).

| Kolom | Asal di Excel | Catatan |
|---|---|---|
| `id` | | |
| `tx_date` | Tanggal | tanggal kalender; `Bulan` diturunkan |
| `shift` | Shift | **selalu diturunkan dari `time_in`** (1–3), tidak bisa diisi atau diubah manual |
| `category_id` | Kategori (`Jenis_Produk`) | dropdown |
| `vehicle_type_id` | Tipe Mobil | dropdown |
| `plate_no` | Plat Kendaraan | teks |
| `door_no` | No. Pintu | teks |
| `region_id`, `origin_id` | Wilayah Kota, Kecamatan | `origin` harus milik `region` |
| `time_in`, `time_out` | Masuk, Keluar | `timestamptz` |
| `gross_kg`, `tare_kg` | Berat Masuk, Berat Keluar | |
| `net_kg` | Netto | **turunan**: `gross_kg − tare_kg`, dihitung server |
| `duration_min` | Durasi | **turunan**: `time_out − time_in` |
| `note` | Keterangan | teks bebas, **maks. 255 karakter** |
| `location_id` | Lokasi Tujuan | dropdown |
| `operator_in`, `operator_out` | Nama Petugas IN/OUT | pengguna sistem atau teks |
| `verification_status` | (baru) | `belum_diverifikasi` / `benar` / `beda`, default `belum_diverifikasi` |
| `created_by`, `created_at`, `updated_at` | | |

### `outputs` (hasil produksi dan pengiriman)

Padanan sheet `Hasil Produksi & Pengiriman` (16 kolom). Satu tabel untuk produksi dan pengiriman karena template-nya satu sheet; jenisnya dibedakan oleh `output_categories.flow` dan `locations.is_offtaker`.

| Kolom | Asal di Excel | Catatan |
|---|---|---|
| `tx_date`, `shift` | Tanggal, Shift | seperti `receipts` (turunan dari `time_in`) |
| `category_id` | Kategori (`Jenis_Produk`) | dropdown |
| `plate_no`, `driver_id` | Plat Kendaraan, Pengemudi | |
| `location_id` | Lokasi Tujuan | dropdown; menentukan lokasi stok dan offtaker |
| `time_in`, `time_out`, `duration_min` | Masuk, Keluar, Durasi | durasi turunan |
| `gross_kg`, `tare_kg`, `net_kg` | Berat Masuk, Berat Keluar, Netto | netto turunan |
| `line_id` | Line | Line A / Line B |
| `operator_in`, `operator_out` | Nama Petugas IN/OUT | |
| `receipt_no` | No Struk | teks (pengiriman) |
| `shipper_name` | Nama Ekspenditur | teks (pengiriman) |
| `note` | | teks bebas, maks. 255 |
| `verification_status` | (baru) | seperti `receipts` |

Klasifikasi `flow` per kategori (usulan, perlu dikonfirmasi): `production` (RDF MSW, RDF LFW, RDF Fine/Medium/Coarse, Product Metso, Hasil Metso, Fine MSW, LFW Coarse, Bahan Baku LFW, Pengepokan PLTSA, Produk Rorotan, Fine Rorotan, P11/P14 RDF Fine, Wood Chip), `residue` (Residu MSW/LFW incombust, ke zona landfill, Humus Soil, Residu PLTSA, Manual Sorting, Sun Dry Bay), `movement` (Move Material ...), dual proses (MSW/LFW/Fine Dual Proses). Pengiriman = baris dengan `location.is_offtaker = true`.

## Alur izin edit dan audit

- `edit_requests`: lihat `02-roles-permissions.md`. Kolom inti: `entity`, `entity_id`, `requested_by`, `reason`, `status`, `spv_decision_by/at`, `manager_decision_by/at`.
- `audit_logs` (sudah di `001_init.sql`): `occurred_at`, `user_id`, `action`, `entity`, `entity_id`, `old_values` (JSONB), `new_values` (JSONB), `reason`. **Append-only**: tidak ada endpoint update/delete untuk tabel ini.

## Target dan stok

- `targets`: target per periode dan jenis (target MSW/LFW harian, target bulanan sampah masuk/RDF diproduksi/RDF terkirim, hari operasi, target ritase, target kendaraan masuk, target efisiensi). Angka di mockup deck hanyalah contoh; admin mengisi lewat halaman Pengaturan Target.
- `stock_opening_balances`: saldo awal per lokasi pada tanggal tertentu.
- **Stok per lokasi** dihitung, bukan disimpan: saldo awal + penjumlahan netto transaksi dengan lokasi itu sebagai tujuan, sesuai logika sheet `summary produksi (daily)` (blok STORAGE: Gudang Baru, Gudang Lama, PLTSA, SDB LFW, Rorotan, Area Parkir Albert). Client memilih input manual seperti contoh Excel. **Pengurang stok** (pengiriman keluar dari gudang, pemindahan antar lokasi) belum jelas karena template tidak punya "lokasi asal"; lihat `open-questions.md`.

## Kolom turunan (aturan)

| Nilai | Aturan |
|---|---|
| Shift | Dari `time_in` di zona Asia/Jakarta: 08:00–15:59 → Shift 1, 16:00–23:59 → Shift 2, 00:00–07:59 → Shift 3. Tanggal kalender sama |
| `net_kg` | `gross_kg − tare_kg`; harus > 0 atau ditandai |
| `duration_min` | `time_out − time_in`; `time_out ≥ time_in` |
| Ton | `kg ÷ 1000`, 2 desimal di tampilan |
| Ritase | Jumlah baris transaksi |

## Validasi input

- Nilai dropdown harus ada dan aktif di master; tolak spasi berlebih dan karakter tambahan (slide 28).
- `origin` harus milik `region` yang dipilih.
- `time_out ≥ time_in`; berat tidak negatif; `net_kg` tidak negatif.
- `note` ≤ 255 karakter.
- Plat kendaraan dinormalisasi (huruf besar, spasi tunggal).
