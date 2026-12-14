import { QueueItem, QueueState, QueueTest, ReviewState } from '../../core/wails/backend';
import { listText, plural } from '../../shared/format';
import { behindText, durationText, findingsText, smellHeading, smellsText, wslLabel } from './merge-queue-text';

/**
 * Een kaart in de merge-wachtrij (canvas D23): eerst het oordeel in één kop en één zin, dan één regel per controle in
 * een vaste volgorde: de proef-merge, de tests, de tekenen dat de lat lager ligt, en de review van Claude.
 */

/** De kleur van het oordeel: klaar, mislukt, bezig of wachtend. */
export type VerdictTone = 'ok' | 'bad' | 'run' | 'idle';

export interface Verdict {
  tone: VerdictTone;
  title: string;
  /** Hoeveel controles iets zeggen om naar te kijken, zonder dat het de merge tegenhoudt. */
  look: number;
  sentence: string;
}

/** Het teken voor een controle: goed, kijk ernaar, mislukt, niet gedaan, of de review van Claude. */
export type CheckMark = 'ok' | 'warn' | 'bad' | 'idle' | 'claude';

export interface QueueCheck {
  id: 'merge' | 'tests' | 'smells' | 'review';
  mark: CheckMark;
  name: string;
  outcome: string;
  /** Grijs achter de uitkomst: de stappen van de tests en waar ze draaiden. */
  aside: string;
}

/** Het oordeel over een branch in de wachtrij. */
export function verdictOf(item: QueueItem, base: string, items: readonly QueueItem[]): Verdict {

  switch (item.state) {
    case QueueState.QueueWaiting: {
      const testing = items.find((other) => other.state === QueueState.QueueTesting);

      if (item.waitsUntil) {
        return { tone: 'idle', title: 'Waiting', look: 0, sentence: `Waits until ${item.waitsUntil}, the night window` };
      }

      return { tone: 'idle', title: 'Waiting', look: 0, sentence: testing === undefined ? 'Waits for its turn' : `Starts when ${testing.name} is done` };
    }
    case QueueState.QueueTesting:
      return { tone: 'run', title: 'Testing…', look: 0, sentence: "The trial merge is made; the tests and Claude's review run now" };
    case QueueState.QueueConflict:
      return conflictVerdict(item, base);
    case QueueState.QueueFailed:
      return { tone: 'bad', title: failedTitle(item), look: 0, sentence: failedSentence(item) };
    case QueueState.QueueReady:
      return readyVerdict(item, base);
    default:
      return { tone: 'idle', title: 'Unknown', look: 0, sentence: '' };
  }
}

/** Achter een voorganger (de merge-trein) botst de proef op die voorganger, en dan mag de kaart niet de basis noemen. */
function conflictVerdict(item: QueueItem, base: string): Verdict {

  const files = `In ${conflictText(item.conflicts)}`;

  if (item.behind.length > 0) {
    return { tone: 'bad', title: `Conflicts on top of ${item.behind.join(' and ')}`, look: 0, sentence: `${files}. ${behindText(item)}` };
  }

  return { tone: 'bad', title: `Conflicts with ${base}`, look: 0, sentence: `${files}: ${base} changed them too since the agent started.` };
}

function readyVerdict(item: QueueItem, base: string): Verdict {

  const look = lookCount(item);
  const parts = [`Merges cleanly into ${base}`];

  if (item.test !== null) {
    parts.push('tests pass');
  }

  if (item.review !== null) {
    const findings = serious(item);

    parts.push(findings === 0 ? 'Claude found nothing' : `Claude found ${findingsText(item.review)}`);
  } else if (item.reviewState === ReviewState.ReviewRunning) {
    parts.push("Claude's review is still running");
  }

  const smells = item.smells.length > 0 ? ` Look at the ${smellsText(item.smells)}.` : '';
  const retest = item.skippedRetestAfter === '' ? '' : ` ${retestText(item.skippedRetestAfter)}`;
  const behind = item.behind.length === 0 ? '' : ` ${behindText(item)}`;

  return {
    tone: 'ok',
    title: item.behind.length > 0 ? `Ready after ${item.behind[0]}` : item.skippedRetestAfter === '' ? 'Ready to merge' : 'Ready, not retested',
    look,
    sentence: `${joinAnd(parts)}.${smells}${retest}${behind}`,
  };
}

/** Wat er niet opnieuw getest is, en wat dat risico is: de keuze van de gebruiker, dus eerlijk gezegd. */
export function retestText(landed: string): string {

  return `Not tested again after ${landed} landed: it merges cleanly on the new base and they share no files. `
    + 'A clash between the two is still possible, for example when one renames something the other calls.';
}

function failedTitle(item: QueueItem): string {

  const test = item.test;

  if (test === null) {
    return 'Could not test';
  }

  if (test.timedOut) {
    return 'Tests took too long';
  }

  return test.exitCode < 0 ? 'Tests could not run' : 'Tests failed';
}

function failedSentence(item: QueueItem): string {

  const sentence = failedBase(item);

  return item.behind.length > 0 ? `${sentence} ${behindText(item)}` : sentence;
}

function failedBase(item: QueueItem): string {

  const test = item.test;

  if (test === null) {
    return item.error || 'The trial merge could not be made.';
  }

  if (test.timedOut) {
    return `They were stopped after ${durationText(test.durationMs)}. The merge itself is clean.`;
  }

  if (test.exitCode < 0) {
    return 'The test command did not start. The merge itself is clean.';
  }

  // Achter een voorganger is niet zeker dat de agent er iets aan kan doen.
  const whose = item.behind.length > 0 ? '' : '; the agent can fix this';

  return `They failed after ${durationText(test.durationMs)} (exit code ${test.exitCode}). The merge itself is clean${whose}.`;
}

/** De controles van een branch die getest is (klaar of mislukt), in vaste volgorde. Daarvoor en bij een conflict: geen. */
export function checksOf(item: QueueItem, base: string): QueueCheck[] {

  if (item.state !== QueueState.QueueReady && item.state !== QueueState.QueueFailed) {
    return [];
  }

  const merged = item.merge !== '';
  const checks: QueueCheck[] = [
    merged
      ? { id: 'merge', mark: 'ok', name: 'Trial merge', outcome: `Merges cleanly into ${base}`, aside: '' }
      : { id: 'merge', mark: 'bad', name: 'Trial merge', outcome: item.error || 'Could not be made', aside: '' },
    testCheck(item.test, merged, item.quickTest),
    item.smells.length > 0
      ? { id: 'smells', mark: 'warn', name: smellHeading(item.smells), outcome: smellsOutcome(item), aside: '' }
      : { id: 'smells', mark: 'idle', name: 'Lowered the bar?', outcome: 'Nothing found', aside: '' },
  ];

  const review = item.review;

  if (review !== null) {
    const aside = [findingsText(review) || 'no findings', item.reviewMs > 0 ? durationText(item.reviewMs) : ''].filter((part) => part !== '').join(' · ');

    checks.push({ id: 'review', mark: serious(item) > 0 ? 'warn' : 'claude', name: "Claude's review", outcome: review.summary, aside });
  } else if (item.reviewState === ReviewState.ReviewRunning) {
    checks.push({ id: 'review', mark: 'claude', name: "Claude's review", outcome: 'Still running; the tests are done, so you can merge without waiting', aside: '' });
  } else if (item.reviewState === ReviewState.ReviewFailed) {
    checks.push({ id: 'review', mark: 'idle', name: "Claude's review", outcome: 'Could not run, for example without an API key', aside: '' });
  } else {
    checks.push({ id: 'review', mark: 'idle', name: "Claude's review", outcome: 'Not run', aside: '' });
  }

  return checks;
}

function testCheck(test: QueueTest | null, merged: boolean, quickTest: QueueTest | null = null): QueueCheck {

  if (test === null) {
    return { id: 'tests', mark: 'idle', name: 'Tests', outcome: merged ? 'No test command; only the trial merge is checked' : 'Not run', aside: '' };
  }

  // De snelle ronde die slaagde, staat naast de volledige; faalde hij, dan is hij zelf de uitslag en liep de volledige niet.
  const quick = quickTest !== null && quickTest.passed && !test.quick ? `quick round ${durationText(quickTest.durationMs)}` : '';
  const aside = [testSteps(test.command).join(', '), wslLabel(test), quick].filter((part) => part !== '').join(' · ');

  if (test.quick && !test.passed) {
    const failed = test.exitCode < 0 ? 'Could not run' : `Failed after ${durationText(test.durationMs)} (exit code ${test.exitCode})`;
    const reason = test.timedOut ? `Stopped after ${durationText(test.durationMs)}` : failed;

    return { id: 'tests', mark: 'bad', name: 'Quick round', outcome: `${reason}; the full tests did not run`, aside };
  }

  if (test.passed) {
    return { id: 'tests', mark: 'ok', name: 'Tests', outcome: `Passed in ${durationText(test.durationMs)}`, aside };
  }

  if (test.timedOut) {
    return { id: 'tests', mark: 'bad', name: 'Tests', outcome: `Stopped after ${durationText(test.durationMs)}`, aside };
  }

  return {
    id: 'tests',
    mark: 'bad',
    name: 'Tests',
    outcome: test.exitCode < 0 ? 'Could not run' : `Failed after ${durationText(test.durationMs)} (exit code ${test.exitCode})`,
    aside,
  };
}

/** "2 skipped tests in internal/a_test.go" als ze in één bestand staan, anders alleen de soorten. */
function smellsOutcome(item: QueueItem): string {

  const files = new Set(item.smells.map((smell) => smell.file));

  return files.size === 1 ? `${smellsText(item.smells)} in ${item.smells[0].file}` : smellsText(item.smells);
}

/** Hoeveel controles iets zeggen om naar te kijken: tekenen van een lagere lat, en wat Claude zwaar vond. */
export function lookCount(item: QueueItem): number {

  return (item.smells.length > 0 ? 1 : 0) + (serious(item) > 0 ? 1 : 0);
}

/** Wat Claude vond dat meer is dan een opmerking. */
function serious(item: QueueItem): number {

  return (item.review?.findings ?? []).filter((finding) => finding.severity !== 'info').length;
}

/** "1 thing to look at", "2 things to look at". */
export function lookText(count: number): string {

  return `${plural(count, 'thing')} to look at`;
}

/** Programma's die alleen voorbereiden: geen stap om te noemen. */
const SETUP = new Set(['cd', 'export', 'set', 'echo', 'true']);

/** Programma's waarvan het tweede woord zegt wat de stap is: "go test", "make check". */
const SUBCOMMANDS = new Set(['go', 'cargo', 'dotnet', 'php', 'composer', 'task', 'make']);

/**
 * De stappen van een testcommando, kort: "go test, lint, ng test, ng build, golangci-lint" uit een regel met `&&`.
 * Omgevingsvariabelen vooraan, `cd` en installeren (`npm ci`) vallen weg; `npm run x` heet x, `npx ng y` heet ng y.
 */
export function testSteps(command: string): string[] {

  const steps: string[] = [];

  for (const part of command.split(/&&|\|\||;|\n/)) {
    const words = part.trim().split(/\s+/).filter((word) => word !== '' && !/^[A-Za-z_][A-Za-z0-9_]*=/.test(word));
    const step = stepName(words);

    if (step !== '' && !steps.includes(step)) {
      steps.push(step);
    }
  }

  return steps;
}

function stepName(words: string[]): string {

  const [first, second, third] = words;

  if (first === undefined || SETUP.has(first)) {
    return '';
  }

  if ((first === 'npm' || first === 'pnpm' || first === 'yarn') && (second === 'ci' || second === 'install' || second === 'i')) {
    return '';
  }

  if ((first === 'npm' || first === 'pnpm' || first === 'yarn') && second === 'run' && third !== undefined) {
    return third;
  }

  if (first === 'npx' && second !== undefined) {
    return third !== undefined && !third.startsWith('-') ? `${second} ${third}` : second;
  }

  if (SUBCOMMANDS.has(first) && second !== undefined && !second.startsWith('-')) {
    return `${first} ${second}`;
  }

  return first.split(/[\\/]/).pop() ?? first;
}

/** Hoeveel regels van een mislukte test de kaart meteen toont. */
const FAILURE_LINES = 8;

/**
 * De regels die ertoe doen uit de uitvoer van een mislukte test: die met FAIL, Error of een kruisje, en de regel eronder
 * als die inspringt (daar staat vaak de verwachting). Staat zo'n regel er niet, dan de laatste regels.
 */
export function failureLines(output: string): string[] {

  const lines = output.split(/\r?\n/).filter((line) => line.trim() !== '');
  const picked: string[] = [];
  const marker = /\b(FAIL|FAILED|Error|ERROR|panic|error TS\d+)\b|✗|×|✖|●/;

  for (let index = 0; index < lines.length && picked.length < FAILURE_LINES; index++) {
    if (!marker.test(lines[index])) {
      continue;
    }

    picked.push(lines[index]);

    const next = lines[index + 1];

    if (next !== undefined && /^\s+/.test(next) && !marker.test(next) && picked.length < FAILURE_LINES) {
      picked.push(next);
      index++;
    }
  }

  return picked.length > 0 ? picked : lines.slice(-FAILURE_LINES);
}

/** Of een regel uit de uitvoer een foutregel is (rood), of uitleg eronder. */
export function isFailureLine(line: string): boolean {

  return /\b(FAIL|FAILED|Error|ERROR|panic)\b|✗|×|✖/.test(line);
}

function conflictText(files: readonly string[]): string {

  return files.length <= 2 ? listText([...files]) : `${files.slice(0, 2).join(', ')} and ${plural(files.length - 2, 'more file')}`;
}

/** "a, b and c". */
function joinAnd(parts: readonly string[]): string {

  return parts.length <= 1 ? parts.join('') : `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}`;
}
