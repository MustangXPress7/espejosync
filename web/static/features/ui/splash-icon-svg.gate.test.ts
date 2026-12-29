import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, '../../../..');

// D-25.7-10 audited surfaces (explicit inventory, blocker 4).
const AUDITED_SURFACES = [
  'web/index.html',
  'web/gate.html',
  'web/static/views/dashboard.html',
  'web/static/views/conexion.html',
] as const;

const KNOWN_ICON_GLYPHS = ['⚙', '🔗', '👁', '⏳', 'ǽ'];

function readSurface(rel: string): string {
  return readFileSync(resolve(root, rel), 'utf8');
}

function extractSplash(source: string): string {
  const start = source.indexOf('id="splash-screen"');
  if (start < 0) return '';
  // grab a generous window around splash block
  const open = source.lastIndexOf('<div', start);
  const end = source.indexOf('</script>', start);
  return source.slice(open, end > open ? end : start + 4000);
}

function iconSpanTexts(source: string): string[] {
  const re = /<span[^>]*class="[^"]*(?:splash-subsystem-icon|dash-icon)[^"]*"[^>]*>([\s\S]*?)<\/span>/gi;
  const out: string[] = [];
  let m: RegExpExecArray | null;
  while ((m = re.exec(source)) !== null) out.push(m[1]);
  return out;
}

describe('25.7 splash/icon SVG audited-surface inventory (D-25.7-10)', () => {
  it('declares and scans the audited HTML surfaces inventory', () => {
    expect(AUDITED_SURFACES).toEqual([
      'web/index.html',
      'web/gate.html',
      'web/static/views/dashboard.html',
      'web/static/views/conexion.html',
    ]);
    for (const rel of AUDITED_SURFACES) {
      const content = readSurface(rel);
      expect(content.length, `${rel} readable`).toBeGreaterThan(0);
    }
  });

  it('splash subsystem icons are inline SVG (no garbled/emoji icon text nodes)', () => {
    const index = readSurface('web/index.html');
    const splash = extractSplash(index);
    expect(splash).toContain('id="splash-screen"');

    const iconTexts = iconSpanTexts(splash);
    expect(iconTexts.length).toBeGreaterThanOrEqual(5);

    for (const text of iconTexts) {
      // Must be an inline SVG icon, not mojibake/emoji text.
      expect(text).toMatch(/<svg[\s\S]*>/i);
      expect(text).not.toMatch(/[⚙🔗👁⏳✓✗]/u);
      expect(text).not.toContain('ǽ');
      expect(text).not.toMatch(/[ÃÂâ]/); // common mojibake fragments
    }

    // Keep subsystem status IDs (backend-ready.js updates them).
    for (const id of ['subsystem-db-status', 'subsystem-storage-status', 'subsystem-network-status', 'subsystem-gate-status', 'subsystem-http-status']) {
      expect(splash).toContain(`id="${id}"`);
    }
  });

  it('audited surfaces contain no structural emoji icon spans for known audited glyphs', () => {
    const contents = AUDITED_SURFACES.map((rel) => ({ rel, content: readSurface(rel) }));

    // Dashboard must not have the audited 🔗 emoji span.
    const dashboard = contents.find((c) => c.rel.endsWith('dashboard.html'))!.content;
    expect(dashboard).not.toMatch(/<span[^>]*class="[^"]*dash-icon[^"]*"[^>]*>\s*🔗\s*<\/span>/u);

    // rg-style scan: no known icon glyph/mojibake inside icon spans across audited surfaces.
    for (const { rel, content } of contents) {
      const spans = iconSpanTexts(content);
      for (const span of spans) {
        for (const glyph of KNOWN_ICON_GLYPHS) {
          expect(span, `${rel} icon span contains audited glyph ${glyph}`).not.toContain(glyph);
        }
        expect(span, `${rel} icon span contains mojibake`).not.toMatch(/[ÃÂâ]/);
      }
      // Also guard against the literal mojibake marker in splash icon spans source.
      if (rel === 'web/index.html') {
        expect(content).not.toMatch(/splash-subsystem-icon"[^>]*>\s*ǽ/);
      }
    }
  });
});
