#!/usr/bin/env bash
# De lokale testlock: hoogstens één zware testrun tegelijk op deze machine (Linux/WSL). Wordt gesourced door scripts/queue-test.sh, scripts/queue-remote.sh
# (alleen als hij lokaal verdergaat) en gebruikt door scripts/local-lock-hold.sh (voor scripts/test-linux.sh). Zie docs/PLAN-test-wachtrij.md, fase 1.
#
# Waarom: elke agent die tegelijk de Go-suite (tienduizenden git-processen) of de frontendsuite (Vitest-workers van tot ~1,9 GB) draait, deelt dezelfde 4 GB van
# WSL. Twee runs gaan nog net, drie zetten de laptop op tilt. Met de lock wacht een tweede run op de eerste in plaats van ernaast te draaien.
#
# Gebruik:   . scripts/local-lock.sh
#            take_local_lock "wat dit is" || exit 75
#
# Hoe: een flock op ${XDG_CACHE_HOME:-~/.cache}/git-client-mx/test-local.lock. De file descriptor blijft open tot het script (en zijn kindprocessen, ook na
# een exec) stopt; een dood script laat de lock dus vanzelf los, en er blijft nooit een verouderd slotbestand staan dat iemand moet opruimen.
#
# Instellingen:
#   QUEUE_LOCAL_LOCK=0         geen lock (een bewuste keuze)
#   QUEUE_LOCAL_LOCK_WAIT=1800 hoeveel seconden hooguit wachten; daarna geeft take_local_lock 1 terug en draait er niets
#   QUEUE_LOCAL_LOCK_POLL=5    elke hoeveel seconden de wachtmelding opnieuw wordt overwogen (niet de lock zelf: flock -w wacht op het moment dat hij vrijkomt)
#
# Er is geen lock als: QUEUE_LOCAL_LOCK=0; de run al op de thuisserver in een eigen container draait (QUEUE_WHERE=thuisserver: dat budget is al per slot
# begrensd, en het cachevolume wordt door alle slots gedeeld, dus een lock daar zou de slots achter elkaar zetten); er geen flock is (er komt dan een melding);
# of dit proces de lock al heeft (QUEUE_LOCAL_LOCK_HELD=1, zodat queue-remote.sh en het queue-test.sh waar het naar doorgaat elkaar niet blokkeren).

take_local_lock() {
  local label="${1:-testrun}"

  [ "${QUEUE_LOCAL_LOCK_HELD:-}" = "1" ] && return 0
  [ "${QUEUE_LOCAL_LOCK:-1}" = "0" ] && return 0
  [ "${QUEUE_WHERE:-}" = "thuisserver" ] && return 0

  if ! command -v flock > /dev/null 2>&1; then
    printf '\n==> let op: flock ontbreekt, dus geen lokale testlock; meer zware runs tegelijk kunnen de machine overbelasten\n'
    return 0
  fi

  local dir="${XDG_CACHE_HOME:-$HOME/.cache}/git-client-mx"
  mkdir -p "$dir" 2> /dev/null || return 0

  # Toevoegen en niet leegmaken (>>): wie wacht opent hetzelfde bestand, en dat mag de houder niet raken.
  local fd
  exec {fd}>> "$dir/test-local.lock" || return 0

  if ! flock -n "$fd"; then
    local holder limit waited=0 poll="${QUEUE_LOCAL_LOCK_POLL:-5}"
    limit="${QUEUE_LOCAL_LOCK_WAIT:-1800}"
    holder="$(cat "$dir/test-local.holder" 2> /dev/null || true)"
    printf '\n==> wachten op de lokale testlock: %s draait al een zware testrun (hooguit %s s wachten)\n' "${holder:-een ander proces}" "$limit"
    until flock -w "$poll" "$fd"; do
      waited=$((waited + poll))
      if [ "$waited" -ge "$limit" ]; then
        exec {fd}>&-
        return 1
      fi
    done
  fi

  # Wie de lock heeft, voor de melding van wie na ons komt. Alleen een hulpmiddel: lukt het schrijven niet, dan blijft de lock gewoon van ons.
  printf '%s (pid %s, sinds %s)\n' "$label" "$$" "$(date +%H:%M:%S)" > "$dir/test-local.holder" 2> /dev/null || true
  export QUEUE_LOCAL_LOCK_HELD=1

  return 0
}

# De melding als de lock niet binnen de wachttijd vrijkwam. Eén plek, zodat de scripts hetzelfde zeggen en de queue het als rood telt (exitcode 75, zoals
# QUEUE_LOCAL_FALLBACK=0 in queue-remote.sh).
local_lock_refused() {
  printf '\n==> GEEN TESTS GEDRAAID: de lokale testlock bleef %s s bezet\n' "${QUEUE_LOCAL_LOCK_WAIT:-1800}"
  printf 'Een andere zware testrun op deze machine duurde te lang. Dit ligt niet aan de branch: probeer het opnieuw als die klaar is.\n'
}
