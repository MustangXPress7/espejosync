// @vitest-environment jsdom
/**
 * D-24.10-01 (tracer): tab management + navigation moved out of app.js into
 * this module. These tests pin the extracted contracts directly against the
 * module: tab creation (local + remote), close semantics, saveTabs/loadTabs
 * persistence (including the stale `sentenciador-*` drop), and switchTab
 * state save/restore + ARIA panel sync.
 *
 * 24.14-03: the dependency bag is gone — no exported signature takes one.
 * Loaders are pinned through module mocks (projects-dashboard,
 * inbox-parking, detail rules) and shared state through the REAL
 * app-state.js live bindings, so a runtime serverMode flip is exactly the
 * production path (WR-01). The conexion branch crosses to its still
 * shell-resident loaders through the document CustomEvent and is pinned
 * by counting dispatches.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';

vi.mock('../projects/projects-dashboard.js', () => ({
    loadDashboard: vi.fn(),
    loadProjectTabData: vi.fn(),
    loadRemoteProjectTabData: vi.fn(),
    stopPingStatusPolling: vi.fn(),
    cancelParkingEntry: vi.fn(),
    ownerProjectSyncChipHtml: vi.fn((_id, attrs = '') =>
        `<button type="button" class="ball-chip ball-chip-btn ball-chip--sync-muted" data-action="projects-sync-detail"${attrs ? ' ' + attrs : ''}><span class="ball-chip-dot" aria-hidden="true"></span><span class="ball-chip-label">Comprobando…</span></button>`),
}));

vi.mock('../sync/inbox-parking.js', () => ({
    loadPendingInboxPanel: vi.fn(),
    startInboxPolling: vi.fn(),
    loadParkingInTransitPanel: vi.fn(),
    startParkingInTransitPolling: vi.fn(),
    refreshInboxBadge: vi.fn(),
}));

vi.mock('../projects/detail.js', () => ({
    initProjectDetailRules: vi.fn(),
}));

type TabsModule = typeof import('./app-tabs.js');
type DashboardMock = typeof import('../projects/projects-dashboard.js');
type InboxMock = typeof import('../sync/inbox-parking.js');
type DetailMock = typeof import('../projects/detail.js');
type AppStateModule = typeof import('../shell/app-state.js');

let tabs: TabsModule;
let dash: DashboardMock;
let inbox: InboxMock;
let detail: DetailMock;
let appState: AppStateModule;
let conexionEvents = 0;
const onConexionBridge = () => { conexionEvents++; };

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
    dash = await import('../projects/projects-dashboard.js');
    inbox = await import('../sync/inbox-parking.js');
    detail = await import('../projects/detail.js');
    appState = await import('../shell/app-state.js');
    tabs = await import('./app-tabs.js');
    vi.clearAllMocks();
    conexionEvents = 0;
    document.addEventListener('espejo:load-connections-data', onConexionBridge);
});

afterEach(() => {
    document.removeEventListener('espejo:load-connections-data', onConexionBridge);
});

describe('tab creation', () => {
    it('openProjectTab registers state, bar button and panel, and loads project data', () => {
        tabs.openProjectTab(7, 'Demo');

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
        // Owner-only actions in the local project view.
        expect(panel!.querySelector('#pd-btn-delete-project-7')).not.toBeNull();
        expect(panel!.querySelector('#pd-btn-invite-project-7')).not.toBeNull();
        expect(panel!.querySelector('#pd-btn-cambios-project-7')).not.toBeNull();
        expect(panel!.querySelector('#pd-btn-corona-project-7')).not.toBeNull();
        // Fused away (INV-18, 23.19-fix): reglas/persistentes live in the Rules window now.
        expect(panel!.querySelector('#pd-btn-persistent-project-7')).toBeNull();

        expect(dash.loadProjectTabData).toHaveBeenCalledWith('project-7');
        expect(dash.loadRemoteProjectTabData).not.toHaveBeenCalled();
    });

    it('opening the same project twice reuses the existing tab', () => {
        tabs.openProjectTab(7, 'Demo');
        tabs.openProjectTab(7, 'Demo');
        expect(tabs.openTabs.length).toBe(1);
        expect(document.querySelectorAll('.tab[data-tab="project-7"]').length).toBe(1);
    });

    it('openRemoteProjectTab namespaces the id and never loads local project data', () => {
        tabs.openRemoteProjectTab(3, 'Remoto');

        expect(tabs.openTabs).toEqual([{ id: 'project-remote-3', type: 'remote-project', label: 'Remoto', remoteId: 3 }]);
        expect(tabs.tabStates['project-remote-3']).toEqual({ remoteProject: null, filesCurrentPath: '/' });
        expect(dash.loadRemoteProjectTabData).toHaveBeenCalledWith('project-remote-3');
        expect(dash.loadProjectTabData).not.toHaveBeenCalled();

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
        tabs.openProjectTab(7, 'Uno');
        tabs.openProjectTab(8, 'Dos');
        expect(tabs.activeTabId).toBe('project-8');

        tabs.closeTab('project-8');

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
        tabs.openProjectTab(7, 'Uno');
        tabs.closeTab('project-7');

        expect(tabs.openTabs).toEqual([]);
        expect(tabs.activeTabId).toBe('dashboard');
        expect(dash.stopPingStatusPolling).toHaveBeenCalled();
        expect(dash.loadDashboard).toHaveBeenCalled();
    });

    it('WR-01 regression: clicking × after a runtime mode flip falls back with the NEW serverMode', () => {
        // Tab created under client mode…
        appState.setServerModeState(false);
        tabs.openProjectTab(7, 'Uno');
        expect(inbox.loadPendingInboxPanel).not.toHaveBeenCalled();

        // …then the mode toggles at runtime (setServerMode in app.js writes
        // the same app-state live binding through its setter).
        appState.setServerModeState(true);
        vi.clearAllMocks();

        const close = document.querySelector('.tab[data-tab="project-7"] .tab-close') as HTMLElement;
        expect(close, 'falta el botón × de la pestaña').not.toBeNull();
        close.click();

        // Fallback to dashboard must see the flipped mode through the live
        // binding — never a by-value snapshot captured at creation time.
        expect(tabs.activeTabId).toBe('dashboard');
        expect(inbox.loadPendingInboxPanel).toHaveBeenCalledTimes(1);
        expect(inbox.startInboxPolling).toHaveBeenCalledTimes(1);
    });

    it('closeTab ignores the fixed dashboard/conexion tabs', () => {
        tabs.closeTab('dashboard');
        tabs.closeTab('conexion');
        expect(tabs.openTabs).toEqual([]);
        expect(document.querySelector('[data-tab-content="dashboard"]')).not.toBeNull();
    });
});

describe('saveTabs / loadTabs persistence', () => {
    it('round-trips open tabs and the active tab through localStorage', async () => {
        tabs.openProjectTab(7, 'Uno');
        tabs.openRemoteProjectTab(3, 'Remoto');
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
        const active = restored.loadTabs();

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

        expect(tabs.loadTabs()).toBe('dashboard');
        expect(tabs.openTabs.map(t => t.id)).toEqual(['project-7']);
    });

    it('loadTabs falls back to dashboard on malformed storage', () => {
        localStorage.setItem('espejosync_tabs', '{not json');
        expect(tabs.loadTabs()).toBe('dashboard');
        expect(tabs.openTabs).toEqual([]);
    });
});

describe('switchTab', () => {
    it('saves and restores per-tab currentProject/filesCurrentPath', () => {
        tabs.openProjectTab(7, 'Uno');
        appState.setCurrentProject({ id: 7, name: 'Uno' });
        appState.setFilesCurrentPath('/carpeta');

        tabs.openProjectTab(8, 'Dos');
        expect(tabs.tabStates['project-7'].currentProject).toEqual({ id: 7, name: 'Uno' });
        expect(tabs.tabStates['project-7'].filesCurrentPath).toBe('/carpeta');
        // The fresh tab starts from its own (empty) state.
        expect(appState.currentProject).toBeNull();
        expect(appState.filesCurrentPath).toBe('/');

        tabs.switchTab('project-7');
        expect(appState.currentProject).toEqual({ id: 7, name: 'Uno' });
        expect(appState.filesCurrentPath).toBe('/carpeta');
    });

    it('keeps hidden/aria-selected in sync and stops ping polling when leaving projects', () => {
        tabs.openProjectTab(7, 'Uno');
        tabs.switchTab('dashboard');

        const panel = document.querySelector('[data-tab-content="dashboard"]') as HTMLElement;
        expect(panel.classList.contains('active')).toBe(true);
        expect(panel.hidden).toBe(false);
        const projectPanel = document.querySelector('[data-tab-content="project-7"]') as HTMLElement;
        expect(projectPanel.classList.contains('active')).toBe(false);
        expect(projectPanel.hidden).toBe(true);
        expect(document.querySelector('.tab[data-tab="dashboard"]')?.getAttribute('aria-selected')).toBe('true');
        expect(document.querySelector('.tab[data-tab="project-7"]')?.getAttribute('aria-selected')).toBe('false');
        expect(dash.stopPingStatusPolling).toHaveBeenCalled();
    });

    it('dashboard switch loads the dashboard loaders, plus inbox polling in server mode', () => {
        appState.setServerModeState(true);
        tabs.switchTab('dashboard');
        expect(dash.loadDashboard).toHaveBeenCalled();
        expect(inbox.refreshInboxBadge).toHaveBeenCalled();
        expect(inbox.loadPendingInboxPanel).toHaveBeenCalled();
        expect(inbox.startInboxPolling).toHaveBeenCalled();
    });

    it('conexion switch dispatches the shell bridge once; actividad is a no-op load', () => {
        tabs.switchTab('conexion');
        expect(conexionEvents).toBe(1);

        vi.clearAllMocks();
        tabs.loadTabData('actividad');
        expect(dash.loadDashboard).not.toHaveBeenCalled();
        expect(conexionEvents).toBe(1);
        expect(dash.loadProjectTabData).not.toHaveBeenCalled();
    });
});

describe('no-bag surface (24.14-03 replaces the partial-bag fail-fast pins)', () => {
    it('exported signatures take no dependency-bag parameter', () => {
        expect(tabs.switchTab.length).toBe(1);
        expect(tabs.loadTabData.length).toBe(1);
        expect(tabs.addTabToBar.length).toBe(1);
        expect(tabs.openProjectTab.length).toBe(2);
        expect(tabs.openRemoteProjectTab.length).toBe(2);
        expect(tabs.closeTab.length).toBe(1);
        expect(tabs.loadTabs.length).toBe(0);
        expect(tabs.navigateTo.length).toBe(1);
        expect(tabs.loadPageData.length).toBe(1);
    });

    it('switchTab works with no second argument and mutates state normally', () => {
        tabs.openProjectTab(7, 'Uno');
        expect(() => tabs.switchTab('dashboard')).not.toThrow();
        expect(tabs.activeTabId).toBe('dashboard');
        expect(dash.loadDashboard).toHaveBeenCalled();
    });
});

describe('real button clicks (WR-02)', () => {
    it('clicking a rendered tab button switches to it (btn.onclick captured at creation)', () => {
        tabs.openProjectTab(7, 'Uno');
        tabs.openProjectTab(8, 'Dos');
        expect(tabs.activeTabId).toBe('project-8');
        vi.clearAllMocks();

        const btn = document.querySelector('.tab[data-tab="project-7"]') as HTMLElement;
        btn.click();

        expect(tabs.activeTabId).toBe('project-7');
        expect(dash.loadProjectTabData).toHaveBeenCalledTimes(1);
        expect(dash.loadProjectTabData).toHaveBeenCalledWith('project-7');
    });

    it('clicking × on a non-active tab removes it without switching away from dashboard', () => {
        tabs.openProjectTab(7, 'Uno');
        tabs.openProjectTab(8, 'Dos');
        tabs.switchTab('dashboard');
        vi.clearAllMocks();

        const close = document.querySelector('.tab[data-tab="project-7"] .tab-close') as HTMLElement;
        expect(close, 'falta el botón × de la pestaña').not.toBeNull();
        close.click();

        expect(tabs.openTabs.map(t => t.id)).toEqual(['project-8']);
        expect(document.querySelector('.tab[data-tab="project-7"]')).toBeNull();
        expect(tabs.activeTabId).toBe('dashboard');
        expect(dash.loadProjectTabData).not.toHaveBeenCalled();
        expect(dash.loadRemoteProjectTabData).not.toHaveBeenCalled();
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

describe('loadProjectExtensionRules (direct import, 24.14-03)', () => {

    afterEach(() => {
        vi.clearAllMocks();
    });

    it('invokes the owning module with the parsed numeric project id and the shared container', () => {
        tabs.loadProjectExtensionRules('project-12');

        expect(detail.initProjectDetailRules).toHaveBeenCalledTimes(1);
        const calls = (detail.initProjectDetailRules as unknown as { mock: { calls: unknown[][] } }).mock.calls;
        expect(calls[0][0]).toBe(12);
        const modal = document.getElementById('project-rules-modal');
        const container = modal?.querySelector('#rules-extension-content');
        expect(container).not.toBeNull();
        expect(calls[0][1]).toBe(container);
    });

    it('never calls the module for a non-finite project id', () => {
        tabs.loadProjectExtensionRules('project-abc');
        tabs.loadProjectExtensionRules('dashboard');

        expect(detail.initProjectDetailRules).not.toHaveBeenCalled();
    });

    it('creates the shared container and invokes the owning module when absent (24.21-rectificacion)', () => {
        document.getElementById('rules-extension-content')?.remove();
        expect(() => tabs.loadProjectExtensionRules('project-12')).not.toThrow();
        expect(detail.initProjectDetailRules).toHaveBeenCalledTimes(1);
        const calls = (detail.initProjectDetailRules as unknown as { mock: { calls: unknown[][] } }).mock.calls;
        expect(calls[0][0]).toBe(12);
        expect(calls[0][1]).toBe(document.getElementById('rules-extension-content'));
        expect(document.getElementById('rules-extension-content')).not.toBeNull();
    });
});

describe('navigateTo / loadPageData delegations', () => {
    it('navigateTo switches panels; loadPageData only reloads data', () => {
        tabs.navigateTo('conexion');
        expect(tabs.activeTabId).toBe('conexion');
        expect(conexionEvents).toBe(1);

        vi.clearAllMocks();
        tabs.loadPageData('dashboard');
        expect(tabs.activeTabId).toBe('conexion');
        expect(dash.loadDashboard).toHaveBeenCalled();
    });
});
