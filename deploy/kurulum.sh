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

  conf=/tmp/trader.conf
  # Panel 80/443i belirli bir IPye bağlamışsa (HestiaCP: 10.0.0.50) o adrese
  # gelen bağlantılar yalnız o IPyi dinleyen sitelere gider; joker "listen 443"
  # hiç seçilmez ve trader yerine panelin varsayılan sitesi yanıt verir. Aynı
  # adresi bu siteye de eklemek gerekiyor.
  bound() {
    sudo grep -rhoE "listen[[:space:]]+[0-9.]+:$1[^0-9]" /etc/nginx/conf.d /etc/nginx/sites-enabled 2>/dev/null \
      | grep -v trader | awk "{print \$2}" | cut -d: -f1 | sort -u
  }
  for ip in $(bound 443); do
    sed -i "s|^\(\s*\)listen 443 ssl http2;|&\n\1listen $ip:443 ssl http2;|" "$conf"
    echo "  $ip:443 de dinlenecek"
  done
  for ip in $(bound 80); do
    sed -i "s|^\(\s*\)listen 80;|&\n\1listen $ip:80;|" "$conf"
    echo "  $ip:80 de dinlenecek"
  done
  sudo install -m 0644 -o root -g root "$conf" /etc/nginx/conf.d/trader.conf

  if sudo grep -rqs "real_ip_header" /etc/nginx --exclude=trader.conf --exclude=cloudflare-realip.conf; then
    echo "  gerçek IP ayarı sunucuda zaten var, eklenmedi"
  else
    sudo install -m 0644 -o root -g root /tmp/cloudflare-realip.conf /etc/nginx/conf.d/cloudflare-realip.conf
    echo "  gerçek IP ayarı eklendi"
  fi
  rm -f /tmp/trader.service /tmp/trader.conf /tmp/cloudflare-realip.conf

  if sudo nginx -t 2>/tmp/nginx-t.log; then
    # reload değil restart: panel 443ü yalnız 10.0.0.50ye bağlamışken eski
    # soket açık kalır ve yeni 0.0.0.0:443 "Address already in use" ile açılamaz;
    # reload bunu yalnız hata loguna yazıp eski ayarla sürer, site hiç gelmez.
    sudo systemctl restart nginx && echo "  nginx yeniden başlatıldı"
  else
    cat /tmp/nginx-t.log; sudo rm -f /etc/nginx/conf.d/trader.conf
    echo "  nginx testi geçmedi, trader sitesi geri alındı"; exit 1
  fi
'

say "3/3  hazır — şimdi: ./deploy.sh"
