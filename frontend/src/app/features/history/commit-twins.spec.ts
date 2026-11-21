import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { CommitTwins, twinWhere } from './commit-twins';

describe('Tweeling van een commit', () => {
  it('zegt waar een tweeling staat', () => {
    expect(twinWhere({ hash: 'a'.repeat(40), subject: 's', refs: ['main', 'origin/main'] })).toBe('on main, origin/main');
    expect(twinWhere({ hash: 'a'.repeat(40), subject: 's', refs: [] })).toBe('on no branch');
  });

  it('toont niets zonder tweeling, en een link naar de tweeling als die er is', async () => {
    const backend = createFakeBackend();

    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(CommitTwins);
    const element = fixture.nativeElement as HTMLElement;
    const picked: string[] = [];

    fixture.componentInstance.selectCommit.subscribe((hash) => picked.push(hash));
    fixture.componentRef.setInput('hash', 'b'.repeat(40));
    await fixture.whenStable();
    expect(element.textContent?.trim()).toBe('');
    expect(backend.commitTwins).toHaveBeenCalledWith(REPOSITORY.root, 'b'.repeat(40));

    backend.commitTwins.mockResolvedValue([{ hash: 'c'.repeat(40), subject: 'Fix the thing', refs: ['main'] }]);
    fixture.componentRef.setInput('hash', 'd'.repeat(40));
    await vi.waitFor(() => expect(element.querySelector('.twins__link')).not.toBeNull());
    expect(element.textContent).toContain('on main');
    expect(element.textContent).toContain('Fix the thing');

    element.querySelector<HTMLButtonElement>('.twins__link')?.click();
    expect(picked).toEqual(['c'.repeat(40)]);
  });
});
