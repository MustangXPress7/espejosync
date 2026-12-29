import { describe, it, expect } from 'vitest';
import { readFileSync, existsSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// D-25.7-10/11 (scoped): dashboard emoji icons removed, audited residuals tokenized,
// radius/button-family inventory exists.

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(resolve(here, '../../style.css'), 'utf8');
const dashboard = readFileSync(resolve(here, '../../views/dashboard.html'), 'utf8');
const inventoryPath = resolve(here, '../../../../.planning/phases/25.7-pendiente-de-definir/25.7-RADIUS-BUTTON-INVENTORY.md');

function block(selector: string): string {
  const re = new RegExp(selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '\\s*\\{([\\s\\S]*?)\\}', 'm');
  return css.match(re)?.[1] ?? '';
}

describe('D-25.7-10 dashboard structural emojis replaced by SVG (scoped)', () => {
  it('dashboard connect/share actions use inline SVG icons, not emoji spans', () => {
    // No emoji link glyph (U+1F517) used as structural icon.
    expect(dashboard).not.toContain('\uD83D\uDD17');
    // No aria-hidden span that contains only a non-ASCII emoji for those actions.
    const emojiIconSpans = dashboard.match(/<span[^>]*aria-hidden="true"[^>]*>\s*[^\x00-\x7F]+\s*<\/span>/g) || [];
    expect(emojiIconSpans).toEqual([]);
    // The two actions still exist with labels.
    expect(dashboard).toContain('data-action="act_15"');
    expect(dashboard).toContain('data-action="act_20"');
    expect(dashboard).toContain('data-i18n="dashboard.connect"');
    expect(dashboard).toContain('data-i18n="dashboard.share_server"');
    // Inline SVG icon present (stroke icon contract).
    expect(dashboard).toMatch(/data-action="act_15"[\s\S]*?<svg[\s\S]*?stroke="currentColor"[\s\S]*?stroke-width="1\.5"/);
    expect(dashboard).toMatch(/data-action="act_20"[\s\S]*?<svg[\s\S]*?stroke="currentColor"[\s\S]*?stroke-width="1\.5"/);
  });
});

describe('D-25.7-11 audited dashboard residuals tokenized (scoped, no blind refactor)', () => {
  it('dashboard audited residual literals are removed/tokenized', () => {
    const greeting = block('.dash-greeting');
    const count = block('.dash-column-count');
    const column = block('.dash-column');
    expect(greeting).not.toMatch(/font-weight:\s*700/);
    expect(greeting).toMatch(/font-weight:\s*600/);
    expect(count).not.toMatch(/font-size:\s*11px/);
    expect(count).toMatch(/font-size:\s*var\(--fs-xs\)/);
    expect(column).not.toMatch(/min-height:\s*120px/);
  });

  it('audited dashboard selectors use radius tokens (no 999px on .dash-* audited selectors)', () => {
    // .dash-column-count was 999px; must now use a radius token.
    const count = block('.dash-column-count');
    expect(count).not.toMatch(/border-radius:\s*999px/);
    expect(count).toMatch(/border-radius:\s*var\(--radius-/);
    // .dash-column was 12px; must now use a radius token.
    const column = block('.dash-column');
    expect(column).toMatch(/border-radius:\s*var\(--radius-/);
    // No dash-* block may use hardcoded 999px.
    const dashBlocks = [...css.matchAll(/(\.dash-[a-z0-9_-]+)\s*\{([^}]*)\}/g)];
    for (const m of dashBlocks) {
      expect(m[2], `${m[1]} has no border-radius:999px`).not.toMatch(/border-radius:\s*999px/);
    }
  });

  it('modal/gate-adjacent audited selectors touched by this plan use radius tokens', () => {
    const modal = block('.modal-content');
    expect(modal).toMatch(/border-radius:\s*var\(--radius-/);
  });

  it('D-25.7-11 radius/button-family inventory artifact exists with required sections', () => {
    expect(existsSync(inventoryPath)).toBe(true);
    const inv = readFileSync(inventoryPath, 'utf8');
    expect(inv).toContain('## Radius Residuals');
    expect(inv).toContain('## Button Family Overlap');
    expect(inv).toMatch(/\.btn/);
    expect(inv).toMatch(/\.tab-action-btn/);
    expect(inv).toMatch(/\.dash-icon-btn/);
  });
});
