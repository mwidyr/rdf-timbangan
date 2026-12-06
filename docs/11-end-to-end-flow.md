# 11 — Alur end-to-end: dari input sampai dashboard

Dokumen ini menyatukan seluruh perjalanan satu data: dari kejadian di timbangan, diinput, divalidasi, disimpan dan diaudit, diedit atau dikoreksi, sampai muncul di dashboard, laporan, ekspor, dan videotron. Setiap angka di dashboard dapat ditelusuri ke kolom input lewat tabel di bagian 5.

Gambar referensi ada di `reference/images/` (indeks di `reference/images/README.md`).

## 1. Gambaran besar

```mermaid
flowchart LR
    A["Kendaraan di jembatan timbang<br/>scan RFID, berat masuk dan keluar"] --> B["Operator menginput di UI<br/>atau admin impor Excel"]
    B --> C["API: validasi dan hitung<br/>netto, durasi, shift"]
    C --> D[("PostgreSQL<br/>receipts / outputs")]
    C --> E[("audit_logs<br/>transaksi yang sama")]
    D --> F["Query agregat tunggal<br/>per tanggal, shift, kategori, wilayah, offtaker, Line"]
    F --> G["Beranda dan Monitoring"]
    F --> H["Laporan dan ekspor Excel"]
    F --> I["Layar videotron<br/>hanggar lama dan baru"]
    D --> J["Stok per lokasi"]
    J --> G
```

Konteks proses fisik: gambar `alur-pengolahan-msw.png` dan `alur-pengolahan-lfw.png`. Sistem tidak membaca alat timbang; data lahir di langkah "operator menginput".

## 2. Alur input satu transaksi

```mermaid
sequenceDiagram
    actor Op as Operator (Admin Timbangan)
    participant UI as Frontend
    participant API as Backend
    participant DB as PostgreSQL
    Op->>UI: Isi form (dropdown, jam, berat)
    UI->>API: POST /api/receipts (atau /outputs)
    API->>API: Cek token, peran, dan batas tanggal
    API->>API: Validasi master, asal milik wilayah, jam, berat, keterangan maks. 255
    API->>API: Hitung netto, durasi, shift dari jam masuk (Asia/Jakarta)
    API->>DB: BEGIN
    API->>DB: INSERT transaksi
    API->>DB: INSERT audit_logs (create, nilai baru)
    API->>DB: COMMIT
    API-->>UI: 201 + transaksi lengkap (netto, durasi, shift terhitung)
    UI-->>Op: Tampil di daftar; dashboard ikut berubah pada refresh berikutnya
```

Aturan yang berlaku di langkah ini (rujukan): validasi `03-data-model.md`, shift dan netto `CLAUDE.md`, izin `02-roles-permissions.md`. Jika validasi gagal, tidak ada data dan tidak ada audit (rollback penuh).

## 3. Alur koreksi: izin edit dan persetujuan

Diagram asli client: `reference/images/alur-izin-edit.png`.

![Alur izin edit dari client](reference/images/alur-izin-edit.png)

Versi mesin status untuk implementasi:

```mermaid
stateDiagram-v2
    [*] --> LangsungEdit: Pengawas, atau SPV sampai H+1, atau Anggota di H
    [*] --> MenungguSPV: Anggota H+1 sampai H+5 (setelah H+5 tidak bisa)
    [*] --> MenungguPengawas: SPV lewat H+1
    MenungguSPV --> MenungguPengawas: SPV setuju
    MenungguSPV --> Ditolak: SPV tolak
    MenungguPengawas --> Disetujui: Pengawas setuju
    MenungguPengawas --> Ditolak: Pengawas tolak
    Disetujui --> Selesai: pemohon mengedit dalam jendela edit
    Disetujui --> Kedaluwarsa: jendela edit habis tanpa edit
    LangsungEdit --> Selesai: edit tersimpan
    Ditolak --> [*]
    Selesai --> [*]
    Kedaluwarsa --> [*]
```

Setiap transisi dan setiap edit menulis `audit_logs` (aksi `approve`, `reject`, `update`) dengan alasan. Matriks peran dan catatan implementasi: `02-roles-permissions.md`. Skenario uji: E-01…E-14 di `09-test-plan-e2e.md`.

## 4. Alur impor Excel (masa transisi)

```mermaid
flowchart TD
    A["Admin unggah template .xlsx"] --> B["Baca header baris 11,<br/>abaikan baris kosong"]
    B --> C["Normalisasi nilai dan tanggal/jam"]
    C --> D{"Semua nilai dikenal<br/>dan valid?"}
    D -- "Ya" --> F["Pratinjau: jumlah baris, contoh"]
    D -- "Sebagian tidak" --> E["Pemetaan nilai atau tambah master,<br/>atau unduh laporan baris gagal"]
    E --> C
    F --> G{"Admin konfirmasi?"}
    G -- "Tidak" --> X["Batal, tanpa data masuk"]
    G -- "Ya" --> H["Simpan baris valid dalam 1 transaksi<br/>import_batch_id, anti-duplikat"]
    H --> I["Audit: 1 entri batch + jumlah baris"]
    I --> J["Data tampil di daftar dan dashboard"]
```

Detail aturan: `06-excel-import.md`. Skenario uji: G-01…G-12.

## 5. Penelusuran angka dashboard ke data input

Semua angka dihitung dari `receipts` dan `outputs` oleh satu query agregat. Kolom "Asal di Excel" menunjukkan rumus rekap client yang digantikan (dari rumus sheet `summary ...` di template). Gambar rekapnya: `template-existing-summary-produksi.png`, `template-existing-fresh-waste.png`, `template-existing-summary-pengiriman.png`.

Filter yang berlaku untuk semua baris: tanggal/periode (harian, mingguan, bulanan, tahunan), shift, kategori, asal/kecamatan, offtaker, Line.

| Tampilan | Angka | Rumus | Sumber data | Asal di Excel |
|---|---|---|---|---|
| Beranda, Monitoring | Fresh Waste (ton) | Σ `net_kg` ÷ 1000 | `receipts`, kategori = Fresh Waste, `tx_date` | `SUMIFS(Penerimaan!O, kategori="Fresh Waste", tanggal)/1000` |
| Beranda, Monitoring | Ritase Fresh Waste | Jumlah baris | `receipts`, kategori = Fresh Waste | `COUNTIFS(Penerimaan!D, "Fresh Waste", tanggal)` |
| Monitoring, Penerimaan | Tonase dan ritase per wilayah dan kecamatan | Seperti di atas, dikelompokkan `region`, `origin` | `receipts` + master wilayah→asal (`reference/wilayah-kecamatan.md`) | `SUMIFS(... Penerimaan!H, Penerimaan!I ...)` |
| Monitoring | % tonase per wilayah | Tonase wilayah ÷ total Fresh Waste | `receipts` | `G37/$C$5` dst. |
| Beranda, Monitoring | RDF MSW diproduksi (ton) | Σ `net_kg` ÷ 1000 | `outputs`, kategori = RDF MSW | Sheet `summary produksi`, baris "RDF MSW" |
| Beranda, Monitoring | RDF LFW diproduksi (ton) | idem | `outputs`, kategori = RDF LFW | Baris "RDF LFW" |
| Monitoring | Progres produksi terhadap target | RDF harian ÷ target harian | `outputs` + `targets` | `55,60% = (129,77 + 148,21) ÷ 500` pada rekap contoh |
| Monitoring | Residu (incombust, ke zona landfill, humus soil), dual proses | Σ per kategori `flow` | `outputs` | Baris Residu dan "Dual Proses" di rekap produksi |
| Beranda, Monitoring | RDF terkirim (ton) | Σ `net_kg` ÷ 1000 | `outputs`, tujuan bertanda offtaker | `SUMIFS('Hasil Produksi & Pengiriman'!M, tujuan, shift, produk, tanggal)` |
| Monitoring, Pengiriman | Tonase dan ritase per offtaker dan produk | Dikelompokkan `location`, `category`, shift | `outputs` | Sheet `summary delivery` (Indocement 8 produk, SBI 5 produk) |
| Monitoring, Stok | Stok per lokasi | Saldo awal + Σ masuk per lokasi (± pemindahan; lihat Q2) | `stock_opening_balances`, `outputs`, `receipts` | Blok STORAGE di rekap produksi |
| Monitoring | Sampah Masuk (KPI) | Σ `net_kg` ÷ 1000 kategori yang dihitung sampah masuk | `receipts` | Asumsi, lihat Q11 |
| Monitoring | Efisiensi produksi | (RDF MSW + RDF LFW) ÷ Sampah Masuk × 100 | `outputs`, `receipts`, `targets` | Rumus rekomendasi (belum ada rumus client) |
| Monitoring | Hari operasi (x / y) | Jumlah `tx_date` berbeda yang punya transaksi ÷ hari operasi target bulan itu | `receipts`, `outputs`, `targets` | Tidak ada di Excel |
| Monitoring | Ritase harian, kendaraan masuk | Jumlah baris transaksi hari berjalan ÷ target | `receipts` (+ `outputs`), `targets` | `COUNTIFS` pada rekap |
| Monitoring | Kinerja per shift (% kinerja) | Belum didefinisikan | `receipts`, `outputs` | Lihat Q12 |
| Monitoring, Timbangan | Timbangan terbaru | Baris terbaru gabungan, diurutkan `time_in` | `receipts` ∪ `outputs` | Tidak ada di Excel |

Konversi satuan: kg ÷ 1000 dengan 2 desimal di tampilan; penjumlahan dilakukan pada kg lalu dibulatkan sekali, supaya kartu, tabel, dan laporan tidak selisih.

**Contoh uji dari rekap client:** pada rekap produksi contoh, RDF MSW Shift 1 = 129,77 ton, Shift 2 = 148,21 ton, target MSW = 500 → progres 55,60%. Skenario H-01 memakai angka seperti ini sebagai angka harapan.

## 6. Dari dashboard ke layar lain

- **Laporan/ekspor** memakai query yang sama dengan dashboard; angka harus identik untuk filter yang sama (H-05, J-03).
- **Videotron** (`/tv/lama`, `/tv/baru`) membaca endpoint agregat yang sama dalam mode read-only, dan menyegarkan diri sesuai `TV_REFRESH_SECONDS`.
- **Stok** diperbarui setiap ada transaksi dengan lokasi terkait atau perubahan saldo awal.

## 7. Satu data, dari awal sampai akhir (contoh)

1. 14:20 truk Compactor Besar dari Kecamatan Cengkareng (Jakarta Barat) masuk; operator mengisi form penerimaan: kategori Fresh Waste, berat masuk 12.480 kg, berat keluar 5.230 kg, jam 14:20–14:48.
2. API menghitung netto 7.250 kg, durasi 28 menit, Shift 1 (08:00–16:00), lalu menyimpan transaksi dan audit `create` dalam satu transaksi.
3. Di tab Penerimaan Sampah baris muncul; di Beranda "Fresh Waste hari ini" naik 7,25 ton dan ritase naik 1; blok Jakarta Barat → Cengkareng di Monitoring ikut bertambah.
4. Besoknya (H+1) Anggota melihat salah ketik plat. Tombol edit berubah menjadi "Ajukan permohonan edit"; SPV menyetujui, Pengawas menyetujui, Anggota mengedit sekali. Audit mencatat permohonan, dua persetujuan, dan nilai plat lama dan baru.
5. Ekspor laporan bulanan per kategori memuat 7,25 ton ini di Fresh Waste → Jakarta Barat; ekspor itu sendiri tercatat di audit.
6. Layar videotron hanggar sampah baru memperbarui angkanya pada refresh berikutnya.
