#!/usr/bin/env bash
# Zet main en alle tags op de plekken waar de app ook staat: Codeberg en GitHub.
#
#   scripts/sync-remotes.sh [remote...]      standaard: codeberg github
#
# Gebruik:  task sync                        beide
#           task sync -- github              alleen GitHub
#
# Wanneer: na een release (tag gepusht naar origin en CI groen), en voor GitHub ook als main zichtbaar moet
# veranderen. Het script forceert nooit: staat een remote op een commit die niet in main zit, dan weigert git en
# pas jij dat met de hand aan. Het pusht alleen main en de tags, nooit een agent-branch of iets anders.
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

for remote in "${remotes[@]}"; do
  echo "== $remote ($(git remote get-url "$remote"))"
  git push "$remote" refs/heads/main:refs/heads/main --tags
done
