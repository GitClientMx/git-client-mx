#!/usr/bin/env bash
# Ruimt releases op een Forgejo-server (de eigen of Codeberg) op: alleen de nieuwste KEEP blijven staan
# (standaard 2, KEEP=0 verwijdert ze allemaal). Zonder --delete is het een proefrun die alleen toont wat er
# zou gebeuren.
#
#   build/release/prune.sh <server-url> <eigenaar/repo> [--delete]
#
# Het token komt uit RELEASE_TOKEN (schrijfrechten op de repository). De tags blijven staan: alleen de releases
# (met hun bestanden) verdwijnen. "Nieuwste" is op aanmaakdatum van de release; concepten tellen mee.
set -euo pipefail

server="${1%/}"
repo="$2"
delete=false
[ "${3:-}" = "--delete" ] && delete=true
keep="${KEEP:-2}"

: "${RELEASE_TOKEN:?RELEASE_TOKEN ontbreekt}"

api="$server/api/v1/repos/$repo"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

call() {
  curl -sS --fail-with-body --retry 3 -H "Authorization: token $RELEASE_TOKEN" "$@"
}

# Alle releases ophalen, 50 per pagina.
page=1
while :; do
  call "$api/releases?limit=50&page=$page" > "$work/page-$page.json"
  count="$(node -p 'JSON.parse(require("fs").readFileSync(process.argv[1], "utf8")).length' "$work/page-$page.json")"
  [ "$count" -ge 50 ] || break
  page=$((page + 1))
done

# Nieuwste eerst; de eerste $keep blijven.
node -e '
  const fs = require("fs");
  const [dir, keep] = process.argv.slice(1);
  const all = fs.readdirSync(dir).filter(f => /^page-\d+\.json$/.test(f))
    .flatMap(f => JSON.parse(fs.readFileSync(dir + "/" + f, "utf8")));
  all.sort((a, b) => new Date(b.created_at) - new Date(a.created_at));
  all.forEach((r, i) => console.log((i < keep ? "keep" : "delete") + "\t" + r.id + "\t" + r.tag_name));
' "$work" "$keep" > "$work/plan.tsv"

while IFS=$'\t' read -r action id tag; do
  if [ "$action" = keep ]; then
    echo "bewaren    $tag"
  elif [ "$delete" = true ]; then
    call -X DELETE "$api/releases/$id" > /dev/null
    echo "verwijderd $tag"
  else
    echo "zou verwijderen $tag"
  fi
done < "$work/plan.tsv"

[ "$delete" = true ] || echo "Proefrun: voeg --delete toe om echt te verwijderen."
