#!/usr/bin/env bash
# Draait alleen de tests die door je wijzigingen geraakt kunnen zijn.
#
#   scripts/test-changed.sh [--base <ref>] [--shallow] [--dry-run] [--emit <bestand>]
#
# Wijzigingen = alles sinds de merge-base met <ref> (standaard main), plus wat nog niet
# gecommit is; een verwijderd bestand telt mee. Go: de gewijzigde pakketten en alle pakketten die ze (ook indirect)
# importeren. Een ander bestand onder internal/ (een sjabloon, een ingebed bestand) telt als wijziging van het pakket
# waar het in ligt. In internal/services alleen de tests uit de bij de wijziging horende *_test.go, tenzij dat niet te
# bepalen is of een pakket waar services van afhangt mee wijzigde. Dan draait services helemaal. Frontend: alleen de
# specs die de wijziging via imports raken. De configuratie van een linter geeft alles, want alleen dan draait de lint.
#
# --shallow : pakketten die alleen indirect geraakt zijn slaan we over (sneller, minder zeker)
# --dry-run : laat zien wat er zou draaien, zonder te draaien
# --emit <bestand> : draai niets, maar schrijf het plan voor scripts/agent-test.sh: een regel per onderdeel (GO_PKGS <pakketten>, GO_RUN <regex> <pakket>,
#                    FE_SPECS <specs>, FE_ALL, of FULL als de reikwijdte niet te bepalen is). De pakketten zijn die voor Linux (GOOS=linux): het plan draait daar.
#
# Dit is voor tijdens het werken. `task test` en de CI draaien altijd alles.
set -euo pipefail
cd "$(dirname "$0")/.."

base=main; head=HEAD; shallow=0; dry=0; emit=""
while [ $# -gt 0 ]; do
  case "$1" in
    --base) base="$2"; shift ;;
    --head) head="$2"; shift ;;
    --shallow) shallow=1 ;;
    --dry-run) dry=1 ;;
    --emit) emit="$2"; shift ;;
    *) echo "onbekende optie: $1" >&2; exit 2 ;;
  esac
  shift
done

# Het plan van --emit draait op Linux: kies de pakketten en imports van daar (bestanden met een buildconstraint voor Windows horen er niet bij).
if [ -n "$emit" ]; then export GOOS=linux; : > "$emit"; fi
plan() { printf '%s\n' "$*" >> "$emit"; }

module=$(go list -m)
mb=$(git merge-base "$base" "$head")
# Ook verwijderde bestanden (D): de tests van hun pakket kunnen erdoor breken. Zonder hernoemingen te volgen, zodat een verplaatst bestand ook op zijn oude
# plek telt.
changed=$( { git diff --name-only --no-renames --diff-filter=ACMD "$mb" "$head"
             [ "$head" = HEAD ] && git diff --name-only --no-renames --diff-filter=ACMD HEAD
             [ "$head" = HEAD ] && git ls-files --others --exclude-standard; true; } | sort -u )

if [ -z "$changed" ]; then echo "Geen wijzigingen t.o.v. $base: niets te testen."; exit 0; fi

run() { echo "+ $*"; if [ "$dry" = 0 ] && [ -z "$emit" ]; then "$@"; fi; }
full() { echo "Terugval op alles: $1"; if [ -n "$emit" ]; then plan FULL; exit 0; fi; run task test; exit $?; }

# Bestanden waarvan we de reikwijdte niet kunnen bepalen.
if echo "$changed" | grep -qE '^(go\.mod|go\.sum|Taskfile\.yml|scripts/|internal/lfsfake/|frontend/(package(-lock)?\.json|angular\.json|tsconfig[^/]*|vitest[^/]*))|/testdata/'; then
  full "go.mod/go.sum, Taskfile, testhulp, testdata of frontend-config gewijzigd"
fi
# De regels van een linter raken geen test, maar wel de lint: die draait alleen in de volledige run.
if echo "$changed" | grep -qE '^(\.golangci\.ya?ml|frontend/(eslint\.config\.[^/]*|eslint-rules/.*|scripts/lint\.mjs))$'; then
  full "de configuratie van golangci-lint of ESLint gewijzigd"
fi

# ---- Go ----
# Alles onder internal/, niet alleen *.go: een sjabloon of ingebed bestand hoort bij het pakket waar het in ligt.
infiles=$(echo "$changed" | grep -E '^internal/' || true)
status=0
if [ -n "$infiles" ]; then
  # "pakket import1 import2 ..." per regel, inclusief test-imports.
  graph=$(go list -f '{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./internal/...)
  known=$(echo "$graph" | cut -d' ' -f1)

  # Het pakket van een bestand: zijn map, of de eerste map daarboven die een pakket is (een ingebed bestand in een submap, of een pakket dat verwijderd is).
  package_of() {
    local dir
    dir=$(dirname "$1")
    while [ "$dir" != "internal" ] && [ "$dir" != "." ]; do
      if echo "$known" | grep -qx "$module/$dir"; then echo "$module/$dir"; return; fi
      dir=$(dirname "$dir")
    done
  }
  direct=$(for f in $infiles; do package_of "$f"; done | sort -u)

  # De pakketten van $1 en alles wat ze (ook indirect) importeert.
  dependents() {
    echo "$graph" | awk -v seeds="$1" '
      BEGIN { n = split(seeds, s, "\n"); for (i = 1; i <= n; i++) if (s[i] != "") hit[s[i]] = 1 }
      { pkg[NR] = $1; line[NR] = $0 }
      END {
        do { grew = 0
          for (i = 1; i <= NR; i++) { if (pkg[i] in hit) continue
            m = split(line[i], f, " ")
            for (j = 2; j <= m; j++) if (f[j] in hit) { hit[pkg[i]] = 1; grew = 1; break } } } while (grew)
        for (p in hit) print p }' | sort
  }
  if [ "$shallow" = 1 ]; then affected="$direct"; else affected=$(dependents "$direct"); fi

  svc="$module/internal/services"
  # Wijzigde er ook een pakket waar services van afhangt, dan zegt de naam van het gewijzigde bestand in services niet meer welke tests geraakt zijn.
  others=$(echo "$direct" | grep -vx "$svc" || true)
  svcdeps=0
  if [ -n "$others" ]; then
    reached=$(dependents "$others")
    if echo "$reached" | grep -qx "$svc"; then svcdeps=1; fi
  fi

  pkgs=""; svcrun=""
  for p in $affected; do
    if [ "$p" = "$svc" ]; then
      if ! echo "$direct" | grep -qx "$svc"; then
        if [ "$shallow" = 1 ]; then continue; fi
        echo "services alleen indirect geraakt: draait helemaal (of gebruik --shallow)"; pkgs="$pkgs $p"; continue
      fi
      if [ "$svcdeps" = 1 ] && [ "$shallow" = 0 ]; then
        echo "services en een pakket waar het van afhangt gewijzigd: draait helemaal (of gebruik --shallow)"; pkgs="$pkgs $p"; continue
      fi
      # Direct gewijzigd: tests van de bijbehorende *_test.go, anders alles.
      names=""; ok=1
      for f in $(echo "$infiles" | grep '^internal/services/'); do
        case "$f" in *.go) ;; *) ok=0; echo "$f is geen Go-bestand: welke tests het raakt is niet te bepalen"; break ;; esac
        t="${f%_test.go}"; t="${t%.go}_test.go"
        if [ ! -f "$t" ]; then ok=0; echo "geen $t voor $f"; break; fi
        n=$(grep -ohE '^func (Test[A-Za-z0-9_]+)' "$t" | sed 's/^func //' || true)
        if [ -z "$n" ]; then ok=0; echo "geen tests in $t"; break; fi
        names="$names $n"
      done
      if [ "$ok" = 1 ]; then svcrun=$(echo $names | tr ' ' '\n' | sort -u | paste -sd'|'); else pkgs="$pkgs $p"; fi
    else pkgs="$pkgs $p"; fi
  done
  [ -n "$pkgs" ] && { [ -n "$emit" ] && plan "GO_PKGS $pkgs"; run go test -timeout 15m -parallel 8 $pkgs || status=1; }
  [ -n "$svcrun" ] && { [ -n "$emit" ] && plan "GO_RUN ^($svcrun)\$ $svc"; run go test -timeout 15m -parallel 8 -run "^($svcrun)\$" "$svc" || status=1; }
  [ -z "$pkgs$svcrun" ] && echo "Go: geen pakketten om te draaien."
else
  echo "Go: geen gewijzigde bestanden onder internal/."
fi

# ---- Frontend ----
fe=$(echo "$changed" | grep -E '^frontend/(src|bindings)/.*\.(ts|html|scss|css)$' || true)
if [ -n "$fe" ]; then
  # Specs die de gewijzigde bestanden direct of via imports raken (importgraaf).
  specs=$(echo "$fe" | xargs node scripts/related-specs.mjs)
  cd frontend
  if [ "$specs" = "ALL" ]; then echo "Frontend: reikwijdte onbekend, draait helemaal"; [ -n "$emit" ] && plan FE_ALL; run npm test -- --watch=false || status=1
  elif [ -z "$specs" ]; then echo "Frontend: geen specs raken de wijziging."
  else
    # related-specs.mjs geeft een spec per regel; het plan is een regel per onderdeel.
    [ -n "$emit" ] && plan "FE_SPECS $(echo $specs)"
    # In porties: op Windows loopt npm via cmd.exe, dat hoogstens 8191 tekens per opdrachtregel neemt (zie agent-test.sh).
    batch=(); length=0
    for s in $specs; do
      if [ ${#batch[@]} -gt 0 ] && [ $((length + ${#s} + 11)) -gt "${FE_BATCH_CHARS:-6000}" ]; then
        run npm test -- --watch=false "${batch[@]}" || status=1
        batch=(); length=0
      fi
      batch+=(--include "$s"); length=$((length + ${#s} + 11))
    done
    run npm test -- --watch=false "${batch[@]}" || status=1
  fi
else
  echo "Frontend: geen gewijzigde bestanden onder frontend/src."
fi
exit $status
