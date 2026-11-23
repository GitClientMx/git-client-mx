#!/usr/bin/env bash
# Schrijft de release-notes voor een tag of branch: wat er veranderd is sinds de vorige tag, per merge (zie
# internal/releasenotes). Lokaal te proberen: go run ./cmd/release-notes -previous v0.10.0 -ref main
#
#   build/release/notes.sh <tag> <uitvoerbestand>
#
# De vragen van agents staan er alleen in als de notes (refs/notes/agents) op origin staan: dat gebeurt alleen
# als de maker bij Release… koos om ze te delen. Een fout in de notes mag de release niet tegenhouden: dan staat
# er een verwijzing.
set -uo pipefail

ref="$1"
out="$2"

previous="$(git describe --tags --abbrev=0 "${ref}^" 2>/dev/null || true)"
flags=""

if git fetch --quiet origin refs/notes/agents:refs/notes/agents 2>/dev/null; then
  flags="-agent-notes"
fi

if ! CGO_ENABLED=0 go run ./cmd/release-notes $flags -previous "$previous" -ref "$ref" > "$out"; then
  echo "De release-notes konden niet gemaakt worden; de release gaat toch door." >&2
  echo "Zie de commits sinds ${previous:-het begin}." > "$out"
fi

cat "$out"
