// @vitest-environment jsdom
/**
 * E17 regression — the indicator paints only the route the backend publishes in
 * active_route. Real evidence: click "Actualizar estado" (act_120), which drives
 * refreshNetworkStatus -> /api/network/status -> updateNetworkStatusIndicator.
 * No client-side promotion from available_routes is allowed (INV-14).
 */
import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';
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

const tailcatRoute = {
    id: 'tailcat', state: 'up', healthy: true,
    label: 'Conectado (Tailcat)', reason: 'comprobado localmente', addr: '100.64.0.1:41641',
};
const lanRoute = {
    id: 'lan', state: 'up', healthy: true,
    label: 'Conectado (LAN)', reason: 'ruta local disponible', addr: '192.168.1.34',
};

function mountIndicator() {
    document.body.innerHTML = `
        <div id="toast-container"></div>
        <div id="net-status-indicator" class="net-status-indicator">
            <span id="topbar-net-status-dot"></span>
            <span id="topbar-net-status-text">Conectando...</span>
        </div>
        <button id="refresh-status" data-action="act_120">Actualizar estado</button>
    `;
}

function statusPayload(active: unknown, available: unknown[]) {
    return {
        mode: 'LAN', active_transport: 'LAN', healthy: true,
        last_check: new Date().toISOString(), fallback_count: 0,
        preferred_mode: 'auto', last_successful_mode: 'tailcat', server_mode: false,
        active_route: active, available_routes: available,
        addresses: { lan_ip: '192.168.1.34', tailcat_addr: '100.64.0.1:41641', external_url: '' },
    };
}

let currentPayload: unknown;

describe('E17 — etiqueta honesta de Tailcat en el arranque', () => {
    beforeAll(async () => {
        Object.defineProperty(globalThis, 'localStorage', {
            configurable: true,
            value: { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} },
        });
        Object.defineProperty(globalThis, 'fetch', {
            configurable: true,
            writable: true,
            value: vi.fn(async (url: string) => (url === '/api/network/status' ? jsonResponse(currentPayload) : jsonResponse({}))),
        });
        await import('./dist/app.js');
    });

    beforeEach(() => {
        mountIndicator();
        currentPayload = statusPayload(
            { id: 'unknown', state: 'down', healthy: false, label: 'Desconocido', reason: 'sin ruta disponible' },
            [tailcatRoute],
        );
    });

    it('no promueve Tailcat cuando la ruta activa está caída', async () => {
        // beforeEach publishes an unknown/down active_route with a healthy Tailcat
        // only in available_routes — the exact promotion E17 forbids.
        (document.getElementById('refresh-status') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 40));

        const text = document.getElementById('topbar-net-status-text') as HTMLElement;
        const indicator = document.getElementById('net-status-indicator') as HTMLElement;
        expect(text.textContent).toBe('Desconocido');
        expect(text.textContent).not.toContain('Tailcat');
        expect(indicator.classList.contains('error')).toBe(true);
    });

    it('muestra Conectado (Tailcat) cuando la ruta publicada está arriba', async () => {
        currentPayload = statusPayload(tailcatRoute, [tailcatRoute]);
        (document.getElementById('refresh-status') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 40));

        const text = document.getElementById('topbar-net-status-text') as HTMLElement;
        const indicator = document.getElementById('net-status-indicator') as HTMLElement;
        expect(text.textContent).toBe('Conectado (Tailcat)');
        expect(indicator.classList.contains('tailcat')).toBe(true);
    });

    it('no promueve Tailcat cuando la ruta activa LAN está sana (no inventa ruta)', async () => {
        currentPayload = statusPayload(lanRoute, [lanRoute, tailcatRoute]);
        (document.getElementById('refresh-status') as HTMLElement).click();
        await new Promise(resolve => setTimeout(resolve, 40));

        const text = document.getElementById('topbar-net-status-text') as HTMLElement;
        expect(text.textContent).toBe('Conectado (LAN)');
    });

    it('el arranque consulta el estado antes de iniciar el polling de 10s', () => {
        const app = readFileSync(resolve(process.cwd(), 'web/static/app.js'), 'utf8');
        const boot = app.slice(app.indexOf("document.addEventListener('DOMContentLoaded', async () => {"));
        const roleAt = boot.indexOf('await syncServerMode();');
        const statusAt = boot.indexOf('loadUnifiedStatus().catch(');
        const pollingAt = boot.indexOf('startNetworkStatusPolling();');
        expect(roleAt).toBeGreaterThan(-1);
        expect(statusAt).toBeGreaterThan(roleAt);
        expect(pollingAt).toBeGreaterThan(statusAt);
    });

    it('gate estático: ni la fuente ni el bundle reintroducen la promoción de rutas', () => {
        const root = process.cwd();
        const sources = [
            ['web/static/app.js', readFileSync(resolve(root, 'web/static/app.js'), 'utf8')],
            ['web/static/dist/app.js', readFileSync(resolve(root, 'web/static/dist/app.js'), 'utf8')],
        ] as const;

        for (const [name, text] of sources) {
            expect(text, `${name} no debe contener el ayudante retirado publishedRouteStatus`)
                .not.toContain('publishedRouteStatus');
            expect(text, `${name} no debe reescribir active_route desde una ruta de available_routes`)
                .not.toMatch(/active_route\s*:\s*(?:healthy|r)\b/);
        }

        const renderer = readFileSync(resolve(root, 'web/static/features/network/status.js'), 'utf8');
        expect(renderer, 'status.js debe seguir leyendo data.active_route').toContain('data.active_route');
        expect(renderer, 'status.js no debe decidir la etiqueta desde available_routes')
            .not.toContain('available_routes');
    });
});
