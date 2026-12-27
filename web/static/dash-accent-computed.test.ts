// @vitest-environment jsdom
/**
 * EXTRA3 — semáforo medido en el CASCADE real, no solo en la presencia de
 * clases. La hoja de estilos se expande (tokens CSS → valores) y se inyecta en
 * jsdom para que getComputedStyle resuelva background/border/color/sombra.
 * Un solo acento por estado, a 1280×800, en los cuatro momentos que importan:
 * primer render, bloqueo, desbloqueo y repintado con clase obsoleta.
 */
import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';
// 24.14-03: lockProject lives in projects-dashboard.js (no window.* slice);
// the click binder below wires the same body the dashboard uses.
import { lockProject } from './features/projects/projects-dashboard.js';
// projects-dashboard.js cycles through app-tabs.js, which imports the
// TypeScript-flavoured detail.js (only esbuild's loader transpiles it);
// the lock flow never opens detail rules, so stub that seam.
vi.mock('./features/projects/detail.js', () => ({ initProjectDetailRules: vi.fn() }));
// 24.14-04: projects-dashboard now imports users-contacts.js, whose chain
// reaches the TypeScript-flavoured ui/modal.js via ui/confirm; stub that
// seam too (the lock flow never opens a modal here).
vi.mock('./ui/modal.js', () => ({ openModal: vi.fn(), closeModal: vi.fn() }));
// 24.14-06 (etapa 1b): core/join-utils.js is TS-flavoured JS reached via the new server-actions
// import edge in this suite's graph; stub it like the other TS-in-.js seams.
vi.mock('./core/join-utils.js', () => ({ decodeJoinToken: vi.fn(() => null), extractJoinToken: vi.fn(() => null) }));
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const sourceCss = readFileSync(resolve(process.cwd(), 'web/static/style.css'), 'utf8');

/** Expand the dark :root tokens so jsdom's getComputedStyle returns colours. */
function expandTokens(css: string): string {
  const root = /:root\s*\{([\s\S]*?)\}/.exec(css)?.[1] ?? '';
  const tokens = new Map<string, string>();
  for (const match of root.matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g)) {
    tokens.set(match[1], match[2].trim());
  }
  const expand = (value: string): string =>
    value.replace(/var\(\s*(--[\w-]+)\s*(?:,[^)]*)?\)/g, (full, name: string) =>
      tokens.has(name) ? expand(tokens.get(name)!) : full,
    );
  return css.replace(/var\(\s*(--[\w-]+)\s*(?:,[^)]*)?\)/g, (full, name: string) =>
    tokens.has(name) ? expand(tokens.get(name)!) : full,
  );
}

/** rgb strings of the two accents; any other token must not leak. */
const ACCENT = '99, 102, 241';
const WARNING = '251, 191, 36';

function painted(el: HTMLElement | null): { accent: boolean; warning: boolean; values: string } {
  if (!el) throw new Error('control ausente');
  const cs = getComputedStyle(el);
  const values = [
    cs.backgroundColor,
    cs.borderTopColor,
    cs.color,
    cs.boxShadow,
  ].join(' | ');
  return { accent: values.includes(ACCENT), warning: values.includes(WARNING), values };
}

function jsonResponse(body: unknown): Response {
  return {
    ok: true,
    status: 200,
    headers: { get: (n: string) => (n.toLowerCase() === 'content-type' ? 'application/json' : null) },
    json: async () => body,
    text: async () => JSON.stringify(body),
  } as unknown as Response;
}

const markUp = (locked: boolean, staleAccent = false) => `
  <div class="dash-card project-card" data-role="owner" data-project-id="7" data-locked="${locked}">
    <div class="dash-card-identity">
      <button id="send-dash" class="btn btn-outline btn-sm dash-host-toggle dash-host-available ${locked ? 'dash-icon-btn is-lock-blocked' : 'dash-host-local dash-icon-btn dash-send-accent'}${staleAccent ? ' dash-send-accent dash-host-available dash-host-local' : ''}"
              data-send-server-project="7" data-locked="${locked}" title="Enviar a servidor">☁</button>
      <button id="hosted-dash" class="btn btn-success btn-sm dash-host-toggle dash-host-available dash-host-server"
              data-send-server-project="7" title="Proyecto en servidor: clic para pasarlo a local">En servidor</button>
    </div>
    <div class="dash-card-actions">
      <button id="force-sync-dash" class="btn btn-primary btn-sm dash-icon-btn"
              data-force-sync="7" title="Forzar envío">📤</button>
      <button id="lock-dash" class="btn ${locked ? 'btn-warning dash-lock-locked is-locked' : 'btn-outline'} btn-sm dash-icon-btn"
              data-lock-project="7" role="switch" aria-checked="${locked}" title="Candado">🔒</button>
    </div>
  </div>
  <button id="pd-btn-lock-project-7" class="btn ${locked ? 'btn-warning dash-lock-locked is-locked' : 'btn-secondary'} btn-sm"
          data-lock-project="7" role="switch" aria-checked="${locked}">🔒 ${locked ? 'Bloqueado' : 'Bloquear'}</button>
  <button id="pd-btn-send-server-project-7" class="dash-host-toggle ${locked ? 'is-lock-blocked' : 'dash-send-accent'}"
          data-send-server-project="7" data-locked="${locked}" role="switch" aria-checked="false"></button>
`;

describe('EXTRA3 — acento calculado, semáforo estricto a 1280×800', () => {
  beforeAll(async () => {
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1280 });
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 800 });
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      value: { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} },
    });
    document.head.innerHTML = `<style>${expandTokens(sourceCss)}</style>`;
    await import('./dist/app.js');
  });

  beforeEach(() => {
    document.body.innerHTML = markUp(false);
    document.querySelectorAll('[data-lock-project="7"]').forEach((btn) => {
      btn.addEventListener('click', () => lockProject(7, btn));
    });
    Object.defineProperty(globalThis, 'fetch', {
      configurable: true,
      writable: true,
      value: vi.fn(async (url: string) => (url.includes('/api/projects/lock') || url.includes('/api/projects/unlock')
        ? jsonResponse({ ok: true })
        : jsonResponse({}))),
    });
  });

  const settle = () => new Promise((resolve) => setTimeout(resolve, 30));

  it('primer render desbloqueado: lila solo en Enviar, amarillo en ningún icono', () => {
    expect(window.innerWidth).toBe(1280);
    expect(window.innerHeight).toBe(800);
    expect(painted(document.getElementById('send-dash') as HTMLElement).accent).toBe(true);
    expect(painted(document.getElementById('pd-btn-send-server-project-7') as HTMLElement).accent).toBe(true);
    expect(painted(document.getElementById('lock-dash') as HTMLElement).warning).toBe(false);
    expect(painted(document.getElementById('force-sync-dash') as HTMLElement).accent).toBe(true);
    expect(painted(document.getElementById('hosted-dash') as HTMLElement).accent).toBe(false);
  });

  it('tras bloquear: amarillo solo en el candado, cero lila en la tarjeta', async () => {
    (document.getElementById('lock-dash') as HTMLElement).click();
    await settle();

    expect(painted(document.getElementById('lock-dash') as HTMLElement).warning).toBe(true);
    expect(painted(document.getElementById('pd-btn-lock-project-7') as HTMLElement).warning).toBe(true);
    for (const id of ['send-dash', 'pd-btn-send-server-project-7', 'hosted-dash']) {
      expect(painted(document.getElementById(id) as HTMLElement).accent, `lila residual en #${id}`).toBe(false);
      expect(painted(document.getElementById(id) as HTMLElement).warning, `amarillo residual en #${id}`).toBe(false);
    }
    // El forzar envío sigue siendo primario y clickable: es la salida del bloqueo.
    expect((document.getElementById('force-sync-dash') as HTMLButtonElement).classList.contains('btn-primary')).toBe(true);
    const hosted = document.getElementById('hosted-dash') as HTMLButtonElement;
    expect(hosted.disabled).toBe(false);
    expect(hosted.classList.contains('dash-host-server')).toBe(true);
    const send = document.getElementById('send-dash') as HTMLButtonElement;
    expect(send.classList.contains('dash-send-accent')).toBe(false);
    expect(send.classList.contains('dash-host-available')).toBe(false);
    expect(send.classList.contains('dash-host-local')).toBe(false);
  });

  it('tras desbloquear: lila vuelve a Enviar y el candado pierde el amarillo', async () => {
    (document.getElementById('lock-dash') as HTMLElement).click();
    await settle();
    (document.getElementById('lock-dash') as HTMLElement).click();
    await settle();

    expect(painted(document.getElementById('lock-dash') as HTMLElement).warning).toBe(false);
    expect(painted(document.getElementById('pd-btn-lock-project-7') as HTMLElement).warning).toBe(false);
    expect(painted(document.getElementById('send-dash') as HTMLElement).accent).toBe(true);
    expect(painted(document.getElementById('pd-btn-send-server-project-7') as HTMLElement).accent).toBe(true);
    expect(painted(document.getElementById('hosted-dash') as HTMLElement).accent).toBe(false);
  });

  it('tras repintar con clase obsoleta, la cascada sigue sin lila mientras bloqueado', () => {
    // Simula un repintado que conserva dash-send-accent/dash-host-local/amable
    // en el botón bloqueado: el CSS debe neutralizarlo sin tocar el DOM.
    document.body.innerHTML = markUp(true, true);
    const send = document.getElementById('send-dash') as HTMLElement;
    expect(send.classList.contains('dash-send-accent')).toBe(true);
    expect(painted(send).accent, 'la cascada dejó pasar el lila obsoleto').toBe(false);
    expect(painted(send).warning).toBe(false);
    expect(painted(document.getElementById('lock-dash') as HTMLElement).warning).toBe(true);
    expect(painted(document.getElementById('hosted-dash') as HTMLElement).accent).toBe(false);
    expect((document.getElementById('hosted-dash') as HTMLButtonElement).disabled).toBe(false);
  });
});
