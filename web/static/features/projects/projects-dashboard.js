// 24.14-03 (D-24.14-06): projects/tabs/dashboard domain bodies moved
// verbatim out of app.js. Same endpoints/payloads via apiRaw, same
// toast texts after ack (INV-12), same visible text/classes/styles
// (zero semantic change, D-24.14-07). No dependency bag: state comes
// from features/shell/app-state.js live bindings, HTTP/DOM helpers
// from core/ui/lib and the owning feature modules.
import { apiRaw, contactsApi } from '../../core/api.js';
import { copyToClipboard } from '../../core/clipboard.js';
import { escapeHtml } from '../../lib/escape.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { showToast } from '../../ui/toast.js';
import { closeModal, trapFocus, releaseFocusTrap, restoreFocus } from '../../ui/modal-dropdown.js';
import { openModal } from '../../ui/modal.js';
import { renderEmptyState, renderSkeletonList, formatBytes, formatLastChecked, formatContactActivity, shortContactDID, shortContactURL } from '../../ui/render-helpers.js';
import { captureDashboardDetails, restoreDashboardDetails, hasActiveInlineEdit } from '../../ui/dashboard-state.js';
import { currentUser, currentProject, filesCurrentPath, serverMode, dashboardProjectsCache, lastContactsCache, lastConnectionsCache, setCurrentProject, setFilesCurrentPath, setDashboardProjectsCache, setLastContactsCache, setLastConnectionsCache } from '../shell/app-state.js';
// 24.14-04: the contacts hub/binder bodies live in the users domain;
// imported directly (no cycle: users-contacts.js imports no dashboard code).
import { renderContactHub, bindLeaveSharedProjectButtons, bindTailcatRowActions, loadContacts } from '../users/users-contacts.js';
import { openTabs, activeTabId, tabStates, closeTab, openProjectTab, renderRemoteProjectTab, loadProjectExtensionRules } from '../ui/app-tabs.js';
import { filesLoadDir } from '../files/files.js';
import { buildCardInviteBody, buildLanCardAction, cardInviteFeedback, resolveCardInvitePeer } from '../users/card-invite.js';
import { displayContactName } from '../users/contact-name.js';
import { submitDidContact } from '../users/did_dialog.js';
import { buildConnectionCardModel, buildConnectionsViewModel, isServerContact } from '../server/connections-source.js';
import { lanPeerFusesIntoContact } from '../network/lan-fusion.js';
import { membershipPendingLinkHtml, membershipPendingSummary } from '../sync/parking-view.js';
import { outgoingRequestForDid } from '../sync/pending-invites.js';
import { pendingSharesStore } from '../sync/shares-store.js';
import { markProjectStorageExists } from '../ui/app-modals.js';
import { renderInviteLinkModal as _renderInviteLinkModal } from '../ui/app-modals.js';
import { updateProjectServerToggle, revokeFromServer, sendToServer } from '../server/server-share.js';
// 24.14-06 (etapa 1b): server-share functions imported directly above are
// re-exported under their original names for existing callers
// (projects-actions.js); no local wrapper remains.
export { updateProjectServerToggle, revokeFromServer, sendToServer };
import { refreshPendingState as _refreshPendingState, renderPendingProjectShares, renderPendingSharesInConexiones } from '../sync/inbox-parking.js';
import { loadIncomingShares } from '../sync/sync-actions.js';
import { cancelParkingEntry as _cancelParkingEntry } from '../sync/transfer-actions.js';
import { transferStore, renderTransferPanelState, setTransferProjectsCache } from '../sync/transfer-panel-actions.js';
// 25.4-02 (D-04): single presence window source (same threshold as
// renderConnectionPresence); no duplicated constant (INV-18).
import { PRESENCE_WINDOW_MS } from '../server/connections-source.js';


// 24.21-11: tipo seleccionado en los chips del marcador persistente
// (reemplaza el select eliminado). Default: persistent.
let selectedPersistentKind = 'persistent';

// 24.14-03: local seams formerly injected by app.js wrappers/bags. The
// server-share and inbox-parking modules keep their deps signatures until
// P6; these builders supply them from real imports. loadContacts is now a
// direct users-domain import (24.14-04); loadServerDashboard /
// renderConnectionBlocks still cross via synchronous document CustomEvents
// listened to by the shell (server domain, P6). Transitional bridge, not a
// new contract.

export async function cancelParkingEntry(id, source) {
    return _cancelParkingEntry(id, source);
}

async function refreshPendingState() {
    return _refreshPendingState();
}

export async function loadRemoteProjects() {
    try {
        const response = await apiRaw('/api/remote-projects');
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
        setTransferProjectsCache(Array.isArray(remoteProjects) ? remoteProjects : []);
        renderConnectionBlocks(remoteProjects);
        renderTransferPanelState(transferStore.state);
    } catch (e) { console.error('Remote projects error:', e); }
}

function renderInviteLinkModal(invite) {
    return _renderInviteLinkModal(invite, { trapFocus });
}

function loadServerDashboard() {
    document.dispatchEvent(new CustomEvent('espejo:load-server-dashboard'));
    return Promise.resolve();
}

function renderConnectionBlocks(remoteProjects) {
    document.dispatchEvent(new CustomEvent('espejo:render-connection-blocks', { detail: { remoteProjects: remoteProjects || [] } }));
}

// Cross-bundle bridge to changes.js (24.14-03 Task 2): the role derivation
// is the one openChangesModal used (explicit role wins; otherwise the
// current project ownership verdict), carried in the event detail.
export function dispatchOpenChanges(projectId, explicitRole, globalProjectId) {
    const project = (currentProject && currentProject.id === projectId) ? currentProject : null;
    const role = explicitRole || (isOwnedByMe(project) ? 'owner' : 'collaborator');
    // The panel opens by stable project identity whenever known (local
    // global_id / remote global_project_id): numeric ids collide across
    // nodes and opened the wrong project's queue.
    const gid = globalProjectId || (project && project.global_id) || undefined;
    document.dispatchEvent(new CustomEvent('espejo:open-changes', { detail: { projectId, role, globalProjectId: gid } }));
}

export function dispatchCrownTransfer(projectId) {
    if (!currentProject || currentProject.id !== projectId) return;
    if (!currentUser || currentProject.owner_id !== currentUser.id) {
        showToast(t('projects.only_owner_transfer_crown'), 'warning');
        return;
    }
    dispatchOpenChanges(projectId, 'owner');
    document.dispatchEvent(new CustomEvent('espejo:crown-transfer', { detail: { projectId } }));
}

// Member-revoke confirm target: module state handed from the sidebar
// revoke click binder to confirmRevokeMember (24.14-03; formerly a
// window.* slot, now that both sides live in this module).
let revokeTarget = null;

// Ping polling locals (moved with the ping series from app.js).
let pingStatusPollInterval = null;
let lastKnownPingAt = null;
let originalDocumentTitle = document.title;

const MATRIX_ACTION_CAPABILITIES = {
    exclude: 'can_exclude',
    host: 'can_host',
    rules: 'can_manage_rules',
};
const CONTACT_EXTRA_KEY = 'espejosync_contact_extra_open_';
export const browsePickerState = {};
let _inviteKnownDid = '';
let _invitePeer = null;
let _inviteServerUrl = '';
let _inviteTailcatAddr = '';
let pendingGeneralInvite = null;
export let outgoingContactInvites = new Set();

export function hubCapacityReason(info) {
    if (!info || typeof info !== 'object') return '';
    if (info.capacity && typeof info.capacity.message === 'string' && info.capacity.message.trim()) {
        return info.capacity.message.trim();
    }
    if (typeof info.message === 'string' && info.message.trim()) return info.message.trim();
    return '';
}

export async function hubAdmissionCapabilities(projectId) {
    try {
        const resp = await apiRaw(`/api/sync/decision-matrix?project_id=${projectId}&role=owner`);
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

export function isOwnedByMe(project) {
    if (!project || !currentUser) return false;
    const owner = project.owner_id;
    const mine = currentUser.id;
    return owner != null && mine != null && owner === mine;
}

// 24.15-06 (G-24.15-3a): a remote_projects row is the OWNER's own-register
// tracking row ("sent to server") when it carries no local_path (absent or
// empty in the payload — the backend serializes it with omitempty) but does
// carry a server_url, and it was not revoked. Joined rows always carry the
// absolute workspace local_path, so local_path — never folder_path ('/' also
// appears on fresh joined rows) and never the bare project_id integer (which
// collides across nodes) — is the discriminator. Single home: the dashboard
// filter and the server-share hosting checks all consume this predicate.
//
// 24.15-09 (G-24.15-4C sub-cause): 13/12 + 14/12 evidence — on the
// owner/custodian same node, handleAcceptShare writes the accept folder
// (this node's OWN workspace: ...\TEST\proyeserverrr / proyecserver) into
// the row's local_path, so the legacy empty-local_path shape never fires
// there and the toggle stayed off despite hosted credentials being
// present. The backend now computes own_register authoritatively
// (server_url + not revoked + local_path empty OR equal to the local
// project's own storage_path); trust it when present. A joined row from
// another node carries own_register=false/absent with a foreign
// local_path and still never lights the toggle. The legacy shape remains
// the fallback for payloads without the field (unit fixtures, caches).
export function isOwnRegisterRemoteProject(rp) {
    if (!rp) return false;
    if (rp.own_register === true) return !!rp.server_url && !rp.revoked_at;
    if (rp.own_register === false) return false;
    return !rp.local_path && !!rp.server_url && !rp.revoked_at;
}

// 24.15-06 (G-24.15-3c): confirmed hosting needs, on top of the own-register
// shape, the custodian's independent signal — hosted_confirmed === true (the
// hosted credentials only the custodian's join/accept callback can persist
// owner-side; the auto-created tracking row can never satisfy it). Single
// definition consumed by the dashboard pill and the project-tab toggle so
// the two checks cannot diverge.
export function isConfirmedHostedRemoteProject(rp) {
    return isOwnRegisterRemoteProject(rp) && rp.hosted_confirmed === true;
}

export async function projectActionCapabilities(projectId) {
    // Prefer the exact object changes.js loaded, so both modules consume one
    // backend response instead of a second copy derived in the client.
    // 24.14-06 Task 2: synchronous request/response over the DOM bridge —
    // changes.js stamps its loaded capabilities onto detail; null when the
    // changes bundle is not evaluated on this page.
    let shared = null;
    if (typeof document !== 'undefined') {
        const detail = { capabilities: null };
        document.dispatchEvent(new CustomEvent('espejo:capabilities-request', { detail }));
        shared = detail.capabilities;
    }
    if (shared && Number(shared.project_id) === Number(projectId) && shared.role === 'owner') return shared;
    return hubAdmissionCapabilities(projectId);
}

export function hasMatrixAuthority(caps, projectId) {
    return !!caps && Number(caps.project_id) === Number(projectId) && caps.role === 'owner';
}

export function matrixActionAllowed(caps, action) {
    if (!caps) return false;
    const needed = MATRIX_ACTION_CAPABILITIES[action];
    return !needed || caps[needed] === true;
}

// 25.6-08 (INV-18): the expanded project-tab card bar owns the single explicit
// «Cambiar ubicación» (act_134) control, fused from the former inline 📁 button
// in #pd-storage. Same owner-authority gate as before; «Abrir carpeta» only
// shows when the project really has a storage_path.
function syncProjectTabBarAffordances(tabId, authority, storagePath) {
    const btnRelocate = document.getElementById(`pd-btn-relocate-${tabId}`);
    if (btnRelocate) btnRelocate.style.display = authority ? '' : 'none';
    const btnOpenFolder = document.getElementById(`pd-btn-open-folder-${tabId}`);
    if (btnOpenFolder) btnOpenFolder.style.display = storagePath ? '' : 'none';
}

export async function loadProjectTabData(tabId) {
    const state = tabStates[tabId];
    if (!state) return;
    // F-22.10-28: cinturon de seguridad — un tab remoto jamas resuelve contra
    // la tabla local de proyectos. El dispatch de loadTabData ya lo impide;
    // este guard cubre llamadas directas futuras.
    if (tabId.startsWith('project-remote-')) return;
    const projectId = tabId.replace('project-', '');
    // 25.6-21: the tab chip resolves from the dashboard evidence (the same
    // source the owner card uses). Booting straight into a project tab never
    // runs loadDashboard — the 10s poll only fires on dashboard/conexión —
    // so fetch that evidence once; without it there is nothing honest to
    // show and the chip would stay frozen in `Comprobando…` (INV-12).
    if (!dashboardDataLoadedCache) loadDashboard().catch(() => {});
    if (state.currentProject) {
        setCurrentProject(state.currentProject);
        setFilesCurrentPath(state.filesCurrentPath || '/');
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
        syncProjectTabBarAffordances(tabId, authorityCached, currentProject.storage_path || currentProject.path || '');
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
            const response = await apiRaw(`/api/projects?id=${projectId}`);
            const project = await response.json();
            state.currentProject = project;
            setCurrentProject(project);
            setFilesCurrentPath(state.filesCurrentPath || '/');

            const nameEl = document.getElementById(`pd-name-${tabId}`);
            const descEl = document.getElementById(`pd-desc-${tabId}`);
            const storageEl = document.getElementById(`pd-storage-${tabId}`);
            if (nameEl) nameEl.textContent = project.name;
            if (descEl) descEl.textContent = project.description || '';
            let folderName = '';
            if (storageEl) {
                // F-1/INV-16: solo el nombre final de la carpeta, escapado.
                // La ruta absoluta nunca se interpola en innerHTML.
                // 25.6-08 (INV-18): el botón de cambio de ubicación ya no se
                // inyecta aquí; vive en la barra ampliada del proyecto.
                const { storage_path: storagePath } = project || {};
                folderName = storagePath ? String(storagePath).split(/[\\/]/).filter(Boolean).pop() : '';
                storageEl.innerHTML = folderName
                    ? `<span>${escapeHtml(folderName)}</span>`
                    : `<span style="color:var(--warning,#ff9800)">${escapeHtml(t('projects.no_location_assigned'))}</span>`;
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
            // 261215-u5o: fresh-branch parity with openProjectTab — lock and
            // folder-change are owner affordances, hidden without authority.
            const btnLockLoaded = document.getElementById(`pd-btn-lock-${tabId}`);
            if (btnLockLoaded) btnLockLoaded.style.display = authorityLoaded && matrixActionAllowed(capsLoaded, 'lock') ? '' : 'none';
            syncProjectTabBarAffordances(tabId, authorityLoaded, project.storage_path || project.path || '');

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
        } catch (e) { showToast(t('projects.load_error'), 'error'); }
    }
    // 25.6-21: repaint the chip with whatever evidence exists right now; if
    // the bootstrap fetch above is still in flight, its own refresh lands
    // as soon as the dashboard payload arrives.
    refreshProjectTabSyncChips();
}

export async function loadRemoteProjectTabData(tabId) {
    const state = tabStates[tabId];
    if (!state) return;
    const remoteId = parseInt(tabId.replace('project-remote-', ''), 10);
    if (state.remoteProject) {
        renderRemoteProjectTab(tabId, state.remoteProject);
        return;
    }
    try {
        const response = await apiRaw('/api/remote-projects');
        if (!response.ok) throw new Error('status ' + response.status);
        const list = await response.json();
        const rp = (list || []).find(r => r.id === remoteId);
        if (!rp) {
            showToast(t('projects.remote_not_found'), 'error');
            return;
        }
        state.remoteProject = rp;
        renderRemoteProjectTab(tabId, rp);
    } catch (e) { showToast(t('projects.remote_load_error'), 'error'); }
}

export async function openRemoteChangesModal(remoteId) {
    try {
        const tabId = `project-remote-${remoteId}`;
        let rp = (typeof tabStates !== 'undefined' && tabStates[tabId] && tabStates[tabId].remoteProject) || null;
        if (!rp) {
            const resp = await apiRaw('/api/remote-projects');
            if (!resp.ok) throw new Error('status ' + resp.status);
            const list = await resp.json();
            rp = (list || []).find(r => r.id === remoteId);
            if (rp && typeof tabStates !== 'undefined' && tabStates[tabId]) tabStates[tabId].remoteProject = rp;
        }
        if (!rp) {
            showToast(t('projects.remote_not_found'), 'error');
            return;
        }
        // The owner's own-register row ("sent to server") is the OWNER's
        // project hosted elsewhere: its pending changes land as local
        // owner rows (bridge forward), so the owner matrix — not the
        // collaborator incoming panel — is the deciding surface. Forcing
        // 'collaborator' here sent the owner to a panel whose decide
        // route dead-ends on the folderless own-register row.
        dispatchOpenChanges(rp.project_id, isOwnRegisterRemoteProject(rp) ? 'owner' : 'collaborator', rp.global_project_id || undefined);
    } catch (e) {
        showToast(t('projects.open_review_error'), 'error');
    }
}

export function markBrowsePath(markId, state, allowMissing) {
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
        mark.textContent = t('projects.not_yet_exists');
        mark.style.color = 'var(--text-secondary)';
        return;
    }
    // UI-SPEC copywriting contract, verbatim.
    mark.textContent = t('projects.path_not_on_device_pick_suggestion');
    mark.style.color = 'var(--error,#ef4444)';
}

export async function refreshBrowseSuggestions(inputId, listId, markId) {
    const input = document.getElementById(inputId);
    const list = document.getElementById(listId);
    if (!input || !list) return;
    const st = browsePickerState[inputId] || { ctl: null };
    const value = input.value;
    if (st.ctl) st.ctl.abort();
    st.ctl = new AbortController();
    browsePickerState[inputId] = st;
    try {
        const resp = await apiRaw('/api/browse?current=' + encodeURIComponent(value), { signal: st.ctl.signal });
        if (!resp.ok) { markBrowsePath(markId, false, st.allowMissing); return; }
        const data = await resp.json();
        list.innerHTML = (data.directories || []).map(d =>
            `<option value="${escapeHtml(d.path)}">`).join('');
        markBrowsePath(markId, !!data.exists, st.allowMissing);
    } catch (e) {
        if (e && e.name === 'AbortError') return; // superseded flight, stay silent
        markBrowsePath(markId, false, st.allowMissing);
    }
}

// 25.4-02 (D-01..D-04, INV-12/INV-18): one canonical project sync-state
// resolver. Unknown/unevaluated evidence always yields `Comprobando…`, never
// a fabricated `Al día`, `Error` or `Sin conexión`. Revoked records are never
// sync-positive. The D-01 chip replaces the competing conn-presence status
// vocabulary as the single user-facing sync-status indicator.
const SYNC_LABEL_KEY = {
    checking: 'projects.sync.checking',
    up_to_date: 'projects.sync.up_to_date',
    syncing: 'projects.sync.syncing',
    pending: 'projects.sync.pending',
    error: 'projects.sync.error',
    offline: 'projects.sync.offline',
};
const SYNC_TONE_CLASS = {
    success: 'ball-chip--sync-ok',
    accent: 'ball-chip--sync-active',
    warning: 'ball-chip--sync-pending',
    danger: 'ball-chip--sync-error',
    muted: 'ball-chip--sync-muted',
};
const TRANSFER_ACTIVE_STATUSES = new Set(['subiendo', 'bajando', 'reintentando', 'iniciando']);
const TRANSFER_ERROR_STATUSES = new Set(['fallido']);
const TRANSFER_SETTLED_STATUSES = new Set(['completado', 'fallido', 'parked', 'applied', 'rejected', 'expired', 'dismissed', 'neutral']);

export function resolveProjectSyncState({ known, hasActiveTransfer = false, hasTransferError = false, hasPending = false, offline = false, revoked = false }) {
    if (!known) return { key: 'checking', tone: 'muted' };
    if (hasActiveTransfer) return { key: 'syncing', tone: 'accent' };
    if (hasTransferError) return { key: 'error', tone: 'danger' };
    if (revoked || offline) return { key: 'offline', tone: 'muted' }; // revoked is not sync-positive; never up_to_date
    if (hasPending) return { key: 'pending', tone: 'warning' };
    return { key: 'up_to_date', tone: 'success' };
}

function projectSyncChipHtml(state, attrs = '') {
    const label = t(SYNC_LABEL_KEY[state.key] || 'projects.sync.checking');
    const cls = SYNC_TONE_CLASS[state.tone] || SYNC_TONE_CLASS.muted;
    const actionAttrs = attrs ? ` ${attrs}` : '';
    return `<button type="button" class="ball-chip ball-chip-btn ${cls}" data-action="projects-sync-detail"${actionAttrs} aria-label="${escapeHtml(t('projects.sync.state_aria', { state: label }))}" title="${escapeHtml(t('projects.status_detail_title'))}"><span class="ball-chip-dot" aria-hidden="true"></span><span class="ball-chip-label">${escapeHtml(label)}</span></button>`;
}

// 25.6-08: single sync-chip source for the expanded owner card in the project
// tab. Uses the same resolver/cache as the dashboard card; without loaded
// evidence it renders the honest `Comprobando…` state (INV-12), never Al día.
export function ownerProjectSyncChipHtml(projectId, attrs = '') {
    const record = getDashboardProjectById(projectId);
    const state = record
        ? resolveOwnerSyncState(record, Number(record.pending_count) || 0, dashboardDataLoadedCache)
        : resolveProjectSyncState({ known: false });
    return projectSyncChipHtml(state, attrs);
}

// 25.6-21 (owner gap 2026-12-27): the project-tab chip is rendered ONCE by
// createProjectTabContent and its panel survives every dashboard repaint, so
// without an explicit refresh it stayed frozen in `Comprobando…` while the
// dashboard owner card next to it showed the real state. This re-renders the
// chip of every OPEN local project tab from the SAME builder/resolver/cache
// the dashboard card uses (ownerProjectSyncChipHtml → resolveOwnerSyncState +
// dashboardDataLoadedCache), so both surfaces always agree on the evidence
// (INV-12: no state is invented here). Remote tabs have no owner chip; the
// `.pd-project-card-bar` scope skips them. Data-action/role/project-id attrs
// are rebuilt by the same builder, so the delegated sync-detail handler keeps
// working (INV-13).
export function refreshProjectTabSyncChips() {
    document.querySelectorAll('.pd-project-card-bar[data-role="owner"][data-project-id]').forEach(bar => {
        const projectId = Number(bar.dataset.projectId);
        if (!Number.isFinite(projectId)) return;
        const host = bar.closest('[data-tab-content]');
        const chip = host && host.querySelector('.ball-chip[data-action="projects-sync-detail"][data-role="owner"]');
        if (!chip) return;
        const tmp = document.createElement('div');
        tmp.innerHTML = ownerProjectSyncChipHtml(projectId, `data-role="owner" data-project-id="${projectId}"`);
        const next = tmp.firstElementChild;
        if (next) chip.replaceWith(next);
    });
}

// Read transferStore.state honestly: only map a row to a project when an
// explicit id field (or, for remote scope, the canonical rpId store key)
// confidently identifies it. Rows with no mappable project are counted so an
// owner card with no proof never claims `Al día` (INV-12).
function resolveProjectTransferEvidence(projectId, scope) {
    const state = transferStore && transferStore.state;
    const entries = state && typeof state === 'object' ? Object.entries(state) : [];
    let hasActiveTransfer = false;
    let hasTransferError = false;
    let hasUnmappedTransferActivity = false;
    for (const [key, row] of entries) {
        if (!row || typeof row !== 'object') continue;
        // 25.4 review CR-02: seedTransferPollingFromRemoteProjects and
        // reseedTransferIdsFromRemoteProjects call startPolling(id, null),
        // which writes active:true, initial:true, sawActive:false probes.
        // A probe is a status check, never a transfer in flight.
        const isProbe = row.initial === true && row.sawActive !== true &&
            row.phase !== 'push' && row.phase !== 'pull' &&
            !(Number(row.bytes) > 0) && !row.resolvedStatus;
        if (isProbe) continue;
        // 25.4 review CR-03: tick() persists settled conclusions in
        // resolvedStatus; buildTransferRows computes row.status transiently
        // without writing it back to transferStore.state.
        const status = String(row.resolvedStatus || row.status || '');
        const isFailed = TRANSFER_ERROR_STATUSES.has(status);
        const isActive = row.active === true && !isFailed &&
            !TRANSFER_SETTLED_STATUSES.has(status) &&
            (row.phase === 'push' || row.phase === 'pull' || TRANSFER_ACTIVE_STATUSES.has(status) || row.sawActive === true);
        if (!isActive && !isFailed) continue;
        let mappedId = '';
        if (scope === 'remote') {
            const explicit = row.rpId ?? row.sourceId ?? row.remoteProjectId ?? row.rp_id ?? row.remote_project_id;
            mappedId = explicit !== undefined && explicit !== null && explicit !== ''
                ? String(explicit)
                : (/^\d+(\|.*)?$/.test(String(key)) ? String(key).split('|')[0] : '');
        } else {
            // Owner/local ids can numerically collide with remote rpIds:
            // only an explicit project id field is a confident mapping.
            const explicit = row.projectId ?? row.project_id ?? row.pid;
            mappedId = explicit !== undefined && explicit !== null && explicit !== '' ? String(explicit) : '';
        }
        if (mappedId === '') {
            hasUnmappedTransferActivity = true;
            continue;
        }
        if (mappedId === String(projectId)) {
            if (isActive) hasActiveTransfer = true;
            if (isFailed) hasTransferError = true;
        }
    }
    return { hasActiveTransfer, hasTransferError, hasUnmappedTransferActivity };
}

function resolveOwnerSyncState(p, pendingCount, knownLoaded) {
    const { hasActiveTransfer, hasTransferError, hasUnmappedTransferActivity } = resolveProjectTransferEvidence(p.id, 'owner');
    const hasPending = (Number(pendingCount) || 0) > 0;
    const hasProof = hasPending || hasActiveTransfer || hasTransferError;
    const known = knownLoaded && (hasProof || !hasUnmappedTransferActivity);
    return resolveProjectSyncState({ known, hasActiveTransfer, hasTransferError, hasPending, offline: false, revoked: false });
}

function resolveRemoteSyncState(rp, knownLoaded) {
    const revoked = !!rp.revoked_at;
    const hasLastSeen = typeof rp.last_seen_at === 'string' && rp.last_seen_at !== '' && !Number.isNaN(Date.parse(rp.last_seen_at));
    const presenceAgeMs = hasLastSeen ? (Date.now() - Date.parse(rp.last_seen_at)) : NaN;
    const offlineByPresence = hasLastSeen && presenceAgeMs > PRESENCE_WINDOW_MS;
    const offline = revoked || offlineByPresence;
    const { hasActiveTransfer, hasTransferError } = resolveProjectTransferEvidence(rp.id, 'remote');
    const hasTransferEvidence = hasActiveTransfer || hasTransferError;
    const hasPending = (Number(rp.incoming_count) || 0) > 0 || !!rp.locked_until_synced;
    const hasPresenceEvidence = hasLastSeen || revoked;
    const known = knownLoaded && (hasPresenceEvidence || hasTransferEvidence || hasPending);
    return resolveProjectSyncState({ known, hasActiveTransfer, hasTransferError, hasPending, offline, revoked });
}

let dashboardRemoteJoinedCache = [];
let dashboardDataLoadedCache = false;

export function getDashboardProjectById(id) {
    return (dashboardProjectsCache || []).find(p => p && Number(p.id) === Number(id)) || null;
}
export function getDashboardRemoteProjectById(id) {
    return (dashboardRemoteJoinedCache || []).find(p => p && Number(p.id) === Number(id)) || null;
}

function formatSyncDetailValue(value) {
    if (value === undefined || value === null || value === '') return t('projects.status_not_available');
    if (typeof value === 'number') return String(value);
    const str = String(value);
    const parsed = Date.parse(str);
    if (!Number.isNaN(parsed) && /\d{4}-\d{2}-\d{2}/.test(str)) {
        return new Date(parsed).toLocaleString();
    }
    return str;
}

function syncDetailRow(label, value) {
    const safeValue = (value === undefined || value === null || value === '') ? t('projects.status_not_available') : String(value);
    return `<div class="sync-detail-row"><dt>${escapeHtml(label)}</dt><dd>${escapeHtml(safeValue)}</dd></div>`;
}

export function openProjectSyncDetail({ role, projectId, remoteId }) {
    const id = role === 'remote' ? Number(remoteId) : Number(projectId);
    const record = role === 'remote' ? getDashboardRemoteProjectById(id) : getDashboardProjectById(id);
    if (!record) {
        openModal({
            title: t('projects.status_detail_title'),
            content: `<p class="text-secondary">${escapeHtml(t('projects.status_not_available'))}</p>`,
            size: 'sm',
        });
        return;
    }

    let state;
    let lastSync = '';
    let pendingText = '';
    let connectionText = '';
    let explanation = '';

    if (role === 'remote') {
        state = resolveRemoteSyncState(record, dashboardDataLoadedCache);
        lastSync = record.last_seen_at ? formatSyncDetailValue(record.last_seen_at) : '';
        const pendingParts = [];
        if ((Number(record.incoming_count) || 0) > 0) pendingParts.push(t('projects.pending_changes_count', { count: Number(record.incoming_count) }));
        if (record.locked_until_synced) pendingParts.push(t('projects.locked_badge_text'));
        pendingText = pendingParts.join(' · ');
        const connParts = [record.server_url || '', record.revoked_at ? t('projects.revoked_label') : ''].filter(Boolean);
        connectionText = connParts.join(' · ');
        explanation = record.revoked_at ? t('projects.revoked_label') : '';
    } else {
        const pendingCount = Number(record.pending_count) || 0;
        state = resolveOwnerSyncState(record, pendingCount, dashboardDataLoadedCache);
        lastSync = record.last_sync_at ? formatSyncDetailValue(record.last_sync_at) : (record.last_seen_at ? formatSyncDetailValue(record.last_seen_at) : '');
        if (pendingCount > 0) pendingText = t('projects.pending_changes_count', { count: pendingCount });
        connectionText = record.storage_path || record.server_url || '';
        explanation = record.locked_until_synced || record.LockedUntilSynced ? t('projects.locked_badge_text') : '';
    }

    const stateLabel = t(SYNC_LABEL_KEY[state.key] || 'projects.sync.checking');
    const toneClass = SYNC_TONE_CLASS[state.tone] || SYNC_TONE_CLASS.muted;
    const explanationRow = explanation ? syncDetailRow(t('projects.status_explanation'), explanation) : '';
    const content = `
        <div class="sync-detail">
            <div class="sync-detail-state ${escapeHtml(toneClass)}">
                <span class="ball-chip-dot" aria-hidden="true"></span>
                <strong>${escapeHtml(stateLabel)}</strong>
            </div>
            <dl class="sync-detail-list">
                ${syncDetailRow(t('projects.status_state'), stateLabel)}
                ${explanationRow}
                ${syncDetailRow(t('projects.status_last_sync'), lastSync)}
                ${syncDetailRow(t('projects.status_pending'), pendingText)}
                ${syncDetailRow(t('projects.status_connection_custodian'), connectionText)}
            </dl>
        </div>`;
    openModal({ title: t('projects.status_detail_title'), content, size: 'md' });
}

export async function loadDashboard() {
    // 23.1-02 (D-04): vista adaptativa — en modo servidor el panel de gestión
    // se carga junto al dashboard normal (que queda oculto) con sus estados.
    if (serverMode) loadServerDashboard();
    try {
        const [projectsRes, peersRes, activityRes, remoteProjectsRes, peerContactsRes] = await Promise.all([
            apiRaw('/api/projects'),
            apiRaw('/api/network/peers'),
            apiRaw('/api/activity?limit=20'),
            apiRaw('/api/remote-projects'),
            // 22.11-05 (D-16): contacts for the LAN peer DID auto-cross below.
            apiRaw('/api/contacts'),
        ]);
        const dashboardDataLoaded = !!(projectsRes.ok && remoteProjectsRes.ok);
        dashboardDataLoadedCache = dashboardDataLoaded;
        const projects = await projectsRes.json().catch(() => []) || [];
        // EXTRA3: espejo del estado de lock para hidratar badges e iconos
        // justo después de una decisión, sin esperar al próximo poll.
        setDashboardProjectsCache(Array.isArray(projects) ? projects : []);
        // 25.6-21: an open project tab renders its chip from this same
        // evidence; refresh it here or the panel keeps its first-render
        // `Comprobando…` while the dashboard card shows the real state.
        refreshProjectTabSyncChips();
        const peers = await peersRes.json().catch(() => []) || [];
        const activityData = await activityRes.json().catch(() => ({ activities: [], unread: 0 })) || {};
        const remoteProjects = await remoteProjectsRes.json().catch(() => []) || [];
        let peerContacts = [];
        try {
            if (peerContactsRes && peerContactsRes.ok) peerContacts = await peerContactsRes.json().catch(() => []) || [];
        } catch (e) { /* without contacts every DID peer reads as addable */ }
        // 23.4: keep lastContactsCache in sync so "Enviar a servidor" button
        // reflects persisted server contacts even after a page refresh.
        if (peerContactsRes && peerContactsRes.ok) setLastContactsCache(peerContacts || []);

        const greeting = document.getElementById('dash-greeting');
        if (greeting) {
            const name = currentUser ? (currentUser.display_name || currentUser.username) : '';
            const greetingText = greeting.querySelector('.dash-greeting-text');
            if (greetingText) {
                greetingText.textContent = name ? t('projects.welcome_name', { name }) : t('projects.welcome');
            } else {
                greeting.textContent = name ? t('projects.welcome_name', { name }) : t('projects.welcome');
            }
        }

        // 22.11-04 (D-03): the readiness banner is gone — readiness state
        // lives in the Conexión tab panel (#readiness-panel, loadReadiness)
        // and the connected state in the +Nuevo menu. No dashboard fetch.

        // 23.4 fix + 24.15-06 (G-24.15-3a): hosted rows created by owner for
        // "sent to server" tracking must NOT appear as "remote joined projects"
        // cards. Discriminate by row shape (isOwnRegisterRemoteProject:
        // local_path absent/empty + server_url), never by the bare project_id
        // integer — that id is polymorphic and collides across nodes (a joined
        // project with project_id=1 must coexist with my own project id=1).
        const remoteJoinedProjects = (remoteProjects || []).filter(rp => !isOwnRegisterRemoteProject(rp));
        dashboardRemoteJoinedCache = remoteJoinedProjects;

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
            projContainer.innerHTML = renderEmptyState({ message: t('projects.empty_title'), hint: t('projects.empty_hint'), action: { variant: 'primary', dataAction: 'projects-new-project', text: t('projects.new_project') } });
        } else {
            const ownProjectsHtml = projects.map(p => {
                const pendingCount = p.pending_count || 0;
                // Hydrate the persisted lock state (D-14/BL-01): projects.locked_until_synced
                // is now selected by ListProjects and scanned into p.LockedUntilSynced.
                const isLocked = p.locked_until_synced || p.LockedUntilSynced;
                const lockAria = isLocked ? 'true' : 'false';
                const lockTitle = isLocked ? t('projects.unlock_title') : t('projects.lock_title');
                // EXTRA3: el icono de bloqueo lleva la clase que el tema pinta
                // en lila; el boton de envio pierde su realce mientras bloqueado.
                const lockClass = isLocked ? 'btn-secondary dash-lock-locked is-locked' : 'btn-secondary';
                const ownerSyncChip = projectSyncChipHtml(resolveOwnerSyncState(p, pendingCount, dashboardDataLoaded), `data-role="owner" data-project-id="${p.id}"`);
                // El bloqueo del propietario debe verse en el dashboard, no solo
                // cambiar el color del candado (los pushes llegan como 423).
                const lockBadge = isLocked
                    ? `<span class="dash-lock-badge-slot" data-lock-badge="${p.id}"><span class="badge badge-warning dash-lock-badge" title="${escapeHtml(t('projects.locked_collab_tooltip'))}">${escapeHtml(t('projects.locked_badge_text'))}</span></span>`
                    : `<span class="dash-lock-badge-slot" data-lock-badge="${p.id}"></span>`;
                // 25.6-17 (owner 2026-12-26): "Subir a custodio" removed from dashboard
                // owner card. It remains ONLY in the project tab as a secondary (row 2)
                // icon-only action, shown only when there is a REAL server (accepted
                // custodian contact). No dashboard button, no "Local" badge. (INV-18)
                const serverToggleBtn = '';

                const ownerRoleIcon = `<span class="dash-role-icon dash-role-circle" aria-label="${escapeHtml(t('projects.role_own_badge'))}" title="${escapeHtml(t('projects.role_own_badge'))}"><svg aria-hidden="true" focusable="false" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7l4 4 5-7 5 7 4-4v10H3z"/><path d="M3 17h18"/></svg></span>`;
                // 25.6-13 (INV-18): owner card second row / meta line (ruta fisica,
                // ultima sync) / overflow details menu removed. Sync detail remains
                // reachable via the chip (data-action="projects-sync-detail"). No
                // "Local" badge/text rendered on owner card.
                // 25.6-13: one row in horizontal (left group | right group separated).
                // Vertical (<=768px): exactly 2 rows — top=left group, bottom=right group.
                // Left group: name + role circle + sync chip (Al dia).
                // Right group: force send + open folder + lock + changes/sentenciador.
                // Custodio action lives only in project tab row 2 (secondary, real server only).
                return `<div class="dash-card project-card" data-role="owner" data-project-id="${p.id}" data-locked="${isLocked ? 'true' : 'false'}" data-action="projects-open" data-project-name="${escapeHtml(p.name)}">
                    <div class="dash-card-head dash-owner-row">
                        <div class="dash-card-identity dash-owner-left">
                            <span class="dash-card-name" title="${escapeHtml(p.name)}">${escapeHtml(p.name)}</span>
                            ${ownerRoleIcon}
                            ${ownerSyncChip}
                            ${serverToggleBtn}
                            ${lockBadge}
                            <span class="conn-presence" id="conn-presence-owner-${p.id}"></span>
                        </div>
                        <div class="dash-card-actions dash-owner-right">
                            <button class="btn btn-primary btn-icon dash-icon-btn" data-force-sync="${p.id}" data-action="projects-force-sync" data-project-id="${p.id}" title="${escapeHtml(t('projects.force_send'))}" aria-label="${escapeHtml(t('projects.force_send'))}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="M7 8l5-5 5 5"/><path d="M5 21h14"/></svg></button>
                            ${p.storage_path ? `<button class="btn btn-secondary btn-icon dash-icon-btn" data-action="projects-open-folder" data-project-id="${p.id}" title="${escapeHtml(t('projects.open_folder'))}" aria-label="${escapeHtml(t('projects.open_folder'))}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7h5l2 2h11v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg></button>` : ''}
                            <button class="btn ${lockClass} btn-icon dash-icon-btn" data-lock-project="${p.id}" data-action="projects-lock" data-project-id="${p.id}" role="switch" aria-checked="${lockAria}" title="${lockTitle}" aria-label="${lockTitle}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 1 1 8 0v4"/></svg></button>
                            <button class="dash-cambios-btn dash-changes-control ${pendingCount > 0 ? 'has-changes' : ''}" data-cambios-btn="${p.id}" data-cambios-role="owner" data-action="projects-open-changes" data-project-id="${p.id}" title="${pendingCount > 0 ? (pendingCount === 1 ? t('projects.review_change_one') : t('projects.review_changes_count', { count: pendingCount })) : t('projects.no_pending_changes')}" aria-label="${pendingCount > 0 ? (pendingCount === 1 ? t('projects.pending_change_one') : t('projects.pending_changes_count', { count: pendingCount })) : t('projects.no_pending_changes')}">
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
                        <span aria-hidden="true" style="display:inline-flex;align-items:center;"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 1 1 8 0v4"/></svg></span>
                        <strong>${escapeHtml(t('projects.project_blocked_owner_banner'))}</strong> ? ${escapeHtml(t('projects.must_sync_to_continue'))}
                        <button class="btn btn-primary btn-sm ml-auto" data-action="projects-remote-pull" data-remote-id="${rp.id}">${escapeHtml(t('projects.sync_now'))}</button>
                      </div>`
                    : '';
                const rpName = (rp.project_name || '').trim();
                const rpTitle = rpName || t('projects.remote_project_fallback', { id: rp.project_id });
                // 25.6-29: canonical horizontal structure (same classes as owner card) to
                // avoid vertical stacking. Original remote changes button restored and placed
                // at the far right. Overflow menu kept (left of changes). Scoped CSS only.
                const incomingCount = rp.incoming_count || 0;
                const remoteSyncChip = projectSyncChipHtml(resolveRemoteSyncState(rp, dashboardDataLoaded), `data-role="remote" data-remote-id="${rp.id}"`);
                const canSync = rp.local_path && !rp.revoked_at;
                const remoteRoleIcon = `<span class="dash-role-icon dash-role-circle" aria-label="${escapeHtml(t('projects.role_remote_badge'))}" title="${escapeHtml(t('projects.role_remote_badge'))}"><svg aria-hidden="true" focusable="false" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a15 15 0 0 1 0 18a15 15 0 0 1 0-18z"/></svg></span>`;
                return `
                <div class="dash-card project-card remote-project" data-role="remote" data-project-id="${rp.id}" style="border-left:4px solid #6c5ce7;cursor:pointer;" data-action="projects-open-remote-folder" data-remote-id="${rp.id}" data-tab-remote-project-id="${rp.id}">
                    ${lockBanner}
                    <div class="dash-card-head dash-owner-row">
                        <div class="dash-card-identity dash-owner-left">
                            <span class="dash-card-name" title="${escapeHtml(rpTitle)}">${escapeHtml(rpTitle)}</span>
                            ${remoteRoleIcon}
                            ${remoteSyncChip}
                            <span class="status-indicator" id="conn-presence-owner-${rp.id}" data-owner-pill-for="${rp.id}" aria-hidden="true" style="display:none;"></span>
                        </div>
                        <div class="dash-card-actions dash-owner-right">
                            <button class="btn btn-primary btn-icon dash-icon-btn dash-action-receive" style="display:none;" data-action="projects-remote-pull" data-remote-id="${rp.id}" title="${escapeHtml(t('projects.receive_changes_from_owner'))}" aria-label="${escapeHtml(t('projects.receive'))}">
                                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3v14"/><path d="m7 12 5 5 5-5"/><path d="M5 19h14"/></svg>
                            </button>
                            <button class="btn btn-primary btn-icon dash-icon-btn dash-action-send dash-send-accent" ${canSync ? '' : 'disabled style="opacity:0.45;cursor:not-allowed;"'} data-action="projects-remote-push" data-remote-id="${rp.id}" title="${escapeHtml(t('projects.send_changes_to_owner'))}" aria-label="${escapeHtml(t('projects.send'))}">
                                <svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="M7 8l5-5 5 5"/><path d="M5 21h14"/></svg>
                            </button>
                            <button class="btn btn-secondary btn-icon dash-icon-btn" data-action="projects-open-remote-folder" data-remote-id="${rp.id}" title="${escapeHtml(t('projects.open_folder'))}" aria-label="${escapeHtml(t('projects.open_folder'))}">
                                <svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/><path d="M3 10h18"/></svg>
                            </button>
                            <details class="dash-card-overflow" data-action="projects-overflow">
                                <summary class="btn btn-secondary btn-icon dash-overflow-toggle" aria-label="${escapeHtml(t('common.more_actions'))}" title="${escapeHtml(t('common.more_actions'))}">
                                    <svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.8"/><circle cx="12" cy="12" r="1.8"/><circle cx="19" cy="12" r="1.8"/></svg>
                                </summary>
                                <div class="dash-overflow-menu">
                                    <button class="btn btn-secondary btn-sm" data-action="projects-remote-backup" data-remote-id="${rp.id}">${escapeHtml(t('projects.backups'))}</button>
                                    <button class="btn btn-secondary btn-sm" data-action="projects-remote-relocate" data-remote-id="${rp.id}">${escapeHtml(t('projects.change_location'))}</button>
                                    <button class="btn btn-danger btn-sm" data-action="projects-remote-remove" data-remote-id="${rp.id}">${escapeHtml(t('projects.remove_remote_project'))}</button>
                                </div>
                            </details>
                            <button class="dash-cambios-btn dash-changes-control ${incomingCount > 0 ? 'has-changes' : ''}" data-cambios-btn="${rp.id}" data-cambios-role="remote" data-action="projects-remote-review" data-remote-id="${rp.id}" title="${incomingCount > 0 ? (incomingCount === 1 ? t('projects.review_incoming_change_one') : t('projects.review_incoming_changes_count', { count: incomingCount })) : t('projects.no_incoming_changes')}" aria-label="${incomingCount > 0 ? (incomingCount === 1 ? t('projects.incoming_change_one') : t('projects.incoming_changes_count', { count: incomingCount })) : t('projects.no_incoming_changes')}">
                                <span class="progress-ring" id="conn-bar-remote-${rp.id}" aria-hidden="true"></span>
                                <span class="dash-changes-core">${incomingCount > 0 ? incomingCount : ''}</span>
                            </button>
                        </div>
                    </div>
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

        // Sync Cambios badges on open project tabs too (not just dashboard cards).
        projects.forEach(p => syncCambiosUi(p.id, p.pending_count || 0, 'owner'));
        remoteJoinedProjects.forEach(rp => syncCambiosUi(rp.id, Number(rp.incoming_count) || 0, 'remote'));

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
            peersHtml = renderEmptyState({ message: t('projects.no_peers'), hint: t('projects.no_peers_hint') });
        } else {
            peersHtml = unmatchedPeers.map(p => {
                const lastSeen = new Date(p.last_seen).toLocaleTimeString('es-ES');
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
                    ? `<span class="text-secondary" style="font-size:var(--fs-xs);white-space:nowrap;">${escapeHtml(t('projects.in_contacts'))}</span>`
                    : `<button class="btn btn-secondary btn-sm" data-peer-did="${escapeHtml(peerDid)}" data-peer-name="${escapeHtml(p.hostname || p.ip)}" data-action="projects-add-peer" title="${escapeHtml(t('projects.add_pc_to_contacts'))}">${escapeHtml(t('projects.add_contact'))}</button>`;
                const peerActionBtn = !peerDid ? '' : knownContact
                    ? `<span class="text-secondary" style="font-size:var(--fs-xs);white-space:nowrap;">${escapeHtml(t('projects.in_contacts'))}</span>`
                    : `<button class="btn btn-secondary btn-sm" data-peer-did="${escapeHtml(peerDid)}" data-peer-name="${escapeHtml(p.hostname || p.ip)}" data-action="projects-add-peer" title="${escapeHtml(t('projects.add_pc_to_contacts'))}">${escapeHtml(t('projects.add_contact'))}</button>`;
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
                            <button class="btn btn-primary btn-sm dash-icon-btn" data-action="projects-share-peer" data-peer-ip="${escapeHtml(p.ip)}" data-peer-port="${escapeHtml(String(p.port || 0))}" data-peer-host="${escapeHtml(p.hostname || p.ip)}" title="${escapeHtml(t('projects.share_project_with_pc'))}" aria-label="${escapeHtml(t('projects.share_project'))}">📤</button>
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
                    groupTitle(true, t('projects.people_group')) + contactsHtml +
                    groupTitle(true, t('projects.in_network')) + peersHtml;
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

export function toggleContactExtra(id, button) {
    const el = document.getElementById('contact-extra-' + id);
    if (!el) return;
    el.hidden = !el.hidden;
    const open = !el.hidden;
    try { localStorage.setItem(CONTACT_EXTRA_KEY + id, open ? '1' : '0'); } catch (e) { /* private mode */ }
    button.textContent = open ? '▾' : '▸';
    button.setAttribute('aria-expanded', open ? 'true' : 'false');
}

export function restoreContactExtraStates(root) {
    if (!root) return;
    root.querySelectorAll('[id^="contact-extra-"]').forEach(el => {
        const id = el.id.slice('contact-extra-'.length);
        let open = false;
        try { open = localStorage.getItem(CONTACT_EXTRA_KEY + id) === '1'; } catch (e) { /* private mode */ }
        el.hidden = !open;
        const button = el.parentElement?.querySelector(`[data-action="projects-toggle-contact-extra"][data-contact-id="${id}"]`);
        if (button) {
            button.textContent = open ? '▾' : '▸';
            button.setAttribute('aria-expanded', open ? 'true' : 'false');
        }
    });
}

export async function buildConnectionsCards(contacts, peersByDid, peerByContactId) {
    const list = (contacts && contacts.length) ? contacts : (lastContactsCache || []);
    if (!list.length) return '';

    // One shared fetch: connection rows (origins/targets/last activity) keyed
    // by user_id. Falls back to the cache loadContacts populated.
    let connByUser = lastConnectionsCache;
    try {
        const resp = await apiRaw('/api/projects/connections');
        if (resp.ok) {
            const conns = await resp.json().catch(() => []);
            const m = new Map();
            (conns || []).forEach(cn => m.set(cn.user_id, cn));
            connByUser = m;
            // 22.12-02 (D-05): the hub union reads this cache on both
            // sides — the dashboard paint refreshes it like loadContacts.
            setLastConnectionsCache(m);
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
            const r = await apiRaw('/api/contacts/' + c.id + '/shared-projects');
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
            lanHtml = `<div class="contact-lan-row"><span class="label">${escapeHtml(t('projects.in_network'))}:</span> ${escapeHtml(lanPeer.hostname || lanPeer.ip || '')}`
                + `<span class="text-secondary text-xs"> ${escapeHtml(lanPeer.ip || '')}${lanPeer.port ? ':' + lanPeer.port : ''}${lanSeen ? ' · ' + escapeHtml(lanSeen) : ''}</span>`
                + ` <span class="text-secondary text-xs">${escapeHtml(t('projects.in_contacts'))}</span></div>`;
        }
        // 22.12-15 (G-22.12-2-7): single unified LAN card action replaces the
        // coexisting Invitar + Compartir proyecto buttons — one affordance,
        // project picker preserved per D-08, fallback-capable submit path.
        // 23.10: a server contact is a hosting node, not a person. It never
        // gets the "Invitar" affordance; the badge says what it is.
        const isServerContactCard = (c.kind || '') === 'server';
        const serverBadge = isServerContactCard
            ?  `<span class="badge badge-info dash-role-badge">${escapeHtml(t('common.server'))}</span>`
            : '';
        const primaryAction = isServerContactCard
            ? ''
            : buildLanCardAction(c, lanPeer);
        // 23.9: a pending outgoing contact request paints its waiting state on
        // the card, so the requester sees the handshake in flight instead of a
        // dead "Invitar" button or a misleading "sin verificar" chip.
        const outgoingReq = c.did ? outgoingRequestForDid(pendingSharesStore.state, c.did) : null;
        const inviteStateHtml = outgoingReq
            ? `<div class="contact-hub-row"><span class="label">${escapeHtml(t('projects.request_sent_waiting'))}</span> ${escapeHtml(t('projects.request_sent_waiting_detail'))}</div>`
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
                        <button class="btn btn-secondary btn-sm dash-icon-btn contact-alerts-btn" id="contact-alerts-trigger-${c.id}" data-action="contact-alerts" data-remote-user-id="${escapeHtml(String(c.remote_user_id ?? ''))}" title="${escapeHtml(t('projects.view_contact_activity'))}" aria-label="${escapeHtml(t('projects.view_contact_activity'))}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M15 17h5l-1.4-1.4A2 2 0 0 1 18 14.2V11a6 6 0 1 0-12 0v3.2a2 2 0 0 1-.6 1.4L4 17h5"/><path d="M9 17a3 3 0 0 0 6 0"/></svg></button>
                        <button class="btn btn-secondary btn-sm dash-icon-btn contact-edit-btn" data-action="contact-edit" data-contact-id="${escapeHtml(String(c.id))}" title="${escapeHtml(t('projects.edit_name'))}" aria-label="${escapeHtml(t('projects.edit_name'))}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg></button>
                        <button class="btn btn-secondary btn-sm dash-icon-btn" data-action="projects-toggle-contact-extra" data-contact-id="${c.id}" title="${escapeHtml(t('projects.more_info'))}" aria-label="${escapeHtml(t('projects.more_info'))}" aria-expanded="false">⋯</button>
                    </div>
                </div>
                <div id="contact-extra-${c.id}" hidden class="dash-card-submeta" style="margin-top:4px;">
                    ${renderContactHub(c, shared)}
                    ${lanHtml}
                    ${inviteStateHtml ? `<div style="margin-top:4px;">${inviteStateHtml}</div>` : ''}
                </div>
                <div class="contact-save-btns hidden" style="margin-top:6px;display:flex;gap:4px;">
                    <button class="btn btn-primary btn-sm" data-action="contact-save" data-contact-id="${escapeHtml(String(c.id))}">${escapeHtml(t('common.save'))}</button>
                    <button class="btn btn-secondary btn-sm" data-action="contact-cancel" data-contact-id="${escapeHtml(String(c.id))}">${escapeHtml(t('common.cancel'))}</button>
                </div>
            </div>
        `;
    });

    return cards.join('');
}

export function bindConnectionsCards(container) {
    if (!container) return;
    container.querySelectorAll('.connection-card').forEach(card => {
        const id = parseInt(card.dataset.contactId, 10);
        if (id) bindLeaveSharedProjectButtons(card, id);
        bindTailcatRowActions(card);
    });
    // 22.12-02 (D-08): one general person-invite per card — the picker
    // (no default selection) precedes the member/invite modal.
    container.querySelectorAll('[data-action="invite-general"]').forEach(btn => {
        btn.addEventListener('click', (e) => {
            openGeneralInvite(parseInt(e.currentTarget.dataset.contactId, 10));
        });
    });
}

export function waitForProject(projectId) {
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

export async function addPeerAsContact(btn) {
    const did = btn && btn.dataset ? (btn.dataset.peerDid || '') : '';
    const hostname = btn && btn.dataset ? (btn.dataset.peerName || '') : '';
    if (!did) return;
    if (btn) btn.disabled = true;
    try {
        const resp = await apiRaw('/api/contacts');
        const contacts = resp.ok ? await resp.json().catch(() => []) : [];
        const existing = (contacts || []).find(c => c.did && c.did === did);
        if (existing) {
            showToast(t('projects.already_contact_name', { name: existing.display_name || existing.username || t('projects.contact_fallback') }), 'info');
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
            result.outcome === 'duplicate-merged' ? result.message : t('projects.contact_added_named', { name: hostname || t('projects.new_contact') }),
            result.outcome === 'duplicate-merged' ? 'warning' : (result.tone || 'success'),
        );
        await loadDashboard();
    } catch (e) {
        const msg = (e && e.data && e.data.error) || t('projects.connection_error');
        showToast(msg, 'error');
    } finally {
        if (btn) btn.disabled = false;
    }
}

export async function openProjectFolder(id) {
    try {
        const resp = await apiRaw(`/api/projects/open-folder?project_id=${id}`, { method: 'POST' });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || t('projects.open_folder_error'), 'error');
            return;
        }
        const data = await resp.json().catch(() => ({}));
        // Mismo comportamiento esperado que en proyectos remotos: si el backend
        // abre el explorador, mostrar confirmación; si solo devuelve ruta, dar
        // feedback útil sin romper el flujo.
        if (data && (data.opened || data.message === t('projects.folder_opened', {}, 'es'))) {
            showToast(t('projects.folder_opened'), 'success');
            return;
        }
        if (data && data.path) {
            try {
                await copyToClipboard(data.path);
                showToast(t('projects.path_copied_to_clipboard', { path: data.path }), 'info');
                return;
            } catch (_) {}
            const copyBox = prompt(t('projects.copy_path_manually'), data.path);
            if (copyBox !== null) showToast(t('projects.path_ready'), 'info');
            return;
        }
        showToast(t('projects.project_folder_opened'), 'success');
    } catch (e) { showToast(t('error.connection_detail', { message: e.message }), 'error'); }
}

export async function openRemoteProjectFolder(id) {
    try {
        const resp = await apiRaw(`/api/remote-projects/open-folder?id=${id}`, { method: 'POST' });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || t('projects.open_folder_error'), 'error');
            return;
        }
        showToast(t('projects.folder_opened'), 'success');
    } catch (e) { showToast(t('error.connection_detail', { message: e.message }), 'error'); }
}

export async function closeCreatedProject() {
    closeModal('create-project-modal');
    const nameEl = document.getElementById('project-name');
    const descEl = document.getElementById('project-desc');
    const storageEl = document.getElementById('project-storage');
    if (nameEl) nameEl.value = '';
    if (descEl) descEl.value = '';
    if (storageEl) storageEl.value = '';
    markProjectStorageExists(null);
    await loadDashboard();
}

export function matchCreatedProject(list, { name, storage_path: storage, id } = {}) {
    const norm = (s) => String(s || '').trim().replace(/\\/g, '/').toLowerCase();
    const targetStorage = norm(storage);
    const targetName = norm(name);
    if (id) {
        const byId = list.filter(p => p && (p.id === id || p.Id === id || String(p.id) === String(id)));
        return byId.length === 1 ? byId[0] : null;
    }
    const matches = list.filter(p => p && norm(p.name) === targetName && norm(p.storage_path) === targetStorage);
    return matches.length === 1 ? matches[0] : null;
}

export async function reconcileCreatedProject(name, storage, id) {
    showToast(t('projects.verifying_slow'), 'warning');
    let serverReachable = false;
    let matched = null;
    try {
        const listResp = await apiRaw('/api/projects');
        serverReachable = true;
        const list = await listResp.json().catch(() => []);
        matched = matchCreatedProject(list, { name, storage_path: storage, id });
    } catch (err) {
        // The server answered (even non-2xx) -> reachable; only a real
        // network failure leaves serverReachable=false -> "Error de conexión".
        if (err && typeof err.status === 'number') serverReachable = true;
    }
    if (matched) {
        await closeCreatedProject();
        showToast(t('projects.created_slow'), 'success');
        return;
    }
    if (serverReachable) {
        showToast(t('projects.confirm_create_failed'), 'error');
    } else {
        showToast(t('projects.connection_error'), 'error');
    }
}

export async function createProject() {
    const name = document.getElementById('project-name').value;
    const desc = document.getElementById('project-desc').value;
    const storage = document.getElementById('project-storage').value.trim();
    if (!name) { showToast(t('projects.name_required'), 'warning'); return; }
    if (!storage) { showToast(t('projects.location_required'), 'warning'); return; }
    // F-UAT-08 (owner 2026-10-13): project creation scans the manifest and
    // takes seconds — a second click while the first POST is in flight
    // created a duplicate project. In-flight guard, restored on every exit.
    const btn = document.querySelector('#create-project-modal [data-testid="create-project-btn"]');
    if (btn && btn.disabled) return;
    if (btn) { btn.disabled = true; btn.textContent = 'Creando…'; }
    let createdId = null;
    try {
        const response = await apiRaw('/api/projects', {
            method: 'POST',
            body: JSON.stringify({ name, description: desc, storage_path: storage }),
        });
        if (response.ok) {
            try { createdId = (await response.json()).id || null; } catch { createdId = null; }
            if (createdId) {
                await closeCreatedProject();
                return; // fast path: server confirmed creation
            }
            // body parsed but no id: reconcile against server list
            await reconcileCreatedProject(name, storage, null);
            return;
        }
        // real server error (400/403/409/500): keep modal open with server error
        const body = await response.json().catch(() => ({}));
        // 22.11-01 (D-10): the server rejection string IS the UI-SPEC
        // save-time copy — toast it verbatim, never prefixed.
        if (response.status === 400 && body.error && body.error.indexOf('no existe en el servidor') !== -1) {
            showToast(body.error, 'error');
        } else {
            showToast(t('projects.create_error', { message: body.error || response.status }), 'error');
        }
    } catch (e) {
        // local error: timeout/abort/network/malformed -> reconcile with server
        await reconcileCreatedProject(name, storage, createdId);
    } finally {
        if (btn) { btn.disabled = false; btn.textContent = t('common.create'); }
    }
}

export async function openProject(id, name) {
    try {
        const response = await apiRaw(`/api/projects?id=${id}`);
        const project = await response.json();

        openProjectTab(id, name);
        tabStates[`project-${id}`].currentProject = project;
        setCurrentProject(project);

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
                : `<span style="color:var(--warning,#ff9800)">${escapeHtml(t('projects.no_location_assigned'))}</span>`;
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
            btnLock.innerHTML = `<svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 1 1 8 0v4"/></svg><span>${isLocked ? t('projects.locked_badge') : t('projects.lock_badge')}</span>`;
            btnLock.title = isLocked ? t('projects.unlock_title') : t('projects.lock_until_sync');
            btnLock.classList.toggle('is-locked', !!isLocked);
            btnLock.classList.toggle('dash-lock-locked', !!isLocked);
            // EXTRA3: same initialiser as syncLockedUi — locked → btn-warning,
            // unlocked → btn-secondary. No lilac/yellow overlap on first render.
            btnLock.className = `btn ${isLocked ? 'btn-warning dash-lock-locked is-locked' : 'btn-secondary'} btn-sm pd-action-btn`;
            const lockBadgeSlot = document.getElementById(`pd-lock-badge-${tabId}`);
            if (lockBadgeSlot) {
                lockBadgeSlot.innerHTML = isLocked
                    ? `<span class="badge badge-warning dash-lock-badge" title="${escapeHtml(t('projects.locked_until_sync'))}">${escapeHtml(t('projects.locked'))}</span>`
                    : '';
            }
            const lockBanner = document.getElementById(`pd-lock-banner-${tabId}`);
            if (lockBanner) {
                lockBanner.innerHTML = isLocked
                    ? `<div class="lock-banner" style="background:var(--warning);color:var(--warning-text);padding:var(--space-2) var(--space-3);border-radius:var(--radius-md);margin-bottom:var(--space-3);display:flex;align-items:center;gap:var(--space-2);">
                <span aria-hidden="true" style="display:inline-flex;align-items:center;"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 1 1 8 0v4"/></svg></span>
                <strong>${escapeHtml(t('projects.project_blocked_owner_banner'))}</strong> · ${escapeHtml(t('projects.must_sync_to_continue'))}
              </div>`
                    : '';
            }
            syncCambiosUi(id, Number(project.pending_count ?? project.PendingCount ?? 0) || 0, 'owner');
            const cachedProject = dashboardProjectsCache.find(p => p && Number(p.id) === Number(id));
            if (cachedProject) { cachedProject.LockedUntilSynced = !!isLocked; cachedProject.locked_until_synced = !!isLocked; }
        }
        const btnForceSync = document.getElementById(`pd-btn-force-sync-${tabId}`);
        if (btnForceSync) btnForceSync.style.display = authorityOpen ? '' : 'none';
        syncProjectTabBarAffordances(tabId, authorityOpen, project.storage_path || project.path || '');
        const btnSendServer = document.getElementById(`pd-btn-send-server-${tabId}`);
        if (btnSendServer) btnSendServer.style.display = (authorityOpen && matrixActionAllowed(capsOpen, 'host')) ? '' : 'none';
        // 23.4 gap: server send toggle in project tab.
        if (authorityOpen) updateProjectServerToggle(tabId, id);

        setFilesCurrentPath('/');
        tabStates[tabId].filesCurrentPath = '/';
        filesLoadDir();
    } catch (e) { showToast(t('projects.load_error'), 'error'); }
}

export function isProjectLockedState(projectId) {
    const pid = Number(projectId);
    const cached = dashboardProjectsCache.find(p => p && Number(p.id) === pid);
    if (cached) return !!(cached.LockedUntilSynced || cached.locked_until_synced);
    if (currentProject && Number(currentProject.id) === pid) {
        return !!(currentProject.LockedUntilSynced || currentProject.locked_until_synced);
    }
    return false;
}

export function syncCambiosUi(projectId, pendingCount, role = 'owner') {
    document.querySelectorAll(`[data-cambios-btn="${projectId}"][data-cambios-role="${role}"]`).forEach(btn => {
        const n = Number(pendingCount) || 0;
        btn.classList.toggle('has-changes', n > 0);
        let title;
        let aria;
        if (role === 'remote') {
            title = n > 0 ? (n === 1 ? t('projects.review_incoming_change_one') : t('projects.review_incoming_changes_count', { count: n })) : t('projects.no_incoming_changes');
            aria = n > 0 ? (n === 1 ? t('projects.incoming_change_one') : t('projects.incoming_changes_count', { count: n })) : t('projects.no_incoming_changes');
        } else {
            title = n > 0 ? (n === 1 ? t('projects.review_change_one') : t('projects.review_changes_count', { count: n })) : t('projects.no_pending_changes');
            aria = n > 0 ? (n === 1 ? t('projects.pending_change_one') : t('projects.pending_changes_count', { count: n })) : t('projects.no_pending_changes');
        }
        btn.title = title;
        btn.setAttribute('aria-label', aria);
        const core = btn.querySelector('.dash-changes-core');
        if (core) core.textContent = n > 0 ? String(n) : '';
    });
}

export function syncLockedUi(projectId, locked, explicitBtn) {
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
        const title = locked ? t('projects.unlock_title') : t('projects.lock_title');
        btn.title = title;
        btn.setAttribute('aria-label', title);
        // La pestaña del proyecto muestra texto; la tarjeta del dashboard, icono.
        // 25.6-24 (owner gap 2026-12-27): the dashboard card icon must be the
        // standard SVG outline padlock (same markup as the owner-card template),
        // never an emoji glyph — this hydrator repaints the card every poll.
        btn.innerHTML = (btn.id && btn.id.startsWith('pd-btn-lock-'))
            ? `<svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 1 1 8 0v4"/></svg><span>${locked ? t('projects.locked_badge') : t('projects.lock_badge')}</span>`
            : '<svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 1 1 8 0v4"/></svg>';
    });

    document.querySelectorAll(`[data-lock-badge="${pid}"]`).forEach(slot => {
        slot.innerHTML = locked
            ? `<span class="badge badge-warning dash-lock-badge" title="${escapeHtml(t('projects.locked_until_sync'))}">${escapeHtml(t('projects.locked'))}</span>`
            : '';
    });
    document.querySelectorAll(`[data-lock-banner="${pid}"]`).forEach(banner => {
        banner.innerHTML = locked
            ? `<div class="lock-banner" style="background:var(--warning);color:var(--warning-text);padding:var(--space-2) var(--space-3);border-radius:var(--radius-md);margin-bottom:var(--space-3);display:flex;align-items:center;gap:var(--space-2);">
                <span aria-hidden="true" style="display:inline-flex;align-items:center;"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 1 1 8 0v4"/></svg></span>
                <strong>${escapeHtml(t('projects.project_blocked_owner_banner'))}</strong> · ${escapeHtml(t('projects.must_sync_to_continue'))}
              </div>`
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
            btn.title = t('projects.locked_send_blocked');
        } else if (btn.id && btn.id.startsWith('pd-btn-send-server-')) {
            btn.title = t('projects.send_to_server_title');
        } else if ((btn.textContent || '').trim() === t('projects.on_server')) {
            btn.title = t('projects.on_server_title');
        } else {
            btn.title = t('projects.server_available_title');
        }
    });

    // 23.19-fix: "Forzar envío" stays clickable while locked — it is the way
    // out of the lock. It must NOT be repainted as a secondary/disabled-looking
    // button: an owner clicking it thought the control was disabled.
    document.querySelectorAll(`[data-force-sync="${pid}"]`).forEach(btn => {
        btn.classList.add('btn-primary');
        btn.classList.remove('btn-secondary');
        btn.title = t('projects.force_send_title');
    });

    // El switch "Enviar a servidor" de la pestaña recalcula su estado con el
    // mismo dato; mientras esté bloqueado no se ofrece como acción disponible.
    const tabKey = `project-${pid}`;
    if (tabStates && Object.prototype.hasOwnProperty.call(tabStates, tabKey)) {
        updateProjectServerToggle(tabKey, pid);
    }
}

export async function lockProject(projectId, btnEl) {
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
        const resp = await apiRaw(unlocking ? '/api/projects/unlock' : '/api/projects/lock', {
            method: 'POST',
            body: JSON.stringify({ project_id: pid }),
        });
        if (resp.ok) {
            completed = true;
            showToast(unlocking ? t('projects.unlocked') : t('projects.locked'), 'success');
            // EXTRA3: una sola fuente para badge, icono y etiqueta de la pestaña.
            // Antes el `original` podía resucitar la etiqueta vieja al desbloquear.
            syncLockedUi(pid, !unlocking, btn);
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || (unlocking ? t('projects.unlock_error') : t('projects.lock_error')), 'error');
        }
    } catch (e) { showToast(t('projects.connection_error'), 'error'); }
    finally {
        if (btn) {
            btn.disabled = false;
            if (!completed && original !== undefined) btn.innerHTML = original;
        }
    }
}

export async function forceSyncProject(projectId) {
    // 22.8-GAPS G3: parametrizado igual que lockProject — la tarjeta del
    // dashboard pasa su project_id, la toolbar cae a currentProject.
    const pid = projectId ?? currentProject?.id;
    if (!pid) return;
    // 25.6-25 (owner gap): el título por defecto del diálogo de confirmación
    // era la clave cruda; el forzar envío pasa título/acción explícitos.
    if (!await ConfirmationModal.show(t('projects.force_sync_confirm'), { title: t('projects.force_send'), confirmText: t('projects.force_send') })) return;
    const btn = document.getElementById(`pd-btn-force-sync-${activeTabId}`);
    const original = btn?.innerHTML;
    if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spinner-sm"></span> Enviando...'; }
    try {
        const resp = await apiRaw('/api/projects/force-sync', {
            method: 'POST',
            body: JSON.stringify({ project_id: pid }),
        });
        if (resp.ok) {
            // 25.4-02 (D-14/INV-12): the server acknowledged the *start* of the
            // send, not delivery/application; intermediate states are info.
            showToast(t('projects.force_sync_started'), 'info');
            // 23.14-10: the backend now creates an owner_push marker for every
            // collaborator, so refresh the Pendientes window/badge immediately.
            // EXTRA2: también se repinta la tarjeta (chip has-changes) sin
            // esperar al siguiente ciclo del dashboard.
            await refreshPendingState();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || t('projects.send_error'), 'error');
        }
    } catch (e) { showToast(t('projects.connection_error'), 'error'); }
    finally { if (btn) { btn.disabled = false; btn.innerHTML = original; } }
}

export async function deleteProject() {
    if (!currentProject) return;
    if (!await ConfirmationModal.show(t('projects.delete_confirm', { name: currentProject.name }))) return;
    try {
        // Bug 6: a hosted project must also be purged on its custodian.
        // Enqueue the existing delete_hosted_copy command BEFORE deleting the
        // local row: handleDeleteHostedCopy needs the project to still exist.
        // No new endpoint or modal (INV-18); the hub drains the command from
        // the single parking queue (INV-05/06/16).
        let hosted = false;
        try {
            const rpResp = await apiRaw('/api/remote-projects');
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
                showToast(t('projects.server_delete_failed_local_kept'), 'error');
                return;
            }
        }

        const response = await apiRaw(`/api/projects?id=${currentProject.id}`, { method: 'DELETE' });
        if (response.ok) {
            closeTab(activeTabId);
            // `revoke` removes server-side copy; no stronger ack than server returned.
            showToast(hosted ? t('projects.deleted_hosted') : t('projects.deleted'), 'success');
        } else {
            const err = await response.json();
            showToast(translateError(err.error) || t('projects.delete_error'), 'error');
        }
    } catch (e) { showToast(t('projects.connection_error'), 'error'); }
}

export async function loadMembersSidebar(tabId) {
    // 22.10-03 (F-17, D-15): resolve the project for THIS tab first. The
    // global currentProject trails the last-loaded tab, so a sidebar keyed by
    // tabId could otherwise derive isOwner from another tab's project and
    // hide (or leak) Revocar. Falls back to the global exactly as before.
    const project = (typeof tabStates !== 'undefined' && tabStates[tabId] && tabStates[tabId].currentProject) || currentProject;
    if (!project) return;
    try {
        const [membersResp, invitesResp, knownResp] = await Promise.all([
            apiRaw(`/api/projects/members?project_id=${project.id}`),
            apiRaw(`/api/projects/invites?project_id=${project.id}`),
            apiRaw(`/api/projects/known-members?project_id=${project.id}`)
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
            typeof confirmRevokeMember === 'function');

        let html = '';

        // Members section
        if (!members || members.length === 0) {
            html += renderEmptyState({ message: t('projects.no_members') });
        } else {
            html += (members || []).filter(m => {
                // Never show server contacts/users as project members
                if (m.is_server || m.type === 'server') return false;
                const uname = (m.username || m.display_name || '').toLowerCase();
                // Remote-synthesized rows (hosted memberships projected by
                // the backend) are real members: never hide them by name.
                if (!m.remote && uname.includes('servidor')) return false;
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
                const accessLabel = escapeHtml(isOwnerRow ? t('roles.owner') : t('roles.collaborator'));
                const avatarInitial = escapeHtml(rawName ? rawName.charAt(0).toUpperCase() : '');
                const isCurrentUser = m.user_id === currentUser.id;

                // 22.10-03 (F-02, D-07): member→invitation trail, resolved
                // client-side as invites.find(inv.used_by === member.user_id)
                // reusing the used_by/used_at chips the invites section owns.
                // No server column is invented here.
                const originInvite = m.user_id > 0 ? (invites || []).find(inv => inv.used_by === m.user_id) : null;
                let originChip = '';
                if (originInvite) {
                    const when = originInvite.used_at ? escapeHtml(formatLastChecked(originInvite.used_at)) : '';
                    originChip = `<div class="member-origin">De invitación${when ? ` · usada ${when}` : ''}</div>`;
                }

                let actionHtml = '';
                // Remote-synthesized rows (user_id=0, m.remote) have no local
                // user to Enviar against, but the owner CAN revoke them by
                // DID (the backend marks the remote membership revoked and
                // parks a member_revoked notice for the subject). Render
                // Revocar only for those rows — never a dead Enviar.
                if (authorityMembers && !isOwnerRow && !isCurrentUser && m.remote && m.did) {
                    actionHtml = `
                        <button class="btn btn-danger btn-sm" data-action="revoke-member" data-user-id="0" data-did="${escapeHtml(m.did)}" data-user-name="${displayName}">Revocar</button>`;
                } else if (authorityMembers && !isOwnerRow && !isCurrentUser && !m.remote && m.user_id > 0) {
                    // R22-04 force-sync: the owner can push this project's
                    // non-persistent files to a member for review. Enabled
                    // for every non-owner member; the path selection (only
                    // non-persistent, section-filtered) is enforced
                    // server-side by /api/sync/force-push.
                    actionHtml = `
                        <div class="member-row-actions">
                            <button class="btn btn-secondary btn-sm" data-action="force-sync" data-user-id="${m.user_id}" title="${escapeHtml(t('projects.send_non_persistent_for_review', { name: displayName }))}">${escapeHtml(t('common.send'))}</button>
                            <details class="dash-card-overflow member-row-overflow">
                                <summary class="btn btn-secondary btn-sm dash-overflow-toggle" data-action="projects-overflow" aria-label="${escapeHtml(t('common.more_actions'))}" title="${escapeHtml(t('common.more_actions'))}">⋯</summary>
                                <div class="dash-overflow-menu">
                                    <button class="btn btn-danger btn-sm" data-action="revoke-member" data-user-id="${m.user_id}" data-user-name="${displayName}">Revocar</button>
                                </div>
                            </details>
                        </div>`;
                } else if (!authorityMembers && isCurrentUser) {
                    actionHtml = `<button class="btn btn-secondary btn-sm" data-action="leave-project" data-user-id="${m.user_id}">${escapeHtml(t('projects.leave_project'))}</button>`;
                }

                return `
                <div class="member-row">
                    <div class="member-avatar">${avatarInitial}</div>
                    <div class="member-info">
                        <div class="member-name">${displayName} ${isOwnerRow ? `<span style="color:var(--accent);font-size:var(--fs-xs);font-weight:600;">${escapeHtml(t('roles.owner'))}</span>` : ''}</div>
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
                const accessLabel = t('roles.collaborator');
                const expires = escapeHtml(formatLastChecked(inv.expires_at));
                const pending = !inv.used && new Date(inv.expires_at) > new Date();
                let stateChip = '<span class="text-muted">Usada</span>';
                if (pending) {
                    stateChip = '<span class="badge">Pendiente</span>';
                } else if (!inv.used) {
                    stateChip = '<span class="badge-pending">Vencida</span>';
                }
                const copyBtn = pending
                    ? `<button class="btn btn-secondary btn-sm" data-action="copy-invite" data-link="${escapeHtml(shareLink)}" title="${escapeHtml(t('projects.copy_invite_link'))}">${escapeHtml(t('projects.copy_link'))}</button>`
                    : '';
                const deleteBtn = pending
                    ? `<details class="dash-card-overflow member-row-overflow">
                        <summary class="btn btn-secondary btn-sm dash-overflow-toggle" data-action="projects-overflow" aria-label="${escapeHtml(t('common.more_actions'))}" title="${escapeHtml(t('common.more_actions'))}">⋯</summary>
                        <div class="dash-overflow-menu">
                            <button class="btn btn-danger btn-sm" data-action="delete-invite" data-invite-id="${inv.id}" title="${escapeHtml(t('projects.delete_pending_invitation'))}">${escapeHtml(t('common.delete'))}</button>
                        </div>
                    </details>`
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
                        : (inv.used_by ? `${escapeHtml(t('projects.user_generic'))} ${escapeHtml(String(inv.used_by))}` : '');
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
            const dmResp = await apiRaw(`/api/sync/decision-matrix?project_id=${project.id}&role=owner`);
            if (dmResp.ok) {
                const dm = await dmResp.json().catch(() => ({}));
                pendingMemberships = Array.isArray(dm.pending_memberships) ? dm.pending_memberships : [];
            }
        } catch (e) { /* render best effort */ }

        const pendingSummaries = membershipPendingSummary(pendingMemberships, null);
        if (authorityMembers && pendingSummaries.length > 0) {
            html += `<div class="member-section-divider"></div><h4 style="margin:var(--space-3) 0 var(--space-2);">${escapeHtml(t('projects.pending_inclusion'))}</h4>`;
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
                    <div class="invite-actions member-row-actions">
                        <button class="btn btn-primary btn-sm" data-action="act_138" data-did="${escapeHtml(s.did)}" data-change-id="${validChangeId}" data-project-id="${project.id}" title="${escapeHtml(t('projects.include_member'))}">${escapeHtml(t('projects.include'))}</button>
                        <details class="dash-card-overflow member-row-overflow">
                            <summary class="btn btn-secondary btn-sm dash-overflow-toggle" data-action="projects-overflow" aria-label="${escapeHtml(t('common.more_actions'))}" title="${escapeHtml(t('common.more_actions'))}">⋯</summary>
                            <div class="dash-overflow-menu">
                                <button class="btn btn-danger btn-sm" data-action="act_139" data-did="${escapeHtml(s.did)}" data-change-id="${validChangeId}" data-project-id="${project.id}" title="${escapeHtml(t('projects.exclude_member_reason'))}">${escapeHtml(t('projects.exclude'))}</button>
                            </div>
                        </details>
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
                        <div class="member-folder">${origin ? `Colabora en: ${origin}` : t('projects.user_from_your_projects')}</div>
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
                try { dispatchOpenChanges(project.id, undefined, project.global_id || undefined); } catch (err) { /* best effort */ }
            });
        });

        // Event delegation for member actions
        container.querySelectorAll('[data-action="revoke-member"]').forEach(btn => {
            btn.addEventListener('click', (e) => {
                const userId = parseInt(e.currentTarget.dataset.userId, 10);
                const userName = e.currentTarget.dataset.userName;
                const did = e.currentTarget.dataset.did || '';
                // Store target info for the confirm handler
                revokeTarget = { userId, did, userName, projectId: project.id };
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
                if (revokeModal instanceof HTMLDialogElement && typeof revokeModal.showModal === 'function') { if (!revokeModal.open) revokeModal.showModal(); } else { revokeModal.classList.add('active'); }
                trapFocus(revokeModal);
            });
        });
        container.querySelectorAll('[data-action="leave-project"]').forEach(btn => {
            btn.addEventListener('click', async (e) => {
                const userId = parseInt(e.currentTarget.dataset.userId, 10);
                if (!await ConfirmationModal.show(t('projects.leave_confirm'))) return;
                try {
                    const resp = await apiRaw(`/api/projects/members?project_id=${project.id}&user_id=${userId}`, { method: 'DELETE' });
                    if (!resp.ok) {
                        const err = await resp.json().catch(() => ({}));
                        showToast(err.error ? translateError(err.error) : t('projects.leave_error'), 'error');
                        return;
                    }
                    await loadMembersSidebar(activeTabId);
                } catch (err) { showToast(t('projects.leave_error_generic'), 'error'); }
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
                    t('projects.send_changes_confirm', { name }),
                    { title: t('projects.send_changes_title'), confirmText: t('common.send'), variant: 'primary' }
                )) return;
                try {
                    const resp = await apiRaw('/api/sync/force-push', {
                        method: 'POST',
                        body: JSON.stringify({ project_id: currentProject.id, target_user_ids: [userId] })
                    });
                    const data = await resp.json();
                    if (!resp.ok) {
                        showToast(translateError(data.error) || t('projects.send_error'), 'error');
                        return;
                    }
                    const failed = data.failed || [];
                    if (data.enqueued > 0 && failed.length === 0) {
                        showToast(t('projects.schedule_send_ok', { name }), 'success');
                    } else if (data.enqueued > 0) {
                        showToast(t('projects.schedule_send_partial', { ok: data.enqueued, failed: failed.length, reasons: failed.map(f => f.reason).join(', ') }), 'warning');
                    } else {
                        showToast(t('projects.schedule_send_failed', { reasons: failed.map(f => f.reason).join(', ') }), 'error');
                    }
                } catch (err) { showToast(t('projects.connection_error'), 'error'); }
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
                    t('projects.invite_delete_confirm'),
                    { title: t('projects.are_you_sure'), confirmText: t('projects.delete_invite_action'), variant: 'danger' }
                );
                if (!ok) return;
                try {
                    const resp = await apiRaw(
                        `/api/projects/invites?project_id=${project.id}&invite_id=${inviteId}`,
                        { method: 'DELETE' }
                    );
                    if (!resp.ok) {
                        const data = await resp.json().catch(() => ({}));
                        showToast(translateError(data.error) || t('projects.invite_delete_error'), 'error');
                        return;
                    }
                    showToast(t('projects.invite_deleted'), 'success');
                    // Repintar la lista: el modal se recarga entero, con la
                    // invitación ya fuera y el contador al día.
                    await loadMembersSidebar(activeTabId);
                } catch (err) {
                    showToast(t('projects.connection_error'), 'error');
                }
            });
        });
        container.querySelectorAll('[data-action="copy-invite"]').forEach(btn => {
            btn.addEventListener('click', async (e) => {
                const link = e.currentTarget.dataset.link;
                copyToClipboard(link)
                    .then(() => showToast(t('projects.invite_link_copied'), 'success'))
                    .catch(() => showToast(t('projects.invite_link_copy_error'), 'error'));
            });
        });

        container.querySelectorAll('[data-action="invite-known"]').forEach(btn => {
            btn.addEventListener('click', (e) => {
                const userId = parseInt(e.currentTarget.dataset.userId, 10);
                const userName = e.currentTarget.dataset.userName;
                openInviteKnownMember(userId, userName);
            });
        });
    } catch (e) { showToast(t('projects.members_load_error'), 'error'); }
}

export async function confirmRevokeMember() {
    const target = revokeTarget;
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
            ...(target.did ? { did: target.did } : { user_id: target.userId }),
            cleanup_pending: cleanupPending,
            cleanup_incoming: cleanupIncoming,
            cleanup_exclusions: cleanupExclusions,
            force_sync_non_persistent: forceSync
        });
        const resp = await apiRaw(`/api/projects/members?${params.toString()}`, { method: 'DELETE' });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || t('projects.member_revoke_error'), 'error');
            return;
        }
        showToast(`Acceso revocado a ${target.userName || ''}`, 'success');
        await loadMembersSidebar(activeTabId);
    } catch (err) {
        showToast(t('error.connection_detail', { message: err.message }), 'error');
    }
    revokeTarget = null;
}

export function showExclusionsWindow() {
    if (!currentProject) return;
    const modal = document.getElementById('exclusions-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    if (modal instanceof HTMLDialogElement && typeof modal.showModal === 'function') { if (!modal.open) modal.showModal(); } else { modal.classList.add('active'); trapFocus(modal); }
    loadProjectExclusions();
}

export async function loadProjectExclusions() {
    const listEl = document.getElementById('exclusions-list');
    if (!listEl || !currentProject) return;
    try {
        const resp = await apiRaw(`/api/projects/exclusions?project_id=${currentProject.id}`);
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || t('projects.exclusions_load_error'), 'error');
            return;
        }
        const exclusions = await resp.json();
        if (!Array.isArray(exclusions) || exclusions.length === 0) {
            listEl.innerHTML = renderEmptyState({ message: t('projects.no_exclusions') });
            return;
        }
        const capsExclusions = await projectActionCapabilities(currentProject.id);
        const authorityExclusions = hasMatrixAuthority(capsExclusions, currentProject.id);
        listEl.innerHTML = exclusions.map(ex => {
            const path = escapeHtml(ex.resource_path || '');
            const reason = ex.reason ? `<span class="pd-exclusion-reason">${escapeHtml(ex.reason)}</span> · ` : '';
            const when = escapeHtml(formatLastChecked(ex.created_at));
            const undo = authorityExclusions && matrixActionAllowed(capsExclusions, 'exclude')
                ? `<button class="btn btn-secondary btn-sm" data-action="projects-revert-exclusion" data-exclusion-id="${ex.id}">${escapeHtml(t('projects.reinclude'))}</button>`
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
    } catch (e) { showToast(t('projects.exclusions_load_error'), 'error'); }
}

export async function revertProjectExclusion(exclusionId) {
    if (!currentProject) return;
    if (!await ConfirmationModal.show(t('projects.reinclude_confirm'))) return;
    try {
        const resp = await apiRaw(`/api/projects/exclusions?project_id=${currentProject.id}&id=${exclusionId}`, { method: 'DELETE' });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || t('projects.exclusion_revert_error'), 'error');
            return;
        }
        showToast('Contenido re-incluido', 'success');
        // 22.11-05 (D-06): the window list is the only surface now.
        loadProjectExclusions();
    } catch (e) { showToast(t('projects.connection_error'), 'error'); }
}

export function showTrashWindow() {
    if (!currentProject) return;
    const modal = document.getElementById('trash-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    if (modal instanceof HTMLDialogElement && typeof modal.showModal === 'function') { if (!modal.open) modal.showModal(); } else { modal.classList.add('active'); trapFocus(modal); }
    loadProjectTrash();
    loadProjectSnapshots();
}

export async function loadProjectTrash() {
    const listEl = document.getElementById('trash-list');
    const countEl = document.getElementById('trash-count');
    if (!listEl || !currentProject) return;
    try {
        const resp = await apiRaw(`/api/trash?project_id=${currentProject.id}`);
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || t('projects.trash_load_error'), 'error');
            return;
        }
        const payload = await resp.json();
        const items = Array.isArray(payload.items) ? payload.items : [];
        if (countEl) countEl.textContent = items.length > 0 ? `(${items.length})` : '';
        if (items.length === 0) {
            listEl.innerHTML = renderEmptyState({ message: t('projects.trash_empty') });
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
                        <button class="btn btn-secondary btn-sm" data-action="projects-restore-trash" data-item-id="${it.id}">Restaurar</button>
                        <button class="btn btn-danger btn-sm" data-action="projects-purge-trash" data-item-id="${it.id}">Eliminar ya</button>
                    </div>
                </div>`;
        }).join('');
    } catch (e) { showToast(t('projects.trash_load_error'), 'error'); }
}

export async function restoreTrashItem(trashId) {
    if (!currentProject) return;
    try {
        const resp = await apiRaw('/api/trash/restore', { method: 'POST', body: JSON.stringify({ id: trashId }) });
        const data = await resp.json().catch(() => ({}));
        if (!resp.ok) {
            showToast(translateError(data.error) || t('projects.trash_restore_error'), 'error');
            return;
        }
        // El archivo puede aterrizar al lado del original si algo ocupa su
        // sitio; se muestra donde quedo de verdad, no donde se pidio.
        showToast('Restaurado en ' + (data.restored_path || 'tu carpeta'), 'success');
        // 22.11-05 (D-06): refresh the window list, not a tab section.
        loadProjectTrash();
        filesLoadDir();
    } catch (e) { showToast(t('projects.connection_error'), 'error'); }
}

export async function purgeTrashItem(trashId) {
    if (!currentProject) return;
    if (!await ConfirmationModal.show(t('projects.trash_purge_confirm'))) return;
    try {
        const resp = await apiRaw('/api/trash/purge', { method: 'POST', body: JSON.stringify({ id: trashId }) });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || t('projects.trash_delete_error'), 'error');
            return;
        }
        showToast(t('projects.trash_deleted'), 'success');
        // 22.11-05 (D-06): refresh the window list, not a tab section.
        loadProjectTrash();
    } catch (e) { showToast(t('projects.connection_error'), 'error'); }
}

export async function loadProjectSnapshots() {
    const section = document.getElementById('snapshots-section');
    const listEl = document.getElementById('snapshots-list');
    if (!section || !listEl || !currentProject) return;
    try {
        const caps = await projectActionCapabilities(currentProject.id);
        const authority = hasMatrixAuthority(caps, currentProject.id);
        if (!authority) {
            section.hidden = true;
            return;
        }
        section.hidden = false;
        const resp = await apiRaw(`/api/projects/snapshots?project_id=${currentProject.id}`);
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            listEl.innerHTML = renderEmptyState({ message: translateError(err.error) || t('projects.snapshots_load_error') });
            showToast(translateError(err.error) || t('projects.snapshots_load_error'), 'error');
            return;
        }
        const payload = await resp.json();
        const snapshots = Array.isArray(payload.snapshots) ? payload.snapshots : [];
        if (snapshots.length === 0) {
            listEl.innerHTML = renderEmptyState({ message: t('projects.snapshots_empty') });
            return;
        }
        listEl.innerHTML = snapshots.map(snap => {
            const name = escapeHtml(snap.name || '');
            const when = snap.created ? escapeHtml(formatLastChecked(snap.created)) : '';
            const size = escapeHtml(formatBytes(snap.bytes || 0));
            const files = escapeHtml(String(snap.files || 0));
            return `
                <div class="pd-trash-row">
                    <div class="pd-trash-info">
                        <div class="pd-trash-path"><code>${name}</code></div>
                        <div class="pd-trash-meta">${when} · ${size} · ${files} archivos</div>
                    </div>
                    <div class="pd-trash-actions">
                        <button class="btn btn-secondary btn-sm" data-action="projects-restore-snapshot" data-snapshot-name="${name}">Restaurar</button>
                        <button class="btn btn-danger btn-sm" data-action="projects-delete-snapshot" data-snapshot-name="${name}">Eliminar</button>
                    </div>
                </div>`;
        }).join('');
    } catch (e) { showToast(t('projects.snapshots_load_error'), 'error'); }
}

export async function createSnapshot() {
    if (!currentProject) return;
    if (!await ConfirmationModal.show(t('projects.snapshot_create_confirm'), { variant: 'primary' })) return;
    try {
        const resp = await apiRaw('/api/projects/snapshot', { method: 'POST', body: JSON.stringify({ project_id: currentProject.id, name: '' }) });
        const data = await resp.json().catch(() => ({}));
        if (!resp.ok) {
            showToast(translateError(data.error) || t('projects.snapshot_create_error'), 'error');
            return;
        }
        showToast(data.name ? t('projects.snapshot_created_named', { name: data.name }) : t('projects.snapshot_created'), 'success');
        loadProjectSnapshots();
    } catch (e) { showToast(t('projects.snapshot_create_error'), 'error'); }
}

export async function restoreSnapshot(name) {
    if (!currentProject || !name) return;
    if (!await ConfirmationModal.show(t('projects.snapshot_restore_confirm'))) return;
    try {
        const resp = await apiRaw('/api/projects/snapshot/restore', { method: 'POST', body: JSON.stringify({ project_id: currentProject.id, name }) });
        const data = await resp.json().catch(() => ({}));
        if (!resp.ok) {
            showToast(translateError(data.error) || t('projects.snapshot_restore_error'), 'error');
            return;
        }
        showToast(data.safety_snapshot ? t('projects.snapshot_restored_named', { name: data.safety_snapshot }) : t('projects.snapshot_restored'), 'success');
        loadProjectSnapshots();
        filesLoadDir();
    } catch (e) { showToast(t('projects.snapshot_restore_error'), 'error'); }
}

export async function deleteSnapshot(name) {
    if (!currentProject || !name) return;
    if (!await ConfirmationModal.show(t('projects.snapshot_delete_confirm'))) return;
    try {
        const resp = await apiRaw('/api/projects/snapshot/delete', { method: 'POST', body: JSON.stringify({ project_id: currentProject.id, name }) });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || t('projects.snapshot_delete_error'), 'error');
            return;
        }
        showToast(t('projects.snapshot_deleted'), 'success');
        loadProjectSnapshots();
    } catch (e) { showToast(t('projects.snapshot_delete_error'), 'error'); }
}

export function openInviteKnownMember(userId, userName, did, peer, serverUrl, tailcatAddr) {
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
    document.getElementById('invite-project-title').textContent = t('projects.invite_to_name', { name: userName });
    const modal = document.getElementById('invite-project-modal');
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
}

export function resetInviteKnownMember() {
    _inviteKnownDid = '';
    _invitePeer = null;
    _inviteServerUrl = '';
    _inviteTailcatAddr = '';
    const userInput = document.getElementById('invite-known-user');
    if (userInput) userInput.value = '';
    const wrap = document.getElementById('invite-known-user-wrap');
    if (wrap) wrap.style.display = 'none';
    const title = document.getElementById('invite-project-title');
    if (title) title.textContent = t('projects.invite_project_title');
}

export async function openGeneralInvite(contactId) {
    let contact = (typeof lastContactsCache !== 'undefined' && lastContactsCache || []).find(c => c.id === contactId);
    if (!contact) {
        // The dashboard column paints from its own fetch — the config cache
        // may be stale when Conexiones was never opened.
        try {
            const resp = await apiRaw('/api/contacts');
            if (resp.ok) {
                const contacts = await resp.json().catch(() => []);
                contact = (contacts || []).find(c => c.id === contactId);
            }
        } catch (e) { /* falls through to the not-found toast */ }
    }
    if (!contact) { showToast(t('projects.contact_not_found'), 'error'); return; }
    // 22.12-07 (G-22.12-1-4 part 4a): resolve the contact's other-instance
    // address now, while the LAN peer feed is at hand — the invite modal
    // runs later, after the project picker, when the feed is gone. A
    // missing peer stays null: the backend then does the local add and
    // the toast says exactly that.
    let invitePeer = null;
    try {
        const peersResp = await apiRaw('/api/network/peers');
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
        placeholder.textContent = t('projects.pick_project_placeholder');
        sel.appendChild(placeholder);
        try {
            const resp = await apiRaw('/api/projects');
            const projects = resp.ok ? await resp.json().catch(() => []) : [];
            (projects || []).forEach(p => {
                const opt = document.createElement('option');
                opt.value = String(p.id);
                opt.textContent = p.name || t('projects.project_fallback', { id: p.id });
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

export async function confirmGeneralInvite() {
    const target = pendingGeneralInvite;
    if (!target) return;
    const sel = document.getElementById('invite-pick-project');
    const pid = sel ? parseInt(sel.value, 10) : NaN;
    if (!pid) { showToast(t('projects.pick_project_to_invite'), 'warning'); return; }
    const pname = sel.options[sel.selectedIndex] ? sel.options[sel.selectedIndex].textContent : t('projects.project_fallback', { id: pid });
    pendingGeneralInvite = null;
    closeModal('invite-pick-project-modal');
    // The invite modal works on currentProject: open the picked project
    // first, then hand the known person (plus DID) to the modal.
    openProjectTab(pid, pname);
    await waitForProject(pid);
    openInviteKnownMember(target.userId, target.name, target.did, target.peer || null, target.serverUrl || '', target.tailcatAddr || '');
}

export function cancelGeneralInvite() {
    pendingGeneralInvite = null;
    closeModal('invite-pick-project-modal');
}

export async function inviteContact(contactId) {
    const contact = (typeof lastContactsCache !== 'undefined' && lastContactsCache || []).find(c => c.id === contactId);
    if (!contact) { showToast(t('projects.contact_not_found'), 'error'); return; }

    // Symptom 7 gate: never invite a peer that is already a hosted collaborator
    // (a server contact). Derive from hosted rows, never contacts.server_url.
    let _remoteProjectsForGate = [];
    try {
        const _rpResp = await apiRaw('/api/remote-projects');
        if (_rpResp && _rpResp.ok) {
            _remoteProjectsForGate = await _rpResp.json().catch(() => []) || [];
        }
    } catch (e) { /* best effort: fall through to normal flow */ }
    if (isServerContact(contact, _remoteProjectsForGate)) {
        showToast(t('projects.server_contact_info'), 'info');
        return;
    }
    // Symptom 4: "Invitar" sends a PROJECT invitation (project_id > 0) with
    // accept/reject flow — never a bare contact request (project_id = 0).
    // A project must be selected first.
    const project = currentProject;
    if (!project || !project.id) {
        showToast(t('projects.select_project_to_invite'), 'warning');
        return;
    }

    // Resolve destination: LAN DID → fusion IP → server_url → tailcat_addr.
    let peer = null;
    try {
        const peersResp = await apiRaw('/api/network/peers');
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
        showToast(t('projects.no_network_address'), 'warning');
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
        const response = await apiRaw('/api/network/share', {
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
        const directDelivered = response.ok && data && data.directDelivered === true;
        if (directDelivered) {
            showToast(t('projects.invite_delivered'), 'success');
        } else if (parked) {
            if (data.token) renderInviteLinkModal(data);
            showToast(t('projects.invite_prepared'), 'success');
        } else {
            if (response.ok && fb.showLink && data && data.token) renderInviteLinkModal(data);
            showToast(fb.text, fb.kind);
        }
        if (delivered) {
            outgoingContactInvites.add(contactId);
            // Re-paint collaborator rows so the button flips to "Solicitud enviada".
            try { await loadServerDashboard(); } catch (e) { /* best effort */ }
        }
    } catch (e) { showToast(t('error.connection_detail', { message: e.message }), 'error'); }
}

export async function inviteToProject() {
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
            const peersResp = await apiRaw('/api/network/peers');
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
            const response = await apiRaw('/api/projects/members', {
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
                    showToast(t('projects.invite_delivered'), 'success');
                } else if (parked) {
                    if (data.token) renderInviteLinkModal(data);
                    showToast(t('projects.invite_prepared'), 'success');
                } else {
                    if (fb.showLink && data && data.token) renderInviteLinkModal(data);
                    showToast(fb.text, fb.kind);
                }
                await loadMembersSidebar(activeTabId);
            } else {
                showToast(fb.text, fb.kind);
            }
        } catch (e) { showToast(t('error.connection_detail', { message: e.message }), 'error'); }
        if (btn) { btn.disabled = false; btn.textContent = t('share.create_token'); }
        return;
    }

    try {
        const response = await apiRaw('/api/projects/invites', {
            method: 'POST',
            body: JSON.stringify({ project_id: currentProject.id, folder_path: folder, access, joiner_did: _inviteKnownDid || '' }),
        });
        if (response.ok) {
            const invite = await response.json();
            closeModal('invite-project-modal');
            renderInviteLinkModal(invite);
        } else {
            const body = await response.json().catch(() => ({}));
            showToast(t('projects.invite_create_error', { message: body.error || response.status }), 'error');
        }
    } catch (e) { showToast(t('error.connection_detail', { message: e.message }), 'error'); }
    if (btn) { btn.disabled = false; btn.textContent = t('share.create_token'); }
}

export function copyInviteLink() {
    const input = document.getElementById('invite-link-url');
    if (!input) return;
    copyToClipboard(input.value)
        .then(() => closeModal('invite-link-modal'))
        .catch(() => { input.select(); showToast(t('projects.invite_link_copy_error'), 'error'); });
}

export function updateActivityBadge(count) {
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

export function startPingStatusPolling() {
    if (pingStatusPollInterval) clearInterval(pingStatusPollInterval);
    // Initial check
    checkPingStatus();
    // Poll every 30 seconds
    pingStatusPollInterval = setInterval(() => {
        if (currentProject && activeTabId && activeTabId.startsWith('project-')) {
            checkPingStatus().catch(() => {
                // Auth errors handled by apiRaw() redirect; other errors silently ignored
            });
        }
    }, 30000);
}

export function stopPingStatusPolling() {
    if (pingStatusPollInterval) {
        clearInterval(pingStatusPollInterval);
        pingStatusPollInterval = null;
    }
}

export async function checkPingStatus(projectId) {
    const pid = projectId || (currentProject && currentProject.id);
    if (!pid) return;
    try {
        const resp = await apiRaw(`/api/projects/ping-status?project_id=${pid}`);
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

export function showPingToast(incoming, lastPing) {
    const message = incoming === 1
        ? t('projects.ping_one')
        : t('projects.ping_many', { count: incoming });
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
        <button class="btn btn-primary btn-sm" data-action="projects-refresh">Actualizar</button>
        <button class="toast-close" aria-label="${escapeHtml(t('common.close'))}" data-action="act_135">?</button>
    `;
    const container = document.getElementById('toast-container');
    if (container) container.appendChild(toast);
}

export async function refreshProject() {
    if (!currentProject || !activeTabId) return;
    try {
        showToast(t('projects.syncing_with_owner'), 'info');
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
        showToast(t('projects.sync_error', { message: e.message }), 'error');
    }
}

export async function showPersistentPanel(showMarkForm = false, resourcePath = null) {
    if (!currentProject) return;
    const modal = document.getElementById('persistent-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    if (modal instanceof HTMLDialogElement) {
        if (!modal.open) modal.showModal();
    } else {
        modal.classList.add('active');
        trapFocus(modal);
    }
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
            const pathEl = document.getElementById('persistent-mark-path');
            if (pathEl) {
                if (pathEl.tagName === 'INPUT' || pathEl.tagName === 'TEXTAREA') {
                    pathEl.value = pathToUse || '';
                } else {
                    pathEl.textContent = pathToUse || '';
                }
            }
            selectedPersistentKind = 'persistent';
            const markSection = document.getElementById('persistent-mark');
            markSection.querySelectorAll('.persistent-kind-chip').forEach(chip => {
                chip.setAttribute('aria-pressed', chip.dataset.kind === 'persistent' ? 'true' : 'false');
                chip.classList.toggle('btn-primary', chip.dataset.kind === 'persistent');
                chip.classList.toggle('btn-secondary', chip.dataset.kind !== 'persistent');
            });
            markSection.onclick = (e) => {
                const chip = e.target.closest('.persistent-kind-chip');
                if (!chip) return;
                selectedPersistentKind = chip.dataset.kind;
                markSection.querySelectorAll('.persistent-kind-chip').forEach(c => {
                    c.setAttribute('aria-pressed', c.dataset.kind === selectedPersistentKind ? 'true' : 'false');
                    c.classList.toggle('btn-primary', c.dataset.kind === selectedPersistentKind);
                    c.classList.toggle('btn-secondary', c.dataset.kind !== selectedPersistentKind);
                });
            };
        }
    } else {
        markSection.hidden = true;
    }
    const container = document.getElementById('persistent-list');
    container.setAttribute('aria-live', 'polite');
    container.setAttribute('aria-label', 'Recursos persistentes');
    container.innerHTML = renderSkeletonList(5);
    try {
        const resp = await apiRaw(`/api/projects/persistent?project_id=${currentProject.id}`);
        const list = await resp.json();
        if (!list || list.length === 0) {
            container.innerHTML = renderEmptyState({ message: t('projects.no_protected_resources') });
        } else {
            container.innerHTML = list.map(r => {
                const kindLabel = r.kind === 'project_file' ? t('projects.project_file_kind') : t('server.rule_persistent');
                const kindClass = r.kind === 'project_file' ? ' persistent-kind--project' : '';
                // 22-14: every persistent resource is auto-synced, so the
                // badge is unconditional (no per-row flag to consult).
                const autoLabel = ` ? <span class="persistent-autosync-on">${escapeHtml(t('projects.auto_sync_enabled'))}</span>`;
                const attrPath = escapeHtml(r.resource_path);
                // 261215-u5o (INV-11/13): unmark is owner-only backend-side, so
                // Quitar renders only for the authority (list stays readable).
                const quitarBtn = authorityPersistent
                    ? `<button class="btn btn-danger btn-sm" data-action="projects-unmark-persistent" data-attr-path="${attrPath}">${escapeHtml(t('common.remove'))}</button>`
                    : '';
                return `
                <div class="member-row" style="border-bottom:1px solid var(--border); padding:var(--space-4) 0;">
                    <div class="member-info">
                        <div class="member-name"><code style="color:var(--accent)">${escapeHtml(r.resource_path)}</code> <span class="persistent-kind${kindClass}">${kindLabel}</span></div>
                        <div class="member-folder">Protegido por ${escapeHtml(r.username)} desde ${new Date(r.created_at).toLocaleDateString('es-ES')}${autoLabel}</div>
                    </div>
                    ${quitarBtn}
                </div>
                `;
            }).join('');
        }
    } catch (e) { container.innerHTML = renderEmptyState({ message: t('projects.persistent_load_error'), hint: t('projects.persistent_load_hint'), action: { variant: 'outline', dataAction: 'projects-persistent', text: t('common.retry') } }); }
}

export async function confirmMarkPersistent() {
    if (!currentProject) return;
    const pathEl = document.getElementById('persistent-mark-path');
    const resourcePath = (pathEl?.value ?? pathEl?.textContent ?? '').trim();
    const kind = selectedPersistentKind;
    const kindLabel = kind === 'project_file' ? t('projects.project_file_kind') : t('server.rule_persistent');
    const message = t('projects.mark_persistent_confirm', { path: resourcePath, kind: kindLabel });
    if (!await ConfirmationModal.show(message, { variant: 'primary' })) return;
    try {
        const resp = await apiRaw('/api/projects/persistent', {
            method: 'POST',
            body: JSON.stringify({ project_id: currentProject.id, resource_path: resourcePath, kind }),
        });
        if (resp.ok) {
            await showPersistentPanel(false);
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(translateError(err.error) || t('projects.persistent_mark_error'), 'error');
        }
    } catch (e) { showToast(t('projects.connection_error'), 'error'); }
}

export async function unmarkPersistent(resourcePath) {
    if (!currentProject) return;
    if (!await ConfirmationModal.show(t('projects.unmark_persistent_confirm', { path: resourcePath }))) return;
    try {
        const resp = await apiRaw(`/api/projects/persistent?project_id=${currentProject.id}&resource_path=${encodeURIComponent(resourcePath)}`, {
            method: 'DELETE',
        });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error ? translateError(err.error) : t('projects.unmark_persistent_error'), 'error');
            return;
        }
        await showPersistentPanel();
        filesLoadDir();
    } catch (e) { showToast(t('projects.persistent_unmark_error_toast'), 'error'); }
}

