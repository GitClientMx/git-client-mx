#!/usr/bin/env bash
# Het testcommando van de merge queue voor deze repository: `bash scripts/queue-test.sh` (de instelling per repository in de app, Linux/WSL).
#
# Vast sinds 6 dec. 2026, na een proef van een week (28 nov. tot 5 dec.; 52 van 163 runs sloegen de frontend over, mediaan 16 s tegen 224 s, en er kwam
# geen fout in main door): de frontendfasen worden overgeslagen als de frontend precies zo is als bij de laatste GROENE run in deze proefmap. Wat het
# commando eerder deed, staat in docs/ONTWIKKELEN.md, om terug te gaan.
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
#
# Faalde er een test, dan staan de namen daar vlak boven nog een keer, onder "==> gefaalde tests". De wachtrij en de agent krijgen alleen het eind van de
# uitvoer, en `go test` noemt een gefaalde test bij zijn eigen pakket, met daarna de andere pakketten en hun logregels.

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

# De uitvoer van de tests, om er bij een fout de namen uit te halen.
captures="$(mktemp -d)"

# De gefaalde tests als "pakket: naam". go test noemt eerst de tests en daarna, met een tab erachter, het pakket; een pakket dat
# zonder testnaam faalt (bouwfout, panic, time-out) staat er met wat er wel bekend is.
failed_go_tests() {
  awk '
    /^[ \t]*--- FAIL: / { names[++n] = $3; next }
    /^panic: / { panic = $0; next }
    /^ok[ \t]/ { n = 0; panic = ""; next }
    /^FAIL\t/ {
      split($0, part, /[\t ]+/)
      pkg = part[2]
      sub(/^git-client-mx\//, "", pkg)
      for (i = 1; i <= n; i++) print pkg ": " names[i]
      if (n == 0) print pkg ": " (panic != "" ? panic : (index($0, "[") ? substr($0, index($0, "[")) : "faalde zonder testnaam"))
      n = 0; panic = ""
    }
    END { for (i = 1; i <= n; i++) print names[i] }
  ' "$1"
}

# Vitest: " FAIL  |frontend| bestand.spec.ts > groep > test".
failed_specs() {
  sed -n 's/^ *FAIL  *\(|[^|]*| *\)\{0,1\}\(.*\.spec\.ts.*\)$/\2/p' "$1" | awk '!seen[$0]++'
}

# Hoogstens 30 namen: genoeg om te zien wat er is, en het eind van de uitvoer blijft leesbaar.
list_failed_tests() {
  local names
  names="$(
    if [ -f "$captures/go" ]; then failed_go_tests "$captures/go"; fi
    if [ -f "$captures/frontend" ]; then failed_specs "$captures/frontend"; fi
  )"
  [ -n "$names" ] || return 0

  section "gefaalde tests"
  awk 'NR <= 30 { print } END { if (NR > 30) print "en " NR - 30 " meer" }' <<< "$names"
}

# Een regel in het log, ook als een stap faalt. Het log schrijven mag nooit zelf de run laten falen.
finish() {
  local code=$?
  local seconds=$(($(date +%s) - started))

  if [ "$code" != "0" ]; then
    list_failed_tests || true
  fi
  rm -rf "$captures" || true

  mkdir -p "$(dirname "$log")" 2>/dev/null || true
  printf '%s mode=%s key=%s seconds=%s exit=%s where=%s\n' "$(date -Iseconds)" "$mode" "${key:0:12}" "$seconds" "$code" "${QUEUE_WHERE:-local}" >> "$log" 2>/dev/null || true
  printf 'QUEUE_TEST_RESULT mode=%s key=%s seconds=%s exit=%s\n' "$mode" "${key:0:12}" "$seconds" "$code"
}
trap finish EXIT

# Hoogstens één zware run tegelijk op deze machine (scripts/local-lock.sh). Niet op de thuisserver (QUEUE_WHERE=thuisserver): daar heeft elk slot zijn eigen
# container en budget. queue-remote.sh neemt de lock zelf als hij lokaal verdergaat; dan staat QUEUE_LOCAL_LOCK_HELD=1 en is dit een no-op.
# shellcheck source=scripts/local-lock.sh
. "$root/scripts/local-lock.sh"
if ! take_local_lock "queue-test.sh" heavy; then
  local_lock_refused
  exit 75
fi

section "go test"
CGO_ENABLED=0 go test -tags purego ./internal/... 2>&1 | tee "$captures/go"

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
  (cd frontend && npm ci --no-audit --no-fund && npm run lint && npx ng test --watch=false && npx ng build) 2>&1 | tee "$captures/frontend"

  # Alleen hier, nadat alles slaagde. Eén marker tegelijk: een oudere hoort bij een invoer die er niet meer is.
  rm -rf frontend/.angular/queue-pass
  mkdir -p frontend/.angular/queue-pass
  date -Iseconds > "$marker"
fi

section "golangci-lint"
CGO_ENABLED=0 golangci-lint run --build-tags purego . ./internal/...
