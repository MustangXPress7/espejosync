import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// D-25.7-09: modal/viewport safe-height (dvh + fallback) and small responsive guards.

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(resolve(here, '../../style.css'), 'utf8');

function block(selector: string): string {
  const re = new RegExp(selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '\\s*\\{([\\s\\S]*?)\\}', 'm');
  return css.match(re)?.[1] ?? '';
}

describe('D-25.7-09 responsive safe-height (modal dvh + guards)', () => {
  it('uses dvh-safe max-height for .modal-content with 100vh @supports fallback', () => {
    const modal = block('.modal-content');
    expect(modal).toMatch(/max-height:.*dvh/);
    expect(modal).not.toMatch(/max-height:\s*90vh\s*;/);
    // Fallback for browsers without dvh.
    expect(css).toMatch(/@supports\s+not\s*\(height:\s*100dvh\)\s*\{[\s\S]*?\.modal-content\s*\{[\s\S]*?max-height:[\s\S]*?100vh/);
  });

  it('short-height modal guards keep a vh fallback for non-dvh browsers (WR-01)', () => {
    // Later short-height media rules must not override the base dvh fallback.
    expect(css).toMatch(/@supports\s+not\s*\(height:\s*100dvh\)\s*\{[\s\S]*?@media\s*\(max-height:\s*500px\)\s*\{[\s\S]*?\.modal-content\s*\{[\s\S]*?max-height:[\s\S]*?96vh/);
    expect(css).toMatch(/@supports\s+not\s*\(height:\s*100dvh\)\s*\{[\s\S]*?@media\s*\(max-height:\s*500px\)\s*and\s*\(orientation:\s*landscape\)\s*\{[\s\S]*?\.modal-content\s*\{[\s\S]*?max-height:[\s\S]*?96vh/);
  });

  it('has a landscape/short-height guard that keeps modal content within safe viewport height', () => {
    // D-25.7-09 / W1: explicit landscape or short-height guard.
    const hasShortHeightGuard = /@media\s*\([^)]*max-height\s*:\s*\d+px[^)]*\)\s*\{[\s\S]*?(\.modal-content|\.modal|dialog|#panel-dashboard)[\s\S]*?(max-height|dvh|vh)/.test(css);
    const hasLandscapeGuard = /@media\s*\([^)]*orientation:\s*landscape[^)]*\)\s*\{[\s\S]*?(\.modal-content|\.modal|dialog|#panel-dashboard)[\s\S]*?(max-height|dvh|vh)/.test(css);
    expect(hasShortHeightGuard || hasLandscapeGuard).toBe(true);
  });

  it('has a <=320px narrow-width guard (W1)', () => {
    expect(css).toMatch(/@media\s*\(max-width:\s*320px\)/);
  });
});
