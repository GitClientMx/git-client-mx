import { ApplicationRef } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { PartialWait } from './partial-wait';

/** Zo kort dat een test niet merkbaar wacht, en lang genoeg om er voor de tijd een controle tussen te zetten. */
const DELAY = 60;

describe('PartialWait', () => {
  let backend: FakeBackend;
  let fixture: ComponentFixture<PartialWait>;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open('C:\\code\\repo');
  });

  async function start(active: boolean): Promise<void> {

    fixture = TestBed.createComponent(PartialWait);
    fixture.componentRef.setInput('active', active);
    fixture.componentRef.setInput('delay', DELAY);
    await TestBed.inject(ApplicationRef).whenStable();
  }

  async function setActive(active: boolean): Promise<void> {

    fixture.componentRef.setInput('active', active);
    await TestBed.inject(ApplicationRef).whenStable();
  }

  async function wait(ms: number): Promise<void> {

    await new Promise((resolve) => setTimeout(resolve, ms));
    await TestBed.inject(ApplicationRef).whenStable();
  }

  function text(): string {

    return (fixture.nativeElement as HTMLElement).textContent?.trim() ?? '';
  }

  it('explains the wait of a partial clone once it takes a while, as waiting and not as an error', async () => {
    backend.isPartialClone.mockResolvedValue(true);
    await start(true);

    await wait(DELAY / 3);

    expect(text()).toBe('');

    await wait(DELAY);

    expect(backend.isPartialClone).toHaveBeenCalledWith(TestBed.inject(RepositoryStore).repository()?.root);
    expect(text()).toContain('partial clone');
    expect(text()).toContain('This can take a moment');
    expect((fixture.nativeElement as HTMLElement).querySelector('[role="status"]')).not.toBeNull();
  });

  it('says nothing in a normal repository', async () => {
    await start(true);

    await wait(DELAY * 2);

    expect(backend.isPartialClone).toHaveBeenCalled();
    expect(text()).toBe('');
  });

  it('says nothing when the view is quick, and drops the text when it is done', async () => {
    backend.isPartialClone.mockResolvedValue(true);
    await start(true);
    await setActive(false);
    await wait(DELAY * 2);

    expect(backend.isPartialClone).not.toHaveBeenCalled();

    await setActive(true);
    await wait(DELAY * 2);

    expect(text()).toContain('partial clone');

    await setActive(false);

    expect(text()).toBe('');
  });

  it('asks once per repository', async () => {
    backend.isPartialClone.mockResolvedValue(true);
    await start(true);
    await wait(DELAY * 2);
    await setActive(false);
    await setActive(true);
    await wait(DELAY * 2);

    expect(backend.isPartialClone).toHaveBeenCalledTimes(1);
  });
});
