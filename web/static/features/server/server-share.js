// 24.11-03: project share-to-server + send-to-server flows moved VERBATIM
// from app.js (updateProjectServerToggle, sendToServerFromProjectTab,
// revokeFromServer, refreshOpenProjectServerToggles, toggleServerShareOptIn,
// generateServerShareLink, copyServerShareLink, sendToServer,
// closeSendToServerModal, confirmSendToServer, pollForServerAcceptAndSync)
// behind the dependency-bag pattern established by server-connections.js
// (24.11-02) and server-dashboard.js (24.11-01). app.js keeps only
// coordination: the owner-import wiring() bag plus 1-line delegating wrappers
// preserving every original signature (window.*, data-action, inline
// onclick strings). The moved bodies live only here (INV-18): no duplicate
// logic and no empty wrapper stubs.
//
// Wrappers vs no-wrapper (precedents 24.11-01/02): the 9 functions with
// staying app.js callers (updateProjectServerToggle, revokeFromServer,
// refreshOpenProjectServerToggles, toggleServerShareOptIn,
// generateServerShareLink, copyServerShareLink, sendToServer,
// closeSendToServerModal, confirmSendToServer) keep 1-line delegations.
// pollForServerAcceptAndSync has no app.js wrapper: its only caller
// (confirmSendToServer) moved with it. sendToServerFromProjectTab has no
// caller anywhere (the project-tab switch assigns btn.onclick directly in
// updateProjectServerToggle) and likewise lives only here
// (toggleClientSurfaces precedent).
//
// Sibling calls inside this block (toggle onclick -> revoke/send, revoke
// tail -> toggle, confirm -> close/poll, poll -> refresh/toggle) stay
// module-local with the same deps bag, so no app.js copy of any of them is
// needed. Staying app.js helpers cross via the bag; app.js-owned mutable
// state crosses only through live getters/setters (WR-01 - currentUser,
// lastContactsCache, openTabs/activeTabId/tabStates) and required deps FAIL
// FAST with TypeError before any mutation/fetch (WR-03).
//
// Pure shared helpers are imported directly from their single homes, never
// duplicated: SERVER_SHARE_PREFIX/encodeBase64Url (server-connections.js,
// 24.11-02 note), serverOptionHtml (users/server-url.js),
// renderCapacityWarning/CAPACITY_WARNING_TEXT (sync/parking-view.js),
// copyToClipboard (core/clipboard.js). pollAcceptPullProgress stays in
// app.js (transfer territory, 24.12) and crosses via the bag as an
// OPTIONAL dep, preserving the original typeof guard.
//
// Threat T-24.11-03 (information disclosure via share-link tokens /
// unconfirmed revoke-send): verbatim move - same endpoints/payloads, same
// clipboard/DOM path with NO new token logging, same prior confirmations
// in revokeFromServer/confirmSendToServer, polling interval/stop/timeout
// byte-exact (2000ms interval, 2*60*1000ms stop). Timer seams are optional
// bag members; the production bag passes the real globals. No new packages
// (T-24.11-SC n/a). No transfer/sync state is introduced here (24.12
// boundary intact).
import { copyToClipboard } from '../../core/clipboard.js';
import { SERVER_SHARE_PREFIX, encodeBase64Url } from './server-connections.js';
import { serverOptionHtml } from '../users/server-url.js';
import { renderCapacityWarning, CAPACITY_WARNING_TEXT } from '../sync/parking-view.js';
import { apiRaw } from '../../core/api.js';
import { showToast } from '../../ui/toast.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { escapeHtml } from '../../lib/escape.js';
import { trapFocus, releaseFocusTrap, restoreFocus, closeModal } from '../../ui/modal-dropdown.js';
import { currentUser, lastContactsCache, setLastContactsCache } from '../shell/app-state.js';
import { openTabs, activeTabId, tabStates } from '../ui/app-tabs.js';
import { hubAdmissionCapabilities, hubCapacityReason, isConfirmedHostedRemoteProject, isProjectLockedState, loadDashboard } from '../projects/projects-dashboard.js';
import { loadContacts } from '../users/users-contacts.js';
import { pollAcceptPullProgress } from '../sync/sync-actions.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
// 24.14-06 (etapa 1b): owner imports are the defaults; an explicit deps
// object from tests still wins per-member (undefined members throw TypeError
// at the call site, preserving the WR-03 fail-fast pins that pass them).
function resolveDeps(deps) {
    return Object.assign({
        api: apiRaw, showToast, ConfirmationModal, escapeHtml,
        hubAdmissionCapabilities, hubCapacityReason, isProjectLockedState,
        trapFocus, releaseFocusTrap, restoreFocus, closeModal, loadContacts, loadDashboard,
        getCurrentUser: () => currentUser, getLastContactsCache: () => lastContactsCache, setLastContactsCache,
        getOpenTabs: () => openTabs, getActiveTabId: () => activeTabId, getTabStates: () => tabStates,
        tabStates, openTabs, pollAcceptPullProgress, setInterval, clearInterval, setTimeout,
    }, deps);
}



// 23.4 gap: server send toggle in project tab.
export async function updateProjectServerToggle(tabId, projectId, deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['api', 'isProjectLockedState', 'getLastContactsCache', 'setLastContactsCache']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-share] missing required dep: ' + key);
        }
    }
    const btn = document.getElementById(`pd-btn-send-server-${tabId}`);
    const label = document.getElementById(`pd-send-server-label-${tabId}`);
    if (!btn) return;
    const tabStates = deps.tabStates || (typeof deps.getTabStates === 'function' ? deps.getTabStates() : null);
    let lastContactsCache = deps.getLastContactsCache();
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
    if (label) { label.classList.remove('u-js-hidden'); label.style.display = ''; label.textContent = t('server.server_role'); }
    // 25.6-17 (owner 2026-12-26): "real server" = accepted custodian contact
    // (kind=server + verified_at + server_url + not revoked). A plain
    // collaborator/contact with a URL is NOT a real server and must not show the
    // custodian action (owner-reported false positive). Same gate as sendToServer.
    const isRealServerContact = (c) => {
        if (!c || c.kind !== 'server' || c.revoked_at) return false;
        if (!c.verified_at || String(c.verified_at).trim() === '') return false;
        const su = String(c.server_url || '').trim();
        return su !== '' && /:\/\//.test(su);
    };
    // E19-UI/EXTRA3: resolve la relación de alojamiento ANTES de la compuerta
    // de bloqueo. "En servidor" es un hecho del custodio: ni se deshabilita ni
    // pierde su revocación aunque el proyecto esté bloqueado. Solo el envío
    // local se retiene mientras tanto (INV-13).
    let sent = false;
    try {
        const r = await deps.api('/api/remote-projects');
        if (r.ok) {
            const rps = await r.json().catch(() => []) || [];
            // 24.15-06 (G-24.15-3c): same single predicate as the dashboard —
            // own-register shape AND custodian-confirmed hosting. A joined row
            // colliding on project_id, or an unconfirmed auto-registered row,
            // never paints "En servidor" here.
            sent = rps.some(rp => rp.project_id === pid3 && isConfirmedHostedRemoteProject(rp));
        }
    } catch (e) { /* best effort */ }

    // (Removed auto-discover own-register: creating a tracking row without an
    // actual delivery produced a false-positive "En servidor". Hosting state is
    // only marked after a real register/delivery round-trip.)

    const lockedNow = deps.isProjectLockedState(pid3);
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
    const iconMode = btn.dataset.custodianIcon === '1';

    // 25.6-14: icon-only custodian mode (exact replica of owner card 25.6-13).
    // Same states/handlers as the card: hosted => revoke-server, blocked => disabled,
    // available => send-server. Hidden when no server contacts. Preserves dynamic refresh.
    if (iconMode) {
        const setIconCustodian = ({ action, disabled, title, ariaLabel, cls, svg }) => {
            btn.className = cls;
            btn.disabled = !!disabled;
            btn.style.opacity = disabled ? '0.4' : '1';
            btn.style.cursor = disabled ? 'not-allowed' : 'pointer';
            btn.style.background = '';
            btn.removeAttribute('aria-checked');
            btn.removeAttribute('role');
            btn.dataset.custodianIcon = '1';
            btn.dataset.projectId = String(pid3);
            if (action) btn.dataset.action = action; else delete btn.dataset.action;
            btn.onclick = null;
            btn.title = title;
            btn.setAttribute('aria-label', ariaLabel);
            btn.innerHTML = svg;
            btn.style.display = '';
        };
        // 24x24 / 1.5 stroke to match project-tab row2 icon style (25.6-17, INV-18 discrete).
        const svgServer = '<svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/><path d="M7 7h.01M7 17h.01"/></svg>';
        const svgUpload = '<svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="M7 8l5-5 5 5"/><path d="M5 21h14"/></svg>';
        if (sent) {
            setIconCustodian({ action: 'projects-revoke-server', disabled: false, title: t('projects.on_server_title'), ariaLabel: t('projects.on_server'), cls: 'btn btn-primary btn-icon dash-icon-btn pd-row2-icon dash-host-toggle dash-host-available dash-host-server', svg: svgServer });
            return;
        }
        if (blockedSend) {
            setIconCustodian({ action: null, disabled: true, title: t('projects.server_blocked_unlock_to_send'), ariaLabel: t('projects.server_send_blocked'), cls: 'btn btn-secondary btn-icon dash-icon-btn pd-row2-icon dash-host-toggle is-lock-blocked', svg: svgUpload });
            return;
        }
        let hasServerIcon = false;
        try {
            if (!lastContactsCache || !lastContactsCache.length) {
                const r = await deps.api('/api/contacts/');
                if (r.ok) { lastContactsCache = await r.json().catch(() => []) || []; deps.setLastContactsCache(lastContactsCache); }
            }
            try {
                const r2 = await deps.api('/api/contacts/');
                if (r2.ok) {
                    const c2 = await r2.json().catch(() => []) || [];
                    if (c2.length) { lastContactsCache = c2; deps.setLastContactsCache(c2); }
                }
            } catch (e) {}
            // Real server only (accepted custodian contact), not any collaborator with a URL.
            hasServerIcon = (lastContactsCache || []).some(isRealServerContact);
        } catch (e) { /* best effort */ }
        if (!hasServerIcon) {
            btn.style.display = 'none';
            btn.onclick = null;
            delete btn.dataset.action;
            return;
        }
        setIconCustodian({ action: 'projects-send-server', disabled: false, title: t('projects.server_available_click_to_host'), ariaLabel: t('projects.upload_to_custodian'), cls: 'btn btn-secondary btn-icon dash-icon-btn pd-row2-icon dash-host-toggle dash-host-available dash-host-local dash-send-accent dash-upload-custodian', svg: svgUpload });
        return;
    }

    if (sent) {
        btn.disabled = false;
        btn.style.opacity = '1';
        btn.style.cursor = 'pointer';
        btn.setAttribute('aria-checked', 'true');
        btn.style.background = '#4caf50';
        if (knob) knob.style.left = '22px';
        btn.title = t('server.remove_from_server');
        if (label) { label.textContent = t('server.in_server'); label.style.color = 'var(--success, #4caf50)'; }
        btn.onclick = () => revokeFromServer(pid3, {}, deps);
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
        btn.title = t('projects.locked_send_blocked');
        btn.onclick = null;
        if (knob) knob.style.left = '2px';
        if (label) { label.textContent = t('server.blocked_unlock_to_send'); label.style.color = 'var(--text-secondary)'; }
        return;
    }

    let hasServer = false;
    let serverContacts = [];
    try {
        if (!lastContactsCache || !lastContactsCache.length) {
            const r = await deps.api('/api/contacts/');
            if (r.ok) { lastContactsCache = await r.json().catch(() => []) || []; deps.setLastContactsCache(lastContactsCache); }
        }
        // Also try fresh fetch to be safe
        try {
            const r2 = await deps.api('/api/contacts/');
            if (r2.ok) {
                const c2 = await r2.json().catch(() => []) || [];
                if (c2.length) { lastContactsCache = c2; deps.setLastContactsCache(c2); }
            }
        } catch (e) {}
        // Real server only (accepted custodian contact), not any collaborator with a URL.
        serverContacts = (lastContactsCache || []).filter(isRealServerContact);
        hasServer = serverContacts.length > 0;
    } catch (e) { /* best effort */ }
    if (!hasServer) {
        btn.classList.remove('u-js-hidden'); btn.style.display = '';
        if (label) { label.classList.remove('u-js-hidden'); label.style.display = ''; label.textContent = t('server.server_role'); }
        btn.disabled = true;
        btn.style.opacity = '0.4';
        btn.style.cursor = 'not-allowed';
        btn.setAttribute('aria-checked', 'false');
        btn.style.background = '#9e9e9e';
        const knobNoServer = btn.querySelector('.pd-server-switch-knob');
        if (knobNoServer) knobNoServer.style.left = '2px';
        btn.title = t('server.add_server_first');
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
    btn.title = t('projects.send_to_server_title');
    if (label) { label.textContent = t('projects.send_to_server'); label.style.color = 'var(--text-secondary)'; }
    btn.onclick = () => sendToServer(pid3, deps);
}

export function sendToServerFromProjectTab(deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['getOpenTabs', 'getActiveTabId']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-share] missing required dep: ' + key);
        }
    }
    // Resolve project id from active tab.
    let pid = null;
    try {
        const openTabs = deps.getOpenTabs();
        const tab = openTabs.find(t => t.id === deps.getActiveTabId() && t.type === 'project');
        if (tab) pid = tab.projectId;
    } catch (e) {}
    if (pid) sendToServer(pid, deps);
}

export async function revokeFromServer(projectId, opts = {}, deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['api', 'showToast', 'loadDashboard', 'loadContacts', 'getOpenTabs']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-share] missing required dep: ' + key);
        }
    }
    if (!deps.ConfirmationModal || typeof deps.ConfirmationModal.show !== 'function') {
        throw new TypeError('[server-share] missing required dep: ConfirmationModal');
    }
    if (!opts.skipConfirmation) {
        const confirmed = await deps.ConfirmationModal.show(t('server.remove_confirm'), {
            title: t('server.remove_confirm_title'),
            confirmText: t('server.remove_confirm_action'),
            variant: 'danger',
        });
        if (!confirmed) return;
    }

    // qt5: revoke-local matches by the stable global identity. Resolve the
    // gid best-effort from the project list; the operator-gated endpoint
    // resolves a legacy integer id server-side when no gid is found.
    let globalProjectId = '';
    try {
        const pr = await deps.api('/api/projects');
        if (pr.ok) {
            const list = await pr.json().catch(() => []);
            const arr = Array.isArray(list) ? list : (list && Array.isArray(list.projects) ? list.projects : []);
            const found = arr.find((p) => p && (p.id === projectId || p.project_id === projectId));
            if (found) globalProjectId = found.global_project_id || found.global_id || '';
        }
    } catch (e) { /* best effort: legacy integer shape below */ }

    // Local revoke first (local-first).
    let serverUrls = [];
    let revokeLocalOK = false;
    try {
        const r = await deps.api('/api/remote-projects/revoke-local', {
            method: 'POST',
            body: JSON.stringify(globalProjectId ? { global_project_id: globalProjectId, project_id: projectId } : { project_id: projectId }),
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
        const nr = await deps.api('/api/network/status');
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
            const serverRevoke = await deps.api(su.replace(/\/$/, '') + '/api/remote-projects/revoke', {
                method: 'POST',
                body: JSON.stringify(globalProjectId ? { project_id: projectId, owner_url: ownerUrl, global_project_id: globalProjectId } : { project_id: projectId, owner_url: ownerUrl }),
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
        const hostedDelete = await deps.api(`/api/projects?action=delete_hosted_copy&id=${encodeURIComponent(projectId)}`, { method: 'DELETE' });
        hostedDeleteOK = !!hostedDelete.ok;
    } catch (e) { console.warn('hosted-copy delete command failed', e); hostedDeleteOK = false; }

    const revocationOK = revokeLocalOK && serverRevocationOK && hostedDeleteOK;
    if (!opts.silent) {
        if (revocationOK) deps.showToast(t('server.removed'), 'success');
        else deps.showToast(t('server.remove_error'), 'error');
    }
    try { await deps.loadDashboard(); } catch (e) {}
    try { await deps.loadContacts(); } catch (e) {}
    try {
        const openTabs = deps.getOpenTabs();
        const tab = openTabs.find(t => t.type === 'project' && t.projectId === projectId);
        if (tab) updateProjectServerToggle(tab.id, projectId, deps);
    } catch (e) {}
    return revocationOK;
}

export function refreshOpenProjectServerToggles(deps) {
    deps = resolveDeps(deps);
    try {
        const openTabs = typeof deps.getOpenTabs === 'function' ? deps.getOpenTabs() : deps.openTabs;
        if (!Array.isArray(openTabs)) return;
        openTabs.filter(t => t.type === 'project').forEach(t => {
            updateProjectServerToggle(t.id, t.projectId, deps);
        });
    } catch (e) { /* best effort */ }
}

export function toggleServerShareOptIn(checked) {
    const cta = document.getElementById('server-share-generate');
    if (cta) cta.disabled = !checked;
}

export async function generateServerShareLink(deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['api', 'showToast', 'getCurrentUser']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-share] missing required dep: ' + key);
        }
    }
    const optIn = document.getElementById('server-share-optin');
    if (!optIn || !optIn.checked) return;

    let did = '';
    try {
        const ir = await deps.api('/api/identity');
        if (ir.ok) {
            const ij = await ir.json().catch(() => ({}));
            did = ij.user_id || '';
        }
    } catch (e) { /* handled below */ }
    if (!did) {
        deps.showToast(t('server.identity_read_error'), 'error');
        return;
    }

    let tailcatAddr = '';
    let serverUrl = window.location.origin;
    try {
        const nr = await deps.api('/api/network/status');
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

    const currentUser = deps.getCurrentUser();
    const payload = {
        v: 1,
        role: t('server.server_role'),
        server_url: serverUrl,
        did,
        name: (currentUser && (currentUser.display_name || currentUser.username)) || t('server.server_role'),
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

export function copyServerShareLink(deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['showToast', 'closeModal']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-share] missing required dep: ' + key);
        }
    }
    const input = document.getElementById('server-share-link');
    if (!input || !input.value) return;
    const doClose = () => { setTimeout(() => deps.closeModal('server-share-modal'), 300); };
    // E-3: un solo helper; el toast de éxito espera a que la promesa se resuelva.
    copyToClipboard(input.value)
        .then(() => { deps.showToast(t('server.link_copied'), 'success'); doClose(); })
        .catch(() => { input.select(); deps.showToast(t('server.link_copy_error'), 'error'); });
}

// 23.4: sendToServer — Owner sends project to server (explicit sync D-5.1)
export async function sendToServer(projectId, deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['api', 'showToast', 'hubAdmissionCapabilities', 'hubCapacityReason', 'escapeHtml', 'trapFocus']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-share] missing required dep: ' + key);
        }
    }
    // Get server contacts (contacts with server_url)
    const contactsResp = await deps.api('/api/contacts/');
    if (!contactsResp.ok) {
        deps.showToast(t('server.send_error'), 'error');
        return;
    }
    const contacts = await contactsResp.json();
    // D-28/T-23.17.1-09: only a mutually accepted custodian connection may host.
    // A collaborator contact, a server_url inference or a pending request never
    // reaches this dropdown.
    const serverContacts = (contacts || []).filter(c =>
        c.kind === 'server' && c.verified_at && String(c.verified_at).trim() !== '');

    if (serverContacts.length === 0) {
        deps.showToast(t('server.no_custodian_connections'), 'warning');
        return;
    }

    // can_host arrives in the hub capabilities of the decision matrix (plan 02);
    // the operator-only capacity endpoint is never queried from the client.
    const capabilities = await deps.hubAdmissionCapabilities(projectId);
    const canHost = capabilities.can_host !== false;
    const reason = deps.hubCapacityReason(capabilities) || CAPACITY_WARNING_TEXT;
    const capacityInfo = {
        capacity_warning: !canHost,
        can_host: canHost,
        message: reason,
    };
    const capacityWarningHtml = renderCapacityWarning(capacityInfo, deps.escapeHtml);
    const disabledAttr = canHost ? '' : 'disabled';

    // Build server selection modal
    const serverOptions = serverContacts.map(c => serverOptionHtml(c)).join('');

    const modalHtml = `
        <dialog class="modal" id="send-to-server-modal" aria-labelledby="send-to-server-title" style="z-index:200">
            <div class="modal-content">
                <div class="modal-header">
                    <h3 id="send-to-server-title">${t('server.send_title')}</h3>
                    <button type="button" class="modal-close" data-action="server-share-cancel" aria-label="${t('common.close')}" title="${t('common.close')}"><svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>
                </div>
                <p style="color:var(--text-secondary);margin:var(--space-4) 0;">${t('server.send_pick')}</p>
                ${capacityWarningHtml}
                <div class="form-group">
                    <select id="send-to-server-select" class="form-select" ${disabledAttr}>
                        <option value="">${t('server.send_select_placeholder')}</option>
                        ${serverOptions}
                    </select>
                </div>
                <div class="modal-actions">
                    <button class="btn btn-secondary" data-action="server-share-cancel">${t('common.cancel')}</button>
                    <button class="btn btn-primary" data-action="server-share-confirm" data-project-id="${projectId}" ${disabledAttr} title="${canHost ? t('server.send_action') : deps.escapeHtml(reason)}">${t('server.send_action')}</button>
                </div>
            </div>
        </dialog>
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
    requestAnimationFrame(() => { if (modal instanceof HTMLDialogElement && typeof modal.showModal === 'function') { if (!modal.open) modal.showModal(); } else { modal.classList.add('active'); if (typeof deps.trapFocus === 'function') deps.trapFocus(modal); } });
}

export function closeSendToServerModal(deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['releaseFocusTrap', 'restoreFocus']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-share] missing required dep: ' + key);
        }
    }
    const modal = document.getElementById('send-to-server-modal');
    if (modal) {
        if (!(modal instanceof HTMLDialogElement)) { try { deps.releaseFocusTrap(modal); } catch {} }
        if (modal instanceof HTMLDialogElement) { if (modal.open) modal.close(); } else { modal.classList.remove('active'); }
        const content = modal.querySelector('.modal-content');
        const triggerId = content && content.dataset && content.dataset.triggerId;
        if (triggerId) {
            const trigger = document.getElementById(triggerId);
            if (trigger) trigger.focus();
        } else { try { deps.restoreFocus(); } catch {} }
        setTimeout(() => modal.remove(), 150);
    }
}

export async function confirmSendToServer(projectId, deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['api', 'showToast', 'hubAdmissionCapabilities', 'hubCapacityReason']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-share] missing required dep: ' + key);
        }
    }
    if (!deps.ConfirmationModal || typeof deps.ConfirmationModal.show !== 'function') {
        throw new TypeError('[server-share] missing required dep: ConfirmationModal');
    }
    const select = document.getElementById('send-to-server-select');
    const serverContactId = select ? select.value : '';
    if (!serverContactId) {
        deps.showToast(t('server.select_server_warning'), 'warning');
        return;
    }

    closeSendToServerModal(deps);

    // Get server contact details
    const contactsResp = await deps.api('/api/contacts/');
    if (!contactsResp.ok) {
        deps.showToast(t('server.send_error'), 'error');
        return;
    }
    const contacts = await contactsResp.json();
    const server = contacts.find(c => String(c.id) === serverContactId);
    if (!server || server.kind !== 'server' || !server.verified_at || String(server.verified_at).trim() === '') {
        deps.showToast(t('server.custodian_only'), 'warning');
        return;
    }

    // Confirmation modal
    if (!await deps.ConfirmationModal.show(t('server.send_project_confirm', { name: server.display_name }), {
        title: t('server.send_confirm_title'),
        confirmText: t('server.send_action'),
        variant: 'primary'
    })) return;

    // Send project invite via handleShare (D-5.1). The destination travels as
    // URL/Tailcat so a server reachable only across NAT still receives it; the
    // server auto-hosts projects from accepted users (no manual accept).
    try {
        deps.showToast(t('server.sending'), 'info');
        const resp = await deps.api('/api/network/share', {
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
            const hubReason = deps.hubCapacityReason(err);
            deps.showToast(translateError(hubReason || err.error || String(resp.status)) || t('server.send_failed', { status: err.error || resp.status }), 'error');
            return;
        }

        // B4/D-13: can_host comes from the hub capabilities, never from the
        // operator-only endpoint. A capacity refusal is stated with the hub's
        // message; a successful send never claims the change was applied.
        const capacities = await deps.hubAdmissionCapabilities(projectId);
        if (capacities.can_host === false) {
            deps.showToast(deps.hubCapacityReason(capacities) || CAPACITY_WARNING_TEXT, 'warning');
        } else {
            deps.showToast(t('server.sent_waiting'), 'success');
        }

        // Poll for the server-side hosting row and then show sync progress
        pollForServerAcceptAndSync(projectId, serverContactId, deps);
    } catch (e) {
        deps.showToast(t('server.connection_error', { message: (e && e.message) || '' }), 'error');
    }
}

export async function pollForServerAcceptAndSync(projectId, serverContactId, deps) {
    deps = resolveDeps(deps);
    // 24.14-06 (etapa 1b): WR-03 fail-fast restored inline (no deps bag):
    // owner-import defaults satisfy it in production; an explicit undefined
    // member still throws TypeError before any side effect.
    for (const key of ['api', 'loadContacts']) {
        if (typeof deps[key] !== 'function') {
            throw new TypeError('[server-share] missing required dep: ' + key);
        }
    }
    const setIntervalImpl = typeof deps.setInterval === 'function' ? deps.setInterval : setInterval;
    const clearIntervalImpl = typeof deps.clearInterval === 'function' ? deps.clearInterval : clearInterval;
    const setTimeoutImpl = typeof deps.setTimeout === 'function' ? deps.setTimeout : setTimeout;
    // Register the owner-side remote_project tracking row (fix for 23.4
    // toggle). 24.15-06: this row is the observation anchor whose id seeds
    // the transfer panel — creating it is NOT acceptance; only
    // hosted_confirmed on the row (below) celebrates success.
    try {
        const contactsResp = await deps.api('/api/contacts/');
        if (contactsResp.ok) {
            const contacts = await contactsResp.json().catch(() => []);
            const serverContact = (contacts || []).find(c => String(c.id) === String(serverContactId));
            if (serverContact && serverContact.server_url) {
                await deps.api('/api/remote-projects/own-register', {
                    method: 'POST',
                    body: JSON.stringify({
                        project_id: projectId,
                        server_url: serverContact.server_url,
                        server_name: serverContact.display_name || ''
                    })
                }).catch(() => {});
                // refresh toggles
                try { await deps.loadContacts(); } catch (e) {}
                try { refreshOpenProjectServerToggles(deps); } catch (e) {}
            }
        }
    } catch (e) { /* best effort */ }

    // Poll owner's /api/remote-projects for new row with matching server_url
    const checkInterval = setIntervalImpl(async () => {
        try {
            const resp = await deps.api('/api/remote-projects');
            if (!resp.ok) return;
            const rows = await resp.json().catch(() => []);
            const serverResp = await deps.api('/api/contacts/');
            const server = serverResp.ok ? await serverResp.json().catch(() => []) : [];
            const serverContact = (server || []).find(c => String(c.id) === String(serverContactId));
            if (!serverContact) return;

            // 24.15-06 (G-24.15-3c): pure observation — the tracking row
            // created above is only the anchor this poll watches (and the
            // rp.id that seeds the transfer panel); its mere existence is
            // NEVER acceptance. Success requires the custodian's independent
            // signal on that row: own-register shape (local_path
            // absent/empty + this server's URL + not revoked) AND
            // hosted_confirmed === true. The old re-register-and-re-read
            // shortcut observed its own auto-registration and celebrated a
            // hosting the custodian may never have accepted — removed.
            const rp = (rows || []).find(r =>
                r.server_url === serverContact.server_url &&
                r.project_id === projectId &&
                isConfirmedHostedRemoteProject(r)
            );
            if (rp) {
                clearIntervalImpl(checkInterval);
                try { await deps.loadContacts(); } catch (e) {}
                try { refreshOpenProjectServerToggles(deps); } catch (e) {}
                try {
                    const openTabs = typeof deps.getOpenTabs === 'function'
                        ? deps.getOpenTabs()
                        : (Array.isArray(deps.openTabs) ? deps.openTabs : null);
                    const tab = openTabs
                        ? openTabs.find(t => t.type === 'project' && t.projectId === projectId)
                        : null;
                    if (tab) {
                        updateProjectServerToggle(tab.id, projectId, deps);
                    }
                } catch (e) {}
                // Reuse transferStore progress polling. From this (owner)
                // node the bytes flow UP to the custodian, so seed 'push':
                // the shared helper defaults to the collaborator 'pull'
                // case, which showed "Bajando" for a send-to-server.
                if (typeof deps.pollAcceptPullProgress === 'function') {
                    deps.pollAcceptPullProgress(rp.id, serverContact.display_name || t('common.project'), 'push');
                }
            }
        } catch (e) {
            console.warn('pollForServerAcceptAndSync error:', e);
        }
    }, 2000);

    // Stop polling after 2 minutes
    setTimeoutImpl(() => clearIntervalImpl(checkInterval), 2 * 60 * 1000);
}
