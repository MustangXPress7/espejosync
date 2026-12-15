// @vitest-environment jsdom
/**
 * REGRESIÓN EXTRA1 — "Marcar como leído" existe en el panel de alertas, usa el
 * endpoint ya existente POST /api/activity {all:true} (la misma fuente del
 * badge) y por tanto resetea el contador, además de la vista local.
 */
import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';

function jsonResponse(body: unknown): Response {
    return {
        ok: true,
        status: 200,
        headers: { get: (n: string) => (n.toLowerCase() === 'content-type' ? 'application/json' : null) },
        json: async () => body,
        text: async () => JSON.stringify(body),
    } as unknown as Response;
}

const store: Record<string, string> = {};
const now = Date.now();
const activities = [
    { id: 1, action: 'upload', display_name: 'Ana', path: '/a.mov', created_at: new Date(now - 3600_000).toISOString(), is_new: true, user_id: 1 },
    { id: 2, action: 'sync_push_received', display_name: 'Bosco', path: '/b.mov', created_at: new Date(now + 1000).toISOString(), is_new: true, user_id: 2 },
];
let marked = false;
// 261215-u5o: la vista GLOBAL de Alertas fusiona las filas expiradas del
// parking encima de la actividad; la vista por contacto no las pide.
let parkingCalls = 0;
const parkingEntries = [
    { id: 'p1', raw_id: 11, source: 'server_pending', state: 'expired', path: '/viejo.mov', created_at: '2026-12-14T09:00:00Z' },
    { id: 'p2', raw_id: 12, source: 'server_pending', state: 'parked', path: '/en-cola.mov', created_at: '2026-12-15T09:00:00Z' },
];

describe('EXTRA1 — marcar alertas como leídas resetea el badge', () => {
    beforeAll(async () => {
        Object.defineProperty(globalThis, 'localStorage', {
            configurable: true,
            value: {
                getItem: (k: string) => store[k] || null,
                setItem: (k: string, v: string) => { store[k] = String(v); },
                removeItem: (k: string) => { delete store[k]; },
                clear: () => { for (const k of Object.keys(store)) delete store[k]; },
            },
        });
        const dialogProto = (window as any).HTMLDialogElement && (window as any).HTMLDialogElement.prototype;
        if (dialogProto) {
            dialogProto.showModal = function () { this.classList.remove('hidden'); };
            dialogProto.close = function () { this.classList.add('hidden'); };
        }
        Object.defineProperty(globalThis, 'fetch', {
            configurable: true,
            writable: true,
            value: vi.fn(async (url: string, opts?: RequestInit) => {
                if (url.startsWith('/api/parking')) {
                    parkingCalls++;
                    return jsonResponse({ entries: parkingEntries });
                }
                if (url.startsWith('/api/activity')) {
                    if (opts && opts.method === 'POST') {
                        marked = true;
                        return jsonResponse({ unread: 0 });
                    }
                    return jsonResponse({
                        activities: activities.map(a => ({ ...a, is_new: marked ? false : a.is_new })),
                        unread: marked ? 0 : 2,
                    });
                }
                return jsonResponse({});
            }),
        });
        await import('./dist/app.js');
    });

    beforeEach(() => {
        marked = false;
        parkingCalls = 0;
        for (const k of Object.keys(store)) delete store[k];
        document.body.innerHTML = `
            <div id="toast-container"></div>
            <span class="tab-badge" id="activity-badge">2</span>
            <button id="btn-alertas" data-action="act_11" title="Alertas">Alertas</button>
            <dialog class="alerts-panel hidden" id="alerts-panel-modal">
                <div class="alerts-panel-content">
                    <div class="alerts-panel-header">
                        <h3 id="alerts-panel-modal-title">Alertas</h3>
                        <button data-action="act_124">×</button>
                    </div>
                    <div class="alerts-panel-toolbar">
                        <label for="alerts-type-filter">Filtrar por tipo:</label>
                        <select id="alerts-type-filter"><option value="">Todos</option></select>
                    </div>
                    <div id="alerts-panel-list"></div>
                    <div class="alerts-pagination"><span id="alerts-panel-page-info"></span></div>
                </div>
            </dialog>
        `;
    });

    it('marca como leídas y pone el contador a cero', async () => {
        (document.getElementById('btn-alertas') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 60));

        const btn = document.getElementById('alerts-mark-read-btn') as HTMLButtonElement;
        expect(btn).not.toBeNull();
        expect(btn.textContent).toBe('Marcar como leído');
        const list = document.getElementById('alerts-panel-list') as HTMLElement;
        expect(list.querySelectorAll('.activity-item-new')).toHaveLength(2);

        btn.click();
        await new Promise(resolve => setTimeout(resolve, 80));

        expect(Number(store['espejosync_alerts_last_read'])).toBeGreaterThan(0);
        expect(list.querySelectorAll('.activity-item-new')).toHaveLength(0);
        expect((document.getElementById('activity-badge') as HTMLElement).textContent).toBe('0');
        expect((document.getElementById('alerts-panel-page-info') as HTMLElement).textContent).not.toBe('');
        expect((document.getElementById('toast-container') as HTMLElement).textContent)
            .toContain('Alertas marcadas como leídas');
    });

    it('no inventa ningún endpoint de lectura', async () => {
        (document.getElementById('btn-alertas') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 40));
        (document.getElementById('alerts-mark-read-btn') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 40));

        const urls = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls.map(c => String(c[0]));
        expect(urls.some(u => /seen|read|mark/i.test(u))).toBe(false);
        expect(urls.every(u => u.startsWith('/api/activity') || u.startsWith('/api/'))).toBe(true);
    });

    it('vista global: fusiona las expiradas del parking sobre la actividad y las cuenta en el pie', async () => {
        (document.getElementById('btn-alertas') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 80));

        const list = document.getElementById('alerts-panel-list') as HTMLElement;
        const expired = list.querySelector('[data-expired-parking="true"]') as HTMLElement;
        expect(expired).not.toBeNull();
        expect(expired.textContent).toContain('Retirado por la política de retención sin decisión');
        expect(expired.textContent).toContain('/viejo.mov');
        // Solo las expiradas: la fila parked no aparece como alerta.
        expect(list.textContent).not.toContain('/en-cola.mov');
        // Encima de las filas de actividad.
        const firstActivity = list.querySelector('.activity-item');
        expect(firstActivity).not.toBeNull();
        expect(list.innerHTML.indexOf('data-expired-parking')).toBeLessThan(list.innerHTML.indexOf('data-activity-id'));
        expect((document.getElementById('alerts-panel-page-info') as HTMLElement).textContent)
            .toContain('1 expirada(s) en la cola del custodio');
        expect(parkingCalls).toBeGreaterThan(0);
        // El badge sigue siendo solo de /api/activity (unread=2 del mock).
        expect((document.getElementById('activity-badge') as HTMLElement).textContent).toBe('2');
    });

    it('vista por contacto: no pide el parking ni mezcla expiradas', async () => {
        document.body.insertAdjacentHTML('beforeend', `
            <div class="contact-card">
                <input class="contact-name-input" value="Bosco">
                <button id="bell-2" type="button">🔔</button>
            </div>
        `);
        document.dispatchEvent(new CustomEvent('espejo:open-contact-alerts', {
            detail: { remoteUserId: 2, btnId: 'bell-2' },
        }));
        await new Promise(resolve => setTimeout(resolve, 80));

        const list = document.getElementById('alerts-panel-list') as HTMLElement;
        expect(parkingCalls).toBe(0);
        expect(list.querySelector('[data-expired-parking="true"]')).toBeNull();
        expect(list.querySelectorAll('.activity-item-new')).toHaveLength(1);
        expect(list.textContent).toContain('Bosco');
    });
});
