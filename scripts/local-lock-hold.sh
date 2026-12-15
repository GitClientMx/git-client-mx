#!/usr/bin/env bash
# Houdt de lokale testlock vast zolang er iemand meeluistert: voor scripts/test-linux.sh, dat in Git Bash op Windows draait, waar geen flock is. Het
# script wordt in WSL gestart (wsl.exe), neemt de lock (scripts/local-lock.sh), meldt "LOCKED" (of "DENIED" na de wachttijd) en blijft dan staan tot zijn
# stdin dichtgaat. Gaat test-linux.sh dood, dan sluit stdin en laat dit de lock los.
#
# Gebruik: bash scripts/local-lock-hold.sh "<wat dit is>" [light|heavy]   (light is een Go-run, heavy een volledige queue-run: zie scripts/local-lock.sh)

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
. "$root/scripts/local-lock.sh"

if ! take_local_lock "${1:-testrun}" "${2:-light}"; then
  local_lock_refused
  echo DENIED
  exit 75
fi

echo LOCKED
# Wachten tot stdin dichtgaat (of er een regel komt).
read -r _ || true
