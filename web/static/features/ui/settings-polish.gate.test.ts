import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const html = readFileSync(resolve(here, '../../views/conexion.html'), 'utf8');
const css = readFileSync(resolve(here, '../../style.css'), 'utf8');

describe('25.6 settings visual-only polish (P-07 / D-25.6-18)', () => {
  it('keeps existing settings section structure without introducing top-level tabs', () => {
    expect(html).toContain('id="panel-conexion"');
    expect(html).toContain('class="settings-column"');
    expect(html).toContain('id="settings-general"');
    expect(html).toContain('id="settings-seguridad"');
    expect(html).not.toMatch(/role="tablist"/i);
    expect(html).not.toMatch(/role="tab"/i);
  });

  it('uses tokenized settings selectors in the touched conexion/settings CSS block', () => {
    const idx = css.indexOf('\n.settings-section {');
    expect(idx).toBeGreaterThan(-1);
    const block = css.slice(idx, idx + 900);
    expect(block).toContain('var(--space-');
    expect(block).toContain('var(--radius-');
    expect(block).toContain('var(--fs-');
    expect(block).toContain('var(--text');

    expect(css).toMatch(/\.tab-content\.active\[data-tab-content="conexion"\][^{]*\{[\s\S]*?min-height:\s*var\(--touch-min\)/);
  });
});