import { DIALOG_DATA, DialogRef } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { SetupDialog } from './setup-dialog';

describe('SetupDialog', () => {
  it('geeft de bestanden als lijst terug, zonder lege regels', async () => {
    const close = vi.fn();

    TestBed.configureTestingModule({
      providers: [
        { provide: DIALOG_DATA, useValue: { files: ['.env'], command: 'npm ci', run: 'npm start', url: '' } },
        { provide: DialogRef, useValue: { close } },
      ],
    });

    const fixture = TestBed.createComponent(SetupDialog);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;
    const files = root.querySelector('textarea') as HTMLTextAreaElement;

    expect(files.value).toBe('.env');
    files.value = '.env\n\n  config/local.json \n';
    files.dispatchEvent(new Event('input'));
    root.querySelector('form')?.dispatchEvent(new Event('submit'));

    expect(close).toHaveBeenCalledWith({ files: ['.env', 'config/local.json'], command: 'npm ci', run: 'npm start', url: '' });
  });

  it('toont de bewaarde wachttijd en geeft een nieuwe als getal terug', async () => {
    const close = vi.fn();

    TestBed.configureTestingModule({
      providers: [
        { provide: DIALOG_DATA, useValue: { files: [], command: '', run: 'npm start', url: '', wait: 4, routes: [{ page: '/a' }] } },
        { provide: DialogRef, useValue: { close } },
      ],
    });

    const fixture = TestBed.createComponent(SetupDialog);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;
    const wait = root.querySelector('input[type="number"]') as HTMLInputElement;

    expect(wait.value).toBe('4');
    wait.value = '10';
    wait.dispatchEvent(new Event('input'));
    root.querySelector('form')?.dispatchEvent(new Event('submit'));

    // De routes van de andere dialoog blijven staan.
    expect(close).toHaveBeenCalledWith({ files: [], command: '', run: 'npm start', url: '', wait: 10, routes: [{ page: '/a' }] });
  });

  it('geeft het vinkje voor een desktopvenster mee', async () => {
    const close = vi.fn();

    TestBed.configureTestingModule({
      providers: [
        { provide: DIALOG_DATA, useValue: { files: [], command: '', run: 'npx electron .', url: '' } },
        { provide: DialogRef, useValue: { close } },
      ],
    });

    const fixture = TestBed.createComponent(SetupDialog);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    root.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    await fixture.whenStable();
    expect(root.textContent).toContain('--remote-debugging-port={port}');
    expect(root.textContent).toContain('{project} becomes a name of its own for each worktree.');
    root.querySelector('form')?.dispatchEvent(new Event('submit'));

    expect(close).toHaveBeenCalledWith({ files: [], command: '', run: 'npx electron .', url: '', window: true });
  });
});
