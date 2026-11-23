import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { Story } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { showStory } from './story-dialog';
import { storyText } from './story-text';

const FIRST = 'a1b2c3d4'.repeat(5);
const SECOND = 'e5f6a7b8'.repeat(5);

const STORY: Story = {
  sentences: [
    { text: 'It started as a small script.', sources: [{ hash: FIRST, subject: 'Add script', author: 'Ann', date: new Date('2026-01-01T10:00:00Z'), note: '' }] },
    { text: 'It was rewritten in March.', sources: [{ hash: SECOND, subject: 'Rewrite', author: 'Bo', date: new Date('2026-03-01T10:00:00Z'), note: '' }] },
  ],
};

describe('StoryDialog', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.sendStory.mockReturnValue(operation(STORY));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function open(): Promise<HTMLElement> {

    void showStory(TestBed.inject(Dialog), { title: 'src/a.ts', path: 'src/a.ts', rev: FIRST, base: '' });

    return vi.waitFor(() => {
      const found = document.querySelector<HTMLElement>('.story');

      expect(found?.textContent).toContain('Tell the story');

      return found as HTMLElement;
    });
  }

  function button(root: HTMLElement, label: string): HTMLButtonElement {

    const found = Array.from(root.querySelectorAll('button')).find((item) => item.textContent?.trim() === label);

    expect(found).toBeDefined();

    return found as HTMLButtonElement;
  }

  it('bouwt de preview van het bestand en toont de zinnen met hun commits', async () => {
    const root = await open();

    button(root, 'Tell the story').click();
    await vi.waitFor(() => expect(root.querySelector('.story__sentences')).not.toBeNull());

    expect(backend.previewStory).toHaveBeenCalledWith(REPOSITORY.root, 'src/a.ts', FIRST, '');
    expect(backend.sendStory).toHaveBeenCalledWith(REPOSITORY.root, 'p2', []);
    expect(root.querySelectorAll('.story__sentence')).toHaveLength(2);
    expect(root.querySelector('.story__source')?.textContent).toBe('a1b2c3d');
  });

  it('toont eerst wat er verstuurd wordt als de repository dat vraagt, en verstuurt niets bij Cancel', async () => {
    backend.previewStory.mockResolvedValue({
      prompt: { id: 'p9', function: 'story', label: 'story', model: 'm', provider: 'claude', destination: 'api.anthropic.com', remote: false, system: 'Tell.', parts: [] },
      confirm: true,
    });
    const root = await open();

    button(root, 'Tell the story').click();
    await vi.waitFor(() => expect(document.querySelector('.sent')).not.toBeNull());
    expect(backend.sendStory).not.toHaveBeenCalled();

    const cancel = Array.from(document.querySelectorAll<HTMLButtonElement>('.sent button')).find((item) => item.textContent?.trim() === 'Cancel');

    cancel?.click();
    await vi.waitFor(() => expect(backend.discardPreview).toHaveBeenCalledWith('p9'));
    expect(backend.sendStory).not.toHaveBeenCalled();
  });

  it('zegt in gewone woorden dat er geen commits waren, en toont dan geen verhaal', async () => {
    backend.previewStory.mockRejectedValue(new AppError('assistant_no_story_commits', ''));
    const root = await open();

    button(root, 'Tell the story').click();

    await vi.waitFor(() => expect(root.querySelector('.dialog__error')?.textContent).toContain('no commits to tell a story about'));
    expect(root.querySelector('.story__sentences')).toBeNull();
  });

  it('zegt bij een verhaal zonder geldige bron dat het wegviel, en dat opnieuw kan', async () => {
    backend.sendStory.mockReturnValue(operation(STORY, new AppError('assistant_no_sources', '')));
    const root = await open();

    button(root, 'Tell the story').click();

    await vi.waitFor(() => expect(root.querySelector('.dialog__error')?.textContent).toContain("Claude's story named no commit from the list"));
    expect(root.querySelector('.dialog__error')?.textContent).not.toContain('asking in other words');
  });

  it('opent een bron in Historie en sluit de dialoog', async () => {
    const select = vi.spyOn(TestBed.inject(HistoryStore), 'select').mockResolvedValue(undefined);

    vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const root = await open();

    button(root, 'Tell the story').click();
    await vi.waitFor(() => expect(root.querySelector('.story__source')).not.toBeNull());
    root.querySelector<HTMLButtonElement>('.story__source')?.click();

    await vi.waitFor(() => expect(select).toHaveBeenCalledWith(FIRST));
    await vi.waitFor(() => expect(document.querySelector('.story')).toBeNull());
  });
});

describe('storyText', () => {
  it('zet elke zin met zijn korte hashes op een regel', () => {
    expect(storyText(STORY)).toBe('It started as a small script. (a1b2c3d)\nIt was rewritten in March. (e5f6a7b)');
  });
});
