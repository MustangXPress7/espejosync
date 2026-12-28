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
    trackBackgroundSync, humanSize, initTransferActions,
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
import { isCancellableParkingEntry, renderCancelButton, getParkingSourceLabel, getParkingSourceBadge, getParkingStateLabel, renderCapacityWarning, CAPACITY_WARNING_TEXT, getWorkspaceCopyLabel, renderWorkspaceCopiaRow, membershipPendingSummary, membershipPendingLinkHtml } from './features/sync/parking-view.js';
import { decideJoinMode } from './features/server/join-mode-check.js';
// 22.12-review (BL-02/BL-03): pure DOM-free escapers for sinks covered by
// vitest; esbuild inlines this module into the bundle like shares-store.
import { escapeText, escapeAttr, escapeHtml } from './lib/escape.js';
// D-24.8-03 (wave 5): toast logic lives in ui/toast.js. esbuild inlines it
// into this bundle; the shell renderer below listens for espejo:toast.
import { showToast } from './ui/toast.js';
// 24.14-07: backend-readiness splash polling moved verbatim to its shell home.
import { waitForBackendReady } from './features/shell/backend-ready.js';
import { dispatchDomEvent } from './core/dom-helpers.js';
import { DOM_ACTIONS } from './features/shell/dom-actions.js';
import { closeChangesModal } from './features/shell/changes-close.js';
// D-24.8-06 (wave 1): modal/dropdown/FAB block extracted to modal-dropdown.js.
// 24.14-06 Task 3: the former window.* re-exposures die here — index.html has
// zero inline handlers and every consumer imports these helpers directly
// (verified: no productive reader of window.trapFocus et al. remains).
import {
	trapFocus,
	restoreFocus,
	closeModalFromElement,
	closeModal,
	setupDropdowns,
	syncMenuConnectionState,
} from './ui/modal-dropdown.js';
// 24.14-02: shared render helpers + async dialogs live in ui/ (imported, no
// second copy here); files.js imports the same modules directly.
import { formatBytes, renderEmptyState, renderSkeletonTable, renderSkeletonCards, renderSkeletonList, formatLastChecked, shortContactDID, shortContactURL } from './ui/render-helpers.js';
import { ConfirmationModal, PromptModal } from './ui/dialogs.js';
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
    startInboxPolling,
    renderParkingEntry as _renderParkingEntry,
    setPendingShipmentsSummary as _setPendingShipmentsSummary,
    fetchPendingShipmentSource as _fetchPendingShipmentSource,
    normalizeInboxShipment as _normalizeInboxShipment,
    pendingShipmentKey as _pendingShipmentKey,
    dedupePendingShipments as _dedupePendingShipments,
    loadPendingShipments,
    bindParkingCleanup,
    loadParkingInTransitPanel,
    refreshPendingState,
    startParkingInTransitPolling,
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
import { initSyncActions, initConflictModalDelegation, loadIncomingShares, acceptShare, rejectShare, pollAcceptPullProgress, resolveOwnerConflict, changeRemoteLocation, downloadIncoming, removeRemoteProject, showAcceptShareModal } from './features/sync/sync-actions.js';
import { initMembersTrash } from './features/sync/members-trash.js';
import { initServerActions } from './features/server/server-actions.js';
import { initUiMiscActions, loadAcercaDe, mountAppExtensionRulesSetting } from './features/ui/ui-misc-actions.js';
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
// D-24.10-02 / D-25.5-09: account window + mobile user menu + dialog-close helpers live in
// app-modals.js. Pure DOM helpers are imported under their original names.
// The account window opener (openAccountWindow) lives only in the module (INV-18).
// updateUserDisplay lived here until 24.10-04 relocated it to auth-session.js.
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
    markProjectStorageExists,
    showInviteToProjectModal,
    showServerShareModal,
    renderInviteLinkModal,
    RemotePurgeModal,
    openFirstRunWizard,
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
    loadServerDataFolder,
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
import { OWNER_RETRY_DELAYS_MS, retryOwnerReachability } from './features/server/owner-retry.js';
// 23.17.1 (bug 1): una solicitud pendiente nunca se pinta como aceptada;
// módulo puro testado, esbuild lo inlinea en este bundle.
import { contactStateLabel, contactTypeLabel, contactDetailStateLabel, isAcceptedContact } from './features/server/contact-state.js';
// 23.17.1 (bug 3): el panel de alertas se alimenta de /api/activity, la misma
// fuente del badge; módulo puro testado y lineado por esbuild.
import { activityAlertHtml, alertsPageInfoLabel, alertsEmptyHtml } from './features/sync/alerts-view.js';
// 23.17-05: static view fragments are mounted before the first switchTab.
import { loadViews, bindActions } from './core/view-loader.js';
import { initI18n, applyI18n, t } from './lib/i18n.js';
import { initTheme } from './lib/theme.js';


// 23-Servidor: server mode tracking + the last painted project list live
// in features/shell/app-state.js since 24.14-03 (live bindings imported
// above). B7: el rol se resuelve una sola vez (syncServerMode). Mientras no
// se sabe, el panel de servidor no se publica; una vez resuelto como
// "off", ninguna llamada de invitación/reintento puede volver a mostrarlo.



// D-24.10-02: profile modal lives in features/ui/app-modals.js. app.js



// 24.14-07: waitForBackendReady/updateSubsystemStatus (backoff 1/2/4/8s, cap 30s, deadline 60s) live in features/shell/backend-ready.js, imported above.

// 24.14-07: dispatchDomEvent lives in core/dom-helpers.js and the central
// DOM_ACTIONS registry in features/shell/dom-actions.js (both imported
// above). The shell keeps only the two delegated listeners here.
document.addEventListener("click", (ev) => dispatchDomEvent(ev, DOM_ACTIONS));
document.addEventListener("change", (ev) => dispatchDomEvent(ev, DOM_ACTIONS));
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
// 24.14-07: server-domain bridges (espejo:load-server-dashboard /
// espejo:render-connection-blocks / espejo:revoke-from-server /
// espejo:refresh-server-toggles) are answered by initServerActions() in
// features/server/server-actions.js, and espejo:load-dashboard by
// initProjectsActions(). This multi-domain receiver (network + identity
// card + contacts + incoming shares) stays shell-side by composition.
document.addEventListener('espejo:load-connections-data', () => {
    loadNetwork();
    loadAcercaDe();
    loadContacts();
    loadIncomingShares().catch(() => {});
});
// ===== end delegated data-action registry =====

// 24.14-07: tab system lives in features/ui/app-tabs.js (switchTab/loadTabs
// imported above); the fused ARIA keyboard listener is at the top of the
// single boot listener below.

// 24.14-07: closeChangesModal lives in features/shell/changes-close.js
// (imported above). setupNavigation was a literal no-op body; deleted
// with its single boot call (zero behavior change).


// 24.14-07: path-picker / file-explorer / dashboard section tombstones
// retired; bodies live in features/files, features/ui/app-tabs.js and
// ui/render-helpers.js (imported above). The pending-shares subscription
// below stays in the shell (store coordination).

pendingSharesStore.subscribe((p) => _renderPendingSharesInConexiones(p));
pendingSharesStore.subscribe((p) => _renderPendingProjectShares(p));

// Init
window.addEventListener('error', (e) => {
    console.error('Uncaught error:', e.error || e.message);
    showToast(t('app.js_error', { message: (e.error && e.error.message) || e.message || '' }), 'error');
});
window.addEventListener('unhandledrejection', (e) => {
    console.error('Unhandled rejection:', e.reason);
    showToast(t('app.js_error', { message: (e.reason && e.reason.message) || String(e.reason) || '' }), 'error');
});
document.addEventListener('DOMContentLoaded', async () => {
    // 24.14-07 (fused ARIA tablist): standard keyboard pattern — Arrow keys
    // move selection AND focus (with wrap); Home/End jump to the first/last
    // tab. Tab is left alone so keyboard users can leave the bar and land
    // on the tabpanel.
    const tabBar = document.getElementById('tab-bar');
    if (tabBar) {
        tabBar.addEventListener('keydown', (e) => {
            if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) return;
            const tabs = Array.from(tabBar.querySelectorAll('.tab[role="tab"]'));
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
    }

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
    setupDropdowns();
    setupFileExplorer();

    // 24.17-01 (D-24.17-02/04): resolve language before first paint, then re-apply after fragments mount.
    await initI18n();
    applyI18n(document);
    // 25.5-03 (D-25.5-16): attach system-theme listener (pre-paint already set data-theme).
    initTheme();

    // 23.17-05: mount the three /static/views fragments before the first
    // switchTab; loadViews() calls bindActions() on each mount, and the
    // document-level click/change delegation covers the inserted markup.
    await loadViews();
    applyI18n(document);
    bindActions(document.getElementById('main-content'));
    // 24.5-02 (D-24.5-06): recover active/failed transfers after refresh.
    // ids come only from the role-filtered remote-project list; status polling
    // uses the existing per-rpID endpoints. No new endpoint or persistence.
    await seedTransferPollingFromRemoteProjects();
    // 23.19-08: mount the filter-scope control inside the existing settings
    // section once the Conexión fragment is in the DOM.
    mountAppExtensionRulesSetting();

    // 23.19-10 (Task 5) / 24.14-07: parking cleanup binding lives in inbox-parking.js (dataset.bound guard preserved there).
    bindParkingCleanup();

    // D-17/D-15: resolve the role only after the views exist. Running this
    // earlier (or from loadNetwork()) repainted the owner columns mid-flight.
    await syncServerMode();

    // 25.5-05 (D-25.5-18): first-run wizard — consume once, same session only.
    // Runs after syncServerMode() so server_mode is known (D-25.5-17 server branch).
    try {
        const wizardMarker = sessionStorage.getItem('espejosync_wizard_seen_v1');
        if (wizardMarker) {
            sessionStorage.removeItem('espejosync_wizard_seen_v1');
            openFirstRunWizard();
        }
    } catch (_) { /* ignore storage errors */ }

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

// 24.14-07: initConflictModalDelegation lives in features/sync/sync-actions.js (imported above).


// 24.14-07: toast bridge by DOM (24.14-06 left the window pair for here).
// Every feature bundle's publishToast (and sync-toast) crosses over the
// document espejo:toast event; this shell renderer — installed at bundle
// evaluation, before any handler can emit — renders it. Toasts do NOT feed
// the alerts panel (that was the in-memory array that lost its counter
// entries on reload). No window surface remains on this path.
document.addEventListener('espejo:toast', (ev) => {
    const detail = ev && ev.detail ? ev.detail : {};
    if (detail.message) showToast(detail.message, detail.type || 'info');
});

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
// 24.14-07: pending panel buttons resolve through the dom-actions.js
// registry (act_12/17/127/128) and the sync-actions registrations to
// the same imported bodies; no window surface remains.
