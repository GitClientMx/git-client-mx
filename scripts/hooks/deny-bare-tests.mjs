// PreToolUse-hook (Bash en PowerShell): weigert een brede, kale testrun en wijst naar scripts/agent-test.sh.
//
// Waarom: meerdere agents die tegelijk de hele suite draaien overbelasten de laptop (zie docs/PLAN-test-wachtrij.md).
// agent-test.sh draait op de thuisserver en neemt lokaal een lock. Een kale `go test ./...`, `ng test` of `task test`
// omzeilt dat.
//
// Wat geweigerd wordt (alleen aan het begin van een opdracht, dus niet in een commitbericht of een argument):
//   - go test met een patroon met "..." (bijvoorbeeld ./... of ./internal/...)
//   - ng test, npm test, npm run test, npx vitest, vitest
//   - task test, task test:linux, ...
// Wat altijd mag: go test op één pakket, alles via de scripts in scripts/, en een opdracht met AGENT_TEST_BYPASS=1
// ervoor (voor de ontwikkelaar of een agent met een goede reden).
//
// Invoer: de hook-JSON op stdin. Uitvoer: bij weigeren een JSON met permissionDecision "deny"; anders niets.

const SEGMENT_SPLIT = /&&|\|\||[;|\n]/;
const ENV_PREFIX = /^(?:[A-Za-z_][A-Za-z0-9_]*=\S*\s+)+/;

/** Haalt de opdracht aan het begin van een segment los van env-toewijzingen en `wsl`/`time`/`nice`-voorvoegsels. */
function normalize(segment) {
  let s = segment.trim();
  for (;;) {
    const before = s;
    s = s.replace(ENV_PREFIX, "").replace(/^(?:time|nice|exec|sudo|command)\s+/, "").trim();
    if (s === before) {
      return s;
    }
  }
}

function hasBypass(command) {
  return /(?:^|[\s;&|])AGENT_TEST_BYPASS=1(?:\s|$)/.test(command);
}

/** Geeft een reden terug als dit segment een brede kale testrun is, anders null. */
export function broadTestReason(segment) {
  const s = normalize(segment);
  // `wsl ... -- bash -lc '<opdracht>'` en `bash -c "<opdracht>"`: kijk naar de opdracht binnenin.
  const wrapped = /^(?:wsl(?:\.exe)?|bash|sh)\b.*?\s-l?c\s+(.*)$/s.exec(s);
  if (wrapped) {
    const inner = wrapped[1].replace(/^["']/, "");
    for (const part of inner.split(SEGMENT_SPLIT)) {
      const reason = broadTestReason(part);
      if (reason) {
        return reason;
      }
    }
    return null;
  }
  if (/^go\s+test\b/.test(s)) {
    return /\.\.\./.test(s) ? "go test op een breed patroon (met ...)" : null;
  }
  if (/^(?:ng\s+test|npm\s+(?:run\s+)?test|npx\s+(?:--no-install\s+)?(?:vitest|ng\s+test)|vitest|pnpm\s+(?:run\s+)?test|yarn\s+test)\b/.test(s)) {
    return "een kale frontendtestrun";
  }
  if (/^(?:task|wails3\s+task)\s+test(?::\S*)?(?:\s|$)/.test(s)) {
    return "de volledige suite via task";
  }
  return null;
}

/** Geeft een reden terug als de hele opdracht geweigerd moet worden, anders null. */
export function denyReason(command) {
  if (typeof command !== "string" || hasBypass(command)) {
    return null;
  }
  // Een commitbericht of heredoc kan regels bevatten die op een opdracht lijken; die zijn geen opdracht.
  if (/\bgit\s+(?:-\S+\s+)*commit\b/.test(command)) {
    return null;
  }
  for (const segment of command.split(SEGMENT_SPLIT)) {
    const reason = broadTestReason(segment);
    if (reason) {
      return reason;
    }
  }
  return null;
}

function message(reason) {
  return [
    `Geweigerd: ${reason}. Meerdere agents die tegelijk de hele suite draaien overbelasten de laptop.`,
    "Gebruik in plaats daarvan: bash scripts/agent-test.sh (de tests die je wijziging raken, op de thuisserver met lokale terugval),",
    "en bash scripts/agent-test.sh --all voordat je klaarmeldt. Eén Go-pakket testen (go test ./internal/x/) mag wel.",
    "Heb je een goede reden voor een kale run, zet dan AGENT_TEST_BYPASS=1 voor de opdracht.",
  ].join(" ");
}

async function main() {
  let raw = "";
  for await (const chunk of process.stdin) {
    raw += chunk;
  }
  let input;
  try {
    input = JSON.parse(raw);
  } catch {
    return; // geen geldige hook-invoer: nooit blokkeren
  }
  const reason = denyReason(input?.tool_input?.command);
  if (!reason) {
    return;
  }
  process.stdout.write(
    JSON.stringify({
      hookSpecificOutput: {
        hookEventName: "PreToolUse",
        permissionDecision: "deny",
        permissionDecisionReason: message(reason),
      },
    }),
  );
}

if (import.meta.url === `file://${process.argv[1]}` || process.argv[1]?.endsWith("deny-bare-tests.mjs")) {
  await main();
}
