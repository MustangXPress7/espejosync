// 24.10-01 (tracer): project-tab management + navigation moved out of app.js.
// 24.14-03: the former dependency-bag parameter is gone — every exported
// signature reads shared state from features/shell/app-state.js (live
// bindings) and page loaders from their owning modules (projects-dashboard
// for project/dashboard data, inbox-parking for the inbox panels). This
// module never imports app.js (no cycle through the shell; the bundle-local
// cycle with projects-dashboard is function-declaration-only and verified
// by build + tests). The conexion loaders still live in app.js until the
// network/users plan (24.14-04) moves them, so that one branch crosses via
// a synchronous document CustomEvent the shell listens to — a transitional
// bridge, not a contract. esbuild inlines this module into the app.js
// bundle, so the data-action contracts are unchanged.
//
// Tab state is owned here and imported back as live bindings:
// openTabs/activeTabId are only reassigned by this module, tabStates is only
// mutated in place, so importers always see current values.
import { currentProject, filesCurrentPath, setCurrentProject, setFilesCurrentPath, serverMode, lastContactsCache } from '../shell/app-state.js';
import { loadDashboard, loadProjectTabData, loadRemoteProjectTabData, stopPingStatusPolling, cancelParkingEntry, ownerProjectSyncChipHtml } from '../projects/projects-dashboard.js';
import { shortContactDID } from '../../ui/render-helpers.js';
import {
    loadPendingInboxPanel as _loadPendingInboxPanel,
    startInboxPolling as _startInboxPolling,
    loadParkingInTransitPanel as _loadParkingInTransitPanel,
    startParkingInTransitPolling as _startParkingInTransitPolling,
    refreshInboxBadge as _refreshInboxBadge,
} from '../sync/inbox-parking.js';
import { apiRaw } from '../../core/api.js';
import { escapeHtml } from '../../lib/escape.js';
import { initProjectDetailRules } from '../projects/detail.js';
import { renderCancelButton, isCancellableParkingEntry, getParkingStateLabel, getParkingSourceLabel, getParkingSourceBadge, renderCapacityWarning } from '../sync/parking-view.js';
import { t } from '../../lib/i18n.js';

export let openTabs = [];       // [{id, type, label, projectId|remoteId}]
export let activeTabId = null;  // 'dashboard' | 'conexion' | projectId | project-remote-<id>
export const tabStates = {};    // { [tabId]: { currentProject, filesCurrentPath, ... } }

// Inbox/parking loaders keep their deps signature until 24.14-06; the bag
// is built here from real imports at call time (live server-mode getter,
// never a by-value snapshot — a runtime mode flip must be seen on the next
// load, WR-01).
function inboxDeps() {
    return {
        api: apiRaw, escapeHtml, shortContactDID, cancelParkingEntry,
        renderCancelButton, isCancellableParkingEntry, getParkingStateLabel,
        getParkingSourceLabel, getParkingSourceBadge, renderCapacityWarning,
        loadDashboard,
        getServerMode: () => serverMode, getLastContactsCache: () => lastContactsCache,
    };
}

// 23.17-05 (ARIA tabs decision, in English per repo convention): switchTab only
// swaps the `active` class between [data-tab-content] panels of this same
// document — it never changes a route. The view bar is therefore a tablist
// (role=tablist/tab + aria-selected), NOT <nav aria-label> + aria-current=page.
// The discarded alternative was the navigation pattern, rejected because this
// is an in-place panel switch, no route change.
export function switchTab(tabId) {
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
        setCurrentProject(tabStates[tabId].currentProject);
        setFilesCurrentPath(tabStates[tabId].filesCurrentPath);
    } else {
        setCurrentProject(null);
        setFilesCurrentPath('/');
    }

    loadTabData(tabId);
    saveTabs();
}

export function loadTabData(tabId) {
    if (tabId === 'dashboard') {
        // 23.1-02: loadDashboard dispara loadServerDashboard cuando serverMode,
        // evitando la carga doble de antes (aquí + dentro de loadDashboard).
        loadDashboard();
        _refreshInboxBadge(inboxDeps());
        _loadParkingInTransitPanel(inboxDeps());
        _startParkingInTransitPolling(inboxDeps());
        // 23.8-05: en modo servidor el panel del inbox se refresca al entrar al
        // dashboard (el polling vive detrás de inboxPollingStarted, sin duplicar).
        if (serverMode) {
            _loadPendingInboxPanel(inboxDeps());
            _startInboxPolling(inboxDeps());
        }
    } else if (tabId === 'conexion') {
        // Transitional bridge (24.14-03): the conexion loaders still live in
        // app.js; the shell listener runs them synchronously in this same
        // dispatch. 24.14-04 moves the bodies and this branch imports them.
        document.dispatchEvent(new CustomEvent('espejo:load-connections-data'));
    } else if (tabId.startsWith('project-remote-')) {
        // F-22.10-28: datos desde /api/remote-projects por id remoto, NUNCA
        // /api/projects?id= (colision de ids con proyectos locales).
        loadRemoteProjectTabData(tabId);
    } else {
        loadProjectTabData(tabId);
    }
}

// 23.19-06 (D-07): las restricciones de colaborador viven en la ventana
// "Reglas" del proyecto. Se reini­cializa para cada proyecto al abrir la pestaña.
// 24.21-rectificacion: se restaura como ventana/modal (no inline bajo el explorador).
export async function loadProjectExtensionRules(tabId) {
    let modal = document.getElementById('project-rules-modal');
    if (!modal) {
        modal = document.createElement('dialog');
        modal.id = 'project-rules-modal';
        modal.className = 'modal';
        modal.setAttribute('aria-labelledby', 'project-rules-title');
        modal.innerHTML = `
          <div class="modal-content u-max-w-640">
            <div class="modal-header">
              <h3 id="project-rules-title">${escapeHtml(t('projects.rules_window_title'))}</h3>
              <button type="button" class="modal-close" data-action="project-rules-close" aria-label="${escapeHtml(t('common.close'))}" title="${escapeHtml(t('common.close'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>
            </div>
            <div class="modal-body u-p-3">
              <div id="rules-extension-content"></div>
            </div>
          </div>`;
        document.body.appendChild(modal);
        modal.querySelector('[data-action="project-rules-close"]')?.addEventListener('click', () => modal.close());
        modal.addEventListener('click', (ev) => { if (ev.target === modal) modal.close(); });
    }
    const container = modal.querySelector('#rules-extension-content');
    const projectId = parseInt(String(tabId).replace('project-', ''), 10);
    if (!Number.isFinite(projectId) || !container) return;
    return initProjectDetailRules(projectId, container);
}

export function openProjectRulesModal() {
    const modal = document.getElementById('project-rules-modal');
    if (modal && typeof modal.showModal === 'function') {
        modal.showModal();
    }
}

export function createProjectTabContent(tabId) {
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
    // 24.14-03: every formerly-inline handler is now a data-action whose
    // context (project id / tab id) travels in escaped data-* attributes
    // and is read from the dataset by the projects-actions handlers ? no
    // id is interpolated into executable handler code.
    // 25.6-21: rendered from the SAME builder/resolver/cache the dashboard
    // owner card uses (ownerProjectSyncChipHtml → resolveOwnerSyncState +
    // dashboardDataLoadedCache). It is painted once here, so
    // refreshProjectTabSyncChips() (invoked by loadDashboard and
    // loadProjectTabData) re-renders it when evidence arrives or changes —
    // otherwise the tab chip froze in `Comprobando…` while the dashboard
    // card showed the real state (INV-12: states come from evidence only).
    const ownerSyncChip = ownerProjectSyncChipHtml(
        projectId,
        `data-role="owner" data-project-id="${projectId}"`,
    );
    const ownerRoleIcon = `<span class="dash-role-icon dash-role-circle" aria-label="${escapeHtml(t('projects.role_own_badge'))}" title="${escapeHtml(t('projects.role_own_badge'))}"><svg aria-hidden="true" focusable="false" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7l4 4 5-7 5 7 4-4v10H3z"/><path d="M3 17h18"/></svg></span>`;

    // 25.6-14/17 (owner 2026-12-26): Row 1 = exact replica of owner card structure
    // (25.6-13). Left/top: name + purple role circle + Al dia chip.
    // Right/bottom: force-send + open-folder + lock + cambios.
    // Same data-actions/handlers/ids. Row 2 = ONLY discrete icon buttons (no visible
    // text), aria-label/title i18n, for secondary owner actions. Custodio ("Subir a
    // custodio") lives here in row 2 (secondary), icon-only, hidden by default and
    // shown only when a REAL server exists (accepted custodian contact; see
    // server-share.js updateProjectServerToggle). 25.6-17 owner: NOT in dashboard,
    // NOT in row 1. INV-18: removes the bloated expanded text action bars from 25.6-08
    // (named text buttons "Invitar miembro", "Cambiar ubicaci?n", "Exclusiones",
    // "Papelera", "Reglas extensi?n general", "Reglas extensi?n selectiva",
    // "Restricciones por colaborador", "Corona", "Eliminar" as text bars) and fuses
    // them into row 2 icon-only actions; keeps real handlers.
    // 2026-12-30 (owner): the project tab's Cambios action is a plain labeled
    // button with icon + count badge instead of the ring-only control (the
    // dashboard owner card keeps the ring). The redundant explorer <h3> was
    // removed so the action bar and file explorer sit closer together.
    // 25.6-22 (owner 2026-12-27): .pd-project-top is the horizontal split of
    // the project tab. Desktop (>=769px) gives 2/3 to the block that holds
    // the options row (.pd-project-card-bar) and 1/3 to the members panel
    // (.pd-sidebar), which becomes the right rail. Same markup, ids and
    // data-actions as before (INV-13): only the wrapper and the sidebar
    // position move; vertical stacking (<=768px) keeps the original order.
    div.innerHTML = `
        <div class="pd-project-top">
        <div class="dash-card project-card pd-project-card-bar" data-role="owner" data-project-id="${projectId}" data-tab-id="${tabId}">
            <div class="dash-card-head dash-owner-row">
                <div class="dash-card-identity dash-owner-left">
                    <span class="dash-card-name" id="pd-name-${tabId}" title="${escapeHtml(project ? project.name : '')}">${escapeHtml(project ? project.name : '')}</span>
                    ${ownerRoleIcon}
                    ${ownerSyncChip}
                    <span class="pd-lock-badge-slot" id="pd-lock-badge-${tabId}" data-lock-badge="${projectId}"></span>
                </div>
                <div class="dash-card-actions dash-owner-right">
                    <button type="button" class="btn btn-primary btn-sm pd-action-btn" id="pd-btn-force-sync-${tabId}" data-force-sync="${projectId}" data-action="projects-force-sync" data-tab-id="${tabId}" data-project-id="${projectId}" title="${escapeHtml(t('projects.force_send'))}" aria-label="${escapeHtml(t('projects.force_send'))}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="M7 8l5-5 5 5"/><path d="M5 21h14"/></svg><span>${escapeHtml(t('projects.force_send'))}</span></button>
                    <button type="button" class="btn btn-secondary btn-sm pd-action-btn" id="pd-btn-open-folder-${tabId}" data-action="projects-open-folder" data-project-id="${projectId}" title="${escapeHtml(t('projects.open_folder'))}" aria-label="${escapeHtml(t('projects.open_folder'))}" style="display:none;"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7h5l2 2h11v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg><span>${escapeHtml(t('projects.open_folder'))}</span></button>
                    <button type="button" class="btn btn-secondary btn-sm pd-action-btn" id="pd-btn-lock-${tabId}" data-lock-project="${projectId}" data-action="projects-lock" data-project-id="${projectId}" role="switch" aria-checked="false" title="${escapeHtml(t('projects.lock_until_sync'))}" aria-label="${escapeHtml(t('projects.lock_until_sync'))}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 1 1 8 0v4"/></svg><span>${escapeHtml(t('projects.lock_badge'))}</span></button>
                    <button type="button" class="btn btn-secondary btn-sm dash-cambios-btn dash-changes-control pd-changes-btn" id="pd-btn-cambios-${tabId}" data-cambios-btn="${projectId}" data-cambios-role="owner" data-action="projects-open-changes" data-project-id="${projectId}" title="${escapeHtml(t('projects.no_pending_changes'))}" aria-label="${escapeHtml(t('projects.no_pending_changes'))}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M9 6h11"/><path d="M9 12h11"/><path d="M9 18h11"/><path d="m3 6 1.5 1.5L7 5"/><path d="m3 12 1.5 1.5L7 11"/><path d="m3 18 1.5 1.5L7 17"/></svg><span class="pd-changes-label">${escapeHtml(t('projects.changes'))}</span><span class="dash-changes-core"></span></button>
                </div>
            </div>
            <div id="pd-lock-banner-${tabId}" data-lock-banner="${project ? project.id : ''}"></div>
            <div class="pd-row2-icons" role="group" aria-label="${escapeHtml(t('common.options'))}">
                <div class="pd-row2-group" role="group" aria-label="${escapeHtml(t('projects.invite_member'))}">
                    <button type="button" class="btn btn-secondary btn-icon dash-icon-btn pd-row2-icon dash-host-toggle dash-host-available dash-host-local dash-send-accent dash-upload-custodian" id="pd-btn-send-server-${tabId}" data-custodian-icon="1" data-send-server-project="${projectId}" data-action="projects-send-server" data-project-id="${projectId}" title="${escapeHtml(t('projects.upload_to_custodian'))}" aria-label="${escapeHtml(t('projects.upload_to_custodian'))}" style="display:none;"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="M7 8l5-5 5 5"/><path d="M5 21h14"/></svg></button>
                    <button type="button" class="btn btn-secondary btn-icon dash-icon-btn pd-row2-icon pd-row2-icon-invite" id="pd-btn-invite-${tabId}" data-action="projects-invite" data-project-id="${projectId}" aria-label="${escapeHtml(t('projects.invite_member'))}" title="${escapeHtml(t('projects.invite_member'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><line x1="19" y1="8" x2="19" y2="14"/><line x1="22" y1="11" x2="16" y2="11"/></svg></button>
                    <button type="button" class="btn btn-secondary btn-icon dash-icon-btn pd-row2-icon" id="pd-btn-relocate-${tabId}" data-action="act_134" data-project-id="${projectId}" aria-label="${escapeHtml(t('projects.change_location'))}" title="${escapeHtml(t('projects.change_location'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20h16"/><path d="M12 4v10"/><path d="m8 8 4-4 4 4"/><path d="M6 14h12v6H6z"/></svg></button>
                </div>
                <span class="pd-row2-sep" aria-hidden="true"></span>
                <div class="pd-row2-group" role="group" aria-label="${escapeHtml(t('files.title'))}">
                    <button type="button" class="btn btn-secondary btn-icon dash-icon-btn pd-row2-icon" id="pd-btn-exclusions-${tabId}" data-action="projects-exclusions" data-project-id="${projectId}" aria-label="${escapeHtml(t('projects.exclusions'))}" title="${escapeHtml(t('projects.exclusions'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/><line x1="4" y1="4" x2="20" y2="20"/></svg></button>
                    <button type="button" class="btn btn-secondary btn-icon dash-icon-btn pd-row2-icon" id="pd-btn-trash-${tabId}" data-action="projects-trash" data-project-id="${projectId}" aria-label="${escapeHtml(t('projects.trash'))}" title="${escapeHtml(t('projects.trash'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/><line x1="10" y1="11" x2="10" y2="17"/><line x1="14" y1="11" x2="14" y2="17"/></svg></button>
                    <button type="button" class="btn btn-secondary btn-icon dash-icon-btn pd-row2-icon" id="pd-btn-rules-global-${tabId}" data-action="projects-rules-global" data-project-id="${projectId}" aria-label="${escapeHtml(t('projects.rules_extension_general'))}" title="${escapeHtml(t('projects.rules_extension_general'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><line x1="21" y1="4" x2="14" y2="4"/><line x1="10" y1="4" x2="3" y2="4"/><line x1="21" y1="12" x2="12" y2="12"/><line x1="8" y1="12" x2="3" y2="12"/><line x1="21" y1="20" x2="16" y2="20"/><line x1="12" y1="20" x2="3" y2="20"/><line x1="14" y1="2" x2="14" y2="6"/><line x1="8" y1="10" x2="8" y2="14"/><line x1="16" y1="18" x2="16" y2="22"/></svg></button>
                    <button type="button" class="btn btn-secondary btn-icon dash-icon-btn pd-row2-icon" id="pd-btn-rules-selective-${tabId}" data-action="projects-rules-selective" data-project-id="${projectId}" aria-label="${escapeHtml(t('projects.rules_extension_selective'))}" title="${escapeHtml(t('projects.rules_extension_selective'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M7 12h10"/><path d="M10 18h4"/></svg></button>
                    <button type="button" class="btn btn-secondary btn-icon dash-icon-btn pd-row2-icon" id="pd-btn-rules-collab-${tabId}" data-action="projects-rules-collaborator" data-project-id="${projectId}" aria-label="${escapeHtml(t('projects.collaborator_rules_title'))}" title="${escapeHtml(t('projects.collaborator_rules_title'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2l7 4v5c0 5-3.5 7.5-7 9-3.5-1.5-7-4-7-9V6z"/><path d="M9 12l2 2 4-5"/></svg></button>
                </div>
                <span class="pd-row2-sep" aria-hidden="true"></span>
                <div class="pd-row2-group" role="group" aria-label="${escapeHtml(t('projects.crown'))}">
                    <button type="button" class="btn btn-secondary btn-icon dash-icon-btn pd-row2-icon" id="pd-btn-corona-${tabId}" data-action="projects-crown" data-project-id="${projectId}" aria-label="${escapeHtml(t('projects.crown'))}" title="${escapeHtml(t('projects.crown'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7l4 4 5-7 5 7 4-4v10H3z"/><path d="M3 17h18"/></svg></button>
                </div>
                <span class="pd-row2-sep" aria-hidden="true"></span>
                <div class="pd-row2-group" role="group" aria-label="${escapeHtml(t('common.delete'))}">
                    <button type="button" class="btn btn-secondary btn-icon dash-icon-btn pd-row2-icon pd-row2-icon-danger" id="pd-btn-delete-${tabId}" data-action="projects-delete" data-project-id="${projectId}" aria-label="${escapeHtml(t('common.delete'))}" title="${escapeHtml(t('common.delete'))}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="m15 9-6 6"/><path d="m9 9 6 6"/></svg></button>
                </div>
            </div>
            <div class="pd-bar-meta" id="pd-meta-${tabId}" hidden>
                <span id="pd-desc-${tabId}"></span>
                <span id="pd-storage-${tabId}" class="flex items-center gap-2"></span>
            </div>
        </div>
        <div class="project-detail-layout">
            <div class="pd-explorer">
                <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:8px;">
                    <span id="pd-breadcrumb-${tabId}" style="display:inline-flex;gap:4px;align-items:center;"></span>
                </div>
                <div class="explorer-toolbar" id="pd-explorer-toolbar-${tabId}" style="margin-bottom:8px;">
                    <div class="files-toolbar-left" style="display:flex;gap:var(--space-2);align-items:center;flex-wrap:wrap;">
                        <button type="button" class="btn btn-secondary btn-sm file-view-toggle" data-action="files-view-mode" data-view-mode="grid" title="${escapeHtml(t('files.view_mode_grid'))}" aria-label="${escapeHtml(t('files.view_mode_grid'))}" aria-pressed="false">
                            <svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/></svg>
                        </button>
                        <button type="button" class="btn btn-secondary btn-sm file-view-toggle" data-action="files-view-mode" data-view-mode="list" title="${escapeHtml(t('files.view_mode_list'))}" aria-label="${escapeHtml(t('files.view_mode_list'))}" aria-pressed="false">
                            <svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="3" y1="6" x2="21" y2="6"/><line x1="3" y1="12" x2="21" y2="12"/><line x1="3" y1="18" x2="21" y2="18"/></svg>
                        </button>
                        <select id="pd-files-sort-${tabId}" class="btn btn-secondary btn-sm" data-action="files-sort-change" data-tab-id="${tabId}" aria-label="${escapeHtml(t('files.sort_by'))}">
                            <option value="name-asc">${escapeHtml(t('files.sort_name_asc'))}</option>
                            <option value="name-desc">${escapeHtml(t('files.sort_name_desc'))}</option>
                            <option value="size-asc">${escapeHtml(t('files.sort_size_asc'))}</option>
                            <option value="size-desc">${escapeHtml(t('files.sort_size_desc'))}</option>
                            <option value="date-asc">${escapeHtml(t('files.sort_date_asc'))}</option>
                            <option value="date-desc">${escapeHtml(t('files.sort_date_desc'))}</option>
                        </select>
                        <input type="search" id="pd-files-filter-${tabId}" class="files-filter-input" data-files-filter="1" data-tab-id="${tabId}" placeholder="${escapeHtml(t('files.filter_placeholder'))}" aria-label="${escapeHtml(t('files.filter_aria'))}" autocomplete="off">
                        <label class="files-grid-select-all hidden" id="pd-check-all-grid-wrap-${tabId}">
                            <input type="checkbox" id="pd-check-all-grid-${tabId}" data-action="files-toggle-select-all" data-tab-id="${tabId}" aria-label="${escapeHtml(t('files.select_all'))}">
                            <span>${escapeHtml(t('files.select_all'))}</span>
                        </label>
                        <span class="files-toolbar-sep" style="margin:0 var(--space-2);"></span>
                    </div>
                    <div class="bulk-action-bar hidden" id="pd-bulk-bar-${tabId}" aria-label="${escapeHtml(t('files.bulk_actions_aria'))}">
                        <div class="bulk-search" style="display:flex;align-items:center;gap:var(--space-2);">
                            <input type="text" class="bulk-search-input" id="pd-bulk-search-${tabId}" placeholder="${escapeHtml(t('files.search_selection_placeholder'))}" aria-label="${escapeHtml(t('files.search_selection_aria'))}" autocomplete="off" data-bulk-search="1" data-tab-id="${tabId}">
                            <span class="bulk-search-count" id="pd-bulk-search-count-${tabId}" style="font-size:var(--fs-sm);color:var(--text-secondary);white-space:nowrap;"></span>
                        </div>
                        <span class="bulk-count" id="pd-bulk-count-${tabId}">${escapeHtml(t('files.selected_none'))}</span>
                        <div class="bulk-actions">
                            <button class="btn btn-secondary btn-sm" data-action="files-bulk-edit" data-tab-id="${tabId}">${escapeHtml(t('common.edit'))}</button>
                            <button class="btn btn-danger btn-sm" data-action="files-bulk-action" data-tab-id="${tabId}" data-bulk-action="delete">Eliminar</button>
                            <button class="btn btn-primary btn-sm" data-action="files-bulk-action" data-tab-id="${tabId}" data-bulk-action="persistent">${escapeHtml(t('server.rule_persistent'))}</button>
                            <button class="btn btn-secondary btn-sm" data-action="files-bulk-action" data-tab-id="${tabId}" data-bulk-action="project_file">${escapeHtml(t('server.rule_project'))}</button>
                        </div>
                    </div>
                </div>
                <!-- Drop zone retirado: la gesti?n de archivos se hace desde la carpeta de sync -->
                <div class="file-drop-overlay hidden" id="pd-drop-overlay-${tabId}">${escapeHtml(t('files.drop_files_here'))}</div>
                <table class="table"><thead><tr><th><input type="checkbox" id="pd-check-all-${tabId}" data-action="files-toggle-select-all" data-tab-id="${tabId}" aria-label="${escapeHtml(t('files.select_all'))}"></th><th>${escapeHtml(t('common.name'))}</th><th>${escapeHtml(t('files.type_app') || t('common.type'))}</th><th>${escapeHtml(t('common.size'))}</th><th>${escapeHtml(t('common.date'))}</th></tr></thead><tbody id="pd-file-list-${tabId}"></tbody></table>
                <!-- 22.11-05 (D-06): Exclusiones y Papelera viven en sus ventanas
                     propias (acciones de fila 2 icon-only) y nunca como secciones inline. -->
            </div>
        </div>
        <aside class="pd-sidebar" id="pd-sidebar-${tabId}">
            <h3>${escapeHtml(t('projects.members'))}</h3>
            <div id="pd-members-${tabId}" class="pd-sidebar-members" aria-label="${escapeHtml(t('projects.project_members_aria'))}"></div>
        </aside>
        </div>
    `;
    container.appendChild(div);
    return div;
}

export function createRemoteProjectTabContent(tabId) {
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
                <div id="rp-lock-banner-${tabId}"></div>
                <p id="rp-server-${tabId}" class="dash-card-meta"></p>
                <p id="rp-local-${tabId}" class="dash-card-meta"></p>
                <div id="rp-conn-${tabId}" class="dash-card-meta">${escapeHtml(t('projects.remote_connection_status_hint'))}</div>
                <div class="toolbar">
                    <button class="btn btn-primary btn-sm" id="rp-btn-push-${tabId}" data-action="projects-remote-push" data-remote-id="${remoteId}">${escapeHtml(t('projects.send_changes'))}</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-pull-${tabId}" data-action="projects-remote-pull" data-remote-id="${remoteId}">${escapeHtml(t('projects.update_receive'))}</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-review-${tabId}" data-action="projects-remote-review" data-remote-id="${remoteId}" title="${escapeHtml(t('projects.review_with_owner_title'))}">⚖️ ${escapeHtml(t('projects.review'))}</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-backup-${tabId}" data-action="projects-remote-backup" data-remote-id="${remoteId}">${escapeHtml(t('projects.copies'))}</button>
                </div>
                <div style="margin-top:var(--space-3);display:flex;gap:var(--space-2);flex-wrap:wrap;">
                    <button class="btn btn-secondary btn-sm" id="rp-btn-relocate-${tabId}" data-action="projects-remote-relocate" data-remote-id="${remoteId}">${escapeHtml(t('projects.change_location'))}</button>
                    <button class="btn btn-danger btn-sm" id="rp-btn-remove-${tabId}" data-action="projects-remote-remove" data-remote-id="${remoteId}">${escapeHtml(t('projects.remove_connection'))}</button>
                </div>
            </div>
        </div>
    `;
    container.appendChild(div);
    return div;
}

export function renderRemoteProjectTab(tabId, rp) {
    const remoteId = parseInt(tabId.replace('project-remote-', ''), 10);
    const title = (rp.project_name || '').trim() || t('projects.remote_project_fallback', { id: rp.project_id });
    const nameEl = document.getElementById(`rp-name-${tabId}`);
    const serverEl = document.getElementById(`rp-server-${tabId}`);
    const localEl = document.getElementById(`rp-local-${tabId}`);
    const lockBanner = document.getElementById(`rp-lock-banner-${tabId}`);
    if (nameEl) nameEl.textContent = title;
    if (serverEl) serverEl.textContent = `${rp.server_url || ''}${rp.revoked_at ? ' · ' + t('projects.revoked') : ''}`;
    if (localEl) localEl.textContent = rp.local_path ? t('projects.local_folder_value', { path: rp.local_path }) : t('projects.no_location_assigned');
    if (lockBanner) {
        lockBanner.innerHTML = rp.locked_until_synced
            ? `<div class="lock-banner" style="background:var(--warning);color:var(--warning-text);padding:var(--space-2) var(--space-3);border-radius:var(--radius-md);margin-bottom:var(--space-3);display:flex;align-items:center;gap:var(--space-2);">
                <span aria-hidden="true" style="display:inline-flex;align-items:center;"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 1 1 8 0v4"/></svg></span>
                <strong>${escapeHtml(t('projects.project_blocked_owner_banner'))}</strong> · ${escapeHtml(t('projects.must_sync_to_continue'))}
              </div>`
            : '';
    }
    const hasSync = rp.local_path && !rp.revoked_at;
    ['push', 'pull', 'review', 'backup'].forEach(k => {
        const btn = document.getElementById(`rp-btn-${k}-${tabId}`);
        if (btn) btn.style.display = hasSync ? '' : 'none';
    });
}

export function addTabToBar(tab) {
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

export function removeTabFromBar(tabId) {
    const btn = document.querySelector(`.tab-bar .tab[data-tab="${tabId}"]`);
    if (btn) btn.remove();
}

export function openProjectTab(id, name) {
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
export function openRemoteProjectTab(id, name) {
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

export function closeTab(tabId) {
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

export function saveTabs() {
    try {
        const data = openTabs.map(t => ({ id: t.id, type: t.type, label: t.label, projectId: t.projectId, remoteId: t.remoteId }));
        localStorage.setItem('espejosync_tabs', JSON.stringify(data));
        localStorage.setItem('espejosync_active_tab', activeTabId);
    } catch (_) {}
}

export function loadTabs() {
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
            const KNOWN_TAB_TYPES = ['project', 'remote-project', 'dashboard', 'conexion'];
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

export function navigateTo(page) {
    switchTab(page);
}

export function loadPageData(page) {
    loadTabData(page);
}
