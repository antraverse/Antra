#!/usr/bin/env bash
# Render the package-manager manifests for one release.
# Usage: render.sh <version without v> <SHA256SUMS.txt> <out dir> [release date YYYY-MM-DD]
# Fails if any asset hash is missing, so a half-filled manifest is never produced.
set -euo pipefail
V="$1"; SUMS="$2"; OUT="$3"; DATE="${4:-$(date -u +%F)}"
HERE="$(cd "$(dirname "$0")" && pwd)"

sha() {
  local h
  h=$(awk -v f="$1" '$2 == f || $2 == "*" f { print $1 }' "$SUMS")
  [[ "$h" =~ ^[0-9a-f]{64}$ ]] || { echo "no sha256 for $1 in $SUMS" >&2; exit 1; }
  echo "$h"
}
EXE=$(sha Antra.exe); ARM=$(sha Antra-macOS.dmg); INTEL=$(sha Antra-macOS-Intel.dmg); APPIMG=$(sha Antra-Linux.AppImage)

rm -rf "$OUT"; mkdir -p "$OUT"
W="$OUT/winget/manifests/a/Antraverse/Antra/$V"
mkdir -p "$W" "$OUT/scoop" "$OUT/homebrew" "$OUT/aur"
render() {
  sed -e "s/@VERSION@/$V/g" -e "s/@DATE@/$DATE/g" \
      -e "s/@SHA_EXE_UPPER@/${EXE^^}/g" -e "s/@SHA_EXE@/$EXE/g" \
      -e "s/@SHA_DMG_ARM@/$ARM/g" -e "s/@SHA_DMG_INTEL@/$INTEL/g" -e "s/@SHA_APPIMAGE@/$APPIMG/g" \
      "$HERE/$1" > "$2"
  if grep -n '@[A-Z_]*@' "$2"; then echo "unrendered placeholder in $2" >&2; exit 1; fi
}
for f in Antraverse.Antra.yaml Antraverse.Antra.installer.yaml Antraverse.Antra.locale.en-US.yaml; do render "winget/$f" "$W/$f"; done
render scoop/antra.json "$OUT/scoop/antra.json"
render homebrew/antra.rb "$OUT/homebrew/antra.rb"
render aur/PKGBUILD "$OUT/aur/PKGBUILD"
render aur/.SRCINFO "$OUT/aur/.SRCINFO"
cp "$HERE/SUBMIT.md" "$OUT/SUBMIT.md"
echo "rendered manifests for $V in $OUT"
