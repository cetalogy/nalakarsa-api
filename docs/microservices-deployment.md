# Menjalankan Nalakarsa Microservices

Untuk rilis per service di server Nest, ikuti [panduan SSH dan CD Nest](../deploy/nest/README.md).

## Struktur proyek

| Folder | Isi |
| --- | --- |
| `identity/` | Login dan profil dengan `main.go`, handler, service, model, repository, route, dan migrasi database |
| `community/` | Diskusi dan kolaborasi dengan `main.go`, handler, service, model, repository, route, dan migrasi database |
| `timeline/` | Feed dan publikasi dengan `main.go`, handler, service, model, repository, route, dan migrasi database |
| `gateway/` | `main.go` untuk menerima request frontend dan meneruskannya ke layanan pemilik route |

Setiap folder adalah target build aplikasi sendiri. Dari root, gunakan `go build ./identity ./community ./timeline ./gateway` untuk memeriksa keempat build atau pilih satu folder dari command tersebut. Root menyimpan `go.mod`, kontrak dan utilitas bersama di `internal/`, serta Compose untuk menjalankan stack lokal. Build container membaca kode dari root agar paket bersama tersedia. Image masing-masing dapat dijalankan terpisah.

## Satu host dengan Docker Compose

Jalankan dari root repositori dengan Docker Compose v2 dan OpenSSL yang mendukung Ed25519.

```sh
./scripts/dev-setup.sh
docker compose --env-file .env.microservices.local up --build -d --wait
docker compose --env-file .env.microservices.local ps -a
curl --fail http://127.0.0.1:18080/healthz
```

Gunakan `http://127.0.0.1:18080` sebagai base URL API dan `http://127.0.0.1:18025` untuk kotak masuk Mailpit. Atur `GATEWAY_PORT` dan `MAILPIT_PORT` di `.env.microservices.local` bila port tersebut sudah dipakai. Compose memublikasikan kedua port pada loopback. HTTP internal, SMTP, dan PostgreSQL berjalan pada jaringan Docker. Mailpit menerima email uji Identity melalui SMTP dengan autentikasi dan STARTTLS.

Untuk menguji alur antarlayanan dan pemulihan setelah gangguan, jalankan `python3 scripts/e2e.py --faults`. Skrip membuat data uji lokal dan memulai ulang Identity serta Timeline selama pengujian.

| Proses | Tanggung jawab | Penyimpanan |
| --- | --- | --- |
| Gateway | Pintu masuk API publik | — |
| Identity | Autentikasi, akun, profil, follow, dan katalog profil | `nalakarsa_identity` |
| Community | Diskusi, kolaborasi, proyek, koneksi, chat, notifikasi, dan dashboard | `nalakarsa_community` |
| Timeline | Feed, publikasi, dan homepage | `nalakarsa_timeline` |

Masing-masing aplikasi menunggu job migrasinya selesai dan memakai user PostgreSQL yang berbeda saat melayani request. User aplikasi memiliki izin baca dan tulis data di database miliknya. Job migrasi menggunakan role pemilik database. `docker compose --env-file .env.microservices.local logs identity-migrate community-migrate timeline-migrate` menampilkan hasil migrasi. `/healthz` pada gateway memeriksa proses gateway. `/readyz` pada tiap aplikasi memeriksa koneksi dan versi skema database miliknya.

`dev-setup.sh` membuat kredensial dan kunci lokal di `.env.microservices.local` dan `deploy/.dev-secrets/`. Simpan pasangan berkas ini bersama volume `pgdata` agar kredensial tetap cocok dengan role yang dibentuk saat volume pertama kali diinisialisasi. Untuk menguji penyimpanan file atau Firebase, tambahkan `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, dan bila diperlukan `FIREBASE_DATABASE_URL` serta `FIREBASE_DATABASE_SECRET` ke berkas env lokal.

Konfigurasi Compose menetapkan masa berlaku access token 15 menit dan refresh token opaque 7 hari. Identity menandatangani access token dengan Ed25519 dan menyimpan sesi refresh di database Identity.

## Satu aplikasi per host

Gunakan image terpisah untuk setiap aplikasi. Contoh berikut membangun dan menjalankan Identity di hostnya. Ulangi build dengan `SERVICE=community` atau `SERVICE=timeline` pada host aplikasi masing-masing, atau distribusikan image dengan tag rilis yang sama melalui registry.

```sh
docker build --build-arg SERVICE=identity -t nalakarsa-identity:release .
docker run --rm --env-file /etc/nalakarsa/identity/migrate.env \
  nalakarsa-identity:release -migrate
docker run -d --name identity --restart unless-stopped \
  --env-file /etc/nalakarsa/identity/service.env \
  --mount type=bind,src=/etc/nalakarsa/identity/identity-public.pem,dst=/run/secrets/identity-public.pem,readonly \
  --mount type=bind,src=/etc/nalakarsa/identity/identity-private.pem,dst=/run/secrets/identity-private.pem,readonly \
  -p 127.0.0.1:8080:8080 nalakarsa-identity:release
```

Pada contoh ini ingress HTTPS internal di host Identity meneruskan request ke port `8080` di loopback. Gunakan pola yang sama pada host Community dan Timeline dengan mount kunci publik. Gunakan `docker run --rm --entrypoint id nalakarsa-identity:release -u` untuk memeriksa UID user aplikasi. Siapkan file kunci privat dengan izin baca khusus UID tersebut pada host lalu pasang dengan mount read-only.

| Proses | Variabel yang diperlukan |
| --- | --- |
| Migrasi per aplikasi | `MIGRATION_DATABASE_URL` menuju database miliknya memakai role migrator |
| Semua aplikasi | `ENV=production`, `PORT=8080`, `DATABASE_URL` menuju database miliknya memakai role aplikasi, `JWT_PUBLIC_KEY_FILE`, serta token sesuai tabel di bawah |
| Identity | `COMMUNITY_BASE_URL`, `TIMELINE_BASE_URL`, `JWT_SIGNING_KEY_FILE`, `JWT_REFRESH_SECRET`, konfigurasi email, `FRONTEND_URL`, serta konfigurasi penyimpanan bila digunakan |
| Community | `IDENTITY_BASE_URL`, `TIMELINE_BASE_URL` serta konfigurasi penyimpanan dan Firebase bila digunakan |
| Timeline | `COMMUNITY_BASE_URL` |
| Gateway | `ENV=production`, `PORT=8080`, `IDENTITY_BASE_URL`, `COMMUNITY_BASE_URL`, `TIMELINE_BASE_URL`, dan `CORS_ALLOWED_ORIGINS` untuk respons saat aplikasi tidak dapat dijangkau |

Gunakan token acak tersendiri untuk setiap arah komunikasi. Pasang nilai yang sama pada pengirim dan penerima sesuai tabel.

| Variabel | Pengirim | Penerima |
| --- | --- | --- |
| `IDENTITY_TO_COMMUNITY_TOKEN` | Identity | Community |
| `IDENTITY_TO_TIMELINE_TOKEN` | Identity | Timeline |
| `COMMUNITY_TO_IDENTITY_TOKEN` | Community | Identity |
| `COMMUNITY_TO_TIMELINE_TOKEN` | Community | Timeline |
| `TIMELINE_TO_COMMUNITY_TOKEN` | Timeline | Community |

Gunakan origin HTTPS internal yang dapat diakses antar-host untuk setiap `*_BASE_URL`. Atur firewall agar origin aplikasi dapat dijangkau gateway dan aplikasi yang terkait. Publikasikan gateway lewat ingress HTTPS dengan nama domain FE yang sesuai pada konfigurasi CORS aplikasi. Gunakan path `/run/secrets/identity-public.pem` dan `/run/secrets/identity-private.pem` sebagai nilai variabel JWT sesuai mount pada contoh.

Sediakan tiga database dan role yang terpisah. Setel kepemilikan database, izin `CONNECT`, akses skema, dan default privileges untuk role migrator mengikuti pola [bootstrap PostgreSQL lokal](../deploy/postgres/10-services.sql). Gunakan koneksi database TLS dengan verifikasi nama host. Terapkan migrasi tiap database sebelum mengganti container runtime aplikasi yang bersangkutan.

Bangun gateway dengan `docker build --build-arg SERVICE=gateway -t nalakarsa-gateway:release .`, lalu jalankan dengan `docker run` menggunakan berkas env gateway dan bind port yang dijangkau ingress publik. Dockerfile mendukung target kompatibilitas Railway `SERVICE=legacy` dari `internal/legacy/`.

## Cutover data dari monolith

Migrasi aplikasi menyiapkan skema kosong sesuai kepemilikan masing-masing layanan. Sebelum mengalihkan traffic, cadangkan database monolith lalu salin data ke tiga database tujuan dengan UUID sumber dan referensi antardata yang tetap sama. Isi ulang proyeksi profil dan data publik yang dibaca lintas layanan. Impor snapshot follow melalui proses terpisah yang melewati penerbitan event follow baru agar riwayat tidak menghasilkan notifikasi duplikat. Verifikasi jumlah record, referensi, dan konsistensi proyeksi sebelum mengalihkan gateway.
