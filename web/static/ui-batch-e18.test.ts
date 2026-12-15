// @vitest-environment jsdom
/**
 * REGRESIÓN E18 — en el dashboard del custodio, el par que aloja proyectos es
 * la autoridad del proyecto: su badge debe decir "Propietario", no "Colaborador".
 * Evidencia real: se activa el modo servidor y se pulsa act_16.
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

const hostedRow = {
    id: 7,
    project_id: 1,
    project_name: 'Proyecto del propietario',
    name: 'Proyecto del propietario',
    server_url: 'http://192.168.1.39:9595',
    tailcat_addr: 'tcpOWNER.ts.net',
    member_count: 1,
    last_seen_at: new Date().toISOString(),
};

const ownerContact = {
    id: 1,
    did: 'did:ed25519:OWNER',
    display_name: 'propi2',
    tailcat_addr: 'tcpOWNER.ts.net',
    // D-11: an owner card requires an accepted contact; a pending row is
    // never presented as the authority of a hosted project.
    verified_at: '2026-01-01T00:00:00Z',
};

describe('E18 — badge de autoridad en el servidor', () => {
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
            <div id="dashboard-server-mode" class="hidden"></div>
            <div id="dashboard-server-mgmt">
                <div id="servidor-loading"></div>
                <div id="servidor-error"><span id="servidor-error-text"></span></div>
                <div id="servidor-projects"></div>
                <div id="servidor-contacts"></div>
                <div id="servidor-integrity" class="u-js-hidden"><span id="servidor-integrity-text"></span></div>
                <div id="servidor-placeholder"></div>
                <div id="servidor-actions"></div>
                <div id="pending-inbox-list"></div>
                <span id="stat-server-projects"></span>
                <span id="stat-server-contacts"></span>
                <span id="inbox-pending-badge"></span>
                <span id="parking-badge"></span>
                <div id="pending-shipments-list"></div>
            </div>
            <button id="refresh" data-action="act_16">Refrescar</button>
        `;
        Object.defineProperty(globalThis, 'fetch', {
            configurable: true,
            writable: true,
            value: vi.fn(async (url: string) => {
                if (url === '/api/remote-projects') return jsonResponse([hostedRow]);
                if (url === '/api/db/integrity') return jsonResponse({ findings: [] });
                if (url === '/api/contacts/' || url === '/api/contacts') return jsonResponse([ownerContact]);
                if (url === '/api/network/?action=set_server_mode') return jsonResponse({ ok: true });
                return jsonResponse({});
            }),
        });
        vi.spyOn(window, 'confirm').mockReturnValue(true);
    });

    it('la fila del propietario alojado se rotula Propietario y no Colaborador', async () => {
        // 24.14-06 (etapa 1b): no window.setServerMode — flip via the real
        // act_50 settings toggle (checkbox dispatches on change).
        document.body.insertAdjacentHTML('beforeend', '<input type="checkbox" id="server-mode-toggle" data-action="act_50">');
        const modeToggle = document.getElementById('server-mode-toggle') as HTMLInputElement;
        modeToggle.checked = true;
        modeToggle.dispatchEvent(new window.Event('change', { bubbles: true }));
        await new Promise(resolve => setTimeout(resolve, 60));
        document.body.dataset.serverMode = 'on';
        (document.getElementById('refresh') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 60));

        const contacts = document.getElementById('servidor-contacts') as HTMLElement;
        expect(contacts.textContent).toContain('propi2');
        const badge = contacts.querySelector('.collab-row .dash-role-badge');
        expect(badge).not.toBeNull();
        expect((badge as HTMLElement).textContent).toBe('Propietario');
        expect((badge as HTMLElement).getAttribute('title')).toContain('Autoridad');
        expect(contacts.textContent).not.toContain('>Colaborador<');
    });
});
