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
  // The prefers-color-scheme: light block that re-resolves :root (MED-02).
  const m = /@media\s*\(prefers-color-scheme:\s*light\)\s*\{/.exec(css);
  if (!m) return '';
  const outerStart = (m.index ?? 0) + m[0].length - 1;
  let depth = 0;
  let outerEnd = css.length;
  for (let i = outerStart; i < css.length; i += 1) {
    if (css[i] === '{') depth += 1;
    if (css[i] === '}') {
      depth -= 1;
      if (depth === 0) {
        outerEnd = i;
        break;
      }
    }
  }
  const inner = css.slice(outerStart + 1, outerEnd);
  const root = /:root\s*\{/.exec(inner);
  if (!root) return '';
  const start = (root.index ?? 0) + root[0].length - 1;
  depth = 0;
  for (let i = start; i < inner.length; i += 1) {
    if (inner[i] === '{') depth += 1;
    if (inner[i] === '}') {
      depth -= 1;
      if (depth === 0) return inner.slice(start + 1, i);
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
    const m = css.match(/\.mobile-user-trigger\s*\{([^}]*)\}/);
    expect(m, 'falta la regla .mobile-user-trigger').not.toBeNull();
    const body = m![1];
    expect(body).toContain('width: var(--touch-min)');
    expect(body).toContain('height: var(--touch-min)');
    expect(body).not.toMatch(/\bwidth:\s*44px\b/);
    expect(body).not.toMatch(/\bheight:\s*44px\b/);
  });
});
