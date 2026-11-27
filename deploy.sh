#!/usr/bin/env bash
# Panelin yeni sürümünü sunucuya kurar (varsayılan: hestia; TRADER_HOST ile
# değişir). İlk kurulum için önce deploy/kurulum.sh çalıştırılır.
#
# Sıra önemli: testler önce koşar, çünkü kırık bir binary'yi kurmaktansa hiç
# kurmamak yeğdir. Veritabanı yedeği servis DURDUKTAN sonra alınır — SQLite
# WAL'ı ancak temiz kapanışta veritabanına birleştirir, çalışırken kopyalanan
# dosya yarım kalmış bir yedektir.
set -euo pipefail

HOST="${TRADER_HOST:-hestia}"
BIN=/usr/local/bin/trader
BACKUP=/var/backups/trader
STAMP="$(date +%Y%m%d-%H%M%S)"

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

say "1/5  testler"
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
  go run golang.org/x/vuln/cmd/govulncheck@latest ./... > /dev/null || {
    echo "  AÇIK BULUNDU — ayrıntı için: go run golang.org/x/vuln/cmd/govulncheck@latest ./..."
    exit 1
  }
  echo "  açık yok"
fi

say "2/5  $ARCH derleme ($HOST)"
# The commit goes into the binary: /api/health and the account menu name it,
# so a fix deployed between milestones is still told apart.
BUILD=$(git rev-parse --short HEAD 2>/dev/null || echo unknown)
git diff --quiet HEAD -- . ":(exclude)*_test.go" 2>/dev/null || BUILD="$BUILD-dirty"
CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -trimpath -ldflags="-s -w -X trader/internal/server.Build=$BUILD" -o "$OUT" ./cmd/trader
ls -la "$OUT"

say "3/5  yükleme"
scp -q "$OUT" "$HOST:/tmp/trader-new"
# Aktarım sessizce bozulursa bunu kurmadan önce bilmek gerekir.
want="$(shasum -a 256 "$OUT" | cut -d' ' -f1)"
got="$(ssh "$HOST" 'sha256sum /tmp/trader-new' | cut -d' ' -f1)"
[ "$want" = "$got" ] || { echo "sağlama uyuşmuyor, kurulum iptal"; exit 1; }
echo "  sağlama tamam"

say "4/5  yedek + değişim"
ssh "$HOST" "
  set -e
  sudo systemctl stop trader.service
  sleep 2
  sudo mkdir -p $BACKUP
  # İlk kurulumda ikisi de henüz yok: servis hiç çalışmadığı için systemd
  # /var/lib/trader bağlantısını da kurmamıştır.
  if sudo test -e /var/lib/trader/trader.db; then sudo cp -a /var/lib/trader/trader.db $BACKUP/trader.db-$STAMP; fi
  if sudo test -e $BIN; then sudo cp -a $BIN $BACKUP/trader.bin-$STAMP; fi
  sudo install -m 0755 -o root -g root /tmp/trader-new $BIN
  rm -f /tmp/trader-new
  sudo systemctl start trader.service
"

# Her kurulum ~12MB binary + veritabanı bırakıyor. Geri alma pratikte son bir
# iki sürüme yapılır, o yüzden beşten eskisi atılıyor; aksi hâlde yedek klasörü
# sessizce diski yer.
ssh "$HOST" "
  cd $BACKUP
  ls -1t trader.bin-* 2>/dev/null | tail -n +6 | xargs -r sudo rm -f
  ls -1t trader.db-*  2>/dev/null | tail -n +6 | xargs -r sudo rm -f
  echo \"  yedek klasörü: \$(sudo du -sh $BACKUP | cut -f1)\"
"

say "5/5  doğrulama"
# Sabit bir bekleme yetmiyor: açılışta yarım kalmış WAL birleştirilip göçler
# koşuyor ve küçük makinede bu ~10 sn sürüyor. Hazır olana kadar beklenir.
ssh "$HOST" 'for i in $(seq 60); do
  curl -sf -o /dev/null -H "Host: 127.0.0.1" http://127.0.0.1:8711/api/health && { echo "  servis ${i} sn içinde hazır"; exit 0; }
  sleep 1
done; echo "  servis 60 sn içinde açılmadı"; exit 1'
ssh "$HOST" '
  set -e
  systemctl is-active trader.service
  # Göç sessizce yarım kalabiliyor: temiz log yeterli kanıt değil, bu yüzden
  # şemaya gerçekten dokunan bir okuma yapılıyor.
  # Giriş geldiğinden beri oturumsuz bir veri ucu yok; derin sağlık denetimi
  # göçün dokunduğu her tabloyu sonradan eklenen sütunlarıyla sorguluyor.
  code=$(curl -sS -o /dev/null -w "%{http_code}" -H "Host: 127.0.0.1" \
    "http://127.0.0.1:8711/api/health?deep=1" --max-time 20)
  echo "  şema denetimi: $code"
  [ "$code" = "200" ] || { echo "  ŞEMA BOZUK — geri alma: sudo install -m 0755 '"$BACKUP"'/trader.bin-'"$STAMP"' '"$BIN"'"; exit 1; }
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
  for p in /login /login.js /register /forgot /authpages.js /style.css /v/0/login.js /v/0/style.css /v/0/lib/fonts/inter-latin-wght-normal.woff2 /v/0/lib/fonts/inter-latin-ext-wght-normal.woff2; do check "$p" 200; done
  for p in /app.js /chart.js /lib/lightweight-charts.js /v/0/app.js /v/0/lib/lightweight-charts.js /api/watchlist; do check "$p" 401; done
  check / 302

  sudo journalctl -u trader.service --since "1 minute ago" --no-pager | tail -3
'

say "bitti — https://trader.yigitsabanci.com"
echo "geri almak için: ssh $HOST 'sudo install -m 0755 $BACKUP/trader.bin-$STAMP $BIN && sudo systemctl restart trader.service'"
