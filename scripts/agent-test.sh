#!/usr/bin/env bash
# De testingang voor agents: draait de tests die je wijzigingen kunnen raken op de thuisserver, en alleen als dat niet kan lokaal, achter de lokale testlock.
# Zie docs/PLAN-test-wachtrij.md (fase 2). Gebruik dit in plaats van `task test`, `go test ./internal/...` of `ng test`: zo delen alle agents één begrensd budget
# en zet een derde agent de laptop niet op tilt.
#
#   scripts/agent-test.sh [--all] [--base <ref>] [--shallow] [--dry-run] [--local]
#
#   (zonder opties)  de tests die de wijzigingen sinds de merge-base met main raken (scripts/test-changed.sh): Go-pakketten en frontendspecs
#   --all            alles, zoals de merge queue het doet (ook golangci-lint); dat doet de queue, gebruik het alleen met een dringende reden
#   --base <ref>     in plaats van main
#   --shallow        alleen direct geraakte Go-pakketten (sneller, minder zeker)
#   --dry-run        laat het plan zien en draai niets
#   --local          niet naar de server, direct lokaal (achter de lokale testlock)
#
# Hoe: het plan (welke pakketten en specs) wordt hier bepaald, want de container op de server heeft geen .git. Het gaat daarna door scripts/queue-remote.sh met
# QUEUE_ROLE=agent: een eigen pool van QUEUE_AGENT_SLOTS (2) slots op de server, los van die van de merge queue, met per slot 3 kernen en 6 GB (de hele frontendsuite haalt ~4 GB: 4 GB gaf een OOM). In de container draait
# scripts/agent-test-run.sh. De exitcode is die van de tests.
#
# Kan de server niet (hij is uit, alle slots zijn bezet, de verbinding viel weg), dan draait dit zelf lokaal verder, met de reden in de uitvoer:
#   - Go via scripts/test-linux.sh (Linux-binaries in WSL, achter een lichte plek van de lokale testlock);
#   - de frontend op deze machine, achter de zware lock (alle plekken): hij past niet naast een andere run;
#   - bij --all daarna ook ESLint, ng build en golangci-lint (voor Linux), zoals scripts/queue-test.sh: een lokale --all slaat niets over. Staat golangci-lint
#     niet op het pad, dan zegt de uitvoer dat en is de exitcode niet 0.
# QUEUE_LOCAL_FALLBACK=0 geeft dan exitcode 75 en "GEEN TESTS GEDRAAID" in plaats van een lokale run. Een falende test op de server valt NOOIT terug.

set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

# Git Bash zou paden als /mnt/c/... en argumenten voor wsl.exe anders verminken.
export MSYS_NO_PATHCONV=1

all=0
local_only=0
dry=0
shallow=0
base="main"
while [ $# -gt 0 ]; do
  case "$1" in
    --all) all=1 ;;
    --base) base="$2"; shift ;;
    --shallow) shallow=1 ;;
    --dry-run) dry=1 ;;
    --local) local_only=1 ;;
    *) echo "onbekende optie: $1 (zie de kop van scripts/agent-test.sh)" >&2; exit 2 ;;
  esac
  shift
done

say() {
  printf '\n==> %s\n' "$*"
}

# ---- het plan -------------------------------------------------------------------------------------------------------------------------------------------

plan_file="$(mktemp)"
trap 'rm -f "$plan_file"' EXIT

if [ "$all" = 1 ]; then
  echo FULL > "$plan_file"
else
  args=(--base "$base" --emit "$plan_file")
  [ "$shallow" = 1 ] && args+=(--shallow)
  if ! bash scripts/test-changed.sh "${args[@]}"; then
    echo "het plan maken mislukte" >&2
    exit 2
  fi
fi

plan="$(cat "$plan_file")"
if [ -z "$plan" ]; then
  say "niets te testen: de wijzigingen raken geen tests"
  exit 0
fi

say "plan"
printf '%s\n' "$plan"
if [ "$dry" = 1 ]; then
  exit 0
fi

# ---- de server ------------------------------------------------------------------------------------------------------------------------------------------

on_windows=0
distro="${WSL_DISTRO:-Ubuntu-24.04}"
wsl_root=""
if command -v wsl.exe > /dev/null 2>&1; then
  on_windows=1
  winroot="$(cd "$root" && pwd -W 2> /dev/null || echo "$root")"
  # Windows-pad naar het WSL-pad (C:/x/y wordt /mnt/c/x/y).
  wsl_root="$(echo "$winroot" | sed -E 's#^([A-Za-z]):#/mnt/\L\1#')"
fi

plan_b64="$(printf '%s\n' "$plan" | base64 | tr -d '\n')"

run_on_server() {
  local fallback=()
  [ -n "${QUEUE_LOCAL_FALLBACK:-}" ] && fallback=("QUEUE_LOCAL_FALLBACK=$QUEUE_LOCAL_FALLBACK")

  if [ "$on_windows" = 1 ]; then
    # In WSL, zoals de merge queue het ook doet: daar is flock voor de slots, en docker.exe voor de context van de thuisserver. De bron gaat als tar mee.
    wsl.exe -d "$distro" -- env QUEUE_ROLE=agent "AGENT_PLAN_B64=$plan_b64" "${fallback[@]}" bash "$wsl_root/scripts/queue-remote.sh"
  else
    QUEUE_ROLE=agent AGENT_PLAN_B64="$plan_b64" env "${fallback[@]}" bash scripts/queue-remote.sh
  fi
}

# ---- lokaal -------------------------------------------------------------------------------------------------------------------------------------------

# Het plan lokaal uitvoeren. Op Windows: Go via test-linux.sh (de lichte lock zit daarin), de frontend hier achter de zware lock. Zonder WSL (Linux): het script van de
# container zelf, achter de zware lock.
run_locally() {
  local status=0 go_pkgs=() full=0 fe_all=0 fe_specs="" line kind rest pkg

  if [ "$on_windows" = 0 ]; then
    # shellcheck source=scripts/local-lock.sh
    . "$root/scripts/local-lock.sh"
    take_local_lock "agent-test.sh" heavy || { local_lock_refused; return 75; }
    AGENT_PLAN_B64="$plan_b64" bash scripts/agent-test-run.sh
    return $?
  fi

  while IFS= read -r line; do
    [ -n "$line" ] || continue
    kind="${line%% *}"
    rest="${line#"$kind"}"
    rest="${rest# }"
    case "$kind" in
      FULL) full=1; fe_all=1 ;;
      GO_PKGS) for pkg in $rest; do go_pkgs+=("${pkg#*/internal/}"); done ;;
      # test-linux.sh draait een pakket als geheel; de selectie van tests binnen services vervalt lokaal.
      GO_RUN) go_pkgs+=("${rest#* }") ;;
      FE_SPECS) fe_specs="$fe_specs $rest" ;;
      FE_ALL) fe_all=1 ;;
    esac
  done <<< "$plan"

  # GO_RUN geeft het importpad van het pakket: ook daar de naam zonder module.
  local short=()
  for pkg in "${go_pkgs[@]}"; do short+=("${pkg#*/internal/}"); done

  if [ "$full" = 1 ]; then
    say "lokaal: alle Go-tests (test-linux.sh)"
    bash scripts/test-linux.sh || status=$?
  elif [ "${#short[@]}" -gt 0 ]; then
    say "lokaal: Go-tests van ${short[*]} (test-linux.sh)"
    bash scripts/test-linux.sh "${short[@]}" || status=$?
  fi

  if [ "$fe_all" = 1 ] || [ -n "$fe_specs" ]; then
    # shellcheck source=scripts/lock-from-windows.sh
    . "$root/scripts/lock-from-windows.sh"
    if ! acquire_wsl_lock "agent-test.sh (frontend)" heavy "$distro" "$wsl_root"; then
      say "GEEN FRONTENDTESTS GEDRAAID: de lokale testlock bleef bezet"
      return 75
    fi

    if [ ! -d frontend/node_modules ]; then
      say "lokaal: frontend/node_modules ontbreekt, npm ci"
      (cd frontend && npm ci --no-audit --no-fund) || return 1
    fi

    # FULL is alles wat de merge queue draait (scripts/queue-test.sh): naast de tests ook ESLint, ng build en golangci-lint. Achter dezelfde zware lock, en
    # een onderdeel dat faalt stopt de rest niet.
    if [ "$full" = 1 ]; then
      say "lokaal: ESLint"
      (cd frontend && npm run lint) || status=1
    fi

    say "lokaal: frontendtests ${fe_specs:-(alles)}"
    if [ "$fe_all" = 1 ]; then
      (cd frontend && npm test -- --watch=false) || status=1
    else
      # Op Windows loopt npm via cmd.exe, en dat neemt hoogstens 8191 tekens per opdrachtregel: met veel specs stopte de run met "The command
      # line is too long". Daarom in porties van hoogstens FE_BATCH_CHARS tekens aan --include-argumenten; elke portie is een eigen ng test.
      local batch=() length=0 limit="${FE_BATCH_CHARS:-6000}"
      for spec in $fe_specs; do
        if [ ${#batch[@]} -gt 0 ] && [ $((length + ${#spec} + 11)) -gt "$limit" ]; then
          (cd frontend && npm test -- --watch=false "${batch[@]}") || status=1
          batch=()
          length=0
        fi
        batch+=(--include "$spec")
        length=$((length + ${#spec} + 11))
      done
      if [ ${#batch[@]} -gt 0 ]; then
        (cd frontend && npm test -- --watch=false "${batch[@]}") || status=1
      fi
    fi

    if [ "$full" = 1 ]; then
      say "lokaal: ng build"
      (cd frontend && npx ng build) || status=1

      # De root van de repository embedt frontend/dist, en golangci-lint laadt dat pakket mee: het bestand moet er zijn, ook na een build die faalde.
      if [ ! -e frontend/dist/index.html ]; then
        mkdir -p frontend/dist
        printf '<!doctype html>\n' > frontend/dist/index.html
      fi

      if command -v golangci-lint > /dev/null 2>&1; then
        # Voor Linux, zoals de queue: de bestanden met een buildconstraint voor Unix horen erbij.
        say "lokaal: golangci-lint (GOOS=linux)"
        GOOS=linux CGO_ENABLED=0 golangci-lint run --build-tags purego . ./internal/... || status=1
      else
        say "GEEN GOLANGCI-LINT GEDRAAID: golangci-lint staat niet op het pad (de versie staat in scripts/queue-remote/Dockerfile); deze run telt als mislukt"
        status=1
      fi
    fi
  fi

  return "$status"
}

if [ "$local_only" = 1 ]; then
  say "lokaal, op verzoek (--local)"
  run_locally
  exit $?
fi

run_on_server
code=$?
if [ "$code" = 76 ]; then
  say "de server kan niet; lokaal verdergaan (zie de reden hierboven)"
  run_locally
  exit $?
fi

exit "$code"
