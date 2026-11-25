#!/usr/bin/env bash
# Installs the off-server backup on the server: the script, its timer, the
# owner's age public key and the age binary. Safe to run again.
#
# Needs, prepared once (see README "Yedekler"):
#   - the Object Storage bucket, a dynamic group holding the server and a
#     policy letting it manage objects in that bucket only;
#   - /root/oci-venv/bin/oci on the server;
#   - the owner's age key pair on the Mac (public key passed here).
#
#   AGE_PUB=$(cat ~/.config/trader-backup/age.pub) AGE_LINUX=path/to/age ./deploy/offsite/kur.sh
set -euo pipefail
cd "$(dirname "$0")"
HOST="${TRADER_HOST:-hestia}"
: "${AGE_PUB:?AGE_PUB: age açık anahtarı (age1…)}"
: "${AGE_LINUX:?AGE_LINUX: sunucu için derlenmiş age (GOOS=linux go install filippo.io/age/cmd/age@v1.2.1)}"
case "$AGE_PUB" in age1*) ;; *) echo "AGE_PUB bir age açık anahtarı değil"; exit 1 ;; esac

scp -q trader-offsite-backup.sh trader-offsite-backup.service trader-offsite-backup.timer "$AGE_LINUX" "$HOST:/tmp/"
ssh "$HOST" "
  set -euo pipefail
  sudo install -m 0755 -o root -g root /tmp/age /usr/local/bin/age
  sudo install -m 0750 -o root -g root /tmp/trader-offsite-backup.sh /usr/local/sbin/trader-offsite-backup
  sudo install -d -m 0700 -o root -g root /etc/trader
  echo '$AGE_PUB' | sudo tee /etc/trader/backup.age.pub >/dev/null
  sudo chmod 0644 /etc/trader/backup.age.pub
  sudo install -m 0644 -o root -g root /tmp/trader-offsite-backup.service /tmp/trader-offsite-backup.timer /etc/systemd/system/
  rm -f /tmp/age /tmp/trader-offsite-backup.*
  sudo systemctl daemon-reload
  sudo systemctl enable --now trader-offsite-backup.timer >/dev/null 2>&1
  systemctl list-timers trader-offsite-backup.timer --no-pager | head -2 || true
"
