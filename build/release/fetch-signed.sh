#!/usr/bin/env bash
# Haalt de installers die de laptop met de kaart ondertekende (build/release/windows.sh) van de release op de eigen
# Forgejo en controleert ze, voordat de release-workflow er SHA256SUMS en de update-handtekening bij zet.
#
#   build/release/fetch-signed.sh <server-url> <eigenaar/repo> <tag> <map>
#
# Wacht tot beide installers bij de release staan, hoogstens WAIT_MINUTES (standaard 45): na het pushen van de tag
# kan het bouwen op de laptop nog lopen. Het token komt uit RELEASE_TOKEN (in de workflow het token van de job).
#
# Per installer twee controles; samen bewijzen ze dat de kaart van het project hem ondertekende:
# - osslsigncode verify: de handtekening klopt bij de inhoud, de keten loopt tot een vertrouwde root, het
#   tijdstempel klopt;
# - build/release/signedby: de ondertekenaar staat in build/release/signing-certificate.txt en er is een
#   tijdstempel. Zonder deze controle zou een handtekening van elk geldig certificaat volstaan.
set -euo pipefail

server="${1%/}"
repo="$2"
tag="$3"
dir="$4"

: "${RELEASE_TOKEN:?RELEASE_TOKEN ontbreekt}"
command -v osslsigncode > /dev/null || {
  echo "osslsigncode ontbreekt (apt-get install osslsigncode)." >&2
  exit 1
}

api="$server/api/v1/repos/$repo"
names=(git-client-mx-amd64-installer.exe git-client-mx-arm64-installer.exe)
wait_minutes="${WAIT_MINUTES:-45}"
deadline=$(($(date +%s) + wait_minutes * 60))
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
tag_url="$(node -p 'encodeURIComponent(process.argv[1])' "$tag")"
waiting=false

while :; do
  status="$(curl -sS -o "$work/release.json" -w '%{http_code}' -H "Authorization: token $RELEASE_TOKEN" \
    "$api/releases/tags/$tag_url")"
  case "$status" in
    200)
      # Per gevonden installer "<url> <naam>"; de naam komt uit de vaste lijst hierboven, niet van de server.
      node -e '
        const release = JSON.parse(require("fs").readFileSync(process.argv[1], "utf8"));
        for (const name of process.argv.slice(2)) {
          const asset = release.assets.find((a) => a.name === name);
          if (asset) console.log(asset.browser_download_url + " " + name);
        }
      ' "$work/release.json" "${names[@]}" > "$work/assets.txt"
      if [ "$(wc -l < "$work/assets.txt")" -eq "${#names[@]}" ]; then
        break
      fi
      ;;
    404) ;;
    *)
      echo "Release $tag opvragen op $server gaf HTTP $status:" >&2
      cat "$work/release.json" >&2
      exit 1
      ;;
  esac
  if [ "$(date +%s)" -ge "$deadline" ]; then
    echo "Na $wait_minutes minuten staan de ondertekende installers nog niet bij $tag op $server." >&2
    echo "Draai op de laptop build/release/windows.sh $tag en start deze job daarna opnieuw." >&2
    exit 1
  fi
  if [ "$waiting" = false ]; then
    echo "Wachten op de ondertekende installers van de laptop (build/release/windows.sh $tag)…"
    waiting=true
  fi
  sleep 20
done

mkdir -p "$dir"
files=()
while read -r url name; do
  curl -sS --fail -L -H "Authorization: token $RELEASE_TOKEN" -o "$dir/$name" "$url"
  if ! osslsigncode verify -in "$dir/$name" > "$work/verify.log" 2>&1; then
    cat "$work/verify.log" >&2
    echo "De handtekening van $name klopt niet." >&2
    exit 1
  fi
  echo "$name: osslsigncode verify geslaagd."
  files+=("$dir/$name")
done < "$work/assets.txt"

go run ./build/release/signedby "${files[@]}"
