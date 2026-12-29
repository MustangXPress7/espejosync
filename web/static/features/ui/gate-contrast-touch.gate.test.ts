import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const gate = readFileSync(resolve(here, '../../../gate.html'), 'utf8');
const css = readFileSync(resolve(here, '../../style.css'), 'utf8');

function gateWarningBlock(source: string): string {
  const id = 'id="gate-http-warning"';
  const start = source.indexOf(id);
  if (start < 0) return '';
  const open = source.lastIndexOf('<div', start);
  const end = source.indexOf('</div>', start);
  return source.slice(open, end + '</div>'.length);
}

describe('25.7 gate contrast/touch (D-25.7-07)', () => {
  it('gate is dark-aligned (fixed dark theme, not pastel divergent)', () => {
    const hasDarkAttr = /<html[^>]*data-theme="dark"/i.test(gate);
    const hasDarkScript = /dataset\.theme\s*=\s*['"]dark['"]/.test(gate);
    expect(hasDarkAttr || hasDarkScript).toBe(true);
    expect(gate).toContain('meta name="color-scheme" content="dark"');
  });

  it('HTTP warning is contrast-safe (not amber text on amber-soft background)', () => {
    const warning = gateWarningBlock(gate);
    expect(warning).not.toBe('');
    expect(warning).toContain('id="gate-http-warning"');
    expect(warning).toContain('role="alert"');
    // The old low-contrast combo must be gone.
    expect(warning).not.toMatch(/class="[^"]*\bu-bg-warning\b[^"]*\bu-text-warning\b/);
    expect(warning).not.toMatch(/class="[^"]*\bu-text-warning\b[^"]*\bu-bg-warning\b/);
    // Must keep the warning message text (factual, in Spanish).
    expect(warning).toMatch(/HTTP plano|tráfico/i);
  });

  it('gate controls meet >=44px touch target via scoped min-height rule', () => {
    // Scoped to gate container/card, uses --touch-min token.
    expect(css).toMatch(/\.gate-(?:container|card)[^{]*\.(?:btn|btn-primary)[^{]*\{[^}]*min-height:\s*var\(--touch-min\)/s);
    expect(css).toMatch(/\.gate-(?:container|card)[^{]*(?:input|select|textarea)[^{]*\{[^}]*min-height:\s*var\(--touch-min\)/s);
  });
});
