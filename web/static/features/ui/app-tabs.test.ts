// @vitest-environment jsdom
/**
 * D-24.10-01 (tracer): tab management + navigation moved out of app.js into
 * this module. These tests pin the extracted contracts directly against the
 * module: tab creation (local + remote), close semantics, saveTabs/loadTabs
 * persistence (including the stale `sentenciador-*` drop), and switchTab
 * state save/restore + ARIA panel sync. app.js only forwards via tabsDeps(),
 * so a fresh module instance with an explicit deps bag is the real surface.
 */
import { describe, it, expect, vi, beforeEach, beforeAll, afterEach } from 'vitest';

type TabsModule = typeof import('./app-tabs.js');

let tabs: TabsModule;

function makeDeps(overrides: Record<string, unknown> = {}) {
    // A `serverMode` override seeds the backing state; the bag itself only
    // ever ships the live getter (WR-01) — flipping `state.serverMode` after
    // creation is exactly what a runtime setServerMode toggle does in app.js.
    const { serverMode: initialServerMode, ...restOverrides } = overrides;
    const state: { currentProject: unknown; filesCurrentPath: string; serverMode: boolean } = {
        currentProject: null,
        filesCurrentPath: '/',
        serverMode: Boolean(initialServerMode),
    };
    const deps: Record<string, unknown> = {
        getCurrentProject: () => state.currentProject,
        setCurrentProject: (v: unknown) => { state.currentProject = v; },
        getFilesCurrentPath: () => state.filesCurrentPath,
        setFilesCurrentPath: (v: string) => { state.filesCurrentPath = v; },
        stopPingStatusPolling: vi.fn(),
        getServerMode: () => state.serverMode,
        loadDashboard: vi.fn(),
        refreshInboxBadge: vi.fn(),
        loadParkingInTransitPanel: vi.fn(),
        startParkingInTransitPolling: vi.fn(),
        loadPendingInboxPanel: vi.fn(),
        startInboxPolling: vi.fn(),
        loadNetwork: vi.fn(),
        loadAcercaDe: vi.fn(),
        loadIdentityCard: vi.fn(),
        loadContacts: vi.fn(),
        loadIncomingShares: vi.fn(() => Promise.resolve()),
        loadRemoteProjectTabData: vi.fn(),
        loadProjectTabData: vi.fn(),
        ...restOverrides,
    };
    return { deps, state };
}

beforeEach(async () => {
    vi.resetModules();
    localStorage.clear();
    document.body.innerHTML = `
        <div class="tab-bar" id="tab-bar" role="tablist">
            <button class="tab active" id="tab-dashboard" data-tab="dashboard" role="tab" aria-selected="true">Panel</button>
            <button class="tab" id="tab-conexion" data-tab="conexion" role="tab" aria-selected="false">Conexión</button>
        </div>
        <main id="main-content">
            <div class="tab-content active" id="tab-content-dashboard" data-tab-content="dashboard" role="tabpanel">dashboard</div>
            <div class="tab-content" id="tab-content-conexion" data-tab-content="conexion" role="tabpanel" hidden>conexion</div>
        </main>`;
    tabs = await import('./app-tabs.js');
});

describe('tab creation', () => {
    it('openProjectTab registers state, bar button and panel, and loads project data', () => {
        const { deps } = makeDeps();
        tabs.openProjectTab(7, 'Demo', deps);

        expect(tabs.openTabs).toEqual([{ id: 'project-7', type: 'project', label: 'Demo', projectId: 7 }]);
        expect(tabs.tabStates['project-7']).toEqual({ currentProject: null, filesCurrentPath: '/' });
        expect(tabs.activeTabId).toBe('project-7');

        const btn = document.querySelector('.tab[data-tab="project-7"]') as HTMLElement | null;
        expect(btn, 'falta el botón de la pestaña en la barra').not.toBeNull();
        expect(btn!.getAttribute('role')).toBe('tab');
        expect(btn!.getAttribute('aria-selected')).toBe('true');

        const panel = document.querySelector('[data-tab-content="project-7"]') as HTMLElement | null;
        expect(panel, 'falta el panel del proyecto').not.toBeNull();
        expect(panel!.classList.contains('active')).toBe(true);
        expect(panel!.hidden).toBe(false);
        // Owner-only toolbar lives in the local project view.
        expect(panel!.querySelector('#pd-btn-persistent-project-7')?.textContent).toContain('Reglas');
        expect(panel!.querySelector('#pd-btn-delete-project-7')).not.toBeNull();

        expect(deps.loadProjectTabData).toHaveBeenCalledWith('project-7');
        expect(deps.loadRemoteProjectTabData).not.toHaveBeenCalled();
    });

    it('opening the same project twice reuses the existing tab', () => {
        const { deps } = makeDeps();
        tabs.openProjectTab(7, 'Demo', deps);
        tabs.openProjectTab(7, 'Demo', deps);
        expect(tabs.openTabs.length).toBe(1);
        expect(document.querySelectorAll('.tab[data-tab="project-7"]').length).toBe(1);
    });

    it('openRemoteProjectTab namespaces the id and never loads local project data', () => {
        const { deps } = makeDeps();
        tabs.openRemoteProjectTab(3, 'Remoto', deps);

        expect(tabs.openTabs).toEqual([{ id: 'project-remote-3', type: 'remote-project', label: 'Remoto', remoteId: 3 }]);
        expect(tabs.tabStates['project-remote-3']).toEqual({ remoteProject: null, filesCurrentPath: '/' });
        expect(deps.loadRemoteProjectTabData).toHaveBeenCalledWith('project-remote-3');
        expect(deps.loadProjectTabData).not.toHaveBeenCalled();

        const panel = document.querySelector('[data-tab-content="project-remote-3"]') as HTMLElement | null;
        expect(panel, 'falta el panel remoto').not.toBeNull();
        expect(panel!.querySelector('#rp-btn-push-project-remote-3')).not.toBeNull();
        // Remote view carries no owner actions.
        expect(panel!.querySelector('#pd-btn-delete-project-remote-3')).toBeNull();
        expect(panel!.querySelector('#pd-btn-invite-project-remote-3')).toBeNull();
    });
});

describe('close', () => {
    it('closeTab removes tab, panel and state, and falls back to the last open tab', () => {
        const { deps } = makeDeps();
        tabs.openProjectTab(7, 'Uno', deps);
        tabs.openProjectTab(8, 'Dos', deps);
        expect(tabs.activeTabId).toBe('project-8');

        tabs.closeTab('project-8', deps);

        expect(tabs.openTabs.map(t => t.id)).toEqual(['project-7']);
        expect(tabs.tabStates['project-8']).toBeUndefined();
        expect(document.querySelector('[data-tab-content="project-8"]')).toBeNull();
        expect(document.querySelector('.tab[data-tab="project-8"]')).toBeNull();
        expect(tabs.activeTabId).toBe('project-7');
        // Persistence follows the close.
        const saved = JSON.parse(localStorage.getItem('espejosync_tabs') || '[]');
        expect(saved.map((t: { id: string }) => t.id)).toEqual(['project-7']);
    });

    it('closing the last project tab falls back to dashboard and stops ping polling', () => {
        const { deps } = makeDeps();
        tabs.openProjectTab(7, 'Uno', deps);
        tabs.closeTab('project-7', deps);

        expect(tabs.openTabs).toEqual([]);
        expect(tabs.activeTabId).toBe('dashboard');
        expect(deps.stopPingStatusPolling).toHaveBeenCalled();
        expect(deps.loadDashboard).toHaveBeenCalled();
    });

    it('WR-01 regression: clicking × after a runtime mode flip falls back with the NEW serverMode', () => {
        // Tab created under client mode (bag captured by the × button)…
        const { deps, state } = makeDeps();
        tabs.openProjectTab(7, 'Uno', deps);
        expect(deps.loadPendingInboxPanel).not.toHaveBeenCalled();

        // …then the mode toggles at runtime (setServerMode in app.js).
        state.serverMode = true;
        vi.clearAllMocks();

        const close = document.querySelector('.tab[data-tab="project-7"] .tab-close') as HTMLElement;
        expect(close, 'falta el botón × de la pestaña').not.toBeNull();
        close.click();

        // Fallback to dashboard must see the flipped mode through the same
        // bag the long-lived button captured at creation time.
        expect(tabs.activeTabId).toBe('dashboard');
        expect(deps.loadPendingInboxPanel).toHaveBeenCalledTimes(1);
        expect(deps.startInboxPolling).toHaveBeenCalledTimes(1);
    });

    it('closeTab ignores the fixed dashboard/conexion tabs', () => {
        const { deps } = makeDeps();
        tabs.closeTab('dashboard', deps);
        tabs.closeTab('conexion', deps);
        expect(tabs.openTabs).toEqual([]);
        expect(document.querySelector('[data-tab-content="dashboard"]')).not.toBeNull();
    });
});

describe('saveTabs / loadTabs persistence', () => {
    it('round-trips open tabs and the active tab through localStorage', async () => {
        const { deps } = makeDeps();
        tabs.openProjectTab(7, 'Uno', deps);
        tabs.openRemoteProjectTab(3, 'Remoto', deps);
        tabs.saveTabs();

        const saved = JSON.parse(localStorage.getItem('espejosync_tabs') || '[]');
        expect(saved).toEqual([
            { id: 'project-7', type: 'project', label: 'Uno', projectId: 7 },
            { id: 'project-remote-3', type: 'remote-project', label: 'Remoto', remoteId: 3 },
        ]);
        expect(localStorage.getItem('espejosync_active_tab')).toBe('project-remote-3');

        // Fresh module instance (new page load) restores from storage only.
        vi.resetModules();
        const restored = await import('./app-tabs.js');
        const { deps: deps2 } = makeDeps();
        const active = restored.loadTabs(deps2);

        expect(active).toBe('project-remote-3');
        expect(restored.openTabs.map(t => t.id)).toEqual(['project-7', 'project-remote-3']);
        expect(restored.tabStates['project-7']).toEqual({ currentProject: null, filesCurrentPath: '/' });
        expect(restored.tabStates['project-remote-3']).toEqual({ remoteProject: null, filesCurrentPath: '/' });
        expect(document.querySelector('.tab[data-tab="project-remote-3"]')).not.toBeNull();
    });

    it('drops stale sentenciador-* tabs inherited from an older session', () => {
        localStorage.setItem('espejosync_tabs', JSON.stringify([
            { id: 'sentenciador-9', type: 'sentenciador', label: 'Viejo' },
            { id: 'project-7', type: 'project', label: 'Uno', projectId: 7 },
        ]));
        localStorage.setItem('espejosync_active_tab', 'sentenciador-9');
        const { deps } = makeDeps();

        expect(tabs.loadTabs(deps)).toBe('dashboard');
        expect(tabs.openTabs.map(t => t.id)).toEqual(['project-7']);
    });

    it('loadTabs falls back to dashboard on malformed storage', () => {
        localStorage.setItem('espejosync_tabs', '{not json');
        const { deps } = makeDeps();
        expect(tabs.loadTabs(deps)).toBe('dashboard');
        expect(tabs.openTabs).toEqual([]);
    });
});

describe('switchTab', () => {
    it('saves and restores per-tab currentProject/filesCurrentPath', () => {
        const { deps, state } = makeDeps();
        tabs.openProjectTab(7, 'Uno', deps);
        state.currentProject = { id: 7, name: 'Uno' };
        state.filesCurrentPath = '/carpeta';

        tabs.openProjectTab(8, 'Dos', deps);
        expect(tabs.tabStates['project-7'].currentProject).toEqual({ id: 7, name: 'Uno' });
        expect(tabs.tabStates['project-7'].filesCurrentPath).toBe('/carpeta');
        // The fresh tab starts from its own (empty) state.
        expect(state.currentProject).toBeNull();
        expect(state.filesCurrentPath).toBe('/');

        tabs.switchTab('project-7', deps);
        expect(state.currentProject).toEqual({ id: 7, name: 'Uno' });
        expect(state.filesCurrentPath).toBe('/carpeta');
    });

    it('keeps hidden/aria-selected in sync and stops ping polling when leaving projects', () => {
        const { deps } = makeDeps();
        tabs.openProjectTab(7, 'Uno', deps);
        tabs.switchTab('dashboard', deps);

        const panel = document.querySelector('[data-tab-content="dashboard"]') as HTMLElement;
        expect(panel.classList.contains('active')).toBe(true);
        expect(panel.hidden).toBe(false);
        const projectPanel = document.querySelector('[data-tab-content="project-7"]') as HTMLElement;
        expect(projectPanel.classList.contains('active')).toBe(false);
        expect(projectPanel.hidden).toBe(true);
        expect(document.querySelector('.tab[data-tab="dashboard"]')?.getAttribute('aria-selected')).toBe('true');
        expect(document.querySelector('.tab[data-tab="project-7"]')?.getAttribute('aria-selected')).toBe('false');
        expect(deps.stopPingStatusPolling).toHaveBeenCalled();
    });

    it('dashboard switch loads the dashboard deps, plus inbox polling in server mode', () => {
        const { deps } = makeDeps({ serverMode: true });
        tabs.switchTab('dashboard', deps);
        expect(deps.loadDashboard).toHaveBeenCalled();
        expect(deps.refreshInboxBadge).toHaveBeenCalled();
        expect(deps.loadPendingInboxPanel).toHaveBeenCalled();
        expect(deps.startInboxPolling).toHaveBeenCalled();
    });

    it('conexion switch loads network/deps; actividad is a no-op load', () => {
        const { deps } = makeDeps();
        tabs.switchTab('conexion', deps);
        expect(deps.loadNetwork).toHaveBeenCalled();
        expect(deps.loadContacts).toHaveBeenCalled();
        expect(deps.loadIncomingShares).toHaveBeenCalled();

        vi.clearAllMocks();
        tabs.loadTabData('actividad', deps);
        expect(deps.loadDashboard).not.toHaveBeenCalled();
        expect(deps.loadNetwork).not.toHaveBeenCalled();
        expect(deps.loadProjectTabData).not.toHaveBeenCalled();
    });
});

describe('WR-03 partial-bag contract (fail fast before mutation)', () => {
    it('switchTab with a partial bag throws TypeError and leaves DOM/tab state untouched', () => {
        const { deps } = makeDeps();
        tabs.openProjectTab(7, 'Uno', deps);
        const panel = document.querySelector('[data-tab-content="project-7"]') as HTMLElement;
        expect(tabs.activeTabId).toBe('project-7');

        // Missing a dashboard loader…
        expect(() => tabs.switchTab('dashboard', { ...deps, loadDashboard: undefined })).toThrow(TypeError);
        // …or missing the core accessors entirely.
        expect(() => tabs.switchTab('dashboard', { getCurrentProject: deps.getCurrentProject })).toThrow(TypeError);
        expect(() => tabs.switchTab('dashboard')).toThrow(TypeError);

        // Nothing mutated: still on the project tab, panel still active/visible.
        expect(tabs.activeTabId).toBe('project-7');
        expect(panel.classList.contains('active')).toBe(true);
        expect(panel.hidden).toBe(false);
    });

    it('loadTabData validates before invoking any loader, not just the first missing one', () => {
        const { deps } = makeDeps();
        const partial = { ...deps, refreshInboxBadge: undefined };

        expect(() => tabs.loadTabData('dashboard', partial)).toThrow(TypeError);
        expect(deps.loadDashboard).not.toHaveBeenCalled();
    });
});

describe('real button clicks through the captured bag (WR-02)', () => {
    it('clicking a rendered tab button switches to it (btn.onclick captured at creation)', () => {
        const { deps } = makeDeps();
        tabs.openProjectTab(7, 'Uno', deps);
        tabs.openProjectTab(8, 'Dos', deps);
        expect(tabs.activeTabId).toBe('project-8');
        vi.clearAllMocks();

        const btn = document.querySelector('.tab[data-tab="project-7"]') as HTMLElement;
        btn.click();

        expect(tabs.activeTabId).toBe('project-7');
        expect(deps.loadProjectTabData).toHaveBeenCalledTimes(1);
        expect(deps.loadProjectTabData).toHaveBeenCalledWith('project-7');
    });

    it('clicking × on a non-active tab removes it without switching away from dashboard', () => {
        const { deps } = makeDeps();
        tabs.openProjectTab(7, 'Uno', deps);
        tabs.openProjectTab(8, 'Dos', deps);
        tabs.switchTab('dashboard', deps);
        vi.clearAllMocks();

        const close = document.querySelector('.tab[data-tab="project-7"] .tab-close') as HTMLElement;
        expect(close, 'falta el botón × de la pestaña').not.toBeNull();
        close.click();

        expect(tabs.openTabs.map(t => t.id)).toEqual(['project-8']);
        expect(document.querySelector('.tab[data-tab="project-7"]')).toBeNull();
        expect(tabs.activeTabId).toBe('dashboard');
        expect(deps.loadProjectTabData).not.toHaveBeenCalled();
        expect(deps.loadRemoteProjectTabData).not.toHaveBeenCalled();
    });
});

describe('renderRemoteProjectTab (direct coverage, WR-02)', () => {
    const btnDisplay = (k: string) =>
        (document.getElementById(`rp-btn-${k}-project-remote-3`) as HTMLElement).style.display;

    it('paints title/server/local and shows sync buttons for a healthy remote project', () => {
        tabs.createRemoteProjectTabContent('project-remote-3');
        tabs.renderRemoteProjectTab('project-remote-3', {
            project_id: 42, project_name: '  Remoto  ', server_url: 'http://srv:9595',
            local_path: '/home/user/remoto', revoked_at: null,
        });

        expect(document.getElementById('rp-name-project-remote-3')!.textContent).toBe('Remoto');
        expect(document.getElementById('rp-server-project-remote-3')!.textContent).toBe('http://srv:9595');
        expect(document.getElementById('rp-local-project-remote-3')!.textContent).toBe('Carpeta local: /home/user/remoto');
        for (const k of ['push', 'pull', 'review', 'backup']) expect(btnDisplay(k)).toBe('');
    });

    it('falls back to "Proyecto remoto #<id>" when the remote has no name', () => {
        tabs.createRemoteProjectTabContent('project-remote-3');
        tabs.renderRemoteProjectTab('project-remote-3', {
            project_id: 42, project_name: '   ', server_url: '', local_path: null, revoked_at: null,
        });

        expect(document.getElementById('rp-name-project-remote-3')!.textContent).toBe('Proyecto remoto #42');
        expect(document.getElementById('rp-local-project-remote-3')!.textContent).toBe('Sin ubicación asignada');
        // No local folder: nothing can sync yet.
        for (const k of ['push', 'pull', 'review', 'backup']) expect(btnDisplay(k)).toBe('none');
    });

    it('revoked remote: marks the server line and hides every sync button', () => {
        tabs.createRemoteProjectTabContent('project-remote-3');
        tabs.renderRemoteProjectTab('project-remote-3', {
            project_id: 42, project_name: 'Remoto', server_url: 'http://srv:9595',
            local_path: '/home/user/remoto', revoked_at: '2026-12-01T00:00:00Z',
        });

        expect(document.getElementById('rp-server-project-remote-3')!.textContent).toBe('http://srv:9595 · Revocado');
        for (const k of ['push', 'pull', 'review', 'backup']) expect(btnDisplay(k)).toBe('none');
    });
});

describe('loadProjectExtensionRules (direct coverage, WR-02)', () => {
    afterEach(() => {
        delete (window as unknown as Record<string, unknown>).initProjectDetailRules;
    });

    beforeEach(() => {
        document.body.insertAdjacentHTML('beforeend', '<div id="rules-extension-content"></div>');
    });

    it('invokes the window bridge with the parsed numeric project id and the shared container', () => {
        const bridge = vi.fn();
        (window as unknown as Record<string, unknown>).initProjectDetailRules = bridge;

        tabs.loadProjectExtensionRules('project-12');

        expect(bridge).toHaveBeenCalledTimes(1);
        expect(bridge.mock.calls[0][0]).toBe(12);
        expect(bridge.mock.calls[0][1]).toBe(document.getElementById('rules-extension-content'));
    });

    it('never calls the bridge for a non-finite project id', () => {
        const bridge = vi.fn();
        (window as unknown as Record<string, unknown>).initProjectDetailRules = bridge;

        tabs.loadProjectExtensionRules('project-abc');
        tabs.loadProjectExtensionRules('dashboard');

        expect(bridge).not.toHaveBeenCalled();
    });

    it('is a no-op without the bridge loaded (separate bundle not present)', () => {
        expect(() => tabs.loadProjectExtensionRules('project-12')).not.toThrow();
    });
});

describe('navigateTo / loadPageData delegations', () => {
    it('navigateTo switches panels; loadPageData only reloads data', () => {
        const { deps } = makeDeps();
        tabs.navigateTo('conexion', deps);
        expect(tabs.activeTabId).toBe('conexion');
        expect(deps.loadNetwork).toHaveBeenCalled();

        vi.clearAllMocks();
        tabs.loadPageData('dashboard', deps);
        expect(tabs.activeTabId).toBe('conexion');
        expect(deps.loadDashboard).toHaveBeenCalled();
    });
});

// WR-02 seam coverage: the module tests above use hand-built bags that mirror
// app.js tabsDeps(). This test instead drives the REAL app.js bundle (dist/,
// rebuilt by `npm test`) through its window.* surface — openProjectTab under
// server mode, a runtime setServerMode(false) toggle, then a click on the
// rendered × button. The fallback to dashboard must use the NEW mode: in
// client mode loadTabData must NOT fetch the server inbox panel
// (/api/sync/inbox?all=1 is loadPendingInboxPanel; the badge uses ?count=1
// and runs in both modes). With the pre-WR-01 by-value snapshot the stale
// bag would fetch ?all=1 here. Polling intervals are stubbed out so no
// 30s timers leak into the worker.
describe('app.js tabsDeps() seam via the dist bundle (WR-02)', () => {
    const flush = () => new Promise((resolve) => setTimeout(resolve, 30));

    beforeAll(async () => {
        await import('../../dist/app.js');
    });

    afterEach(() => {
        vi.unstubAllGlobals();
        vi.restoreAllMocks();
    });

    it('close-button click after a setServerMode toggle falls back with the new mode', async () => {
        document.body.insertAdjacentHTML('beforeend', `
            <div id="toast-container"></div>
            <div id="pending-inbox-list"></div>
            <span id="inbox-pending-badge"></span>
            <div id="parking-badge"></div>
            <span id="stat-server-projects"></span>
            <span id="stat-server-contacts"></span>
            <div id="pending-shipments-list"></div>`);
        const fetchMock = vi.fn(async () => ({
            ok: true,
            status: 200,
            headers: { get: () => 'application/json' },
            json: async () => ({}),
            text: async () => '{}',
        }));
        vi.stubGlobal('fetch', fetchMock);
        vi.stubGlobal('setInterval', () => 0);
        vi.spyOn(window, 'confirm').mockReturnValue(true);

        const w = window as unknown as Record<string, ((...args: never[]) => unknown)>;
        await w.setServerMode(true as never);
        w.openProjectTab(7 as never, 'Uno' as never);
        await flush();

        const created = document.querySelector('.tab[data-tab="project-7"] .tab-close');
        expect(created, 'app.js debió crear la pestaña con su botón ×').not.toBeNull();

        await w.setServerMode(false as never);
        fetchMock.mockClear();

        (created as HTMLElement).click();
        await flush();
        await flush();

        expect(document.querySelector('.tab[data-tab="project-7"]')).toBeNull();
        expect(document.querySelector('[data-tab-content="dashboard"]')!.classList.contains('active')).toBe(true);
        const inboxPanelFetches = fetchMock.mock.calls.filter(c => String(c[0]).includes('/api/sync/inbox?all=1'));
        expect(inboxPanelFetches, 'el fallback usó el serverMode viejo (snapshot) si pide el panel del inbox')
            .toHaveLength(0);
    });
});
