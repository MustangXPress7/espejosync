// @vitest-environment jsdom
/**
 * 24.11-03: project share-to-server + send-to-server flows moved out of
 * app.js into server-share.js. These tests pin the extracted contracts
 * directly against the module with fakes only (no real network, no real
 * timers): the project-tab server toggle reflecting hosted/locked/no-server
 * states (and a WR-01 live tabStates flip), revoke requiring confirmation
 * before any call and then running the verbatim revoke-local -> notify ->
 * delete_hosted_copy chain, share-link generation behind the opt-in and
 * copying through the single clipboard helper, send/confirm requiring the
 * accepted-custodian check + confirmation (cancel sends nothing), and the
 * accept polling stopping on success (sync hand-off) and on timeout.
 * WR-03 fail-fast is pinned on a partial bag.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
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
    updateProjectServerToggle,
    sendToServerFromProjectTab,
    revokeFromServer,
    refreshOpenProjectServerToggles,
    toggleServerShareOptIn,
    generateServerShareLink,
    copyServerShareLink,
    sendToServer,
    closeSendToServerModal,
    confirmSendToServer,
    pollForServerAcceptAndSync,
} from './server-share.js';
import { decodeBase64Url, SERVER_SHARE_PREFIX } from './server-connections.js';

function jsonOk(body: unknown) {
    return { ok: true, status: 200, json: async () => body } as unknown as Response;
}

const SERVER_URL = 'http://192.168.1.10:9091';
const DID = 'did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';
const serverContact = {
    id: 5, kind: 'server', verified_at: '2026-01-01T00:00:00Z',
    server_url: SERVER_URL, tailcat_addr: '', display_name: 'Srv',
};

function escapeHtml(text: unknown) {
    return String(text).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

function makeState() {
    return {
        currentUser: { display_name: 'Owner', username: 'owner' } as { display_name?: string; username?: string } | null,
        lastContactsCache: [] as Array<Record<string, unknown>>,
        openTabs: [] as Array<{ id: string; type: string; projectId?: number }>,
        activeTabId: 'project-7',
        tabStates: {} as Record<string, { currentProject?: { id: number } }>,
    };
}
type State = ReturnType<typeof makeState>;

function makeDeps(state: State, overrides: Record<string, unknown> = {}) {
    return {
        api: vi.fn(async (_url: string, _opts?: unknown) => jsonOk({})),
        showToast: vi.fn(),
        ConfirmationModal: { show: vi.fn(async () => true) },
        escapeHtml,
        hubAdmissionCapabilities: vi.fn(async () => ({ can_host: true })),
        hubCapacityReason: vi.fn(() => ''),
        isProjectLockedState: vi.fn(() => false),
        trapFocus: vi.fn(),
        releaseFocusTrap: vi.fn(),
        restoreFocus: vi.fn(),
        closeModal: vi.fn(),
        loadContacts: vi.fn(async () => {}),
        loadDashboard: vi.fn(async () => {}),
        getCurrentUser: () => state.currentUser,
        getLastContactsCache: () => state.lastContactsCache,
        setLastContactsCache: (v: Array<Record<string, unknown>>) => { state.lastContactsCache = v; },
        getOpenTabs: () => state.openTabs,
        getActiveTabId: () => state.activeTabId,
        getTabStates: () => state.tabStates,
        pollAcceptPullProgress: vi.fn(),
        ...overrides,
    };
}

const toggleDom = (tabId = 'project-7') => `
    <button role="switch" id="pd-btn-send-server-${tabId}"><span class="pd-server-switch-knob"></span></button>
    <span id="pd-send-server-label-${tabId}"></span>`;

beforeEach(() => {
    document.body.innerHTML = `
        ${toggleDom()}
        <input type="checkbox" id="server-share-optin">
        <input id="server-share-link">
        <div id="server-share-output" class="u-js-hidden"></div>
        <button id="server-share-copy" class="u-js-hidden"></button>
        <button id="server-share-generate" disabled></button>`;
    if (typeof requestAnimationFrame === 'undefined') {
        (globalThis as unknown as { requestAnimationFrame: unknown }).requestAnimationFrame = (cb: FrameRequestCallback) => { cb(0); return 1; };
    }
});

afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    delete (navigator as unknown as { clipboard?: unknown }).clipboard;
});

describe('24.11-03 updateProjectServerToggle (hosted / locked / no-server states)', () => {
    it('hosted project: paints "En servidor" green and wires the toggle to revoke', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (url: string) => {
                if (url === '/api/remote-projects') return jsonOk([{ project_id: 7, server_url: SERVER_URL, revoked_at: null, hosted_confirmed: true }]);
                return jsonOk({});
            }),
        });

        await updateProjectServerToggle('project-7', 7, deps);

        const btn = document.getElementById('pd-btn-send-server-project-7') as HTMLButtonElement;
        const label = document.getElementById('pd-send-server-label-project-7') as HTMLElement;
        expect(label.textContent).toBe('En servidor');
        expect(btn.classList.contains('dash-host-server')).toBe(true);
        expect(btn.classList.contains('dash-send-accent')).toBe(false);
        expect(btn.style.background).toBe('rgb(76, 175, 80)');
        expect(btn.title).toBe('Quitar proyecto del servidor');
        expect(btn.disabled).toBe(false);
        expect(typeof btn.onclick).toBe('function');
    });

    // 24.15-06 (G-24.15-3c): the "En servidor" mark requires BOTH the
    // own-register row shape (local_path absent/empty + server_url, never an
    // absolute joined local_path) AND hosted_confirmed === true (the
    // custodian-issued signal persisted via join/accept). A bare project_id
    // match — by collision or by mere auto-registration — never suffices.
    it('24.15-06 Test 1: a JOINED row with the same project_id never paints "En servidor"', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (url: string) => {
                if (url === '/api/remote-projects') {
                    return jsonOk([{ project_id: 7, server_url: SERVER_URL, local_path: 'C:/espacios/unido', revoked_at: null, hosted_confirmed: true }]);
                }
                if (url === '/api/contacts/') return jsonOk([serverContact]);
                return jsonOk({});
            }),
        });

        await updateProjectServerToggle('project-7', 7, deps);

        const btn = document.getElementById('pd-btn-send-server-project-7') as HTMLButtonElement;
        const label = document.getElementById('pd-send-server-label-project-7') as HTMLElement;
        expect(label.textContent).not.toBe('En servidor');
        expect(btn.classList.contains('dash-host-server')).toBe(false);
    });

    // 24.15-09 (G-24.15-4C sub-cause, 13/12+14/12 evidence): same-node
    // accept writes the node's OWN workspace into local_path
    // (...\\TEST\\proyeserverrr). The backend marks own_register=true for
    // that exact shape; with hosted_confirmed the toggle must light even
    // though local_path is NON-empty. Test 1 above (joined row, no
    // own_register, foreign local_path) stays OFF.
    it('24.15-09: own-register row with own-workspace local_path + own_register + hosted_confirmed paints "En servidor"', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (url: string) => {
                if (url === '/api/remote-projects') {
                    return jsonOk([{ project_id: 7, server_url: SERVER_URL, local_path: 'C:\\Users\\User\\Desktop\\TEST\\proyeserverrr', own_register: true, revoked_at: null, hosted_confirmed: true }]);
                }
                if (url === '/api/contacts/') return jsonOk([serverContact]);
                return jsonOk({});
            }),
        });

        await updateProjectServerToggle('project-7', 7, deps);

        const btn = document.getElementById('pd-btn-send-server-project-7') as HTMLButtonElement;
        const label = document.getElementById('pd-send-server-label-project-7') as HTMLElement;
        expect(label.textContent).toBe('En servidor');
        expect(btn.classList.contains('dash-host-server')).toBe(true);
    });

    it('24.15-06 Test 2: own-register row (no local_path) + hosted_confirmed paints "En servidor" and revokes', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (url: string) => {
                if (url === '/api/remote-projects') {
                    return jsonOk([{ project_id: 7, server_url: SERVER_URL, revoked_at: null, hosted_confirmed: true }]);
                }
                return jsonOk({});
            }),
        });

        await updateProjectServerToggle('project-7', 7, deps);

        const btn = document.getElementById('pd-btn-send-server-project-7') as HTMLButtonElement;
        const label = document.getElementById('pd-send-server-label-project-7') as HTMLElement;
        expect(label.textContent).toBe('En servidor');
        expect(btn.classList.contains('dash-host-server')).toBe(true);
        expect(typeof btn.onclick).toBe('function');
    });

    it('24.15-06 Test 3: own-register row WITHOUT hosted_confirmed (custodian has not accepted) does not paint "En servidor"', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (url: string) => {
                if (url === '/api/remote-projects') {
                    return jsonOk([{ project_id: 7, server_url: SERVER_URL, revoked_at: null }]);
                }
                if (url === '/api/contacts/') return jsonOk([serverContact]);
                return jsonOk({});
            }),
        });

        await updateProjectServerToggle('project-7', 7, deps);

        const btn = document.getElementById('pd-btn-send-server-project-7') as HTMLButtonElement;
        const label = document.getElementById('pd-send-server-label-project-7') as HTMLElement;
        expect(label.textContent).not.toBe('En servidor');
        expect(btn.classList.contains('dash-host-server')).toBe(false);
        expect(label.textContent).toBe('Enviar a servidor');
    });

    it('24.15-06 Test 4: revoked own-register row, or another project\'s row, never marks hosting', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (url: string) => {
                if (url === '/api/remote-projects') {
                    return jsonOk([
                        { project_id: 7, server_url: SERVER_URL, revoked_at: '2026-01-02T00:00:00Z', hosted_confirmed: true },
                        { project_id: 8, server_url: SERVER_URL, revoked_at: null, hosted_confirmed: true },
                    ]);
                }
                if (url === '/api/contacts/') return jsonOk([serverContact]);
                return jsonOk({});
            }),
        });

        await updateProjectServerToggle('project-7', 7, deps);

        const btn = document.getElementById('pd-btn-send-server-project-7') as HTMLButtonElement;
        const label = document.getElementById('pd-send-server-label-project-7') as HTMLElement;
        expect(label.textContent).not.toBe('En servidor');
        expect(btn.classList.contains('dash-host-server')).toBe(false);
    });

    it('locked and not hosted: send is blocked with the reason visible and no lilac accent', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (_url: string) => jsonOk([])),
            isProjectLockedState: vi.fn(() => true),
        });

        await updateProjectServerToggle('project-7', 7, deps);

        const btn = document.getElementById('pd-btn-send-server-project-7') as HTMLButtonElement;
        const label = document.getElementById('pd-send-server-label-project-7') as HTMLElement;
        expect(btn.disabled).toBe(true);
        expect(btn.onclick).toBeNull();
        expect(btn.classList.contains('dash-send-accent')).toBe(false);
        expect(btn.classList.contains('is-lock-blocked')).toBe(true);
        expect(label.textContent).toBe('Bloqueado: desbloquea para enviar');
        expect(btn.title).toBe('Proyecto bloqueado: desbloquéalo para enviarlo al servidor');
    });

    it('no accepted server contact: toggle disabled grey pointing to Conexiones', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (_url: string) => jsonOk([])),
        });

        await updateProjectServerToggle('project-7', 7, deps);

        const btn = document.getElementById('pd-btn-send-server-project-7') as HTMLButtonElement;
        expect(btn.disabled).toBe(true);
        expect(btn.onclick).toBeNull();
        expect(btn.style.opacity).toBe('0.4');
        expect(btn.title).toBe('Añade primero un servidor en Conexiones');
    });

    it('resolves the project id from live tabStates when the arg is omitted (WR-01)', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (url: string) => {
                if (url === '/api/remote-projects') return jsonOk([{ project_id: 9, server_url: SERVER_URL, revoked_at: null, hosted_confirmed: true }]);
                return jsonOk({});
            }),
        });
        // Bag built BEFORE the flip; the live getter must see it.
        state.tabStates = { 'project-9': { currentProject: { id: 9 } } };
        document.body.insertAdjacentHTML('beforeend', toggleDom('project-9'));

        await updateProjectServerToggle('project-9', undefined, deps);

        expect(document.getElementById('pd-send-server-label-project-9')?.textContent).toBe('En servidor');
    });

    it('fails fast (WR-03) on a partial bag before painting or fetching', async () => {
        const state = makeState();
        const deps = makeDeps(state);
        (deps as Record<string, unknown>).api = undefined;

        await expect(updateProjectServerToggle('project-7', 7, deps)).rejects.toThrow(TypeError);
        expect(document.getElementById('pd-send-server-label-project-7')?.textContent).toBe('');
    });

    it('refreshOpenProjectServerToggles repaints every open project tab', async () => {
        const state = makeState();
        state.openTabs = [
            { id: 'project-7', type: 'project', projectId: 7 },
            { id: 'project-9', type: 'project', projectId: 9 },
            { id: 'other', type: 'remote', projectId: 3 },
        ];
        document.body.insertAdjacentHTML('beforeend', toggleDom('project-9'));
        const deps = makeDeps(state, {
            api: vi.fn(async (url: string) => {
                if (url === '/api/remote-projects') return jsonOk([{ project_id: 9, server_url: SERVER_URL, revoked_at: null, hosted_confirmed: true }]);
                if (url === '/api/contacts/') return jsonOk([serverContact]);
                return jsonOk({});
            }),
        });

        refreshOpenProjectServerToggles(deps);
        // updateProjectServerToggle is async; let the microtask queue drain.
        await new Promise((r) => setTimeout(r, 0));

        expect(document.getElementById('pd-send-server-label-project-9')?.textContent).toBe('En servidor');
        expect(document.getElementById('pd-send-server-label-project-7')?.textContent).toBe('Enviar a servidor');
    });
});

describe('24.11-03 revokeFromServer (confirmation first, verbatim chain)', () => {
    it('cancelled at confirmation: zero api calls, returns undefined', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            ConfirmationModal: { show: vi.fn(async () => false) },
        });

        const result = await revokeFromServer(7, {}, deps);

        expect(result).toBeUndefined();
        expect(deps.ConfirmationModal.show).toHaveBeenCalledWith(
            '¿Quitar este proyecto del servidor? Se eliminarán los datos del servidor.',
            { title: 'Quitar del servidor', confirmText: 'Quitar', variant: 'danger' },
        );
        expect(deps.api).not.toHaveBeenCalled();
        expect(deps.showToast).not.toHaveBeenCalled();
    });

    it('confirmed: revoke-local -> server notify (owner url) -> delete_hosted_copy, success toast', async () => {
        const state = makeState();
        const api = vi.fn(async (url: string, _opts?: unknown) => {
            if (url === '/api/remote-projects/revoke-local') return jsonOk({ server_urls: [SERVER_URL + '/'] });
            return jsonOk({});
        });
        const deps = makeDeps(state, { api });

        const result = await revokeFromServer(7, {}, deps);

        expect(result).toBe(true);
        const paths = api.mock.calls.map((c) => c[0]);
        expect(paths).toContain('/api/remote-projects/revoke-local');
        expect(paths).toContain(SERVER_URL + '/api/remote-projects/revoke');
        expect(paths.some((p) => p.includes('action=delete_hosted_copy') && p.includes('id=7'))).toBe(true);
        const notify = api.mock.calls.find((c) => c[0] === SERVER_URL + '/api/remote-projects/revoke');
        expect(JSON.parse((notify?.[1] as { body: string }).body)).toEqual({
            project_id: 7,
            owner_url: window.location.origin,
        });
        expect(deps.showToast).toHaveBeenCalledWith('Proyecto quitado del servidor', 'success');
        expect(deps.loadDashboard).toHaveBeenCalled();
        expect(deps.loadContacts).toHaveBeenCalled();
    });

    it('fails fast (WR-03) before the confirmation modal on a partial bag', async () => {
        const state = makeState();
        const deps = makeDeps(state);
        (deps as Record<string, unknown>).api = undefined;

        await expect(revokeFromServer(7, {}, deps)).rejects.toThrow(TypeError);
        expect(deps.ConfirmationModal.show).not.toHaveBeenCalled();
    });
});

describe('24.11-03 share link (opt-in generate + clipboard copy)', () => {
    it('toggleServerShareOptIn enables/disables the generate CTA', () => {
        const cta = document.getElementById('server-share-generate') as HTMLButtonElement;
        toggleServerShareOptIn(true);
        expect(cta.disabled).toBe(false);
        toggleServerShareOptIn(false);
        expect(cta.disabled).toBe(true);
    });

    it('without opt-in: generate is a no-op (no fetch)', async () => {
        const state = makeState();
        const deps = makeDeps(state);

        await generateServerShareLink(deps);

        expect(deps.api).not.toHaveBeenCalled();
        expect((document.getElementById('server-share-link') as HTMLInputElement).value).toBe('');
    });

    it('with opt-in: builds the verbatim link payload and reveals output+copy, disabling the CTA', async () => {
        const state = makeState();
        (document.getElementById('server-share-optin') as HTMLInputElement).checked = true;
        const api = vi.fn(async (url: string) => {
            if (url === '/api/identity') return jsonOk({ user_id: DID });
            if (url === '/api/network/status') return jsonOk({ tailcat_addr: '100.64.0.1:9091', lan_ip: '192.168.1.10' });
            return jsonOk({});
        });
        const deps = makeDeps(state, { api });

        await generateServerShareLink(deps);

        const value = (document.getElementById('server-share-link') as HTMLInputElement).value;
        expect(value.startsWith(SERVER_SHARE_PREFIX)).toBe(true);
        const payload = JSON.parse(decodeBase64Url(value.slice(SERVER_SHARE_PREFIX.length)));
        expect(payload).toEqual({
            v: 1,
            role: 'Servidor',
            server_url: window.location.protocol + '//192.168.1.10:' + (window.location.port || '9091'),
            did: DID,
            name: 'Owner',
            tailcat_addr: '100.64.0.1:9091',
        });
        expect(document.getElementById('server-share-output')?.style.display).toBe('');
        expect(document.getElementById('server-share-copy')?.style.display).toBe('');
        expect((document.getElementById('server-share-generate') as HTMLButtonElement).disabled).toBe(true);
    });

    it('without a DID: honest error toast, no link written', async () => {
        const state = makeState();
        (document.getElementById('server-share-optin') as HTMLInputElement).checked = true;
        const deps = makeDeps(state, {
            api: vi.fn(async (_url: string) => jsonOk({})),
        });

        await generateServerShareLink(deps);

        expect(deps.showToast).toHaveBeenCalledWith('No se pudo leer la identidad del servidor', 'error');
        expect((document.getElementById('server-share-link') as HTMLInputElement).value).toBe('');
    });

    it('copyServerShareLink copies via the single helper, toasts on resolve and closes after 300ms', async () => {
        const state = makeState();
        const deps = makeDeps(state);
        const writeText = vi.fn(async (_t: string) => {});
        Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
        (document.getElementById('server-share-link') as HTMLInputElement).value = 'espejosync://server/abc';
        vi.useFakeTimers();

        copyServerShareLink(deps);
        await Promise.resolve();
        await Promise.resolve();

        expect(writeText).toHaveBeenCalledWith('espejosync://server/abc');
        expect(deps.showToast).toHaveBeenCalledWith('Enlace copiado', 'success');
        expect(deps.closeModal).not.toHaveBeenCalled();
        vi.advanceTimersByTime(300);
        expect(deps.closeModal).toHaveBeenCalledWith('server-share-modal');
    });

    it('copyServerShareLink with an empty link does nothing', () => {
        const state = makeState();
        const deps = makeDeps(state);
        copyServerShareLink(deps);
        expect(deps.showToast).not.toHaveBeenCalled();
    });
});

describe('24.11-03 sendToServer / confirmSendToServer (accepted custodian + confirmation)', () => {
    it('no accepted server contact: warning toast, no modal', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (_url: string) => jsonOk([
                { id: 1, kind: 'server', server_url: SERVER_URL }, // not verified_at
                { id: 2, kind: 'collaborator', verified_at: 'x', server_url: SERVER_URL },
            ])),
        });

        await sendToServer(7, deps);

        expect(deps.showToast).toHaveBeenCalledWith(
            'No hay conexiones de custodio aceptadas. Acepta la conexión antes de alojar un proyecto.', 'warning');
        expect(document.getElementById('send-to-server-modal')).toBeNull();
    });

    it('accepted server + can_host: modal lists the server with Enviar enabled and traps focus', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (_url: string) => jsonOk([serverContact])),
        });

        await sendToServer(7, deps);

        const modal = document.getElementById('send-to-server-modal');
        expect(modal).not.toBeNull();
        const select = document.getElementById('send-to-server-select') as HTMLSelectElement;
        expect(select.disabled).toBe(false);
        expect(select.innerHTML).toContain('Srv');
        // 24.14-06 (etapa 1b): inline onclick -> delegated data-action, project id carried on the button
        expect(modal?.innerHTML).toContain('data-action="server-share-confirm"');
        expect(modal?.innerHTML).toContain('data-project-id="7"');
        expect(modal?.innerHTML).toContain('data-action="server-share-cancel"');
        expect(deps.trapFocus).toHaveBeenCalledWith(modal);
    });

    it('can_host false: select and Enviar stay disabled with the hub reason as title', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async (_url: string) => jsonOk([serverContact])),
            hubAdmissionCapabilities: vi.fn(async () => ({ can_host: false })),
            hubCapacityReason: vi.fn(() => 'Sin capacidad: lleno'),
        });

        await sendToServer(7, deps);

        const select = document.getElementById('send-to-server-select') as HTMLSelectElement;
        expect(select.disabled).toBe(true);
        expect(document.getElementById('send-to-server-modal')?.innerHTML).toContain('title="Sin capacidad: lleno"');
    });

    it('confirm without a selected server: warning, nothing sent', async () => {
        const state = makeState();
        document.body.insertAdjacentHTML('beforeend',
            '<div class="modal" id="send-to-server-modal"><select id="send-to-server-select"><option value="">--</option></select></div>');
        const deps = makeDeps(state);

        await confirmSendToServer(7, deps);

        expect(deps.showToast).toHaveBeenCalledWith('Selecciona un servidor', 'warning');
        expect(deps.api).not.toHaveBeenCalled();
    });

    it('cancelled at the confirmation modal: closes the picker and sends nothing', async () => {
        const state = makeState();
        document.body.insertAdjacentHTML('beforeend',
            '<div class="modal" id="send-to-server-modal"><div class="modal-content">' +
            '<select id="send-to-server-select"><option value="5" selected>Srv</option></select></div></div>');
        const api = vi.fn(async (_url: string) => jsonOk([serverContact]));
        const deps = makeDeps(state, {
            api,
            ConfirmationModal: { show: vi.fn(async () => false) },
        });

        await confirmSendToServer(7, deps);

        expect(deps.ConfirmationModal.show).toHaveBeenCalledWith(
            '¿Enviar proyecto a "Srv"?',
            { title: 'Confirmar envío a servidor', confirmText: 'Enviar', variant: 'primary' },
        );
        expect(api.mock.calls.filter((c) => c[0] === '/api/network/share')).toHaveLength(0);
        expect(deps.releaseFocusTrap).toHaveBeenCalled();
    });

    it('confirmed: POSTs the verbatim share payload and toasts the honest success', async () => {
        const state = makeState();
        document.body.insertAdjacentHTML('beforeend',
            '<div class="modal" id="send-to-server-modal"><div class="modal-content">' +
            '<select id="send-to-server-select"><option value="5" selected>Srv</option></select></div></div>');
        const api = vi.fn(async (url: string, _opts?: unknown) => {
            if (url === '/api/contacts/') return jsonOk([serverContact]);
            return jsonOk({});
        });
        const deps = makeDeps(state, {
            api,
            // Keep the spawned poll inert: capture its interval without firing.
            setInterval: vi.fn(() => 42),
            clearInterval: vi.fn(),
            setTimeout: vi.fn(() => 7),
        });

        await confirmSendToServer(7, deps);

        const share = api.mock.calls.find((c) => c[0] === '/api/network/share');
        expect(share).toBeTruthy();
        expect((share?.[1] as { method: string }).method).toBe('POST');
        expect(JSON.parse((share?.[1] as { body: string }).body)).toEqual({
            peer_server_url: SERVER_URL,
            peer_tailcat_addr: '',
            project_id: 7,
            folder_path: '/',
            access: 'rw',
        });
        expect(deps.showToast).toHaveBeenCalledWith('Proyecto enviado; la autoridad decidirá si se aloja', 'success');
    });

    it('sendToServerFromProjectTab resolves the active project tab and opens the flow', async () => {
        const state = makeState();
        state.openTabs = [{ id: 'project-7', type: 'project', projectId: 7 }];
        const deps = makeDeps(state, {
            api: vi.fn(async (_url: string) => jsonOk([serverContact])),
        });

        sendToServerFromProjectTab(deps);
        await new Promise((r) => setTimeout(r, 0));

        expect(document.getElementById('send-to-server-modal')).not.toBeNull();
    });

    it('closeSendToServerModal releases the trap, restores focus and removes after 150ms', () => {
        const state = makeState();
        document.body.insertAdjacentHTML('beforeend',
            '<div class="modal active" id="send-to-server-modal"><div class="modal-content"></div></div>');
        const deps = makeDeps(state);
        vi.useFakeTimers();

        closeSendToServerModal(deps);

        const modal = document.getElementById('send-to-server-modal') as HTMLElement;
        expect(modal.classList.contains('active')).toBe(false);
        expect(deps.releaseFocusTrap).toHaveBeenCalledWith(modal);
        expect(deps.restoreFocus).toHaveBeenCalled();
        vi.advanceTimersByTime(150);
        expect(document.getElementById('send-to-server-modal')).toBeNull();
    });
});

describe('24.11-03 pollForServerAcceptAndSync (2000ms interval, 2min stop)', () => {
    function pollSetup(state: State, remoteRowsSequence: unknown[][]) {
        let remoteCalls = 0;
        const api = vi.fn(async (url: string, _opts?: unknown) => {
            if (url === '/api/contacts/') return jsonOk([serverContact]);
            if (url === '/api/remote-projects') {
                const rows = remoteRowsSequence[Math.min(remoteCalls, remoteRowsSequence.length - 1)];
                remoteCalls++;
                return jsonOk(rows);
            }
            return jsonOk({});
        });
        let intervalFn: (() => Promise<void>) | null = null;
        let timeoutFn: (() => void) | null = null;
        const timers = {
            setInterval: vi.fn((fn: () => Promise<void>, _ms: number) => { intervalFn = fn; return 42; }),
            clearInterval: vi.fn(),
            setTimeout: vi.fn((fn: () => void, _ms: number) => { timeoutFn = fn; return 7; }),
        };
        const deps = makeDeps(state, { api, ...timers });
        return { api, deps, timers, tick: () => intervalFn?.(), fireTimeout: () => timeoutFn?.() };
    }

    it('accepted row appears: stops polling, refreshes and hands off to progress polling', async () => {
        const state = makeState();
        state.openTabs = [{ id: 'project-7', type: 'project', projectId: 7 }];
        const row = { id: 99, server_url: SERVER_URL, project_id: 7, revoked_at: null, hosted_confirmed: true };
        // 24.15-06: the own-register tracking row is still created up front
        // (it anchors observation and seeds the transfer panel via its id),
        // but its mere existence is no longer acceptance. Sequence accounting:
        // the initial refreshOpenProjectServerToggles fetch and the first
        // tick both observe no confirmed row; the second tick observes the
        // same row now carrying hosted_confirmed (custodian accepted) ->
        // success exactly once.
        const { api, deps, timers, tick } = pollSetup(state, [[], [], [row]]);

        await pollForServerAcceptAndSync(7, 5, deps);

        expect(timers.setInterval).toHaveBeenCalledWith(expect.any(Function), 2000);
        expect(timers.setTimeout).toHaveBeenCalledWith(expect.any(Function), 2 * 60 * 1000);
        expect(api.mock.calls.some((c) => c[0] === '/api/remote-projects/own-register')).toBe(true);

        await tick();
        await new Promise((r) => setTimeout(r, 0));
        expect(deps.pollAcceptPullProgress).not.toHaveBeenCalled();

        await tick();
        await new Promise((r) => setTimeout(r, 0));

        expect(timers.clearInterval).toHaveBeenCalledWith(42);
        expect(deps.pollAcceptPullProgress).toHaveBeenCalledTimes(1);
        expect(deps.pollAcceptPullProgress).toHaveBeenCalledWith(99, 'Srv', 'push');
        expect(document.getElementById('pd-send-server-label-project-7')?.textContent).toBe('En servidor');
    });

    it('24.15-06: own-register row WITHOUT hosted_confirmed never counts as acceptance', async () => {
        const state = makeState();
        state.openTabs = [{ id: 'project-7', type: 'project', projectId: 7 }];
        // Real own-register payload shape (no local_path) but the custodian
        // has not accepted yet: no hosted_confirmed.
        const row = { id: 99, server_url: SERVER_URL, project_id: 7, revoked_at: null };
        const { deps, timers, tick, fireTimeout } = pollSetup(state, [[row]]);

        await pollForServerAcceptAndSync(7, 5, deps);
        await tick();
        await new Promise((r) => setTimeout(r, 0));
        await tick();
        await new Promise((r) => setTimeout(r, 0));

        // No success actions while unconfirmed, however often the row shows.
        expect(timers.clearInterval).not.toHaveBeenCalledWith(42);
        expect(deps.pollAcceptPullProgress).not.toHaveBeenCalled();
        expect(document.getElementById('pd-send-server-label-project-7')?.textContent).not.toBe('En servidor');

        // Timeout without confirmation: honest silent stop, still no mark.
        fireTimeout();
        expect(timers.clearInterval).toHaveBeenCalledWith(42);
        expect(deps.pollAcceptPullProgress).not.toHaveBeenCalled();
        expect(document.getElementById('pd-send-server-label-project-7')?.textContent).not.toBe('En servidor');
    });

    it('no accepted row: the timeout callback stops the interval (honest stop)', async () => {
        const state = makeState();
        const { deps, timers, fireTimeout } = pollSetup(state, [[]]);

        await pollForServerAcceptAndSync(7, 5, deps);
        expect(timers.clearInterval).not.toHaveBeenCalled();

        fireTimeout();

        expect(timers.clearInterval).toHaveBeenCalledWith(42);
        expect(deps.pollAcceptPullProgress).not.toHaveBeenCalled();
    });

    it('fails fast (WR-03) on a partial bag before any fetch or timer', async () => {
        const state = makeState();
        const deps = makeDeps(state);
        (deps as Record<string, unknown>).api = undefined;

        await expect(pollForServerAcceptAndSync(7, 5, deps)).rejects.toThrow(TypeError);
        expect(deps.setInterval).toBeUndefined();
    });
});
