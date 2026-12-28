import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(resolve(here, 'style.css'), 'utf8');

function blockAfter(source: string, marker: string): string {
  const at = source.indexOf(marker);
  if (at < 0) return '';
  const open = source.indexOf('{', at);
  if (open < 0) return '';
  let depth = 0;
  for (let i = open; i < source.length; i += 1) {
    if (source[i] === '{') depth += 1;
    if (source[i] === '}') {
      depth -= 1;
      if (depth === 0) return source.slice(open + 1, i);
    }
  }
  return '';
}

function rootBlock(): string {
  // First :root block (dark/default contract tokens).
  const m = /(^|\n)\s*:root\s*\{/.exec(css);
  if (!m) return '';
  const start = (m.index ?? 0) + m[0].length - 1;
  let depth = 0;
  for (let i = start; i < css.length; i += 1) {
    if (css[i] === '{') depth += 1;
    if (css[i] === '}') {
      depth -= 1;
      if (depth === 0) return css.slice(start + 1, i);
    }
  }
  return '';
}

function lightBlock(): string {
  // D-25.5-16: light tokens live in :root[data-theme="light"] (pre-paint). The
  // prefers-color-scheme media block is kept only as a scoped no-JS fallback.
  const m = /:root\[data-theme="light"\]\s*\{/.exec(css);
  if (!m) return '';
  const start = (m.index ?? 0) + m[0].length - 1;
  let depth = 0;
  for (let i = start; i < css.length; i += 1) {
    if (css[i] === '{') depth += 1;
    if (css[i] === '}') {
      depth -= 1;
      if (depth === 0) return css.slice(start + 1, i);
    }
  }
  return '';
}

function hasToken(block: string, name: string, value: string): boolean {
  const re = new RegExp(`${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*:\\s*${value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*;`);
  return re.test(block);
}

function hasTokenAnyValue(block: string, name: string): boolean {
  const re = new RegExp(`${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*:\\s*[^;]+;`);
  return re.test(block);
}

describe('tokens gate (25-UI-SPEC contrato de base de interfaz, fase 25.0)', () => {
  const root = rootBlock();
  const light = lightBlock();

  it('existe el bloque :root y el bloque light de re-resolucion (MED-02)', () => {
    expect(root.length, 'falta el bloque :root en style.css').toBeGreaterThan(0);
    expect(light.length, 'falta @media (prefers-color-scheme: light) :root').toBeGreaterThan(0);
  });

  it('define los tokens de color del contrato oscuro en :root (25-UI-SPEC Color)', () => {
    expect(hasToken(root, '--bg', '#0f172a')).toBe(true);
    expect(hasToken(root, '--surface', '#1e293b')).toBe(true);
    expect(hasToken(root, '--surface-hover', '#253349')).toBe(true);
    expect(hasToken(root, '--surface-elevated', 'var(--surface-hover)')).toBe(true);
    expect(hasToken(root, '--border', '#334155')).toBe(true);
    expect(hasToken(root, '--border-soft', '#1f2d44')).toBe(true);
    expect(hasToken(root, '--text', '#f8fafc')).toBe(true);
    expect(hasToken(root, '--text-secondary', '#b6c2d1')).toBe(true);
    expect(hasToken(root, '--text-muted', 'var(--text-secondary)')).toBe(true);
    expect(hasToken(root, '--accent', '#6366f1')).toBe(true);
    expect(hasToken(root, '--accent-hover', '#4f46e5')).toBe(true);
    expect(hasToken(root, '--accent-soft', 'rgba(99, 102, 241, 0.08)')).toBe(true);
    expect(hasToken(root, '--accent-glow', 'rgba(99, 102, 241, 0.18)')).toBe(true);
    expect(hasToken(root, '--error', '#ef4444')).toBe(true);
    expect(hasToken(root, '--error-soft', 'rgba(239, 68, 68, 0.12)')).toBe(true);
    expect(hasToken(root, '--success', '#059669')).toBe(true);
    expect(hasToken(root, '--warning', '#fbbf24')).toBe(true);
    expect(hasToken(root, '--warning-ink', '#000')).toBe(true);
    expect(hasTokenAnyValue(root, '--status-success-bg')).toBe(true);
    expect(hasTokenAnyValue(root, '--status-warning-bg')).toBe(true);
    expect(hasTokenAnyValue(root, '--status-error-bg')).toBe(true);
    expect(hasTokenAnyValue(root, '--status-info-bg')).toBe(true);
  });

  it('re-resuelve las filas del contrato claro en el bloque light (MED-02, sin pin de oscuro)', () => {
    expect(hasToken(light, '--bg', '#f8fafc')).toBe(true);
    expect(hasToken(light, '--surface', '#ffffff')).toBe(true);
    expect(hasToken(light, '--surface-hover', '#f1f5f9')).toBe(true);
    expect(hasToken(light, '--surface-elevated', '#f1f5f9')).toBe(true);
    expect(hasToken(light, '--border', '#e2e8f0')).toBe(true);
    expect(hasToken(light, '--text', '#0f172a')).toBe(true);
    expect(hasToken(light, '--text-secondary', '#475569')).toBe(true);
    // Aliases re-resueltos (precedente MED-02 ya presente)
    expect(hasTokenAnyValue(light, '--text-muted')).toBe(true);
  });

  it('define la escala de espaciado del contrato y los alias semanticos (25-UI-SPEC Spacing)', () => {
    expect(hasToken(root, '--space-1', '4px')).toBe(true);
    expect(hasToken(root, '--space-2', '8px')).toBe(true);
    expect(hasToken(root, '--space-4', '16px')).toBe(true);
    expect(hasToken(root, '--space-6', '24px')).toBe(true);
    expect(hasToken(root, '--space-8', '32px')).toBe(true);
    expect(hasToken(root, '--space-12', '48px')).toBe(true);
    expect(hasToken(root, '--space-xs', 'var(--space-1)')).toBe(true);
    expect(hasToken(root, '--space-sm', 'var(--space-2)')).toBe(true);
    expect(hasToken(root, '--space-md', 'var(--space-4)')).toBe(true);
    expect(hasToken(root, '--space-lg', 'var(--space-6)')).toBe(true);
    // --space-16 no se afirma aun: token-first, solo cuando se use (plan 25-01).
  });

  it('define los tokens de radio y sombra del contrato', () => {
    expect(hasToken(root, '--radius-sm', '4px')).toBe(true);
    expect(hasToken(root, '--radius-md', '8px')).toBe(true);
    expect(hasToken(root, '--radius-lg', '12px')).toBe(true);
    expect(hasTokenAnyValue(root, '--shadow-sm')).toBe(true);
    expect(hasTokenAnyValue(root, '--shadow-md')).toBe(true);
    expect(hasTokenAnyValue(root, '--shadow-lg')).toBe(true);
  });

  it('define los 4 tamanos tipograficos del contrato (25-UI-SPEC Typography)', () => {
    expect(hasToken(root, '--fs-base', '0.875rem')).toBe(true); // 14px
    expect(hasToken(root, '--fs-sm', '0.8125rem')).toBe(true); // 13px
    expect(hasToken(root, '--fs-lg', '1.125rem')).toBe(true); // 18px
    expect(hasToken(root, '--fs-2xl', '1.5rem')).toBe(true); // 24px
  });

  it('define los tokens de touch y motion del contrato (theme-independent)', () => {
    expect(hasToken(root, '--touch-min', '44px')).toBe(true);
    expect(hasToken(root, '--dur-fast', '120ms')).toBe(true);
    expect(hasToken(root, '--dur-base', '200ms')).toBe(true);
    expect(hasToken(root, '--dur-slow', '300ms')).toBe(true);
    // No deben duplicarse en light (son independientes del tema)
    expect(hasToken(light, '--touch-min', '44px')).toBe(false);
    expect(hasToken(light, '--dur-fast', '120ms')).toBe(false);
  });

  it('la regla .mobile-user-trigger consume var(--touch-min) (trazador end-to-end)', () => {
    const bodies = [...css.matchAll(/\.mobile-user-trigger\s*\{([^}]*)\}/g)].map((m) => m[1]);
    const base = bodies.find((b) => b.includes('var(--touch-min)'));
    expect(base, 'falta la regla .mobile-user-trigger base con --touch-min').toBeTruthy();
    expect(base).toContain('width: var(--touch-min)');
    expect(base).toContain('height: var(--touch-min)');
    expect(base).not.toMatch(/\bwidth:\s*44px\b/);
    expect(base).not.toMatch(/\bheight:\s*44px\b/);
  });
});

describe('tokens gate (25-02 shell portrait-first, reglas tocadas)', () => {
  const SHELL_SELECTORS = ['.topbar', '.topbar-brand', '.tab-bar', '.tab', '.tab-actions', '.tab-action-btn', '.topbar-user', '.content'];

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
        if (source[i] === '}') { depth -= 1; if (depth === 0) { end = i; break; } }
      }
      blocks.push(source.slice(open + 1, end));
      from = end + 1;
    }
    return blocks;
  }

  function unconditionalBodies(source: string, selector: string): string[] {
    const re = new RegExp('(^|\\n)[ \\t]*' + selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '[ \\t]*\\{([^}]*)\\}', 'g');
    // Collect all matches then filter to those outside @media ranges.
    const ranges: Array<[number, number]> = [];
    const mediaRe = /@media[^{]+\{/g;
    let m: RegExpExecArray | null;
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
    const insideMedia = (idx: number) => ranges.some(([a, b]) => idx >= a && idx < b);
    const bodies: string[] = [];
    let mm: RegExpExecArray | null;
    while ((mm = re.exec(source)) !== null) {
      if (!insideMedia(mm.index)) bodies.push(mm[2]);
    }
    return bodies;
  }

  function touchedShellBodies(): string[] {
    const out: string[] = [];
    for (const sel of SHELL_SELECTORS) out.push(...unconditionalBodies(css, sel));
    // the min-width 769px enhancement block is fully touched by Task 3
    out.push(...mediaBlocks(css, 'min-width: 769px'));
    // html, body base rule touched
    const htmlBody = /(^|\n)\s*html,\s*body\s*\{([^}]*)\}/g;
    let m: RegExpExecArray | null;
    // take the first one (base) - it's outside media
    while ((m = htmlBody.exec(css)) !== null) {
      // only include if outside media (the base one at top)
      const idx = m.index;
      const mediaRe = /@media[^{]+\{/g;
      const ranges: Array<[number, number]> = [];
      let mm2: RegExpExecArray | null;
      while ((mm2 = mediaRe.exec(css)) !== null) {
        const open = sourceIndex(css, '{', mm2.index);
        let depth = 0; let end = open;
        for (let i = open; i < css.length; i += 1) { if (css[i] === '{') depth++; if (css[i] === '}') { depth--; if (depth === 0) { end = i; break; } } }
        ranges.push([mm2.index, end + 1]);
      }
      if (!ranges.some(([a, b]) => idx >= a && idx < b)) { out.push(m[2]); break; }
    }
    return out;
  }

  function sourceIndex(s: string, ch: string, from: number): number { return s.indexOf(ch, from); }

  it('reglas shell tocadas no contienen literales hex de color fuera de :root', () => {
    const bodies = touchedShellBodies();
    expect(bodies.length, 'no se encontraron cuerpos shell tocados').toBeGreaterThan(0);
    const hexes: string[] = [];
    for (const b of bodies) {
      const found = b.match(/#[0-9a-fA-F]{3,8}\b/g);
      if (found) hexes.push(...found);
    }
    expect(hexes, `literales hex en reglas shell tocadas (usar var()): ${hexes.join(', ')}`).toEqual([]);
  });

  it('reglas shell tocadas no usan font-size fuera del contrato (13/14/18/24px o rem equivalentes)', () => {
    const allowed = new Set(['13px', '14px', '18px', '24px', '0.8125rem', '0.875rem', '1.125rem', '1.5rem']);
    // also allow inherit/0 in edge cases? not expected
    const bodies = touchedShellBodies();
    const bad: string[] = [];
    for (const b of bodies) {
      const ms = [...b.matchAll(/font-size:\s*([^;]+);/g)];
      for (const m of ms) {
        const v = m[1].trim();
        if (v.startsWith('var(')) continue;
        if (!allowed.has(v)) bad.push(v);
      }
    }
    expect(bad, `font-size fuera de contrato en shell tocado: ${bad.join(', ')}`).toEqual([]);
  });

  it('reglas shell tocadas no usan spacing px fuera del contrato {0,4,8,16,24,32,48,64}', () => {
    const allowed = new Set([0, 4, 8, 16, 24, 32, 48, 64]);
    const bodies = touchedShellBodies();
    const bad: string[] = [];
    for (const b of bodies) {
      // Inspect spacing-related properties only.
      const propRe = /(?:padding(?:-[a-z]+)?|margin(?:-[a-z]+)?|gap|row-gap|column-gap)\s*:\s*([^;]+);/g;
      let m: RegExpExecArray | null;
      while ((m = propRe.exec(b)) !== null) {
        const val = m[1];
        const pxs = [...val.matchAll(/(-?\d+(?:\.\d+)?)px/g)].map((x) => Number(x[1]));
        for (const n of pxs) {
          if (!allowed.has(n)) bad.push(`${m[0].trim()} -> ${n}px`);
        }
      }
    }
    expect(bad, `spacing px fuera de contrato en shell tocado: ${bad.join(' | ')}`).toEqual([]);
  });
});

describe('tokens gate (fase 25.1 shell compactado, reglas tocadas)', () => {
  function unconditionalBodies(source: string, selector: string): string[] {
    const re = new RegExp('(^|\\n)[ \\t]*' + selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '[ \\t]*\\{([^}]*)\\}', 'g');
    const ranges: Array<[number, number]> = [];
    const mediaRe = /@media[^{]+\{/g;
    let m: RegExpExecArray | null;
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
    const insideMedia = (idx: number) => ranges.some(([a, b]) => idx >= a && idx < b);
    const bodies: string[] = [];
    let mm: RegExpExecArray | null;
    while ((mm = re.exec(source)) !== null) {
      if (!insideMedia(mm.index)) bodies.push(mm[2]);
    }
    return bodies;
  }

  it('fase 25.1: reglas shell compactadas no introducen hex literales', () => {
    const bodies: string[] = [];
    for (const sel of ['.tab-action-label', '.brand-label', '.net-status-text', '.tab-action-icon']) {
      bodies.push(...unconditionalBodies(css, sel));
    }
    // .mobile-user-trigger: unconditional base rule + min-width:769px hide rule.
    bodies.push(...unconditionalBodies(css, '.mobile-user-trigger'));
    bodies.push(...[...css.matchAll(/\.mobile-user-trigger\s*\{([^}]*)\}/g)].map((m) => m[1]));
    expect(bodies.length, 'no se encontraron reglas shell 25.1').toBeGreaterThan(0);
    const hexes: string[] = [];
    for (const b of bodies) {
      const found = b.match(/#[0-9a-fA-F]{3,8}\b/g);
      if (found) hexes.push(...found);
    }
    expect(hexes, `literales hex en reglas shell 25.1 (usar var()): ${hexes.join(', ')}`).toEqual([]);
  });

  it('fase 25.1: .tab-action-btn base garantiza ancho de golpe touch-min', () => {
    const bodies = unconditionalBodies(css, '.tab-action-btn');
    expect(bodies.length, 'falta regla .tab-action-btn base').toBeGreaterThan(0);
    const base = bodies.join('\n');
    expect(base, '.tab-action-btn base debe fijar min-width: var(--touch-min)').toContain('min-width: var(--touch-min)');
    expect(base).not.toMatch(/min-width:\s*44px\b/);
  });
});
