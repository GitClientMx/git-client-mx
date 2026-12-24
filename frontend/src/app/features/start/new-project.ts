import { ProjectCatalog, ProjectExtra, ProjectGoal, Recipe } from '../../core/wails/backend';
import { readStoredJson, writeStoredJson } from '../../shared/storage';

/** Een doel in de eerste stap van de wizard; `all` toont elk recept. */
export type GoalChoice = ProjectGoal | 'all';

/** Een kaart in de stap Goal. */
export interface GoalCard {
  id: GoalChoice;
  label: string;
  hint: string;
}

/** De doelen van de wizard, in de volgorde van de backend, met als laatste "alles". */
export const GOAL_CARDS: readonly GoalCard[] = [
  { id: ProjectGoal.GoalDesktop, label: 'Desktop app', hint: 'A window on Windows, macOS or Linux' },
  { id: ProjectGoal.GoalWeb, label: 'Web app', hint: 'A front end in the browser, with or without its own server' },
  { id: ProjectGoal.GoalAPI, label: 'API or service', hint: 'A back end that others call over HTTP' },
  { id: ProjectGoal.GoalCLI, label: 'Command-line tool', hint: 'Runs in a terminal and takes arguments' },
  { id: ProjectGoal.GoalLibrary, label: 'Library or package', hint: 'Code that other projects depend on' },
  { id: 'all', label: 'Something else', hint: 'Show every recipe, including templates of your own' },
];

/** De stappen van de wizard. */
export const STEP_LABELS = ['Goal', 'Stack', 'Conditions', 'Location', 'Review', 'Create'] as const;

/** De recepten voor `goal`, in de volgorde van de catalogus. */
export function recipesFor(catalog: ProjectCatalog, goal: GoalChoice): Recipe[] {

  return goal === 'all' ? catalog.recipes : catalog.recipes.filter((recipe) => recipe.goals.includes(goal));
}

/** De extra's die bij `recipe` passen: die het recept noemt, en een Dockerfile alleen bij een recept met een container. */
export function extrasFor(catalog: ProjectCatalog, recipe: Recipe | null): ProjectExtra[] {

  const only = recipe?.onlyExtras ?? [];

  return catalog.extras.filter((extra) => (only.length === 0 || only.includes(extra.id)) && (extra.id !== 'docker' || recipe?.container === true));
}

/** Waar de wizard de sjabloon-repositories onthoudt die de gebruiker eerder gebruikte. */
const TEMPLATES_KEY = 'gitmx.projectTemplates';

/** Zoveel sjablonen onthoudt de wizard; het oudste valt eraf. */
const MAX_TEMPLATES = 8;

/** De sjabloon-repositories die de gebruiker eerder gebruikte, de laatste eerst. */
export function rememberedTemplates(): string[] {

  const stored = readStoredJson(TEMPLATES_KEY);

  return Array.isArray(stored) ? stored.filter((item): item is string => typeof item === 'string').slice(0, MAX_TEMPLATES) : [];
}

/** Onthoudt `source` als laatst gebruikte sjabloon-repository. */
export function rememberTemplate(source: string): void {

  const list = [source, ...rememberedTemplates().filter((item) => item !== source)].slice(0, MAX_TEMPLATES);

  writeStoredJson(TEMPLATES_KEY, list);
}

/** Een adres van een sjabloon-repository zoals de backend het aanneemt (scaffold.CheckSource); `null` als het goed is. */
export function templateSourceError(source: string): string | null {

  if (source === '') {
    return null;
  }

  return /^(https:\/\/|ssh:\/\/|git@)[A-Za-z0-9._~:/@%+=-]+$/.test(source) && !source.includes('::') ? null : 'Use an https://, ssh:// or git@ address of a repository.';
}

/**
 * Woorden in een omschrijving die op een doel wijzen. De wizard gebruikt ze om uit "wat wil je maken" in eigen woorden een doel
 * en een recept voor te stellen; de gebruiker ziet het voorstel en kiest zelf.
 */
const GOAL_WORDS: readonly (readonly [ProjectGoal, RegExp])[] = [
  [ProjectGoal.GoalDesktop, /\b(desktop|window|windows app|tray|offline app|wpf|wails|electron)\b/i],
  [ProjectGoal.GoalAPI, /\b(api|rest|service|back ?end|server|endpoint|microservice|webhook)\b/i],
  [ProjectGoal.GoalCLI, /\b(cli|command[- ]line|terminal|script|tool)\b/i],
  [ProjectGoal.GoalLibrary, /\b(library|package|sdk|module|nuget|npm package)\b/i],
  [ProjectGoal.GoalWeb, /\b(web ?app|website|site|front ?end|browser|dashboard|spa)\b/i],
];

/** Woorden die op een taal of framework wijzen, met de recepten die erbij horen, het eerste het best passend. */
const STACK_WORDS: readonly (readonly [RegExp, readonly string[]])[] = [
  [/\bangular\b/i, ['angular']],
  [/\breact\b/i, ['vite']],
  [/\b(vue|svelte|vite)\b/i, ['vite', 'wails']],
  [/\bnest(js)?\b/i, ['nest']],
  [/\b(node|typescript|javascript|ts)\b/i, ['node', 'nest', 'vite', 'angular']],
  [/\bdjango\b/i, ['django']],
  [/\bfastapi\b/i, ['fastapi']],
  [/\bpython\b/i, ['fastapi', 'uv', 'django', 'venv']],
  [/\bspring\b/i, ['spring']],
  [/\b(java|jvm|kotlin)\b/i, ['spring', 'gradle-app', 'gradle-lib']],
  [/(c#|\.net|dotnet|csharp|asp\.net)/i, ['webapi', 'wpf', 'console', 'classlib']],
  [/\bwpf\b/i, ['wpf']],
  [/\b(go|golang)\b/i, ['go', 'wails']],
  [/\bwails\b/i, ['wails']],
  [/\b(php|laravel)\b/i, ['laravel']],
];

/** Een voorstel uit een omschrijving: een doel en een recept, of `null` voor wat er niet uit te halen viel. */
export interface Suggestion {
  goal: ProjectGoal | null;
  recipe: string | null;
}

/**
 * Stelt uit een omschrijving in eigen woorden een doel en een recept voor, op woorden als "desktop", "API", "Python" of "C#". Het
 * draait in de app zelf: er gaat niets naar een AI-aanbieder.
 */
export function suggestFromText(catalog: ProjectCatalog, text: string): Suggestion {

  const goal = GOAL_WORDS.find(([, words]) => words.test(text))?.[0] ?? null;
  const candidates = STACK_WORDS.filter(([words]) => words.test(text)).flatMap(([, ids]) => ids);
  const fits = (id: string): boolean => {

    const recipe = catalog.recipes.find((item) => item.id === id);

    return recipe !== undefined && (goal === null || recipe.goals.includes(goal));
  };
  const recipe = candidates.find(fits) ?? (goal === null ? (candidates[0] ?? null) : (recipesFor(catalog, goal)[0]?.id ?? null));
  const chosen = catalog.recipes.find((item) => item.id === recipe);

  return { goal: goal ?? chosen?.goals[0] ?? null, recipe };
}

/** De Python-module of het Java-package bij een naam, zoals de backend hem maakt (scaffold.NewParams). */
export function moduleName(name: string): string {

  const module = name.toLowerCase().replace(/[-.]/g, '_');

  return /^\d/.test(module) ? `app_${module}` : module;
}

/** Een naam zoals de recepten hem aannemen (scaffold.CheckName); `null` als hij goed is. */
export function projectNameError(recipe: Recipe | null, name: string): string | null {

  if (name === '') {
    return null;
  }

  if (!/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(name)) {
    return 'Use letters, digits, dots, dashes and underscores, starting with a letter or digit.';
  }

  if (name.endsWith('.')) {
    return 'A name cannot end with a dot.';
  }

  if (recipe?.lowercaseName === true && name.toLowerCase() !== name) {
    return `${recipe.name} uses the name as a package name, which must be in lower case.`;
  }

  return null;
}

/** De bestanden die een extra schrijft, voor de boom voordat het plan van de backend er is. */
export function extraPaths(extra: string, ciPath: string): string[] {

  switch (extra) {
    case 'readme':
      return ['README.md'];
    case 'editorconfig':
      return ['.editorconfig'];
    case 'ci':
      return [ciPath];
    case 'agents':
      return ['AGENTS.md', 'CLAUDE.md'];
    case 'docker':
      return ['Dockerfile', '.dockerignore'];
    case 'devcontainer':
      return ['.devcontainer/devcontainer.json'];
    default:
      return [];
  }
}
