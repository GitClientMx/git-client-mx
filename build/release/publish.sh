#!/usr/bin/env bash
# Zet een release met zijn bestanden op een Forgejo-server (de eigen of Codeberg), of vult hem aan.
#
#   build/release/publish.sh <server-url> <eigenaar/repo> <tag> <titel> <notes-bestand> <map>
#
# Het token komt uit RELEASE_TOKEN (schrijfrechten op de repository). De tag moet op die server al bestaan.
#
# Nieuw: eerst als concept, dan de bestanden uit <map>, en pas dan zichtbaar. De app zoekt naar de nieuwste
# release en ziet er zo nooit een zonder installer. Bestaat de release al, dan komen alleen de ontbrekende
# bestanden erbij en worden lege notes ingevuld; zo kan een run altijd opnieuw.
#
# Vervangt de action forgejo-release: op de eigen runner kwamen de notes daarmee leeg aan (v0.21.0, run 52).
# Draait in de release-workflow (.forgejo/workflows/release.yml), met curl en node uit het image.
set -euo pipefail

server="${1%/}"
repo="$2"
tag="$3"
title="$4"
notes_file="$5"
dir="$6"

: "${RELEASE_TOKEN:?RELEASE_TOKEN ontbreekt}"

api="$server/api/v1/repos/$repo"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

encode() {
  node -p 'encodeURIComponent(process.argv[1])' "$1"
}

# call <methode> <pad> [curl-argumenten…]: de API van de server, met het token; faalt bij een foutstatus en
# toont dan het antwoord.
call() {
  local method="$1" path="$2"
  shift 2
  curl -sS --fail-with-body --retry 3 -X "$method" -H "Authorization: token $RELEASE_TOKEN" "$@" "$api/$path"
}

field() {
  node -p "const r = JSON.parse(require('fs').readFileSync(process.argv[1], 'utf8')); $2" "$1"
}

tag_url="$(encode "$tag")"

if ! call GET "tags/$tag_url" > /dev/null; then
  echo "Tag $tag staat niet op $server; eerst de tag pushen." >&2
  exit 1
fi

status="$(curl -sS -o "$work/release.json" -w '%{http_code}' -H "Authorization: token $RELEASE_TOKEN" \
  "$api/releases/tags/$tag_url")"
created=false

case "$status" in
  200)
    echo "Release $tag staat al op $server: aanvullen."
    ;;
  404)
    node -e '
      const fs = require("fs");
      const [tag, title, notes] = process.argv.slice(1);
      fs.writeFileSync(process.argv[4], JSON.stringify({
        tag_name: tag, name: title, body: fs.readFileSync(notes, "utf8"), draft: true, prerelease: false,
      }));
    ' "$tag" "$title" "$notes_file" "$work/new.json"
    call POST releases -H 'Content-Type: application/json' --data-binary "@$work/new.json" > "$work/release.json"
    created=true
    echo "Release $tag op $server gemaakt, nog als concept."
    ;;
  *)
    echo "Release $tag opvragen op $server gaf HTTP $status:" >&2
    cat "$work/release.json" >&2
    exit 1
    ;;
esac

id="$(field "$work/release.json" 'r.id')"
field "$work/release.json" 'r.assets.map(a => a.name).join("\n")' > "$work/assets.txt"

for file in "$dir"/*; do
  name="${file##*/}"
  if grep -qxF "$name" "$work/assets.txt"; then
    echo "  $name staat er al."
    continue
  fi
  call POST "releases/$id/assets?name=$(encode "$name")" -F "attachment=@$file" > /dev/null
  echo "  $name geüpload."
done

# Zichtbaar maken (alleen een nieuwe) en lege notes invullen. Bestaande notes blijven staan.
node -e '
  const fs = require("fs");
  const [releaseFile, notesFile, created, out] = process.argv.slice(1);
  const release = JSON.parse(fs.readFileSync(releaseFile, "utf8"));
  const notes = fs.readFileSync(notesFile, "utf8");
  const patch = {};
  if (created === "true") patch.draft = false;
  if (!release.body?.trim() && notes.trim()) patch.body = notes;
  fs.writeFileSync(out, Object.keys(patch).length ? JSON.stringify(patch) : "");
' "$work/release.json" "$notes_file" "$created" "$work/patch.json"

if [ -s "$work/patch.json" ]; then
  call PATCH "releases/$id" -H 'Content-Type: application/json' --data-binary "@$work/patch.json" > /dev/null
  echo "Release $tag bijgewerkt: $(field "$work/patch.json" 'Object.keys(r).join(", ")')."
fi

echo "Klaar: $(field "$work/release.json" 'r.html_url')"
