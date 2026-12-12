#!/bin/sh
# changelog.sh — the changes since the last milestone, one file per change.
#
# Every pull request that changes what a user sees adds its own file under
# changelog.d/ instead of editing CHANGELOG.md, so two pull requests never
# write to the same lines. A milestone gathers them into CHANGELOG.md.
#
#   ./changelog.sh new <name> feature|fix   start a file for this change
#   ./changelog.sh show                     the notes the next milestone gets
#   ./changelog.sh check                    names and contents are well formed
#   ./changelog.sh release <x.y.z> "<title>"
#       writes them into CHANGELOG.md as v<x.y.z>, sets the service's
#       Version and removes the files; commit the result as the release.
#
# A file is named <date>-<name>.<kind>.md, kind feature or fix, and holds one
# or more Markdown bullets ("- …"). Features come first in a milestone, fixes
# under "### Fixes"; each in the order of their file names, so by date.
set -eu
cd "$(dirname "$0")"
DIR=changelog.d

die() { echo "changelog: $*" >&2; exit 1; }

files() { # kind: the change files of that kind, oldest first
  ls "$DIR" 2>/dev/null | grep -E "\.$1\.md\$" | sort || true
}

# trim prints a file without its trailing blank lines.
trim() {
  awk '{ l[NR] = $0 } END { n = NR; while (n > 0 && l[n] ~ /^[[:space:]]*$/) n--; for (i = 1; i <= n; i++) print l[i] }' "$1"
}

check() {
  [ -d "$DIR" ] || die "$DIR/ yok"
  bad=$(ls "$DIR" | grep -vE '^(README\.md|[0-9]{4}-[0-9]{2}-[0-9]{2}-[a-z0-9.-]+\.(feature|fix)\.md)$' || true)
  [ -z "$bad" ] || die "adı <tarih>-<ad>.<feature|fix>.md biçiminde değil: $(echo $bad)"
  for f in $(files feature) $(files fix); do
    first=$(grep -v '^[[:space:]]*$' "$DIR/$f" | head -1)
    case "$first" in
      "-" | "- " | "-  "*) die "$DIR/$f boş bir maddeyle başlıyor: yazılmadan kalmış" ;;
      "- "*) ;;
      *) die "$DIR/$f bir madde ('- ') ile başlamalı" ;;
    esac
  done
}

body() {
  feats=$(files feature)
  fixes=$(files fix)
  for f in $feats; do trim "$DIR/$f"; done
  if [ -n "$fixes" ]; then
    [ -n "$feats" ] && echo
    printf '### Fixes\n\n'
    for f in $fixes; do trim "$DIR/$f"; done
  fi
  return 0
}

case "${1:-}" in
  new)
    [ $# -eq 3 ] || die "kullanım: ./changelog.sh new <ad> feature|fix"
    case "$3" in feature|fix) ;; *) die "tür feature ya da fix olmalı" ;; esac
    name=$(echo "$2" | tr 'A-Z_ ' 'a-z--' | tr -cd 'a-z0-9.-')
    [ -n "$name" ] || die "ad boş"
    f="$DIR/$(date +%F)-$name.$3.md"
    [ -e "$f" ] && die "$f zaten var"
    printf -- '- \n' > "$f"
    echo "$f"
    ;;
  show)
    check
    body
    ;;
  check)
    check
    ;;
  release)
    [ $# -eq 3 ] || die 'kullanım: ./changelog.sh release <x.y.z> "<başlık>"'
    echo "$2" | grep -qE '^[0-9]+\.[0-9]+\.[0-9]+$' || die "sürüm x.y.z olmalı: $2"
    check
    [ -n "$(files feature)$(files fix)" ] || die "yayınlanacak bir değişiklik yok"
    grep -q "^## v$2 " CHANGELOG.md && die "v$2 zaten CHANGELOG'da"
    tmp=$(mktemp)
    { printf '## v%s — %s (%s)\n\n' "$2" "$3" "$(date +%F)"; body; echo; } > "$tmp.section"
    # The new milestone goes above the latest one.
    awk -v sec="$tmp.section" '/^## v/ && !done { while ((getline l < sec) > 0) print l; done = 1 } { print }' \
      CHANGELOG.md > "$tmp"
    mv "$tmp" CHANGELOG.md
    rm -f "$tmp.section"
    sed "s/^const Version = \".*\"/const Version = \"$2\"/" internal/server/server.go > "$tmp"
    mv "$tmp" internal/server/server.go
    for f in $(files feature) $(files fix); do git rm -q "$DIR/$f"; done
    echo "v$2 yazıldı: CHANGELOG.md ve internal/server/server.go'yu kontrol edip commit'le"
    ;;
  *)
    sed -n '2,17p' "$0" | sed 's/^# \{0,1\}//'
    exit 2
    ;;
esac
