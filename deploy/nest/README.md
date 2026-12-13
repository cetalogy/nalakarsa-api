# Deploy Nalakarsa di Nest

Mulai dengan **Identity → Community → Timeline → Gateway** untuk uji pertama. Setelah itu setiap rilis memilih satu service dan satu SHA Git penuh. Operator menjalankan bagian Nest melalui SSH sebagai `userdev`. Contoh perintah host menggunakan Bash.

| Service | Container dalam jaringan app | Koneksi database | Pemeriksaan |
| --- | --- | --- | --- |
| Identity | `identity:8080` | `identity_app` / `identity_migrator` → `nalakarsa_identity` | `/readyz`, HTTP 204 |
| Community | `community:8080` | `community_app` / `community_migrator` → `nalakarsa_community` | `/readyz`, HTTP 204 |
| Timeline | `timeline:8080` | `timeline_app` / `timeline_migrator` → `nalakarsa_timeline` | `/readyz`, HTTP 204 |
| Gateway | `gateway:8080`, host `127.0.0.1:18080` | — | `/healthz`, HTTP 200 |

Setiap folder memiliki project Compose `nalakarsa-<service>`. Service backend memakai dua network eksternal. Job migrasi hanya masuk network DB, Gateway hanya masuk network app. PostgreSQL dikelola oleh project infrastruktur yang sudah berjalan. Compose di root repo dan `scripts/dev-setup.sh` digunakan untuk stack development lokal.

## 1. Kirim paket dari Mac

Jika melanjutkan dari hasil `nalakarsa_identity | identity | 1`, migrasi manual Identity sudah selesai. Setelah login kembali, lanjutkan pemasangan paket dan runtime. Pada rilis SHA yang sama, job migrator memeriksa versi yang sudah tercatat. Tanda runtime Identity siap adalah respons HTTP 204 dari `/readyz`.

Di terminal Mac, isi `NEST` dengan hostname/IP yang biasa dipakai untuk SSH. Arsip hanya berisi template dan skrip deployment. Simpan path direktori yang dicetak server untuk langkah berikutnya.

```bash
cd /Users/mymac/nalakarsa-nest
git worktree list
git status --short --branch
NEST='<host-Nest>'
PKG=$(ssh -p 2457 "userdev@$NEST" 'mktemp -d "$HOME/nalakarsa-deploy.XXXXXX"')
(cd deploy/nest && tar -czf - README.md release.sh backup.sh e2e.py network.env.example \
  */compose.yaml */*.env.example) | ssh -p 2457 "userdev@$NEST" "tar -xzf - -C '$PKG'"
printf 'PKG=%s\n' "$PKG"
ssh -p 2457 "userdev@$NEST"
```

## 2. Periksa baseline di Nest

Di shell SSH, isi `PKG` dengan path di atas. Jalankan blok per tahap. Berhenti bila identitas database, mount, subnet, status atau pemilik port berbeda dari hasil yang diharapkan.

```bash
PKG='<direktori-paket-dari-langkah-1>'
ROOT=/opt/nalakarsa
BASE=be223aacee443cb0bb76439009e1482c8b1486a1
cd "$ROOT"
sudo docker compose version
command -v bash flock python3 git
df -h "$ROOT" /var/lib/docker
sudo docker network inspect nalakarsa-app nalakarsa-db \
  --format '{{.Name}} internal={{.Internal}} subnet={{(index .IPAM.Config 0).Subnet}}'
PG=$(sudo docker ps -q --filter label=com.docker.compose.project=nalakarsa-postgres \
  --filter label=com.docker.compose.service=nalakarsa-postgres)
sudo docker inspect "$PG" --format '{{.State.Health.Status}} {{range .Mounts}}{{.Name}} {{end}}'
sudo docker inspect "$PG" --format '{{with index .NetworkSettings.Networks "nalakarsa-db"}}{{json .Aliases}}{{end}}'
sudo docker exec "$PG" sh -ec 'psql -U "${POSTGRES_USER:-postgres}" -d postgres -Atc "SELECT datname FROM pg_database ORDER BY 1"'
sudo ss -ltn '( sport = :18080 )'
sudo docker ps --format 'table {{.Names}}\t{{.Ports}}'
sudo docker image inspect nalakarsa-identity:be223aa --format '{{.Id}}'
```

Gunakan Compose v2.30+ dengan dukungan `env_file.format: raw` dan `config --no-env-resolution` (cek `sudo docker compose config --help`). Cocokkan `172.30.240.0/28` untuk app, `172.30.240.16/28` dan `internal=true` untuk DB, status `healthy`, volume `nalakarsa-postgres_pgdata`, serta tiga database dalam tabel. Template DSN memakai alias `nalakarsa-postgres`; sesuaikan hostname jika hasil inspect menunjukkan alias berbeda. Pastikan port 18080 kosong saat bootstrap. Jika terpakai, pilih port loopback kosong pada `gateway/network.env` dan gunakan port itu di semua uji. Port 80, 443, 5432 dan 8081 tetap milik aplikasi yang sudah berjalan. [Format env Compose](https://docs.docker.com/reference/compose-file/services/#env_file)

Jika inspect image Identity berhasil **dan** Paduka mengenali ID tersebut sebagai build dari checkout bersih `be223aa`, tambahkan tag SHA penuh pada image yang sama. Periksa apakah tag penuh sudah ada terlebih dahulu. Bila sudah ada, cocokkan kedua ID. Bila asal image pendek belum pasti, biarkan skrip membangun dari Git. Jika inspect mengembalikan “No such image”, lanjutkan ke langkah 3.

```bash
sudo docker image inspect "nalakarsa-identity:$BASE" --format '{{.Id}}'
# Hanya jika tag penuh belum ada dan asal image pendek sudah dikonfirmasi
sudo docker tag nalakarsa-identity:be223aa "nalakarsa-identity:$BASE"
sudo docker image inspect "nalakarsa-identity:$BASE" --format '{{.Id}}'
```

## 3. Pasang file di Nest

Di SSH, runner berikut dipasang satu kali. Jalankan dengan akun operator. Direktori deployment, Compose, key, `network.env`, skrip sudo, dan parent-nya harus dikelola admin karena Docker berjalan lewat sudo. Clone `source` dibaca dan di-fetch sebagai `userdev`. Periksa direktori lama sebelum memasang. Blok ini mempertahankan file konfigurasi yang sudah ada. Saat ada versi paket baru, tinjau diff dan pasang perubahan Compose/skrip secara eksplisit.

```bash
sudo install -o root -g root -m 0755 "$PKG/release.sh" /usr/local/sbin/nalakarsa-release
sudo install -o root -g root -m 0755 "$PKG/backup.sh" /usr/local/sbin/nalakarsa-backup
sudo install -d -o root -g root -m 0755 "$ROOT"
for s in identity community timeline gateway; do
  d="$ROOT/$s"
  sudo install -d -o root -g root -m 0755 "$d"
  for f in compose.yaml network.env service.env; do
    case "$f" in
      compose.yaml) src="$PKG/$s/compose.yaml" ;;
      network.env) src="$PKG/network.env.example" ;;
      service.env) src="$PKG/$s/service.env.example" ;;
    esac
    sudo test -e "$d/$f" || sudo install -m 0600 "$src" "$d/$f"
  done
  if [ "$s" != gateway ]; then
    sudo install -d -o root -g root -m 0700 "$d/keys"
    sudo test -e "$d/migrate.env" || sudo install -m 0600 "$PKG/$s/migrate.env.example" "$d/migrate.env"
  fi
done
```

Siapkan autentikasi Git read-only untuk `userdev` ke `cetalogy/nalakarsa-api`. Gunakan mekanisme credential yang sudah bekerja di clone Identity. Contoh di bawah memakai URL HTTPS tanpa token tertanam. Jika clone lama memakai SSH, gunakan URL SSH repo yang sama. Pastikan setiap origin benar. Jalankan tiap blok dengan hasil sukses sebelum melanjutkan.

```bash
REPO=https://github.com/cetalogy/nalakarsa-api.git
for s in identity community timeline gateway; do
  d="$ROOT/$s/source"
  if [ ! -e "$d" ]; then
    sudo install -d -o userdev -g "$(id -gn userdev)" "$d"
    git clone --branch stagging "$REPO" "$d" || break
  fi
  GIT_TERMINAL_PROMPT=0 git -C "$d" ls-remote --exit-code origin refs/heads/stagging || break
done
```

## 4. Isi konfigurasi yang sudah disiapkan di server

Edit file melalui `sudoedit` di Nest. Isi nilai nyata hanya pada file di luar checkout. Mode `raw` memakai baris `NAMA=nilai` tanpa kutip pembungkus. Percent-encode username/password sebagai komponen URL untuk DSN, terutama bila password memuat `@`, `:`, `%`, `#` atau `/`. Pakai kredensial role yang sudah ada. `sslmode=disable` dalam template khusus hop lokal di bridge DB internal. Gunakan parameter TLS yang sudah disiapkan jika PostgreSQL Nest memakai TLS.

```bash
for s in identity community timeline; do
  sudoedit "$ROOT/$s/service.env" "$ROOT/$s/migrate.env"
done
sudoedit "$ROOT/gateway/service.env" "$ROOT/gateway/network.env"
```

- **Identity** memerlukan pasangan Ed25519, secret refresh, tiga token arah, URL Community/Timeline, origin frontend dan konfigurasi email. Isi SMTP yang sudah disiapkan atau gunakan `BREVO_API_KEY` dengan `SMTP_FROM` pengirim terverifikasi dan hapus baris SMTP yang tidak dipakai. Isi Supabase bila alur file akan diuji.
- **Community** memerlukan kunci publik dan empat token arah. Isi Supabase/Firebase jika fitur masing-masing digunakan.
- **Timeline** memerlukan kunci publik dan tiga token arah. **Gateway** hanya memerlukan URL upstream, port dan CORS. Isi origin frontend yang diizinkan pada semua runtime.
- Salin nilai setiap token dari penyimpanan secret server ke kedua file yang memuat **nama variabel yang sama**. Lima nama token pada template mewakili lima arah komunikasi. Pertahankan secret refresh dan pasangan kunci antar-rilis.
- Template memakai `ENV=staging` serta `GIN_MODE=release` untuk HTTP antar-container saat uji internal. Kode `internal/boot/run.go` dan `gateway/main.go` mewajibkan URL upstream HTTPS untuk `ENV=production`.
- Salin PEM yang sudah disiapkan. Kunci privat hanya berada di Identity. Contoh berikut untuk target **yang belum terisi**. Jika file tujuan sudah ada, verifikasi pasangan dan fingerprint sebelum menggantinya. PKCS#8 untuk privat, PKIX untuk publik.

```bash
PRIV='<path-kunci-privat-server>'
PUB='<path-kunci-publik-server>'
sudo openssl pkey -in "$PRIV" -pubout -outform DER | sha256sum
sudo openssl pkey -pubin -in "$PUB" -outform DER | sha256sum
# Kedua hash harus sama. File mount dapat dibaca appuser di image Alpine.
# Direktori keys pada host root:root 0700 membatasi akses host.
sudo test -e "$ROOT/identity/keys/identity-private.pem" || \
  sudo install -o root -g root -m 0444 "$PRIV" "$ROOT/identity/keys/identity-private.pem"
for s in identity community timeline; do
  sudo test -e "$ROOT/$s/keys/identity-public.pem" || \
    sudo install -o root -g root -m 0444 "$PUB" "$ROOT/$s/keys/identity-public.pem"
done
```

Jika ini instalasi pertama dan memang belum ada kunci/secret aplikasi, buat satu pasangan Ed25519 di direktori privat server dengan `openssl genpkey -algorithm Ed25519 -out identity-private.pem` lalu `openssl pkey -in identity-private.pem -pubout -out identity-public.pem`. Pakai `umask 077` dan nama file baru. Untuk secret baru, simpan keluaran `openssl rand -hex 32` langsung ke file privat terpisah per token/secret. Kredensial PostgreSQL memakai nilai yang sudah berpasangan dengan role di volume Nest.

## 5. Backup, rilis dan cek satu per satu di Nest

Sebelum bootstrap atau rilis dengan perubahan skema, cadangkan database pemilik di host PostgreSQL. Pastikan ruang cukup. Perintah menghasilkan dump custom, memeriksa daftar isi dengan `pg_restore --list`, dan mencetak path beserta SHA-256. Salin dump ke penyimpanan backup sesuai kebijakan server. Uji restore ke database terpisah bila perubahan skema berisiko.

```bash
for s in identity community timeline; do
  sudo /usr/local/sbin/nalakarsa-backup "$s" || break
done
```

Dari SSH di Nest, definisikan fungsi dan jalankan perintah berikut satu per satu. Untuk rilis berikutnya, ganti `BASE` dengan SHA penuh yang sudah masuk `origin/stagging` dan panggil hanya service yang dipilih.

```bash
release() {
  printf '%s\n' "$ROOT/$1" "$2" | sudo /usr/local/sbin/nalakarsa-release "$1" "$ROOT/$1"
}
release identity "$BASE"
release community "$BASE"
release timeline "$BASE"
release gateway "$BASE"
```

Tunggu keluaran `Healthy <service> <sha> sha256:...` sebelum perintah berikut. Skrip mengunci direktori per service, memverifikasi commit di histori `stagging` dan membangun dengan Dockerfile root, `--build-arg SERVICE=<service>` serta arsip commit itu. Image full-SHA yang sudah tersedia dipakai kembali. Jika build Alpine/DNS gagal, tahap migrasi dan penggantian container belum dijalankan. Periksa pesan resolusi untuk registry/mirror Alpine dan ulangi perintah yang sama setelah DNS builder pulih.

Untuk aplikasi pemilik DB, container sementara menjalankan `/app/service -migrate` memakai `MIGRATION_DATABASE_URL`. Kode mengambil advisory lock dalam transaksi, membaca `service_schema_migrations` dan hanya menerapkan versi tertunda. Runtime menerima DSN role aplikasi. Gateway langsung mulai tanpa job DB. Periksa hasil dari Nest:

```bash
for s in identity community timeline gateway; do
  id=$(sudo docker ps -q --filter "label=com.docker.compose.project=nalakarsa-$s" \
       --filter "label=com.docker.compose.service=$s")
  sudo docker inspect "$id" --format '{{.Config.Image}} {{.Image}} {{.State.Health.Status}} {{json .NetworkSettings.Ports}}'
  endpoint=readyz
  [ "$s" != gateway ] || endpoint=healthz
  sudo docker exec "$id" wget -S -O /dev/null "http://127.0.0.1:8080/$endpoint"
done
for s in identity community timeline; do
  sudo docker exec "$PG" sh -ec 'psql -U "${POSTGRES_USER:-postgres}" -d "$1" -Atc "SELECT name,version FROM service_schema_migrations"' sh "nalakarsa_$s"
done
curl --fail --silent --show-error http://127.0.0.1:18080/healthz
```

Hasil bootstrap `be223aa` yang diharapkan adalah `identity|1`, `community|1`, `timeline|1`, empat container healthy, lalu JSON Gateway dengan `status=ok`. Binding host hanya pada Gateway. Target CI/CD berikutnya bisa diverifikasi dengan membandingkan ID dan `StartedAt` keempat container sebelum/sesudah tag satu service. Bila migrasi gagal, baca `sudo less "$ROOT/<service>/migration-last.log"` di server. Bila readiness gagal, periksa log runtime dengan `sudo docker logs --tail 80 <container-id>` dan status project. Log aplikasi bisa memuat informasi akun.

## 6. Uji E2E lewat Gateway

Untuk akun QA baru, jalankan `python3 "$PKG/e2e.py" --port 18080 --register` melalui SSH di Nest. Skrip meminta OTP dari inbox lalu meneruskan ke login dan uji diskusi. Untuk akun yang sudah terverifikasi, gunakan perintah tanpa `--register` di bawah. Jika memakai Bruno dari Mac, buka tunnel berikut. Isi `baseUrl=http://127.0.0.1:28080/api/v1` dan gunakan inbox uji yang dapat menerima OTP dari Identity. Respons yang diharapkan adalah 201 untuk registrasi dan 200 untuk verifikasi. [Skenario Bruno Auth dan Email](../../docs/md/QA/BRUNO_AUTH_EMAIL_TEST.md)

```bash
# Terminal lain di Mac. Biarkan tunnel aktif selama Bruno dipakai.
ssh -N -p 2457 -L 127.0.0.1:28080:127.0.0.1:18080 "userdev@$NEST"
```

Jalankan di **SSH Nest**, langsung ke port loopback Gateway. Skrip meminta email dan password di terminal. Gunakan `--port` jika binding diubah.

```bash
python3 "$PKG/e2e.py" --port 18080
```

Uji mengharapkan HTTP 404 pada API internal, 401 pada profil tanpa token, lalu login, baca profil dan dashboard, buat diskusi QA di Community dan tunggu hingga ID yang sama muncul pada feed Timeline. Skrip menghapus diskusi uji dan logout saat selesai. Jika proses terputus paksa, periksa diskusi bertitel `Nest QA` milik akun uji. Alur ini mengambil skenario dari [skrip E2E repo](../../scripts/e2e.py). Suite lengkap lokal memakai Mailpit, fixture SQL dan project Compose lokal. Simpan baris PASS serta SHA rilis untuk bukti E2E Nest.

## 7. Aktifkan CD per service

### Timeline di Nest

Nest mengambil rilis lewat HTTPS keluar. Operator menjalankan perintah server melalui sesi SSH. Tag `nest/timeline/*` baru memicu workflow `Prepare Timeline release for Nest`. Setelah CI Timeline lulus, job `ready-for-nest` memakai environment `nest-timeline` dan aturan tag yang sudah dikonfigurasi. Job ini mengonfirmasi kelayakan rilis. Hasil deploy dan kesehatan aplikasi tercatat di Nest.

Pertahankan pembatasan pembuatan, perubahan, dan penghapusan tag rilis pada operator yang berwenang. Akses keluar yang diperlukan adalah HTTPS ke `api.github.com` dan `github.com`, serta akses registry yang sudah dipakai build di Nest. Repo publik ini dapat diperiksa melalui API tanpa token. Operator sudah memasang izin sudo noninteraktif untuk `/usr/local/sbin/nalakarsa-release timeline /opt/nalakarsa/timeline`.

Pasang paket dari **SHA penuh hasil merge yang telah direview**. Jalankan di Nest sebagai `userdev`:

```bash
SRC=/opt/nalakarsa/timeline/source
REV='<SHA-penuh-hasil-merge>'
git -C "$SRC" fetch --no-tags origin stagging &&
git -C "$SRC" merge-base --is-ancestor "$REV" FETCH_HEAD &&
DIR=$(mktemp -d) &&
git -C "$SRC" archive --output="$DIR/pull.tar" "$REV" deploy/nest/pull-timeline &&
tar -xf "$DIR/pull.tar" -C "$DIR" &&
sudo bash "$DIR/deploy/nest/pull-timeline/install.sh"
```

Installer mencocokkan image dan health container dengan entri terakhir dalam `releases.log` saat inisialisasi. Timer menjalankan satu proses sebagai `userdev` setiap lima menit. Terbitkan tag baru untuk SHA yang memuat workflow ini setelah merge. Untuk verifikasi pertama, jalankan pemeriksaan setelah CI tag selesai dan sebelum menyalakan timer:

```bash
python3 -I /usr/local/lib/nalakarsa/pull-timeline.py --check
sudo systemctl start nalakarsa-timeline-pull.service
sudo journalctl -u nalakarsa-timeline-pull.service -n 25 --no-pager
```

Cocokkan baris `Healthy timeline` dengan SHA tag. Jalankan E2E langkah 6, kemudian aktifkan pemantauan dengan `sudo systemctl enable --now nalakarsa-timeline-pull.timer`. Skrip memeriksa run terbaru, hasil gate, tag yang masih menunjuk SHA yang diuji, dan urutan commit terhadap rilis sehat serta `stagging`. Percobaan yang sudah diproses tercatat di `/var/lib/nalakarsa-timeline-pull/state.json`. Bila deploy di Nest gagal, periksa journal, kondisi container, dan log migrasi terlebih dahulu. Untuk mencoba SHA yang sama setelah perbaikan, jalankan **Re-run all jobs** pada run tag tersebut dan tunggu gate lulus kembali. Untuk rollback manual, hentikan timer, tunggu service selesai, lalu ikuti langkah 8. Aktifkan kembali timer saat siap menerima rilis berikutnya.

### Identity, Community, dan Gateway melalui SSH

Di GitHub, buat **Environments** bernama `nest-identity`, `nest-community`, dan `nest-gateway`. Pada masing-masing environment, pilih deployment tag rule `nest/<service>/*`. Batasi pembuatan/perubahan/penghapusan tag rilis melalui repository ruleset kepada operator rilis. Runner GitHub harus dapat menjangkau port SSH host tersebut.

| Jenis | Nama | Nilai untuk Nest |
| --- | --- | --- |
| Variable | `DEPLOY_HOST` | hostname atau IPv4 host |
| Variable | `DEPLOY_PORT` | `2457` |
| Variable | `DEPLOY_USER` | `userdev` |
| Variable | `DEPLOY_DIR` | path absolut, misalnya `/opt/nalakarsa/timeline` |
| Secret | `DEPLOY_SSH_KEY` | private key CD tersendiri untuk service ini |
| Secret | `DEPLOY_KNOWN_HOSTS` | baris pinned `[hostname]:2457 ssh-ed25519 <public-host-key>`, sesuai host di variable |

Untuk memperoleh host key lewat sesi Nest yang sudah dipercaya, jalankan `sudo ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`. Bentuk baris known_hosts dari public key tersebut. Di Mac, buat empat key deploy tersendiri bila belum tersedia (`ssh-keygen -t ed25519 -f <path-baru>`). Runner menggunakan key noninteraktif. Tempatkan private key hanya di secret GitHub untuk environment terkait. Key ini berbeda dari key Git read-only server dan key JWT aplikasi.

Di **Nest**, tambahkan satu baris per **public key CD** ke `~userdev/.ssh/authorized_keys`. Gunakan service/direktori yang sesuai pada setiap baris, pertahankan baris SSH operator yang sudah ada, mode direktori 0700 dan file 0600. Contoh untuk Community:

```text
restrict,command="sudo -n /usr/local/sbin/nalakarsa-release community /opt/nalakarsa/community" ssh-ed25519 <PUBLIC_KEY_CD_COMMUNITY> nest-community
```

Melalui `sudo visudo -f /etc/sudoers.d/nalakarsa-release` berikan sudo noninteraktif hanya untuk pasangan perintah dan argumen yang digunakan forced command. File root:root 0440. Validasi dengan `sudo visudo -cf /etc/sudoers`. Operator tetap menggunakan sudo interaktif untuk backup dan rollback.

```sudoers
userdev ALL=(root) NOPASSWD: /usr/local/sbin/nalakarsa-release identity /opt/nalakarsa/identity
userdev ALL=(root) NOPASSWD: /usr/local/sbin/nalakarsa-release community /opt/nalakarsa/community
userdev ALL=(root) NOPASSWD: /usr/local/sbin/nalakarsa-release timeline /opt/nalakarsa/timeline
userdev ALL=(root) NOPASSWD: /usr/local/sbin/nalakarsa-release gateway /opt/nalakarsa/gateway
```

Di **Mac**, setelah paket direview, commit pada branch `infra/nest-services`, push branch dan gabungkan PR ke `stagging`. Pilih SHA **yang memuat workflow baru**. CI rutin pada feature branch/PR tetap berjalan. Push tag baru yang menunjuk commit terpilih untuk meminta rilis. Contoh ini mengaktifkan Timeline saja:

```bash
cd /Users/mymac/nalakarsa-nest
git fetch origin stagging
SHA=$(git rev-parse origin/stagging)
git show -s --oneline "$SHA"
git show "$SHA:.github/workflows/nest-timeline-release.yml" | grep 'nest/timeline/'
TAG="nest/timeline/$(git rev-parse --short=12 "$SHA")"
git tag "$TAG" "$SHA"
git push origin "refs/tags/$TAG"
```

Untuk Timeline, ikuti pemeriksaan lokal di atas. Untuk service lain, ganti `timeline` pada prefix. CI menguji dan membangun service pada SHA tag, lalu job deploy memakai SSH yang dipasangi host key dan mengirim directory beserta SHA ke forced command. Nest membangun image akhir secara lokal. Tidak ada registry aplikasi yang perlu disiapkan. Jika retry untuk SHA sama diperlukan, gunakan **Re-run failed jobs** pada run tag tersebut. Sebelum melepas tag yang mengubah skema, jalankan backup service di langkah 5. Catat URL run, SHA, image ID, health dan hasil E2E. [Filter tag GitHub Actions](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/trigger-a-workflow)

## 8. Rollback satu service di Nest

Contoh untuk Timeline. `releases.log` mencatat SHA dan image ID lokal **setelah** readiness berhasil. Simpan image lama. Pilih SHA dari rilis sehat yang dituju, periksa image masih cocok, dan cocokkan konfigurasi server dengan versi lama. Jika ada perubahan file env/Compose/key, pulihkan versi konfigurasi yang kompatibel dari backup konfigurasi server.

```bash
s=timeline
d="$ROOT/$s"
sudo tail -10 "$d/releases.log"
OLD='<40-karakter-SHA-rilis-sehat>'
sudo docker image inspect "nalakarsa-$s:$OLD" --format '{{.Id}}'
sudo docker exec "$PG" sh -ec 'psql -U "${POSTGRES_USER:-postgres}" -d "$1" -Atc "SELECT name,version FROM service_schema_migrations"' sh "nalakarsa_$s"
```

Cek daftar migrasi yang diteruskan ke `boot.Run` di `<service>/main.go` pada SHA lama (`git -C "$d/source" show "$OLD:$s/main.go"`). Runtime mengharuskan versi skema **sama persis** dengan jumlah migrasi di binary. Jika sama dan perubahan data kompatibel, jalankan:

```bash
printf '%s\n' "$d" "$OLD" | sudo /usr/local/sbin/nalakarsa-release "$s" "$d" rollback
```

Mode rollback hanya menjalankan image dengan ID yang pernah tercatat sehat, tanpa build atau migrasi. Periksa health dan ulangi E2E. Jika `up --wait` gagal, container rilis baru bisa sudah menggantikan yang lama; periksa kondisi aktual sebelum pemulihan. Jika versi skema sudah maju, pilih perbaikan maju atau rencanakan pemulihan DB service dari dump ke **database terpisah** dengan owner/grant yang sesuai. Hentikan penulisan service itu saat cutover, perhitungkan data sejak backup dan status outbox/proyeksi, verifikasi restore, lalu ubah DSN service dan migrator sebelum menghidupkan binary kompatibel. Rollback Gateway cukup memakai SHA image sebelumnya.

## Memindahkan satu service ke VPS

Pasang file dan source service itu di VPS tujuan. Ubah empat variable target dan dua secret SSH environment-nya, forced command, serta path sudoers. Sediakan network lokal yang dibutuhkan atau sesuaikan Compose untuk jaringan privat baru. Sediakan endpoint HTTPS privat dengan sertifikat yang dipercaya semua pemanggil. Ganti seluruh `*_BASE_URL` yang menunjuk service pindahan pada Gateway dan peer terkait, ganti origin peer pada service pindahan, lalu terapkan konfigurasi pada pemanggil yang berubah. Set `ENV=production` bila seluruh upstream yang dipakainya sudah HTTPS. Docker DNS seperti `timeline` hanya berlaku di network host asal.

Untuk pemilik data, salin **database service itu** pada cutover terkoordinasi, beserta role, grant/default privileges, versi skema, outbox dan proyeksinya. Pulihkan dan verifikasi di tujuan, ubah kedua DSN, gunakan TLS `verify-full` untuk koneksi antarhost, dan pertahankan public key serta token arah yang bersesuaian. Jalankan satu runtime penulis aktif pada saat cutover. Ulangi readiness, E2E Gateway dan verifikasi pengiriman event. Volume PostgreSQL bersama di Nest tetap menampung database service lain.

## Bukti saat handoff

| Lingkungan | Hasil |
| --- | --- |
| Docker lokal, kode aplikasi `be223aa` | Keempat image berhasil dibangun. Tiga migrasi selesai di PostgreSQL uji. Empat project aplikasi healthy. Uji Gateway pada port lokal 38970 berhasil dari login akun terverifikasi hingga diskusi muncul di feed, penghapusan diskusi dan logout. Fixture lokal memakai Mailpit dan sertifikat uji. |
| Skrip rilis lokal | Sintaks Bash dan YAML diperiksa. Simulasi CLI memeriksa pilihan project, penghentian saat migrasi gagal, penolakan DSN salah, dan rollback tanpa migrasi. |
| GitHub, CI sebelum paket CD | [Identity](https://github.com/cetalogy/nalakarsa-api/actions/runs/48971858018), [Community](https://github.com/cetalogy/nalakarsa-api/actions/runs/48973029856), [Timeline](https://github.com/cetalogy/nalakarsa-api/actions/runs/48973528738), dan [Gateway](https://github.com/cetalogy/nalakarsa-api/actions/runs/48974412544) berhasil pada commit PR masing-masing. Workflow tag dengan job SSH baru menunggu publikasi paket dan rilis pertama. |
| Nest, rilis manual oleh operator | Pada baseline `be223aa`, skrip rilis melaporkan `Healthy` untuk Identity, Community, Timeline, dan Gateway. GET `http://127.0.0.1:18080/healthz` mengembalikan `{"status":"ok","service":"gateway"}`. PostgreSQL healthy dengan volume `nalakarsa-postgres_pgdata`; query Identity menghasilkan `identity\|1`. Pada 13 Desember 2026, uji operator melalui Gateway berhasil dari registrasi (201), verifikasi OTP dan login (200), hingga pembacaan profil dan dashboard. Diskusi dibuat di Community (201), muncul dengan ID yang sama di feed Timeline, lalu berhasil dihapus dan sesi logout (200). API internal mengembalikan 404 dan profil tanpa token mengembalikan 401. CD dari GitHub dan rollback satu service di Nest masih menunggu verifikasi. |
