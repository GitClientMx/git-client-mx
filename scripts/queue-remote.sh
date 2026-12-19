#!/usr/bin/env bash
# Het testcommando van de merge queue als de tests op de thuisserver moeten draaien: `bash scripts/queue-remote.sh` (de instelling per repository in de app,
# in plaats van `bash scripts/queue-test.sh`, dat dit script zelf aanroept). Voor Linux/WSL.
#
# Waarom: de laptop heeft 15 GB en zat al krap, de VM deelt zijn kernen met Windows, en de willekeurige timeouts kwamen door die krapte. De thuisserver is een
# echte Ubuntu-machine met 12 kernen en 16 GB. Zie docs/ONTWIKKELEN.md.
#
# Hoe: de proefmap gaat als tar naar een container op de thuisserver, die via de Docker-context `thuisserver` bereikt wordt (jouw SSH-sleutel; geen nieuwe
# rechten). Daar draait scripts/queue-test.sh, met caches (node_modules, .angular, Go) in twee eigen volumes, zodat een volgende run warm begint. De uitvoer
# komt live terug, en de exitcode is die van de tests.
#
# Wat een run niet mag doen op de server, waar ook Forgejo, MongoDB en de CI-runner draaien:
#   - Een harde grens op kernen (QUEUE_CPUS, 8 van 12) en geheugen (QUEUE_MEMORY, 10g, zonder swap), en een hogere oom-score: bij geheugennood sterft deze
#     container als eerste, niet Forgejo of de database.
#   - Alleen twee eigen volumes, geen bindmounts, niet privileged, niet de Docker-socket.
#   - Eerst wachten (hooguit QUEUE_LOAD_WAIT, 300 s, elke QUEUE_LOAD_POLL = 15 s kijken) tot de belasting onder QUEUE_MAX_LOAD (6) is, zodat een run niet bovenop
#     een CI-run komt. Daarna gaat hij toch door: de queue mag niet blijven hangen.
#   - Eén run tegelijk (vaste containernaam); een achtergebleven container van een afgebroken run wordt eerst opgeruimd.
#   - Meer runs tegelijk alleen met QUEUE_SLOTS=2 of 3 (de merge-trein van de queue, "Test ahead"; zet het gelijk aan de diepte daar). Dan krijgt elke run een slot
#     met een eigen containernaam en een eigen work-volume, en deelt hij het totaal: QUEUE_CPUS en QUEUE_MEMORY zijn het budget van alle slots samen, dus twee
#     runs van elk de helft (4 kernen, 5 GB) en niet twee keer 8 en 10 GB. Het slot is een flock op een bestand naast het log: een dood script laat het vanzelf los.
#     Zijn alle slots bezet, dan wacht de run (hooguit QUEUE_SLOT_WAIT, 1800 s) en valt daarna terug op lokaal; een lopende run wordt nooit afgebroken. Zonder
#     QUEUE_SLOTS (of 1) is er niets veranderd: één slot, zonder slot, en een tweede script ruimt de container van het eerste op.
#   - Een tijdgrens (QUEUE_TIMEOUT, 1500 s) in de container.
#   - Meer Vitest-workers dan op de laptop: 4 in een slot met minstens 6 GB, anders 2 (QUEUE_VITEST_WORKERS wint), als VITEST_MAX_WORKERS
#     (frontend/vitest-base.config.mts). De laptop zet het niet en blijft op 2.
#     ESLint blijft in één draad: met --concurrency=4 bouwde elke draad zijn eigen TypeScript-programma en liep een slot van 6 GB vol (gemeten 19 dec. 2026).
#   - Niet doorlopen als niemand meer wacht. De app breekt een ronde af met SIGKILL; docker.exe verdwijnt dan, maar de container niet vanzelf. Daarom stuurt dit
#     script na de bron elke QUEUE_HEARTBEAT (1 s) een teken van leven over stdin, en stopt de container de tests als stdin dichtgaat of QUEUE_HEARTBEAT_GRACE
#     (60 s) stil blijft. Een trap hier helpt niet: SIGKILL slaat hem over.
#
# Terugval op lokaal draaien in WSL (scripts/queue-test.sh), met de reden in de uitvoer en in het log, als: QUEUE_LOCAL=1 is gezet; er geen docker.exe is; de
# thuisserver niet bereikbaar is (hij gaat om 21.00 uur uit); de image niet te bouwen is; of de verbinding wegviel voordat de tests klaar waren (er is dan geen
# eindregel). Een test die faalt op de server valt NOOIT terug: dat is een echte fout en wordt gemeld. docker.exe en niet docker: de docker in WSL is een andere,
# lokale engine die de context niet kent.
#
# Voor agents (QUEUE_ROLE=agent, via scripts/agent-test.sh): een eigen pool naast die van de queue, zodat een agent de queue nooit uithongert of afbreekt. Het commando
# in de container is dan scripts/agent-test-run.sh, met het plan in AGENT_PLAN_B64 (QUEUE_CMD vervangt het). De pool heeft QUEUE_AGENT_SLOTS slots (1-3, standaard 2), elk met
# een eigen container (git-client-mx-queue-agent-<n>), work-volume en slotbestand, en elk met zijn eigen budget (QUEUE_AGENT_CPUS, 3, en QUEUE_AGENT_MEMORY, 6g),
# niet gedeeld: dit is geen "Test ahead" van één run. Draait de queue ondertussen, dan wacht een agentrun net als een queuerun op een lage belasting. Is er
# geen server, geen slot of geen flock, dan draait dit script NIETS lokaal maar eindigt met exitcode 76 ("de server kan niet"): lokaal verdergaan is aan
# scripts/agent-test.sh, dat daar zijn eigen lock voor heeft (er is geen Go in WSL). QUEUE_LOCAL_FALLBACK=0 geeft ook hier 75.
#
# Nooit op de laptop: QUEUE_LOCAL_FALLBACK=0. Dan eindigt elk van die redenen met "GEEN TESTS GEDRAAID", de reden en exitcode 75 in plaats van een lokale run.
# De queue telt dat als rood; opnieuw in de wachtrij zetten als de server weer kan.

set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

context="${QUEUE_CONTEXT:-thuisserver}"
dockerfile="scripts/queue-remote/Dockerfile"
log="${XDG_CACHE_HOME:-$HOME/.cache}/git-client-mx/queue-test.log"
name="git-client-mx-queue"
work_volume="git-client-mx-queue-work"
started="$(date +%s)"
role="${QUEUE_ROLE:-queue}"
if [ "$role" = "agent" ]; then
  slots="${QUEUE_AGENT_SLOTS:-2}"
else
  role="queue"
  slots="${QUEUE_SLOTS:-1}"
fi
case "$slots" in 1 | 2 | 3) ;; *) slots="$([ "$role" = agent ] && echo 2 || echo 1)" ;; esac
slot=0
# De namen en het slotbestand per rol: de pool van de agents deelt niets met die van de queue.
slot_prefix="queue-remote-slot"
role_suffix=""
if [ "$role" = "agent" ]; then
  slot_prefix="queue-remote-agent-slot"
  role_suffix="-agent"
fi

say() {
  printf '\n==> %s\n' "$*"
}

# Lokaal draaien, met de reden. Vervangt dit proces: de exitcode is die van de tests. Met QUEUE_LOCAL_FALLBACK=0 wordt een terugval geweigerd (exitcode 75);
# QUEUE_LOCAL=1 is geen terugval maar een keuze, en draait dus wel.
run_local() {
  if [ "$role" = "agent" ] && [ "${QUEUE_LOCAL_FALLBACK:-1}" != "0" ]; then
    mkdir -p "$(dirname "$log")" 2> /dev/null || true
    printf '%s mode=agent-no-server key= seconds=%s exit=76 where=none:%s\n' "$(date -Iseconds)" "$(($(date +%s) - started))" "$1" >> "$log" 2> /dev/null || true
    say "DE THUISSERVER KAN NIET: $1"
    printf 'Deze run draait hier niets lokaal (QUEUE_ROLE=agent): scripts/agent-test.sh gaat zelf lokaal verder, achter de lokale testlock.\n'
    exit 76
  fi

  if [ "${QUEUE_LOCAL_FALLBACK:-1}" = "0" ] && [ "${QUEUE_LOCAL:-}" != "1" ]; then
    mkdir -p "$(dirname "$log")" 2> /dev/null || true
    printf '%s mode=refused key= seconds=%s exit=75 where=none:%s\n' "$(date -Iseconds)" "$(($(date +%s) - started))" "$1" >> "$log" 2> /dev/null || true
    say "GEEN TESTS GEDRAAID: $1"
    printf 'Lokaal draaien staat uit (QUEUE_LOCAL_FALLBACK=0). Dit ligt niet aan de branch: zet hem opnieuw in de wachtrij als de thuisserver weer kan.\n'
    exit 75
  fi

  # De lokale testlock (scripts/local-lock.sh), vóór de melding "tests lokaal": een run die wacht draait nog niets. De lock blijft bij de exec hieronder
  # in handen van dit proces; QUEUE_LOCAL_LOCK_HELD=1 zorgt dat queue-test.sh hem niet nog eens neemt.
  # shellcheck source=scripts/local-lock.sh
  . "$root/scripts/local-lock.sh"
  if ! take_local_lock "queue-remote.sh (terugval: $1)" heavy; then
    local_lock_refused
    exit 75
  fi

  say "tests lokaal in WSL: $1"
  QUEUE_WHERE="local:$1" exec bash scripts/queue-test.sh
}

docker_bin="${QUEUE_DOCKER:-}"
if [ -z "$docker_bin" ]; then
  if command -v docker.exe > /dev/null 2>&1; then
    docker_bin="docker.exe"
  elif command -v docker > /dev/null 2>&1; then
    docker_bin="docker"
  fi
fi

remote() {
  "$docker_bin" --context "$context" "$@"
}

if [ "${QUEUE_LOCAL:-}" = "1" ]; then
  run_local "QUEUE_LOCAL=1"
fi
if [ -z "$docker_bin" ]; then
  run_local "er is geen docker.exe"
fi
if ! timeout 15 "$docker_bin" --context "$context" version --format '{{.Server.Version}}' > /dev/null 2>&1; then
  run_local "de thuisserver is niet bereikbaar"
fi

# De image: één keer bouwen, daarna hergebruiken. De tag volgt de inhoud van het Dockerfile.
tag="git-client-mx-queue:$(sha256sum "$dockerfile" | cut -c1-12)"
if ! remote image inspect "$tag" > /dev/null 2>&1; then
  say "de image $tag bouwen op de thuisserver (eenmalig)"
  if ! timeout 1200 "$docker_bin" --context "$context" build -t "$tag" - < "$dockerfile"; then
    run_local "de image bouwen op de thuisserver mislukte"
  fi
fi

# Een slot nemen (alleen bij meer dan één slot, en alleen met flock): het eerste dat vrij is. Het slotbestand blijft open tot dit script stopt, ook als het
# lokaal verdergaat (exec erft het), en een dood script laat het vanzelf los.
take_slot() {
  local i fd
  mkdir -p "$(dirname "$log")" 2> /dev/null || return 1
  for ((i = 0; i < slots; i++)); do
    exec {fd}> "$(dirname "$log")/$slot_prefix-$i.lock" || continue
    if flock -n "$fd"; then
      slot=$i
      return 0
    fi
    exec {fd}>&-
  done

  return 1
}

if [ "$role" = "agent" ] && ! command -v flock > /dev/null 2>&1; then
  # Zonder slot zou een tweede agentrun de container van de eerste opruimen (dezelfde naam): liever geen run dan een afgebroken run.
  run_local "flock ontbreekt, dus geen slots voor agents"
fi

if { [ "$slots" -gt 1 ] || [ "$role" = "agent" ]; } && command -v flock > /dev/null 2>&1; then
  slot_waited=0
  until take_slot; do
    if [ "$slot_waited" -ge "${QUEUE_SLOT_WAIT:-1800}" ]; then
      run_local "alle $slots slots op de thuisserver zijn bezet"
    fi
    [ "$slot_waited" -eq 0 ] && say "alle $slots slots zijn bezet; wachten tot er een vrij is"
    sleep "${QUEUE_SLOT_POLL:-5}"
    slot_waited=$((slot_waited + ${QUEUE_SLOT_POLL:-5}))
  done
elif [ "$slots" -gt 1 ]; then
  # Zonder flock is er geen slot te nemen: één run tegelijk, zoals zonder QUEUE_SLOTS.
  slots=1
fi

container_of() {
  if [ "$role" = "agent" ]; then
    printf '%s-agent-%s' "$name" "$1"
  elif [ "$1" -eq 0 ]; then
    printf '%s' "$name"
  else
    printf '%s-s%s' "$name" "$1"
  fi
}

# Draait er naast deze run een andere? Dan is de belasting van die van ons, en past het budget al: niet wachten tot hij weg is.
sibling_running() {
  local j
  for ((j = 0; j < slots; j++)); do
    [ "$j" -eq "$slot" ] && continue
    [ "$(remote inspect -f '{{.State.Running}}' "$(container_of "$j")" 2> /dev/null)" = "true" ] && return 0
  done

  return 1
}

# Het budget is van alle slots samen: elke run krijgt zijn deel. Eén slot houdt de waarden zoals ze zijn.
cpus="${QUEUE_CPUS:-8}"
memory="${QUEUE_MEMORY:-10g}"
if [ "$role" = "agent" ]; then
  # Eigen budget per slot, niet gedeeld.
  cpus="${QUEUE_AGENT_CPUS:-3}"
  memory="${QUEUE_AGENT_MEMORY:-6g}"
elif [ "$slots" -gt 1 ]; then
  cpus="$(awk -v c="$cpus" -v s="$slots" 'BEGIN {printf "%.2f", c / s}')"
  if ! memory="$(awk -v m="$memory" -v s="$slots" 'BEGIN {n = m + 0; u = tolower(substr(m, length(m))); if (u == "g") n *= 1024; else if (u != "m") exit 1; printf "%dm", n / s}')"; then
    run_local "QUEUE_MEMORY (${QUEUE_MEMORY:-10g}) is niet te delen over $slots slots: gebruik g of m"
  fi
fi

# Vitest-workers naar het geheugen van dit slot: 4 vanaf 6 GB, anders 2 zoals op de laptop. Gemeten op 19 dec. 2026 in een agent-slot (3 kernen, 6g): de hele
# suite groen, Vitest 54 s, piek 5,2 GB. Een slot van de merge-trein (QUEUE_SLOTS=2: 5g) houdt er dus 2. QUEUE_VITEST_WORKERS wint altijd.
memory_mb="$(awk -v m="$memory" 'BEGIN {n = m + 0; u = tolower(substr(m, length(m))); if (u == "g") n *= 1024; else if (u != "m") n = 0; printf "%d", n}')"
vitest_workers=2
[ "${memory_mb:-0}" -ge 6144 ] && vitest_workers=4
vitest_workers="${QUEUE_VITEST_WORKERS:-$vitest_workers}"
if [ "$role" = "agent" ]; then
  name="$(container_of "$slot")"
  work_volume="$work_volume-agent-$slot"
elif [ "$slot" -gt 0 ]; then
  name="$(container_of "$slot")"
  work_volume="$work_volume-s$slot"
fi

# Niet bovenop een CI-run of een andere zware klus: wachten tot de belasting laag is, hooguit QUEUE_LOAD_WAIT seconden.
load_of() {
  remote run --rm alpine:3.22 cat /proc/loadavg 2> /dev/null | cut -d' ' -f1
}

max_load="${QUEUE_MAX_LOAD:-6}"
waited=0
load="$(load_of)"
while [ -n "$load" ] && awk -v l="$load" -v m="$max_load" 'BEGIN {exit !(l >= m)}' && [ "$waited" -lt "${QUEUE_LOAD_WAIT:-300}" ] && ! sibling_running; do
  say "de thuisserver is druk (belasting $load, grens $max_load); wachten"
  sleep "${QUEUE_LOAD_POLL:-15}"
  waited=$((waited + ${QUEUE_LOAD_POLL:-15}))
  load="$(load_of)"
done

# Wat er in de container gebeurt: alles weg behalve de caches, de nieuwe bron uitpakken, de tests draaien, en altijd een eindregel met de exitcode. Zonder die
# regel weet het script dat de verbinding wegviel in plaats van dat de tests faalden.
inner='set -euo pipefail
exec 3<&0
read -r size <&3
find /work -mindepth 1 -maxdepth 1 ! -name frontend -exec rm -rf {} +
if [ -d /work/frontend ]; then
  find /work/frontend -mindepth 1 -maxdepth 1 ! -name node_modules ! -name .angular -exec rm -rf {} +
fi
head -c "$size" <&3 | tar -xzf - -C /work
cd /work
set +e
# De wacht: stdin dicht of te lang stil, dan alles stoppen behalve dit script (kill -1 spaart proces 1 en de wacht zelf).
( while read -r -t "${QUEUE_HEARTBEAT_GRACE:-60}" _; do :; done; kill -KILL -1 ) <&3 > /dev/null 2>&1 &
watch=$!
exec 3<&-
timeout "${QUEUE_TIMEOUT:-1500}" bash -c "${QUEUE_CMD:-bash scripts/queue-test.sh}" < /dev/null
code=$?
kill "$watch" 2> /dev/null
echo "QUEUE_REMOTE_EXIT=$code"
exit "$code"'

# Het commando in de container: de hele queue-run, of voor een agent het plan van scripts/agent-test.sh.
default_cmd="bash scripts/queue-test.sh"
[ "$role" = "agent" ] && default_cmd="bash scripts/agent-test-run.sh"

out="$(mktemp)"
bundle="$(mktemp)"
trap 'rm -f "$out" "$bundle"' EXIT

# De bron eerst in een bestand, want de container moet de lengte weten: na de tar komen er over dezelfde pijp tekens van leven.
tar -C "$root" --exclude=./.git --exclude=./frontend/node_modules --exclude=./frontend/.angular --exclude=./frontend/dist -czf "$bundle" .
[ $? -le 1 ] || run_local "de bron inpakken mislukte"
size="$(stat -c %s "$bundle")"
# Open houden en meteen weggooien: na een SIGKILL blijft er dan niets achter.
exec {source_fd}< "$bundle"
rm -f "$bundle"

# De lengte, de bron en daarna tekens van leven tot de container weg is (SIGPIPE) of dit script er niet meer is.
feed() {
  printf '%s\n' "$size"
  cat <&"$source_fd"
  while kill -0 "$$" 2> /dev/null; do
    echo . 2> /dev/null || break
    sleep "${QUEUE_HEARTBEAT:-1}"
  done
}

remote rm -f "$name" > /dev/null 2>&1

where="belasting ${load:-onbekend}, $cpus kernen, $memory geheugen, $vitest_workers Vitest-workers"
[ "$slots" -gt 1 ] && where="slot $((slot + 1)) van $slots, $where"
[ "$role" = "agent" ] && where="agent-$where"
say "tests op de thuisserver ($where)"
feed \
  | "$docker_bin" --context "$context" run --rm -i --name "$name" \
    --cpus "$cpus" --memory "$memory" --memory-swap "$memory" --oom-score-adj 500 --pids-limit 8192 \
    -v "$work_volume":/work -v git-client-mx-queue-cache:/cache \
    -e XDG_CACHE_HOME=/cache -e GOCACHE=/cache/go-build -e GOMODCACHE=/cache/go-mod -e npm_config_cache=/cache/npm \
    -e GIT_CONFIG_GLOBAL=/dev/null -e GIT_CONFIG_NOSYSTEM=1 -e QUEUE_WHERE=thuisserver -e QUEUE_CMD="${QUEUE_CMD:-$default_cmd}" -e AGENT_PLAN_B64="${AGENT_PLAN_B64:-}" -e QUEUE_TIMEOUT="${QUEUE_TIMEOUT:-1500}" -e QUEUE_HEARTBEAT_GRACE="${QUEUE_HEARTBEAT_GRACE:-60}" \
    -e VITEST_MAX_WORKERS="$vitest_workers" \
    "$tag" bash -c "$inner" 2>&1 | tee "$out"

code="$(sed -n 's/^QUEUE_REMOTE_EXIT=\([0-9][0-9]*\).*/\1/p' "$out" | tail -1)"
if [ -z "$code" ]; then
  run_local "de verbinding met de thuisserver viel weg voordat de tests klaar waren"
fi

# Eén regel in het log van de queue, in dezelfde vorm als scripts/queue-test.sh, zodat de telling uit de documentatie ook dit meetelt.
result="$(grep '^QUEUE_TEST_RESULT ' "$out" | tail -1)"
mode="$(printf '%s' "$result" | sed -n 's/.* mode=\([a-z]*\).*/\1/p')"
key="$(printf '%s' "$result" | sed -n 's/.* key=\([0-9a-f]*\).*/\1/p')"
mkdir -p "$(dirname "$log")" 2> /dev/null || true
printf '%s mode=%s key=%s seconds=%s exit=%s where=%s\n' "$(date -Iseconds)" "${mode:-unknown}" "$key" "$(($(date +%s) - started))" "$code" "thuisserver${role_suffix}" >> "$log" 2> /dev/null || true

exit "$code"
