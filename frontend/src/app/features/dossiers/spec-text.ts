/** De langste spec in tekens; zoals `MaxSpec` in Go. */
export const MAX_SPEC = 5000;

/** Het grootste aantal criteria en de langste in tekens; zoals de controlestappen in Go. */
const MAX_CRITERIA = 8;
const MAX_CRITERION = 200;

const MARK = /^(?:[-*]|\d+[.)])\s+(?:\[[ xX]\]\s*)?/;

/** Of de tekst een spec is (ROADMAP 101): de app herkent hem aan zijn eerste regel. */
export function isSpec(text: string): boolean {

  return text.trimStart().startsWith('# Spec: ');
}

/** De acceptatiecriteria van een spec; zoals `SpecCriteria` in Go. */
export function specCriteria(text: string): string[] {

  if (!isSpec(text)) {
    return [];
  }

  const criteria: string[] = [];
  let inside = false;

  for (const line of text.trim().split('\n').slice(1).map((item) => item.trim())) {
    if (line.startsWith('#')) {
      inside = line.toLowerCase() === '## acceptance criteria';

      continue;
    }

    const mark = MARK.exec(line)?.[0];
    const criterion = mark === undefined ? '' : line.slice(mark.length).trim();

    if (inside && criterion !== '') {
      criteria.push(criterion);
    }
  }

  return criteria;
}

/** Wat er mis is met de spec, of `null` als hij kan. */
export function specProblem(text: string): string | null {

  if (!isSpec(text)) {
    return 'Keep "# Spec: <title>" as the first line.';
  }

  if ([...text.trim()].length > MAX_SPEC) {
    return `Keep the spec at most ${MAX_SPEC} characters.`;
  }

  const criteria = specCriteria(text);

  if (criteria.length === 0) {
    return 'Add at least one line under "## Acceptance criteria".';
  }

  if (criteria.length > MAX_CRITERIA) {
    return `Keep at most ${MAX_CRITERIA} acceptance criteria: they become the steps you check.`;
  }

  return criteria.some((item) => [...item].length > MAX_CRITERION) ? `Keep each acceptance criterion at most ${MAX_CRITERION} characters.` : null;
}
