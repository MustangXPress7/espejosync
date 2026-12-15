// 24.11-02: server mode plumbing + adding a server by link, moved VERBATIM
// from app.js (setServerMode, syncServerMode, probeServerHealth,
// parseServerShareLink, setupServerPathPicker, showAddServerModal,
// addServerFromLink) behind the dependency-bag pattern established by
// server-dashboard.js (24.11-01) and app-tabs.js (24.10-01). app.js keeps
// only coordination: the owner-import wiring() bag plus 1-line delegating
// wrappers preserving every original signature (window.*, data-action,
// boot). The moved bodies live only here (INV-18): no duplicate logic and
// no empty wrapper stubs. parseServerShareLink has no app.js wrapper: its
// only caller (addServerFromLink) moved with it (toggleClientSurfaces /
// setupProjectStoragePicker precedent).
//
// Mode state keeps a SINGLE home in features/shell/app-state.js (decision
// 24.11-02, lowered in 24.14-03): this module never owns
// serverMode/serverModeKnown copies. The bag carries live setters
// (setServerModeState / setServerModeKnownState), so after a flip through
// this module's API the existing live getters in owner-import wiring()
// and the app-tabs live-binding readers (WR-01) read the new value on
// their next call - pinned by the flip test in
// server-connections.test.ts. Required deps FAIL FAST with TypeError before
// any confirm prompt, DOM mutation or fetch (WR-03).
//
// Shared share-link helpers (SERVER_SHARE_PREFIX, encodeBase64Url,
// decodeBase64Url) moved here with parseServerShareLink - their single
// home now - and app.js imports them back for the code that stays
// (parseContactLink, generateServerShareLink, generateContactLink).
// decideJoinMode is NOT here: it already lives in join-mode-check.js.
//
// Threat T-24.11-02 (elevation of privilege): verbatim move - same
// endpoints/payloads (/api/network?action=set_server_mode,
// /api/network/status, /api/health, /api/contacts, /api/browse via the
// staying refreshBrowseSuggestions). The operator gate is enforced by the
// backend (403); the frontend surface is not widened. No new packages
// (T-24.11-SC n/a).
import { safeServerUrl } from '../users/server-url.js';
import { apiRaw } from '../../core/api.js';
import { showToast } from '../../ui/toast.js';
import { trapFocus, closeModal } from '../../ui/modal-dropdown.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { setServerModeState, setServerModeKnownState } from '../shell/app-state.js';
import { setServerMode as setSyncToastServerMode } from '../sync/sync-toast.js';
import { updateServerModeUI } from './server-dashboard.js';
import { loadAutostartSetting, loadAutoSyncIntervalSetting, loadSyncToastSilenced } from '../ui/ui-misc-actions.js';
import { browsePickerState, refreshBrowseSuggestions, loadDashboard } from '../projects/projects-dashboard.js';
import { loadContacts } from '../users/users-contacts.js';
// 24.14-06 (etapa 1b): owner imports are the defaults; an explicit deps
// object from tests still wins per-member (undefined members throw TypeError
// at the call site, preserving the WR-03 fail-fast pins that pass them).
function resolveDeps(deps) {
    return Object.assign({
        api: apiRaw, showToast, confirm: (msg) => confirm(msg),
        setServerModeState, setServerModeKnownState, updateServerModeUI,
        setSyncToastServerMode, loadAutostartSetting, loadAutoSyncIntervalSetting, loadSyncToastSilenced,
        browsePickerState, refreshBrowseSuggestions, trapFocus, ConfirmationModal, closeModal,
        loadContacts, loadDashboard, fetchImpl: (url, opts) => fetch(url, opts), probeServerHealth,
    }, deps);
}



// 23-Servidor: set server mode toggle
export async function setServerMode(enabled, deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['api', 'showToast', 'confirm', 'setServerModeState', 'setServerModeKnownState', 'updateServerModeUI']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-connections] missing required dep: ' + key);
        }
    }
    const msg = 'Este nodo guarda, sirve y parka; decide la autoridad. Requiere reinicio.';
    if (!deps.confirm(msg)) return false;
    try {
        const resp = await deps.api('/api/network/?action=set_server_mode', { method: 'POST', body: JSON.stringify({ enabled }) });
        if (resp && resp.ok) {
            deps.showToast('Cambio guardado: reinicia para aplicar', 'info');
            // Update UI immediately
            deps.setServerModeState(enabled);
            deps.setServerModeKnownState(true);
            document.body.dataset.serverMode = enabled ? 'on' : 'off';
            deps.updateServerModeUI();
        } else {
            deps.showToast('No se pudo activar el modo servidor. Comprueba la conexión y vuelve a intentarlo.', 'error');
        }
    } catch (e) {
        console.error('[setServerMode] Error:', e);
        deps.showToast('No se pudo activar el modo servidor. Comprueba la conexión y vuelve a intentarlo.', 'error');
    }
    return enabled;
}

// 23.1-02 (D-04): server_mode manda en el arranque y en la vista Conexión —
// única fuente que sincroniza serverMode con el backend y repinta la UI.
export async function syncServerMode(deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['api', 'setServerModeState', 'setServerModeKnownState', 'setSyncToastServerMode', 'updateServerModeUI', 'loadAutostartSetting', 'loadAutoSyncIntervalSetting', 'loadSyncToastSilenced']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-connections] missing required dep: ' + key);
        }
    }
    try {
        const statusResp = await deps.api('/api/network/status');
        if (statusResp.ok) {
            const status = await statusResp.json();
            const serverMode = status.server_mode === true;
            deps.setServerModeState(serverMode);
            deps.setServerModeKnownState(true);
            // Release the pre-role CSS gate as soon as the role is known, so
            // the dashboard never paints the owner variant on a server node.
            document.body.dataset.serverMode = serverMode ? 'on' : 'off';
            deps.setSyncToastServerMode(serverMode);
            deps.updateServerModeUI();
            deps.loadAutostartSetting();
            deps.loadAutoSyncIntervalSetting();
            if (serverMode) deps.loadSyncToastSilenced();
        }
    } catch (e) { console.error('[syncServerMode] server mode check failed:', e); }
}

// 22.11-05 (D-09/D-10/D-12 rollout): generic server-validated path picker —
// plain text input + native datalist fed by GET /api/browse?current=, 180ms
// debounce with AbortController aborting the previous flight, live
// existe/no-existe mark beside the field. The server re-checks exists+isdir
// fail-closed on save — the field value is never trusted. Relocation is the
// exception: its destination does not exist yet (manual move after the app
// closes), so allowMissing renders the mark informational and the save goes
// through the relocate flag (containment still enforced server-side).
export function setupServerPathPicker(inputId, listId, markId, opts, deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['refreshBrowseSuggestions']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-connections] missing required dep: ' + key);
        }
    }
    const input = document.getElementById(inputId);
    if (!input || input.dataset.pickerWired) return;
    if (!deps || !deps.browsePickerState || typeof deps.browsePickerState !== 'object') {
        throw new TypeError('[server-connections] missing required dep: browsePickerState');
    }
    input.dataset.pickerWired = '1';
    deps.browsePickerState[inputId] = { ctl: null, t: null, allowMissing: !!(opts && opts.allowMissing) };
    input.addEventListener('input', () => {
        const st = deps.browsePickerState[inputId];
        clearTimeout(st.t);
        st.t = setTimeout(() => deps.refreshBrowseSuggestions(inputId, listId, markId), 180);
    });
}

// Public health probe used by the owner retry and the G4 mode check.
// Returns the parsed health payload or null when unreachable.
export async function probeServerHealth(serverUrl, deps) {
    deps = resolveDeps(deps);
    const fetchImpl = (deps && deps.fetchImpl) || ((url, opts) => fetch(url, opts));
    const base = String(serverUrl || '').trim().replace(/\/+$/, '');
    if (!base) return null;
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(), 10000);
    try {
        const resp = await fetchImpl(base + '/api/health', { credentials: 'omit', signal: ctl.signal });
        if (!resp.ok) return null;
        return await resp.json().catch(() => null);
    } catch (e) {
        console.warn('[probeServerHealth] failed:', e && e.message ? e.message : e);
        return null;
    } finally {
        clearTimeout(timer);
    }
}

// ===== 23.2-06 (G4): minimal server share link =====
//
// A server share link carries exactly what a client needs to add the server
// as a contact: origin URL, server DID and display name. Fixed token, no
// expiry or revocation in this phase (T-23.2-10 accepted, deferred).
export const SERVER_SHARE_PREFIX = 'espejosync://server/';

export function encodeBase64Url(text) {
    const bytes = new TextEncoder().encode(text);
    let binary = '';
    bytes.forEach(b => { binary += String.fromCharCode(b); });
    return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export function decodeBase64Url(value) {
    const padded = value.replace(/-/g, '+').replace(/_/g, '/') + '='.repeat((4 - value.length % 4) % 4);
    const binary = atob(padded);
    const bytes = Uint8Array.from(binary, c => c.charCodeAt(0));
    return new TextDecoder().decode(bytes);
}

export function parseServerShareLink(raw) {
    const value = String(raw || '').trim();
    if (!value) return null;
    if (value.indexOf(SERVER_SHARE_PREFIX) === 0) {
        try {
            const parsed = JSON.parse(decodeBase64Url(value.slice(SERVER_SHARE_PREFIX.length)));
            return parsed && typeof parsed === 'object' ? parsed : null;
        } catch (e) {
            return null;
        }
    }
    // A bare URL is accepted too, but without a DID it cannot become a contact.
    if (/^https?:\/\//i.test(value)) {
        return { role: 'Servidor', server_url: value, did: '', name: '' };
    }
    return null;
}

export function showAddServerModal(deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['trapFocus']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-connections] missing required dep: ' + key);
        }
    }
    const modal = document.getElementById('add-server-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    const input = document.getElementById('add-server-link');
    if (input) input.value = '';
    const err = document.getElementById('add-server-error');
    if (err) { err.textContent = ''; err.classList.add('hidden'); }
    modal.classList.add('active');
    deps.trapFocus(modal);
    if (input) input.focus();
}

export async function addServerFromLink(deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['api', 'showToast', 'closeModal', 'loadContacts', 'loadDashboard']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-connections] missing required dep: ' + key);
        }
    }
    if (!deps || !deps.ConfirmationModal || typeof deps.ConfirmationModal.show !== 'function') {
        throw new TypeError('[server-connections] missing required dep: ConfirmationModal');
    }
    const errEl = document.getElementById('add-server-error');
    const setError = (message) => {
        if (!errEl) return;
        errEl.textContent = message || '';
        errEl.classList.toggle('hidden', !message);
    };
    setError('');

    const input = document.getElementById('add-server-link');
    const payload = parseServerShareLink(input ? input.value : '');
    if (!payload || !payload.server_url) {
        setError('Pega un enlace de servidor válido.');
        return;
    }
    // 23.17.1-11 (WR-04/D-25/F1): el enlace es entrada no fiable. Rechazar
    // esquemas ajenos a http/https ANTES de sondear o persistir el contacto,
    // y guardar siempre el valor devuelto por el helper, nunca el crudo.
    const serverUrl = safeServerUrl(payload.server_url);
    if (!serverUrl) {
        setError('La URL del servidor no es válida: usa http:// o https://.');
        return;
    }

    // Health check: if Tailcat is available, use it as primary transport
    // (skip slow/unreliable direct LAN check). Otherwise try direct.
    let health = null;
    let usedTailcat = false;
    if (payload.tailcat_addr) {
        // Tailcat is available — skip direct health check and proceed.
        // The backend will verify connectivity via the tunnel.
        usedTailcat = true;
    } else {
        // No Tailcat — try direct LAN health check.
        const probe = typeof deps.probeServerHealth === 'function' && deps.probeServerHealth !== probeServerHealth
            ? deps.probeServerHealth
            : (url) => probeServerHealth(url, deps);
        health = await probe(serverUrl);
        if (!health) {
            setError('No se pudo alcanzar el servidor indicado. Comprueba la URL, el puerto y que el servidor esté en marcha y accesible desde esta red.');
            return;
        }
        if (health.server_mode !== true) {
            setError('El destino no es un servidor EspejoSync en modo servidor.');
            return;
        }
    }

    const did = String(payload.did || '').trim();
    if (!did) {
        setError('El enlace no incluye el token de identidad del servidor. Pide un enlace nuevo.');
        return;
    }
    const name = String(payload.name || 'Servidor').trim() || 'Servidor';

    // D-1.2: Show confirmation modal with server info before sending
    const serverIp = (() => {
        try {
            const url = new URL(serverUrl);
            return url.hostname;
        } catch (e) {
            return serverUrl;
        }
    })();
    const confirmMsg = `¿Añadir el servidor "${name}" (${serverIp}) a tus contactos?\n\nDID: ${did}`;
    const confirmed = await deps.ConfirmationModal.show(confirmMsg, {
        title: 'Confirmar añadir servidor',
        confirmText: 'Añadir',
        variant: 'primary',
    });
    if (!confirmed) {
        return;
    }

    // 23.10: one request to the server. The contact is created pending and the
    // handshake travels with the server's DID/URL/Tailcat; the server accepts
    // it, and only then does this node show a verified server contact. No
    // local_only shortcut (that marked the server verified before answering)
    // and no manual /api/network/share: the same durable handshake as any DID.
    try {
        const resp = await deps.api('/api/contacts/', {
            method: 'POST',
            body: JSON.stringify({
                did,
                display_name: name,
                server_url: serverUrl,
                tailcat_addr: payload.tailcat_addr || '',
                kind: 'server',
            }),
        });
        if (!resp.ok) {
            const body = await resp.json().catch(() => ({}));
            setError(body.error || ('No se pudo enviar la solicitud (' + resp.status + ')'));
            return;
        }
        const data = await resp.json().catch(() => ({}));
        deps.closeModal('add-server-modal');
        if (data.merged) {
            deps.showToast('Servidor ya añadido: solicitud reenviada al servidor', 'info');
        } else if (data.delivery === 'deferred') {
            deps.showToast('Servidor guardado. No hay una dirección alcanzable ahora: la solicitud se enviará cuando el servidor esté accesible.', 'warning');
        } else {
            deps.showToast('Solicitud enviada al servidor: aparecerá como servidor cuando la acepte.', 'success');
        }
        try { await deps.loadContacts(); } catch (e) { /* best effort */ }
        try { await deps.loadDashboard(); } catch (e) { /* best effort */ }
    } catch (e) {
        setError('Error de conexión: ' + e.message);
    }
}
