#!/usr/bin/env bash
# Prestatiemeting van Log, Status en de graph (internal/git/bench_test.go), op Linux in WSL vanaf Windows, of
# gewoon op Linux (CI). De cijfers gaan naar bin/bench.txt; scripts/bench-check.mjs vergelijkt ze met
# scripts/bench-baseline.json.
#
# Gebruik:  scripts/bench.sh            meten en vergelijken (faalt bij een duidelijke verslechtering)
#           scripts/bench.sh --no-check alleen meten
#           GITMX_BENCH_COMMITS=10000 scripts/bench.sh   een kleinere testrepository (alleen om te proberen)
#           BENCHCOUNT=5 scripts/bench.sh    aantal herhalingen per benchmark (standaard 5; bench-check.mjs
#                                            neemt de snelste run, zodat een losstaande piek niet meetelt)
#           WSL_DISTRO=Debian scripts/bench.sh
# De testrepository (standaard 100.000 commits) komt eenmaal in de cachemap te staan (~/.cache/git-client-mx/bench).
set -euo pipefail
export MSYS_NO_PATHCONV=1

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
winroot="$(cd "$root" && pwd -W 2>/dev/null || echo "$root")"
distro="${WSL_DISTRO:-Ubuntu-24.04}"
benchtime="${BENCHTIME:-3x}"
benchcount="${BENCHCOUNT:-5}"
check=1
[ "${1:-}" = "--no-check" ] && check=0

cd "$root"
mkdir -p bin
out="bin/bench.txt"

if [ "$(uname -s)" = "Linux" ]; then
  CGO_ENABLED=0 go test -tags purego -run '^$' -bench . -benchtime "$benchtime" -count "$benchcount" -timeout 30m ./internal/git/ | tee "$out"
else
  bin="$winroot/bin/git-bench.test"
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -tags purego -o "$bin" ./internal/git/
  wsl_root="$(echo "$winroot" | sed -E 's#^([A-Za-z]):#/mnt/\L\1#')"
  # Een lege globale config, om dezelfde reden als in test-linux.sh (geen echte credential helper).
  wsl.exe -d "$distro" -- env GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GITMX_BENCH_COMMITS="${GITMX_BENCH_COMMITS:-}" \
    bash -c "cd '$wsl_root/internal/git' && '$wsl_root/bin/git-bench.test' -test.run '^\$' -test.bench . -test.benchtime '$benchtime' -test.count '$benchcount' -test.timeout 30m" | tr -d '\r' | tee "$out"
fi

if [ "$check" = 1 ]; then
  node scripts/bench-check.mjs "$out"
fi
