// 22.8-02 R4: la confirmación en dos pasos de la que dependen también el
// borrado de contacto y "Transferir la corona" del Sentenciador.
import { confirmDangerous } from './ui/confirm.js';
import { captureDashboardDetails, restoreDashboardDetails, hasActiveInlineEdit } from './ui/dashboard-state.js';
import { contactsApi, syncApi } from './core/api.js';
import { emitIncomingChanges } from './core/events.js';
// 23.17.1 Nyquist GAP-01 (INV-12): the single clipboard copier now lives in a
// shared module so feature bundles cannot grow a second, dishonest one.
import { copyToClipboard } from './core/clipboard.js';
import { submitDidContact } from './features/users/did_dialog.js';
import { renderRelay } from './features/network/relay.js';
import { updateNetworkStatusIndicator, getLastUnifiedStatus, formatStatusLastCheck, paintSecurityWarnings } from './features/network/status.js';
// 22.12-04 (tracer, D-03 retargeted): the pending-shares singleton lives in
// its own pure module so the deep-compare publish gate is vitest-coverable;
// esbuild inlines it into this bundle (no second singleton at runtime).
import { pendingSharesStore } from './features/sync/shares-store.js';
import { showSyncCompletedToast, setServerMode as setSyncToastServerMode, setSyncToastSilenced } from './features/sync/sync-toast.js';
import {
    buildTransferRows,
    resolveRowStatus,
    STATUS_LABELS,
    NEUTRAL_SPEED,
    dismissed as transferDismissed,
    transferFailureCause,
} from './features/sync/transfer-panel.js';
import { parseSilencedResponse, buildSilencedBody, mergeSilencedState } from './features/sync/sync-toast-setting.js';
// 23.19-08 (D-07/D-08): el ámbito del filtro se ajusta en la configuración del
// Nodo ya existente; módulo puro testado, esbuild lo inlinea en este bundle.
import { extensionRulesControlHtml, createExtensionRulesController } from './features/projects/extension-rules-settings.js';
import { isCancellableParkingEntry, renderCancelButton, getParkingSourceLabel, getParkingSourceBadge, getParkingStateLabel, renderCapacityWarning, CAPACITY_WARNING_TEXT, getWorkspaceCopyLabel, renderWorkspaceCopiaRow, membershipPendingSummary, membershipPendingLinkHtml } from './features/sync/parking-view.js';
import { decideJoinMode } from './features/server/join-mode-check.js';
// 22.12-review (BL-02/BL-03): pure DOM-free escapers for sinks covered by
// vitest; esbuild inlines this module into the bundle like shares-store.
import { escapeText, escapeAttr } from './lib/escape.js';
// 22.12-review BL-03: the pending-share card renderer lives in its own
// pure module (no inline handlers from untrusted data); esbuild inlines it.
import { pendingShareCardHtml, bindShareCardActions } from './features/network/share-card.js';
// 23.9: contacto y proyecto comparten fila durable pero van a columnas
// distintas del dashboard (Conexiones vs Proyectos). La clasificación vive en
// un módulo puro y testado; esbuild lo inlinea en este bundle.
import { partitionPendingShares, outgoingRequestForDid, outgoingStatusChanges } from './features/sync/pending-invites.js';
// 22.12-07 (G-22.12-1-4 part 4a): the card general-invite contract lives
// in its own pure module (DID-plus-address body, truthful toast decision);
// esbuild inlines it into this bundle like share-card.
import { resolveCardInvitePeer, buildCardInviteBody, cardInviteFeedback, buildLanCardAction } from './features/users/card-invite.js';
// 22.12-09 (G-22.12-1-3): the LAN→card fusion predicate lives in its own
// pure module (strict DID equality plus a DID-less-side IP fallback);
// esbuild inlines it into this bundle like share-card.
import { lanPeerFusesIntoContact } from './features/network/lan-fusion.js';
// 22.12-10 (G-22.12-1-2): the visible contact name never renders identity
// or machine material — pure module, esbuild inlines it like share-card.
import { displayContactName } from './features/users/contact-name.js';
// 23.17.1-11 (WR-04/D-25): el server_url del enlace compartido se valida
// antes de persistirse y se escapa en el modal; módulo puro, esbuild lo inlinea.
import { safeServerUrl, serverOptionHtml } from './features/users/server-url.js';
import { buildConnectionsViewModel, buildConnectionCardModel, buildCollaboratorModel, PRESENCE_WINDOW_MS, isServerContact } from './features/server/connections-source.js';import { OWNER_RETRY_DELAYS_MS, retryOwnerReachability } from './features/server/owner-retry.js';
// 23.17.1 (bug 1): una solicitud pendiente nunca se pinta como aceptada;
// módulo puro testado, esbuild lo inlinea en este bundle.
import { contactStateLabel, contactTypeLabel, contactDetailStateLabel, isAcceptedContact } from './features/server/contact-state.js';
// 23.17.1 (bug 3): el panel de alertas se alimenta de /api/activity, la misma
// fuente del badge; módulo puro testado y lineado por esbuild.
import { activityAlertHtml, alertsPageInfoLabel, alertsEmptyHtml } from './features/sync/alerts-view.js';
// 23.17-05: static view fragments are mounted before the first switchTab.
import { loadViews, bindActions } from './core/view-loader.js';

// D-14/B6: one honest state for a node without a live authority signal. A
// change waits in the custodian's parking; no toast claims it was applied.
const AUTHORITY_NO_SIGNAL_TEXT = 'autoridad sin señal — cambios en parking';

let currentUser = null;
let users = [];
let projects = [];
let currentProject = null;
let filesCurrentPath = '/';
let readinessPollInterval = null;
let activityStaleTimer = null;
// 22-23: ping status polling for owner→collaborator notifications
let pingStatusPollInterval = null;
let lastKnownPingAt = null;
// 27c-gap: network status polling for topbar indicator
let networkStatusPollInterval = null;
// 22.5-C1: dashboard polling for reactive UI
let dashboardPollInterval = null;
// 23-Servidor: server mode tracking
let serverMode = false;
// B7: el rol se resuelve una sola vez (syncServerMode). Mientras no se sabe,
// el panel de servidor no se publica; una vez resuelto como "off", ninguna
// llamada de invitación/reintento puede volver a mostrarlo.
let serverModeKnown = false;
// EXTRA3: última lista de proyectos pintada, para hidratar el estado de lock
// sin depender de la variable local de loadDashboard.
let dashboardProjectsCache = [];
let originalDocumentTitle = document.title;

// Tab system
let openTabs = [];       // [{id, type, label, projectId}]
let activeTabId = null;  // 'dashboard' | 'conexion' | projectId
let tabStates = {};      // { [tabId]: { currentProject, filesCurrentPath, ... } }

function checkAuth() {
    currentUser = { id: 1, username: 'Operador' };
    fetch('/api/user/profile', { credentials: 'same-origin' })
        .then(r => r.ok ? r.json() : null)
        .then(data => {
            if (data && data.id) {
                currentUser = { 
                    id: data.id, 
                    username: data.username, 
                    display_name: data.display_name || data.visible_name || data.username 
                };
                updateUserDisplay();
            }
        })
        .catch(() => {});
    updateUserDisplay();
    return true;
}

function updateUserDisplay() {
    const avatar = document.getElementById('user-avatar');
    const name = document.getElementById('user-name');
    if (currentUser) {
        // Avatar uses username first char (fallback), name uses display_name (fallback to username)
        avatar.textContent = (currentUser.username || '?').charAt(0).toUpperCase();
        name.textContent = currentUser.display_name || currentUser.username;
    }
    // Also update mobile user menu avatar
    const mobileAvatar = document.getElementById('mobile-user-avatar');
    if (mobileAvatar) mobileAvatar.textContent = avatar.textContent;
}

// 23.17-02: native <dialog> panels share the close contract of ui/modal.js.
// `cancel` (Escape) and `close` (Escape / backdrop / .close()) both route to
// the panel cleanup; the browser makes the background inert and restores focus
// to the invoker, so no manual focus trap or __returnFocusTo is needed.
function bindDialogClose(panelId, onClose) {
    const panel = document.getElementById(panelId);
    if (!panel) return;
    panel.addEventListener("cancel", onClose);
    panel.addEventListener("close", onClose);
    if ("closedby" in panel) panel.setAttribute("closedby", "any");
    // Full-viewport dialogs leave no clickable ::backdrop, so clicks on the
    // dimmed area target the dialog itself. This is the pointer fallback for
    // platforms that do not support closedby="any".
    panel.addEventListener("click", handleDialogBackdropClick);
}

function handleDialogBackdropClick(e) {
    if (e.target === this && this.open) this.close();
}

function toggleMobileUserMenu() {
    const menu = document.getElementById('mobile-user-menu');
    if (!menu) return;

    // Sync avatar/name
    const avatar = document.getElementById('user-avatar');
    const name = document.getElementById('user-name');
    document.getElementById('mobile-user-menu-avatar').textContent = avatar.textContent;
    document.getElementById('mobile-user-menu-name').textContent = name.textContent;

    if (menu.open) {
        closeMobileUserMenu();
        return;
    }
    menu.classList.remove('hidden');
    bindDialogClose('mobile-user-menu', handleMobileUserMenuClose);
    menu.showModal();
    menu.querySelector('button')?.focus();
}

function closeMobileUserMenu() {
    const menu = document.getElementById('mobile-user-menu');
    if (menu && menu.open) menu.close();
}

function handleMobileUserMenuClose() {
    const menu = document.getElementById('mobile-user-menu');
    const overlay = document.getElementById('mobile-user-menu-overlay');
    if (menu) menu.classList.add('hidden');
    if (overlay) overlay.classList.add('hidden');
}

function showProfileModal() {
    document.getElementById('profile-name').value = currentUser ? (currentUser.display_name || currentUser.username) : '';
    const modal = document.getElementById('profile-modal');
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    document.getElementById('profile-name').focus();
    // 22.8-05 R11: show the device token beside the visible name so the user
    // learns that renaming does not rotate their identity.
    fetchIdentity().then((identity) => {
        const tokenEl = document.getElementById('profile-identity-token');
        if (tokenEl) tokenEl.value = identity && identity.user_id ? identity.user_id : '';
    });
}

async function updateProfile() {
    const name = document.getElementById('profile-name').value.trim();
    if (!name) return;
    try {
        const resp = await api('/api/user/profile/update', {
            method: 'PUT',
            body: JSON.stringify({ display_name: name }),
        });
        if (resp.ok) {
            currentUser.display_name = name;
            updateUserDisplay();
            closeModal('profile-modal');
            loadIdentityCard();
        }
    } catch (e) {}
}

// 22.8-05 R11: identity card in the "General" settings section. The token is
// the device's DID (did:ed25519:...) served by GET /api/identity; the visible
// name is stored per-user. Renaming MUST NOT change the token — the e2e
// (settings.spec.ts "identidad") proves it by reading the token before and
// after a rename.
let cachedIdentity = null;
async function fetchIdentity() {
    try {
        const resp = await api('/api/identity');
        if (!resp.ok) return null;
        cachedIdentity = await resp.json();
        return cachedIdentity;
    } catch (e) {
        return cachedIdentity;
    }
}

async function loadIdentityCard() {
    const nameEl = document.getElementById('identity-display-name');
    const tokenEl = document.getElementById('identity-token');
    if (nameEl) {
        nameEl.textContent = currentUser ? (currentUser.display_name || currentUser.username || '---') : '---';
    }
    const identity = await fetchIdentity();
    if (tokenEl) tokenEl.value = identity && identity.user_id ? identity.user_id : '';
}

// D-31: the credential is copied from the input value through the single
// canonical copier. No direct clipboard API and no token in a toast.
async function copyIdentityToken(ev) {
    // CR-01: #identity-token is mounted at boot but stays empty until the
    // Conexión tab loads. Resolve the clicked button's own field first, then
    // the first NON-EMPTY credential field, then the identity endpoint. This
    // keeps the "Mi Perfil" Copiar button honest on a fresh session (INV-12/13).
    const group = ev && ev.target && ev.target.closest ? ev.target.closest('.form-group, .net-status-detail') : null;
    const sibling = group && group.querySelector('input[id$="-identity-token"], #identity-token');
    const candidates = [sibling, document.getElementById('identity-token'), document.getElementById('profile-identity-token')];
    let token = '';
    for (const candidate of candidates) {
        if (candidate && candidate.value) { token = candidate.value; break; }
    }
    if (!token) token = ((await fetchIdentity()) || {}).user_id || '';
    if (!token) { showToast('Token de identidad no disponible', 'warning'); return; }
    copyToClipboard(token)
        .then(() => showToast('Token de identidad copiado', 'success'))
        .catch(() => showToast('No se pudo copiar el token', 'error'));
}

async function getCurrentUserDID() {
    const identity = await fetchIdentity();
    return identity && identity.user_id ? identity.user_id : '';
}

function getCurrentUserName() {
    return currentUser ? (currentUser.display_name || currentUser.username) : '';
}

// collectLocalChanges recoge los cambios locales pendientes para un proyecto remoto.
// Devuelve un array de operaciones de cambio (create/update/delete/move).
async function collectLocalChanges(remoteId) {
    try {
        const resp = await api(`/api/remote-projects/${remoteId}/local-changes`);
        if (!resp.ok) return [];
        const data = await resp.json();
        return data.changes || [];
    } catch (e) {
        console.warn('[collectLocalChanges] failed:', e);
        return [];
    }
}

// 22.8-05 R10: "Acerca de" section fed by GET /api/version (real build
// metadata, never invented — the e2e compares it against the API response).
async function loadAcercaDe() {
    const versionEl = document.getElementById('acerca-version');
    const buildEl = document.getElementById('acerca-build-date');
    const commitEl = document.getElementById('acerca-commit');
    if (!versionEl || !buildEl || !commitEl) return;
    try {
        const resp = await api('/api/version');
        const data = await resp.json();
        versionEl.textContent = data.version || '---';
        buildEl.textContent = data.build_date && data.build_date !== 'unknown' ? data.build_date : '—';
        commitEl.textContent = data.commit && data.commit !== 'none' ? data.commit : '—';
    } catch (e) {
        versionEl.textContent = '---';
    }
}

function logout() {
    lock();
}

async function lock() {
    try { await fetch('/api/gate/lock', { method: 'POST', credentials: 'same-origin' }); } catch (e) {}
    localStorage.removeItem('user');
    currentUser = null;
    window.location.href = '/gate';
}

function getAuthHeader() {
    return {};
}

// INV-12 (no false success / stuck state): every call is time-boxed. A fetch
// that neither resolves nor rejects (slow/asleep LAN peer, stalled socket)
// must not hang an `await` forever and freeze a caller's `finally` (e.g. the
// "Uniéndose" join button). Mirrors core/api.ts apiFetch timeout.
const API_TIMEOUT_MS = 30000;

async function api(url, options = {}) {
    const { signal: externalSignal, timeout, ...rest } = options;
    const timeoutMs = typeof timeout === 'number' ? timeout : API_TIMEOUT_MS;
    const controller = new AbortController();
    // `timeout <= 0` DISABLES the timeout (callers use `timeout: 0` for
    // hours-long transfers); scheduling `abort()` anyway — with `0`, which
    // fires immediately — kills every request with `signal is aborted`.
    // Only arm the timer for a positive bound. `clearTimeout` on cleanup.
    let timer = null;
    if (timeoutMs > 0) {
        timer = setTimeout(() => controller.abort(), timeoutMs);
    }
    // Chain a caller-supplied AbortSignal onto our internal controller so
    // superseded flights (e.g. server-validated pickers) still cancel.
    if (externalSignal) {
        if (externalSignal.aborted) controller.abort();
        else externalSignal.addEventListener('abort', () => controller.abort(), { once: true });
    }
    try {
        const response = await fetch(url, {
            credentials: 'same-origin',
            ...rest,
            signal: controller.signal,
            headers: { 'Content-Type': 'application/json', ...options.headers },
        });
        if (response.status === 401) {
            window.location.href = '/gate';
            throw new Error('Sesión expirada.');
        }
        return response;
    } finally {
        if (timer !== null) clearTimeout(timer);
    }
}

// ============ Backend Readiness Polling (29-gap-04, hardened 22.7-08) ============
// Polls /api/health with exponential backoff until 200 (all subsystems ready).
// The splash screen in index.html is shown by default; this hides it on success.
// Hardened with: defensive DOM queries, robust response parsing, 60s hard timeout, error logging.
async function waitForBackendReady() {
    const splash = document.getElementById('splash-screen');
    const messageEl = document.getElementById('splash-message');
    const subsystemsEl = document.getElementById('splash-subsystems');
    const delays = [1000, 2000, 4000, 8000]; // exponential backoff in ms
    const maxDelay = 30000; // cap at 30s
    const deadline = Date.now() + 60000; // hard 60s timeout

    let attempt = 0;
    let subsystemsShown = false;
    while (true) {
        // Hard timeout: force-hide splash and continue app initialization
        if (Date.now() > deadline) {
            console.error('[waitForBackendReady] Hard timeout reached after 60s — forcing splash hide');
            if (splash) splash.classList.add('hidden');
            return;
        }

        try {
            const resp = await fetch('/api/health', { credentials: 'same-origin' });
            if (resp.ok) {
                // 200 = all subsystems ready (db_ok, storage_ok, network_ok, gate_ok, http_ok)
                // Mark all as ready, then fade out
                updateSubsystemStatus('db', true);
                updateSubsystemStatus('storage', true);
                updateSubsystemStatus('network', true);
                updateSubsystemStatus('gate', true);
                updateSubsystemStatus('http', true);
                // Brief pause to show all green, then fade out
                await new Promise(r => setTimeout(r, 300));
                if (splash) splash.classList.add('hidden');
                return;
            }
            // 503 = degraded, update individual subsystem indicators
            let data = {};
            try {
                data = await resp.json();
            } catch (parseErr) {
                console.error(`[waitForBackendReady] Attempt ${attempt + 1}: JSON parse error`, parseErr);
                data = {};
            }
            // Defensive: if response missing expected keys, treat as degraded
            const expectedKeys = ['db_ok', 'storage_ok', 'network_ok', 'gate_ok', 'http_ok'];
            const hasExpectedKeys = expectedKeys.every(k => k in data);
            if (!hasExpectedKeys) {
                console.warn(`[waitForBackendReady] Attempt ${attempt + 1}: health response missing expected keys`, data);
                data = {};
            }
            if (!subsystemsShown && subsystemsEl) {
                subsystemsEl.style.display = 'flex';
                subsystemsShown = true;
            }
            updateSubsystemStatus('db', data.db_ok);
            updateSubsystemStatus('storage', data.storage_ok);
            updateSubsystemStatus('network', data.network_ok);
            updateSubsystemStatus('gate', data.gate_ok);
            updateSubsystemStatus('http', data.http_ok);
            const failed = [];
            if (data.db_ok === false) failed.push('base de datos');
            if (data.storage_ok === false) failed.push('almacenamiento');
            if (data.network_ok === false) failed.push('red');
            if (data.gate_ok === false) failed.push('puerta de acceso');
            if (data.http_ok === false) failed.push('servidor HTTP');
            if (messageEl) {
                const detail = failed.length ? ' (' + failed.join(', ') + ')' : '';
                messageEl.textContent = 'Iniciando EspejoSync...' + detail;
            }
        } catch (e) {
            // Network error (backend not up yet) or any other caught exception
            console.error(`[waitForBackendReady] Attempt ${attempt + 1}: caught exception`, e);
            if (messageEl) {
                messageEl.textContent = 'Iniciando EspejoSync... (conectando)';
            }
            // Keep all in checking state
            updateSubsystemStatus('db', null);
            updateSubsystemStatus('storage', null);
            updateSubsystemStatus('network', null);
            updateSubsystemStatus('gate', null);
            updateSubsystemStatus('http', null);
        }

        // Exponential backoff
        const delay = attempt < delays.length ? delays[attempt] : maxDelay;
        await new Promise(r => setTimeout(r, delay));
        attempt++;
    }
}

function updateSubsystemStatus(key, ready) {
    const el = document.getElementById('subsystem-' + key);
    const statusEl = document.getElementById('subsystem-' + key + '-status');
    const iconEl = el ? el.querySelector('.splash-subsystem-icon') : null;
    if (!el || !statusEl || !iconEl) return;
    el.classList.remove('ready', 'failed', 'checking');
    if (ready === true) {
        el.classList.add('ready');
        iconEl.textContent = '✓';
        statusEl.textContent = 'Listo';
    } else if (ready === false) {
        el.classList.add('failed');
        iconEl.textContent = '✗';
        statusEl.textContent = 'Falló';
    } else {
        el.classList.add('checking');
        iconEl.textContent = '⏳';
        statusEl.textContent = 'Comprobando...';
    }
}

// ===== 23.17-05: delegated data-action registry (generated from the former inline handlers) =====
// Each entry is a named function; the attribute value only selects a key in a
// Map. No attribute value is ever interpolated into code or HTML (T-23.17-07).
function dispatchDomEvent(ev) {
    const el = ev.target && ev.target.closest ? ev.target.closest('[data-action]') : null;
    if (!el) return;
    // Un checkbox o radio dispara `click` y `change` para UNA sola acción del
    // usuario; despachar en ambos pedía confirmación dos veces (p. ej. al
    // activar el modo servidor). `change` es el único despacho para estos
    // controles; los botones siguen usando `click`.
    if (ev.type === 'click' && el.matches && el.matches('input[type="checkbox"], input[type="radio"]')) return;
    const fn = DOM_ACTIONS.get(el.dataset.action);
    if (typeof fn === 'function') fn(ev);
}
const DOM_ACTIONS = new Map([
    ["act_0", function invoke_toggleMobileUserMenu_0(ev) {
        const _this = ev && ev.target;
        toggleMobileUserMenu();
    }],
    ["act_1", function invoke_showProfileModal_1(ev) {
        const _this = ev && ev.target;
        showProfileModal(); closeMobileUserMenu();
    }],
    ["act_2", function invoke_lock_2(ev) {
        const _this = ev && ev.target;
        lock(); closeMobileUserMenu();
    }],
    ["act_3", function invoke_closeMobileUserMenu_3(ev) {
        const _this = ev && ev.target;
        closeMobileUserMenu();
    }],
    ["act_4", function invoke_switchTab_4(ev) {
        const _this = ev && ev.target;
        switchTab('dashboard');
    }],
    ["act_5", function invoke_showNetworkStatusModal_5(ev) {
        const _this = ev && ev.target;
        showNetworkStatusModal();
    }],
    ["act_6", function invoke_toggleDropdown_6(ev) {
        const _this = ev && ev.target;
        toggleDropdown('new-project-dropdown');
    }],
    ["act_7", function invoke_closeDropdown_7(ev) {
        const _this = ev && ev.target;
        closeDropdown('new-project-dropdown');showCreateProjectModal();
    }],
    ["act_8", function invoke_closeDropdown_8(ev) {
        const _this = ev && ev.target;
        closeDropdown('new-project-dropdown');showJoinProjectModal();
    }],
    ["act_9", function invoke_closeDropdown_9(ev) {
        const _this = ev && ev.target;
        closeDropdown('new-project-dropdown');showAddServerModal();
    }],
    ["act_10", function invoke_closeDropdown_10(ev) {
        const _this = ev && ev.target;
        closeDropdown('new-project-dropdown');showAddContactDidModal();
    }],
    ["act_11", function invoke_openAlertsPanel_11(ev) {
        const _this = ev && ev.target;
        openAlertsPanel();
    }],
    ["act_12", function invoke_openPendingPanel_12(ev) {
        const _this = ev && ev.target;
        openPendingPanel();
    }],
    // D-15/D-17: the settings live in the Conexión view (General/Rol/Red), so
    // the gear button keeps reaching them through the same in-place tab switch.
    // 23.17.1-04 removed this handler but left the button in index.html, which
    // made it dead (INV-13). Keep the button and its action in sync.
    ["act_13", function invoke_switchTab_13(ev) {
        const _this = ev && ev.target;
        switchTab('conexion');
    }],
    ["act_14", function invoke_showProfileModal_14(ev) {
        const _this = ev && ev.target;
        showProfileModal();
    }],
    // D-32: identity sharing is merged into the existing contact-share modal.
    // The former settings shortcut is retired; no new action or dialog is added.
    ["act_15", function invoke_showContactShareModal_15(ev) {
        const _this = ev && ev.target;
        showContactShareModal();
    }],
    ["act_16", function invoke_loadServerDashboard_16(ev) {
        const _this = ev && ev.target;
        loadServerDashboard();
    }],
    ["act_17", function invoke_loadPendingInboxPanel_17(ev) {
        const _this = ev && ev.target;
        loadPendingInboxPanel();
    }],
    ["act_18", function invoke_pickDataFolder_18(ev) {
        const _this = ev && ev.target;
        pickDataFolder();
    }],
    ["act_19", function invoke_saveDataFolder_19(ev) {
        const _this = ev && ev.target;
        saveDataFolder();
    }],
    ["act_20", function invoke_showServerShareModal_20(ev) {
        const _this = ev && ev.target;
        showServerShareModal();
    }],
    ["act_22", function invoke_setSyncToastSilencedTogg_22(ev) {
        const _this = ev && ev.target;
        setSyncToastSilencedToggle(_this.checked);
    }],
    ["act_autostart_toggle", function invoke_setAutostartToggle(ev) {
        const _this = ev && ev.target;
        setAutostartToggle(_this.checked);
    }],
    ["act_autosync_interval_slide", function invoke_setAutoSyncIntervalSlide(ev) {
        const _this = ev && ev.target;
        setAutoSyncInterval(parseInt(_this.value, 10));
    }],
    ["act_23", function invoke_copyIdentityToken_23(ev) {
        const _this = ev && ev.target;
        copyIdentityToken(ev);
    }],
    ["act_24", function invoke_showContactShareModal_24(ev) {
        const _this = ev && ev.target;
        showContactShareModal();
    }],
    ["act_25", function invoke_changeAlertsFilter_25(ev) {
        const _this = ev && ev.target;
        changeAlertsFilter(_this.value);
    }],
    ["act_27", function invoke_copyTailcatAddr_27(ev) {
        const _this = ev && ev.target;
        copyTailcatAddr();
    }],
    ["act_28", function invoke_toggleTailcat_28(ev) {
        const _this = ev && ev.target;
        toggleTailcat();
    }],
    ["act_30", function invoke_loadContacts_30(ev) {
        const _this = ev && ev.target;
        loadContacts();
    }],
    ["act_50", function invoke_setServerMode_50(ev) {
        const _this = ev && ev.target;
        setServerMode(_this.checked);
    }],
    ["act_51", function invoke_resetInstance_51(ev) {
        const _this = ev && ev.target;
        resetInstance();
    }],
    ["act_52", function invoke_saveLanInviteHost_52(ev) {
        const _this = ev && ev.target;
        saveLanInviteHost();
    }],
    ["act_53", function invoke_networkAction_53(ev) {
        const _this = ev && ev.target;
        networkAction('firewall');
    }],
    ["act_54", function invoke_regenerateTLSCert_54(ev) {
        const _this = ev && ev.target;
        regenerateTLSCert();
    }],
    ["act_55", function invoke_downloadCACert_55(ev) {
        const _this = ev && ev.target;
        downloadCACert();
    }],
    ["act_56", function invoke_networkAction_56(ev) {
        const _this = ev && ev.target;
        networkAction('tls_enable');
    }],
    ["act_57", function invoke_networkAction_57(ev) {
        const _this = ev && ev.target;
        networkAction('tls_disable');
    }],
    ["act_58", function invoke_saveCustomTLSCerts_58(ev) {
        const _this = ev && ev.target;
        saveCustomTLSCerts();
    }],
    ["act_59", function invoke_activityMarkAllSeen_59(ev) {
        const _this = ev && ev.target;
        activityMarkAllSeen();
    }],
    ["act_62", function invoke_closeModal_62(ev) {
        const _this = ev && ev.target;
        closeModal('share-modal');
    }],
    ["act_63", function invoke_confirmShare_63(ev) {
        const _this = ev && ev.target;
        confirmShare();
    }],
    ["act_72", function invoke_closeModal_72(ev) {
        const _this = ev && ev.target;
        closeModal('accept-share-modal');
    }],
    ["act_73", function invoke_acceptShare_73(ev) {
        const _this = ev && ev.target;
        acceptShare();
    }],
    ["act_74", function invoke_closeModal_74(ev) {
        const _this = ev && ev.target;
        closeModal('profile-modal');
    }],
    ["act_75", function invoke_updateProfile_75(ev) {
        const _this = ev && ev.target;
        updateProfile();
    }],
    ["act_76", function invoke_closeModal_76(ev) {
        const _this = ev && ev.target;
        closeModal('create-user-modal');
    }],
    ["act_77", function invoke_createUser_77(ev) {
        const _this = ev && ev.target;
        createUser();
    }],
    ["act_78", function invoke_closeModal_78(ev) {
        const _this = ev && ev.target;
        closeModal('create-project-modal');
    }],
    ["act_79", function invoke_createProject_79(ev) {
        const _this = ev && ev.target;
        createProject();
    }],
    ["act_80", function invoke_closeModal_80(ev) {
        const _this = ev && ev.target;
        closeModal('join-project-modal');
    }],
    ["act_81", function invoke_joinProjectWithToken_81(ev) {
        const _this = ev && ev.target;
        joinProjectWithToken();
    }],
    ["act_82", function invoke_closeModal_82(ev) {
        const _this = ev && ev.target;
        closeModal('add-contact-did-modal');
    }],
    ["act_83", function invoke_submitAddContactDid_83(ev) {
        const _this = ev && ev.target;
        submitAddContactDid();
    }],
    ["act_84", function invoke_closeModal_84(ev) {
        const _this = ev && ev.target;
        closeModal('add-server-modal');
    }],
    ["act_85", function invoke_addServerFromLink_85(ev) {
        const _this = ev && ev.target;
        addServerFromLink();
    }],
    ["act_86", function invoke_toggleServerShareOptIn_86(ev) {
        const _this = ev && ev.target;
        toggleServerShareOptIn(_this.checked);
    }],
    ["act_87", function invoke_closeModal_87(ev) {
        const _this = ev && ev.target;
        closeModal('server-share-modal');
    }],
    ["act_88", function invoke_generateServerShareLink_88(ev) {
        const _this = ev && ev.target;
        generateServerShareLink();
    }],
    ["act_89", function invoke_copyServerShareLink_89(ev) {
        const _this = ev && ev.target;
        copyServerShareLink();
    }],
    ["act_90", function invoke_toggleContactShareOptIn_90(ev) {
        const _this = ev && ev.target;
        toggleContactShareOptIn(_this.checked);
    }],
    ["act_91", function invoke_closeModal_91(ev) {
        const _this = ev && ev.target;
        closeModal('contact-share-modal');
    }],
    ["act_92", function invoke_generateContactLink_92(ev) {
        const _this = ev && ev.target;
        generateContactLink();
    }],
    ["act_93", function invoke_copyContactLink_93(ev) {
        const _this = ev && ev.target;
        copyContactLink();
    }],
    ["act_94", function invoke_cancelGeneralInvite_94(ev) {
        const _this = ev && ev.target;
        cancelGeneralInvite();
    }],
    ["act_95", function invoke_confirmGeneralInvite_95(ev) {
        const _this = ev && ev.target;
        confirmGeneralInvite();
    }],
    ["act_96", function invoke_closeModal_96(ev) {
        const _this = ev && ev.target;
        closeModal('invite-project-modal');
    }],
    ["act_97", function invoke_inviteToProject_97(ev) {
        const _this = ev && ev.target;
        inviteToProject();
    }],
    ["act_98", function invoke_closeModal_98(ev) {
        const _this = ev && ev.target;
        closeModal('invite-link-modal');
    }],
    ["act_99", function invoke_copyInviteLink_99(ev) {
        const _this = ev && ev.target;
        copyInviteLink();
    }],
    ["act_100", function invoke_closeModal_100(ev) {
        const _this = ev && ev.target;
        closeModal('revoke-member-modal');
    }],
    ["act_101", function invoke_confirmRevokeMember_101(ev) {
        const _this = ev && ev.target;
        confirmRevokeMember();
    }],
    ["act_102", function invoke_filesBulkEditKindChanged_102(ev) {
        const _this = ev && ev.target;
        filesBulkEditKindChanged();
    }],
    ["act_103", function invoke_closeModal_103(ev) {
        const _this = ev && ev.target;
        closeModal('bulk-edit-modal');
    }],
    ["act_104", function invoke_submitBulkEdit_104(ev) {
        const _this = ev && ev.target;
        submitBulkEdit();
    }],
    ["act_105", function invoke_confirmMarkPersistent_105(ev) {
        const _this = ev && ev.target;
        confirmMarkPersistent();
    }],
    ["act_106", function invoke_closeModal_106(ev) {
        const _this = ev && ev.target;
        closeModal('persistent-modal');
    }],
    ["act_107", function invoke_closeModal_107(ev) {
        const _this = ev && ev.target;
        closeModal('exclusions-modal');
    }],
    ["act_108", function invoke_closeModal_108(ev) {
        const _this = ev && ev.target;
        closeModal('trash-modal');
    }],
    ["act_109", function invoke_closeBackupWindow_109(ev) {
        const _this = ev && ev.target;
        closeBackupWindow();
    }],
    ["act_110", function invoke_closeModal_110(ev) {
        const _this = ev && ev.target;
        closeModal('relocate-modal');
    }],
    ["act_111", function invoke_confirmRelocate_111(ev) {
        const _this = ev && ev.target;
        confirmRelocate();
    }],
    ["act_120", function invoke_refreshNetworkStatus_120(ev) {
        const _this = ev && ev.target;
        refreshNetworkStatus();
    }],
    ["act_121", function invoke_forceNetworkReconnect_121(ev) {
        const _this = ev && ev.target;
        forceNetworkReconnect();
    }],
    ["act_123", function invoke_closeModal_123(ev) {
        const _this = ev && ev.target;
        closeModal('network-status-modal');
    }],
    ["act_124", function invoke_closeAlertsPanel_124(ev) {
        const _this = ev && ev.target;
        closeAlertsPanel();
    }],
    ["act_127", function invoke_closePendingPanel_127(ev) {
        const _this = ev && ev.target;
        closePendingPanel();
    }],
    ["act_128", function invoke_loadPendingShipments_128(ev) {
        const _this = ev && ev.target;
        loadPendingShipments();
    }],
    ["act_129", function invoke_onCancel_129(ev) {
        const _this = ev && ev.target;
        onCancel();
    }],
    ["act_130", function invoke_onKeepBoth_130(ev) {
        const _this = ev && ev.target;
        // 23.17-05: conflict-modal.js owns these three globals; app.js is a
        // module, so reference them through window exactly as the old inline
        // handlers did (global scope). Local onCancel is app.js's own export.
        window.onKeepBoth();
    }],
    ["act_131", function invoke_onOverwrite_131(ev) {
        const _this = ev && ev.target;
        window.onOverwrite();
    }],
    ["act_132", function invoke_closeChangesModal_132(ev) {
        const _this = ev && ev.target;
        closeChangesModal();
    }],
    // D-31: one delegated eye action reveals a credential in place. The value
    // is never read or logged here — only the input's type and the button's
    // accessible name change. act_131 is owned by the conflict modal and is
    // deliberately not reused.
    ["act_133", function invoke_revealCredential_133(ev) {
        const _this = ev && ev.target;
        const btn = _this && _this.closest ? _this.closest('[data-reveal-target]') : null;
        if (!btn) return;
        const field = document.getElementById(btn.dataset.revealTarget);
        if (!field || (field.type !== 'password' && field.type !== 'text')) return;
        const wasHidden = field.type === 'password';
        field.type = wasHidden ? 'text' : 'password';
        const label = wasHidden ? 'Ocultar' : 'Ver';
        btn.setAttribute('aria-label', label);
        btn.setAttribute('title', label);
        btn.setAttribute('aria-pressed', wasHidden ? 'true' : 'false');
    }],
    ["act_134", function invoke_changeProjectLocation_134(ev) {
        const _this = ev && ev.target;
        changeProjectLocation();
    }],
    ["act_135", function invoke_this_135(ev) {
        const _this = ev && ev.target;
        _this.parentElement.remove();
    }],
    // 24.5-GAP: the topbar button IS the compact pill. It expands the detail
    // dropdown; the old bottom-left floating box is gone. No second poller.
    ["act_137", function invoke_transferPanelTopbar_137() {
        setTransferPanelExpanded(!getTransferPanelExpanded());
    }],
    // 24.5-01: single action for every transfer-panel row/control. `data-op`
    // selects toggle/retry/clear/dismiss; `data-id` (numeric) identifies the
    // rpId. toggle flips aria-expanded + detail visibility; retry reuses the
    // existing sync flows; clear removes a finished row and its state; dismiss
    // only hides a failure notice. No own POST, no own timer, no progress fetch.
    ["act_136", function invoke_transferPanel_136(ev) {
        const _this = ev && ev.target;
        const btn = _this && _this.closest ? _this.closest('[data-action="act_136"]') : null;
        if (!btn) return;

        const op = btn.dataset.op || 'toggle';
        const rawId = btn.dataset.id;
        let id = null;
        if (rawId != null && rawId !== '' && /^\d+$/.test(String(rawId))) {
            const parsedId = Number.parseInt(String(rawId), 10);
            if (Number.isInteger(parsedId)) id = parsedId;
        }

        if (op === 'toggle') {
            const expanded = btn.getAttribute('aria-expanded') === 'true';
            setTransferPanelExpanded(!expanded);
            return;
        }

        if (op === 'retry') {
            if (id === null) return;   // data-id must be numeric before use
            const phase = transferStore.state[id] && transferStore.state[id].phase;
            if (phase === 'pull') pullRemoteChanges(id);
            else if (phase === 'push') pushRemoteChanges(id);
            // Unknown direction cannot silently retry the wrong transfer.
            return;
        }

        if (op === 'clear') {
            if (id === null) return;   // data-id must be numeric before use
            transferClearCompleted(id);
            return;
        }

        if (op === 'dismiss') {
            if (id === null) return;   // data-id must be numeric before use
            transferDismissed.add(String(id));
            renderTransferPanelState(transferStore.state);
            return;
        }
    }],
]);

// 24.6-02 membership resolution: two additive delegated actions reusing
// `/api/projects/members`; no new route/screen. `include` = incluir membresía
// (el cambio sigue pendiente); `exclude` = no incluir + rechazar con motivo.
async function resolveMembershipFromButton(ev, decision) {
    const _this = ev && ev.target;
    const btn = _this && _this.closest ? _this.closest('[data-action="act_138"],[data-action="act_139"]') : null;
    if (!btn) return;
    const did = btn.dataset.did || '';
    const changeId = Number.parseInt(btn.dataset.changeId || '', 10);
    const projectId = Number.parseInt(btn.dataset.projectId || '', 10);
    if (!did || !Number.isInteger(changeId) || changeId <= 0 || !Number.isInteger(projectId) || projectId <= 0) return;

    let resp;
    try {
        resp = await api('/api/projects/members', {
            method: 'POST',
            body: JSON.stringify({ project_id: projectId, did, change_id: changeId, action: 'resolve_membership', decision }),
        });
    } catch (e) { showToast((e && e.message) || 'Error al resolver la membresía', 'error'); return; }
    if (!resp.ok) {
        const err = await resp.json().catch(() => ({}));
        showToast(err.error || 'No se pudo resolver la membresía', 'error');
        return;
    }
    showToast(decision === 'include'
        ? 'Miembro incluido; el cambio sigue pendiente'
        : 'Miembro no incluido; cambio rechazado', 'success');
    // Sidebar + changes reload only after a real 2xx ack (INV-12).
    const container = btn.closest ? btn.closest('[id^="pd-members-"]') : null;
    const tabId = container && container.id ? container.id.slice('pd-members-'.length) : activeTabId;
    try { await loadMembersSidebar(tabId); } catch (e) { /* render reload best effort */ }
    try { if (typeof window !== 'undefined' && typeof window.openChangesModal === 'function') window.openChangesModal(projectId); } catch (e) { /* matrix reload best effort */ }
}

DOM_ACTIONS.set("act_138", async function invokeMembershipInclude_138(ev) { await resolveMembershipFromButton(ev, 'include'); });
DOM_ACTIONS.set("act_139", async function invokeMembershipExclude_139(ev) { await resolveMembershipFromButton(ev, 'exclude'); });

document.addEventListener("click", dispatchDomEvent);
document.addEventListener("change", dispatchDomEvent);
// ===== end delegated data-action registry =====

// ============ Tab System ============

// 23.17-05 (ARIA tabs decision, in English per repo convention): switchTab only
// swaps the `active` class between [data-tab-content] panels of this same
// document — it never changes a route. The view bar is therefore a tablist
// (role=tablist/tab + aria-selected), NOT <nav aria-label> + aria-current=page.
// The discarded alternative was the navigation pattern, rejected because this
// is an in-place panel switch, no route change.
function switchTab(tabId) {
    const prevTabId = activeTabId;

    if (prevTabId && tabStates[prevTabId] && prevTabId !== 'dashboard' && prevTabId !== 'conexion') {
        tabStates[prevTabId].currentProject = currentProject;
        tabStates[prevTabId].filesCurrentPath = filesCurrentPath;
    }

    // Keep the `hidden` attribute in sync with `active` so the ARIA state and
    // the visual state cannot drift (activity panel starts hidden in the HTML).
    document.querySelectorAll('.tab-content').forEach(el => {
        el.classList.remove('active');
        el.hidden = true;
    });
    document.querySelectorAll('.tab-bar .tab').forEach(el => {
        el.classList.remove('active');
        el.setAttribute('aria-selected', 'false');
    });

    let content = document.querySelector(`[data-tab-content="${tabId}"]`);
    if (!content) {
        // F-22.10-28: los tabs remotos tienen su propia vista (sin arbol local
        // ni acciones de propietario); nunca la vista de proyecto local.
        content = tabId.startsWith('project-remote-')
            ? createRemoteProjectTabContent(tabId)
            : createProjectTabContent(tabId);
    }
    if (content) {
        content.classList.add('active');
        content.hidden = false;
    }

    const tabBtn = document.querySelector(`.tab-bar .tab[data-tab="${tabId}"]`);
    if (tabBtn) {
        tabBtn.classList.add('active');
        tabBtn.setAttribute('aria-selected', 'true');
    }

    // Stop ping polling when leaving a project tab
    if (prevTabId && prevTabId.startsWith('project-') && (!tabId.startsWith('project-'))) {
        stopPingStatusPolling();
    }

    activeTabId = tabId;

    if (tabStates[tabId]) {
        currentProject = tabStates[tabId].currentProject;
        filesCurrentPath = tabStates[tabId].filesCurrentPath;
    } else {
        currentProject = null;
        filesCurrentPath = '/';
    }

    loadTabData(tabId);
    saveTabs();
}

// 23.17-05: standard ARIA tablist keyboard pattern. Arrow keys move selection
// AND focus (with wrap); Home/End jump to the first/last tab. Tab is left alone
// on purpose so keyboard users can leave the bar and land on the tabpanel.
document.addEventListener('DOMContentLoaded', () => {
    const bar = document.getElementById('tab-bar');
    if (!bar) return;
    bar.addEventListener('keydown', (e) => {
        if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) return;
        const tabs = Array.from(bar.querySelectorAll('.tab[role="tab"]'));
        const current = e.target.closest('.tab[role="tab"]');
        if (!tabs.length || !current) return;
        const i = tabs.indexOf(current);
        let next = i;
        if (e.key === 'ArrowRight') next = (i + 1) % tabs.length;
        else if (e.key === 'ArrowLeft') next = (i - 1 + tabs.length) % tabs.length;
        else if (e.key === 'Home') next = 0;
        else if (e.key === 'End') next = tabs.length - 1;
        e.preventDefault();
        const target = tabs[next];
        target.focus();
        switchTab(target.dataset.tab);
    });
});

// 23-Servidor: set server mode toggle
async function setServerMode(enabled) {
    const msg = 'Este nodo guarda, sirve y parka; decide la autoridad. Requiere reinicio.';
    if (!confirm(msg)) return false;
    try {
        const resp = await api('/api/network?action=set_server_mode', { method: 'POST', body: JSON.stringify({ enabled }) });
        if (resp && resp.ok) {
            showToast('Cambio guardado: reinicia para aplicar', 'info');
            // Update UI immediately
            serverMode = enabled;
            serverModeKnown = true;
            document.body.dataset.serverMode = enabled ? 'on' : 'off';
            updateServerModeUI();
        } else {
            showToast('No se pudo activar el modo servidor. Comprueba la conexión y vuelve a intentarlo.', 'error');
        }
    } catch (e) {
        console.error('[setServerMode] Error:', e);
        showToast('No se pudo activar el modo servidor. Comprueba la conexión y vuelve a intentarlo.', 'error');
    }
    return enabled;
}

// 23.2-06: sync-toast silenced toggle (operator-only endpoint).
async function loadSyncToastSilenced() {
    try {
        const resp = await api('/api/settings/sync-toast-silenced');
        if (resp.ok) {
            const data = await resp.json();
            const silenced = parseSilencedResponse(data);
            setSyncToastSilenced(silenced);
            const toggle = document.getElementById('sync-toast-silenced-toggle');
            if (toggle) toggle.checked = silenced;
        }
    } catch (e) { console.error('[loadSyncToastSilenced]', e); }
}

async function setSyncToastSilencedToggle(enabled) {
    try {
        const resp = await api('/api/settings/sync-toast-silenced', {
            method: 'POST',
            body: JSON.stringify(buildSilencedBody(enabled)),
        });
        if (resp.ok) {
            const data = await resp.json();
            setSyncToastSilenced(mergeSilencedState(undefined, data));
        } else {
            showToast('No se pudo guardar la preferencia', 'error');
        }
    } catch (e) {
        console.error('[setSyncToastSilencedToggle]', e);
        showToast('No se pudo guardar la preferencia', 'error');
    }
}

// 24-02 (Q24-03): HKCU Run autostart, merged into the existing Red settings
// section. The registry is the source of truth; this only hydrates and mutates
// it through the authenticated facade, with no second settings surface.
async function loadAutostartSetting() {
    const toggle = document.getElementById('autostart-toggle');
    if (!toggle) return;
    const hint = document.getElementById('autostart-hint');
    try {
        const resp = await api('/api/settings/autostart');
        if (!resp.ok) {
            // Unsupported platform or no permission: never leave a dead control.
            toggle.checked = false;
            toggle.disabled = true;
            if (hint) hint.textContent = 'El arranque automático no está disponible en este equipo.';
            return;
        }
        const data = await resp.json();
        toggle.disabled = false;
        toggle.checked = data.enabled === true;
        if (hint) {
            hint.textContent = data.enabled
                ? 'EspejoSync se iniciará al entrar en el sistema, minimizado en la bandeja.'
                : 'Actívalo para que EspejoSync se inicie al entrar en el sistema, minimizado en la bandeja.';
        }
    } catch (e) {
        console.error('[loadAutostartSetting]', e);
        toggle.checked = false;
        toggle.disabled = true;
        if (hint) hint.textContent = 'No se pudo consultar el arranque automático.';
    }
}

async function setAutostartToggle(enabled) {
    const toggle = document.getElementById('autostart-toggle');
    try {
        const resp = await api('/api/settings/autostart', {
            method: 'POST',
            body: JSON.stringify({ enabled }),
        });
        if (!resp.ok) throw new Error('autostart POST rejected');
        // INV-12: tick the checkbox only after the server acknowledged.
        if (toggle) toggle.checked = enabled;
        showToast(enabled ? 'Arranque con el sistema activado' : 'Arranque con el sistema desactivado', 'info');
    } catch (e) {
        console.error('[setAutostartToggle]', e);
        // Revert the browser's optimistic tick and keep the reason visible.
        if (toggle) toggle.checked = !enabled;
        showToast('No se pudo cambiar el arranque automático', 'error');
    }
}

// Rendimiento del auto-sync: carga y guarda el intervalo (segundos) en settings.
async function loadAutoSyncIntervalSetting() {
    const slider = document.getElementById('autosync-interval-slider');
    const valueEl = document.getElementById('autosync-interval-value');
    if (!slider || !valueEl) return;
    try {
        const resp = await api('/api/settings/autosync-interval');
        if (!resp.ok) return;
        const data = await resp.json();
        const seconds = Number(data.autosync_interval_seconds) || 5;
        slider.value = seconds;
        valueEl.textContent = seconds + 's';
    } catch (e) {
        console.error('[loadAutoSyncIntervalSetting]', e);
    }
}

async function setAutoSyncInterval(seconds) {
    const slider = document.getElementById('autosync-interval-slider');
    const valueEl = document.getElementById('autosync-interval-value');
    try {
        const resp = await api('/api/settings/autosync-interval', {
            method: 'POST',
            body: JSON.stringify({ seconds }),
        });
        if (!resp.ok) throw new Error('autosync interval POST rejected');
        const data = await resp.json();
        const s = Number(data.autosync_interval_seconds) || seconds;
        if (slider) slider.value = s;
        if (valueEl) valueEl.textContent = s + 's';
        showToast('Intervalo de auto-sync: ' + s + 's', 'info');
    } catch (e) {
        console.error('[setAutoSyncInterval]', e);
        showToast('No se pudo guardar el intervalo de auto-sync', 'error');
    }
}

// 23.19-10 (owner): el ajuste «Ámbito del filtro persistente/proyecto» se retira.
// Era redundante: la regla por extensión ya es global y cualquier archivo
// concreto se puede sobreescribir desde el proyecto, así que no hay un ámbito
// que elegir. Queda una sola política, sin control en settings.

// 23.19-10 (Task 1): menú de reglas por extensión para toda la aplicación,
// integrado en la misma sección General del Nodo. Sin pestaña ni modal nuevo.
let appExtensionRulesController = null;

function mountAppExtensionRulesSetting() {
    const section = document.getElementById('settings-general');
    if (!section || document.getElementById('app-extension-rules-block')) return;
    section.insertAdjacentHTML('beforeend', extensionRulesControlHtml());
    const root = document.getElementById('app-extension-rules-block');
    appExtensionRulesController = createExtensionRulesController({
        root,
        api,
        onSaved: () => showToast('Reglas por extensión guardadas.', 'success'),
        onError: (phase) => showToast(
            phase === 'invalid'
                ? 'Extensión no válida. Usa un punto y hasta 15 caracteres.'
                : phase === 'load'
                    ? 'No se pudieron cargar las reglas por extensión.'
                    : 'No se pudieron guardar las reglas por extensión.',
            'error'),
    });
    const add = document.getElementById('app-rule-add');
    const extInput = document.getElementById('app-rule-ext');
    const ruleSelect = document.getElementById('app-rule-value');
    if (add) {
        add.addEventListener('click', async () => {
            const result = await appExtensionRulesController.add(extInput?.value, ruleSelect?.value);
            if (result) {
                if (extInput) extInput.value = '';
                renderAppRulesList(result);
            }
        });
    }
    root?.addEventListener('click', async (event) => {
        const button = event.target.closest('[data-app-rule-remove]');
        if (!button) return;
        const result = await appExtensionRulesController.remove(button.dataset.appRuleRemove);
        if (result) renderAppRulesList(result);
    });
    appExtensionRulesController.load();
}

function renderAppRulesList(rules) {
    const list = document.getElementById('app-rules-list');
    if (!list) return;
    const labels = { persistent: 'Persistente', project: 'Proyecto' };
    const entries = Object.keys(rules || {}).sort();
    list.innerHTML = entries.length
        ? entries.map(ext => `<li class="u-flex u-items-center u-gap-2" data-app-ext="${escapeHtml(ext)}"><code>${escapeHtml(ext)}</code><span class="text-secondary">${escapeHtml(labels[rules[ext]] || rules[ext])}</span><button type="button" class="btn btn-secondary btn-sm" data-app-rule-remove="${escapeHtml(ext)}" title="Quitar regla de ${escapeHtml(ext)}">Quitar</button></li>`).join('')
        : '<li class="text-secondary">Sin reglas globales</li>';
}

// 23.2: reset de instancia (reemplaza toggle reversible)
async function resetInstance() {
    const msg = 'Resetear instancia: escribe RESET para confirmar. Se borrarán las copias custodiadas; se conservan las conexiones. Se creará un backup en .espejosync/backup/pre-reset-<ts>.db.';
    const ok = await ConfirmationModal.show(msg, { title: 'Resetear instancia', confirmText: 'Resetear instancia', variant: 'danger', requireInput: 'RESET' });
    if (!ok) return false;
    try {
        const resp = await api('/api/server/reset', { method: 'POST', body: JSON.stringify({ confirm: 'RESET' }) });
        if (resp.ok) {
            showToast('Instancia reseteada. Reinicia la app para aplicar.', 'success');
            setTimeout(() => { try { location.reload(); } catch (e) {} }, 1500);
        } else {
            showToast('No se pudo resetear la instancia. Comprueba la conexión y vuelve a intentarlo.', 'error');
        }
    } catch (e) {
        console.error('[resetInstance] Error:', e);
        showToast('No se pudo resetear la instancia. Comprueba la conexión y vuelve a intentarlo.', 'error');
    }
    return false;
}

// 23-Servidor: update UI based on server mode
function updateServerModeUI() {
    const badge = document.getElementById('server-mode-badge');
    const dashboardServer = document.getElementById('dashboard-server-mode');
    const configPlaceholder = document.getElementById('server-config-placeholder');
    const dashboardNormal = document.querySelector('[data-tab-content="dashboard"] .dash-columns');
    const revertSection = document.getElementById('server-revert-section');
    const toggle = document.getElementById('server-mode-toggle');
    const mgmt = document.getElementById('dashboard-server-mgmt');

    if (serverMode) {
        if (badge) badge.classList.remove('hidden');
        if (dashboardServer) dashboardServer.classList.remove('hidden');
        if (configPlaceholder) configPlaceholder.classList.remove('hidden');
        if (dashboardNormal) dashboardNormal.classList.add('hidden');
        if (revertSection) revertSection.classList.remove('hidden');
        if (toggle) toggle.checked = true;
        // 23.1-02 (D-04): la visibilidad de #dashboard-server-mgmt la decide
        // loadServerDashboard (loading -> datos/empty -> error+reintento), asi
        // que aquí no se fuerza show antes de cargar; solo se dispara la carga
        // si el panel aún no está pintado.
        const mgmtLoaded = mgmt && !mgmt.classList.contains('hidden');
        if (!mgmtLoaded) loadServerDashboard();
    } else {
        if (badge) badge.classList.add('hidden');
        if (dashboardServer) dashboardServer.classList.add('hidden');
        if (configPlaceholder) configPlaceholder.classList.add('hidden');
        if (dashboardNormal) dashboardNormal.classList.remove('hidden');
        if (revertSection) revertSection.classList.add('hidden');
        if (toggle) toggle.checked = false;
        // 23.1-02: en modo cliente el bloque de gestión del servidor queda oculto.
        if (mgmt) mgmt.classList.add('hidden');
    }
    toggleClientSurfaces();
}

// 23-Servidor: hide client-only surfaces when in server mode
function toggleClientSurfaces() {
    const surfaces = document.querySelectorAll('[data-client-surface]');
    surfaces.forEach(el => {
        if (serverMode) {
            el.classList.add('hidden');
            el.setAttribute('aria-hidden', 'true');
        } else {
            el.classList.remove('hidden');
            el.removeAttribute('aria-hidden');
        }
    });
}

// 23.1-02 (D-04): estados visuales del panel de gestión del servidor.
// 'loading' | 'ready' | 'error' — qué bloque se pinta dentro de
// #dashboard-server-mgmt; la visibilidad del bloque la decide loadServerDashboard.
function renderServerDashboardState(state, errorMessage) {
    const loading = document.getElementById('servidor-loading');
    const errorBox = document.getElementById('servidor-error');
    const errorText = document.getElementById('servidor-error-text');
    const uptime = document.getElementById('servidor-uptime');
    const integrity = document.getElementById('servidor-integrity');
    const placeholder = document.getElementById('servidor-placeholder');
    const actions = document.getElementById('servidor-actions');
    const show = (el, visible) => { if (el) el.style.display = visible ? '' : 'none'; };

    show(loading, state === 'loading');
    show(errorBox, state === 'error');
    if (state === 'error' && errorText) {
        errorText.textContent = errorMessage || 'No se pudo cargar el estado del servidor.';
    }
    if (state !== 'ready') {
        // Sin datos pintados no se muestran filas con placeholder "-----".
        show(uptime, false);
        show(integrity, false);
        show(placeholder, false);
    } else {
        // En 'ready' integridad y placeholder los decide loadServerDashboard
        // según los datos recibidos; solo se muestran las filas fijas.
        show(uptime, true);
    }
    show(actions, state !== 'loading');
}

// 23.1-02: evita el fetch duplicado cuando updateServerModeUI (arranque/vista
// Conexión) y loadDashboard (tab Dashboard) se disparan casi a la vez.
let serverDashboardLoading = false;
// 23.17.1 (bug 4): una petición descartada mientras otra está en vuelo debe
// reprogramarse; si no, la conexión nueva se pinta a medias hasta Ctrl+F5.
let serverDashboardPending = false;

// B7: el panel de servidor pertenece solo a un nodo custodio. `dataset.serverMode`
// es la verdad publicada por syncServerMode; antes de resolver el rol tampoco se
// publica el panel. Ninguna ruta de invitación/reintento puede saltarse este gate.
function serverPanelForbidden() {
    return document.body.dataset.serverMode === 'off' || (serverModeKnown && !serverMode);
}

function serverPanelAllowed() {
    return serverMode === true && document.body.dataset.serverMode !== 'off';
}

// 23-Servidor: populate the server-mode dashboard (projects, contacts, integrity)
async function loadServerDashboard() {
    // B7: gate de modelo, no de estilo. En un nodo no-servidor el bloque se
    // fuerza oculto y no se encola ningún repintado posterior.
    if (serverPanelForbidden()) {
        const forbiddenMgmt = document.getElementById('dashboard-server-mgmt');
        if (forbiddenMgmt) forbiddenMgmt.classList.add('hidden');
        serverDashboardPending = false;
        return;
    }
    if (serverDashboardLoading) {
        serverDashboardPending = true;
        return;
    }
    serverDashboardLoading = true;
    const mgmt = document.getElementById('dashboard-server-mgmt');
    const projectsEl = document.getElementById('servidor-projects');
    const contactsEl = document.getElementById('servidor-contacts');
    const integrityEl = document.getElementById('servidor-integrity');
    const integrityText = document.getElementById('servidor-integrity-text');
    const placeholder = document.getElementById('servidor-placeholder');
    const statProjects = document.getElementById('stat-server-projects');
    const statContacts = document.getElementById('stat-server-contacts');

    try {
        // 23.1-02: el bloque se muestra ya en estado de carga; si el fetch
        // falla se pinta el error con botón Reintentar en lugar de filas vacías.
        // B7: solo si el rol resuelto es custodio; con el rol aún desconocido
        // se pintan datos pero el panel permanece oculto.
        if (mgmt && serverPanelAllowed()) mgmt.classList.remove('hidden');
        renderServerDashboardState('loading');

        const [rpRes, integrityRes] = await Promise.all([
            api('/api/remote-projects'),
            api('/api/db/integrity'),
        ]);
        const remoteProjects = (rpRes && rpRes.ok) ? (await rpRes.json().catch(() => []) || []) : [];
        // Filter out revoked_at rows so dejarDeAlojar'd projects do not linger as ghosts.
        const activeRemoteProjects = (remoteProjects || []).filter(rp => !rp.revoked_at);
        // 23.19-fix (owner): show the effective rules on the custodian so a
        // failed offline pull can be diagnosed without opening the DB. Same
        // endpoint the project window uses; no new surface (INV-18).
        const rulesEl = document.getElementById('server-rules-list');
        if (rulesEl) {
            const ruleLabels = { persistent: 'Persistente', project: 'Proyecto', include: 'Proyecto', exclude: 'Excluir' };
            const lines = [];
            for (const rp of activeRemoteProjects) {
                try {
                    const projectID = rp.project_id || rp.id;
                    const resp = await api('/api/projects/exclusions?project_id=' + projectID + '&view=rules');
                    if (!resp.ok) continue;
                    for (const rule of (await resp.json()) || []) {
                        const label = ruleLabels[rule.rule] || rule.rule;
                        const origin = rule.source === 'global' ? 'general' : 'proyecto';
                        lines.push(escapeHtml(rule.ext) + ' → ' + escapeHtml(label) + ' (' + origin + ')');
                    }
                } catch (e) { /* one unreadable project must not sink the panel */ }
            }
            rulesEl.innerHTML = lines.length
                ? lines.map(line => '<span class="text-muted text-xs">' + line + '</span>').join('')
                : '<span class="text-muted text-xs">Sin reglas por extensión</span>';
        }
        const integrity = (integrityRes && integrityRes.ok) ? (await integrityRes.json().catch(() => null)) : null;
        if (projectsEl) {
            if (activeRemoteProjects.length === 0) {
                projectsEl.innerHTML = '';
            } else {
                projectsEl.innerHTML = activeRemoteProjects.map(p => {                    const name = escapeHtml(p.name || p.project_name || '');
                    const memberCount = p.member_count || 0;
                    // D-23.5-02: presencia derivada del tráfico (no latidos).
                    const pLastSeen = p.last_seen_at ? Date.parse(p.last_seen_at) : NaN;
                    const pReachable = !Number.isNaN(pLastSeen) && (Date.now() - pLastSeen) <= PRESENCE_WINDOW_MS;
                    const lastSeenText = p.last_seen_at ? new Date(p.last_seen_at).toLocaleString('es-ES') : '—';
                    const detailsHtml = `
                        <details style="margin-top:6px;">
                            <summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Información del proyecto</summary>
                            <div style="margin-top:4px;font-size:var(--fs-xs);color:var(--text-secondary);display:grid;gap:2px;">
                                    ${p.project_id != null ? `<div><span class="label" style="color:var(--text);font-weight:600;">ID proyecto:</span> ${escapeHtml(String(p.project_id))}</div>` : ''}
                                <div><span class="label" style="color:var(--text);font-weight:600;">Miembros:</span> ${escapeHtml(String(memberCount))}</div>
                                <div><span class="label" style="color:var(--text);font-weight:600;">Última señal:</span> ${escapeHtml(lastSeenText)}</div>
                                ${p.server_url ? `<div><span class="label" style="color:var(--text);font-weight:600;">Servidor/URL:</span> <code title="${escapeHtml(String(p.server_url))}">${escapeHtml(shortContactURL(String(p.server_url)))}</code></div>` : ''}
                                ${p.tailcat_addr ? `<div><span class="label" style="color:var(--text);font-weight:600;">Tailcat:</span> <code title="${escapeHtml(String(p.tailcat_addr))}">${escapeHtml(shortContactURL(String(p.tailcat_addr)))}</code></div>` : ''}
                                <div><span class="label" style="color:var(--text);font-weight:600;">Estado:</span> ${pReachable ? 'Alcanzable' : 'Sin señal reciente'}</div>
                                ${p.has_files === false ? `<div class="text-warning text-xs">Sin copia de archivos en el custodio. El propietario debe estar disponible para entregarlos.</div>` : ''}
                            </div>
                        </details>`;
                    return `<div class="dash-card project-card" data-role="remote" data-project-id="${p.id}" data-remote-id="${p.id}">
                        <div class="dash-card-head">
                            <div class="dash-card-head-main">
                                <div class="dash-card-identity">
                                    <span class="dash-card-name" title="${name}">${name}</span>
                                    <span class="badge badge-secondary dash-role-badge">alojado</span>
                                    <span class="text-secondary" style="font-size:var(--fs-xs);white-space:nowrap;">${memberCount} miembros</span>
                                </div>
                                <div class="dash-card-status">
                                    <span class="conn-presence" id="conn-presence-remote-${p.id}"></span>
                                    <span id="conn-progress-remote-${p.id}">Sin actividad</span>
                                    <span class="progress-ring" id="conn-bar-remote-${p.id}" aria-hidden="true"></span>
                                </div>
                            </div>
                            <div class="dash-card-actions">
                                <button class="btn btn-primary btn-sm dash-icon-btn project-forzar-btn" data-remote-id="${p.id}" ${pReachable ? '' : 'disabled'} title="Forzar sincronización" aria-label="Forzar sincronización">↻</button>
                                <span class="dash-action-sep" aria-hidden="true"></span>
                                <button class="btn btn-danger btn-sm dash-icon-btn project-dejar-btn" data-remote-id="${p.id}" title="Dejar de alojar" aria-label="Dejar de alojar">🗑</button>
                            </div>
                        </div>
                        ${detailsHtml}
                    </div>`;
                }).join('');
                // Wire per-project action buttons (D-23.5-04/07).
                projectsEl.querySelectorAll('.project-dejar-btn').forEach(btn => {
                    btn.addEventListener('click', () => dejarDeAlojar(parseInt(btn.dataset.remoteId, 10)));
                });
                projectsEl.querySelectorAll('.project-forzar-btn').forEach(btn => {
                    btn.addEventListener('click', () => {
                        const rid = parseInt(btn.dataset.remoteId, 10);
                        if (!btn.disabled) forzarSync(rid);
                    });
                });
            }
        }
        if (statProjects) statProjects.textContent = activeRemoteProjects.length;
        // 23.4-04 (D-6.1): Fetch full contacts (including server contacts with server_url) for mutual delete
        let serverContacts = [];
        try {
            const contactsResp = await api('/api/contacts/');
            if (contactsResp.ok) {
                serverContacts = await contactsResp.json();
            }
        } catch (e) {
            console.warn('[loadServerDashboard] Failed to load contacts:', e);
        }

        // 23.5-01: render one collaborator row per peer with hosted projects.
        // Join is by tailcat_addr exact (never server_url — D-08 metadata).
        // 23.10: accepted users with no hosted project yet are listed too, with
        // a delete action: accepting a request makes that person a removable
        // user of this server even before any project arrives.
        const now = Date.now();
        // 23.19-10 (owner): cada conexión del servidor lleva un desplegable con
        // la propiedad exacta de cada proyecto alojado, no solo un contador.
        // 23.19-fix (bug 4): compute it BEFORE the model and pass it as the
        // fifth argument — a collaborator added offline has no hosted row yet,
        // so the only way it appears is through this shared-projects payload.
        const serverSharedByContact = new Map();
        await Promise.all((serverContacts || []).filter(c => c && isAcceptedContact(c)).map(async contact => {
            try {
                const response = await api('/api/contacts/' + contact.id + '/shared-projects');
                if (response.ok) serverSharedByContact.set(contact.id, await response.json());
            } catch (e) { /* one failing contact must not sink the column */ }
        }));
        // D-09: the model groups by unique identity (tailcat/DID) and
        // aggregates hostedCount — never by server_url.
        const modeledCollaborators = buildCollaboratorModel(serverContacts, activeRemoteProjects, now, PRESENCE_WINDOW_MS, serverSharedByContact);
        // D-11: a pending contact is neither a member nor an owner. The model
        // skips pending matches already; this gate keeps an unresolved peer
        // from turning into an "owner" card if it later maps to a pending row.
        const collaborators = modeledCollaborators.filter(col => {
            if (!col.contactId) return true;
            const contact = (serverContacts || []).find(c => c && c.id === col.contactId);
            return !contact || isAcceptedContact(contact);
        });
        if (contactsEl) {
            const hostedContactIds = new Set(collaborators.map(col => col.contactId).filter(id => id));
            // 23.17.1 (bug 1): esta lista incluye también solicitudes aún no
            // aceptadas; el nombre de la variable no debe afirmar lo contrario.
            const userContacts = serverContacts.filter(c => c && !hostedContactIds.has(c.id) && (c.kind || 'user') !== 'server');
            const collaboratorHtml = collaborators.map(col => {
                // Never fall back to the peer URL as a "name": the address has
                // its own labelled row. An unknown peer stays unnamed.
                const displayName = col.displayName || 'Colaborador sin nombre';
                const presenceLabel = col.presence.state === 'alcanzable'
                    ? '● Alcanzable'
                    : col.presence.state === 'sin-senal'
                        ? '○ Sin señal'
                        : '— Nunca';
                const lastSync = col.presence.lastSeen
                    ? col.presence.lastSeen.toLocaleString('es-ES')
                    : '—';
                const contactId = col.contactId || 0;
                const inviteSent = outgoingContactInvites.has(contactId);
                // Look up the collaborator's local user_id for the activity drawer.
                const collabContact = (typeof lastContactsCache !== 'undefined' && lastContactsCache || []).find(c => c.id === contactId);
                const collabUserId = collabContact ? collabContact.remote_user_id : 0;
                // Collaborator rows are hosted peers by construction,
                // so Invitar/Compartir is disabled for them (symptom 7).
                const isServerPeer = true;
                const deleteBtn = contactId
                    ? `<button class="btn btn-danger btn-sm dash-icon-btn contact-delete-btn" data-contact-id="${contactId}" title="Eliminar colaborador" aria-label="Eliminar colaborador">🗑</button>`
                    : '';
                const details = `
                    <details style="margin-top:6px;">
                        <summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Información del contacto</summary>
                        <div style="margin-top:4px;font-size:var(--fs-xs);color:var(--text-secondary);display:grid;gap:2px;">
                            <div><span class="label" style="color:var(--text);font-weight:600;">Nombre:</span> ${escapeHtml(displayName)}</div>
                            ${collabContact && collabContact.did ? `<div><span class="label" style="color:var(--text);font-weight:600;">Identidad:</span> <code title="${escapeHtml(collabContact.did)}">${escapeHtml(shortContactDID(collabContact.did))}</code></div>` : ''}
                            ${collabContact && collabContact.server_url ? `<div><span class="label" style="color:var(--text);font-weight:600;">Servidor:</span> <code title="${escapeHtml(collabContact.server_url)}">${escapeHtml(shortContactURL(collabContact.server_url))}</code></div>` : ''}
                            ${collabContact && collabContact.tailcat_addr ? `<div><span class="label" style="color:var(--text);font-weight:600;">Tailcat:</span> <code title="${escapeHtml(collabContact.tailcat_addr)}">${escapeHtml(shortContactURL(collabContact.tailcat_addr))}</code></div>` : ''}
                            <div><span class="label" style="color:var(--text);font-weight:600;">Proyectos alojados:</span> ${col.hostedCount}</div>
                            <div><span class="label" style="color:var(--text);font-weight:600;">Presencia:</span> ${escapeHtml(presenceLabel)}</div>
                            <div><span class="label" style="color:var(--text);font-weight:600;">Última sincronización:</span> ${escapeHtml(lastSync)}</div>
                            ${collabContact ? `<div><span class="label" style="color:var(--text);font-weight:600;">Estado:</span> ${collabContact.verified_at ? 'Verificado' : 'Sin verificar'}</div>` : ''}
                        </div>
                        ${renderSharedProjects(serverSharedByContact.get(contactId) || {}, collabContact || { kind: 'server' })}
                    </details>`;
                return `
                    <div class="contact-card collab-row" data-contact-id="${contactId}" data-peer-key="${escapeHtml(col.peerKey)}">
                        <div class="dash-card-head contact-header" style="margin-bottom:0;">
                            <div class="dash-card-head-main">
                                <div class="dash-card-identity">
                                    <span class="collab-name dash-card-name" style="font-weight:600;" title="${escapeHtml(displayName)}">${escapeHtml(displayName)}</span>
                                    <span class="badge badge-secondary dash-role-badge" title="Autoridad de los proyectos alojados">Propietario</span>
                                </div>
                                <div class="dash-card-status">
                                    <span class="collab-count">${col.hostedCount} proyectos</span>
                                    <span class="collab-presence" title="${escapeHtml(lastSync)}">${presenceLabel}</span>
                                </div>
                            </div>
                            <div class="dash-card-actions">
                                <button class="btn btn-outline btn-sm dash-icon-btn contact-logs-btn" data-contact-id="${contactId}" data-user-id="${collabUserId || 0}" title="Ver registros" aria-label="Ver registros">📋</button>
                                ${deleteBtn ? `<span class="dash-action-sep" aria-hidden="true"></span>${deleteBtn}` : ''}
                            </div>
                        </div>
                        ${details}
                    </div>
                `;
            }).join('');
            const usersHtml = userContacts.map(c => {
                const name = displayContactName(c);
                // 23.17.1 (bug 1): el estado sale de verified_at (ack del
                // backend), nunca de la existencia de la fila local.
                const state = contactStateLabel(c);
                const addr = c.server_url ? shortContactURL(c.server_url) : (c.tailcat_addr ? shortContactURL(c.tailcat_addr) : '');
                const details = `
                    <details style="margin-top:6px;">
                        <summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Información del contacto</summary>
                        <div style="margin-top:4px;font-size:var(--fs-xs);color:var(--text-secondary);display:grid;gap:2px;">
                            <div><span class="label" style="color:var(--text);font-weight:600;">Nombre:</span> ${escapeHtml(name)}</div>
                            <div><span class="label" style="color:var(--text);font-weight:600;">Tipo:</span> ${contactTypeLabel(c)}</div>
                            ${c.did ? `<div><span class="label" style="color:var(--text);font-weight:600;">Identidad:</span> <code title="${escapeHtml(c.did)}">${escapeHtml(shortContactDID(c.did))}</code></div>` : ''}
                            ${c.server_url ? `<div><span class="label" style="color:var(--text);font-weight:600;">Servidor:</span> <code title="${escapeHtml(c.server_url)}">${escapeHtml(shortContactURL(c.server_url))}</code></div>` : ''}
                            ${c.tailcat_addr ? `<div><span class="label" style="color:var(--text);font-weight:600;">Tailcat:</span> <code title="${escapeHtml(c.tailcat_addr)}">${escapeHtml(shortContactURL(c.tailcat_addr))}</code></div>` : ''}
                            ${c.last_seen ? `<div><span class="label" style="color:var(--text);font-weight:600;">Última actividad:</span> ${escapeHtml(new Date(c.last_seen).toLocaleString('es-ES'))}</div>` : ''}
                            <div><span class="label" style="color:var(--text);font-weight:600;">Estado:</span> ${contactDetailStateLabel(c)}</div>
                        </div>
                    </details>`;
                return `
                    <div class="contact-card collab-row" data-contact-id="${c.id}">
                        <div class="dash-card-head contact-header" style="margin-bottom:0;">
                            <div class="dash-card-head-main">
                                <div class="dash-card-identity">
                                    <span class="collab-name dash-card-name" style="font-weight:600;" title="${escapeHtml(name)}">${escapeHtml(name)}</span>
                                    <span class="badge badge-secondary dash-role-badge">Usuario</span>
                                </div>
                                <div class="dash-card-status">
                                    <span class="collab-presence">${state}</span>
                                    ${addr ? `<span class="collab-last-sync" title="${escapeHtml(addr)}">${escapeHtml(addr)}</span>` : ''}
                                </div>
                            </div>
                            <div class="dash-card-actions">
                                <span class="dash-action-sep" aria-hidden="true"></span>
                                <button class="btn btn-danger btn-sm dash-icon-btn contact-delete-btn" data-contact-id="${c.id}" title="Eliminar este usuario del servidor" aria-label="Eliminar usuario">🗑</button>
                            </div>
                        </div>
                        ${details}
                    </div>
                `;
            }).join('');
            // 23.17-P5: the server dashboard repaints every 10s. Keep an
            // in-progress inline rename (focus + typed value) and open details
            // panels alive across that repaint instead of wiping the DOM.
            if (!hasActiveInlineEdit(contactsEl)) {
                const contactDetails = captureDashboardDetails(contactsEl);
                contactsEl.innerHTML = collaboratorHtml + usersHtml;
                restoreDashboardDetails(contactsEl, contactDetails);
                // Wire Invitar buttons for collaborator rows (D-23.5-08).
                contactsEl.querySelectorAll('.contact-invite-btn').forEach(btn => {
                    btn.addEventListener('click', () => {
                        const cid = btn.dataset.contactId;
                        if (cid) inviteContact(parseInt(cid, 10));
                    });
                });
                // Wire Logs buttons for collaborator rows (D-23.5-06).
                contactsEl.querySelectorAll('.contact-logs-btn').forEach(btn => {
                    btn.addEventListener('click', () => {
                        const uid = parseInt(btn.dataset.userId, 10);
                        if (uid) showCollaboratorLogs(uid);
                    });
                });
                // 23.10: remove an accepted user (and stop hosting their projects).
                contactsEl.querySelectorAll('.contact-delete-btn').forEach(btn => {
                    btn.addEventListener('click', () => {
                        const cid = parseInt(btn.dataset.contactId, 10);
                        if (cid) deleteContactMutual(cid);
                    });
                });
            }
        }
        if (statContacts) statContacts.textContent = serverContacts.length;

        if (integrity && integrityEl && integrityText) {
            const findings = (integrity.findings || integrity.Findings || []);
            if (findings.length === 0) {
                integrityText.textContent = 'Sin hallazgos';
            } else {
                integrityText.innerHTML = findings.map(f => {
                    const desc = (f && (f.description || f.detail || f.msg)) ? (f.description || f.detail || f.msg) : (f && f.table ? `${f.table}#${f.id} ${f.kind || ''}`.trim() : String(f));
                    return `<div>${escapeHtml(desc)}</div>`;
                }).join('');
            }
            integrityEl.classList.remove('u-js-hidden'); integrityEl.style.display = '';
        }

        if (placeholder) {
            placeholder.style.display = (activeRemoteProjects.length === 0 && serverContacts.length === 0) ? '' : 'none';
        }        renderServerDashboardState('ready');
        // 23.8-05: panel "Peticiones pendientes" + polling de 30s (badge/panel).
        loadPendingInboxPanel();
        startInboxPolling();
        // D-05: render connection blocks for remote projects (progress pastilla slots)
        renderConnectionBlocks(activeRemoteProjects);        // D-04: render pending shares as mixed contact rows in Conexiones
        renderPendingSharesInConexiones(pendingSharesStore.state);
        renderPendingProjectShares(pendingSharesStore.state);
        loadServerDataFolder();
    } catch (e) {
        console.error('[loadServerDashboard] Error:', e);
        renderServerDashboardState('error', `No se pudo cargar el estado del servidor${e && e.message ? ` (${e.message})` : ''}.`);
    } finally {
        serverDashboardLoading = false;
        // B7: si el rol cambió a no-servidor mientras volaban los fetch, el
        // repintado queda prohibido y el bloque se oculta otra vez.
        const lateMgmt = document.getElementById('dashboard-server-mgmt');
        if (serverPanelForbidden() && lateMgmt) lateMgmt.classList.add('hidden');
        if (serverDashboardPending) {
            serverDashboardPending = false;
            // Repintar con los datos ya disponibles: la conexión nueva no
            // queda a medias esperando a que el usuario recargue la página.
            // El gate de arriba decide si este reintento es legal (B7).
            if (!serverPanelForbidden()) loadServerDashboard().catch(() => {});
        }
    }
}

// 23.17-03: keep a field's ARIA state in sync with the real error shown in its
// description container. Messages are written with textContent only; never
// interpolate HTML into the error box. aria-invalid is set to false when the
// error clears, so a field is never marked invalid before validation.
function setFieldErrorState(inputId, errorId, message) {
    const input = document.getElementById(inputId);
    const errorBox = document.getElementById(errorId);
    const hasError = Boolean(message);
    if (errorBox) {
        errorBox.textContent = hasError ? message : '';
        errorBox.style.display = hasError ? '' : 'none';
    }
    if (!input) return;
    if (hasError) {
        input.setAttribute('aria-invalid', 'true');
        input.setAttribute('aria-describedby', errorId);
    } else {
        input.setAttribute('aria-invalid', 'false');
        input.removeAttribute('aria-describedby');
    }
}

// D-13/D-28: the hub is the only source of the capacity reason. It may arrive
// in the data-folder payload or the decision matrix; the operator-only capacity
// endpoint is never called from the client.
function hubCapacityReason(info) {
    if (!info || typeof info !== 'object') return '';
    if (info.capacity && typeof info.capacity.message === 'string' && info.capacity.message.trim()) {
        return info.capacity.message.trim();
    }
    if (typeof info.message === 'string' && info.message.trim()) return info.message.trim();
    return '';
}

async function hubAdmissionCapabilities(projectId) {
    try {
        const resp = await api(`/api/sync/decision-matrix?project_id=${projectId}&role=owner`);
        if (resp && resp.ok) {
            const data = await resp.json();
            const capabilities = (data && data.capabilities) ? { ...data.capabilities } : {};
            // project_id/role are backend fields: a 200 for role=owner is the
            // server's own ownership verdict, used below instead of a local
            // ownership comparison. No second capability object is derived.
            if (data && data.project_id != null) capabilities.project_id = data.project_id;
            if (data && data.role) capabilities.role = data.role;
            if (data && data.capacity && data.capacity.message) capabilities.message = data.capacity.message;
            return capabilities;
        }
    } catch (e) { /* the backend still enforces the 403 admission guard */ }
    return {};
}

// 23.17.1-05 (D-22/INV-11): action visibility now comes only from the backend.
// The decision matrix requested with role=owner answers 403 unless the caller
// really owns the project, so a response carrying project_id + role=owner is
// the server's own verdict. No client-side ownership or role comparison is
// used any more to show or hide an action button.
function isOwnedByMe(project) {
    if (!project || !currentUser) return false;
    const owner = project.owner_id;
    const mine = currentUser.id;
    return owner != null && mine != null && owner === mine;
}

// Explicit action -> capability map published by /api/sync/decision-matrix.
// Only these actions carry an extra capability gate; the rest rely on the
// owner-verified matrix response above. No invented capability names.
const MATRIX_ACTION_CAPABILITIES = {
    exclude: 'can_exclude',
    host: 'can_host',
    rules: 'can_manage_rules',
};

async function projectActionCapabilities(projectId) {
    // Prefer the exact object changes.js loaded, so both modules consume one
    // backend response instead of a second copy derived in the client.
    const shared = (typeof window !== 'undefined' && typeof window.getDecisionMatrixCapabilities === 'function')
        ? window.getDecisionMatrixCapabilities() : null;
    if (shared && Number(shared.project_id) === Number(projectId) && shared.role === 'owner') return shared;
    return hubAdmissionCapabilities(projectId);
}

function hasMatrixAuthority(caps, projectId) {
    return !!caps && Number(caps.project_id) === Number(projectId) && caps.role === 'owner';
}

function matrixActionAllowed(caps, action) {
    if (!caps) return false;
    const needed = MATRIX_ACTION_CAPABILITIES[action];
    return !needed || caps[needed] === true;
}

// 23.2: data folder pill (server mode)
async function loadServerDataFolder() {
    try {
        const resp = await api('/api/server/data-folder');
        if (!resp || !resp.ok) return;
        const d = await resp.json();
        const input = document.getElementById('data-folder-path');
        if (input && d.path) { input.value = d.path; input.title = d.path; }
        const usage = document.getElementById('data-folder-usage');
        if (usage) {
            const total = d.total_bytes || 0;
            const used = total > 0 ? Math.max(0, total - (d.free_bytes || 0)) : 0;
            usage.textContent = `Uso: ${formatBytes(used)} de ${formatBytes(total)}`;
        }
        // D-13: reuse the existing «Carpeta de datos» block for the hub reason;
        // no new modal and no invented uptime. renderCapacityWarning escapes it.
        const capacityEl = document.getElementById('data-folder-capacity');
        if (capacityEl) {
            const capacityInfo = {
                capacity_warning: d.capacity_warning === true || d.can_host === false,
                can_host: d.can_host,
                message: hubCapacityReason(d),
            };
            const warningHtml = renderCapacityWarning(capacityInfo, escapeHtml);
            capacityEl.innerHTML = warningHtml;
            capacityEl.classList.toggle('u-js-hidden', !warningHtml);
        }
        const msgs = [];
        if (d.writable === false) msgs.push('La ruta no es escribible');
        const threshold = 1 * 1024 * 1024 * 1024;
        if (d.free_bytes > 0 && d.free_bytes < threshold) msgs.push('Espacio libre bajo (menos de 1 GB)');
        if (d.is_unc) msgs.push('Parece una ruta de red (UNC). Continúa bajo tu responsabilidad.');
        // Only a real backend warning marks the field invalid; the ARIA state is
        // cleared again when the folder reports no problems.
        setFieldErrorState('data-folder-path', 'data-folder-error', msgs.length ? msgs.join(' · ') : '');
    } catch (e) { console.error('[loadServerDataFolder]', e); }
}

async function pickDataFolder() {
    // Try native OS picker first.
    try {
        const resp = await api('/api/server/pick-folder');
        if (resp && resp.ok) {
            const d = await resp.json();
            if (d && d.path) {
                const input = document.getElementById('data-folder-path');
                if (input) { input.value = d.path; input.title = d.path; }
                loadServerDataFolder();
                return;
            }
        }
        if (resp && resp.status === 204) {
            return; // cancelled
        }
    } catch (e) {
        console.warn('[pickDataFolder] native picker unavailable, fallback', e);
    }
    // Fallback to web picker
    try {
        const selected = await FileBrowserModal.show('/');
        if (selected) {
            const input = document.getElementById('data-folder-path');
            if (input) { input.value = selected; input.title = selected; }
            loadServerDataFolder();
        }
    } catch (e) { console.error('[pickDataFolder] fallback failed', e); }
}

async function saveDataFolder() {
    const input = document.getElementById('data-folder-path');
    const newPath = input ? input.value.trim() : '';
    if (!newPath) { showToast('Indica una carpeta de datos', 'warning'); return; }
    let confirmOverwrite = false;
    // Attempt move; handle 409 conflict by confirming overwrite.
    const doMove = async (overwrite) => {
        const btn = null;
        const resp = await api('/api/server/data-folder/move', {
            method: 'POST',
            body: JSON.stringify({ new_path: newPath, confirm_overwrite: overwrite }),
        });
        return resp;
    };
    try {
        let resp = await doMove(false);
        if (resp && resp.status === 409) {
            const ok = await ConfirmationModal.show('Se moverán los datos a la nueva carpeta. La carpeta destino debe estar vacía o confirmar sobrescritura.', {
                title: 'Mover datos',
                confirmText: 'Mover datos',
                variant: 'danger',
            });
            if (!ok) return;
            confirmOverwrite = true;
            resp = await doMove(true);
        }
        if (resp && resp.ok) {
            const d = await resp.json().catch(() => ({}));
            showToast('Reinicia la app para aplicar', 'success');
            setTimeout(() => { try { location.reload(); } catch (e) {} }, 1500);
        } else {
            let msg = 'No se pudo guardar la carpeta de datos. Comprueba la ruta y vuelve a intentarlo.';
            try { const d = await resp.json(); if (d && d.error) msg = d.error; } catch (e) {}
            setFieldErrorState('data-folder-path', 'data-folder-error', msg);
            showToast(msg, 'error');
        }
    } catch (e) {
        console.error('[saveDataFolder]', e);
        showToast('No se pudo guardar la carpeta de datos. Comprueba la ruta y vuelve a intentarlo.', 'error');
    }
}

// 23.1-02 (D-04): server_mode manda en el arranque y en la vista Conexión —
// única fuente que sincroniza serverMode con el backend y repinta la UI.
async function syncServerMode() {
    try {
        const statusResp = await api('/api/network/status');
        if (statusResp.ok) {
            const status = await statusResp.json();
            serverMode = status.server_mode === true;
            serverModeKnown = true;
            // Release the pre-role CSS gate as soon as the role is known, so
            // the dashboard never paints the owner variant on a server node.
            document.body.dataset.serverMode = serverMode ? 'on' : 'off';
            setSyncToastServerMode(serverMode);
            updateServerModeUI();
            loadAutostartSetting();
            loadAutoSyncIntervalSetting();
            if (serverMode) loadSyncToastSilenced();
        }
    } catch (e) { console.error('[syncServerMode] server mode check failed:', e); }
}

// 23.8-05: panel "Peticiones pendientes" del inbox global (modo servidor).
// GET /api/sync/inbox?all=1 devuelve las entradas encoladas (pending_inbox)
// de todos los proyectos, así el operador ve el drenaje sin leer logs.
let inboxPanelLoading = false;

function inboxEntryValue(entry, names) {
    if (!entry) return undefined;
    for (let i = 0; i < names.length; i++) {
        const value = entry[names[i]];
        if (value !== undefined && value !== null) return value;
    }
    return undefined;
}

function formatInboxTimestamp(value) {
    if (!value) return '---';
    const d = new Date(value);
    if (Number.isNaN(d.getTime())) return String(value);
    return d.toLocaleString('es-ES');
}

function renderPendingInboxEntries(entries, targetId = 'pending-inbox-list') {
    const listEl = document.getElementById(targetId);
    if (!listEl) return;
    if (!Array.isArray(entries) || entries.length === 0) {
        listEl.innerHTML = '<div class="text-muted text-xs" style="padding:var(--space-2) 0;">Sin peticiones pendientes</div>';
        return;
    }
    const rows = entries.map(entry => {
        // El backend serializa InboxEntry sin tags JSON: ID/ProjectID/Kind/...
        // (se aceptan también variantes snake_case por si el contrato cambia).
        const id = inboxEntryValue(entry, ['ID', 'id']);
        const projectId = inboxEntryValue(entry, ['ProjectID', 'project_id']);
        const kind = inboxEntryValue(entry, ['Kind', 'kind']);
        const status = inboxEntryValue(entry, ['Status', 'status']);
        const attempts = inboxEntryValue(entry, ['Attempts', 'attempts']);
        const createdAt = formatInboxTimestamp(inboxEntryValue(entry, ['CreatedAt', 'created_at']));
        return `<tr>
            <td>${escapeHtml(String(id !== undefined ? id : '---'))}</td>
            <td>${escapeHtml(String(projectId !== undefined ? projectId : '---'))}</td>
            <td>${escapeHtml(String(kind !== undefined ? kind : '---'))}</td>
            <td>${escapeHtml(String(status !== undefined ? status : 'queued'))}</td>
            <td>${escapeHtml(String(attempts !== undefined ? attempts : 0))}</td>
            <td>${escapeHtml(createdAt)}</td>
        </tr>`;
    }).join('');
    listEl.innerHTML = `<div class="table-wrap"><table class="table">
        <thead><tr><th>ID</th><th>Proyecto</th><th>Tipo</th><th>Estado</th><th>Intentos</th><th>Creado</th></tr></thead>
        <tbody>${rows}</tbody>
    </table></div>`;
}

async function loadPendingInboxPanel() {
    if (inboxPanelLoading) return;
    inboxPanelLoading = true;
    const listEl = document.getElementById('pending-inbox-list');
    try {
        const resp = await api('/api/sync/inbox?all=1');
        if (!resp || !resp.ok) throw new Error('HTTP ' + (resp ? resp.status : 'sin respuesta'));
        const entries = await resp.json().catch(() => null);
        renderPendingInboxEntries(entries);
    } catch (e) {
        console.warn('[loadPendingInboxPanel]', e);
        if (listEl) {
            listEl.innerHTML = '<div class="text-muted text-xs" style="padding:var(--space-2) 0;">No se pudieron cargar las peticiones pendientes.</div>';
        }
    } finally {
        inboxPanelLoading = false;
        // El badge va con el panel: mismo fetch del inbox, misma frescura.
        refreshInboxBadge();
    }
}

// 23.8-05: polling de 30s (panel + badge). El guard evita intervals
// duplicados al reentrar al dashboard; se inicia una sola vez por sesión.
let inboxPollingStarted = false;

function startInboxPolling() {
    if (inboxPollingStarted) return;
    inboxPollingStarted = true;
    try {
        setInterval(() => {
            loadPendingInboxPanel().catch(() => {});
            refreshInboxBadge().catch(() => {});
        }, 30000);
    } catch (e) {
        inboxPollingStarted = false;
        console.warn('[startInboxPolling]', e);
    }
}

async function refreshInboxBadge() {
    try {
        const resp = await api('/api/sync/inbox?count=1');
        if (resp && resp.ok) {
            const data = await resp.json();
            const badge = document.getElementById('inbox-pending-badge');
            if (badge) {
                const n = (data && typeof data.count === 'number') ? data.count : 0;
                badge.textContent = n > 0 ? ('Inbox ' + n) : '';
                badge.classList.toggle('hidden', n === 0);
            }
        }
    } catch (e) { /* best effort */ }
}

// Parking: una sola cola, un solo lenguaje de estados. Primer corte de lectura:
// normaliza pending_changes, pending_inbox y bridge_queues en /api/parking.
let parkingPollingStarted = false;

// 23.17.1-07 (D-23): los mapas competidores de estado se retiran. La única
// fuente es `getParkingStateLabel`/`CHANGE_STATE_LABELS` de parking-view.js.

function formatParkingTime(value) {
    if (!value) return '';
    const d = new Date(value);
    if (Number.isNaN(d.getTime())) return value;
    return d.toLocaleString('es-ES', { dateStyle: 'short', timeStyle: 'short' });
}

// 23.18: las clases diferidas firmadas por la autoridad pasan por el mismo
// renderizador de la cola `parking`. Solo se normaliza la etiqueta: no hay
// segundo renderizador, diálogo, botón de decisión ni estado nuevo (INV-18).
// La fila de revocación es el aviso adicional de un borrado ya ejecutado por el
// custodio; las filas caducadas usan la etiqueta de estado canónica existente.
// Cualquier otra clase conserva el literal devuelto por el backend.
const DEFERRED_PARKING_KIND_LABELS = {
    project_invite: 'Invitación de proyecto',
    contact_request: 'Solicitud de contacto',
    hosted_copy_revoked: 'Copia alojada revocada',
    member_added: 'Se ha unido un miembro',
};

function normalizeParkingKind(kind) {
    if (!kind) return 'cambio';
    const label = DEFERRED_PARKING_KIND_LABELS[String(kind)];
    return label || String(kind);
}

function renderParkingEntry(e, options = {}) {
    const project = e.project_name || ('Proyecto ' + e.project_id);
    const sourceLabel = getParkingSourceLabel(e);
    const sourceBadge = getParkingSourceBadge(e);
    const kind = normalizeParkingKind(e.kind);
    const path = e.path ? ' · ' + escapeHtml(e.path) : '';
    const origin = e.origin ? ' · ' + escapeHtml(e.origin) : '';
    const attempts = e.attempts ? ' · ' + e.attempts + ' intento(s)' : '';
    // E19: el destino ya viene en /api/parking (dest_did / recipient). Solo se
    // acorta para mostrarlo; no se inventa ningún destinatario ni ruta nueva.
    const dest = e.dest_did || e.recipient || '';
    const destText = dest ? ' · Para: ' + escapeHtml(shortContactDID(String(dest))) : '';
    // 23.14-05/11: las filas cancelables (fuente de envío + parked/delivered)
    // muestran el botón Cancelar; el resto sigue siendo de solo lectura.
    // The custodian panel passes allowCancel:false: it is a read-only view,
    // so no action control is ever rendered for the custodian (INV-01/02).
    const cancel = options.allowCancel !== false
        && isCancellableParkingEntry(e.source, e.state)
        ? renderCancelButton(e)
        : '';
    // Panel de parking: filas en tránsito (parked/delivered). Las filas no
    // cancelables no traen botones de decisión (review/reject/accept).
    return `<div class="parking-row">
        <div class="parking-row-main">
            <div class="parking-row-title">${escapeHtml(project)} · ${escapeHtml(kind)}${path}</div>
            <div class="parking-row-meta">${escapeHtml(sourceLabel)}${origin}${destText}${attempts} · ${escapeHtml(formatParkingTime(e.created_at))}</div>
        </div>
        <div class="parking-side">
            <span class="badge ${sourceBadge}">${escapeHtml(getParkingStateLabel(e))}</span>
            ${cancel}
        </div>
    </div>`;
}

// E19: resumen simbólico dentro de la ventana Pendientes ya existente. Cuenta
// las filas ya fusionadas de los dos buzones existentes; ni endpoint ni modal
// nuevos, y ningún estado inventado.
function setPendingShipmentsSummary(entries) {
    const panel = document.getElementById('pending-panel-modal');
    if (!panel) return;
    const toolbarText = panel.querySelector('.alerts-panel-toolbar p');
    if (!toolbarText) return;
    let summary = document.getElementById('pending-shipments-summary');
    if (!summary) {
        summary = document.createElement('span');
        summary.id = 'pending-shipments-summary';
        summary.className = 'text-secondary text-xs';
        toolbarText.appendChild(summary);
    }
    const rows = Array.isArray(entries) ? entries : [];
    // Inbox rows serialize the project id as ProjectID; parking uses project_id.
    // Both must collapse to the same project so the count stays honest.
    const projects = new Set(rows.map(e => {
        if (!e) return null;
        const projectId = e.project_id !== undefined ? e.project_id : e.ProjectID;
        return e.project_name || e.ProjectName || (projectId !== undefined ? ('Proyecto ' + projectId) : null);
    }).filter(Boolean));
    summary.textContent = rows.length
        ? ` · ${rows.length} cambio(s) pendiente(s) en ${projects.size} proyecto(s)`
        : '';
}

// E19 (owner decision): in server/custodian mode the Pendientes window reads
// every existing parking source, not only the narrow queued-inbox one. Both
// endpoints below already exist and are read-only: no new endpoint, dialog or
// decision button is introduced (INV-18).
async function fetchPendingShipmentSource(url) {
    const resp = await api(url);
    if (!resp || !resp.ok) throw new Error('HTTP ' + (resp ? resp.status : 'sin respuesta'));
    const data = await resp.json().catch(() => ({}));
    return Array.isArray(data) ? data : (Array.isArray(data && data.entries) ? data.entries : []);
}

// The inbox endpoint serializes db.InboxEntry with Go field names
// (ID/ProjectID/Status/...). Fold it into the canonical /api/parking row shape
// so the single renderer and the single summary builder work on one vocabulary.
// "inbox:<id>" and "pending_inbox" are the names the parking projection
// already uses; no new source or state label is invented.
function normalizeInboxShipment(entry) {
    if (!entry || typeof entry !== 'object') return null;
    const id = inboxEntryValue(entry, ['ID', 'id', 'raw_id']);
    const projectId = inboxEntryValue(entry, ['ProjectID', 'project_id']);
    return {
        id: id !== undefined && id !== null ? 'inbox:' + id : undefined,
        raw_id: id,
        source: 'pending_inbox',
        direction: 'to_authority',
        state: inboxEntryValue(entry, ['Status', 'status', 'state']),
        project_id: projectId,
        kind: inboxEntryValue(entry, ['Kind', 'kind']),
        attempts: inboxEntryValue(entry, ['Attempts', 'attempts']),
        created_at: inboxEntryValue(entry, ['CreatedAt', 'created_at']),
        dest_did: inboxEntryValue(entry, ['DestDID', 'dest_did']),
        origin: inboxEntryValue(entry, ['Actor', 'MemberDID', 'OriginDID', 'origin']),
    };
}

// Stable identity of one parking row: source + id. raw_id is only a fallback
// for rows lacking a namespaced display id.
function pendingShipmentKey(entry) {
    if (!entry || typeof entry !== 'object') return null;
    const source = entry.source !== undefined && entry.source !== null ? String(entry.source) : '';
    const id = entry.id !== undefined && entry.id !== null ? String(entry.id)
        : (entry.raw_id !== undefined && entry.raw_id !== null ? String(entry.raw_id) : '');
    return source || id ? source + '\u0000' + id : null;
}

function dedupePendingShipments(entries) {
    const seen = new Set();
    const merged = [];
    for (const entry of entries) {
        const key = pendingShipmentKey(entry);
        if (key !== null && seen.has(key)) continue;
        if (key !== null) seen.add(key);
        merged.push(entry);
    }
    return merged;
}

async function loadPendingShipments() {
    const list = document.getElementById('pending-shipments-list');
    if (!list) return;
    const serverMode = document.body.dataset.serverMode === 'on';
    try {
        let entries;
        if (serverMode) {
            // Each source settles independently: one failure must never blank
            // the other. A non-2xx only warns on the console, never shows a
            // success toast (INV-12).
            const [inbox, parking] = await Promise.allSettled([
                fetchPendingShipmentSource('/api/sync/inbox?all=1'),
                fetchPendingShipmentSource('/api/parking?view=pending'),
            ]);
            if (inbox.status === 'rejected') console.warn('[loadPendingShipments] inbox', inbox.reason);
            if (parking.status === 'rejected') console.warn('[loadPendingShipments] parking', parking.reason);
            if (inbox.status === 'rejected' && parking.status === 'rejected') {
                throw new Error('both pending sources failed');
            }
            const merged = [];
            if (inbox.status === 'fulfilled') {
                for (const row of inbox.value) {
                    const normalized = normalizeInboxShipment(row);
                    if (normalized) merged.push(normalized);
                }
            }
            if (parking.status === 'fulfilled') merged.push(...parking.value);
            entries = dedupePendingShipments(merged);
        } else {
            // Client mode keeps the existing single parking read unchanged.
            entries = await fetchPendingShipmentSource('/api/parking?view=pending');
        }
        const badge = document.getElementById('parking-badge');
        if (badge) {
            badge.textContent = String(entries.length);
            badge.classList.toggle('hidden', entries.length === 0);
        }
        setPendingShipmentsSummary(entries);
        if (!entries.length) {
            list.innerHTML = '<div class="empty-state"><span>No hay envíos pendientes.</span></div>';
            return;
        }
        // One renderer for both modes; the custodian view stays read-only.
        list.innerHTML = serverMode
            ? entries.map(e => renderParkingEntry(e, { allowCancel: false })).join('')
            : entries.map(e => renderParkingEntry(e)).join('');
        if (!serverMode) {
            // 23.14-05: cablear botones Cancelar de las filas recién renderizadas.
            list.querySelectorAll('.parking-cancel-btn').forEach(btn => {
                btn.addEventListener('click', () => {
                    cancelParkingEntry(btn.dataset.id, btn.dataset.source);
                });
            });
        }
    } catch (e) {
        console.warn('[loadPendingShipments]', e);
        setPendingShipmentsSummary([]);
        list.innerHTML = '<div class="empty-state"><span>No se pudieron cargar los envíos pendientes.</span><button class="btn btn-secondary btn-sm" data-action="act_128">Reintentar</button></div>';
    }
}

// Alias histórico: las decisiones de parking, push y pull recargan la cola con
// este nombre. Ahora la cola vive en la ventana Pendientes.
async function loadParkingInTransitPanel() {
    return loadPendingShipments();
}

// EXTRA2: nada de esperar al poll de 30s/10s. Tras un envío confirmado se
// refrescan de una vez el badge/panel de Pendientes y la tarjeta del proyecto
// (chip `has-changes`), que es el toggle que el usuario veía quedarse.
async function refreshPendingState() {
    try { await loadPendingShipments(); } catch (e) { /* best effort */ }
    // Always repaint the dashboard card: a send can confirm while a different
    // tab is active, and the stale chip must not wait for the next poll.
    try { await loadDashboard(); } catch (e) { /* best effort */ }
}

// 23.14-05: cancela un envío de parking y refresca el panel.
// POST /api/parking/cancel (idempotente, {ok:true}); luego recarga para
// reflejar la fila eliminada. Sin confirmación previa: el envío es propio del
// usuario y cancelar es idempotente (T-23.14-11).
async function cancelParkingEntry(id, source) {
    const numericId = typeof id === 'number' ? id : parseInt(id, 10);
    if (!Number.isFinite(numericId) || numericId <= 0) {
        showToast('No se pudo cancelar el envío', 'error');
        return;
    }
    try {
        const resp = await api('/api/parking/cancel', {
            method: 'POST',
            body: JSON.stringify({ id: numericId, source }),
        });
        if (!resp || !resp.ok) {
            const err = resp ? await resp.json().catch(() => ({})) : {};
            showToast(err.error || 'No se pudo cancelar el envío', 'error');
            return;
        }
        showToast('Envío cancelado', 'success');
        loadPendingShipments();
    } catch (e) {
        showToast('Error de conexión al cancelar', 'error');
    }
}

function startParkingInTransitPolling() {
    if (parkingPollingStarted) return;
    parkingPollingStarted = true;
    try {
        setInterval(() => { loadPendingShipments().catch(() => {}); }, 30000);
    } catch (e) {
        parkingPollingStarted = false;
        console.warn('[startParkingInTransitPolling]', e);
    }
}

// Abre la ventana flotante de envíos pendientes (mismo patrón que Alertas).
// Las filas no llevan botón de "marcar como visto": se van solas cuando el
// backend deja de devolverlas (entrega confirmada o caducidad).
function openPendingPanel() {
    const panel = document.getElementById('pending-panel-modal');
    if (!panel) return;
    panel.dataset.triggerId = 'btn-pendientes';
    panel.classList.remove('hidden');
    bindDialogClose('pending-panel-modal', handlePendingPanelClose);
    if (!panel.open) panel.showModal();
    loadPendingShipments();
    startParkingInTransitPolling();
    const closeBtn = panel.querySelector('button[onclick="closePendingPanel()"]');
    if (closeBtn) closeBtn.focus();
}

function closePendingPanel() {
    const panel = document.getElementById('pending-panel-modal');
    if (panel && panel.open) panel.close();
}

function handlePendingPanelClose() {
    const panel = document.getElementById('pending-panel-modal');
    if (!panel) return;
    panel.classList.add('hidden');
    const triggerId = panel.dataset.triggerId;
    if (triggerId) {
        const trigger = document.getElementById(triggerId);
        if (trigger) trigger.focus();
    }
}

// Compatibilidad: el botón usaba openParkingPanel() antes de 23.14-09.
function openParkingPanel() {
    openPendingPanel();
}

// 23.17.1-07 (E-4): se retira la segunda fuente de alertas del parking.
// La única superficie es el diálogo de alertas, alimentado por el bus.

// 23.17.1-07 (E-2): las dos superficies paralelas de decisión se retiran.
// `executeAction` en changes.js es la única superficie; sus toasts derivan
// del `status` real devuelto por el backend tras el 2xx.

function loadTabData(tabId) {
    if (tabId === 'dashboard') {
        // 23.1-02: loadDashboard dispara loadServerDashboard cuando serverMode,
        // evitando la carga doble de antes (aquí + dentro de loadDashboard).
        loadDashboard();
        refreshInboxBadge();
        loadParkingInTransitPanel();
        startParkingInTransitPolling();
        // 23.8-05: en modo servidor el panel del inbox se refresca al entrar al
        // dashboard (el polling vive detrás de inboxPollingStarted, sin duplicar).
        if (serverMode) {
            loadPendingInboxPanel();
            startInboxPolling();
        }
    } else if (tabId === 'conexion') {
        loadNetwork();
        // 22.8-05: sections with live backend data (R10 version/build, R11 identity).
        loadAcercaDe();
        loadIdentityCard();
        // 22.10-03: Conexiones is the single contact surface — repaint cards
        // and pending shares on every entry.
        loadContacts();
        loadIncomingShares().catch(() => {});
    } else if (tabId === 'actividad') {
        // 23.17.1-07 (E-4): la pestaña no vuelve a consultar /api/activity;
        // las alertas se ven en el único panel del bus.
    } else if (tabId.startsWith('project-remote-')) {
        // F-22.10-28: datos desde /api/remote-projects por id remoto, NUNCA
        // /api/projects?id= (colision de ids con proyectos locales).
        loadRemoteProjectTabData(tabId);
    } else {
        loadProjectTabData(tabId);
    }
}

// 23.19-06 (D-07): the rule chips module is loaded as a separate bundle by
// index.html; app.js only invokes its window bridge, never imports a second
// copy of the module.
function loadProjectExtensionRules(tabId) {
    // 23.19-fix: the chips now live inside the merged «Reglas» window, not in
    // the project sidebar. The container is shared by every tab and is
    // reinitialised for the active project each time the window opens.
    const container = document.getElementById('rules-extension-content');
    if (!container || typeof window === 'undefined' || typeof window.initProjectDetailRules !== 'function') return;
    const projectId = parseInt(String(tabId).replace('project-', ''), 10);
    if (!Number.isFinite(projectId)) return;
    window.initProjectDetailRules(projectId, container);
}

async function loadProjectTabData(tabId) {
    const state = tabStates[tabId];
    if (!state) return;
    // F-22.10-28: cinturon de seguridad — un tab remoto jamas resuelve contra
    // la tabla local de proyectos. El dispatch de loadTabData ya lo impide;
    // este guard cubre llamadas directas futuras.
    if (tabId.startsWith('project-remote-')) return;
    const projectId = tabId.replace('project-', '');
    if (state.currentProject) {
        currentProject = state.currentProject;
        filesCurrentPath = state.filesCurrentPath || '/';
        filesLoadDir();
        // 22.11-05 (D-06/D-07): Exclusiones/Papelera cargan bajo demanda en
        // sus ventanas; Pendientes ya no existe (el sentenciador absorbe).
        const capsCached = await projectActionCapabilities(projectId);
        const authorityCached = hasMatrixAuthority(capsCached, projectId);
        if (authorityCached) {
            stopPingStatusPolling(); // Owner doesn't need ping notifications
        } else {
            startPingStatusPolling(); // Collaborator gets ping notifications
        }
        const btnForceSyncCached = document.getElementById(`pd-btn-force-sync-${tabId}`);
        if (btnForceSyncCached) btnForceSyncCached.style.display = authorityCached ? '' : 'none';
        const btnSendServerCached = document.getElementById(`pd-btn-send-server-${tabId}`);
        if (btnSendServerCached) {
            btnSendServerCached.style.display = (authorityCached && matrixActionAllowed(capsCached, 'host')) ? '' : 'none';
            if (authorityCached) {
                try { updateProjectServerToggle(tabId, currentProject.id); } catch (e) {}
            }
        } else if (authorityCached) {
            try { updateProjectServerToggle(tabId, currentProject.id); } catch (e) {}
        }
        loadProjectExtensionRules(tabId);
    } else {
        try {
            const response = await api(`/api/projects?id=${projectId}`);
            const project = await response.json();
            state.currentProject = project;
            currentProject = project;
            filesCurrentPath = state.filesCurrentPath || '/';

            const nameEl = document.getElementById(`pd-name-${tabId}`);
            const descEl = document.getElementById(`pd-desc-${tabId}`);
            const storageEl = document.getElementById(`pd-storage-${tabId}`);
            if (nameEl) nameEl.textContent = project.name;
            if (descEl) descEl.textContent = project.description || '';
            if (storageEl) {
                // F-1/INV-16: solo el nombre final de la carpeta, escapado.
                // La ruta absoluta nunca se interpola en innerHTML.
                const { storage_path: storagePath } = project || {};
                const folderName = storagePath ? String(storagePath).split(/[\\/]/).filter(Boolean).pop() : '';
                const changeBtn = '<button class="btn btn-secondary btn-sm" data-action="act_134" title="Cambiar ubicación" style="padding:1px 4px;font-size:var(--fs-xs);">📁</button>';
                storageEl.innerHTML = folderName
                    ? `<span>${escapeHtml(folderName)}</span> ${changeBtn}`
                    : `<span style="color:var(--warning,#ff9800)">Sin ubicación asignada</span> ${changeBtn}`;
                storageEl.classList.remove('u-js-hidden'); storageEl.style.display = '';
            }


            const capsLoaded = await projectActionCapabilities(projectId);
            const authorityLoaded = hasMatrixAuthority(capsLoaded, projectId);
            const btnInvite = document.getElementById(`pd-btn-invite-${tabId}`);
            if (btnInvite) btnInvite.style.display = authorityLoaded && matrixActionAllowed(capsLoaded, 'invite') ? '' : 'none';
            // 22.11-05 (D-05): the crown button is an owner affordance like
            // Invitar/Eliminar; Exclusiones/Papelera stay visible to every
            // member (row-level actions gate themselves).
            const btnCorona = document.getElementById(`pd-btn-corona-${tabId}`);
            if (btnCorona) btnCorona.style.display = authorityLoaded && matrixActionAllowed(capsLoaded, 'corona') ? '' : 'none';
            const btnDelete = document.getElementById(`pd-btn-delete-${tabId}`);
            if (btnDelete) btnDelete.style.display = authorityLoaded && matrixActionAllowed(capsLoaded, 'delete') ? '' : 'none';
            const btnForceSyncLoaded = document.getElementById(`pd-btn-force-sync-${tabId}`);
            if (btnForceSyncLoaded) btnForceSyncLoaded.style.display = authorityLoaded ? '' : 'none';

            filesLoadDir();
            // 22.11-05 (D-06/D-07): Exclusiones/Papelera cargan bajo demanda en
            // sus ventanas; Pendientes ya no existe (el sentenciador absorbe).
            loadMembersSidebar(tabId);
            if (authorityLoaded) {
                stopPingStatusPolling();
            } else {
                startPingStatusPolling();
            }
            const btnSendServerLoaded = document.getElementById(`pd-btn-send-server-${tabId}`);
            if (btnSendServerLoaded) {
                btnSendServerLoaded.style.display = (authorityLoaded && matrixActionAllowed(capsLoaded, 'host')) ? '' : 'none';
                if (authorityLoaded) {
                    try { updateProjectServerToggle(tabId, project.id); } catch (e) {}
                }
            } else if (authorityLoaded) {
                try { updateProjectServerToggle(tabId, project.id); } catch (e) {}
            }
            loadProjectExtensionRules(tabId);
        } catch (e) { showToast('Error al cargar proyecto', 'error'); }
    }
}


function createProjectTabContent(tabId) {
    const container = document.getElementById('main-content');
    if (!container) return null;

    const projectId = tabId && tabId.startsWith('project-') ? parseInt(tabId.replace('project-', ''), 10) : null;
    const project = (projectId && typeof store !== 'undefined' && Array.isArray(store.projects))
        ? store.projects.find(p => p.id === projectId)
        : null;

    const div = document.createElement('div');
    div.className = 'tab-content';
    div.dataset.tabContent = tabId;
    div.id = `tab-content-${tabId}`;
    // 23.17-05: dynamic project panels join the same ARIA tab pattern. The id
    // is namespaced by tabId, so two open projects never collide.
    div.setAttribute('role', 'tabpanel');
    div.setAttribute('aria-labelledby', `tab-${tabId}`);
    div.setAttribute('tabindex', '0');
    // 22.8-03 R6: dos columnas. La izquierda es el explorador (ficheros,
    // acciones en lote en su propia toolbar); la derecha es la sidebar que
    // aloja a los miembros (R6: ya no viven en un modal) y el acceso a
    // "Cambios" (el antiguo Sentenciador, que la onda 22.8-04 convierte en
    // modal). La barra de acciones de fichero sube a `.explorer-toolbar`.
    div.innerHTML = `
        <div class="project-detail-layout">
            <div class="pd-explorer">
                <div style="background:var(--surface);border:1px solid var(--border);border-radius:10px;padding:8px 10px;margin-bottom:8px;">
                    <div style="display:flex;flex-wrap:wrap;gap:6px;align-items:center;margin-bottom:4px;">
                        <h2 id="pd-name-${tabId}" style="margin:0;font-size:var(--fs-lg);"></h2>
                        <span style="display:inline-flex;gap:4px;align-items:center;">
                            <button class="btn btn-warning btn-sm" id="pd-btn-lock-${tabId}" data-lock-project="${project ? project.id : ''}" role="switch" aria-checked="false" onclick="lockProject(undefined, this)" title="Bloquear hasta sincronizar" style="padding:2px 8px;">🔒 Bloquear</button>
                            <button class="btn btn-warning btn-sm" id="pd-btn-force-sync-${tabId}" onclick="forceSyncProject()" title="Enviar cambios" style="padding:2px 8px;">Enviar</button>
                            <div style="display:flex;align-items:center;gap:var(--space-2);" title="Enviar o quitar del servidor">
                                <button role="switch" aria-checked="false" class="dash-host-toggle dash-send-accent" id="pd-btn-send-server-${tabId}" data-send-server-project="${project ? project.id : ''}" data-locked="false" title="Enviar/Quitar del servidor" style="display:none;width:44px;height:24px;border-radius:12px;border:none;cursor:pointer;position:relative;padding:0;transition:background .2s;flex-shrink:0;"><span class="pd-server-switch-knob" style="position:absolute;top:2px;left:2px;width:20px;height:20px;border-radius:50%;background:#fff;transition:left .2s;box-shadow:0 1px 2px rgba(0,0,0,.3);"></span></button>
                                <span id="pd-send-server-label-${tabId}" style="font-size:var(--fs-xs);color:var(--text-secondary);white-space:nowrap;display:none;">Servidor</span>
                            </div>
                        </span>
                        <span style="margin-left:auto;display:inline-flex;gap:4px;align-items:center;">
                            <button class="btn btn-danger btn-sm" id="pd-btn-delete-${tabId}" onclick="deleteProject()" style="padding:2px 8px;">Eliminar</button>
                        </span>
                    </div>
                    <div id="pd-meta-${tabId}" style="font-size:var(--fs-xs);color:var(--text-secondary);display:flex;flex-wrap:wrap;gap:var(--space-2);align-items:center;">
                        <span id="pd-desc-${tabId}"></span>
                    </div>
                    <div id="pd-storage-${tabId}" class="flex items-center gap-2" style="font-size:var(--fs-xs);color:var(--text-secondary);margin-top:2px;"></div>
                </div>
                <h3>Archivos</h3>
                <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:8px;">
                    <span id="pd-breadcrumb-${tabId}" style="display:inline-flex;gap:4px;align-items:center;"></span>
                    <span style="margin-left:auto;display:flex;gap:6px;flex-wrap:wrap;align-items:center;background:var(--surface);border:1px solid var(--border);border-radius:10px;padding:4px 6px;">
                        <span style="font-size:var(--fs-xs);color:var(--text-secondary);font-weight:600;text-transform:uppercase;letter-spacing:0.04em;">Opciones</span>
                        <button class="btn btn-secondary btn-sm" id="pd-btn-exclusions-${tabId}" onclick="showExclusionsWindow()" style="padding:2px 8px;">Exclusiones</button>
                        <button class="btn btn-secondary btn-sm" id="pd-btn-trash-${tabId}" onclick="showTrashWindow()" style="padding:2px 8px;">Papelera</button>
                        <button class="btn btn-secondary btn-sm" id="pd-btn-persistent-${tabId}" onclick="showPersistentPanel(true)" style="padding:2px 8px;">Reglas</button>
                    </span>
                </div>
                <div class="explorer-toolbar" id="pd-explorer-toolbar-${tabId}" style="margin-bottom:8px;">
                    <div class="bulk-action-bar hidden" id="pd-bulk-bar-${tabId}" aria-label="Acciones en lote">
                        <div class="bulk-search" style="display:flex;align-items:center;gap:var(--space-2);">
                            <input type="text" class="bulk-search-input" id="pd-bulk-search-${tabId}" placeholder="Buscar en la selección" aria-label="Buscar entre los archivos seleccionados" autocomplete="off" oninput="filesBulkSearch('${tabId}', this.value)" onkeydown="filesBulkSearchKey(event, '${tabId}')">
                            <span class="bulk-search-count" id="pd-bulk-search-count-${tabId}" style="font-size:var(--fs-sm);color:var(--text-secondary);white-space:nowrap;"></span>
                        </div>
                        <span class="bulk-count" id="pd-bulk-count-${tabId}">0 seleccionados</span>
                        <div class="bulk-actions">
                            <button class="btn btn-secondary btn-sm" onclick="showBulkEditModal('${tabId}')">Editar</button>
                            <button class="btn btn-danger btn-sm" onclick="filesBulkAction('${tabId}', 'delete')">Eliminar</button>
                            <button class="btn btn-primary btn-sm" onclick="filesBulkAction('${tabId}', 'persistent')">Persistente</button>
                            <button class="btn btn-secondary btn-sm" onclick="filesBulkAction('${tabId}', 'project_file')">Proyecto</button>
                        </div>
                    </div>
                </div>
                <!-- Drop zone retirado: la gestión de archivos se hace desde la carpeta de sync -->
                <div class="file-drop-overlay hidden" id="pd-drop-overlay-${tabId}">Suelta los archivos</div>
                <table class="table"><thead><tr><th><input type="checkbox" id="pd-check-all-${tabId}" onclick="filesToggleSelectAll('${tabId}')" aria-label="Seleccionar todos"></th><th>Nombre</th><th>Tipo</th><th>Tamaño</th><th>Fecha</th><th>Acciones</th></tr></thead><tbody id="pd-file-list-${tabId}"></tbody></table>
                <!-- 22.11-05 (D-06): Exclusiones y Papelera viven en sus ventanas
                     propias (toolbar Exclusiones/Papelera -> #exclusions-modal /
                     #trash-modal), nunca como secciones inline. -->
            </div>
            <aside class="pd-sidebar" id="pd-sidebar-${tabId}">
                <h3>Miembros</h3>
                <button class="btn btn-primary btn-sm" id="pd-btn-invite-${tabId}" onclick="showInviteToProjectModal()" style="padding:2px 8px;margin-bottom:6px;">Invitar miembro</button>
                <div id="pd-members-${tabId}" class="pd-sidebar-members" aria-label="Miembros del proyecto"></div>
                <!-- 23.19-fix (owner 2026-11-29): las reglas por extensión se
                     funden en la ventana «Reglas» junto a los archivos
                     persistentes. La sidebar conserva solo miembros y cambios. -->
                <div class="pd-sidebar-cambios">
                    <button class="btn btn-primary w-full" id="pd-btn-cambios-${tabId}" onclick="openChangesModal(${projectId})">⚖️ Cambios</button>
                    <button class="btn btn-secondary w-full" id="pd-btn-corona-${tabId}" onclick="openCrownTransfer(${projectId})" title="Transferir la propiedad a un colaborador">👑 Corona</button>
                </div>
            </aside>
        </div>
    `;
    container.appendChild(div);
    return div;
}

// F-22.10-28: vista de detalle para tabs `project-remote-<rp.id>` (tipo
// `remote-project`). Reutiliza las acciones remotas existentes (push/pull,
// Revisar, Copias, cambiar ubicacion, quitar conexion) y NO pinta ninguna
// accion de propietario: sin Invitar/Eliminar/Pendientes ni explorador local.
// 22.12-03 (D-11): el panel Entrantes legacy se jubilo — la revision vive en
// el sentenciador (rol colaborador).
function createRemoteProjectTabContent(tabId) {
    const container = document.getElementById('main-content');
    if (!container) return null;

    const remoteId = parseInt(tabId.replace('project-remote-', ''), 10);

    const div = document.createElement('div');
    div.className = 'tab-content';
    div.dataset.tabContent = tabId;
    div.id = `tab-content-${tabId}`;
    // 23.17-05: same ARIA tab pattern as local project panels; tabId carries
    // the remote id so the generated ids stay unique across two projects.
    div.setAttribute('role', 'tabpanel');
    div.setAttribute('aria-labelledby', `tab-${tabId}`);
    div.setAttribute('tabindex', '0');
    div.innerHTML = `
        <div class="project-detail-layout">
            <div class="pd-explorer">
                <h2 id="rp-name-${tabId}"></h2>
                <p id="rp-server-${tabId}" class="dash-card-meta"></p>
                <p id="rp-local-${tabId}" class="dash-card-meta"></p>
                <div id="rp-conn-${tabId}" class="dash-card-meta">Estado de conexión: ver bloques de conexión del dashboard.</div>
                <div class="toolbar">
                    <button class="btn btn-primary btn-sm" id="rp-btn-push-${tabId}" onclick="pushRemoteChanges(${remoteId})">Enviar cambios</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-pull-${tabId}" onclick="pullRemoteChanges(${remoteId})">Actualizar / Recibir</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-review-${tabId}" onclick="openRemoteChangesModal(${remoteId})" title="Revisar cambios con el propietario en el sentenciador">⚖️ Revisar</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-backup-${tabId}" onclick="showBackupWindow(${remoteId})">Copias</button>
                </div>
                <div style="margin-top:var(--space-3);display:flex;gap:var(--space-2);flex-wrap:wrap;">
                    <button class="btn btn-secondary btn-sm" id="rp-btn-relocate-${tabId}" onclick="changeRemoteLocation(${remoteId})">Cambiar ubicación</button>
                    <button class="btn btn-danger btn-sm" id="rp-btn-remove-${tabId}" onclick="removeRemoteProject(${remoteId})">Quitar conexión</button>
                </div>
            </div>
        </div>
    `;
    container.appendChild(div);
    return div;
}

// F-22.10-28: carga el detalle remoto desde GET /api/remote-projects (lista y
// filtro por id remoto en cliente — el handler no expone GET por id). Jamas
// toca /api/projects?id=.
async function loadRemoteProjectTabData(tabId) {
    const state = tabStates[tabId];
    if (!state) return;
    const remoteId = parseInt(tabId.replace('project-remote-', ''), 10);
    if (state.remoteProject) {
        renderRemoteProjectTab(tabId, state.remoteProject);
        return;
    }
    try {
        const response = await api('/api/remote-projects');
        if (!response.ok) throw new Error('status ' + response.status);
        const list = await response.json();
        const rp = (list || []).find(r => r.id === remoteId);
        if (!rp) {
            showToast('Proyecto remoto no encontrado', 'error');
            return;
        }
        state.remoteProject = rp;
        renderRemoteProjectTab(tabId, rp);
    } catch (e) { showToast('Error al cargar proyecto remoto', 'error'); }
}

function renderRemoteProjectTab(tabId, rp) {
    const remoteId = parseInt(tabId.replace('project-remote-', ''), 10);
    const title = (rp.project_name || '').trim() || `Proyecto remoto #${rp.project_id}`;
    const nameEl = document.getElementById(`rp-name-${tabId}`);
    const serverEl = document.getElementById(`rp-server-${tabId}`);
    const localEl = document.getElementById(`rp-local-${tabId}`);
    if (nameEl) nameEl.textContent = title;
    if (serverEl) serverEl.textContent = `${rp.server_url || ''}${rp.revoked_at ? ' · Revocado' : ''}`;
    if (localEl) localEl.textContent = rp.local_path ? `Carpeta local: ${rp.local_path}` : 'Sin ubicación asignada';
    const hasSync = rp.local_path && !rp.revoked_at;
    ['push', 'pull', 'review', 'backup'].forEach(k => {
        const btn = document.getElementById(`rp-btn-${k}-${tabId}`);
        if (btn) btn.style.display = hasSync ? '' : 'none';
    });
}

// 22.12-03 (D-11): la revision remota abre el MISMO sentenciador que el
// owner, con rol colaborador. La matriz toma el project_id DEL PROPIETARIO
// (rp.project_id), nunca el id de la fila remota: `project-remote-<id>`
// nombra la pestana, no la matriz (regla de namespacing F-28 — resolver
// contra la tabla local con el id remoto pintaria el proyecto equivocado).
// Las columnas Propietario/Tu las adapta el modulo (changes.js, isOwner) y
// el cierre hereda el repaint + auto-cierre con toast de D-15 sin codigo
// extra aqui: todo vive en executeAction/closeChangesModal.
async function openRemoteChangesModal(remoteId) {
    try {
        const tabId = `project-remote-${remoteId}`;
        let rp = (typeof tabStates !== 'undefined' && tabStates[tabId] && tabStates[tabId].remoteProject) || null;
        if (!rp) {
            const resp = await api('/api/remote-projects');
            if (!resp.ok) throw new Error('status ' + resp.status);
            const list = await resp.json();
            rp = (list || []).find(r => r.id === remoteId);
            if (rp && typeof tabStates !== 'undefined' && tabStates[tabId]) tabStates[tabId].remoteProject = rp;
        }
        if (!rp) {
            showToast('Proyecto remoto no encontrado', 'error');
            return;
        }
        openChangesModal(rp.project_id, 'collaborator');
    } catch (e) {
        showToast('Error al abrir la revisión', 'error');
    }
}

// 22.8-04 (R9): el Sentenciador vive ahora dentro del modal definitivo
// #changes-modal (index.html), no en una pestana ni en el overlay provisional
// de 22.8-03. `panelContainer()` (changes.js) busca primero
// `.tab-content.active #changes-container` y luego cae a un contenedor por
// id — el modal trae el suyo, asi que el contrato del modulo no cambia.
// El rol se deriva del proyecto activo (owner por owner_id) o se pasa explicito
// desde la tarjeta del dashboard (las propias son 'owner'). Cerrar destruye el
// estado del panel via destroyChangesPanel() para no colgar el proyecto previo.
function openChangesModal(projectId, explicitRole) {
    const modal = document.getElementById('changes-modal');
    if (!modal) return;
    const content = modal.querySelector('.modal-content');
    const trigger = document.activeElement;
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;

    const project = (currentProject && currentProject.id === projectId) ? currentProject : null;
    // currentUser es un `let` de modulo: no existe window.currentUser. La derivacion
    // de rol por la sidebar depende de este guard (owner_id === id de la sesion).
    const role = explicitRole || (isOwnedByMe(project) ? 'owner' : 'collaborator');

    const roleEl = document.getElementById('changes-modal-role');
    if (roleEl) {
        roleEl.textContent = role === 'owner' ? 'Propietario' : 'Colaborador';
        roleEl.dataset.role = role;
    }

    // Cerrar al pulsar fuera (el fondo del modal es el propio #changes-modal).
    if (!modal.dataset.backdropBound) {
        modal.addEventListener('click', (e) => {
            if (e.target === modal) closeChangesModal();
        });
        modal.dataset.backdropBound = '1';
    }

    // Escape: el handler generico de trapFocus solo hace closeModalFromElement
    // (oculta el modal) y no destruiria el Sentenciador. Este se registra ANTES
    // de trapFocus: cierra por completo (closeChangesModal -> destroyChangesPanel
    // -> releaseFocusTrap), asi el handler de trapFocus —que ya no existe al
    // disparar el evento— no llega a correr.
    if (!modal.dataset.escBound) {
        modal.addEventListener('keydown', (e) => {
            if (e.key === 'Escape') closeChangesModal();
        });
        modal.dataset.escBound = '1';
    }

    modal.classList.add('active');
    trapFocus(modal);

    if (typeof window.initSentenciador === 'function') {
        // El contrato del modulo: initSentenciador(projectId, role) pinta el
        // panel izquierdo (entrantes) y el derecho (tus cambios) del modal.
        window.initSentenciador(projectId, role).catch(err => {
            console.error('initSentenciador error:', err);
            showToast('Error: Panel de Cambios no disponible', 'error');
        });
    } else {
        showToast('Error: Panel de Cambios no disponible', 'error');
    }
}

function closeChangesModal() {
    const modal = document.getElementById('changes-modal');
    if (!modal) return;
    closeModalFromElement(modal);
    // destroy() del modulo: resetea señales, cancela suscripciones de eventos y
    // suelta el projectId — si se reabre con otro proyecto no queda estado del
    // anterior (22.8-04 Task 1).
    if (typeof window.destroyChangesPanel === 'function') {
        window.destroyChangesPanel();
    }
    // F-UAT-20 follow-up 2 (owner UAT 2026-10-13): closing the sentenciador
    // is the "done reviewing" moment — repaint everything underneath so no
    // stale pills/explorer survive it, whichever close path ran (Cerrar,
    // auto-close on empty queue, ESC, backdrop). Best-effort by design:
    // close must never fail because a refresh did.
    try {
        if (typeof loadDashboard === 'function') loadDashboard().catch(() => {});
        if (typeof loadRemoteProjects === 'function') loadRemoteProjects().catch(() => {});
        if (typeof filesLoadDir === 'function') filesLoadDir();
    } catch (e) { console.error('closeChangesModal refresh failed:', e); }
}

// 22.11-05 (D-05): project-tab crown button. Opens the sentenciador and
// injects the crown item on demand, firing elegir-colaborador -> confirmar ->
// transferir through the existing transfer chain (verified backend contract:
// owner-initiated, collaborator with rw only). Owner-only: the button itself
// is hidden for collaborators.
async function openCrownTransfer(projectId) {
    if (!currentProject || currentProject.id !== projectId) return;
    if (!currentUser || currentProject.owner_id !== currentUser.id) {
        showToast('Solo el propietario puede transferir la corona', 'warning');
        return;
    }
    openChangesModal(projectId, 'owner');
    // initSentenciador runs async inside openChangesModal; the on-demand flag
    // survives its trailing render, so setting it now still paints the row.
    if (typeof window.requestCrownTransfer === 'function') {
        window.requestCrownTransfer();
    }
}

function addTabToBar(tab) {
    const bar = document.getElementById('tab-bar');
    if (!bar || document.querySelector(`.tab[data-tab="${tab.id}"]`)) return;

    const btn = document.createElement('button');
    btn.className = 'tab';
    btn.dataset.tab = tab.id;
    // 23.17-05: dynamic tabs expose the same role/id/aria-selected contract as
    // the static dashboard tab; ids derive from tab.id to stay unique.
    btn.id = `tab-${tab.id}`;
    btn.setAttribute('role', 'tab');
    btn.setAttribute('aria-controls', `tab-content-${tab.id}`);
    btn.setAttribute('aria-selected', 'false');
    btn.onclick = () => switchTab(tab.id);

    const label = document.createElement('span');
    label.textContent = tab.label;
    btn.appendChild(label);

    // F-22.10-28: los tabs remotos tambien se pueden cerrar.
    if (tab.type === 'project' || tab.type === 'remote-project') {
        const close = document.createElement('button');
        close.className = 'tab-close';
        close.innerHTML = '&times;';
        close.onclick = (e) => { e.stopPropagation(); closeTab(tab.id); };
        btn.appendChild(close);
    }

    bar.appendChild(btn);
}

function removeTabFromBar(tabId) {
    const btn = document.querySelector(`.tab-bar .tab[data-tab="${tabId}"]`);
    if (btn) btn.remove();
}

function openProjectTab(id, name) {
    const existing = openTabs.find(t => t.type === 'project' && t.projectId === id);
    if (existing) {
        switchTab(existing.id);
        return;
    }

    const tab = { id: `project-${id}`, type: 'project', label: name, projectId: id };
    openTabs.push(tab);
    tabStates[tab.id] = { currentProject: null, filesCurrentPath: '/' };
    addTabToBar(tab);
    switchTab(tab.id);
    saveTabs();
}

// F-22.10-28: las pastillas remotas abren un tab namespaced `project-remote-<rp.id>`
// de tipo `remote-project`. El id de la tabla remota (autoincrement local de la
// tabla remota) NUNCA debe entrar en openProjectTab ni en /api/projects?id=:
// los ids pequenos colisionan con proyectos locales y el colaborador veria (y
// podria destruir) un proyecto ajeno con UI de propietario.
function openRemoteProjectTab(id, name) {
    const existing = openTabs.find(t => t.type === 'remote-project' && t.remoteId === id);
    if (existing) {
        switchTab(existing.id);
        return;
    }

    const tab = { id: `project-remote-${id}`, type: 'remote-project', label: name, remoteId: id };
    openTabs.push(tab);
    tabStates[tab.id] = { remoteProject: null, filesCurrentPath: '/' };
    addTabToBar(tab);
    switchTab(tab.id);
    saveTabs();
}

function closeTab(tabId) {
    if (tabId === 'dashboard' || tabId === 'conexion') return;

    openTabs = openTabs.filter(t => t.id !== tabId);
    delete tabStates[tabId];

    const content = document.querySelector(`[data-tab-content="${tabId}"]`);
    if (content) content.remove();
    removeTabFromBar(tabId);

    if (activeTabId === tabId) {
        const last = openTabs[openTabs.length - 1];
        switchTab(last ? last.id : 'dashboard');
    }
    // Stop ping polling if the closed tab was a project tab
    if (tabId.startsWith('project-')) {
        stopPingStatusPolling();
    }
    saveTabs();
}

function saveTabs() {
    try {
        const data = openTabs.map(t => ({ id: t.id, type: t.type, label: t.label, projectId: t.projectId, remoteId: t.remoteId }));
        localStorage.setItem('espejosync_tabs', JSON.stringify(data));
        localStorage.setItem('espejosync_active_tab', activeTabId);
    } catch (_) {}
}

function loadTabs() {
    try {
        const raw = localStorage.getItem('espejosync_tabs');
        const savedActive = localStorage.getItem('espejosync_active_tab');
        if (raw) {
            // 22.8-03 Task 4: la pestana del Sentenciador ya no existe. Si una
            // sesion anterior dejo `sentenciador-*` en localStorage, esos tabs
            // se descartan al restaurar (si no, switchTab los trataria como un
            // proyecto y pediria /api/projects/sentenciador-<id> -> 404).
            // F-22.10-28: se acepta `remote-project` (tabs `project-remote-<id>`).
            // Los tabs `project-<id>` guardados por sesiones antiguas que en
            // realidad se abrieron desde una pastilla remota siguen restaurando
            // la vista de propietario: es una entrada stale tolerada (ver
            // SUMMARY del fix), no se rompe el arranque por ella.
            const KNOWN_TAB_TYPES = ['project', 'remote-project', 'dashboard', 'conexion', 'actividad'];
            openTabs = JSON.parse(raw).filter(t => t && KNOWN_TAB_TYPES.includes(t.type));
            openTabs.forEach(tab => {
                addTabToBar(tab);
                if (tab.type === 'project') {
                    tabStates[tab.id] = { currentProject: null, filesCurrentPath: '/' };
                } else if (tab.type === 'remote-project') {
                    tabStates[tab.id] = { remoteProject: null, filesCurrentPath: '/' };
                }
            });
        }
        return savedActive && !savedActive.startsWith('sentenciador-') ? savedActive : 'dashboard';
    } catch (_) { return 'dashboard'; }
}

function setupNavigation() {
    // No-op: tabs use onclick handlers in HTML
}

function navigateTo(page) {
    switchTab(page);
}

function loadPageData(page) {
    loadTabData(page);
}

// Focus management utilities for modals
let previousActiveElement = null;

function trapFocus(element) {
    previousActiveElement = document.activeElement;
    const focusableSelectors = 'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])';
    const focusable = Array.from(element.querySelectorAll(focusableSelectors));
    if (!focusable.length) return;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    function handler(e) {
        if (e.key === 'Tab') {
            if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
            else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
        }
        if (e.key === 'Escape') {
            closeModalFromElement(element);
        }
    }
    element._trapHandler = handler;
    element.addEventListener('keydown', handler);
    // Foco inicial: si el caller no enfoca manualmente, enfocar el primer
    // elemento interactivo del modal.
    if (!element.contains(document.activeElement)) {
        try { first.focus(); } catch (e) {}
    }
}

function releaseFocusTrap(element) {
    if (element && element._trapHandler) {
        element.removeEventListener('keydown', element._trapHandler);
        element._trapHandler = null;
    }
}

function restoreFocus() {
    if (previousActiveElement && typeof previousActiveElement.focus === 'function') {
        try { previousActiveElement.focus(); } catch (e) {}
    }
    previousActiveElement = null;
}

function closeModalFromElement(modal) {
    releaseFocusTrap(modal);
    modal.classList.remove('active');
    const content = modal.querySelector ? modal.querySelector('.modal-content') : modal;
    const triggerId = (content || modal).dataset && (content || modal).dataset.triggerId;
    if (triggerId) {
        const trigger = document.getElementById(triggerId);
        if (trigger) { trigger.focus(); return; }
    }
    restoreFocus();
}

function closeModal(id) {
    const modal = document.getElementById(id);
    if (!modal) return;
    closeModalFromElement(modal);
}
function showCreateUserModal() {
    const modal = document.getElementById('create-user-modal');
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    document.getElementById('new-username').focus();
}

// ============ Dropdown & FAB ============

function toggleDropdown(id) {
    const container = document.getElementById(id);
    if (!container) return;
    // 23.17-05: the dropdown is a non-modal popover; the browser owns showing
    // and light-dismissing it. aria-expanded is synced by the toggle listener
    // in setupDropdowns() so Escape/outside-click cannot leave a stale state.
    const menu = container.querySelector('.dropdown-menu[popover]') || container.querySelector('.dropdown-menu');
    if (!menu || typeof menu.showPopover !== 'function') return;
    const trigger = container.querySelector('[aria-controls="' + menu.id + '"]');
    const opening = !menu.matches(':popover-open');
    document.querySelectorAll('.dropdown-menu[popover]:popover-open').forEach(m => {
        if (m !== menu) m.hidePopover();
    });
    if (opening) {
        // Passing the trigger as `source` creates the implicit anchor used by
        // the CSS anchor-positioning rule for .dropdown-menu[popover].
        if (trigger) menu.showPopover({ source: trigger });
        else menu.showPopover();
        if (trigger) trigger.setAttribute('aria-expanded', 'true');
        // 22.11-04 (D-04): el estado conectado vive en el menú tras la salida del
        // banner — al abrir +Nuevo se refleja el texto del indicador del topbar.
        if (id === 'new-project-dropdown') syncMenuConnectionState();
    } else {
        menu.hidePopover();
        if (trigger) trigger.setAttribute('aria-expanded', 'false');
    }
}

// 23.17-05: keep aria-expanded correct for browser-initiated closes (Escape,
// outside click) and return focus to the trigger that opened the menu.
function setupDropdowns() {
    document.querySelectorAll('.dropdown-menu[popover]').forEach(menu => {
        const trigger = document.querySelector('[aria-controls="' + menu.id + '"]');
        if (!trigger) return;
        menu.addEventListener('beforetoggle', (e) => {
            if (e.newState === 'open') trigger.setAttribute('aria-expanded', 'true');
        });
        menu.addEventListener('toggle', (e) => {
            if (e.newState === 'closed') {
                trigger.setAttribute('aria-expanded', 'false');
                trigger.focus();
            }
        });
    });
}

// 22.11-04 (D-04): la línea de estado del menú +Nuevo refleja el indicador de
// conexión del topbar (la misma fuente que pinta el módulo de estado de red).
// Sin fetch ni timers nuevos: copia puntual al abrir el menú.
function syncMenuConnectionState() {
    const menuState = document.getElementById('menu-connection-state');
    const topText = document.getElementById('topbar-net-status-text');
    if (!menuState || !topText) return;
    menuState.textContent = topText.textContent;
}

function closeDropdown(id) {
    const container = document.getElementById(id);
    if (!container) return;
    const menu = container.querySelector('.dropdown-menu[popover]') || container.querySelector('.dropdown-menu');
    if (menu && typeof menu.hidePopover === 'function' && menu.matches(':popover-open')) {
        menu.hidePopover();
    }
}

document.addEventListener('click', (e) => {
    if (!e.target.closest('.dropdown')) {
        document.querySelectorAll('.dropdown-menu[popover]:popover-open').forEach(m => m.hidePopover());
    }
});

function showCreateProjectModal() {
    const modal = document.getElementById('create-project-modal');
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    document.getElementById('project-storage').value = '';
    setupProjectStoragePicker();
    document.getElementById('project-name').focus();
}

// ============ Server-validated path picker (22.11-01, D-09/D-10/D-12) ============
// Syncthing-style text field for the create-project modal ONLY (full rollout
// to the other location fields belongs to plan 05): plain input + native
// datalist fed by GET /api/browse?current=, 180ms debounce with
// AbortController aborting the previous flight, live existe/no-existe mark
// beside the field. The server re-checks exists+isdir fail-closed on save —
// the field value is never trusted.
let projectStorageBrowseCtl = null;
let projectStorageBrowseT = null;

function setupProjectStoragePicker() {
    const input = document.getElementById('project-storage');
    if (!input || input.dataset.pickerWired) return;
    input.dataset.pickerWired = '1';
    input.addEventListener('input', () => {
        clearTimeout(projectStorageBrowseT);
        projectStorageBrowseT = setTimeout(refreshProjectStorageSuggestions, 180);
    });
    // Paint the initial (empty) state without a flight.
    markProjectStorageExists(null);
}

function markProjectStorageExists(state) {
    const mark = document.getElementById('project-storage-mark');
    if (!mark) return;
    if (state === null) {
        mark.textContent = '';
        return;
    }
    if (state) {
        mark.textContent = '✓ existe';
        mark.style.color = 'var(--success,#059669)';
    } else {
        // UI-SPEC copywriting contract, verbatim.
        mark.textContent = 'Esa ruta no existe en este equipo. Elige una sugerencia de la lista.';
        mark.style.color = 'var(--error,#ef4444)';
    }
}

async function refreshProjectStorageSuggestions() {
    const input = document.getElementById('project-storage');
    const list = document.getElementById('project-storage-list');
    if (!input || !list) return;
    const value = input.value;
    if (projectStorageBrowseCtl) projectStorageBrowseCtl.abort();
    projectStorageBrowseCtl = new AbortController();
    try {
        const resp = await api('/api/browse?current=' + encodeURIComponent(value), { signal: projectStorageBrowseCtl.signal });
        if (!resp.ok) { markProjectStorageExists(false); return; }
        const data = await resp.json();
        list.innerHTML = (data.directories || []).map(d =>
            `<option value="${escapeHtml(d.path).replace(/"/g, '&quot;')}">`).join('');
        markProjectStorageExists(!!data.exists);
    } catch (e) {
        if (e && e.name === 'AbortError') return; // superseded flight, stay silent
        markProjectStorageExists(false);
    }
}

function showJoinProjectModal() {
    const modal = document.getElementById('join-project-modal');
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    document.getElementById('join-token').value = '';
    document.getElementById('join-local').value = '';
    // INV-12/13: every fresh opening starts from a usable "Unirse" control,
    // even if a previous attempt left "Uniéndose"/disabled behind (second
    // remote project in the same login must not inherit a stuck state).
    setJoinSubmitting(false);
    // 22.11-05 (D-09/D-10/D-12 rollout): join folder is a server-validated
    // text+datalist field now (no Examinar button).
    if (typeof setupServerPathPicker === 'function') {
        setupServerPathPicker('join-local', 'join-local-list', 'join-local-mark');
        markBrowsePath('join-local-mark', null, false);
    }
    document.getElementById('join-token').focus();
}

// 22.11-05 (D-09/D-10/D-12 rollout): generic server-validated path picker —
// plain text input + native datalist fed by GET /api/browse?current=, 180ms
// debounce with AbortController aborting the previous flight, live
// existe/no-existe mark beside the field. The server re-checks exists+isdir
// fail-closed on save — the field value is never trusted. Relocation is the
// exception: its destination does not exist yet (manual move after the app
// closes), so allowMissing renders the mark informational and the save goes
// through the relocate flag (containment still enforced server-side).
const browsePickerState = {};

function setupServerPathPicker(inputId, listId, markId, opts) {
    const input = document.getElementById(inputId);
    if (!input || input.dataset.pickerWired) return;
    input.dataset.pickerWired = '1';
    browsePickerState[inputId] = { ctl: null, t: null, allowMissing: !!(opts && opts.allowMissing) };
    input.addEventListener('input', () => {
        const st = browsePickerState[inputId];
        clearTimeout(st.t);
        st.t = setTimeout(() => refreshBrowseSuggestions(inputId, listId, markId), 180);
    });
}

function markBrowsePath(markId, state, allowMissing) {
    const mark = document.getElementById(markId);
    if (!mark) return;
    if (state === null) {
        mark.textContent = '';
        return;
    }
    if (state) {
        mark.textContent = '✓ existe';
        mark.style.color = 'var(--success,#059669)';
        return;
    }
    if (allowMissing) {
        mark.textContent = 'Todavía no existe: la crearás al mover la carpeta a mano.';
        mark.style.color = 'var(--text-secondary)';
        return;
    }
    // UI-SPEC copywriting contract, verbatim.
    mark.textContent = 'Esa ruta no existe en este equipo. Elige una sugerencia de la lista.';
    mark.style.color = 'var(--error,#ef4444)';
}

async function refreshBrowseSuggestions(inputId, listId, markId) {
    const input = document.getElementById(inputId);
    const list = document.getElementById(listId);
    if (!input || !list) return;
    const st = browsePickerState[inputId] || { ctl: null };
    const value = input.value;
    if (st.ctl) st.ctl.abort();
    st.ctl = new AbortController();
    browsePickerState[inputId] = st;
    try {
        const resp = await api('/api/browse?current=' + encodeURIComponent(value), { signal: st.ctl.signal });
        if (!resp.ok) { markBrowsePath(markId, false, st.allowMissing); return; }
        const data = await resp.json();
        list.innerHTML = (data.directories || []).map(d =>
            `<option value="${escapeHtml(d.path).replace(/"/g, '&quot;')}">`).join('');
        markBrowsePath(markId, !!data.exists, st.allowMissing);
    } catch (e) {
        if (e && e.name === 'AbortError') return; // superseded flight, stay silent
        markBrowsePath(markId, false, st.allowMissing);
    }
}

// 22.11-05 (D-12): the native folder pickers are gone — every location
// field is a server-validated text+datalist field (setupServerPathPicker).
// The text rules and the server re-checks it fail-closed on save.

function decodeJoinToken(token) {
    try {
        const parts = token.split('.');
        // HMAC-only links have 2 segments; authority-signed invitations add a
        // third Ed25519 signature segment. The preview only needs the payload.
        if (parts.length < 2) return null;
        const payloadB64 = parts[0];
        // Add padding if needed for base64
        const padded = payloadB64 + '='.repeat((4 - payloadB64.length % 4) % 4);
        const json = atob(padded.replace(/-/g, '+').replace(/_/g, '/'));
        return JSON.parse(json);
    } catch (e) {
        console.error('Failed to decode token:', e);
        return null;
    }
}

function extractJoinToken(input) {
    const raw = (input || '').trim();
    if (!raw) return '';
    // Acepta tanto el token crudo (payload.sig) como el enlace completo
    // https://host:port/join?join_token=<token> enviado por el propietario.
    const m = raw.match(/[?&]join_token=([^&]+)/);
    return m ? decodeURIComponent(m[1]) : raw;
}

// owner 2026-11-29: el alta con propietario dormido tarda decenas de segundos
// (probe de salud, proxy, reintentos de túnel). El botón muestra el estado real
// mientras tanto y se restaura siempre, incluso si la petición falla.
function setJoinSubmitting(active) {
    const button = document.getElementById('join-submit');
    if (!button) return;
    button.disabled = !!active;
    button.setAttribute('aria-busy', active ? 'true' : 'false');
    button.textContent = active ? 'Uniéndose' : 'Unirse';
}

async function joinProjectWithToken() {
    setJoinSubmitting(true);
    try {
        return await performJoinProjectWithToken();
    } finally {
        setJoinSubmitting(false);
    }
}

async function performJoinProjectWithToken() {
    const token = extractJoinToken(document.getElementById('join-token').value);
    if (!token) { showToast('Introduce el token de invitación', 'warning'); return; }

    const payload = decodeJoinToken(token);
    const baseUrl = payload?.server_url || window.location.origin;
    const localPath = document.getElementById('join-local').value.trim();

    if (payload?.server_url && /localhost|127\.0\.0\.1/.test(payload.server_url)) {
        showToast('El token apunta a una URL local (localhost). El token se generó antes de configurar el acceso y no funcionará. Pide al propietario que genere un token nuevo con el túnel activo.', 'warning');
    }

    // 23.2-06/23.2-09 (G4): decide join/block by payload+server_mode (only block without project_id)
    if (payload?.server_url && baseUrl !== window.location.origin) {
        const targetHealth = await probeServerHealth(baseUrl);
        const decision = decideJoinMode(payload, targetHealth);
        if (decision.message) {
            showToast(decision.message, decision.level || 'warning');
        }
        if (!decision.allow) {
            return;
        }
    }

    // 23.18-15 (INV-14): the transport is chosen by the backend from the signed
    // invite; the browser only forwards the signed address and persists the
    // custodian's triple. No transport selector exists in this modal.
    // Unirse a OTRA instancia (el propietario) se hace SIEMPRE a través del
    // proxy local de esta instancia: el navegador no puede fiarse de alcanzar
    // server_url directamente (UI servida en https con enlace http = mixed
    // content, túnel inalcanzable desde el navegador, certificado...). El
    // proxy enruta vía tailcat cuando el token trae tc_addr, o por red
    // directa si no — una única invitación, una única vía de unión.
    const proxyJoin = !!payload?.server_url && baseUrl !== window.location.origin;

    if (proxyJoin) {
        if (!localPath) { showToast('Debes indicar una carpeta local donde guardar la copia del proyecto.', 'warning'); return; }
        try {
            const resp = await api('/api/remote-projects/preview-join', {
                method: 'POST',
                body: JSON.stringify({ token, tc_addr: payload.tc_addr || '', tc_port: payload.tc_port || 0, server_url: payload.server_url || baseUrl }),
            });
            if (!resp.ok) {
                const body = await resp.json().catch(() => ({}));
                showToast('No se pudo unir al proyecto: ' + (body.error || resp.status), 'error');
                return;
            }
            const data = await resp.json();
            closeModal('join-project-modal');
            const pwInfo = data.password ? ' (usuario: ' + data.username + ', password: ' + data.password + ')' : '';
            showToast('Proyecto añadido a tu espacio de trabajo' + pwInfo + (payload.tc_addr ? ' (vía Tailcat)' : ''), 'success');
            const saveResp = await api('/api/remote-projects', {
                method: 'POST',
                body: JSON.stringify({
                    // 23.18-15 (G-23.18-1): preview-join already resolved the
                    // coherent custodian triple. Prefer it over any token value
                    // so the owner's identity is never stored as the remote
                    // address; the signed custodian_* claims are the fallback.
                    server_url: data.server_url || payload.custodian_url || payload.server_url || baseUrl,
                    project_id: data.project_id,
                    // 22.6-B3: fall back to the invite's own name before posting a blank — a
                    // remote project stored without a name is the "card with only
                    // an IP" the user reported.
                    project_name: data.project_name || payload.project_name || '',
                    folder_path: data.folder_path,
                    access: data.access || payload.access || 'rw',
                    username: data.username || '',
                    password: data.password || '',
                    local_path: localPath,
                    tailcat_addr: data.tc_addr || payload.custodian_tc_addr || payload.tc_addr || '',
                    token: token,
                    tailcat_port: data.tc_port || payload.custodian_tc_port || payload.tc_port || 0,
                })
            }).catch(() => null);
            if (saveResp && saveResp.ok) {
                // 22.6-B1: el servidor ya ha registrado el proyecto y él mismo
                // inicia la transferencia. Antes el navegador tenía que adivinar
                // qué proyecto remoto era (buscando por server_url+project_id) y
                // disparar el pull él mismo; si la adivinanza fallaba el usuario
                // se quedaba con el proyecto vacío y tenía que pulsar
                // "Actualizar" a mano. Ahora solo esperamos y refrescamos.
                const saved = await saveResp.json().catch(() => ({}));
                showToast('Sincronizando proyecto en segundo plano...', 'info');
                trackBackgroundSync(saved.remote_project_id || saved.id).catch(() => { /* best effort; never holds the join button */ });
            } else if (saveResp) {
                const saveBody = await saveResp.json().catch(() => ({}));
                showToast('No se pudo registrar el proyecto remoto: ' + (saveBody.error || saveResp.status), 'error');
            } else {
                showToast('No se pudo registrar el proyecto remoto: sin conexión al servidor', 'error');
            }
            await loadDashboard();
        } catch (e) {
            showToast('Error de conexión: ' + e.message, 'error');
        }
        return;
    }

    try {
        const response = await fetch(baseUrl + '/api/project/join?token=' + encodeURIComponent(token), {
            credentials: 'same-origin',
            headers: { 'Content-Type': 'application/json' }
        });
        if (!response.ok) {
            const body = await response.json().catch(() => ({}));
            showToast('Token inválido: ' + (body.error || response.status), 'error');
            return;
        }
        const invite = await response.json();
        const displayName = document.getElementById('join-display-name')?.value?.trim() || (currentUser && currentUser.display_name) || '';
        // F-UAT-12 (owner UAT 2026-10-13): the direct link-flow accept sent
        // ONLY {token, display_name} — the owner created a bare contact row
        // (no tunnel, no DID, never verifiable). Mirror the proxy body:
        // own DID (best-effort) + tailcat from the invite payload, so the
        // owner binds + verifies the collaborator row at accept.
        let joinerDid = '';
        try {
            const ir = await api('/api/identity');
            if (ir.ok) {
                const ij = await ir.json().catch(() => ({}));
                joinerDid = ij.user_id || ij.did || '';
            }
        } catch (e) { /* empty DID is tolerated server-side */ }
        const acceptResp = await fetch(baseUrl + '/api/project/join/accept', {
            method: 'POST',
            credentials: 'same-origin',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ token, display_name: displayName, joiner_did: joinerDid, tailcat_addr: payload.tc_addr || '' }),
        });
        if (acceptResp.ok) {
            const data = await acceptResp.json();
            const crossInstance = (baseUrl !== window.location.origin);
            // 23.2-06: surface owner-unreachable warning (warn-only, non-blocking).
            const warnings = Array.isArray(data.warnings) ? data.warnings : [];
            for (const w of warnings) {
                if (String(w).indexOf('propietario') !== -1) {
                    showToast(AUTHORITY_NO_SIGNAL_TEXT, 'warning');
                    // Background retry: re-probe + refresh contacts/dashboard on recovery.
                    startOwnerReachabilityRetry(payload.server_url || baseUrl);
                } else {
                    console.warn('[join] warning:', w);
                }
            }
            // 23.2-06: refetch contacts + dashboard so owner contact appears in Conexiones.
            if (typeof loadContacts === 'function') await loadContacts().catch(() => {});
            await loadDashboard();
            if (crossInstance && !localPath) {
                showToast('Debes indicar una carpeta local donde guardar la copia del proyecto.', 'warning');
                return;
            }
            closeModal('join-project-modal');
            const pwInfo = data.password ? ' (usuario: ' + data.username + ', password: ' + data.password + ')' : '';
            showToast('Proyecto añadido a tu espacio de trabajo' + pwInfo, 'success');
            // Save as remote project if joining from different server
            if (crossInstance) {
                const saveResp = await api('/api/remote-projects', {
                    method: 'POST',
                    body: JSON.stringify({
                        // 23.18-15: same custodian-first resolution as the
                        // proxy branch, so both paths persist one identity.
                        server_url: data.server_url || data.custodian_url || payload.custodian_url || payload.server_url || baseUrl,
                        project_id: data.project_id || invite.project_id,
                        project_name: data.project_name || invite.project_name,
                        folder_path: data.folder_path || invite.folder_path,
                        access: data.access || invite.access,
                        username: data.username || '',
                        password: data.password || '',
                        local_path: localPath,
                        tailcat_addr: data.tc_addr || payload.custodian_tc_addr || payload.tc_addr || '',
                        tailcat_port: data.tc_port || payload.custodian_tc_port || payload.tc_port || 0,
                    })
                }).catch(() => null);
                if (saveResp && saveResp.ok) {
                    // 22.6-B1: mismo criterio que la ruta de arriba — el
                    // servidor arranca la transferencia, aquí solo la seguimos.
                    const saved = await saveResp.json().catch(() => ({}));
                    showToast('Sincronizando proyecto en segundo plano...', 'info');
                    trackBackgroundSync(saved.remote_project_id || saved.id).catch(() => { /* best effort; never holds the join button */ });
                } else if (saveResp) {
                    const saveBody = await saveResp.json().catch(() => ({}));
                    showToast('No se pudo registrar el proyecto remoto: ' + (saveBody.error || saveResp.status), 'error');
                } else {
                    showToast('No se pudo registrar el proyecto remoto: sin conexión al servidor', 'error');
                }
            }
            await loadDashboard();
        } else {
            const body = await acceptResp.json().catch(() => ({}));
            showToast('Error al unirse: ' + (body.error || acceptResp.status), 'error');
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
    }
}

// 23.2-06 (D-15): warn-only owner reachability. The join response carries the
// warning; the UI re-probes /api/health in the background (5s/15s/30s) and on
// the first success refreshes contacts + dashboard so the owner contact lands
// in Conexiones without a manual reload.

function sleep(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
}

// Public health probe used by the owner retry and the G4 mode check.
// Returns the parsed health payload or null when unreachable.
async function probeServerHealth(serverUrl) {
    const base = String(serverUrl || '').trim().replace(/\/+$/, '');
    if (!base) return null;
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(), 10000);
    try {
        const resp = await fetch(base + '/api/health', { credentials: 'omit', signal: ctl.signal });
        if (!resp.ok) return null;
        return await resp.json().catch(() => null);
    } catch (e) {
        console.warn('[probeServerHealth] failed:', e && e.message ? e.message : e);
        return null;
    } finally {
        clearTimeout(timer);
    }
}

async function startOwnerReachabilityRetry(serverUrl) {
    const result = await retryOwnerReachability({
        serverUrl,
        probe: probeServerHealth,
        sleepFn: sleep,
        onRecovered: async () => {
            try { await loadContacts(); } catch (e) { /* best effort */ }
            try { await loadDashboard(); } catch (e) { /* best effort */ }
        },
    });
    if (result.recovered === false && !result.skipped) {
        // Same single state as the first warning; no second, differently-worded toast.
        console.warn(AUTHORITY_NO_SIGNAL_TEXT, serverUrl);
    }
}

// ===== 23.2-06 (G4): minimal server share link =====
//
// A server share link carries exactly what a client needs to add the server
// as a contact: origin URL, server DID and display name. Fixed token, no
// expiry or revocation in this phase (T-23.2-10 accepted, deferred).
const SERVER_SHARE_PREFIX = 'espejosync://server/';
// 23.10-02 T1: enlace de contacto personal (paralelo al enlace de servidor,
// mismo formato base64url, prefijo distinto para distinguirlo al parsear).
const CONTACT_SHARE_PREFIX = 'espejosync://contacto/';

// 23.10-02 T1/T2: formato de enlace de contacto (base64url, prefijo distinto).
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

function parseServerShareLink(raw) {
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

// 23.10-02 T1: parsea un enlace de contacto espejosync://contacto/<base64url>
// y devuelve {v, role:'Contacto', did, name, server_url, tailcat_addr, tailcat_port}.
export function parseContactLink(raw) {
    const value = String(raw || '').trim();
    if (!value) return null;
    if (value.indexOf(CONTACT_SHARE_PREFIX) === 0) {
        try {
            const parsed = JSON.parse(decodeBase64Url(value.slice(CONTACT_SHARE_PREFIX.length)));
            return parsed && typeof parsed === 'object' ? parsed : null;
        } catch (e) {
            return null;
        }
    }
    return null;
}

function showAddServerModal() {
    const modal = document.getElementById('add-server-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    const input = document.getElementById('add-server-link');
    if (input) input.value = '';
    const err = document.getElementById('add-server-error');
    if (err) { err.textContent = ''; err.classList.add('hidden'); }
    modal.classList.add('active');
    trapFocus(modal);
    if (input) input.focus();
}

async function addServerFromLink() {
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
        health = await probeServerHealth(serverUrl);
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
    const confirmed = await ConfirmationModal.show(confirmMsg, {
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
        const resp = await api('/api/contacts', {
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
        closeModal('add-server-modal');
        if (data.merged) {
            showToast('Servidor ya añadido: solicitud reenviada al servidor', 'info');
        } else if (data.delivery === 'deferred') {
            showToast('Servidor guardado. No hay una dirección alcanzable ahora: la solicitud se enviará cuando el servidor esté accesible.', 'warning');
        } else {
            showToast('Solicitud enviada al servidor: aparecerá como servidor cuando la acepte.', 'success');
        }
        try { await loadContacts(); } catch (e) { /* best effort */ }
        try { await loadDashboard(); } catch (e) { /* best effort */ }
    } catch (e) {
        setError('Error de conexión: ' + e.message);
    }
}

// 23.4 gap: server send toggle in project tab.
async function updateProjectServerToggle(tabId, projectId) {
    const btn = document.getElementById(`pd-btn-send-server-${tabId}`);
    const label = document.getElementById(`pd-send-server-label-${tabId}`);
    if (!btn) return;
    const pid = projectId || (tabStates && tabStates[tabId] && tabStates[tabId].currentProject && tabStates[tabId].currentProject.id);
    if (!pid) { 
        // Try to find projectId from tabId
        const m = tabId && tabId.match(/^project-(\d+)$/);
        const pid2 = m ? parseInt(m[1], 10) : null;
        if (!pid2) { btn.style.display = 'none'; if (label) label.style.display = 'none'; return; }
        projectId = pid2;
    }
    const pid3 = projectId || pid;
    btn.classList.remove('u-js-hidden'); btn.style.display = '';
    if (label) { label.classList.remove('u-js-hidden'); label.style.display = ''; label.textContent = 'Servidor'; }
    // E19-UI/EXTRA3: resolve la relación de alojamiento ANTES de la compuerta
    // de bloqueo. "En servidor" es un hecho del custodio: ni se deshabilita ni
    // pierde su revocación aunque el proyecto esté bloqueado. Solo el envío
    // local se retiene mientras tanto (INV-13).
    let sent = false;
    try {
        const r = await api('/api/remote-projects');
        if (r.ok) {
            const rps = await r.json().catch(() => []) || [];
            sent = rps.some(rp => rp.project_id === pid3 && !rp.revoked_at);
        }
    } catch (e) { /* best effort */ }

    // (Removed auto-discover own-register: creating a tracking row without an
    // actual delivery produced a false-positive "En servidor". Hosting state is
    // only marked after a real register/delivery round-trip.)

    const lockedNow = isProjectLockedState(pid3);
    const blockedSend = lockedNow && !sent;
    btn.classList.toggle('dash-host-server', sent);
    btn.classList.toggle('is-lock-blocked', blockedSend);
    // WR-04: the tab switch needs the canonical class too, and the accent must
    // follow the same lock state as every other send control (EXTRA3) — a hosted
    // switch never paints lilac, and a persisted lock never paints it beside a
    // warning padlock.
    btn.classList.toggle('dash-send-accent', !blockedSend && !sent);
    btn.dataset.locked = blockedSend ? 'true' : 'false';
    btn.setAttribute('aria-disabled', blockedSend ? 'true' : 'false');
    const knob = btn.querySelector('.pd-server-switch-knob');

    if (sent) {
        btn.disabled = false;
        btn.style.opacity = '1';
        btn.style.cursor = 'pointer';
        btn.setAttribute('aria-checked', 'true');
        btn.style.background = '#4caf50';
        if (knob) knob.style.left = '22px';
        btn.title = 'Quitar proyecto del servidor';
        if (label) { label.textContent = 'En servidor'; label.style.color = 'var(--success, #4caf50)'; }
        btn.onclick = () => revokeFromServer(pid3);
        return;
    }

    // EXTRA3: un proyecto bloqueado no ofrece "Enviar a servidor". El motivo
    // visible evita un botón muerto (INV-13) y se retira al desbloquear.
    if (blockedSend) {
        btn.disabled = true;
        btn.style.background = '';
        // EXTRA3: belt-and-braces at the tab switch — no class that can paint
        // lilac may survive the lock, and "En servidor" is never in this path.
        btn.classList.remove('dash-send-accent', 'dash-host-available', 'dash-host-local');
        btn.title = 'Proyecto bloqueado: desbloquéalo para enviarlo al servidor';
        btn.onclick = null;
        if (knob) knob.style.left = '2px';
        if (label) { label.textContent = 'Bloqueado: desbloquea para enviar'; label.style.color = 'var(--text-secondary)'; }
        return;
    }

    let hasServer = false;
    let serverContacts = [];
    try {
        if (!lastContactsCache || !lastContactsCache.length) {
            const r = await api('/api/contacts/');
            if (r.ok) lastContactsCache = await r.json().catch(() => []) || [];
        }
        // Also try fresh fetch to be safe
        try {
            const r2 = await api('/api/contacts/');
            if (r2.ok) {
                const c2 = await r2.json().catch(() => []) || [];
                if (c2.length) lastContactsCache = c2;
            }
        } catch (e) {}
        serverContacts = (lastContactsCache || []).filter(c => c.server_url && String(c.server_url).trim() !== '');
        hasServer = serverContacts.length > 0;
    } catch (e) { /* best effort */ }
    if (!hasServer) {
        btn.classList.remove('u-js-hidden'); btn.style.display = '';
        if (label) { label.classList.remove('u-js-hidden'); label.style.display = ''; label.textContent = 'Servidor'; }
        btn.disabled = true;
        btn.style.opacity = '0.4';
        btn.style.cursor = 'not-allowed';
        btn.setAttribute('aria-checked', 'false');
        btn.style.background = '#9e9e9e';
        const knobNoServer = btn.querySelector('.pd-server-switch-knob');
        if (knobNoServer) knobNoServer.style.left = '2px';
        btn.title = 'Añade primero un servidor en Conexiones';
        btn.onclick = null;
        return;
    }
    btn.disabled = false;
    btn.style.opacity = '1';
    btn.style.cursor = 'pointer';
    btn.setAttribute('aria-checked', 'false');
    // WR-04: no inline background here — let .dash-host-toggle.dash-send-accent
    // paint the unlocked lilac accent. An old inline grey/green would win
    // over the stylesheet rule and leave the switch permanently grey.
    btn.style.background = '';
    if (knob) knob.style.left = '2px';
    btn.title = 'Enviar proyecto a un servidor';
    if (label) { label.textContent = 'Enviar a servidor'; label.style.color = 'var(--text-secondary)'; }
    btn.onclick = () => sendToServer(pid3);
}

function sendToServerFromProjectTab() {
    // Resolve project id from active tab.
    let pid = null;
    try {
        const tab = openTabs.find(t => t.id === activeTabId && t.type === 'project');
        if (tab) pid = tab.projectId;
    } catch (e) {}
    if (pid) sendToServer(pid);
}

async function revokeFromServer(projectId, opts = {}) {
    if (!opts.skipConfirmation) {
        const confirmed = await ConfirmationModal.show('¿Quitar este proyecto del servidor? Se eliminarán los datos del servidor.', {
            title: 'Quitar del servidor',
            confirmText: 'Quitar',
            variant: 'danger',
        });
        if (!confirmed) return;
    }

    // Local revoke first (local-first).
    let serverUrls = [];
    let revokeLocalOK = false;
    try {
        const r = await api('/api/remote-projects/revoke-local', {
            method: 'POST',
            body: JSON.stringify({ project_id: projectId }),
        });
        revokeLocalOK = !!r.ok;
        if (r.ok) {
            const d = await r.json().catch(() => ({}));
            serverUrls = d.server_urls || [];
        }
    } catch (e) { console.warn('revoke-local failed', e); revokeLocalOK = false; }

    // Best-effort notify each server to delete its copy.
    let ownerUrl = '';
    try {
        const nr = await api('/api/network/status');
        if (nr.ok) {
            const nj = await nr.json().catch(() => ({}));
            const lanIp = nj.details && nj.details.lan_ip ? nj.details.lan_ip : (nj.lan_ip || '');
            const port = window.location.port || '9091';
            if (lanIp) ownerUrl = window.location.protocol + '//' + lanIp + ':' + port;
            else ownerUrl = window.location.origin;
        }
    } catch (e) { ownerUrl = window.location.origin; }
    if (!ownerUrl) ownerUrl = window.location.origin;

    let serverRevocationOK = true;
    for (const su of serverUrls) {
        try {
            const serverRevoke = await api(su.replace(/\/$/, '') + '/api/remote-projects/revoke', {
                method: 'POST',
                body: JSON.stringify({ project_id: projectId, owner_url: ownerUrl }),
            });
            if (!serverRevoke.ok) serverRevocationOK = false;
        } catch (e) { console.warn('server revoke notify failed', su, e); serverRevocationOK = false; }
    }

    // D-09/D-19: fusionamos el borrado de la copia alojada en esta misma accion.
    // El propietario emite delete_hosted_copy por /api/projects (sin endpoint
    // ni modal nuevos, INV-18); el hub purga BD+archivos bajo data_root y
    // cancela los cambios en vuelo con pathguard (INV-16).
    let hostedDeleteOK = true;
    try {
        const hostedDelete = await api(`/api/projects?action=delete_hosted_copy&id=${encodeURIComponent(projectId)}`, { method: 'DELETE' });
        hostedDeleteOK = !!hostedDelete.ok;
    } catch (e) { console.warn('hosted-copy delete command failed', e); hostedDeleteOK = false; }

    const revocationOK = revokeLocalOK && serverRevocationOK && hostedDeleteOK;
    if (!opts.silent) {
        if (revocationOK) showToast('Proyecto quitado del servidor', 'success');
        else showToast('No se pudo quitar el proyecto del servidor', 'error');
    }
    try { await loadDashboard(); } catch (e) {}
    try { await loadContacts(); } catch (e) {}
    try {
        const tab = openTabs.find(t => t.type === 'project' && t.projectId === projectId);
        if (tab) updateProjectServerToggle(tab.id, projectId);
    } catch (e) {}
    return revocationOK;
}

function refreshOpenProjectServerToggles() {
    try {
        openTabs.filter(t => t.type === 'project').forEach(t => {
            updateProjectServerToggle(t.id, t.projectId);
        });
    } catch (e) { /* best effort */ }
}

function showServerShareModal() {
    const modal = document.getElementById('server-share-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    const optIn = document.getElementById('server-share-optin');
    const cta = document.getElementById('server-share-generate');
    const output = document.getElementById('server-share-output');
    const copyBtn = document.getElementById('server-share-copy');
    const link = document.getElementById('server-share-link');
    if (optIn) optIn.checked = false;
    if (cta) cta.disabled = true;
    if (output) output.style.display = 'none';
    if (copyBtn) copyBtn.style.display = 'none';
    if (link) link.value = '';
    modal.classList.add('active');
    trapFocus(modal);
}

function toggleServerShareOptIn(checked) {
    const cta = document.getElementById('server-share-generate');
    if (cta) cta.disabled = !checked;
}

async function generateServerShareLink() {
    const optIn = document.getElementById('server-share-optin');
    if (!optIn || !optIn.checked) return;

    let did = '';
    try {
        const ir = await api('/api/identity');
        if (ir.ok) {
            const ij = await ir.json().catch(() => ({}));
            did = ij.user_id || '';
        }
    } catch (e) { /* handled below */ }
    if (!did) {
        showToast('No se pudo leer la identidad del servidor', 'error');
        return;
    }

    let tailcatAddr = '';
    let serverUrl = window.location.origin;
    try {
        const nr = await api('/api/network/status');
        if (nr.ok) {
            const nj = await nr.json().catch(() => ({}));
            tailcatAddr = (nj.details && nj.details.tailcat_addr) || nj.tailcat_addr || '';
            // Use the LAN IP so the link is reachable from other machines.
            // window.location.origin may be localhost, which only works on the
            // same machine.
            const lanIp = nj.lan_ip || (nj.details && nj.details.lan_ip) || '';
            const port = window.location.port || '9091';
            if (lanIp) {
                serverUrl = window.location.protocol + '//' + lanIp + ':' + port;
            }
        }
    } catch (e) { /* optional */ }

    const payload = {
        v: 1,
        role: 'Servidor',
        server_url: serverUrl,
        did,
        name: (currentUser && (currentUser.display_name || currentUser.username)) || 'Servidor',
        tailcat_addr: tailcatAddr,
    };
    const linkValue = SERVER_SHARE_PREFIX + encodeBase64Url(JSON.stringify(payload));
    const link = document.getElementById('server-share-link');
    if (link) link.value = linkValue;
    const output = document.getElementById('server-share-output');
    if (output) output.classList.remove('u-js-hidden'); output.style.display = '';
    const copyBtn = document.getElementById('server-share-copy');
    if (copyBtn) copyBtn.classList.remove('u-js-hidden'); copyBtn.style.display = '';
    const cta = document.getElementById('server-share-generate');
    if (cta) cta.disabled = true;
}

function copyServerShareLink() {
    const input = document.getElementById('server-share-link');
    if (!input || !input.value) return;
    const doClose = () => { setTimeout(() => closeModal('server-share-modal'), 300); };
    // E-3: un solo helper; el toast de éxito espera a que la promesa se resuelva.
    copyToClipboard(input.value)
        .then(() => { showToast('Enlace copiado', 'success'); doClose(); })
        .catch(() => { input.select(); showToast('No se pudo copiar el enlace', 'error'); });
}

// 23.10-02 T1: generar/copiar el enlace de contacto personal desde la tarjeta
// de identidad. Solo se genera tras opt-in del usuario (no se publica la
// dirección sin consentimiento).
function showContactShareModal() {
    const modal = document.getElementById('contact-share-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    const optIn = document.getElementById('contact-share-optin');
    const cta = document.getElementById('contact-share-generate');
    const output = document.getElementById('contact-share-output');
    const copyBtn = document.getElementById('contact-share-copy');
    const link = document.getElementById('contact-share-link');
    if (optIn) optIn.checked = false;
    if (cta) cta.disabled = true;
    if (output) output.style.display = 'none';
    if (copyBtn) copyBtn.style.display = 'none';
    if (link) link.value = '';
    modal.classList.add('active');
    trapFocus(modal);
}

function toggleContactShareOptIn(checked) {
    const cta = document.getElementById('contact-share-generate');
    if (cta) cta.disabled = !checked;
}

async function generateContactLink() {
    const optIn = document.getElementById('contact-share-optin');
    if (!optIn || !optIn.checked) return;

    let did = '';
    let name = '';
    try {
        const ir = await api('/api/identity');
        if (ir.ok) {
            const ij = await ir.json().catch(() => ({}));
            did = ij.user_id || '';
            name = ij.display_name || ij.name || '';
        }
    } catch (e) { /* handled below */ }
    if (!did) {
        showToast('No se pudo leer la identidad', 'error');
        return;
    }

    let tailcatAddr = '';
    let serverUrl = window.location.origin;
    try {
        const nr = await api('/api/network/status');
        if (nr.ok) {
            const nj = await nr.json().catch(() => ({}));
            tailcatAddr = (nj.details && nj.details.tailcat_addr) || nj.tailcat_addr || '';
            // Usa la IP de LAN para que el enlace sea alcanzable desde otros equipos.
            const lanIp = nj.lan_ip || (nj.details && nj.details.lan_ip) || '';
            const port = window.location.port || '9091';
            if (lanIp) {
                serverUrl = window.location.protocol + '//' + lanIp + ':' + port;
            }
        }
    } catch (e) { /* optional */ }

    // Tailcat debe estar activo para que el enlace lleve una dirección alcanzable
    // entre redes distintas. Sin tailcat_addr, el enlace no sirve fuera de LAN.
    if (!tailcatAddr) {
        showToast('Activa Tailcat antes de generar el enlace de contacto', 'error');
        return;
    }

    // tailcat_port: puerto real al que sirve el servidor HTTP de esta app
    // (el túnel tailcat reenvía a este mismo puerto).
    const tailcatPort = window.location.port || '9091';

    const payload = {
        v: 1,
        role: 'Contacto',
        did,
        name,
        server_url: serverUrl,
        tailcat_addr: tailcatAddr,
        tailcat_port: tailcatPort,
    };
    const linkValue = CONTACT_SHARE_PREFIX + encodeBase64Url(JSON.stringify(payload));
    const link = document.getElementById('contact-share-link');
    if (link) link.value = linkValue;
    const output = document.getElementById('contact-share-output');
    if (output) output.classList.remove('u-js-hidden'); output.style.display = '';
    const copyBtn = document.getElementById('contact-share-copy');
    if (copyBtn) copyBtn.classList.remove('u-js-hidden'); copyBtn.style.display = '';
    const cta = document.getElementById('contact-share-generate');
    if (cta) cta.disabled = true;
}

function copyContactLink() {
    const input = document.getElementById('contact-share-link');
    if (!input || !input.value) return;
    const doClose = () => { setTimeout(() => closeModal('contact-share-modal'), 300); };
    copyToClipboard(input.value)
        .then(() => { showToast('Enlace de contacto copiado', 'success'); doClose(); })
        .catch(() => { input.select(); showToast('No se pudo copiar el enlace', 'error'); });
}

function formatBytes(bytes) {
    if (bytes === 0) return '0 B';
    const k = 1024, sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i];
}

function renderEmptyState(options = {}) {
    // 22.10-05: optional `hint` renders a secondary explanatory line under
    // the message (used by the alerts panel quiet states). Absent by default,
    // so every existing call site renders exactly as before.
    const { message = 'No hay datos', hint = '', icon = '', action = null, colspan = null } = options;
    let html = '<div class="empty-state">';
    if (icon) html += `<span class="empty-state-icon">${icon}</span>`;
    html += `<span>${message}</span>`;
    if (hint) html += `<span class="empty-state-hint" style="font-size:var(--fs-sm);font-style:normal;opacity:0.85;max-width:420px;">${hint}</span>`;
    if (action) {
        const cls = action.variant === 'primary' ? 'btn btn-primary' : 'btn btn-outline';
        html += `<span class="empty-state-action"><button class="${cls}" onclick="${action.onclick}">${action.text}</button></span>`;
    }
    html += '</div>';
    if (colspan) return `<tr><td colspan="${colspan}">${html}</td></tr>`;
    return html;
}

function renderSkeletonTable(rows = 5, cols = 4) {
    let html = '';
    for (let r = 0; r < rows; r++) {
        html += '<tr class="skeleton-table-row">';
        for (let c = 0; c < cols; c++) {
            html += `<td><div class="skeleton skeleton-text" style="width:${60 + Math.random() * 30}%"></div></td>`;
        }
        html += '</tr>';
    }
    return html;
}
function renderSkeletonCards(count = 3) {
    let html = '';
    for (let i = 0; i < count; i++) {
        html += '<div class="dash-card skeleton-card"><div class="skeleton skeleton-text" style="width:70%;height:1.2rem;margin-bottom:var(--space-3);"></div><div class="skeleton skeleton-text" style="width:90%"></div><div class="skeleton skeleton-text" style="width:50%"></div></div>';
    }
    return html;
}
function renderSkeletonList(items = 5) {
    let html = '';
    for (let i = 0; i < items; i++) {
        html += '<div style="padding:var(--space-3) var(--space-4);border-bottom:1px solid var(--border)"><div class="skeleton skeleton-text" style="width:80%"></div><div class="skeleton skeleton-text" style="width:50%"></div></div>';
    }
    return html;
}

// Dashboard
async function loadDashboard() {
    // 23.1-02 (D-04): vista adaptativa — en modo servidor el panel de gestión
    // se carga junto al dashboard normal (que queda oculto) con sus estados.
    if (serverMode) loadServerDashboard();
    try {
        const [projectsRes, peersRes, activityRes, remoteProjectsRes, peerContactsRes] = await Promise.all([
            api('/api/projects'),
            api('/api/network/peers'),
            api('/api/activity?limit=20'),
            api('/api/remote-projects'),
            // 22.11-05 (D-16): contacts for the LAN peer DID auto-cross below.
            api('/api/contacts'),
        ]);
        const projects = await projectsRes.json().catch(() => []) || [];
        // EXTRA3: espejo del estado de lock para hidratar badges e iconos
        // justo después de una decisión, sin esperar al próximo poll.
        dashboardProjectsCache = Array.isArray(projects) ? projects : [];
        const peers = await peersRes.json().catch(() => []) || [];
        const activityData = await activityRes.json().catch(() => ({ activities: [], unread: 0 })) || {};
        const remoteProjects = await remoteProjectsRes.json().catch(() => []) || [];
        let peerContacts = [];
        try {
            if (peerContactsRes && peerContactsRes.ok) peerContacts = await peerContactsRes.json().catch(() => []) || [];
        } catch (e) { /* without contacts every DID peer reads as addable */ }
        // 23.4: keep lastContactsCache in sync so "Enviar a servidor" button
        // reflects persisted server contacts even after a page refresh.
        if (peerContactsRes && peerContactsRes.ok) lastContactsCache = peerContacts || [];

        const greeting = document.getElementById('dash-greeting');
        if (greeting) {
            const name = currentUser ? (currentUser.display_name || currentUser.username) : '';
            const greetingText = greeting.querySelector('.dash-greeting-text');
            if (greetingText) {
                greetingText.textContent = name ? `Bienvenido, ${name}` : 'Bienvenido';
            } else {
                greeting.textContent = name ? `Bienvenido, ${name}` : 'Bienvenido';
            }
        }

        // 22.11-04 (D-03): the readiness banner is gone — readiness state
        // lives in the Conexión tab panel (#readiness-panel, loadReadiness)
        // and the connected state in the +Nuevo menu. No dashboard fetch.

        // 23.4 fix: hosted rows created by owner for "sent to server" tracking
        // must NOT appear as "remote joined projects" cards.
        const ownerProjectIdSet = new Set((projects || []).filter(p => isOwnedByMe(p)).map(p => p.id));
        const remoteJoinedProjects = (remoteProjects || []).filter(rp => !ownerProjectIdSet.has(rp.project_id));

        const totalProjects = projects.length + remoteJoinedProjects.length;
        document.getElementById('stat-projects').textContent = totalProjects;
        document.getElementById('stat-peers').textContent = peers.length;
        // 22-04 + 22.8-GAPS G1: la carga de actividad del dashboard es la unica
        // fuente del badge no leido (la ruta de contador dedicada se elimino en
        // 22-03); la unica superficie de alertas es el panel flotante
        // (#alerts-panel), la columna #notification-widget ya no existe.
        updateActivityBadge(activityData.unread || 0);

        const projContainer = document.getElementById('dash-projects');
        // 23.17-P5: preserve expanded details across the 10s poll repaint.
        const projectDetails = captureDashboardDetails(projContainer);

        if (projects.length === 0 && remoteJoinedProjects.length === 0) {
            projContainer.innerHTML = renderEmptyState({ message: 'Sin proyectos todavía', hint: 'Crea un proyecto local o únete a uno remoto con un token de invitación.', action: { variant: 'primary', onclick: 'showCreateProjectModal()', text: 'Nuevo proyecto' } });
        } else {
            const ownProjectsHtml = projects.map(p => {
                const date = new Date(p.created_at).toLocaleDateString('es-ES', { day: '2-digit', month: 'short', year: 'numeric' });
                const pendingCount = p.pending_count || 0;
                // Hydrate the persisted lock state (D-14/BL-01): projects.locked_until_synced
                // is now selected by ListProjects and scanned into p.LockedUntilSynced.
                const isLocked = p.locked_until_synced || p.LockedUntilSynced;
                const lockAria = isLocked ? 'true' : 'false';
                const lockTitle = isLocked ? 'Desbloquear proyecto' : 'Bloquear proyecto';
                // EXTRA3: el icono de bloqueo lleva la clase que el tema pinta
                // en lila; el botón de envío pierde su realce mientras bloqueado.
                const lockClass = isLocked ? 'btn-secondary dash-lock-locked is-locked' : 'btn-outline';
                // Etiqueta de rol: propio (badge en cada pastilla, D-01)
                const roleBadge = `<span class="badge badge-info dash-role-badge">propio</span>`;
                // El bloqueo del propietario debe verse en el dashboard, no solo
                // cambiar el color del candado (los pushes llegan como 423).
                const lockBadge = isLocked
                    ? `<span class="dash-lock-badge-slot" data-lock-badge="${p.id}"><span class="badge badge-warning dash-lock-badge" title="Los colaboradores no pueden enviar cambios hasta que sincronices">Bloqueado</span></span>`
                    : `<span class="dash-lock-badge-slot" data-lock-badge="${p.id}"></span>`;
                // 23.4: "Enviar a servidor" pill — unify with project tab toggle
                // D-08 metadata strings (e.g. "share_id:99|origen:...") are not real
                // hosting relationships; base the decision on real server URLs only.
                const hasServerContactsDash = (lastContactsCache || []).some(c => {
                    const su = String(c && c.server_url ? c.server_url : '').trim();
                    return su !== '' && /:\/\//.test(su);
                });
                const isSentToServerDash = (remoteProjects || []).some(rp => rp.project_id === p.id && !rp.revoked_at);
                // E19-UI/EXTRA3: "En servidor" es un hecho del custodio, no un
                // envío local: se decide ANTES del bloqueo para que un proyecto
                // alojado siga ofreciendo "En servidor" y su revocación.
                const serverToggleBtn = hasServerContactsDash
                    ? (isSentToServerDash
                        ? `<button class="btn btn-success btn-sm dash-host-toggle dash-host-available dash-host-server" data-send-server-project="${p.id}" onclick="event.stopPropagation(); revokeFromServer(${p.id})" title="Proyecto en servidor: clic para pasarlo a local" aria-label="En servidor">En servidor</button>`
                        : isLocked
                            // EXTRA3/INV-13: bloqueado = botón deshabilitado con motivo visible.
                            ? `<button class="btn btn-outline btn-sm dash-host-toggle dash-icon-btn is-lock-blocked" data-send-server-project="${p.id}" data-locked="true" disabled aria-disabled="true" title="Proyecto bloqueado: desbloquéalo para enviarlo al servidor" aria-label="Envío a servidor bloqueado">☁</button>`
                            : `<button class="btn btn-outline btn-sm dash-host-toggle dash-host-available dash-host-local dash-icon-btn dash-send-accent" data-send-server-project="${p.id}" onclick="event.stopPropagation(); sendToServer(${p.id})" title="Servidor disponible: clic para alojar este proyecto" aria-label="Enviar a servidor">☁</button>`)
                    : '';
                return `<div class="dash-card project-card" data-role="owner" data-project-id="${p.id}" data-locked="${isLocked ? 'true' : 'false'}" onclick="openProjectTab(${p.id}, '${p.name.replace(/'/g, "\\'")}')">
                    <div class="dash-card-head">
                        <div class="dash-card-head-main">
                            <div class="dash-card-identity">
                                <span class="dash-card-name" title="${escapeHtml(p.name)}">${escapeHtml(p.name)}</span>
                                ${roleBadge}
                                ${lockBadge}
                                ${serverToggleBtn}
                            </div>
                            <div class="dash-card-status">
                                <span class="conn-presence" id="conn-presence-owner-${p.id}"></span>
                                <span id="conn-progress-owner-${p.id}">Sin actividad</span>
                            </div>
                        </div>
                        <div class="dash-card-actions">
                            <button class="btn btn-primary btn-sm dash-icon-btn" data-force-sync="${p.id}" onclick="event.stopPropagation(); forceSyncProject(${p.id})" title="Forzar envío" aria-label="Forzar envío">📤</button>
                            ${p.storage_path ? `<button class="btn btn-secondary btn-sm dash-icon-btn" onclick="event.stopPropagation(); openProjectFolder(${p.id})" title="Abrir carpeta" aria-label="Abrir carpeta">📁</button>` : ''}
                            <button class="btn ${lockClass} btn-sm dash-icon-btn" data-lock-project="${p.id}" role="switch" aria-checked="${lockAria}" onclick="event.stopPropagation(); lockProject(${p.id}, this)" title="${lockTitle}" aria-label="${lockTitle}">🔒</button>
                            <button class="dash-cambios-btn dash-changes-control ${pendingCount > 0 ? 'has-changes' : ''}" data-cambios-btn="${p.id}" data-cambios-role="owner" onclick="event.stopPropagation(); openChangesModal(${p.id}, 'owner')" title="${pendingCount > 0 ? `Revisar ${pendingCount} cambio${pendingCount === 1 ? '' : 's'}` : 'Sin cambios pendientes'}" aria-label="${pendingCount > 0 ? `Cambios pendientes: ${pendingCount}` : 'Sin cambios pendientes'}">
                                <span class="progress-ring" id="conn-bar-owner-${p.id}" aria-hidden="true"></span>
                                <span class="dash-changes-core">${pendingCount > 0 ? pendingCount : ''}</span>
                            </button>
                        </div>
                    </div>
                </div>`;
            }).join('');

            const remoteProjectsHtml = remoteJoinedProjects.map(rp => {
                const lockBanner = rp.locked_until_synced
                    ? `<div class="lock-banner" style="background:var(--warning);color:var(--warning-text);padding:var(--space-2) var(--space-3);border-radius:var(--radius-md);margin-bottom:var(--space-3);display:flex;align-items:center;gap:var(--space-2);">
                        <span>🔒</span>
                        <strong>Proyecto bloqueado por el propietario</strong> — debes sincronizar para continuar.
                        <button class="btn btn-primary btn-sm ml-auto" onclick="event.stopPropagation(); pullRemoteChanges(${rp.id})">Sincronizar ahora</button>
                      </div>`
                    : '';
                // 22.6-B3: a card with an empty title was the "mystery project"
                // complaint — only the IP was visible, so the row could not be told
                // apart from a leftover. Name it by its own id while the owner has
                // not told us the real name; the next sync fills it in.
                const rpName = (rp.project_name || '').trim();
                const rpTitle = rpName || `Proyecto remoto #${rp.project_id}`;
                // Etiqueta de rol: remoto (badge en cada pastilla, D-01)
                const roleBadge = `<span class="badge badge-secondary dash-role-badge">remoto</span>`;
                // 22.12-11 (task 3): incoming-changes badge on remote cards,
                // same surface the owner gets for pending_count (payload now
                // carries incoming_count from ListRemoteProjects).
                const incomingCount = rp.incoming_count || 0;
                const canSync = rp.local_path && !rp.revoked_at;
                const metaParts = [rp.server_url || '', rp.revoked_at ? 'Revocado' : '', rpName ? '' : 'sin nombre'].filter(Boolean);
                return `<div class="dash-card project-card" data-role="remote" data-project-id="${rp.id}" data-remote-id="${rp.id}" onclick="openRemoteProjectFolder(${rp.id})">
                    ${lockBanner}
                    <div class="dash-card-head">
                        <div class="dash-card-head-main">
                            <div class="dash-card-identity">
                                <span class="dash-card-name" title="${escapeHtml(rpTitle)}">${escapeHtml(rpTitle)}</span>
                                ${roleBadge}
                            </div>
                            <div class="dash-card-status">
                                <span class="conn-presence" id="conn-presence-remote-${rp.id}"></span>
                                <span id="conn-progress-remote-${rp.id}">Sin actividad</span>
                            </div>
                        </div>
                        <div class="dash-card-actions">
                            ${canSync ? `<button class="btn btn-primary btn-sm dash-icon-btn" onclick="event.stopPropagation(); pushRemoteChanges(${rp.id})" title="Enviar cambios" aria-label="Enviar cambios">📤</button>` : ''}
                            ${canSync ? `<button class="btn btn-secondary btn-sm dash-icon-btn" onclick="event.stopPropagation(); pullRemoteChanges(${rp.id})" title="Recibir cambios" aria-label="Recibir cambios">📥</button>` : ''}
                            ${canSync ? `<button class="btn btn-secondary btn-sm dash-icon-btn" onclick="event.stopPropagation(); showBackupWindow(${rp.id})" title="Copias de seguridad" aria-label="Copias de seguridad">💾</button>` : ''}
                            <button class="btn btn-secondary btn-sm dash-icon-btn" onclick="event.stopPropagation(); changeRemoteLocation(${rp.id}, '${(rp.local_path || '').replace(/'/g, "\\'")}')" title="Cambiar ubicación" aria-label="Cambiar ubicación">📁</button>
                            <span class="dash-action-sep" aria-hidden="true"></span>
                            <button class="btn btn-danger btn-sm dash-icon-btn" onclick="event.stopPropagation(); removeRemoteProject(${rp.id})" title="Quitar proyecto remoto" aria-label="Quitar proyecto remoto">✗</button>
                            <button class="dash-cambios-btn dash-changes-control ${incomingCount > 0 ? 'has-changes' : ''}" data-cambios-btn="${rp.id}" data-cambios-role="remote" onclick="event.stopPropagation(); openRemoteChangesModal(${rp.id})" title="${incomingCount > 0 ? `Revisar ${incomingCount} cambio${incomingCount === 1 ? '' : 's'} entrante${incomingCount === 1 ? '' : 's'}` : 'Sin cambios entrantes'}" aria-label="${incomingCount > 0 ? `Cambios entrantes: ${incomingCount}` : 'Sin cambios entrantes'}">
                                <span class="progress-ring" id="conn-bar-remote-${rp.id}" aria-hidden="true"></span>
                                <span class="dash-changes-core">${incomingCount > 0 ? incomingCount : ''}</span>
                            </button>
                        </div>
                    </div>
                    <div class="dash-card-submeta">${escapeHtml(metaParts.join(' · '))}</div>
                </div>`;
            }).join('');

            projContainer.innerHTML = ownProjectsHtml + remoteProjectsHtml;

            // Render connection blocks for remote projects (network status)
            renderConnectionBlocks(remoteJoinedProjects);
        }
        restoreDashboardDetails(projContainer, projectDetails);

        // WR-03: hydrate the mutually-exclusive lock accent on EVERY repaint,
        // not only after a lock/unlock round trip. The unlocked template now
        // emits dash-send-accent, and this keeps it honest for persisted locks
        // on the very first render (EXTRA3 / INV-13).
        dashboardProjectsCache.forEach(p => syncLockedUi(p.id, isProjectLockedState(p.id)));

        const peersContainer = document.getElementById('dash-peers');
        const peersStat = document.getElementById('stat-peers');
        // F-UAT-02 (owner amendment 2026-10-12): the Conexiones column hosts
        // BOTH groups — per-contact connection cards (shared projects both
        // ways + invite) and the LAN peers — in one column, no separate
        // Mis conexiones section.
        // 22.12-02 (D-17): LAN→card fusion. A peer whose DID matches a
        // contact folds INTO that contact's connection card (built below) —
        // one person is never two identities (peer + contact). Only
        // unmatched peers render here, as lean rows with no duplicate
        // identity. Address-less DID rows join their peer by DID and show
        // the LAN address in the card (D-10).
        // 22.12-09 (G-22.12-1-3): strict DID equality first, IP-match
        // fallback when either side is DID-less (mid-session identity).
        // peersByDid keeps DID-keyed matches for the card paint;
        // peerByContactId covers fallback matches against DID-less
        // contacts. Differing non-empty DIDs never fuse.
        const peersByDid = new Map();
        const peerByContactId = new Map();
        const unmatchedPeers = (peers || []).filter(p => {
            const match = (peerContacts || []).find(c => lanPeerFusesIntoContact(p, c));
            if (!match) return true;
            if (match.did) peersByDid.set(match.did, p);
            peerByContactId.set(match.id, p);
            return false;
        });
        let peersHtml = '';
        if (unmatchedPeers.length === 0 && peers.length === 0) {
            peersHtml = renderEmptyState({ message: 'No hay otros PCs detectados en la red.', hint: 'Asegúrate de que los otros equipos estén encendidos y en la misma red local.' });
        } else {
            peersHtml = unmatchedPeers.map(p => {
                const lastSeen = new Date(p.last_seen).toLocaleTimeString('es-ES');
                const host = (p.hostname || p.ip).replace(/'/g, "\\'");
                // 22.11-05 (D-16, F-22.11-03): the LAN peer row offers
                // "añadir como contacto" with DID auto-cross against
                // contacts.did (plan-03 peer feed). DID-less peers keep only
                // Compartir; an already-known DID reads as En contactos.
                const peerDid = p.did || '';
                // 22.12-09: same fusion predicate as the lean-row filter —
                // an IP-matched peer reads as En contactos even when one
                // side is DID-less.
                const knownContact = (peerContacts || []).find(c => lanPeerFusesIntoContact(p, c)) || null;
                const peerAction = !peerDid ? '' : knownContact
                    ? '<span class="text-secondary" style="font-size:var(--fs-xs);white-space:nowrap;">En contactos ✓</span>'
                    : `<button class="btn btn-secondary btn-sm" data-peer-did="${escapeHtml(peerDid)}" data-peer-name="${escapeHtml(p.hostname || p.ip)}" onclick="addPeerAsContact(this)" title="Agregar este PC a tus contactos">Añadir contacto</button>`;
                const peerActionBtn = !peerDid ? '' : knownContact
                    ? '<span class="text-secondary" style="font-size:var(--fs-xs);white-space:nowrap;">En contactos ✓</span>'
                    : `<button class="btn btn-secondary btn-sm" data-peer-did="${escapeHtml(peerDid)}" data-peer-name="${escapeHtml(p.hostname || p.ip)}" onclick="addPeerAsContact(this)" title="Añadir este PC a tus contactos">Añadir contacto</button>`;
                return `<div class="dash-card dash-peer-lean">
                    <div class="dash-card-head">
                        <div class="dash-card-head-main">
                            <div class="dash-card-identity">
                                <span class="dash-card-name" style="font-weight:600;" title="${escapeHtml(p.hostname || p.ip)}">${escapeHtml(p.hostname || p.ip)}</span>
                                <span class="text-secondary" style="font-size:var(--fs-xs);white-space:nowrap;">${escapeHtml(p.ip)}:${p.port}</span>
                            </div>
                            <div class="dash-card-status">
                                <span>v${escapeHtml(p.version || '?')}</span>
                                <span>Visto: ${escapeHtml(lastSeen)}</span>
                            </div>
                        </div>
                        <div class="dash-card-actions">
                            <button class="btn btn-primary btn-sm dash-icon-btn" onclick="showShareModal('${p.ip}', ${p.port || 0}, '${host}')" title="Compartir proyecto con este PC" aria-label="Compartir proyecto">✉</button>
                            ${peerActionBtn}
                        </div>
                    </div>
                </div>`;
            }).join('');
        }

        // F-UAT-03: per-contact cards make the view bilateral — a
        // collaborator without own projects also sees the shared projects.
        const contactsHtml = await buildConnectionsCards(peerContacts, peersByDid, peerByContactId);
        const groupTitle = (show, label) =>
            show ? `<div class="dash-column-group-title">${label}</div>` : '';
        const contactsCount = contactsHtml ? (peerContacts || lastContactsCache || []).length : 0;
        // 23.17-P5: skip the whole container rebuild while the user is typing
        // a contact name; otherwise focus and the typed value vanish on the
        // next poll. Details stay open through the capture/restore below.
        if (!hasActiveInlineEdit(peersContainer)) {
            const peerDetails = captureDashboardDetails(peersContainer);
            if (!contactsHtml) {
                peersContainer.innerHTML = peersHtml;
            } else if (!unmatchedPeers.length) {
                peersContainer.innerHTML = contactsHtml;
            } else {
                peersContainer.innerHTML =
                    groupTitle(true, 'Personas') + contactsHtml +
                    groupTitle(true, 'En la red') + peersHtml;
            }
            restoreDashboardDetails(peersContainer, peerDetails);
            bindConnectionsCards(peersContainer);
            restoreContactExtraStates(peersContainer);
        }
        // G-22.12-3-3: count each contact once — peers already fused into a
        // contact card (unmatchedPeers excludes them) must not be re-added,
        // else a contact whose machine is also a LAN peer reads "2".
        if (peersStat) peersStat.textContent = String(contactsCount + unmatchedPeers.length);
        // The column assembly above wipes previously injected pending nodes.
        renderPendingSharesInConexiones(pendingSharesStore.state);
        renderPendingProjectShares(pendingSharesStore.state);

        await loadRemoteProjects();
        await loadIncomingShares();
    } catch (e) { console.error('Dashboard error:', e); }
}

// 22.11-05 (D-16) is SUPERSEDED by F-UAT-02 (owner amendment 2026-10-12):
// the hub no longer lives in the contact dropdown alone and there is no
// separate Mis conexiones section — the per-contact connection cards are
// MERGED into the Conexiones dashboard column next to the LAN peers
// (buildConnectionsCards + bindConnectionsCards below).

// F-UAT-02 (owner amendment 2026-10-12): no separate section — the
// per-contact connection cards render INSIDE the Conexiones dashboard
// column (loadDashboard assembles contacts + LAN peers). One card per
// CONTACT (not per connection row): identity info (renderContactHub), the
// projects shared with that contact in BOTH directions
// (renderSharedProjects, which is what makes the view bilateral for
// collaborators — F-UAT-03), and invite buttons for own projects where the
// contact is not a member yet (same /api/projects/connections targets the
// dropdown uses). Pending Accept/Reject rows live in the Conexiones column
// (renderPendingSharesInConexiones); the retired config-card dropdown
// (22.12-02 D-18) no longer hosts a per-contact copy.
// 22.12-02 (D-17): `peersByDid` carries the LAN peers matched to these
// contacts by DID — Compartir plus the En-la-red address live inside the
// matching card, never as a second identity row.
// 22.12-09: `peerByContactId` carries fallback matches against DID-less
// contacts (IP bridge), looked up after the DID map.
// 23.19-10 (Task 2): el desplegable de contacto permanece abierto tras una
// recarga. El estado vive en localStorage y se restaura después de cada render.
const CONTACT_EXTRA_KEY = 'espejosync_contact_extra_open_';

function toggleContactExtra(id, button) {
    const el = document.getElementById('contact-extra-' + id);
    if (!el) return;
    el.hidden = !el.hidden;
    const open = !el.hidden;
    try { localStorage.setItem(CONTACT_EXTRA_KEY + id, open ? '1' : '0'); } catch (e) { /* private mode */ }
    button.textContent = open ? '▾' : '▸';
    button.setAttribute('aria-expanded', open ? 'true' : 'false');
}
// Inline onclick only sees globals; app.js is an ES module, so publish it.
window.toggleContactExtra = toggleContactExtra;

function restoreContactExtraStates(root) {
    if (!root) return;
    root.querySelectorAll('[id^="contact-extra-"]').forEach(el => {
        const id = el.id.slice('contact-extra-'.length);
        let open = false;
        try { open = localStorage.getItem(CONTACT_EXTRA_KEY + id) === '1'; } catch (e) { /* private mode */ }
        el.hidden = !open;
        const button = el.parentElement?.querySelector(`[onclick*="toggleContactExtra('${id}'"]`);
        if (button) {
            button.textContent = open ? '▾' : '▸';
            button.setAttribute('aria-expanded', open ? 'true' : 'false');
        }
    });
}

async function buildConnectionsCards(contacts, peersByDid, peerByContactId) {
    const list = (contacts && contacts.length) ? contacts : (lastContactsCache || []);
    if (!list.length) return '';

    // One shared fetch: connection rows (origins/targets/last activity) keyed
    // by user_id. Falls back to the cache loadContacts populated.
    let connByUser = lastConnectionsCache;
    try {
        const resp = await api('/api/projects/connections');
        if (resp.ok) {
            const conns = await resp.json().catch(() => []);
            const m = new Map();
            (conns || []).forEach(cn => m.set(cn.user_id, cn));
            connByUser = m;
            // 22.12-02 (D-05): the hub union reads this cache on both
            // sides — the dashboard paint refreshes it like loadContacts.
            lastConnectionsCache = m;
        }
    } catch (e) { /* cards still render shared projects without it */ }

    // 23.19-09: fetch shared projects for every contact FIRST, then build the
    // pure view models once with the real payload. This column is rendered for
    // collaborators too (not only owners/servidor), so the same DID/tailcat
    // grouping and hostedCount must feed both the card and the dropdown.
    // One failing contact must not sink the column.
    const sharedByContactId = new Map();
    await Promise.all(list.map(async c => {
        let shared = { their_projects_where_i_collaborate: [], my_projects_where_they_collaborate: [] };
        try {
            const r = await api('/api/contacts/' + c.id + '/shared-projects');
            if (r.ok) shared = await r.json().catch(() => shared) || shared;
        } catch (e) { /* a failing contact must not sink the column */ }
        sharedByContactId.set(c.id, shared);
    }));

    const viewModels = buildConnectionsViewModel({
        contacts: list,
        sharedByContactId,
        connectionsByUserId: connByUser,
        peersByDid,
        peerByContactId,
        nameFor: displayContactName,
    });
    const vmById = new Map(viewModels.map(m => [m.id, m]));

    const cards = list.map(c => {
        const vm = vmById.get(c.id);
        const shared = sharedByContactId.get(c.id);
        const model = vm || buildConnectionCardModel(c, shared, connByUser.get(c.id), undefined, displayContactName);
        // 22.12-02 (D-06): same name guard as the config card — never a
        // bare operator/collab id on either side.
        const displayName = escapeHtml(model.displayName);
        // 22.12-02 (D-17/D-10): the LAN peer matched by DID joins this
        // card — En-la-red address display lives here. A peer without
        // contact stays a lean row (built by loadDashboard).
        let lanHtml = '';
        const lanPeer = model.peer;
        if (lanPeer) {
            const lanHost = ((lanPeer.hostname || lanPeer.ip) || '').replace(/'/g, "\\'");
            const lanSeen = lanPeer.last_seen ? new Date(lanPeer.last_seen).toLocaleTimeString('es-ES') : '';
            lanHtml = `<div class="contact-lan-row"><span class="label">En la red:</span> ${escapeHtml(lanPeer.hostname || lanPeer.ip || '')}`
                + `<span class="text-secondary text-xs"> ${escapeHtml(lanPeer.ip || '')}${lanPeer.port ? ':' + lanPeer.port : ''}${lanSeen ? ' · ' + escapeHtml(lanSeen) : ''}</span>`
                + ' <span class="text-secondary text-xs">En contactos ✓</span></div>';
        }
        // 22.12-15 (G-22.12-2-7): single unified LAN card action replaces the
        // coexisting Invitar + Compartir proyecto buttons — one affordance,
        // project picker preserved per D-08, fallback-capable submit path.
        // 23.10: a server contact is a hosting node, not a person. It never
        // gets the "Invitar" affordance; the badge says what it is.
        const isServerContactCard = (c.kind || '') === 'server';
        const serverBadge = isServerContactCard
            ? '<span class="badge badge-info dash-role-badge">Servidor</span>'
            : '';
        const primaryAction = isServerContactCard
            ? ''
            : buildLanCardAction(c, lanPeer);
        // 23.9: a pending outgoing contact request paints its waiting state on
        // the card, so the requester sees the handshake in flight instead of a
        // dead "Invitar" button or a misleading "sin verificar" chip.
        const outgoingReq = c.did ? outgoingRequestForDid(pendingSharesStore.state, c.did) : null;
        const inviteStateHtml = outgoingReq
            ? '<div class="contact-hub-row"><span class="label">Solicitud:</span> enviada — esperando que el contacto la acepte</div>'
            : '';
        const activity = formatContactActivity(c.last_seen);
        return `
            <div class="dash-card connection-card" data-contact-id="${c.id}">
                <div class="dash-card-head connection-card-title">
                    <div class="dash-card-head-main">
                        <div class="dash-card-identity">
                            <input type="text" class="contact-name-input" value="${displayName}" readonly data-original="${displayName}" title="${displayName}" style="min-width:0;max-width:180px;border:none;padding:0;font-weight:600;background:transparent;" />
                            ${serverBadge}
                        </div>
                        <div class="dash-card-status">
                            <span style="color:${activity.active ? 'var(--success)' : 'var(--text-secondary)'};">${escapeHtml(activity.text)}</span>
                        </div>
                    </div>
                    <div class="dash-card-actions">
                        ${primaryAction}
                        <button class="btn btn-secondary btn-sm dash-icon-btn contact-alerts-btn" id="contact-alerts-trigger-${c.id}" onclick="event.stopPropagation();openContactAlerts(${c.remote_user_id}, this)" title="Ver actividad de este contacto" aria-label="Ver actividad">🔔</button>
                        <button class="btn btn-secondary btn-sm dash-icon-btn contact-edit-btn" onclick="editContactName(${c.id}, this)" title="Editar nombre" aria-label="Editar nombre">✏</button>
                        <button class="btn btn-secondary btn-sm dash-icon-btn" onclick="event.stopPropagation();toggleContactExtra('${c.id}', this);" title="Más información" aria-label="Más información" aria-expanded="false">▸</button>
                    </div>
                </div>
                <div id="contact-extra-${c.id}" hidden class="dash-card-submeta" style="margin-top:4px;">
                    ${renderContactHub(c, shared)}
                    ${lanHtml}
                    ${inviteStateHtml ? `<div style="margin-top:4px;">${inviteStateHtml}</div>` : ''}
                </div>
                <div class="contact-save-btns hidden" style="margin-top:6px;display:flex;gap:4px;">
                    <button class="btn btn-primary btn-sm" onclick="saveContactName(${c.id}, this)">Guardar</button>
                    <button class="btn btn-secondary btn-sm" onclick="cancelContactEdit(${c.id}, this)">Cancelar</button>
                </div>
            </div>
        `;
    });

    return cards.join('');
}

// Bind Desvincularse + invite buttons on the freshly painted column.
function bindConnectionsCards(container) {
    if (!container) return;
    container.querySelectorAll('.connection-card').forEach(card => {
        const id = parseInt(card.dataset.contactId, 10);
        if (id) bindLeaveSharedProjectButtons(card, id);
    });
    // 22.12-02 (D-08): one general person-invite per card — the picker
    // (no default selection) precedes the member/invite modal.
    container.querySelectorAll('[data-action="invite-general"]').forEach(btn => {
        btn.addEventListener('click', (e) => {
            openGeneralInvite(parseInt(e.currentTarget.dataset.contactId, 10));
        });
    });
}

// Espera a que currentProject sea el proyecto pedido. Da techo: si la carga
// falla, mejor devolver el control que dejar el botón colgado sin feedback.
function waitForProject(projectId) {
    const target = String(projectId);
    return new Promise(resolve => {
        if (currentProject && String(currentProject.id) === target) return resolve();
        let waited = 0;
        const iv = setInterval(() => {
            if ((currentProject && String(currentProject.id) === target) || waited >= 3000) {
                clearInterval(iv);
                resolve();
            }
            waited += 100;
        }, 100);
    });
}

// 22.11-05 (D-16, F-22.11-03): add a LAN peer as contact. DID auto-cross
// first (a contact with this DID may have appeared since the dashboard
// painted); otherwise the shared DID-dialog path (crypto confirmation +
// duplicate-merge, never hand-rolled here). The bare peer DID carries no
// name, so the hostname suggests the display name and name-match stays a
// fallback-only suggestion, never the key.
async function addPeerAsContact(btn) {
    const did = btn && btn.dataset ? (btn.dataset.peerDid || '') : '';
    const hostname = btn && btn.dataset ? (btn.dataset.peerName || '') : '';
    if (!did) return;
    if (btn) btn.disabled = true;
    try {
        const resp = await api('/api/contacts');
        const contacts = resp.ok ? await resp.json().catch(() => []) : [];
        const existing = (contacts || []).find(c => c.did && c.did === did);
        if (existing) {
            showToast(`Ya es contacto: ${existing.display_name || existing.username || 'contacto'}`, 'info');
            await loadDashboard();
            return;
        }
        const result = await submitDidContact({
            did,
            displayName: hostname,
            existingContacts: contacts || [],
            createContact: (payload) => contactsApi.create(payload.remote_user_id, payload.display_name, payload.tailcat_addr, payload.did),
            updateContactName: (id, name) => contactsApi.update(id, name),
            inviteContact: async (created) => {
                if (created && created.id) {
                    try { await inviteContact(created.id); } catch (e) { /* best effort */ }
                }
            },
        });
        if (result.outcome === 'invalid') {
            showToast(result.message, 'error');
            return;
        }
        showToast(
            result.outcome === 'duplicate-merged' ? result.message : `Contacto agregado: ${hostname || 'nuevo contacto'}`,
            result.outcome === 'duplicate-merged' ? 'warning' : (result.tone || 'success'),
        );
        await loadDashboard();
    } catch (e) {
        const msg = (e && e.data && e.data.error) || 'Error de conexión';
        showToast(msg, 'error');
    } finally {
        if (btn) btn.disabled = false;
    }
}

// Users (unified: my contacts + all users)
async function loadUsers() {
    try {
        const myGrid = document.getElementById('my-users-grid');
        const allGrid = document.getElementById('all-users-grid');
        if (myGrid) myGrid.innerHTML = renderSkeletonCards(3);
        if (allGrid) allGrid.innerHTML = renderSkeletonCards(3);
        const [allRes, contactsRes] = await Promise.all([api('/api/users'), api('/api/contacts')]);
        users = await allRes.json();
        const contacts = await contactsRes.json();
        renderMyUsers(contacts);
        renderAllUsers();
    } catch (e) { console.error('Users error:', e); }
}

function renderMyUsers(contacts) {
    const grid = document.getElementById('my-users-grid');
    if (!grid) return;
    if (!contacts || contacts.length === 0) {
        grid.innerHTML = renderEmptyState({ message: 'Aún no tienes usuarios conectados' });
        return;
    }
    grid.innerHTML = contacts.map(c =>
        `<div class="dash-card">
            <div class="dash-card-title">${c.username}</div>
            <div class="dash-card-meta">Contacto directo</div>
        </div>`
    ).join('');
}

function renderAllUsers() {
    const grid = document.getElementById('all-users-grid');
    if (!grid) return;
    if (!users || users.length === 0) {
        grid.innerHTML = renderEmptyState({ message: 'No hay usuarios registrados' });
        return;
    }
    grid.innerHTML = users.map(u =>
        `<div class="dash-card">
            <div class="dash-card-title">${u.username}</div>
            <div class="dash-card-meta"><span class="badge ${u.confirmed ? 'badge-success' : 'badge-warning'}">${u.confirmed ? 'Activo' : 'Pendiente'}</span></div>
            <div style="margin-top:var(--space-3);display:flex;gap:var(--space-2);">
                <button class="btn btn-danger btn-sm" onclick="deleteUser(${u.id})">Eliminar</button>
            </div>
        </div>`
    ).join('');
}

async function createUser() {
    const username = document.getElementById('new-username').value;
    const password = document.getElementById('new-password').value;
    if (!username || !password) { showToast('Nombre y contraseña requeridos', 'warning'); return; }
    try {
        const response = await api('/api/users/create', {
            method: 'POST',
            body: JSON.stringify({ username, password }),
        });
        if (response.ok) {
            closeModal('create-user-modal');
            document.getElementById('new-username').value = '';
            document.getElementById('new-password').value = '';
            await loadUsers();
        } else {
            const error = await response.json();
            showToast(error.error || 'Error al crear usuario', 'error');
        }
    } catch (e) { showToast('Error de conexión', 'error'); }
}

async function deleteUser(id) {
    if (!await ConfirmationModal.show('Eliminar este usuario?')) return;
    try {
        const response = await api(`/api/users/delete?id=${id}`, { method: 'DELETE' });
        if (response.ok) await loadUsers();
        else showToast('Error al eliminar', 'error');
    } catch (e) { showToast('Error de conexión', 'error'); }
}

// Projects
//
//(loadProjects() + renderProjects() se fueron con el refactor de navegacion a
// tabs: apuntaban a #projects-grid, un id que index.html no monta desde que los
// proyectos se pintan en #dash-projects (loadDashboard) y se abren como tabs
// project-<id>. Como no les quedaba call site, eran una bomba de relojería: el
// dia que algo los volviera a invocar, renderProjects() hacia grid.innerHTML
// sobre null. El listado de proyectos vive en loadDashboard().)
// 22.8-01: el listado unificado se pinta en loadDashboard(); esta funcion
// solo hace el trabajo de fondo (bloques de conexion) y oculta
// la seccion antigua.
async function loadRemoteProjects() {
    try {
        const response = await api('/api/remote-projects');
        if (!response.ok) return;
        const remoteProjects = await response.json();
        // 22.11-04 (D-01): #remote-projects-section eliminada del markup —
        // las remotas ya viven en #dash-projects; solo queda el pintado de
        // presencia inline.
        // 22.12-04 (D-03 retarget, T-22.12-11): los contadores de entrantes por
        // proyecto se jubilan — ningun `incoming-count-*` se pinta ya en el
        // arbol (el fetch solo alimentaba texto a nodos inexistentes) y el
        // aviso de entrantes vive en el store (pendingSharesStore, plan 04
        // tarea 2). Menos un poll por proyecto cada 10s.
        // 24.5-01: project_name cache feeds the global transfer panel rows.
        transferProjectsCache = Array.isArray(remoteProjects) ? remoteProjects : [];
        renderConnectionBlocks(remoteProjects);
        renderTransferPanelState(transferStore.state);
    } catch (e) { console.error('Remote projects error:', e); }
}

async function queryTransferStatus(kind, id) {
    try {
        const resp = await api(`/api/remote-projects/${kind}/status?id=${id}`);
        if (!resp.ok) return { ok: false, active: false, status: {} };
        const st = await resp.json();
        return { ok: true, active: st && st.active === true, status: st || {} };
    } catch (_) {
        return { ok: false, active: false, status: {} };
    }
}

function resetTransferAttempt(id) {
    const key = String(id);
    transferActionResults[key] = null;
    transferActivityCache[key] = [];
    transferActivityLoaded.delete(key);
}

function hasCachedTransferConclusion(list) {
    const entries = Array.isArray(list) ? list.filter(Boolean) : [];
    return entries.some(entry => {
        const type = transferActivityType(entry);   // function declaration; initialized before tick runs
        return /^sync_(push|pull)_(failed|received|success|completed)$/.test(type);
    });
}

// 22-04 (D-13): single source of transfer progress. ONE timer polls the
// status endpoint for every active transfer; the toast and the per-
// connection blocks are subscribers that re-render from this shared state
// and never issue their own progress request, so both surfaces show the
// same numbers by construction.
const transferStore = {
    state: {},       // { [rpId]: status payload from /api/remote-projects/push/status }
    subscribers: [],
    timer: null,
    skipTicks: 0,    // error backoff: ticks to skip before retrying
    errorStreak: 0,
    completionCallbacks: {},   // { [id]: [fn,...] } run once when a transfer goes inactive

    subscribe(fn) {
        if (typeof fn === 'function' && !this.subscribers.includes(fn)) this.subscribers.push(fn);
    },

    // Register a one-shot callback fired when `id` reports `active:false`.
    // No second timer; piggybacks on the single shared poll.
    onCompleteOnce(id, fn) {
        if (typeof fn !== 'function') return;
        const key = String(id);
        if (!this.completionCallbacks[key]) this.completionCallbacks[key] = [];
        this.completionCallbacks[key].push(fn);
    },

    flushCompletion(id) {
        const key = String(id);
        const callbacks = this.completionCallbacks[key] || [];
        delete this.completionCallbacks[key];
        for (const fn of callbacks) {
            try { Promise.resolve(fn()).catch(() => {}); } catch (_) { /* best effort */ }
        }
    },

    startPolling(id, phase) {
        const key = String(id);
        const prev = this.state[id] || {};
        const startingNewAttempt = !this.state[id] || prev.active === false;
        // Every transferStore.startPolling caller starts from clean per-attempt
        // evidence when a previous attempt is idle; never reuse stale ok/error.
        if (startingNewAttempt) resetTransferAttempt(key);
        if (startingNewAttempt) {
            this.state[id] = {
                ...prev,
                active: true,
                idle: false,
                phase: phase || (prev.phase === 'push' || prev.phase === 'pull' ? prev.phase : null),
                initial: true,
                sawActive: false,
                startedAt: Date.now(),
            };
        } else if (phase && prev.phase !== phase) {
            this.state[id] = { ...prev, phase };
        }
        if (!this.timer) this.timer = setInterval(() => this.tick(), 500);
    },

    stopPolling(id) {
        // Keep resolved inactive rows for the global panel. Explicit cleanup
        // stops callbacks; dismiss/retry are UI-only and do not call this on a
        // failed transfer. `active:false` is a resolved transfer, not deletion.
        delete this.completionCallbacks[String(id)];
        this.maybeStop();
    },

    // 24.5-GAP: "eliminar descargas completadas" removes the row AND its
    // in-memory status so no later poll can resurrect it. No file is touched
    // and no endpoint is called; this is UI/state hygiene only (INV-18).
    clear(id) {
        const key = String(id);
        delete this.state[id];
        delete this.completionCallbacks[key];
        if (typeof resetTransferAttempt === 'function') resetTransferAttempt(key);
        if (typeof transferActionResults === 'object' && transferActionResults) delete transferActionResults[key];
        if (typeof transferActivityCache === 'object' && transferActivityCache) delete transferActivityCache[key];
        if (typeof transferActivityLoaded === 'object' && transferActivityLoaded) transferActivityLoaded.delete(key);
        this.maybeStop();
    },

    hasPollingWork() {
        return Object.values(this.state).some(st => st && st.active !== false);
    },

    maybeStop() {
        if (this.timer && !this.hasPollingWork()) {
            clearInterval(this.timer);
            this.timer = null;
            this.skipTicks = 0;
            this.errorStreak = 0;
        }
    },

    publish() {
        this.subscribers.forEach(fn => fn(this.state));
    },

    async tick() {
        if (this.skipTicks > 0) { this.skipTicks--; return; }
        const ids = Object.keys(this.state).filter(id => this.state[id] && this.state[id].active !== false);
        if (ids.length === 0) { this.maybeStop(); return; }
        let hadError = false;
        for (const id of ids) {
            const key = String(id);
            const prev = this.state[id] || {};
            // Both transports are queried for every known rpID. `?id=` is the
            // server contract; ids come only from role-filtered remote projects
            // plus transfers started in this session.
            const [push, pull] = await Promise.all([
                queryTransferStatus('push', id),
                queryTransferStatus('pull', id),
            ]);
            if (!push.ok || !pull.ok) {
                // A transient poll error keeps the last known state; it never
                // blanks progress, marks success, or marks failure by itself.
                hadError = true;
                continue;
            }
            this.errorStreak = 0;

            let activeStatus = null;
            if (push.active) activeStatus = push.status;
            else if (pull.active) activeStatus = pull.status;

            if (activeStatus) {
                // A currently active attempt invalidates any stale POST
                // `ok` / `error`; matching sync_* evidence wins over old results.
                transferActionResults[key] = null;
                this.state[id] = { ...activeStatus, active: true, sawActive: true, initial: false };
                if (
                    transferActivityLoaded.has(key) &&
                    hasCachedTransferConclusion(transferActivityCache[key] || [])
                ) {
                    await ensureTransferActivity(id, true);   // pick up newer failed/success events
                }
                continue;
            }

            // `active:false` means "not in flight", not success. Resolve from
            // real ack / durable activity; retain the row instead of deleting.
            this.state[id] = { ...prev, active: false };
            const activityForId = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
            const actionResult = transferActionResults[key] || null;
            let resolved;
            try {
                resolved = resolveRowStatus(this.state[id], activityForId, actionResult);
            } catch (_) {
                resolved = { status: 'fallido', cause: transferFailureCause(this.state[id], actionResult) };
            }
            if (
                resolved.status === 'fallido' ||
                resolved.status === 'reintentando' ||
                Boolean(transferActionResults[key])
            ) {
                await ensureTransferActivity(id, transferActivityLoaded.has(key));   // refresh matching sync_* evidence
            }
            const currentPhase = this.state[id] && this.state[id].phase;
            if (currentPhase !== 'push' && currentPhase !== 'pull') {
                const inferredPhase = inferTransferPhaseFromActivity(transferActivityCache[key] || []);
                if (inferredPhase) this.state[id] = { ...this.state[id], phase: inferredPhase };
            }

            // A boot probe over every remote project must not invent a failed
            // transfer for an idle project. Known in-session transfers,
            // matching durable sync events, or real action results are needed.
            let relevantActivity = (transferActivityCache[key] || []).filter(entry =>
                entry && TRANSFER_ACTIVITY_ACTIONS.has(transferActivityType(entry)),
            );
            const hadRealTransfer =
                prev.phase === 'push' || prev.phase === 'pull' ||
                Boolean(transferActionResults[key]);
            // Grace window for a just-started tracked transfer (e.g. auto-sync pull):
            // the server may still be in manifest/delta before the first
            // ReportTransfer makes /status active. Do not flush a false completion
            // on the first inactive poll; keep polling until we see it active or a
            // real conclusion/evidence appears, or the grace expires.
            const neverSawActive = !prev.sawActive;
            const withinStartGrace = neverSawActive && (Date.now() - (prev.startedAt || 0) < 60000);
            if (hadRealTransfer && withinStartGrace && !actionResult && relevantActivity.length === 0) {
                // Refresh activity so a fast-completing transfer can resolve early.
                await ensureTransferActivity(id, transferActivityLoaded.has(key));
                relevantActivity = (transferActivityCache[key] || []).filter(entry =>
                    entry && TRANSFER_ACTIVITY_ACTIONS.has(transferActivityType(entry)),
                );
                if (relevantActivity.length === 0) {
                    this.state[id] = { ...prev, active: true, initial: true, idle: false };
                    continue;
                }
                // Fall through to normal resolution with refreshed evidence.
                const refreshedForId = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
                try { resolved = resolveRowStatus(this.state[id], refreshedForId, actionResult); }
                catch (_) { resolved = { status: 'fallido', cause: 'No se pudo completar la transferencia.' }; }
            }
            const realFailure = Boolean(actionResult && actionResult.error) ||
                (transferActivityCache[key] || []).some(entry => isCurrentAttemptFailure(entry, prev.startedAt));
            // Inactive + no current failure evidence is NOT a failure. Never render
            // a row as "fallido" unless there is real failure evidence (INV-12):
            // an honest successful transfer must not announce "No se pudo completar
            // la transferencia."
            const resolvedStatus = resolved.status === 'fallido' && !realFailure ? 'neutral' : resolved.status;
            const sawActive = Boolean(prev.sawActive);
            const cleanTerminal = resolvedStatus === 'completado' ||
                (resolvedStatus === 'fallido' && realFailure);
            // Una fila con fase push/pull solo se retira como idle cuando hay
            // conclusión clara: completado con acento real, o fallido con
            // evidencia actual. Sin conclusión, se mantiene visible aunque el
            // servidor no reporte active:true (común en subidas push).
            const shouldRetire = cleanTerminal;
            if (shouldRetire) {
                this.state[id] = { ...this.state[id], idle: true, resolvedStatus: resolvedStatus };
            }
            this.flushCompletion(id);
        }
        if (hadError) {
            // Back off instead of hammering a failing request, and keep the
            // last known state: a transient error must never blank the
            // display, because an emptied progress reads as "nothing is
            // happening" — the exact failure this store exists to remove.
            this.errorStreak = Math.min(this.errorStreak + 1, 5);
            this.skipTicks = this.errorStreak;
        }
        this.maybeStop();
        this.publish();
    }
};

// Toast subscriber: renders from the shared state. It never fetches.
let activeToastTransferId = null;

function renderTransferToastState(state) {
    const toast = document.getElementById('transfer-toast');
    if (!toast || activeToastTransferId === null) return;
    const st = state[activeToastTransferId];
    if (!st) {
        toast.classList.add('hidden');
        return;
    }
    toast.classList.remove('hidden');
    if (st.initial) { setTransferBar(0, st.phase); return; }
    const pct = st.total > 0 ? Math.min(100, Math.round(st.bytes * 100 / st.total)) : null;
    const via = st.transport === 'p2p' ? ' (P2P)' : '';
    document.getElementById('transfer-toast-text').textContent =
        `${st.phase === 'push' ? 'Enviando' : 'Recibiendo'}${via}… ` +
        (pct !== null ? `${pct}% · ` : '') +
        formatBytes(st.bytes) + (st.total > 0 ? ` / ${formatBytes(st.total)}` : '');
    setTransferBar(pct === null ? -1 : pct, st.phase);
}

function showTransferToast(id, phase) {
    const key = String(id);
    const toast = document.getElementById('transfer-toast');
    setTransferBar(0, phase);
    activeToastTransferId = id;
    if (toast) toast.classList.remove('hidden');
    resetTransferAttempt(key);   // per-attempt action result + activity are never inherited
    transferStore.startPolling(id, phase);
    renderTransferPanelState(transferStore.state);
}

function hideTransferToast(id, transferResult = null, phase = null) {
    if (activeToastTransferId === id || activeToastTransferId === String(id)) activeToastTransferId = null;
    const toast = document.getElementById('transfer-toast');
    if (toast) toast.classList.add('hidden');
    if (transferResult !== null) {
        return settleTransfer(id, phase, transferResult);   // returns promise; callers may await
    }
    renderTransferPanelState(transferStore.state);
    return Promise.resolve();
}

function setTransferBar(pct, phase) {
    const fill = document.getElementById('transfer-bar-fill');
    if (!fill) return;
    if (pct < 0 || pct === undefined) {
        fill.style.width = '30%';
        fill.classList.add('indeterminate');
    } else {
        fill.classList.remove('indeterminate');
        fill.style.width = pct + '%';
    }
}

// 22.11-04 (D-02): per-pill inline connection state — the persistent twin of
// the toast, moved inside each dashboard pill. One presence + progress slot
// per pill (remote pills keyed `remote-<id>`, owner pills `owner-<id>`); the
// second subscriber of the same shared transfer state, so toast and pills
// can't disagree. No fetch, no timer here — transferStore owns the only poll.
let pillTransferSlots = [];

function renderConnectionBlocks(remoteProjects) {
    // Presence paints from the last_seen_at the remote-project payload already
    // carries (22-03). Owner pills get progress + a neutral slot only: there
    // is no backend presence signal for the owner side (22.11-02 probe), so no
    // Alcanzable is ever invented for them (documented assumption, pending
    // owner confirmation at verify-work time).
    const byId = new Map((remoteProjects || []).map(rp => [rp.id, rp]));
    pillTransferSlots = [];
    // Normal dashboard projects
    document.querySelectorAll('#dash-projects .project-card[data-role]').forEach(card => {
        const role = card.getAttribute('data-role');
        if (role === 'remote') {
            const id = parseInt(card.getAttribute('data-remote-id') || card.getAttribute('data-project-id'), 10);
            const rp = byId.get(id);
            if (rp) renderConnectionPresence(rp);
            pillTransferSlots.push({ lineId: `conn-progress-remote-${id}`, barId: `conn-bar-remote-${id}`, storeKey: String(id) });
        } else if (role === 'owner') {
            const id = card.getAttribute('data-project-id');
            paintOwnerPillSlot(id);
            pillTransferSlots.push({ lineId: `conn-progress-owner-${id}`, barId: `conn-bar-owner-${id}`, storeKey: null });
        }
    });
    // Server mode dashboard projects (D-05: pastilla in Conexiones via transferStore)
    document.querySelectorAll('#servidor-projects .project-card[data-role]').forEach(card => {
        const role = card.getAttribute('data-role');
        if (role === 'remote') {
            const id = parseInt(card.getAttribute('data-remote-id') || card.getAttribute('data-project-id'), 10);
            const rp = byId.get(id);
            if (rp) renderConnectionPresence(rp);
            pillTransferSlots.push({ lineId: `conn-progress-remote-${id}`, barId: `conn-bar-remote-${id}`, storeKey: String(id) });
        } else if (role === 'owner') {
            const id = card.getAttribute('data-project-id');
            paintOwnerPillSlot(id);
            pillTransferSlots.push({ lineId: `conn-progress-owner-${id}`, barId: `conn-bar-owner-${id}`, storeKey: null });
        }
    });
    renderConnectionBlocksState(transferStore.state);
}

// Owner pill slot: neutral state only, painted via DOM properties (never
// innerHTML). No presence is invented — local projects need no connection.
function paintOwnerPillSlot(id) {
    const el = document.getElementById(`conn-presence-owner-${id}`);
    if (!el) return;
    el.textContent = 'Local';
    el.title = 'Proyecto local en este equipo: siempre disponible, no necesita conexión.';
    el.setAttribute('aria-label', 'Proyecto local');
}

// Block subscriber: re-renders every pill's progress line from the shared
// state. It never fetches.
function renderConnectionBlocksState(state) {
    pillTransferSlots.forEach(slot => {
        const line = document.getElementById(slot.lineId);
        const fill = document.getElementById(slot.barId);
        if (!line) return;
        const st = slot.storeKey !== null ? state[slot.storeKey] : null;
        const isActivePhase = Boolean(st && (st.phase === 'push' || st.phase === 'pull') && st.active !== false && !st.idle);
        // Only a genuinely in-flight attempt may show "Enviando/Recibiendo".
        // A settled transfer used to keep this line lit forever because
        // `st.initial` stayed false after the first active poll.
        if (isActivePhase) {
            const pct = st.total > 0 ? Math.min(100, Math.round(st.bytes * 100 / st.total)) : null;
            const via = st.transport === 'p2p' ? ' (P2P)' : '';
            const isPush = st.phase === 'push';
            const isPull = st.phase === 'pull';
            const bytes = Number(st.bytes) || 0;
            const hasBytes = st.bytes != null || st.total != null;
            line.dataset.direction = isPush ? 'push' : (isPull ? 'pull' : '');
            const dirIcon = isPush ? '↑ ' : (isPull ? '↓ ' : '');
            line.textContent =
                `${dirIcon}${isPush ? 'Enviando' : 'Recibiendo'}${via}` +
                (pct !== null ? ` · ${pct}%` : '') +
                (hasBytes ? ` · ${formatBytes(bytes)}` + (st.total > 0 ? ` / ${formatBytes(st.total)}` : '') : ' · iniciando...');
            if (fill) {
                fill.classList.toggle('is-push', isPush);
                fill.classList.toggle('is-pull', isPull);
                if (fill.classList.contains('progress-ring')) {
                    if (pct === null) { fill.classList.add('indeterminate'); fill.style.setProperty('--progress', '25%'); }
                    else { fill.classList.remove('indeterminate'); fill.style.setProperty('--progress', pct + '%'); }
                } else {
                    if (pct === null) { fill.classList.add('indeterminate'); fill.style.width = '30%'; }
                    else { fill.classList.remove('indeterminate'); fill.style.width = pct + '%'; }
                }
            }
        } else {
            line.textContent = 'Sin actividad';
            line.dataset.direction = '';
            if (fill) {
                fill.classList.remove('indeterminate', 'is-push', 'is-pull');
                if (fill.classList.contains('progress-ring')) { fill.style.setProperty('--progress', '0%'); }
                else { fill.style.width = '0%'; }
            }
        }
    });
}

// ==== 24.5-01: global transfer panel (third transferStore subscriber) ====
// Fixed panel mounted on <body>; one row per rpId; renders from shared state.
// Never fetches, never creates a timer, never uses innerHTML with backend
// data; every backend string reaches the DOM through textContent. `formatBytes`
// shapes byte counts; names come from `project_name` on /api/remote-projects.

let transferProjectsCache = [];
let transferActivityCache = {};      // { [rpId]: sync activity scoped to this transfer }
let transferActionResults = {};     // { [rpId]: POST ack/error evidence for this session }
let transferActivityLoaded = new Set();   // one /api/activity query per rpID per attempt
let transferAnnouncedStatuses = new Map();

function panelStatusLabel(status) {
    return STATUS_LABELS[status] || STATUS_LABELS.neutral;
}

function panelDirectionLabel(direction) {
    if (direction === 'subiendo') return 'Subida';
    if (direction === 'bajando') return 'Bajada';
    return 'Progreso';
}

function panelDirectionText(direction) {
    // Direction is carried by the arrow glyph + Spanish label, never by colour alone (GAP UI-SPEC).
    if (direction === 'subiendo') return '↑ subiendo';
    if (direction === 'bajando') return '↓ bajando';
    return 'sin dirección';
}

function formatTransferBytes(value) {
    const n = Number(value);
    return formatBytes(Number.isFinite(n) && n > 0 ? n : 0);
}

function pickRelevantTransfer(rows) {
    const priority = { fallido: 4, reintentando: 3, subiendo: 2, bajando: 2, completado: 1, neutral: 0 };
    let best = null;
    for (const row of rows) {
        if (!best || (priority[row.status] || 0) > (priority[best.status] || 0)) best = row;
    }
    return best;
}

function makePanelSpan(className, text) {
    const span = document.createElement('span');
    span.className = className;
    span.textContent = text == null ? '' : String(text);
    return span;
}

function renderTransferPanelRow(row) {
    const li = document.createElement('li');
    li.className = 'transfer-panel-row';
    li.setAttribute('data-rp-id', String(row.rpId));

    const head = document.createElement('div');
    head.className = 'transfer-panel-row-head';
    head.appendChild(makePanelSpan('transfer-panel-name', ''));
    head.appendChild(makePanelSpan('transfer-panel-direction', ''));
    head.appendChild(makePanelSpan('transfer-panel-row-status', ''));
    li.appendChild(head);

    const progress = document.createElement('progress');
    progress.className = 'transfer-panel-progress';
    progress.max = 100;
    progress.setAttribute('max', '100');
    progress.setAttribute('aria-label', '');
    li.appendChild(progress);

    const meta = document.createElement('div');
    meta.className = 'transfer-panel-meta';

    const bytesTotal = document.createElement('div');
    bytesTotal.className = 'transfer-panel-bytes';
    meta.appendChild(bytesTotal);

    const pctLine = document.createElement('div');
    pctLine.className = 'transfer-panel-pct';
    meta.appendChild(pctLine);

    const speed = document.createElement('div');
    speed.className = 'transfer-panel-speed';
    meta.appendChild(speed);
    li.appendChild(meta);
    // `row.speed` is produced by formatSpeed from real byte/time samples;
    // `—` means no reliable sample, while `0 B/s` means real zero throughput;
    // `< 1 B/s` is a proven positive rate below displayed precision.

    updateTransferPanelRow(li, row);
    return li;
}

function updateTransferPanelRow(li, row) {
    const status = row.status || 'neutral';
    li.className = 'transfer-panel-row transfer-panel-row--' + status;
    li.setAttribute('data-rp-id', String(row.rpId));
    const dir = row.phase === 'push' ? 'push' : (row.phase === 'pull' ? 'pull' : '');
    li.dataset.direction = dir;
    li.classList.toggle('transfer-panel-row--push', dir === 'push');
    li.classList.toggle('transfer-panel-row--pull', dir === 'pull');

    li.querySelector('.transfer-panel-name').textContent = row.name == null ? '' : String(row.name);
    li.querySelector('.transfer-panel-direction').textContent = panelDirectionText(row.direction);
    li.querySelector('.transfer-panel-row-status').textContent = panelStatusLabel(row.status);

    const progress = li.querySelector('.transfer-panel-progress');
    progress.max = 100;
    progress.setAttribute('max', '100');
    progress.setAttribute('aria-label', `${panelDirectionLabel(row.direction)} de ${row.name}`);
    const pctKnown = row.pct !== null && row.pct !== undefined;
    if (pctKnown) {
        progress.value = row.pct;
        progress.setAttribute('value', String(row.pct));
    } else {
        progress.removeAttribute('value');   // native indeterminate; never invented 0%
    }

    const totalText = row.total > 0 ? ` / ${formatTransferBytes(row.total)}` : '';
    li.querySelector('.transfer-panel-bytes').textContent = `${formatTransferBytes(row.bytes)}${totalText}`;
    li.querySelector('.transfer-panel-pct').textContent = pctKnown ? `${row.pct}%` : NEUTRAL_SPEED;
    li.querySelector('.transfer-panel-speed').textContent = `Velocidad: ${row.speed || NEUTRAL_SPEED}`;

    let cause = li.querySelector('.transfer-panel-cause');
    if (row.cause) {
        if (!cause) {
            cause = document.createElement('div');
            cause.className = 'transfer-panel-cause';
            const actions = li.querySelector('.transfer-panel-row-actions');
            if (actions) li.insertBefore(cause, actions);
            else li.appendChild(cause);
        }
        cause.textContent = String(row.cause);   // honest cause; never markup
    } else if (cause) {
        cause.remove();
    }

    const idText = String(row.rpId);
    const idKey = idText.replace(/[^a-zA-Z0-9_-]/g, '-');
    const renderRetry = ['subiendo', 'bajando', 'reintentando', 'fallido'].includes(row.status);
    const renderDismiss = row.status === 'fallido' || row.status === 'completado';
    let actions = li.querySelector('.transfer-panel-row-actions');

    if ((renderRetry || renderDismiss) && !actions) {
        actions = document.createElement('div');
        actions.className = 'transfer-panel-row-actions';
        li.appendChild(actions);
    }

    let retry = actions ? actions.querySelector('.transfer-panel-retry') : null;
    if (renderRetry && !retry) {
        retry = document.createElement('button');
        retry.type = 'button';
        retry.className = 'transfer-panel-retry';
        retry.textContent = 'Reintentar';   // rendered inertly; accessible name extended in place
        actions.appendChild(retry);
    } else if (!renderRetry && retry) {
        retry.remove();
        retry = null;
    }

    let reason = actions ? actions.querySelector('.transfer-panel-retry-reason') : null;
    let retryDisabledReason = '';
    if (retry) {
        retry.type = 'button';
        retry.dataset.action = 'act_136';
        retry.dataset.op = 'retry';
        retry.dataset.id = idText;
        retry.textContent = 'Reintentar';
        retry.setAttribute('aria-label', `Reintentar transferencia de ${row.name}`);
        const retryDirectionKnown = row.phase === 'push' || row.phase === 'pull';
        retryDisabledReason = retryReasonForStatus(row.status) ||
            (!retryDirectionKnown ? 'No se puede reintentar porque no se conoce la dirección.' : '');
        retry.disabled = row.status !== 'fallido' || !retryDirectionKnown;
        retry.title = retryDisabledReason || 'Reintentar esta transferencia';

        if (retryDisabledReason) {
            const reasonId = `transfer-retry-reason-${idKey}`;
            if (!reason) {
                reason = document.createElement('span');
                reason.className = 'transfer-panel-retry-reason';
                actions.appendChild(reason);
            }
            reason.id = reasonId;
            reason.textContent = retryDisabledReason;
            retry.setAttribute('aria-describedby', reasonId);
        } else {
            retry.removeAttribute('aria-describedby');
            if (reason) { reason.remove(); reason = null; }
        }

        // Keep retry → disabled reason → dismiss order stable without recreating retry.
        let dismissForOrder = actions.querySelector('.transfer-panel-dismiss');
        if (reason && dismissForOrder) actions.insertBefore(reason, dismissForOrder);
    } else if (reason) {
        reason.remove();
    }

    let dismiss = actions ? actions.querySelector('.transfer-panel-dismiss') : null;
    if (renderDismiss && !dismiss) {
        dismiss = document.createElement('button');
        dismiss.type = 'button';
        dismiss.className = 'transfer-panel-dismiss';
        actions.appendChild(dismiss);
    } else if (!renderDismiss && dismiss) {
        dismiss.remove();
        dismiss = null;
    }

    if (dismiss) {
        dismiss.type = 'button';
        dismiss.dataset.action = 'act_136';
        dismiss.dataset.op = 'dismiss';
        dismiss.dataset.id = idText;
        dismiss.textContent = 'Ocultar aviso';
        dismiss.setAttribute('aria-label', `Ocultar aviso de ${row.name}`);
        dismiss.title = 'Ocultar este aviso; no borra datos.';
    }

    // 24.5-GAP: a finished transfer can be removed for real (row + status),
    // without touching files. Reuses the single act_136 registry.
    let clearBtn = actions ? actions.querySelector('.transfer-panel-clear') : null;
    const renderClear = row.status === 'completado' || row.status === 'fallido';
    if (renderClear && !clearBtn) {
        clearBtn = document.createElement('button');
        clearBtn.type = 'button';
        clearBtn.className = 'transfer-panel-clear';
        actions.appendChild(clearBtn);
    } else if (!renderClear && clearBtn) {
        clearBtn.remove();
        clearBtn = null;
    }
    if (clearBtn) {
        clearBtn.dataset.action = 'act_136';
        clearBtn.dataset.op = 'clear';
        clearBtn.dataset.id = idText;
        clearBtn.textContent = 'Eliminar';
        clearBtn.setAttribute('aria-label',
            row.status === 'fallido'
                ? `Eliminar transferencia fallida de ${row.name}`
                : `Eliminar transferencia completada de ${row.name}`);
        clearBtn.title = 'Quitar la fila y limpiar su estado; no borra archivos.';
    }

    if (actions && actions.childNodes.length === 0) actions.remove();
}

function retryReasonForStatus(status) {
    if (status === 'subiendo') return 'No se puede reintentar mientras la transferencia está subiendo.';
    if (status === 'bajando') return 'No se puede reintentar mientras la transferencia está bajando.';
    if (status === 'reintentando') return 'La transferencia ya se está reintentando; espera a que termine.';
    return '';
}

function announceTransferPanelChanges(rows, liveRegion) {
    if (!liveRegion) return;
    const seen = new Set();
    for (const row of rows) {
        const key = String(row.rpId);
        seen.add(key);
        const prev = transferAnnouncedStatuses.get(key);
        if (prev !== row.status) {
            transferAnnouncedStatuses.set(key, row.status);
            if (row.status === 'completado' || row.status === 'fallido') {
                liveRegion.textContent = `${row.name}: ${panelStatusLabel(row.status)}`;
            }
        }
    }
    for (const key of [...transferAnnouncedStatuses.keys()]) {
        if (!seen.has(key)) transferAnnouncedStatuses.delete(key);
    }
}

const TRANSFER_ACTIVITY_ACTIONS = new Set([
    'sync_push_started', 'sync_push_failed', 'sync_push_received',
    'sync_push_success', 'sync_push_completed',
    'sync_pull_started', 'sync_pull_failed', 'sync_pull_received',
    'sync_pull_success', 'sync_pull_completed',
]);

function transferActivityType(entry) {
    const raw = entry?.action ?? entry?.type ?? '';
    return typeof raw === 'string' ? raw : String(raw || '');
}

function transferEntryAt(entry) {
    const raw = entry?.created_at ?? entry?.createdAt ?? '';
    if (raw == null || raw === '') return 0;
    if (typeof raw === 'number') return Number.isFinite(raw) ? raw : 0;
    if (typeof raw === 'object' && typeof raw.getTime === 'function') {
        const value = raw.getTime();
        return Number.isFinite(value) ? value : 0;
    }
    const at = Date.parse(String(raw));
    return Number.isFinite(at) ? at : 0;
}

// A failure event only justifies a live "fallido" row when it belongs to the
// current attempt. Old durable `sync_*_failed` rows (or undated legacy ones)
// must not keep an idle project looking broken forever.
function isCurrentAttemptFailure(entry, startedAt) {
    if (!entry) return false;
    const type = transferActivityType(entry);
    if (type !== 'sync_push_failed' && type !== 'sync_pull_failed') return false;
    const at = transferEntryAt(entry);
    if (!at) return false;
    return !startedAt || at + 1000 >= startedAt;
}

function inferTransferPhaseFromActivity(activity) {
    const list = Array.isArray(activity) ? activity.filter(Boolean) : [];
    let bestType = '';
    let bestAt = -1;
    for (const entry of list) {
        const type = transferActivityType(entry);
        if (!/^sync_(push|pull)_/.test(type)) continue;
        const rawCreated = entry?.created_at ?? entry?.createdAt ?? '';
        const at = Date.parse(String(rawCreated)) || 0;
        if (at >= bestAt) { bestAt = at; bestType = type; }
    }
    if (bestType.startsWith('sync_push_')) return 'push';
    if (bestType.startsWith('sync_pull_')) return 'pull';
    return null;
}

function transferProjectName(id) {
    const key = String(id);
    for (const project of transferProjectsCache) {
        if (!project) continue;
        if (String(project.id) === key || String(project.project_id || '') === key) {
            return project.project_name || project.name || '';
        }
    }
    return '';
}

function activityMatchesRp(entry, id, projectName) {
    const key = String(id);
    const idFields = ['rpID', 'rpId', 'rp_id', 'remote_project_id', 'project_id', 'remoteProjectId'];
    for (const field of idFields) {
        if (entry?.[field] != null && String(entry[field]) === key) return true;
    }
    if (projectName && entry?.path === projectName) return true;
    if (projectName && entry?.project_name === projectName) return true;
    return false;
}

function filterTransferActivity(all, id) {
    const list = Array.isArray(all) ? all.filter(Boolean) : [];
    const relevant = list.filter(entry => TRANSFER_ACTIVITY_ACTIONS.has(transferActivityType(entry)));
    if (relevant.length === 0) return [];
    const projectName = transferProjectName(id);
    return relevant.filter(entry => activityMatchesRp(entry, id, projectName));
}

async function ensureTransferActivity(id, force = false, render = true) {
    const key = String(id);
    if (!force && transferActivityLoaded.has(key)) return transferActivityCache[key] || [];
    transferActivityLoaded.add(key);   // query once per rpID, not once per render/tick
    let scoped = [];
    let querySucceeded = false;
    try {
        const resp = await api('/api/activity?type=sync');
        if (resp.ok) {
            const data = await resp.json().catch(() => ({}));
            const all = Array.isArray(data) ? data : (Array.isArray(data?.activities) ? data.activities : []);
            scoped = filterTransferActivity(all, id);
            querySucceeded = true;
        }
    } catch (e) {
        console.error('Transfer activity error:', e);
    }
    if (querySucceeded) {
        transferActivityCache[key] = scoped;
    }
    // Keep last known matching evidence on transient query failure; never
    // invent success or failure from a failed /api/activity request.
    if (render) renderTransferPanelState(transferStore.state);
    return Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
}

async function settleTransfer(id, phase, transferResult) {
    const key = String(id);
    const prev = transferStore.state[id] || {};
    const effectivePhase = phase || prev.phase || transferResult?.phase || null;
    transferStore.state[id] = { ...prev, active: false, phase: effectivePhase };
    transferActionResults[key] = transferResult
        ? { ...transferResult, created_at: transferResult.created_at || new Date().toISOString() }
        : null;

    // Reconcile final rendering with currently supplied matching `sync_*`
    // events; stale per-attempt `ok` / `error` cannot win by itself.
    try {
        await ensureTransferActivity(id, true, false);
    } catch (_) { /* cached evidence only; resolveRowStatus stays honest */ }

    // A settled attempt with no current failure evidence is finished, not
    // "fallido". Retire it so the panel/connection line stop claiming work.
    const activity = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
    const realFailure = Boolean(transferActionResults[key] && transferActionResults[key].error) ||
        activity.some(entry => isCurrentAttemptFailure(entry, prev.startedAt));
    transferStore.flushCompletion(key);
    if (!realFailure) {
        transferStore.state[id] = { ...transferStore.state[id], idle: true, resolvedStatus: 'completado' };
    }

    renderTransferPanelState(transferStore.state);
    transferStore.maybeStop();
}

async function seedTransferPollingFromRemoteProjects() {
    try {
        const resp = await api('/api/remote-projects');
        if (!resp.ok) return;
        const remoteProjects = await resp.json();
        const projects = Array.isArray(remoteProjects) ? remoteProjects : [];
        transferProjectsCache = projects;

        const knownIds = new Set();
        for (const project of projects) {
            if (!project) continue;
            const rawId = project.id ?? project.project_id;
            if (rawId == null || rawId === '') continue;
            const id = Number(rawId);
            if (!Number.isInteger(id)) continue;
            knownIds.add(String(id));
            // Direction is learned from real push/pull status; no phase or
            // transfer result is invented for an idle project.
            transferStore.startPolling(id, null);
        }

        // Reconcile orphans: a settled/failed row can only claim a project
        // that still exists. In-flight attempts are never dropped.
        for (const key of Object.keys(transferStore.state)) {
            if (knownIds.has(String(key))) continue;
            if (transferStore.state[key] && transferStore.state[key].active === true) continue;
            transferStore.clear(key);
        }
        renderTransferPanelState(transferStore.state);
    } catch (e) {
        console.error('Remote projects error:', e);
    }
}

function captureTransferPanelFocus(list, panel) {
    const active = document.activeElement || null;
    if (!active) return null;
    const dataset = active.dataset || {};
    const getAttr = typeof active.getAttribute === 'function' ? active.getAttribute.bind(active) : () => null;
    const containingRow = typeof active.closest === 'function'
        ? active.closest('.transfer-panel-row')
        : null;
    const rowId = containingRow && typeof containingRow.getAttribute === 'function'
        ? (containingRow.getAttribute('data-rp-id') || '')
        : '';
    const rowElements = list && typeof list.querySelectorAll === 'function'
        ? Array.from(list.querySelectorAll('.transfer-panel-row'))
        : [];
    return {
        element: active,
        idValue: active.id || '',
        action: getAttr('data-action') || dataset.action || '',
        op: getAttr('data-op') || dataset.op || '',
        id: getAttr('data-id') || dataset.id || '',
        rowId,
        rowIndex: rowId ? rowElements.findIndex(row => row.getAttribute('data-rp-id') === rowId) : -1,
        wasInsideList: Boolean(list && typeof list.contains === 'function' && list.contains(active)),
        wasInsidePanel: Boolean(panel && typeof panel.contains === 'function' && panel.contains(active)),
    };
}

function findTransferButton(root, predicate) {
    if (!root || typeof root.querySelectorAll !== 'function') return null;
    const buttons = Array.from(root.querySelectorAll('button'));
    return buttons.find(button => !button.disabled && predicate(button)) ||
        buttons.find(predicate) ||
        null;   // never return <progress>
}

function matchingTransferButton(list, snapshot) {
    if (!snapshot || !snapshot.action || !snapshot.op || !snapshot.id) return null;
    return findTransferButton(list, button => {
        const data = button.dataset || {};
        const getAttr = typeof button.getAttribute === 'function' ? button.getAttribute.bind(button) : () => null;
        return (getAttr('data-action') || data.action) === snapshot.action &&
            (getAttr('data-op') || data.op) === snapshot.op &&
            (getAttr('data-id') || data.id) === snapshot.id;
    });
}

function sensibleTransferRowButton(row) {
    if (!row) return null;
    return findTransferButton(row, button => button.classList && button.classList.contains('transfer-panel-retry')) ||
        findTransferButton(row, button => button.classList && button.classList.contains('transfer-panel-dismiss')) ||
        findTransferButton(row, () => true);
}

function restoreTransferPanelFocus(list, toggleBtn, snapshot) {
    if (!snapshot || !snapshot.wasInsidePanel) return;
    if (document.activeElement === snapshot.element) return;   // retained node kept focus

    let target = matchingTransferButton(list, snapshot);   // restore matching replacement / control
    if (!target && snapshot.idValue === 'transfer-panel-toggle') target = toggleBtn;

    if (!target && list && typeof list.querySelectorAll === 'function') {
        const rows = Array.from(list.querySelectorAll('.transfer-panel-row'));
        const rowIndex = snapshot.rowIndex >= 0 ? snapshot.rowIndex : snapshot.rowId
            ? rows.findIndex(row => row.getAttribute('data-rp-id') === snapshot.rowId)
            : -1;
        const preferredRow = rowIndex >= 0
            ? (rows[Math.min(rowIndex, rows.length - 1)] || rows[rowIndex - 1] || rows[0])
            : rows[0];
        target = sensibleTransferRowButton(preferredRow || rows[0]);
    }
    if (!target) target = toggleBtn;   // sensible panel control; NEVER `<progress>`
    if (target && target.tagName !== 'PROGRESS' && typeof target.focus === 'function') target.focus();
}

function renderTransferPanelRows(list, rows) {
    const existing = new Map();
    for (const child of Array.from(list.children)) {
        if (!child || child.nodeType !== 1 || !child.classList || !child.classList.contains('transfer-panel-row')) {
            if (child && typeof child.remove === 'function') child.remove();
            continue;
        }
        const key = child.getAttribute('data-rp-id') || '';
        if (key && !existing.has(key)) existing.set(key, child);
        else if (typeof child.remove === 'function') child.remove();
    }

    const seen = new Set();
    for (const row of rows) {
        const key = String(row.rpId);
        seen.add(key);
        const retained = existing.get(key);
        if (retained) {
            updateTransferPanelRow(retained, row);   // keyed per rpID; retain DOM + focus
        } else {
            list.appendChild(renderTransferPanelRow(row));   // rebuild only newly appearing rows
        }
    }

    for (const [key, li] of existing) {
        if (!seen.has(key) && li && typeof li.remove === 'function') li.remove();   // controls disappearing
    }
}

// 24.5-GAP: the panel is collapsed by default; the topbar button is the pill.
let transferPanelUserHidden = true;
try { transferPanelUserHidden = localStorage.getItem('transferPanelUserHidden') !== '0'; } catch (_) { /* no storage */ }

// Completed transfers explicitly removed by the user. Persisted so a reload
// cannot resurrect a row whose state was cleared. No file/data is deleted.
const transferCleared = new Set();
try {
    const stored = JSON.parse(localStorage.getItem('transferClearedIds') || '[]');
    if (Array.isArray(stored)) stored.forEach(id => {
        const key = String(id);
        transferCleared.add(key);
        transferDismissed.add(key);   // renderer only reads transferDismissed
    });
} catch (_) { /* no storage */ }

function persistTransferCleared() {
    try { localStorage.setItem('transferClearedIds', JSON.stringify([...transferCleared])); } catch (_) { /* no storage */ }
}

function transferClearCompleted(id) {
    const key = String(id);
    transferCleared.add(key);
    persistTransferCleared();
    transferStore.clear(id);
    renderTransferPanelState(transferStore.state);
}

function getTransferPanelExpanded() {
    return transferPanelUserHidden !== true;
}

function setTransferPanelExpanded(next) {
    const toggle = document.getElementById('transfer-panel-toggle');
    const topbar = document.getElementById('btn-transferencias');
    if (toggle) toggle.setAttribute('aria-expanded', next ? 'true' : 'false');
    if (topbar) topbar.setAttribute('aria-expanded', next ? 'true' : 'false');
    transferPanelUserHidden = !next;
    try { localStorage.setItem('transferPanelUserHidden', next ? '1' : '0'); } catch (_) { /* no storage */ }
    renderTransferPanelState(transferStore.state);
}

function syncTransferTopbarButton(rows) {
    const btn = document.getElementById('btn-transferencias');
    const badge = document.getElementById('transfer-topbar-badge');
    const label = document.getElementById('transfer-topbar-label');
    const count = Array.isArray(rows) ? rows.length : 0;
    const activeCount = Array.isArray(rows)
        ? rows.filter(r => r && (r.status === 'subiendo' || r.status === 'bajando' || r.status === 'reintentando')).length
        : 0;
    if (badge) {
        badge.textContent = String(count);
        badge.classList.toggle('hidden', count === 0);
    }
    if (label) {
        // Compact pill: one short honest summary, never a second progress UI.
        const relevant = pickRelevantTransfer(rows || []);
        if (relevant && count === 1) {
            const pct = relevant.pct === null || relevant.pct === undefined ? NEUTRAL_SPEED : `${relevant.pct}%`;
            const arrow = relevant.direction === 'subiendo' ? '↑' : (relevant.direction === 'bajando' ? '↓' : '⇅');
            label.textContent = `${arrow} ${pct}`;
        } else if (count > 1) {
            label.textContent = `⇅ ${count}`;
        } else {
            // A dead-looking empty button is a bug: always name the control.
            label.textContent = 'Transferencias';
        }
    }
    if (btn) {
        const expanded = getTransferPanelExpanded();
        btn.setAttribute('aria-pressed', expanded ? 'true' : 'false');
        btn.setAttribute('aria-expanded', expanded ? 'true' : 'false');
        btn.setAttribute('aria-controls', 'transfer-panel-detail');
        btn.title = expanded ? 'Ocultar detalle de transferencias' : 'Mostrar detalle de transferencias';
        btn.classList.toggle('has-active-transfer', activeCount > 0);
    }
}

function renderTransferPanelState(state) {
    if (typeof document === 'undefined') return;
    const panel = document.getElementById('transfer-panel');
    if (!panel) return;

    const sourceState = state && typeof state === 'object' ? state : {};
    const renderState = {};
    for (const [key, st] of Object.entries(sourceState)) {
        if (st && st.idle === true) {
            // No ocultar filas que lleven datos de progreso reales, una fase de
            // transferencia conocida (push/pull) o que estén activas. El
            // servidor puede marcar inactiva una transferencia antes de que el
            // usuario abra el panel, y no queremos que parezca que no hubo
            // ninguna (INV-12: ningún estado afirma éxito o fracaso sin
            // evidencia real; mantener la fila visible es la evidencia honesta).
            const hasProgress = (Number(st.bytes) || 0) > 0 || (Number(st.total) || 0) > 0;
            const hasPhase = st.phase === 'push' || st.phase === 'pull';
            const isActive = st.active === true;
            const hasAnyPhase = st.phase != null && st.phase !== '';
            if (!hasProgress && !hasPhase && !isActive && !hasAnyPhase) continue;   // boot probe sin evidencia
        }
        renderState[key] = {
            ...(st || {}),
            actionResult: transferActionResults[key] || (st && st.actionResult) || null,
        };
    }

    const rows = buildTransferRows(renderState, transferProjectsCache, transferActivityCache, transferDismissed);

    const toggleBtn = document.getElementById('transfer-panel-toggle');
    const detail = document.getElementById('transfer-panel-detail');
    const list = document.getElementById('transfer-panel-list');
    const summary = document.getElementById('transfer-panel-summary');
    const liveRegion = document.getElementById('transfer-panel-status');
    const expanded = toggleBtn ? toggleBtn.getAttribute('aria-expanded') === 'true' : false;

    // Keyed reconciliation keeps retained rows, buttons, aria state, scroll,
    // and keyboard focus intact across 500 ms ticks / status changes.
    const listScrollTop = list ? list.scrollTop : 0;
    const listScrollLeft = list ? list.scrollLeft : 0;
    const panelScrollTop = panel.scrollTop;
    const panelScrollLeft = panel.scrollLeft;
    const focusSnapshot = captureTransferPanelFocus(list, panel);

    if (typeof syncTransferTopbarButton === 'function') syncTransferTopbarButton(rows);

    if (rows.length === 0) {
        // Empty is a state, not a reason to ignore the user's toggle. Without
        // this, clicking the pill does nothing and the control looks broken.
        panel.classList.toggle('hidden', !expanded);
        panel.classList.toggle('expanded', expanded);
        if (toggleBtn) toggleBtn.setAttribute('aria-expanded', expanded ? 'true' : 'false');
        if (list) {
            const empty = document.createElement('li');
            empty.className = 'transfer-panel-empty';
            empty.textContent = 'Sin transferencias en curso ni pendientes.';
            const hint = document.createElement('small');
            hint.className = 'transfer-panel-empty-hint';
            hint.textContent = 'Aquí aparecerán las subidas y bajadas cuando sincronices un proyecto.';
            empty.appendChild(hint);
            list.replaceChildren(empty);
        }
        if (summary) summary.textContent = 'Transferencias';
        if (liveRegion) liveRegion.textContent = '';   // sin filas: sin anuncio residuo
        if (detail) detail.hidden = !expanded;
        if (list) { list.scrollTop = listScrollTop; list.scrollLeft = listScrollLeft; }
        panel.scrollTop = panelScrollTop;
        panel.scrollLeft = panelScrollLeft;
        restoreTransferPanelFocus(list, toggleBtn, focusSnapshot);
        announceTransferPanelChanges(rows, liveRegion);
        return;
    }

    panel.classList.toggle('hidden', !expanded);

    if (summary) {
        const relevant = pickRelevantTransfer(rows);
        const pctText = relevant.pct === null || relevant.pct === undefined ? NEUTRAL_SPEED : `${relevant.pct}%`;
        const speedText = relevant.speed || NEUTRAL_SPEED;
        // Compact pill keeps name, honest progress, state, and honest speed;
        // speed is `formatSpeed` output (`—`, real `0 B/s`, `< 1 B/s`, or measured rate).
        const dirLabel = relevant.direction === 'subiendo' ? '↑ Subiendo' : (relevant.direction === 'bajando' ? '↓ Bajando' : '');
        summary.textContent = [relevant.name, dirLabel, pctText, panelStatusLabel(relevant.status), speedText].filter(Boolean).join(' · ');
    }

    if (list) renderTransferPanelRows(list, rows);   // keyed per rpID, in place
    if (detail) detail.hidden = !expanded;
    if (list) { list.scrollTop = listScrollTop; list.scrollLeft = listScrollLeft; }
    panel.scrollTop = panelScrollTop;
    panel.scrollLeft = panelScrollLeft;
    restoreTransferPanelFocus(list, toggleBtn, focusSnapshot);
    announceTransferPanelChanges(rows, liveRegion);
}

transferStore.subscribe(renderTransferToastState);
transferStore.subscribe(renderConnectionBlocksState);
transferStore.subscribe(renderTransferPanelState);

// Product value (D-14/D-19): how long after the last real sync exchange a
// peer still counts as reachable. Presence derives from actual traffic
// only — there is no heartbeat, and no control may write, override, or
// refresh this value on demand.

// Fills the presence slot of one connection block from the last-seen value
// the remote-project payload already carries (22-03). Three different
// answers: reachable (inside the window), gone quiet (outside it) and never
// contacted (no exchange recorded) — collapsing the last two would tell the
// user something false. Glyphs and colours both differ per state, so the
// status is never colour-only.
function renderConnectionPresence(rp) {
    const el = document.getElementById(`conn-presence-remote-${rp.id}`);
    if (!el) return;
    if (!rp.last_seen_at) {
        el.className = 'conn-presence conn-presence--none';
        el.textContent = '— Nunca';
        el.title = 'Sin intercambios de sincronización todavía. La presencia se deriva del tráfico de sincronización real, no de latidos.';
        el.setAttribute('aria-label', 'Nunca contactado');
        return;
    }
    const rel = formatLastChecked(rp.last_seen_at);
    if (rel && (Date.now() - Date.parse(rp.last_seen_at)) <= PRESENCE_WINDOW_MS) {
        el.className = 'conn-presence conn-presence--ok';
        el.textContent = '● Alcanzable';
        el.title = `Alcanzable: el último intercambio real fue ${rel}. La presencia se deriva del tráfico de sincronización, no de latidos.`;
        el.setAttribute('aria-label', `Alcanzable, último intercambio ${rel}`);
    } else {
        el.className = 'conn-presence conn-presence--quiet';
        el.textContent = '○ Sin señal';
        el.title = `Sin señal: el último intercambio real fue ${rel || 'en fecha desconocida'}. La presencia se deriva del tráfico de sincronización, no de latidos.`;
        el.setAttribute('aria-label', `Sin señal, último intercambio ${rel || 'desconocido'}`);
    }
}

function pushResponseIndicatesCompletion(pushResp, data) {
    if (!pushResp || pushResp.ok !== true) return false;

    const responseStatus = Number(pushResp.status || 0);
    if (!Number.isFinite(responseStatus) || responseStatus < 200 || responseStatus >= 300) return false;
    if (responseStatus === 202) return false;   // accepted/queued/parking/retry, not transfer completion

    const payload = data && typeof data === 'object' && !Array.isArray(data) ? data : {};
    if (payload.status === 'queued') return false;
    if (payload.error) return false;
    if (payload.transfer_completed === true || payload.transferCompleted === true) return true;
    if (payload.sync_push_received === true || payload.sync_push_completed === true) return true;
    if (payload.push_completed === true || payload.completed === true) return true;
    if (
        payload.status === 'completed' ||
        payload.status === 'transfer_completed' ||
        payload.status === 'sync_push_received' ||
        payload.status === 'sync_push_completed'
    ) return true;

    // Backend `handleRemoteProjectPush`: 200 is returned only after
    // `PushChanges` returns without error; 202 is parking/retry/no-changes,
    // never completed `PushChanges`. `parked` remains parked, never `applied`.
    return responseStatus === 200;
}

async function pushRemoteChanges(id) {
    const ok = await ConfirmationModal.show('Enviar tus cambios locales al propietario para revisión?');
    if (!ok) { renderTransferPanelState(transferStore.state); return; }

    showTransferToast(id, 'push');
    let transferResult = null;
    try {
        const changes = await collectLocalChanges(id);
        // Large transfers can take hours; never abort the POST with the default 30s API timeout.
        const pushResp = await api(`/api/remote-projects/push?id=${id}`, { method: 'POST', timeout: 0 });

        if (pushResp.ok) {
            const data = await pushResp.json().catch(() => ({}));
            const count = data.count != null ? data.count : (changes ? changes.length : 0);
            const stateLabel = getParkingStateLabel({ ...data, state: data.state || 'parked' });
            showToast(`${count} cambios: ${stateLabel}`, 'info');
            transferResult = {
                status: pushResp.status,
                httpStatus: pushResp.status,
                phase: 'push',
                responseStatus: typeof data.status === 'string' ? data.status : '',
            };
            // `resp.ok` includes 202. Only explicit completed `PushChanges`,
            // matching `sync_push_received`, or backend completion evidence
            // sets `ok`; `202 + queued`, inbox retry, no-changes-after-error,
            // and responses accompanied by newer `sync_push_failed` cannot.
            if (pushResponseIndicatesCompletion(pushResp, data)) transferResult.ok = true;
            await loadRemoteProjects();
            await refreshPendingState();   // EXTRA2 + immediate Pendientes refresh after 2xx.
        } else {
            const err = await pushResp.json().catch(() => ({}));
            transferResult = {
                error: err.error || pushResp.statusText || String(pushResp.status || ''),
                status: pushResp.status,
                httpStatus: pushResp.status,
                phase: 'push',
            };
            showToast('Error al enviar: ' + (err.error || pushResp.status), 'error');
        }
    } catch (e) {
        transferResult = { error: e.message || 'Error de conexión', phase: 'push' };
        showToast('Error de conexión: ' + e.message, 'error');
    } finally {
        await hideTransferToast(id, transferResult || { error: 'No se pudo completar la transferencia.', phase: 'push' }, 'push');
    }
}

async function pullRemoteChanges(id) {
    showTransferToast(id, 'pull');
    let transferResult = null;
    try {
        // 23.19-fix: a manual pull must bypass a stale ETag so the full tree
        // can be re-delivered after a failed initial copy to the custodian.
        // Large transfers can take hours; never abort the POST with the default 30s API timeout.
        const resp = await api(`/api/remote-projects/pull?id=${id}&force=1`, { method: 'POST', timeout: 0 });
        if (resp.ok) {
            transferResult = { ok: true, status: resp.status, httpStatus: resp.status, phase: 'pull' };
            const data = await resp.json();
            showToast(data.message || 'Proyecto actualizado', 'success');
            if (data.collaborator_changes && Array.isArray(data.collaborator_changes) && data.collaborator_changes.length > 0) {
                showToast(`Tienes ${data.collaborator_changes.length} cambio(s) pendiente(s) del colaborador para revisar`, 'info');
            }
            try { showSyncCompletedToast('pull', id); } catch (e) { /* best effort */ }
            await loadRemoteProjects();
            // 22.12-11 (task 3): a pull can publish new incoming rows — fire
            // SYNC_INCOMING_CHANGES so any open sentenciador refreshes its
            // matrix off the real event instead of a dead subscription.
            emitIncomingChanges(id, []);
        } else {
            const err = await resp.json().catch(() => ({}));
            transferResult = {
                error: err.error || resp.statusText || String(resp.status || ''),
                status: resp.status,
                httpStatus: resp.status,
                phase: 'pull',
            };
            showToast('Error al actualizar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) {
        transferResult = { error: e.message || 'Error de conexión', phase: 'pull' };
        showToast('Error de conexión: ' + e.message, 'error');
    } finally {
        hideTransferToast(id, transferResult || { error: 'No se pudo completar la transferencia.', phase: 'pull' }, 'pull');
    }
}

async function openProjectFolder(id) {
    try {
        const resp = await api(`/api/projects/open-folder?project_id=${id}`, { method: 'POST' });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || 'No se pudo abrir la carpeta', 'error');
            return;
        }
        const data = await resp.json().catch(() => ({}));
        // Mismo comportamiento esperado que en proyectos remotos: si el backend
        // abre el explorador, mostrar confirmación; si solo devuelve ruta, dar
        // feedback útil sin romper el flujo.
        if (data && (data.opened || data.message === 'Carpeta abierta en el explorador de archivos')) {
            showToast('Carpeta abierta en el explorador de archivos', 'success');
            return;
        }
        if (data && data.path) {
            try {
                await copyToClipboard(data.path);
                showToast('Ruta copiada al portapapeles: ' + data.path, 'info');
                return;
            } catch (_) {}
            const copyBox = prompt('Copia esta ruta manualmente:', data.path);
            if (copyBox !== null) showToast('Ruta lista para copiar', 'info');
            return;
        }
        showToast('Carpeta del proyecto abierta', 'success');
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// G-22.12-3-6: clicking a remote project card opens Windows Explorer at the
// remote project's local_path via the open-folder endpoint (server launches
// explorer.exe). Replaces the redundant configuration tab.
async function openRemoteProjectFolder(id) {
    try {
        const resp = await api(`/api/remote-projects/open-folder?id=${id}`, { method: 'POST' });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || 'No se pudo abrir la carpeta', 'error');
            return;
        }
        showToast('Carpeta abierta en el explorador de archivos', 'success');
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// 22.12-04 (D-03 retarget, T-22.12-11): loadIncomingCount + el intervalo
// incomingCountPollInterval se jubilan — ningun `incoming-count-*` existe en
// el arbol (medido: 0 nodos; el fetch solo alimentaba texto a getElementById
// nulos) y el aviso de entrantes vive en pendingSharesStore (tarea 2). Se
// borra la funcion entera en vez de dejar codigo muerto con llamadas vivas.

// 22.12-03 (D-11): el panel Entrantes legacy del remoto se jubila — la
// revision vive en el sentenciador (openRemoteChangesModal, rol colaborador).
// Se conserva el flujo de decision (decide/download/conflict): solo cae el
// panel inline (y desde 22.12-04 tambien el contador por proyecto).
// 23.17.1-07 (F-5): el modal legacy `#backup-modal` se retira. Su contenido
// se fusiona en la vista única «Copias» del espacio de trabajo, un diálogo
// nativo con el contrato de foco de 23.17-02 y los helpers puros de
// parking-view.js (`renderWorkspaceCopiaRow`/`getWorkspaceCopyLabel`).
function showBackupWindow(id) {
    const modal = document.getElementById('copies-panel-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    modal.dataset.remoteId = String(id);
    bindDialogClose('copies-panel-modal', handleCopiesPanelClose);
    if (!modal.open) modal.showModal();
    loadBackupList(id);
}

function handleCopiesPanelClose() {
    const modal = document.getElementById('copies-panel-modal');
    if (!modal) return;
    const triggerId = modal.dataset.triggerId;
    if (triggerId) {
        const trigger = document.getElementById(triggerId);
        if (trigger) trigger.focus();
    }
}

function closeBackupWindow() {
    const modal = document.getElementById('copies-panel-modal');
    if (modal && modal.open) modal.close();
}

async function loadBackupList(id) {
    const listEl = document.getElementById('copies-list');
    const countEl = document.getElementById('copies-count');
    if (!listEl) return;
    try {
        const resp = await api(`/api/remote-projects/backups?id=${id}`);
        if (!resp.ok) return;
        const data = await resp.json();
        const backups = data.backups || [];
        const copyLabel = getWorkspaceCopyLabel({ rejected: true });
        if (countEl) countEl.textContent = backups.length > 0 ? `(${backups.length})` : '';
        if (!backups.length) {
            listEl.innerHTML = renderEmptyState({ message: 'Sin copias en el espacio de trabajo.' });
            return;
        }
        // Los rechazos conservados en el workspace usan el helper canónico;
        // las copias de seguridad mantienen sus acciones reales de restaurar,
        // descargar y borrar (INV-13: ningún botón muerto).
        const workspaceRows = (data.workspace_copies || [])
            .map(c => renderWorkspaceCopiaRow(c, escapeHtml)).join('');
        listEl.innerHTML = workspaceRows + backups.map(b => {
            const restoredBadge = b.decision === 'restored' ? '<span class="badge-ready">Restaurado</span>' : '';
            const keepBothBadge = b.decision === 'keep_both' ? '<span class="badge-conflict">local</span>' : '';
            return `<div class="incoming-item">
                    <div class="incoming-item-info">
                        <span class="incoming-item-label">${escapeHtml(b.original_path)}${b.size ? ' · ' + humanSize(b.size) : ''}${restoredBadge}${keepBothBadge} · <span class="badge badge-secondary">${escapeHtml(copyLabel)}</span></span>
                        <span style="font-size:var(--fs-sm);color:var(--text-secondary);">${escapeHtml(b.category || '')}${b.created_at ? ' · ' + new Date(b.created_at).toLocaleString() : ''}</span>
                    </div>
                    <span class="incoming-item-actions">
                        <button class="btn btn-primary btn-sm" onclick="restoreBackup(${b.id}, ${id})">Restaurar</button>
                        <button class="btn btn-secondary btn-sm" onclick="downloadBackup(${b.id})">Descargar</button>
                        <button class="btn btn-danger btn-sm" onclick="deleteBackup(${b.id}, ${id})">Borrar</button>
                    </span>
                </div>`;
        }).join('');
    } catch (e) { console.error('Copies render error:', e); }
}

async function restoreBackup(id, projectId) {
    if (!await ConfirmationModal.show('Restaurar esta copia sobre el archivo actual?')) return;
    try {
        const resp = await api('/api/remote-projects/backups/restore', {
            method: 'POST',
            body: JSON.stringify({ id }),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || 'Copia restaurada', 'success');
            await loadBackupList(projectId);
            await loadRemoteProjects();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al restaurar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

async function downloadBackup(id) {
    try {
        const resp = await api(`/api/remote-projects/backups/download?id=${id}`);
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al descargar: ' + (err.error || resp.status), 'error');
            return;
        }
        const blob = await resp.blob();
        const disposition = resp.headers.get('Content-Disposition') || '';
        const match = disposition.match(/filename="?([^";]+)"?/);
        const filename = match ? match[1] : `backup-${id}`;
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = filename;
        document.body.appendChild(a);
        a.click();
        a.remove();
        URL.revokeObjectURL(url);
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

async function deleteBackup(id, projectId) {
    if (!await ConfirmationModal.show('Borrar esta copia de seguridad?')) return;
    try {
        const resp = await api('/api/remote-projects/backups/delete', {
            method: 'POST',
            body: JSON.stringify({ id }),
        });
        if (resp.ok) {
            showToast('Copia borrada', 'success');
            await loadBackupList(projectId);
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al borrar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// 22.12-03 (D-11): renderIncoming retirado con el panel Entrantes legacy.
// La revision remota vive en el sentenciador (rol colaborador). El flujo de
// decision (decideIncoming/decideAllIncoming/downloadIncoming/showConflictModal)
// sigue definido y expuesto: sus endpoints continuan vivos para la 22.12-04.

function showConflictModal(changeId, projectId, path, size, hash) {
    const overlay = document.createElement('div');
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-labelledby', 'conflict-modal-title');
    overlay.className = 'conflict-modal-overlay';
    overlay.innerHTML = `
        <div class="conflict-modal-box">
            <div class="conflict-modal-header">
                <h3 id="conflict-modal-title">⚠ Conflicto detectado</h3>
                <button class="btn btn-ghost btn-sm" onclick="releaseFocusTrap(this.closest('[role=dialog]'));this.closest('[role=dialog]').remove()">×</button>
            </div>
            <p class="conflict-modal-description">El archivo local <strong>${path}</strong> (${humanSize(size)}) ha sido modificado y difiere de la versión entrante.</p>
            <p class="conflict-modal-hash">Hash local ≠ Hash entrante (${hash.substring(0, 16)}...)</p>
            
            <!-- Tabs -->
            <div class="conflict-tab-bar" role="tablist" aria-label="Resolución de conflicto">
                <button class="conflict-tab-btn active" role="tab" aria-selected="true" aria-controls="conflict-tab-resolve" id="tab-resolve" data-tab="resolve">Resolver</button>
                <button class="conflict-tab-btn" role="tab" aria-selected="false" aria-controls="conflict-tab-diff" id="tab-diff" data-tab="diff">Diff</button>
            </div>
            
            <!-- Resolver tab -->
            <div class="conflict-tab-content active" role="tabpanel" aria-labelledby="tab-resolve" id="conflict-tab-resolve" data-tab="resolve">
                <div class="conflict-actions">
                    <button class="btn btn-secondary btn-sm" data-testid="conflict-cancel-btn" data-action="cancel" data-change-id="${changeId}" data-project-id="${projectId}">Cancelar</button>
                    <button class="btn btn-warning btn-sm" data-testid="conflict-keep-both-btn" data-action="keep_both" data-change-id="${changeId}" data-project-id="${projectId}">Mantener ambos</button>
                    <button class="btn btn-primary btn-sm" data-testid="conflict-overwrite-btn" data-action="overwrite" data-change-id="${changeId}" data-project-id="${projectId}">Sobrescribir</button>
                </div>
            </div>
            
            <!-- Diff tab -->
            <div class="conflict-tab-content" role="tabpanel" aria-labelledby="tab-diff" id="conflict-tab-diff" data-tab="diff">
                <div id="conflict-diff-${changeId}" class="conflict-diff-container">
                    <p class="conflict-diff-placeholder">Cargando diff...</p>
                </div>
            </div>
        </div>
    `;
    document.body.appendChild(overlay);
    trapFocus(overlay);
    
    // Tab switching
    overlay.querySelectorAll('.conflict-tab-btn').forEach(btn => {
        btn.addEventListener('click', () => {
            overlay.querySelectorAll('.conflict-tab-btn').forEach(b => {
                b.classList.remove('active');
                b.setAttribute('aria-selected', 'false');
            });
            btn.classList.add('active');
            btn.setAttribute('aria-selected', 'true');
            
            const tab = btn.dataset.tab;
            overlay.querySelectorAll('.conflict-tab-content').forEach(c => {
                c.classList.toggle('active', c.dataset.tab === tab);
            });
            
            if (tab === 'diff') {
                loadConflictDiff(changeId, projectId);
            }
        });
    });
    
    // Close on overlay click
    overlay.addEventListener('click', (e) => {
        if (e.target === overlay) overlay.remove();
    });
}

// normalizeDiffPayload accepts either the nested shape the Go handlers actually
// return ({"change_id","path","category","diff":{"is_text","diff":...}}) or a
// flat one. The JS used to read data.is_text / data.diff at the top level while
// every handler nested them, so the Diff tab always fell through to
// "Error cargando diff: unknown". Normalizing here keeps one renderer for both
// the collaborator (incoming/diff) and owner (sync/pending-diff) endpoints.
function normalizeDiffPayload(data) {
    if (!data) return null;
    const inner = (data.diff && typeof data.diff === 'object') ? data.diff : data;
    // The metadata table names the other side "remote" in incoming/diff and
    // "incoming" in sync/pending-diff.
    const other = inner.incoming || inner.remote || null;
    return { inner, other };
}

function renderDiffInto(container, data) {
    const norm = normalizeDiffPayload(data);
    if (!norm) {
        container.innerHTML = renderEmptyState({ message: 'Error cargando diff', hint: 'El servidor no devolvió contenido para comparar.' });
        return;
    }
    const inner = norm.inner;
    if (inner.is_text && Array.isArray(inner.diff)) {
        container.innerHTML = '<div class="diff-container">' +
            inner.diff.map(line => {
                const cls = line.type === 'delete' ? 'diff-line delete' : (line.type === 'insert' ? 'diff-line insert' : 'diff-line');
                const prefix = line.type === 'delete' ? '−' : (line.type === 'insert' ? '+' : ' ');
                return `<div class="${cls}"><span class="diff-line-prefix">${prefix}</span>${escapeHtml(line.value)}</div>`;
            }).join('') + '</div>';
        return;
    }
    const l = inner.local;
    const o = norm.other;
    if (l && o) {
        container.innerHTML = `
            <table class="diff-meta-table">
                <thead><tr><th>Propiedad</th><th>Local</th><th>Entrante</th></tr></thead>
                <tbody>
                    <tr><td>Existe</td><td>${l.exists ? 'Sí' : 'No'}</td><td>${o.exists === false ? 'No' : 'Sí'}</td></tr>
                    <tr><td>Tamaño</td><td>${l.exists ? humanSize(l.size) : 'N/A'}</td><td>${o.size != null ? humanSize(o.size) : 'N/A'}</td></tr>
                    <tr><td>Hash (SHA-256)</td><td style="font-family:monospace;font-size:var(--fs-xs);">${l.hash || 'N/A'}</td><td style="font-family:monospace;font-size:var(--fs-xs);">${o.hash || 'N/A'}</td></tr>
                    <tr><td>Acción</td><td>—</td><td>${escapeHtml(o.action || '')}</td></tr>
                </tbody>
            </table>
        `;
        return;
    }
    container.innerHTML = renderEmptyState({ message: 'Error cargando diff', hint: 'Formato de comparación no reconocido.' });
}

async function loadConflictDiff(changeId, projectId) {
    const container = document.getElementById(`conflict-diff-${changeId}`);
    if (!container) return;

    try {
        const resp = await api(`/api/remote-projects/incoming/diff?id=${changeId}`);
        if (!resp.ok) throw new Error('Failed to load diff');
        renderDiffInto(container, await resp.json());
    } catch (e) {
        container.innerHTML = renderEmptyState({ message: 'Error cargando diff', hint: escapeHtml(e.message || 'Error inesperado.'), action: { variant: 'outline', onclick: 'void 0', text: 'Reintentar' } });
        // The retry target is not a global handler: bind it locally instead of
        // interpolating ids into an inline onclick (T-23.1-13).
        const retryBtn = container.querySelector('.empty-state-action button');
        if (retryBtn) retryBtn.onclick = () => loadConflictDiff(changeId, projectId);
    }
}

// loadPendingDiff feeds the owner-side modal. Same renderer as the
// collaborator side: the endpoints deliberately share the response shape.
async function loadPendingDiff(changeId, containerId) {
    const container = document.getElementById(containerId);
    if (!container) return;
    try {
        const resp = await api(`/api/sync/pending-diff?change_id=${changeId}`);
        if (!resp.ok) throw new Error('No se pudo cargar el diff');
        renderDiffInto(container, await resp.json());
    } catch (e) {
        container.innerHTML = renderEmptyState({ message: 'Error cargando diff', hint: escapeHtml(e.message || 'Error inesperado.'), action: { variant: 'outline', onclick: 'void 0', text: 'Reintentar' } });
        const retryBtn = container.querySelector('.empty-state-action button');
        if (retryBtn) retryBtn.onclick = () => loadPendingDiff(changeId, containerId);
    }
}

function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

async function resolveConflict(changeId, projectId, resolution, btn) {
    // La clase del overlay es `conflict-modal-overlay`; `.conflict-modal` no
    // existe y closest() devolvía null -> TypeError al leer .parentElement.
    const overlay = btn.closest('.conflict-modal-overlay');
    const originalText = btn.textContent;
    btn.textContent = 'Procesando...';
    btn.disabled = true;
    
    try {
        const resp = await api('/api/remote-projects/incoming/decide', {
            method: 'POST',
            body: JSON.stringify({ 
                id: changeId, 
                decision: 'accept',
                conflict_resolution: resolution 
            }),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || 'Conflicto resuelto', 'success');
            releaseFocusTrap(overlay);
            overlay.remove();
            await loadRemoteProjects();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { 
        showToast('Error de conexión: ' + e.message, 'error'); 
    } finally {
        btn.textContent = originalText;
        btn.disabled = false;
    }
}

// showOwnerConflictModal is the owner-side counterpart of showConflictModal.
// The collaborator modal handles changes arriving FROM the owner; this one
// handles a collaborator's push sitting in the owner's own pending list, where
// the owner can keep their local version immediately instead of applying the
// collaborator's bytes and waiting out the 24h revert window.
function showOwnerConflictModal(changeId, projectId, path) {
    const safePath = escapeHtml(path);
    const overlay = document.createElement('div');
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-labelledby', 'owner-conflict-title');
    overlay.className = 'conflict-modal-overlay';
    overlay.innerHTML = `
        <div class="conflict-modal-box">
            <div class="conflict-modal-header">
                <h3 id="owner-conflict-title">⚠ Conflicto con un cambio entrante</h3>
                <button class="btn btn-ghost btn-sm" onclick="releaseFocusTrap(this.closest('[role=dialog]'));this.closest('[role=dialog]').remove()">×</button>
            </div>
            <p class="conflict-modal-description">
                Editaste <strong>${safePath}</strong> sin marcar el proyecto, y otra persona subió otra versión del mismo archivo.
                Elige qué versión conservar. <em>Mantener la mía</em> no espera la ventana de revisión.
            </p>

            <div class="conflict-tab-bar" role="tablist" aria-label="Resolución de conflicto">
                <button class="conflict-tab-btn active" role="tab" aria-selected="true" aria-controls="owner-conflict-tab-merged" id="owner-tab-merged" data-otab="merged">Merge manual</button>
                <button class="conflict-tab-btn" role="tab" aria-selected="false" aria-controls="owner-conflict-tab-diff" id="owner-tab-diff" data-otab="diff">Diff</button>
            </div>

            <div class="conflict-tab-content active" role="tabpanel" aria-labelledby="owner-tab-merged" id="owner-conflict-tab-merged" data-otab="merged">
                <label for="owner-merge-${changeId}" style="display:block;margin-bottom:var(--space-2);font-size:var(--fs-sm);color:var(--text-secondary);">
                    Resultado de la fusión (pégalo y edítalo aquí):
                </label>
                <textarea id="owner-merge-${changeId}" rows="12" spellcheck="false"
                    style="width:100%;font-family:var(--font-mono,monospace);font-size:var(--fs-sm);padding:var(--space-2);border:1px solid var(--border);border-radius:var(--radius-md);background:var(--surface);color:var(--text);resize:vertical;"
                    aria-label="Contenido fusionado"></textarea>
                <p class="conflict-diff-placeholder" style="margin-top:var(--space-2);">
                    Se guardará una copia de seguridad de tu versión actual antes de escribir.
                </p>
                <div class="conflict-actions" style="margin-top:var(--space-3);">
                    <button class="btn btn-ghost btn-sm" data-action="cancel">Cancelar</button>
                    <button class="btn btn-secondary btn-sm" data-testid="owner-resolve-mine-btn" data-action="mine" data-change-id="${changeId}" data-project-id="${projectId}">Mantener la mía</button>
                    <button class="btn btn-warning btn-sm" data-testid="owner-resolve-theirs-btn" data-action="theirs" data-change-id="${changeId}" data-project-id="${projectId}">Aceptar la del colaborador</button>
                    <button class="btn btn-primary btn-sm" data-testid="owner-resolve-merged-btn" data-action="merged" data-change-id="${changeId}" data-project-id="${projectId}">Guardar merge manual</button>
                </div>
            </div>

            <div class="conflict-tab-content" role="tabpanel" aria-labelledby="owner-tab-diff" id="owner-conflict-tab-diff" data-otab="diff">
                <div id="owner-diff-${changeId}" class="conflict-diff-container">
                    <p class="conflict-diff-placeholder">Cargando diff...</p>
                </div>
            </div>
        </div>
    `;
    document.body.appendChild(overlay);
    trapFocus(overlay);

    // The merge textarea starts from the owner's local file so a merge is a real
    // starting point rather than an empty box.
    api(`/api/sync/pending-diff?change_id=${changeId}`).then(r => r.json()).then(data => {
        const ta = overlay.querySelector(`#owner-merge-${changeId}`);
        if (!ta) return;
        // Seed the editor with the owner's current bytes so a merge starts from a
        // real file rather than an empty box. Absent for metadata diffs.
        if (data && typeof data.local_content === 'string' && data.local_content) {
            ta.value = data.local_content;
        }
    }).catch(() => {});

    overlay.querySelectorAll('.conflict-tab-btn').forEach(btn => {
        btn.addEventListener('click', () => {
            overlay.querySelectorAll('.conflict-tab-btn').forEach(b => {
                b.classList.remove('active');
                b.setAttribute('aria-selected', 'false');
            });
            btn.classList.add('active');
            btn.setAttribute('aria-selected', 'true');

            const tab = btn.dataset.otab;
            overlay.querySelectorAll('.conflict-tab-content').forEach(c => {
                c.classList.toggle('active', c.dataset.otab === tab);
            });

            if (tab === 'diff') {
                loadPendingDiff(changeId, `owner-diff-${changeId}`);
            }
        });
    });

    overlay.addEventListener('click', (e) => {
        if (e.target === overlay) overlay.remove();
    });
}

async function resolveOwnerConflict(changeId, projectId, resolution, btn) {
    const overlay = btn.closest('.conflict-modal-overlay');
    const originalText = btn.textContent;
    btn.textContent = 'Procesando...';
    btn.disabled = true;

    const payload = { project_id: projectId, change_id: changeId, resolution };
    if (resolution === 'merged') {
        const ta = document.getElementById(`owner-merge-${changeId}`);
        payload.merged_content = ta ? ta.value : '';
    }

    try {
        const resp = await api('/api/sync/resolve', {
            method: 'POST',
            body: JSON.stringify(payload),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || 'Conflicto resuelto', 'success');
            if (overlay) overlay.remove();
            // 22.11-05 (D-07): Pendientes ya no existe — el sentenciador es la
            // superficie de refresco. Solo se repinta si su modal esta abierto
            // para este proyecto (re-init recarga la matriz).
            const changesModal = document.getElementById('changes-modal');
            if (changesModal && changesModal.classList.contains('active')
                && typeof window.initSentenciador === 'function'
                && currentProject && currentProject.id === projectId) {
                const role = isOwnedByMe(currentProject) ? 'owner' : 'collaborator';
                window.initSentenciador(currentProject.id, role).catch(() => {});
            }
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status), 'error');
            btn.textContent = originalText;
            btn.disabled = false;
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
        btn.textContent = originalText;
        btn.disabled = false;
    }
}

async function decideAllIncoming(id, decision) {
    const verb = decision === 'accept' ? 'Aceptar' : 'Rechazar';
    const note = decision === 'accept'
        ? ' Los cambios en conflicto conservarán tu versión local (copia de seguridad).'
        : ' Los archivos entrantes en conflicto no se descargarán.';
    if (!await ConfirmationModal.show(`¿${verb} todos los cambios entrantes?${note}`)) return;
    try {
        const resp = await api('/api/remote-projects/incoming/decide-all', {
            method: 'POST',
            body: JSON.stringify({ remote_project_id: id, decision }),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || `${verb}dos todos`, 'success');
            // EXTRA2: la decisión retira filas del parking; repintar ya.
            await refreshPendingState();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
    // 22.12-03 (D-11): sin panel Entrantes que repintar; solo el repaint
    // habitual (el sentenciador recarga su matriz al abrirse y tras cada
    // accion propia via executeAction).
    await loadRemoteProjects();
}

async function decideIncoming(id, decision = 'accept') {
    try {
        const resp = await api('/api/remote-projects/incoming/decide', {
            method: 'POST',
            body: JSON.stringify({ id, decision }),
        });
        if (resp.ok) {
            const data = await resp.json();
            // INV-12: solo afirmamos "aplicado" cuando el cambio realmente se
            // aplico en el arbol canonico (count > 0), no ante cualquier 2xx.
            // Si el backend indica que el cambio sigue parked (sin aplicar),
            // el toast refleja ese estado honesto en vez de "aplicado".
            const applied = decision === 'accept' && data && data.count > 0;
            if (applied) {
                showToast(data.message || 'Cambio aceptado', 'success');
            } else if (decision === 'accept') {
                showToast(data.message || 'Cambio aceptado (pendiente en el arbol)', 'info');
            } else {
                showToast(data.message || 'Cambio rechazado', 'success');
            }
            await loadRemoteProjects();
            // EXTRA2: el cambio deja de estar pendiente en cuanto se decide.
            await refreshPendingState();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

async function downloadIncoming(changeId, projectId) {
    try {
        const resp = await api('/api/remote-projects/incoming/download', {
            method: 'POST',
            body: JSON.stringify({ id: changeId, project_id: projectId }),
        });
        if (resp.ok) {
            const data = await resp.json();
            // INV-12: solo afirmamos "Descarga completada" cuando hay confirmacion
            // real de que la descarga concluyo (ack de bytes recibidos), no ante
            // cualquier 2xx. Sin confirmacion, toast honesto de pendiente.
            if (data && data.downloaded === true) {
                showToast(data.message || 'Descarga completada', 'success');
            } else {
                showToast(data.message || 'Descarga recibida (pendiente de confirmacion)', 'info');
            }
            await loadRemoteProjects();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

function humanSize(bytes) {
    if (!bytes) return '';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = 0;
    let v = bytes;
    while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
    return v.toFixed(v >= 10 || i === 0 ? 0 : 1) + ' ' + units[i];
}

// 18-03 (D-18-12): relative es-ES "last checked" text for chip tooltips.
// Parses an RFC3339 string, diffs against Date.now(), formats with plain
// arithmetic (no Intl.RelativeTimeFormat per the repo's vanilla state).
// Returns "" on parse failure so a missing timestamp yields an empty tooltip.
function formatLastChecked(iso) {
    if (!iso) return '';
    const t = Date.parse(iso);
    if (Number.isNaN(t)) return '';
    const secs = Math.max(0, Math.floor((Date.now() - t) / 1000));
    if (secs < 60) return 'hace ' + secs + ' s';
    if (secs < 3600) return 'hace ' + Math.floor(secs / 60) + ' min';
    return 'hace ' + Math.floor(secs / 3600) + ' h';
}

// 22.11-05 (D-11): rustic-but-safe relocation with mandatory close. Both
// own and remote projects go paste path -> warning modal (mandatory
// app-close copy) -> PUT with the relocate flag -> app close -> manual move
// by the user -> reopen. Offered from the tab toolbar and the Mas menu.
async function changeRemoteLocation(id) {
    let current = '';
    for (const tid of Object.keys(tabStates || {})) {
        const st = tabStates[tid];
        if (st && st.remoteProject && st.remoteProject.id === id) {
            current = st.remoteProject.local_path || '';
            break;
        }
    }
    openRelocateModal('remote', id, current);
}

async function changeProjectLocation() {
    if (!currentProject) return;
    openRelocateModal('own', currentProject.id, currentProject.storage_path || '');
}

let relocateTarget = null; // {kind:'own'|'remote', id}

function openRelocateModal(kind, id, currentPath) {
    relocateTarget = { kind, id };
    const modal = document.getElementById('relocate-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    const input = document.getElementById('relocate-path');
    input.value = currentPath || '';
    const currentEl = document.getElementById('relocate-current');
    if (currentEl) currentEl.textContent = currentPath || 'Sin ubicación asignada';
    // The destination does not exist yet (manual move after close), so the
    // mark stays informational and the save rides the relocate flag.
    setupServerPathPicker('relocate-path', 'relocate-path-list', 'relocate-path-mark', { allowMissing: true });
    modal.classList.add('active');
    trapFocus(modal);
    refreshBrowseSuggestions('relocate-path', 'relocate-path-list', 'relocate-path-mark');
    input.focus();
    input.select();
}

function confirmRelocate() {
    const input = document.getElementById('relocate-path');
    const location = input ? input.value.trim() : '';
    if (!location) { showToast('Pega la nueva ruta donde moverás la carpeta', 'warning'); return; }
    showRelocationWarning(location);
}

// Mandatory app-close warning (UI-SPEC copywriting contract, verbatim copy
// for the close line): delete-with-preview tone — what will happen, and the
// manual move the user must do with the app closed.
function showRelocationWarning(location) {
    const name = currentProject && relocateTarget && relocateTarget.kind === 'own'
        ? currentProject.name
        : 'el proyecto';
    const overlay = document.createElement('div');
    overlay.className = 'modal active';
    overlay.id = 'relocation-warning-modal';
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-labelledby', 'reloc-warn-title');
    overlay.innerHTML = `
        <div class="modal-content">
            <h3 id="reloc-warn-title">Cambiar ubicación del proyecto</h3>
            <p class="text-secondary text-sm">Se apuntará ${escapeHtml(name)} a <code class="font-mono text-xs">${escapeHtml(location)}</code>. <strong>No se mueve ningún fichero</strong>: solo cambia la ruta servida.</p>
            <p class="text-secondary text-sm"><strong>La app se va a cerrar. Mueve la carpeta a mano a la nueva ruta y vuelve a abrir EspejoSync.</strong></p>
            <div class="modal-actions">
                <button type="button" class="btn btn-secondary" data-action="cancel">Cancelar</button>
                <button type="button" class="btn btn-danger" data-action="confirm">Guardar y cerrar la app</button>
            </div>
        </div>`;
    document.body.appendChild(overlay);

    const onKey = (e) => {
        if (e.key === 'Escape') { e.preventDefault(); closeRelocationWarning(overlay); }
    };
    document.addEventListener('keydown', onKey);

    overlay.querySelector('[data-action="cancel"]').onclick = () => closeRelocationWarning(overlay);
    overlay.querySelector('[data-action="confirm"]').onclick = async () => {
        document.removeEventListener('keydown', onKey);
        overlay.remove();
        releaseFocusTrap(overlay);
        await doRelocate(location);
    };
    trapFocus(overlay);
    overlay.querySelector('[data-action="cancel"]').focus();
}

function closeRelocationWarning(overlay) {
    if (!overlay) return;
    document.body.contains(overlay) && overlay.remove();
    releaseFocusTrap(overlay);
}

async function doRelocate(location) {
    if (!relocateTarget) return;
    const { kind, id } = relocateTarget;
    try {
        const url = kind === 'own' ? '/api/projects/location' : '/api/remote-projects';
        const body = kind === 'own'
            ? { project_id: id, location, relocate: true }
            : { id, local_path: location, relocate: true };
        const resp = await api(url, { method: 'PUT', body: JSON.stringify(body) });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            // UI-SPEC rejection copy surfaces verbatim; the relocate modal
            // stays open so the path can be corrected.
            showToast(err.error || 'Error: ' + resp.status, 'error');
            return;
        }
        closeModal('relocate-modal');
        if (kind === 'own' && currentProject && currentProject.id === id) {
            const data = await resp.json().catch(() => ({}));
            if (data.storage_path) currentProject.storage_path = data.storage_path;
        }
        // Fire-and-forget: the server answers 200 first and exits right
        // after, so the fetch racing the shutdown may reject — either way
        // the app is closing as warned.
        try {
            await api('/api/app/close', { method: 'POST', body: '{}' });
        } catch (e) { /* the shutdown won the race; that is the point */ }
        showToast('Ubicación guardada. Cerrando la app para que muevas la carpeta…', 'info');
    } catch (e) { showToast('Error de conexión', 'error'); }
}

// pullNewRemoteProject / pullNewRemoteProjectById were removed in 22.6-B1.
// Both re-listed the remote projects and matched on server_url+project_id (or
// took an id the accept response never carried) to fire the first pull from
// the browser. A miss there was silent: the project was registered but stayed
// empty until the user pressed "Actualizar". The server now starts the
// transfer and returns the id — see trackBackgroundSync.

// trackBackgroundSync follows a first transfer the server started on its own
// (22.6-B1). It never blocks on the transfer itself. The shared transferStore
// owns progress; on completion we reconcile `resolveRowStatus` before any toast.
// `active:false` alone is not success; retained/dismissed rows are not removed.
function resolveTransferRowStatus(remoteProjectId, statusOverride = null) {
    const key = String(remoteProjectId);
    const st = statusOverride || transferStore.state[remoteProjectId] || transferStore.state[key] || { active: false, phase: null };
    // A retired/terminal row must never produce a failure toast.
    if (st && st.idle === true) return { status: 'neutral', cause: '' };
    const activity = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
    const actionResult = transferActionResults[key] || (st && st.actionResult) || null;
    try {
        return resolveRowStatus(st, activity, actionResult);
    } catch (_) {
        return { status: 'fallido', cause: transferFailureCause(st, actionResult) };
    }
}

async function trackBackgroundSync(remoteProjectId) {
    if (!remoteProjectId) return;
    // startPolling resets per-attempt `ok` / `error`, matching sync_* cache and
    // loaded flag before polling; retained rows do not leak an earlier attempt.
    // No ad-hoc refresh loop: `Promise.race`, `loadRemoteProjects()`, and the
    // old per-refresh timeout are replaced by `transferStore.onCompleteOnce`.
    transferStore.startPolling(remoteProjectId, 'pull');
    transferStore.onCompleteOnce(remoteProjectId, () => {
        // Dismissed rows are hidden UI-only; never print success/failure for them.
        if (transferDismissed.has(String(remoteProjectId))) return;
        const resolved = resolveTransferRowStatus(remoteProjectId);
        if (resolved.status === 'completado') {
            // Only real matching success / current ack, not inactive, prints success.
            try { showSyncCompletedToast('pull', remoteProjectId); } catch (e) { /* best effort */ }
            return;
        }
        if (resolved.status === 'fallido') {
            const cause = resolved.cause || 'No se pudo completar la transferencia.';
            try { showToast('La sincronización no se pudo completar: ' + cause, 'error'); } catch (e) { /* best effort */ }
        }
        // `reintentando`, `neutral`, inactive-only, and disappeared ids must not
        // print success or a stale "continues in background" message.
    });
}

// removeRemoteProject drops the remote project AND the state that only existed
// to serve it (22.6-B2). Before this, removing one left the inbox, the
// half-downloaded staging area and the orphan backup rows behind, which is what
// the user saw as "se queda contenido y carpetas raras".
async function removeRemoteProject(id) {
    let preview = null;
    try {
        const resp = await api(`/api/remote-projects?inspect=${id}`);
        if (resp.ok) preview = await resp.json();
    } catch (e) { /* preview is a nicety; never block the removal on it */ }

    const scope = await RemotePurgeModal.show(
        preview?.project_name, preview?.local_path, preview?.rows);
    if (!scope) return;

    try {
        const resp = await api(`/api/remote-projects?id=${id}&scope=${scope}`, { method: 'DELETE' });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || ('Error al quitar el proyecto remoto (' + resp.status + ')'), 'error');
            return;
        }
        const data = await resp.json().catch(() => ({}));
        if (data.quarantined_to) {
            showToast('Proyecto quitado. La carpeta se ha apartado a: ' + data.quarantined_to, 'success');
        } else {
            showToast('Proyecto quitado y estado interno eliminado', 'success');
        }
        await loadRemoteProjects();
    } catch (e) { showToast('Error al quitar proyecto remoto', 'error'); }
}

async function createProject() {
    const name = document.getElementById('project-name').value;
    const desc = document.getElementById('project-desc').value;
    const storage = document.getElementById('project-storage').value.trim();
    if (!name) { showToast('Nombre del proyecto requerido', 'warning'); return; }
    if (!storage) { showToast('La ubicación física es obligatoria. Indica la carpeta local donde vivirán los archivos del proyecto.', 'warning'); return; }
    // F-UAT-08 (owner 2026-10-13): project creation scans the manifest and
    // takes seconds — a second click while the first POST is in flight
    // created a duplicate project. In-flight guard, restored on every exit.
    const btn = document.querySelector('#create-project-modal [data-testid="create-project-btn"]');
    if (btn && btn.disabled) return;
    if (btn) { btn.disabled = true; btn.textContent = 'Creando…'; }
    try {
        const response = await api('/api/projects', {
            method: 'POST',
            body: JSON.stringify({ name, description: desc, storage_path: storage }),
        });
        if (response.ok) {
            closeModal('create-project-modal');
            document.getElementById('project-name').value = '';
            document.getElementById('project-desc').value = '';
            document.getElementById('project-storage').value = '';
            markProjectStorageExists(null);
            await loadDashboard();
        } else {
            const body = await response.json().catch(() => ({}));
            // 22.11-01 (D-10): the server rejection string IS the UI-SPEC
            // save-time copy — toast it verbatim, never prefixed.
            if (response.status === 400 && body.error && body.error.indexOf('no existe en el servidor') !== -1) {
                showToast(body.error, 'error');
            } else {
                showToast('Error al crear proyecto: ' + (body.error || response.status), 'error');
            }
        }
    } catch (e) {
        console.error('createProject error:', e);
        showToast('Error de conexión: ' + e.message, 'error');
    } finally {
        if (btn) { btn.disabled = false; btn.textContent = 'Crear'; }
    }
}

async function openProject(id, name) {
    try {
        const response = await api(`/api/projects?id=${id}`);
        const project = await response.json();

        openProjectTab(id, name);
        tabStates[`project-${id}`].currentProject = project;
        currentProject = project;

        const tabId = `project-${id}`;
        const nameEl = document.getElementById(`pd-name-${tabId}`);
        const descEl = document.getElementById(`pd-desc-${tabId}`);
        const storageEl = document.getElementById(`pd-storage-${tabId}`);
        if (nameEl) nameEl.textContent = project.name;
        if (descEl) descEl.textContent = project.description || '';
        if (storageEl) {
            // F-1/INV-16: nombre final de carpeta y escapeHtml; nunca la ruta absoluta.
            const { storage_path: storagePath } = project || {};
            const folderName = storagePath ? String(storagePath).split(/[\\/]/).filter(Boolean).pop() : '';
            storageEl.innerHTML = folderName
                ? `<span>${escapeHtml(folderName)}</span>`
                : '<span style="color:var(--warning,#ff9800)">Sin ubicación asignada</span>';
            storageEl.classList.remove('u-js-hidden'); storageEl.style.display = '';
        }

        const capsOpen = await projectActionCapabilities(id);
        const authorityOpen = hasMatrixAuthority(capsOpen, id);
        const btnInvite = document.getElementById(`pd-btn-invite-${tabId}`);
        if (btnInvite) btnInvite.style.display = authorityOpen && matrixActionAllowed(capsOpen, 'invite') ? '' : 'none';
        // 22.11-05 (D-05): owner-only crown affordance, like Invitar/Eliminar.
        const btnCorona = document.getElementById(`pd-btn-corona-${tabId}`);
        if (btnCorona) btnCorona.style.display = authorityOpen && matrixActionAllowed(capsOpen, 'corona') ? '' : 'none';
        const btnDelete = document.getElementById(`pd-btn-delete-${tabId}`);
        if (btnDelete) btnDelete.style.display = authorityOpen && matrixActionAllowed(capsOpen, 'delete') ? '' : 'none';
        const btnLock = document.getElementById(`pd-btn-lock-${tabId}`);
        if (btnLock) {
            btnLock.style.display = authorityOpen && matrixActionAllowed(capsOpen, 'lock') ? '' : 'none';
            // Hydrate persisted lock state so the toggle survives reload
            // (currentProject.LockedUntilSynced was read by GetProjectByID).
            const isLocked = project.LockedUntilSynced || project.locked_until_synced;
            // EXTRA3: la etiqueta, el aria-checked y la clase del icono salen
            // del MISMO dato hidratado; antes el texto se quedaba desfasado.
            btnLock.setAttribute('aria-checked', isLocked ? 'true' : 'false');
            btnLock.innerHTML = isLocked ? '🔒 Bloqueado' : '🔒 Bloquear';
            btnLock.title = isLocked ? 'Desbloquear proyecto' : 'Bloquear hasta sincronizar';
            btnLock.classList.toggle('is-locked', !!isLocked);
            btnLock.classList.toggle('dash-lock-locked', !!isLocked);
            // EXTRA3: same initialiser as syncLockedUi — locked → btn-warning,
            // unlocked → btn-secondary. No lilac/yellow overlap on first render.
            btnLock.className = `btn ${isLocked ? 'btn-warning dash-lock-locked is-locked' : 'btn-secondary'} btn-sm`;
            const cachedProject = dashboardProjectsCache.find(p => p && Number(p.id) === Number(id));
            if (cachedProject) { cachedProject.LockedUntilSynced = !!isLocked; cachedProject.locked_until_synced = !!isLocked; }
        }
        const btnForceSync = document.getElementById(`pd-btn-force-sync-${tabId}`);
        if (btnForceSync) btnForceSync.style.display = authorityOpen ? '' : 'none';
        const btnSendServer = document.getElementById(`pd-btn-send-server-${tabId}`);
        if (btnSendServer) btnSendServer.style.display = (authorityOpen && matrixActionAllowed(capsOpen, 'host')) ? '' : 'none';
        // 23.4 gap: server send toggle in project tab.
        if (authorityOpen) updateProjectServerToggle(tabId, id);

        filesCurrentPath = '/';
        tabStates[tabId].filesCurrentPath = '/';
        filesLoadDir();
    } catch (e) { showToast('Error al cargar proyecto', 'error'); }
}

// 22.11-05 (D-11): changeProjectLocation now opens the rustic relocation
// modal (defined next to changeRemoteLocation above); the native-picker live
// re-point is gone.

// 22.8-05 R8: pre-PUT confirm dialog with the "cambiar ubicacion" avisos. The
// three warnings the PLAN requires: empty folder (aviso, no bloqueo), folder
// with files (advertencia, no bloqueo), and the migration-with-app-off case
// (documented in the fixed text below). The PUT only happens on Confirm.
// This function is also the seam the e2e drives for the empty-vs-populated
// branches: Playwright cannot drive the native picker towards an empty folder
// (webkitdirectory yields no name there), so the empty branch is covered by
// calling this exact dialog with fileCount=0.
// 22.11-05 (D-11): the live re-point (showLocationChangeConfirm +
// applyProjectLocation) is replaced by the rustic relocation flow above:
// paste path -> mandatory app-close warning -> PUT with relocate flag ->
// app close -> manual move -> reopen.



// EXTRA3: estado de bloqueo compartido por el dashboard y la pestaña del
// proyecto. Sin él, la etiqueta "Bloqueado" se quedaba con el texto previo tras
// cada repintado (INV-13: el rótulo debía mentir menos que el botón).
function isProjectLockedState(projectId) {
    const pid = Number(projectId);
    const cached = dashboardProjectsCache.find(p => p && Number(p.id) === pid);
    if (cached) return !!(cached.LockedUntilSynced || cached.locked_until_synced);
    if (currentProject && Number(currentProject.id) === pid) {
        return !!(currentProject.LockedUntilSynced || currentProject.locked_until_synced);
    }
    return false;
}

function syncLockedUi(projectId, locked, explicitBtn) {
    const pid = Number(projectId);
    const cached = dashboardProjectsCache.find(p => p && Number(p.id) === pid);
    if (cached) { cached.LockedUntilSynced = locked; cached.locked_until_synced = locked; }
    if (currentProject && Number(currentProject.id) === pid) {
        currentProject.LockedUntilSynced = locked;
        currentProject.locked_until_synced = locked;
    }
    Object.keys(tabStates || {}).forEach(key => {
        const st = tabStates[key];
        if (st && st.currentProject && Number(st.currentProject.id) === pid) {
            st.currentProject.LockedUntilSynced = locked;
            st.currentProject.locked_until_synced = locked;
        }
    });

    const lockButtons = [...document.querySelectorAll(`[data-lock-project="${pid}"]`)];
    if (explicitBtn && !lockButtons.includes(explicitBtn)) lockButtons.push(explicitBtn);
    lockButtons.forEach(btn => {
        const card = btn.closest('.dash-card');
        if (card) card.dataset.locked = locked ? 'true' : 'false';
        btn.setAttribute('aria-checked', locked ? 'true' : 'false');
        btn.classList.toggle('is-locked', locked);
        btn.classList.toggle('dash-lock-locked', locked);
        btn.classList.toggle('btn-warning', locked);
        btn.classList.toggle('btn-secondary', !locked);
        const title = locked ? 'Desbloquear proyecto' : 'Bloquear proyecto';
        btn.title = title;
        btn.setAttribute('aria-label', title);
        // La pestaña del proyecto muestra texto; la tarjeta del dashboard, icono.
        btn.innerHTML = (btn.id && btn.id.startsWith('pd-btn-lock-'))
            ? (locked ? '🔒 Bloqueado' : '🔒 Bloquear')
            : '🔒';
    });

    document.querySelectorAll(`[data-lock-badge="${pid}"]`).forEach(slot => {
        slot.innerHTML = locked
            ? '<span class="badge badge-warning dash-lock-badge" title="Los colaboradores no pueden enviar cambios hasta que sincronices">Bloqueado</span>'
            : '';
    });

    // E19-UI/EXTRA3: "En servidor" is the custodian's own control. The lock
    // gate only withholds the local Enviar action, mirroring the CSS
    // :not(.dash-host-server) selectors.
    document.querySelectorAll(`[data-send-server-project="${pid}"]:not(.dash-host-server)`).forEach(btn => {
        btn.classList.toggle('is-lock-blocked', locked);
        btn.classList.toggle('dash-send-accent', !locked);
        // EXTRA3: strip every lilac-carrying presentational class at the
        // source. A class left behind by an earlier repaint must not be able
        // to paint the locked "Enviar" control through another selector.
        if (locked) btn.classList.remove('dash-host-available', 'dash-host-local');
        btn.dataset.locked = locked ? 'true' : 'false';
        btn.setAttribute('aria-disabled', locked ? 'true' : 'false');
        btn.disabled = locked;
        if (locked) {
            btn.title = 'Proyecto bloqueado: desbloquéalo para enviarlo al servidor';
        } else if (btn.id && btn.id.startsWith('pd-btn-send-server-')) {
            btn.title = 'Enviar proyecto a un servidor';
        } else if ((btn.textContent || '').trim() === 'En servidor') {
            btn.title = 'Proyecto en servidor: clic para pasarlo a local';
        } else {
            btn.title = 'Servidor disponible: clic para alojar este proyecto';
        }
    });

    // 23.19-fix: "Forzar envío" stays clickable while locked — it is the way
    // out of the lock. It must NOT be repainted as a secondary/disabled-looking
    // button: an owner clicking it thought the control was disabled.
    document.querySelectorAll(`[data-force-sync="${pid}"]`).forEach(btn => {
        btn.classList.add('btn-primary');
        btn.classList.remove('btn-secondary');
        btn.title = 'Forzar envío (disponible aunque el proyecto esté bloqueado)';
    });

    // El switch "Enviar a servidor" de la pestaña recalcula su estado con el
    // mismo dato; mientras esté bloqueado no se ofrece como acción disponible.
    const tabKey = `project-${pid}`;
    if (tabStates && Object.prototype.hasOwnProperty.call(tabStates, tabKey)) {
        updateProjectServerToggle(tabKey, pid);
    }
}

async function lockProject(projectId, btnEl) {
    // 22.8-GAPS G3: parametrizado — la tarjeta del dashboard pasa su project_id;
    // la toolbar llama sin argumento y cae al proyecto activo (comportamiento previo).
    // 22.12-03 (D-13/D-14): el control es un switch funcional (role=switch con
    // aria-checked). Bloquear engancha el flag del owner (el servidor rechaza
    // los pushes del colaborador con 423); desbloquear lo libera por el
    // endpoint explicito /api/projects/unlock (BL-01: sin esta transicion el
    // flag quedaria puesto para siempre, ningun pull lo limpia).
    const pid = projectId ?? currentProject?.id;
    if (!pid) return;
    const btn = btnEl ?? document.getElementById(`pd-btn-lock-${activeTabId}`);
    const original = btn?.innerHTML;
    const unlocking = btn?.getAttribute('aria-checked') === 'true';
    let completed = false;
    if (btn) { btn.disabled = true; btn.innerHTML = unlocking ? '<span class="spinner-sm"></span> Desbloqueando...' : '<span class="spinner-sm"></span> Bloqueando...'; }
    try {
        const resp = await api(unlocking ? '/api/projects/unlock' : '/api/projects/lock', {
            method: 'POST',
            body: JSON.stringify({ project_id: pid }),
        });
        if (resp.ok) {
            completed = true;
            showToast(unlocking ? 'Proyecto desbloqueado' : 'Proyecto bloqueado hasta sincronizar', 'success');
            // EXTRA3: una sola fuente para badge, icono y etiqueta de la pestaña.
            // Antes el `original` podía resucitar la etiqueta vieja al desbloquear.
            syncLockedUi(pid, !unlocking, btn);
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || (unlocking ? 'Error al desbloquear' : 'Error al bloquear'), 'error');
        }
    } catch (e) { showToast('Error de conexión', 'error'); }
    finally {
        if (btn) {
            btn.disabled = false;
            if (!completed && original !== undefined) btn.innerHTML = original;
        }
    }
}

async function forceSyncProject(projectId) {
    // 22.8-GAPS G3: parametrizado igual que lockProject — la tarjeta del
    // dashboard pasa su project_id, la toolbar cae a currentProject.
    const pid = projectId ?? currentProject?.id;
    if (!pid) return;
    if (!await ConfirmationModal.show('Enviar los cambios al colaborador? Los recibirá en su próxima sincronización.')) return;
    const btn = document.getElementById(`pd-btn-force-sync-${activeTabId}`);
    const original = btn?.innerHTML;
    if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spinner-sm"></span> Enviando...'; }
    try {
        const resp = await api('/api/projects/force-sync', {
            method: 'POST',
            body: JSON.stringify({ project_id: pid }),
        });
        if (resp.ok) {
            showToast('Envío iniciado: el colaborador recibirá los cambios en su próxima sincronización', 'success');
            // 23.14-10: the backend now creates an owner_push marker for every
            // collaborator, so refresh the Pendientes window/badge immediately.
            // EXTRA2: también se repinta la tarjeta (chip has-changes) sin
            // esperar al siguiente ciclo del dashboard.
            await refreshPendingState();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || 'Error al enviar', 'error');
        }
    } catch (e) { showToast('Error de conexión', 'error'); }
    finally { if (btn) { btn.disabled = false; btn.innerHTML = original; } }
}

// 23.4: sendToServer — Owner sends project to server (explicit sync D-5.1)
async function sendToServer(projectId) {
    // Get server contacts (contacts with server_url)
    const contactsResp = await api('/api/contacts/');
    if (!contactsResp.ok) {
        showToast('Error al cargar contactos', 'error');
        return;
    }
    const contacts = await contactsResp.json();
    // D-28/T-23.17.1-09: only a mutually accepted custodian connection may host.
    // A collaborator contact, a server_url inference or a pending request never
    // reaches this dropdown.
    const serverContacts = (contacts || []).filter(c =>
        c.kind === 'server' && c.verified_at && String(c.verified_at).trim() !== '');

    if (serverContacts.length === 0) {
        showToast('No hay conexiones de custodio aceptadas. Acepta la conexión antes de alojar un proyecto.', 'warning');
        return;
    }

    // can_host arrives in the hub capabilities of the decision matrix (plan 02);
    // the operator-only capacity endpoint is never queried from the client.
    const capabilities = await hubAdmissionCapabilities(projectId);
    const canHost = capabilities.can_host !== false;
    const reason = hubCapacityReason(capabilities) || CAPACITY_WARNING_TEXT;
    const capacityInfo = {
        capacity_warning: !canHost,
        can_host: canHost,
        message: reason,
    };
    const capacityWarningHtml = renderCapacityWarning(capacityInfo, escapeHtml);
    const disabledAttr = canHost ? '' : 'disabled';

    // Build server selection modal
    const serverOptions = serverContacts.map(c => serverOptionHtml(c)).join('');

    const modalHtml = `
        <div class="modal" id="send-to-server-modal" role="dialog" aria-modal="true" aria-labelledby="send-to-server-title" style="z-index:200">
            <div class="modal-content">
                <h3 id="send-to-server-title">Enviar proyecto a servidor</h3>
                <p style="color:var(--text-secondary);margin:var(--space-4) 0;">Selecciona el servidor destino:</p>
                ${capacityWarningHtml}
                <div class="form-group">
                    <select id="send-to-server-select" class="w-full" style="margin-bottom:var(--space-3);" ${disabledAttr}>
                        <option value="">-- Seleccionar servidor --</option>
                        ${serverOptions}
                    </select>
                </div>
                <div class="modal-actions">
                    <button class="btn btn-secondary" onclick="closeSendToServerModal()">Cancelar</button>
                    <button class="btn btn-primary" onclick="confirmSendToServer(${projectId})" ${disabledAttr} title="${canHost ? 'Enviar proyecto' : escapeHtml(reason)}">Enviar</button>
                </div>
            </div>
        </div>
    `;

    // Remove any existing modal
    const existing = document.getElementById('send-to-server-modal');
    if (existing) existing.remove();

    document.body.insertAdjacentHTML('beforeend', modalHtml);
    const modal = document.getElementById('send-to-server-modal');
    const sendTrigger = document.activeElement;
    if (sendTrigger && sendTrigger.id && modal) {
        const mc = modal.querySelector('.modal-content');
        if (mc) mc.dataset.triggerId = sendTrigger.id;
    }
    requestAnimationFrame(() => modal.classList.add('active'));
    trapFocus(modal);
}

function closeSendToServerModal() {
    const modal = document.getElementById('send-to-server-modal');
    if (modal) {
        releaseFocusTrap(modal);
        modal.classList.remove('active');
        const content = modal.querySelector('.modal-content');
        const triggerId = content && content.dataset && content.dataset.triggerId;
        if (triggerId) {
            const trigger = document.getElementById(triggerId);
            if (trigger) trigger.focus();
        } else {
            restoreFocus();
        }
        setTimeout(() => modal.remove(), 150);
    }
}

async function confirmSendToServer(projectId) {
    const select = document.getElementById('send-to-server-select');
    const serverContactId = select ? select.value : '';
    if (!serverContactId) {
        showToast('Selecciona un servidor', 'warning');
        return;
    }

    closeSendToServerModal();

    // Get server contact details
    const contactsResp = await api('/api/contacts/');
    if (!contactsResp.ok) {
        showToast('Error al cargar contactos', 'error');
        return;
    }
    const contacts = await contactsResp.json();
    const server = contacts.find(c => String(c.id) === serverContactId);
    if (!server || server.kind !== 'server' || !server.verified_at || String(server.verified_at).trim() === '') {
        showToast('Solo se puede alojar en una conexión de custodio aceptada.', 'warning');
        return;
    }

    // Confirmation modal
    if (!await ConfirmationModal.show(`Enviar proyecto a "${server.display_name}"?`, {
        title: 'Confirmar envío a servidor',
        confirmText: 'Enviar',
        variant: 'primary'
    })) return;

    // Send project invite via handleShare (D-5.1). The destination travels as
    // URL/Tailcat so a server reachable only across NAT still receives it; the
    // server auto-hosts projects from accepted users (no manual accept).
    try {
        showToast('Enviando proyecto al servidor...', 'info');
        const resp = await api('/api/network/share', {
            method: 'POST',
            body: JSON.stringify({
                peer_server_url: server.server_url || '',
                peer_tailcat_addr: server.tailcat_addr || '',
                project_id: projectId,
                folder_path: '/',
                access: 'rw'
            }),
        });

        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            // B13: the hub's own capacity.message is the reason; never invent one.
            const hubReason = hubCapacityReason(err);
            showToast(hubReason || ('Error al enviar: ' + (err.error || resp.status)), 'error');
            return;
        }

        // B4/D-13: can_host comes from the hub capabilities, never from the
        // operator-only endpoint. A capacity refusal is stated with the hub's
        // message; a successful send never claims the change was applied.
        const capacities = await hubAdmissionCapabilities(projectId);
        if (capacities.can_host === false) {
            showToast(hubCapacityReason(capacities) || CAPACITY_WARNING_TEXT, 'warning');
        } else {
            showToast('Proyecto enviado; la autoridad decidirá si se aloja', 'success');
        }

        // Poll for the server-side hosting row and then show sync progress
        pollForServerAcceptAndSync(projectId, serverContactId);
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
    }
}

async function pollForServerAcceptAndSync(projectId, serverContactId) {
    // Try to register owner-side remote_project tracking row (fix for 23.4 toggle)
    try {
        const contactsResp = await api('/api/contacts/');
        if (contactsResp.ok) {
            const contacts = await contactsResp.json().catch(() => []);
            const serverContact = (contacts || []).find(c => String(c.id) === String(serverContactId));
            if (serverContact && serverContact.server_url) {
                await api('/api/remote-projects/own-register', {
                    method: 'POST',
                    body: JSON.stringify({
                        project_id: projectId,
                        server_url: serverContact.server_url,
                        server_name: serverContact.display_name || ''
                    })
                }).catch(() => {});
                // refresh toggles
                try { await loadContacts(); } catch (e) {}
                try { refreshOpenProjectServerToggles(); } catch (e) {}
            }
        }
    } catch (e) { /* best effort */ }

    // Poll owner's /api/remote-projects for new row with matching server_url
    const checkInterval = setInterval(async () => {
        try {
            const resp = await api('/api/remote-projects');
            if (!resp.ok) return;
            const rows = await resp.json().catch(() => []);
            const serverResp = await api('/api/contacts/');
            const server = serverResp.ok ? await serverResp.json().catch(() => []) : [];
            const serverContact = (server || []).find(c => String(c.id) === String(serverContactId));
            if (!serverContact) return;

            let rp = (rows || []).find(r => 
                r.server_url === serverContact.server_url && 
                r.project_id === projectId && 
                !r.revoked_at
            );
            if (!rp) {
                // Try to register again if missing
                try {
                    await api('/api/remote-projects/own-register', {
                        method: 'POST',
                        body: JSON.stringify({
                            project_id: projectId,
                            server_url: serverContact.server_url,
                            server_name: serverContact.display_name || ''
                        })
                    }).catch(() => {});
                    const resp2 = await api('/api/remote-projects');
                    if (resp2.ok) {
                        const rows2 = await resp2.json().catch(() => []);
                        rp = (rows2 || []).find(r => 
                            r.server_url === serverContact.server_url && 
                            r.project_id === projectId && 
                            !r.revoked_at
                        );
                    }
                } catch (e) {}
            }
            if (rp) {
                clearInterval(checkInterval);
                try { await loadContacts(); } catch (e) {}
                try { refreshOpenProjectServerToggles(); } catch (e) {}
                try {
                    const tab = (typeof openTabs !== 'undefined' && Array.isArray(openTabs)) 
                        ? openTabs.find(t => t.type === 'project' && t.projectId === projectId) 
                        : null;
                    if (tab && typeof updateProjectServerToggle === 'function') {
                        updateProjectServerToggle(tab.id, projectId);
                    }
                } catch (e) {}
                // Reuse transferStore progress polling (same as pullAcceptPullProgress)
                if (typeof pollAcceptPullProgress === 'function') {
                    pollAcceptPullProgress(rp.id, serverContact.display_name || 'Proyecto');
                }
            }
        } catch (e) {
            console.warn('pollForServerAcceptAndSync error:', e);
        }
    }, 2000);

    // Stop polling after 2 minutes
    setTimeout(() => clearInterval(checkInterval), 2 * 60 * 1000);
}

async function deleteProject() {
    if (!currentProject) return;
    if (!await ConfirmationModal.show(`Eliminar el proyecto "${currentProject.name}"? Esta acción no se puede deshacer.`)) return;
    try {
        // Bug 6: a hosted project must also be purged on its custodian.
        // Enqueue the existing delete_hosted_copy command BEFORE deleting the
        // local row: handleDeleteHostedCopy needs the project to still exist.
        // No new endpoint or modal (INV-18); the hub drains the command from
        // the single parking queue (INV-05/06/16).
        let hosted = false;
        try {
            const rpResp = await api('/api/remote-projects');
            if (rpResp.ok) {
                const rows = await rpResp.json().catch(() => []);
                hosted = (Array.isArray(rows) ? rows : []).some(rp =>
                    rp && rp.project_id === currentProject.id && !rp.revoked_at);
            }
        } catch (e) { hosted = false; }

        if (hosted) {
            let revocationOK = false;
            try {
                revocationOK = !!(await revokeFromServer(currentProject.id, { skipConfirmation: true, silent: true }));
            } catch (e) {
                revocationOK = false;
            }
            if (!revocationOK) {
                showToast('No se pudo quitar el proyecto del servidor; el proyecto local se conserva', 'error');
                return;
            }
        }

        const response = await api(`/api/projects?id=${currentProject.id}`, { method: 'DELETE' });
        if (response.ok) {
            closeTab(activeTabId);
            // `revoke` removes server-side copy; no stronger ack than server returned.
            showToast(hosted ? 'Proyecto eliminado; borrado en servidor solicitado' : 'Proyecto eliminado', 'success');
        } else {
            const err = await response.json();
            showToast(err.error || 'Error al eliminar proyecto', 'error');
        }
    } catch (e) { showToast('Error de conexión', 'error'); }
}

// 22.8-03 R6: los miembros viven en la sidebar del proyecto, no en un modal.
// Esta funcion pinta las mismas tres secciones que antes pintaba el modal
// (miembros, invitaciones generadas, conexiones viables) dentro de
// `#pd-members-<tabId>`. El render y sus handlers no cambian de clase, solo de
// contenedor: permisos.spec.ts sigue anclando `.member-row` / `.member-folder`
// con el markup escapado intacto.
async function loadMembersSidebar(tabId) {
    // 22.10-03 (F-17, D-15): resolve the project for THIS tab first. The
    // global currentProject trails the last-loaded tab, so a sidebar keyed by
    // tabId could otherwise derive isOwner from another tab's project and
    // hide (or leak) Revocar. Falls back to the global exactly as before.
    const project = (typeof tabStates !== 'undefined' && tabStates[tabId] && tabStates[tabId].currentProject) || currentProject;
    if (!project) return;
    try {
        const [membersResp, invitesResp, knownResp] = await Promise.all([
            api(`/api/projects/members?project_id=${project.id}`),
            api(`/api/projects/invites?project_id=${project.id}`),
            api(`/api/projects/known-members?project_id=${project.id}`)
        ]);
        const members = await membersResp.json();
        const invites = invitesResp.ok ? await invitesResp.json() : [];
        const known = knownResp.ok ? await knownResp.json() : [];
        const container = document.getElementById(`pd-members-${tabId}`);
        const capsMembers = await projectActionCapabilities(project.id);
        const authorityMembers = hasMatrixAuthority(capsMembers, project.id);
        // Ordered Revocar-visibility trace: (1) empty list, (2) backend authority in
        // this exact view incl. remote-tab context post-F-28, (3) row
        // exclusions below, plus the F-21 delegation exposure. Only the
        // proven cause gets fixed; never the button markup alone.
        console.debug('[22.10-03 members] tab=%s project=%s members=%d authority=%s owner=%s me=%s revokeExposed=%s',
            tabId, project.id, (members || []).length, authorityMembers,
            project.owner_id, currentUser && currentUser.id,
            typeof window.confirmRevokeMember === 'function');

        let html = '';

        // Members section
        if (!members || members.length === 0) {
            html += renderEmptyState({ message: 'No hay miembros' });
        } else {
            html += (members || []).filter(m => {
                // Never show server contacts/users as project members
                if (m.is_server || m.type === 'server') return false;
                const uname = (m.username || m.display_name || '').toLowerCase();
                if (uname.includes('servidor')) return false;
                return true;
            }).map(m => {
                // 22.10-03: raw once, escaped at each site (data-user-name
                // used to carry the double-escaped name into the modal/toast).
                const rawName = m.display_name || m.username || '';
                const displayName = escapeHtml(rawName);
                const folderPath = escapeHtml(m.folder_path);
                // R7 (22.8-03): el rol en la interfaz es binario — el miembro que
                // es el propietario del proyecto ("Propietario") y todo el resto
                // ("Colaborador"), sea cual sea el `access` guardado en la DB:
                // el creador se da de alta como miembro 'rw' (projects.go
                // handleCreate), 'owner' solo aparece tras transferir la corona.
                // El claim `access` del JWT sigue intacto para el backend y la
                // criptografia — esto es solo la etiqueta de la interfaz.
                const isOwnerRow = m.user_id === project.owner_id;
                const accessLabel = escapeHtml(isOwnerRow ? 'Propietario' : 'Colaborador');
                const avatarInitial = escapeHtml(rawName ? rawName.charAt(0).toUpperCase() : '');
                const isCurrentUser = m.user_id === currentUser.id;

                // 22.10-03 (F-02, D-07): member→invitation trail, resolved
                // client-side as invites.find(inv.used_by === member.user_id)
                // reusing the used_by/used_at chips the invites section owns.
                // No server column is invented here.
                const originInvite = (invites || []).find(inv => inv.used_by === m.user_id);
                let originChip = '';
                if (originInvite) {
                    const when = originInvite.used_at ? escapeHtml(formatLastChecked(originInvite.used_at)) : '';
                    originChip = `<div class="member-origin">De invitación${when ? ` · usada ${when}` : ''}</div>`;
                }

                let actionHtml = '';
                if (authorityMembers && !isOwnerRow && !isCurrentUser) {
                    // R22-04 force-sync: the owner can push this project's
                    // non-persistent files to a member for review. Enabled
                    // for every non-owner member; the path selection (only
                    // non-persistent, section-filtered) is enforced
                    // server-side by /api/sync/force-push.
                    actionHtml = `
                        <button class="btn btn-secondary btn-sm" data-action="force-sync" data-user-id="${m.user_id}" title="Enviar los cambios no persistentes de este proyecto a ${displayName} para su revisión">Enviar</button>
                        <button class="btn btn-danger btn-sm" data-action="revoke-member" data-user-id="${m.user_id}" data-user-name="${displayName}">Revocar</button>`;
                } else if (!authorityMembers && isCurrentUser) {
                    actionHtml = `<button class="btn btn-secondary btn-sm" data-action="leave-project" data-user-id="${m.user_id}">Abandonar proyecto</button>`;
                }

                return `
                <div class="member-row">
                    <div class="member-avatar">${avatarInitial}</div>
                    <div class="member-info">
                        <div class="member-name">${displayName} ${isOwnerRow ? '<span style="color:var(--accent);font-size:var(--fs-xs);font-weight:600;">Propietario</span>' : ''}</div>
                        <div class="member-folder">${folderPath} (${accessLabel})</div>
                        ${originChip}
                    </div>
                    ${actionHtml}
                </div>
                `;
            }).join('');
        }

        // Invitations section (owner only): share links generated by the
        // current join-token flow AND legacy invites, each with its state
        // (Pendiente / Vencida / Usada). Only pending ones get a share link.
        if (authorityMembers && invites && invites.length > 0) {
            const sortedInvites = invites.slice().sort((a, b) => {
                const stateRank = inv => inv.used ? 2 : (new Date(inv.expires_at) > new Date() ? 0 : 1);
                return stateRank(a) - stateRank(b) || new Date(b.expires_at) - new Date(a.expires_at);
            });
            html += '<div class="member-section-divider"></div><h4 style="margin:var(--space-3) 0 var(--space-2);">Invitaciones generadas</h4>';
            html += sortedInvites.map(inv => {
                const token = inv.token;
                const serverUrl = inv.server_url || '';
                const shareLink = serverUrl ? `${serverUrl}/join?join_token=${encodeURIComponent(token)}` : token;
                const folderPath = escapeHtml(inv.folder_path);
                // R7 (22.8-03): la invitacion genera el mismo rol unico que la
                // membresia — quien entre por ella sera Colaborador. La
                // distincion rw/ro del claim sigue en la DB, el JWT y los
                // selects de creacion; la etiqueta de la interfaz ya no la
                // repite aqui (residual capitalizado fuera del contenedor:
                // WINDOWS.md).
                const accessLabel = 'Colaborador';
                const expires = escapeHtml(formatLastChecked(inv.expires_at));
                const pending = !inv.used && new Date(inv.expires_at) > new Date();
                let stateChip = '<span class="text-muted">Usada</span>';
                if (pending) {
                    stateChip = '<span class="badge">Pendiente</span>';
                } else if (!inv.used) {
                    stateChip = '<span class="badge-pending">Vencida</span>';
                }
                const copyBtn = pending
                    ? `<button class="btn btn-secondary btn-sm" data-action="copy-invite" data-link="${escapeHtml(shareLink)}" title="Copiar enlace de invitación">Copiar enlace</button>`
                    : '';
                // 22-20: borrar una invitación pendiente es acción del owner y
                // solo aplica a las vivas — las usadas responden 409 en el
                // servidor, así que ni se les ofrece el botón.
                const deleteBtn = pending
                    ? `<button class="btn btn-danger btn-sm" data-action="delete-invite" data-invite-id="${inv.id}" title="Borrar esta invitación pendiente">Borrar</button>`
                    : '';
                // Rastro de auditoría de una invitación ya usada (22-20):
                // quién la consumió y cuándo, para que el owner sepa que ya
                // sirvió. Sin datos, la fila queda como estaba.
                let usedTrail = '';
                if (inv.used && (inv.used_by || inv.used_at)) {
                    // used_by es un id: se resuelve contra los miembros que ya
                    // tenemos en memoria para no enseñar un número desnudo.
                    const consumer = inv.used_by ? (members || []).find(m => m.user_id === inv.used_by) : null;
                    const who = consumer
                        ? escapeHtml(consumer.display_name || consumer.username)
                        : (inv.used_by ? `usuario ${escapeHtml(String(inv.used_by))}` : '');
                    const when = inv.used_at ? escapeHtml(formatLastChecked(inv.used_at)) : '';
                    const parts = [];
                    if (who) parts.push(`usada por ${who}`);
                    if (when) parts.push(when);
                    if (parts.length) usedTrail = `<div class="member-folder">${parts.join(' · ')}</div>`;
                }
                return `
                    <div class="member-row invite-row">
                        <div class="member-avatar">✉</div>
                        <div class="member-info">
                            <div class="member-name">Invitación a ${folderPath} (${accessLabel}) ${stateChip}</div>
                            <div class="member-folder">Expira: ${expires}</div>
                            ${usedTrail}
                        </div>
                        <div class="invite-actions">${copyBtn}${deleteBtn}</div>
                    </div>
                    `;
            }).join('');
        }

        // Hub "conexiones viables" (R22-07): usuarios de OTROS proyectos del
        // mismo owner que aún no son miembros de este — invitación rápida con
        // preselección del usuario. Solo visible para el owner, que es quien
        // puede añadir miembros.
        // 24.6-02 pending memberships: parked changes with a real author
        // without `approved`, grouped by DID; resolve include/exclude in this
        // same member surface, linked to the parked change. Authority-only.
        let pendingMemberships = [];
        try {
            const dmResp = await api(`/api/sync/decision-matrix?project_id=${project.id}&role=owner`);
            if (dmResp.ok) {
                const dm = await dmResp.json().catch(() => ({}));
                pendingMemberships = Array.isArray(dm.pending_memberships) ? dm.pending_memberships : [];
            }
        } catch (e) { /* render best effort */ }

        const pendingSummaries = membershipPendingSummary(pendingMemberships, null);
        if (authorityMembers && pendingSummaries.length > 0) {
            html += '<div class="member-section-divider"></div><h4 style="margin:var(--space-3) 0 var(--space-2);">Pendientes de inclusión</h4>';
            for (const s of pendingSummaries) {
                const firstChangeId = (s.changeIds && s.changeIds[0]) || 0;
                const numericChangeId = Number(firstChangeId);
                const validChangeId = Number.isInteger(numericChangeId) && numericChangeId > 0 ? numericChangeId : 0;
                const label = membershipPendingLinkHtml(s, escapeHtml);
                const displayName = escapeHtml(shortContactDID(s.did) || s.did);
                html += `
                <div class="member-row membership-pending-row" data-change-id="${validChangeId}">
                    <div class="member-info">
                        <div class="member-name">${displayName}</div>
                        <div class="member-folder">${label}</div>
                    </div>
                    <div class="invite-actions">
                        <button class="btn btn-primary btn-sm" data-action="act_138" data-did="${escapeHtml(s.did)}" data-change-id="${validChangeId}" data-project-id="${project.id}" title="Incluir este miembro">Incluir</button>
                        <button class="btn btn-danger btn-sm" data-action="act_139" data-did="${escapeHtml(s.did)}" data-change-id="${validChangeId}" data-project-id="${project.id}" title="No incluir; rechaza este cambio con motivo">No incluir</button>
                    </div>
                </div>
                `;
            }
        }

        if (authorityMembers && known && known.length > 0) {
            html += '<div class="member-section-divider"></div><h4 style="margin:var(--space-3) 0 var(--space-2);">Conexiones viables</h4>';
            html += known.map(m => {
                const displayName = escapeHtml(m.display_name || m.username);
                const origin = escapeHtml(m.project_name || '');
                const avatarInitial = displayName ? displayName.charAt(0).toUpperCase() : '';
                return `
                <div class="member-row">
                    <div class="member-avatar">${avatarInitial}</div>
                    <div class="member-info">
                        <div class="member-name">${displayName}</div>
                        <div class="member-folder">${origin ? `Colabora en: ${origin}` : 'Usuario de tus proyectos'}</div>
                    </div>
                    <button class="btn btn-primary btn-sm" data-action="invite-known" data-user-id="${m.user_id}" data-user-name="${displayName}">Invitar a este proyecto</button>
                </div>
                `;
            }).join('');
        }

        container.innerHTML = html;

        // 24.6-02: the pending-membership link opens the change in the
        // existing project/parking surface; no new screen.
        container.querySelectorAll('.membership-pending-link').forEach(link => {
            link.addEventListener('click', (e) => {
                e.preventDefault();
                try { if (typeof window !== 'undefined' && typeof window.openChangesModal === 'function') window.openChangesModal(project.id); } catch (err) { /* best effort */ }
            });
        });

        // Event delegation for member actions
        container.querySelectorAll('[data-action="revoke-member"]').forEach(btn => {
            btn.addEventListener('click', (e) => {
                const userId = parseInt(e.currentTarget.dataset.userId, 10);
                const userName = e.currentTarget.dataset.userName;
                // Store target info for the confirm handler
                window._revokeTarget = { userId, userName, projectId: project.id };
                // Populate modal with member name
                const nameEl = document.getElementById('revoke-member-name');
                if (nameEl) nameEl.textContent = userName;
                // Reset all checkboxes to default (unchecked)
                document.getElementById('revoke-cleanup-pending').checked = false;
                document.getElementById('revoke-cleanup-incoming').checked = false;
                document.getElementById('revoke-cleanup-exclusions').checked = false;
                document.getElementById('revoke-force-sync').checked = false;
                // Open modal
                const revokeModal = document.getElementById('revoke-member-modal');
                const revokeTrigger = document.activeElement;
                if (revokeTrigger && revokeTrigger.id && revokeModal) {
                    const rc = revokeModal.querySelector('.modal-content');
                    if (rc) rc.dataset.triggerId = revokeTrigger.id;
                }
                revokeModal.classList.add('active');
                trapFocus(revokeModal);
            });
        });
        container.querySelectorAll('[data-action="leave-project"]').forEach(btn => {
            btn.addEventListener('click', async (e) => {
                const userId = parseInt(e.currentTarget.dataset.userId, 10);
                if (!await ConfirmationModal.show('Abandonar este proyecto? Perderás el acceso a sus archivos.')) return;
                try {
                    await api(`/api/projects/members?project_id=${project.id}&user_id=${userId}`, { method: 'DELETE' });
                    await loadMembersSidebar(activeTabId);
                } catch (err) { showToast('Error al abandonar proyecto', 'error'); }
            });
        });
        // R22-04 force-sync (22-13): owner pushes the project's non-persistent
        // files to one member for review. The endpoint resolves the actual
        // path set (non-persistent only, filtered by the member's sections)
        // and only enqueues the intent; the member's next pull delivers it as
        // an incoming change awaiting their decision.
        container.querySelectorAll('[data-action="force-sync"]').forEach(btn => {
            btn.addEventListener('click', async (e) => {
                const userId = parseInt(e.currentTarget.dataset.userId, 10);
                const member = (members || []).find(m => m.user_id === userId);
                const name = member ? (member.display_name || member.username) : 'este usuario';
                if (!await ConfirmationModal.show(
                    `Enviar los cambios no persistentes de este proyecto a ${name} para revisión?`,
                    { title: 'Enviar cambios', confirmText: 'Enviar', variant: 'primary' }
                )) return;
                try {
                    const resp = await api('/api/sync/force-push', {
                        method: 'POST',
                        body: JSON.stringify({ project_id: currentProject.id, target_user_ids: [userId] })
                    });
                    const data = await resp.json();
                    if (!resp.ok) {
                        showToast(data.error || 'Error al enviar', 'error');
                        return;
                    }
                    const failed = data.failed || [];
                    if (data.enqueued > 0 && failed.length === 0) {
                        showToast(`Envío programado: los cambios no persistentes llegarán a ${name} para revisión`, 'success');
                    } else if (data.enqueued > 0) {
                        showToast(`Envío parcial: ${data.enqueued} programada(s), ${failed.length} fallida(s) (${failed.map(f => f.reason).join(', ')})`, 'warning');
                    } else {
                        showToast(`No se pudo programar: ${failed.map(f => f.reason).join(', ')}`, 'error');
                    }
                } catch (err) { showToast('Error de conexión', 'error'); }
            });
        });
        // 22-20: borrar invitación pendiente. El aviso explica que la acción
        // queda registrada en el historial, pero el borrado real es un DELETE
        // duro: nada se archiva, la fila desaparece de la lista.
        container.querySelectorAll('[data-action="delete-invite"]').forEach(btn => {
            btn.addEventListener('click', async (e) => {
                const inviteId = parseInt(e.currentTarget.dataset.inviteId, 10);
                if (isNaN(inviteId)) return;
                const ok = await ConfirmationModal.show(
                    'Esta acción retirará la invitación de la lista. Si alguien ya la tenía, el enlace dejará de funcionar.',
                    { title: '¿Estás seguro?', confirmText: 'Borrar invitación', variant: 'danger' }
                );
                if (!ok) return;
                try {
                    const resp = await api(
                        `/api/projects/invites?project_id=${project.id}&invite_id=${inviteId}`,
                        { method: 'DELETE' }
                    );
                    if (!resp.ok) {
                        const data = await resp.json().catch(() => ({}));
                        showToast(data.error || 'No se pudo borrar la invitación', 'error');
                        return;
                    }
                    showToast('Invitación borrada', 'success');
                    // Repintar la lista: el modal se recarga entero, con la
                    // invitación ya fuera y el contador al día.
                    await loadMembersSidebar(activeTabId);
                } catch (err) {
                    showToast('Error de conexión', 'error');
                }
            });
        });
        container.querySelectorAll('[data-action="copy-invite"]').forEach(btn => {
            btn.addEventListener('click', async (e) => {
                const link = e.currentTarget.dataset.link;
                copyToClipboard(link)
                    .then(() => showToast('Enlace de invitación copiado', 'success'))
                    .catch(() => showToast('No se pudo copiar el enlace', 'error'));
            });
        });

        container.querySelectorAll('[data-action="invite-known"]').forEach(btn => {
            btn.addEventListener('click', (e) => {
                const userId = parseInt(e.currentTarget.dataset.userId, 10);
                const userName = e.currentTarget.dataset.userName;
                openInviteKnownMember(userId, userName);
            });
        });
    } catch (e) { showToast('Error al cargar miembros', 'error'); }
}

// Confirm revoke member with granular cleanup options (22-17)
async function confirmRevokeMember() {
    const target = window._revokeTarget;
    if (!target || !currentProject) {
        closeModal('revoke-member-modal');
        return;
    }

    const cleanupPending = document.getElementById('revoke-cleanup-pending').checked;
    const cleanupIncoming = document.getElementById('revoke-cleanup-incoming').checked;
    const cleanupExclusions = document.getElementById('revoke-cleanup-exclusions').checked;
    const forceSync = document.getElementById('revoke-force-sync').checked;

    closeModal('revoke-member-modal');

    try {
        const params = new URLSearchParams({
            project_id: target.projectId,
            user_id: target.userId,
            cleanup_pending: cleanupPending,
            cleanup_incoming: cleanupIncoming,
            cleanup_exclusions: cleanupExclusions,
            force_sync_non_persistent: forceSync
        });
        const resp = await api(`/api/projects/members?${params.toString()}`, { method: 'DELETE' });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || 'Error al revocar miembro', 'error');
            return;
        }
        showToast(`Acceso revocado a ${target.userName || ''}`, 'success');
        await loadMembersSidebar(activeTabId);
    } catch (err) {
        showToast('Error de conexión: ' + err.message, 'error');
    }
    window._revokeTarget = null;
}

// Exclusiones permanentes (rechazo definitivo, D-03/D-06): lista en la
// página del proyecto. Toda interpolación pasa por escapeHtml — el motivo y
// la ruta son texto influido por colaboradores, nunca se concatenan crudo.
// 22.11-05 (D-06): Exclusiones lives in its own toolbar window
// (#exclusions-modal), never as an inline tab section. The list paints on
// demand when the window opens; closing goes through closeModal, which
// returns focus to the trigger via dataset.triggerId.
function showExclusionsWindow() {
    if (!currentProject) return;
    const modal = document.getElementById('exclusions-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    loadProjectExclusions();
}

async function loadProjectExclusions() {
    const listEl = document.getElementById('exclusions-list');
    if (!listEl || !currentProject) return;
    try {
        const resp = await api(`/api/projects/exclusions?project_id=${currentProject.id}`);
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || 'Error al cargar exclusiones', 'error');
            return;
        }
        const exclusions = await resp.json();
        if (!Array.isArray(exclusions) || exclusions.length === 0) {
            listEl.innerHTML = renderEmptyState({ message: 'No hay exclusiones activas.' });
            return;
        }
        const capsExclusions = await projectActionCapabilities(currentProject.id);
        const authorityExclusions = hasMatrixAuthority(capsExclusions, currentProject.id);
        listEl.innerHTML = exclusions.map(ex => {
            const path = escapeHtml(ex.resource_path || '');
            const reason = ex.reason ? `<span class="pd-exclusion-reason">${escapeHtml(ex.reason)}</span> · ` : '';
            const when = escapeHtml(formatLastChecked(ex.created_at));
            const undo = authorityExclusions && matrixActionAllowed(capsExclusions, 'exclude')
                ? `<button class="btn btn-secondary btn-sm" onclick="revertProjectExclusion(${ex.id})">Re-incluir</button>`
                : '';
            return `
                <div class="pd-exclusion-row">
                    <div class="pd-exclusion-info">
                        <div class="pd-exclusion-path">${path}</div>
                        <div class="pd-exclusion-meta">${reason}<span class="pd-exclusion-time">${when}</span></div>
                    </div>
                    ${undo}
                </div>`;
        }).join('');
    } catch (e) { showToast('Error al cargar exclusiones', 'error'); }
}

async function revertProjectExclusion(exclusionId) {
    if (!currentProject) return;
    if (!await ConfirmationModal.show('Re-incluir este contenido? Volverá a pasar por revisión en el próximo push.')) return;
    try {
        const resp = await api(`/api/projects/exclusions?project_id=${currentProject.id}&id=${exclusionId}`, { method: 'DELETE' });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || 'Error al revertir la exclusión', 'error');
            return;
        }
        showToast('Contenido re-incluido', 'success');
        // 22.11-05 (D-06): the window list is the only surface now.
        loadProjectExclusions();
    } catch (e) { showToast('Error de conexión', 'error'); }
}

// 22.11-05 (D-06): Papelera lives in its own toolbar window (#trash-modal),
// never as an inline tab section (the per-tab toggle is gone with it).
function showTrashWindow() {
    if (!currentProject) return;
    const modal = document.getElementById('trash-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    loadProjectTrash();
}

async function loadProjectTrash() {
    const listEl = document.getElementById('trash-list');
    const countEl = document.getElementById('trash-count');
    if (!listEl || !currentProject) return;
    try {
        const resp = await api(`/api/trash?project_id=${currentProject.id}`);
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || 'Error al cargar la papelera', 'error');
            return;
        }
        const payload = await resp.json();
        const items = Array.isArray(payload.items) ? payload.items : [];
        if (countEl) countEl.textContent = items.length > 0 ? `(${items.length})` : '';
        if (items.length === 0) {
            listEl.innerHTML = renderEmptyState({ message: 'La papelera está vacía.' });
            return;
        }
        const days = payload.retention_days || 7;
        listEl.innerHTML = items.map(it => {
            const path = escapeHtml(it.original_path || '');
            const when = escapeHtml(formatLastChecked(it.trashed_at));
            const size = it.size ? `<span class="pd-trash-size">${escapeHtml(formatBytes(it.size))}</span> · ` : '';
            return `
                <div class="pd-trash-row">
                    <div class="pd-trash-info">
                        <div class="pd-trash-path">${path}</div>
                        <div class="pd-trash-meta">${size}<span class="pd-trash-time">${when}</span> · se elimina en ${escapeHtml(String(days))} días</div>
                    </div>
                    <div class="pd-trash-actions">
                        <button class="btn btn-secondary btn-sm" onclick="restoreTrashItem(${it.id})">Restaurar</button>
                        <button class="btn btn-danger btn-sm" onclick="purgeTrashItem(${it.id})">Eliminar ya</button>
                    </div>
                </div>`;
        }).join('');
    } catch (e) { showToast('Error al cargar la papelera', 'error'); }
}

async function restoreTrashItem(trashId) {
    if (!currentProject) return;
    try {
        const resp = await api('/api/trash/restore', { method: 'POST', body: JSON.stringify({ id: trashId }) });
        const data = await resp.json().catch(() => ({}));
        if (!resp.ok) {
            showToast(data.error || 'Error al restaurar el archivo', 'error');
            return;
        }
        // El archivo puede aterrizar al lado del original si algo ocupa su
        // sitio; se muestra donde quedo de verdad, no donde se pidio.
        showToast('Restaurado en ' + (data.restored_path || 'tu carpeta'), 'success');
        // 22.11-05 (D-06): refresh the window list, not a tab section.
        loadProjectTrash();
        filesLoadDir();
    } catch (e) { showToast('Error de conexión', 'error'); }
}

async function purgeTrashItem(trashId) {
    if (!currentProject) return;
    if (!await ConfirmationModal.show('Eliminar este archivo definitivamente? No se puede deshacer.')) return;
    try {
        const resp = await api('/api/trash/purge', { method: 'POST', body: JSON.stringify({ id: trashId }) });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || 'Error al eliminar el archivo', 'error');
            return;
        }
        showToast('Archivo eliminado definitivamente', 'success');
        // 22.11-05 (D-06): refresh the window list, not a tab section.
        loadProjectTrash();
    } catch (e) { showToast('Error de conexión', 'error'); }
}

async function showInviteToProjectModal() {
    if (!currentProject) return;
    resetInviteKnownMember();
    document.getElementById('invite-folder').value = '/';
    const modal = document.getElementById('invite-project-modal');
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
}

// El hub "Conexiones viables" invita a un usuario que YA existe en esta
// instancia: el modal se abre con el usuario preseleccionado y al aceptar se
// añade como miembro directamente (no hay token que copiar — la cuenta ya es
// local, R22-07).
// 22.12-02 (D-07): the known person's DID for the invite in flight —
// carried on the members/invites POSTs so the backend matches by DID
// first. Set by openInviteKnownMember, cleared by resetInviteKnownMember.
let _inviteKnownDid = '';
// 22.12-07 (G-22.12-1-4 part 4a): the card's cross-machine dial address
// (LAN peer matched by DID in openGeneralInvite). Null = same-instance
// historical path. Set by openInviteKnownMember, cleared by reset.
let _invitePeer = null;
// 22.12-15 (G-22.12-2-6): the contact's bound server_url (LAN host source
// for the IP fallback). Stored alongside _invitePeer so inviteToProject can
// re-resolve against a fresh peers feed at submit time.
let _inviteServerUrl = '';
let _inviteTailcatAddr = '';

function openInviteKnownMember(userId, userName, did, peer, serverUrl, tailcatAddr) {
    if (!currentProject) return;
    // 22.12-02 (D-07): the known person's DID travels on the members POST
    // below so the backend matches by DID first (zero new contact rows).
    _inviteKnownDid = (did || '').trim();
    // 22.12-07: the contact's other-instance address rides along so the
    // backend can push the invite to the peer; absent stays the local add.
    _invitePeer = (peer && peer.ip && peer.port) ? { ip: peer.ip, port: peer.port } : null;
    // 22.12-15: the contact's bound server_url — needed to re-resolve the
    // peer at submit time against a fresh /api/network/peers read.
    _inviteServerUrl = serverUrl || '';
    _inviteTailcatAddr = tailcatAddr || '';
    document.getElementById('invite-known-user').value = userId;
    document.getElementById('invite-known-user-label').value = userName;
    document.getElementById('invite-known-user-wrap').classList.remove('u-js-hidden'); document.getElementById('invite-known-user-wrap').style.display = '';
    document.getElementById('invite-folder').value = '/';
    // 22.8-GAPS G7: no hay selector de acceso en la UI; el cliente envía 'rw'
    // por defecto (el campo sigue viajando bajo el capó en DB + JWT).
    document.getElementById('invite-project-title').textContent = 'Invitar a ' + userName;
    const modal = document.getElementById('invite-project-modal');
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
}

function resetInviteKnownMember() {
    _inviteKnownDid = '';
    _invitePeer = null;
    _inviteServerUrl = '';
    _inviteTailcatAddr = '';
    const userInput = document.getElementById('invite-known-user');
    if (userInput) userInput.value = '';
    const wrap = document.getElementById('invite-known-user-wrap');
    if (wrap) wrap.style.display = 'none';
    const title = document.getElementById('invite-project-title');
    if (title) title.textContent = 'Invitar a Proyecto';
}

// 22.12-02 (D-08): the card invite is a general person-invite — the project
// is chosen AFTER in a picker with no default selection, so the flow never
// implies the not-yet-shared project (F-UAT-23). The picker's Continuar
// reuses the existing project-tab + member/invite modal path verbatim.
let pendingGeneralInvite = null;
// D-23.5-08: contact IDs with an outgoing "Invitar" sent, so the invitador
// sees "Solicitud enviada" instead of re-offering Invitar (and never an
// Aceptar/Rechazar prompt for their own request).
let outgoingContactInvites = new Set();

async function openGeneralInvite(contactId) {
    let contact = (typeof lastContactsCache !== 'undefined' && lastContactsCache || []).find(c => c.id === contactId);
    if (!contact) {
        // The dashboard column paints from its own fetch — the config cache
        // may be stale when Conexiones was never opened.
        try {
            const resp = await api('/api/contacts');
            if (resp.ok) {
                const contacts = await resp.json().catch(() => []);
                contact = (contacts || []).find(c => c.id === contactId);
            }
        } catch (e) { /* falls through to the not-found toast */ }
    }
    if (!contact) { showToast('Contacto no encontrado', 'error'); return; }
    // 22.12-07 (G-22.12-1-4 part 4a): resolve the contact's other-instance
    // address now, while the LAN peer feed is at hand — the invite modal
    // runs later, after the project picker, when the feed is gone. A
    // missing peer stays null: the backend then does the local add and
    // the toast says exactly that.
    let invitePeer = null;
    try {
        const peersResp = await api('/api/network/peers');
        const peers = peersResp.ok ? await peersResp.json().catch(() => []) : [];
        invitePeer = resolveCardInvitePeer(contact, peers || []);
    } catch (e) { /* no address, local-add toast stays honest */ }
    pendingGeneralInvite = {
        contactId,
        did: contact.did || '',
        userId: contact.remote_user_id,
        name: displayContactName(contact),
        peer: invitePeer,
        serverUrl: contact.server_url || '',
        tailcatAddr: contact.tailcat_addr || '',
    };
    const sel = document.getElementById('invite-pick-project');
    if (sel) {
        sel.innerHTML = '';
        const placeholder = document.createElement('option');
        placeholder.value = '';
        placeholder.textContent = 'Elige un proyecto…';
        sel.appendChild(placeholder);
        try {
            const resp = await api('/api/projects');
            const projects = resp.ok ? await resp.json().catch(() => []) : [];
            (projects || []).forEach(p => {
                const opt = document.createElement('option');
                opt.value = String(p.id);
                opt.textContent = p.name || ('Proyecto ' + p.id);
                sel.appendChild(opt);
            });
        } catch (e) { /* the picker still opens with the placeholder */ }
        // No default selection, ever: a preselected project would re-aim
        // the invite at the not-yet-shared project (F-UAT-23 recurrence).
        sel.value = '';
    }
    const person = document.getElementById('invite-pick-person');
    if (person) person.textContent = pendingGeneralInvite.name;
    const modal = document.getElementById('invite-pick-project-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    if (sel) sel.focus();
}

async function confirmGeneralInvite() {
    const target = pendingGeneralInvite;
    if (!target) return;
    const sel = document.getElementById('invite-pick-project');
    const pid = sel ? parseInt(sel.value, 10) : NaN;
    if (!pid) { showToast('Elige un proyecto para invitar a esta persona', 'warning'); return; }
    const pname = sel.options[sel.selectedIndex] ? sel.options[sel.selectedIndex].textContent : ('Proyecto ' + pid);
    pendingGeneralInvite = null;
    closeModal('invite-pick-project-modal');
    // The invite modal works on currentProject: open the picked project
    // first, then hand the known person (plus DID) to the modal.
    openProjectTab(pid, pname);
    await waitForProject(pid);
    openInviteKnownMember(target.userId, target.name, target.did, target.peer || null, target.serverUrl || '', target.tailcatAddr || '');
}

function cancelGeneralInvite() {
    pendingGeneralInvite = null;
    closeModal('invite-pick-project-modal');
}

// D-23.5-08: persona↔persona contact invite. Resolves the destination
// (LAN DID → fusion IP → server_url → tailcat_addr), POSTs
// /api/network/share with project_id:0, and tells the truth when there is
// no address (nothing sent, no local row, honest toast).
async function inviteContact(contactId) {
    const contact = (typeof lastContactsCache !== 'undefined' && lastContactsCache || []).find(c => c.id === contactId);
    if (!contact) { showToast('Contacto no encontrado', 'error'); return; }

    // Symptom 7 gate: never invite a peer that is already a hosted collaborator
    // (a server contact). Derive from hosted rows, never contacts.server_url.
    let _remoteProjectsForGate = [];
    try {
        const _rpResp = await api('/api/remote-projects');
        if (_rpResp && _rpResp.ok) {
            _remoteProjectsForGate = await _rpResp.json().catch(() => []) || [];
        }
    } catch (e) { /* best effort: fall through to normal flow */ }
    if (isServerContact(contact, _remoteProjectsForGate)) {
        showToast('Este contacto ya es un colaborador alojado en el servidor', 'info');
        return;
    }
    // Symptom 4: "Invitar" sends a PROJECT invitation (project_id > 0) with
    // accept/reject flow — never a bare contact request (project_id = 0).
    // A project must be selected first.
    const project = currentProject;
    if (!project || !project.id) {
        showToast('Selecciona un proyecto para invitar', 'warning');
        return;
    }

    // Resolve destination: LAN DID → fusion IP → server_url → tailcat_addr.
    let peer = null;
    try {
        const peersResp = await api('/api/network/peers');
        const peers = peersResp.ok ? await peersResp.json().catch(() => []) : [];
        peer = resolveCardInvitePeer(contact, peers || []) || null;
        // Fallback: server_url as a direct dial address.
        if (!peer && contact.server_url) {
            try {
                const u = new URL(contact.server_url);
                const port = Number(u.port) || (u.protocol === 'https:' ? 443 : 80);
                if (u.hostname && Number.isInteger(port) && port > 0 && port <= 65535) {
                    peer = { ip: u.hostname, port };
                }
            } catch (e) { /* keep null */ }
        }
    } catch (e) { /* feed unreadable — honest toast below */ }

    // No address at all → refuse degraded: nothing sent, no local row.
    if (!peer && !contact.tailcat_addr && !contact.server_url) {
        showToast('No hay dirección de red para este contacto; no se puede enviar la invitación.', 'warning');
        return;
    }

    const body = buildCardInviteBody({
        projectId: project.id,
        userId: contact.remote_user_id || 0,
        folder: '/',
        access: 'rw',
        joinerDid: contact.did || '',
        peer,
        tailcatAddr: contact.tailcat_addr || '',
        serverUrl: contact.server_url || '',
    });

    try {
        const response = await api('/api/network/share', {
            method: 'POST',
            body: JSON.stringify(body),
        });
        const data = await response.json().catch(() => ({}));
        const sentPeer = !!(peer || contact.tailcat_addr || contact.server_url);
        const fb = cardInviteFeedback({ sentPeer, ok: response.ok, data, status: response.status });
        // 23.18 (INV-12): a parked invite is planned deferred delivery, not a
        // failure. It still gets the ONE link; only a live delivery flips the
        // contact row to "Solicitud enviada".
        const delivered = response.ok && data && data.delivered === true;
        const parked = response.ok && data && data.parked === true;
        if (parked) {
            if (data.token) renderInviteLinkModal(data);
            showToast('Invitación preparada: tu contacto la verá al despertar.', 'success');
        } else {
            if (response.ok && fb.showLink && data && data.token) renderInviteLinkModal(data);
            showToast(fb.text, fb.kind);
        }
        if (delivered) {
            outgoingContactInvites.add(contactId);
            // Re-paint collaborator rows so the button flips to "Solicitud enviada".
            try { await loadServerDashboard(); } catch (e) { /* best effort */ }
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// D-23.5-04: "Dejar de alojar" — siempre habilitado. ConfirmationModal →
// gate-protected revoke-local (revoked_at + local folder delete + best-effort
// server→owner notice), then refresh the dashboard.
async function dejarDeAlojar(remoteId) {
    const confirmed = await ConfirmationModal.show('¿Dejar de alojar este proyecto? Se revocará el acceso y se borrará la copia local del servidor.', {
        title: 'Dejar de alojar',
        confirmText: 'Dejar de alojar',
        variant: 'danger',
    });
    if (!confirmed) return;
    try {
        const resp = await api('/api/remote-projects/revoke-local', {
            method: 'POST',
            body: JSON.stringify({ project_id: remoteId }),
        });
        if (resp.ok) {
            const data = await resp.json().catch(() => ({}));
            showToast(data.message || 'Proyecto dejado de alojar', 'success');
            await loadServerDashboard();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al dejar de alojar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// D-23.5-04/07: "Forzar sync" — solo cuando el colaborador está Alcanzable.
// POST /api/remote-projects/pull?id=<remoteId> (reuse, Plan 2).
async function forzarSync(remoteId) {
    showToast('Sincronizando…', 'info');
    try {
        const resp = await api(`/api/remote-projects/pull?id=${remoteId}&force=1`, { method: 'POST' });
        if (resp.ok) {
            const data = await resp.json().catch(() => ({}));
            showToast(data.message || 'Sincronización iniciada', 'success');
            try { await loadServerDashboard(); } catch (e) { /* best effort */ }
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al sincronizar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// D-23.5-06: per-collaborator activity drawer. Fetches GET /api/activity
// filtered by collaborator user_id and renders recent activity rows.
async function showCollaboratorLogs(userId) {
    const userName = (typeof lastContactsCache !== 'undefined' && lastContactsCache || [])
        .find(c => c.remote_user_id == userId)?.display_name || String(userId);
    try {
        const resp = await api(`/api/activity?user_id=${userId}&limit=50`);
        if (!resp.ok) { showToast('No se pudo cargar la actividad', 'error'); return; }
        const data = await resp.json();
        const activities = data.activities || [];
        const rows = activities.map(a => {
            const ts = a.created_at ? new Date(a.created_at).toLocaleString('es-ES') : '—';
            const action = escapeHtml(a.action || '');
            const path = escapeHtml(a.path || '');
            const details = escapeHtml(a.details || '');
            return `<tr><td style="padding:4px 8px;border-bottom:1px solid var(--border);">${ts}</td><td style="padding:4px 8px;border-bottom:1px solid var(--border);">${action}</td><td style="padding:4px 8px;border-bottom:1px solid var(--border);">${path}</td><td style="padding:4px 8px;border-bottom:1px solid var(--border);font-size:var(--fs-xs);color:var(--text-secondary);">${details}</td></tr>`;
        }).join('');
        const content = `
            <div style="padding:var(--space-2);">
                <div style="margin-bottom:var(--space-1);font-weight:600;">Actividad de <span style="font-weight:normal;">${escapeHtml(userName)}</span></div>
                <table style="width:100%;border-collapse:collapse;font-size:var(--fs-sm);">
                    <thead>
                        <tr style="text-align:left;color:var(--text-secondary);border-bottom:1px solid var(--border);">
                            <th style="padding:4px 8px;">Fecha</th>
                            <th style="padding:4px 8px;">Acción</th>
                            <th style="padding:4px 8px;">Proyecto</th>
                            <th style="padding:4px 8px;">Detalles</th>
                        </tr>
                    </thead>
                    <tbody>${rows || '<tr><td colspan="4" style="padding:8px;color:var(--text-secondary);">Sin actividad registrada</td></tr>'}</tbody>
                </table>
            </div>`;
        openModal({
            title: 'Logs — ' + escapeHtml(userName),
            content,
            size: 'lg',
        });
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// 23.18: one planned deferred-delivery link. The custodio parks the
// authority-signed invite and serves it when the contact wakes up; there is
// no second address to copy and no failure claim to make here (INV-12).
function renderInviteLinkModal(invite) {
    document.getElementById('invite-link-title').textContent = 'Invitación Creada';
    document.getElementById('invite-link-msg').textContent = 'Tu contacto no está despierto, pero podrá acceder a tu proyecto cuando se despierte con este enlace.';
    const inviteLinkEl = document.getElementById('invite-link-url');
    const token = invite.token;
    // 23.18-15 (G-23.18-1): point at the custodian when the invite names it;
    // the owner's server_url may be the asleep authority.
    const url = invite.custodian_url || invite.server_url;
    // D-03: full join link when a URL is known; the token goes URL-encoded
    // in the query string (base64 may contain +/=/&). Without a URL, keep
    // the historical bare-token fallback (CA-01).
    inviteLinkEl.value = url
        ? `${url}/join?join_token=${encodeURIComponent(token)}`
        : token;
    const inviteModal = document.getElementById('invite-link-modal');
    const inviteTrigger = document.activeElement;
    if (inviteTrigger && inviteTrigger.id && inviteModal) {
        const c = inviteModal.querySelector('.modal-content');
        if (c) c.dataset.triggerId = inviteTrigger.id;
    }
    if (inviteModal) {
        inviteModal.classList.add('active');
        trapFocus(inviteModal);
    }
}

async function inviteToProject() {
    if (!currentProject) return;
    const folder = document.getElementById('invite-folder').value || '/';
    // 22.8-GAPS G7: la distinción se retira de la UI; el acceso enviado es
    // siempre 'rw' (el campo persiste bajo el capó, backend intacto).
    const access = 'rw';
    const knownUserId = document.getElementById('invite-known-user').value;
    const btn = document.querySelector('#invite-project-modal [data-action="act_97"]');
    if (btn) { btn.disabled = true; btn.textContent = 'Creando...'; }

    // Invitación a un conocido (Conexiones viables): la cuenta ya existe en
    // esta instancia, así que la invitación ES añadirlo como miembro…
    // salvo que el contacto viva en otra máquina (22.12-07 G-22.12-1-4
    // parte 4a): entonces viajan DID más dirección y el backend empuja la
    // invitación al peer por la pata de delivery; el toast cuenta la
    // verdad (entregado al peer frente a añadido local).
    if (knownUserId) {
        // 22.12-15 (G-22.12-2-6): re-resolve the peer at submit time against
        // a fresh /api/network/peers read instead of trusting the card-click
        // snapshot — the contact may have gone DID-less/mismatched since the
        // card was opened, and the IP fallback must have a current peer feed.
        let peer = _invitePeer;
        try {
            const peersResp = await api('/api/network/peers');
            if (peersResp.ok) {
                const freshPeers = await peersResp.json().catch(() => []);
                const contact = { did: _inviteKnownDid, server_url: _inviteServerUrl };
                peer = resolveCardInvitePeer(contact, freshPeers || []) || null;
                // Fallback for server contacts: if no LAN peer matched but the
                // contact has a server_url, build a peer from it so the invite
                // is pushed via the server's address (not just LAN).
                if (!peer && _inviteServerUrl) {
                    try {
                        const u = new URL(_inviteServerUrl);
                        const port = Number(u.port) || (u.protocol === 'https:' ? 443 : 80);
                        if (u.hostname && Number.isInteger(port) && port > 0 && port <= 65535) {
                            peer = { ip: u.hostname, port };
                        }
                    } catch (e) { /* keep null */ }
                }
            }
        } catch (e) { /* feed unreadable — keep the snapshot peer */ }
        const body = buildCardInviteBody({
            projectId: currentProject.id,
            userId: parseInt(knownUserId, 10),
            folder,
            access,
            joinerDid: _inviteKnownDid || '',
            peer,
            tailcatAddr: _inviteTailcatAddr || '',
            serverUrl: _inviteServerUrl || '',
        });
        try {
            const response = await api('/api/projects/members', {
                method: 'POST',
                body: JSON.stringify(body),
            });
            const data = await response.json().catch(() => ({}));
            const sentPeer = !!(peer || _inviteTailcatAddr || _inviteServerUrl);
            const fb = cardInviteFeedback({ sentPeer, ok: response.ok, data, status: response.status });
            // 23.18 (INV-12): parked means planned deferred delivery — the
            // collaborator sees the invite in Pendientes when they wake. It
            // gets the single deferred link, never a "not sent" claim.
            const parked = response.ok && data && data.parked === true;
            const directDelivered = response.ok && data && data.directDelivered === true;
            if (response.ok) {
                closeModal('invite-project-modal');
                resetInviteKnownMember();
                if (directDelivered) {
                    // Entregada directamente al colaborador conectado:
                    // no mostramos el token de invitación manual.
                    showToast('Invitación entregada al colaborador; aparecerá en sus Pendientes al despertar.', 'success');
                } else if (parked) {
                    if (data.token) renderInviteLinkModal(data);
                    showToast('Invitación preparada: tu contacto la verá al despertar.', 'success');
                } else {
                    if (fb.showLink && data && data.token) renderInviteLinkModal(data);
                    showToast(fb.text, fb.kind);
                }
                await loadMembersSidebar(activeTabId);
            } else {
                showToast(fb.text, fb.kind);
            }
        } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
        if (btn) { btn.disabled = false; btn.textContent = 'Crear token'; }
        return;
    }

    try {
        const response = await api('/api/projects/invites', {
            method: 'POST',
            body: JSON.stringify({ project_id: currentProject.id, folder_path: folder, access, joiner_did: _inviteKnownDid || '' }),
        });
        if (response.ok) {
            const invite = await response.json();
            closeModal('invite-project-modal');
            renderInviteLinkModal(invite);
        } else {
            const body = await response.json().catch(() => ({}));
            showToast('Error al invitar: ' + (body.error || response.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
    if (btn) { btn.disabled = false; btn.textContent = 'Crear token'; }
}

function copyInviteLink() {
    const input = document.getElementById('invite-link-url');
    if (!input) return;
    copyToClipboard(input.value)
        .then(() => closeModal('invite-link-modal'))
        .catch(() => { input.select(); showToast('No se pudo copiar el enlace', 'error'); });
}

// File Explorer
function setupFileExplorer() {
    // Per-tab drag-drop is set up in openProjectTab flow
}

function getTabEl(suffix) {
    if (activeTabId && activeTabId.startsWith('project-')) {
        // F-UAT-05: el elemento del breadcrumb es `pd-breadcrumb-<tabId>`
        // (createProjectTabContent), no `pd-<suffix>-<tabId>` — el mapeo
        // genérico devolvía null y el breadcrumb nunca se pintaba, con lo
        // que dentro de una carpeta no había forma de volver a la raíz.
        if (suffix === 'file-breadcrumb') {
            return document.getElementById(`pd-breadcrumb-${activeTabId}`);
        }
        return document.getElementById(`pd-${suffix}-${activeTabId}`);
    }
    return document.getElementById(suffix === 'file-list' ? 'file-list' : suffix === 'file-breadcrumb' ? 'file-breadcrumb' : suffix);
}

function filesNavigateTo(path) {
    filesCurrentPath = path;
    if (activeTabId && tabStates[activeTabId]) {
        tabStates[activeTabId].filesCurrentPath = path;
        tabStates[activeTabId].selectedFiles = new Set();
        // The query is scoped to the selection we just dropped, so it must not
        // survive into the next folder.
        filesResetBulkSearch(activeTabId);
    }
    filesLoadDir();
}

function filesLoadDir() {
    const tbody = getTabEl('file-list');
    if (!tbody || !currentProject) return;
    tbody.innerHTML = renderSkeletonTable(5, 6);
    api(`/api/files?action=list&project_id=${currentProject.id}&path=${encodeURIComponent(filesCurrentPath)}`)
        .then(r => r.json())
        .then(files => {
            if (!files || files.length === 0) { tbody.innerHTML = renderEmptyState({ message: 'Carpeta vacía', colspan: 6 }); return; }
            files.sort((a, b) => { if (a.is_dir !== b.is_dir) return a.is_dir ? -1 : 1; return a.name.localeCompare(b.name); });
            // Ensure selectedFiles exists for this tab
            if (!tabStates[activeTabId]) tabStates[activeTabId] = { currentProject: null, filesCurrentPath: '/' };
            if (!tabStates[activeTabId].selectedFiles) tabStates[activeTabId].selectedFiles = new Set();
            const selectedFiles = tabStates[activeTabId].selectedFiles;
            tbody.innerHTML = files.map(f => {
                const icon = f.is_dir ? '\uD83D\uDCC1' : getFileIcon(f.name);
                const dblclick = f.is_dir ? `ondblclick="filesNavigateTo('${f.path.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}')"` : '';
                const date = new Date(f.modified).toLocaleDateString('es-ES', { day: '2-digit', month: 'short', year: 'numeric' });
                const escapedPath = escapeHtml(f.path).replace(/'/g, "\\'").replace(/"/g, '"');
                const isSelected = selectedFiles.has(f.path);
                return `<tr ${dblclick} data-file-path="${escapeHtml(f.path)}">
                    <td><input type="checkbox" class="file-row-checkbox" ${isSelected ? 'checked' : ''} onchange="filesToggleRow('${activeTabId}', '${escapeHtml(f.path).replace(/'/g, "\\'")}', this)"></td>
                    <td><span class="file-name"><span class="file-icon">${icon}</span>${escapeHtml(f.name)}</span></td>
                    <td>${(() => { const kind = f.persistent_kind === 'project_file' ? 'Proyecto' : f.persistent_kind ? 'Persistente' : ''; return kind ? `${getFileType(f)} · ${kind}` : getFileType(f); })()}</td>
                    <!-- F-UAT-04 (owner 2026-10-12): a marked file keeps its
                         media type — the kind reads as a suffix ("Vídeo ·
                         Persistente") instead of eating it; unmarked files
                         keep the extension label (never blank — getFileType
                         falls back to "Archivo"). -->
                    <td>${f.is_dir ? '-' : formatBytes(f.size)}</td>
                    <td class="file-date">${date}</td>
                    <td>
                        ${!f.is_dir ? `<button class="btn btn-secondary btn-sm" onclick="event.stopPropagation();filesDownload('${f.path}', '${f.name}')">Bajar</button>` : ''}
                        <button class="btn btn-danger btn-sm" onclick="event.stopPropagation();filesDelete('${f.path}', '${f.name}')">X</button>
                    </td>
                </tr>`;
            }).join('');
            filesUpdateBulkBar();
        })
        .catch(e => { console.error('filesLoadDir error:', e); tbody.innerHTML = renderEmptyState({ message: 'Error al cargar: ' + escapeHtml(e.message || e), action: { variant: 'outline', onclick: 'filesLoadDir()', text: 'Reintentar' }, colspan: 6 }); });
    filesUpdateBreadcrumb();
}

function getFileIcon(name) {
    const ext = name.split('.').pop().toLowerCase();
    const icons = {
        pdf: '\uD83D\uDCC4', doc: '\uD83D\uDCDD', docx: '\uD83D\uDCDD', txt: '\uD83D\uDCDD',
        xls: '\uD83D\uDCCA', xlsx: '\uD83D\uDCCA', csv: '\uD83D\uDCCA',
        jpg: '\uD83D\uDDBC', jpeg: '\uD83D\uDDBC', png: '\uD83D\uDDBC', gif: '\uD83D\uDDBC', svg: '\uD83D\uDDBC',
        mp4: '\uD83C\uDFAC', mov: '\uD83C\uDFAC', avi: '\uD83C\uDFAC',
        mp3: '\uD83C\uDFB5', wav: '\uD83C\uDFB5',
        zip: '\uD83D\uDCE6', rar: '\uD83D\uDCE6',
        psd: '\uD83C\uDFA8', ai: '\uD83C\uDFA8', prproj: '\uD83C\uDFA8',
    };
    return icons[ext] || '\uD83D\uDCC4';
}

// Extension to type label map for the "Tipo" column
// Derived from is_dir + extension; backend does not provide mime or per-file sync state
const FILE_TYPE_MAP = {
    // Documentos
    txt: 'Documento', md: 'Documento', rtf: 'Documento', tex: 'Documento',
    pdf: 'PDF',
    doc: 'Documento', docx: 'Documento', odt: 'Documento',
    // Hojas de cálculo
    xls: 'Hoja de cálculo', xlsx: 'Hoja de cálculo', ods: 'Hoja de cálculo', csv: 'Hoja de cálculo',
    // Imágenes
    jpg: 'Imagen', jpeg: 'Imagen', png: 'Imagen', gif: 'Imagen', svg: 'Imagen', webp: 'Imagen', bmp: 'Imagen', tiff: 'Imagen', ico: 'Imagen',
    // Vídeo
    mp4: 'Vídeo', mov: 'Vídeo', avi: 'Vídeo', mkv: 'Vídeo', webm: 'Vídeo', flv: 'Vídeo', wmv: 'Vídeo',
    // Audio
    mp3: 'Audio', wav: 'Audio', flac: 'Audio', ogg: 'Audio', m4a: 'Audio', aac: 'Audio',
    // Código
    js: 'Código', ts: 'Código', jsx: 'Código', tsx: 'Código',
    py: 'Código', rb: 'Código', php: 'Código', java: 'Código', cpp: 'Código', c: 'Código', h: 'Código', hpp: 'Código',
    cs: 'Código', go: 'Código', rs: 'Código', swift: 'Código', kt: 'Código',
    html: 'Código', htm: 'Código', css: 'Código', scss: 'Código', sass: 'Código', less: 'Código',
    json: 'Código', xml: 'Código', yaml: 'Código', yml: 'Código', toml: 'Código',
    sql: 'Código', sh: 'Código', bat: 'Código', ps1: 'Código',
    // Archivos comprimidos
    zip: 'Archivo', rar: 'Archivo', '7z': 'Archivo', tar: 'Archivo', gz: 'Archivo', bz2: 'Archivo', xz: 'Archivo',
    // Otros
    psd: 'Diseño', ai: 'Diseño', fig: 'Diseño', sketch: 'Diseño', xd: 'Diseño',
    prproj: 'Proyecto', aep: 'Proyecto', fcp: 'Proyecto',
    exe: 'Ejecutable', dll: 'Ejecutable', so: 'Ejecutable', dylib: 'Ejecutable', app: 'Ejecutable',
    apk: 'Ejecutable', ipa: 'Ejecutable',
    db: 'Base de datos', sqlite: 'Base de datos', sqlitedb: 'Base de datos',
    log: 'Log',
    font: 'Fuente', ttf: 'Fuente', otf: 'Fuente', woff: 'Fuente', woff2: 'Fuente',
};

function getFileType(file) {
    if (file.is_dir) return 'Carpeta';
    const ext = (file.name.split('.').pop() || '').toLowerCase();
    return FILE_TYPE_MAP[ext] || 'Archivo';
}

function filesUpdateBreadcrumb() {
    const container = getTabEl('file-breadcrumb');
    if (!container) return;
    const parts = filesCurrentPath.split('/').filter(Boolean);
    let html = '<button class="btn btn-secondary btn-sm" onclick="filesNavigateTo(\'/\')" style="padding:2px 6px;" title="Raíz">🏠</button>';
    let cumulative = '';
    for (const part of parts) {
        cumulative += '/' + part;
        const p = cumulative;
        html += '<span class="breadcrumb-sep" style="margin:0 2px;">&rsaquo;</span>';
        html += `<button class="btn btn-secondary btn-sm" onclick="filesNavigateTo('${p}')" style="padding:2px 6px;">${part}</button>`;
    }
    // Add "Subir" button when not at root
    if (filesCurrentPath !== '/') {
        const parentPath = filesCurrentPath.substring(0, filesCurrentPath.lastIndexOf('/')) || '/';
        html = `<button class="btn btn-secondary btn-sm breadcrumb-up" onclick="filesNavigateTo('${parentPath}')" title="Subir a carpeta padre" aria-label="Subir">↑ Subir</button>` + html;
    }
    container.innerHTML = html;
}

function filesGetSelectedPaths() {
    if (!activeTabId || !tabStates[activeTabId] || !tabStates[activeTabId].selectedFiles) return [];
    return Array.from(tabStates[activeTabId].selectedFiles);
}

function filesUpdateBulkBar() {
    if (!activeTabId) return;
    const bulkBar = document.getElementById(`pd-bulk-bar-${activeTabId}`);
    const countEl = document.getElementById(`pd-bulk-count-${activeTabId}`);
    const checkAll = document.getElementById(`pd-check-all-${activeTabId}`);
    if (!bulkBar || !countEl || !checkAll) return;
    const selected = filesGetSelectedPaths();
    const count = selected.length;
    if (count > 0) {
        bulkBar.classList.remove('hidden');
        countEl.textContent = `${count} seleccionado${count !== 1 ? 's' : ''}`;
    } else {
        bulkBar.classList.add('hidden');
        countEl.textContent = '0 seleccionados';
        // Nothing selected means nothing to search: drop a stale query so it
        // does not reappear (and hide rows) on the next selection.
        filesResetBulkSearch(activeTabId);
    }
    filesApplyBulkSearch();
    // Update select-all checkbox state
    const tbody = getTabEl('file-list');
    const checkboxes = tbody ? tbody.querySelectorAll('.file-row-checkbox') : [];
    const visibleCheckboxes = Array.from(checkboxes).filter(cb => !cb.disabled);
    checkAll.checked = visibleCheckboxes.length > 0 && visibleCheckboxes.every(cb => cb.checked);
    checkAll.indeterminate = visibleCheckboxes.length > 0 && !checkAll.checked && Array.from(checkboxes).some(cb => cb.checked);
}

// filesApplyBulkSearch hides every row that the active query does not match,
// so the visible table is exactly the selection the bulk actions will apply
// to. Matching is a case-insensitive substring test on the file name, not the
// full path: typing "pecka" finds "Peekaboo (Instrumental).m4a" wherever it
// sits in the tree. Returns the match count for the "x de y" readout.
function filesApplyBulkSearch() {
    if (!activeTabId) return { matched: 0, total: 0 };
    const state = tabStates[activeTabId] || {};
    const query = (state.bulkSearch || '').trim().toLowerCase();
    const selected = new Set(filesGetSelectedPaths());
    const tbody = getTabEl('file-list');
    const rows = tbody ? tbody.querySelectorAll('tr[data-file-path]') : [];

    let matched = 0;
    rows.forEach(row => {
        if (!query) {
            row.classList.remove('u-js-hidden'); row.style.display = '';
            return;
        }
        const path = row.dataset.filePath;
        const name = path.split('/').pop() || path;
        const hit = selected.has(path) && name.toLowerCase().includes(query);
        if (hit) matched++;
        row.style.display = hit ? '' : 'none';
    });

    const counter = document.getElementById(`pd-bulk-search-count-${activeTabId}`);
    if (counter) {
        const total = selected.size;
        counter.textContent = query
            ? `${matched} de ${total} archivo${total !== 1 ? 's' : ''} coincide${matched !== 1 ? 'n' : ''}`
            : '';
    }
    return { matched, total: selected.size };
}

// filesBulkSearch narrows the selection as the user types. The selection
// itself is never touched: filtering only decides what stays visible, so a
// name that matches a selected file keeps it selected.
function filesBulkSearch(tabId, value) {
    if (!tabStates[tabId]) return;
    const state = tabStates[tabId];
    const query = value || '';
    if (query.trim() && !state.bulkSearchSnapshot) {
        // Snapshot once per search so Escape can put the selection back the
        // way it was before the query narrowed it.
        state.bulkSearchSnapshot = Array.from(state.selectedFiles || []);
    }
    state.bulkSearch = query;
    filesUpdateBulkBar();
}

function filesBulkSearchKey(event, tabId) {
    if (event.key !== 'Escape') return;
    event.preventDefault();
    filesBulkSearchClose(tabId);
}

// Escape dismisses the search: query gone, counter gone, rows all visible
// again and the selection restored to the snapshot taken when the search
// started. The field stays in the bar (empty and blurred) so the next search
// does not require re-selecting first.
function filesBulkSearchClose(tabId) {
    if (!tabStates[tabId]) return;
    const state = tabStates[tabId];
    const input = document.getElementById(`pd-bulk-search-${tabId}`);
    if (input) {
        input.value = '';
        input.blur();
    }
    state.bulkSearch = '';
    if (state.bulkSearchSnapshot) {
        // Only restore paths still on screen: a reload since the snapshot
        // would otherwise leave phantom entries in the count.
        const tbody = getTabEl('file-list');
        const present = new Set(tbody
            ? Array.from(tbody.querySelectorAll('tr[data-file-path]')).map(r => r.dataset.filePath)
            : []);
        state.selectedFiles = new Set(state.bulkSearchSnapshot.filter(p => present.has(p)));
        state.bulkSearchSnapshot = null;
        filesSyncSelectionUI();
    }
    filesUpdateBulkBar();
}

function filesResetBulkSearch(tabId) {
    if (!tabStates[tabId]) return;
    const state = tabStates[tabId];
    if (!state.bulkSearch && !state.bulkSearchSnapshot) return;
    state.bulkSearch = '';
    state.bulkSearchSnapshot = null;
    const input = document.getElementById(`pd-bulk-search-${tabId}`);
    if (input) input.value = '';
}

// filesSyncSelectionUI mirrors selectedFiles onto the rendered checkboxes and
// row highlights, for the paths that changed without a checkbox event (search
// restore, clear).
function filesSyncSelectionUI() {
    const tbody = getTabEl('file-list');
    if (!tbody) return;
    const selected = new Set(filesGetSelectedPaths());
    tbody.querySelectorAll('tr[data-file-path]').forEach(row => {
        const checkbox = row.querySelector('.file-row-checkbox');
        const isSelected = selected.has(row.dataset.filePath);
        if (checkbox) checkbox.checked = isSelected;
        row.classList.toggle('selected', isSelected);
    });
}

function filesToggleRow(tabId, path, checkbox) {
    if (!tabStates[tabId]) tabStates[tabId] = { currentProject: null, filesCurrentPath: '/' };
    if (!tabStates[tabId].selectedFiles) tabStates[tabId].selectedFiles = new Set();
    const selectedFiles = tabStates[tabId].selectedFiles;
    if (checkbox.checked) {
        selectedFiles.add(path);
    } else {
        selectedFiles.delete(path);
    }
    // Update row visual state
    const row = checkbox.closest('tr');
    if (row) row.classList.toggle('selected', checkbox.checked);
    filesUpdateBulkBar();
}

function filesToggleSelectAll(tabId) {
    if (!tabStates[tabId]) tabStates[tabId] = { currentProject: null, filesCurrentPath: '/' };
    if (!tabStates[tabId].selectedFiles) tabStates[tabId].selectedFiles = new Set();
    const selectedFiles = tabStates[tabId].selectedFiles;
    const checkAll = document.getElementById(`pd-check-all-${tabId}`);
    if (!checkAll) return;
    const tbody = getTabEl('file-list');
    const checkboxes = tbody ? tbody.querySelectorAll('.file-row-checkbox') : [];
    checkboxes.forEach(cb => {
        const row = cb.closest('tr');
        const path = row ? row.dataset.filePath : null;
        if (path) {
            cb.checked = checkAll.checked;
            if (checkAll.checked) {
                selectedFiles.add(path);
            } else {
                selectedFiles.delete(path);
            }
            if (row) row.classList.toggle('selected', checkAll.checked);
        }
    });
    filesUpdateBulkBar();
}

function filesClearSelection() {
    if (!activeTabId || !tabStates[activeTabId]) return;
    tabStates[activeTabId].selectedFiles = new Set();
    filesResetBulkSearch(activeTabId);
    const checkAll = document.getElementById(`pd-check-all-${activeTabId}`);
    if (checkAll) checkAll.checked = false;
    filesSyncSelectionUI();
    filesUpdateBulkBar();
}

async function filesBulkAction(tabId, action) {
    const paths = filesGetSelectedPaths();
    if (paths.length === 0) {
        showToast('No hay archivos seleccionados', 'warning');
        return;
    }
    
    const actionLabels = {
        delete: 'Eliminar',
        persistent: 'Marcar como persistente',
        project_file: 'Marcar como archivo de proyecto'
    };
    
    const actionLabel = actionLabels[action] || action;
    const projectId = currentProject.id;
    
    // Show confirmation modal with file list
    const displayPaths = paths.slice(0, 5);
    const moreCount = paths.length - 5;
    let message = `¿${actionLabel} ${paths.length} elemento${paths.length !== 1 ? 's' : ''}?\n\n`;
    message += displayPaths.map(p => `• ${p}`).join('\n');
    if (moreCount > 0) {
        message += `\n• ... y ${moreCount} m\u00e1s`;
    }
    
    let confirmed = false;
    
    if (action === 'delete') {
        // For delete, require typing "ELIMINAR"
        confirmed = await ConfirmationModal.show(message, {
            title: 'Confirmar eliminaci\u00f3n en lote',
            confirmText: 'Eliminar',
            cancelText: 'Cancelar',
            variant: 'danger',
            requireInput: 'ELIMINAR',
            inputPlaceholder: 'Escribe ELIMINAR para confirmar'
        });
    } else {
        confirmed = await ConfirmationModal.show(message, {
            title: `Confirmar ${actionLabel.toLowerCase()} en lote`,
            confirmText: actionLabel,
            cancelText: 'Cancelar',
            variant: action === 'persistent' ? 'primary' : 'secondary'
        });
    }
    
    if (!confirmed) return;
    
    // Call the bulk API. project_id and action travel in the query string:
    // FilesHandler.ServeHTTP reads them from there, so a body-only POST is
    // refused with "project_id required" before it ever reaches the body.
    // The query action selects the handler ("bulk"); the operation itself
    // (delete / persistent / project_file / edit) travels in the body.
    try {
        const resp = await api(`/api/files/bulk?project_id=${projectId}&action=bulk`, {
            method: 'POST',
            body: JSON.stringify({ project_id: projectId, paths, action })
        });
        const result = await resp.json();
        
        if (!resp.ok) {
            showToast(result.error || 'Error en acci\u00f3n en lote', 'error');
            return;
        }
        
        // Show results
        const succeeded = result.succeeded || [];
        const failed = result.failed || [];
        
        if (succeeded.length > 0) {
            showToast(`${succeeded.length} elemento${succeeded.length !== 1 ? 's' : ''} ${action === 'delete' ? 'eliminado' : 'actualizado'}${succeeded.length !== 1 ? 's' : ''} correctamente`, 'success');
        }
        if (failed.length > 0) {
            const reasons = failed.map(f => `${f.path}: ${f.reason}`).join('; ');
            showToast(`${failed.length} fallaron: ${reasons}`, 'error');
        }
        
        // Refresh the file list and clear selection
        filesClearSelection();
        filesLoadDir();
        
    } catch (e) {
        showToast('Error de conexi\u00f3n', 'error');
    }
}

// The two owner kinds the bulk edit modal can apply, with the label used in
// every user-facing string so the toast and the button always agree.
const BULK_EDIT_KINDS = {
    persistent: {
        label: 'persistente',
        action: 'Convertir a persistente',
        hint: 'Un archivo persistente no se borra por error y se sincroniza siempre con el resto del proyecto.'
    },
    project_file: {
        label: 'archivo de proyecto',
        action: 'Marcar como archivo de proyecto',
        hint: 'El archivo queda etiquetado como material del proyecto, visible para el resto de miembros.'
    }
};

// Server reasons are English and logged server-side; the UI shows them in
// Spanish. An unknown reason falls through untouched rather than being hidden.
const BULK_FAILURE_REASONS = {
    'not found': 'no encontrado',
    'access denied': 'sin permiso',
    'failed to mark': 'no se pudo marcar',
    'failed to delete': 'no se pudo eliminar',
    'internal error': 'error interno'
};

function filesBulkFailureText(reason) {
    if (!reason) return 'error desconocido';
    return BULK_FAILURE_REASONS[reason] || reason;
}

// showBulkEditModal opens the kind picker for the current selection. The
// per-file checkboxes start on the rows the active search left visible, so
// 'search then edit' edits the matches rather than the whole selection.
function showBulkEditModal(tabId) {
    if (!currentProject) return;
    const targetTabId = tabId || activeTabId;
    const selected = filesGetSelectedPaths();
    if (selected.length === 0) {
        showToast('No hay archivos seleccionados', 'warning');
        return;
    }

    const state = tabStates[targetTabId] || {};
    const query = (state.bulkSearch || '').trim().toLowerCase();
    const candidates = query
        ? selected.filter(p => (p.split('/').pop() || p).toLowerCase().includes(query))
        : selected;

    if (candidates.length === 0) {
        showToast('Ningún archivo seleccionado coincide con la búsqueda', 'warning');
        return;
    }

    const summary = document.getElementById('bulk-edit-summary');
    if (summary) {
        summary.textContent = query
            ? `${candidates.length} de ${selected.length} archivo${selected.length !== 1 ? 's' : ''} seleccionado${selected.length !== 1 ? 's' : ''} coincide${candidates.length !== 1 ? 'n' : ''} con la búsqueda`
            : `${selected.length} archivo${selected.length !== 1 ? 's' : ''} seleccionado${selected.length !== 1 ? 's' : ''}`;
    }

    const list = document.getElementById('bulk-edit-list');
    if (list) {
        list.innerHTML = candidates.map(p => {
            const name = p.split('/').pop() || p;
            // escapeHtml does not touch quotes, so close the attribute hole
            // here: a path with a " must not be able to break out of value="".
            const attrPath = escapeHtml(p).replace(/"/g, '&quot;');
            return `<label style="display:flex;align-items:center;gap:var(--space-2);cursor:pointer;">
                <input type="checkbox" class="bulk-edit-file" value="${attrPath}" checked style="width:auto;">
                <span>${escapeHtml(name)}</span>
                <span class="text-secondary text-xs">${escapeHtml(p)}</span>
            </label>`;
        }).join('');
    }

    const kindSelect = document.getElementById('bulk-edit-kind');
    if (kindSelect) kindSelect.value = 'persistent';
    filesBulkEditKindChanged();

    const modal = document.getElementById('bulk-edit-modal');
    if (!modal) return;
    modal.dataset.tabId = targetTabId;
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
}

// Keeps the submit button and the hint in step with the selected kind.
function filesBulkEditKindChanged() {
    const kindSelect = document.getElementById('bulk-edit-kind');
    if (!kindSelect) return;
    const kind = BULK_EDIT_KINDS[kindSelect.value] || BULK_EDIT_KINDS.persistent;
    const submit = document.getElementById('bulk-edit-submit');
    if (submit) submit.textContent = kind.action;
    const hint = document.getElementById('bulk-edit-kind-hint');
    if (hint) hint.textContent = kind.hint;
}

// submitBulkEdit applies the chosen kind to the ticked files via one
// action=edit request, then reports success and per-path failures separately:
// a batch that half-succeeded must not read as a plain success.
async function submitBulkEdit() {
    const modal = document.getElementById('bulk-edit-modal');
    const list = document.getElementById('bulk-edit-list');
    const kindSelect = document.getElementById('bulk-edit-kind');
    if (!modal || !list || !kindSelect || !currentProject) return;

    const checked = Array.from(list.querySelectorAll('.bulk-edit-file:checked')).map(cb => cb.value);
    if (checked.length === 0) {
        showToast('Selecciona al menos un archivo', 'warning');
        return;
    }

    const kind = BULK_EDIT_KINDS[kindSelect.value] ? kindSelect.value : 'persistent';
    const submitBtn = document.getElementById('bulk-edit-submit');
    if (submitBtn) submitBtn.disabled = true;

    try {
        // action=bulk picks the handler; "edit" is the operation and rides in
        // the body, the same shape every other bulk action uses.
        const resp = await api(`/api/files/bulk?project_id=${currentProject.id}&action=bulk`, {
            method: 'POST',
            body: JSON.stringify({ action: 'edit', kind, paths: checked })
        });
        const result = await resp.json();

        if (!resp.ok) {
            showToast(result.error || 'Error al editar los archivos', 'error');
            return;
        }

        const succeeded = result.succeeded || [];
        const failed = result.failed || [];

        if (succeeded.length > 0) {
            const n = succeeded.length;
            showToast(`${n} archivo${n !== 1 ? 's' : ''} marcado${n !== 1 ? 's' : ''} como ${BULK_EDIT_KINDS[kind].label}`, 'success');
        }
        if (failed.length > 0) {
            // Name the first few so the message stays readable; the count
            // still reports the true total.
            const MAX_SHOWN = 3;
            const shown = failed.slice(0, MAX_SHOWN)
                .map(f => `${f.path}: ${filesBulkFailureText(f.reason)} — omitido`)
                .join('; ');
            const rest = failed.length > MAX_SHOWN ? `; y ${failed.length - MAX_SHOWN} más` : '';
            showToast(`${failed.length} sin editar: ${shown}${rest}`, 'error');
        }

        closeModal('bulk-edit-modal');
        filesClearSelection();
        filesLoadDir();
    } catch (e) {
        showToast('Error de conexi\u00f3n', 'error');
    } finally {
        if (submitBtn) submitBtn.disabled = false;
    }
}

function filesUpload() {
    const input = getTabEl('file-input');
    if (input) input.click();
}

// 24.5-GAP: registro de transferencias iniciadas desde el explorador de archivos
// para que aparezcan en el panel global de transferencias con progreso honesto.
function registerManualTransfer(id, phase, name) {
    const key = String(id);
    if (transferStore.state[key] && transferStore.state[key].active === true) return;   // ya hay una en curso
    transferStore.state[key] = {
        active: true,
        idle: false,
        phase: phase || null,
        initial: true,
        sawActive: false,
        startedAt: Date.now(),
        bytes: 0,
        total: 0,
        manual: true,
        sourceName: name,
    };
    if (!transferStore.timer) transferStore.timer = setInterval(() => transferStore.tick(), 500);
    renderTransferPanelState(transferStore.state);
}

function updateManualTransferProgress(id, bytes, total) {
    const key = String(id);
    const st = transferStore.state[key];
    if (!st || !st.manual) return;
    st.bytes = bytes;
    st.total = total;
    renderTransferPanelState(transferStore.state);
}

function filesHandleUpload(fileList) {
    if (!currentProject) return;
    const formData = new FormData();
    formData.append('path', filesCurrentPath);
    for (let i = 0; i < fileList.length; i++) formData.append('files', fileList[i]);
    const xhr = new XMLHttpRequest();
    xhr.open('POST', `/api/files?action=upload&project_id=${currentProject.id}`);
    showToast('Subiendo archivo(s)...', 'info', 'Transferencia', 30000);
    registerManualTransfer(currentProject.id, 'push', currentProject.name || 'Proyecto ' + currentProject.id);
    xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable) updateManualTransferProgress(currentProject.id, ev.loaded, ev.total);
    };
    xhr.onload = () => {
        if (xhr.status === 200) {
            showToast('Archivo(s) subido(s)', 'success');
            const st = transferStore.state[String(currentProject.id)];
            if (st && st.manual) {
                st.active = false;
                st.idle = true;
                st.resolvedStatus = 'completado';
            }
            filesLoadDir();
            renderTransferPanelState(transferStore.state);
            return;
        }
        let msg = 'Error al subir';
        try { const data = JSON.parse(xhr.responseText || ''); if (data && data.error) msg = String(data.error); } catch (_) { /* keep generic */ }
        showToast(msg, 'error');
        const st = transferStore.state[String(currentProject.id)];
        if (st && st.manual) {
            st.active = false;
            st.idle = true;
            st.resolvedStatus = 'fallido';
        }
        renderTransferPanelState(transferStore.state);
    };
    xhr.onerror = () => {
        showToast('Error de conexión al subir', 'error');
        const st = transferStore.state[String(currentProject.id)];
        if (st && st.manual) {
            st.active = false;
            st.idle = true;
            st.resolvedStatus = 'fallido';
        }
        renderTransferPanelState(transferStore.state);
    };
    xhr.send(formData);
}

function filesMkdir() {
    if (!currentProject) return;
    PromptModal.show('Nombre de la nueva carpeta:', { placeholder: 'Nueva carpeta' }).then(name => {
        if (!name) return;
        api(`/api/files?action=mkdir&project_id=${currentProject.id}`, {
            method: 'POST',
            body: JSON.stringify({ path: filesCurrentPath, name }),
        }).then(r => r.json()).then(() => filesLoadDir()).catch(() => showToast('Error al crear carpeta', 'error'));
    });
}

async function filesDelete(path, name) {
    if (!currentProject) return;
    if (!await ConfirmationModal.show('Eliminar "' + name + '"?')) return;
    api(`/api/files?action=delete&project_id=${currentProject.id}&path=${encodeURIComponent(path)}`, { method: 'DELETE' })
        .then(r => r.json()).then(() => filesLoadDir()).catch(() => showToast('Error al eliminar', 'error'));
}

function filesDownload(path, name) {
    if (!currentProject) return;
    fetch(`/api/files?action=download&project_id=${currentProject.id}&path=${encodeURIComponent(path)}`, {
        credentials: 'same-origin'
    }).then(r => r.blob()).then(blob => {
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url; a.download = name; a.click();
        URL.revokeObjectURL(url);
    });
}

// Network
async function loadNetwork() {
    try {
        const response = await api('/api/network');
        const data = await response.json();
        // Local read of the published mode field for the invite-host hint only;
        // never dumped into a visible element (D-12/A5).
        const networkMode = data['mode'];

        const statusDot = document.getElementById('net-status-dot');
        const statusText = document.getElementById('net-status-text');
        if (statusDot) statusDot.className = 'net-status-row-indicator ok';
        if (statusText) statusText.textContent = 'Servidor activo';

        document.getElementById('net-lan-ip').textContent = data.lan_ip || '---';
        const urlEl = document.getElementById('net-external-url');
        if (data.external_url) {
            urlEl.innerHTML = `<a href="${data.external_url}" target="_blank" style="color:var(--accent)">${data.external_url}</a>`;
        } else {
            urlEl.textContent = '---';
        }

        // 0.10.3 — LAN invite host override (Tailscale): refresh the persisted
        // value, the effective host and a short hint on where it comes from.
        const inviteHostInput = document.getElementById('lan-invite-host');
        if (inviteHostInput) {
            const saved = data.lan_invite_host || '';
            if (inviteHostInput.value !== saved || document.activeElement !== inviteHostInput) {
                inviteHostInput.value = saved;
            }
            const hint = document.getElementById('invite-host-hint');
            const dot = document.getElementById('invite-host-dot');
            if (hint) {
                const eff = data.invite_host ? data.invite_host : '';
                if (networkMode === 'lan') {
                    hint.textContent = saved
                        ? `Puesto a mano: los colaboradores usan "${saved}".`
                        : `Automático: ahora mismo "${eff}". Si usas Tailscale y necesitas una URL fija, escribe aquí el hostname del tailnet (p.ej. maquina.tailnet.ts.net).`;
                } else {
                    hint.textContent = 'Solo aplica en modo LAN (sin túnel de internet activo).';
                }
                hint.style.color = 'var(--text-secondary)';
            }
            if (dot) dot.className = saved ? 'net-status-row-indicator ok' : 'net-status-row-indicator';
        }

        // 23.17.1 (A10): the tunnel-activity decider and its dependent raw-URL
        // branches were removed. The active route is published by the backend
        // as active_route.label and painted by status.js only.

        // 0.10.3 — embedded tailcat tunnel status (control-plane-free, embeds
        // a capability address for collaborators behind NAT).
        const tcStatus = document.getElementById('net-tailcat-status-text');
        const tcAddr = document.getElementById('net-tailcat-addr');
        const tcBtn = document.getElementById('btn-toggle-tailcat');
        const tcHint = document.getElementById('net-tailcat-hint');
        if (tcStatus) {
            const tcOn = !!data.tailcat_enabled;
            tcStatus.textContent = tcOn ? 'Activo' : (data.tailcat_addr ? 'Detenido (misma dirección)' : 'Inactivo');
            tcStatus.style.color = tcOn ? 'var(--accent)' : 'var(--text-secondary)';
        }
        if (tcAddr) tcAddr.value = data.tailcat_addr || '';
        if (tcBtn) {
            const tcOn = !!data.tailcat_enabled;
            tcBtn.textContent = tcOn ? 'Detener' : 'Iniciar';
            tcBtn.className = tcOn ? 'btn btn-sm btn-danger net-internet-btn' : 'btn btn-sm btn-primary net-internet-btn';
        }
        if (tcHint) {
            if (data.tailcat_error) {
                tcHint.textContent = 'Error: ' + data.tailcat_error;
                tcHint.style.color = 'var(--danger, #f44336)';
            } else if (data.tailcat_addr) {
                // 23.18-15 (INV-14): the route is automatic; no manual step to ask for.
                tcHint.textContent = 'Tailcat activo: la ruta se elige automáticamente desde la invitación firmada.';
                tcHint.style.color = 'var(--text-secondary)';
            } else {
                tcHint.textContent = 'Crea un túnel Tailcat embebido (sin cuenta, sin instalación) para permitir la colaboración desde Internet.';
                tcHint.style.color = 'var(--text-secondary)';
            }
        }

        const tlsDot = document.getElementById('tls-badge-dot');
        const tlsInline = document.getElementById('tls-badge-inline');
        if (data.tls) {
            if (tlsDot) tlsDot.className = 'net-status-row-indicator ok';
            if (tlsInline) { tlsInline.textContent = 'Activo'; tlsInline.style.color = 'var(--accent)'; }
        } else {
            if (tlsDot) tlsDot.className = 'net-status-row-indicator';
            if (tlsInline) { tlsInline.textContent = 'Inactivo'; tlsInline.style.color = 'var(--text-secondary)'; }
        }


        // 23.17.1 (A2/A10): the raw tunnel-status dump, the FRP/Pangolin
        // branches and the LAN-only notice/assistant gate are gone. Route truth
        // comes from active_route; no transport is derived from a URL here.

        renderRelay(data.relay);

        paintSecurityWarnings(data);


    } catch (e) { console.error('Network error:', e); }
    loadTLSStatus();
    loadFirewallDiagnostics();
    loadReadiness();
    
    // 27c-gap: load unified network status for topbar indicator
    loadUnifiedStatus();


    // 22.5-A1: load contacts in the Conexiones tab
    loadContacts();

    // D-17: the role sync runs once at boot after the views are mounted, never
    // here. Re-running it from loadNetwork() repainted owner columns mid-flight.
}

// 22.8-02 R4: umbral con nombre para considerar a alguien "activo ahora".
// El dato de cada proyecto sale de Project.LastPingAt; el del contacto, de
// last_seen. Un solo umbral para los dos, para que "activo" signifique lo mismo
// en la tarjeta y dentro del desplegable.
const CONTACT_ACTIVE_THRESHOLD_MINUTES = 5;

function formatContactActivity(lastPingAt) {
    if (!lastPingAt) return { text: 'Sin datos', active: false };
    const diffMinutes = Math.floor((Date.now() - new Date(lastPingAt).getTime()) / 60000);
    if (diffMinutes < CONTACT_ACTIVE_THRESHOLD_MINUTES) return { text: 'activo ahora', active: true };
    if (diffMinutes < 60) return { text: `hace ${diffMinutes} min`, active: false };
    const diffHours = Math.floor(diffMinutes / 60);
    if (diffHours < 24) return { text: `hace ${diffHours} h`, active: false };
    return { text: `hace ${Math.floor(diffHours / 24)} d`, active: false };
}

// 22.10-03 (E2): short user-identity label — prefix plus head…tail.
function shortContactDID(did) {
    const d = did || '';
    if (d.length <= 28) return d;
    return d.slice(0, 20) + '…' + d.slice(-6);
}

// 22.12-3-13: short URL/address label — prefix plus head…tail for server_url/tailcat_addr.
function shortContactURL(url) {
    const u = url || '';
    if (u.length <= 28) return u;
    return u.slice(0, 20) + '…' + u.slice(-6);
}

// 22.8-02 R4: los dos lados de lo que compartís con un contacto.
function renderSharedProjects(data, contact) {
    const theirs = (data && data.their_projects_where_i_collaborate) || [];
    const mine = (data && data.my_projects_where_they_collaborate) || [];
    const isServer = !!(contact && (contact.kind === 'server'));

    // D-10: absence is stated explicitly instead of omitting the section.
    // One canonical label replaces the two former per-kind empty messages.
    if (theirs.length === 0 && mine.length === 0) {
        return '<div class="contact-shared-projects-empty"><em>Sin proyectos</em></div>';
    }

    const section = (title, items, role, actionFor) => `
        <div class="shared-projects-section">
            <div class="shared-projects-section-title">${title}</div>
            <ul class="shared-projects-list">
                ${items.length === 0
                    ? '<li class="shared-project-item"><span class="shared-project-name text-secondary">Ninguno</span></li>'
                    : items.map(p => {
                        const activity = formatContactActivity(p.last_ping_at);
                        const action = actionFor ? actionFor(p) : '';
                        return `
                            <li class="shared-project-item" data-project-id="${p.id}">
                                <span class="shared-project-name">${escapeHtml(p.name || ('Proyecto #' + p.id))}</span>
                                ${role ? `<span class="shared-project-role">${escapeHtml(role)}</span>` : ''}
                                <span class="shared-project-status${activity.active ? ' active' : ''}">${escapeHtml(activity.text)}</span>
                                ${action}
                            </li>`;
                    }).join('')}
            </ul>
        </div>`;

    // 22.10-03 (F-11, D-13): Desvincularse lives only on the contact-as-owner
    // side. Mine-side rows keep no button (that's Revocar's surface, F-17).
    // data-project-name is attribute-escaped at write and decoded back to raw
    // on read; every consumer re-escapes for its own sink.
    const leaveAction = (p) => `<button class="btn btn-secondary btn-sm" data-action="leave-shared-project" data-project-id="${p.id}" data-project-name="${escapeHtml(p.name || '')}" title="Desvincularse de este proyecto (el contacto se conserva)">Desvincularse</button>`;

    if (isServer) {
        // 23.19-10 (Task 2): el servidor distingue entre proyectos que aloja
        // (el contacto es propietario) y proyectos a los que damos acceso.
        const revokeHostedAction = (p) => `<button class="btn btn-danger btn-sm" data-action="revoke-hosted-project" data-project-id="${p.id}" data-project-name="${escapeHtml(p.name || '')}" title="Quitar este proyecto del servidor">Quitar del servidor</button>`;
        return `<div class="contact-shared-projects">
            ${section('Proyectos de los que es propietario', theirs, 'propietario', revokeHostedAction)}
            ${section('Proyectos a los que tiene acceso', mine, 'colaborador')}
        </div>`;
    }

    // 23.19-10 (Task 2): nombres de sección explícitos — pertenencia y propiedad
    // se dicen, no se infieren del orden de las listas.
    return `<div class="contact-shared-projects">
        ${section('Propietario de (colaboro en ellos)', theirs, 'propietario', leaveAction)}
        ${section('Colaborador en (sus proyectos)', mine, 'colaborador')}
    </div>`;
}

// 22.11-05 (D-15 render, D-16): Mis conexiones inside the contact
// card/dropdown — no separate section. Dropdown content: the connection hub
// (shared projects via renderSharedProjects, pending Aceptar/Rechazar rows
// matched to this contact, connection origins/invite targets when the
// connections endpoint knows them) plus the info block (DID, tunnel
// server_url/tailcat, presence/last-seen, status with sin verificar until
// verified_at is set). Renders for every contact, including for a
// collaborator without own projects — bound to their contacts, never gated
// on ownership. Backend-carried fields only, escapeHtml on every string,
// full values in titles (T-22.11-11).
// 22.12-02 (D-05): the single hub paints the union Identidad/Servidor/
// Tailcat/Estado + proyectos on both sides. `shared` is the
// GET /api/contacts/:id/shared-projects payload (or null when the caller
// has none yet); the owner field set prevails with the Tailcat row always
// present when a tailcat address exists.
function renderContactHub(contact, shared) {
    if (!contact) return '';
    const verifyBadge = contact.did
        ? (contact.verified_at
            ? ' <span class="badge-verified">verificado</span>'
            : ' <span class="badge-pending">sin verificar</span>')
        : '';
    const didRow = contact.did
        ? `<div class="contact-hub-row"><span class="label">Identidad:</span> <code title="${escapeHtml(contact.did)}">${escapeHtml(shortContactDID(contact.did))}</code>${verifyBadge}</div>`
        : '';
    const serverRow = contact.server_url
        ? `<div class="contact-hub-row"><span class="label">Servidor:</span> <code title="${escapeHtml(contact.server_url)}">${escapeHtml(shortContactURL(contact.server_url))}</code></div>`
        : '';
    const tailcatRow = contact.tailcat_addr
        ? `<div class="contact-hub-row"><span class="label">Tailcat:</span> <code title="${escapeHtml(contact.tailcat_addr)}">${escapeHtml(shortContactURL(contact.tailcat_addr))}</code></div>`
        : '';
    // presence is rendered inline in the card title row (compact single-line base)
    // Connections endpoint match is by real user id. Negative placeholder
    // remote_user_id rows (DID-pasted contacts) never match a local user —
    // their DID reconciliation is the LAN peer auto-cross, not this lookup.
    const conn = (contact.remote_user_id > 0) ? lastConnectionsCache.get(contact.remote_user_id) : undefined;
    let connRows = '';
    if (conn) {
        const origins = (conn.origin_projects || []).map(p => escapeHtml(p.name));
        const targets = (conn.targets || []).map(p => escapeHtml(p.name));
        if (origins.length) connRows += `<div class="contact-hub-row"><span class="label">Colabora en:</span> ${origins.join(', ')}</div>`;
        if (targets.length) connRows += `<div class="contact-hub-row"><span class="label">Invitable a:</span> ${targets.join(', ')}</div>`;
        if (conn.last_activity) connRows += `<div class="contact-hub-row"><span class="label">Última actividad:</span> ${escapeHtml(formatLastChecked(conn.last_activity))}</div>`;
    }
    // 22.12-02 (D-05): the projects section is part of the hub union, not a
    // second render. Absent payload (caller has none yet) renders no section.
    const isServerContact = !!(contact && (contact.kind === 'server'));
    let projectsHtml = '';
    if (shared && typeof shared === 'object') {
        projectsHtml = renderSharedProjects(shared, contact);
    }
    // "Doble desplegador": proyectos en común/alojados y red/dirección son dos
    // secciones colapsables independientes, cada una con su título.
    const proyectosContent = [connRows, projectsHtml].filter(Boolean).join('');
    const redContent = [didRow, serverRow, tailcatRow].filter(Boolean).join('');
    const projectsTitle = isServerContact ? 'Proyectos alojados' : 'Proyectos en común';
    let out = '';
    if (proyectosContent) {
        out += `<details style="margin-top:4px;"><summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">${projectsTitle}</summary><div style="margin-top:2px;">${proyectosContent}</div></details>`;
    }
    if (redContent) {
        out += `<details style="margin-top:4px;"><summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Red y dirección</summary><div style="margin-top:2px;">${redContent}</div></details>`;
    }
    return out;
}

// 22.12-02 (D-18): the config-card dropdown (toggleContactSharedProjects /
// refreshContactSharedProjects / renderContactPendingRows) is retired with
// the trim — Configuración>Contactos is list + delete, and the Conexiones
// column cards render hub + projects inline (no expandable dropdown).

// 22.8-02 R4: Contacts management

function bindLeaveSharedProjectButtons(root, contactId) {
    root.querySelectorAll('[data-action="leave-shared-project"]').forEach(btn => {
        btn.addEventListener('click', (e) => {
            leaveSharedProject(contactId, e.currentTarget);
        });
    });
    root.querySelectorAll('[data-action="revoke-hosted-project"]').forEach(btn => {
        btn.addEventListener('click', async (e) => {
            e.stopPropagation();
            const projectId = parseInt(e.currentTarget.dataset.projectId, 10);
            const projectName = e.currentTarget.dataset.projectName || 'este proyecto';
            if (isNaN(projectId)) return;
            if (!await ConfirmationModal.show(
                `Quitar «${projectName}» del servidor?`,
                { title: 'Quitar del servidor', confirmText: 'Quitar', variant: 'danger' }
            )) return;
            await revokeFromServer(projectId);
            try { await loadDashboard(); } catch (_) { /* best effort */ }
        });
    });
}

// 22.10-03 (F-11, D-13/D-14): collaborator leave from the contact card.
// F-28 guard: theirs p.id is the OWNER's project id — it must NEVER travel
// as project_id to /api/projects/members (local table). The local handle is
// the hosted row, resolved with the backend's own match rule
// (project_id + tailcat_addr). Membership rows are untouched and the contact
// row is never deleted (two-level rule); the unlink reuses the existing
// removeRemoteProject flow (preview + purge modal + DELETE), no new endpoint.
async function leaveSharedProject(contactId, btn) {
    const ownerProjectId = parseInt(btn.dataset.projectId, 10);
    const projectName = btn.dataset.projectName || 'este proyecto';
    if (isNaN(ownerProjectId)) return;
    if (!await ConfirmationModal.show(
        `Desvincularse de «${projectName}»? Dejarás de colaborar en este proyecto. El contacto se conserva.`,
        { title: 'Desvincularse', confirmText: 'Desvincularse', variant: 'primary' }
    )) return;
    const contact = (lastContactsCache || []).find(c => c.id === contactId);
    const contactTailcat = contact ? (contact.tailcat_addr || '') : '';
    if (!contactTailcat) {
        showToast('Sin dirección de contacto: nada se ha tocado', 'warning');
        return;
    }
    let rows = [];
    try {
        const resp = await api('/api/remote-projects');
        if (resp.ok) rows = await resp.json().catch(() => []);
    } catch (e) { /* fall through to the no-match toast */ }
    const matches = (rows || []).filter(rp => !rp.revoked_at && rp.project_id === ownerProjectId && rp.tailcat_addr === contactTailcat);
    if (matches.length === 0) {
        showToast('No se encontró el proyecto remoto en esta instancia; nada se ha tocado', 'warning');
        return;
    }
    if (matches.length > 1) {
        showToast('Varios proyectos coinciden; por seguridad, quítalo desde Proyectos remotos', 'warning');
        return;
    }
    await removeRemoteProject(matches[0].id);
    // Repaint the column: the row is gone (or the user cancelled, in
    // which case the repaint is a harmless no-op). The contact row stays —
    // deletion is a separate explicit action (two-level rule, D-14).
    try {
        await loadDashboard();
    } catch (e) { /* column refresh is best-effort */ }
}

// 22.8-02 R4: Contacts management
async function loadContacts() {
    const listEl = document.getElementById('contacts-list');
    const countEl = document.getElementById('contacts-count');
    if (!listEl) return;

    try {
        const response = await api('/api/contacts');
        if (!response.ok) throw new Error('Failed to load contacts');
        const contacts = await response.json();
        // 22.10-03: share→contact matching renders from this payload.
        lastContactsCache = contacts || [];
        try { refreshOpenProjectServerToggles(); } catch (e) { /* best effort */ }

        if (countEl) countEl.textContent = contacts.length + ' contacto' + (contacts.length !== 1 ? 's' : '');

        if (!contacts || contacts.length === 0) {
            listEl.innerHTML = renderEmptyState({ message: 'No hay contactos todavía', hint: 'Se crean automáticamente al aceptar invitaciones o unirse a proyectos.' });
            return;
        }

        // 22.12-02 (D-18): Configuración>Contactos is list + delete ONLY.
        // Every operational action (hub, invite, accept/reject, rename,
        // alerts) lives in the Conexiones column. The connections fetch
        // below only keeps the shared hub cache warm for that column.
        let connByUser = new Map();
        try {
            const connResp = await api('/api/projects/connections');
            if (connResp.ok) {
                const conns = await connResp.json().catch(() => []);
                (conns || []).forEach(cn => {
                    connByUser.set(cn.user_id, cn);
                });
            }
        } catch (e) { /* cache stays as-is; the column refetches anyway */ }
        lastConnectionsCache = connByUser;

        listEl.innerHTML = contacts.map(c => {
            // 22.12-02 (D-06): one clean user-identity name — a set human
            // name wins, a username-shaped or empty one falls back to the
            // short DID, never to a bare operator/collab id.
            const displayName = displayContactName(c);
            // 23.4-04 (D-6.1): use mutual delete with ConfirmationModal requiring typed input
            return `
                <div class="contact-card" data-contact-id="${c.id}">
                    <div class="contact-header">
                        <input type="text" class="contact-name-input" value="${escapeHtml(displayName)}" readonly data-original="${escapeHtml(displayName)}" />
                        <button class="btn btn-danger btn-sm contact-delete-btn" onclick="deleteContactMutual(${c.id})" title="Eliminar contacto mutuo">🗑</button>
                    </div>
                </div>
            `;
        }).join('');

        // 22.10-03: paint pending shares from the store after the cards
        // exist (the card paint above wipes previously injected nodes).
        renderPendingSharesInConexiones(pendingSharesStore.state);
        renderPendingProjectShares(pendingSharesStore.state);
    } catch (e) {
        console.error('Load contacts error:', e);
        listEl.innerHTML = renderEmptyState({ message: 'Error al cargar contactos', hint: 'Puede ser un problema temporal de conexión.', action: { variant: 'outline', onclick: 'loadContacts()', text: 'Reintentar' } });
    }
}

// 22.12-02 (D-18): rename lives on the Conexiones card now — the helpers
// below work on both card kinds (config list keeps no edit button, but the
// functions stay shared). Every optional button is null-guarded: the
// dashboard card has no delete button and the config list has no edit one.
function contactCardOf(btn) {
    return btn ? btn.closest('.contact-card, .connection-card') : null;
}

function setCardBtnHidden(card, sel, hidden) {
    if (!card) return;
    const el = card.querySelector(sel);
    if (el) el.classList.toggle('hidden', hidden);
}

function editContactName(contactId, btn) {
    const card = contactCardOf(btn);
    if (!card) return;
    const input = card.querySelector('.contact-name-input');
    const saveBtns = card.querySelector('.contact-save-btns');
    if (!input || !saveBtns) return;
    input.readOnly = false;
    input.focus();
    btn.classList.add('hidden');
    setCardBtnHidden(card, '.contact-alerts-btn', true);
    setCardBtnHidden(card, '.contact-delete-btn', true);
    saveBtns.classList.remove('hidden');
}

function cancelContactEdit(contactId, btn) {
    const card = contactCardOf(btn);
    if (!card) return;
    const input = card.querySelector('.contact-name-input');
    const saveBtns = card.querySelector('.contact-save-btns');
    const editBtn = card.querySelector('.contact-edit-btn');
    if (!input || !saveBtns || !editBtn) return;
    input.value = input.dataset.original;
    input.readOnly = true;
    saveBtns.classList.add('hidden');
    editBtn.classList.remove('hidden');
    setCardBtnHidden(card, '.contact-alerts-btn', false);
    setCardBtnHidden(card, '.contact-delete-btn', false);
}

async function saveContactName(contactId, btn) {
    const card = contactCardOf(btn);
    if (!card) return;
    const input = card.querySelector('.contact-name-input');
    if (!input) return;
    const newName = input.value.trim();
    if (!newName) {
        showToast('El nombre no puede estar vacío', 'warning');
        return;
    }
    try {
        const response = await api(`/api/contacts/${contactId}/name`, {
            method: 'PUT',
            body: JSON.stringify({ display_name: newName }),
        });
        if (response.ok) {
            input.dataset.original = newName;
            input.readOnly = true;
            card.querySelector('.contact-save-btns').classList.add('hidden');
            // HIGH-02 (code review): al guardar el nombre, editContactName()
            // habia ocultado el boton de alertas y solo cancelContactEdit() lo
            // restauraba. El flujo feliz del guardado dejaba el 🔔 invisible
            // hasta recargar. Mismo patron que cancelContactEdit: restaurarlo.
            setCardBtnHidden(card, '.contact-edit-btn', false);
            setCardBtnHidden(card, '.contact-alerts-btn', false);
            setCardBtnHidden(card, '.contact-delete-btn', false);
            showToast('Nombre actualizado', 'success');
        } else {
            const err = await response.json();
            showToast(err.error || 'Error al guardar', 'error');
        }
    } catch (e) {
        showToast('Error de conexión', 'error');
    }
}

// 22.10-04 (F-20, D-04/D-25): +Nuevo Contacto DID paste dialog.
// 22.12-14 (G-22.12-2-2): the dialog is now DID-only — the name field was
// removed (rename stays on the contact itself via the existing PUT path), so
// the create payload carries no name key and the server derives the stored
// name itself (D-06 guard / DID-suffix default). Offline verifyUserId gate
// first — zero network calls before local validation. Creation goes through
// contactsApi (never raw api) on the Conexiones surface.
function showAddContactDidModal() {
    const modal = document.getElementById('add-contact-did-modal');
    if (!modal) return;
    const didEl = document.getElementById('add-contact-did');
    const errEl = document.getElementById('add-contact-did-error');
    if (didEl) didEl.value = '';
    if (errEl) { errEl.textContent = ''; errEl.classList.add('hidden'); }
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    if (didEl) didEl.focus();
}

async function submitAddContactDid() {
    const didEl = document.getElementById('add-contact-did');
    const errEl = document.getElementById('add-contact-did-error');
    const fail = (msg) => {
        if (errEl) { errEl.textContent = msg; errEl.classList.remove('hidden'); }
        showToast(msg, 'error');
    };
    // 22.12-14: refresh the pre-check cache before merging — a stale list used
    // to pre-warn (or worse, miss) a duplicate the server had already merged.
    let contacts = (typeof lastContactsCache !== 'undefined' && lastContactsCache) || [];
    try {
        const fresh = await contactsApi.list();
        if (Array.isArray(fresh)) {
            lastContactsCache = fresh;
            contacts = fresh;
        }
    } catch (e) { /* refresh is best-effort; fall back to the cache */ }
    let result;
    try {
        const rawDid = didEl ? didEl.value : '';
        // 23.10-02 T2: un enlace de contacto (espejosync://contacto/...) lleva
        // DID + nombre + server_url + tailcat_addr + tailcat_port; un DID suelto
        // sigue yendo por el camino de Capa 1 sin cambios.
        const linkData = parseContactLink(rawDid);
        const did = linkData ? linkData.did : rawDid;
        const displayName = linkData ? (linkData.name || '') : '';
        result = await submitDidContact({
            did,
            displayName,
            existingContacts: contacts,
            createContact: (payload) => contactsApi.create(
                payload.remote_user_id,
                payload.display_name,
                linkData ? linkData.tailcat_addr : payload.tailcat_addr,
                payload.did,
                linkData ? linkData.server_url : '',
                linkData && linkData.tailcat_port ? parseInt(linkData.tailcat_port, 10) : 0
            ),
            inviteContact: async (created) => {
                if (created && created.id) {
                    try { await loadContacts(); } catch (e) { /* best effort */ }
                }
                // R3 (D-23.5-08): the backend delivers the contact request
                // (best-effort, async) — never call the project-invite
                // inviteContact() here: it requires an open project, so for
                // DID-only adds it was a silent no-op whose swallowed error
                // also defeated the dialog's honest-warning branch. Surface
                // the backend's own verdict instead: 'deferred' means no
                // reachable address is known yet.
                if (created && created.delivery === 'deferred') {
                    return {
                        ok: false,
                        delivered: false,
                        message: 'Contacto guardado. Aún no hay una dirección alcanzable: la solicitud se enviará cuando el contacto aparezca en tu red; para otra red, añádelo con su enlace de servidor (incluye URL y túnel).',
                    };
                }
                return { ok: true, delivered: true };
            },
        });
    } catch (e) {
        const msg = (e && e.data && e.data.error) || 'Error de conexión';
        fail(msg);
        return;
    }
    if (result.outcome === 'invalid') {
        // D-24: rejected with message plus example, nothing stored.
        fail(result.message);
        return;
    }
    closeModal('add-contact-did-modal');
    // 22.12-14: tone comes from the pure core (duplicate-merged is a notice,
    // never an error) so the copy and its styling cannot drift apart.
    showToast(result.message, result.tone || 'info');
    try {
        await loadContacts();
    } catch (e) { /* repaint is best-effort */ }
    // In server mode the dashboard owns the contact column; repaint it so a
    // DID added from the +Nuevo menu is visible and can be invited.
    if (serverMode) {
        try { await loadServerDashboard(); } catch (e) { /* best-effort */ }
    }
}

async function deleteContact(contactId) {
    // La advertencia tiene que nombrar lo que se rompe de verdad, así que antes
    // de preguntar se le piden al backend los proyectos que comparten.
    let shared = null;
    try {
        const resp = await api('/api/contacts/' + contactId + '/shared-projects');
        if (resp.ok) shared = await resp.json();
    } catch (e) {
        // Sin el listado la advertencia sigue siendo explícita, solo menos concreta.
    }

    const names = shared
        ? [...(shared.my_projects_where_they_collaborate || []), ...(shared.their_projects_where_i_collaborate || [])].map(p => escapeHtml(p.name))
        : [];
    const affected = names.length ? ` Proyectos afectados: ${names.join(', ')}.` : '';

    const confirmed = await confirmDangerous({
        title: 'Eliminar contacto',
        message: '¿Quieres eliminar este contacto de tu lista?',
        step2Title: 'Confirmar eliminación',
        step2Message: `Eliminar este contacto cortará la conexión con TODOS los proyectos remotos compartidos con él.${affected}`,
        confirmLabel: 'Sí, eliminar',
        cancelLabel: 'Cancelar',
    });
    if (!confirmed) return;

    try {
        const response = await api(`/api/contacts?id=${contactId}`, { method: 'DELETE' });
        if (response.ok) {
            // 22.12-13 (G-22.12-2-5): el backend devuelve ahora la verdad por
            // superficie (proyectos remotos desvinculados, miembros revocados,
            // invitaciones canceladas); se muestra SU mensaje en lugar de un
            // texto de éxito fijo.
            let msg = 'Contacto eliminado';
            try {
                const body = await response.json();
                if (body && body.message) msg = body.message;
            } catch (e) { /* sin cuerpo JSON: texto por defecto */ }
            showToast(msg, 'success');
            await loadContacts();
        } else {
            showToast('Error al eliminar', 'error');
        }
    } catch (e) {
        showToast('Error de conexión', 'error');
    }
}

// 23.4-04 (D-6.1): Mutual contact deletion with confirmation modal requiring typed input.
async function deleteContactMutual(contactId) {
    // Fetch contact details for the confirmation message
    let contact = null;
    try {
        const contacts = (await api('/api/contacts/')).ok ? await (await api('/api/contacts/')).json() : [];
        contact = contacts.find(c => c.id === contactId);
    } catch (e) {
        // Continue without contact details
    }

    const serverName = contact ? escapeHtml(contact.display_name || 'este servidor') : 'este contacto';
    const hasServerUrl = contact && contact.server_url;

    const confirmed = await ConfirmationModal.show(
        `Eliminar contacto en AMBOS lados? Se borrarán los proyectos sincronizados.${hasServerUrl ? ' (Servidor: ' + serverName + ')' : ''}`,
        { title: 'Eliminar contacto mutuo', confirmText: 'Eliminar', requireInput: 'ELIMINAR' }
    );
    if (!confirmed) return;

    try {
        const response = await api('/api/contacts?id=' + contactId, { method: 'DELETE' });
        if (response.ok) {
            let msg = 'Contacto y proyectos sincronizados eliminados';
            try {
                const body = await response.json();
                if (body && body.message) msg = body.message;
            } catch (e) { /* sin cuerpo JSON: texto por defecto */ }
            showToast(msg, 'success');
            await loadContacts();
            await loadDashboard();
            if (typeof loadServerDashboard === 'function') await loadServerDashboard();
        } else {
            showToast('Error al eliminar', 'error');
        }
    } catch (e) {
        showToast('Error de conexión', 'error');
    }
}

// 27c-gap: Unified network status for topbar indicator and modal. The backend
// owns the route truth (active_route); pass the raw payload to the only renderer.
async function loadUnifiedStatus() {
    try {
        const response = await api('/api/network/status');
        const data = await response.json();
        updateNetworkStatusIndicator(data);
    } catch (e) {
        console.error('Unified status error:', e);
        // Show error state on indicator
        const indicator = document.getElementById('net-status-indicator');
        if (indicator) {
            indicator.className = 'net-status-indicator error';
            const dot = document.getElementById('topbar-net-status-dot');
            const text = document.getElementById('topbar-net-status-text');
            if (dot) dot.style.background = 'var(--error)';
            if (text) { text.textContent = 'Error de red'; text.style.color = 'var(--error)'; }
        }
    }
}

function showNetworkStatusModal() {
    const data = getLastUnifiedStatus();
    if (!data) return;
    
    const modal = document.getElementById('network-status-modal');
    if (!modal) return;
    
    // Update modal content from the same canonical route the topbar paints.
    // No raw mode/details dump: the backend owns the label and the reason (D-12/A5).
    const active_route = (data && data.active_route) ? data.active_route : {};
    const modeEl = document.getElementById('net-modal-mode');
    const healthyEl = document.getElementById('net-modal-healthy');
    const lastCheckEl = document.getElementById('net-modal-lastcheck');
    const fallbacksEl = document.getElementById('net-modal-fallbacks');
    const detailsEl = document.getElementById('net-modal-details');

    if (modeEl) {
        modeEl.textContent = escapeHtml(active_route.label || 'Desconocido');
        if (active_route.reason) modeEl.title = escapeHtml(active_route.reason);
    }
    if (healthyEl) {
        healthyEl.textContent = data.healthy ? 'Saludable' : 'Con problemas';
        healthyEl.style.color = data.healthy ? 'var(--success)' : 'var(--error)';
    }
    if (lastCheckEl) {
        // Format RFC3339 to readable
        lastCheckEl.textContent = formatStatusLastCheck(data.last_check);
    }
    if (fallbacksEl) fallbacksEl.textContent = data.fallback_count ?? 0;
    
    // Short backend reason only — never build HTML from arbitrary detail keys.
    if (detailsEl) {
        const reason = active_route.reason || '';
        detailsEl.textContent = reason;
        detailsEl.style.display = reason ? 'block' : 'none';
    }

    modal.classList.add('active');
    trapFocus(modal);
}

async function refreshNetworkStatus() {
    await loadUnifiedStatus();
    showToast('Estado actualizado', 'info');
}

async function forceNetworkReconnect() {
    // Cut the tunnel; the single dialer falls back to the LAN route.
    try {
        await networkAction('stop');
        showToast('Túnel desconectado: ahora se usa la ruta LAN. Para volver a Internet, inicia el túnel desde Conexión.', 'info');
        await loadUnifiedStatus();
    } catch (e) {
        showToast('Error al desconectar el túnel', 'error');
    }
}





async function loadTLSStatus() {
    try {
        const resp = await api('/api/network/transport');
        if (!resp.ok) return;
        const data = await resp.json();
        const badge = document.getElementById('tls-badge');
        const badgeInline = document.getElementById('tls-badge-inline');
        const regenBtn = document.getElementById('btn-tls-regenerate');
        const dlBtn = document.getElementById('btn-tls-download-ca');
        const customDiv = document.getElementById('tls-custom-certs');
        
        function setTLS(ok) {
            if (badge) {
                badge.textContent = ok ? 'TLS: ✅' : 'TLS: ❌';
                badge.style.background = ok ? 'rgba(76,175,80,0.2)' : 'rgba(244,67,54,0.2)';
                badge.style.color = ok ? '#4caf50' : '#f44336';
                badge.style.border = ok ? '1px solid #4caf50' : '1px solid #f44336';
            }
            if (badgeInline) {
                badgeInline.textContent = ok ? 'Activo' : 'Inactivo';
                badgeInline.style.color = ok ? 'var(--success, #4caf50)' : 'var(--danger, #f44336)';
            }
            if (ok) {
                if (regenBtn) regenBtn.classList.remove('u-js-hidden'); regenBtn.style.display = '';
                if (dlBtn) dlBtn.classList.remove('u-js-hidden'); dlBtn.style.display = '';
                if (customDiv) customDiv.style.display = 'block';
            }
        }

        try {
            const caResp = await api('/api/cert/ca');
            if (caResp.status === 404) {
                setTLS(false);
            } else {
                setTLS(caResp.ok);
            }
        } catch (_) {
            setTLS(false);
        }
    } catch (_) { /* ignore */ }
}

async function regenerateTLSCert() {
    if (!await ConfirmationModal.show('¿Regenerar certificado TLS autofirmado? Esto invalidará el certificado actual.')) return;
    const btn = document.getElementById('btn-tls-regenerate');
    const orig = btn.textContent;
    btn.textContent = 'Regenerando...';
    btn.disabled = true;
    try {
        const resp = await api('/api/network/tls/regenerate', { method: 'POST' });
        if (resp.ok) {
            showToast('Certificado TLS regenerado', 'success');
            loadTLSStatus();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || 'desconocido'), 'error');
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
    } finally {
        btn.textContent = orig;
        btn.disabled = false;
    }
}

async function downloadCACert() {
    try {
        const resp = await api('/api/cert/ca');
        if (!resp.ok) {
            if (resp.status === 404) {
                showToast('CA no disponible (TLS deshabilitado)', 'info');
                return;
            }
            throw new Error('No se pudo descargar CA');
        }
        const blob = await resp.blob();
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = 'ca.pem';
        a.click();
        URL.revokeObjectURL(url);
        showToast('CA descargado como ca.pem', 'success');
    } catch (e) {
        showToast('Error descargando CA: ' + e.message, 'error');
    }
}

async function saveCustomTLSCerts() {
    const cert = document.getElementById('tls-cert-input').value.trim();
    const key = document.getElementById('tls-key-input').value.trim();
    if (!cert || !key) {
        showToast('Certificado y clave son requeridos', 'warning');
        return;
    }

    // Basic PEM format validation
    if (!cert.includes('-----BEGIN CERTIFICATE-----')) {
        showToast('El certificado debe comenzar con -----BEGIN CERTIFICATE-----', 'warning');
        return;
    }
    if (!key.includes('-----BEGIN PRIVATE KEY-----') && !key.includes('-----BEGIN RSA PRIVATE KEY-----')) {
        showToast('La clave privada debe comenzar con -----BEGIN PRIVATE KEY----- o -----BEGIN RSA PRIVATE KEY-----', 'warning');
        return;
    }

    const btn = event.target;
    const orig = btn.textContent;
    btn.textContent = 'Guardando...';
    btn.disabled = true;

    try {
        const resp = await api('/api/network/tls/custom', {
            method: 'PUT',
            body: JSON.stringify({ cert_pem: cert, key_pem: key })
        });
        if (resp.ok) {
            showToast('Certificados personalizados guardados. Reinicia el servidor para aplicar.', 'success');
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || 'No se pudo guardar'), 'error');
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
    } finally {
        btn.textContent = orig;
        btn.disabled = false;
    }
}

async function loadFirewallDiagnostics() {
    try {
        const resp = await api('/api/network/firewall-status');
        if (!resp.ok) return;
        const d = await resp.json();

        const rulesEl = document.getElementById('diag-firewall-rules');
        const profileEl = document.getElementById('diag-network-profile');
        const elevEl = document.getElementById('diag-elevated');
        const discEl = document.getElementById('diag-discovery');
        const hintEl = document.getElementById('firewall-hint');

        if (rulesEl) rulesEl.textContent = d.rules_exist ? 'Reglas OK' : 'Sin reglas';
        if (profileEl) {
            if (d.network_profile === 'private') profileEl.textContent = 'Privada (OK)';
            else if (d.network_profile === 'public') profileEl.textContent = 'Pública (puede bloquear)';
            else if (d.network_profile === 'domain') profileEl.textContent = 'Dominio';
            else profileEl.textContent = d.network_profile || 'Desconocido';
            profileEl.style.color = d.network_profile === 'private' ? 'var(--success, #4caf50)' : 'var(--warning, #ff9800)';
        }
        if (elevEl) {
            elevEl.textContent = d.is_elevated ? 'Admin (OK)' : 'No admin';
            elevEl.style.color = d.is_elevated ? 'var(--success, #4caf50)' : 'var(--danger, #ef5350)';
        }
        if (discEl) discEl.textContent = 'Activo (multi cast + broadcast + HTTP)';

        // Hint contextual
        if (hintEl) {
            if (!d.rules_exist && d.is_elevated) {
                hintEl.innerHTML = 'Pulsa "Agregar Regla Firewall" para permitir conexiones entrantes.';
            } else if (!d.rules_exist && !d.is_elevated) {
                hintEl.innerHTML = 'No tienes permisos de admin. Opciones:<br>' +
                    '1. Cierra el programa, haz clic derecho &gt; "Ejecutar como administrador" y pulsa el botón.<br>' +
                    '2. O manualmente en cmd como admin: <code>netsh advfirewall firewall add rule name=EspejoSync dir=in action=allow protocol=tcp localport=' + d.port + ' program="' + (d.exe_path || 'C:\\ruta\\espejosync.exe') + '"</code>';
            } else if (d.rules_exist) {
                hintEl.innerHTML = 'Firewall configurado correctamente. Si el colaborador no conecta, revisa que ambos estén en la misma red y que la red sea "Privada".';
            }
        }
    } catch (e) { console.error('Firewall diag error:', e); }
}

const READINESS_CHECK_LABELS = {
    tls_active: 'TLS activo',
    ca_installed: 'Certificado CA instalado',
    firewall_rules_exist: 'Reglas de firewall',
    invite_url_ok: 'Enlace de invitación',
    lan_ip: 'IP local visible',
    domain_configured: 'Dominio propio configurado',
    domain_expiring: 'Dominio por renovar (< 120 días)',
    domain_expired: 'Dominio expirado',
    frp_port_ok: 'Puerto 7000 accesible',
    frp_port_fail: 'Puerto 7000 no accesible',
    // 18-03 (D-18-11): Cloudflare credential chip labels — fed by the
    // cf_credentials_valid payload built in 18-02 (validateCredentialsJSON).
    cf_credentials_ok: 'Credenciales válidas',
    cf_credentials_missing: 'Falta credentials.json',
};

// Single source of truth for the readiness summary (D-06/D-07/D-16-10): the SAME derivation
// and label list feeds the Conexión panel "Falta:" line and the dashboard banner chips.
// checks are the raw per-row diagnostics; blocked/missing derive from the 4 blocking
// clauses of the frozen ready formula (network.go:1685-1687: (!tlsActive || caInstalled ||
// caStatus == "skipped") && (fwExist || !elev) && inviteOK && lanIP != "") so a healthy LAN
// install (TLS off, process non-elevated) never reports false pending steps. d.ready is ALWAYS
// backend truth (T-14-19) — this helper never recomputes ready.
// domain_configured is an informational check (D-16-10): true if tunnel_hostname is set
// OR tunnel is active with a tunnel_url that includes the tunnel_hostname. It does NOT
// block ready but appears as a chip in the amber banner when false.
// 16-05 (OQ-13): domain_expiring/domain_expired are informational checks derived from
// server-computed tunnel_hostname_expiring/tunnel_hostname_expired. When expired,
// domain_configured is overridden to false (the hostname no longer counts as configured).
function computeReadinessSummary(d) {
    const checks = {
        tls_active: !!d.tls_active,
        ca_installed: !!(d.ca_installed || d.ca_status === 'skipped'),
        firewall_rules_exist: !!(d.firewall_rules_exist || !d.is_elevated),
        invite_url_ok: !!d.invite_url_ok,
        lan_ip: !!d.lan_ip,
        // 16-05 (OQ-13): informational expiry checks (never block ready)
        domain_expiring: !!d.tunnel_hostname_expiring,
        domain_expired: !!d.tunnel_hostname_expired,
    };

    // D-16-10: domain_configured = tunnel_hostname set OR (tunnel_active AND tunnel_url includes tunnel_hostname)
    // 16-05: overridden to false when expired (expired hostname doesn't count as configured)
    let domainConfigured = !d.tunnel_hostname_expired &&
                           (!!(d.tunnel_hostname && d.tunnel_hostname.length > 0) ||
                            !!(d.tunnel_active && d.tunnel_url && d.tunnel_hostname && d.tunnel_url.includes(d.tunnel_hostname)));
    // 18-01 (D-18-16): for provider=frp a failing (and required) port check
    // forces domain_configured false — the tunnel cannot serve without port
    // 7000 open regardless of the hostname record.
    if (d.tunnel_provider === 'frp' && d.require_frp_port_check && d.frp_port_accessible === false) {
        domainConfigured = false;
    }
    checks.domain_configured = domainConfigured;
    // 18-01 (D-18-16): informational FRP port check — true for non-FRP
    // providers or when the probe did not fail; NEVER pushed to blocked.
    checks.frp_port = (d.tunnel_provider !== 'frp' || d.frp_port_accessible !== false);
    // 18-03 (D-18-11): informational Cloudflare credential check — true for
    // non-cloudflared providers or when the saved credentials validated
    // (cf_credentials_valid from 18-02); NEVER pushed to blocked. It feeds the
    // #readiness-panel rows only (the banner chips are gone since 22.11-04).
    checks.cf_credentials = (d.tunnel_provider !== 'cloudflared' || d.cf_credentials_valid === true);

    const blocked = [];
    // Clause 1: (!tls_active || ca_installed || ca_status == 'skipped') — implies tls_active=true
    if (!(!d.tls_active || d.ca_installed || d.ca_status === 'skipped')) blocked.push('ca_installed');
    // Clause 2: (fwExist || !elev) — implies is_elevated=true
    if (!(d.firewall_rules_exist || !d.is_elevated)) blocked.push('firewall_rules_exist');
    // Clause 3: inviteOK
    if (!d.invite_url_ok) blocked.push('invite_url_ok');
    // Clause 4: lanIP != ""
    if (!d.lan_ip) blocked.push('lan_ip');
    // Note: domain_configured/domain_expiring/domain_expired are NOT added to blocked — informational only

    return {
        ready: !!d.ready,
        checks,
        blocked,
        missing: blocked.map(key => READINESS_CHECK_LABELS[key] || key),
    };
}

// 22.11-04 (D-03): renderReadinessBanner + chip Re-chequear/jump helpers deleted with the banner.


function readinessCaLabel(status) {
    switch (status) {
        case 'installed': return 'instalado';
        case 'skipped': return 'no aplica';
        case 'failed': return 'falló — reintentar';
        case 'installing': return 'instalando…';
        default: return '';
    }
}

// 18-03 (D-18-10): optional force flag — true issues readiness?force=true
// (18-01 backend contract, re-caches the probe result). This function is the
// SINGLE render path for the banner: the 5s poll and the chip Re-chequear
// buttons both funnel through it (one code path for both).
async function loadReadiness(force = false) {
    try {
        const url = force ? '/api/network/readiness?force=true' : '/api/network/readiness';
        const resp = await api(url);
        if (!resp.ok) {
            const summary = document.getElementById('readiness-summary');
            if (summary) summary.textContent = 'No se pudo comprobar el estado';
            return;
        }
        const d = await resp.json();

        const title = document.getElementById('readiness-title');
        const summary = document.getElementById('readiness-summary');
        if (title) {
            if (d.ready) {
                title.textContent = 'Listo para colaborar';
                title.style.color = 'var(--success, #4caf50)';
            } else {
                title.textContent = 'Faltan pasos';
                title.style.color = 'var(--error, #ef4444)';
            }
        }

        const { checks, missing } = computeReadinessSummary(d);

        document.querySelectorAll('#readiness-checks li[data-check]').forEach(li => {
            const key = li.dataset.check;
            const ok = checks[key] === true;
            li.classList.toggle('ok', ok);
            li.classList.toggle('missing', !ok);
        });

        const caDetail = document.getElementById('readiness-ca-detail');
        if (caDetail) caDetail.textContent = readinessCaLabel(d.ca_status);

        if (summary) {
            if (d.ready) {
                summary.textContent = 'El nodo puede recibir colaboraciones.';
            } else if (missing.length > 0) {
                summary.textContent = 'Falta: ' + missing.join(', ') + '.';
            } else {
                summary.textContent = 'Reinicia EspejoSync para aplicar el cambio de HTTPS.';
            }
        }

        // TLS toggle row: enable/disable HTTPS with restart_required contract
        const toggleRow = document.getElementById('tls-toggle-row');
        const enableBtn = document.getElementById('btn-tls-enable');
        const disableBtn = document.getElementById('btn-tls-disable');
        const restartBadge = document.getElementById('tls-restart-badge');
        if (toggleRow && enableBtn && disableBtn) {
            toggleRow.hidden = false;
            const pending = !!d.tls_pending_restart;
            if (restartBadge) restartBadge.hidden = !pending;
            enableBtn.style.display = (pending || d.tls_active) ? 'none' : '';
            disableBtn.style.display = (pending || !d.tls_active) ? 'none' : '';
        }

        // Admin hint: rules missing but process not elevated -> needs_admin (D-02)
        const adminHint = document.getElementById('readiness-admin-hint');
        if (adminHint) {
            const showHint = !d.firewall_rules_exist && !d.is_elevated;
            adminHint.hidden = !showHint;
            if (showHint) {
                adminHint.textContent = 'Las reglas de firewall no se aplicaron automáticamente: ejecuta la app como administrador o usa "Agregar Regla Firewall".';
            } else {
                adminHint.textContent = '';
            }
        }

        // Firewall auto-attempt diagnostic line (W3: nothing invisible)
        const fwAttempt = document.getElementById('readiness-fw-attempt');
        if (fwAttempt) {
            const fwText = {
                ok: 'Firewall configurado automáticamente.',
                needs_admin: 'El setup automático de firewall requiere permisos de administrador.',
                error: 'El intento automático de configurar el firewall falló. Agrega la regla manualmente.',
            }[d.firewall_setup_result];
            const showFw = d.firewall_setup_result === 'ok' || d.firewall_setup_result === 'needs_admin' || d.firewall_setup_result === 'error';
            fwAttempt.hidden = !showFw;
            fwAttempt.textContent = showFw ? fwText : '';
            if (showFw) {
                fwAttempt.style.color = d.firewall_setup_result === 'ok' ? 'var(--success, #4caf50)' : 'var(--warning, #fbbf24)';
            } else {
                fwAttempt.style.color = '';
            }
        }
        // 22.11-04 (D-03): banner gone — loadReadiness only paints the
        // Conexión tab panel (#readiness-panel) from this payload.
    } catch (e) { console.error('Readiness error:', e); }
}

// Share
// 22.11-05 (D-12 rollout): suggestions for the project-relative share
// folder come from the selected project's top level (dirs only). The server
// re-checks the shape fail-closed in handleShare — the field is never
// trusted.
async function refreshShareFolderSuggestions() {
    const select = document.getElementById('share-project');
    const list = document.getElementById('share-folder-list');
    if (!select || !list) return;
    const projectId = parseInt(select.value, 10);
    if (!projectId) { list.innerHTML = ''; return; }
    try {
        const resp = await api(`/api/files?action=list&project_id=${projectId}&path=${encodeURIComponent('/')}`);
        if (!resp.ok) return;
        const files = await resp.json().catch(() => []);
        list.innerHTML = '<option value="/">'
            + (files || []).filter(f => f && f.is_dir).map(d =>
                `<option value="${escapeHtml(d.path).replace(/"/g, '&quot;')}">`).join('');
    } catch (e) { /* suggestions are a nicety; the server check decides */ }
}

async function showShareModal(ip, port, hostname) {
    // Owned projects are fetched here — the global `projects` is only
    // populated from the Proyectos tab and would be empty on the dashboard.
    let owned;
    try {
        const resp = await api('/api/projects');
        owned = ((await resp.json()) || []).filter(p => isOwnedByMe(p));
    } catch (e) { owned = []; }
    if (owned.length === 0) {
        showToast('Primero crea un proyecto para poder compartirlo.', 'warning');
        return;
    }
    const select = document.getElementById('share-project');
    select.innerHTML = owned.map(p => `<option value="${p.id}">${escapeHtml(p.name)}</option>`).join('');
    select.onchange = refreshShareFolderSuggestions;
    document.getElementById('share-modal-title').textContent = 'Compartir proyecto';
    document.getElementById('share-modal-peer').textContent = `Enviar invitación a: ${hostname} (${ip}:${port})`;
    document.getElementById('share-folder').value = '/';
    // 22.11-05 (D-12 rollout): share-folder is project-relative (never a
    // server path), so its suggestions come from the project's own top
    // level — not from /api/browse. No Examinar button anymore.
    refreshShareFolderSuggestions();
    // 22.8-GAPS G7: sin selector de acceso; el envío usa 'rw' por defecto.
    // Store peer info for confirmShare
    const shareModal = document.getElementById('share-modal');
    const shareTrigger = document.activeElement;
    if (shareTrigger && shareTrigger.id && shareModal) {
        const sc = shareModal.querySelector('.modal-content');
        if (sc) sc.dataset.triggerId = shareTrigger.id;
    }
    shareModal.dataset.peerIp = ip;
    shareModal.dataset.peerPort = port;
    shareModal.classList.add('active');
    trapFocus(shareModal);
}

async function confirmShare() {    const modal = document.getElementById('share-modal');
    const ip = modal.dataset.peerIp;
    const port = parseInt(modal.dataset.peerPort);
    const projectId = parseInt(document.getElementById('share-project').value);
    const folder = document.getElementById('share-folder').value.trim() || '/';
    // 22.8-GAPS G7: la distinción de acceso desaparece de la UI; se envía
    // 'rw' por defecto (campo persistente bajo el capó, backend intacto).
    const access = 'rw';
    if (!ip || !port) { showToast('Error: datos del peer no disponibles', 'error'); return; }
    if (!projectId) { showToast('Selecciona un proyecto', 'warning'); return; }
    // 22.11-05 (D-12 rollout): project-relative shape pre-check (the server
    // re-checks fail-closed). Never send an escaping folder into a token.
    if (!folder.startsWith('/') || /(^|\/)\.\.(\/|$)/.test(folder)) {
        showToast('Carpeta inválida: usa una ruta dentro del proyecto como / o /footage', 'warning');
        return;
    }

    try {
        const response = await api('/api/network/share-request', {
            method: 'POST',
            body: JSON.stringify({ peer_ip: ip, peer_port: port, project_id: projectId, folder_path: folder, access }),
        });
        if (response.ok) {
            const data = await response.json();
            closeModal('share-modal');
            // La invitación es ÚNICA: si la API devolvió el enlace (el mismo
            // token firmado que recibió el peer), muéstralo igual que en
            // "Invitar Miembro". El push al peer fue solo la entrega directa.
            if (data && data.server_url && data.token) {
                renderInviteLinkModal(data);
            } else {
                showToast(data.message || 'Invitación enviada correctamente', 'success');
            }
            loadDashboard();
        } else {
            const err = await response.json().catch(() => ({}));
            showToast('Error al compartir: ' + (err.error || response.status) + (err.detail ? ' — ' + err.detail : ''), 'error');
            // El peer pudo estar apagado, pero el token firmado sigue siendo
            // válido: ofrecerlo como enlace manual es la recuperación que el
            // backend recomienda. Reutiliza el modal existente.
            if (err && err.server_url && err.token) renderInviteLinkModal(err);
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
    }
}

// 22.10-03 (F-13/F-14, D-09..D-12): pending-shares store — the single source
// of pending-invitation truth (singleton imported from
// features/sync/shares-store.js; 22.12-04 gates setShares on deep change so
// identical polls publish nothing and the Conexiones block never flickers).
// The old hash anti-flicker stays retired: no double source of pending truth.

// Last /api/contacts payload, for share→contact matching. Refreshed by
// loadContacts on every paint.
let lastContactsCache = [];

// Last /api/projects/connections rows by user_id, for the in-card hub.
// Refreshed by loadContacts on every paint (22.11-05 D-16).
let lastConnectionsCache = new Map();

// 22.10-03 (F-14, ASSUMPTION-P03-F14): share→contact correlation is
// (from_name, project_name) only. from_url is transport-fragile and must
// NEVER be a match key. Contacts carry the sender's display name because
// both accept paths store the share from_name as the contact display_name.
function matchShareToContact(share, contacts) {
    const norm = v => (v || '').trim().toLowerCase();
    const sender = norm(share && share.from_name);
    if (!sender) return null;
    return (contacts || []).find(c => norm(c.display_name) === sender) || null;
}

// 22.10-03 (F-13, D-09/D-10): the pending-share card renderer is imported
// from ./features/network/share-card.js (BL-03: data attributes plus
// addEventListener — never inline onclick from untrusted invite names).

// 22.10-03 (F-13/F-14, D-09/D-10/D-12) + F-UAT-02 amendment (owner UAT
// 2026-10-13): reactive render-from-store into the Conexiones DASHBOARD
// column (dash-peers) — NOT contacts-list. The owner wants invitations in
// Conexiones; the Configuración>Contactos tab stays contacts-only
// (list + delete). Also supports server mode dashboard.
// Runs on every store publication AND after the column
// repaints (loadDashboard calls it after bindConnectionsCards, since
// painting cards wipes injected nodes). Previously injected nodes are
// removed first, so re-render is idempotent with no hash.
function renderPendingSharesInConexiones(pending) {
    // Conexiones hosts the contact handshake only (B2). Project admission is a
    // connection plus the authority's grant, never a second project invite.
    // Outgoing rows are this node's own waiting state and are not actionable.
    const pend = partitionPendingShares(pending).contactRequests;
    // Try normal dashboard column first
    const colEl = document.getElementById('dash-peers');
    if (colEl && !colEl.closest('#dashboard-server-mode')?.classList.contains('hidden') && serverMode) {
        // In server mode, normal columns might be hidden; also try server dashboard
    }
    
    // Remove from both possible locations
    document.querySelectorAll('.contact-pending-share, .conexiones-pending-entry').forEach(el => el.remove());
    
    if (pend.length === 0) return;
    
    // Try to insert into visible location
    if (serverMode) {
        // In server mode, insert into server dashboard connections column
        // D-04: mix as normal member-row entries, not as a titled block at top
        const srvContacts = document.getElementById('servidor-contacts');
        if (srvContacts) {
            pend.forEach(s => {
                const c = matchShareToContact(s, lastContactsCache);
                    const row = document.createElement('div');
                    row.className = 'dash-card connection-card contact-pending-share';
                    row.dataset.shareId = s.id || 0;
                    row.innerHTML = pendingShareCardHtml(s, !c);
                    srvContacts.appendChild(row);
            });
            // Bind actions after all rows are added
            bindShareCardActions(srvContacts,
                (id, projectName, fromName) => {
                    if (projectName === 'Contacto') {
                        acceptShareDirect(id, '');
                    } else {
                        showAcceptShareModal(id, projectName, fromName);
                    }
                },
                (id) => rejectShareDirect(id));
            return;
        }
        const srvDash = document.getElementById('dashboard-server-mode');
        if (srvDash && !srvDash.classList.contains('hidden')) {
            const srvContacts2 = document.getElementById('servidor-contacts');
            if (srvContacts2) {
                pend.forEach(s => {
                    const c = matchShareToContact(s, lastContactsCache);
                    const row = document.createElement('div');
                    row.className = 'dash-card connection-card contact-pending-share';
                    row.dataset.shareId = s.id || 0;
                    row.innerHTML = pendingShareCardHtml(s, !c);
                    srvContacts2.appendChild(row);
                });
                bindShareCardActions(srvContacts2,
                    (id, projectName, fromName) => {
                        if (projectName === 'Contacto') {
                            acceptShareDirect(id, '');
                        } else {
                            showAcceptShareModal(id, projectName, fromName);
                        }
                    },
                    (id) => rejectShareDirect(id));
                return;
            }
        }
    }
    
    if (colEl) {
        // Normal dashboard: mix as connection-card-shaped rows (D-04)
        pend.forEach(s => {
            const c = matchShareToContact(s, lastContactsCache);
            const card = document.createElement('div');
            card.className = 'dash-card connection-card contact-pending-share';
            card.dataset.shareId = s.id || 0;
            // pendingShareCardHtml already branches on contact requests
            // (project_id=0 / "Contacto") and omits the "Carpeta remota: /"
            // line, so every surface renders the same card contract.
            card.innerHTML = pendingShareCardHtml(s, !c);
            colEl.appendChild(card);
        });
        bindShareCardActions(colEl,
            (id, projectName, fromName) => {
                if (projectName === 'Contacto') {
                    acceptShareDirect(id, '');
                } else {
                    showAcceptShareModal(id, projectName, fromName);
                }
            },
            (id) => rejectShare(id));
        return;
    }
    
    // Fallback: try server contacts area
    const srvContacts3 = document.getElementById('servidor-contacts');
    if (srvContacts3) {
        pend.forEach(s => {
            const c = matchShareToContact(s, lastContactsCache);
                    const row = document.createElement('div');
                    row.className = 'dash-card connection-card contact-pending-share';
                    row.dataset.shareId = s.id || 0;
                    row.innerHTML = pendingShareCardHtml(s, !c);
                    srvContacts3.appendChild(row);
        });
        bindShareCardActions(srvContacts3,
            (id, projectName, fromName) => {
                if (projectName === 'Contacto') {
                    acceptShareDirect(id, '');
                } else {
                    showAcceptShareModal(id, projectName, fromName);
                }
            },
            (id) => rejectShareDirect(id));
    }
}

// La grant de proyecto de la autoridad (INV-10) LLEGA como incoming_shares
// con project_id>0. El commit 23.17.1-04 retiró por error este renderer junto
// con el panel legacy /api/invites/*: el share se almacenaba pero el
// colaborador no tenía ningún sitio donde verlo y aceptarlo. Se restaura SOLO
// este renderer (sin panel legacy, sin «Recibir proyecto por token»): usa el
// mismo store y los mismos handlers que ya existen.
function renderPendingProjectShares(pending) {
    document.querySelectorAll('.pending-project-share').forEach(el => el.remove());
    const incoming = partitionPendingShares(pending).incomingProjects;
    if (incoming.length === 0) return;

    const targetId = serverMode ? 'servidor-projects' : 'dash-projects';
    const colEl = document.getElementById(targetId) || document.getElementById(serverMode ? 'dash-projects' : 'servidor-projects');
    if (!colEl) return;

    const heading = document.createElement('div');
    heading.className = 'dash-column-group-title pending-project-share';
    heading.textContent = 'Invitaciones de proyecto';
    colEl.prepend(heading);

    let anchor = heading;
    incoming.forEach(s => {
        const card = document.createElement('div');
        card.className = 'dash-card connection-card pending-project-share';
        card.dataset.shareId = s.id || 0;
        card.innerHTML = pendingShareCardHtml(s, false);
        anchor.after(card);
        anchor = card;
    });

    bindShareCardActions(colEl,
        (id, projectName, fromName) => showAcceptShareModal(id, projectName, fromName),
        (id) => (serverMode ? rejectShareDirect(id) : rejectShare(id)));
}
window.renderPendingProjectShares = renderPendingProjectShares;

pendingSharesStore.subscribe(renderPendingSharesInConexiones);
pendingSharesStore.subscribe(renderPendingProjectShares);

// Incoming LAN shares (22.10-03: the poll is kept, the passive list retired)
// 23.9: the poll also carries this node's outgoing contact requests. When one
// stops being pending the peer answered, so the agenda and the dashboard are
// repainted here — the requester never needs an F5.
let lastIncomingSharesPayload = null;

async function loadIncomingShares() {
    try {
        const resp = await api('/api/network/shares');
        if (!resp.ok) return;
        const shares = await resp.json();
        const all = Array.isArray(shares) ? shares : [];
        const answered = outgoingStatusChanges(lastIncomingSharesPayload || [], all);
        lastIncomingSharesPayload = all;
        const pending = all.filter(s => (s.status || 'pending') === 'pending');
        if (!pendingSharesStore.primed) {
            // Baseline: mark seen silently — D-11 toasts only real arrivals.
            pending.forEach(s => pendingSharesStore.seenIds.add(s.id));
            pendingSharesStore.primed = true;
        } else {
            // D-11: badge increment plus toast on each new arrival. The badge
            // re-drive from the activity list (plan 05 single source) wins on
            // the next poll; this bump is the arrival signal only.
            const fresh = pending.filter(s => !pendingSharesStore.seenIds.has(s.id));
            fresh.forEach(s => {
                pendingSharesStore.seenIds.add(s.id);
                // showToast sinks raw into innerHTML: escape the names here.
                // 22.12-04 (tracer): arrival signal goes through window
                // explicitly — per-bundle bus copies must never be subscribed
                // across bundles (F-UAT-13), so the toast rides window.showToast
                // (same function object as the local showToast, locked by name).
                const label = s.direction === 'out' ? 'Solicitud enviada' : 'Nueva invitación';
                window.showToast(`${label}: ${s.project_name || 'Proyecto'} — ${s.from_name || 'sin nombre'}`, 'info');
            });
            if (fresh.length > 0) {
                const badge = document.getElementById('activity-badge');
                const cur = badge ? (parseInt(badge.textContent, 10) || 0) : 0;
                updateActivityBadge(cur + fresh.length);
            }
        }
        const published = pendingSharesStore.setShares(pending);

        if (answered.length > 0) {
            answered.forEach(a => {
                const accepted = a.status === 'accepted';
                showToast(
                    accepted ? 'Tu contacto aceptó la solicitud: ya está verificado' : 'Tu contacto rechazó la solicitud',
                    accepted ? 'success' : 'info',
                );
            });
            // Repaint the agenda without a full page reload.
            try { await loadContacts(); } catch (e) { /* repaint is best-effort */ }
        }
        // A published change that involves outgoing contact requests must also
        // repaint the contact cards (the "Solicitud enviada" line) and the
        // Proyectos column. The nested loadDashboard -> loadIncomingShares call
        // sees the payload already advanced above, so it publishes nothing and
        // cannot recurse.
        if (published && (answered.length > 0 || all.some(s => s.direction === 'out'))) {
            try { await loadDashboard(); } catch (e) { /* repaint is best-effort */ }
        }
    } catch (e) { /* the poll loop tolerates; the next tick retries */ }
}

// D-09: Accept queue for sequential processing of multiple pending invites
const acceptQueue = {
    queue: [],
    processing: false,
    
    enqueue(shareId, projectName) {
        return new Promise((resolve, reject) => {
            this.queue.push({ shareId, projectName, resolve, reject });
            this.process();
        });
    },
    
    async process() {
        if (this.processing || this.queue.length === 0) return;
        this.processing = true;
        
        while (this.queue.length > 0) {
            const { shareId, projectName, resolve, reject } = this.queue.shift();
            try {
                await acceptShareDirect(shareId, projectName);
                resolve();
            } catch (e) {
                reject(e);
            }
        }
        
        this.processing = false;
    }
};

function showAcceptShareModal(id, projectName, fromName) {
    // In server mode, accept directly using server data folder (via queue for D-09)
    if (typeof serverMode !== 'undefined' && serverMode) {
        acceptQueue.enqueue(id, projectName);
        return;
    }
    document.getElementById('accept-share-title').textContent = 'Aceptar proyecto compartido';
    document.getElementById('accept-share-msg').textContent = `${projectName || 'Proyecto'} — compartido por ${fromName || 'otra instancia'}. Indica la carpeta local donde guardar la copia.`;
    document.getElementById('accept-share-local').value = '';
    document.getElementById('accept-share-modal').dataset.shareId = id;
    // 22.11-05 (D-09/D-10/D-12 rollout): server-validated text+datalist
    // field (no Examinar button). The server rejects missing folders
    // fail-closed on accept.
    setupServerPathPicker('accept-share-local', 'accept-share-local-list', 'accept-share-local-mark');
    markBrowsePath('accept-share-local-mark', null, false);
    const acceptModal = document.getElementById('accept-share-modal');
    const acceptTrigger = document.activeElement;
    if (acceptTrigger && acceptTrigger.id && acceptModal) {
        const ac = acceptModal.querySelector('.modal-content');
        if (ac) ac.dataset.triggerId = acceptTrigger.id;
    }
    acceptModal.classList.add('active');
    trapFocus(acceptModal);
}

async function acceptShareDirect(shareId, projectName) {
    const isContactRequest = !projectName || projectName === 'Contacto';
    // A contact handshake is mode-independent: either side can accept it. A
    // project invitation in a client instance needs its folder chosen, so it
    // goes through the existing folder modal instead of the server data dir.
    if (!isContactRequest && !serverMode) {
        showAcceptShareModal(shareId, projectName, '');
        return;
    }

    try {
        // Get server data folder
        let dataFolder = '';
        try {
            const dfResp = await api('/api/server/data-folder');
            if (dfResp.ok) {
                const df = await dfResp.json();
                dataFolder = df.path || '';
            }
        } catch (e) {}

        let localPath = '';
        if (!isContactRequest) {
            const safeName = (projectName || 'Proyecto').replace(/[<>:"/\\|?*]/g, '_').trim() || 'Proyecto';
            localPath = dataFolder ? (dataFolder.replace(/[\/\\]+$/, '') + '/' + safeName) : safeName;
            localPath = localPath.replace(/\\/g, '/');
            showToast('Aceptando invitación en carpeta de datos del servidor...', 'info');
        } else {
            showToast('Aceptando solicitud de contacto...', 'info');
        }

        
        const resp = await api('/api/network/shares/accept', {
            method: 'POST',
            body: JSON.stringify({ share_id: shareId, local_path: localPath }),
        });
        if (resp.ok) {
            const data = await resp.json();
            // 22.10-01 tracer (D-06): one warning toast per warn-only entry
            for (const w of (data.warnings || [])) { showToast(w, 'warning'); }
            showToast(data.message || 'Proyecto añadido', 'success');
            await loadIncomingShares();  // D-07: remove accepted invite immediately
            await loadRemoteProjects();
            await loadContacts();
            try {
                if (typeof loadServerDashboard === 'function') {
                    await loadServerDashboard();
                }
            } catch (e) {}
            // Repaint the Proyectos column so the new card appears in place.
            try { await loadDashboard(); } catch (e) {}
            if (!isContactRequest) {
                try {
                    const remoteId = await resolveRemoteIdByProject(data.project_id, localPath);
                    pollAcceptPullProgress(remoteId, data.project_name); // D-05: transferStore pull pastilla
                } catch (e) {}
            } else {
                showToast('Solicitud aceptada', 'success');
                try { await loadContacts(); } catch (e) { /* best effort */ }
            }
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status) + (err.detail ? '\n' + err.detail : ''), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

async function rejectShareDirect(shareId) {
    // Direct reject for server mode contact requests — no modal, direct API call
    if (!serverMode) {
        showToast('Error: esta función solo está disponible en modo servidor', 'error');
        return;
    }

    try {
        const resp = await api('/api/network/shares/reject', {
            method: 'POST',
            body: JSON.stringify({ share_id: shareId }),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || 'Solicitud rechazada', 'success');
            await loadIncomingShares();
            try {
                if (typeof loadServerDashboard === 'function') {
                    await loadServerDashboard();
                }
            } catch (e) {}
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status) + (err.detail ? '\n' + err.detail : ''), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

async function acceptShare() {
    const modal = document.getElementById('accept-share-modal');
    const shareId = parseInt(modal.dataset.shareId);
    const localPath = document.getElementById('accept-share-local').value.trim();
    if (!localPath) { showToast('Debes indicar una carpeta local', 'warning'); return; }
    try {
        const resp = await api('/api/network/shares/accept', {
            method: 'POST',
            body: JSON.stringify({ share_id: shareId, local_path: localPath }),
        });
        if (resp.ok) {
            const data = await resp.json();
            closeModal('accept-share-modal');
            // 22.10-01 tracer (D-06): one warning toast per warn-only entry
            // carried through from the owner, before the success toast.
            for (const w of (data.warnings || [])) { showToast(w, 'warning'); }
            showToast(data.message || 'Proyecto añadido', 'success');
            await loadIncomingShares();
            await loadRemoteProjects();
            // 22.10-03 (E1): the new contact appears in Conexiones at once.
            await loadContacts();
            try {
                if (typeof loadServerDashboard === 'function') {
                    await loadServerDashboard();
                }
            } catch (e) {}
            // 23.9: the accepted invitation becomes a remote project card in
            // the Proyectos column, in place and without a reload.
            try { await loadDashboard(); } catch (e) {}
            // 22.12-02 (D-02/D-04): the pull continues in the background
            // (22.12-01) — its progress paints inline in the contact
            // pastilla, and completion toasts + repaints.
            try {
                const remoteId = await resolveRemoteIdByProject(data.project_id, localPath);
                pollAcceptPullProgress(remoteId, data.project_name);
            } catch (e) { /* progress paint is best-effort */ }
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status) + (err.detail ? '\n' + err.detail : ''), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// 22.12-02 (D-02): resolve the freshly accepted remote-project row id so the
// background-pull poller below can query its pull-status. The accept
// response carries the owner's project id, not the local remote row id.
async function resolveRemoteIdByProject(ownerProjectId, localPath) {
    if (!ownerProjectId) return null;
    const resp = await api('/api/remote-projects');
    if (!resp.ok) return null;
    const rows = await resp.json().catch(() => []);
    const matches = (rows || []).filter(rp => !rp.revoked_at && rp.project_id === ownerProjectId);
    if (matches.length === 0) return null;
    const exact = localPath ? matches.find(rp => rp.local_path === localPath) : null;
    return (exact || matches[0]).id;
}

// 24.5-01: background accept-pull registers with the shared transferStore.
// All progress display is rendered by renderTransferPanelState (one row per
// rpID); no second progress timer, no conn-* painting, no completion toast,
// no presentation here. Registration/start + cleanup stay; on completion a
// one-shot hook re-drives the existing reloads (activity badge + panels).
// `projectName` is kept for callers; the panel resolves `project_name`.
async function reloadAfterPollAccept() {
    try {
        const ar = await api('/api/activity?limit=20');
        if (ar.ok) {
            const data = await ar.json().catch(() => ({}));
            updateActivityBadge((data && data.unread) || 0);
        }
    } catch (e) { /* the badge re-drive wins on the next poll */ }
    try {
        await loadIncomingShares();
        await loadRemoteProjects();
        await loadContacts();
        if (typeof loadServerDashboard === 'function') {
            await loadServerDashboard();
        }
    } catch (e) { /* repaint is best-effort */ }
}

function pollAcceptPullProgress(remoteId, projectName) {
    if (!remoteId) return;
    void projectName;
    transferStore.startPolling(remoteId, 'pull');
    transferStore.onCompleteOnce(remoteId, reloadAfterPollAccept);
}

async function rejectShare(id) {
    if (!await ConfirmationModal.show('Rechazar esta invitación?')) return;
    try {
        await api('/api/network/shares/reject', {
            method: 'POST',
            body: JSON.stringify({ share_id: id }),
        });
        await loadIncomingShares();
    } catch (e) { showToast('Error de conexión', 'error'); }
}


async function networkAction(action, config = null) {
    try {
        const options = { method: 'POST' };
        if (config) {
            options.body = JSON.stringify(config);
        }
        const response = await api(`/api/network?action=${action}`, options);
        if (response.ok) {
            const data = await response.json().catch(() => ({}));
            await loadNetwork();
            // Friendly success alerts
            if (action === 'tls_enable' || action === 'tls_disable') {
                if (data.restart_required) {
                    showToast(data.message || (action === 'tls_enable' ? 'HTTPS se activará al reiniciar EspejoSync.' : 'HTTPS se desactivará al reiniciar EspejoSync.'), 'info');
                } else {
                    showToast(data.message || 'Configuración HTTPS actualizada.', 'success');
                }
                loadReadiness();
            } else if (action === 'lan') {
                // LAN is the default already; this endpoint just re-confirms the mode.
                if (data.external_url) {
                    showToast(`Modo LAN (por defecto). Tu URL para compartir:\n${data.external_url}`, 'info');
                }
            } else if (action === 'firewall') {
                if (data.needs_admin) {
                    const hint = data.hint || 'Ejecuta como administrador y vuelve a intentarlo.';
                    showToast('No se pudieron agregar las reglas de firewall:\n\n' + hint, 'warning');
                } else {
                    showToast(data.message || `Regla de firewall agregada en el puerto ${data.port}.\nEl colaborador ya debería poder conectarse.`, 'success');
                }
                loadFirewallDiagnostics();
            } else if (action === 'stop') {
                showToast('Tunnel detenido. Has vuelto a modo LAN.', 'info');
            } else if (action === 'internet' && data.tunnel_url === 'Waiting for tunnel URL...') {
                showToast('Tunnel iniciado. Esperando la URL (puede tardar unos segundos)... vuelve a la pestana Red en unos instantes.', 'info');
            } else if (action === 'internet' && data.tunnel_kind === 'named' && data.tunnel_url) {
                showToast(`Túnel nombrado iniciado: ${data.tunnel_url}`, 'success');
            } else if (action === 'frp' && data.tunnel_url === 'Waiting for tunnel URL...') {
                showToast('FRP tunnel iniciado. Esperando la URL del servidor...', 'info');
            } else if (action === 'named_tunnel') {
                showToast(data.message || 'Túnel nombrado guardado. Ya puedes pulsar Exponer servidor.', 'success');
            } else if (action === 'clear_named_tunnel') {
                showToast('Volviste al túnel quick (URL aleatoria trycloudflare.com)', 'info');
            } else if (action === 'relay') {
                showToast('Relay iniciado. Comparte token y dominio base con tus colaboradores.', 'success');
            } else if (action === 'relay_stop') {
                showToast('Relay detenido.', 'info');
            } else if (action === 'set_lan_invite_host') {
                showToast(data.message || 'Host de invitación actualizado.', data.lan_invite_host ? 'success' : 'info');
            } else if (action === 'tailcat') {
                showToast('Túnel Tailcat iniciado. La dirección se incluye en las nuevas invitaciones.', 'success');
            } else if (action === 'tailcat_stop') {
                showToast('Túnel Tailcat detenido (la dirección sigue siendo la misma para los colaboradores).', 'info');
            }
            return true;
        } else {
            let errMsg = 'Error de red';
            let hint = '';
            try {
                const err = await response.json();
                errMsg = err.error || errMsg;
                if (err.output)  errMsg += '\n\n' + err.output;
                if (err.hint)     hint = err.hint;
            } catch (_) {}
            let alertMsg = errMsg;
            if (hint) alertMsg += '\n\n→ ' + hint;
            showToast(alertMsg, 'error');
            return false;
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
        return false;
    }
}


// 0.10.3 — LAN invite host override (Tailscale). Empty host clears it and
// returns to automatic resolution (overlay IP when present, else LAN IP).
async function saveLanInviteHost() {
    const host = document.getElementById('lan-invite-host')?.value?.trim().toLowerCase().replace(/\.$/, '') || '';
    return await networkAction('set_lan_invite_host', { host });
}


// 0.10.3 — embedded tailcat tunnel controls (network status page).
async function toggleTailcat() {
    const btn = document.getElementById('btn-toggle-tailcat');
    const stopping = btn && btn.textContent.trim() === 'Detener';
    return await networkAction(stopping ? 'tailcat_stop' : 'tailcat');
}

function copyTailcatAddr() {
    const input = document.getElementById('net-tailcat-addr');
    if (!input || !input.value) { showToast('Sin dirección tailcat', 'warning'); return; }
    copyToClipboard(input.value)
        .then(() => showToast('Dirección tailcat copiada', 'success'))
        .catch(() => showToast('No se pudo copiar la dirección tailcat', 'error'));
}



// Activity
// 22-04 + 22.8-GAPS G1: la lista de actividad del dashboard es la unica
// fuente del badge no leido; la ruta de contador dedicada se elimino en 22-03
// y no existe una segunda peticion para el contador. (El widget de actividad
// en columna fue eliminado en G1; la unica superficie es el panel flotante.)

// 23.17.1-07 (D-23): el vocabulario paralelo de la "bola" se retira. El
// feed de actividad muestra la acción real del backend; los estados canónicos
// viven solo en `CHANGE_STATE_LABELS` (parking-view.js).

function formatActivityTime(iso) {
    return new Date(iso).toLocaleString('es-ES', { day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });
}

// 23.17.1-07 (E-4): el feed de actividad consume /api/activity en el dashboard;
// el panel de alertas ya no pagina esa misma fuente. Las acciones demarkSeen
// siguen siendo válidas sobre el feed real.

function getActionLabel(action) {
    return {
        'upload': 'subio archivos en',
        'delete': 'elimino',
        'mkdir': 'creo carpeta en',
        'move': 'movio',
        'download': 'descargo de',
        // 22-02/22-03 activity vocabulary (D-12): the widget consumes the
        // existing log, so these actions need Spanish labels, not raw keys.
        'sync_push_started': 'empezó a enviar cambios en',
        'sync_push_received': 'recibió cambios en',
        'sync_push_failed': 'no pudo enviar cambios en',
        'sync_pull_started': 'empezó a actualizar',
        'sync_pull_received': 'sirvió cambios de',
        'sync_pull_failed': 'no pudo actualizar',
        'sync_push_skipped': 'omitió un cambio excluido en',
        'auto_sync_applied': 'aplicó automáticamente (auto-sync) en',
        // 22.10-05 (F-18/D-16): background-pull collaborator events need
        // Spanish labels, not raw keys, like the 22-02/22-03 vocabulary.
        'changes_published': 'publicó nuevos cambios en',
        'sync_completed': 'completó la sincronización de',
        'exclusion_created': 'rechazó definitivamente en',
        'exclusion_reverted': 'reincluyó en',
        'permanent_refusal': 'rechazó definitivamente en revisión',
        'accepted': 'aceptó un cambio en',
        'rejected': 'rechazó un cambio en'
    }[action] || action;
}
function getActionIcon(action) {
    const icons = {
        upload: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>`,
        delete: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></svg>`,
        mkdir: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>`,
        move: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/></svg>`,
        download: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>`
    };
    return icons[action] || `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="10"/></svg>`;
}

function updateActivityBadge(count) {
    // 22.10-05 (F-18/D-17): the badge is always visible, including zero —
    // a hidden badge at zero reads as broken. The count still derives from
    // the activity list as the single source (mark-seen re-drive untouched).
    // The `hidden` class must go too: `.hidden` is `display:none !important`,
    // which an inline style cannot override.
    const badge = document.getElementById('activity-badge');
    if (!badge) return;
    const n = Number(count) || 0;
    badge.textContent = n > 99 ? '99+' : String(n);
    badge.classList.remove('hidden');
    badge.classList.remove('u-js-hidden'); badge.style.display = '';
}

async function activityMarkSeen(id) {
    try {
        const response = await api('/api/activity', { method: 'POST', body: JSON.stringify({ activity_ids: [id] }) });
        const data = await response.json();
        updateActivityBadge(data.unread);
        const item = document.querySelector(`.activity-item[onclick*="${id}"]`);
        if (item) item.classList.remove('activity-item-new');
    } catch (e) {}
}

async function activityMarkAllSeen() {
    try {
        const response = await api('/api/activity', { method: 'POST', body: JSON.stringify({ all: true }) });
        if (!response.ok) return false;
        const data = await response.json();
        updateActivityBadge(data.unread);
        document.querySelectorAll('.activity-item-new').forEach(el => el.classList.remove('activity-item-new'));
        return true;
    } catch (e) { return false; }
}

// ============ Alerts Floating Panel (22.8-01 R3) ============

let alertsPanelOffset = 0;
let alertsPanelFilter = '';
// G5: contact-scoped view. The activity log carries the actor's owner-server
// user_id (the same id contacts.remote_user_id holds, see GetActivityCategory's
// contacts JOIN), so the frontend can filter existing entries per contact
// without a new backend route. null = global view.
let alertsPanelUserId = null;

// EXTRA1: "marcar como leído" es una preferencia LOCAL del navegador. No hay
// endpoint de lectura en el backend y este código no afirma lo contrario: el
// badge global sigue siendo el que publica /api/activity.
const ALERTS_LAST_READ_KEY = 'espejosync_alerts_last_read';

function alertsLastReadAt() {
    try {
        const n = Number(localStorage.getItem(ALERTS_LAST_READ_KEY));
        return Number.isFinite(n) && n > 0 ? n : 0;
    } catch (e) { return 0; }
}

// EXTRA (UAT final): "marcar como leído" también resetea el contador. Se usa
// el endpoint existente POST /api/activity {all:true}, que es la misma fuente
// del badge; el timestamp local solo ajusta la vista del panel.
async function markAlertsAsRead() {
    const ok = await activityMarkAllSeen();
    if (!ok) { showToast('No se pudieron marcar las alertas como leídas', 'error'); return; }
    try { localStorage.setItem(ALERTS_LAST_READ_KEY, String(Date.now())); } catch (e) { /* almacenamiento no disponible */ }
    showToast('Alertas marcadas como leídas', 'info');
    loadAlertsPanelPage();
}

// El botón vive en la barra de herramientas del panel de alertas existente:
// no se abre ninguna superficie nueva.
function ensureAlertsMarkReadButton(panel) {
    if (!panel || document.getElementById('alerts-mark-read-btn')) return;
    const toolbar = panel.querySelector('.alerts-panel-toolbar');
    if (!toolbar) return;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.id = 'alerts-mark-read-btn';
    btn.className = 'btn btn-secondary btn-sm ml-auto';
    btn.textContent = 'Marcar como leído';
    btn.title = 'Marca como leídas las alertas visibles solo en este navegador';
    btn.setAttribute('aria-label', 'Marcar alertas como leídas en este navegador');
    btn.addEventListener('click', markAlertsAsRead);
    toolbar.appendChild(btn);
}

function openAlertsPanel(triggerId) {
    const panel = document.getElementById('alerts-panel-modal');
    const btn = document.getElementById('btn-alertas');
    if (!panel || !btn) return;

    // Store the trigger element to return focus later.
    // MED-01 (code review): el trigger real gana. openContactAlerts() pasa el
    // id de su boton 🔔 para que closeAlertsPanel() le devuelva el foco; sin
    // esto, openAlertsPanel() pisaba el trigger con el boton global
    // #btn-alertas y el foco nunca volvia al boton del contacto.
    panel.dataset.triggerId = triggerId || btn.id;

    panel.classList.remove('hidden');
    bindDialogClose('alerts-panel-modal', handleAlertsPanelClose);
    ensureAlertsMarkReadButton(panel);
    if (!panel.open) panel.showModal();

    // Keep the filter chosen in the settings section (22.8-05 R3): the panel
    // opens showing the same filtered view, never wiping it back to "Todos".
    const filterSelect = document.getElementById('alerts-type-filter');
    if (filterSelect) filterSelect.value = alertsPanelFilter;

    // Load first page
    alertsPanelOffset = 0;
    loadAlertsPanelPage(0);

    // Focus the close button; showModal() already confines Tab to the dialog.
    const closeBtn = panel.querySelector('button[onclick="closeAlertsPanel()"]');
    if (closeBtn) closeBtn.focus();
}

function closeAlertsPanel() {
    const panel = document.getElementById('alerts-panel-modal');
    if (panel && panel.open) panel.close();
}

function handleAlertsPanelClose() {
    const panel = document.getElementById('alerts-panel-modal');
    if (!panel) return;
    panel.classList.add('hidden');

    // G5: a contact-scoped view is transient; closing returns to the global
    // log and restores the generic title.
    alertsPanelUserId = null;
    const title = document.getElementById('alerts-panel-modal-title');
    if (title) title.textContent = 'Alertas';

    // Focus returns to the real trigger (global bell or the contact's bell).
    const triggerId = panel.dataset.triggerId;
    if (triggerId) {
        const trigger = document.getElementById(triggerId);
        if (trigger) trigger.focus();
    }
}

// G5: notification bell on the contact card. Opens the existing floating
// alerts panel scoped to that contact: the log's actor user_id matches the
// contact's remote_user_id, so the frontend filters the entries the log
// already exposes. No new backend route, no fabricated data.
function openContactAlerts(remoteUserId, btn) {
    // LOW-04 (code review): sin remote_user_id no hay log scoped que mostrar;
    // cortocircuitar en vez de abrir el panel con un filtro vacio que pisa la
    // vista global con titulo de contacto.
    if (!remoteUserId) {
        console.warn('Contacto sin remote_user_id; no se abre el panel de alertas');
        return;
    }
    if (btn) {
        const card = contactCardOf(btn);
        const nameInput = card ? card.querySelector('.contact-name-input') : null;
        const name = nameInput ? nameInput.value : 'contacto';
        const title = document.getElementById('alerts-panel-modal-title');
        // The title is swapped after openAlertsPanel() re-renders the static
        // header; opening scoped also resets the shared type filter so a stale
        // category does not obscure the contact's slice.
        alertsPanelFilter = '';
        const panelSelect = document.getElementById('alerts-type-filter');
        const settingsSelect = document.getElementById('settings-alerts-filter');
        if (panelSelect && panelSelect.value !== '') panelSelect.value = '';
        if (settingsSelect && settingsSelect.value !== '') settingsSelect.value = '';
        // MED-01: el trigger real es el boton 🔔 de esta tarjeta (id unico por
        // contacto en el template) — se pasa a openAlertsPanel() para que
        // closeAlertsPanel() le devuelva el foco a ESTE boton.
        alertsPanelUserId = remoteUserId;
        openAlertsPanel(btn.id);
        if (title) title.textContent = `Actividad de ${name}`;
    }
}

// 23.17.1 (bug 3): el badge y el panel vuelven a leer la MISMA fuente.
// E-4 (2853592) dejó el panel alimentado por un array en memoria que solo se
// llena con toasts de la sesión; al recargar, el contador de /api/activity
// seguía mostrando no leídas pero el panel estaba vacío. No se reintroduce el
// panel del parking ni `/api/invites/*`: es el feed de actividad legítimo que
// el propio plan 07 mandó conservar.
const ALERTS_PAGE_SIZE = 200;

async function loadAlertsPanelPage() {
    const list = document.getElementById('alerts-panel-list');
    if (!list) return;

    let url = `/api/activity?limit=${ALERTS_PAGE_SIZE}&offset=0`;
    if (alertsPanelFilter) url += `&type=${encodeURIComponent(alertsPanelFilter)}`;
    if (alertsPanelUserId != null) url += `&user_id=${encodeURIComponent(alertsPanelUserId)}`;

    list.innerHTML = renderSkeletonList(5);
    try {
        const resp = await api(url);
        if (!resp || !resp.ok) throw new Error('HTTP ' + (resp ? resp.status : 'sin respuesta'));
        const data = await resp.json().catch(() => ({}));
        const all = Array.isArray(data.activities) ? data.activities : [];
        const activities = alertsPanelUserId != null
            ? all.filter(a => Number(a.user_id) === Number(alertsPanelUserId))
            : all;
        // EXTRA1: el corte local solo quita el resaltado de "nueva" a las
        // entradas anteriores al último "Marcar como leído". No cambia el
        // contador del backend ni borra entradas: es estado del navegador.
        const lastRead = alertsLastReadAt();
        let locallyRead = 0;
        const shownActivities = activities.map(a => {
            const t = a && a.created_at ? Date.parse(a.created_at) : NaN;
            if (lastRead && !Number.isNaN(t) && t <= lastRead) {
                locallyRead++;
                return { ...a, is_new: false };
            }
            return a;
        });
        list.innerHTML = shownActivities.length
            ? shownActivities.map(activityAlertHtml).join('')
            : alertsEmptyHtml(alertsPanelUserId != null, alertsPanelOffset === 0);
        const info = document.getElementById('alerts-panel-page-info');
        if (info) {
            info.textContent = alertsPageInfoLabel(shownActivities.length, all.length)
                + (locallyRead ? ` · ${locallyRead} marcada(s) aquí` : '');
        }
        // El contador global sigue siendo /api/activity; refrescarlo aquí
        // mantiene el número y las entradas visibles en sincronía.
        updateActivityBadge((data && data.unread) || 0);
    } catch (e) {
        console.warn('[loadAlertsPanelPage]', e);
        list.innerHTML = renderEmptyState({
            message: 'No se pudieron cargar las alertas',
            hint: 'Comprueba la conexión y vuelve a intentarlo.',
            action: { variant: 'outline', onclick: 'loadAlertsPanelPage()', text: 'Reintentar' },
        });
    }
}

function applyAlertsFilter() {
    const filterSelect = document.getElementById('alerts-type-filter');
    if (!filterSelect) return;
    
    alertsPanelFilter = filterSelect.value;
    alertsPanelOffset = 0;
    loadAlertsPanelPage(0);
}

// 22.8-05 R3: single filter state shared by the floating panel select and the
// settings section select. Both selects must stay in sync; the global unread
// badge is NOT touched (the counter belongs to the whole log, see
// nav.spec.ts:21).
function changeAlertsFilter(value) {
    alertsPanelFilter = value || '';
    alertsPanelOffset = 0;
    const panelSelect = document.getElementById('alerts-type-filter');
    const settingsSelect = document.getElementById('settings-alerts-filter');
    if (panelSelect && panelSelect.value !== alertsPanelFilter) panelSelect.value = alertsPanelFilter;
    if (settingsSelect && settingsSelect.value !== alertsPanelFilter) settingsSelect.value = alertsPanelFilter;
    const panel = document.getElementById('alerts-panel-modal');
    if (panel && !panel.classList.contains('hidden')) {
        loadAlertsPanelPage(0);
    }
}

function startReadinessPolling() {
    if (readinessPollInterval) clearInterval(readinessPollInterval);
    // Refresh the readiness panel live, only while the Red tab is visible
    readinessPollInterval = setInterval(() => {
        if (activeTabId === 'conexion') {
            loadReadiness().catch(() => {
                // Auth errors handled by api() redirect; other errors silently ignored
            });
        }
    }, 5000);
}

// 27c-gap: Network status polling for topbar indicator
// Polls /api/network/status every 10s to keep the indicator fresh
function startNetworkStatusPolling() {
    if (networkStatusPollInterval) clearInterval(networkStatusPollInterval);
    networkStatusPollInterval = setInterval(() => {
        loadUnifiedStatus().catch(() => {
            // Auth errors handled by api() redirect; other errors silently ignored
        });
    }, 10000);
}

function stopNetworkStatusPolling() {
    if (networkStatusPollInterval) {
        clearInterval(networkStatusPollInterval);
        networkStatusPollInterval = null;
    }
}

// 22.5-C1: Dashboard polling for reactive UI
// Polls remote projects and incoming shares every 10s when on dashboard tab
function startDashboardPolling() {
    if (dashboardPollInterval) clearInterval(dashboardPollInterval);
    dashboardPollInterval = setInterval(() => {
        // 22.10-03: shares also feed Conexiones (conexion tab), not only the dashboard.
        // 22.12-20 (G-22.12-3-10): the poll must repaint the count-bearing cards
        // so pending_count (owner) and incoming_count (remote) badges stay live
        // without an F5. loadRemoteProjects() only painted connection-block
        // presence and discarded incoming_count; loadDashboard() repaints the
        // full card set including both badges. loadIncomingShares() is kept for
        // the pending-invitation toast/badge.
        if (activeTabId === 'dashboard' || activeTabId === 'conexion') {
            loadDashboard().catch(() => {});
            loadIncomingShares().catch(() => {});
        }
    }, 10000);
}

function stopDashboardPolling() {
    if (dashboardPollInterval) {
        clearInterval(dashboardPollInterval);
        dashboardPollInterval = null;
    }
}

// 23-Servidor: Servidor mode polling removed (gap closure 23-05)
// Server management now happens in the Dashboard when server_mode=1
// 22.12-04 (D-03 retarget, T-22.12-11): el intervalo de contadores de
// entrantes se jubila — barria `[id^="incoming-count-"]` y esa familia de
// nodos ya no existe en el arbol (0 nodos: cada tick era un no-op con coste
// de query). El aviso de entrantes vive en pendingSharesStore (tarea 2) y el
// dashboard repinta via startDashboardPolling. Se borran arranque y parada
// en vez de dejar un intervalo muerto.

// 22-23: Ping status polling for owner→collaborator notifications
// Polls /api/projects/ping-status every 30s when a project tab is active
function startPingStatusPolling() {
    if (pingStatusPollInterval) clearInterval(pingStatusPollInterval);
    // Initial check
    checkPingStatus();
    // Poll every 30 seconds
    pingStatusPollInterval = setInterval(() => {
        if (currentProject && activeTabId && activeTabId.startsWith('project-')) {
            checkPingStatus().catch(() => {
                // Auth errors handled by api() redirect; other errors silently ignored
            });
        }
    }, 30000);
}

function stopPingStatusPolling() {
    if (pingStatusPollInterval) {
        clearInterval(pingStatusPollInterval);
        pingStatusPollInterval = null;
    }
}

async function checkPingStatus(projectId) {
    const pid = projectId || (currentProject && currentProject.id);
    if (!pid) return;
    try {
        const resp = await api(`/api/projects/ping-status?project_id=${pid}`);
        if (!resp.ok) return;
        const data = await resp.json();
        const incoming = data.notified_count || 0;
        const lastPing = data.last_ping_at;

        // Update title badge
        if (incoming > 0) {
            if (!document.title.startsWith('● ')) {
                document.title = '● ' + originalDocumentTitle;
            }
        } else {
            if (document.title.startsWith('● ')) {
                document.title = originalDocumentTitle;
            }
        }

        // If there are incoming changes and we haven't notified yet (or new ping)
        if (incoming > 0 && (!lastKnownPingAt || (lastPing && new Date(lastPing) > new Date(lastKnownPingAt)))) {
            lastKnownPingAt = lastPing;
            showPingToast(incoming, lastPing);
        }
    } catch (e) {
        // Silently ignore polling errors
    }
}

function showPingToast(incoming, lastPing) {
    const message = incoming === 1
        ? 'Cambios nuevos del propietario — 1 archivo pendiente'
        : `Cambios nuevos del propietario — ${incoming} archivos pendientes`;
    const toast = document.createElement('div');
    toast.className = 'toast toast-info';
    toast.setAttribute('role', 'alert');
    toast.setAttribute('aria-live', 'assertive');
    toast.innerHTML = `
        <span class="toast-icon" aria-hidden="true"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg></span>
        <div class="toast-content">
            <div class="toast-title">Información</div>
            <div class="toast-message">${message}</div>
        </div>
        <button class="btn btn-primary btn-sm" onclick="refreshProject()">Actualizar</button>
        <button class="toast-close" aria-label="Cerrar" data-action="act_135">×</button>
    `;
    const container = document.getElementById('toast-container');
    if (container) container.appendChild(toast);
}

// refreshProject reloads the current project's manifest and activity,
// pulling any incoming changes from the owner.
async function refreshProject() {
    if (!currentProject || !activeTabId) return;
    try {
        showToast('Sincronizando con el propietario…', 'info');
        // Pull remote changes if this is a remote project
        const tabId = activeTabId;
        if (tabId.startsWith('project-')) {
            // For local projects, reload the project tab data
            await loadProjectTabData(tabId);
        }
        // Reset ping tracking after successful sync
        lastKnownPingAt = null;
        if (document.title.startsWith('● ')) {
            document.title = originalDocumentTitle;
        }
        // 23.17.1-07 (D-7/INV-12): recargar el manifest no confirma nada;
        // el toast honesto lo emite `pullRemoteChanges` con su 2xx.
    } catch (e) {
        showToast('Error al sincronizar: ' + e.message, 'error');
    }
}

// 22.11-05 (D-07): Pendientes deleted — the pd-btn-pending button, the
// pending-modal, showPendingPanel, reviewChanges, decideChange,
// togglePermanentRefusalReason and refreshPendingCount are gone. The
// sentenciador (changes modal) absorbs the surface: conflict resolution stays
// in showOwnerConflictModal/resolveOwnerConflict, review/decide ride
// the matrix allowed_actions through executeAction.

// Persistent resources
async function showPersistentPanel(showMarkForm = false, resourcePath = null) {
    if (!currentProject) return;
    const modal = document.getElementById('persistent-modal');
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    // 23.19-fix: refresh the extension-rule chips for THIS project every time
    // the merged window opens; the shared container was last initialised by
    // whichever project tab was loaded before.
    loadProjectExtensionRules(`project-${currentProject.id}`);
    // 22-14: the kind choice is an owner decision; auto-sync is always on,
    // so there is no control for it. The server refuses a non-owner mark,
    // so the form stays gated by the backend's owner verdict.
    const capsPersistent = await projectActionCapabilities(currentProject.id);
    const authorityPersistent = hasMatrixAuthority(capsPersistent, currentProject.id);
    const markSection = document.getElementById('persistent-mark');
    const pathToUse = resourcePath !== null ? resourcePath : filesCurrentPath;
    if (authorityPersistent) {
        markSection.hidden = !showMarkForm;
        if (showMarkForm) {
            document.getElementById('persistent-mark-path').textContent = escapeHtml(pathToUse);
            document.getElementById('persistent-kind').value = 'persistent';
        }
    } else {
        markSection.hidden = true;
    }
    const container = document.getElementById('persistent-list');
    container.setAttribute('aria-live', 'polite');
    container.setAttribute('aria-label', 'Recursos persistentes');
    container.innerHTML = renderSkeletonList(5);
    try {
        const resp = await api(`/api/projects/persistent?project_id=${currentProject.id}`);
        const list = await resp.json();
        if (!list || list.length === 0) {
            container.innerHTML = renderEmptyState({ message: 'No hay recursos protegidos. Selecciona una carpeta y usa el botón "Reglas" para marcarla.' });
        } else {
            container.innerHTML = list.map(r => {
                const kindLabel = r.kind === 'project_file' ? 'Archivo de proyecto' : 'Persistente';
                const kindClass = r.kind === 'project_file' ? ' persistent-kind--project' : '';
                // 22-14: every persistent resource is auto-synced, so the
                // badge is unconditional (no per-row flag to consult).
                const autoLabel = ' · <span class="persistent-autosync-on">Auto-sincronización activada</span>';
                const attrPath = escapeHtml(r.resource_path).replace(/'/g, "\\'").replace(/"/g, '"');
                return `
                <div class="member-row" style="border-bottom:1px solid var(--border); padding:var(--space-4) 0;">
                    <div class="member-info">
                        <div class="member-name"><code style="color:var(--accent)">${escapeHtml(r.resource_path)}</code> <span class="persistent-kind${kindClass}">${kindLabel}</span></div>
                        <div class="member-folder">Protegido por ${escapeHtml(r.username)} desde ${new Date(r.created_at).toLocaleDateString('es-ES')}${autoLabel}</div>
                    </div>
                    <button class="btn btn-danger btn-sm" onclick="unmarkPersistent('${attrPath}')">Quitar</button>
                </div>
                `;
            }).join('');
        }
    } catch (e) { container.innerHTML = renderEmptyState({ message: 'Error al cargar los recursos persistentes', hint: 'Puede ser un problema temporal de conexión.', action: { variant: 'outline', onclick: 'showPersistentPanel()', text: 'Reintentar' } }); }
}

// 22-05: one clear label (the form) and one clear confirmation message —
// no second confirmation step. The confirmation states what will happen:
// the content arrives automatically, without a per-file review (22-14:
// auto-sync is always on for persistent resources, no checkbox).
async function confirmMarkPersistent() {
    if (!currentProject) return;
    const resourcePath = document.getElementById('persistent-mark-path').textContent;
    const kind = document.getElementById('persistent-kind').value;
    const kindLabel = kind === 'project_file' ? 'Archivo de proyecto' : 'Persistente';
    const message = `Marcar ${resourcePath} como ${kindLabel}? El contenido llegará automáticamente al colaborador, sin revisión archivo a archivo.`;
    if (!await ConfirmationModal.show(message, { variant: 'primary' })) return;
    try {
        const resp = await api('/api/projects/persistent', {
            method: 'POST',
            body: JSON.stringify({ project_id: currentProject.id, resource_path: resourcePath, kind }),
        });
        if (resp.ok) {
            await showPersistentPanel(false);
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || 'Error al marcar como persistente', 'error');
        }
    } catch (e) { showToast('Error de conexión', 'error'); }
}

async function unmarkPersistent(resourcePath) {
    if (!currentProject) return;
    if (!await ConfirmationModal.show('Quitar protección de ' + resourcePath + '?')) return;
    try {
        await api(`/api/projects/persistent?project_id=${currentProject.id}&resource_path=${encodeURIComponent(resourcePath)}`, {
            method: 'DELETE',
        });
        await showPersistentPanel();
        filesLoadDir();
    } catch (e) { showToast('Error al quitar protección', 'error'); }
}

// Init
window.addEventListener('error', (e) => {
    console.error('Uncaught error:', e.error || e.message);
    showToast('Error JS: ' + (e.error && e.error.message || e.message), 'error');
});
window.addEventListener('unhandledrejection', (e) => {
    console.error('Unhandled rejection:', e.reason);
    showToast('Error JS: ' + (e.reason && e.reason.message || String(e.reason)), 'error');
});
document.addEventListener('DOMContentLoaded', async () => {
    // 29-gap-04: wait for backend readiness before showing the app.
    // Polls /api/health with exponential backoff (1s, 2s, 4s, 8s, cap 30s).
    // The splash screen in index.html is visible by default; this hides it.
    await waitForBackendReady();

    try {
        const resp = await fetch('/api/gate/status', { credentials: 'same-origin' });
        const status = await resp.json();
        if (!status.unlocked) {
            window.location.href = '/gate';
            return;
        }
    } catch (e) {
        window.location.href = '/gate';
        return;
    }

    if (!checkAuth()) return;
    setupNavigation();
    setupDropdowns();
    setupFileExplorer();

    // 23.17-05: mount the three /static/views fragments before the first
    // switchTab; loadViews() calls bindActions() on each mount, and the
    // document-level click/change delegation covers the inserted markup.
    await loadViews();
    bindActions(document.getElementById('main-content'));
    // 24.5-02 (D-24.5-06): recover active/failed transfers after refresh.
    // ids come only from the role-filtered remote-project list; status polling
    // uses the existing per-rpID endpoints. No new endpoint or persistence.
    await seedTransferPollingFromRemoteProjects();
    // 23.19-08: mount the filter-scope control inside the existing settings
    // section once the Conexión fragment is in the DOM.
    mountAppExtensionRulesSetting();

    // 23.19-10 (Task 5): el servidor puede limpiar del panel «Pendientes» las
    // filas ya entregadas; las que siguen `parked` no se tocan.
    const parkingCleanup = document.getElementById('parking-cleanup-btn');
    if (parkingCleanup && !parkingCleanup.dataset.bound) {
        parkingCleanup.dataset.bound = '1';
        parkingCleanup.addEventListener('click', async () => {
            try {
                const resp = await api('/api/parking/ack-fulfilled', { method: 'POST', body: '{}' });
                if (resp.ok) {
                    const data = await resp.json().catch(() => ({}));
                    showToast(`Entradas entregadas limpiadas: ${data.acked || 0}.`, 'success');
                } else {
                    showToast('No se pudieron limpiar las entradas entregadas.', 'error');
                }
            } catch (e) {
                showToast('No se pudieron limpiar las entradas entregadas.', 'error');
            }
            await loadPendingShipments();
        });
    }

    // D-17/D-15: resolve the role only after the views exist. Running this
    // earlier (or from loadNetwork()) repainted the owner columns mid-flight.
    await syncServerMode();

    // E17: el indicador debe mostrar la ruta publicada por el backend desde el
    // primer render. Esperar al polling de 10s (o a abrir Conexión) dejaba el
    // lema "Conectando..." en el arranque aunque Tailcat ya estuviera arriba.
    loadUnifiedStatus().catch(() => {});

    const initialTab = loadTabs();
    const savedActive = localStorage.getItem('espejosync_active_tab');
    switchTab(savedActive || 'dashboard');

    startReadinessPolling();
    startNetworkStatusPolling(); // 27c-gap: start network status polling
    startDashboardPolling();

    // Initialize conflict modal event delegation
    initConflictModalDelegation();
});

// Event delegation for conflict modal buttons (data-action attributes)
function initConflictModalDelegation() {
    document.addEventListener('click', async (e) => {
        const target = e.target;
        const action = target.dataset.action;
        if (!action) return;

        const overlay = target.closest('.conflict-modal-overlay');
        if (!overlay) return;

        const changeId = parseInt(target.dataset.changeId || '0');
        const projectId = parseInt(target.dataset.projectId || '0');

        const originalText = target.textContent;
        target.textContent = 'Procesando...';
        target.disabled = true;

        try {
            if (action === 'cancel') {
                // Just close the modal
                releaseFocusTrap(overlay);
                overlay.remove();
                return;
            }

            let endpoint;
            let body;

            if (overlay.querySelector('#conflict-modal-title')) {
                // Collaborator conflict modal
                endpoint = '/api/remote-projects/incoming/decide';
                body = { id: changeId, decision: 'accept', conflict_resolution: action };
            } else if (overlay.querySelector('#owner-conflict-title')) {
                // F-UAT-01: owner-modal actions (mine/theirs/merged) belong to
                // POST /api/sync/resolve — resolveOwnerConflict builds exactly
                // that payload (incl. merged_content for 'merged').
                // /api/sync/decide only accepts approve|reject on applied
                // changes, so this branch always 400'd before.
                await resolveOwnerConflict(changeId, projectId, action, target);
                return;
            } else {
                return;
            }

            const resp = await api(endpoint, {
                method: 'POST',
                body: JSON.stringify(body),
            });

            if (resp.ok) {
                const data = await resp.json().catch(() => ({}));
                showToast(data.message || 'Conflicto resuelto', 'success');
                releaseFocusTrap(overlay);
                overlay.remove();
                await loadRemoteProjects();
                await loadDashboard();
            } else {
                const err = await resp.json().catch(() => ({}));
                showToast('Error: ' + (err.error || resp.status), 'error');
            }
        } catch (err) {
            showToast('Error de conexión: ' + err.message, 'error');
        } finally {
            target.textContent = originalText;
            target.disabled = false;
        }
    });
}

// F-UAT-07 (owner 2026-10-12): the project-detail "Mas" dropdown is GONE —
// Persistentes and Cambiar ubicación are direct toolbar buttons next to
// Exclusiones/Papelera (everything visible; the owner decides the final
// placement later). toggleMoreActions/closeMoreActions and their
// click-outside/ESC listeners died with the menu and were removed.

// Toast notification system
// BL-02: message and title are escaped AT THE SINK (parity-twin escapeText,
// node-testable). Callers pass raw strings — peer-controlled project_name /
// err.detail can no longer execute (stored XSS via a malicious owner's link
// or error body). No caller may pre-escape (double-escaping audit below).
function showToast(message, type = 'info', title = '', duration = 4000) {
    const container = document.getElementById('toast-container');
    if (!container) return;

    const icons = {
        success: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>`,
        error: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>`,
        warning: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>`,
        info: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>`
    };

    const titles = {
        success: title || 'Éxito',
        error: title || 'Error',
        warning: title || 'Advertencia',
        info: title || 'Información'
    };

    const toast = document.createElement('div');
    toast.className = `toast toast-${type}`;
    if (type === 'error') {
        toast.setAttribute('role', 'alert');
        toast.setAttribute('aria-live', 'assertive');
    } else {
        toast.setAttribute('aria-live', 'polite');
    }
    toast.innerHTML = `
        <span class="toast-icon" aria-hidden="true">${icons[type]}</span>
        <div class="toast-content">
            <div class="toast-title">${escapeText(titles[type])}</div>
            <div class="toast-message">${escapeText(message)}</div>
        </div>
        <button class="toast-close" aria-label="Cerrar" data-action="act_135">×</button>
    `;

    container.appendChild(toast);

    if (duration > 0) {
        setTimeout(() => {
            toast.style.animation = 'toast-out 0.3s ease forwards';
            setTimeout(() => toast.remove(), 300);
        }, duration);
    }
}

// 23.17.1-07 (E-3) / Nyquist GAP-01: copyToClipboard is now imported from
// core/clipboard.js — the one copier for both this bundle and the feature
// modules. No local copy, no execCommand fallback that could lie about a copy.


// Replace alert with toast for better UX
function onCancel() {
    // Called from conflict modal cancel button - just close the modal
    const overlay = document.querySelector('.conflict-modal-overlay');
    if (overlay) {
        overlay.remove();
    }
}

window.alert = function(message) {
    showToast(message, 'info');
};

// PromptModal — reusable async prompt dialog (replaces native prompt())
const PromptModal = {
    _resolve: null,
    _overlay: null,
    _triggerId: null,

    show(message, options = {}) {
        return new Promise((resolve) => {
            const { title = 'Entrada requerida', placeholder = '', defaultValue = '', confirmText = 'Aceptar', cancelText = 'Cancelar', inputType = 'text' } = options;

            this.hide();

            // Store trigger for focus return
            const active = document.activeElement;
            if (active && active.id) this._triggerId = active.id;
            else this._triggerId = null;

            this._resolve = resolve;

            this._overlay = document.createElement('div');
            this._overlay.className = 'modal';
            this._overlay.style.zIndex = '200';
            this._overlay.setAttribute('role', 'dialog');
            this._overlay.setAttribute('aria-modal', 'true');
            this._overlay.setAttribute('aria-labelledby', 'prompt-title');

            const contentEl = document.createElement('div');
            contentEl.className = 'modal-content';
            contentEl.innerHTML = `
                <h3 id="prompt-title">${escapeHtml(message)}</h3>
                <div class="form-group" style="margin-top:var(--space-4);">
                    <input type="${inputType}" id="prompt-input" class="w-full" placeholder="${escapeHtml(placeholder)}" value="${escapeHtml(defaultValue)}" autocomplete="off">
                </div>
                <div class="modal-actions">
                    <button class="btn btn-secondary" data-action="cancel">${escapeHtml(cancelText)}</button>
                    <button class="btn btn-primary" data-action="confirm">${escapeHtml(confirmText)}</button>
                </div>
            `;
            this._overlay.appendChild(contentEl);

            const confirmBtn = this._overlay.querySelector('[data-action="confirm"]');
            const cancelBtn = this._overlay.querySelector('[data-action="cancel"]');

            confirmBtn.addEventListener('click', () => {
                const val = this._overlay.querySelector('#prompt-input').value;
                this.hide(val);
            });
            cancelBtn.addEventListener('click', () => this.hide(null));
            this._overlay.addEventListener('click', (e) => {
                if (e.target === this._overlay) this.hide(null);
            });

            document.body.appendChild(this._overlay);
            requestAnimationFrame(() => this._overlay.classList.add('active'));

            // Focus and select input
            const input = this._overlay.querySelector('#prompt-input');
            input.focus();
            input.select();

            // Enter confirms, Escape cancels
            input.addEventListener('keydown', (e) => {
                if (e.key === 'Enter') confirmBtn.click();
                if (e.key === 'Escape') this.hide(null);
            });

            trapFocus(this._overlay);
        });
    },

    hide(result) {
        if (this._overlay) {
            releaseFocusTrap(this._overlay);
            this._overlay.classList.remove('active');
            const overlay = this._overlay;
            setTimeout(() => overlay.remove(), 150);
            this._overlay = null;
        }
        // Return focus to trigger
        if (this._triggerId) {
            const trigger = document.getElementById(this._triggerId);
            if (trigger) trigger.focus();
            this._triggerId = null;
        }
        if (this._resolve) {
            this._resolve(result !== undefined ? result : null);
            this._resolve = null;
        }
    }
};

// FileBrowserModal — async folder picker dialog
const FileBrowserModal = {
    _resolve: null,
    _overlay: null,
    _triggerId: null,
    _currentPath: '',

    show(initialPath = '') {
        return new Promise((resolve) => {
            this._resolve = resolve;
            this.hide();

            const active = document.activeElement;
            if (active && active.id) this._triggerId = active.id;
            else this._triggerId = null;

            this._overlay = document.createElement('div');
            this._overlay.className = 'modal active';
            this._overlay.style.zIndex = '250';
            this._overlay.setAttribute('role', 'dialog');
            this._overlay.setAttribute('aria-modal', 'true');
            this._overlay.setAttribute('aria-labelledby', 'browse-title');

            this._overlay.innerHTML = `
                <div class="modal-content" style="max-width:500px;max-height:70vh;display:flex;flex-direction:column;">
                    <h3 id="browse-title">Seleccionar carpeta</h3>
                    <div class="browse-breadcrumb" id="browse-breadcrumb" style="font-size:var(--fs-sm);color:var(--text-secondary);margin:var(--space-2) 0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;"></div>
                    <div id="browse-list" style="flex:1;overflow-y:auto;min-height:200px;max-height:400px;border:1px solid var(--border);border-radius:var(--radius);padding:var(--space-1);"></div>
                    <div class="modal-actions" style="margin-top:var(--space-3);">
                        <button class="btn btn-secondary" data-action="cancel">Cancelar</button>
                        <button class="btn btn-primary" data-action="select" disabled>Seleccionar</button>
                    </div>
                </div>
            `;
            this._overlay.appendChild(this._overlay.querySelector('.modal-content'));

            const cancelBtn = this._overlay.querySelector('[data-action="cancel"]');
            const selectBtn = this._overlay.querySelector('[data-action="select"]');
            cancelBtn.addEventListener('click', () => this.hide(null));
            selectBtn.addEventListener('click', () => this.hide(this._currentPath));
            this._overlay.addEventListener('click', (e) => {
                if (e.target === this._overlay) this.hide(null);
            });

            document.body.appendChild(this._overlay);
            trapFocus(this._overlay);

            this._loadBrowse(initialPath || '');
        });
    },

    async _loadBrowse(path) {
        const list = this._overlay.querySelector('#browse-list');
        const breadcrumb = this._overlay.querySelector('#browse-breadcrumb');
        const selectBtn = this._overlay.querySelector('[data-action="select"]');
        list.innerHTML = '<p style="color:var(--text-secondary);padding:var(--space-2);">Cargando...</p>';

        try {
            const url = path ? `/api/browse?path=${encodeURIComponent(path)}` : '/api/browse';
            const resp = await api(url);
            if (!resp.ok) throw new Error('browse failed');
            const data = await resp.json();
            this._currentPath = data.path;
            breadcrumb.textContent = data.path;

            let html = '';
            if (data.parent) {
                html += `<div class="browse-item" data-path="${escapeHtml(data.parent)}" style="padding:var(--space-2);cursor:pointer;border-radius:var(--radius);display:flex;align-items:center;gap:var(--space-2);">
                    <span style="opacity:0.5;">📂</span><span>...</span>
                </div>`;
            }
            for (const dir of (data.directories || [])) {
                html += `<div class="browse-item" data-path="${escapeHtml(dir.path)}" style="padding:var(--space-2);cursor:pointer;border-radius:var(--radius);display:flex;align-items:center;gap:var(--space-2);">
                    <span style="opacity:0.5;">📁</span><span>${escapeHtml(dir.name)}</span>
                </div>`;
            }
            if (!data.directories || data.directories.length === 0) {
                html = renderEmptyState({ message: 'Sin subcarpetas', hint: 'Puedes seleccionar esta carpeta aunque no tenga subcarpetas.' });
            }
            list.innerHTML = html;

            selectBtn.disabled = false;

            list.querySelectorAll('.browse-item').forEach(item => {
                item.addEventListener('click', () => {
                    this._loadBrowse(item.dataset.path);
                });
                item.addEventListener('dblclick', () => {
                    this._currentPath = item.dataset.path;
                    this.hide(item.dataset.path);
                });
                item.addEventListener('mouseenter', () => item.style.background = 'var(--surface)');
                item.addEventListener('mouseleave', () => item.style.background = '');
            });
        } catch (e) {
            list.innerHTML = renderEmptyState({ message: 'Error al cargar la carpeta', hint: escapeHtml(e.message || 'Error inesperado.'), action: { variant: 'outline', onclick: 'void 0', text: 'Reintentar' } });
            // Local retry binding: the browser modal instance is not global (T-23.1-13).
            const retryBtn = list.querySelector('.empty-state-action button');
            if (retryBtn) retryBtn.onclick = () => this._loadBrowse(path);
        }
    },

    hide(result) {
        if (this._overlay) {
            releaseFocusTrap(this._overlay);
            this._overlay.classList.remove('active');
            const overlay = this._overlay;
            setTimeout(() => overlay.remove(), 150);
            this._overlay = null;
        }
        if (this._triggerId) {
            const trigger = document.getElementById(this._triggerId);
            if (trigger) trigger.focus();
            this._triggerId = null;
        }
        if (this._resolve) {
            this._resolve(result !== undefined ? result : null);
            this._resolve = null;
        }
    }
};

// ConfirmationModal — reusable async confirmation dialog
const ConfirmationModal = {
    _resolve: null,
    _overlay: null,
    _triggerId: null,

    show(message, options = {}) {
        return new Promise((resolve) => {
            const { title = 'Confirmar', confirmText = 'Confirmar', cancelText = 'Cancelar', variant = 'danger', requireInput, inputPlaceholder } = options;

            this.hide();

            // Store trigger for focus return
            const active = document.activeElement;
            if (active && active.id) this._triggerId = active.id;
            else this._triggerId = null;

            this._resolve = resolve;

            this._overlay = document.createElement('div');
            this._overlay.className = 'modal';
            this._overlay.style.zIndex = '200';
            this._overlay.setAttribute('role', 'dialog');
            this._overlay.setAttribute('aria-modal', 'true');
            this._overlay.setAttribute('aria-labelledby', 'confirm-title');

            const titleEl = document.createElement('div');
            titleEl.className = 'modal-content';
            let inputHtml = '';
            if (requireInput) {
                inputHtml = `
                    <div class="form-group" style="margin-top:var(--space-4);">
                        <input type="text" id="confirm-input" class="w-full" placeholder="${escapeHtml(inputPlaceholder || '')}" autocomplete="off" aria-describedby="confirm-input-hint">
                        <p id="confirm-input-hint" class="text-secondary text-xs mt-1">Debes escribir exactamente "${escapeHtml(requireInput)}" para confirmar</p>
                    </div>
                `;
            }
            titleEl.innerHTML = `
                <h3 id="confirm-title">${escapeHtml(title)}</h3>
                <p style="color:var(--text-secondary);margin:var(--space-4) 0;">${escapeHtml(message)}</p>
                ${inputHtml}
                <div class="modal-actions">
                    <button class="btn btn-secondary" data-action="cancel">${escapeHtml(cancelText)}</button>
                    <button class="btn btn-${variant}" data-action="confirm" ${requireInput ? 'disabled' : ''}>${escapeHtml(confirmText)}</button>
                </div>
            `;
            this._overlay.appendChild(titleEl);

            const confirmBtn = this._overlay.querySelector('[data-action="confirm"]');
            const cancelBtn = this._overlay.querySelector('[data-action="cancel"]');

            if (!confirmBtn || !cancelBtn) {
                this._overlay = null;
                this._resolve(false);
                this._resolve = null;
                showToast('El modal de confirmación falló al renderizar', 'error');
                return;
            }

            if (requireInput) {
                const input = this._overlay.querySelector('#confirm-input');
                input.addEventListener('input', () => {
                    confirmBtn.disabled = input.value !== requireInput;
                });
                input.addEventListener('keydown', (e) => {
                    if (e.key === 'Enter' && !confirmBtn.disabled) confirmBtn.click();
                    if (e.key === 'Escape') this.hide(false);
                });
            }

            confirmBtn.addEventListener('click', () => this.hide(true));
            cancelBtn.addEventListener('click', () => this.hide(false));
            this._overlay.addEventListener('click', (e) => {
                if (e.target === this._overlay) this.hide(false);
            });

            document.body.appendChild(this._overlay);
            requestAnimationFrame(() => {
                if (this._overlay) this._overlay.classList.add('active');
            });

            this._overlay._confirmTimer = setTimeout(() => {
                if (this._resolve) {
                    showToast('El modal de confirmación no obtuvo respuesta; se canceló.', 'warning');
                    this.hide(false);
                }
            }, 15000);

            if (requireInput) {
                const input = this._overlay.querySelector('#confirm-input');
                input.focus();
            } else {
                confirmBtn.focus();
            }
            trapFocus(this._overlay);
        });
    },

    hide(result) {
        if (this._overlay) {
            if (this._overlay._confirmTimer) {
                clearTimeout(this._overlay._confirmTimer);
                this._overlay._confirmTimer = null;
            }
            releaseFocusTrap(this._overlay);
            this._overlay.classList.remove('active');
            const overlay = this._overlay;
            setTimeout(() => overlay.remove(), 150);
            this._overlay = null;
        }
        // Return focus to trigger
        if (this._triggerId) {
            const trigger = document.getElementById(this._triggerId);
            if (trigger) trigger.focus();
            this._triggerId = null;
        }
        if (this._resolve) {
            this._resolve(!!result);
            this._resolve = null;
        }
    }
};

// RemotePurgeModal — the "quitar proyecto remoto" dialog (22.6-B2).
//
// Two options on purpose. Removing the remote project always drops the state
// that only existed for it (entrantes, descargas a medias, copias de
// seguridad). What happens to the user's own files is a separate, separately
// labelled decision, because a wrong click there costs hours of work.
//
// The destructive option quarantines rather than deletes: the folder is renamed
// next to itself and the new name is shown, so it is one rename away from
// being back.
const RemotePurgeModal = {
    _resolve: null,
    _overlay: null,

    show(projectName, localPath, rows) {
        return new Promise((resolve) => {
            if (this._overlay) this._dismiss(null);

            this._resolve = resolve;
            this._overlay = document.createElement('div');
            this._overlay.className = 'modal';
            this._overlay.style.zIndex = '200';
            this._overlay.setAttribute('role', 'dialog');
            this._overlay.setAttribute('aria-modal', 'true');
            this._overlay.setAttribute('aria-labelledby', 'purge-title');

            const details = [];
            if (rows) {
                if (rows.incoming_changes) details.push(rows.incoming_changes + ' cambio(s) entrante(s)');
                if (rows.local_backups) details.push(rows.local_backups + ' copia(s) de seguridad');
                if (rows.trash_items) details.push(rows.trash_items + ' elemento(s) en la papelera');
                if (rows.pending_changes) details.push(rows.pending_changes + ' cambio(s) pendiente(s) de enviar');
            }

            const content = document.createElement('div');
            content.className = 'modal-content';
            content.innerHTML = `
                <h3 id="purge-title">Quitar "${escapeHtml(projectName || 'proyecto remoto')}"</h3>
                <p style="color:var(--text-secondary);margin:var(--space-4) 0;">
                    Se eliminará todo el estado interno del proyecto${details.length ? ': ' + escapeHtml(details.join(', ')) : ''}.
                    También se borrarán las carpetas internas .espejosync y .pending.
                </p>
                ${localPath ? `<p style="color:var(--text-secondary);margin:0 0 var(--space-4);font-size:var(--fs-xs);">Carpeta local:<br><code>${escapeHtml(localPath)}</code></p>` : ''}
                <div class="modal-actions" style="flex-direction:column;gap:var(--space-2);align-items:stretch;">
                    <button class="btn btn-secondary" data-scope="workspace">Quitar y conservar mis archivos</button>
                    ${localPath ? `<button class="btn btn-danger" data-scope="everything">Quitar y apartar también la carpeta</button>` : ''}
                    <button class="btn btn-secondary" data-scope="">Cancelar</button>
                </div>
                ${localPath ? '<p style="color:var(--text-secondary);margin:var(--space-3) 0 0;font-size:var(--fs-xs);">La carpeta no se borra: se renombra junto a sí misma para que puedas recuperarla si te has equivocado.</p>' : ''}
            `;
            this._overlay.appendChild(content);

            this._overlay.addEventListener('click', (e) => {
                const btn = e.target.closest('[data-scope]');
                if (btn) { this._dismiss(btn.dataset.scope || null); return; }
                if (e.target === this._overlay) this._dismiss(null);
            });
            this._overlay.addEventListener('keydown', (e) => {
                if (e.key === 'Escape') this._dismiss(null);
            });

            document.body.appendChild(this._overlay);
            requestAnimationFrame(() => { if (this._overlay) this._overlay.classList.add('active'); });
            const first = this._overlay.querySelector('[data-scope]');
            if (first) first.focus();
            trapFocus(this._overlay);
        });
    },

    _dismiss(scope) {
        const resolve = this._resolve;
        if (this._overlay) {
            releaseFocusTrap(this._overlay);
            this._overlay.classList.remove('active');
            const overlay = this._overlay;
            setTimeout(() => overlay.remove(), 150);
            this._overlay = null;
        }
        this._resolve = null;
        if (resolve) resolve(scope);
    }
};

window.isServerContact = isServerContact;
window.copyInviteLink = copyInviteLink;
window.networkAction = networkAction;
window.copyToClipboard = copyToClipboard;
// 23.17-05: stable global name for the clipboard helper, matching the contract
// the inline-handler inventory documented for copyToken in join.html.
window.copyToken = copyToClipboard;
window.toggleDropdown = toggleDropdown;
window.showToast = showToast;
// 23.17.1-07 (F8): único renderizador de toast registrado para los bundles
// de features; `core/events.ts` ya no conoce el nombre global de la UI.
// 23.17.1 (bug 3): los toasts NO alimentan el panel de alertas — ese era el
// array en memoria que dejaba el contador sin entradas tras recargar.
window.__espejoToastRenderer = (message, type) => showToast(message, type);
window.closeModal = closeModal;
window.showCreateUserModal = showCreateUserModal;
window.showCreateProjectModal = showCreateProjectModal;
window.showJoinProjectModal = showJoinProjectModal;
window.showProfileModal = showProfileModal;
window.updateProfile = updateProfile;
window.logout = logout;
window.lock = lock;
window.toggleMobileUserMenu = toggleMobileUserMenu;
window.closeMobileUserMenu = closeMobileUserMenu;
window.showCreateUserModal = showCreateUserModal;

// Agregando todas las funciones faltantes para onclick handlers
window.acceptShare = acceptShare;
window.activityMarkAllSeen = activityMarkAllSeen;
window.openAlertsPanel = openAlertsPanel;
// EXTRA1: el botón del panel usa el listener, pero la acción también queda
// accesible al igual que el resto de handlers inline históricos.
window.markAlertsAsRead = markAlertsAsRead;
window.closeAlertsPanel = closeAlertsPanel;
window.openContactAlerts = openContactAlerts;
window.closeChangesModal = closeChangesModal;
window.applyAlertsFilter = applyAlertsFilter;
window.changeAlertsFilter = changeAlertsFilter;
window.copyIdentityToken = copyIdentityToken;
window.closeDropdown = closeDropdown;
window.closeMobileUserMenu = closeMobileUserMenu;
window.closeModal = closeModal;
window.confirmMarkPersistent = confirmMarkPersistent;
window.confirmRevokeMember = confirmRevokeMember;
window.confirmShare = confirmShare;
window.copyInviteLink = copyInviteLink;
window.copyTailcatAddr = copyTailcatAddr;
window.copyToClipboard = copyToClipboard;
window.cancelContactEdit = cancelContactEdit;
window.createProject = createProject;
window.createUser = createUser;
window.deleteContact = deleteContact;
window.deleteContactMutual = deleteContactMutual;
window.showAddContactDidModal = showAddContactDidModal;
window.submitAddContactDid = submitAddContactDid;
window.showAddServerModal = showAddServerModal;
window.addServerFromLink = addServerFromLink;
window.showServerShareModal = showServerShareModal;
window.toggleServerShareOptIn = toggleServerShareOptIn;
window.generateServerShareLink = generateServerShareLink;
window.copyServerShareLink = copyServerShareLink;
window.showContactShareModal = showContactShareModal;
window.toggleContactShareOptIn = toggleContactShareOptIn;
window.generateContactLink = generateContactLink;
window.copyContactLink = copyContactLink;
window.downloadCACert = downloadCACert;
window.editContactName = editContactName;
window.forceNetworkReconnect = forceNetworkReconnect;
window.inviteToProject = inviteToProject;
window.joinProjectWithToken = joinProjectWithToken;
window.loadContacts = loadContacts;
// 23.8-05: handler del botón "Reintentar" del panel de peticiones pendientes
// (index.html usa onclick, que solo resuelve contra el scope global).
window.loadPendingInboxPanel = loadPendingInboxPanel;
window.startInboxPolling = startInboxPolling;
window.loadParkingInTransitPanel = loadParkingInTransitPanel;
window.startParkingInTransitPolling = startParkingInTransitPolling;
// 23.14-09: ventana flotante de envíos pendientes (onclick del HTML).
window.loadPendingShipments = loadPendingShipments;
window.openPendingPanel = openPendingPanel;
window.closePendingPanel = closePendingPanel;
window.openParkingPanel = openParkingPanel;
window.cancelParkingEntry = cancelParkingEntry;
window.lock = lock;
window.networkAction = networkAction;
window.onCancel = onCancel;
window.openProjectTab = openProjectTab;
window.openRemoteProjectTab = openRemoteProjectTab;
window.openRemoteProjectFolder = openRemoteProjectFolder;
window.openChangesModal = openChangesModal;
window.openRemoteChangesModal = openRemoteChangesModal;
window.refreshNetworkStatus = refreshNetworkStatus;
window.regenerateTLSCert = regenerateTLSCert;
window.saveContactName = saveContactName;
window.saveCustomTLSCerts = saveCustomTLSCerts;
window.saveLanInviteHost = saveLanInviteHost;
window.showCreateProjectModal = showCreateProjectModal;
window.showJoinProjectModal = showJoinProjectModal;
window.showNetworkStatusModal = showNetworkStatusModal;
window.showProfileModal = showProfileModal;
window.submitBulkEdit = submitBulkEdit;
window.switchTab = switchTab;
window.toggleDropdown = toggleDropdown;
window.toggleMobileUserMenu = toggleMobileUserMenu;
window.toggleTailcat = toggleTailcat;
window.setServerMode = setServerMode;
window.setSyncToastSilencedToggle = setSyncToastSilencedToggle;
window.resetInstance = resetInstance;
window.pickDataFolder = pickDataFolder;
window.saveDataFolder = saveDataFolder;
// F-UAT-07: window.toggleMoreActions removed with the Mas dropdown.
// (window.closeMoreActions died with it too — leaving the line referencing
// the deleted function threw a startup ReferenceError that aborted the
// whole exposure block below it: showShareModal, showInviteToProjectModal,
// showExclusionsWindow, …).
window.filesToggleRow = filesToggleRow;
window.filesUpload = filesUpload;
window.filesHandleUpload = filesHandleUpload;
window.filesToggleSelectAll = filesToggleSelectAll;
window.filesBulkAction = filesBulkAction;
window.filesBulkSearch = filesBulkSearch;
window.filesBulkSearchKey = filesBulkSearchKey;
window.showBulkEditModal = showBulkEditModal;
window.showExclusionsWindow = showExclusionsWindow;
window.showTrashWindow = showTrashWindow;
window.openCrownTransfer = openCrownTransfer;
window.confirmRelocate = confirmRelocate;
window.refreshShareFolderSuggestions = refreshShareFolderSuggestions;
window.addPeerAsContact = addPeerAsContact;
window.loadMembersSidebar = loadMembersSidebar;
window.showInviteToProjectModal = showInviteToProjectModal;
window.openGeneralInvite = openGeneralInvite;
window.confirmGeneralInvite = confirmGeneralInvite;
window.cancelGeneralInvite = cancelGeneralInvite;
window.lockProject = lockProject;
window.forceSyncProject = forceSyncProject;
window.deleteProject = deleteProject;
window.sendToServer = sendToServer;
window.revokeFromServer = revokeFromServer;window.closeSendToServerModal = closeSendToServerModal;
window.confirmSendToServer = confirmSendToServer;
window.showPersistentPanel = showPersistentPanel;
window.changeProjectLocation = changeProjectLocation;
window.updateProfile = updateProfile;
window.isServerContact = isServerContact;

// Handlers inline de index.html que faltaban en este bloque. Con los scripts
// cargados como `type="module"`, una funcion de ambito de modulo no queda en
// `window` por si sola: sin estas asignaciones, pulsar el elemento lanzaba
// `ReferenceError: <fn> is not defined` y no hacia nada. Ninguno de estos botones
// daba ningun error visible, solo se quedaba muerto.
// La lista completa la vigila e2e/inline-handlers.spec.ts, que falla si vuelve a
// colarse un handler inline sin export.
window.filesBulkEditKindChanged = filesBulkEditKindChanged;

// F-22.10-21: huerfanos del audit (40 inline - 38 aqui + onKeepBoth/onOverwrite,
// que ya expone su propio modulo conflict-modal.js + String, nativo). Cada nombre
// tiene definicion top-level en este modulo; sin la asignacion el onclick inline
// lanzaba ReferenceError por `type="module"`.
window.activityMarkSeen = activityMarkSeen;
window.changeRemoteLocation = changeRemoteLocation;
window.closeTab = closeTab;
window.decideAllIncoming = decideAllIncoming;
window.decideIncoming = decideIncoming;
window.deleteBackup = deleteBackup;
window.deleteUser = deleteUser;
window.downloadBackup = downloadBackup;
window.downloadIncoming = downloadIncoming;
window.filesDelete = filesDelete;
window.filesDownload = filesDownload;
window.filesNavigateTo = filesNavigateTo;
window.openProjectFolder = openProjectFolder;
window.pullRemoteChanges = pullRemoteChanges;
window.purgeTrashItem = purgeTrashItem;
window.pushRemoteChanges = pushRemoteChanges;
window.refreshProject = refreshProject;
window.rejectShare = rejectShare;
window.releaseFocusTrap = releaseFocusTrap;
window.restoreFocus = restoreFocus;
window.trapFocus = trapFocus;
window.removeRemoteProject = removeRemoteProject;
window.restoreBackup = restoreBackup;
window.restoreTrashItem = restoreTrashItem;
window.revertProjectExclusion = revertProjectExclusion;
window.showAcceptShareModal = showAcceptShareModal;
window.showBackupWindow = showBackupWindow;
window.closeBackupWindow = closeBackupWindow;
window.showConflictModal = showConflictModal;
window.showOwnerConflictModal = showOwnerConflictModal;
window.showShareModal = showShareModal;
window.unmarkPersistent = unmarkPersistent;