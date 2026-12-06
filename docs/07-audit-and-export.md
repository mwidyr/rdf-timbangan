# 07 — Audit log, ekspor, dan laporan

## Audit log

Permintaan client: dashboard harus punya audit log dan ekspor.

**Yang dicatat** (tabel `audit_logs`, `001_init.sql`):

| Aksi | Kapan |
|---|---|
| `create` / `update` / `delete` | Transaksi, master data, target, saldo awal, pengguna |
| `approve` / `reject` | Keputusan atas permohonan edit |
| `login` | Login berhasil dan gagal (tanpa menyimpan password) |
| `export` | Setiap ekspor data atau laporan (siapa, apa, filter, waktu) |

Setiap entri: waktu, pengguna, aksi, entitas dan id, **nilai lama dan baru (JSONB)**, alasan (wajib diisi untuk edit yang melewati batas waktu atau lewat persetujuan).

**Aturan implementasi:**

- Tulis audit **dalam transaksi database yang sama** dengan perubahan datanya: perubahan tanpa jejak tidak boleh terjadi.
- Append-only: tidak ada endpoint ubah/hapus audit log. Pertimbangkan trigger database yang menolak `UPDATE`/`DELETE` pada tabel ini.
- Simpan hanya kolom yang berubah di `old_values`/`new_values`; jangan menyimpan hash password atau token.
- Impor Excel: satu entri ringkasan batch (`import_batch_id`, jumlah baris) **dan** satu entri `create` per baris yang diimpor (nilai yang ditulis, alasan `impor batch N`), dalam transaksi yang sama. Sebelumnya hanya ringkasan; diubah 3 Des 2026 karena aturan "setiap create masuk audit" dan agar panel Riwayat data impor tidak kosong. Membatalkan pratinjau juga diaudit.

**Halaman audit log** (Plant Manager dan Kepala Pelaksana): daftar terbaru dulu dengan filter tanggal, pengguna, aksi, entitas, dan pencarian id; detail menampilkan selisih nilai lama dan baru; dapat diekspor ke Excel.

## Ekspor data

- **Excel** (`.xlsx`) untuk daftar transaksi penerimaan dan hasil produksi/pengiriman menurut filter aktif: kolom sama dengan template client supaya bisa dibuka dan dibandingkan dengan spreadsheet lama.
- Nilai tanggal/jam ditulis sebagai tanggal/jam sungguhan, bukan teks; berat dalam kg dan ton dibedakan jelas di judul kolom.
- Ekspor besar dibuat di server (streaming) agar server lokal tidak kehabisan memori.
- **Pelihat tidak punya akses ekspor**: tombol disembunyikan dan endpoint menolak (403). Setiap ekspor masuk audit log.

## Laporan per kategori produk

Slide 29: laporan hasil produksi dan penerimaan **dipisah dengan acuan kategori produk**.

- **Laporan penerimaan**: per kategori penerimaan (Fresh Waste, TPS 3R, Produk, Bahan Baku PLTSA, dst.), dengan sub-total per wilayah dan asal; periode harian/mingguan/bulanan/tahunan.
- **Laporan hasil produksi**: per kategori produksi (RDF MSW, RDF LFW, RDF Fine, Residu, Humus Soil, dst.) dan per Line, per shift.
- **Laporan pengiriman**: per offtaker dan per produk.
- Kolom tiap laporan: tonase, ritase, dan persentase terhadap total periode. Tersedia ekspor Excel; PDF hanya bila diminta.

Angka laporan harus sama dengan angka dashboard untuk filter yang sama (satu sumber query, bukan dua).

## Pengujian

Tes unit untuk perhitungan agregat dan pembulatan, tes DB untuk audit dalam transaksi (rollback mengembalikan data dan audit), tes izin (Pelihat mendapat 403 di ekspor), dan pencocokan angka laporan dengan dashboard.


## Jejak alur izin edit (M6) yang harus tampil di halaman Audit Log (M7)

Entitas `edit_requests`; satu permohonan menghasilkan baris berikut, semuanya memuat pelaku, waktu, dan alasan:

| Kejadian | `action` | Isi |
|---|---|---|
| Permohonan diajukan | `create` | alasan pemohon; nilai baru: jenis data, id, aksi, status awal |
| SPV atau Pengawas memutuskan | `approve` / `reject` | alasan atau catatan; `new_values.stage` = `spv` atau `pengawas`; status lama dan baru |
| Izin dipakai | `update` pada `edit_requests` (status `selesai`) **dan** `update`/`delete` pada transaksi | baris transaksi memuat `reason` = "izin edit #id" sehingga perubahan data bisa ditelusuri ke permohonannya |
| Izin kedaluwarsa | `update` (status `kedaluwarsa`), `user_id` kosong (sistem) | alasan "jendela edit habis" |

Filter Audit Log perlu mencakup entitas `edit_requests` dan aksi `approve`/`reject`.


## Implementasi M7 (yang berjalan sekarang)

| Hal | Endpoint | Peran |
|---|---|---|
| Daftar audit log (filter `date_from`, `date_to`, `user_id`, `action`, `entity`, `q` = pencarian id; paginasi) | `GET /api/audit-logs/` | Plant Manager, Kepala Pelaksana |
| Isi dropdown filter (pengguna dan entitas yang benar-benar ada di log) | `GET /api/audit-logs/options` | idem |
| Ekspor audit log (filter sama) | `GET /api/audit-logs/export` | idem |
| Ekspor Penerimaan (filter sama dengan daftar) | `GET /api/receipts/export` | Plant Manager, Kepala Pelaksana, Admin Timbangan |
| Ekspor Produksi / Pengiriman (`kind=production` atau `delivery`) | `GET /api/outputs/export` | idem |
| Laporan per kategori | `GET /api/reports/{penerimaan\|produksi\|pengiriman}/` | Plant Manager, Kepala Pelaksana |
| Ekspor laporan | `GET /api/reports/{kind}/export` | idem |

Keputusan implementasi:

- Tanggal filter audit log dibaca sebagai tanggal kalender Asia/Jakarta (catatan pukul 00:30 WIB tanggal 11 muncul pada filter tanggal 11, bukan 10).
- Tidak ada endpoint tulis untuk audit log (POST/PUT/PATCH/DELETE ditolak) dan trigger database menolak `UPDATE`/`DELETE`.
- Setiap ekspor menulis satu baris `export` **sebelum** file dikirim: pengguna, entitas (`receipts`, `outputs`, `audit_logs`, `report_<jenis>`), filter yang dipakai, jumlah baris. Ekspor yang tidak bisa dicatat dibatalkan (500).
- File Excel dibuat dengan stream writer: tanggal dan jam adalah nilai tanggal/jam Excel (waktu dinding Asia/Jakarta), berat berupa angka dengan judul kolom `(kg)` dan `(ton)`. Uji dengan 30.000 baris selesai ±3 detik, file ±1,9 MB.
- Tampilan file: tanggal `dd/mm/yyyy`, tanggal-jam `dd/mm/yyyy hh:mm:ss` (sama dengan aplikasi), baris judul kolom dibekukan (freeze) agar tetap terlihat saat menggulir. Urutan baris ekspor daftar selalu jam masuk terlama dulu, tidak mengikuti urutan kolom di layar; filter yang aktif ikut.
- Ekspor Laporan dengan filter shift memuat shift itu di nama file (`..._shift-2.xlsx`) dan di baris periode ("Periode 01/12/2026 s/d 06/12/2026 - Shift 2 (16-24)"). Baris periode berada tepat di bawah judul kolom.
- Pelihat mendapat 403 di semua ekspor dan laporan. Admin Timbangan boleh mengekspor daftar transaksi yang memang boleh ia lihat, tetapi tidak laporan dan tidak audit log (Q5: akses laporan untuk Admin Timbangan "sesuai pengaturan" belum ada pengaturannya, jadi default mati).
- Laporan: penerimaan = kategori → wilayah → asal; produksi (tujuan bukan offtaker) = kategori → Line → shift; pengiriman = offtaker → produk → shift. Kolom: ritase, tonase (ton), persentase terhadap total periode. Periode dipilih lewat rentang tanggal; tombol cepat Hari ini / Minggu ini (mulai Senin) / Bulan ini / Tahun ini hanya mengisi rentang itu. Filter shift berlaku. Total laporan sama dengan kartu dashboard untuk filter yang sama (diuji).
- Baris audit kedaluwarsa izin (pengguna kosong) tampil sebagai "(sistem)".
