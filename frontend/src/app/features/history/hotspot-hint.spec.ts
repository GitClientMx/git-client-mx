import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { RiskLevel } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { diffHotspots, hotspot } from '../../testing/fake-hotspots';
import { HotspotHint } from './hotspot-hint';
import { allowHeavySpec } from '../../testing/heavy-spec';

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

describe('HotspotHint', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(paths: string[], path: string | null): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(HotspotHint);

    fixture.componentRef.setInput('paths', paths);
    fixture.componentRef.setInput('path', path);
    await vi.waitFor(() => expect(backend.diffHotspots).toHaveBeenCalled());
    await fixture.whenStable();
    await new Promise((resolve) => setTimeout(resolve));
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  it('is onzichtbaar als er geen hotspots in de wijziging zitten', async () => {
    const root = await render(['a.go'], 'a.go');

    expect(root.textContent?.trim()).toBe('');
  });

  it('labelt het gekozen bestand en telt de hotspots van de wijziging, met de redenen als tooltip', async () => {
    const engine = hotspot({ path: 'engine.go', risk: RiskLevel.RiskHigh, reasons: ['changed in 30 commits'] });
    const router = hotspot({ path: 'router.go', risk: RiskLevel.RiskMedium, reasons: ['3 different authors'] });

    backend.diffHotspots.mockResolvedValue(diffHotspots([engine, router]));

    const root = await render(['engine.go', 'router.go', 'readme.md'], 'engine.go');

    expect(backend.diffHotspots).toHaveBeenCalledWith(REPOSITORY.root, ['engine.go', 'router.go', 'readme.md']);
    expect(root.textContent).toContain('Hotspot: high');
    expect(root.textContent).toContain('2 hotspots in this change');
    expect(root.querySelector('.hint')?.getAttribute('title')).toContain('changed in 30 commits');
  });

  it('toont geen label bij een bestand dat geen hotspot is, maar telt de wijziging wel', async () => {
    backend.diffHotspots.mockResolvedValue(diffHotspots([hotspot({ path: 'engine.go', risk: RiskLevel.RiskHigh })]));

    const root = await render(['engine.go', 'readme.md'], 'readme.md');

    expect(root.textContent).not.toContain('Hotspot:');
    expect(root.textContent).toContain('1 hotspot in this change');
  });
});
