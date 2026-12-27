// @vitest-environment jsdom
/**
 * REGRESIÓN B7 — el panel de servidor no puede aparecer en un nodo que no es
 * custodio, aunque una invitación o el reintento del `finally` vuelva a llamar
 * a loadServerDashboard. Evidencia real: se pulsa la acción delegada act_16.
 */
import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';

function jsonResponse(body: unknown, ok = true, status = 200): Response {
    return {
        ok,
        status,
        headers: { get: (n: string) => (n.toLowerCase() === 'content-type' ? 'application/json' : null) },
        json: async () => body,
        text: async () => JSON.stringify(body),
    } as unknown as Response;
}

const hostedRow = {
    id: 7,
    project_id: 1,
    project_name: 'Proyecto custodiado',
    name: 'Proyecto custodiado',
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
};

let fetchMock: ReturnType<typeof vi.fn>;

function mountDashboard() {
    document.body.innerHTML = `
        <div id="toast-container"></div>
        <div id="dashboard-server-mode" class="hidden"></div>
        <div id="dashboard-server-mgmt" class="hidden">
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
}

function clickRefresh() {
    (document.getElementById('refresh') as HTMLElement).click();
}

function flush(): Promise<void> {
    return new Promise(resolve => setTimeout(resolve, 60));
}

describe('B7 — gate de servidor por rol', () => {
    beforeAll(async () => {
        Object.defineProperty(globalThis, 'localStorage', {
            configurable: true,
            value: { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} },
        });
        await import('./dist/app.js');
    });

    beforeEach(() => {
        mountDashboard();
        fetchMock = vi.fn(async (url: string) => {
            if (url === '/api/remote-projects') return jsonResponse([hostedRow]);
            if (url === '/api/db/integrity') return jsonResponse({ findings: [] });
            if (url === '/api/contacts/' || url === '/api/contacts') return jsonResponse([ownerContact]);
            if (url === '/api/network/?action=set_server_mode') return jsonResponse({ ok: true });
            return jsonResponse({});
        });
        Object.defineProperty(globalThis, 'fetch', { configurable: true, writable: true, value: fetchMock });
        vi.spyOn(window, 'confirm').mockReturnValue(true);
    });

    it('un nodo confirmado como no-servidor nunca revela el panel ni consulta sus datos', async () => {
        document.body.dataset.serverMode = 'off';
        clickRefresh();
        await flush();

        const mgmt = document.getElementById('dashboard-server-mgmt') as HTMLElement;
        expect(mgmt.classList.contains('hidden')).toBe(true);
        expect(fetchMock.mock.calls.filter(c => c[0] === '/api/remote-projects')).toHaveLength(0);
    });

    it('sí lo revela en un nodo custodio real (setServerMode + act_16)', async () => {
        // 24.14-06 (etapa 1b): no window.setServerMode — flip via the real
        // act_50 settings toggle (checkbox dispatches on change).
        document.body.insertAdjacentHTML('beforeend', '<input type="checkbox" id="server-mode-toggle" data-action="act_50">');
        const modeToggle = document.getElementById('server-mode-toggle') as HTMLInputElement;
        modeToggle.checked = true;
        modeToggle.dispatchEvent(new window.Event('change', { bubbles: true }));
        await flush();
        document.body.dataset.serverMode = 'on';
        clickRefresh();
        await flush();

        const mgmt = document.getElementById('dashboard-server-mgmt') as HTMLElement;
        expect(mgmt.classList.contains('hidden')).toBe(false);
        expect((document.getElementById('servidor-projects') as HTMLElement).textContent)
            .toContain('Proyecto custodiado');
    });

    it('el reintento del finally no vuelve a mostrarlo si el rol cambió a no-servidor', async () => {
        document.body.dataset.serverMode = 'on';
        let resolveFirst!: () => void;
        const inflight = new Promise<void>(resolve => { resolveFirst = resolve; });
        fetchMock.mockImplementation((url: string) => {
            if (url === '/api/remote-projects') return inflight.then(() => jsonResponse([hostedRow]));
            if (url === '/api/db/integrity') return jsonResponse({ findings: [] });
            if (url === '/api/contacts/' || url === '/api/contacts') return jsonResponse([ownerContact]);
            return jsonResponse({});
        });

        // Dos pulsaciones: la segunda queda registrada como reintento pendiente.
        clickRefresh();
        clickRefresh();
        expect(fetchMock.mock.calls.filter(c => c[0] === '/api/remote-projects')).toHaveLength(1);

        document.body.dataset.serverMode = 'off';
        resolveFirst();
        await flush();

        const mgmt = document.getElementById('dashboard-server-mgmt') as HTMLElement;
        expect(mgmt.classList.contains('hidden')).toBe(true);
        expect(fetchMock.mock.calls.filter(c => c[0] === '/api/remote-projects')).toHaveLength(1);
    });
});
