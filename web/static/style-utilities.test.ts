import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(resolve(here, 'style.css'), 'utf8');

const UTILS = [
  'mt-1', 'mt-2', 'mt-3', 'mt-4', 'mt-6',
  'mb-1', 'mb-2', 'mb-3', 'mb-4', 'mb-6',
  'ml-1', 'ml-2', 'ml-3', 'ml-4',
  'p-1', 'p-2', 'p-3', 'p-4',
  'px-3', 'py-2',
  'gap-1', 'gap-2', 'gap-3', 'gap-4',
  'text-xs', 'text-sm', 'text-base', 'text-md', 'text-lg',
];

const SPACING = UTILS.filter((c) => !c.startsWith('text-'));

function esc(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function countSelector(cls: string): number {
  const re = new RegExp('^\\.' + esc(cls) + '\\s*\\{', 'gm');
  return (css.match(re) || []).length;
}

function ruleText(cls: string): string {
  const re = new RegExp('^\\.' + esc(cls) + '\\s*\\{[^}]*\\}', 'm');
  const m = css.match(re);
  return m ? m[0] : '';
}

describe('style utilities consolidation (D-02)', () => {
  it('each utility is declared exactly once', () => {
    const bad = UTILS.filter((c) => countSelector(c) !== 1);
    expect(bad, `utilities not declared exactly once: ${bad.join(', ')}`).toEqual([]);
  });

  it('.text-sm declares var(--fs-sm)', () => {
    expect(ruleText('text-sm')).toContain('var(--fs-sm)');
  });

  it('spacing utilities use var(--space-*) and no raw px', () => {
    const bad = SPACING.filter((c) => {
      const t = ruleText(c);
      return !/var\(--space-/.test(t) || /:\s*\d+px/.test(t);
    });
    expect(bad, `spacing utilities not on the token scale or with raw px: ${bad.join(', ')}`).toEqual([]);
  });

  it('full consolidated set is present (coverage preserved)', () => {
    const missing = UTILS.filter((c) => countSelector(c) === 0);
    expect(missing, `missing utilities after consolidation: ${missing.join(', ')}`).toEqual([]);
  });
});
