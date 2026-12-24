import { ProjectCatalog, ProjectGoal, ProjectPlan, ProjectRequest, Recipe } from '../core/wails/backend';

function recipe(overrides: Partial<Recipe> & Pick<Recipe, 'id' | 'name'>): Recipe {

  return {
    language: 'Go',
    summary: 'A test recipe.',
    goals: [ProjectGoal.GoalCLI],
    family: 'go' as Recipe['family'],
    tools: ['go'],
    choiceLabel: '',
    choices: [],
    tests: 'go test',
    lint: 'go vet',
    createsFolder: false,
    lowercaseName: false,
    preview: ['go.mod', 'main.go'],
    container: true,
    needsSource: false,
    onlyExtras: [],
    ...overrides,
  };
}

/** Een kleine catalogus voor de wizard New project: een desktop-, een Python- en een Go-recept. */
export const PROJECT_CATALOG: ProjectCatalog = {
  goals: [ProjectGoal.GoalDesktop, ProjectGoal.GoalWeb, ProjectGoal.GoalAPI, ProjectGoal.GoalCLI, ProjectGoal.GoalLibrary],
  recipes: [
    recipe({
      id: 'wails',
      name: 'Wails 3',
      language: 'Go · TypeScript',
      goals: [ProjectGoal.GoalDesktop],
      tools: ['go', 'wails3'],
      choiceLabel: 'Front end',
      choices: [{ id: 'vue', label: 'Vue + TypeScript' }, { id: 'react', label: 'React + TypeScript' }],
      createsFolder: true,
      container: false,
      preview: ['main.go', 'frontend/'],
    }),
    recipe({
      id: 'fastapi',
      name: 'FastAPI',
      language: 'Python',
      goals: [ProjectGoal.GoalAPI],
      family: 'python' as Recipe['family'],
      tools: ['uv'],
      lowercaseName: true,
      preview: ['pyproject.toml', 'main.py'],
    }),
    recipe({ id: 'go', name: 'Go module', goals: [ProjectGoal.GoalCLI, ProjectGoal.GoalAPI, ProjectGoal.GoalLibrary] }),
    recipe({
      id: 'template',
      name: 'From a template repository',
      language: 'Any',
      goals: [ProjectGoal.GoalCLI, ProjectGoal.GoalAPI],
      tools: ['go'],
      needsSource: true,
      onlyExtras: ['readme'],
      container: false,
      preview: ['(the files of the template)'],
    }),
  ],
  tools: [
    { id: 'go', name: 'Go', probe: 'go version', install: 'winget install GoLang.Go' },
    { id: 'wails3', name: 'Wails 3', probe: 'wails3 version', install: 'go install wails3' },
    { id: 'uv', name: 'uv', probe: 'uv --version', install: 'winget install astral-sh.uv' },
  ],
  extras: [
    { id: 'readme', label: 'README', description: 'How to build', default: true },
    { id: 'ci', label: 'CI pipeline', description: 'Build and test', default: true },
    { id: 'docker', label: 'Dockerfile', description: 'A container', default: false },
  ],
  forges: [
    { id: 'forgejo', name: 'Forgejo', path: '.forgejo/workflows/ci.yml' },
    { id: 'gitlab', name: 'GitLab', path: '.gitlab-ci.yml' },
  ],
};

/** Het plan dat de nep-backend bij `request` geeft: drie stappen en een boom. */
export function projectPlan(request: ProjectRequest): ProjectPlan {

  const dest = `${request.parent}\\${request.name}`;

  return {
    dest,
    steps: [
      { kind: 'generate' as ProjectPlan['steps'][number]['kind'], title: 'Run uv', command: `uv init --name ${request.name}`, dir: dest },
      { kind: 'git-init' as ProjectPlan['steps'][number]['kind'], title: 'Start the repository', command: 'git init -b main', dir: dest },
      { kind: 'commit' as ProjectPlan['steps'][number]['kind'], title: 'Make the first commit', command: 'git commit -m "Start"', dir: dest },
    ],
    tree: [{ path: 'pyproject.toml', app: false }, { path: 'README.md', app: true }],
  };
}
