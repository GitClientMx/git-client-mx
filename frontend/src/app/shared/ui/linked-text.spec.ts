import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { LinkedText } from './linked-text';

@Component({ selector: 'app-host', imports: [LinkedText], template: '<app-linked-text [text]="text" />' })
class Host {
  text = 'Fix retry (#12), see PROJ-45 and done';
}

describe('LinkedText', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.issueLinks.mockResolvedValue({ forgeUrl: 'https://forge.example/o/r/issues/{id}', trackers: [{ prefix: 'PROJ', url: 'https://jira.example/browse/{id}' }] });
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
      supported: true, found: true, number: 12, url: '', title: 'Retry on 503', body: '', state: 'open', author: 'ann',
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
