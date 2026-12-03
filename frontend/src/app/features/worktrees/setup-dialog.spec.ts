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
    root.querySelector('form')?.dispatchEvent(new Event('submit'));

    expect(close).toHaveBeenCalledWith({ files: [], command: '', run: 'npx electron .', url: '', window: true });
  });
});
