#!/usr/bin/env bash
# Na een release main op Codeberg of GitHub bijwerken tot de commit van de tag.
#
#   build/release/push-main.sh <url> <repository> <tag> <gebruiker>
#
# Het token komt uit RELEASE_TOKEN; zonder token slaat het script de plek over met een waarschuwing. Het forceert nooit:
# staat main daar al op deze commit of verder, dan gebeurt er niets, en loopt main daar uiteen, dan weigert git.
# Een tag buiten main hier (origin/main) komt niet op main daar.
set -euo pipefail

url="$1"
repository="$2"
tag="$3"
user="$4"
remote="$url/$repository.git"

if [ -z "${RELEASE_TOKEN:-}" ]; then
  echo "::warning::Geen token: main op $url/$repository is niet bijgewerkt."
  exit 0
fi

want="$(git rev-parse "${tag}^{commit}")"

if ! git merge-base --is-ancestor "$want" refs/remotes/origin/main; then
  echo "::warning::$tag zit niet in main: main op $url/$repository blijft zoals het is."
  exit 0
fi

have="$(git ls-remote "$remote" refs/heads/main | awk '{ print $1 }')"

# Een oudere tag, of een run die opnieuw draait: main is daar al verder.
if [ -n "$have" ] && git merge-base --is-ancestor "$want" "$have" 2> /dev/null; then
  echo "main op $url/$repository bevat $tag al."
  exit 0
fi

# Het token gaat als header mee via de omgeving, zodat het niet in het log of in .git/config belandt.
auth="$(printf '%s:%s' "$user" "$RELEASE_TOKEN" | base64 | tr -d '\n')"
echo "::add-mask::$auth"
GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0="http.${url}/.extraheader" GIT_CONFIG_VALUE_0="Authorization: Basic $auth" \
  git push "$remote" "${want}:refs/heads/main"
