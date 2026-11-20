import { TestBed } from '@angular/core/testing';

import { AttentionKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { NoticeSettings } from './notice-settings';

describe('NoticeSettings', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.notices.mockResolvedValue([
      { kind: AttentionKind.AttentionAsking, enabled: true },
      { kind: AttentionKind.AttentionDone, enabled: false },
    ]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(NoticeSettings);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('input')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  it('shows every kind with its state', async () => {
    const root = await render();

    const boxes = Array.from(root.querySelectorAll('input'));
    expect(boxes.map((box) => box.checked)).toEqual([true, false]);
    expect(root.textContent).toContain('asks for permission');
  });

  it('turns a kind off in the backend', async () => {
    const root = await render();

    const box = root.querySelector('input') as HTMLInputElement;
    box.click();

    await vi.waitFor(() => expect(backend.setNotice).toHaveBeenCalledWith(AttentionKind.AttentionAsking, false));
  });
});
