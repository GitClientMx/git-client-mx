#!/usr/bin/env bash
# De lokale testlock: begrenst hoeveel zware testruns tegelijk op deze machine draaien (Linux/WSL). Wordt gesourced door scripts/queue-test.sh, scripts/queue-remote.sh
# (alleen als hij lokaal verdergaat) en gebruikt door scripts/local-lock-hold.sh (voor scripts/test-linux.sh). Zie docs/PLAN-test-wachtrij.md, fase 1.
#
# Waarom: elke agent die tegelijk de Go-suite (tienduizenden git-processen) of de frontendsuite (Vitest-workers van tot ~1,9 GB) draait, deelt dezelfde 4 GB van
# WSL en dezelfde processors. Een tweede Go-suite past naast een eerste (gemeten 15 dec. 2026: ~0,85 GB per run, samen sneller dan achter elkaar), de
# frontendsuite niet, en een derde run zet de laptop op tilt. Daarom twee soorten runs:
#   light  een Go-run (scripts/test-linux.sh): neemt één plek van QUEUE_LOCAL_LOCK_SLOTS (standaard 2), dus twee tegelijk
#   heavy  de queue-run (queue-test.sh: Go, frontend en lint): neemt alle plekken, dus alleen, en niet naast een light-run
#
# Gebruik:   . scripts/local-lock.sh
#            take_local_lock "wat dit is" light|heavy || { local_lock_refused; exit 75; }
#
# Hoe: een flock per plek op ${XDG_CACHE_HOME:-~/.cache}/git-client-mx/test-local-<n>.lock. De file descriptors blijven open tot het script (en zijn
# kindprocessen, ook na een exec) stopt; een dood script laat de lock dus vanzelf los, en er blijft nooit een verouderd slotbestand staan. Een heavy-run neemt de
# plekken altijd in dezelfde volgorde (0, 1, ...), dus twee heavy-runs blokkeren elkaar niet wederzijds; light-runs zoeken van achter naar voren, zodat plek 0
# vrij blijft voor een heavy-run die wacht.
#
# Instellingen:
#   QUEUE_LOCAL_LOCK=0           geen lock (een bewuste keuze)
#   QUEUE_LOCAL_LOCK_SLOTS=2     hoeveel light-runs tegelijk (1 tot 4); met 1 is alles uitsluitend, zoals de eerste versie
#   QUEUE_LOCAL_LOCK_WAIT=1800   hoeveel seconden hooguit wachten; daarna geeft take_local_lock 1 terug en draait er niets
#   QUEUE_LOCAL_LOCK_POLL=2      elke hoeveel seconden een light-run opnieuw kijkt of er een plek vrij is
#
# Er is geen lock als: QUEUE_LOCAL_LOCK=0; de run al op de thuisserver in een eigen container draait (QUEUE_WHERE=thuisserver: dat budget is al per slot
# begrensd, en het cachevolume wordt door alle slots gedeeld, dus een lock daar zou de slots achter elkaar zetten); er geen flock is (er komt dan een melding);
# of dit proces de lock al heeft (QUEUE_LOCAL_LOCK_HELD, zodat queue-remote.sh en het queue-test.sh waar het naar doorgaat elkaar niet blokkeren).

take_local_lock() {
  local label="${1:-testrun}" kind="${2:-light}"

  [ -n "${QUEUE_LOCAL_LOCK_HELD:-}" ] && return 0
  [ "${QUEUE_LOCAL_LOCK:-1}" = "0" ] && return 0
  [ "${QUEUE_WHERE:-}" = "thuisserver" ] && return 0

  if ! command -v flock > /dev/null 2>&1; then
    printf '\n==> let op: flock ontbreekt, dus geen lokale testlock; meer zware runs tegelijk kunnen de machine overbelasten\n'
    return 0
  fi

  local dir="${XDG_CACHE_HOME:-$HOME/.cache}/git-client-mx"
  mkdir -p "$dir" 2> /dev/null || return 0

  local slots="${QUEUE_LOCAL_LOCK_SLOTS:-2}"
  case "$slots" in 1 | 2 | 3 | 4) ;; *) slots=2 ;; esac
  local limit="${QUEUE_LOCAL_LOCK_WAIT:-1800}" poll="${QUEUE_LOCAL_LOCK_POLL:-2}" waited=0 said=0
  local i fd
  local -a fds=() taken=()

  # Eén plek openen. Toevoegen en niet leegmaken (>>): wie wacht opent hetzelfde bestand, en dat mag de houder niet raken.
  open_slot() {
    exec {fd}>> "$dir/test-local-$1.lock"
  }
  say_waiting() {
    [ "$said" -eq 1 ] && return
    said=1
    local holder
    holder="$(cat "$dir"/test-local-*.holder 2> /dev/null | sort -u | paste -sd ';' - || true)"
    printf '\n==> wachten op de lokale testlock (%s): %s draait al een zware testrun (hooguit %s s wachten)\n' "$kind" "${holder:-een ander proces}" "$limit"
  }
  give_up() {
    local f
    for f in "${fds[@]}"; do exec {f}>&-; done
    unset -f open_slot say_waiting give_up
    return 1
  }

  if [ "$kind" = "heavy" ]; then
    for ((i = 0; i < slots; i++)); do
      open_slot "$i" || continue
      fds+=("$fd")
      taken+=("$i")
      if ! flock -n "$fd"; then
        say_waiting
        until flock -w "$poll" "$fd"; do
          waited=$((waited + poll))
          [ "$waited" -ge "$limit" ] && { give_up; return 1; }
        done
      fi
    done
  else
    while :; do
      for ((i = slots - 1; i >= 0; i--)); do
        open_slot "$i" || continue
        if flock -n "$fd"; then
          fds+=("$fd")
          taken+=("$i")
          break 2
        fi
        exec {fd}>&-
      done

      say_waiting
      [ "$waited" -ge "$limit" ] && { give_up; return 1; }
      sleep "$poll"
      waited=$((waited + poll))
    done
  fi

  # Wie de plekken heeft, voor de melding van wie na ons komt. Alleen een hulpmiddel: lukt het schrijven niet, dan blijft de lock gewoon van ons.
  for i in "${taken[@]}"; do
    printf '%s %s (pid %s, sinds %s)\n' "$label" "$kind" "$$" "$(date +%H:%M:%S)" > "$dir/test-local-$i.holder" 2> /dev/null || true
  done
  unset -f open_slot say_waiting give_up
  export QUEUE_LOCAL_LOCK_HELD="$kind"

  return 0
}

# De melding als de lock niet binnen de wachttijd vrijkwam. Eén plek, zodat de scripts hetzelfde zeggen en de queue het als rood telt (exitcode 75, zoals
# QUEUE_LOCAL_FALLBACK=0 in queue-remote.sh).
local_lock_refused() {
  printf '\n==> GEEN TESTS GEDRAAID: de lokale testlock bleef %s s bezet\n' "${QUEUE_LOCAL_LOCK_WAIT:-1800}"
  printf 'Een andere zware testrun op deze machine duurde te lang. Dit ligt niet aan de branch: probeer het opnieuw als die klaar is.\n'
}
