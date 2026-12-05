import { HealthReport, ReservedProblem } from '../../core/wails/backend';
import { formatSize, plural } from '../../shared/format';

/** Hoe een controle uitvalt: in orde, iets om te weten, of iets om op te lossen. */
export type HealthTone = 'ok' | 'info' | 'warning';

/** Welke controle een sectie is; de dialoog hangt de oplossingen eraan. */
export type HealthCheckId = 'longPaths' | 'caseCollisions' | 'normalization' | 'reservedNames' | 'lineEndings' | 'largeFiles' | 'lfs';

/** Eén regel in een sectie: een pad (of bij botsende namen meerdere) met wat erbij hoort. */
export interface HealthItem {
  paths: string[];
  detail: string;
}

/** Een controle zoals de dialoog hem toont: een kop, uitleg in gewone taal en de paden. */
export interface HealthSection {
  id: HealthCheckId;
  title: string;
  tone: HealthTone;
  /** Eén zin over de uitkomst, zoals "3 paths are too long for Windows". */
  summary: string;
  /** Waarom het een probleem is en wat je eraan doet; leeg als alles in orde is. */
  explanation: string;
  items: HealthItem[];
  /** Hoeveel er nog meer waren dan de backend noemde. */
  more: number;
}

const RESERVED_DETAILS: Record<string, string> = {
  [ReservedProblem.ReservedDevice]: 'device name',
  [ReservedProblem.ReservedEnding]: 'ends in a dot or space',
  [ReservedProblem.ReservedCharacter]: 'character not allowed',
};

/** De controles van een rapport, in de volgorde van de dialoog. */
export function healthSections(report: HealthReport): HealthSection[] {

  return [longPaths(report), caseCollisions(report), normalization(report), reservedNames(report), lineEndings(report), largeFiles(report), lfs(report)];
}

/** Of de controle niets vond om op te lossen; iets om te weten (`info`) telt als in orde. */
export function isHealthy(sections: readonly HealthSection[]): boolean {

  return sections.every((section) => section.tone !== 'warning');
}

/** De korte naam van een controle, voor een chip als hij in orde is. */
const SHORT_TITLES: Record<HealthCheckId, string> = {
  longPaths: 'Long paths',
  caseCollisions: 'Case',
  normalization: 'Unicode form',
  reservedNames: 'Windows names',
  lineEndings: 'Line endings',
  largeFiles: 'Large files',
  lfs: 'Git LFS',
};

/** De korte naam van controle `id`, zoals "Case" voor namen die alleen in hoofdletters verschillen. */
export function shortTitle(id: HealthCheckId): string {

  return SHORT_TITLES[id];
}

/** Het getal of de instelling achter een controle, rechts op zijn regel: de grens, of waar core.autocrlf staat. */
export function sectionMeta(id: HealthCheckId, report: HealthReport): string {

  switch (id) {
    case 'longPaths':
      return `limit ${report.longPaths.fileLimit} characters`;
    case 'lineEndings': {
      const { autoCrlf, autoCrlfScope } = report.lineEndings;

      return autoCrlf === '' ? 'core.autocrlf not set' : `core.autocrlf = ${autoCrlf}${autoCrlfScope === '' ? '' : ` · ${autoCrlfScope}`}`;
    }
    case 'largeFiles':
      return `limit ${formatSize(report.largeFiles.threshold)}`;
    case 'lfs':
      return report.lfs.used ? report.lfs.version : 'not used';
    default:
      return '';
  }
}

/** Het oordeel bovenaan, in één zin: alles goed, of hoeveel er iemand tegenhoudt. */
export function verdictText(sections: readonly HealthSection[], name: string): string {

  const problems = sections.filter((section) => section.tone === 'warning').length;

  if (problems === 0) {
    return `${name} checks out well on Windows, macOS and Linux.`;
  }

  return `${problems === 1 ? '1 thing stops' : `${problems} things stop`} ${name} from checking out well everywhere.`;
}

/** Waar core.autocrlf staat, in een zin: "core.autocrlf is true (system config)". */
export function autoCrlfText(report: HealthReport): string {

  const { autoCrlf, autoCrlfScope } = report.lineEndings;

  if (autoCrlf === '') {
    return 'core.autocrlf is not set, so git does not touch line endings.';
  }

  return `core.autocrlf is ${autoCrlf}${autoCrlfScope === '' ? '' : ` (${autoCrlfScope} config)`}.`;
}

function longPaths(report: HealthReport): HealthSection {

  const check = report.longPaths;
  const section = (tone: HealthTone, summary: string, explanation: string): HealthSection => ({
    id: 'longPaths',
    title: 'Long paths',
    tone,
    summary,
    explanation,
    items: check.paths.map((path) => ({ paths: [path.path], detail: `${path.length} characters` })),
    more: check.count - check.paths.length,
  });
  const limits = `Windows allows at most ${check.fileLimit} characters for the full path of a file, and ${check.folderLimit} for a folder.`;

  if (check.count === 0) {
    return section('ok', report.windows ? 'No path is too long for Windows here.' : 'No path would be too long for Windows.', '');
  }

  const one = check.count === 1;
  const paths = plural(check.count, 'path');
  const these = one ? 'this path is' : 'these paths are';
  const them = one ? 'it' : 'them';

  if (!report.windows) {
    return section(
      'warning',
      `${paths} would be too long for Windows`,
      `${limits} Even in ${check.base}, ${these} longer. Colleagues on Windows can only check ${them} out with core.longpaths turned on. ` +
        'Shorter names avoid the problem for everyone.',
    );
  }

  if (check.enabled) {
    return section(
      'info',
      `${paths} ${one ? 'is' : 'are'} longer than Windows normally allows`,
      `${limits} core.longpaths is on, so git handles ${them}, but Explorer and some other programs may still fail on ${them}.`,
    );
  }

  return section(
    'warning',
    `${paths} ${one ? 'is' : 'are'} too long for Windows`,
    `${limits} Measured from ${check.base}, ${these} longer, so git cannot check ${them} out, change or delete ${them}. ` +
      `Turning on core.longpaths for this repository fixes that for git; Explorer and some other programs may still fail on ${them}. ` +
      'Shorter names, or a shorter folder for the repository, avoid the problem.',
  );
}

function caseCollisions(report: HealthReport): HealthSection {

  const check = report.caseCollisions;
  const found = check.count > 0;

  return {
    id: 'caseCollisions',
    title: 'Names that differ only in case',
    tone: found ? 'warning' : 'ok',
    summary: found ? `${plural(check.count, 'group')} of names differ only in upper and lower case` : 'No names differ only in case.',
    explanation: found
      ? 'Git sees these as different names; Windows and macOS see one. On checkout one file overwrites the other and keeps showing up as changed, ' +
        'and folders end up merged into one. Rename or remove all but one of each group; which name is right is up to you.'
      : '',
    items: check.groups.map((group) => ({ paths: group.paths, detail: '' })),
    more: check.count - check.groups.length,
  };
}

const NORMALIZATION_FORMS: Record<string, string> = {
  composed: 'one character per letter (NFC)',
  decomposed: 'letter plus loose accent (NFD)',
  mixed: 'both forms (NFC and NFD)',
};

function normalization(report: HealthReport): HealthSection {

  const check = report.normalization;
  const found = check.count > 0;

  return {
    id: 'normalization',
    title: 'Names that differ only in Unicode form',
    tone: found ? 'warning' : 'ok',
    summary: found
      ? `${plural(check.count, 'group')} of names differ only in Unicode normalization`
      : 'No names differ only in Unicode normalization.',
    explanation: found
      ? 'A letter like "é" is one character (NFC) or an "e" with a loose accent (NFD): the same on screen, but two names to git. ' +
        'macOS and some Windows tools treat them as one name, so one file overwrites the other or shows up as changed. ' +
        'Rename or remove all but one of each group; which name is right is up to you.'
      : '',
    items: check.groups.map((group) => ({ paths: group.paths, detail: group.forms.map((form) => NORMALIZATION_FORMS[form] ?? form).join(' / ') })),
    more: check.count - check.groups.length,
  };
}

function reservedNames(report: HealthReport): HealthSection {

  const check = report.reservedNames;
  const found = check.count > 0;

  return {
    id: 'reservedNames',
    title: 'Names Windows does not allow',
    tone: found ? 'warning' : 'ok',
    summary: found ? `${plural(check.count, 'name')} ${check.count === 1 ? 'is' : 'are'} not allowed on Windows` : 'All names are allowed on Windows.',
    explanation: found
      ? 'Windows does not allow device names (con, prn, aux, nul, com1 to com9, lpt1 to lpt9, also with an extension such as aux.txt), ' +
        'names that end in a dot or a space, or the characters < > : " \\ | ? *. Git for Windows refuses to check these out ("invalid path"). ' +
        'Rename them; a folder counts for everything in it.'
      : '',
    items: check.paths.map((name) => ({ paths: [name.path], detail: RESERVED_DETAILS[name.problem] ?? name.problem })),
    more: check.count - check.paths.length,
  };
}

function lineEndings(report: HealthReport): HealthSection {

  const check = report.lineEndings;
  const items = check.crlf.map((file) => ({ paths: [file.path], detail: file.mixed ? 'mixed CRLF and LF' : 'CRLF' }));
  const more = check.crlfCount - check.crlf.length;
  const stored = `${plural(check.crlfCount, 'file')} ${check.crlfCount === 1 ? 'is' : 'are'} stored with CRLF.`;

  if (check.unruled > 0) {
    const files = `${plural(check.unruled, 'text file')} ${check.unruled === 1 ? 'has' : 'have'} no line-ending rule`;
    const proposal = check.proposal === ''
      ? 'Add a line "* text=auto" to .gitattributes.'
      : 'The app can write a .gitattributes with "* text=auto" for you; you see it first, and commit it yourself.';

    return {
      id: 'lineEndings',
      title: 'Line endings',
      tone: 'warning',
      summary: files,
      explanation:
        'Without a rule in .gitattributes, the line endings that end up in the repository depend on core.autocrlf of whoever commits. ' +
        'One person commits CRLF, the next LF, and every line of the file shows as changed. ' +
        `${proposal}${check.crlfCount > 0 ? ` ${stored}` : ''}`,
      items,
      more,
    };
  }

  if (check.crlfCount > 0) {
    const them = check.crlfCount === 1 ? 'it' : 'them';

    return {
      id: 'lineEndings',
      title: 'Line endings',
      tone: 'info',
      summary: stored,
      explanation:
        `Every text file has a rule, but ${check.crlfCount === 1 ? 'this one was' : 'these were'} committed before the rule. ` +
        `Use "Renormalize files" below (or run "git add --renormalize ." yourself) and commit to store ${them} with LF; that commit touches every line of ${them}.`,
      items,
      more,
    };
  }

  return { id: 'lineEndings', title: 'Line endings', tone: 'ok', summary: 'Every text file has a line-ending rule.', explanation: '', items, more };
}

function largeFiles(report: HealthReport): HealthSection {

  const check = report.largeFiles;
  const threshold = formatSize(check.threshold);
  const found = check.count > 0;

  return {
    id: 'largeFiles',
    title: 'Large files',
    tone: found ? 'warning' : 'ok',
    summary: found ? `${plural(check.count, 'file')} ${check.count === 1 ? 'is' : 'are'} larger than ${threshold}` : `No file is larger than ${threshold}.`,
    explanation: found
      ? 'Every version of a large file stays in the history for good, and every clone downloads all of them. ' +
        'Binary files like these belong in Git LFS, which stores only a small pointer in the repository. ' +
        lfsAdvice(report)
      : '',
    items: check.files.map((file) => ({ paths: [file.path], detail: `${formatSize(file.size)}${file.binary ? ', binary' : ', text'}` })),
    more: check.count - check.files.length,
  };
}

/** Hoe de gebruiker grote bestanden naar Git LFS krijgt, met of zonder git-lfs. */
function lfsAdvice(report: HealthReport): string {

  const migrate = 'Moving files that are already committed needs "git lfs migrate import", which rewrites history.';

  if (!report.lfs.installed) {
    return `Git LFS is not installed: install it first (it comes with Git for Windows), then run "git lfs install". ${migrate}`;
  }

  return `Run "git lfs track '*.ext'" to put new versions of a file type in LFS. ${migrate}`;
}

/** Of de repository Git LFS gebruikt, en of git-lfs er is om de echte bestanden op te halen. */
function lfs(report: HealthReport): HealthSection {

  const { used, installed, version } = report.lfs;
  const base = { id: 'lfs' as const, title: 'Git LFS', items: [], more: 0 };

  if (!used) {
    return { ...base, tone: 'ok', summary: 'This repository does not use Git LFS.', explanation: '' };
  }

  if (installed) {
    return { ...base, tone: 'ok', summary: `This repository uses Git LFS, and ${version || 'git-lfs'} is installed.`, explanation: '' };
  }

  return {
    ...base,
    tone: 'warning',
    summary: 'This repository uses Git LFS, but git-lfs is not installed.',
    explanation: LFS_MISSING,
  };
}

/** Wat er misgaat zonder git-lfs, en wat je eraan doet; ook voor de melding in Changes. */
export const LFS_MISSING =
  '.gitattributes stores some files in Git LFS. Without git-lfs, those files are small pointer files in your working tree instead of their content, ' +
  'and a file you change or add goes into git itself instead of into LFS. ' +
  'Install Git LFS (it comes with Git for Windows; on Linux and macOS use your package manager), then run "git lfs install" and "git lfs pull".';
