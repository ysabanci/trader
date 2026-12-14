#!/usr/bin/env bash
# Runs on the server, as root: makes the trader site in nginx the repo's
# deploy/nginx/trader.conf. Used by deploy/kurulum.sh and by every deploy.sh,
# so the server's copy never drifts from the repo's.
#
#   install.sh <conf> <stamp>
#
# <conf> is the repo file copied to the server; <stamp> names the backup of
# the site it replaces (/var/backups/trader/trader.conf-<stamp>), which
# deploy.sh puts back if the deploy fails. An unchanged site is left alone
# and leaves no backup. A site nginx refuses is never left in place.
set -euo pipefail
conf=$1
stamp=$2
dest=/etc/nginx/conf.d/trader.conf
backup=/var/backups/trader

# A panel that binds 80/443 to one address (HestiaCP: 10.0.0.50) gets every
# connection to that address: nginx picks the most specific listen, so the
# site's wildcard "listen 443" is never chosen and the panel's default site
# answers instead. The site listens on those addresses too. A conf that
# already names one (a backup put back) is not given it twice. The site's
# own files are left out of the search: with -h grep prints no file name, so
# filtering its output for "trader" never removed them.
bound() {
  grep -rhoE --exclude='trader.conf*' "listen[[:space:]]+[0-9.]+:$1[^0-9]" \
    /etc/nginx/conf.d /etc/nginx/sites-enabled 2>/dev/null |
    awk '{print $2}' | cut -d: -f1 | sort -u || true
}
for ip in $(bound 443); do
  grep -qF "listen $ip:443 " "$conf" ||
    sed -i "s|^\(\s*\)listen 443 ssl http2;|&\n\1listen $ip:443 ssl http2;|" "$conf"
done
for ip in $(bound 80); do
  grep -qF "listen $ip:80;" "$conf" ||
    sed -i "s|^\(\s*\)listen 80;|&\n\1listen $ip:80;|" "$conf"
done

if cmp -s "$conf" "$dest"; then
  rm -f "$conf"
  echo "  nginx: değişmedi"
  exit 0
fi

listens() { grep -E '^\s*listen' "$1" 2>/dev/null | sort || true; }
restart=0
[ "$(listens "$conf")" = "$(listens "$dest")" ] || restart=1

install -d -m 0700 "$backup"
had=0
if [ -e "$dest" ]; then cp -a "$dest" "$backup/trader.conf-$stamp"; had=1; fi
install -m 0644 -o root -g root "$conf" "$dest"
rm -f "$conf"

# nginx -t's answer is kept in a variable, not a file in /tmp: with
# fs.protected_regular even root cannot write a /tmp file another user left
# there, the redirect failed, and a good site was taken as rejected.
if ! out=$(nginx -t 2>&1); then
  printf '%s\n' "$out"
  # The backup moves back rather than being copied: a site that never
  # changed leaves nothing for deploy.sh's rollback to put back.
  if [ "$had" = 1 ]; then mv -f "$backup/trader.conf-$stamp" "$dest"; else rm -f "$dest"; fi
  echo "  nginx yeni siteyi reddetti — eskisi yerinde bırakıldı"
  exit 1
fi

# A reload cannot open a socket another listen already holds: with the panel
# on 10.0.0.50:443 a new 0.0.0.0:443 fails with "Address already in use",
# which reload only writes to the error log before carrying on with the old
# configuration. A change to the listens therefore restarts nginx; anything
# else reloads it, which keeps open connections (the price streams).
if [ "$restart" = 1 ]; then
  systemctl restart nginx
  echo "  nginx: kuruldu, dinlenen adresler değişti — yeniden başlatıldı"
else
  systemctl reload nginx
  echo "  nginx: kuruldu ve yeniden yüklendi"
fi
