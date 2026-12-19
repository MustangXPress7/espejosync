// @vitest-environment jsdom
/**
 * REGRESIÓN EXTRA2 — tras un envío completado, el toggle "Pendientes" se
 * actualiza de inmediato (mismo turno), sin esperar al poll de 30s/10s.
 * Evidencia real: click en el botón que llama a forceSyncProject.
 */
import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';
// 24.14-03: forceSyncProject lives in projects-dashboard.js (no window.*
// slice); the click binder below wires the same body the dashboard uses.
import { forceSyncProject } from './features/projects/projects-dashboard.js';
// projects-dashboard.js cycles through app-tabs.js, which imports the
// TypeScript-flavoured detail.js (only esbuild's loader transpiles it);
// the force-sync flow never opens detail rules, so stub that seam.
vi.mock('./features/projects/detail.js', () => ({ initProjectDetailRules: vi.fn() }));
// 24.14-04: projects-dashboard now imports users-contacts.js, whose chain
// reaches the TypeScript-flavoured ui/modal.js via ui/confirm; stub that
// seam too (the force-sync flow never opens a modal here).
vi.mock('./ui/modal.js', () => ({ openModal: vi.fn(), closeModal: vi.fn() }));
// 24.14-06 (etapa 1b): core/join-utils.js is TS-flavoured JS reached via the new server-actions
// import edge in this suite's graph; stub it like the other TS-in-.js seams.
vi.mock('./core/join-utils.js', () => ({ decodeJoinToken: vi.fn(() => null), extractJoinToken: vi.fn(() => null) }));
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

function jsonResponse(body: unknown): Response {
    return {
        ok: true,
        status: 200,
        headers: { get: (n: string) => (n.toLowerCase() === 'content-type' ? 'application/json' : null) },
        json: async () => body,
        text: async () => JSON.stringify(body),
    } as unknown as Response;
}

describe('EXTRA2 — refresco inmediato del estado pendiente', () => {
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
            <span class="tab-badge" id="parking-badge">1</span>
            <div id="pending-shipments-list"><div class="parking-row">Envío anterior</div></div>
            <dialog id="pending-panel-modal">
                <div class="alerts-panel-toolbar"><p>Envíos pendientes</p></div>
            </dialog>
            <div id="dash-greeting"></div>
            <span id="stat-projects"></span><span id="stat-peers"></span>
            <div id="dash-projects">
                <div class="dash-card project-card" data-project-id="7">
                    <button class="dash-cambios-btn dash-changes-control has-changes" data-cambios-btn="7">1</button>
                </div>
            </div>
            <div id="dash-peers"></div>
            <button id="pd-btn-force-sync-null">Enviar</button>
            <button id="send">Forzar envío</button>
        `;
        (document.getElementById('send') as HTMLElement).addEventListener('click', () => {
            forceSyncProject(7);
        });
    });

    it('tras el 2xx se relee /api/parking en el acto y el badge baja a cero', async () => {
        let parkingCalls = 0;
        Object.defineProperty(globalThis, 'fetch', {
            configurable: true,
            writable: true,
            value: vi.fn(async (url: string) => {
                if (url === '/api/projects/force-sync') return jsonResponse({ message: 'Envío iniciado' });
                if (url === '/api/parking?view=pending') {
                    parkingCalls++;
                    // El backend ya no devuelve filas: el badge y la lista deben
                    // caer a cero en ESTE turno, sin avanzar ningún timer.
                    return jsonResponse({ entries: [], counts: {} });
                }
                return jsonResponse({});
            }),
        });

        (document.getElementById('send') as HTMLElement).click();
        // Confirmación real del modal: el botón data-action="confirm".
        await new Promise(resolve => setTimeout(resolve, 20));
        const confirmBtn = document.querySelector('.modal [data-action="confirm"]') as HTMLElement;
        expect(confirmBtn).not.toBeNull();
        confirmBtn.click();
        await new Promise(resolve => setTimeout(resolve, 60));

        expect(parkingCalls).toBe(1);
        expect((document.getElementById('parking-badge') as HTMLElement).textContent).toBe('0');
        expect((document.getElementById('pending-shipments-list') as HTMLElement).textContent)
            .toContain('No hay envíos pendientes');
        expect((document.getElementById('toast-container') as HTMLElement).textContent)
            .toContain('Envío iniciado');
    });

    it('con pestaña activa distinta de dashboard el chip y el badge bajan en el mismo turno', async () => {
        // activeTabId is still null: no switchTab('dashboard') happened in this
        // module instance, so the old guard skipped loadDashboard entirely.
        let parkingCalls = 0;
        let dashboardCalls = 0;
        Object.defineProperty(globalThis, 'fetch', {
            configurable: true,
            writable: true,
            value: vi.fn(async (url: string) => {
                if (url === '/api/projects/force-sync') return jsonResponse({ message: 'Envío iniciado' });
                if (url === '/api/parking?view=pending') { parkingCalls++; return jsonResponse({ entries: [], counts: {} }); }
                if (url === '/api/projects') { dashboardCalls++; return jsonResponse([]); }
                if (url === '/api/network/peers') return jsonResponse([]);
                if (url === '/api/activity?limit=20') return jsonResponse({ activities: [], unread: 0 });
                if (url === '/api/remote-projects') return jsonResponse([]);
                if (url === '/api/contacts') return jsonResponse([]);
                return jsonResponse({});
            }),
        });

        expect(document.querySelector('.dash-changes-control.has-changes')).not.toBeNull();

        (document.getElementById('send') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 20));
        const confirmBtn = document.querySelector('.modal [data-action="confirm"]') as HTMLElement;
        expect(confirmBtn).not.toBeNull();
        confirmBtn.click();
        await new Promise(resolve => setTimeout(resolve, 60));

        expect(parkingCalls).toBe(1);
        expect(dashboardCalls).toBe(1);
        expect(document.querySelector('.dash-changes-control.has-changes')).toBeNull();
        expect((document.getElementById('parking-badge') as HTMLElement).textContent).toBe('0');
    });

    it('los dos caminos de envío piden el refresco tras su 2xx', () => {
        // 24.14-03: forceSyncProject moved to projects-dashboard.js; the
        // same after-2xx refresh pins now read the owning module.
        const app = readFileSync(resolve(process.cwd(), 'web/static/features/projects/projects-dashboard.js'), 'utf8');
        const actions = readFileSync(resolve(process.cwd(), 'web/static/features/sync/transfer-actions.js'), 'utf8');
        const forceSync = app.slice(app.indexOf('async function forceSyncProject('), app.indexOf('async function forceSyncProject(') + 1600);
        const push = actions.slice(actions.indexOf('export async function pushRemoteChanges('), actions.indexOf('export async function pushRemoteChanges(') + 3200);
        expect(forceSync).toContain('if (resp.ok)');
        expect(forceSync).toContain('refreshPendingState()');
        expect(push).toContain('if (pushResp.ok)');
        expect(push).toContain('await refreshPendingState();');
    });

    it('refreshPendingState no consulta activeTabId y relee parking y dashboard', () => {
        // D-24.9-01: la implementación vive en inbox-parking.js; la aserción
        // migra de app.js al módulo sin rebajar el contrato (24.14-05:
        // la cadena quedó libre de bolsa deps, llamadas directas).
        const module = readFileSync(resolve(process.cwd(), 'web/static/features/sync/inbox-parking.js'), 'utf8');
        const start = module.indexOf('export async function refreshPendingState(');
        const body = module.slice(start, module.indexOf('\n}', start));
        expect(body).not.toContain('activeTabId');
        expect(body).toContain('await loadPendingShipments()');
        expect(body).toContain('await loadDashboard()');
        expect((body.match(/try \{/g) || []).length).toBe(2);
    });
});
