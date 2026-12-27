#!/usr/bin/env bash
# Panelin yeni sürümünü sunucuya kurar (varsayılan: hestia; TRADER_HOST ile
# değişir). İlk kurulum için önce deploy/kurulum.sh çalıştırılır.
#
# Sıra önemli: testler önce koşar, çünkü kırık bir binary'yi kurmaktansa hiç
# kurmamak yeğdir. Veritabanı yedeği servis DURDUKTAN sonra alınır — SQLite
# WAL'ı ancak temiz kapanışta veritabanına birleştirir, çalışırken kopyalanan
# dosya yarım kalmış bir yedektir.
#
# Doğrulama düşerse kurulum kendini geri alır: önce önceki binary (veritabanına
# dokunmadan), o da açılmazsa kurulum öncesi veritabanı, değiştiyse nginx
# sitesi de. Geri alma yolu kullanılmadan güvenilmez; REHEARSE_ROLLBACK=1
# kurulumu tamamlar, doğrulama geçse de geri alır ve önceki sürümün yeniden
# ayağa kalktığını doğrular (ardından normal kurulum yeniden koşulur).
set -euo pipefail

HOST="${TRADER_HOST:-hestia}"
BIN=/usr/local/bin/trader
BACKUP=/var/backups/trader
STAMP="$(date +%Y%m%d-%H%M%S)"
STAGE="/tmp/trader-deploy-$STAMP"

# Mimari sunucudan okunur: A1 arm64'tü, hestia amd64. Yanlış mimarideki binary
# kurulumdan sonra "exec format error" ile servisi düşürür, o yüzden tahmin
# edilmez.
# Bağlanamamak ayrı söylenir: bazı ağlar dışarıya 22. portu kapatıyor ve bu
# durumda boş bir cevap "bilinmeyen mimari" gibi yanıltıcı bir hata veriyordu.
remote_arch="$(ssh -o ConnectTimeout=15 "$HOST" uname -m)" || {
  echo "sunucuya bağlanılamadı ($HOST) — bu ağ SSH'yi (22) engelliyor olabilir"; exit 1; }
case "$remote_arch" in
  x86_64)  ARCH=amd64 ;;
  aarch64) ARCH=arm64 ;;
  *) echo "bilinmeyen sunucu mimarisi"; exit 1 ;;
esac
OUT="$(mktemp -d)/trader-$ARCH"

say() { printf '\n\033[1m%s\033[0m\n' "$*"; }

say "1/6  testler"
go vet ./...
go test ./...
if command -v deno >/dev/null 2>&1; then
  for t in web/tests/*_test.js; do deno run --allow-read "$t" >/dev/null; done
  echo "  tarayıcı testleri de geçti"
fi

# Bilinen açık varken kurulum durur. Araç zinciri go.mod'a sabitli olduğu için
# bu tarama asıl olarak yeni yayımlanan açıkları yakalar: kod hiç değişmeden
# de bir gün "açıklı" hâle gelinir. SKIP_VULN=1 sadece ağ erişimi yokken
# acil bir kurulum gerekiyorsa kullanılmalı.
if [ "${SKIP_VULN:-0}" != "1" ]; then
  echo "  bilinen açık taraması…"
  # Araç açık bulunca 3 ile çıkar; başka her kalış (bağlantı koptu, veritabanı
  # cevap vermedi) taramanın yapılamadığını söyler, açık olduğunu değil.
  scan="$(go run golang.org/x/vuln/cmd/govulncheck@latest ./... 2>&1 > /dev/null)" || {
    case "$scan" in
      *"exit status 3"*) echo "  AÇIK BULUNDU — ayrıntı için: go run golang.org/x/vuln/cmd/govulncheck@latest ./..." ;;
      *) echo "  TARAMA YAPILAMADI, açık bulunduğu anlamına gelmez; bağlantıyı denetleyip yeniden dene:"; printf '%s\n' "$scan" | tail -3 ;;
    esac
    exit 1
  }
  echo "  açık yok"
fi

say "2/6  $ARCH derleme ($HOST)"
# The commit goes into the binary: /api/health and the account menu name it,
# so a fix deployed between milestones is still told apart.
BUILD=$(git rev-parse --short HEAD 2>/dev/null || echo unknown)
git diff --quiet HEAD -- . ":(exclude)*_test.go" 2>/dev/null || BUILD="$BUILD-dirty"
CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -trimpath -ldflags="-s -w -X trader/internal/server.Build=$BUILD" -o "$OUT" ./cmd/trader
ls -la "$OUT"

# verify answers whether the server runs a good release now: the service up,
# the schema whole, the account socket there, and the pages right through
# nginx. Each part is one ssh, joined with &&, so a failure anywhere is the
# function's answer (set -e does not reach inside a function called in a
# condition).
verify() {
  # Sabit bir bekleme yetmiyor: açılışta yarım kalmış WAL birleştirilip göçler
  # koşuyor ve küçük makinede bu ~10 sn sürüyor. Hazır olana kadar beklenir.
  ssh "$HOST" 'for i in $(seq 60); do
    curl -sf -o /dev/null -H "Host: 127.0.0.1" http://127.0.0.1:8711/api/health && { echo "  servis ${i} sn içinde hazır"; exit 0; }
    sleep 1
  done; echo "  servis 60 sn içinde açılmadı"; exit 1' </dev/null &&
  ssh "$HOST" bash -s <<'EOF'
set -e
systemctl is-active trader.service
# Göç sessizce yarım kalabiliyor: temiz log yeterli kanıt değil, bu yüzden
# şemaya gerçekten dokunan bir okuma yapılıyor.
# Giriş geldiğinden beri oturumsuz bir veri ucu yok; derin sağlık denetimi
# göçün dokunduğu her tabloyu sonradan eklenen sütunlarıyla sorguluyor.
code=$(curl -sS -o /dev/null -w "%{http_code}" -H "Host: 127.0.0.1" \
  "http://127.0.0.1:8711/api/health?deep=1" --max-time 20)
echo "  şema denetimi: $code"
[ "$code" = "200" ] || { echo "  ŞEMA BOZUK"; exit 1; }
sudo test -S /var/lib/trader/admin.sock && echo "  hesap yönetimi soketi: var" || { echo "  hesap yönetimi soketi YOK"; exit 1; }

# Tarayıcının izlediği yol nginx üzerinden geçer, uygulamaya doğrudan sormak
# onu atlar. nginx bir varlığı kestiğinde uygulama logu tertemiz görünür ve
# panel yine de açılmaz: chart kütüphanesi bir kez tam böyle kaybolmuştu,
# bilinen-kötü-yol listesindeki "/vendor/" deseni onu da 444 ile keserek
# (kütüphane bu yüzden artık /lib/ altında). Sayfalar dosyaları /v/<sürüm>/
# altından bağlar; o yollar da burada yoklanır.
# Oturumsuz: giriş sayfası ve onun dosyaları 200, panelin kendisi 401.
# 401 iki şeyi birden kanıtlar: nginx isteği geçirdi (444 kesişi curl
# çıktısında 000 görünür) ve uygulamanın kapısı kapalı. 200 gelirse panel girişsiz
# açıktır — kurulum orada durur.
check() {
  c=$(curl -sSk -o /dev/null -w "%{http_code}" -H "Host: trader.yigitsabanci.com" \
    "https://127.0.0.1$1" --max-time 20)
  echo "  nginx $1: $c"
  [ "$c" = "$2" ] || { echo "  BEKLENEN $2 — $1 yanlış yanıt veriyor"; exit 1; }
}
for p in /login /login.js /register /forgot /authpages.js /style.css /themes.css /themeboot.js /v/0/login.js /v/0/style.css /v/0/lib/fonts/inter-latin-wght-normal.woff2 /v/0/lib/fonts/inter-tr-wght-normal.woff2; do check "$p" 200; done
for p in /app.js /chart.js /lib/lightweight-charts.js /v/0/app.js /v/0/lib/lightweight-charts.js /api/watchlist; do check "$p" 401; done
check / 302

sudo journalctl -u trader.service --since "1 minute ago" --no-pager | tail -3
EOF
}

# put_back_binary stops the service, puts the binary from before this run
# back and starts it. The database is left as the new release left it: the
# migrations only ever add, so the previous release reads it.
put_back_binary() {
  ssh "$HOST" bash -s -- "$STAMP" "$BIN" "$BACKUP" <<'EOF'
set -e
sudo systemctl stop trader.service
if sudo test -e "$3/trader.bin-$1"; then
  sudo install -m 0755 -o root -g root "$3/trader.bin-$1" "$2"
  echo "  önceki binary geri kondu"
else
  echo "  önceki binary yedeği yok — ilk kurulum, ya da değişimden önce durdu"
fi
sudo systemctl start trader.service
EOF
}

# put_back_db is the last resort, for a release whose migration the previous
# binary cannot read: the database copied before the swap goes back, and
# whatever was written since (a minute or two) is lost.
put_back_db() {
  ssh "$HOST" bash -s -- "$STAMP" "$BACKUP" <<'EOF'
set -e
sudo test -e "$2/trader.db-$1" || { echo "  kurulum öncesi veritabanı yedeği yok"; exit 1; }
sudo systemctl stop trader.service
sleep 2
# The failed run's WAL would be replayed onto the restored file: it goes too.
sudo rm -f /var/lib/trader/trader.db-wal /var/lib/trader/trader.db-shm
sudo cp -a "$2/trader.db-$1" /var/lib/trader/trader.db
sudo systemctl start trader.service
echo "  kurulum öncesi veritabanı geri kondu"
EOF
}

# put_back_site restores the nginx site this run replaced, if it replaced one.
put_back_site() {
  ssh "$HOST" bash -s -- "$STAGE" "$STAMP" "$BACKUP" <<'EOF'
set -e
sudo test -e "$3/trader.conf-$2" || exit 0
sudo cp "$3/trader.conf-$2" "$1/trader.conf.prev"
sudo bash "$1/install.sh" "$1/trader.conf.prev" "$2-geri" </dev/null
EOF
}

cleanup() { ssh "$HOST" "sudo rm -rf '$STAGE'" </dev/null || true; }

# recover undoes what this run changed, newest first, and checks each step.
# The deploy ends as failed either way: a rollback that worked is still a
# release that did not.
recover() {
  say "KURULUM BAŞARISIZ: $1 — geri alınıyor"
  put_back_site || echo "  nginx sitesi geri konamadı"
  if [ "$SWAPPED" = 1 ]; then
    if put_back_binary && verify; then
      say "önceki sürüm çalışıyor — veritabanına dokunulmadı"; cleanup; exit 1
    fi
    say "önceki binary de doğrulanmadı — kurulum öncesi veritabanı geri konuyor"
    if put_back_db && verify; then
      say "önceki sürüm ve kurulum öncesi veritabanı çalışıyor — aradaki yazımlar kayboldu"; cleanup; exit 1
    fi
  elif verify; then
    say "önceki sürüm çalışıyor"; cleanup; exit 1
  fi
  say "GERİ ALMA DA BAŞARISIZ — sunucuya elle bakılmalı: ssh $HOST journalctl -u trader.service -n 80"
  exit 1
}
SWAPPED=0

say "3/6  yükleme"
ssh "$HOST" "mkdir -p '$STAGE'" </dev/null
scp -Cq "$OUT" "$HOST:$STAGE/trader" # sıkıştırılınca 21 yerine 8,5 MB
scp -q deploy/nginx/trader.conf deploy/nginx/install.sh deploy/offsite/trader-offsite-backup.sh \
  deploy/offsite/trader-offsite-backup.service deploy/offsite/trader-offsite-backup.timer "$HOST:$STAGE/"
# Aktarım sessizce bozulursa bunu kurmadan önce bilmek gerekir.
want="$(shasum -a 256 "$OUT" | cut -d' ' -f1)"
got="$(ssh "$HOST" "sha256sum '$STAGE/trader'" </dev/null | cut -d' ' -f1)"
[ "$want" = "$got" ] || { echo "sağlama uyuşmuyor, kurulum iptal"; cleanup; exit 1; }
echo "  sağlama tamam"

say "4/6  sunucu dosyaları"
# The off-site backup is set up once by deploy/offsite/kur.sh, which needs the
# owner's age key. After that its script and timer follow the repo from here:
# a fix to them used to wait for someone to remember the server's copy.
ssh "$HOST" bash -s -- "$STAGE" <<'EOF' || { echo "dış yedek dosyaları kurulamadı, kurulum iptal"; cleanup; exit 1; }
set -e
if ! sudo test -e /usr/local/sbin/trader-offsite-backup; then
  echo "  dış yedek: kurulu değil (deploy/offsite/kur.sh)"; exit 0
fi
changed=""
put() {
  sudo cmp -s "$1" "$2" && return 0
  sudo install -m "$3" -o root -g root "$1" "$2"
  changed="$changed $(basename "$2")"
}
put "$1/trader-offsite-backup.sh" /usr/local/sbin/trader-offsite-backup 0750
put "$1/trader-offsite-backup.service" /etc/systemd/system/trader-offsite-backup.service 0644
put "$1/trader-offsite-backup.timer" /etc/systemd/system/trader-offsite-backup.timer 0644
case "$changed" in *.service* | *.timer*) sudo systemctl daemon-reload ;; esac
echo "  dış yedek: ${changed:- değişmedi}"
EOF
# The site is the repo's deploy/nginx/trader.conf; a change is tested by nginx
# before it stays and put back if this run fails later.
ssh "$HOST" "sudo bash '$STAGE/install.sh' '$STAGE/trader.conf' '$STAMP'" </dev/null ||
  recover "nginx sitesi kurulamadı"

say "5/6  yedek + değişim"
SWAPPED=1
ssh "$HOST" bash -s -- "$STAGE" "$STAMP" "$BIN" "$BACKUP" <<'EOF' || recover "binary değiştirilemedi"
set -e
sudo systemctl stop trader.service
sleep 2
# The copies hold every account's password hash and sessions, and the
# server runs other sites and users: the folder is root's alone and each
# copy 0600 (cp -a kept the database's 0644, under a 0755 /var/backups).
sudo mkdir -p "$4"
sudo chmod 0700 "$4"
# İlk kurulumda ikisi de henüz yok: servis hiç çalışmadığı için systemd
# /var/lib/trader bağlantısını da kurmamıştır.
if sudo test -e /var/lib/trader/trader.db; then sudo cp -a /var/lib/trader/trader.db "$4/trader.db-$2"; fi
sudo find "$4" -maxdepth 1 -name 'trader.db-*' -exec chmod 0600 {} +
if sudo test -e "$3"; then sudo cp -a "$3" "$4/trader.bin-$2"; fi
sudo install -m 0755 -o root -g root "$1/trader" "$3"
sudo systemctl start trader.service
EOF

say "6/6  doğrulama"
verify || recover "doğrulama geçmedi"
if [ "${REHEARSE_ROLLBACK:-0}" = 1 ]; then
  recover "prova (REHEARSE_ROLLBACK=1) — doğrulama geçti, geri alma deneniyor"
fi

# Her kurulum ~12MB binary + veritabanı bırakıyor. Geri alma pratikte son bir
# iki sürüme yapılır, o yüzden beşten eskisi atılıyor; aksi hâlde yedek klasörü
# sessizce diski yer. Başarısız bir kurulum hiçbirini silmez.
# Bütünüyle root olarak koşar: klasör 0700, içine başka kullanıcı giremez.
# Eskiden yalnız rm sudo'luydu; klasör kilitlenince cd düştü, döngü ev
# klasöründe koştu ve hiçbir yedek silinmedi.
ssh "$HOST" sudo bash -s -- "$BACKUP" <<'EOF'
cd "$1" || { echo "  yedek klasörüne girilemedi, eskiler silinmedi"; exit 0; }
for k in trader.bin trader.db trader.conf; do
  ls -1t "$k"-* 2>/dev/null | tail -n +6 | xargs -r rm -f
done
echo "  yedek klasörü: $(du -sh . | cut -f1)"
EOF
cleanup

say "bitti — https://trader.yigitsabanci.com"
echo "geri almak için: ssh $HOST 'sudo install -m 0755 $BACKUP/trader.bin-$STAMP $BIN && sudo systemctl restart trader.service'"
