// 22.8-02 R4: la confirmación en dos pasos de la que dependen también el
// borrado de contacto y "Transferir la corona" del Sentenciador.
import { confirmDangerous } from './ui/confirm.js';
import { captureDashboardDetails, restoreDashboardDetails, hasActiveInlineEdit } from './ui/dashboard-state.js';
import { contactsApi, syncApi, apiRaw } from './core/api.js';
import { decodeJoinToken, extractJoinToken } from './core/join-utils.js';
import { emitIncomingChanges } from './core/events.js';
// 23.17.1 Nyquist GAP-01 (INV-12): the single clipboard copier now lives in a
// shared module so feature bundles cannot grow a second, dishonest one.
import { copyToClipboard } from './core/clipboard.js';
import { submitDidContact } from './features/users/did_dialog.js';
// 22.12-04 (tracer, D-03 retargeted): the pending-shares singleton lives in
// its own pure module so the deep-compare publish gate is vitest-coverable;
// esbuild inlines it into this bundle (no second singleton at runtime).
import { pendingSharesStore } from './features/sync/shares-store.js';
import { showSyncCompletedToast, setServerMode as setSyncToastServerMode, setSyncToastSilenced } from './features/sync/sync-toast.js';
// 24.14-05 (D-24.14-06): transfer actions take no injected bag any more;
// transfer-actions.js imports its owners directly (core apiRaw, panel
// store/render, parking labels, projects/inbox loaders). The shell keeps
// only the single cancelParkingEntry delegation its staying callers use.
import {
    cancelParkingEntry,
} from './features/sync/transfer-actions.js';
// 24.14-05: transfer panel render/store/actions live in
// transfer-panel-actions.js; the shell imports back only what staying
// code coordinates with (store + aborts for the close guard, bowl
// helpers for the inbox/server bags, boot seed, join-flow tracking).
import {
    transferStore, transferAborts, renderTransferPanelState,
    renderTransferToastState, seedTransferPollingFromRemoteProjects,
    trackBackgroundSync, humanSize, onCancel, initTransferActions,
} from './features/sync/transfer-panel-actions.js';
// 24.14-05: close guard (beforeunload/pagehide + synchronous abort) lives
// in close-guard.js; the shell installs it beside the other feature inits
// and doRelocate asks through requestAppClose with import defaults.
import {
    CLOSE_GUARD_MESSAGE, requestAppClose, installCloseGuard,
} from './features/sync/close-guard.js';

import { parseSilencedResponse, buildSilencedBody, mergeSilencedState } from './features/sync/sync-toast-setting.js';
// 23.19-08 (D-07/D-08): el ámbito del filtro se ajusta en la configuración del
// Nodo ya existente; módulo puro testado, esbuild lo inlinea en este bundle.
import { extensionRulesControlHtml, createExtensionRulesController } from './features/projects/extension-rules-settings.js';
import { isCancellableParkingEntry, renderCancelButton, getParkingSourceLabel, getParkingSourceBadge, getParkingStateLabel, renderCapacityWarning, CAPACITY_WARNING_TEXT, getWorkspaceCopyLabel, renderWorkspaceCopiaRow, membershipPendingSummary, membershipPendingLinkHtml } from './features/sync/parking-view.js';
import { decideJoinMode } from './features/server/join-mode-check.js';
// 22.12-review (BL-02/BL-03): pure DOM-free escapers for sinks covered by
// vitest; esbuild inlines this module into the bundle like shares-store.
import { escapeText, escapeAttr, escapeHtml } from './lib/escape.js';
// D-24.8-03 (wave 5): toast logic lives in ui/toast.js. esbuild inlines it
// into this bundle; window.showToast below repoints to the imported function.
import { showToast } from './ui/toast.js';
// D-24.8-06 (wave 1): modal/dropdown/FAB block extracted to modal-dropdown.js.
// Imported functions are re-exposed on window.* so HTML onclick handlers keep
// working (esbuild inlines both into the same bundle).
import {
	trapFocus,
	releaseFocusTrap,
	restoreFocus,
	closeModalFromElement,
	closeModal,
	toggleDropdown,
	setupDropdowns,
	syncMenuConnectionState,
	closeDropdown,
} from './ui/modal-dropdown.js';
// 24.14-02: shared render helpers + async dialogs live in ui/ (imported, no
// second copy here); files.js imports the same modules directly.
import { formatBytes, renderEmptyState, renderSkeletonTable, renderSkeletonCards, renderSkeletonList, formatLastChecked, shortContactDID, shortContactURL } from './ui/render-helpers.js';
import { ConfirmationModal, PromptModal } from './ui/dialogs.js';
window.trapFocus = trapFocus;
window.releaseFocusTrap = releaseFocusTrap;
window.restoreFocus = restoreFocus;
window.closeModalFromElement = closeModalFromElement;
window.closeModal = closeModal;
window.toggleDropdown = toggleDropdown;
window.setupDropdowns = setupDropdowns;
window.syncMenuConnectionState = syncMenuConnectionState;
window.closeDropdown = closeDropdown;
// 23.9: contacto y proyecto comparten fila durable pero van a columnas
// distintas del dashboard (Conexiones vs Proyectos). La clasificación vive en
// un módulo puro y testado; esbuild lo inlinea en este bundle.
import { outgoingRequestForDid, outgoingStatusChanges } from './features/sync/pending-invites.js';
// D-24.9-01/08 (tracer, wave 1): the inbox/parking block is imported from its
// own module. app.js keeps coordination only (deps bag + thin wrappers below).
// No import cycle: the module never imports app.js; esbuild inlines both.
import {
    inboxEntryValue as _inboxEntryValue,
    formatInboxTimestamp as _formatInboxTimestamp,
    formatParkingTime as _formatParkingTime,
    DEFERRED_PARKING_KIND_LABELS as _DEFERRED_PARKING_KIND_LABELS,
    normalizeParkingKind as _normalizeParkingKind,
    renderPendingInboxEntries,
    loadPendingInboxPanel,
    startInboxPolling,
    renderParkingEntry as _renderParkingEntry,
    setPendingShipmentsSummary as _setPendingShipmentsSummary,
    fetchPendingShipmentSource as _fetchPendingShipmentSource,
    normalizeInboxShipment as _normalizeInboxShipment,
    pendingShipmentKey as _pendingShipmentKey,
    dedupePendingShipments as _dedupePendingShipments,
    loadPendingShipments,
    loadParkingInTransitPanel,
    refreshPendingState,
    startParkingInTransitPolling,
    openPendingPanel,
    closePendingPanel,
    handlePendingPanelClose,
    openParkingPanel,
    matchShareToContact as _matchShareToContact,
    renderPendingSharesInConexiones as _renderPendingSharesInConexiones,
    renderPendingProjectShares as _renderPendingProjectShares,
    refreshInboxBadge,
} from './features/sync/inbox-parking.js';
// D-24.10-01 (tracer): project tabs + navigation extracted to app-tabs.js.
// 24.14-03: app.js imports the live tab-state bindings
// (openTabs/activeTabId/tabStates) plus switchTab/loadTabs directly — the
// tab bodies own their deps now, so no delegating wrapper remains here.
import {
    openTabs, activeTabId, tabStates,
    switchTab, loadTabs,
} from './features/ui/app-tabs.js';
// 24.14-02: bundle-shared state (currentProject/filesCurrentPath) and the
// files domain live outside the shell; app.js imports bodies, never the
// reverse (no cycle, no deps bag rebuilt for the moved state).
import { currentProject, filesCurrentPath, setCurrentProject, setFilesCurrentPath, currentUser, serverMode, serverModeKnown, dashboardProjectsCache, lastContactsCache, lastConnectionsCache, setCurrentUser, setServerModeState, setServerModeKnownState, setLastContactsCache, setLastConnectionsCache } from './features/shell/app-state.js';
import { setupFileExplorer, filesLoadDir } from './features/files/files.js';
import { initFilesActions } from './features/files/files-actions.js';
import { initSyncActions, loadIncomingShares, acceptShare, rejectShare, pollAcceptPullProgress, resolveOwnerConflict, changeRemoteLocation, downloadIncoming, removeRemoteProject, showAcceptShareModal } from './features/sync/sync-actions.js';
import { initMembersTrash } from './features/sync/members-trash.js';
import { initServerActions } from './features/server/server-actions.js';
import { initUiMiscActions, loadIdentityCard, loadAcercaDe, mountAppExtensionRulesSetting } from './features/ui/ui-misc-actions.js';
// 24.14-03: projects/tabs/dashboard bodies live in projects-dashboard.js;
// the shell imports the few it still coordinates with (dashboard reloads,
// members sidebar, capability helpers for the server bags) — never the
// reverse. State crosses through app-state.js live bindings above.
import {
    loadDashboard, loadMembersSidebar, loadRemoteProjects, outgoingContactInvites,
    dispatchOpenChanges, isOwnedByMe, hubCapacityReason, hubAdmissionCapabilities,
    isProjectLockedState, resetInviteKnownMember, browsePickerState,
    markBrowsePath, refreshBrowseSuggestions, inviteContact,
    updateActivityBadge,
} from './features/projects/projects-dashboard.js';
import { initProjectsActions } from './features/projects/projects-actions.js';
// 24.14-04: network/readiness/TLS bodies + pollers (with their handles)
// live in network-polling.js; the shell imports the starters it invokes at
// boot step 12 and the loaders it coordinates with — never the reverse.
import { loadNetwork, loadUnifiedStatus, startReadinessPolling, startNetworkStatusPolling, startDashboardPolling } from './features/network/network-polling.js';
import { initNetworkActions } from './features/network/network-actions.js';
// D-24.10-02: profile modal + mobile user menu + dialog-close helpers live in
// app-modals.js. Pure DOM helpers are imported under their original names;
// the stateful one (showProfileModal) arrives _-prefixed and is exposed
// through the owner-import wiring() wrapper further down. updateUserDisplay lived
// here until 24.10-04 relocated it to auth-session.js (single home).
// handleDialogBackdropClick/handleMobileUserMenuClose/getCurrentUserName
// have no app.js caller and live only in the module (INV-18).
// D-24.10-05 (gap G-01): the project/remote modals live here too —
// showCreateProjectModal, markProjectStorageExists (pure, original name),
// showInviteToProjectModal, showServerShareModal, renderInviteLinkModal
// and the RemotePurgeModal object arrive _-prefixed and are exposed through
// the owner-import wiring() wrappers further down. setupProjectStoragePicker has
// no wrapper: its only caller (showCreateProjectModal) moved with it, so
// it lives only in the module (INV-18).
import {
    bindDialogClose,
    toggleMobileUserMenu,
    closeMobileUserMenu,
    showProfileModal,
    showCreateProjectModal,
    markProjectStorageExists,
    showInviteToProjectModal,
    showServerShareModal,
    renderInviteLinkModal,
    RemotePurgeModal,
} from './features/ui/app-modals.js';
// 24.14-04: auth/session bodies live in auth-session.js — checkAuth and
// updateUserDisplay are imported under their original names (lock/logout
// are module-internal there now; the shell no longer delegates through bags).
import { checkAuth, updateUserDisplay } from './features/auth/auth-session.js';
// 24.14-04: contacts/users bodies live in users-contacts.js; the shell
// imports the loaders it coordinates with (bags/listeners) — never the reverse.
import { loadContacts, renderSharedProjects, deleteContactMutual } from './features/users/users-contacts.js';
import { initUsersActions } from './features/users/users-actions.js';
export { parseContactLink } from './features/users/contact-link.js';
// D-24.10-03: server dashboard/panel helpers live in server-dashboard.js.
// renderServerDashboardState is pure DOM and imported under its original
// name; the stateful ones arrive _-prefixed and are exposed through the
// owner-import wiring() wrappers further down. toggleClientSurfaces has no
// app.js caller (only updateServerModeUI's body called it, now in the
// module) and lives only there (INV-18). decideJoinMode was already in
// join-mode-check.js and is not duplicated here.
import {
    renderServerDashboardState,
    updateServerModeUI,
    serverPanelForbidden,
    serverPanelAllowed,
    loadServerDashboard,
    loadServerDataFolder,
    renderConnectionBlocks,
    renderConnectionBlocksState,
} from './features/server/server-dashboard.js';
// 24.11-02: server mode plumbing + add-server-by-link live in
// server-connections.js. The _-prefixed functions are exposed through the
// owner-import wiring() wrappers further down (original signatures for
// window.*, data-action and boot). encodeBase64Url/decodeBase64Url and
// SERVER_SHARE_PREFIX moved there with parseServerShareLink (single home)
// and are imported back for the staying parseContactLink/generate* bodies;
// encode/decode are re-exported so dist/app.js keeps exporting them.
import {
    setServerMode,
    syncServerMode,
    probeServerHealth,
    setupServerPathPicker,
    showAddServerModal,
    addServerFromLink,
    encodeBase64Url, decodeBase64Url, SERVER_SHARE_PREFIX,
} from './features/server/server-connections.js';
export { encodeBase64Url, decodeBase64Url };
// 24.11-03: project share-to-server + send-to-server flows live in
// server-share.js. The _-prefixed functions are exposed through the
// owner-import wiring() wrappers further down (original signatures for
// window.*, data-action and inline onclick strings).
// sendToServerFromProjectTab (no caller anywhere) and
// pollForServerAcceptAndSync (only caller confirmSendToServer moved with
// it) have no wrapper and live only in the module (INV-18).
import {
    updateProjectServerToggle,
    revokeFromServer,
    refreshOpenProjectServerToggles,
    toggleServerShareOptIn,
    generateServerShareLink,
    copyServerShareLink,
    sendToServer,
    closeSendToServerModal,
    confirmSendToServer,
} from './features/server/server-share.js';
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


let projects = [];
let activityStaleTimer = null;
// 23-Servidor: server mode tracking + the last painted project list live
// in features/shell/app-state.js since 24.14-03 (live bindings imported
// above). B7: el rol se resuelve una sola vez (syncServerMode). Mientras no
// se sabe, el panel de servidor no se publica; una vez resuelto como
// "off", ninguna llamada de invitación/reintento puede volver a mostrarlo.



// D-24.10-02: profile modal lives in features/ui/app-modals.js. app.js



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
    ["act_3", function invoke_closeMobileUserMenu_3(ev) {
        const _this = ev && ev.target;
        closeMobileUserMenu();
    }],
    ["act_6", function invoke_toggleDropdown_6(ev) {
        const _this = ev && ev.target;
        toggleDropdown('new-project-dropdown');
    }],
    ["act_7", function invoke_closeDropdown_7(ev) {
        const _this = ev && ev.target;
        closeDropdown('new-project-dropdown');showCreateProjectModal();
    }],
    ["act_12", function invoke_openPendingPanel_12(ev) {
        const _this = ev && ev.target;
        openPendingPanel();
    }],
    ["act_17", function invoke_loadPendingInboxPanel_17(ev) {
        const _this = ev && ev.target;
        loadPendingInboxPanel();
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
        // 24.14-06 Task 2: conflict-modal.js is a separate entry bundle and
        // no longer publishes window.on*; the shell crosses over the DOM
        // bridge (names duplicated on purpose in conflict-modal.js), whose
        // receiver runs its own onKeepBoth (resolve + close).
        document.dispatchEvent(new CustomEvent('espejo:conflict-keep-both'));
    }],
    ["act_131", function invoke_onOverwrite_131(ev) {
        const _this = ev && ev.target;
        document.dispatchEvent(new CustomEvent('espejo:conflict-overwrite'));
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
    
    ["act_135", function invoke_this_135(ev) {
        const _this = ev && ev.target;
        _this.parentElement.remove();
    }],
]);

// 24.6-02 membership resolution: two additive delegated actions reusing
// `/api/projects/members`; no new route/screen. `include` = incluir membresía
// (el cambio sigue pendiente); `exclude` = no incluir + rechazar con motivo.

document.addEventListener("click", dispatchDomEvent);
document.addEventListener("change", dispatchDomEvent);
// 24.14-02: the files domain registers its own delegated actions here (its
// act_N keys left the central registry above; no central entries remain for it).
initFilesActions();
// 24.14-03: the projects/tabs/dashboard domain registers its own delegated
// actions here too (act_4/13/79/94/95/97/99/101/105 left the central
// registry; the bodies live in projects-dashboard.js, no wrapper here).
initProjectsActions();
// 24.14-04: the network domain registers its own delegated actions here too
// (act_5/27/28/52-58/120/121/123 left the central registry above).
initNetworkActions();
// 24.14-04: the contacts/users domain registers its own delegated actions
// here too (act_2/10/15/24/30/77/83/90/92/93 left the central registry above).
initUsersActions();
// 24.14-05: the transfer panel registers act_136/137/109 + backup-row
// actions beside the other feature inits (subscriptions/manual bridge
// stay top-level in transfer-panel-actions.js, verbatim boot timing).
initTransferActions();
initSyncActions();
        initServerActions();
        initUiMiscActions();
initMembersTrash();
// 24.14-05: the close guard installs its beforeunload/pagehide listeners
// (idempotent; synchronous active-transfer abort on close).
installCloseGuard();
// 24.14-03 transitional bridges: the dashboard bodies in
// projects-dashboard.js still call two shell-resident server loaders. They
// cross through synchronous document CustomEvents (the shell answers in
// this same dispatch); 24.14-06 moves the bodies and the bridges die.
// The conexion loaders likewise stay in the shell until 24.14-04.
document.addEventListener('espejo:load-server-dashboard', () => { loadServerDashboard(); });
document.addEventListener('espejo:render-connection-blocks', (ev) => {
    renderConnectionBlocks(ev && ev.detail ? ev.detail.remoteProjects : []);
});
// 24.14-04 transitional bridge: the dashboard poller (network-polling.js)
// still needs loadIncomingShares, which stays shell-resident until the
// shares domain moves (P6).
// 24.14-04 transitional bridges: the contacts/users bodies in
// users-contacts.js cross to still shell-resident loaders through
// synchronous document CustomEvents; 24.14-06 moves the bodies and
// the bridges die.
document.addEventListener('espejo:load-dashboard', () => { loadDashboard().catch(() => {}); });
document.addEventListener('espejo:revoke-from-server', async (ev) => {
    const projectId = ev && ev.detail ? ev.detail.projectId : undefined;
    if (!projectId) return;
    await revokeFromServer(projectId);
    try { await loadDashboard(); } catch (_) { /* best effort */ }
});
document.addEventListener('espejo:refresh-server-toggles', () => { try { refreshOpenProjectServerToggles(); } catch (e) { /* best effort */ } });
document.addEventListener('espejo:load-connections-data', () => {
    loadNetwork();
    loadAcercaDe();
    loadIdentityCard();
    loadContacts();
    loadIncomingShares().catch(() => {});
});
// ===== end delegated data-action registry =====

// ============ Tab System ============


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



        // (collaborator rows rendering moved with the body)
        // (user rows, wiring, integrity and finalize tail moved with the body)


// D-13/D-28: the hub is the only source of the capacity reason. It may arrive
// in the data-folder payload or the decision matrix; the operator-only capacity
// endpoint is never called from the client.


// 23.17.1-05 (D-22/INV-11): action visibility now comes only from the backend.
// The decision matrix requested with role=owner answers 403 unless the caller
// really owns the project, so a response carrying project_id + role=owner is
// the server's own verdict. No client-side ownership or role comparison is
// used any more to show or hide an action button.

// Explicit action -> capability map published by /api/sync/decision-matrix:
// it lives with the projects domain in projects-dashboard.js since
// 24.14-03. Only these actions carry an extra capability gate; the rest
// rely on the owner-verified matrix response above.






// D-24.9-01/08 (tracer): the cohesive inbox/parking block now lives in
// features/sync/inbox-parking.js. app.js keeps only coordination: thin wrappers
// that inject dependencies plus the window.* re-exposures below. There is no
// second renderer, poller or event system left in app.js.


// D-24.10-01 (tracer): project-tab management + navigation live in
// features/ui/app-tabs.js. 24.14-03: the tab functions take no dependency
// bag any more and read app-state.js live bindings directly; app.js imports
// switchTab/loadTabs for the ARIA keyboard handler and startup only. No tab
// logic remains here.








// F-22.10-28: carga el detalle remoto desde GET /api/remote-projects (lista y
// filtro por id remoto en cliente — el handler no expone GET por id). Jamas
// toca /api/projects?id=.


// 22.12-03 (D-11): la revision remota abre el MISMO sentenciador que el
// owner, con rol colaborador. La matriz toma el project_id DEL PROPIETARIO
// (rp.project_id), nunca el id de la fila remota: `project-remote-<id>`
// nombra la pestana, no la matriz (regla de namespacing F-28 — resolver
// contra la tabla local con el id remoto pintaria el proyecto equivocado).
// Las columnas Propietario/Tu las adapta el modulo (changes.js, isOwner) y
// el cierre hereda el repaint + auto-cierre con toast de D-15 sin codigo
// extra aqui: todo vive en executeAction/closeChangesModal.

// 22.8-04 (R9): el Sentenciador vive ahora dentro del modal definitivo
// #changes-modal (index.html), no en una pestana ni en el overlay provisional
// de 22.8-03. `panelContainer()` (changes.js) busca primero
// `.tab-content.active #changes-container` y luego cae a un contenedor por
// id — el modal trae el suyo, asi que el contrato del modulo no cambia.
// El rol se deriva del proyecto activo (owner por owner_id) o se pasa explicito
// desde la tarjeta del dashboard (las propias son 'owner'). Cerrar destruye el
// estado del panel via destroyChangesPanel() para no colgar el proyecto previo.

function closeChangesModal() {
    const modal = document.getElementById('changes-modal');
    if (!modal) return;
    closeModalFromElement(modal);
    // destroy() del modulo de cambios: resetea señales, cancela suscripciones
    // y suelta el projectId — si se reabre con otro proyecto no queda estado
    // del anterior (22.8-04 Task 1). 24.14-06 Task 2: cross-bundle via DOM
    // event (espejo:destroy-changes), never a window global.
    document.dispatchEvent(new CustomEvent('espejo:destroy-changes'));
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


function setupNavigation() {
    // No-op: tabs use onclick handlers in HTML
}

// ============ Server-validated path picker (22.11-01, D-09/D-10/D-12) ============
// Syncthing-style text field for the create-project modal ONLY (full rollout
// to the other location fields belongs to plan 05): plain input + native
// datalist fed by GET /api/browse?current=, 180ms debounce with
// AbortController aborting the previous flight, live existe/no-existe mark
// beside the field. The server re-checks exists+isdir fail-closed on save —
// the field value is never trusted.
// D-24.10-05: showCreateProjectModal/setupProjectStoragePicker/


// 22.11-05 (D-09/D-10/D-12 rollout): generic server-validated path picker —
// plain text input + native datalist fed by GET /api/browse?current=, 180ms
// debounce with AbortController aborting the previous flight, live
// existe/no-existe mark beside the field. The server re-checks exists+isdir
// fail-closed on save — the field value is never trusted. Relocation is the
// exception: its destination does not exist yet (manual move after the app
// closes), so allowMissing renders the mark informational and the save goes
// through the relocate flag (containment still enforced server-side).








// 24.14-02: formatBytes/renderEmptyState/renderSkeleton* live in ui/render-helpers.js (imported above).

// Dashboard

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

// Inline onclick only sees globals; app.js is an ES module, so publish it.



// Bind Desvincularse + invite buttons on the freshly painted column.

// Espera a que currentProject sea el proyecto pedido. Da techo: si la carga
// falla, mejor devolver el control que dejar el botón colgado sin feedback.

// 22.11-05 (D-16, F-22.11-03): add a LAN peer as contact. DID auto-cross
// first (a contact with this DID may have appeared since the dashboard
// painted); otherwise the shared DID-dialog path (crypto confirmation +
// duplicate-merge, never hand-rolled here). The bare peer DID carries no
// name, so the hostname suggests the display name and name-match stays a
// fallback-only suggestion, never the key.


// Projects
//
//(loadProjects() + renderProjects() se fueron con el refactor de navegacion a
// tabs: apuntaban a #projects-grid, un id que index.html no monta desde que los
// proyectos se pintan en #dash-projects (loadDashboard) y se abren como tabs
// project-<id>. Como no les quedaba call site, eran una bomba de relojería: el
// dia que algo los volviera a invocar, renderProjects() hacia grid.innerHTML
// sobre null. El listado de proyectos vive en loadDashboard().)





// G-22.12-3-6: clicking a remote project card opens Windows Explorer at the
// remote project's local_path via the open-folder endpoint (server launches
// explorer.exe). Replaces the redundant configuration tab.

// 22.12-04 (D-03 retarget, T-22.12-11): loadIncomingCount + el intervalo
// incomingCountPollInterval se jubilan — ningun `incoming-count-*` existe en
// el arbol (medido: 0 nodos; el fetch solo alimentaba texto a getElementById
// nulos) y el aviso de entrantes vive en pendingSharesStore (tarea 2). Se
// borra la funcion entera en vez de dejar codigo muerto con llamadas vivas.

// 22.12-03 (D-11): el panel Entrantes legacy del remoto se jubila — la
// revision vive en el sentenciador (openRemoteChangesModal, rol colaborador).
// Se conserva el flujo de decision (decide/download/conflict): solo cae el
// panel inline (y desde 22.12-04 tambien el contador por proyecto).




// 22.12-03 (D-11): renderIncoming retirado con el panel Entrantes legacy.
// La revision remota vive en el sentenciador (rol colaborador). El flujo de
// decision (decideIncoming/decideAllIncoming/downloadIncoming/showConflictModal)
// sigue definido y expuesto: sus endpoints continuan vivos para la 22.12-04.


// 22.8-03 R6: los miembros viven en la sidebar del proyecto, no en un modal.
// Esta funcion pinta las mismas tres secciones que antes pintaba el modal
// (miembros, invitaciones generadas, conexiones viables) dentro de
// `#pd-members-<tabId>`. El render y sus handlers no cambian de clase, solo de
// contenedor: permisos.spec.ts sigue anclando `.member-row` / `.member-folder`
// con el markup escapado intacto.

// Confirm revoke member with granular cleanup options (22-17)

// Exclusiones permanentes (rechazo definitivo, D-03/D-06): lista en la
// página del proyecto. Toda interpolación pasa por escapeHtml — el motivo y
// la ruta son texto influido por colaboradores, nunca se concatenan crudo.
// 22.11-05 (D-06): Exclusiones lives in its own toolbar window
// (#exclusions-modal), never as an inline tab section. The list paints on
// demand when the window opens; closing goes through closeModal, which
// returns focus to the trigger via dataset.triggerId.



// 22.11-05 (D-06): Papelera lives in its own toolbar window (#trash-modal),
// never as an inline tab section (the per-tab toggle is gone with it).




// El hub "Conexiones viables" invita a un usuario que YA existe en esta
// instancia: el modal se abre con el usuario preseleccionado y al aceptar se
// añade como miembro directamente (no hay token que copiar — la cuenta ya es
// local, R22-07).
// 22.12-02 (D-07): the known person's DID for the invite in flight —
// carried on the members/invites POSTs so the backend matches by DID
// first. Set by openInviteKnownMember, cleared by resetInviteKnownMember.
// 22.12-07 (G-22.12-1-4 part 4a): the card's cross-machine dial address
// (LAN peer matched by DID in openGeneralInvite). Null = same-instance
// historical path. Set by openInviteKnownMember, cleared by reset.
// 22.12-15 (G-22.12-2-6): the contact's bound server_url (LAN host source
// for the IP fallback). Stored alongside _invitePeer so inviteToProject can
// re-resolve against a fresh peers feed at submit time.



// 22.12-02 (D-08): the card invite is a general person-invite — the project
// is chosen AFTER in a picker with no default selection, so the flow never
// implies the not-yet-shared project (F-UAT-23). The picker's Continuar
// reuses the existing project-tab + member/invite modal path verbatim.
// D-23.5-08: contact IDs with an outgoing "Invitar" sent, so the invitador
// sees "Solicitud enviada" instead of re-offering Invitar (and never an
// Aceptar/Rechazar prompt for their own request).




// D-23.5-08: persona↔persona contact invite. Resolves the destination
// (LAN DID → fusion IP → server_url → tailcat_addr), POSTs
// /api/network/share with project_id:0, and tells the truth when there is
// no address (nothing sent, no local row, honest toast).




// File Explorer
// 24.14-02: file explorer bodies + templates live in features/files/files.js
// (initFilesActions registers its delegated actions from the shell bootstrap
// below). No files wrapper remains here (INV-18).












// 22.10-03 (F-13/F-14, D-09..D-12): pending-shares store — the single source
// of pending-invitation truth (singleton imported from
// features/sync/shares-store.js; 22.12-04 gates setShares on deep change so
// identical polls publish nothing and the Conexiones block never flickers).
// The old hash anti-flicker stays retired: no double source of pending truth.

// Last /api/contacts payload + last /api/projects/connections rows by
// user_id live in features/shell/app-state.js since 24.14-03 (live
// bindings above); loadContacts refreshes them on every paint through the
// setters.

// D-24.9-01/08: pending-share renderers live in inbox-parking.js; app.js keeps
// the store subscription and the dependency injection (serverMode and the
// contacts cache are app-owned, so they travel in the bag at call time).

pendingSharesStore.subscribe((p) => _renderPendingSharesInConexiones(p));
pendingSharesStore.subscribe((p) => _renderPendingProjectShares(p));

// Incoming LAN shares (22.10-03: the poll is kept, the passive list retired)
// 23.9: the poll also carries this node's outgoing contact requests. When one
// stops being pending the peer answered, so the agenda and the dashboard are
// repainted here — the requester never needs an F5.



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




// refreshProject reloads the current project's manifest and activity,
// pulling any incoming changes from the owner.

// 22.11-05 (D-07): Pendientes deleted — the pd-btn-pending button, the
// pending-modal, showPendingPanel, reviewChanges, decideChange,
// togglePermanentRefusalReason and refreshPendingCount are gone. The
// sentenciador (changes modal) absorbs the surface: conflict resolution stays
// in showOwnerConflictModal/resolveOwnerConflict, review/decide ride
// the matrix allowed_actions through executeAction.

// Persistent resources

// 22-05: one clear label (the form) and one clear confirmation message —
// no second confirmation step. The confirmation states what will happen:
// the content arrives automatically, without a per-file review (22-14:
// auto-sync is always on for persistent resources, no checkbox).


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
                const resp = await apiRaw('/api/parking/ack-fulfilled', { method: 'POST', body: '{}' });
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

            const resp = await apiRaw(endpoint, {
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

// 23.17.1-07 (E-3) / Nyquist GAP-01: copyToClipboard is now imported from
// core/clipboard.js — the one copier for both this bundle and the feature
// modules. No local copy, no execCommand fallback that could lie about a copy.



window.isServerContact = isServerContact;
window.copyToClipboard = copyToClipboard;
// 23.17-05: stable global name for the clipboard helper, matching the contract
// the inline-handler inventory documented for copyToken in join.html.
window.copyToken = copyToClipboard;
window.showToast = showToast;
// 23.17.1-07 (F8): único renderizador de toast registrado para los bundles
// de features; `core/events.ts` ya no conoce el nombre global de la UI.
// 23.17.1 (bug 3): los toasts NO alimentan el panel de alertas — ese era el
// array en memoria que dejaba el contador sin entradas tras recargar.
window.__espejoToastRenderer = (message, type) => showToast(message, type);
window.toggleMobileUserMenu = toggleMobileUserMenu;
window.closeMobileUserMenu = closeMobileUserMenu;

// Agregando todas las funciones faltantes para onclick handlers
window.acceptShare = acceptShare;
// EXTRA1: el botón del panel usa el listener, pero la acción también queda
// accesible al igual que el resto de handlers inline históricos.
window.closeChangesModal = closeChangesModal;

// 24.14-06 Task 2: shell-side receivers for the changes.js bridge (names
// duplicated on purpose in changes.js). close-changes is the single close
// path (queue-empty auto-dismiss and backdrop/Escape from the module both
// land here); refresh-surfaces replays the F-UAT-20 loaders in order.
document.addEventListener('espejo:close-changes', () => {
    closeChangesModal();
});

document.addEventListener('espejo:refresh-surfaces', async (ev) => {
    const surfaces = (ev && ev.detail && ev.detail.surfaces) || [];
    try {
        for (const surface of surfaces) {
            if (surface === 'dashboard' && typeof loadDashboard === 'function') await loadDashboard();
            else if (surface === 'remote' && typeof loadRemoteProjects === 'function') await loadRemoteProjects();
            else if (surface === 'files' && typeof filesLoadDir === 'function') filesLoadDir();
        }
    } catch (e) { console.error('post-action refresh failed:', e); }
});
// 23.8-05: handler del botón "Reintentar" del panel de peticiones pendientes
// (index.html usa onclick, que solo resuelve contra el scope global).
window.renderPendingInboxEntries = renderPendingInboxEntries;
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
// F-UAT-07: window.toggleMoreActions removed with the Mas dropdown.
// (window.closeMoreActions died with it too — leaving the line referencing
// the deleted function threw a startup ReferenceError that aborted the
// whole exposure block below it: showShareModal, showInviteToProjectModal,
// showExclusionsWindow, …).

// Handlers inline de index.html que faltaban en este bloque. Con los scripts
// cargados como `type="module"`, una funcion de ambito de modulo no queda en
// `window` por si sola: sin estas asignaciones, pulsar el elemento lanzaba
// `ReferenceError: <fn> is not defined` y no hacia nada. Ninguno de estos botones
// daba ningun error visible, solo se quedaba muerto.
// La lista completa la vigila e2e/inline-handlers.spec.ts, que falla si vuelve a
// colarse un handler inline sin export.

// F-22.10-21: huerfanos del audit (40 inline - 38 aqui + onKeepBoth/onOverwrite,
// que ya expone su propio modulo conflict-modal.js + String, nativo). Cada nombre
// tiene definicion top-level en este modulo; sin la asignacion el onclick inline
// lanzaba ReferenceError por `type="module"`.
window.changeRemoteLocation = changeRemoteLocation;
window.downloadIncoming = downloadIncoming;
window.rejectShare = rejectShare;
window.removeRemoteProject = removeRemoteProject;
window.showAcceptShareModal = showAcceptShareModal;
