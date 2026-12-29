import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// D-25.7-06: dashboard layout uses normal flow + dvh-safe sizing (no 25% band hack).

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(resolve(here, '../../style.css'), 'utf8');

function block(selector: string): string {
  const re = new RegExp(selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '\\s*\\{([\\s\\S]*?)\\}', 'm');
  return css.match(re)?.[1] ?? '';
}

describe('D-25.7-06 dashboard layout (normal flow, no band hack)', () => {
  it('removes the old dashboard 25% band / centering hack markers', () => {
    expect(css).not.toContain('--dash-top-band');
    expect(css).not.toContain('--dash-visible-area');
    expect(css).not.toContain('margin-top: calc(-1 * var(--dash-top-band))');
    expect(css).not.toContain('translateY(calc(-50% - (var(--dash-top-band) / 2)))');
    expect(css).not.toMatch(/\.content:has\(#panel-dashboard\.active\)::before/);
  });

  it('uses normal flow + dvh-safe sizing for the dashboard panel', () => {
    // D-25.7-06: flow layout + dvh/svh where applicable. No artificial band.
    expect(css).toMatch(/#panel-dashboard\s*\{[\s\S]*?min-height:\s*calc\([^}]*dvh[^}]*\)/);
    // dvh must be present in dashboard-related sizing.
    const dashSection = css.slice(css.indexOf('#panel-dashboard'), css.indexOf('#panel-dashboard') + 1200);
    expect(dashSection).toMatch(/dvh/);
    // Greeting should not be transformed for band-centering.
    const greeting = block('#panel-dashboard > #dash-greeting');
    expect(greeting).not.toContain('translateY');
  });
});
