#!/usr/bin/env bash
# De release ook op GitHub zetten, na die op de eigen Forgejo en op Codeberg.
#
#   build/release/publish-github.sh <tag> <titel> <notes-bestand> <map>
#
# Het token komt uit RELEASE_TOKEN (het secret GH_ACCESS_TOKEN van de workflow: schrijfrechten op de repository, bij
# een fine-grained token "Contents: Read and write"). Zonder token slaat het script GitHub over met een waarschuwing:
# GitHub is een extra, en een release op Forgejo en Codeberg hoort daar niet van af te hangen.
#
# De tag moet op GitHub staan voor daar een release komt. Die komt er met `task sync` (scripts/sync-remotes.sh), net als
# bij Codeberg; het script wacht er hoogstens tien minuten op. De repository is openbaar: de tag opvragen kan zonder
# token. Het zetten van de release zelf is build/release/publish.sh, dat GitHub herkent aan https://github.com.
set -euo pipefail

tag="$1"
title="$2"
notes_file="$3"
dir="$4"

url="${GH_URL:-https://github.com}"
repository="${GH_REPOSITORY:-GitClientMx/git-client-mx}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [ -z "${RELEASE_TOKEN:-}" ]; then
  echo "::warning::Geen secret GH_ACCESS_TOKEN: de release komt niet op $url/$repository. Zie build/release/publish-github.sh."
  echo "GitHub overgeslagen: geen token."
  exit 0
fi

want="$(git rev-parse "${tag}^{commit}")"
for i in $(seq 1 60); do
  got="$(git ls-remote "$url/$repository.git" "refs/tags/${tag}^{}" "refs/tags/${tag}" | awk '{ print $1 }' | tail -n 1)"
  if [ "$got" = "$want" ]; then
    echo "$tag staat op GitHub ($want)."
    exec "$here/publish.sh" "$url" "$repository" "$tag" "$title" "$notes_file" "$dir"
  fi
  [ "$i" = 1 ] && echo "$tag staat nog niet op GitHub; wachten tot hij gepusht is (task sync)…"
  sleep 10
done

echo "$tag kwam niet op GitHub binnen tien minuten. Push hem met: task sync -- github" >&2
exit 1
