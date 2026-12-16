import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { RepositoryActivity, RequestItem } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { newestFirst } from './dossier-issues-text';
import { DossierRequests } from './dossier-requests';
import { matchesRequest, reviewAskedOf, reviewerText } from './dossier-requests-text';

function request(number: number, overrides: Partial<RequestItem> = {}): RequestItem {

  return {
    number,
    url: `https://forge.example/team/app/pulls/${number}`,
    title: `Request ${number}`,
    author: 'ruben',
    draft: false,
    head: `feature-${number}`,
    base: 'main',
    updated: '2026-12-10T10:00:00Z',
    ...overrides,
  };
}

function activity(overrides: Partial<RepositoryActivity> = {}): RepositoryActivity {

  return { supported: true, name: 'pull request', runs: [], issues: [], requests: [], reason: '', running: false, host: 'forge.example', hasToken: true, noIssues: false, ...overrides };
}

describe('DossierRequests', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(answer: RepositoryActivity): Promise<HTMLElement> {

    backend.repositoryActivity.mockResolvedValue(answer);

    const fixture = TestBed.createComponent(DossierRequests);

    await vi.waitFor(() => expect(backend.repositoryActivity).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((item) => item.textContent?.replace(/\s+/g, ' ').trim() === label || item.getAttribute('aria-label') === label);
  }

  function titles(root: HTMLElement): string[] {

    return [...root.querySelectorAll('.row__title')].map((title) => title.textContent?.trim() ?? '');
  }

  it('toont de open pull requests, de nieuwste eerst, met de branches en van wie een review gevraagd is', async () => {
    const root = await render(activity({
      requests: [
        request(4, { title: 'Old one', updated: '2026-11-01T10:00:00Z' }),
        request(9, { title: 'For me', updated: '2026-12-12T10:00:00Z', reviewers: ['Sam'], draft: true }),
        request(7, { title: 'For Anouk', reviewers: ['anouk'], head: 'tray-icon' }),
      ],
    }));

    await vi.waitFor(() => expect(titles(root)).toEqual(['For me', 'For Anouk', 'Old one']));
    expect(root.querySelector('.requests__title')?.textContent).toBe('Open pull requests');
    expect(root.querySelector('.requests__count')?.textContent).toContain('3 on forge.example');
    expect(root.querySelector('.row__meta')?.textContent?.replace(/\s+/g, ' ')).toContain('#9 · feature-9 → main · ruben · updated');
    expect(root.querySelectorAll('.row__draft').length).toBe(1);
    await vi.waitFor(() => expect([...root.querySelectorAll('.row__reviewers')].map((who) => who.textContent?.trim())).toEqual(['you', 'anouk', 'no one']));

    button(root, 'Awaiting my review · 1')?.click();
    await vi.waitFor(() => expect(titles(root)).toEqual(['For me']));

    button(root, 'All · 3')?.click();
    const filter = root.querySelector<HTMLInputElement>('.requests__filter') as HTMLInputElement;

    filter.value = 'tray';
    filter.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(titles(root)).toEqual(['For Anouk']));
  });

  it('opent een pull request in de tab Repository, met die pull request gekozen', async () => {
    const root = await render(activity({ requests: [request(12)] }));
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

    await vi.waitFor(() => expect(button(root, 'Open pull request #12 in Repository')).toBeDefined());
    button(root, 'Open pull request #12 in Repository')?.click();
    expect(navigate).toHaveBeenCalledWith(['/repository'], { queryParams: { view: 'requests', choose: 'request:12' } });

    button(root, 'Open in Repository')?.click();
    expect(navigate).toHaveBeenCalledWith(['/repository'], { queryParams: { view: 'requests' } });
  });

  it('noemt ze merge requests als de forge ze zo noemt', async () => {
    const root = await render(activity({ name: 'merge request', requests: [request(3)] }));

    await vi.waitFor(() => expect(root.querySelector('.requests__title')?.textContent).toBe('Open merge requests'));
    expect(button(root, 'Open merge request #3 in Repository')).toBeDefined();
  });

  it('zegt dat er niets open is', async () => {
    const root = await render(activity({ requests: [] }));

    await vi.waitFor(() => expect(root.querySelector('.requests__empty')?.textContent).toContain('Nothing open.'));
  });

  it('wijst terug naar alles als er van jou geen review gevraagd is', async () => {
    const root = await render(activity({ requests: [request(3), request(4)] }));

    await vi.waitFor(() => expect(button(root, 'Awaiting my review · 0')).toBeDefined());
    button(root, 'Awaiting my review · 0')?.click();
    await vi.waitFor(() => expect(root.querySelector('.requests__empty')?.textContent).toContain('No review is asked of you. 2 pull requests open in all.'));

    button(root, 'Show all')?.click();
    await vi.waitFor(() => expect(titles(root).length).toBe(2));
  });

  it('laat de melding dat de forge niet antwoordde aan de kaart met issues', async () => {
    const withIssues = await render(activity({ requests: [request(3)], reason: 'unreachable' }));

    await vi.waitFor(() => expect(titles(withIssues)).toEqual(['Request 3']));
    expect(withIssues.querySelector('.requests__stale')).toBeNull();
  });

  it('zegt zelf dat de forge niet antwoordde op een forge zonder issues', async () => {
    const root = await render(activity({ requests: [request(3)], reason: 'unreachable', noIssues: true }));

    await vi.waitFor(() => expect(root.querySelector('.requests__stale')?.textContent).toContain('forge.example did not answer.'));
  });

  it('wijst naar een token op een forge zonder issues die de app niet binnenlaat', async () => {
    const root = await render(activity({ supported: false, reason: 'no-access', noIssues: true }));
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

    await vi.waitFor(() => expect(root.querySelector('.requests__state')?.textContent).toContain('did not let the app read its pull requests'));
    button(root, 'Add a token under Credentials')?.click();
    expect(navigate).toHaveBeenCalledWith(['/settings'], { queryParams: { section: 'forges' } });
  });

  it('is er niet zonder forge', async () => {
    const none = await render(activity({ supported: false, reason: 'no-forge' }));

    expect(none.querySelector('.requests')).toBeNull();
  });

  it('is er niet als de kaart met issues al naar een token wijst', async () => {
    const root = await render(activity({ supported: false, reason: 'no-access' }));

    expect(root.querySelector('.requests')).toBeNull();
  });
});

describe('dossier-requests-text', () => {
  it('sorteert, filtert en zegt van wie een review gevraagd is', () => {
    expect(newestFirst([request(1, { updated: 'nooit' }), request(2, { updated: '2026-12-01T00:00:00Z' })]).map((item) => item.number)).toEqual([2, 1]);
    expect(matchesRequest(request(1204, { title: 'Snapshots' }), '#120')).toBe(true);
    expect(matchesRequest(request(1204, { title: 'Snapshots' }), 'snap')).toBe(true);
    expect(matchesRequest(request(1204, { author: 'anouk' }), 'Anouk')).toBe(true);
    expect(matchesRequest(request(1204, { head: 'agent/tray' }), 'tray')).toBe(true);
    expect(matchesRequest(request(1204), 'tray')).toBe(false);
    expect(reviewAskedOf(request(1, { reviewers: ['Martijn'] }), 'martijn')).toBe(true);
    expect(reviewAskedOf(request(1, { reviewers: ['Martijn'] }), '')).toBe(false);
    expect(reviewerText(request(1, { reviewers: ['anouk', 'Martijn'] }), 'martijn')).toBe('you, anouk');
    expect(reviewerText(request(1), 'martijn')).toBe('');
  });
});
