// @vitest-environment jsdom
/**
 * REGRESIÓN E19 — el botón "Pendientes" ya existente debe enseñar simbólicamente
 * los cambios pendientes por proyecto y su destinatario, usando SOLO los datos
 * de /api/parking?view=pending (y, en modo custodio, también del inbox
 * encolado ya existente). Sin endpoint, modal ni superficie nuevos.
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

const entry = {
    id: 'p-1',
    raw_id: 1,
    source: 'owner_push',
    direction: 'to_collaborator',
    kind: 'change_delta',
    state: 'parked',
    project_id: 42,
    project_name: 'Proyecto alojado',
    dest_did: 'did:ed25519:COLABORADOR_LARGO_1234567890ABCDEF',
    origin: 'owner',
    path: '/video/RAW/a.mov',
    created_at: new Date().toISOString(),
};

function errorResponse(status: number): Response {
    return {
        ok: false,
        status,
        headers: { get: () => 'application/json' },
        json: async () => ({ error: 'fallo de prueba' }),
        text: async () => '{"error":"fallo de prueba"}',
    } as unknown as Response;
}

// db.InboxEntry goes out with Go field names; /api/parking uses snake_case.
const inboxRow = {
    ID: 7, ProjectID: 42, Kind: 'change_delta', Status: 'parked',
    Attempts: 0, CreatedAt: new Date().toISOString(),
};
const parkingRow = {
    id: 'bridge:11', raw_id: 11, source: 'bridge_queues',
    direction: 'to_collaborator', kind: 'change', state: 'parked',
    project_id: 43, project_name: 'Otro proyecto',
    path: '/video/B/raw.mov', created_at: new Date().toISOString(),
};

function mockEndpoints(inbox: Response, parking: Response) {
    fetchMock = vi.fn(async (url: string) => {
        if (url === '/api/sync/inbox?all=1') return inbox;
        if (url === '/api/parking?view=pending') return parking;
        return jsonResponse({});
    });
    Object.defineProperty(globalThis, 'fetch', { configurable: true, writable: true, value: fetchMock });
}

let fetchMock: ReturnType<typeof vi.fn>;

describe('E19 — resumen de pendientes en la ventana existente', () => {
    beforeAll(async () => {
        Object.defineProperty(globalThis, 'localStorage', {
            configurable: true,
            value: { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} },
        });
        // jsdom no implementa <dialog>.showModal: se añade al prototipo real
        // para que el mismo código de producción pueda abrir el panel.
        const dialogProto = (window as any).HTMLDialogElement && (window as any).HTMLDialogElement.prototype;
        if (dialogProto) {
            dialogProto.showModal = function () { this.classList.remove('hidden'); };
            dialogProto.close = function () { this.classList.add('hidden'); };
        }
        await import('./dist/app.js');
    });

    beforeEach(() => {
        delete document.body.dataset.serverMode;
        document.body.innerHTML = `
            <div id="toast-container"></div>
            <button id="btn-pendientes" data-action="act_12" title="Pendientes">Pendientes
                <span class="tab-badge" id="parking-badge">0</span></button>
            <dialog class="alerts-panel hidden" id="pending-panel-modal">
                <div class="alerts-panel-content">
                    <div class="alerts-panel-toolbar">
                        <p class="text-secondary text-sm">Envíos que esperan entrega o confirmación.</p>
                        <button data-action="act_128">Actualizar</button>
                    </div>
                    <div id="pending-shipments-list"></div>
                </div>
            </dialog>
        `;
        fetchMock = vi.fn(async (url: string) => {
            if (url === '/api/parking?view=pending') return jsonResponse({ entries: [entry], counts: { parked: 1 } });
            return jsonResponse({});
        });
        Object.defineProperty(globalThis, 'fetch', { configurable: true, writable: true, value: fetchMock });
    });

    it('al pulsar Pendientes se muestran proyecto, destinatario y el resumen de la cola', async () => {
        (document.getElementById('btn-pendientes') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 60));

        const list = document.getElementById('pending-shipments-list') as HTMLElement;
        expect(list.textContent).toContain('Proyecto alojado');
        expect(list.textContent).toContain('Para:');
        // El DID se acorta, nunca se vierte entero en la fila.
        expect(list.textContent).not.toContain(entry.dest_did);

        const summary = document.getElementById('pending-shipments-summary') as HTMLElement;
        expect(summary).not.toBeNull();
        expect(summary.textContent).toContain('1 cambio(s) pendiente(s) en 1 proyecto(s)');
        expect((document.getElementById('parking-badge') as HTMLElement).textContent).toBe('1');

        const urls = fetchMock.mock.calls.map(c => c[0]);
        expect(urls.filter((u: string) => u.startsWith('/api/parking'))).toEqual(['/api/parking?view=pending']);
        expect(document.querySelectorAll('#pending-panel-modal').length).toBe(1);
    });

    it('en modo servidor consulta los dos buzones y usa una sola renderizadora', async () => {
        document.body.dataset.serverMode = 'on';
        mockEndpoints(
            jsonResponse([inboxRow, { ...inboxRow, ID: 8 }]),
            jsonResponse({ entries: [parkingRow], counts: {} }),
        );

        (document.getElementById('btn-pendientes') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 80));

        const list = document.getElementById('pending-shipments-list') as HTMLElement;
        expect(list.querySelectorAll('.parking-row').length).toBe(3);
        expect(list.textContent).toMatch(/Proyecto 42|42/);
        expect(list.textContent).toMatch(/Otro proyecto|otro/i);
        const summary = document.getElementById('pending-shipments-summary') as HTMLElement;
        expect(summary.textContent).toContain('3');
        expect((document.getElementById('parking-badge') as HTMLElement).textContent).toBe('3');
        const urls = fetchMock.mock.calls.map(c => c[0]);
        expect(urls.filter((u: string) => u === '/api/sync/inbox?all=1')).toHaveLength(1);
        expect(urls.filter((u: string) => u === '/api/parking?view=pending')).toHaveLength(1);
        expect(document.querySelectorAll('#pending-panel-modal').length).toBe(1);
    });

    it('en modo servidor deduplica por id+source sin perder las demás filas', async () => {
        document.body.dataset.serverMode = 'on';
        const duplicate = {
            ...parkingRow,
            id: 'inbox:7', raw_id: 7, source: 'pending_inbox',
            project_id: 42, project_name: 'Proyecto 42',
        };
        mockEndpoints(
            jsonResponse([inboxRow]),
            jsonResponse({ entries: [duplicate, parkingRow], counts: {} }),
        );

        (document.getElementById('btn-pendientes') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 80));

        const list = document.getElementById('pending-shipments-list') as HTMLElement;
        expect(list.querySelectorAll('.parking-row').length).toBe(2);
        expect((list.textContent?.match(/Proyecto 42|42/g) || []).length).toBeGreaterThanOrEqual(1);
        expect(list.querySelectorAll('.parking-row').length).toBe(2);
        expect((document.getElementById('parking-badge') as HTMLElement).textContent).toBe('2');
        const summary = document.getElementById('pending-shipments-summary') as HTMLElement;
        expect(summary.textContent).toContain('2');
    });

    it('si falla el inbox, las filas del parking siguen visibles y no hay toast', async () => {
        document.body.dataset.serverMode = 'on';
        mockEndpoints(errorResponse(503), jsonResponse({ entries: [parkingRow], counts: {} }));

        (document.getElementById('btn-pendientes') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 80));

        const list = document.getElementById('pending-shipments-list') as HTMLElement;
        expect(list.querySelectorAll('.parking-row').length).toBe(1);
        expect(list.textContent).toMatch(/Otro proyecto|otro/i);
        expect(list.textContent).not.toContain('No se pudieron cargar');
        const summary = document.getElementById('pending-shipments-summary') as HTMLElement;
        expect(summary.textContent).toContain('1 cambio(s) pendiente(s) en 1 proyecto(s)');
        expect(document.querySelectorAll('#toast-container .toast').length).toBe(0);
    });

    it('si falla el parking, las filas del inbox siguen visibles y no hay toast', async () => {
        document.body.dataset.serverMode = 'on';
        mockEndpoints(jsonResponse([inboxRow]), errorResponse(500));

        (document.getElementById('btn-pendientes') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 80));

        const list = document.getElementById('pending-shipments-list') as HTMLElement;
        expect(list.querySelectorAll('.parking-row').length).toBe(1);
        expect(list.textContent).toMatch(/Proyecto 42|42/);
        expect(list.textContent).not.toContain('No se pudieron cargar');
        const summary = document.getElementById('pending-shipments-summary') as HTMLElement;
        expect(summary.textContent).toContain('1 cambio(s) pendiente(s) en 1 proyecto(s)');
        expect(document.querySelectorAll('#toast-container .toast').length).toBe(0);
    });

    it('el panel del custodio no expone controles de decisión', async () => {
        document.body.dataset.serverMode = 'on';
        const cancellable = { ...parkingRow, source: 'pending_inbox', project_id: 42 };
        mockEndpoints(jsonResponse([inboxRow]), jsonResponse({ entries: [cancellable], counts: {} }));

        (document.getElementById('btn-pendientes') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 80));

        const list = document.getElementById('pending-shipments-list') as HTMLElement;
        expect(list.querySelectorAll('.parking-row').length).toBe(2);
        expect(list.querySelectorAll('button').length).toBe(0);
        expect(list.textContent).not.toMatch(/Aprobar|Rechazar|Revocar|Cancelar/);
    });
});
