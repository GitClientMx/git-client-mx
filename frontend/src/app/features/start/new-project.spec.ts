import { ProjectGoal } from '../../core/wails/backend';
import { PROJECT_CATALOG } from '../../testing/fake-project';
import { extraPaths, extrasFor, moduleName, projectNameError, recipesFor, rememberTemplate, rememberedTemplates, suggestFromText, templateSourceError } from './new-project';

describe('new-project', () => {
  it('filtert de recepten op doel', () => {
    expect(recipesFor(PROJECT_CATALOG, ProjectGoal.GoalDesktop).map((recipe) => recipe.id)).toEqual(['wails']);
    expect(recipesFor(PROJECT_CATALOG, 'all')).toHaveLength(4);
  });

  it('stelt een doel en een recept voor uit een omschrijving', () => {
    expect(suggestFromText(PROJECT_CATALOG, 'a REST API in Python')).toEqual({ goal: ProjectGoal.GoalAPI, recipe: 'fastapi' });
    expect(suggestFromText(PROJECT_CATALOG, 'a desktop app')).toEqual({ goal: ProjectGoal.GoalDesktop, recipe: 'wails' });
    expect(suggestFromText(PROJECT_CATALOG, 'something with golang')).toEqual({ goal: ProjectGoal.GoalDesktop, recipe: 'wails' });
    expect(suggestFromText(PROJECT_CATALOG, 'een gedicht')).toEqual({ goal: null, recipe: null });
  });

  it('maakt de modulenaam zoals de backend', () => {
    expect(moduleName('My-App.2')).toBe('my_app_2');
    expect(moduleName('2fast')).toBe('app_2fast');
  });

  it('controleert de naam zoals de backend', () => {
    const fastapi = PROJECT_CATALOG.recipes[1];

    expect(projectNameError(fastapi, 'orders')).toBeNull();
    expect(projectNameError(fastapi, 'Orders')).toContain('lower case');
    expect(projectNameError(null, 'a b')).toContain('letters, digits');
    expect(projectNameError(null, 'name.')).toContain('dot');
    expect(projectNameError(null, '')).toBeNull();
  });

  it('noemt de bestanden van een extra', () => {
    expect(extraPaths('ci', '.gitlab-ci.yml')).toEqual(['.gitlab-ci.yml']);
    expect(extraPaths('agents', '')).toEqual(['AGENTS.md', 'CLAUDE.md']);
    expect(extraPaths('unknown', '')).toEqual([]);
  });

  it('biedt alleen de extra bestanden die bij een recept passen', () => {
    const [wails, fastapi, , template] = PROJECT_CATALOG.recipes;

    expect(extrasFor(PROJECT_CATALOG, wails).map((extra) => extra.id)).toEqual(['readme', 'ci']);
    expect(extrasFor(PROJECT_CATALOG, fastapi).map((extra) => extra.id)).toEqual(['readme', 'ci', 'docker']);
    expect(extrasFor(PROJECT_CATALOG, template).map((extra) => extra.id)).toEqual(['readme']);
  });

  it('controleert het adres van een sjabloon zoals de backend', () => {
    expect(templateSourceError('https://codeberg.org/team/t.git')).toBeNull();
    expect(templateSourceError('git@codeberg.org:team/t.git')).toBeNull();
    expect(templateSourceError('ext::sh -c calc')).not.toBeNull();
    expect(templateSourceError('https://host/a b')).not.toBeNull();
    expect(templateSourceError('')).toBeNull();
  });

  it('onthoudt de laatst gebruikte sjablonen, zonder dubbele', () => {
    localStorage.clear();
    rememberTemplate('https://a.example/x.git');
    rememberTemplate('https://b.example/y.git');
    rememberTemplate('https://a.example/x.git');

    expect(rememberedTemplates()).toEqual(['https://a.example/x.git', 'https://b.example/y.git']);
  });
});
