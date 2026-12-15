// @vitest-environment jsdom
/**
 * 23.19-06 (D-07 / G-23.19-1): the extension-rule chips must render on the REAL
 * project-detail tab and write through the already-mounted exclusions endpoint.
 * #main-content is mounted before importing the bundles because
 * createProjectTabContent (app.js) returns null without it — otherwise every
 * chip assertion below would be vacuous.
 *
 * Task 1 pins render + persistence; Task 2 pins honest state until the 2xx ack
 * (INV-12), Spanish error + rollback (INV-13) and removal through the same
 * endpoint, fused into the existing .pd-sidebar (INV-18).
 */
import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';
// 24.14-03: openProjectTab lives in features/ui/app-tabs.js (no window.*
// slice) and imports initProjectDetailRules from the owning detail.js.
// detail.js is TypeScript-flavoured JS that only esbuild's loader
// transpiles, so vitest takes the real implementation from its built
// bundle (same exported function the SPA runs).
vi.mock('../projects/detail.js', async () => {
    const dist = await import('../../dist/features/projects/detail.js');
    return { initProjectDetailRules: dist.initProjectDetailRules };
});
// 24.14-04: app-tabs -> projects-dashboard now imports users-contacts.js,
// whose chain reaches the TypeScript-flavoured ui/modal.js via ui/confirm;
// stub that seam (this flow never opens a modal through it).
vi.mock('../../ui/modal.js', () => ({ openModal: vi.fn(), closeModal: vi.fn() }));
// 24.14-06 (etapa 1b): core/join-utils.js is TS-flavoured JS reached via the new server-actions
// import edge in this suite's graph; stub it like the other TS-in-.js seams.
vi.mock('../../core/join-utils.js', () => ({ decodeJoinToken: vi.fn(() => null), extractJoinToken: vi.fn(() => null) }));
import { openProjectTab } from '../ui/app-tabs.js';

function jsonResponse(body: unknown): Response {
    return {
        ok: true,
        status: 200,
        headers: { get: (n: string) => (n.toLowerCase() === 'content-type' ? 'application/json' : null) },
        json: async () => body,
        text: async () => JSON.stringify(body),
    } as unknown as Response;
}

function errorResponse(status: number): Response {
    return {
        ok: false,
        status,
        headers: { get: () => 'application/json' },
        json: async () => ({ error: 'fallo de prueba' }),
        text: async () => '{"error":"fallo de prueba"}',
    } as unknown as Response;
}

async function waitFor(predicate: () => boolean, timeout = 2000): Promise<void> {
    const start = Date.now();
    while (!predicate()) {
        if (Date.now() - start > timeout) throw new Error('waitFor timed out');
        await new Promise(resolve => setTimeout(resolve, 10));
    }
}

function deferred(): { promise: Promise<void>; resolve: () => void } {
    let resolve!: () => void;
    const promise = new Promise<void>(done => { resolve = done; });
    return { promise, resolve };
}

let fetchMock: ReturnType<typeof vi.fn>;
let rules: Array<{ ext: string; rule: string }>;
let posts: Array<{ project_id: number; ext: string; rule: string }>;
let deletes: string[];
let postGate: { promise: Promise<void>; resolve: () => void } | null;

function mockEndpoints(postResponse: () => Response = () => jsonResponse({ ok: true })) {
    fetchMock = vi.fn(async (url: string, options?: RequestInit) => {
        const method = options?.method || 'GET';
        if (url === '/api/projects?id=42') {
            return jsonResponse({ id: 42, name: 'Proyecto', description: '', owner_id: 1 });
        }
        if (url === '/api/projects/persistent?project_id=42') {
            return jsonResponse([{ resource_path: 'scene.prproj' }]);
        }
        if (url === '/api/projects/exclusions' && method === 'POST') {
            posts.push(JSON.parse(String(options?.body || '{}')));
            const body = posts[posts.length - 1];
            if (postGate) await postGate.promise;
            const response = postResponse();
            if (response.ok) rules = [{ ext: body.ext, rule: body.rule }];
            return response;
        }
        if (url.startsWith('/api/projects/exclusions') && method === 'DELETE') {
            deletes.push(url);
            rules = [];
            return jsonResponse({ ok: true });
        }
        if (url.startsWith('/api/projects/exclusions') && method === 'GET') {
            return jsonResponse(rules);
        }
        if (url.startsWith('/api/files?')) return jsonResponse([]);
        if (url.startsWith('/api/projects/members') || url.startsWith('/api/projects/invites')
            || url.startsWith('/api/projects/known-members')) return jsonResponse([]);
        return jsonResponse({});
    });
    Object.defineProperty(globalThis, 'fetch', { configurable: true, writable: true, value: fetchMock });
}

function mountShell() {
    // 23.19-fix: the chips live in the merged «Reglas» window, not in the
    // project tab sidebar. The shell must mount the real shared container.
    document.body.innerHTML = '<div id="tab-bar"></div><div id="main-content"></div><div id="toast-container"></div>'
        + '<div id="rules-extension-content"></div>';
}

function openSurface(): HTMLElement {
    openProjectTab(42, 'Proyecto');
    return document.getElementById('rules-extension-content') as HTMLElement;
}

describe('23.19-06 — chips de regla por extensión en el detalle real de proyecto', () => {
    beforeAll(async () => {
        Object.defineProperty(globalThis, 'localStorage', {
            configurable: true,
            value: { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} },
        });
        (window as any).showToast = vi.fn();
        // 24.14-06 Task 2: capabilities cross via espejo:capabilities-request
        // (synchronous detail mutation), not a window global.
        document.addEventListener('espejo:capabilities-request', (ev: Event) => {
            ((ev as CustomEvent).detail as { capabilities: unknown }).capabilities = {
                project_id: 42, role: 'owner', can_manage_rules: true,
            };
        });
        mountShell();
        await import('../../dist/features/projects/detail.js');
        await import('../../dist/app.js');
    });

    beforeEach(() => {
        rules = [];
        posts = [];
        deletes = [];
        postGate = null;
        mountShell();
        mockEndpoints();
    });

    it('renderiza la extensión derivada de Persistentes y persiste el cambio desde la UI', async () => {
        const surface = openSurface();
        expect(surface).not.toBeNull();
        await waitFor(() => !!surface.querySelector('.ext-rule-row'));

        const text = surface.textContent || '';
        expect(text).toContain('Reglas por extensión');
        expect(text).toContain('.prproj');
        expect(text).toContain('Proyecto');
        expect(text).toContain('Excluir');
        expect(text).toContain('Persistente');

        const exclude = Array.from(surface.querySelectorAll('button'))
            .find(button => button.textContent === 'Excluir') as HTMLButtonElement | undefined;
        expect(exclude).toBeTruthy();
        exclude!.click();

        await waitFor(() => posts.length === 1);
        expect(posts[0]).toEqual({ project_id: 42, ext: '.prproj', rule: 'exclude' });
        await waitFor(() => surface.querySelector('.ext-rule-chip.selected')?.textContent === 'Excluir');
    });

    it('no afirma guardado hasta el ack 2xx y solo entonces pinta la selección durable (INV-12)', async () => {
        const gate = deferred();
        postGate = gate;
        const surface = openSurface();
        await waitFor(() => !!surface.querySelector('.ext-rule-row'));

        const exclude = Array.from(surface.querySelectorAll('button'))
            .find(button => button.textContent === 'Excluir') as HTMLButtonElement;
        exclude.click();
        await waitFor(() => !!surface.querySelector('.ext-rule-pending'));

        expect(surface.textContent).toContain('Guardando…');
        expect(surface.textContent).not.toContain('Guardado');
        expect(surface.textContent).not.toContain('éxito');
        expect(surface.querySelector('.ext-rule-chip.selected')?.textContent).toBe('Proyecto');
        expect((surface.querySelector('[data-rule-action="set"]') as HTMLButtonElement).disabled).toBe(true);

        gate.resolve();
        await waitFor(() => posts.length === 1);
        await waitFor(() => surface.querySelector('.ext-rule-chip.selected')?.textContent === 'Excluir');
        expect(surface.querySelector('.ext-rule-pending')).toBeNull();
    });

    it('revierte la selección anterior e informa el error en español si el POST falla (INV-13)', async () => {
        mockEndpoints(() => errorResponse(500));
        const surface = openSurface();
        await waitFor(() => !!surface.querySelector('.ext-rule-row'));

        const exclude = Array.from(surface.querySelectorAll('button'))
            .find(button => button.textContent === 'Excluir') as HTMLButtonElement;
        exclude.click();
        await waitFor(() => !!surface.querySelector('.ext-rule-error'));

        expect(posts.length).toBe(1);
        expect(surface.textContent).toContain('No se pudo guardar la regla');
        expect(surface.textContent).not.toContain('Guardado');
        expect(surface.querySelector('.ext-rule-chip.selected')?.textContent).toBe('Proyecto');
        expect((surface.querySelector('[data-rule-action="set"]') as HTMLButtonElement).disabled).toBe(false);
    });

    it('Quitar regla usa el endpoint existente y vuelve al valor derivado tras el ack (INV-18)', async () => {
        rules = [{ ext: '.prproj', rule: 'exclude' }];
        const surface = openSurface();
        await waitFor(() => !!surface.querySelector('[data-rule-action="remove"]'));
        expect(surface.querySelector('.ext-rule-chip.selected')?.textContent).toBe('Excluir');

        const remove = surface.querySelector('[data-rule-action="remove"]') as HTMLButtonElement;
        expect(remove.textContent).toBe('Quitar regla');
        remove.click();

        await waitFor(() => deletes.length === 1);
        expect(deletes[0]).toContain('/api/projects/exclusions?');
        expect(deletes[0]).toContain('ext=.prproj');
        await waitFor(() => surface.querySelector('.ext-rule-chip.selected')?.textContent === 'Proyecto');
        expect(surface.querySelector('[data-rule-action="remove"]')).toBeNull();
    });

    it('la regla «Proyecto» (include) también ofrece Quitar regla y Restablecer', async () => {
        rules = [{ ext: '.prproj', rule: 'include', source: 'project' }];
        const surface = openSurface();
        await waitFor(() => !!surface.querySelector('[data-rule-action="remove"]'));
        expect((surface.querySelector('[data-rule-action="remove"]') as HTMLButtonElement).textContent).toBe('Quitar regla');
        expect(surface.querySelector('.ext-rule-chip.selected')?.textContent).toBe('Proyecto');

        const reset = surface.querySelector('[data-rule-action="reset"]') as HTMLButtonElement;
        expect(reset).toBeTruthy();
        expect(reset.textContent).toBe('Restablecer reglas');
        reset.click();
        await waitFor(() => deletes.some(url => url.includes('reset=1')));
        await waitFor(() => surface.querySelector('[data-rule-action="remove"]') === null);
    });

    it('una regla general se muestra como General y no ofrece Quitar regla', async () => {
        rules = [{ ext: '.prproj', rule: 'project', source: 'global' }];
        const surface = openSurface();
        await waitFor(() => !!surface.querySelector('.ext-rule-row'));
        expect(surface.textContent).toContain('General');
        expect(surface.querySelector('[data-rule-action="remove"]')).toBeNull();
        expect(surface.querySelector('[data-rule-action="reset"]')).toBeNull();
    });
});
