#!/usr/bin/env bash
# trader-offsite-backup: copies the newest database backup off the server.
#
# The service already writes a consistent copy of its database every day
# (VACUUM INTO, under its state directory). This takes the newest one,
# compresses it, encrypts it to the owner's age public key and uploads it to
# the Oracle Object Storage bucket, then deletes uploads older than the
# retention. The private key never comes near the server: a stolen bucket or
# server yields nothing readable.
#
# The result is left in the service's state directory, for the
# administrator's Sistem page: offsite-ok after an upload (the object and its
# size), offsite-err after a failure (the message). Each file's time is the
# run's; the service reads the newer of the two. A failure reaches Telegram
# through the service, which tells a Sistem line that stays failed; this
# script sends its own message only when the service cannot.
#
# Runs as root from trader-offsite-backup.timer. Settings, all optional:
#   TRADER_BACKUP_DIR      /var/lib/private/trader/backups
#   TRADER_BACKUP_BUCKET   trader-backups
#   TRADER_BACKUP_KEEP     30 (days)
#   TRADER_BACKUP_RECIPIENT_FILE  /etc/trader/backup.age.pub
#   TRADER_STATUS_DIR      /var/lib/private/trader
#   TRADER_DEPLOY_COPIES   /var/backups/trader
set -euo pipefail

DIR="${TRADER_BACKUP_DIR:-/var/lib/private/trader/backups}"
BUCKET="${TRADER_BACKUP_BUCKET:-trader-backups}"
KEEP_DAYS="${TRADER_BACKUP_KEEP:-30}"
RECIPIENT="${TRADER_BACKUP_RECIPIENT_FILE:-/etc/trader/backup.age.pub}"
STATUS="${TRADER_STATUS_DIR:-/var/lib/private/trader}"
COPIES="${TRADER_DEPLOY_COPIES:-/var/backups/trader}"
OCI="${OCI_CLI:-/root/oci-venv/bin/oci}"
AGE="${AGE_BIN:-/usr/local/bin/age}"
export OCI_CLI_AUTH=instance_principal SUPPRESS_LABEL_WARNING=True

# status writes the run's result for the service to read: whole or not at
# all, and readable by the service's own user. It fails when it could not.
status() {
  [ -d "$STATUS" ] || return 1
  printf '%s\n' "$2" >"$STATUS/.$1.new" && chmod 0644 "$STATUS/.$1.new" &&
    mv -f "$STATUS/.$1.new" "$STATUS/$1"
}
fail() {
  echo "HATA: $*" >&2
  # The running service reads the result and tells Telegram once the line
  # has failed for ten minutes; sending here as well put every failure in
  # the chat twice. The script speaks itself only when the service cannot
  # hear it: the result could not be left, or the service is not running.
  if status offsite-err "$*" && systemctl is-active --quiet trader.service; then
    exit 1
  fi
  # Telegram, when the service has it: the same chat as the alerts.
  if [ -r /etc/trader/telegram.env ]; then
    # shellcheck disable=SC1091
    . /etc/trader/telegram.env
    if [ -n "${TRADER_TELEGRAM_TOKEN:-}" ] && [ -n "${TRADER_TELEGRAM_CHAT:-}" ]; then
      curl -s -m 20 "https://api.telegram.org/bot${TRADER_TELEGRAM_TOKEN}/sendMessage" \
        --data-urlencode "chat_id=${TRADER_TELEGRAM_CHAT}" \
        --data-urlencode "text=⚠️ trader dış yedeği alınamadı: $*" >/dev/null || true
    fi
  fi
  exit 1
}

[ -x "$AGE" ] || fail "age bulunamadı ($AGE)"
[ -x "$OCI" ] || fail "oci bulunamadı ($OCI)"
[ -s "$RECIPIENT" ] || fail "açık anahtar yok ($RECIPIENT)"

NEWEST=$(ls -1t "$DIR"/trader-*.db 2>/dev/null | head -1 || true)
[ -n "$NEWEST" ] || fail "$DIR içinde yedek yok"
# The service backs up every 24 hours; anything much older means it stopped.
AGE_H=$(( ( $(date +%s) - $(stat -c %Y "$NEWEST") ) / 3600 ))
[ "$AGE_H" -le 36 ] || fail "en yeni yedek $AGE_H saat önce alınmış ($NEWEST)"

NS=$("$OCI" os ns get --query data --raw-output) || fail "Object Storage'a ulaşılamadı"
NAME="$(basename "$NEWEST").zst.age"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

zstd -q -19 -T0 "$NEWEST" -o "$TMP/db.zst" || fail "sıkıştırılamadı"
"$AGE" -R "$RECIPIENT" -o "$TMP/$NAME" "$TMP/db.zst" || fail "şifrelenemedi"
"$OCI" os object put -ns "$NS" -bn "$BUCKET" --name "$NAME" --file "$TMP/$NAME" \
  --no-overwrite >/dev/null 2>"$TMP/err" || grep -q "ObjectAlreadyExists\|already exists" "$TMP/err" || fail "yüklenemedi: $(tail -1 "$TMP/err")"
SIZE=$(du -h "$TMP/$NAME" | cut -f1)
echo "yüklendi: $NAME ($SIZE)"
status offsite-ok "$NAME ($SIZE)" || echo "durum dosyası yazılamadı ($STATUS)" >&2

# Retention: uploads older than KEEP_DAYS go. The newest always stays.
CUTOFF=$(date -u -d "-$KEEP_DAYS days" +%Y-%m-%dT%H:%M:%S)
# Nothing to delete is the usual case, not a failure.
OLD=$("$OCI" os object list -ns "$NS" -bn "$BUCKET" --all --fields name,timeCreated \
  --query "data[?\"time-created\" < '$CUTOFF'].name" --raw-output 2>/dev/null | tr -d '[]", ' | grep -v '^$' || true)
for old in $OLD; do
  [ "$old" = "$NAME" ] && continue
  "$OCI" os object delete -ns "$NS" -bn "$BUCKET" --object-name "$old" --force >/dev/null && echo "silindi: $old"
done

# The database copies deploy.sh keeps to roll back with go at the same age.
# It keeps the last five, however old: with no deploy for months an account
# deleted since would stay in them, and the privacy promise is 30 days.
if [ -d "$COPIES" ]; then
  find "$COPIES" -maxdepth 1 -type f -name 'trader.db-*' -mtime "+$KEEP_DAYS" -print -delete
fi
echo "tamam"
