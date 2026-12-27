import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(resolve(here, 'style.css'), 'utf8');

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

function blurLines(source: string): string[] {
  return source
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.startsWith('backdrop-filter:') && !line.includes('none'));
}

const GLASS_SURFACES = [
  '.modal-content',
  '.alerts-panel-content',
  '.changes-modal-content',
  '.transfer-panel',
  '.dash-card',
  '.project-card',
  '.conn-block',
  '.settings-section',
  '.pd-sidebar',
  '.net-status-block',
  // 25.6-19: restored glassmorphism on account menu + sentenciador header (owner request)
  '.mobile-user-menu',
  '.changes-modal-header',
] as const;

describe('surfaces 25.2 gate (D-25.2.05 glass remap + D-25.2.07 prune contract)', () => {
  it('backdrop-filter blur is bounded to approved card-like glass surfaces (D-25.2.05)', () => {
    const blurs = blurLines(css);
    expect(
      blurs.length,
      `D-25.2.05: expected one blur declaration per approved glass surface (${GLASS_SURFACES.length})`,
    ).toBe(GLASS_SURFACES.length);
    expect(blurs.every((line) => /blur\((8|10|12)px\)/.test(line)), `D-25.2.05: blur lines must use 8-12px blur only: ${blurs.join(' | ')}`).toBe(true);
  });

  it('blur backdrop-filter appears only on approved card-like surfaces', () => {
    for (const selector of GLASS_SURFACES) {
      const body = ruleBodies(css, selector).map(flat).join('\n');
      expect(body, `D-25.2.05: ${selector} must carry a glass blur`).toMatch(/backdrop-filter:\s*blur\((8|10|12)px\)/);
    }

    const modal = ruleBodies(css, '.modal').map(flat).join('\n');
    const alerts = ruleBodies(css, '.alerts-panel').map(flat).join('\n');
    const modalBackdrop = ruleBodies(css, 'dialog.modal::backdrop').map(flat).join('\n');
    const alertsBackdrop = ruleBodies(css, 'dialog.alerts-panel::backdrop').map(flat).join('\n');

    for (const [name, body] of [
      ['.modal', modal],
      ['.alerts-panel', alerts],
      ['dialog.modal::backdrop', modalBackdrop],
      ['dialog.alerts-panel::backdrop', alertsBackdrop],
    ] as const) {
      expect(body, `D-25.2.05: ${name} is a fondo/backdrop and must not carry blur`).not.toMatch(/backdrop-filter:\s*blur\(/);
    }

    const blurs = blurLines(css);
    expect(blurs, 'D-25.2.05: blur count must match approved surface list').toHaveLength(GLASS_SURFACES.length);
  });

  it('forbidden fondos have no blur', () => {
    const forbidden = ['.topbar', '.tab-bar', '.table', '.table-wrap', '.dash-column-body', '#panel-dashboard'];
    for (const selector of forbidden) {
      const body = ruleBodies(css, selector).map(flat).join('\n');
      expect(body, `D-25.2.05: forbidden fondo ${selector} must not carry backdrop-filter blur`).not.toMatch(
        /backdrop-filter:\s*blur\(/,
      );
    }

    for (const selector of ['.modal', '.alerts-panel', 'dialog.modal::backdrop', 'dialog.alerts-panel::backdrop']) {
      const body = ruleBodies(css, selector).map(flat).join('\n');
      expect(body, `D-25.2.05: ${selector} must not carry blur`).not.toMatch(/backdrop-filter:\s*blur\(/);
    }
  });

  it('glass surfaces keep readable surface background and elevation', () => {
    for (const selector of GLASS_SURFACES) {
      const body = ruleBodies(css, selector).map(flat).join('\n');
      expect(body, `D-25.2.05: ${selector} must keep a var(--surface)-based background (glass/fallback)`).toContain('var(--surface)');
      expect(body, `D-25.2.05: ${selector} must keep shadow token elevation`).toMatch(/box-shadow:\s*var\(--shadow-(md|lg)\)/);
    }
  });
});
