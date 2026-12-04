import { BranchInfo, Remote } from '../../core/wails/backend';
import { listText, plural } from '../../shared/format';

/**
 * Wat de weergave Remotes (canvas D35) over een remote zegt: welke forge en welk project achter het adres zitten, hoe het adres
 * er via SSH of HTTPS uitziet, en wat er hier van de remote afhangt. Alles komt uit het adres en de branches die de app al kent;
 * er gaat niets naar de server.
 */

/** Een remote-adres in delen. */
export interface RemoteAddress {
  /** De host zonder gebruiker en poort, zoals "codeberg.org"; leeg als het adres geen host heeft (een map). */
  host: string;
  /** "eigenaar/project" zonder ".git"; leeg als het adres geen pad heeft dat zo te lezen is. */
  project: string;
  protocol: 'https' | 'ssh' | 'other';
}

/** De forge achter een host, voor de tegel en de tekst. */
export interface Forge {
  name: string;
  letter: string;
  /** De kleur van de tegel: gh, gl, bb, cb, fj of other. */
  tone: string;
}

/** Wat er hier van een remote afhangt. */
export interface RemoteFacts {
  /** Zijn remote branches hier (zonder HEAD). */
  branches: number;
  /** De nieuwste commit op een van zijn branches; `null` zonder branches (nooit opgehaald). */
  newest: Date | null;
  /** De lokale branches met een upstream op deze remote. */
  trackedBy: BranchInfo[];
  /** Branches die alleen op deze remote staan: niet lokaal en niet op een andere remote. */
  onlyHere: string[];
}

const FORGES: readonly (readonly [string, string, string])[] = [
  ['github', 'GitHub', 'gh'],
  ['gitlab', 'GitLab', 'gl'],
  ['bitbucket', 'Bitbucket', 'bb'],
  ['codeberg', 'Codeberg', 'cb'],
  ['forgejo', 'Forgejo', 'fj'],
  ['gitea', 'Gitea', 'fj'],
];

/** Leest een adres: https://host/eigenaar/project.git, ssh://git@host:22/eigenaar/project.git of git@host:eigenaar/project.git. */
export function parseAddress(url: string): RemoteAddress {

  const address = url.trim();
  const withScheme = /^([a-z][a-z0-9+.-]*):\/\/(?:[^@/]*@)?([^/:]+)(?::\d+)?(?:\/(.*))?$/i.exec(address);

  if (withScheme !== null) {
    const scheme = withScheme[1].toLowerCase();
    const protocol = scheme === 'https' || scheme === 'http' ? 'https' : scheme === 'ssh' || scheme === 'git+ssh' ? 'ssh' : 'other';

    return { host: protocol === 'other' ? '' : withScheme[2].toLowerCase(), project: projectOf(withScheme[3] ?? ''), protocol };
  }

  // scp-stijl: [gebruiker@]host:pad. Een stationsletter (C:\ of C:/) is een map.
  const scp = /^(?:[^@/\\]+@)?([^/\\:]+):(.+)$/.exec(address);

  if (scp !== null && !/^[a-z]:[\\/]/i.test(address)) {
    return { host: scp[1].toLowerCase(), project: projectOf(scp[2]), protocol: 'ssh' };
  }

  return { host: '', project: '', protocol: 'other' };
}

function projectOf(path: string): string {

  return path.replace(/^\/+|\/+$/g, '').replace(/\.git$/i, '');
}

/** De forge bij een host; een host die de app niet kent, heet naar zichzelf. */
export function forgeOf(host: string): Forge {

  const lower = host.toLowerCase();
  const known = FORGES.find(([needle]) => lower.includes(needle));

  if (known !== undefined) {
    return { name: known[1], letter: known[1].charAt(0), tone: known[2] };
  }

  return { name: host === '' ? 'this computer' : host, letter: (host.charAt(0) || '·').toUpperCase(), tone: 'other' };
}

/** Het SSH-adres bij een HTTPS-adres (git@host:eigenaar/project.git); `null` als dat niet kan. */
export function sshAddress(url: string): string | null {

  const address = parseAddress(url);

  return address.protocol === 'https' && address.host !== '' && address.project !== '' ? `git@${address.host}:${address.project}.git` : null;
}

/** Het HTTPS-adres bij een SSH-adres (https://host/eigenaar/project.git); `null` als dat niet kan. */
export function httpsAddress(url: string): string | null {

  const address = parseAddress(url);

  return address.protocol === 'ssh' && address.host !== '' && address.project !== '' ? `https://${address.host}/${address.project}.git` : null;
}

/** Hetzelfde project op een andere host, met hetzelfde protocol: om van GitHub naar Codeberg te verhuizen. */
export function withHost(url: string, host: string): string | null {

  const address = parseAddress(url);
  const target = host.trim().toLowerCase().replace(/^[a-z]+:\/\//, '').replace(/[/:].*$/, '');

  if (target === '' || address.project === '' || target === address.host) {
    return null;
  }

  if (address.protocol === 'ssh') {
    return `git@${target}:${address.project}.git`;
  }

  return address.protocol === 'https' ? `https://${target}/${address.project}.git` : null;
}

/** De webpagina van het project, om in de browser te openen; `null` voor een map of een onbekend protocol. */
export function webAddress(url: string): string | null {

  const address = parseAddress(url);

  return address.host !== '' && address.project !== '' ? `https://${address.host}/${address.project}` : null;
}

/**
 * De naam die Add remote voorstelt, met waarom: origin voor de eerste; upstream voor hetzelfde project bij een andere
 * eigenaar (het origineel van een fork); anders de naam van de host.
 */
export function suggestName(url: string, remotes: readonly Remote[]): { name: string; reason: string } {

  const taken = new Set(remotes.map((remote) => remote.name));
  const address = parseAddress(url);

  if (!taken.has('origin')) {
    return { name: 'origin', reason: 'the usual name for the first remote' };
  }

  const origin = parseAddress(remotes.find((remote) => remote.name === 'origin')?.url ?? '');
  const [owner, project] = splitProject(address.project);
  const [originOwner, originProject] = splitProject(origin.project);

  if (project !== '' && project.toLowerCase() === originProject.toLowerCase() && owner.toLowerCase() !== originOwner.toLowerCase() && !taken.has('upstream')) {
    return { name: 'upstream', reason: 'the usual name for the original of a fork' };
  }

  const fromHost = address.host.replace(/^(?:www|git)\./, '').split('.')[0].replace(/[^A-Za-z0-9_-]/g, '').replace(/^[_-]+/, '').slice(0, 40);
  const base = fromHost === '' ? 'remote' : fromHost;
  let name = base;

  for (let n = 2; taken.has(name); n++) {
    name = `${base}-${n}`;
  }

  return { name, reason: fromHost === '' ? 'a free name' : 'after its host' };
}

function splitProject(project: string): [string, string] {

  const slash = project.lastIndexOf('/');

  return slash < 0 ? ['', project] : [project.slice(0, slash), project.slice(slash + 1)];
}

/** Wat er hier van remote `name` afhangt, uit alle branches (lokaal en remote) en de namen van de remotes. */
export function factsOf(name: string, branches: readonly BranchInfo[], remoteNames: readonly string[]): RemoteFacts {

  const prefix = `${name}/`;
  const mine = branches.filter((branch) => branch.remote && branch.name.startsWith(prefix) && branch.name !== `${name}/HEAD`);
  const elsewhere = new Set<string>();

  for (const branch of branches) {
    if (!branch.remote) {
      elsewhere.add(branch.name);
    } else if (!branch.name.startsWith(prefix)) {
      const other = remoteNames.find((remote) => remote !== name && branch.name.startsWith(`${remote}/`));

      elsewhere.add(other === undefined ? branch.name : branch.name.slice(other.length + 1));
    }
  }

  const times = mine.map((branch) => new Date(branch.commitTime).getTime()).filter((time) => !Number.isNaN(time) && time > 0);

  return {
    branches: mine.length,
    newest: times.length === 0 ? null : new Date(Math.max(...times)),
    trackedBy: branches.filter((branch) => !branch.remote && branch.upstream.startsWith(prefix)),
    onlyHere: mine.map((branch) => branch.name.slice(prefix.length)).filter((short) => short !== 'HEAD' && !elsewhere.has(short)),
  };
}

/** De remote waar de huidige branch naartoe pusht: die van zijn upstream, anders de standaard, anders origin, anders de enige. */
export function pushRemoteOf(remotes: readonly Remote[], branches: readonly BranchInfo[]): string | null {

  const upstream = branches.find((branch) => branch.current && !branch.remote)?.upstream ?? '';
  const fromUpstream = remotes.find((remote) => upstream.startsWith(`${remote.name}/`));
  const fallback = remotes.find((remote) => remote.default) ?? remotes.find((remote) => remote.name === 'origin');

  return fromUpstream?.name ?? fallback?.name ?? (remotes.length === 1 ? remotes[0].name : null);
}

/** De zin onder de naam: "2 remotes: you push to origin on Codeberg, and fetch from github too." */
export function remotesSentence(remotes: readonly Remote[], pushRemote: string | null): string {

  if (remotes.length === 0) {
    return 'No remotes yet: add one to fetch from a server or push to it.';
  }

  const where = (remote: Remote): string => `${remote.name} on ${forgeOf(parseAddress(remote.url).host).name}`;

  const standard = remotes.find((remote) => remote.default);
  const tail = standard === undefined ? '' : ` New branches go to ${standard.name}.`;

  if (remotes.length === 1) {
    return `1 remote: ${where(remotes[0])}.${tail}`;
  }

  const pushed = remotes.find((remote) => remote.name === pushRemote);
  const others = remotes.filter((remote) => remote !== pushed).map((remote) => remote.name);

  if (pushed === undefined) {
    return `${remotes.length} remotes: ${listText(remotes.map((remote) => remote.name))}.${tail}`;
  }

  return `${remotes.length} remotes: you push to ${where(pushed)}, and fetch from ${listText(others)} too.${tail}`;
}

/** Hoe een lokale branch tot zijn upstream staat, voor de chip: up to date, 2 to push, 1 to pull, gone on the server. */
export function trackText(branch: BranchInfo): { text: string; tone: 'ok' | 'accent' | 'warning' } {

  if (branch.upstreamGone) {
    return { text: 'gone on the server', tone: 'warning' };
  }

  const parts = [
    ...(branch.ahead > 0 ? [`${branch.ahead} to push`] : []),
    ...(branch.behind > 0 ? [`${branch.behind} to pull`] : []),
  ];

  return parts.length === 0 ? { text: 'up to date', tone: 'ok' } : { text: parts.join(' · '), tone: 'accent' };
}

/** Wat Remove meeneemt, als regels voor de bevestiging. */
export function removeImpact(name: string, facts: RemoteFacts): { lines: string[]; upstreams: string } {

  const lines = [
    facts.branches === 0 ? `no remote branches: ${name} was never fetched` : `${plural(facts.branches, 'remote branch', 'remote branches')} (${name}/…)`,
  ];

  if (facts.onlyHere.length > 0) {
    lines.push(`the only copy here of ${listText(shortList(facts.onlyHere))}: check out what you need as a local branch first`);
  }

  const tracking = facts.trackedBy.map((branch) => branch.name);
  const upstreams = tracking.length === 0
    ? `No local branch tracks ${name}, so none loses its upstream.`
    : `${listText(shortList(tracking))} ${tracking.length === 1 ? 'loses its' : 'lose their'} upstream; the commits stay.`;

  return { lines, upstreams };
}

/** Hoogstens drie namen, en dan "3 more". */
export function shortList(names: readonly string[], max = 3): string[] {

  return names.length <= max ? [...names] : [...names.slice(0, max - 1), `${names.length - max + 1} more`];
}
