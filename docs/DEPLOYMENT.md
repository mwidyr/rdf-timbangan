# Deployment — server lokal plant

Stack: Postgres + API Go + nginx (build React), semuanya Docker Compose (`docker-compose.prod.yml`). Hanya nginx yang dibuka ke jaringan; database dan backend hanya ada di jaringan internal compose. Perangkat di LAN (PC kantor, dua videotron) membuka `http://<ip-server>:<WEB_PORT>`.

Alur dan perintah di bawah sudah diuji pada stack kosong: build, start, health lewat nginx, migrasi, `restart` tanpa build, `status`, backup, dan restore.

## Kebutuhan server

- Linux dengan **Docker Engine** dan plugin **Docker Compose v2** (`docker compose version`).
- `git` bila memakai `deploy.sh pull`.
- Port `WEB_PORT` (default 80) terbuka di firewall untuk LAN plant.
- Internet **hanya diperlukan saat build** (mengunduh image dasar dan dependensi Go/npm). Tanpa internet di server, lihat "Server tanpa internet".

## Instalasi pertama

```bash
git clone <url-repo> /opt/rdf-timbangan   # nama folder menentukan nama image (lihat bawah)
cd /opt/rdf-timbangan
cp .env.example .env
nano .env                                 # isi POSTGRES_PASSWORD dan JWT_SECRET asli
./scripts/deploy.sh build                 # build semua image dan start
```

Buat `JWT_SECRET` dengan `openssl rand -hex 32`. Script menolak jalan bila `.env` masih berisi nilai `change-me...`.

Cek hasilnya:

```bash
./scripts/deploy.sh status
curl http://localhost/api/health          # {"status":"ok"}
```

Migrasi database berjalan otomatis saat backend start (`schema_migrations` mencatat yang sudah diterapkan).

**Akun pertama.** Isi `ADMIN_USERNAME` dan `ADMIN_PASSWORD` di `.env` sebelum start pertama. Saat tabel pengguna masih kosong, backend membuat akun **Plant Manager** itu (log: `created first Plant Manager account`). Setelah ada pengguna, kedua variabel diabaikan. Masuk, buat akun-akun yang sebenarnya di Pengaturan → Pengguna, lalu **hapus `ADMIN_PASSWORD` dari `.env`** dan jalankan `./scripts/deploy.sh restart`. Lupa password semua Plant Manager: tambahkan Plant Manager baru lewat database (`INSERT` dengan hash bcrypt) atau kosongkan tabel `users` di server uji; tidak ada jalur reset tanpa akses server.

## Script `scripts/deploy.sh`

```bash
./scripts/deploy.sh pull    [service]   # git pull --ff-only + build + start   (update normal)
./scripts/deploy.sh build   [service]   # build dari file lokal + start         (tanpa git pull)
./scripts/deploy.sh restart [service]   # TANPA build: start/recreate container (setelah build manual atau ubah .env)
./scripts/deploy.sh status              # container dan commit yang berjalan
./scripts/deploy.sh logs    [service]   # ikuti log
```

`[service]` = `web`, `backend`, atau `db`; kosongkan untuk seluruh stack.

| Situasi | Perintah |
|---|---|
| Update rutin dari git | `./scripts/deploy.sh pull` |
| Hanya frontend berubah | `./scripts/deploy.sh pull web` |
| Hanya backend berubah | `./scripts/deploy.sh pull backend` |
| Kode diubah/disalin tanpa git | `./scripts/deploy.sh build` |
| Build manual sendiri, tinggal restart | `docker compose -f docker-compose.prod.yml build` lalu `./scripts/deploy.sh restart` |
| Ubah nilai di `.env` | `./scripts/deploy.sh restart` (container dibuat ulang agar membaca env baru) |
| Lihat error | `./scripts/deploy.sh logs backend` |

Perilaku penting:

- `pull` berhenti bila ada perubahan lokal yang belum di-commit di server; pakai `build` bila memang ingin menjalankan file lokal apa adanya.
- `restart` memakai `up -d --no-build --force-recreate`: tidak membangun image, tetapi membuat ulang container sehingga image hasil build manual dan env baru terpakai. Data database ada di volume `db_data` dan tidak hilang.
- Script otomatis menyertakan `docker-compose.override.yml` bila ada (file ini tidak masuk git; dipakai untuk penyesuaian per server, mis. port).

## Server tanpa internet

Build butuh internet; server tidak. Dua pilihan:

1. **Build di komputer lain**, kirim image ke server:
   ```bash
   # di komputer ber-internet (folder repo bernama rdf-timbangan)
   docker compose -f docker-compose.prod.yml build
   docker save rdf-timbangan-backend rdf-timbangan-web postgres:16-alpine | gzip > timbangan-images.tar.gz
   # salin timbangan-images.tar.gz dan repo ke server, lalu di server:
   gunzip -c timbangan-images.tar.gz | docker load
   ./scripts/deploy.sh restart
   ```
   Nama image mengikuti nama folder repo (`rdf-timbangan-backend`, `rdf-timbangan-web`). Pakai nama folder yang sama di kedua mesin.
2. **Server punya internet sementara** saat update, lalu `./scripts/deploy.sh pull`.

## Backup dan restore

```bash
./scripts/backup_db.sh                 # backups/timbangan-YYYYmmdd-HHMMSS.sql.gz, simpan 14 terakhir
KEEP=30 ./scripts/backup_db.sh
```

Jadwalkan dengan cron (mis. 23:30 setiap malam):

```cron
30 23 * * * cd /opt/rdf-timbangan && ./scripts/backup_db.sh >> backups/backup.log 2>&1
```

Salin folder `backups/` secara berkala ke media lain (disk eksternal atau komputer kantor); backup yang hanya ada di server yang sama tidak melindungi dari kerusakan disk.

Restore (menimpa data saat ini):

```bash
docker compose -f docker-compose.prod.yml stop backend
gunzip -c backups/<file>.sql.gz | docker compose -f docker-compose.prod.yml exec -T db \
  sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
docker compose -f docker-compose.prod.yml start backend
```

Uji restore sesekali pada mesin lain; backup yang belum pernah dicoba restore belum bisa dianggap aman.

## Konfigurasi (`.env`)

| Variabel | Fungsi | Default |
|---|---|---|
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | Kredensial database internal | wajib diisi |
| `JWT_SECRET` | Penanda tangan token login | wajib diisi |
| `ADMIN_USERNAME`, `ADMIN_PASSWORD` | Akun Plant Manager pertama (hanya dipakai saat tabel pengguna kosong) | wajib untuk start pertama |
| `TZ` | Zona waktu untuk shift dan total harian | `Asia/Jakarta` |
| `WEB_BIND`, `WEB_PORT` | Alamat dan port nginx | `0.0.0.0`, `80` |
| `TV_REFRESH_SECONDS` | Interval refresh layar videotron | `600` |

Mengganti `POSTGRES_USER/PASSWORD/DB` setelah database pernah dibuat **tidak** mengubah database yang sudah ada (Postgres hanya memakainya saat inisialisasi volume). Ubah password lewat `ALTER USER`, atau hapus volume bila data belum penting.

## Pemecahan masalah

| Gejala | Penyebab umum | Tindakan |
|---|---|---|
| `port is already allocated` | Port 80 dipakai layanan lain | Set `WEB_PORT=8080` di `.env`, lalu `./scripts/deploy.sh restart` |
| Halaman terbuka tetapi "backend unreachable" | Backend belum siap atau gagal start | `./scripts/deploy.sh logs backend` |
| Backend restart terus | Database belum siap atau `DATABASE_URL`/kredensial tidak cocok | Cek `POSTGRES_*` di `.env` dan `logs db` |
| Jam shift salah | `TZ` salah atau tzdata hilang | Pastikan `TZ=Asia/Jakarta`; log backend menampilkan zona yang dipakai |
| Videotron menampilkan data lama | Layar tidak merefresh atau jaringan putus | Periksa `TV_REFRESH_SECONDS` dan koneksi LAN |
| Impor Excel gagal dengan halaman "413 Request Entity Too Large" | Batas upload nginx terlalu kecil (bawaan 1 MB) | `frontend/nginx.conf` sudah mengizinkan 25 MB di `/api/`; pastikan image `web` dibangun ulang (`./scripts/deploy.sh pull web`) |
| Setelah update, browser menampilkan tampilan lama | Cache | Hard refresh (`Ctrl+Shift+R`); `index.html` sudah dikirim `no-cache` |
