#!/usr/bin/env bash
# Ondertekent een Windows-bestand (de exe, de installer of de uninstaller) met Authenticode, als
# er een certificaat is: SIGN_PFX_BASE64 (het .pfx-bestand in base64) en SIGN_PFX_PASSWORD, als
# secrets van de release-workflow. Zonder certificaat doet het niets; de release is dan niet
# ondertekend en Windows SmartScreen waarschuwt bij het installeren.
#
# Op Linux met osslsigncode. NSIS roept het ook aan voor de installer en de uninstaller
# (-DSIGN_COMMAND in .forgejo/workflows/release.yml).
set -euo pipefail

file="$1"

if [ -z "${SIGN_PFX_BASE64:-}" ]; then
  echo "Niet ondertekend, er is geen certificaat: $file"
  exit 0
fi

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

printf '%s' "$SIGN_PFX_BASE64" | base64 -d > "$work/cert.pfx"
# Het wachtwoord via een bestand, niet op de opdrachtregel waar elk proces het kan zien.
printf '%s' "${SIGN_PFX_PASSWORD:-}" > "$work/password"

osslsigncode sign \
  -pkcs12 "$work/cert.pfx" \
  -readpass "$work/password" \
  -n "Git Client MX" \
  -h sha256 \
  -ts "${SIGN_TIMESTAMP_URL:-http://timestamp.digicert.com}" \
  -in "$file" \
  -out "$work/signed"

mv "$work/signed" "$file"
echo "Ondertekend: $file"
