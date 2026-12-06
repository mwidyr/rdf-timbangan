# CLAUDE.md

Panduan untuk Claude Code di repo ini. Baca `docs/00-overview.md` dulu, lalu `docs/10-implementation-plan.md` (urutan kerja dan milestone) dan `docs/09-test-plan-e2e.md` (skenario uji). Alur data dari input sampai dashboard: `docs/11-end-to-end-flow.md`. Gambar referensi client: `docs/reference/images/`. Spesifikasi lengkap ada di `docs/`.

## Konteks

Dashboard dan sistem input timbangan untuk RDF Plant Bantargebang. Dikerjakan solo oleh Muhammad Widy Ramadhani untuk DEA Global. Pemilik repo yang commit dan deploy: **jangan commit, push, atau deploy kecuali diminta.**

## Aturan kerja

- Fitur besar: buat penilaian atau rencana dulu, jangan langsung implementasi. Perbaikan kecil: langsung kerjakan.
- Bahasa dengan pemilik repo: Indonesia. Balasan untuk client ditulis dalam bahasa yang client pakai, hanya bila diminta.
- Kode, nama variabel, nama tabel/kolom, komentar kode, dan pesan commit: **bahasa Inggris**. Dokumen di `docs/` dan teks UI: **bahasa Indonesia**.
- Komentar menjelaskan *kenapa*, bukan *apa*. Jangan menambah komentar, abstraksi, atau fitur yang tidak diminta.
- Jangan menyalin file client (`.xlsx`, `.pptx`, `.docx`) ke repo; sudah di `.gitignore`.

## Aturan domain (jangan dilanggar tanpa konfirmasi)

- **Shift** dihitung dari jam **masuk** transaksi, zona waktu `Asia/Jakarta`: Shift 1 08:00–16:00, Shift 2 16:00–24:00, Shift 3 00:00–08:00. Semua shift jatuh di **tanggal kalender yang sama**; total harian = per tanggal kalender.
- **Netto** (kg): penerimaan = berat masuk − berat keluar (harus ≥ 0); produksi/pengiriman = selisih absolut keduanya (template tidak memuat rumus, lihat Q14). **Durasi** = jam keluar − jam masuk. Netto, durasi, shift, dan tanggal adalah turunan: dihitung di server dan nilai kiriman klien diabaikan.
- Satuan di dashboard: **ton** (kg ÷ 1000). Data mentah disimpan dalam kg.
- **Efisiensi produksi** = RDF yang diproduksi ÷ sampah yang diterima (netto penerimaan) × 100%. Ini rumus rekomendasi, bukan rumus resmi client; tampilkan rumusnya di UI.
- Master data (wilayah, kecamatan/asal, kategori, tujuan, pengemudi, dll.) dipilih lewat dropdown. Operator tidak boleh mengetik bebas; admin menambah/mengubah master lewat UI. Kolom `Keterangan` adalah teks bebas, maks. 255 karakter.
- **Setiap** create/update/delete/approve/reject masuk `audit_logs` dengan nilai lama dan baru, dalam transaksi database yang sama dengan perubahan datanya.
- Peran **Pelihat** tidak boleh melihat tombol transaksi, unduh, atau salin. Larangan ini harus ditegakkan di **API** (403), bukan hanya disembunyikan di UI.
- Izin edit (lihat `docs/02-roles-permissions.md`): Anggota hanya di hari H; SPV di H dan H+1; Pengawas tanpa batas. Lewat batas = permohonan yang disetujui jenjang di atasnya.
- Status verifikasi transaksi: `belum_diverifikasi` | `benar` | `beda`, diisi manual.

## Struktur

- Backend: `backend/internal/server/server.go` merakit router (`cmd/api/main.go` hanya start server); satu file handler per modul di `backend/internal/handlers/`. Migrasi SQL di `backend/migrations/NNN_nama.sql`, **append-only**: jangan edit migrasi yang sudah dirilis, tambah file baru.
- Frontend: `frontend/src/`; semua panggilan API lewat `src/api.js`.
- Deploy: `scripts/deploy.sh`; stack production di `docker-compose.prod.yml`.

## Perintah

```bash
docker compose up --build                 # development
cd backend && go vet ./... && go test ./...
cd frontend && npm test && npm run build
./scripts/deploy.sh pull|build|restart [web|backend|db]
```

## Rencana kerja

Kerjakan per milestone M0–M10 di `docs/10-implementation-plan.md`. Satu milestone dianggap selesai hanya bila skenario terkait di `docs/09-test-plan-e2e.md` hijau. **Semua tab di `docs/08-pages-and-navigation.md` harus bisa dipilih dan berfungsi saat rilis**; halaman placeholder hanya boleh ada selama pengembangan. Pertanyaan yang belum dijawab client ada di `docs/open-questions.md`: pakai asumsi yang terdokumentasi, jangan menebak diam-diam.

## Sebelum menyatakan selesai

Jalankan `go vet`, `go test`, `npm test`, dan `npm run build` yang relevan, dan laporkan hasilnya apa adanya. Untuk perubahan skema, uji migrasi pada database kosong. Jangan klaim sudah diuji kalau belum dijalankan.
