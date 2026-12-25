// @vitest-environment jsdom
/**
 * REGRESIÓN EXTRA3 — el estado de bloqueo se hidrata en un solo sitio: el
 * candado bloqueado lleva btn-warning (fondo amarillo) y el botón "enviar al
 * servidor" queda sin dash-send-accent; al desbloquear, el candado pasa a
 * btn-secondary y "enviar" recupera dash-send-accent (lila). Nunca ambos
 * acentos a la vez. Evidencia real: dos clicks sobre el switch de bloqueo.
 */
import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';
// 24.14-03: lockProject lives in projects-dashboard.js (no window.* slice);
// the click binder below wires the same body the dashboard uses in app.js.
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

const css = readFileSync(resolve(process.cwd(), 'web/static/style.css'), 'utf8');

/** Selectors of a CSS rule, so the test cascades the real stylesheet. */
function selectorsOf(marker: string): string[] {
    const at = css.indexOf(marker);
    if (at < 0) return [];
    const open = css.indexOf('{', at);
    const head = css.slice(css.lastIndexOf('}', at) + 1, open).replace(/\/\*[\s\S]*?\*\//g, '');
    return head.split(',').map((s) => s.trim()).filter(Boolean);
}

function matchedIds(selectors: string[]): string[] {
    const ids = new Set<string>();
    selectors.forEach((sel) => document.querySelectorAll(sel).forEach((el) => ids.add(el.id)));
    return [...ids].sort();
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

describe('EXTRA3 — hidratación del estado bloqueado', () => {
    beforeAll(async () => {
        Object.defineProperty(globalThis, 'localStorage', {
            configurable: true,
            value: { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} },
        });
        await import('./dist/app.js');
    });

    beforeEach(() => {
        document.body.innerHTML = `
            <div id="toast-container"></div>
            <div class="dash-card project-card" data-role="owner" data-locked="false">
                <button id="lock-dash" class="btn btn-secondary btn-sm dash-icon-btn"
                        data-lock-project="7" role="switch" aria-checked="false"
                        title="Bloquear proyecto">🔒</button>
                <span data-lock-badge="7"></span>
                <button id="send-dash" class="btn btn-outline btn-sm dash-host-toggle dash-host-available dash-host-local dash-icon-btn dash-send-accent"
                        data-send-server-project="7" title="Enviar a servidor">☁</button>
                <button id="hosted-dash" class="btn btn-success btn-sm dash-host-toggle dash-host-available dash-host-server"
                        data-send-server-project="7" title="Proyecto en servidor: clic para pasarlo a local">En servidor</button>
                <button id="force-sync-dash" class="btn btn-primary btn-sm dash-icon-btn"
                        title="Forzar envío">📤</button>
            </div>
            <button id="pd-btn-lock-project-7" class="btn btn-secondary btn-sm" data-lock-project="7" role="switch"
                    aria-checked="false" title="Bloquear hasta sincronizar">🔒 Bloquear</button>
            <button id="pd-btn-send-server-project-7" class="dash-host-toggle dash-send-accent" data-send-server-project="7"
                    role="switch" aria-checked="false"></button>
        `;
        // lockProject se enlaza con un listener real (el mismo cuerpo que
        // enlaza loadDashboard en la SPA) para que el click sea el mismo camino.
        document.querySelectorAll('[data-lock-project="7"]').forEach(btn => {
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

    const settle = () => new Promise(resolve => setTimeout(resolve, 40));

    it('bloquear pone el amarillo en el candado y retira el lila de enviar', async () => {
        (document.getElementById('lock-dash') as HTMLElement).click();
        await settle();

        const lockDash = document.getElementById('lock-dash') as HTMLElement;
        expect(lockDash.getAttribute('aria-checked')).toBe('true');
        expect(lockDash.classList.contains('dash-lock-locked')).toBe(true);
        expect(lockDash.classList.contains('is-locked')).toBe(true);
        expect(lockDash.classList.contains('btn-warning')).toBe(true);
        expect(lockDash.classList.contains('btn-secondary')).toBe(false);
        expect(lockDash.title).toBe('Desbloquear proyecto');

        const badgeSlot = document.querySelector('[data-lock-badge="7"]') as HTMLElement;
        expect(badgeSlot.textContent?.toLowerCase()).toContain('bloqueado');
        expect((document.getElementById('pd-btn-lock-project-7') as HTMLElement).textContent?.toLowerCase()).toContain('bloqueado');

        const sendDash = document.getElementById('send-dash') as HTMLButtonElement;
        const sendTab = document.getElementById('pd-btn-send-server-project-7') as HTMLButtonElement;
        for (const btn of [sendDash, sendTab]) {
            expect(btn.disabled).toBe(true);
            expect(btn.classList.contains('is-lock-blocked')).toBe(true);
            expect(btn.classList.contains('dash-send-accent')).toBe(false);
            expect(btn.title).toContain('bloqueado');
        }
    });

    it('desbloquear devuelve el lila a enviar y deja el candado sin amarillo', async () => {
        (document.getElementById('lock-dash') as HTMLElement).click();
        await settle();
        // Segundo click: el switch ya está en true, así que desbloquea.
        (document.getElementById('lock-dash') as HTMLElement).click();
        await settle();

        const lockDash = document.getElementById('lock-dash') as HTMLElement;
        expect(lockDash.getAttribute('aria-checked')).toBe('false');
        expect(lockDash.classList.contains('dash-lock-locked')).toBe(false);
        expect(lockDash.classList.contains('btn-secondary')).toBe(true);
        expect(lockDash.classList.contains('btn-warning')).toBe(false);
        expect(lockDash.title).toBe('Bloquear proyecto');
        expect((document.querySelector('[data-lock-badge="7"]') as HTMLElement).textContent).toBe('');
        expect((document.getElementById('pd-btn-lock-project-7') as HTMLElement).textContent?.toLowerCase()).toContain('bloquear');

        const sendDash = document.getElementById('send-dash') as HTMLButtonElement;
        const sendTab = document.getElementById('pd-btn-send-server-project-7') as HTMLButtonElement;
        for (const btn of [sendDash, sendTab]) {
            expect(btn.disabled).toBe(false);
            expect(btn.classList.contains('is-lock-blocked')).toBe(false);
            expect(btn.classList.contains('dash-send-accent')).toBe(true);
        }
    });

    it('el bloqueo y el desbloqueo pasan por un único hidratador y el test usa clicks reales', () => {
        // 24.14-03: lockProject/syncLockedUi moved to projects-dashboard.js;
        // the same single-hydrator pins now read the owning module.
        const app = readFileSync(resolve(process.cwd(), 'web/static/features/projects/projects-dashboard.js'), 'utf8');
        const source = readFileSync(resolve(process.cwd(), 'web/static/ui-batch-extra3.test.ts'), 'utf8');

        const lockAt = app.indexOf('async function lockProject(');
        expect(lockAt, 'falta lockProject').toBeGreaterThan(-1);
        const lockEnd = app.indexOf('\n}', lockAt);
        const lockBody = app.slice(lockAt, lockEnd > lockAt ? lockEnd : app.length);
        // La misma acción cubre las dos direcciones con un solo llamado.
        expect(lockBody).toContain("'/api/projects/lock'");
        expect(lockBody).toContain("'/api/projects/unlock'");
        expect(lockBody).toContain('syncLockedUi(pid, !unlocking, btn)');

        // WR-03: el mismo hidratador se invoca también tras cada repintado del
        // dashboard para que el acento exista en el primer render. Sigue siendo
        // UNA sola definición y una sola fuente de estado (sin mapas paralelos).
        const hydratorDefs = app.match(/function syncLockedUi\s*\(/g) || [];
        expect(hydratorDefs.length, 'una sola definición del hidratador').toBe(1);
        const hydratorRefs = app.match(/syncLockedUi\s*\(/g) || [];
        expect(hydratorRefs.length, 'un hidratador: lockProject y el repintado del dashboard').toBe(3);

        // E19-UI: el hidratador respeta el botón del custodio, igual que las
        // reglas CSS :not(.dash-host-server).
        expect(app).toContain('[data-send-server-project="${pid}"]:not(.dash-host-server)');

        // El test no fuerza el estado tocando clases a mano.
        const forbiddenRemoval = 'classList.' + "remove('dash-lock-locked')";
        expect(source).not.toContain(forbiddenRemoval);
        expect(source).not.toMatch(/classList\.(?:add|toggle|remove)\(\s*['"](?:btn-warning|btn-secondary|is-locked|dash-lock-locked|dash-send-accent)/);

        const realClicks = source.match(/getElementById\('lock-dash'\)[\s\S]{0,40}\.click\(\)/g) || [];
        expect(realClicks.length, 'las dos transiciones deben venir de clicks reales').toBeGreaterThanOrEqual(3);
    });

    it('«En servidor» nunca es deshabilitado por el bloqueo del proyecto', async () => {
        const hosted = document.getElementById('hosted-dash') as HTMLButtonElement;
        expect(hosted.classList.contains('dash-host-server')).toBe(true);
        expect(hosted.disabled).toBe(false);

        (document.getElementById('lock-dash') as HTMLElement).click();
        await settle();

        expect(hosted.disabled).toBe(false);
        expect(hosted.classList.contains('is-lock-blocked')).toBe(false);
        expect(hosted.classList.contains('dash-send-accent')).toBe(false);
        expect(hosted.dataset.locked).not.toBe('true');
        expect(hosted.title).toBe('Proyecto en servidor: clic para pasarlo a local');
        expect((document.querySelector('.dash-card') as HTMLElement).dataset.locked).toBe('true');

        (document.getElementById('lock-dash') as HTMLElement).click();
        await settle();
        expect(hosted.disabled).toBe(false);
        expect(hosted.title).toBe('Proyecto en servidor: clic para pasarlo a local');
    });

    it('el lila y el amarillo son excluyentes en el primer render y tras repintar', async () => {
        const warningSelectors = selectorsOf('[id^="pd-btn-lock-"][aria-checked="true"] {');
        const accentSelectors = selectorsOf('.dash-host-toggle.dash-send-accent:not(.dash-host-server) {');
        expect(warningSelectors.length, 'la regla de aviso del candado cambió').toBeGreaterThan(0);
        expect(accentSelectors.length, 'la regla del acento de envío cambió').toBeGreaterThan(0);

        // Primer render: solo «Enviar» lleva lila; ningún icono lleva amarillo.
        const unlockedWarning = matchedIds(warningSelectors);
        const unlockedAccent = matchedIds(accentSelectors);
        expect(unlockedWarning).toEqual([]);
        expect(unlockedAccent).toEqual(['pd-btn-send-server-project-7', 'send-dash']);
        expect(unlockedAccent).not.toContain('hosted-dash');
        expect(unlockedWarning).not.toContain('force-sync-dash');

        // Tras repintar con bloqueo: el amarillo es solo del candado.
        (document.getElementById('lock-dash') as HTMLElement).click();
        await settle();
        const lockedWarning = matchedIds(warningSelectors);
        const lockedAccent = matchedIds(accentSelectors);
        expect(lockedWarning).toEqual(['lock-dash', 'pd-btn-lock-project-7']);
        expect(lockedAccent).toEqual([]);
        expect(lockedWarning).not.toContain('force-sync-dash');
        expect(lockedWarning).not.toContain('hosted-dash');

        // Tras desbloquear vuelve el lila sin que reaparezca el amarillo.
        (document.getElementById('lock-dash') as HTMLElement).click();
        await settle();
        expect(matchedIds(warningSelectors)).toEqual([]);
        expect(matchedIds(accentSelectors)).toEqual(['pd-btn-send-server-project-7', 'send-dash']);
    });
});
