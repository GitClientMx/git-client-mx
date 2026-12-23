import { ApplicationRef } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { maintenanceStatus } from '../../testing/fake-health';
import { MaintenancePanel } from './maintenance-panel';

const ROOT = 'C:\\code\\repo';

describe('MaintenancePanel', () => {
  let backend: FakeBackend;
  let fixture: ComponentFixture<MaintenancePanel>;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function open(): Promise<void> {

    fixture = TestBed.createComponent(MaintenancePanel);
    fixture.componentRef.setInput('root', ROOT);
    fixture.componentRef.setInput('name', 'repo');
    await settle();
  }

  function settle(): Promise<void> {

    return TestBed.inject(ApplicationRef).whenStable();
  }

  function host(): HTMLElement {

    return fixture.nativeElement as HTMLElement;
  }

  function text(): string {

    return host().textContent?.replace(/\s+/g, ' ') ?? '';
  }

  function item(id: string): HTMLElement {

    return host().querySelector(`[data-item="${id}"]`) as HTMLElement;
  }

  function buttonIn(container: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...container.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  /** De schakelaar van een instelling; `undefined` als er geen is. */
  function toggleOf(id: string): HTMLInputElement | undefined {

    return item(id).querySelector<HTMLInputElement>('input[role="switch"]') ?? undefined;
  }

  async function flip(id: string): Promise<void> {

    const toggle = toggleOf(id);

    expect(toggle, `schakelaar ${id}`).toBeDefined();
    toggle!.click();
    await settle();
  }

  async function click(container: ParentNode, label: string): Promise<void> {

    const target = buttonIn(container, label);

    expect(target, `knop ${label}`).toBeDefined();
    target?.click();
    await settle();
  }

  it('shows what the objects cost, from count-objects', async () => {
    await open();

    expect(backend.maintenanceStatus).toHaveBeenCalledWith(ROOT);
    expect(item('objects').textContent).toContain('3400 objects in 2 pack files · 12 MB');
    expect(item('objects').textContent).toContain('120 loose objects · 480 KB');
  });

  it('turns the untracked cache on, and then shows it on', async () => {
    await open();
    backend.maintenanceStatus.mockResolvedValue(maintenanceStatus({ untrackedCache: { enabled: true, custom: '', supported: true } }));

    await flip('untrackedCache');

    expect(backend.setUntrackedCache).toHaveBeenCalledWith(ROOT, true);
    expect(text()).toContain('Turned on the untracked cache for this repository.');
    await vi.waitFor(() => expect(toggleOf('untrackedCache')?.checked).toBe(true));
  });

  it('turns the file system monitor on, and tells that the app itself does not use it', async () => {
    await open();

    expect(item('fsmonitor').textContent).toContain('The app itself always runs git with the monitor off');

    await flip('fsmonitor');

    expect(backend.setFSMonitor).toHaveBeenCalledWith(ROOT, true);
  });

  it('offers no switch where git has no file system monitor, or the setting is a program', async () => {
    backend.maintenanceStatus.mockResolvedValue(
      maintenanceStatus({
        fsmonitor: { enabled: false, custom: '', supported: false },
        untrackedCache: { enabled: true, custom: '.git/hooks/x', supported: true },
      }),
    );
    await open();

    expect(item('fsmonitor').textContent).toContain('only has its own file system monitor on Windows and macOS');
    expect(toggleOf('fsmonitor')).toBeUndefined();
    expect(item('untrackedCache').textContent).toContain('a program of your own');
    expect(toggleOf('untrackedCache')).toBeUndefined();
  });

  it('asks before it sets up a scheduled task, and says so', async () => {
    await open();

    await flip('background');

    expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('scheduled task in Task Scheduler');
    expect(backend.startMaintenance).not.toHaveBeenCalled();

    await click(document, 'Cancel');

    expect(backend.startMaintenance).not.toHaveBeenCalled();
    // Na Cancel staat de schakelaar weer uit.
    expect(toggleOf('background')?.checked).toBe(false);
  });

  it('starts maintenance after a yes, and stops it again', async () => {
    await open();
    await flip('background');
    backend.maintenanceStatus.mockResolvedValue(maintenanceStatus({ background: { registered: true, scheduler: 'a scheduled task in Task Scheduler' } }));
    await click(document, 'Start');
    await vi.waitFor(() => expect(toggleOf('background')?.checked).toBe(true));

    expect(backend.startMaintenance).toHaveBeenCalledWith(ROOT);

    await flip('background');

    expect(backend.stopMaintenance).toHaveBeenCalledWith(ROOT);
  });

  it('explains Optimise in plain words and runs it', async () => {
    await open();

    expect(item('objects').textContent).toContain('Optimise writes the commit graph');
    expect(item('objects').textContent).toContain('and merges small pack files into bigger ones');
    expect(item('objects').textContent).toContain('Nothing is deleted');

    await click(item('objects'), 'Optimise');

    expect(backend.optimise).toHaveBeenCalledWith(ROOT);
    expect(text()).toContain('Optimised the repository.');
  });

  it('stops Optimise on Stop, and says so without an error', async () => {
    let fail: (error: AppError) => void = () => undefined;
    const result = new Promise<void>((_resolve, reject) => {
      fail = reject;
    });
    const cancel = vi.fn(() => fail(new AppError('cancelled', 'canceled')));

    backend.optimise.mockReturnValue({ result, cancel });
    await open();
    await click(item('objects'), 'Optimise');
    expect(text()).toContain('Optimising…');

    await click(item('objects'), 'Stop');

    expect(cancel).toHaveBeenCalled();
    await vi.waitFor(() => expect(text()).toContain('Stopped optimising.'));
    expect(text()).not.toContain('canceled');
  });

  it('says a partial clone waits for the remote, and that this is not an error', async () => {
    backend.maintenanceStatus.mockResolvedValue(maintenanceStatus({ partial: true }));
    await open();

    expect(item('sparse').textContent).toContain('That is waiting, not an error.');
  });

  it('shows an error from git next to the setting, and keeps the panel', async () => {
    await open();
    backend.setUntrackedCache.mockRejectedValue(new AppError('git_failed', 'fatal: boom'));

    await flip('untrackedCache');

    expect(host().querySelector('[role="alert"]')?.textContent).toContain('fatal: boom');
    expect(item('objects')).not.toBeNull();
  });
});
