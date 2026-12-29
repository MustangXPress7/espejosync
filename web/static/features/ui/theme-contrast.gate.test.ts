import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const html = readFileSync(resolve(here, '../../../index.html'), 'utf8');
const css = readFileSync(resolve(here, '../../style.css'), 'utf8');

function blockAfter(source: string, marker: string): string {
  const start = source.indexOf(marker);
  if (start < 0) return '';
  const brace = source.indexOf('{', start);
  if (brace < 0) return '';
  let depth = 1;
  let i = brace + 1;
  while (i < source.length && depth > 0) {
    if (source[i] === '{') depth += 1;
    else if (source[i] === '}') depth -= 1;
    i += 1;
  }
  return source.slice(start, i);
}

describe('25.7 theme contrast (D-25.7-08)', () => {
  it('index.html declares color-scheme light dark', () => {
    expect(html).toMatch(/<meta\s+name="color-scheme"\s+content="light dark"\s*\/?>/i);
  });

  it('light theme has AA-safe .btn-primary adjustment in both light selectors/blocks', () => {
    // Explicit light selector block
    const lightRoot = blockAfter(css, ':root[data-theme="light"]');
    expect(lightRoot).not.toBe('');
    // System-light block
    const mediaStart = css.indexOf('@media (prefers-color-scheme: light)');
    expect(mediaStart).toBeGreaterThan(-1);
    const mediaBlock = blockAfter(css, '@media (prefers-color-scheme: light)');
    expect(mediaBlock).toContain(':root:not([data-theme="dark"])');

    // Both blocks must adjust btn-primary contrast (foreground and/or accent token).
    const hasLightRootBtn = /:root\[data-theme="light"\]\s+\.btn-primary\s*\{[^}]*color\s*:\s*#fff/i.test(css)
      || /:root\[data-theme="light"\][\s\S]*?--accent\s*:/.test(lightRoot);
    const hasMediaBtn = /:root:not\(\[data-theme="dark"\]\)\s+\.btn-primary\s*\{[^}]*color\s*:\s*#fff/i.test(mediaBlock)
      || /@media\s*\(prefers-color-scheme:\s*light\)[\s\S]*?:root:not\(\[data-theme="dark"\]\)[\s\S]*?--accent\s*:/.test(css);

    expect(hasLightRootBtn).toBe(true);
    expect(hasMediaBtn).toBe(true);

    // And there is an explicit light-scoped primary foreground override (white) somewhere in CSS.
    expect(css).toMatch(/\[data-theme="light"\][^{]*\.btn-primary[^{]*\{[^}]*color\s*:\s*#fff/);
  });
});
