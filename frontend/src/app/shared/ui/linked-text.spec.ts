import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { IssueTracker } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { LinkedText } from './linked-text';

@Component({ selector: 'app-host', imports: [LinkedText], template: '<app-linked-text [text]="text" />' })
class Host {
  text = 'Fix retry (#12), see PROJ-45 and done';
}

/** Een tracker zonder API-koppeling, tenzij `kind` is gezet. */
function tracker(prefix: string, url: string, kind = ''): IssueTracker {

  return { prefix, url, kind, base: '', email: '', allowPrivate: false, key: '', hasKey: false };
}

describe('LinkedText', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.issueLinks.mockResolvedValue({ forgeUrl: 'https://forge.example/o/r/issues/{id}', trackers: [tracker('PROJ', 'https://jira.example/browse/{id}')] });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  it('maakt #12 en PROJ-45 links, en laat de rest van de tekst precies zoals hij was', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('a.issue-link').length).toBe(2));

    expect(Array.from(root.querySelectorAll('a.issue-link')).map((a) => a.getAttribute('href'))).toEqual([
      'https://forge.example/o/r/issues/12',
      'https://jira.example/browse/PROJ-45',
    ]);
    expect(root.textContent?.replace(/\s+/g, ' ').trim()).toBe('Fix retry (#12), see PROJ-45 and done');
    expect(root.textContent).not.toContain('( #12');
  });

  it('opent de link in de browser en laat de app niet wegnavigeren', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('a.issue-link')).not.toBeNull());

    const event = new MouseEvent('click', { bubbles: true, cancelable: true });

    root.querySelector('a.issue-link')?.dispatchEvent(event);

    expect(event.defaultPrevented).toBe(true);
    expect(backend.openUrl).toHaveBeenCalledWith('https://forge.example/o/r/issues/12');
  });

  it('is gewone tekst zolang er geen forge en geen trackers zijn', async () => {
    backend.issueLinks.mockResolvedValue({ forgeUrl: '', trackers: [] });
    const root = await render();

    await vi.waitFor(() => expect(backend.issueLinks).toHaveBeenCalled());

    expect(root.querySelector('a')).toBeNull();
    expect(root.textContent?.trim()).toBe('Fix retry (#12), see PROJ-45 and done');
  });

  it('toont de titel en de stand van #12 in de tooltip zodra de muis erop komt, en vraagt het één keer', async () => {
    backend.issueDetails.mockResolvedValue({
      supported: true, found: true, number: 12, url: '', title: 'Retry on 503', body: '', state: 'open', author: 'ann', key: '', status: '', hidden: false,
    });
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('a.issue-link')).not.toBeNull());
    const link = root.querySelector('a.issue-link') as HTMLAnchorElement;

    expect(link.title).toBe('Open #12 in the browser');

    link.dispatchEvent(new MouseEvent('mouseenter'));
    link.dispatchEvent(new MouseEvent('mouseenter'));
    await vi.waitFor(() => expect(link.title).toBe('#12 Retry on 503 (open)'));

    expect(backend.issueDetails).toHaveBeenCalledTimes(1);
    expect(backend.issueDetails).toHaveBeenCalledWith(REPOSITORY.root, 12);
  });

  it('toont de titel en de stand van PROJ-45 uit de tracker als die een API-koppeling heeft', async () => {
    backend.issueLinks.mockResolvedValue({ forgeUrl: '', trackers: [tracker('PROJ', 'https://jira.example/browse/{id}', 'jira-cloud')] });
    backend.trackerDetails.mockResolvedValue({
      supported: true, found: true, number: 0, url: '', title: 'Fix the login', body: '', state: 'open', author: '', key: 'PROJ-45', status: 'In Progress', hidden: false,
    });
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('a.issue-link')).not.toBeNull());
    const link = root.querySelector('a.issue-link') as HTMLAnchorElement;

    link.dispatchEvent(new MouseEvent('mouseenter'));
    link.dispatchEvent(new MouseEvent('mouseenter'));
    await vi.waitFor(() => expect(link.title).toBe('PROJ-45 Fix the login (In Progress)'));

    expect(backend.trackerDetails).toHaveBeenCalledTimes(1);
    expect(backend.trackerDetails).toHaveBeenCalledWith(REPOSITORY.root, 'PROJ-45');
  });

  it('houdt de gewone tooltip als de tracker de issue weigert', async () => {
    backend.issueLinks.mockResolvedValue({ forgeUrl: '', trackers: [tracker('PROJ', 'https://jira.example/browse/{id}', 'linear')] });
    backend.trackerDetails.mockRejectedValue(new AppError('forge_no_access', ''));
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('a.issue-link')).not.toBeNull());
    const link = root.querySelector('a.issue-link') as HTMLAnchorElement;

    link.dispatchEvent(new MouseEvent('mouseenter'));
    await vi.waitFor(() => expect(backend.trackerDetails).toHaveBeenCalled());

    expect(link.title).toBe('Open PROJ-45 in the browser');
  });

  it('houdt de gewone tooltip als de forge de issue niet kan lezen, en vraagt niets voor een tracker', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('a.issue-link').length).toBe(2));
    const [forgeLink, trackerLink] = Array.from(root.querySelectorAll<HTMLAnchorElement>('a.issue-link'));

    forgeLink.dispatchEvent(new MouseEvent('mouseenter'));
    trackerLink.dispatchEvent(new MouseEvent('mouseenter'));
    await vi.waitFor(() => expect(backend.issueDetails).toHaveBeenCalled());

    expect(forgeLink.title).toBe('Open #12 in the browser');
    expect(trackerLink.title).toBe('Open PROJ-45 in the browser');
    expect(backend.issueDetails).toHaveBeenCalledTimes(1);
  });
});
