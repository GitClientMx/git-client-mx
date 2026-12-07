import { DIALOG_DATA, DialogRef } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { PackageCheckName, PackageEcosystem, PackageFacts, PackageScripts, PackageStatus } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { PackageCheckDialog } from './package-check-dialog';
import { factLines, factTone } from './package-check-text';

function name(patch: Partial<PackageCheckName>): PackageCheckName {

  return {
    ecosystem: PackageEcosystem.NPM,
    name: 'left-pad',
    file: 'package.json',
    direct: true,
    hosts: ['registry.npmjs.org', 'api.npmjs.org'],
    withheld: '',
    scoped: false,
    ...patch,
  };
}

function facts(patch: Partial<PackageFacts> = {}): PackageFacts {

  return {
    status: PackageStatus.StatusFound,
    error: '',
    created: null,
    latest: '',
    latestAt: null,
    downloads: null,
    downloadsPeriod: '',
    scripts: PackageScripts.ScriptsUnknown,
    scriptsNote: '',
    ...patch,
  };
}

describe('factLines', () => {
  const now = new Date('2026-12-07T00:00:00Z');

  it('says what the registry does not tell', () => {
    expect(factLines(facts(), now)).toEqual(['First published: unknown', 'Latest version: unknown', 'Downloads: unknown', 'Install scripts: unknown']);
  });

  it('marks a package that is very new or missing', () => {
    const young = facts({ created: new Date('2026-12-01T00:00:00Z') });

    expect(factLines(young, now)[0]).toBe('First published 2026-12-01, 6 days ago (very new)');
    expect(factTone(young, now)).toBe('bad');
    expect(factTone(facts({ status: PackageStatus.StatusMissing }), now)).toBe('bad');
    expect(factTone(facts(), now)).toBe('plain');
  });
});

describe('PackageCheckDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.packageCheckPlan.mockResolvedValue({
      merge: 'abc',
      omitted: 0,
      names: [name({}), name({ name: '@open/kit', scoped: true }), name({ name: '@acme/ui', hosts: [], withheld: 'another registry is set in .npmrc' })],
    });
    backend.packageFacts.mockResolvedValue(facts({ status: PackageStatus.StatusMissing }));
    TestBed.configureTestingModule({
      providers: [
        provideFakeBackend(backend),
        { provide: DIALOG_DATA, useValue: { root: '/r', path: '/w/one', branch: 'agent/one' } },
        { provide: DialogRef, useValue: { close: vi.fn() } },
      ],
    });
  });

  it('sends nothing before the user agrees, and then only what is ticked', async () => {
    const fixture = TestBed.createComponent(PackageCheckDialog);

    await fixture.whenStable();

    const element = fixture.nativeElement as HTMLElement;

    expect(element.textContent).toContain('registry.npmjs.org and api.npmjs.org');
    expect(element.textContent).toContain('Not sent: another registry is set in .npmrc.');
    expect(backend.packageFacts).not.toHaveBeenCalled();

    const send = [...element.querySelectorAll('button')].find((button) => button.textContent?.includes('Send 1 name'));

    send?.click();
    await fixture.whenStable();

    expect(backend.packageFacts.mock.calls).toEqual([['/w/one', 'abc', PackageEcosystem.NPM, 'left-pad']]);
    expect(element.textContent).toContain('Not found in the public registry');
  });
});
