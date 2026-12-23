import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(resolve(here, 'style.css'), 'utf8');

function mediaBlocks(source: string, condition: string): string[] {
  const marker = `@media (${condition})`;
  const blocks: string[] = [];
  let from = 0;
  while (true) {
    const markerAt = source.indexOf(marker, from);
    if (markerAt < 0) break;
    const open = source.indexOf('{', markerAt);
    if (open < 0) break;
    let depth = 0;
    let end = open;
    for (let i = open; i < source.length; i += 1) {
      if (source[i] === '{') depth += 1;
      if (source[i] === '}') {
        depth -= 1;
        if (depth === 0) {
          end = i;
          break;
        }
      }
    }
    blocks.push(source.slice(open + 1, end));
    from = end + 1;
  }
  return blocks;
}

function mediaBlock(source: string, condition: string): string {
  return mediaBlocks(source, condition)[0] ?? '';
}

describe('layout portrait gate (25-UI-SPEC base de interfaz, fase 25.0)', () => {
  it('el mapa de breakpoints por ancho esta cerrado en {560,768,900,769} (sin migracion)', () => {
    // Enumerate every @media condition generically; any width-based condition
    // outside the canonical set fails. Preference queries are exempt.
    const conditions = [...css.matchAll(/@media\s*\(([^)]+)\)/g)].map((m) => m[1].trim());
    const widthConditions = conditions.filter((c) => /(?:min|max)-width\s*:/.test(c));
    const allowed = new Set(['max-width: 560px', 'max-width: 768px', 'max-width: 900px', 'min-width: 769px']);
    const unexpected = widthConditions.filter((c) => !allowed.has(c.replace(/\s+/g, ' ')));
    expect(unexpected, `breakpoint por ancho no canonico detectado (mapa cerrado 560/768/900/769): ${unexpected.join(', ')}`).toEqual([]);
    // Sanity: canonical ones are actually present.
    expect(widthConditions.some((c) => c.includes('560px'))).toBe(true);
    expect(widthConditions.some((c) => c.includes('768px'))).toBe(true);
    expect(widthConditions.some((c) => c.includes('900px'))).toBe(true);
    expect(widthConditions.some((c) => c.includes('769px'))).toBe(true);
  });

  it('existe el bloque de mejora min-width:769px y los bloques max-width 900/560 siguen presentes', () => {
    const min769Blocks = mediaBlocks(css, 'min-width: 769px');
    expect(min769Blocks.length, 'falta @media (min-width: 769px)').toBeGreaterThan(0);
    expect(min769Blocks.some((b) => b.includes('.mobile-user-trigger')), 'ningun bloque min-width:769px contiene .mobile-user-trigger').toBe(true);
    const max900 = mediaBlock(css, 'max-width: 900px');
    const max560 = mediaBlock(css, 'max-width: 560px');
    expect(max900, 'falta @media (max-width: 900px)').not.toBe('');
    expect(max560, 'falta @media (max-width: 560px)').not.toBe('');
    // Consumidores del mosaico de Ajustes siguen presentes (precedente settings-mosaic.gate).
    expect(max900).toContain('grid-template-columns: repeat(2, minmax(0, 1fr))');
    expect(max560).toContain('grid-template-columns: minmax(0, 1fr)');
  });

  it('no crece el baseline de backdrop-filter durante la fase 25.0 (glass deferido a 25.2)', () => {
    const count = (css.match(/backdrop-filter/g) || []).length;
    // Baseline registrado al inicio de 25-01 (2026-12-23): 6 ocurrencias.
    expect(count, `backdrop-filter crecio respecto al baseline de 6 (glass es 25.2)`).toBe(6);
  });
});
