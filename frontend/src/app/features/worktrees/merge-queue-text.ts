import { QueueItem, QueueReview, QueueSmell, QueueSmellVerdict, QueueState, QueueTest, ReviewState, SmellKind } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { PromptChoice } from '../../shared/ui/prompt-dialog';
import { WorktreeState } from './worktree-text';

const QUEUE_STATES: Record<QueueState, WorktreeState> = {
  [QueueState.$zero]: { label: 'Unknown', tone: 'muted', title: '' },
  [QueueState.QueueWaiting]: { label: 'Waiting', tone: 'muted', title: 'Waits for its turn in the merge queue' },
  [QueueState.QueueTesting]: { label: 'Testing…', tone: 'accent', title: 'The trial merge is being tested and reviewed' },
  [QueueState.QueueReady]: { label: 'Ready to merge', tone: 'success', title: 'The trial merge is clean and its tests passed' },
  [QueueState.QueueConflict]: { label: 'Conflicts', tone: 'danger', title: 'The branch conflicts with the base branch' },
  [QueueState.QueueFailed]: { label: 'Failed', tone: 'danger', title: 'The tests failed, or the trial merge could not be made' },
};

/** Waar een branch in de merge-wachtrij is, als label met kleur. */
export function queueState(item: QueueItem): WorktreeState {

  // De merge-trein: getest op de proef-merge van een voorganger, dus er kan pas geland worden als die landde.
  if (item.state === QueueState.QueueReady && item.behind.length > 0) {
    return { label: 'Ready after ' + item.behind[0], tone: 'success', title: behindText(item) };
  }

  if (item.state === QueueState.QueueFailed && item.behind.length > 0) {
    return { label: 'Failed, maybe not its own', tone: 'warning', title: behindText(item) };
  }

  if (item.state === QueueState.QueueConflict && item.behind.length > 0) {
    return { label: 'Conflicts on top of ' + item.behind[0], tone: 'warning', title: behindText(item) };
  }

  if (item.state === QueueState.QueueReady && item.skippedRetestAfter !== '') {
    return {
      label: 'Ready, not retested',
      tone: 'success',
      title: `Tested before ${item.skippedRetestAfter} landed; it merges cleanly on the new base and shares no files with it`,
    };
  }

  return QUEUE_STATES[item.state] ?? QUEUE_STATES[QueueState.$zero];
}

/**
 * Wat een uitslag op een voorganger betekent (de merge-trein): hij is getest op de basis plus de branches in `behind`. Land kan pas
 * als die geland zijn, en een rood kan aan hen liggen: dat wordt pas zeker als ze landden, en valt weg als ze falen.
 */
export function behindText(item: QueueItem): string {

  const names = item.behind.join(' and ');

  if (item.state === QueueState.QueueFailed || item.state === QueueState.QueueConflict) {
    const what = item.state === QueueState.QueueConflict ? 'conflict may be with' : 'failure may be';
    const whose = item.state === QueueState.QueueConflict ? names : 'theirs';

    return `Tested on top of ${names}, which has not landed yet, so the ${what} ${whose}. `
      + `It becomes final when ${names} lands, and the branch is tested again on the base if ${names} fails.`;
  }

  return `Tested on top of ${names}. It can land after ${names} has landed; if ${names} fails or changes, this branch is tested again on the base.`;
}

/**
 * Hoe lang elke fase van de laatste ronde duurde, voor de kaart en het dossier: "checkout 3 s · tests 44 s · review 1 min
 * 12 s". Een fase die niet liep, staat er niet. De review loopt naast de tests en houdt het item niet tegen.
 */
export function timingsText(item: QueueItem): string {

  const parts: string[] = [];

  if (item.test !== null) {
    parts.push(`checkout ${durationText(item.test.checkoutMs)}`, `tests ${durationText(item.test.durationMs)}`);
  }

  if (item.reviewState === ReviewState.ReviewDone || (item.reviewState === ReviewState.ReviewFailed && item.reviewMs > 0)) {
    parts.push(`review ${durationText(item.reviewMs)}`);
  } else if (item.reviewState === ReviewState.ReviewRunning) {
    parts.push('review running');
  }

  return parts.join(' · ');
}

/** Of de review van Claude nog loopt terwijl het item al klaar is: Land vraagt dan eerst of de gebruiker wil wachten. */
export function reviewRunning(item: QueueItem): boolean {

  return item.reviewState === ReviewState.ReviewRunning;
}

/** Een duur, kort: "850 ms", "12 s" of "3 min 5 s". */
export function durationText(ms: number): string {

  if (ms < 1000) {
    return `${ms} ms`;
  }

  const seconds = Math.round(ms / 1000);

  if (seconds < 60) {
    return `${seconds} s`;
  }

  const rest = seconds % 60;

  return rest === 0 ? `${Math.floor(seconds / 60)} min` : `${Math.floor(seconds / 60)} min ${rest} s`;
}

/** De uitslag van het testcommando in één zin. */
export function testText(test: QueueTest): string {

  if (test.quick && !test.passed) {
    return test.timedOut ? 'Quick round stopped; the full tests did not run' : 'Quick round failed; the full tests did not run';
  }

  if (test.passed) {
    return `Tests passed in ${durationText(test.durationMs)}`;
  }

  if (test.timedOut) {
    return `Tests stopped after ${durationText(test.durationMs)}`;
  }

  return test.exitCode < 0 ? 'Tests could not run' : `Tests failed (exit code ${test.exitCode})`;
}

/**
 * Waar het testcommando draait of draaide, kort: "WSL (Ubuntu-24.04)", "WSL" voor de
 * standaarddistributie, of leeg in de shell van de app. Zoals `QueueTest.Where` in Go.
 */
export function wslLabel(where: { wsl: boolean; distro: string }): string {

  if (!where.wsl) {
    return '';
  }

  return where.distro === '' ? 'WSL' : `WSL (${where.distro})`;
}

/**
 * De keuzes voor de WSL-distributie van het testcommando: eerst de standaarddistributie, dan wat
 * er geïnstalleerd is. Een gekozen distributie die er niet meer is, blijft erbij, zodat de keuze
 * niet stil verandert; de wachtrij zegt dan dat hij ontbreekt.
 */
export function distroChoices(installed: readonly string[], current: string): PromptChoice[] {

  const choices = [{ value: '', label: 'Default distribution' }, ...installed.map((name) => ({ value: name, label: name }))];

  if (current !== '' && !installed.includes(current)) {
    choices.push({ value: current, label: `${current} (not installed)` });
  }

  return choices;
}

/** Hoeveel Claude vond, per zwaarte: "2 errors, 1 warning"; leeg zonder bevindingen. */
export function findingsText(review: QueueReview): string {

  const counts = new Map<string, number>();

  for (const finding of review.findings) {
    counts.set(finding.severity, (counts.get(finding.severity) ?? 0) + 1);
  }

  return ['error', 'warning', 'info']
    .filter((severity) => counts.has(severity))
    .map((severity) => {
      const count = counts.get(severity) ?? 0;

      return `${count} ${severity === 'info' ? 'note' : severity}${count === 1 ? '' : 's'}`;
    })
    .join(', ');
}

/** Waar een smell over gaat; de uitleg eronder en de kop erboven horen daarbij. */
type SmellGroup = 'bar' | 'package' | 'secret';

/** Per groep de kop en de uitleg, in de volgorde waarin ze staan. */
const SMELL_GROUPS: Record<SmellGroup, { heading: string; hint: string }> = {
  bar: { heading: 'Lowered the bar?', hint: 'Patterns that often mean tests were made green by skipping or silencing them.' },
  package: { heading: 'New packages?', hint: 'Packages the branch adds, also indirectly through a lockfile: check that each one exists, is the one that was meant and is needed. '
      + 'A name that looks like a well-known package may be someone else\'s.' },
  secret: { heading: 'A secret?', hint: 'Text that looks like a token, key or password: keep it out of the history.' },
};

/**
 * Per soort smell: hoe hij heet, enkel en meervoud. De volgorde is die van de samenvatting, en
 * dezelfde als die van de backend (smellOrder in queue_smells.go): wat het meest zegt, eerst.
 */
const SMELL_KINDS: Record<SmellKind, { one: string; many: string; group: SmellGroup }> = {
  [SmellKind.SmellSecret]: { one: 'possible secret', many: 'possible secrets', group: 'secret' },
  [SmellKind.SmellLookalike]: { one: 'lookalike package name', many: 'lookalike package names', group: 'package' },
  [SmellKind.SmellDependency]: { one: 'new dependency', many: 'new dependencies', group: 'package' },
  [SmellKind.SmellIndirectDependency]: {
    one: 'lockfile with new indirect packages',
    many: 'lockfiles with new indirect packages',
    group: 'package',
  },
  [SmellKind.SmellSkippedTest]: { one: 'skipped test', many: 'skipped tests', group: 'bar' },
  [SmellKind.SmellRemovedTest]: { one: 'removed test file', many: 'removed test files', group: 'bar' },
  [SmellKind.SmellSuppressed]: { one: 'suppressed warning', many: 'suppressed warnings', group: 'bar' },
  [SmellKind.SmellEmptyCatch]: { one: 'swallowed error', many: 'swallowed errors', group: 'bar' },
  [SmellKind.SmellBaseline]: { one: 'baseline entry', many: 'baseline entries', group: 'bar' },
  [SmellKind.SmellLoosenedConfig]: { one: 'loosened config', many: 'loosened configs', group: 'bar' },
  [SmellKind.SmellLintConfig]: { one: 'changed lint config', many: 'changed lint configs', group: 'bar' },
  [SmellKind.SmellSnapshot]: { one: 'updated snapshot', many: 'updated snapshots', group: 'bar' },
  [SmellKind.$zero]: { one: 'other sign', many: 'other signs', group: 'bar' },
};

/** Wat een smell is, als label: "Skipped test". */
export function smellLabel(smell: QueueSmell): string {

  const name = (SMELL_KINDS[smell.kind] ?? SMELL_KINDS[SmellKind.$zero]).one;

  return name.charAt(0).toUpperCase() + name.slice(1);
}

/** De soort smell uit een gebeurtenis van de leerlus (de tekst uit Go), zoals "skipped test". */
export function smellKindName(kind: string): string {

  return (SMELL_KINDS[kind as SmellKind] ?? SMELL_KINDS[SmellKind.$zero]).one;
}

/** Wat Claude van de smell op plek `index` van `item.smells` vond; `undefined` zolang de review loopt, ontbreekt of hem oversloeg. */
export function smellVerdict(item: QueueItem, index: number): QueueSmellVerdict | undefined {

  return item.review?.smells.find((verdict) => verdict.smell === index + 1);
}

/** Het oordeel als zin: "Claude: a real concern. De test hides a failure." of "Claude: probably fine. …". */
export function verdictText(verdict: QueueSmellVerdict): string {

  return `Claude: ${verdict.warranted ? 'a real concern' : 'probably fine'}. ${verdict.reason}`;
}

/** Waar een smell staat:"src/a.spec.ts:12", of alleen het bestand als het om het hele bestand gaat. */
export function smellLocation(smell: QueueSmell): string {

  return smell.line > 0 ? `${smell.file}:${smell.line}` : smell.file;
}

/** Hoeveel smells er zijn, per soort: "2 skipped tests, 1 suppressed warning"; leeg zonder. */
export function smellsText(smells: readonly QueueSmell[]): string {

  const counts = new Map<SmellKind, number>();

  for (const smell of smells) {
    const kind = smell.kind in SMELL_KINDS ? smell.kind : SmellKind.$zero;

    counts.set(kind, (counts.get(kind) ?? 0) + 1);
  }

  return (Object.keys(SMELL_KINDS) as SmellKind[])
    .filter((kind) => counts.has(kind))
    .map((kind) => plural(counts.get(kind) ?? 0, SMELL_KINDS[kind].one, SMELL_KINDS[kind].many))
    .join(', ');
}

/** De groepen die in deze smells voorkomen. */
function smellGroups(smells: readonly QueueSmell[]): SmellGroup[] {

  const present = new Set(smells.map((smell) => (SMELL_KINDS[smell.kind] ?? SMELL_KINDS[SmellKind.$zero]).group));

  return (Object.keys(SMELL_GROUPS) as SmellGroup[]).filter((group) => present.has(group));
}

/** De kop boven de smells: van de ene groep die er is, "Worth a look" bij pakketten en een geheim samen. */
export function smellHeading(smells: readonly QueueSmell[]): string {

  const groups = smellGroups(smells);

  if (groups.length === 0 || groups.includes('bar')) {
    return SMELL_GROUPS.bar.heading;
  }

  return groups.length === 1 ? SMELL_GROUPS[groups[0]].heading : 'Worth a look';
}

/** De uitleg onder de smells: per groep die voorkomt een zin. */
export function smellHint(smells: readonly QueueSmell[]): string {

  return [...smellGroups(smells).map((group) => SMELL_GROUPS[group].hint), 'They do not block the merge.'].join(' ');
}
