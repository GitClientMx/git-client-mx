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

  async function click(container: ParentNode, label: string): Promise<void> {

    const target = buttonIn(container, label);

    expect(target, `knop ${label}`).toBeDefined();
    target?.click();
    await settle();
  }

  it('shows what the objects cost, from count-objects', async () => {
    await open();

    expect(backend.maintenanceStatus).toHaveBeenCalledWith(ROOT);
    expect(item('objects').textContent).toContain('120 loose objects (480 KB), 3400 objects in 2 pack files (12 MB).');
  });

  it('turns the untracked cache on, and then shows it on', async () => {
    await open();
    backend.maintenanceStatus.mockResolvedValue(maintenanceStatus({ untrackedCache: { enabled: true, custom: '', supported: true } }));

    await click(item('untrackedCache'), 'Turn on');

    expect(backend.setUntrackedCache).toHaveBeenCalledWith(ROOT, true);
    expect(text()).toContain('Turned on the untracked cache for this repository.');
    expect(buttonIn(item('untrackedCache'), 'Turn off')).toBeDefined();
  });

  it('turns the file system monitor on, and tells that the app itself does not use it', async () => {
    await open();

    expect(item('fsmonitor').textContent).toContain('The app itself always runs git with the monitor off');

    await click(item('fsmonitor'), 'Turn on');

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
    expect(buttonIn(item('fsmonitor'), 'Turn on')).toBeUndefined();
    expect(item('untrackedCache').textContent).toContain('a program of your own');
    expect(buttonIn(item('untrackedCache'), 'Turn off')).toBeUndefined();
  });

  it('asks before it sets up a scheduled task, and says so', async () => {
    await open();

    await click(item('background'), 'Start maintenance…');

    expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('scheduled task in Task Scheduler');
    expect(backend.startMaintenance).not.toHaveBeenCalled();

    await click(document, 'Cancel');

    expect(backend.startMaintenance).not.toHaveBeenCalled();
  });

  it('starts maintenance after a yes, and stops it again', async () => {
    await open();
    await click(item('background'), 'Start maintenance…');
    backend.maintenanceStatus.mockResolvedValue(maintenanceStatus({ background: { registered: true, scheduler: 'a scheduled task in Task Scheduler' } }));
    await click(document, 'Start');
    await vi.waitFor(() => expect(buttonIn(item('background'), 'Stop maintenance')).toBeDefined());

    expect(backend.startMaintenance).toHaveBeenCalledWith(ROOT);

    await click(item('background'), 'Stop maintenance');

    expect(backend.stopMaintenance).toHaveBeenCalledWith(ROOT);
  });

  it('explains Optimise in plain words and runs it', async () => {
    await open();

    expect(item('optimise').textContent).toContain('writes the commit graph');
    expect(item('optimise').textContent).toContain('and merges small pack files into bigger ones');
    expect(item('optimise').textContent).toContain('Nothing is deleted');

    await click(item('optimise'), 'Optimise');

    expect(backend.optimise).toHaveBeenCalledWith(ROOT);
    expect(text()).toContain('Optimised the repository.');
  });

  it('says a partial clone waits for the remote, and that this is not an error', async () => {
    backend.maintenanceStatus.mockResolvedValue(maintenanceStatus({ partial: true }));
    await open();

    expect(item('sparse').textContent).toContain('That is waiting, not an error.');
  });

  it('shows an error from git next to the setting, and keeps the panel', async () => {
    await open();
    backend.setUntrackedCache.mockRejectedValue(new AppError('git_failed', 'fatal: boom'));

    await click(item('untrackedCache'), 'Turn on');

    expect(host().querySelector('[role="alert"]')?.textContent).toContain('fatal: boom');
    expect(item('objects')).not.toBeNull();
  });
});
