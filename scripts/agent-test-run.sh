#!/usr/bin/env bash
# Het deel van scripts/agent-test.sh dat in de container op de thuisserver draait (scripts/queue-remote.sh met QUEUE_ROLE=agent en QUEUE_CMD): het plan van
# scripts/test-changed.sh --emit uitvoeren. Niet bedoeld om op de laptop te draaien: daar is geen Go in WSL, en daar draait scripts/test-linux.sh.
#
# Het plan komt base64-gecodeerd in AGENT_PLAN_B64 (de container heeft geen .git, dus de wijzigingen zijn al aan de andere kant bepaald). Een regel per onderdeel:
#   GO_PKGS <importpaden>      go test van die pakketten
#   GO_RUN <regex> <pakket>    go test van één pakket, alleen de tests die bij de regex passen
#   FE_SPECS <specs>           Vitest met alleen die specs (paden relatief aan frontend/)
#   FE_ALL                     de hele frontendsuite
#   FULL                       alles, als scripts/queue-test.sh (ook golangci-lint)
# De exitcode is die van de eerste die faalt, na alle onderdelen: een agent wil bij één fout niet de rest missen.

set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

# Geen kleurcodes in de uitvoer, zoals scripts/queue-test.sh.
export NO_COLOR=1
unset FORCE_COLOR

started="$(date +%s)"

section() {
  printf '\n==> %s\n' "$*"
}

plan="$(printf '%s' "${AGENT_PLAN_B64:-}" | base64 -d 2> /dev/null || true)"
if [ -z "$plan" ]; then
  section "geen plan: niets te draaien (AGENT_PLAN_B64 is leeg)"
  printf 'QUEUE_TEST_RESULT mode=agent key= seconds=0 exit=0\n'
  exit 0
fi

# FULL vervangt alles: de hele queue-run, zoals hij op de merge queue gaat.
if printf '%s\n' "$plan" | grep -qx 'FULL'; then
  section "plan: alles (de wijzigingen zijn niet af te bakenen)"
  exec bash scripts/queue-test.sh
fi

status=0
mode="agent"

# npm ci alleen als package-lock.json veranderd is sinds de laatste installatie in dit slot: node_modules blijft in het volume staan.
frontend_deps() {
  local lock
  lock="$(sha256sum frontend/package-lock.json | cut -c1-16)"
  if [ -d frontend/node_modules ] && [ "$(cat frontend/node_modules/.agent-lock 2> /dev/null || true)" = "$lock" ]; then
    return 0
  fi

  section "frontend: npm ci (package-lock.json is nieuw in dit slot)"
  (cd frontend && npm ci --no-audit --no-fund) || return 1
  printf '%s' "$lock" > frontend/node_modules/.agent-lock
}

while IFS= read -r line; do
  [ -n "$line" ] || continue
  kind="${line%% *}"
  rest="${line#"$kind"}"
  rest="${rest# }"

  case "$kind" in
    GO_PKGS)
      section "go test: $rest"
      # shellcheck disable=SC2086 # de pakketten staan al gescheiden door spaties
      CGO_ENABLED=0 go test -tags purego -timeout 15m -parallel 8 $rest || status=1
      ;;
    GO_RUN)
      regex="${rest%% *}"
      pkg="${rest#* }"
      section "go test -run $regex: $pkg"
      CGO_ENABLED=0 go test -tags purego -timeout 15m -parallel 8 -run "$regex" "$pkg" || status=1
      ;;
    FE_SPECS | FE_ALL)
      if ! frontend_deps; then
        status=1
        continue
      fi
      args=()
      if [ "$kind" = "FE_SPECS" ]; then
        for spec in $rest; do
          args+=(--include "$spec")
        done
        section "frontend: specs $rest"
      else
        section "frontend: alle specs"
      fi
      (cd frontend && npm test -- --watch=false "${args[@]}") || status=1
      ;;
    *)
      section "onbekend onderdeel van het plan: $kind"
      status=1
      ;;
  esac
done <<< "$plan"

printf 'QUEUE_TEST_RESULT mode=%s key= seconds=%s exit=%s\n' "$mode" "$(($(date +%s) - started))" "$status"
exit "$status"
