// PreToolUse-hook (Bash en PowerShell): weigert een brede, kale testrun en wijst naar scripts/agent-test.sh.
//
// Waarom: meerdere agents die tegelijk de hele suite draaien overbelasten de laptop (zie docs/PLAN-test-wachtrij.md).
// agent-test.sh draait op de thuisserver en neemt lokaal een lock. Een kale `go test ./...`, `ng test` of `task test`
// omzeilt dat.
//
// Wat geweigerd wordt (alleen waar het een opdracht is, dus niet in een commitbericht, een heredoc of een argument):
//   - go test met een patroon met "..." (bijvoorbeeld ./... of ./internal/...)
//   - ng test, npm test, npm run test, npx vitest, vitest
//   - task test, task test:linux, ...
// Ook achter een voorvoegsel (`timeout 120`, `env X=1`, `wsl -d … --`, `bash -c "…"`), in een subshell (`(cd frontend && npm test)`),
// met `.exe` erachter, en naast een andere opdracht (`go test ./... && git commit -m x`).
// Wat altijd mag: go test op één pakket, alles via de scripts in scripts/, en een opdracht met AGENT_TEST_BYPASS=1
// ervoor (voor de ontwikkelaar of een agent met een goede reden).
//
// Hoe: de opdracht wordt in woorden geknipt zoals een shell dat doet. Wat tussen aanhalingstekens staat is één woord en dus
// nooit een opdracht; de inhoud van een heredoc valt weg. Elk stuk tussen `&&`, `;`, `|`, haakjes en regeleinden is een opdracht.
//
// Invoer: de hook-JSON op stdin. Uitvoer: bij weigeren een JSON met permissionDecision "deny"; anders niets.

/** Voorvoegsels die een andere opdracht starten, met hun opties die een waarde meenemen. */
const WRAPPERS = new Map([
  ["time", []],
  ["nice", ["-n"]],
  ["exec", ["-a"]],
  ["sudo", ["-u", "-g"]],
  ["command", []],
  ["nohup", []],
  ["env", ["-u", "-C"]],
  ["timeout", ["-s", "-k"]],
]);

const SHELLS = new Set(["bash", "sh", "zsh", "dash"]);
const WSL_VALUE_OPTIONS = new Set(["-d", "--distribution", "-u", "--user", "--cd"]);
const NPM_VALUE_OPTIONS = new Set(["--prefix", "-C", "--dir", "-w", "--workspace"]);

/** De inhoud van heredocs en van here-strings van PowerShell: tekst, geen opdrachten. Wat na de heredoc-markering op de regel staat blijft. */
function withoutHeredocs(command) {
  return command
    .replace(/<<-?\s*(["']?)([A-Za-z_]\w*)\1([^\n]*)\n[\s\S]*?\n[ \t]*\2\b/g, "$3\n")
    .replace(/@(["'])\r?\n[\s\S]*?\r?\n\1@/g, "''");
}

/** Knipt een opdrachtregel in opdrachten, elk een lijst woorden. Aanhalingstekens houden een woord bij elkaar. */
export function segments(command) {
  const s = withoutHeredocs(command);
  const out = [];
  let words = [];
  let word = null;

  const push = () => {
    if (word !== null) {
      words.push(word);
      word = null;
    }
  };
  const end = () => {
    push();
    if (words.length > 0) {
      out.push(words);
    }
    words = [];
  };

  for (let i = 0; i < s.length; i++) {
    const c = s[i];

    if (c === "'") {
      const close = s.indexOf("'", i + 1);
      const stop = close < 0 ? s.length : close;
      word = (word ?? "") + s.slice(i + 1, stop);
      i = stop;
    } else if (c === '"') {
      word ??= "";
      for (i++; i < s.length && s[i] !== '"'; i++) {
        if (s[i] === "\\" && i + 1 < s.length && '"\\$`'.includes(s[i + 1])) {
          i++;
        }
        word += s[i];
      }
    } else if (c === "\\" && s[i + 1] === "\n") {
      i++; // een regel die doorloopt
    } else if (c === "\\" && i + 1 < s.length && /["'\\\s]/.test(s[i + 1])) {
      word = (word ?? "") + s[i + 1];
      i++;
    } else if ("\n;|&(){}`".includes(c)) {
      end();
    } else if (/\s/.test(c)) {
      push();
    } else {
      word = (word ?? "") + c;
    }
  }
  end();

  return out;
}

/** De naam van een programma zonder map en zonder `.exe`, `.cmd` of `.bat`. */
function programName(word) {
  return word
    .split(/[\\/]/)
    .pop()
    .toLowerCase()
    .replace(/\.(?:exe|cmd|bat)$/, "");
}

/** Slaat opties over (met de waarde van de opties uit `withValue`) en geeft de rest. */
function afterOptions(args, withValue = new Set()) {
  let i = 0;
  while (i < args.length && args[i].startsWith("-")) {
    i += withValue.has(args[i]) ? 2 : 1;
  }

  return args.slice(i);
}

/** Haalt env-toewijzingen en voorvoegsels als `time`, `env` en `timeout 120` van het begin van een opdracht. */
function withoutPrefixes(words) {
  let rest = words;
  for (;;) {
    if (rest.length === 0) {
      return rest;
    }
    if (/^[A-Za-z_][A-Za-z0-9_]*=/.test(rest[0])) {
      rest = rest.slice(1);
      continue;
    }

    const name = programName(rest[0]);
    const valueOptions = WRAPPERS.get(name);
    if (valueOptions === undefined) {
      return rest;
    }

    rest = afterOptions(rest.slice(1), new Set(valueOptions));
    if (name === "timeout") {
      rest = rest.slice(1); // de duur
    }
  }
}

/** De opdracht die `wsl [opties] [--] <opdracht>` in WSL start. */
function wslCommand(args) {
  let i = 0;
  while (i < args.length && args[i].startsWith("-")) {
    if (args[i] === "--" || args[i] === "-e" || args[i] === "--exec") {
      return args.slice(i + 1);
    }
    i += WSL_VALUE_OPTIONS.has(args[i]) ? 2 : 1;
  }

  return args.slice(i);
}

/** Geeft een reden terug als deze tekst (een opdrachtregel) een brede kale testrun bevat, anders null. */
function scriptReason(script) {
  for (const words of segments(script)) {
    const reason = wordsReason(words);
    if (reason) {
      return reason;
    }
  }

  return null;
}

/** Geeft een reden terug als deze opdracht (in woorden) een brede kale testrun is, anders null. */
function wordsReason(words) {
  const command = withoutPrefixes(words);
  if (command.length === 0) {
    return null;
  }

  const name = programName(command[0]);
  const args = command.slice(1);

  // Een opdracht in een opdracht: kijk naar wat er binnenin draait.
  if (name === "wsl") {
    return wordsReason(wslCommand(args));
  }
  if (SHELLS.has(name)) {
    const at = args.findIndex((arg) => /^-[a-z]*c$/.test(arg));

    return at >= 0 && args[at + 1] !== undefined ? scriptReason(args[at + 1]) : null;
  }
  if (name === "cmd") {
    const at = args.findIndex((arg) => /^\/c$/i.test(arg));

    return at >= 0 ? scriptReason(args.slice(at + 1).join(" ")) : null;
  }
  if (name === "powershell" || name === "pwsh") {
    const at = args.findIndex((arg) => /^-c(?:ommand)?$/i.test(arg));

    return at >= 0 ? scriptReason(args.slice(at + 1).join(" ")) : null;
  }

  if (name === "go") {
    const rest = afterOptions(args, new Set(["-C"]));

    return rest[0] === "test" && rest.some((arg) => arg.includes("...")) ? "go test op een breed patroon (met ...)" : null;
  }

  const frontend = "een kale frontendtestrun";
  const isTest = (arg) => arg !== undefined && /^test(?::|$)/.test(arg);

  if (name === "vitest") {
    return frontend;
  }
  if (name === "ng") {
    return isTest(args[0]) ? frontend : null;
  }
  if (name === "npm" || name === "pnpm" || name === "yarn") {
    const rest = afterOptions(args, NPM_VALUE_OPTIONS);
    const script = rest[0] === "run" || rest[0] === "run-script" ? rest[1] : rest[0];

    return isTest(script) || (name === "npm" && (script === "t" || script === "tst")) ? frontend : null;
  }
  if (name === "npx") {
    const rest = afterOptions(args);
    const tool = rest[0] === undefined ? "" : programName(rest[0]);

    return tool === "vitest" || (tool === "ng" && isTest(rest[1])) ? frontend : null;
  }

  const task = name === "wails3" && args[0] === "task" ? args.slice(1) : name === "task" ? args : null;
  if (task !== null) {
    return isTest(afterOptions(task)[0]) ? "de volledige suite via task" : null;
  }

  return null;
}

/** Geeft een reden terug als dit stuk van een opdrachtregel een brede kale testrun is, anders null. */
export function broadTestReason(segment) {
  return scriptReason(segment);
}

function hasBypass(command) {
  return /(?:^|[\s;&|])AGENT_TEST_BYPASS=1(?:\s|$)/.test(command);
}

/** Geeft een reden terug als de hele opdracht geweigerd moet worden, anders null. */
export function denyReason(command) {
  if (typeof command !== "string" || hasBypass(command)) {
    return null;
  }

  return scriptReason(command);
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
