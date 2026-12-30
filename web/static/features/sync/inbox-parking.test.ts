// @vitest-environment jsdom
/**
 * D-24.9-01/08 (wave 1, tracer): the inbox/parking block moved out of app.js.
 * These tests assert the extracted module's own contracts (pure helpers,
 * renderer output, dependency-bag wiring) and that app.js no longer owns a
 * second renderer / poller. The app.js-slicing gates retargeted here keep the
 * same strength as before the move — no assertion is merely dropped.
 *
 * 24.14-05: the scoped chain (renderPendingInboxEntries, renderParkingEntry,
 * fetchPendingShipmentSource, loadPendingShipments, refreshPendingState,
 * refreshInboxBadge) lost its bag and imports its owners directly. Tests now
 * mock core/api.js and transfer-actions.js at the module level.
 * loadPendingInboxPanel/startInboxPolling/openPendingPanel and the
 * pending-shares renderers keep their bag until P6.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import {
    inboxEntryValue,
    formatInboxTimestamp,
    formatParkingTime,
    DEFERRED_PARKING_KIND_LABELS,
    normalizeParkingKind,
    renderPendingInboxEntries,
    setPendingShipmentsSummary,
    normalizeInboxShipment,
    pendingShipmentKey,
    dedupePendingShipments,
    renderParkingEntry,
    renderPendingProjectShares,
    refreshInboxBadge,
    refreshPendingState,
    matchShareToContact,
    pendingShareCardHtml as reExportedCardHtml,
    bindShareCardActions as reExportedBindActions,
    partitionPendingShares as reExportedPartition,
} from './inbox-parking.js';
import {
    escapeHtml,
    getParkingSourceLabel,
    getParkingSourceBadge,
    getParkingStateLabel,
    isCancellableParkingEntry,
    renderCancelButton,
} from './parking-view.js';
import { pendingShareCardHtml } from '../network/share-card.js';
import { bindShareCardActions } from '../network/share-card.js';
import { partitionPendingShares } from './pending-invites.js';
import { loadTabData } from '../ui/app-tabs.js';

// 24.14-03: app-tabs.js imports initProjectDetailRules from the owning
// detail.js (no window.* read) and its project loaders from
// projects-dashboard.js. detail.js is TypeScript-flavoured JS that only
// esbuild's loader transpiles, so this suite stubs that seam (the inbox
// branch under test never opens project detail rules).
vi.mock('../projects/detail.js', () => ({ initProjectDetailRules: vi.fn() }));
// 24.14-05: the scoped chain imports apiRaw and cancelParkingEntry directly.
// Mock both at the module level; tests drive apiRaw via the hoisted spy.
const apiMocks = vi.hoisted(() => ({
    apiRaw: vi.fn(),
    cancelParkingEntry: vi.fn(),
}));
vi.mock('../../core/api.js', () => ({
    apiRaw: apiMocks.apiRaw,
}));
vi.mock('./transfer-actions.js', () => ({
    cancelParkingEntry: apiMocks.cancelParkingEntry,
}));

// 24.14-03: app-tabs.js imports its page loaders from the owning modules
// (no deps bag). This suite only drives the dashboard branch, so the
// projects-dashboard loader is a module-mock spy; the inbox badge still
// paints through the real refreshInboxBadge via apiRaw/fetch below.
const projectsMocks = vi.hoisted(() => ({ loadDashboard: vi.fn() }));
vi.mock('../projects/projects-dashboard.js', () => ({
    loadDashboard: projectsMocks.loadDashboard,
    loadProjectTabData: vi.fn(),
    loadRemoteProjectTabData: vi.fn(),
    stopPingStatusPolling: vi.fn(),
    shortContactDID: (d: string) => String(d || '').slice(0, 12),
    cancelParkingEntry: vi.fn(),
    ownerProjectSyncChipHtml: vi.fn(() => ''),
}));

// 24.14-06 etapa 1a: the pending-shares renderers import the accept/reject
// owners directly from sync-actions.js; stub that seam at module level so
// this suite never pulls the sync-actions graph (users-contacts/modal.js).
const syncShareMocks = vi.hoisted(() => ({
    acceptShareDirect: vi.fn(),
    showAcceptShareModal: vi.fn(),
    rejectShareDirect: vi.fn(),
    rejectShare: vi.fn(),
}));
vi.mock('./sync-actions.js', () => ({
    acceptShareDirect: syncShareMocks.acceptShareDirect,
    showAcceptShareModal: syncShareMocks.showAcceptShareModal,
    rejectShareDirect: syncShareMocks.rejectShareDirect,
    rejectShare: syncShareMocks.rejectShare,
    initSyncActions: vi.fn(),
    loadIncomingShares: vi.fn(async () => {}),
    pollAcceptPullProgress: vi.fn(),
}));

// 24.14-06 etapa 1a: live mode state flips through the real app-state setters.
import { setServerModeState, setLastContactsCache } from '../shell/app-state.js';

const root = resolve(process.cwd());

function jsonResponse(body: unknown): Response {
    return {
        ok: true,
        status: 200,
        headers: { get: (n: string) => (n.toLowerCase() === 'content-type' ? 'application/json' : null) },
        json: async () => body,
        text: async () => JSON.stringify(body),
    } as unknown as Response;
}

const renderDeps = {
    escapeHtml,
    shortContactDID: (d: string) => String(d || '').slice(0, 12),
    getParkingSourceLabel,
    getParkingSourceBadge,
    getParkingStateLabel,
    isCancellableParkingEntry,
    renderCancelButton,
};

describe('inbox-parking — pure helpers moved out of app.js', () => {
    it('inboxEntryValue accepts Go and snake_case names in priority order', () => {
        const entry = { project_id: 7, ProjectID: 9, Kind: 'project_invite' };
        expect(inboxEntryValue(entry, ['ProjectID', 'project_id'])).toBe(9);
        expect(inboxEntryValue(entry, ['Missing', 'Kind'])).toBe('project_invite');
        expect(inboxEntryValue(entry, ['Nope'])).toBeUndefined();
        expect(inboxEntryValue(null, ['ID'])).toBeUndefined();
    });

    it('formatInboxTimestamp is honest for empty and invalid values', () => {
        expect(formatInboxTimestamp('')).toBe('---');
        expect(formatInboxTimestamp(undefined)).toBe('---');
        expect(formatInboxTimestamp('not-a-date')).toBe('not-a-date');
        expect(formatInboxTimestamp('2026-01-02T03:04:05Z')).toContain('2026');
    });

    it('formatParkingTime keeps the original value when it cannot parse', () => {
        expect(formatParkingTime('')).toBe('');
        expect(formatParkingTime('malformed')).toBe('malformed');
        expect(formatParkingTime('2026-01-02T03:04:05Z')).toMatch(/\d{1,2}\/\d{1,2}\/\d{2,4}/);
    });

    it('normalizeParkingKind maps signed deferred kinds and passes others through', () => {
        expect(Object.keys(DEFERRED_PARKING_KIND_LABELS)).toHaveLength(4);
        expect(normalizeParkingKind('project_invite')).toBe('Invitación de proyecto');
        expect(normalizeParkingKind('contact_request')).toBe('Solicitud de contacto');
        expect(normalizeParkingKind('hosted_copy_revoked')).toBe('Copia alojada revocada');
        expect(normalizeParkingKind('member_added')).toBe('Se ha unido un miembro');
        expect(normalizeParkingKind('change_delta')).toBe('change_delta');
        expect(normalizeParkingKind('')).toBe('cambio');
    });

    it('normalizeInboxShipment folds db.InboxEntry Go fields into the canonical parking row', () => {
        const row = normalizeInboxShipment({
            ID: 12, ProjectID: 42, Kind: 'project_invite', Status: 'parked',
            Attempts: 2, CreatedAt: '2026-01-02T03:04:05Z',
            DestDID: 'did:ed25519:DESTINO', Actor: 'autoridad',
        });
        expect(row).toMatchObject({
            id: 'inbox:12', raw_id: 12, source: 'pending_inbox', direction: 'to_authority',
            state: 'parked', project_id: 42, kind: 'project_invite', attempts: 2,
            dest_did: 'did:ed25519:DESTINO', origin: 'autoridad',
        });
        expect(normalizeInboxShipment(null)).toBeNull();
    });

    it('pendingShipmentKey and dedupePendingShipments use source+id identity', () => {
        expect(pendingShipmentKey({ source: 'owner_push', id: 'owner_push:5' })).toBe('owner_push\0owner_push:5');
        expect(pendingShipmentKey({ source: 'bridge_queues', raw_id: 7 })).toBe('bridge_queues\u0000' + '7');
        expect(pendingShipmentKey(null)).toBeNull();
        const rows = [
            { source: 'pending_inbox', id: 'inbox:1' },
            { source: 'pending_inbox', id: 'inbox:1' },
            { source: 'owner_push', id: 'owner_push:1' },
        ];
        expect(dedupePendingShipments(rows)).toHaveLength(2);
    });

    it('matchShareToContact correlates only by normalized display name', () => {
        expect(matchShareToContact(
            { from_name: '  Propietario ', from_url: 'http://other' },
            [{ display_name: 'propietario' }],
        )).toEqual({ display_name: 'propietario' });
        expect(matchShareToContact({ from_name: 'Nadie' }, [{ display_name: 'Otro' }])).toBeNull();
    });

    it('re-exports share-card / pending-invites helpers instead of duplicating them', () => {
        expect(reExportedCardHtml).toBe(pendingShareCardHtml);
        expect(reExportedBindActions).toBe(bindShareCardActions);
        expect(reExportedPartition).toBe(partitionPendingShares);
    });
});

describe('inbox-parking — renderer output contracts', () => {
    it('renderParkingEntry escapes content, keeps data-id/data-source and only renders a real cancel button', () => {
        const entry = {
            project_name: 'Proyecto <b>', kind: 'project_invite', source: 'pending_inbox',
            state: 'parked', raw_id: 5, id: 'inbox:5', path: '/a&b', origin: 'Autoría',
            created_at: '2026-01-02T03:04:05Z', attempts: 2,
            dest_did: 'did:ed25519:COLABORADOR_LARGO_1234567890ABCDEF',
        };
        const html = renderParkingEntry(entry, {});
        expect(html).toContain('Invitación de proyecto');
        expect(html).toContain('&lt;b&gt;');
        expect(html).toContain('/a&amp;b');
        expect(html).toContain('data-id="5"');
        expect(html).toContain('data-source="pending_inbox"');
        expect(html).toContain('parking-cancel-btn');
        expect(html).toContain('2 intento(s)');
    });

    it('renderParkingEntry with allowCancel:false is read-only (custodian view)', () => {
        const entry = { project_name: 'p', kind: 'change_delta', source: 'owner_push', state: 'parked', raw_id: 5 };
        expect(renderParkingEntry(entry, {})).toContain('parking-cancel-btn');
        expect(renderParkingEntry(entry, { allowCancel: false })).not.toContain('parking-cancel-btn');
    });

    it('renderPendingInboxEntries renders escaped rows and an honest empty state', () => {
        document.body.innerHTML = '<div id="pending-inbox-list"></div>';
        renderPendingInboxEntries([], 'pending-inbox-list');
        expect(document.getElementById('pending-inbox-list')!.textContent).toContain('Sin peticiones pendientes');
        renderPendingInboxEntries([
            { ID: 3, ProjectID: 9, Kind: '<kind>', Status: 'parked', Attempts: 1, CreatedAt: '2026-01-02T03:04:05Z' },
        ], 'pending-inbox-list');
        const html = document.getElementById('pending-inbox-list')!.innerHTML;
        expect(html).toContain('<th>Intentos</th>');
        expect(html).toContain('&lt;kind&gt;');
        expect(html).toContain('<td>3</td>');
    });

    it('setPendingShipmentsSummary collapses Go and snake_case project ids', () => {
        document.body.innerHTML = '<dialog id="pending-panel-modal"><div class="alerts-panel-toolbar"><p>Envíos</p></div></dialog>';
        setPendingShipmentsSummary([{ ProjectID: 7 }, { project_id: 7 }, { project_id: 8, project_name: 'Otro' }]);
        expect(document.getElementById('pending-shipments-summary')!.textContent)
            .toContain('3 cambio(s) pendiente(s) en 2 proyecto(s)');
    });
});

describe('inbox-parking — scoped chain behaviour (24.14-05)', () => {
    beforeEach(() => {
        document.body.innerHTML = `
            <span id="parking-badge">3</span>
            <div id="pending-shipments-list"></div>
            <dialog id="pending-panel-modal"><div class="alerts-panel-toolbar"><p>Envíos</p></div></dialog>
        `;
        document.body.dataset.serverMode = 'off';
        vi.clearAllMocks();
    });

    it('loadPendingShipments reads /api/parking, updates the badge and wires cancel buttons', async () => {
        const api = vi.fn(async (url: string) => {
            expect(url).toBe('/api/parking?view=pending');
            return jsonResponse([{
                id: 'inbox:5', raw_id: 5, source: 'pending_inbox', state: 'parked',
                project_name: 'Proyecto', kind: 'project_invite',
            }]);
        });
        apiMocks.apiRaw.mockImplementation(api);
        const { loadPendingShipments } = await import('./inbox-parking.js');
        await loadPendingShipments();

        expect(document.getElementById('parking-badge')!.textContent).toBe('1');
        const list = document.getElementById('pending-shipments-list')!;
        expect(list.querySelectorAll('.parking-row')).toHaveLength(1);
        const btn = list.querySelector('.parking-cancel-btn') as HTMLElement;
        expect(btn).not.toBeNull();
        btn.click();
        expect(apiMocks.cancelParkingEntry).toHaveBeenCalledWith('5', 'pending_inbox');
    });

    it('loadPendingShipments in custodian mode merges both sources and stays read-only', async () => {
        document.body.dataset.serverMode = 'on';
        const api = vi.fn(async (url: string) => {
            if (url === '/api/sync/inbox?all=1') {
                return jsonResponse([{ ID: 9, ProjectID: 42, Kind: 'contact_request', Status: 'parked' }]);
            }
            return jsonResponse([{ id: 'owner_push:1', source: 'owner_push', state: 'parked', project_name: 'p' }]);
        });
        apiMocks.apiRaw.mockImplementation(api);
        const { loadPendingShipments } = await import('./inbox-parking.js');
        await loadPendingShipments();
        expect(api).toHaveBeenCalledTimes(2);
        expect(document.getElementById('parking-badge')!.textContent).toBe('2');
        expect(document.getElementById('pending-shipments-list')!.querySelectorAll('.parking-cancel-btn')).toHaveLength(0);
    });

    it('refreshPendingState always repaints the dashboard even when the parking reload fails', async () => {
        const api = vi.fn(async () => { throw new Error('temporary'); });
        apiMocks.apiRaw.mockImplementation(api);
        await refreshPendingState();
        expect(api).toHaveBeenCalledWith('/api/parking?view=pending');
        expect(projectsMocks.loadDashboard).toHaveBeenCalledOnce();
    });
});

describe('inbox-parking — refreshInboxBadge contracts (24.12-02)', () => {
    beforeEach(() => {
        document.body.innerHTML = '<span id="inbox-pending-badge"></span>';
        vi.clearAllMocks();
    });

    it('paints "Inbox 3" without hidden when count is 3', async () => {
        const api = vi.fn(async (url: string) => {
            expect(url).toBe('/api/sync/inbox?count=1');
            return jsonResponse({ count: 3 });
        });
        apiMocks.apiRaw.mockImplementation(api);
        await refreshInboxBadge();
        const badge = document.getElementById('inbox-pending-badge')!;
        expect(badge.textContent).toBe('Inbox 3');
        expect(badge.classList.contains('hidden')).toBe(false);
    });

    it('clears the text and adds hidden when count is 0', async () => {
        const api = vi.fn(async () => jsonResponse({ count: 0 }));
        apiMocks.apiRaw.mockImplementation(api);
        await refreshInboxBadge();
        const badge = document.getElementById('inbox-pending-badge')!;
        expect(badge.textContent).toBe('');
        expect(badge.classList.contains('hidden')).toBe(true);
    });

    it('leaves the badge intact on a non-ok response', async () => {
        const badge = document.getElementById('inbox-pending-badge')!;
        badge.textContent = 'Inbox 9';
        const api = vi.fn(async () => ({
            ok: false, status: 500, json: async () => ({ count: 0 }),
        } as unknown as Response));
        apiMocks.apiRaw.mockImplementation(api);
        await refreshInboxBadge();
        expect(badge.textContent).toBe('Inbox 9');
        expect(badge.classList.contains('hidden')).toBe(false);
    });

    it('resolves without rejecting and leaves the badge intact when api throws', async () => {
        const badge = document.getElementById('inbox-pending-badge')!;
        badge.textContent = 'Inbox 9';
        const api = vi.fn(async () => { throw new Error('network down'); });
        apiMocks.apiRaw.mockImplementation(api);
        await expect(refreshInboxBadge()).resolves.toBeUndefined();
        expect(badge.textContent).toBe('Inbox 9');
    });

    it('dashboard zero-arg path through the real loadTabData paints the badge via the adapter', async () => {
        // 24.14-03: no deps bag — loadTabData('dashboard') takes only the
        // tab id. The dashboard loader is the projects-dashboard module
        // mock above; the badge adapter is inboxDeps() inside app-tabs.js,
        // whose api is apiRaw (now mocked at module level, 24.14-05).
        // app-tabs.js calls _refreshInboxBadge(inboxDeps()) with a bag;
        // the scoped refreshInboxBadge ignores it and uses apiRaw directly.
        projectsMocks.loadDashboard.mockClear();
        const api = vi.fn(async (url: string) => jsonResponse(
            String(url).includes('/api/sync/inbox?count=1') ? { count: 3 } : { entries: [], count: 0 },
        ));
        apiMocks.apiRaw.mockImplementation(api);
        loadTabData('dashboard');
        await vi.waitFor(() => {
            expect(document.getElementById('inbox-pending-badge')!.textContent).toBe('Inbox 3');
        });
        expect(api).toHaveBeenCalledWith('/api/sync/inbox?count=1');
        expect(document.getElementById('inbox-pending-badge')!.classList.contains('hidden')).toBe(false);
        expect(projectsMocks.loadDashboard).toHaveBeenCalledTimes(1);
        expect(projectsMocks.loadDashboard).toHaveBeenCalledWith();
    });
});

describe('inbox-parking — WR-01 live getters flip (24.12-02)', () => {
    it('live app-state flip paints dash-projects first and servidor-projects after the flip', () => {
        document.body.innerHTML = '<div id="dash-projects"></div><div id="servidor-projects"></div>';
        setServerModeState(false);
        setLastContactsCache([]);
        const incoming = [{
            id: 42, from_name: 'propi3', from_url: 'http://192.168.1.39:9595',
            project_id: 1, project_name: 'ttttttttttt', folder_path: '/',
            access: 'rw', status: 'pending', direction: 'in',
        }];

        renderPendingProjectShares(incoming as any);
        const dash = document.getElementById('dash-projects')!;
        const servidor = document.getElementById('servidor-projects')!;
        expect(dash.textContent).toContain('Invitaciones de proyecto');
        expect(dash.querySelectorAll('.pending-project-share').length).toBeGreaterThan(0);

        setServerModeState(true);
        renderPendingProjectShares(incoming as any);
        expect(servidor.textContent).toContain('Invitaciones de proyecto');
        expect(dash.querySelectorAll('.pending-project-share')).toHaveLength(0);
    });
});

describe('inbox-parking — polling single-start pins (24.12-02)', () => {
    afterEach(() => {
        vi.useRealTimers();
    });

    it('startInboxPolling called twice starts exactly one 30s cycle', async () => {
        vi.resetModules();
        const fresh = await import('./inbox-parking.js');
        document.body.innerHTML = '<div id="pending-inbox-list"></div><span id="inbox-pending-badge"></span>';
        document.body.dataset.serverMode = 'off';
        const api = vi.fn(async (url: string) =>
            url === '/api/sync/inbox?count=1' ? jsonResponse({ count: 0 }) : jsonResponse([]));
        apiMocks.apiRaw.mockImplementation(api);
        vi.useFakeTimers();
        fresh.startInboxPolling({ api } as any);
        fresh.startInboxPolling({ api } as any);
        await vi.advanceTimersByTimeAsync(30000);
        const allCalls = api.mock.calls.filter(([url]) => url === '/api/sync/inbox?all=1');
        expect(allCalls).toHaveLength(1);
    });

    it('startParkingInTransitPolling called twice starts exactly one 30s cycle', async () => {
        vi.resetModules();
        const fresh = await import('./inbox-parking.js');
        document.body.innerHTML = '<div id="pending-shipments-list"></div>';
        document.body.dataset.serverMode = 'off';
        const api = vi.fn(async () => jsonResponse([]));
        apiMocks.apiRaw.mockImplementation(api);
        vi.useFakeTimers();
        fresh.startParkingInTransitPolling();
        fresh.startParkingInTransitPolling();
        await vi.advanceTimersByTimeAsync(30000);
        const parkingCalls = api.mock.calls.filter(([url]) => url === '/api/parking?view=pending');
        expect(parkingCalls).toHaveLength(1);
    });
});

describe('D-24.9-01 migration gate', () => {
    it('app.js keeps only coordination and no migrated gate still slices app.js internals', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        const extra2 = readFileSync(resolve(root, 'web/static/ui-batch-extra2.test.ts'), 'utf8');
        const cardContract = readFileSync(resolve(root, 'web/static/features/server/pending-shares-card-contract.test.ts'), 'utf8');
        expect(app).not.toContain("setInterval(() => { loadPendingShipments()");
        expect(app).not.toContain("const numericId = typeof id === 'number' ? id : parseInt(id, 10)");
        expect(extra2).not.toContain("app.indexOf('async function refreshPendingState()')");
        expect(cardContract).not.toContain('appSource.match(/pendingShareCardHtml');
    });
});

describe('D-24.12 migration gate (blocks 1-2)', () => {
    const countDecl = (source: string, name: string) =>
        (source.match(new RegExp('function ' + name + '(?![A-Za-z0-9_])', 'g')) || []).length;

    it('moved helpers are single-home: 0 declarations in app.js, exactly 1 in their module', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        const transferActions = readFileSync(resolve(root, 'web/static/features/sync/transfer-actions.js'), 'utf8');
        const inboxParking = readFileSync(resolve(root, 'web/static/features/sync/inbox-parking.js'), 'utf8');

        expect(countDecl(transferActions, 'pushResponseIndicatesCompletion')).toBe(1);
        expect(countDecl(app, 'pushResponseIndicatesCompletion')).toBe(0);
        expect(countDecl(transferActions, 'collectLocalChanges')).toBe(1);
        expect(countDecl(app, 'collectLocalChanges')).toBe(0);
        expect(countDecl(inboxParking, 'refreshInboxBadge')).toBe(1);
        expect(countDecl(app, 'refreshInboxBadge')).toBe(0);
    });

    it('inbox window.* exposures deleted in P6; surfaces resolve via owner imports + DOM_ACTIONS (24.14-06)', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        const inboxParking = readFileSync(resolve(root, 'web/static/features/sync/inbox-parking.js'), 'utf8');
        const transferActions = readFileSync(resolve(root, 'web/static/features/sync/transfer-actions.js'), 'utf8');
        // 24.14-05: push/pull/restore/download/deleteBackup and showBackupWindow
        // moved to feature modules; their window exposures were deleted.
        const moved = ['pushRemoteChanges', 'pullRemoteChanges', 'restoreBackup', 'downloadBackup', 'deleteBackup', 'showBackupWindow'];
        for (const name of moved) {
            expect(app).not.toContain(`window.${name} = ${name};`);
        }
        // 24.14-06 Task 3: the inbox/parking exposures die with the rest of
        // the verified-dead block. The mechanism pin replaces them: every
        // surface is DEFINED in its owner module, IMPORTED by the shell,
        // and never re-exposed on window. Behavior (polling, rendering,
        // cancel) is pinned by the functional suites above and in
        // transfer-actions.test.ts — destinations only changed here.
        // 24.14-07: the central DOM_ACTIONS registry (which imported the
        // pending-panel bodies for act_12/17/127/128) moved from app.js to
        // features/shell/dom-actions.js; pin reads shell + registry there.
        const domActions = readFileSync(resolve(root, 'web/static/features/shell/dom-actions.js'), 'utf8');
        const shell = app + '\n' + domActions;
        const names = [
            'renderPendingInboxEntries', 'loadPendingInboxPanel', 'startInboxPolling',
            'loadParkingInTransitPanel', 'startParkingInTransitPolling', 'loadPendingShipments',
            'openPendingPanel', 'closePendingPanel', 'openParkingPanel', 'cancelParkingEntry',
        ];
        for (const name of names) {
            expect(shell).not.toContain(`window.${name} = ${name};`);
            expect(shell).toContain(name);
            const owner = name === 'cancelParkingEntry' ? transferActions : inboxParking;
            expect(owner).toContain(`function ${name}`);
        }
        // The pending-panel buttons resolve through the shell registry to
        // the same imported bodies (act_12/17/127/128), not window globals.
        for (const act of ['act_12', 'act_17', 'act_127', 'act_128']) {
            expect(shell).toContain(`["${act}"`);
        }
        expect(shell).toContain('openPendingPanel();');
        expect(shell).toContain('loadPendingInboxPanel();');
        expect(shell).toContain('closePendingPanel();');
        expect(shell).toContain('loadPendingShipments();');
    });

    it('no tabsDeps bag: dashboard branch uses the zero-arg inboxDeps adapter', () => {
        // 24.14-03: tabsDeps is dead — app-tabs.js builds its inbox deps
        // internally (apiRaw + imported loaders) and the dashboard branch
        // calls the badge refresh through that zero-arg adapter.
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        expect(app).not.toContain('function tabsDeps()');
        const tabs = readFileSync(resolve(root, 'web/static/features/ui/app-tabs.js'), 'utf8');
        expect(tabs).not.toContain('tabsDeps');
        expect(tabs).toContain('loadDashboard();');
        expect(tabs).toContain('_refreshInboxBadge(inboxDeps())');
        const seg = tabs.split('function inboxDeps()')[1].split('export function switchTab')[0];
        expect(seg).toContain('api: apiRaw,');
        expect(seg).toContain('loadDashboard,');
    });

    it('inbox-parking.js owns exactly 2 setInterval pollers and app.js none near loadPendingShipments', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        const inboxParking = readFileSync(resolve(root, 'web/static/features/sync/inbox-parking.js'), 'utf8');
        expect((inboxParking.match(/setInterval/g) || []).length).toBe(2);
        expect(app).not.toContain('setInterval(() => { loadPendingShipments()');
    });
});
