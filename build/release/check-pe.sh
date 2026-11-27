#!/usr/bin/env bash
# Controleert het machinetype in de PE-kop van een Windows-exe, zodat een verkeerd gebouwde ARM-exe in CI
# opvalt: er is geen ARM-machine om hem op te proberen.
#
#   build/release/check-pe.sh <exe> <amd64|arm64>
#
# De PE-kop begint op de offset die op 0x3C staat (4 bytes, little-endian); daar staat "PE\0\0" en dan het
# machinetype (2 bytes): 0x8664 voor amd64, 0xAA64 voor arm64.
set -euo pipefail

file="$1"
arch="$2"

case "$arch" in
  amd64) want="8664" ;;
  arm64) want="aa64" ;;
  *)
    echo "Onbekende architectuur $arch (amd64 of arm64)." >&2
    exit 2
    ;;
esac

# hex <offset> <aantal>: de bytes als hex-tekst.
hex() {
  od -An -tx1 -j "$1" -N "$2" "$file" | tr -d ' \n'
}

# le <hex>: de bytes in omgekeerde volgorde (little-endian naar leesbaar).
le() {
  local bytes="$1" out=""
  while [ -n "$bytes" ]; do
    out="${bytes:0:2}$out"
    bytes="${bytes:2}"
  done
  echo "$out"
}

if [ "$(hex 0 2)" != "4d5a" ]; then
  echo "$file is geen exe (MZ ontbreekt)." >&2
  exit 1
fi

offset=$((16#$(le "$(hex 60 4)")))

if [ "$(hex "$offset" 4)" != "50450000" ]; then
  echo "$file heeft geen PE-kop op offset $offset." >&2
  exit 1
fi

got="$(le "$(hex $((offset + 4)) 2)")"

if [ "$got" != "$want" ]; then
  echo "$file heeft machinetype 0x$got, maar $arch moet 0x$want zijn." >&2
  exit 1
fi

echo "$file: machinetype 0x$got ($arch) klopt."
