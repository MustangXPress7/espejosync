// @vitest-environment jsdom
/**
 * D-24.10-01 (tracer): tab management + navigation moved out of app.js into
 * this module. These tests pin the extracted contracts directly against the
 * module: tab creation (local + remote), close semantics, saveTabs/loadTabs
 * persistence (including the stale `sentenciador-*` drop), and switchTab
 * state save/restore + ARIA panel sync. app.js only forwards via tabsDeps(),
 * so a fresh module instance with an explicit deps bag is the real surface.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';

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
