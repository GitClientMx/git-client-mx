import { TestBed } from '@angular/core/testing';

import { CommitStore } from '../../core/state/commit-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';

describe('Sign off', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    localStorage.clear();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  it('staat uit, en dan gaat een commit zoals altijd', async () => {
    const store = TestBed.inject(CommitStore);

    expect(store.signoff()).toBe(false);
    await store.commit('Bericht', false);

    expect(backend.commit).toHaveBeenCalledWith(REPOSITORY.root, 'Bericht', false);
    expect(backend.commitSignedOff).not.toHaveBeenCalled();
  });

  it('wordt per repository bewaard en gaat mee met de commit', async () => {
    const store = TestBed.inject(CommitStore);
    const author = { name: 'Mede', email: 'mede@example.com', commits: 0 };

    store.setSignoff(true);
    expect(store.signoff()).toBe(true);
    await store.commit('Bericht', true, true, [author]);

    expect(backend.commitSignedOff).toHaveBeenCalledWith(REPOSITORY.root, 'Bericht', true, true, [author]);
    expect(localStorage.getItem(`commit-signoff:${REPOSITORY.root}`)).toBe('true');
  });
});
