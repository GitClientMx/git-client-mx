#!/usr/bin/env bash
# Bouwt en ondertekent de Windows-release op de laptop, met het certificaat op de kaart van Certum, en zet de
# installers bij de release op de eigen Forgejo. Daar haalt de release-workflow ze op
# (build/release/fetch-signed.sh), controleert de handtekeningen, zet SHA256SUMS met de update-handtekening erbij
# en publiceert op Forgejo, Codeberg en GitHub.
#
#   build/release/windows.sh <tag>     bijv. v0.55.0: bouwen uit de tag, ondertekenen, de tag pushen als hij op
#                                      origin ontbreekt (nooit geforceerd), de installers uploaden
#   build/release/windows.sh --proef   bouwen uit de werkmap (ook niet-gecommitte bestanden) als versie 0.0.0,
#                                      ondertekenen en controleren; niets pushen of uploaden. De installers komen
#                                      in bin/release-proef.
#
# Ook als: wails3 task release:windows -- <tag>   (of -- --proef)
#
# Waarom op de laptop: de sleutel staat op een smartcard en kan de kaart niet uit, en NSIS ondertekent de
# uninstaller terwijl het de installer bouwt. Op de runner (knorretje) kan dat dus niet.
#
# Nodig: Git Bash op Windows, de kaart in de lezer (proCertum CardManager), signtool (Windows SDK), NSIS, Go, Node
# en wails3. Een handtekening kan om de pincode vragen, in het venster van Certum: die typ je zelf in.
#
# Omgeving:
#   FORGEJO_TOKEN       token van de eigen Forgejo met write:repository (alleen met een tag)
#   UPDATE_PUBLIC_KEY   de openbare update-sleutel, dezelfde als de variabele in Forgejo (alleen met een tag; wordt
#                       gecontroleerd tegen de nieuwste release op Codeberg). Zonder sleutel zoekt de app niet naar
#                       updates.
#   FORGEJO_URL         standaard https://forgejo.thuisserver.local
#   FORGEJO_REPOSITORY  standaard Martijn/git-client-mx
#   SIGNTOOL            standaard de nieuwste signtool.exe uit de Windows SDK
#   SIGN_TIMESTAMP_URL  standaard http://time.certum.pl (RFC 3161)
set -euo pipefail

fail() {
  echo "windows.sh: $*" >&2
  exit 1
}

# win <pad>: het pad zoals Windows-programma's het lezen (signtool, makensis, cmd).
win() {
  cygpath -w "$1"
}

root="$(git rev-parse --show-toplevel)"
cd "$root"

case "${1:-}" in
  --proef)
    tag=""
    version="0.0.0"
    ;;
  v[0-9]*)
    tag="$1"
    version="${tag#v}"
    ;;
  *)
    echo "gebruik: build/release/windows.sh <tag> | --proef" >&2
    exit 2
    ;;
esac
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "$1 is geen versie als v1.2.3."

[ "$(uname -o 2>/dev/null)" = Msys ] || fail "dit script draait in Git Bash op Windows (signtool en de kaart)."

forgejo_url="${FORGEJO_URL:-https://forgejo.thuisserver.local}"
forgejo_repo="${FORGEJO_REPOSITORY:-Martijn/git-client-mx}"
codeberg_repo="MartijnSchimmel/git-client-mx"
# Waar de app naar updates zoekt (zoals in release.yml): Codeberg, want de eigen Forgejo is van buiten niet bereikbaar.
update_source="codeberg.org/$codeberg_repo"

# Tijdelijke paden als C:/…: dat lezen Git Bash en Windows-programma's (node, curl, wails3) allebei, ook in
# publish.sh, dat zijn eigen mktemp doet.
TMPDIR="$(cygpath -m "${TMPDIR:-/tmp}")"
export TMPDIR
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# --- Gereedschap ---------------------------------------------------------------------------------------------

signtool="${SIGNTOOL:-}"
if [ -z "$signtool" ]; then
  signtool="$(ls -d "/c/Program Files (x86)/Windows Kits/10/bin/"10.*/x64/signtool.exe 2>/dev/null | sort -V | tail -n 1)"
fi
[ -n "$signtool" ] && [ -f "$signtool" ] || fail "signtool.exe niet gevonden (Windows SDK); zet SIGNTOOL."
makensis="$(command -v makensis || true)"
[ -n "$makensis" ] || makensis="/c/Program Files (x86)/NSIS/makensis.exe"
[ -f "$makensis" ] || fail "makensis niet gevonden (NSIS)."
for tool in go node npm wails3 powershell.exe; do
  command -v "$tool" > /dev/null || fail "$tool niet gevonden."
done

# Het eerste certificaat uit de lijst dat met sleutel in de opslag van Windows staat en nog geldig is.
sha1=""
while read -r sum thumb _; do
  case "$sum" in '' | '#'*) continue ;; esac
  state="$(powershell.exe -NoProfile -NonInteractive -Command \
    "\$c = Get-Item -ErrorAction SilentlyContinue 'Cert:\\CurrentUser\\My\\$thumb'; if (\$c -and \$c.HasPrivateKey -and \$c.NotAfter -gt (Get-Date)) { 'ok' }" |
    tr -d '\r')"
  if [ "$state" = ok ]; then
    sha1="$thumb"
    break
  fi
done < build/release/signing-certificate.txt
[ -n "$sha1" ] || fail "geen certificaat uit build/release/signing-certificate.txt in de opslag van Windows. Zit de kaart in de lezer, en draait proCertum CardManager?"
echo "Certificaat: $sha1"

# --- Controles voor een release ------------------------------------------------------------------------------

if [ -n "$tag" ]; then
  [ -n "${FORGEJO_TOKEN:-}" ] || fail "FORGEJO_TOKEN ontbreekt: een token van $forgejo_url met write:repository."
  [ -n "${UPDATE_PUBLIC_KEY:-}" ] || fail "UPDATE_PUBLIC_KEY ontbreekt: de variabele uit Forgejo (Instellingen > Actions > Variabelen)."
  [ "$(git cat-file -t "refs/tags/$tag" 2>/dev/null)" = tag ] ||
    fail "$tag bestaat niet of is geen annotated tag: git tag -a $tag -m \"Versie $version\""

  # De sleutel moet de handtekening van de nieuwste release op Codeberg kloppen; anders zou deze release in de app
  # nooit als update verschijnen.
  mkdir -p "$work/key"
  curl -sS --fail "https://codeberg.org/api/v1/repos/$codeberg_repo/releases/latest" > "$work/key/latest.json"
  node -e '
    const release = JSON.parse(require("fs").readFileSync(process.argv[1], "utf8"));
    for (const name of ["SHA256SUMS", "SHA256SUMS.sig"]) {
      const asset = release.assets.find((a) => a.name === name);
      if (!asset) { console.error(release.tag_name + " op Codeberg heeft geen " + name + "."); process.exit(1); }
      console.log(asset.browser_download_url + " " + name);
    }
  ' "$work/key/latest.json" > "$work/key/assets.txt"
  while read -r url name; do
    curl -sS --fail -L -o "$work/key/$name" "$url"
  done < "$work/key/assets.txt"
  go run ./build/release/sumsign -verify "$work/key/SHA256SUMS" ||
    fail "UPDATE_PUBLIC_KEY past niet bij de nieuwste release op Codeberg."
  echo "UPDATE_PUBLIC_KEY klopt met de nieuwste release op Codeberg."
fi

# --- Bron ----------------------------------------------------------------------------------------------------

src="$work/src"
mkdir -p "$src"
if [ -n "$tag" ]; then
  echo "Bron: $tag ($(git rev-parse --short "$tag^{commit}"))"
  git archive --format=tar "refs/tags/$tag" | tar -x -f - -C "$src"
else
  # De werkmap zoals hij is: gevolgde en nieuwe bestanden, niet wat .gitignore uitsluit, niet wat verwijderd is.
  echo "Bron: de werkmap (proef)"
  git ls-files -z --cached --others --exclude-standard |
    while IFS= read -r -d '' f; do
      [ -e "$f" ] && printf '%s\0' "$f"
    done |
    tar -c -f - --null -T - | tar -x -f - -C "$src"
fi
cd "$src"

# --- Bouwen --------------------------------------------------------------------------------------------------

(cd frontend && npm ci --no-audit --no-fund && npx ng build)

# Het icoon, het manifest en de versie in de exe (zoals in release.yml).
node -e '
  const fs = require("fs");
  const [version, out] = process.argv.slice(1);
  const info = JSON.parse(fs.readFileSync("build/windows/info.json", "utf8"));
  info.fixed.file_version = info.fixed.product_version = version;
  info.info["0409"].FileVersion = info.info["0409"].ProductVersion = version;
  fs.writeFileSync(out, JSON.stringify(info));
' "$version" "$work/info.json"
for arch in amd64 arm64; do
  wails3 generate syso -arch "$arch" -icon build/windows/icon.ico -manifest build/windows/wails.exe.manifest \
    -info "$work/info.json" -out "wails_windows_${arch}.syso"
done

for arch in amd64 arm64; do
  GOOS=windows GOARCH="$arch" CGO_ENABLED=0 go build -tags production -trimpath -buildvcs=false \
    -ldflags "-w -s -H windowsgui -X main.appVersion=${version} -X main.updateSource=${update_source} -X main.updateKey=${UPDATE_PUBLIC_KEY:-}" \
    -o "bin/git-client-mx-${arch}.exe" .
  bash build/release/check-pe.sh "bin/git-client-mx-${arch}.exe" "$arch"
done

# --- Ondertekenen --------------------------------------------------------------------------------------------

SIGNTOOL="$(win "$signtool")"
SIGN_SHA1="$sha1"
SIGN_TIMESTAMP_URL="${SIGN_TIMESTAMP_URL:-http://time.certum.pl}"
export SIGNTOOL SIGN_SHA1 SIGN_TIMESTAMP_URL
sign_cmd="$(win "$src/build/windows/sign.cmd")"

echo "Ondertekenen van de exe's (de kaart vraagt misschien om de pincode)…"
MSYS_NO_PATHCONV=1 cmd.exe /c "$sign_cmd" "$(win bin/git-client-mx-amd64.exe)" "$(win bin/git-client-mx-arm64.exe)"

wails3 generate webview2bootstrapper -dir build/windows/nsis
mkdir -p "$work/dist"
for arch in amd64 arm64; do
  echo "Installer $arch: NSIS ondertekent de uninstaller en de installer (pincode)…"
  # Per gebruiker, zonder UAC: dan kan een update vanuit de app zonder beheerder.
  MSYS_NO_PATHCONV=1 "$makensis" -V2 \
    -DWAILS_INSTALL_SCOPE=user -DREQUEST_EXECUTION_LEVEL=user \
    "-DINFO_PRODUCTVERSION=$version" \
    "-DARG_WAILS_${arch^^}_BINARY=$(win "$src/bin/git-client-mx-${arch}.exe")" \
    "-DSIGN_COMMAND=$sign_cmd" \
    "$(win "$src/build/windows/nsis/project.nsi")"
  mv "bin/git-client-mx-${arch}-installer.exe" "$work/dist/"
done

# --- Controleren ---------------------------------------------------------------------------------------------

# signtool: de handtekening klopt volgens Windows en is van dit certificaat. signedby: dezelfde controle als de CI
# straks doet (de ondertekenaar staat in de lijst, met tijdstempel).
files=("$src/bin/git-client-mx-amd64.exe" "$src/bin/git-client-mx-arm64.exe" "$work/dist/"*.exe)
for f in "${files[@]}"; do
  if ! MSYS_NO_PATHCONV=1 "$signtool" verify /pa /sha1 "$sha1" "$(win "$f")" > "$work/verify.log" 2>&1; then
    cat "$work/verify.log" >&2
    fail "de handtekening van ${f##*/} klopt niet."
  fi
done
go run ./build/release/signedby "${files[@]}"

# --- Klaarzetten ---------------------------------------------------------------------------------------------

if [ -z "$tag" ]; then
  out="$root/bin/release-proef"
  rm -rf "$out"
  mkdir -p "$out"
  cp "${files[@]}" "$out/"
  echo "Proef klaar, niets gepusht of geüpload: $out"
  exit 0
fi

cd "$root"
want="$(git rev-parse "refs/tags/$tag")"
have="$(git ls-remote origin "refs/tags/$tag" | awk '{ print $1 }')"
if [ -z "$have" ]; then
  echo "$tag staat nog niet op origin; hij wordt nu gepusht (alleen deze tag, niet geforceerd)."
  git push origin "refs/tags/$tag:refs/tags/$tag"
elif [ "$have" != "$want" ]; then
  fail "$tag staat op origin op $have, hier op $want. Zoek eerst uit welke de goede is."
fi

# De eigen Forgejo staat achter Caddy met een eigen CA. Windows vertrouwt die, maar Schannel (de TLS van curl op
# Windows) kan de intrekking niet nagaan, want die CA heeft geen CRL: zonder ssl-no-revoke faalt curl met
# CRYPT_E_NO_REVOCATION_CHECK. Alleen voor deze upload.
mkdir -p "$work/curl"
printf 'ssl-no-revoke\n' > "$work/curl/.curlrc"
# Lege notes: de release-workflow vult ze in, op alle drie de servers dezelfde.
: > "$work/notes.md"
CURL_HOME="$work/curl" RELEASE_TOKEN="$FORGEJO_TOKEN" bash "$src/build/release/publish.sh" \
  "$forgejo_url" "$forgejo_repo" "$tag" "Git Client MX $version" "$work/notes.md" "$work/dist"

echo
echo "De installers staan bij $tag op $forgejo_url. De release-workflow neemt het nu over:"
echo "  $forgejo_url/$forgejo_repo/actions?workflow=release.yml"
