#!/usr/bin/env bash
# Zet een release met zijn bestanden op een Forgejo-server (de eigen of Codeberg) of op GitHub, of vult hem aan.
#
#   build/release/publish.sh <server-url> <eigenaar/repo> <tag> <titel> <notes-bestand> <map>
#
# <server-url> https://github.com gaat naar de API van GitHub; elke andere server is een Forgejo (of Gitea).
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

# GitHub en Forgejo doen hetzelfde met andere adressen: GitHub heeft een eigen API-host, een eigen host om bestanden
# te uploaden, vindt een tag bij git/ref en toont een concept niet bij releases/tags (zie find_release).
if [ "$server" = "https://github.com" ]; then
  flavor=github
  api="https://api.github.com/repos/$repo"
  uploads="https://uploads.github.com/repos/$repo"
  auth=(-H "Authorization: Bearer $RELEASE_TOKEN" -H "Accept: application/vnd.github+json" -H "X-GitHub-Api-Version: 2022-11-28")
else
  flavor=forgejo
  api="$server/api/v1/repos/$repo"
  auth=(-H "Authorization: token $RELEASE_TOKEN")
fi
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
  curl -sS --fail-with-body --retry 3 -X "$method" "${auth[@]}" "$@" "$api/$path"
}

# find_release <bestand>: schrijft de release van de tag in <bestand> en geeft de HTTP-status, 200 of 404. GitHub geeft
# een concept niet terug bij releases/tags/<tag>: een run die na het concept stukliep, zou dan een tweede release
# maken. Daarom zoekt het daar in de lijst.
find_release() {
  if [ "$flavor" = github ]; then
    curl -sS --fail-with-body --retry 3 "${auth[@]}" "$api/releases?per_page=100" > "$work/list.json"
    node -e '
      const fs = require("fs");
      const found = JSON.parse(fs.readFileSync(process.argv[1], "utf8")).find((r) => r.tag_name === process.argv[2]);
      if (found) fs.writeFileSync(process.argv[3], JSON.stringify(found));
      process.stdout.write(found ? "200" : "404");
    ' "$work/list.json" "$tag" "$1"
  else
    curl -sS -o "$1" -w '%{http_code}' "${auth[@]}" "$api/releases/tags/$tag_url"
  fi
}

field() {
  node -p "const r = JSON.parse(require('fs').readFileSync(process.argv[1], 'utf8')); $2" "$1"
}

tag_url="$(encode "$tag")"

if [ "$flavor" = github ]; then
  tag_path="git/ref/tags/$tag_url"
else
  tag_path="tags/$tag_url"
fi
if ! call GET "$tag_path" > /dev/null; then
  echo "Tag $tag staat niet op $server; eerst de tag pushen." >&2
  exit 1
fi

status="$(find_release "$work/release.json")"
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
  if [ "$flavor" = github ]; then
    curl -sS --fail-with-body --retry 3 -X POST "${auth[@]}" -H 'Content-Type: application/octet-stream' \
      --data-binary "@$file" "$uploads/releases/$id/assets?name=$(encode "$name")" > /dev/null
  else
    call POST "releases/$id/assets?name=$(encode "$name")" -F "attachment=@$file" > /dev/null
  fi
  echo "  $name geüpload."
done

# Zichtbaar maken (een nieuwe, of een concept van een run die halverwege stukliep) en lege notes invullen. Bestaande notes
# blijven staan.
node -e '
  const fs = require("fs");
  const [releaseFile, notesFile, created, out] = process.argv.slice(1);
  const release = JSON.parse(fs.readFileSync(releaseFile, "utf8"));
  const notes = fs.readFileSync(notesFile, "utf8");
  const patch = {};
  if (created === "true" || release.draft) patch.draft = false;
  if (!release.body?.trim() && notes.trim()) patch.body = notes;
  fs.writeFileSync(out, Object.keys(patch).length ? JSON.stringify(patch) : "");
' "$work/release.json" "$notes_file" "$created" "$work/patch.json"

if [ -s "$work/patch.json" ]; then
  # Het antwoord is de release zoals hij nu is: GitHub geeft een concept een tijdelijke "untagged-…"-link, en pas de release zelf de echte.
  call PATCH "releases/$id" -H 'Content-Type: application/json' --data-binary "@$work/patch.json" > "$work/updated.json"
  mv "$work/updated.json" "$work/release.json"
  echo "Release $tag bijgewerkt: $(field "$work/patch.json" 'Object.keys(r).join(", ")')."
fi

echo "Klaar: $(field "$work/release.json" 'r.html_url')"
