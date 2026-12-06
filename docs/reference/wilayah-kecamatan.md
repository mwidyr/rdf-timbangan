# Pengelompokan wilayah → kecamatan/asal (dari rekap Excel client)

Diekstrak dari sheet `summary penerimaan fresh waste` di `TEMPLATE TIMBANGAN RDF BANTARGEBANG.xlsx`: itulah satu-satunya tempat template memuat pengelompokan. Gambar rekapnya: `images/template-existing-fresh-waste.png`.

Dipakai sebagai seed `origins.region_id` (lihat `../03-data-model.md`). **Belum final**; temuan yang perlu dikonfirmasi ada di bawah.

## Jakarta Barat

- CENGKARENG
- GROGOL PETAMBURAN
- KALIDERES
- KEBON JERUK
- KEMBANGAN
- PALMERAH
- TAMANSARI
- TAMBORA
- TEBET

## Jakarta Pusat

- CEMPAKA PUTIH
- GAMBIR
- JOHAR BARU
- KEMAYORAN
- MENTENG
- SAWAH BESAR
- SENEN
- TANAH ABANG

## Jakarta Selatan

- CILANDAK
- JAGAKARSA
- KEBAYORAN BARU
- KEBAYORAN LAMA
- MAMPANG
- PASAR MINGGU
- PESANGGRAHAN
- SETIABUDI
- TEBET
- PANCORAN

## Jakarta Timur

- CAKUNG
- CIPAYUNG
- CIRACAS
- DUREN SAWIT
- JATINEGARA
- KRAMAT JATI
- MAKASAR
- MATRAMAN
- PASAR REBO
- PULOGADUNG

## Jakarta Utara

- CILINCING
- KELAPA GADING
- KOJA
- PADEMANGAN
- PENJARINGAN
- TANJUNG PRIOK

## UPST

- JRC
- Koja
- RDF ROROTAN

## Temuan yang perlu dikonfirmasi

- `TEBET` muncul di blok **Jakarta Barat** *dan* **Jakarta Selatan**. Tebet adalah kecamatan Jakarta Selatan; entri di Barat tampak salah ketik di rekap (rumus total Barat ikut menjumlahkannya).
- `Koja` muncul di blok **UPST** (huruf kecil) dan di blok **Jakarta Utara** (`KOJA`). Perlu diputuskan apakah dua entri ini sama atau berbeda.
- Kecamatan di dropdown input yang **tidak ada** di rekap: `PSLB 3 JAKARTA BARAT`, `PSLB 3 JAKARTA PUSAT`, seluruh `TPS 3R ...`, `TB SIMATUPANG`, `BLACKLIST`. Wilayahnya belum diketahui.
- Wilayah `KEPULAUAN SERIBU` dan `PASAR - JAKARTA BARAT` ada di dropdown wilayah tetapi tidak punya blok di rekap.
- Ejaan: rekap memakai `TAMANSARI`, `KRAMAT JATI`, `PALMERAH`; dropdown input memakai `TAMAN SARI`, `KRAMATJATI`, `PAL MERAH`. Seed memakai satu ejaan baku (usulan: yang di dropdown input, karena itu yang dipakai operator).

## Produk pengiriman per offtaker (dari `summary delivery (daily)`)

**PT Indocement Tunggal Prakarsa** (8): LFW Coarse, Fine MSW, Product Metso, Fine Rorotan, RDF Fine, Fine Dual Proses, P11 RDF Fine, P14 (Mix) RDF Fine.

**PT Solusi Bangun Indonesia** (5): LFW Coarse, Fine MSW, Product Metso, Fine Rorotan, RDF Fine.

Gambar rekapnya: `images/template-existing-summary-pengiriman.png`.
