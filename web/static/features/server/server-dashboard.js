// D-24.10-03 (tracer): server dashboard/panel state helpers moved out of
// app.js, following the dependency-bag pattern of app-tabs.js (24.10-01) and
// app-modals.js (24.10-02). renderServerDashboardState stays pure DOM; the
// other functions read app.js-owned state (serverMode/serverModeKnown) or
// trigger app.js's loadServerDashboard, so they take an explicit dependency
// bag at call time and this module never imports app.js (no cycle). app.js
// keeps only coordination: a owner-import wiring() bag + thin delegating
// wrappers for the functions loadServerDashboard/updateServerModeUI call
// sites still use, and a direct import under its original name for the pure
// renderer. The moved bodies live only here (INV-18): no duplicate logic
// and no empty wrapper stubs. esbuild inlines this module into app.js's
// bundle, so window.* / data-action contracts are unchanged.
//
// decideJoinMode is NOT here: it was already extracted earlier to
// join-mode-check.js (imported by app.js) and is not duplicated.
//
// Threat T-24.10-03 (elevation of privilege): the operator/custodian-only
// panel gate is preserved exactly — serverPanelAllowed requires
// serverMode === true and document.body.dataset.serverMode !== 'off', and
// serverPanelForbidden is the same B7 condition app.js used before the move.
// Do not weaken either predicate when editing this module.

import { apiRaw } from '../../core/api.js';
import { escapeHtml } from '../../lib/escape.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
import { formatBytes, shortContactURL, shortContactDID } from '../../ui/render-helpers.js';
import { captureDashboardDetails, restoreDashboardDetails, hasActiveInlineEdit } from '../../ui/dashboard-state.js';
import { serverMode, serverModeKnown, lastContactsCache } from '../shell/app-state.js';
import { outgoingContactInvites, hubCapacityReason, inviteContact } from '../projects/projects-dashboard.js';
import { displayContactName } from '../users/contact-name.js';
import { renderSharedProjects, deleteContactMutual } from '../users/users-contacts.js';
import { contactStateLabel, contactTypeLabel, contactDetailStateLabel, isAcceptedContact } from './contact-state.js';
import { buildCollaboratorModel, PRESENCE_WINDOW_MS } from './connections-source.js';
import { renderCapacityWarning } from '../sync/parking-view.js';
import { pendingSharesStore } from '../sync/shares-store.js';
import { transferStore } from '../sync/transfer-panel-actions.js';
import { loadPendingInboxPanel, startInboxPolling, renderPendingSharesInConexiones, renderPendingProjectShares } from '../sync/inbox-parking.js';
import { renderConnectionPresence, setFieldErrorState } from '../ui/ui-misc-actions.js';
import { dejarDeAlojar, forzarSync, showCollaboratorLogs } from './server-actions.js';
// 24.14-06 (etapa 1b): owner imports are the defaults; an explicit deps
// object from tests still wins per-member (undefined members throw TypeError
// at the call site, preserving the WR-03 fail-fast pins that pass them).
function resolveDeps(deps) {
    return Object.assign({
        getServerMode: () => serverMode, getServerModeKnown: () => serverModeKnown,
        getOutgoingContactInvites: () => outgoingContactInvites, getLastContactsCache: () => lastContactsCache,
        getPendingSharesState: () => pendingSharesStore.state, getTransferState: () => transferStore.state,
        loadServerDashboard, api: apiRaw, escapeHtml, shortContactURL, shortContactDID, formatBytes,
        PRESENCE_WINDOW_MS, displayContactName, contactStateLabel, contactTypeLabel, contactDetailStateLabel,
        isAcceptedContact, buildCollaboratorModel, renderSharedProjects, hasActiveInlineEdit,
        captureDashboardDetails, restoreDashboardDetails, renderConnectionPresence,
        dejarDeAlojar, forzarSync, inviteContact, showCollaboratorLogs, deleteContactMutual,
        loadPendingInboxPanel, startInboxPolling, renderPendingSharesInConexiones, renderPendingProjectShares,
        hubCapacityReason, renderCapacityWarning, setFieldErrorState,
    }, deps);
}

/**
 * Paint the server-mode surfaces (badge, dashboard blocks, revert section,
 * mode toggle) from the resolved serverMode, request the management panel
 * load when it is not painted yet, and toggle client-only surfaces.
 * @param {{getServerMode?: () => boolean,
 *          loadServerDashboard?: () => void}} deps
 */
export function updateServerModeUI(deps) {
    deps = resolveDeps(deps);
    const serverMode = deps.getServerMode ? deps.getServerMode() : false;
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
        if (!mgmtLoaded && deps.loadServerDashboard) deps.loadServerDashboard();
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
    toggleClientSurfaces(deps);
}

// 23-Servidor: hide client-only surfaces when in server mode
/**
 * Hide every `[data-client-surface]` element (with aria-hidden) in server
 * mode; restore them otherwise.
 * @param {{getServerMode?: () => boolean}} deps
 */
export function toggleClientSurfaces(deps) {
    deps = resolveDeps(deps);
    const serverMode = deps.getServerMode ? deps.getServerMode() : false;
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
export function renderServerDashboardState(state, errorMessage) {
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
        errorText.textContent = errorMessage || t('server.status_load_error');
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

/**
 * B7 gate (T-24.10-03): the server panel belongs only to a custodian node.
 * `dataset.serverMode` is the truth published by syncServerMode; before the
 * role is resolved (serverModeKnown false, dataset not 'off') the panel is
 * not forbidden yet — but it is not allowed either (see serverPanelAllowed).
 * @param {{getServerMode?: () => boolean, getServerModeKnown?: () => boolean}} deps
 */
export function serverPanelForbidden(deps) {
    deps = resolveDeps(deps);
    const serverModeKnown = deps.getServerModeKnown ? deps.getServerModeKnown() : false;
    const serverMode = deps.getServerMode ? deps.getServerMode() : false;
    return document.body.dataset.serverMode === 'off' || (serverModeKnown && !serverMode);
}

/**
 * B7 gate (T-24.10-03): only a resolved custodian (serverMode === true,
 * dataset not 'off') may see the panel. A non-operator/non-custodian node
 * never satisfies this — the panel stays hidden and its data is not loaded.
 * @param {{getServerMode?: () => boolean}} deps
 */
export function serverPanelAllowed(deps) {
    deps = resolveDeps(deps);
    const serverMode = deps.getServerMode ? deps.getServerMode() : false;
    return serverMode === true && document.body.dataset.serverMode !== 'off';
}

// ---------------------------------------------------------------------------
// 24.11-01: dashboard data loading + connection blocks, moved VERBATIM from
// app.js (loadServerDashboard, loadServerDataFolder, renderConnectionBlocks,
// renderConnectionBlocksState) behind the dependency bag. app.js keeps only
// 1-line delegating wrappers over owner-import wiring() (INV-18: no duplicate
// bodies). Rules carried over from 24.10 review:
// - WR-01: every piece of mutable app.js state (serverMode, serverModeKnown,
//   outgoing invites, contacts cache, pending-shares state, transfer state)
//   enters through LIVE getters (getX: () => x), never by value - a runtime
//   mode flip must be seen on the next call.
// - WR-03: required deps FAIL FAST with TypeError before any DOM mutation or
//   fetch; a partial bag can no longer repaint half the panel then throw.
// The in-flight flags and the pill slots lived only inside the moved bodies,
// so they move with them as module state. The operator gate above is composed
// INSIDE loadServerDashboard exactly as before (gate -> fetch -> render states).

let serverDashboardLoading = false;
let serverDashboardPending = false;
let pillTransferSlots = [];

/** Test hygiene only: clear the moved in-flight flags and pill registrations. */
export function _resetServerDashboardForTests() {
    serverDashboardLoading = false;
    serverDashboardPending = false;
    pillTransferSlots = [];
}


const LOAD_SERVER_DASHBOARD_DEPS = [
    'getServerMode', 'getServerModeKnown', 'getOutgoingContactInvites',
    'getLastContactsCache', 'getPendingSharesState', 'getTransferState',
    'api', 'escapeHtml', 'shortContactURL', 'shortContactDID', 'formatBytes',
    'displayContactName', 'contactStateLabel', 'contactTypeLabel',
    'contactDetailStateLabel', 'isAcceptedContact', 'buildCollaboratorModel',
    'renderSharedProjects', 'hasActiveInlineEdit', 'captureDashboardDetails',
    'restoreDashboardDetails', 'renderConnectionPresence',
    'dejarDeAlojar', 'forzarSync', 'inviteContact', 'showCollaboratorLogs',
    'deleteContactMutual', 'loadPendingInboxPanel', 'startInboxPolling',
    'renderPendingSharesInConexiones', 'renderPendingProjectShares',
];

// 23.2: data folder pill (server mode)
export async function loadServerDataFolder(deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['api', 'formatBytes', 'escapeHtml', 'hubCapacityReason', 'renderCapacityWarning', 'setFieldErrorState']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-dashboard] missing required dep: ' + key);
        }
    }
    try {
        const resp = await deps.api('/api/server/data-folder');
        if (!resp || !resp.ok) return;
        const d = await resp.json();
        const input = document.getElementById('data-folder-path');
        if (input && d.path) { input.value = d.path; input.title = d.path; }
        const usage = document.getElementById('data-folder-usage');
        if (usage) {
            const total = d.total_bytes || 0;
            const used = total > 0 ? Math.max(0, total - (d.free_bytes || 0)) : 0;
            usage.textContent = `Uso: ${deps.formatBytes(used)} de ${deps.formatBytes(total)}`;
        }
        // D-13: reuse the existing «Carpeta de datos» block for the hub reason;
        // no new modal and no invented uptime. renderCapacityWarning escapes it.
        const capacityEl = document.getElementById('data-folder-capacity');
        if (capacityEl) {
            const capacityInfo = {
                capacity_warning: d.capacity_warning === true || d.can_host === false,
                can_host: d.can_host,
                message: deps.hubCapacityReason(d),
            };
            const warningHtml = deps.renderCapacityWarning(capacityInfo, deps.escapeHtml);
            capacityEl.innerHTML = warningHtml;
            capacityEl.classList.toggle('u-js-hidden', !warningHtml);
        }
        const msgs = [];
        if (d.writable === false) msgs.push(t('server.path_not_writable'));
        const threshold = 1 * 1024 * 1024 * 1024;
        if (d.free_bytes > 0 && d.free_bytes < threshold) msgs.push(t('server.low_free_space'));
        if (d.is_unc) msgs.push(t('server.unc_warning'));
        // Only a real backend warning marks the field invalid; the ARIA state is
        // cleared again when the folder reports no problems.
        deps.setFieldErrorState('data-folder-path', 'data-folder-error', msgs.length ? msgs.join(' · ') : '');
    } catch (e) { console.error('[loadServerDataFolder]', e); }
}
// 22.11-04 (D-02): per-pill inline connection state — the persistent twin of
// the toast, moved inside each dashboard pill. One presence + progress slot
// per pill (remote pills keyed `remote-<id>`, owner pills `owner-<id>`); the
// second subscriber of the same shared transfer state, so toast and pills
// can't disagree. No fetch, no timer here — transferStore owns the only poll.
export function renderConnectionBlocks(remoteProjects, deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['getTransferState', 'renderConnectionPresence', 'formatBytes']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-dashboard] missing required dep: ' + key);
        }
    }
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
            if (rp) deps.renderConnectionPresence(rp);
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
            if (rp) deps.renderConnectionPresence(rp);
            pillTransferSlots.push({ lineId: `conn-progress-remote-${id}`, barId: `conn-bar-remote-${id}`, storeKey: String(id) });
        } else if (role === 'owner') {
            const id = card.getAttribute('data-project-id');
            paintOwnerPillSlot(id);
            pillTransferSlots.push({ lineId: `conn-progress-owner-${id}`, barId: `conn-bar-owner-${id}`, storeKey: null });
        }
    });
    renderConnectionBlocksState(deps.getTransferState(), deps);
}

// Owner pill slot: neutral state only, painted via DOM properties (never
// innerHTML). No presence is invented — local projects need no connection.
function paintOwnerPillSlot(id) {
    const el = document.getElementById(`conn-presence-owner-${id}`);
    if (!el) return;
    // 25.6-gap: "Local" badge removed (redundant, owner request). Keep slot neutral.
    el.textContent = '';
    el.title = '';
    el.removeAttribute('aria-label');
}

// Block subscriber: re-renders every pill's progress line from the shared
// state. It never fetches.
export function renderConnectionBlocksState(state, deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['formatBytes']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-dashboard] missing required dep: ' + key);
        }
    }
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
                `${dirIcon}${isPush ? t('server.transfer_sending') : t('server.transfer_receiving')}${via}` +
                (pct !== null ? ` · ${pct}%` : '') +
                (hasBytes ? ` · ${deps.formatBytes(bytes)}` + (st.total > 0 ? ` / ${deps.formatBytes(st.total)}` : '') : ' · ' + t('server.starting'));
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
            line.textContent = t('server.no_activity_idle');
            line.dataset.direction = '';
            if (fill) {
                fill.classList.remove('indeterminate', 'is-push', 'is-pull');
                if (fill.classList.contains('progress-ring')) { fill.style.setProperty('--progress', '0%'); }
                else { fill.style.width = '0%'; }
            }
        }
    });
}
// 23-Servidor: populate the server-mode dashboard (projects, contacts, integrity)
export async function loadServerDashboard(deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['getServerMode', 'getServerModeKnown', 'getOutgoingContactInvites', 'getLastContactsCache', 'getPendingSharesState', 'getTransferState', 'api', 'escapeHtml', 'shortContactURL', 'shortContactDID', 'formatBytes', 'displayContactName', 'contactStateLabel', 'contactTypeLabel', 'contactDetailStateLabel', 'isAcceptedContact', 'buildCollaboratorModel', 'renderSharedProjects', 'hasActiveInlineEdit', 'captureDashboardDetails', 'restoreDashboardDetails', 'renderConnectionPresence', 'dejarDeAlojar', 'forzarSync', 'inviteContact', 'showCollaboratorLogs']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-dashboard] missing required dep: ' + key);
        }
    }
    if (typeof deps.PRESENCE_WINDOW_MS !== 'number') {
        throw new TypeError('[server-dashboard] missing required dep: PRESENCE_WINDOW_MS');
    }
    // B7: gate de modelo, no de estilo. En un nodo no-servidor el bloque se
    // fuerza oculto y no se encola ningún repintado posterior.
    if (serverPanelForbidden(deps)) {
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
        if (mgmt && serverPanelAllowed(deps)) mgmt.classList.remove('hidden');
        renderServerDashboardState('loading');

        const [rpRes, integrityRes] = await Promise.all([
            deps.api('/api/remote-projects'),
            deps.api('/api/db/integrity'),
        ]);
        const remoteProjects = (rpRes && rpRes.ok) ? (await rpRes.json().catch(() => []) || []) : [];
        // Filter out revoked_at rows so dejarDeAlojar'd projects do not linger as ghosts.
        const activeRemoteProjects = (remoteProjects || []).filter(rp => !rp.revoked_at);
        // 23.19-fix (owner): show the effective rules on the custodian so a
        // failed offline pull can be diagnosed without opening the DB. Same
        // endpoint the project window uses; no new surface (INV-18).
        const integrity = (integrityRes && integrityRes.ok) ? (await integrityRes.json().catch(() => null)) : null;
        if (projectsEl) {
            if (activeRemoteProjects.length === 0) {
                projectsEl.innerHTML = '';
            } else {
                projectsEl.innerHTML = activeRemoteProjects.map(p => {
                    const name = deps.escapeHtml(p.name || p.project_name || '');
                    const memberCount = p.member_count || 0;
                    // D-23.5-02: presencia derivada del tráfico (no latidos).
                    const pLastSeen = p.last_seen_at ? Date.parse(p.last_seen_at) : NaN;
                    const pReachable = !Number.isNaN(pLastSeen) && (Date.now() - pLastSeen) <= deps.PRESENCE_WINDOW_MS;
                    const lastSeenText = p.last_seen_at ? new Date(p.last_seen_at).toLocaleString(getLocale()) : '—';
                    const detailsHtml = `
                        <details style="margin-top:6px;">
                            <summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Información del proyecto</summary>
                            <div style="margin-top:4px;font-size:var(--fs-xs);color:var(--text-secondary);display:grid;gap:2px;">
                                    ${p.project_id != null ? `<div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('server.project_id_label'))}:</span> ${deps.escapeHtml(String(p.project_id))}</div>` : ''}
                                <div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('server.members_label'))}:</span> ${deps.escapeHtml(String(memberCount))}</div>
                                <div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('server.last_signal_label'))}:</span> ${deps.escapeHtml(lastSeenText)}</div>
                                ${p.server_url ? `<div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('server.server_url_label'))}:</span> <code title="${deps.escapeHtml(String(p.server_url))}">${deps.escapeHtml(deps.shortContactURL(String(p.server_url)))}</code></div>` : ''}
                                ${p.tailcat_addr ? `<div><span class="label" style="color:var(--text);font-weight:600;">Tailcat:</span> <code title="${deps.escapeHtml(String(p.tailcat_addr))}">${deps.escapeHtml(deps.shortContactURL(String(p.tailcat_addr)))}</code></div>` : ''}
                                <div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('common.status'))}:</span> ${pReachable ? deps.escapeHtml(t('server.reachable')) : deps.escapeHtml(t('server.no_recent_signal'))}</div>
                                ${p.has_files === false ? `<div class="text-warning text-xs">${deps.escapeHtml(t('server.no_custodian_copy_owner_must_deliver'))}</div>` : ''}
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
                                <button class="btn btn-primary btn-icon dash-icon-btn project-forzar-btn" data-remote-id="${p.id}" ${pReachable ? '' : 'disabled'} title="${t('server.force_sync')}" aria-label="${t('server.force_sync')}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/></svg></button>
                                <span class="dash-action-sep" aria-hidden="true"></span>
                                <button class="btn btn-danger btn-icon dash-icon-btn project-dejar-btn" data-remote-id="${p.id}" data-global-id="${p.global_project_id ? deps.escapeHtml(String(p.global_project_id)) : ''}" title="${t('server.stop_hosting')}" aria-label="${t('server.stop_hosting')}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M6 6l1 13h10l1-13"/></svg></button>
                            </div>
                        </div>
                        ${detailsHtml}
                    </div>`;
                }).join('');
                // Wire per-project action buttons (D-23.5-04/07).
                projectsEl.querySelectorAll('.project-dejar-btn').forEach(btn => {
                    btn.addEventListener('click', () => deps.dejarDeAlojar(btn.dataset.globalId || parseInt(btn.dataset.remoteId, 10)));
                });
                projectsEl.querySelectorAll('.project-forzar-btn').forEach(btn => {
                    btn.addEventListener('click', () => {
                        const rid = parseInt(btn.dataset.remoteId, 10);
                        if (!btn.disabled) deps.forzarSync(rid);
                    });
                });
            }
        }
        if (statProjects) statProjects.textContent = activeRemoteProjects.length;
        // 23.4-04 (D-6.1): Fetch full contacts (including server contacts with server_url) for mutual delete
        let serverContacts = [];
        try {
            const contactsResp = await deps.api('/api/contacts/');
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
        await Promise.all((serverContacts || []).filter(c => c && deps.isAcceptedContact(c)).map(async contact => {
            try {
                const response = await deps.api('/api/contacts/' + contact.id + '/shared-projects');
                if (response.ok) serverSharedByContact.set(contact.id, await response.json());
            } catch (e) { /* one failing contact must not sink the column */ }
        }));
        // D-09: the model groups by unique identity (tailcat/DID) and
        // aggregates hostedCount — never by server_url.
        const modeledCollaborators = deps.buildCollaboratorModel(serverContacts, activeRemoteProjects, now, deps.PRESENCE_WINDOW_MS, serverSharedByContact);
        // D-11: a pending contact is neither a member nor an owner. The model
        // skips pending matches already; this gate keeps an unresolved peer
        // from turning into an "owner" card if it later maps to a pending row.
        const collaborators = modeledCollaborators.filter(col => {
            if (!col.contactId) return true;
            const contact = (serverContacts || []).find(c => c && c.id === col.contactId);
            return !contact || deps.isAcceptedContact(contact);
        });
        if (contactsEl) {
            const hostedContactIds = new Set(collaborators.map(col => col.contactId).filter(id => id));
            // 23.17.1 (bug 1): esta lista incluye también solicitudes aún no
            // aceptadas; el nombre de la variable no debe afirmar lo contrario.
            const userContacts = serverContacts.filter(c => c && !hostedContactIds.has(c.id) && (c.kind || 'user') !== 'server');
            const collaboratorHtml = collaborators.map(col => {
                // Never fall back to the peer URL as a "name": the address has
                // its own labelled row. An unknown peer stays unnamed.
                const displayName = col.displayName || t('server.collaborator_unnamed');
                const presenceLabel = col.presence.state === 'alcanzable'
                    ? t('server.reachable')
                    : col.presence.state === 'sin-senal'
                        ? t('server.no_signal')
                        : t('server.never');
                const lastSync = col.presence.lastSeen
                    ? col.presence.lastSeen.toLocaleString(getLocale())
                    : '—';
                const contactId = col.contactId || 0;
                const inviteSent = deps.getOutgoingContactInvites().has(contactId);
                // Look up the collaborator's local user_id for the activity drawer.
                const collabContact = (deps.getLastContactsCache() || []).find(c => c.id === contactId);
                const collabUserId = collabContact ? collabContact.remote_user_id : 0;
                // Collaborator rows are hosted peers by construction,
                // so Invitar/Compartir is disabled for them (symptom 7).
                const isServerPeer = true;
                const deleteBtn = contactId
                    ? `<button class="btn btn-danger btn-icon dash-icon-btn contact-delete-btn" data-contact-id="${contactId}" title="${deps.escapeHtml(t('server.remove_collaborator'))}" aria-label="${deps.escapeHtml(t('server.remove_collaborator'))}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M6 6l1 13h10l1-13"/></svg></button>`
                    : '';
                // 261215-u5o (INV-13): the logs drawer queries activity by local
                // user_id only, so the button exists only with a remote_user_id.
                const logsBtn = collabUserId
                    ? `<button class="btn btn-secondary btn-icon dash-icon-btn contact-logs-btn" data-contact-id="${contactId}" data-user-id="${collabUserId}" title="Ver registros" aria-label="Ver registros"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/></svg></button>`
                    : '';
                const actionsSep = (logsBtn && deleteBtn)
                    ? `<span class="dash-action-sep" aria-hidden="true"></span>`
                    : '';
                const details = `
                    <details style="margin-top:6px;">
                        <summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Información del contacto</summary>
                        <div style="margin-top:4px;font-size:var(--fs-xs);color:var(--text-secondary);display:grid;gap:2px;">
                            <div><span class="label" style="color:var(--text);font-weight:600;">Nombre:</span> ${deps.escapeHtml(displayName)}</div>
                            ${collabContact && collabContact.did ? `<div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('server.identity_label'))}:</span> <code title="${deps.escapeHtml(collabContact.did)}">${deps.escapeHtml(deps.shortContactDID(collabContact.did))}</code></div>` : ''}
                            ${collabContact && collabContact.server_url ? `<div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('common.server'))}:</span> <code title="${deps.escapeHtml(collabContact.server_url)}">${deps.escapeHtml(deps.shortContactURL(collabContact.server_url))}</code></div>` : ''}
                            ${collabContact && collabContact.tailcat_addr ? `<div><span class="label" style="color:var(--text);font-weight:600;">Tailcat:</span> <code title="${deps.escapeHtml(collabContact.tailcat_addr)}">${deps.escapeHtml(deps.shortContactURL(collabContact.tailcat_addr))}</code></div>` : ''}
                            <div><span class="label" style="color:var(--text);font-weight:600;">Proyectos alojados:</span> ${col.hostedCount}</div>
                            <div><span class="label" style="color:var(--text);font-weight:600;">Presencia:</span> ${deps.escapeHtml(presenceLabel)}</div>
                            <div><span class="label" style="color:var(--text);font-weight:600;">Última sincronización:</span> ${deps.escapeHtml(lastSync)}</div>
                            ${collabContact ? `<div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('common.status'))}:</span> ${collabContact.verified_at ? deps.escapeHtml(t('server.verified')) : deps.escapeHtml(t('server.unverified'))}</div>` : ''}
                        </div>
                        ${deps.renderSharedProjects(serverSharedByContact.get(contactId) || {}, collabContact || { kind: 'server' })}
                    </details>`;
                return `
                    <div class="contact-card collab-row" data-contact-id="${contactId}" data-peer-key="${deps.escapeHtml(col.peerKey)}">
                        <div class="dash-card-head contact-header" style="margin-bottom:0;">
                            <div class="dash-card-head-main">
                                <div class="dash-card-identity">
                                    <span class="collab-name dash-card-name" style="font-weight:600;" title="${deps.escapeHtml(displayName)}">${deps.escapeHtml(displayName)}</span>
                                    <span class="badge badge-secondary dash-role-badge" title="${t('server.hosted_projects_authority')}">Propietario</span>
                                </div>
                                <div class="dash-card-status">
                                    <span class="collab-count">${col.hostedCount} proyectos</span>
                                    <span class="collab-presence" title="${deps.escapeHtml(lastSync)}">${presenceLabel}</span>
                                </div>
                            </div>
                            <div class="dash-card-actions">
                                ${logsBtn}${actionsSep}${deleteBtn}
                            </div>
                        </div>
                        ${details}
                    </div>
                `;
            }).join('');
            const usersHtml = userContacts.map(c => {
                const name = deps.displayContactName(c);
                // 23.17.1 (bug 1): el estado sale de verified_at (ack del
                // backend), nunca de la existencia de la fila local.
                const state = deps.contactStateLabel(c);
                const addr = c.server_url ? deps.shortContactURL(c.server_url) : (c.tailcat_addr ? deps.shortContactURL(c.tailcat_addr) : '');
                const details = `
                    <details style="margin-top:6px;">
                        <summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Información del contacto</summary>
                        <div style="margin-top:4px;font-size:var(--fs-xs);color:var(--text-secondary);display:grid;gap:2px;">
                            <div><span class="label" style="color:var(--text);font-weight:600;">Nombre:</span> ${deps.escapeHtml(name)}</div>
                            <div><span class="label" style="color:var(--text);font-weight:600;">Tipo:</span> ${deps.contactTypeLabel(c)}</div>
                            ${c.did ? `<div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('server.identity_label'))}:</span> <code title="${deps.escapeHtml(c.did)}">${deps.escapeHtml(deps.shortContactDID(c.did))}</code></div>` : ''}
                            ${c.server_url ? `<div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('common.server'))}:</span> <code title="${deps.escapeHtml(c.server_url)}">${deps.escapeHtml(deps.shortContactURL(c.server_url))}</code></div>` : ''}
                            ${c.tailcat_addr ? `<div><span class="label" style="color:var(--text);font-weight:600;">Tailcat:</span> <code title="${deps.escapeHtml(c.tailcat_addr)}">${deps.escapeHtml(deps.shortContactURL(c.tailcat_addr))}</code></div>` : ''}
                            ${c.last_seen ? `<div><span class="label" style="color:var(--text);font-weight:600;">${deps.escapeHtml(t('server.last_activity_label'))}:</span> ${deps.escapeHtml(new Date(c.last_seen).toLocaleString(getLocale()))}</div>` : ''}
                            <div><span class="label" style="color:var(--text);font-weight:600;">Estado:</span> ${deps.contactDetailStateLabel(c)}</div>
                        </div>
                    </details>`;
                return `
                    <div class="contact-card collab-row" data-contact-id="${c.id}">
                        <div class="dash-card-head contact-header" style="margin-bottom:0;">
                            <div class="dash-card-head-main">
                                <div class="dash-card-identity">
                                    <span class="collab-name dash-card-name" style="font-weight:600;" title="${deps.escapeHtml(name)}">${deps.escapeHtml(name)}</span>
                                    <span class="badge badge-secondary dash-role-badge">Usuario</span>
                                </div>
                                <div class="dash-card-status">
                                    <span class="collab-presence">${state}</span>
                                    ${addr ? `<span class="collab-last-sync" title="${deps.escapeHtml(addr)}">${deps.escapeHtml(addr)}</span>` : ''}
                                </div>
                            </div>
                            <div class="dash-card-actions">
                                <span class="dash-action-sep" aria-hidden="true"></span>
                                <button class="btn btn-danger btn-icon dash-icon-btn contact-delete-btn" data-contact-id="${c.id}" title="${t('server.delete_user_from_server')}" aria-label="${t('server.delete_user')}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M6 6l1 13h10l1-13"/></svg></button>
                            </div>
                        </div>
                        ${details}
                    </div>
                `;
            }).join('');
            // 23.17-P5: the server dashboard repaints every 10s. Keep an
            // in-progress inline rename (focus + typed value) and open details
            // panels alive across that repaint instead of wiping the DOM.
            if (!deps.hasActiveInlineEdit(contactsEl)) {
                const contactDetails = deps.captureDashboardDetails(contactsEl);
                contactsEl.innerHTML = collaboratorHtml + usersHtml;
                deps.restoreDashboardDetails(contactsEl, contactDetails);
                // Wire Invitar buttons for collaborator rows (D-23.5-08).
                contactsEl.querySelectorAll('.contact-invite-btn').forEach(btn => {
                    btn.addEventListener('click', () => {
                        const cid = btn.dataset.contactId;
                        if (cid) deps.inviteContact(parseInt(cid, 10));
                    });
                });
                // Wire Logs buttons for collaborator rows (D-23.5-06).
                contactsEl.querySelectorAll('.contact-logs-btn').forEach(btn => {
                    btn.addEventListener('click', () => {
                        const uid = parseInt(btn.dataset.userId, 10);
                        if (uid) deps.showCollaboratorLogs(uid);
                    });
                });
                // 23.10: remove an accepted user (and stop hosting their projects).
                contactsEl.querySelectorAll('.contact-delete-btn').forEach(btn => {
                    btn.addEventListener('click', () => {
                        const cid = parseInt(btn.dataset.contactId, 10);
                        if (cid) deps.deleteContactMutual(cid);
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
                    return `<div>${deps.escapeHtml(desc)}</div>`;
                }).join('');
            }
            integrityEl.classList.remove('u-js-hidden'); integrityEl.style.display = '';
        }

        if (placeholder) {
            placeholder.style.display = (activeRemoteProjects.length === 0 && serverContacts.length === 0) ? '' : 'none';
        }
        renderServerDashboardState('ready');
        // 23.8-05: panel "Peticiones pendientes" + polling de 30s (badge/panel).
        deps.loadPendingInboxPanel();
        deps.startInboxPolling();
        // D-05: render connection blocks for remote projects (progress pastilla slots)
        renderConnectionBlocks(activeRemoteProjects, deps);
        // D-04: render pending shares as mixed contact rows in Conexiones
        deps.renderPendingSharesInConexiones(deps.getPendingSharesState());
        deps.renderPendingProjectShares(deps.getPendingSharesState());
        loadServerDataFolder(deps);
    } catch (e) {
        console.error('[loadServerDashboard] Error:', e);
        renderServerDashboardState('error', t('server.status_load_error_detail', { detail: e && e.message ? ` (${e.message})` : '' }));
    } finally {
        serverDashboardLoading = false;
        // B7: si el rol cambió a no-servidor mientras volaban los fetch, el
        // repintado queda prohibido y el bloque se oculta otra vez.
        const lateMgmt = document.getElementById('dashboard-server-mgmt');
        if (serverPanelForbidden(deps) && lateMgmt) lateMgmt.classList.add('hidden');
        if (serverDashboardPending) {
            serverDashboardPending = false;
            // Repintar con los datos ya disponibles: la conexión nueva no
            // queda a medias esperando a que el usuario recargue la página.
            // El gate de arriba decide si este reintento es legal (B7).
            if (!serverPanelForbidden(deps)) loadServerDashboard(deps).catch(() => {});
        }
    }
}
