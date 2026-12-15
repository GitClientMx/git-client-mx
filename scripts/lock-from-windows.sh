#!/usr/bin/env bash
# De lokale testlock (scripts/local-lock.sh) nemen vanuit Git Bash op Windows, waar geen flock is. Wordt gesourced door scripts/test-linux.sh en scripts/agent-test.sh.
#
#   . scripts/lock-from-windows.sh
#   acquire_wsl_lock "<wat dit is>" light|heavy "$distro" "$wsl_root" || exit 75
#
# Dit start scripts/local-lock-hold.sh in WSL als hulpproces dat de lock neemt en vasthoudt tot zijn stdin dichtgaat: sluit dit script (ook als het wordt afgebroken),
# dan laat WSL de lock los. De uitvoer van het wachten komt hier door. Geeft 1 terug als de lock niet binnen de wachttijd vrijkwam, 0 in elk ander geval (ook als er
# geen lock is: QUEUE_LOCAL_LOCK=0, of WSL niet te starten; dan draait de run gewoon, zoals zonder lock).

acquire_wsl_lock() {
  local label="$1" kind="$2" distro="$3" wsl_root="$4" line

  [ "${QUEUE_LOCAL_LOCK:-1}" = "0" ] && return 0

  coproc lockholder { wsl.exe -d "$distro" -- bash "$wsl_root/scripts/local-lock-hold.sh" "$label" "$kind"; }
  while IFS= read -r line <&"${lockholder[0]}"; do
    line="${line%$'\r'}"
    case "$line" in
      LOCKED) return 0 ;;
      DENIED) return 1 ;;
      *) printf '%s\n' "$line" ;;
    esac
  done

  return 0
}
