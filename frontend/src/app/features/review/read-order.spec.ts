import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { AssistantStore } from '../../core/state/assistant-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind, ReadEntry, ReadGroup } from '../../core/wails/backend';
import { assistantStatus, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { ReadOrderList } from './read-order';
import { readSections, readSummary } from './read-order-text';

@Component({
  selector: 'app-open-host',
  imports: [ReadOrderList],
  template: '<app-read-order branch="agent/one" [source]="{ kind: \'range\', base: \'b\', head: \'h\' }" [openable]="true" selected="b.go" (openFile)="opened = $event" />',
})
class OpenHost {
  opened = '';
}

@Component({
  selector: 'app-host',
  imports: [ReadOrderList],
  template: '<app-read-order branch="agent/one" [source]="{ kind: \'range\', base: \'b\', head: \'h\' }" />',
})
class Host {}

function entry(path: string, group: ReadGroup, overrides: Partial<ReadEntry> = {}): ReadEntry {

  return { path, origPath: '', change: ChangeKind.ChangeModified, group, added: 4, deleted: 1, binary: false, blob: 'a'.repeat(40), read: false, changed: false, ...overrides };
}

const ENTRIES = [
  entry('a.go', ReadGroup.ReadProduction, { read: true }),
  entry('b.go', ReadGroup.ReadProduction, { changed: true }),
  entry('b_test.go', ReadGroup.ReadTest),
  entry('go.sum', ReadGroup.ReadLockfile),
];

describe('read order text', () => {
  it('groepeert in de volgorde van lezen en laat lege groepen weg', () => {
    expect(readSections(ENTRIES, false).map((s) => s.label)).toEqual(['Production code', 'Tests', 'Lockfiles']);
  });

  it('toont met "Only unread" alleen wat nog gelezen moet worden', () => {
    expect(readSections(ENTRIES, true).flatMap((s) => s.entries.map((e) => e.path))).toEqual(['b.go', 'b_test.go', 'go.sum']);
  });

  it('vat samen hoeveel er nog te lezen is en wat er veranderde', () => {
    expect(readSummary({ entries: ENTRIES, unread: 3 })).toBe('3 of 4 files still to read, 1 changed since you read it');
    expect(readSummary({ entries: [ENTRIES[0]], unread: 0 })).toBe('All 1 file read');
  });
});

describe('ReadOrderList', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.readOrderOfRange.mockResolvedValue({ entries: ENTRIES, unread: 3 });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.read__list')).not.toBeNull());

    return root;
  }

  it('toont de bestanden in volgorde, met wat sinds je lezing veranderde', async () => {
    const root = await render();

    expect(backend.readOrderOfRange).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', 'b', 'h');
    expect([...root.querySelectorAll('.read__name')].map((e) => e.textContent)).toEqual(['a.go', 'b.go', 'b_test.go', 'go.sum']);
    expect(root.querySelectorAll('.read__changed')).toHaveLength(1);
    expect(root.querySelector('.read__stat')?.textContent).toBe('+4 −1');
  });

  it('onthoudt een vinkje bij de versie die je zag', async () => {
    const root = await render();
    const boxes = root.querySelectorAll<HTMLInputElement>('.read__file input');

    boxes[2].click();

    await vi.waitFor(() => expect(backend.setFileRead).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', 'b_test.go', 'a'.repeat(40), true));
    await vi.waitFor(() => expect(root.querySelector('.read__line')?.textContent).toContain('2 of 4 files still to read'));
  });

  it('vraagt Claude waarom de bestanden erbij zitten en toont de zin naast de naam', async () => {
    backend.sendFileReasons.mockResolvedValue({ reasons: [{ file: 'b.go', why: 'Adds the limiter.' }, { file: 'nergens.go', why: 'verzonnen' }] });
    backend.assistantStatus.mockResolvedValue(assistantStatus({ hasKey: true }));
    await TestBed.inject(AssistantStore).loadStatus();

    const root = await render();
    const ask = [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Why are these here?')) as HTMLButtonElement;

    ask.click();

    await vi.waitFor(() => expect(root.querySelector('.read__why')?.textContent).toContain('Adds the limiter.'));
    expect(backend.previewFileReasons).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', 'b', 'h', true);
    expect(backend.sendFileReasons).toHaveBeenCalledWith(REPOSITORY.root, 'p2', []);
    expect(root.querySelectorAll('.read__why')).toHaveLength(1);
  });

  it('laat een bestandsnaam zonder diffpaneel gewone tekst blijven', async () => {
    const root = await render();

    expect(root.querySelectorAll('button.read__name')).toHaveLength(0);
    expect(root.querySelectorAll('.read__file--selected')).toHaveLength(0);
  });

  it('geeft het gekozen bestand door en markeert het bestand waarvan de diff openstaat', async () => {
    const fixture = TestBed.createComponent(OpenHost);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.read__list')).not.toBeNull());

    expect(root.querySelector('.read__file--selected')?.getAttribute('data-path')).toBe('b.go');

    root.querySelector<HTMLButtonElement>('[data-path="b_test.go"] .read__name')?.click();

    expect(fixture.componentInstance.opened).toBe('b_test.go');
  });

  it('markeert alles als gelezen, pas na een tweede klik', async () => {
    const root = await render();
    const button = [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('All read')) as HTMLButtonElement;

    button.click();
    await vi.waitFor(() => expect(button.textContent).toContain('Mark all 3 as read?'));
    expect(backend.setFileRead).not.toHaveBeenCalled();

    button.click();

    await vi.waitFor(() => expect(backend.setFileRead).toHaveBeenCalledTimes(3));
    expect(backend.setFileRead).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', 'go.sum', 'a'.repeat(40), true);
    await vi.waitFor(() => expect(root.querySelector('.read__line')?.textContent).toContain('All 4 files read'));
  });
});
