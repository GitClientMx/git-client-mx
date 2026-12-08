#!/usr/bin/env bash
# Zet main en alle tags op de plekken waar de app ook staat: Codeberg en GitHub.
#
#   scripts/sync-remotes.sh [remote...]      standaard: codeberg github
#
# Gebruik:  task sync                        beide
#           task sync -- github              alleen GitHub
#
# Wanneer: als main daar tussen releases moet veranderen (bij een release doet de workflow het zelf,
# build/release/push-main.sh). Het script forceert nooit: staat een remote op een commit die niet in main zit, dan weigert git en
# pas jij dat met de hand aan. Het pusht alleen main en de tags, nooit een agent-branch of iets anders.
#
# Alleen tags die op de remote ontbreken gaan mee. Een release maakt daar zelf een kale tag; wijst die naar dezelfde
# commit als de tag hier, dan is dat goed. Wijst hij naar een andere commit, dan is dat een fout en blijft hij staan.
# Gaat er bij een remote iets mis, dan komen de andere toch aan de beurt, en eindigt het script met een fout.
set -euo pipefail

# Git Bash zou refs en paden anders verminken.
export MSYS_NO_PATHCONV=1

remotes=("$@")
if [ "${#remotes[@]}" -eq 0 ]; then
  remotes=(codeberg github)
fi

git rev-parse --verify --quiet refs/heads/main > /dev/null || {
  echo "Er is geen lokale branch main." >&2
  exit 1
}

# Eerst alles controleren: liever niets pushen dan halverwege stoppen op een ontbrekende remote.
for remote in "${remotes[@]}"; do
  git remote get-url "$remote" > /dev/null 2>&1 || {
    echo "De remote '$remote' bestaat niet. Voeg hem toe met: git remote add $remote <url>" >&2
    exit 1
  }
done

# Zet main op $1, en daarna de tags die daar ontbreken. Geeft een fout als iets daarvan niet lukt, of als een tag daar
# op een andere commit staat.
sync_remote() {
  local remote="$1" failed=0 listing sha ref tag here
  local -A there=() peeled=()
  local missing=()

  git push "$remote" refs/heads/main:refs/heads/main || failed=1

  listing="$(git ls-remote --tags "$remote")" || return 1
  # Een tag met een bericht staat er twee keer: het tag-object, en met ^{} de commit.
  while read -r sha ref; do
    [ -n "$ref" ] || continue
    tag="${ref#refs/tags/}"
    if [[ "$tag" == *'^{}' ]]; then
      peeled["${tag%'^{}'}"]="$sha"
    else
      there["$tag"]="$sha"
    fi
  done <<< "$listing"

  while read -r tag; do
    [ -n "$tag" ] || continue
    if [ -z "${there[$tag]:-}" ]; then
      missing+=("refs/tags/$tag:refs/tags/$tag")
      continue
    fi
    here="$(git rev-parse "refs/tags/$tag^{commit}")"
    if [ "${peeled[$tag]:-${there[$tag]}}" != "$here" ]; then
      echo "De tag $tag staat op $remote op een andere commit dan hier. Er is niets aan veranderd." >&2
      failed=1
    fi
  done <<< "$(git tag --list)"

  if [ "${#missing[@]}" -gt 0 ]; then
    git push "$remote" "${missing[@]}" || failed=1
  fi

  return "$failed"
}

broken=()
for remote in "${remotes[@]}"; do
  echo "== $remote ($(git remote get-url "$remote"))"
  sync_remote "$remote" || broken+=("$remote")
done

if [ "${#broken[@]}" -gt 0 ]; then
  echo "Niet alles is gelukt voor: ${broken[*]}" >&2
  exit 1
fi
