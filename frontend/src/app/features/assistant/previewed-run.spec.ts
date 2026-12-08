import { Dialog } from '@angular/cdk/dialog';

import { Backend, PromptPreview } from '../../core/wails/backend';
import { PreviewedRun } from './previewed-run';

const PREVIEW = { confirm: false, prompt: { id: 'p1' } } as PromptPreview;

describe('PreviewedRun', () => {
  const discardPreview = vi.fn().mockResolvedValue(undefined);
  const run = new PreviewedRun({ discardPreview } as unknown as Backend, {} as Dialog);

  it('verstuurt niets meer als er tijdens het bouwen van de preview gestopt is', async () => {
    const send = vi.fn();
    let build: (preview: PromptPreview) => void = () => undefined;
    const answer = run.run({ root: '/r', preview: () => new Promise<PromptPreview>((resolve) => (build = resolve)), send });

    run.stop();
    build(PREVIEW);

    await expect(answer).resolves.toBeNull();
    expect(send).not.toHaveBeenCalled();
    expect(discardPreview).toHaveBeenCalledWith('p1');
    expect(run.running()).toBe(false);
  });

  it('annuleert wat al verstuurd is', async () => {
    const cancel = vi.fn();
    const answer = run.run({ root: '/r', preview: () => Promise.resolve(PREVIEW), send: () => ({ result: new Promise<string>(() => undefined), cancel }) });

    await vi.waitFor(() => expect(run.running()).toBe(true));
    await Promise.resolve();
    run.stop();

    expect(cancel).toHaveBeenCalled();
    void answer;
  });
});
