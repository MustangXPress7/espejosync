// @vitest-environment jsdom
/**
 * D-24.10-03: server dashboard/panel helpers moved out of app.js into this
 * module. These tests pin the extracted contracts directly against the
 * module: renderServerDashboardState loading/ready/error painting,
 * toggleClientSurfaces server/client surfacing, updateServerModeUI paint +
 * load trigger, and the B7 panel gate (serverPanelForbidden /
 * serverPanelAllowed, threat T-24.10-03) across every dataset/serverMode/
 * serverModeKnown combination. State crosses via the same deps bag app.js
 * builds in serverDashboardDeps(). decideJoinMode needs no tests here: it
 * already lives in join-mode-check.js and is covered by
 * join-mode-check.test.ts (verified, not duplicated).
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
// 24.14-06 (etapa 1b): ui/modal.js carries TS syntax in a .js file; the new
// owner-import edges reach it under vitest, so stub it like the sync suites.
vi.mock('../../ui/modal.js', () => ({ openModal: vi.fn(), closeModal: vi.fn() }));
// 24.14-06 (etapa 1b): features/projects/detail.js carries TS syntax in a .js file; the new
// owner-import edges reach it under vitest, so stub it like other suites.
vi.mock('../projects/detail.js', () => ({ initProjectDetailRules: vi.fn() }));
// 24.14-06 (etapa 1b): core/join-utils.js carries TS syntax in a .js file; reached via the new
// server-actions import edge, so stub it like the other TS-in-.js modules.
vi.mock('../../core/join-utils.js', () => ({ decodeJoinToken: vi.fn(() => null), extractJoinToken: vi.fn(() => null) }));
import {
    renderServerDashboardState,
    toggleClientSurfaces,
    updateServerModeUI,
    serverPanelForbidden,
    serverPanelAllowed,
    loadServerDashboard,
    loadServerDataFolder,
    renderConnectionBlocks,
    renderConnectionBlocksState,
    _resetServerDashboardForTests,
} from './server-dashboard.js';

function makeDeps(overrides: {
    serverMode?: unknown;
    serverModeKnown?: boolean;
    loadServerDashboard?: ReturnType<typeof vi.fn>;
} = {}) {
    const serverMode = 'serverMode' in overrides ? overrides.serverMode : false;
    const serverModeKnown = overrides.serverModeKnown ?? false;
    return {
        getServerMode: () => serverMode,
        getServerModeKnown: () => serverModeKnown,
        loadServerDashboard: overrides.loadServerDashboard ?? vi.fn(),
    };
}

function setDatasetMode(mode: string | undefined) {
    if (mode === undefined) delete document.body.dataset.serverMode;
    else document.body.dataset.serverMode = mode;
}

beforeEach(() => {
    document.body.innerHTML = `
        <span id="server-mode-badge" class="hidden"></span>
        <div id="dashboard-server-mode" class="hidden"></div>
        <div id="server-config-placeholder" class="hidden"></div>
        <div id="server-revert-section" class="hidden"></div>
        <input type="checkbox" id="server-mode-toggle">
        <div data-tab-content="dashboard"><div class="dash-columns" id="dash-normal"></div></div>
        <div id="dashboard-server-mgmt" class="hidden">
            <div id="servidor-loading"></div>
            <div id="servidor-error"><span id="servidor-error-text"></span></div>
            <div id="servidor-uptime"></div>
            <div id="servidor-integrity"></div>
            <div id="servidor-placeholder"></div>
            <div id="servidor-actions"></div>
        </div>
        <div data-client-surface id="client-surface-1"></div>
        <div data-client-surface id="client-surface-2"></div>`;
    setDatasetMode(undefined);
});

describe('renderServerDashboardState', () => {
    const display = (id: string) => (document.getElementById(id) as HTMLElement).style.display;

    it("paints 'loading': only the loading block visible, data rows and actions hidden", () => {
        renderServerDashboardState('loading');

        expect(display('servidor-loading')).toBe('');
        expect(display('servidor-error')).toBe('none');
        expect(display('servidor-uptime')).toBe('none');
        expect(display('servidor-integrity')).toBe('none');
        expect(display('servidor-placeholder')).toBe('none');
        expect(display('servidor-actions')).toBe('none');
    });

    it("paints 'ready': uptime row and actions visible, loading/error hidden", () => {
        renderServerDashboardState('ready');

        expect(display('servidor-loading')).toBe('none');
        expect(display('servidor-error')).toBe('none');
        expect(display('servidor-uptime')).toBe('');
        expect(display('servidor-actions')).toBe('');
    });

    it("paints 'error' with the given message, data rows hidden and actions visible (retry)", () => {
        renderServerDashboardState('error', 'No se pudo cargar el estado del servidor (boom).');

        expect(display('servidor-loading')).toBe('none');
        expect(display('servidor-error')).toBe('');
        expect((document.getElementById('servidor-error-text') as HTMLElement).textContent)
            .toBe('No se pudo cargar el estado del servidor (boom).');
        expect(display('servidor-uptime')).toBe('none');
        expect(display('servidor-integrity')).toBe('none');
        expect(display('servidor-placeholder')).toBe('none');
        expect(display('servidor-actions')).toBe('');
    });

    it("falls back to the default error text when no message is given", () => {
        renderServerDashboardState('error');

        expect((document.getElementById('servidor-error-text') as HTMLElement).textContent)
            .toBe('No se pudo cargar el estado del servidor.');
    });

    it('is a no-op (no throw) when the panel elements are missing', () => {
        document.body.innerHTML = '<span></span>';

        expect(() => renderServerDashboardState('loading')).not.toThrow();
        expect(() => renderServerDashboardState('ready')).not.toThrow();
        expect(() => renderServerDashboardState('error', 'x')).not.toThrow();
    });
});

describe('serverPanelForbidden / serverPanelAllowed (B7 gate, T-24.10-03)', () => {
    it('confirmed non-server node (dataset off): forbidden, never allowed', () => {
        setDatasetMode('off');

        expect(serverPanelForbidden(makeDeps({ serverMode: false, serverModeKnown: true }))).toBe(true);
        expect(serverPanelAllowed(makeDeps({ serverMode: false, serverModeKnown: true }))).toBe(false);
        // Even a stray serverMode=true cannot override a published 'off'.
        expect(serverPanelForbidden(makeDeps({ serverMode: true, serverModeKnown: true }))).toBe(true);
        expect(serverPanelAllowed(makeDeps({ serverMode: true, serverModeKnown: true }))).toBe(false);
    });

    it('resolved custodian (dataset on, serverMode true): allowed, not forbidden', () => {
        setDatasetMode('on');
        const deps = makeDeps({ serverMode: true, serverModeKnown: true });

        expect(serverPanelForbidden(deps)).toBe(false);
        expect(serverPanelAllowed(deps)).toBe(true);
    });

    it('resolved non-server role (known, serverMode false): forbidden, not allowed', () => {
        setDatasetMode('on');
        const deps = makeDeps({ serverMode: false, serverModeKnown: true });

        expect(serverPanelForbidden(deps)).toBe(true);
        expect(serverPanelAllowed(deps)).toBe(false);
    });

    it('role not resolved yet (known false, no dataset): neither forbidden nor allowed — panel not published', () => {
        setDatasetMode(undefined);
        const deps = makeDeps({ serverMode: false, serverModeKnown: false });

        expect(serverPanelForbidden(deps)).toBe(false);
        expect(serverPanelAllowed(deps)).toBe(false);
    });

    it('known false with serverMode true and no off dataset: allowed (strict serverMode === true only)', () => {
        setDatasetMode(undefined);

        // IN-02 (24.10 review): this combination is UNREACHABLE through the
        // production wiring — syncServerMode sets serverMode and
        // serverModeKnown together before any repaint (app.js), and
        // setServerMode only runs after resolution. The assertion pins the
        // verbatim predicate (strict `serverMode === true`, dataset !== 'off')
        // as extracted; it is not a contract that an unknown role should see
        // the panel. Do not "harden" the predicate here without revisiting
        // the B7 gate deliberately.
        expect(serverPanelAllowed(makeDeps({ serverMode: true, serverModeKnown: false }))).toBe(true);
        // Truthy is not enough: the gate is strict === true, as before extraction.
        expect(serverPanelAllowed(makeDeps({ serverMode: 1, serverModeKnown: true }))).toBe(false);
        expect(serverPanelAllowed(makeDeps({ serverMode: 'true', serverModeKnown: true }))).toBe(false);
    });

    it('without deps the gate fails closed for allowed and only dataset drives forbidden', () => {
        setDatasetMode('off');
        expect(serverPanelForbidden()).toBe(true);
        expect(serverPanelAllowed()).toBe(false);

        setDatasetMode(undefined);
        expect(serverPanelForbidden()).toBe(false);
        expect(serverPanelAllowed()).toBe(false);
    });
});

describe('toggleClientSurfaces', () => {
    it('hides every client surface with aria-hidden in server mode', () => {
        toggleClientSurfaces(makeDeps({ serverMode: true }));

        for (const id of ['client-surface-1', 'client-surface-2']) {
            const el = document.getElementById(id) as HTMLElement;
            expect(el.classList.contains('hidden')).toBe(true);
            expect(el.getAttribute('aria-hidden')).toBe('true');
        }
    });

    it('restores every client surface and removes aria-hidden in client mode', () => {
        const el = document.getElementById('client-surface-1') as HTMLElement;
        el.classList.add('hidden');
        el.setAttribute('aria-hidden', 'true');

        toggleClientSurfaces(makeDeps({ serverMode: false }));

        expect(el.classList.contains('hidden')).toBe(false);
        expect(el.hasAttribute('aria-hidden')).toBe(false);
        expect((document.getElementById('client-surface-2') as HTMLElement).classList.contains('hidden')).toBe(false);
    });

    it('is a no-op (no throw) when there are no client surfaces', () => {
        document.querySelectorAll('[data-client-surface]').forEach(el => el.remove());

        expect(() => toggleClientSurfaces(makeDeps({ serverMode: true }))).not.toThrow();
    });
});

describe('updateServerModeUI', () => {
    const hidden = (id: string) => (document.getElementById(id) as HTMLElement).classList.contains('hidden');

    it('server mode: paints server surfaces, hides the normal dashboard, checks the toggle and loads the panel when not painted yet', () => {
        const loadServerDashboard = vi.fn();

        updateServerModeUI(makeDeps({ serverMode: true, loadServerDashboard }));

        expect(hidden('server-mode-badge')).toBe(false);
        expect(hidden('dashboard-server-mode')).toBe(false);
        expect(hidden('server-config-placeholder')).toBe(false);
        expect(hidden('server-revert-section')).toBe(false);
        expect((document.getElementById('server-mode-toggle') as HTMLInputElement).checked).toBe(true);
        expect(hidden('dash-normal')).toBe(true);
        expect(loadServerDashboard).toHaveBeenCalledTimes(1);
        // Client surfaces follow the mode too (toggleClientSurfaces).
        expect(hidden('client-surface-1')).toBe(true);
        expect((document.getElementById('client-surface-1') as HTMLElement).getAttribute('aria-hidden')).toBe('true');
    });

    it('server mode with the management panel already painted: does not reload it', () => {
        const loadServerDashboard = vi.fn();
        (document.getElementById('dashboard-server-mgmt') as HTMLElement).classList.remove('hidden');

        updateServerModeUI(makeDeps({ serverMode: true, loadServerDashboard }));

        expect(loadServerDashboard).not.toHaveBeenCalled();
    });

    it('client mode: hides server surfaces and the management block, shows the normal dashboard, unchecks the toggle and never loads', () => {
        const loadServerDashboard = vi.fn();
        // Start from the painted-server state so every flip is observable.
        for (const id of ['server-mode-badge', 'dashboard-server-mode', 'server-config-placeholder', 'server-revert-section']) {
            (document.getElementById(id) as HTMLElement).classList.remove('hidden');
        }
        (document.getElementById('server-mode-toggle') as HTMLInputElement).checked = true;
        (document.getElementById('dash-normal') as HTMLElement).classList.add('hidden');
        (document.getElementById('dashboard-server-mgmt') as HTMLElement).classList.remove('hidden');

        updateServerModeUI(makeDeps({ serverMode: false, loadServerDashboard }));

        expect(hidden('server-mode-badge')).toBe(true);
        expect(hidden('dashboard-server-mode')).toBe(true);
        expect(hidden('server-config-placeholder')).toBe(true);
        expect(hidden('server-revert-section')).toBe(true);
        expect(hidden('dashboard-server-mgmt')).toBe(true);
        expect((document.getElementById('server-mode-toggle') as HTMLInputElement).checked).toBe(false);
        expect(hidden('dash-normal')).toBe(false);
        expect(loadServerDashboard).not.toHaveBeenCalled();
        // Client surfaces restored.
        expect(hidden('client-surface-1')).toBe(false);
        expect((document.getElementById('client-surface-1') as HTMLElement).hasAttribute('aria-hidden')).toBe(false);
    });

    it('is a no-op (no throw) when the dashboard elements are missing', () => {
        document.body.innerHTML = '<span></span>';

        expect(() => updateServerModeUI(makeDeps({ serverMode: true }))).not.toThrow();
        expect(() => updateServerModeUI(makeDeps({ serverMode: false }))).not.toThrow();
        expect(() => updateServerModeUI()).not.toThrow();
    });
});

// ---------------------------------------------------------------------------
// 24.11-01: connection blocks + dashboard data loading moved from app.js.
// Fakes mirror the seams app.js serverDashboardDeps() fills: api/fetch, pure
// helpers, app.js actions, and LIVE getters over a mutable state object (the
// WR-01 contract). No real network.

function jsonOk(body: unknown) {
    return { ok: true, status: 200, json: async () => body } as unknown as Response;
}

function makeLoaderState(overrides: {
    serverMode?: boolean;
    serverModeKnown?: boolean;
    transfer?: Record<string, unknown>;
    remoteProjects?: unknown[];
    contacts?: unknown[];
} = {}) {
    return {
        serverMode: overrides.serverMode ?? true,
        serverModeKnown: overrides.serverModeKnown ?? true,
        outgoing: new Set<unknown>(),
        lastContacts: [] as unknown[],
        pendingShares: { incoming: [], outgoing: [] },
        transfer: (overrides.transfer ?? {}) as Record<string, unknown>,
        remoteProjects: overrides.remoteProjects ?? [],
        contacts: overrides.contacts ?? [],
    };
}

function makeLoaderDeps(state: ReturnType<typeof makeLoaderState>) {
    const calls: string[] = [];
    const api = vi.fn(async (url: string) => {
        calls.push(url);
        if (url === '/api/remote-projects') return jsonOk(state.remoteProjects);
        if (url === '/api/db/integrity') return jsonOk({ findings: [] });
        if (url === '/api/contacts/') return jsonOk(state.contacts);
        if (url === '/api/server/data-folder') {
            return jsonOk({ path: '/data/espejosync', total_bytes: 3000000000, free_bytes: 2000000000, writable: true });
        }
        if (url.startsWith('/api/projects/exclusions')) return { ok: false, json: async () => [] } as unknown as Response;
        if (url.includes('/shared-projects')) return jsonOk({});
        return jsonOk({});
    });
    const deps = {
        // Live getters over mutable state (WR-01): flipping state fields must
        // be visible to the next call without rebuilding the bag by value.
        getServerMode: () => state.serverMode,
        getServerModeKnown: () => state.serverModeKnown,
        getOutgoingContactInvites: () => state.outgoing,
        getLastContactsCache: () => state.lastContacts,
        getPendingSharesState: () => state.pendingShares,
        getTransferState: () => state.transfer,
        PRESENCE_WINDOW_MS: 60000,
        api,
        escapeHtml: (s: unknown) => String(s ?? ''),
        shortContactURL: (s: string) => s,
        shortContactDID: (s: string) => s,
        formatBytes: (b: number) => `${b} B`,
        displayContactName: (c: { display_name?: string }) => c.display_name || '',
        contactStateLabel: () => 'Verificado',
        contactTypeLabel: () => 'Usuario',
        contactDetailStateLabel: () => 'Verificado',
        isAcceptedContact: (c: { verified_at?: string }) => !!c.verified_at,
        buildCollaboratorModel: vi.fn(() => []),
        renderSharedProjects: () => '',
        hasActiveInlineEdit: () => false,
        captureDashboardDetails: () => null,
        restoreDashboardDetails: vi.fn(),
        renderConnectionPresence: vi.fn(),
        dejarDeAlojar: vi.fn(),
        forzarSync: vi.fn(),
        inviteContact: vi.fn(),
        showCollaboratorLogs: vi.fn(),
        deleteContactMutual: vi.fn(),
        loadPendingInboxPanel: vi.fn(),
        startInboxPolling: vi.fn(),
        renderPendingSharesInConexiones: vi.fn(),
        renderPendingProjectShares: vi.fn(),
        hubCapacityReason: (d: { message?: string }) => d.message || '',
        renderCapacityWarning: () => '',
        setFieldErrorState: vi.fn(),
    };
    return { deps, calls, api };
}

function mountLoaderDom() {
    document.getElementById('dashboard-server-mgmt')!.insertAdjacentHTML('beforeend', `
        <div id="server-rules-list"></div>
        <div id="servidor-projects"></div>
        <div id="servidor-contacts"></div>
        <div><span id="servidor-integrity-text"></span></div>
        <span id="stat-server-projects"></span>
        <span id="stat-server-contacts"></span>`);
}

function mountPillDom() {
    document.body.insertAdjacentHTML('beforeend', `
        <div id="dash-projects">
            <div class="project-card" data-role="remote" data-remote-id="7">
                <span id="conn-progress-remote-7">Sin actividad</span>
                <span id="conn-bar-remote-7" class="progress-ring"></span>
            </div>
            <div class="project-card" data-role="owner" data-project-id="3">
                <span id="conn-presence-owner-3"></span>
                <span id="conn-progress-owner-3"></span>
                <span id="conn-bar-owner-3"></span>
            </div>
        </div>`);
}

describe('24.11-01 renderConnectionBlocks / renderConnectionBlocksState', () => {
    beforeEach(() => {
        _resetServerDashboardForTests();
        mountPillDom();
    });

    it('with a matching remote project: paints presence and registers the pill slot (idle = Sin actividad)', () => {
        const state = makeLoaderState({ transfer: {} });
        const { deps } = makeLoaderDeps(state);
        const rp = { id: 7, last_seen_at: new Date().toISOString() };

        renderConnectionBlocks([rp], deps);

        expect(deps.renderConnectionPresence).toHaveBeenCalledWith(rp);
        const line = document.getElementById('conn-progress-remote-7') as HTMLElement;
        expect(line.textContent).toBe('Sin actividad');
        expect(line.dataset.direction).toBe('');
        // Owner pill: neutral local slot, no invented presence.
        expect((document.getElementById('conn-presence-owner-3') as HTMLElement).textContent).toBe('Local');
    });

    it('without a matching remote project (no connections): no presence paint, slot still registered idle', () => {
        const state = makeLoaderState({ transfer: {} });
        const { deps } = makeLoaderDeps(state);

        renderConnectionBlocks([{ id: 99 }], deps);

        expect(deps.renderConnectionPresence).not.toHaveBeenCalled();
        expect((document.getElementById('conn-progress-remote-7') as HTMLElement).textContent).toBe('Sin actividad');
    });

    it("active push phase shows 'Enviando (P2P)' with percent and bytes; settled attempt returns to 'Sin actividad'", () => {
        const state = makeLoaderState({ transfer: { '7': { phase: 'push', active: true, bytes: 50, total: 100, transport: 'p2p' } } });
        const { deps } = makeLoaderDeps(state);
        renderConnectionBlocks([{ id: 7 }], deps);

        const line = document.getElementById('conn-progress-remote-7') as HTMLElement;
        expect(line.textContent).toBe('↑ Enviando (P2P) · 50% · 50 B / 100 B');
        expect(line.dataset.direction).toBe('push');
        expect((document.getElementById('conn-bar-remote-7') as HTMLElement).classList.contains('is-push')).toBe(true);

        // Settled/idle attempt (24.5-GAP): never a fake in-progress line again.
        renderConnectionBlocksState({ '7': { phase: 'push', active: true, idle: true, bytes: 50, total: 100 } }, deps);
        expect(line.textContent).toBe('Sin actividad');
        expect(line.dataset.direction).toBe('');
    });

    it("active pull phase shows 'Recibiendo' with the down arrow", () => {
        const state = makeLoaderState({ transfer: { '7': { phase: 'pull', active: true, bytes: 10, total: 0 } } });
        const { deps } = makeLoaderDeps(state);

        renderConnectionBlocks([{ id: 7 }], deps);

        const line = document.getElementById('conn-progress-remote-7') as HTMLElement;
        expect(line.textContent).toContain('↓ Recibiendo');
        expect(line.dataset.direction).toBe('pull');
    });

    it('WR-03: a partial bag fails fast with TypeError before painting anything', () => {
        const line = document.getElementById('conn-progress-remote-7') as HTMLElement;

        expect(() => renderConnectionBlocksState({ '7': { phase: 'push' } }, { formatBytes: undefined } as never)).toThrow(TypeError);
        expect(() => renderConnectionBlocks([{ id: 7 }], { getTransferState: undefined } as never)).toThrow(TypeError);
        expect(line.textContent).toBe('Sin actividad');
    });
});

describe('24.11-01 loadServerDataFolder', () => {
    beforeEach(() => {
        _resetServerDashboardForTests();
        document.body.insertAdjacentHTML('beforeend', `
            <input id="data-folder-path">
            <span id="data-folder-usage"></span>
            <div id="data-folder-capacity"></div>
            <span id="data-folder-error"></span>`);
    });

    it('loads the server data folder: paints path, usage and clears the field error', async () => {
        const { deps, calls } = makeLoaderDeps(makeLoaderState());

        await loadServerDataFolder(deps);

        expect(calls).toContain('/api/server/data-folder');
        const input = document.getElementById('data-folder-path') as HTMLInputElement;
        expect(input.value).toBe('/data/espejosync');
        expect(input.title).toBe('/data/espejosync');
        expect((document.getElementById('data-folder-usage') as HTMLElement).textContent).toBe('Uso: 1000000000 B de 3000000000 B');
        expect(deps.setFieldErrorState).toHaveBeenCalledWith('data-folder-path', 'data-folder-error', '');
    });

    it('a non-writable folder marks the field with the Spanish warning', async () => {
        const { deps, api } = makeLoaderDeps(makeLoaderState());
        api.mockImplementation(async () => jsonOk({ path: '/data/x', total_bytes: 0, free_bytes: 0, writable: false }));

        await loadServerDataFolder(deps);

        expect(deps.setFieldErrorState).toHaveBeenCalledWith('data-folder-path', 'data-folder-error', 'La ruta no es escribible');
    });

    it('WR-03: missing deps throw TypeError before any fetch', async () => {
        const { deps, api } = makeLoaderDeps(makeLoaderState());
        const partial = { ...deps, formatBytes: undefined };

        await expect(loadServerDataFolder(partial as never)).rejects.toThrow(TypeError);
        expect(api).not.toHaveBeenCalled();
    });
});

describe('24.11-01 loadServerDashboard (gate -> fetch -> render)', () => {
    beforeEach(() => {
        _resetServerDashboardForTests();
        mountLoaderDom();
    });

    it('non-operator (forbidden): hides the panel and fetches NO dashboard data', async () => {
        setDatasetMode('off');
        const { deps, calls } = makeLoaderDeps(makeLoaderState({ serverMode: false, serverModeKnown: true }));
        const mgmt = document.getElementById('dashboard-server-mgmt') as HTMLElement;
        mgmt.classList.remove('hidden');

        await loadServerDashboard(deps);

        expect(calls).toEqual([]);
        expect(mgmt.classList.contains('hidden')).toBe(true);
        expect((document.getElementById('servidor-loading') as HTMLElement).style.display).toBe('');
    });

    it('role not resolved yet (known false): not forbidden, data loads but the panel stays hidden (not allowed)', async () => {
        setDatasetMode(undefined);
        const { deps, calls } = makeLoaderDeps(makeLoaderState({ serverMode: false, serverModeKnown: false }));
        const mgmt = document.getElementById('dashboard-server-mgmt') as HTMLElement;

        await loadServerDashboard(deps);

        expect(calls).toContain('/api/remote-projects');
        expect(calls).toContain('/api/db/integrity');
        expect(mgmt.classList.contains('hidden')).toBe(true);
        // Rendered behind the gate: loading state replaced by ready rows.
        expect((document.getElementById('servidor-uptime') as HTMLElement).style.display).toBe('');
    });

    it('operator (allowed): fetches, unhides, renders projects, wires blocks/panels and the data folder', async () => {
        setDatasetMode('on');
        const rp = { id: 7, project_id: 11, name: 'Proyecto custodiado', member_count: 2, last_seen_at: new Date().toISOString(), has_files: true };
        const { deps, calls } = makeLoaderDeps(makeLoaderState({ serverMode: true, serverModeKnown: true, remoteProjects: [rp] }));
        const mgmt = document.getElementById('dashboard-server-mgmt') as HTMLElement;

        await loadServerDashboard(deps);

        expect(calls).toContain('/api/remote-projects');
        expect(calls).toContain('/api/db/integrity');
        expect(calls).toContain('/api/contacts/');
        expect(mgmt.classList.contains('hidden')).toBe(false);
        expect(document.getElementById('servidor-projects')!.textContent).toContain('Proyecto custodiado');
        expect(document.getElementById('stat-server-projects')!.textContent).toBe('1');
        expect((document.getElementById('servidor-integrity-text') as HTMLElement).textContent).toBe('Sin hallazgos');
        expect((document.getElementById('server-rules-list') as HTMLElement).textContent).toContain('Sin reglas por extensión');
        // Connection blocks rendered for the hosted project (idle slot).
        expect(deps.renderConnectionPresence).toHaveBeenCalledWith(expect.objectContaining({ id: 7 }));
        expect((document.getElementById('conn-progress-remote-7') as HTMLElement).textContent).toBe('Sin actividad');
        // Pending panel + polling + data folder ride along after ready.
        expect(deps.loadPendingInboxPanel).toHaveBeenCalledTimes(1);
        expect(deps.startInboxPolling).toHaveBeenCalledTimes(1);
        expect(deps.renderPendingSharesInConexiones).toHaveBeenCalledTimes(1);
        expect(deps.renderPendingProjectShares).toHaveBeenCalledTimes(1);
        await vi.waitFor(() => expect(calls).toContain('/api/server/data-folder'));
    });

    // 261215-u5o (INV-13): el cajón de registros consulta la actividad por
    // user_id local; sin remote_user_id el botón era un control muerto
    // (data-user-id="0") y ahora no se pinta.
    it('collaborator WITHOUT remote_user_id: no logs button is rendered (delete still is)', async () => {
        setDatasetMode('on');
        const state = makeLoaderState({
            serverMode: true,
            serverModeKnown: true,
            contacts: [{ id: 5, kind: 'server', verified_at: '2026-01-01T00:00:00Z' }],
        });
        state.lastContacts = [{ id: 5, remote_user_id: 0, did: 'did:ed25519:x', server_url: 'http://peer' }];
        const { deps } = makeLoaderDeps(state);
        (deps as { buildCollaboratorModel: unknown }).buildCollaboratorModel = vi.fn(() => [
            { contactId: 5, peerKey: 'pk5', displayName: 'Bosco', hostedCount: 1, presence: { state: 'nunca', lastSeen: null } },
        ]);

        await loadServerDashboard(deps);

        const contactsEl = document.getElementById('servidor-contacts')!;
        expect(contactsEl.textContent).toContain('Bosco');
        expect(contactsEl.querySelector('.contact-logs-btn')).toBeNull();
        expect(contactsEl.querySelector('.contact-delete-btn')).not.toBeNull();
    });

    it('collaborator WITH remote_user_id: logs button renders with that user and wires the drawer', async () => {
        setDatasetMode('on');
        const state = makeLoaderState({
            serverMode: true,
            serverModeKnown: true,
            contacts: [{ id: 5, kind: 'server', verified_at: '2026-01-01T00:00:00Z' }],
        });
        state.lastContacts = [{ id: 5, remote_user_id: 42, did: 'did:ed25519:x', server_url: 'http://peer' }];
        const { deps } = makeLoaderDeps(state);
        (deps as { buildCollaboratorModel: unknown }).buildCollaboratorModel = vi.fn(() => [
            { contactId: 5, peerKey: 'pk5', displayName: 'Bosco', hostedCount: 1, presence: { state: 'nunca', lastSeen: null } },
        ]);

        await loadServerDashboard(deps);

        const contactsEl = document.getElementById('servidor-contacts')!;
        const btn = contactsEl.querySelector('.contact-logs-btn') as HTMLButtonElement;
        expect(btn).not.toBeNull();
        expect(btn.dataset.userId).toBe('42');
        (btn as HTMLButtonElement).click();
        expect(deps.showCollaboratorLogs).toHaveBeenCalledWith(42);
    });

    it('WR-01 regression: flipping serverMode in the backing state is seen live by the same bag', async () => {
        const state = makeLoaderState({ serverMode: false, serverModeKnown: true });
        const { deps, calls } = makeLoaderDeps(state);
        setDatasetMode('off');

        await loadServerDashboard(deps);
        expect(calls).toEqual([]);

        // Runtime toggle (setServerMode in app.js): flip the backing value and
        // the published dataset, exactly as production does - no bag rebuild.
        state.serverMode = true;
        setDatasetMode('on');
        expect(deps.getServerMode()).toBe(true);

        await loadServerDashboard(deps);
        expect(calls).toContain('/api/remote-projects');
    });

    it('WR-03: a partial bag rejects with TypeError before gate paint or fetch', async () => {
        setDatasetMode('on');
        const { deps, api } = makeLoaderDeps(makeLoaderState());
        const mgmt = document.getElementById('dashboard-server-mgmt') as HTMLElement;

        await expect(loadServerDashboard({ ...deps, api: undefined } as never)).rejects.toThrow(TypeError);

        expect(api).not.toHaveBeenCalled();
        expect(mgmt.classList.contains('hidden')).toBe(true);
        expect((document.getElementById('servidor-loading') as HTMLElement).style.display).toBe('');
    });
});
