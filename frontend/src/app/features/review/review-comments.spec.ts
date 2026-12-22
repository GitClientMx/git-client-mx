import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, localStatus, localThread, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { ReviewComments } from './review-comments';

describe('ReviewComments', () => {
  let backend: FakeBackend;
  let reviews: ReviewComments;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.localReviewThreads.mockResolvedValue([localThread()]);
    backend.localReviewStatuses.mockResolvedValue([localStatus()]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    reviews = TestBed.inject(ReviewComments);
  });

  it('deelt één ophaalronde tussen wie tegelijk om dezelfde branch vraagt', async () => {
    const [first, second] = await Promise.all([reviews.threads(REPOSITORY.root, 'agent/one'), reviews.threads(REPOSITORY.root, 'agent/one')]);

    expect(first).toBe(second);
    expect(backend.localReviewThreads).toHaveBeenCalledTimes(1);

    await Promise.all([reviews.statuses(REPOSITORY.root, 'agent/one'), reviews.statuses(REPOSITORY.root, 'agent/one')]);
    expect(backend.localReviewStatuses).toHaveBeenCalledTimes(1);
  });

  it('haalt een andere branch apart op', async () => {
    await Promise.all([reviews.threads(REPOSITORY.root, 'agent/one'), reviews.threads(REPOSITORY.root, 'agent/two')]);

    expect(backend.localReviewThreads).toHaveBeenCalledTimes(2);
  });

  it('haalt na een wijziging vers op, ook als er nog een ronde loopt', async () => {
    const running = reviews.threads(REPOSITORY.root, 'agent/one');

    reviews.changed();
    await Promise.all([running, reviews.threads(REPOSITORY.root, 'agent/one')]);

    expect(backend.localReviewThreads).toHaveBeenCalledTimes(2);
  });

  it('haalt opnieuw op als de vorige ronde klaar is', async () => {
    await reviews.threads(REPOSITORY.root, 'agent/one');
    await reviews.threads(REPOSITORY.root, 'agent/one');

    expect(backend.localReviewThreads).toHaveBeenCalledTimes(2);
  });

  it('geeft een fout door en houdt hem niet vast', async () => {
    backend.localReviewThreads.mockRejectedValueOnce(new Error('weg'));

    await expect(reviews.threads(REPOSITORY.root, 'agent/one')).rejects.toThrow('weg');
    await expect(reviews.threads(REPOSITORY.root, 'agent/one')).resolves.toHaveLength(1);
  });
});
