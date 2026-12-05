// @vitest-environment jsdom
/**
 * Phase 23.18 (D-01 / D-05 / D-07): authority-signed deferred kinds ride the
 * SAME Pendientes renderer as change_delta. This test drives the real built
 * bundle through the existing panel (no new modal, renderer or button) exactly
 * like ui-batch-e19.test.ts does, and asserts the three Spanish labels plus the
 * canonical expired-state badge. Backend admission of expired rows into
 * view=alerts is covered separately by Go TestExpiredInboxRowSurfacesInAlertsView;
 * here we pin that the shared renderer stays honest and decision-free.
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

// db.InboxEntry goes out with Go field names; normalizeInboxShipment folds them
// into the canonical /api/parking row shape before the single renderer runs.
function deferredRow(id: number, kind: string, status = 'parked') {
    return {
        ID: id,
        ProjectID: 42,
        Kind: kind,
        Status: status,
        Attempts: 0,
        CreatedAt: '2026-11-26T10:00:00Z',
        DestDID: 'did:ed25519:COLABORADOR_LARGO_1234567890ABCDEF',
        Actor: 'autoridad',
        Payload: '{"token":"firmado-por-la-autoridad"}',
    };
}

let fetchMock: ReturnType<typeof vi.fn>;

function mockInbox(rows: unknown[]) {
    fetchMock = vi.fn(async (url: string) => {
        if (url === '/api/sync/inbox?all=1') return jsonResponse(rows);
        if (url === '/api/parking?view=pending') return jsonResponse({ entries: [], counts: {} });
        return jsonResponse({});
    });
    Object.defineProperty(globalThis, 'fetch', { configurable: true, writable: true, value: fetchMock });
}

describe('23.18 — kinds diferidos en el panel Pendientes existente', () => {
    beforeAll(async () => {
        Object.defineProperty(globalThis, 'localStorage', {
            configurable: true,
            value: { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} },
        });
        const dialogProto = (window as any).HTMLDialogElement && (window as any).HTMLDialogElement.prototype;
        if (dialogProto) {
            dialogProto.showModal = function () { this.classList.remove('hidden'); };
            dialogProto.close = function () { this.classList.add('hidden'); };
        }
        await import('../../dist/app.js');
    });

    beforeEach(() => {
        document.body.dataset.serverMode = 'on';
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
    });

    async function openPendingPanel() {
        (document.getElementById('btn-pendientes') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 80));
        return document.getElementById('pending-shipments-list') as HTMLElement;
    }

    it('muestra invitación, solicitud de contacto y aviso de revocación con etiquetas en español', async () => {
        mockInbox([
            deferredRow(1, 'project_invite'),
            deferredRow(2, 'contact_request'),
            deferredRow(3, 'hosted_copy_revoked'),
        ]);

        const list = await openPendingPanel();

        expect(list.querySelectorAll('.parking-row').length).toBe(3);
        const text = list.textContent || '';
        expect(text).toContain('Invitación de proyecto');
        expect(text).toContain('Solicitud de contacto');
        expect(text).toContain('Copia alojada revocada');
        // La normalización sustituye el literal del backend; no se filtra el kind crudo.
        expect(text).not.toContain('project_invite');
        expect(text).not.toContain('contact_request');
        expect(text).not.toContain('hosted_copy_revoked');
        // El panel del custodio es de solo lectura: ni Cancelar ni aprobar/rechazar/revocar.
        expect(list.querySelectorAll('button').length).toBe(0);
        expect(text).not.toMatch(/Aprobar|Rechazar|Revocar|Cancelar/);
        expect(document.getElementById('parking-badge')?.textContent).toBe('3');
    });

    it('una fila parqueada caducada conserva la etiqueta canónica de expiración sin decisiones', async () => {
        // El backend decide qué entra en view=alerts (TestExpiredInboxRowSurfacesInAlertsView);
        // aquí se fija que el MISMO renderizador rotula la fila expirada con honestidad.
        mockInbox([deferredRow(4, 'project_invite', 'expired')]);

        const list = await openPendingPanel();

        expect(list.querySelectorAll('.parking-row').length).toBe(1);
        const text = list.textContent || '';
        expect(text).toContain('Invitación de proyecto');
        expect(text).toContain('Retirado por la política de retención sin decisión');
        expect(text).not.toMatch(/aplicado|Aprobar|Rechazar|Revocar|Cancelar/);
        expect(list.querySelectorAll('button').length).toBe(0);
    });
});
