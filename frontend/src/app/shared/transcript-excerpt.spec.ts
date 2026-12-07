import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend } from '../testing/fake-backend';
import { TranscriptExcerptView } from './transcript-excerpt';

describe('TranscriptExcerptView', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  it('toont het gesprek als platte tekst en wist de kopie', async () => {
    backend.transcriptExcerpt.mockResolvedValue({ commit: 'abc', time: new Date(0), shortened: false, turns: [{ role: 'you', text: '<img src=x>' }] });

    const fixture = TestBed.createComponent(TranscriptExcerptView);

    fixture.componentRef.setInput('root', '/repo');
    fixture.componentRef.setInput('hash', 'abc');

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.turn')?.textContent).toContain('<img src=x>'));
    expect(root.querySelector('img')).toBeNull();

    root.querySelector('button')?.click();
    await vi.waitFor(() => expect(root.querySelector('details')).toBeNull());
    expect(backend.deleteTranscriptExcerpt).toHaveBeenCalledWith('abc');
  });
});
