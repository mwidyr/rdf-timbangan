# Deploy ke VPS IDCloudHost (tanpa domain)

Panduan dari nol: VPS baru, akses lewat IP, HTTP di port 8080, user Linux `rdftimbangan`. Pelengkap `DEPLOYMENT.md`.

| Item | Nilai |
|---|---|
| IP VPS | `103.82.93.163` |
| User Linux | `rdftimbangan` |
| Port SSH | `2222` (port 22 dipertahankan sementara) |
| Port aplikasi | `8080` |
| Folder di server | `/home/rdftimbangan/rdf-timbangan` |
| Alamat aplikasi | `http://103.82.93.163:8080` |

**Kode dikirim dari Mac dengan `rsync`, bukan `git clone`**, selama perubahan terbaru belum di-commit dan di-push. Repo GitHub juga privat, sehingga server butuh deploy key bila memakai `git pull`.

## 0. Saat membuat VPS

- Ubuntu 24.04, minimal 2 GB RAM. Build Go dan Node pada 1,9 GB tanpa swap sempit, jadi langkah 3 menambah swap.
- Di panel firewall IDCloudHost, buka TCP **22**, **2222**, dan **8080**. Port 80 dan 443 tidak diperlukan untuk jalur tanpa domain.

## 1. Login pertama lewat web console

Console web tidak bisa paste, jadi perintah di langkah 1 sampai 3 dibuat pendek. Login sebagai user dari panel. Jika masih `root`, buat user dulu:

```bash
adduser rdftimbangan
usermod -aG sudo rdftimbangan
su - rdftimbangan
```

## 2. Buka SSH di port 2222

Port 22 pernah menghasilkan `Connection reset by peer`, kemungkinan karena filter di jaringan penyedia. Pasang 2222 dan biarkan 22 tetap ada:

```bash
sudo mkdir -p /etc/systemd/system/ssh.socket.d
printf '[Socket]\nListenStream=\nListenStream=0.0.0.0:22\nListenStream=0.0.0.0:2222\n' | sudo tee /etc/systemd/system/ssh.socket.d/port.conf
sudo systemctl daemon-reload && sudo systemctl restart ssh.socket
sudo ss -tlnp | grep -E ':22 |:2222'
```

Jika `ufw` aktif, izinkan port **sebelum** `ufw enable`:

```bash
sudo ufw allow 22/tcp && sudo ufw allow 2222/tcp && sudo ufw allow 8080/tcp
```

## 3. Swap dan Docker

```bash
sudo fallocate -l 2G /swapfile && sudo chmod 600 /swapfile
sudo mkswap /swapfile && sudo swapon /swapfile
echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab

curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker rdftimbangan
sudo apt-get install -y rsync
exit
```

Setelah `exit`, login ulang agar grup `docker` berlaku. Tanpa itu muncul `permission denied ... /var/run/docker.sock`. Jangan memperbaikinya dengan `chmod 666` pada socket atau menjalankan `deploy.sh` dengan `sudo`.

## 4. Dari terminal Mac

```bash
ssh -p 2222 rdftimbangan@103.82.93.163
```

Jika berhasil, keluar lalu pasang key:

```bash
ssh-copy-id -p 2222 -i ~/.ssh/id_ed25519.pub rdftimbangan@103.82.93.163
```

Opsional, tambahkan di `~/.ssh/config` pada Mac agar cukup `ssh rdfvps`:

```
Host rdfvps
    HostName 103.82.93.163
    User rdftimbangan
    Port 2222
```

Jika port 2222 juga timeout atau reset, **berhenti**. Hubungi support IDCloudHost dan tanyakan filter port masuk. Jangan lanjut ke langkah 5.

Periksa Docker dan swap:

```bash
ssh -p 2222 rdftimbangan@103.82.93.163 'docker ps && free -h'
```

## 5. Kirim kode dari Mac

```bash
cd ~/Downloads/rdf-timbangan
rsync -avz --delete -e "ssh -p 2222" \
  --exclude '.git' --exclude 'node_modules' --exclude '.env' \
  --exclude 'playbook' --exclude 'frontend/dist' --exclude 'backups' \
  ./ rdftimbangan@103.82.93.163:/home/rdftimbangan/rdf-timbangan/
```

`.env` dan `backups` dikecualikan agar tidak terhapus oleh `--delete`.

## 6. Buat `.env` di server

```bash
ssh -p 2222 rdftimbangan@103.82.93.163
cd ~/rdf-timbangan
cp .env.example .env
chmod 600 .env
nano .env
```

Isi minimal:

```
POSTGRES_PASSWORD=<password panjang acak>
JWT_SECRET=<hasil: openssl rand -hex 32>
ADMIN_USERNAME=admin
ADMIN_PASSWORD=<password kuat>
WEB_BIND=0.0.0.0
WEB_PORT=8080
```

`deploy.sh` menolak berjalan jika nilai masih `change-me`. Setelah login pertama dan akun asli dibuat, hapus `ADMIN_PASSWORD` dari `.env`.

## 7. Build dan jalankan

```bash
./scripts/deploy.sh build
./scripts/deploy.sh status
curl http://127.0.0.1:8080/api/health
```

Build pertama memakan waktu sekitar 5 sampai 10 menit. Semua container harus `Up` atau `healthy`. Jika ada yang `Restarting`:

```bash
docker compose -f docker-compose.prod.yml logs --tail=40 backend db web
```

## 8. Buka dari browser

Buka `http://103.82.93.163:8080`, login dengan `ADMIN_USERNAME` dan `ADMIN_PASSWORD`, lalu buat akun asli di menu Pengguna. Tautan videotron memakai host dan port yang sama.

## 9. Setelah jalan

- **Cadangan harian.** Di server: `crontab -e`, lalu tambahkan
  `30 23 * * * cd /home/rdftimbangan/rdf-timbangan && ./scripts/backup_db.sh >> backups/backup.log 2>&1`.
  Uji sekali secara manual dan salin hasilnya keluar server secara berkala. Prosedur restore ada di header `scripts/backup_db.sh`.
- **Update.** Ulangi langkah 5, lalu `./scripts/deploy.sh build`. Tambahkan `web` atau `backend` di akhir bila hanya satu bagian yang berubah.
- **Setelah commit dan push.** Bisa beralih ke `./scripts/deploy.sh pull` (butuh deploy key di server).
- **Port 22.** Setelah login lewat 2222 terbukti stabil, hapus baris `0.0.0.0:22` pada `port.conf` (langkah 2), lalu `daemon-reload` dan `restart ssh.socket`. Lakukan ini hanya setelah 2222 terbukti berjalan.

## Batasan jalur ini

- **HTTP tanpa enkripsi.** Login dan token lewat internet dalam bentuk teks biasa. Cukup untuk uji coba; untuk operator sungguhan pasang domain dan HTTPS (Caddy di depan `127.0.0.1:8080`, dengan `WEB_BIND=127.0.0.1`). Itu butuh port 80 dan 443 terbuka dari luar untuk verifikasi Let's Encrypt.
- **Satu server, tanpa replika.** Cadangan di server yang sama tidak melindungi dari VPS yang hilang. Salin cadangan keluar.

## Pemecahan masalah singkat

| Gejala | Penyebab dan tindakan |
|---|---|
| `kex_exchange_identification: Connection reset` di port 22 | Kemungkinan filter jaringan; pakai 2222 (langkah 2) |
| `permission denied ... docker.sock` | User belum di grup `docker` atau belum login ulang (langkah 3) |
| Container `Restarting` | Lihat log backend dan db; periksa `.env` dan memori (`free -h`) |
| `curl` ke 8080 gagal dari luar tetapi sukses di server | Port 8080 belum dibuka di panel firewall atau `ufw` |
| `.env still contains placeholder secrets` | Ganti semua nilai `change-me` |
