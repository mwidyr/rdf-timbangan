# 02 — Peran dan hak akses

Sumber: `Hak akses kewenangan Sistem timbangan RDF Plant Bantargebang.docx` (teks empat peran + diagram alur edit tiga peran).

## Pemetaan peran

Dokumen client memakai dua set nama. Pemetaan yang dipakai sistem (belum dikonfirmasi tertulis oleh client; lihat `open-questions.md`):

| Peran di diagram edit | Peran di teks | Kode di database | Ringkasan |
|---|---|---|---|
| Pengawas | Plant Manager | `plant_manager` | Pengawasan tertinggi. Edit tanpa batas waktu, menyetujui permohonan SPV |
| SPV | Kepala Pelaksana | `plant_head` | Pengendalian operasional. Edit H dan H+1, menyetujui permohonan Anggota |
| Anggota | Admin Timbangan | `weighing_admin` | Petugas input. Edit hanya hari H |
| (tanpa edit) | Pelihat (orang Plant RDF) | `viewer` | Hanya melihat dashboard |

Bagian "Admin Timbangan" di dokumen client kosong (hanya angka nyasar); kewenangannya diturunkan dari diagram.

## Matriks kewenangan

| Kemampuan | Plant Manager | Kepala Pelaksana | Admin Timbangan | Pelihat |
|---|---|---|---|---|
| Lihat seluruh dashboard (real-time) | Ya | Ya | Ya | Ya, hanya yang diperuntukkan baginya |
| Input transaksi (penerimaan, produksi, pengiriman) | Ya | Ya | Ya | Tidak |
| Edit transaksi | Tanpa batas waktu | H dan H+1 | Hanya H | Tidak |
| Mengajukan permohonan edit di luar batas | — | Ya (ke Plant Manager) | Ya, H+1 sampai H+5 (ke Kepala Pelaksana); setelah H+5 tidak bisa | Tidak |
| Lihat riwayat perubahan satu transaksi | Ya | Ya | Ya, sampai H+5 | Tidak |
| Menyetujui permohonan edit | Ya (dari SPV) | Ya (dari Anggota, lalu diteruskan) | Tidak | Tidak |
| Kelola master data | Ya | Ya | Sesuai pengaturan | Tidak |
| Unduh/ekspor data dan laporan | Ya | Ya | Sesuai pengaturan | **Tidak** |
| Salin data | Ya | Ya | Sesuai pengaturan | **Tidak** |
| Lihat audit log | Ya | Ya | Tidak | Tidak |
| Kelola pengguna dan pengaturan sistem | Ya | Tidak | Tidak | Tidak |

Sel "Sesuai pengaturan" menunggu jawaban client; default awal: Admin Timbangan boleh input dan kelola master yang dipakai input, tidak boleh unduh massal.

## Aturan izin edit (diagram alur)

Diagram asli dari client:

![Alur izin edit dari client](reference/images/alur-izin-edit.png)

Mesin status untuk implementasi ada di `11-end-to-end-flow.md` bagian 3. Uraian teks:

"H" = **tanggal transaksi** (tanggal kalender zona Asia/Jakarta). Batas dihitung dari tanggal transaksi terhadap **tanggal saat edit dilakukan**: edit di tanggal H = hari yang sama dengan transaksi, H+1 = sehari sesudahnya. Redaksi diagram ("H, H+1, atau sebelumnya") dibaca seperti ini; konfirmasikan ke client (`open-questions.md`).

```
Pengawas (Plant Manager)
  └─ edit seluruh data, tanpa batas waktu

SPV (Kepala Pelaksana)
  ├─ edit dilakukan sampai H+1 (hari transaksi dan sehari sesudahnya) → boleh langsung
  └─ lebih dari H+1                                          → mengajukan otorisasi ke Pengawas
        ├─ Disetujui → SPV melakukan edit
        └─ Ditolak   → edit ditolak

Anggota (Admin Timbangan)
  ├─ edit pada hari H                                        → boleh langsung
  ├─ H+1 sampai H+5                                          → mengajukan permohonan ke SPV
        ├─ SPV menolak → edit ditolak
        └─ SPV setuju  → diteruskan ke Pengawas
              ├─ Pengawas setuju → Anggota melakukan edit
              └─ Pengawas tolak  → edit ditolak
  └─ lewat H+5                                               → tidak bisa mengedit maupun mengajukan; hal mendesak lewat SPV (ke Pengawas) atau Pengawas langsung (Q16, 3 Des 2026)

Setiap edit yang terjadi: sistem mencatat riwayat pengeditan (audit log).
```

Catatan implementasi:

- Satu **permohonan edit** (`edit_requests`) merujuk ke satu transaksi, berisi alasan, pemohon, status (`menunggu_spv`, `menunggu_pengawas`, `disetujui`, `ditolak`, `selesai`, `kedaluwarsa`) dan keputusan tiap jenjang beserta waktu.
- **Yang dibangun di M6** (asumsi sampai Q3 dijawab): persetujuan akhir Pengawas membuka **izin satu kali** untuk pemohon itu, transaksi itu, dan aksi itu (ubah *atau* hapus), berlaku **24 jam**. Setelah dipakai statusnya `selesai`; lewat 24 jam `kedaluwarsa` (diterapkan saat permohonan berikutnya dibaca, dan dicatat di audit). Izin hanya sah untuk pemohon yang sama; izin ubah tidak membuka hapus. Dengan izin, tanggal transaksi boleh dipindah. Pemohon tidak bisa memutuskan permohonannya sendiri; SPV hanya memutuskan tahap SPV, Pengawas hanya tahap Pengawas; menolak wajib beri alasan. Permohonan hanya bisa diajukan bila pemohon memang tidak bisa langsung mengubah; satu permohonan terbuka per pemohon, transaksi, dan aksi.
- Lencana menu = permohonan yang menunggu keputusan pengguna + permohonan sendiri yang sudah disetujui dan belum dipakai.
- Persetujuan membuka **jendela edit terbatas** untuk transaksi itu (mis. satu kali edit atau jangka waktu pendek); detailnya ditentukan di modul 10 dan dikonfirmasi ke client.
- Pemeriksaan batas waktu dan izin dilakukan di **backend** pada setiap endpoint ubah/hapus. UI hanya menyembunyikan tombol sebagai kemudahan.
- Hapus transaksi mengikuti aturan yang sama dengan edit dan selalu masuk audit log.
- Tanpa notifikasi email/WhatsApp: permohonan muncul di halaman "Menunggu persetujuan" dan lencana jumlah di menu.

## Pembatasan peran Pelihat

- Tidak ada tombol transaksi, edit, hapus, ekspor, atau pengaturan di UI.
- API menolak (403) semua endpoint tulis dan ekspor untuk peran ini.
- Larangan "tidak dapat menyalin": **keputusan pemilik (6 Desember 2026): Pelihat boleh menyeleksi dan menyalin teks; yang dilarang hanyalah mengubah data, mengunduh/mengekspor, dan membuka tombol transaksi.** Seleksi teks dan klik kanan tidak dinonaktifkan. Screenshot dan foto layar tidak dapat dicegah di web.
- "Tidak dapat melihat data yang tidak diperuntukkan": batasan data per pengguna (mis. per hanggar) perlu dikonfirmasi; default awal Pelihat melihat dashboard saja, tanpa tabel transaksi detail.

## Autentikasi

Login username + password (hash bcrypt/argon2), token JWT berumur pendek, akun dikelola Plant Manager. Mode videotron memakai tautan khusus read-only tanpa login (lihat `05-dashboard-spec.md`).
