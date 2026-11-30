#!/usr/bin/env bash
# Het testcommando van de merge queue voor deze repository: `bash scripts/queue-test.sh` (de instelling per repository in de app, Linux/WSL).
#
# PROEF van een week (28 nov. 2026 tot 5 dec. 2026): de frontendfasen worden overgeslagen als de frontend precies zo is als bij de laatste GROENE run
# in deze proefmap. Wat het commando eerst deed, staat in docs/ISSUE-MERGE-WACHTRIJ-SNELHEID.md, om terug te gaan.
#
# Wat altijd draait: de Go-tests en golangci-lint. Wat overgeslagen kan worden: `npm ci`, ESLint, Vitest en `ng build` (samen ~175 s van ~324 s).
#
# Hoe het besluit valt: een hash over alle bestanden van de frontend (frontend/scripts/inputs-hash.mjs: ook de bindings, de versie van Node en
# package-lock.json; niet node_modules, dist en .angular). Een marker met die hash staat in frontend/.angular/queue-pass, en wordt alleen geschreven nadat
# ALLE frontendfasen slaagden. Dus:
#   - een branch zonder wijzigingen in frontend/ slaat over, ook als hij Go raakt;
#   - elke wijziging in frontend/, ook in de bindings die de Go-kant genereert, geeft een andere hash en dus een volledige run;
#   - een rode frontend schrijft geen marker: de volgende poging draait weer alles;
#   - een nieuwe of weggeveegde proefmap heeft geen marker: een volledige run (de veilige uitkomst).
# `.angular` blijft staan tussen rondes (trialKeep in internal/services/merge_queue_persistent.go); een andere package-lock.json gooit het weg.
#
# De CI (.forgejo/workflows/ci.yml) draait bij elke push de volledige frontend: wat dit hier overslaat, vangt die nog steeds.
#
# QUEUE_FULL=1 bash scripts/queue-test.sh draait alles, ook met een marker (te zetten in het testcommando).
#
# Elke run schrijft een regel in ~/.cache/git-client-mx/queue-test.log: tijd, mode (full of skip), de eerste twaalf tekens van de sleutel, de duur, de
# exitcode en waar het draaide (QUEUE_WHERE; scripts/queue-remote.sh zet dat). Daaruit is na de proef te zien hoe vaak er is overgeslagen en wat het opleverde.
# Aan het eind staat ook één regel QUEUE_TEST_RESULT op de uitvoer, voor scripts/queue-remote.sh, dat de uitslag van een run op de server zo terugleest.

set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

# Geen kleurcodes in de uitvoer: de queue en het feedbackvenster tonen de escapes anders letterlijk. FORCE_COLOR wint van NO_COLOR, dus die gaat weg.
export NO_COLOR=1
unset FORCE_COLOR

log="${XDG_CACHE_HOME:-$HOME/.cache}/git-client-mx/queue-test.log"
started="$(date +%s)"
mode="start"
key=""

section() {
  printf '\n==> %s\n' "$*"
}

# Een regel in het log, ook als een stap faalt. Het log schrijven mag nooit zelf de run laten falen.
finish() {
  local code=$?
  local seconds=$(($(date +%s) - started))

  mkdir -p "$(dirname "$log")" 2>/dev/null || true
  printf '%s mode=%s key=%s seconds=%s exit=%s where=%s\n' "$(date -Iseconds)" "$mode" "${key:0:12}" "$seconds" "$code" "${QUEUE_WHERE:-local}" >> "$log" 2>/dev/null || true
  printf 'QUEUE_TEST_RESULT mode=%s key=%s seconds=%s exit=%s\n' "$mode" "${key:0:12}" "$seconds" "$code"
}
trap finish EXIT

section "go test"
CGO_ENABLED=0 go test -tags purego ./internal/...

key="$(node frontend/scripts/inputs-hash.mjs)"
marker="frontend/.angular/queue-pass/$key"

if [ "${QUEUE_FULL:-}" != "1" ] && [ -e "$marker" ]; then
  mode="skip"
  section "frontend: niets veranderd sinds de laatste groene run (${key:0:12}); npm ci, lint, ng test en ng build overgeslagen"

  # De root van de repository embedt frontend/dist, en golangci-lint laadt dat pakket mee. Het leest de inhoud niet; het bestand moet er zijn.
  if [ ! -e frontend/dist/index.html ]; then
    mkdir -p frontend/dist
    printf '<!doctype html>\n' > frontend/dist/index.html
  fi
else
  mode="full"
  section "frontend: npm ci, lint, ng test en ng build"
  (cd frontend && npm ci --no-audit --no-fund && npm run lint && npx ng test --watch=false && npx ng build)

  # Alleen hier, nadat alles slaagde. Eén marker tegelijk: een oudere hoort bij een invoer die er niet meer is.
  rm -rf frontend/.angular/queue-pass
  mkdir -p frontend/.angular/queue-pass
  date -Iseconds > "$marker"
fi

section "golangci-lint"
CGO_ENABLED=0 golangci-lint run --build-tags purego . ./internal/...
