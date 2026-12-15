#!/usr/bin/env bash
# Draait de Go-tests van internal/... op Linux, in WSL, vanaf Windows.
#
# Waarom: elke test start tientallen git-processen. Op Windows kost een proces 80 ms of meer (Defender
# scant git.exe en zijn dll's), in Linux 2 ms. Dezelfde suite duurt hier 14 minuten op Windows en een
# fractie daarvan in WSL; CI draait ook op Linux. Windows blijft nodig voor wat alleen daar speelt
# (padscheidingstekens, git 2.54): draai dat met `task test` en het pakket dat je raakt.
#
# Gebruik:  scripts/test-linux.sh [pakket...]      bijvoorbeeld: scripts/test-linux.sh git services
#           WSL_DISTRO=Debian scripts/test-linux.sh
set -euo pipefail

# Git Bash zou paden als /mnt/c/... en argumenten voor wsl.exe anders verminken.
export MSYS_NO_PATHCONV=1

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# go.exe en wsl.exe willen een Windows-pad (C:/...), geen /c/... van Git Bash.
winroot="$(cd "$root" && pwd -W 2>/dev/null || echo "$root")"
distro="${WSL_DISTRO:-Ubuntu-24.04}"
out="$root/bin/linux-tests"
winout="$winroot/bin/linux-tests"
# Wat in WSL iets nodig heeft dat er niet is (CI en Windows dekken het wel): TestMutationCheck... start echte
# `go test`, en Go staat niet in WSL.
skip="${LINUX_TEST_SKIP:-^TestMutationCheckKillsAndSurvivesWithRealGoTests\$}"

# Windows-pad naar het WSL-pad (C:/x/y wordt /mnt/c/x/y).
wsl_root="$(echo "$winroot" | sed -E 's#^([A-Za-z]):#/mnt/\L\1#')"

cd "$root"

# De lokale testlock (scripts/local-lock.sh): hoogstens twee Go-runs tegelijk op deze machine (een queue-run neemt alle plekken), ook als meer agents tegelijk testen. Hij moet in WSL
# genomen worden (Git Bash heeft geen flock) en ook de bouw hieronder dekken, want dat zijn tientallen go-processen tegelijk. Daarom start dit een hulpproces in
# WSL dat de lock neemt en vasthoudt tot zijn stdin dichtgaat: sluit dit script (ook als het wordt afgebroken), dan laat WSL de lock los.
if [ "${QUEUE_LOCAL_LOCK:-1}" != "0" ]; then
  coproc lockholder { wsl.exe -d "$distro" -- bash "$wsl_root/scripts/local-lock-hold.sh" "test-linux.sh" light; }
  while IFS= read -r line <&"${lockholder[0]}"; do
    line="${line%$'\r'}"
    case "$line" in
      LOCKED) break ;;
      DENIED) exit 75 ;;
      *) printf '%s\n' "$line" ;;
    esac
  done
fi

mkdir -p "$out"
rm -f "$out"/*.test

if [ "$#" -gt 0 ]; then
  packages=("$@")
else
  mapfile -t packages < <(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./internal/... | tr -d '\r' | sed -e 's#.*/internal/##' | grep -v '^$')
fi

echo "== bouw ${#packages[@]} Linux-testbinaries"
pids=()
for pkg in "${packages[@]}"; do
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -tags purego -o "$winout/${pkg//\//_}.test" "./internal/$pkg/" &
  pids+=("$!")
done
for pid in "${pids[@]}"; do
  wait "$pid" || { echo "bouwen mislukt" >&2; exit 1; }
done

# Een script in WSL dat één pakket draait, vanuit zijn eigen map. De globale git-config is leeg: die kan in
# WSL naar de Windows Credential Manager wijzen (dat wist echte logins; zie de notitie over helper=manager).
runner="$out/run-one.sh"
cat > "$runner" <<EOF
#!/usr/bin/env bash
pkg="\$1"
cd "$wsl_root/internal/\$pkg" || exit 2
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
# Een worktree heeft een .git-bestand met een Windows-pad; zoek niet omhoog buiten de checkout.
export GIT_CEILING_DIRECTORIES="$wsl_root"
bin="$wsl_root/bin/linux-tests/\${pkg//\//_}.test"
if [ ! -x "\$bin" ]; then echo "skip  \$pkg (geen Linux-tests)"; exit 0; fi
log="\$(mktemp)"
if "$wsl_root/bin/linux-tests/\${pkg//\//_}.test" -test.timeout 10m -test.skip '$skip' >"\$log" 2>&1; then
  echo "ok    \$pkg"
else
  echo "FAIL  \$pkg"; tail -n 60 "\$log"; exit 1
fi
EOF
sed -i 's/\r$//' "$runner"

echo "== draai in WSL ($distro)"
start=$(date +%s)
status=0
printf '%s\n' "${packages[@]}" |
  wsl.exe -d "$distro" -- xargs -P "${LINUX_TEST_JOBS:-6}" -I{} bash "$wsl_root/bin/linux-tests/run-one.sh" {} || status=$?
echo "== klaar na $(( $(date +%s) - start )) s (exit $status)"
exit "$status"
