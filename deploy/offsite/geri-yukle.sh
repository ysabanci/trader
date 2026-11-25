#!/usr/bin/env bash
# Fetches an off-server backup to this Mac and decrypts it: the newest, or the
# one named. The result is a plain SQLite database, checked before it is
# handed over. Putting it back on the server is a separate, deliberate step
# (stop trader, copy over /var/lib/private/trader/trader.db, start trader).
#
#   ./deploy/offsite/geri-yukle.sh [object-name] [output.db]
#
# Needs the Mac's OCI CLI config and the age private key.
set -euo pipefail
OCI="${OCI_CLI:-$HOME/.oci/venv/bin/oci}"
AGE="${AGE_BIN:-$(command -v age || echo "$HOME/.local/bin/age")}"
KEY="${TRADER_BACKUP_KEY:-$HOME/.config/trader-backup/age.key}"
BUCKET="${TRADER_BACKUP_BUCKET:-trader-backups}"
export SUPPRESS_LABEL_WARNING=True

NS=$("$OCI" os ns get --query data --raw-output)
NAME="${1:-}"
if [ -z "$NAME" ]; then
  NAME=$("$OCI" os object list -ns "$NS" -bn "$BUCKET" --all --fields name,timeCreated \
    --query 'sort_by(data, &"time-created")[-1].name' --raw-output)
fi
OUT="${2:-trader-restored-$(date +%Y%m%d-%H%M%S).db}"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

echo "indiriliyor: $NAME"
"$OCI" os object get -ns "$NS" -bn "$BUCKET" --name "$NAME" --file "$TMP/b.age" >/dev/null
"$AGE" -d -i "$KEY" -o "$TMP/b.zst" "$TMP/b.age"
zstd -q -d "$TMP/b.zst" -o "$OUT"

# The copy has to open and hold the data, or it is not a backup.
python3 - "$OUT" <<'PY'
import sqlite3, sys
db = sqlite3.connect(f"file:{sys.argv[1]}?mode=ro", uri=True)
assert db.execute("PRAGMA integrity_check").fetchone()[0] == "ok", "bütünlük denetimi geçmedi"
for t in ["users", "journal_trades", "alerts", "drawings", "demo_positions"]:
    try:
        print(f"  {t}: {db.execute(f'SELECT COUNT(*) FROM {t}').fetchone()[0]} satır")
    except sqlite3.OperationalError:
        print(f"  {t}: tablo yok")
PY
echo "hazır: $OUT"
