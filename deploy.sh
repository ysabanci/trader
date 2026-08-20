#!/usr/bin/env bash
# Panelin yeni sürümünü A1 sunucusuna kurar.
#
# Sıra önemli: testler önce koşar, çünkü kırık bir binary'yi kurmaktansa hiç
# kurmamak yeğdir. Veritabanı yedeği servis DURDUKTAN sonra alınır — SQLite
# WAL'ı ancak temiz kapanışta veritabanına birleştirir, çalışırken kopyalanan
# dosya yarım kalmış bir yedektir.
set -euo pipefail

HOST="${TRADER_HOST:-a1}"
BIN=/usr/local/bin/trader
BACKUP=/var/backups/trader
STAMP="$(date +%Y%m%d-%H%M%S)"
OUT="$(mktemp -d)/trader-arm64"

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

say "2/5  arm64 derleme"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$OUT" ./cmd/trader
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
  sudo cp -a /var/lib/trader/trader.db $BACKUP/trader.db-$STAMP
  sudo cp -a $BIN $BACKUP/trader.bin-$STAMP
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
sleep 4
ssh "$HOST" '
  set -e
  systemctl is-active trader.service
  # Göç sessizce yarım kalabiliyor: temiz log yeterli kanıt değil, bu yüzden
  # şemaya gerçekten dokunan bir okuma yapılıyor.
  code=$(curl -sS -o /dev/null -w "%{http_code}" -H "Host: 127.0.0.1" \
    "http://127.0.0.1:8711/api/drawings?symbol=binance:BTCUSDT&space=go" --max-time 20)
  echo "  space okuması: $code"
  [ "$code" = "200" ] || { echo "  ŞEMA BOZUK — geri alma: sudo install -m 0755 '"$BACKUP"'/trader.bin-'"$STAMP"' '"$BIN"'"; exit 1; }

  # Tarayıcının izlediği yol nginx üzerinden geçer, uygulamaya doğrudan sormak
  # onu atlar. nginx bir varlığı kestiğinde uygulama logu tertemiz görünür ve
  # panel yine de açılmaz: chart kütüphanesi bir kez tam böyle kaybolmuştu,
  # bilinen-kötü-yol listesindeki "/vendor/" deseni onu da 444 ile keserek.
  for p in / /app.js /chart.js /vendor/lightweight-charts.js; do
    c=$(curl -sSk -o /dev/null -w "%{http_code}" -H "Host: trader.yigitsabanci.com" \
      "https://127.0.0.1$p" --max-time 20)
    echo "  nginx $p: $c"
    [ "$c" = "200" ] || { echo "  PANEL AÇILMAZ — $p nginx tarafından kesiliyor"; exit 1; }
  done

  sudo journalctl -u trader.service --since "1 minute ago" --no-pager | tail -3
'

say "bitti — https://trader.yigitsabanci.com"
echo "geri almak için: ssh $HOST 'sudo install -m 0755 $BACKUP/trader.bin-$STAMP $BIN && sudo systemctl restart trader.service'"
