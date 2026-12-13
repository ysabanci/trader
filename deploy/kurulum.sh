#!/usr/bin/env bash
# trader'ı yeni bir sunucuya ilk kez hazırlar: systemd servisi ve nginx sitesi.
# Binary'yi kurmaz — onu sonra ./deploy.sh yapar. Tekrar çalıştırmak güvenli.
#
# Önceden sunucuda olması gerekenler (kurulum bunları üretmez, sırdır):
#   /etc/nginx/ssl/trader-origin.crt + .key   Cloudflare Origin CA sertifikası
#   /etc/trader/mail.env                       Resend anahtarı (yoksa kayıt onayı kapalı çalışır)
#   /var/lib/private/trader/trader.db          taşınan veritabanı (yoksa boş başlar)
#
#   ./deploy/kurulum.sh            # varsayılan sunucu: hestia
#   TRADER_HOST=a1 ./deploy/kurulum.sh
set -euo pipefail
cd "$(dirname "$0")/.."

HOST="${TRADER_HOST:-hestia}"
say() { printf '\n\033[1m%s\033[0m\n' "$*"; }

say "1/3  dosyalar sunucuya"
scp -q deploy/systemd/trader.service deploy/nginx/trader.conf deploy/nginx/cloudflare-realip.conf "$HOST:/tmp/"
scp -q deploy/nginx/install.sh "$HOST:/tmp/trader-nginx-install.sh"

say "2/3  servis + nginx"
ssh "$HOST" '
  set -euo pipefail
  sudo test -s /etc/nginx/ssl/trader-origin.crt && sudo test -s /etc/nginx/ssl/trader-origin.key || {
    echo "  /etc/nginx/ssl/trader-origin.{crt,key} yok — önce sertifika konmalı"; exit 1; }

  sudo install -m 0644 -o root -g root /tmp/trader.service /etc/systemd/system/trader.service
  sudo install -d -m 0700 -o root -g root /etc/trader
  sudo systemctl daemon-reload
  sudo systemctl enable trader.service >/dev/null 2>&1
  echo "  servis kuruldu (binary deploy.sh ile gelecek)"

  if sudo grep -rqs "real_ip_header" /etc/nginx --exclude=trader.conf --exclude=cloudflare-realip.conf; then
    echo "  gerçek IP ayarı sunucuda zaten var, eklenmedi"
  else
    sudo install -m 0644 -o root -g root /tmp/cloudflare-realip.conf /etc/nginx/conf.d/cloudflare-realip.conf
    echo "  gerçek IP ayarı eklendi"
  fi
  rm -f /tmp/trader.service /tmp/cloudflare-realip.conf

  # The same step every deploy.sh runs: the addresses of the panel added,
  # nginx -t before it stays, restart when the listens change.
  sudo bash /tmp/trader-nginx-install.sh /tmp/trader.conf "kurulum-$(date +%Y%m%d-%H%M%S)"
  rm -f /tmp/trader-nginx-install.sh
'

say "3/3  hazır — şimdi: ./deploy.sh"
