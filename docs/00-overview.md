# 00 — Gambaran umum

## Tujuan

Client ingin tahu **berapa sampah yang diterima dan berapa RDF yang diproduksi dan dikirim**, hampir real-time, dan menghentikan pekerjaan menyalin data hasil scan RFID timbangan ke spreadsheet.

Kondisi sekarang: timbangan → scan kartu RFID (asal sampah) → data disalin manual ke spreadsheet → rekap harian di sheet summary.
Kondisi target: operator menginput lewat UI sistem ini → data masuk kategori yang benar → dashboard ter-update otomatis → tampil di PC dan dua videotron.

## Fasilitas dan alur proses

Dua jalur pengolahan, keduanya berakhir di produk RDF:

- **MSW / sampah baru** (sekitar 1.000 ton per hari): unloading di bunker → pre-shredder → manual sorting (residu ke landfill) → magnetic separator (logam) → primary shredder → tromel screen → incombustible screen → sun dry bay / drying → secondary shredder → fine shredder → **produk RDF**.
- **LFW / sampah lama (landfill mining)**: Line A dan Line B, masing-masing sekitar 500 ton per hari masuk, menghasilkan humus soil, residu, logam besi, dan RDF (sekitar 350 ton per hari per line).

![Alur pengolahan sampah baru (MSW)](reference/images/alur-pengolahan-msw.png)

![Alur pengolahan sampah lama (LFW), Line A dan Line B](reference/images/alur-pengolahan-lfw.png)

Denah fasilitas: `reference/images/denah-fasilitas.png`.

Titik pencatatan timbang: **penerimaan** (sampah masuk), **hasil produksi** (RDF, residu, humus soil, dll. ke lokasi tujuan), **pengiriman** (RDF ke offtaker: PT Indocement Tunggal Prakarsa dan PT Solusi Bangun Indonesia).

Alur data utama: `Timbangan penerimaan → Fresh Waste / MSW / LFW → Produksi RDF → Timbangan pengiriman → Offtaker → Dashboard`.

## Istilah

| Istilah | Arti |
|---|---|
| MSW | Municipal Solid Waste, sampah baru |
| LFW | Landfill (Mining) Waste, sampah lama |
| RDF | Refuse Derived Fuel |
| Fresh Waste | Sampah baru yang diterima dari wilayah |
| TPS 3R | Tempat pengolahan sampah (reduce, reuse, recycle), salah satu asal sampah |
| SDB / Sun Dry Bay | Area pengeringan |
| Ritase | Jumlah kendaraan/rit (satu transaksi timbang = satu rit) |
| Netto | Berat bersih = berat masuk − berat keluar |
| H, H+1 | Hari transaksi, dan hari berikutnya (untuk aturan izin edit) |
| Offtaker | Pembeli/penerima RDF |
| UPST | Unit Pengelola Sampah Terpadu |

## Keputusan utama

1. **Satu repo, satu stack** (Go + React + Postgres) mengikuti project Ralulu Hub.
2. **Server lokal di plant**, tanpa domain dan tanpa internet wajib; nginx di port 80 untuk LAN.
3. **Tanpa integrasi alat timbang/RFID.** Input lewat UI, plus impor Excel template.
4. **Semua tampilan dihitung dari database**, bukan dari rekap Excel. Rumus rekap Excel (SUMIFS/COUNTIFS per tanggal, shift, kategori) menjadi query SQL.
5. **Master data dikelola admin lewat UI**; operator memilih dari dropdown.
6. **Audit log** untuk semua perubahan dan **alur izin edit** berjenjang.
7. **Efisiensi produksi** memakai rumus rekomendasi (belum ada rumus resmi client).

Alur lengkap dari input sampai dashboard: `11-end-to-end-flow.md`. Rincian dan asumsi yang belum final: `open-questions.md`.
