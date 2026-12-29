import { describe, it, expect } from 'vitest';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(here, '../../../..');
const indexHtml = readFileSync(resolve(repoRoot, 'web/index.html'), 'utf8');
const viewLoader = readFileSync(resolve(repoRoot, 'web/static/core/view-loader.js'), 'utf8');
const routerTs = readFileSync(resolve(repoRoot, 'web/static/core/router.ts'), 'utf8');
const appTabs = readFileSync(resolve(repoRoot, 'web/static/features/ui/app-tabs.js'), 'utf8');
const navSpec = readFileSync(resolve(repoRoot, 'e2e/nav.spec.ts'), 'utf8');

describe('25.7 D-25.7-04 / D-25.7-05: Actividad stub surface removed (named deletion, INV-18)', () => {
  it('removes the actividad view fragment file', () => {
    expect(existsSync(resolve(repoRoot, 'web/static/views/actividad.html'))).toBe(false);
  });

  it('removes the actividad mount from web/index.html', () => {
    expect(indexHtml).not.toContain('view-mount-actividad');
    expect(indexHtml).not.toContain('data-view-mount="actividad"');
  });

  it('removes actividad from the view loader map', () => {
    expect(viewLoader).not.toMatch(/\bactividad\b/);
    expect(viewLoader).not.toContain("actividad.html");
  });

  it('removes ACTIVITY route from router.ts', () => {
    expect(routerTs).not.toContain("ACTIVITY: '/actividad'");
    expect(routerTs).not.toContain("'/actividad'");
  });

  it('removes actividad tab wiring from app-tabs.js (KNOWN_TAB_TYPES + branch)', () => {
    // KNOWN_TAB_TYPES must not include 'actividad'
    expect(appTabs).not.toContain("'actividad'");
    expect(appTabs).not.toMatch(/tabId\s*===\s*'actividad'/);
  });
});

describe('25.7 D-25.7-12: nav E2E aligned with real post-25.6 shell', () => {
  it('uses the real alerts modal selector and not the stale #alerts-panel selector', () => {
    expect(navSpec).toContain('#alerts-panel-modal');
    expect(navSpec).not.toContain("#alerts-panel'");
    expect(navSpec).not.toContain('#alerts-panel"');
    expect(navSpec).not.toContain('#alerts-panel`');
  });

  it('does not reference removed .topbar-user (single account trigger is #mobile-user-trigger)', () => {
    expect(navSpec).not.toContain('.topbar-user');
    expect(navSpec).toContain('#mobile-user-trigger');
  });
});
