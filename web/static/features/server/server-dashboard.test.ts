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
import {
    renderServerDashboardState,
    toggleClientSurfaces,
    updateServerModeUI,
    serverPanelForbidden,
    serverPanelAllowed,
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
