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
    .filter((line) => line.includes('backdrop-filter') && !line.includes('none'));
}

describe('surfaces 25.2 gate (D-25.2.05 glass remap + D-25.2.07 prune contract)', () => {
  it('backdrop-filter count stays exactly 6 (D-25.2.05)', () => {
    const count = (css.match(/backdrop-filter/g) || []).length;
    expect(
      count,
      'D-25.2.05: total backdrop-filter declarations must remain exactly 6 (count-stable remap)',
    ).toBe(6);
  });

  it('blur backdrop-filter appears only on approved card-like surfaces', () => {
    const modalContent = ruleBodies(css, '.modal-content').map(flat).join('\n');
    const alertsContent = ruleBodies(css, '.alerts-panel-content').map(flat).join('\n');

    expect(modalContent, 'D-25.2.05: .modal-content must carry the card-like blur slot').toContain(
      'backdrop-filter: blur(8px)',
    );
    expect(alertsContent, 'D-25.2.05: .alerts-panel-content must carry the card-like blur slot').toContain(
      'backdrop-filter: blur(8px)',
    );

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
      expect(body, `D-25.2.05: ${name} is a fondo/backdrop and must use backdrop-filter: none`).toContain(
        'backdrop-filter: none',
      );
      expect(body, `D-25.2.05: ${name} must not carry blur (fondos forbidden)`).not.toMatch(
        /backdrop-filter:\s*blur\(/,
      );
    }

    const blurs = blurLines(css);
    expect(blurs, 'D-25.2.05: exactly 2 blur backdrop-filter declarations are allowed').toHaveLength(2);
    expect(blurs.every((line) => /blur\(8px\)/.test(line)), `D-25.2.05: blur lines must be blur(8px) only: ${blurs.join(' | ')}`).toBe(true);
  });

  it('forbidden fondos have no blur', () => {
    const forbidden = ['.topbar', '.tab-bar', '.table', '.table-wrap', '.dash-column-body', '#panel-dashboard'];
    for (const selector of forbidden) {
      const body = ruleBodies(css, selector).map(flat).join('\n');
      expect(body, `D-25.2.05: forbidden fondo ${selector} must not carry backdrop-filter blur`).not.toMatch(
        /backdrop-filter:\s*blur\(/,
      );
    }

    // Explicit fondo/backdrop guards (defense in depth, D-25.2.05).
    for (const selector of ['.modal', '.alerts-panel', 'dialog.modal::backdrop', 'dialog.alerts-panel::backdrop']) {
      const body = ruleBodies(css, selector).map(flat).join('\n');
      expect(body, `D-25.2.05: ${selector} must not carry blur`).not.toMatch(/backdrop-filter:\s*blur\(/);
    }
  });

  it('card-like blur surfaces keep solid fallback', () => {
    const modalContent = ruleBodies(css, '.modal-content').map(flat).join('\n');
    const alertsContent = ruleBodies(css, '.alerts-panel-content').map(flat).join('\n');

    expect(modalContent, 'D-25.2.05 fallback: .modal-content must keep solid var(--surface) background').toContain(
      'background: var(--surface)',
    );
    expect(modalContent, 'D-25.2.05 fallback: .modal-content must keep shadow token elevation').toContain(
      'box-shadow: var(--shadow-lg)',
    );

    expect(alertsContent, 'D-25.2.05 fallback: .alerts-panel-content must keep solid var(--surface) background').toContain(
      'background: var(--surface)',
    );
    expect(alertsContent, 'D-25.2.05 fallback: .alerts-panel-content must keep shadow token elevation').toContain(
      'box-shadow: var(--shadow-lg)',
    );
  });
});
