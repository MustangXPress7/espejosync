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

function ruleBodies(source: string, selector: string): string[] {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const re = new RegExp('(^|\\n)[ \\t]*' + escaped + '[ \\t]*\\{([^}]*)\\}', 'g');
  const bodies: string[] = [];
  let match: RegExpExecArray | null;
  while ((match = re.exec(source)) !== null) bodies.push(match[2]);
  return bodies;
}

function flat(body: string): string {
  return body.replace(/\s+/g, ' ').trim();
}

// Unconditional (outside @media) rule bodies for a selector.
function unconditionalBodies(source: string, selector: string): string[] {
  // Remove all @media blocks, then extract rule bodies.
  let stripped = source;
  const mediaRe = /@media[^{]+\{/g;
  let m: RegExpExecArray | null;
  // Iteratively blank out media blocks by brace depth.
  const ranges: Array<[number, number]> = [];
  while ((m = mediaRe.exec(source)) !== null) {
    const open = source.indexOf('{', m.index);
    let depth = 0;
    let end = open;
    for (let i = open; i < source.length; i += 1) {
      if (source[i] === '{') depth += 1;
      if (source[i] === '}') { depth -= 1; if (depth === 0) { end = i; break; } }
    }
    ranges.push([m.index, end + 1]);
  }
  // build stripped copy
  let last = 0;
  let out = '';
  for (const [a, b] of ranges) { out += source.slice(last, a); last = b; }
  out += source.slice(last);
  stripped = out;
  return ruleBodies(stripped, selector);
}

const SHELL_SELECTORS = ['.topbar', '.topbar-brand', '.tab-bar', '.tab', '.tab-actions', '.tab-action-btn', '.topbar-user', '.content'];

describe('layout portrait gate (25-UI-SPEC base de interfaz, fase 25.0)', () => {
  it('el mapa de breakpoints por ancho esta cerrado en {560,768,900,769} (sin migracion)', () => {
    // Enumerate every @media condition generically; any width-based condition
    // outside the canonical set fails. Preference queries are exempt.
    const conditions = [...css.matchAll(/@media\s*\(([^)]+)\)/g)].map((m) => m[1].trim());
    const widthConditions = conditions.filter((c) => /(?:min|max)-width\s*:/.test(c));
    const allowed = new Set(['max-width: 560px', 'max-width: 768px', 'max-width: 900px', 'min-width: 769px']);
    const unexpected = widthConditions.filter((c) => !allowed.has(c.replace(/\s+/g, ' ')));
    expect(unexpected, `breakpoint por ancho no canonico detectado (mapa cerrado 560/768/900/769): ${unexpected.join(', ')}`).toEqual([]);
    // Sanity: canonical boundary present (769 min-width enhancement) and mosaic consumers present.
    expect(widthConditions.some((c) => c.includes('769px')), 'falta el boundary 769px').toBe(true);
    expect(widthConditions.some((c) => c.includes('560px'))).toBe(true);
    expect(widthConditions.some((c) => c.includes('900px'))).toBe(true);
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

describe('layout portrait gate (25-UI-SPEC shell portrait-first, fase 25.2 Task 3)', () => {
  it('base portrait: .tab-bar fijo al fondo con safe-area, overscroll contenido y z-index bajo el menu', () => {
    const bodies = unconditionalBodies(css, '.tab-bar');
    expect(bodies.length, 'falta regla .tab-bar incondicional').toBeGreaterThan(0);
    const body = bodies.join('\n');
    expect(body).toContain('position: fixed');
    expect(body).toContain('bottom: 0');
    expect(body).toMatch(/env\(\s*safe-area-inset-bottom/);
    expect(body).toContain('overscroll-behavior: contain');
    const z = body.match(/z-index:\s*(\d+)/);
    expect(z, 'falta z-index en .tab-bar').not.toBeNull();
    expect(Number(z![1]), 'el tab-bar debe quedar por debajo del menu de usuario (z-index 201)').toBeLessThan(201);
  });

  it('base portrait: .topbar reserva espacio derecho para el trigger movil fijo (config act_13 no queda oculto cerca de tablet)', () => {
    const body = unconditionalBodies(css, '.topbar').join('\n');
    expect(body, 'falta regla .topbar incondicional').not.toBe('');
    // The fixed .mobile-user-trigger (touch-min, top-right) overlaps the
    // topbar's right edge on narrow viewports; padding-right must clear it.
    expect(body).toMatch(/padding:\s*var\(--space-2\)\s+calc\([^;]*var\(--touch-min\)[^;]*\)\s+var\(--space-2\)\s+var\(--space-4\)/);
  });

  it('base portrait: items de tab con hit area >= touch-min y gap >= 8px en la barra', () => {
    const tabBody = unconditionalBodies(css, '.tab').join('\n');
    expect(tabBody).toContain('min-height: var(--touch-min)');
    const barBody = unconditionalBodies(css, '.tab-bar').join('\n');
    expect(barBody).toContain('gap: var(--space-2)');
  });

  it('base portrait: contenido reserva espacio inferior para la barra fija', () => {
    const body = unconditionalBodies(css, '.content').join('\n');
    expect(body).toMatch(/padding-bottom:[^;]*env\(\s*safe-area-inset-bottom/);
    expect(body).toMatch(/padding-bottom:[^;]*var\(--touch-min\)/);
  });

  it('enhancement >=769px: restaura topbar/strip en flujo desktop y oculta trigger movil', () => {
    const min769 = mediaBlocks(css, 'min-width: 769px').join('\n');
    expect(min769).toContain('.topbar');
    expect(min769).toMatch(/\.tab-bar\s*\{[^}]*position:\s*static/s);
    expect(min769).toMatch(/\.tab-bar\s*\{[^}]*flex:\s*1/s);
    expect(min769).toMatch(/\.mobile-user-trigger\s*\{[^}]*display:\s*none\s*!important/s);
    expect(min769).toMatch(/\.content\s*\{[^}]*padding:\s*var\(--space-4\)\s+var\(--space-6\)/s);
  });

  it('el scope del shell no contiene parches PB-E prohibidos (order, margin-block:auto, justify-content:safe center)', () => {
    const min769 = mediaBlocks(css, 'min-width: 769px').join('\n');
    const scopedParts: string[] = [min769];
    for (const sel of SHELL_SELECTORS) {
      for (const b of unconditionalBodies(css, sel)) scopedParts.push(`${sel}{${b}}`);
    }
    const scope = scopedParts.join('\n');
    expect(scope, 'reaparecio una declaracion order (PB-E)').not.toMatch(/\border\s*:/);
    expect(scope, 'reaparecio margin-block: auto (PB-E)').not.toMatch(/margin-block\s*:\s*auto/);
    expect(scope, 'reaparecio justify-content: safe center (PB-E)').not.toMatch(/justify-content\s*:\s*safe\s+center/);
  });
});
