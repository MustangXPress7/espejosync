// @vitest-environment jsdom
/**
 * 24.11-02: server mode plumbing + add-server-by-link moved out of app.js
 * into server-connections.js. These tests pin the extracted contracts
 * directly against the module with fakes only (no real network): mode
 * set/sync reflected through the injected live setters (WR-01 flip seen by
 * a reader bag built BEFORE the flip, exactly as serverDashboardDeps() /
 * tabsDeps() capture it in app.js), WR-03 fail-fast on a partial bag, the
 * health probe reachable/unreachable, share-link parsing valid/junk, the
 * add-server flow completing on a valid response and failing honestly
 * (error text, no close, no success toast) on backend/probe errors, and
 * showAddServerModal opening the flow.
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
    setServerMode,
    syncServerMode,
    probeServerHealth,
    parseServerShareLink,
    setupServerPathPicker,
    showAddServerModal,
    addServerFromLink,
    encodeBase64Url,
    SERVER_SHARE_PREFIX,
} from './server-connections.js';

function jsonOk(body: unknown) {
    return { ok: true, status: 200, json: async () => body } as unknown as Response;
}

function makeState(overrides: { serverMode?: boolean; serverModeKnown?: boolean } = {}) {
    return {
        serverMode: overrides.serverMode ?? false,
        serverModeKnown: overrides.serverModeKnown ?? false,
        browsePickerState: {} as Record<string, { ctl: unknown; t: unknown; allowMissing: boolean }>,
    };
}

type State = ReturnType<typeof makeState>;

function makeDeps(state: State, overrides: Record<string, unknown> = {}) {
    return {
        // Live setters over the single mode-state home (app.js in prod).
        setServerModeState: (v: boolean) => { state.serverMode = v; },
        setServerModeKnownState: (v: boolean) => { state.serverModeKnown = v; },
        api: vi.fn(async (_url: string, _opts?: unknown) => jsonOk({})),
        showToast: vi.fn(),
        confirm: vi.fn(() => true),
        updateServerModeUI: vi.fn(),
        setSyncToastServerMode: vi.fn(),
        loadAutostartSetting: vi.fn(),
        loadAutoSyncIntervalSetting: vi.fn(),
        loadSyncToastSilenced: vi.fn(),
        browsePickerState: state.browsePickerState,
        refreshBrowseSuggestions: vi.fn(),
        trapFocus: vi.fn(),
        closeModal: vi.fn(),
        ConfirmationModal: { show: vi.fn(async () => true) },
        loadContacts: vi.fn(async () => {}),
        loadDashboard: vi.fn(async () => {}),
        fetchImpl: vi.fn(async () => jsonOk({ server_mode: true })),
        ...overrides,
    };
}

const SERVER_URL = 'http://192.168.1.10:9091';
const DID = 'did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';
const serverPayload = { role: 'Servidor', did: DID, name: 'Srv', server_url: SERVER_URL };
const serverLink = (payload: Record<string, unknown>) =>
    SERVER_SHARE_PREFIX + encodeBase64Url(JSON.stringify(payload));

beforeEach(() => {
    document.body.innerHTML = `
        <button id="trigger-btn"></button>
        <div class="modal" id="add-server-modal">
            <div class="modal-content">
                <input id="add-server-link">
                <div id="add-server-error" class="hidden"></div>
            </div>
        </div>
        <input id="path-field">
        <input id="relocate-field">`;
    delete document.body.dataset.serverMode;
});

afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
});

describe('24.11-02 setServerMode / syncServerMode (mode state via live setters)', () => {
    it('setServerMode(true): confirms, POSTs the verbatim payload, flips state+dataset and repaints UI', async () => {
        const state = makeState();
        const deps = makeDeps(state);

        const result = await setServerMode(true, deps);

        expect(result).toBe(true);
        expect(deps.confirm).toHaveBeenCalledWith('Este nodo guarda, sirve y parka; decide la autoridad. Requiere reinicio.');
        expect(deps.api).toHaveBeenCalledWith('/api/network/?action=set_server_mode', {
            method: 'POST',
            body: JSON.stringify({ enabled: true }),
        });
        expect(state.serverMode).toBe(true);
        expect(state.serverModeKnown).toBe(true);
        expect(document.body.dataset.serverMode).toBe('on');
        expect(deps.showToast).toHaveBeenCalledWith('Cambio guardado: reinicia para aplicar', 'info');
        expect(deps.updateServerModeUI).toHaveBeenCalledTimes(1);
    });

    it('setServerMode cancelled at confirm: returns false, no fetch, state untouched', async () => {
        const state = makeState();
        const deps = makeDeps(state, { confirm: vi.fn(() => false) });

        const result = await setServerMode(true, deps);

        expect(result).toBe(false);
        expect(deps.api).not.toHaveBeenCalled();
        expect(state.serverMode).toBe(false);
        expect(state.serverModeKnown).toBe(false);
    });

    it('setServerMode with a rejected save: honest error toast, mode state NOT flipped', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async () => ({ ok: false, status: 403, json: async () => ({}) } as unknown as Response)),
        });

        await setServerMode(true, deps);

        expect(deps.showToast).toHaveBeenCalledWith('No se pudo activar el modo servidor. Comprueba la conexión y vuelve a intentarlo.', 'error');
        expect(state.serverMode).toBe(false);
        expect(state.serverModeKnown).toBe(false);
    });

    it('syncServerMode(true): resolves role from /api/network/status, publishes dataset, syncs toast + settings loaders (operator side effects)', async () => {
        const state = makeState();
        const api = vi.fn(async () => jsonOk({ server_mode: true }));
        const deps = makeDeps(state, { api });

        await syncServerMode(deps);

        expect(api).toHaveBeenCalledWith('/api/network/status');
        expect(state.serverMode).toBe(true);
        expect(state.serverModeKnown).toBe(true);
        expect(document.body.dataset.serverMode).toBe('on');
        expect(deps.setSyncToastServerMode).toHaveBeenCalledWith(true);
        expect(deps.updateServerModeUI).toHaveBeenCalledTimes(1);
        expect(deps.loadAutostartSetting).toHaveBeenCalledTimes(1);
        expect(deps.loadAutoSyncIntervalSetting).toHaveBeenCalledTimes(1);
        expect(deps.loadSyncToastSilenced).toHaveBeenCalledTimes(1);
    });

    it('syncServerMode(false): known-off, dataset off, silenced-settings loader NOT called', async () => {
        const state = makeState({ serverMode: true, serverModeKnown: false });
        const deps = makeDeps(state, { api: vi.fn(async () => jsonOk({ server_mode: false })) });

        await syncServerMode(deps);

        expect(state.serverMode).toBe(false);
        expect(state.serverModeKnown).toBe(true);
        expect(document.body.dataset.serverMode).toBe('off');
        expect(deps.setSyncToastServerMode).toHaveBeenCalledWith(false);
        expect(deps.loadSyncToastSilenced).not.toHaveBeenCalled();
    });

    it('WR-01 flip: a reader bag built BEFORE the flip sees the new mode after setServerMode and after syncServerMode flips it back', async () => {
        const state = makeState();
        // Reader mimics the long-lived bags in app.js (serverDashboardDeps(),
        // tabsDeps()): same live getters, built once, never rebuilt.
        const reader = {
            getServerMode: () => state.serverMode,
            getServerModeKnown: () => state.serverModeKnown,
        };
        const deps = makeDeps(state);

        expect(reader.getServerMode()).toBe(false);
        await setServerMode(true, deps);
        expect(reader.getServerMode()).toBe(true);
        expect(reader.getServerModeKnown()).toBe(true);

        const depsOff = makeDeps(state, { api: vi.fn(async () => jsonOk({ server_mode: false })) });
        await syncServerMode(depsOff);
        expect(reader.getServerMode()).toBe(false);
        expect(document.body.dataset.serverMode).toBe('off');
    });

    it('WR-03: a partial bag rejects with TypeError before confirm or fetch', async () => {
        const state = makeState();
        const deps = makeDeps(state);
        const confirm = deps.confirm;

        await expect(setServerMode(true, { ...deps, api: undefined } as never)).rejects.toThrow(TypeError);
        await expect(syncServerMode({ ...deps, updateServerModeUI: undefined } as never)).rejects.toThrow(TypeError);

        expect(confirm).not.toHaveBeenCalled();
        expect(deps.api).not.toHaveBeenCalled();
        expect(state.serverMode).toBe(false);
    });
});

describe('24.11-02 probeServerHealth', () => {
    it('reachable server: returns the parsed health payload, trims trailing slashes, omits credentials', async () => {
        const payload = { server_mode: true, version: 'x' };
        const fetchImpl = vi.fn(async () => jsonOk(payload));

        const health = await probeServerHealth('http://srv:9091/', { fetchImpl });

        expect(health).toEqual(payload);
        expect(fetchImpl).toHaveBeenCalledTimes(1);
        const [url, opts] = (fetchImpl.mock.calls[0] ?? []) as unknown[];
        expect(url).toBe('http://srv:9091/api/health');
        expect(opts).toMatchObject({ credentials: 'omit' });
        expect((opts as { signal?: unknown }).signal).toBeInstanceOf(AbortSignal);
    });

    it('unreachable (fetch rejects): returns null and does not throw', async () => {
        vi.spyOn(console, 'warn').mockImplementation(() => {});
        const fetchImpl = vi.fn(async () => { throw new Error('ECONNREFUSED'); });

        await expect(probeServerHealth('http://srv:9091', { fetchImpl })).resolves.toBeNull();
    });

    it('non-ok health response: returns null', async () => {
        const fetchImpl = vi.fn(async () => ({ ok: false, status: 503, json: async () => ({}) } as unknown as Response));

        await expect(probeServerHealth('http://srv:9091', { fetchImpl })).resolves.toBeNull();
    });

    it('empty URL: returns null without calling fetch', async () => {
        const fetchImpl = vi.fn(async () => jsonOk({}));

        await expect(probeServerHealth('  ', { fetchImpl })).resolves.toBeNull();
        expect(fetchImpl).not.toHaveBeenCalled();
    });
});

describe('24.11-02 parseServerShareLink', () => {
    it('parses a valid espejosync://server/ link into its payload', () => {
        expect(parseServerShareLink(serverLink(serverPayload))).toEqual(serverPayload);
    });

    it('accepts a bare http(s) URL as a DID-less server payload', () => {
        expect(parseServerShareLink('https://srv.example:9091')).toEqual({
            role: 'Servidor', server_url: 'https://srv.example:9091', did: '', name: '',
        });
    });

    it('rejects junk without throwing: empty, garbage, wrong scheme, corrupt base64, non-object JSON', () => {
        const cases = [
            '',
            '   ',
            'esto no es un enlace',
            'ftp://srv:9091',
            'espejosync://server/not-base64-json!!!',
            SERVER_SHARE_PREFIX + encodeBase64Url(JSON.stringify('just-a-string')),
            SERVER_SHARE_PREFIX + encodeBase64Url(JSON.stringify(42)),
        ];
        for (const raw of cases) {
            expect(() => parseServerShareLink(raw)).not.toThrow();
            expect(parseServerShareLink(raw)).toBeNull();
        }
    });
});

describe('24.11-02 setupServerPathPicker', () => {
    it('wires the input once: marks pickerWired, seeds per-field state, debounces refresh at 180ms', () => {
        vi.useFakeTimers();
        const state = makeState();
        const deps = makeDeps(state);
        const input = document.getElementById('path-field') as HTMLInputElement;

        setupServerPathPicker('path-field', 'path-list', 'path-mark', undefined, deps);

        expect(input.dataset.pickerWired).toBe('1');
        expect(state.browsePickerState['path-field']).toEqual({ ctl: null, t: null, allowMissing: false });

        input.dispatchEvent(new Event('input'));
        expect(state.browsePickerState['path-field'].t).not.toBeNull();
        vi.advanceTimersByTime(179);
        expect(deps.refreshBrowseSuggestions).not.toHaveBeenCalled();
        vi.advanceTimersByTime(1);
        expect(deps.refreshBrowseSuggestions).toHaveBeenCalledWith('path-field', 'path-list', 'path-mark');
    });

    it('opts.allowMissing is recorded; a second wiring call is a no-op (same state object)', () => {
        const state = makeState();
        const deps = makeDeps(state);

        setupServerPathPicker('relocate-field', 'relocate-list', 'relocate-mark', { allowMissing: true }, deps);
        const first = state.browsePickerState['relocate-field'];
        setupServerPathPicker('relocate-field', 'relocate-list', 'relocate-mark', undefined, deps);

        expect(state.browsePickerState['relocate-field']).toBe(first);
        expect(first.allowMissing).toBe(true);
    });

    it('missing input is a silent no-op; a partial bag fails fast before wiring', () => {
        const state = makeState();
        const deps = makeDeps(state);

        expect(() => setupServerPathPicker('no-such-input', 'l', 'm', undefined, deps)).not.toThrow();
        expect(state.browsePickerState['no-such-input']).toBeUndefined();

        const input = document.getElementById('path-field') as HTMLInputElement;
        expect(() => setupServerPathPicker('path-field', 'l', 'm', undefined, { browsePickerState: {}, refreshBrowseSuggestions: undefined } as never)).toThrow(TypeError);
        expect(input.dataset.pickerWired).toBeUndefined();
    });
});

describe('24.11-02 showAddServerModal', () => {
    it('opens the add-server flow: activates modal, clears input+error, traps focus, focuses input, records trigger', () => {
        const state = makeState();
        const deps = makeDeps(state);
        const modal = document.getElementById('add-server-modal')!;
        const input = document.getElementById('add-server-link') as HTMLInputElement;
        const err = document.getElementById('add-server-error')!;
        input.value = 'junk';
        err.textContent = 'old error';
        err.classList.remove('hidden');
        (document.getElementById('trigger-btn') as HTMLButtonElement).focus();

        showAddServerModal(deps);

        expect(modal.classList.contains('active')).toBe(true);
        expect(modal.querySelector('.modal-content')!.getAttribute('data-trigger-id') ?? (modal.querySelector('.modal-content') as HTMLElement).dataset.triggerId).toBe('trigger-btn');
        expect(input.value).toBe('');
        expect(err.textContent).toBe('');
        expect(err.classList.contains('hidden')).toBe(true);
        expect(deps.trapFocus).toHaveBeenCalledWith(modal);
        expect(document.activeElement).toBe(input);
    });

    it('no modal in the DOM: silent no-op, trapFocus never called', () => {
        document.body.innerHTML = '<span></span>';
        const state = makeState();
        const deps = makeDeps(state);

        expect(() => showAddServerModal(deps)).not.toThrow();
        expect(deps.trapFocus).not.toHaveBeenCalled();
    });
});

describe('24.11-02 addServerFromLink', () => {
    const setLink = (value: string) => {
        (document.getElementById('add-server-link') as HTMLInputElement).value = value;
    };
    const errEl = () => document.getElementById('add-server-error')!;

    it('valid link + healthy server: confirms with server info, POSTs the verbatim contact payload, closes, toasts success and reloads', async () => {
        const state = makeState();
        const api = vi.fn(async () => jsonOk({}));
        const probe = vi.fn(async () => ({ server_mode: true }));
        const deps = makeDeps(state, { api, probeServerHealth: probe });
        setLink(serverLink(serverPayload));

        await addServerFromLink(deps);

        expect(probe).toHaveBeenCalledWith(SERVER_URL);
        expect(deps.ConfirmationModal.show).toHaveBeenCalledWith(
            `¿Añadir el servidor "Srv" (192.168.1.10) a tus contactos?\n\nDID: ${DID}`,
            { title: 'Confirmar añadir servidor', confirmText: 'Añadir', variant: 'primary' },
        );
        expect(api).toHaveBeenCalledTimes(1);
        const [url, opts] = api.mock.calls[0] as unknown[];
        expect(url).toBe('/api/contacts/');
        expect(opts).toMatchObject({ method: 'POST' });
        expect(JSON.parse((opts as { body: string }).body)).toEqual({
            did: DID, display_name: 'Srv', server_url: SERVER_URL, tailcat_addr: '', kind: 'server',
        });
        expect(deps.closeModal).toHaveBeenCalledWith('add-server-modal');
        expect(deps.showToast).toHaveBeenCalledWith('Solicitud enviada al servidor: aparecerá como servidor cuando la acepte.', 'success');
        expect(deps.loadContacts).toHaveBeenCalledTimes(1);
        expect(deps.loadDashboard).toHaveBeenCalledTimes(1);
        expect(errEl().textContent).toBe('');
    });

    it('without an injected probe it probes /api/health through the bag fetchImpl', async () => {
        const state = makeState();
        const fetchImpl = vi.fn(async () => jsonOk({ server_mode: true }));
        const deps = makeDeps(state, { fetchImpl });
        setLink(serverLink(serverPayload));

        await addServerFromLink(deps);

        expect(fetchImpl).toHaveBeenCalledTimes(1);
        expect(fetchImpl.mock.calls[0]?.[0]).toBe(SERVER_URL + '/api/health');
        expect(deps.api).toHaveBeenCalledTimes(1);
    });

    it('tailcat in the link: skips the direct health probe and persists tailcat_addr', async () => {
        const state = makeState();
        const api = vi.fn(async () => jsonOk({ delivery: 'deferred' }));
        const probe = vi.fn(async () => null);
        const deps = makeDeps(state, { api, probeServerHealth: probe });
        setLink(serverLink({ ...serverPayload, tailcat_addr: 'node.ts.net', tailcat_port: 9596 }));

        await addServerFromLink(deps);

        expect(probe).not.toHaveBeenCalled();
        const opts = api.mock.calls[0]?.[1] as { body: string };
        expect(JSON.parse(opts.body)).toMatchObject({ tailcat_addr: 'node.ts.net' });
        expect(deps.showToast).toHaveBeenCalledWith(expect.stringContaining('Servidor guardado.'), 'warning');
    });

    it('honest failure: backend rejects the contact POST - error shown verbatim, modal stays open, no success toast, no reload', async () => {
        const state = makeState();
        const api = vi.fn(async () => ({ ok: false, status: 500, json: async () => ({ error: 'boom backend' }) } as unknown as Response));
        const deps = makeDeps(state, { api, probeServerHealth: vi.fn(async () => ({ server_mode: true })) });
        setLink(serverLink(serverPayload));

        await addServerFromLink(deps);

        expect(errEl().textContent).toBe('boom backend');
        expect(errEl().classList.contains('hidden')).toBe(false);
        expect(deps.closeModal).not.toHaveBeenCalled();
        expect(deps.showToast).not.toHaveBeenCalled();
        expect(deps.loadContacts).not.toHaveBeenCalled();
        expect(deps.loadDashboard).not.toHaveBeenCalled();
    });

    it('unreachable server (probe null): honest error, nothing POSTed', async () => {
        const state = makeState();
        const deps = makeDeps(state, { probeServerHealth: vi.fn(async () => null) });
        setLink(serverLink(serverPayload));

        await addServerFromLink(deps);

        expect(errEl().textContent).toBe('No se pudo alcanzar el servidor indicado. Comprueba la URL, el puerto y que el servidor esté en marcha y accesible desde esta red.');
        expect(deps.api).not.toHaveBeenCalled();
        expect(deps.ConfirmationModal.show).not.toHaveBeenCalled();
    });

    it('reachable but not a server (server_mode false): honest error, nothing POSTed', async () => {
        const state = makeState();
        const deps = makeDeps(state, { probeServerHealth: vi.fn(async () => ({ server_mode: false })) });
        setLink(serverLink(serverPayload));

        await addServerFromLink(deps);

        expect(errEl().textContent).toBe('El destino no es un servidor EspejoSync en modo servidor.');
        expect(deps.api).not.toHaveBeenCalled();
    });

    it('cancelled confirmation: nothing POSTed, no error shown', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            probeServerHealth: vi.fn(async () => ({ server_mode: true })),
            ConfirmationModal: { show: vi.fn(async () => false) },
        });
        setLink(serverLink(serverPayload));

        await addServerFromLink(deps);

        expect(deps.api).not.toHaveBeenCalled();
        expect(errEl().textContent).toBe('');
        expect(deps.closeModal).not.toHaveBeenCalled();
    });

    it('garbage link and non-http server_url are rejected before any probe or POST', async () => {
        const state = makeState();
        const probe = vi.fn(async () => ({ server_mode: true }));
        const deps = makeDeps(state, { probeServerHealth: probe });

        setLink('basura sin enlace');
        await addServerFromLink(deps);
        expect(errEl().textContent).toBe('Pega un enlace de servidor válido.');

        setLink(serverLink({ ...serverPayload, server_url: 'ftp://srv:9091' }));
        await addServerFromLink(deps);
        expect(errEl().textContent).toBe('La URL del servidor no es válida: usa http:// o https://.');

        expect(probe).not.toHaveBeenCalled();
        expect(deps.api).not.toHaveBeenCalled();
    });

    it('connection throw during the POST surfaces as honest connection error text', async () => {
        const state = makeState();
        const deps = makeDeps(state, {
            api: vi.fn(async () => { throw new Error('net down'); }),
            probeServerHealth: vi.fn(async () => ({ server_mode: true })),
        });
        setLink(serverLink(serverPayload));

        await addServerFromLink(deps);

        expect(errEl().textContent).toBe('Error de conexión: net down');
        expect(deps.closeModal).not.toHaveBeenCalled();
    });

    it('WR-03: a partial bag rejects with TypeError before touching the error box', async () => {
        const state = makeState();
        const deps = makeDeps(state);
        errEl().textContent = 'unchanged';

        await expect(addServerFromLink({ ...deps, api: undefined } as never)).rejects.toThrow(TypeError);

        expect(errEl().textContent).toBe('unchanged');
        expect(deps.showToast).not.toHaveBeenCalled();
    });
});
