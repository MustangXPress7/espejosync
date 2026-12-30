// D-24.10-02: profile modal, mobile user menu and native-dialog close
// helpers moved out of app.js, following the dependency-bag pattern of
// app-tabs.js (24.10-01). Pure DOM helpers stay pure; the functions that
// must reach app.js-owned state (currentUser) or app.js services
// (trapFocus, fetchIdentity) take an explicit dependency bag at call time
// so this module never imports app.js (no cycle). app.js keeps only
// coordination: a owner-import wiring() bag + thin delegating wrappers for the
// stateful functions, and direct imports under the original names for the
// pure ones. The moved bodies live only here (INV-18): no duplicate logic
// and no empty wrapper stubs. esbuild inlines this module into app.js's
// bundle, so window.* / data-action contracts are unchanged.
//
// Note (24.10-04): updateUserDisplay was relocated to
// features/auth/auth-session.js, its single auth home. The profile modal
// and the remaining helpers stay here (7 exported functions before
// 24.10-05; 13 + `RemotePurgeModal` after).
//
// Note (24.10-05, gap G-01): the project/remote modals moved here too —
// showCreateProjectModal, setupProjectStoragePicker,
// markProjectStorageExists, showInviteToProjectModal,
// showServerShareModal, renderInviteLinkModal and the RemotePurgeModal
// object. They cross app.js-owned state/services (currentProject,
// resetInviteKnownMember, refreshProjectStorageSuggestions, escapeHtml,
// trapFocus/releaseFocusTrap) through the same call-time deps bag
// (owner-import wiring() in app.js); required members fail fast with TypeError
// before any mutation (WR-03 review-fix contract). Bodies are verbatim:
// same Spanish UI strings, endpoints and guards — only the dependency
// seams changed. setupProjectStoragePicker has no app.js wrapper: its
// only caller (showCreateProjectModal) moved with it, so it lives only
// here (INV-18, toggleClientSurfaces precedent in server-dashboard.js).
// RemotePurgeModal is an object, not a function declaration: it moved
// as-is, with show() taking the bag as a last argument and stashing it
// (_deps) for _dismiss(), which needs releaseFocusTrap after the click.

// 23.17-02: native <dialog> panels share the close contract of ui/modal.js.
// `cancel` (Escape) and `close` (Escape / backdrop / .close()) both route to
// the panel cleanup; the browser makes the background inert and restores focus
// to the invoker, so no manual focus trap or __returnFocusTo is needed.
import { apiRaw } from '../../core/api.js';
import { t, getLocale, getLang } from '../../lib/i18n.js';
import { escapeHtml } from '../../lib/escape.js';
import { trapFocus, releaseFocusTrap } from '../../ui/modal-dropdown.js';
import { currentUser, currentProject } from '../shell/app-state.js';
import QRCode from 'qrcode';
import { fetchIdentity } from './ui-misc-actions.js';
import { resetInviteKnownMember } from '../projects/projects-dashboard.js';
import { getTheme } from '../../lib/theme.js';
// 24.14-06 (etapa 1b): owner imports are the defaults; an explicit deps
// object from tests still wins per-member (undefined members throw TypeError
// at the call site, preserving the WR-03 fail-fast pins that pass them).
function resolveDeps(deps) {
    return Object.assign({
        getCurrentUser: () => currentUser, trapFocus, fetchIdentity,
        getCurrentProject: () => currentProject, resetInviteKnownMember,
        refreshProjectStorageSuggestions, escapeHtml, releaseFocusTrap,
    }, deps);
}

export function bindDialogClose(panelId, onClose) {
    const panel = document.getElementById(panelId);
    if (!panel) return;
    // Idempotent per panel: repeated open flows must not stack duplicate
    // cancel/close/backdrop handlers on the same dialog element.
    if (panel.dataset.closeBound === '1') return;
    panel.dataset.closeBound = '1';
    panel.addEventListener("cancel", onClose);
    panel.addEventListener("close", onClose);
    if ("closedby" in panel) panel.setAttribute("closedby", "any");
    // Full-viewport dialogs leave no clickable ::backdrop, so clicks on the
    // dimmed area target the dialog itself. This is the pointer fallback for
    // platforms that do not support closedby="any".
    panel.addEventListener("click", handleDialogBackdropClick);
}

export function handleDialogBackdropClick(e) {
    if (e.target === this && this.open) this.close();
}

export function toggleMobileUserMenu() {
    const menu = document.getElementById('mobile-user-menu');
    if (!menu) return;
    if (menu.open) {
        closeMobileUserMenu();
        return;
    }
    openAccountWindow();
}

export function closeMobileUserMenu() {
    const menu = document.getElementById('mobile-user-menu');
    if (menu && menu.open) menu.close();
}

export function handleMobileUserMenuClose() {
    const menu = document.getElementById('mobile-user-menu');
    // 25.6-15: overlay div removed (INV-18) �?" native <dialog> backdrop handles dimming.
    if (menu) menu.classList.add('hidden');
}

/**
 * Open the single Persona account window (D-25.5-09..11): prefill the
 * visible name, trap focus via native dialog, focus the name input, and
 * fill the single identity token from fetchIdentity().
 * @param {{getCurrentUser: () => ({username?: string, display_name?: string}|null),
 *          trapFocus: (el: Element) => void,
 *          fetchIdentity: () => Promise<{user_id?: string}|null>}} deps
 */
export function openAccountWindow(deps) {
    deps = resolveDeps(deps);
    // WR-03 (24.10 review) deps contract: a partial bag fails fast BEFORE
    // touching the DOM — no silent skips of trapFocus/fetchIdentity and no
    // half-open window.
    if (typeof deps.getCurrentUser !== 'function' || typeof deps.trapFocus !== 'function' || typeof deps.fetchIdentity !== 'function') {
        throw new TypeError('openAccountWindow requires a complete modals deps bag (getCurrentUser, trapFocus, fetchIdentity)');
    }
    const currentUser = deps.getCurrentUser();
    const nameInput = document.getElementById('account-name');
    if (nameInput) nameInput.value = currentUser ? (currentUser.display_name || currentUser.username) : '';
    const langSelect = document.getElementById('ui-language-select');
    if (langSelect) langSelect.value = getLang();
    const themeSelect = document.getElementById('ui-theme-select');
    if (themeSelect) themeSelect.value = getTheme();
    const menu = document.getElementById('mobile-user-menu');
    if (!menu) return;
    // 25.6-15: overlay div removed (INV-18) — native <dialog> backdrop handles dimming.
    const name = document.getElementById('user-name');
    const menuName = document.getElementById('mobile-user-menu-name');
    if (menuName) menuName.textContent = name ? (name.textContent || '') : '';
    menu.classList.remove('hidden');
    bindDialogClose('mobile-user-menu', handleMobileUserMenuClose);
    if (!menu.open) {
        menu.showModal();
    }
    deps.trapFocus(menu);
    if (nameInput) nameInput.focus();
    // D-25.5-10: show the device token in the single identity input.
    deps.fetchIdentity().then((identity) => {
        const tokenEl = document.getElementById('identity-token');
        if (tokenEl) tokenEl.value = identity && identity.user_id ? identity.user_id : '';
    });
}

/**
 * Display name of the current user (visible name, fallback username).
 * @param {{getCurrentUser?: () => ({username?: string, display_name?: string}|null)}} deps
 */
export function getCurrentUserName(deps) {
    deps = resolveDeps(deps);
    const currentUser = deps.getCurrentUser ? deps.getCurrentUser() : null;
    return currentUser ? (currentUser.display_name || currentUser.username) : '';
}

/**
 * Open the create-project modal: remember the invoker, trap focus, clear
 * the storage field, wire the server-validated path picker and focus the
 * name field. The picker wiring needs refreshProjectStorageSuggestions
 * (stays in app.js next to its AbortController state) via the bag.
 * @param {{trapFocus: (el: Element) => void,
 *          refreshProjectStorageSuggestions: () => Promise<void>}} deps
 */
export function showCreateProjectModal(deps) {
    deps = resolveDeps(deps);
    // WR-03 deps contract: fail fast BEFORE touching the DOM.
    if (typeof deps.trapFocus !== 'function' || typeof deps.refreshProjectStorageSuggestions !== 'function') {
        throw new TypeError('showCreateProjectModal requires a complete modals deps bag (trapFocus, refreshProjectStorageSuggestions)');
    }
    const modal = document.getElementById('create-project-modal');
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    if (modal instanceof HTMLDialogElement && typeof modal.showModal === 'function') { if (!modal.open) modal.showModal(); } else { modal.classList.add('active'); deps.trapFocus(modal); }
    document.getElementById('project-storage').value = '';
    setupProjectStoragePicker(deps);
    document.getElementById('project-name').focus();
}

// ============ Server-validated path picker (22.11-01, D-09/D-10/D-12) ============
// Syncthing-style text field for the create-project modal ONLY (full rollout
// to the other location fields belongs to plan 05): plain input + native
// datalist fed by GET /api/browse?current=, 180ms debounce with
// AbortController aborting the previous flight, live existe/no-existe mark
// beside the field. The server re-checks exists+isdir fail-closed on save —
// the field value is never trusted.
// 24.10-05: the debounce timer and the wiring live here; the AbortController
// (projectStorageBrowseCtl) stays in app.js beside
// refreshProjectStorageSuggestions, which consumes it and crosses via the bag.
let projectStorageBrowseT = null;

/**
 * Wire the create-project storage input once: 180ms-debounced suggestion
 * refresh on input, plus the initial (empty) existence mark.
 * @param {{refreshProjectStorageSuggestions: () => Promise<void>}} deps
 */
export function setupProjectStoragePicker(deps) {
    deps = resolveDeps(deps);
    // WR-03 deps contract: fail fast BEFORE wiring/marking anything.
    if (typeof deps.refreshProjectStorageSuggestions !== 'function') {
        throw new TypeError('setupProjectStoragePicker requires a complete modals deps bag (refreshProjectStorageSuggestions)');
    }
    const input = document.getElementById('project-storage');
    // IN-01 (24.10-05 review): the pickerWired guard returns before any
    // rebind, so the input listener below permanently captures the
    // FIRST bag passed for this element. Inert in production only
    // because owner-import wiring() supplies the identical
    // refreshProjectStorageSuggestions reference on every call — later
    // bags are never consulted but would behave the same. If that
    // stable-reference assumption ever stops holding, refresh the bag
    // here (assign before the guard, read it at event time) instead.
    if (!input || input.dataset.pickerWired) return;
    input.dataset.pickerWired = '1';
    input.addEventListener('input', () => {
        clearTimeout(projectStorageBrowseT);
        projectStorageBrowseT = setTimeout(deps.refreshProjectStorageSuggestions, 180);
    });
    // Paint the initial (empty) state without a flight.
    markProjectStorageExists(null);
}

/**
 * Paint the existe/no-existe mark beside the create-project storage field.
 * Pure DOM: null clears, truthy marks exists, falsy marks missing.
 * @param {boolean|null} state
 */
export function markProjectStorageExists(state) {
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
        mark.textContent = t('projects.path_not_on_device_pick_suggestion');
        mark.style.color = 'var(--error,#ef4444)';
    }
}

/**
 * Open the server-share modal in its pristine state (opt-in unchecked,
 * generate disabled, output/copy hidden, link cleared), then trap focus.
 * @param {{trapFocus: (el: Element) => void}} deps
 */
export function showServerShareModal(deps) {
    deps = resolveDeps(deps);
    // WR-03 deps contract: fail fast BEFORE touching the DOM.
    if (typeof deps.trapFocus !== 'function') {
        throw new TypeError('showServerShareModal requires a complete modals deps bag (trapFocus)');
    }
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
    if (modal instanceof HTMLDialogElement && typeof modal.showModal === 'function') { if (!modal.open) modal.showModal(); } else { modal.classList.add('active'); deps.trapFocus(modal); }
}

/**
 * Open the invite-to-project modal for the current project: reset any
 * known-member preselection, start the folder at '/', trap focus.
 * @param {{getCurrentProject: () => ({id?: number}|null),
 *          resetInviteKnownMember: () => void,
 *          trapFocus: (el: Element) => void}} deps
 */
export async function showInviteToProjectModal(deps) {
    deps = resolveDeps(deps);
    // WR-03 deps contract: fail fast BEFORE any DOM/state mutation. This
    // is an async function, so the TypeError surfaces as a rejection.
    if (typeof deps.getCurrentProject !== 'function' || typeof deps.resetInviteKnownMember !== 'function' || typeof deps.trapFocus !== 'function') {
        throw new TypeError('showInviteToProjectModal requires a complete modals deps bag (getCurrentProject, resetInviteKnownMember, trapFocus)');
    }
    if (!deps.getCurrentProject()) return;
    deps.resetInviteKnownMember();
    document.getElementById('invite-folder').value = '/';
    const modal = document.getElementById('invite-project-modal');
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    if (modal instanceof HTMLDialogElement && typeof modal.showModal === 'function') { if (!modal.open) modal.showModal(); } else { modal.classList.add('active'); deps.trapFocus(modal); }
}

// 23.18: one planned deferred-delivery link. The custodio parks the
// authority-signed invite and serves it when the contact wakes up; there is
// no second address to copy and no failure claim to make here (INV-12).
/**
 * Render the created-invite modal with its single deferred-delivery link:
 * the custodian URL when the invite names it, else the server URL, else
 * the historical bare token.
 * @param {{token?: string, custodian_url?: string, server_url?: string}} invite
 * @param {{trapFocus: (el: Element) => void}} deps
 */
export function renderInviteLinkModal(invite, deps) {
    deps = resolveDeps(deps);
    // WR-03 deps contract: fail fast BEFORE touching the DOM.
    if (typeof deps.trapFocus !== 'function') {
        throw new TypeError('renderInviteLinkModal requires a complete modals deps bag (trapFocus)');
    }
    document.getElementById('invite-link-title').textContent = t('share.invite_created');
    document.getElementById('invite-link-msg').textContent = t('share.invite_created_msg');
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
    const qrWrap = document.getElementById('invite-qr-wrap');
    const qrHolder = document.getElementById('invite-qr');
    if (qrWrap && qrHolder) {
        const linkValue = inviteLinkEl.value;
        if (!linkValue) {
            qrWrap.hidden = true;
        } else {
            QRCode.toDataURL(linkValue, { width: 288, margin: 1 }).then((dataUrl) => {
                const img = document.createElement('img');
                img.src = dataUrl;
                img.alt = t('share.invite_qr_alt');
                img.width = 144;
                img.height = 144;
                qrHolder.replaceChildren(img);
                qrWrap.hidden = false;
            }).catch((err) => {
                console.warn('invite QR generation failed', err);
                qrWrap.hidden = true;
            });
        }
    }
    const inviteModal = document.getElementById('invite-link-modal');
    const inviteTrigger = document.activeElement;
    if (inviteTrigger && inviteTrigger.id && inviteModal) {
        const c = inviteModal.querySelector('.modal-content');
        if (c) c.dataset.triggerId = inviteTrigger.id;
    }
    if (inviteModal) {
        if (inviteModal instanceof HTMLDialogElement && typeof inviteModal.showModal === 'function') { if (!inviteModal.open) inviteModal.showModal(); } else { inviteModal.classList.add('active'); deps.trapFocus(inviteModal); }
    }
}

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
//
// 24.10-05: moved as-is (object, not a function declaration). show() takes
// the deps bag as a last argument and stashes it in _deps so the click /
// Escape handlers and _dismiss() can release the focus trap — trapFocus,
// releaseFocusTrap and escapeHtml cross through the bag (WR-03: validated
// before the promise/overlay exists, so a partial bag throws TypeError
// synchronously and nothing is rendered or resolved).
export const RemotePurgeModal = {
    _resolve: null,
    _overlay: null,
    _deps: null,

    show(projectName, localPath, rows, deps) {
        deps = resolveDeps(deps);
        // WR-03 deps contract: fail fast BEFORE creating the promise,
        // dismissing a previous overlay, or touching the DOM.
        if (typeof deps.trapFocus !== 'function' || typeof deps.releaseFocusTrap !== 'function' || typeof deps.escapeHtml !== 'function') {
            throw new TypeError('RemotePurgeModal.show requires a complete modals deps bag (trapFocus, releaseFocusTrap, escapeHtml)');
        }
        return new Promise((resolve) => {
            // WR-01 (24.10-05 review): dismiss a still-open previous
            // overlay with ITS OWN bag first (its trap was paired with
            // that bag's trapFocus), and only then stash the new bag.
            // Stashing before the dismiss would release the previous
            // overlay with this call's releaseFocusTrap.
            if (this._overlay) this._dismiss(null);
            this._deps = deps;

            this._resolve = resolve;
            this._overlay = document.createElement('div');
            this._overlay.className = 'modal';
            this._overlay.style.zIndex = '200';
            this._overlay.setAttribute('role', 'dialog');
            this._overlay.setAttribute('aria-modal', 'true');
            this._overlay.setAttribute('aria-labelledby', 'purge-title');

            const details = [];
            if (rows) {
                if (rows.incoming_changes) details.push(rows.incoming_changes + ' ' + t('projects.incoming_changes_count_suffix'));
                if (rows.local_backups) details.push(rows.local_backups + ' ' + t('projects.backup_copies_count_suffix'));
                if (rows.trash_items) details.push(rows.trash_items + ' ' + t('projects.trash_items_count_suffix'));
                if (rows.pending_changes) details.push(rows.pending_changes + ' ' + t('sync.pending_to_send_count'));
            }

            const content = document.createElement('div');
            content.className = 'modal-content';
            content.innerHTML = `
                <h3 id="purge-title">${deps.escapeHtml(t('projects.remove_remote_project_title', { name: projectName || t('projects.remote_project_fallback') }))}</h3>
                <p style="color:var(--text-secondary);margin:var(--space-4) 0;">
                    ${deps.escapeHtml(t('projects.remove_remote_project_body'))}${details.length ? ': ' + deps.escapeHtml(details.join(', ')) : ''}.
                    ${deps.escapeHtml(t('projects.remove_remote_project_body2'))}
                </p>
                ${localPath ? `<p style="color:var(--text-secondary);margin:0 0 var(--space-4);font-size:var(--fs-xs);">${deps.escapeHtml(t('projects.local_folder_label'))}:<br><code>${deps.escapeHtml(localPath)}</code></p>` : ''}
                <div class="modal-actions" style="flex-direction:column;gap:var(--space-2);align-items:stretch;">
                    <button class="btn btn-secondary" data-scope="workspace">${deps.escapeHtml(t('projects.remove_keep_files'))}</button>
                    ${localPath ? `<button class="btn btn-danger" data-scope="everything">${deps.escapeHtml(t('projects.remove_and_park_folder'))}</button>` : ''}
                    <button class="btn btn-secondary" data-scope="">${deps.escapeHtml(t('common.cancel'))}</button>
                </div>
                ${localPath ? `<p style="color:var(--text-secondary);margin:var(--space-3) 0 0;font-size:var(--fs-xs);">${deps.escapeHtml(t('projects.remove_folder_park_hint'))}</p>` : ''}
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
            deps.trapFocus(this._overlay);
        });
    },

    _dismiss(scope) {
        // WR-01 (24.10-05 review): a dismiss with nothing open (e.g. a
        // second dismiss during the fade-out) is a harmless no-op, not
        // an error — there is no overlay to release and no promise to
        // resolve.
        if (!this._overlay && !this._resolve) return;
        // WR-03 deps contract: fail fast BEFORE removing the overlay or
        // resolving. _deps is stashed by show(), so this is unreachable
        // with a complete bag.
        const releaseFocusTrap = this._deps && this._deps.releaseFocusTrap;
        if (typeof releaseFocusTrap !== 'function') {
            throw new TypeError('RemotePurgeModal._dismiss requires a complete modals deps bag (releaseFocusTrap)');
        }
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

// 24.14-06 (etapa 1b): suggestion refresh moved verbatim from app.js
// (its natural owner is this modal module; tests retargeted accordingly).
let projectStorageBrowseCtl = null;

export async function refreshProjectStorageSuggestions() {
    const input = document.getElementById('project-storage');
    const list = document.getElementById('project-storage-list');
    if (!input || !list) return;
    const value = input.value;
    if (projectStorageBrowseCtl) projectStorageBrowseCtl.abort();
    projectStorageBrowseCtl = new AbortController();
    try {
        const resp = await apiRaw('/api/browse?current=' + encodeURIComponent(value), { signal: projectStorageBrowseCtl.signal });
        if (!resp.ok) { markProjectStorageExists(false); return; }
        const data = await resp.json();
        list.innerHTML = (data.directories || []).map(d =>
            `<option value="${escapeHtml(d.path)}">`).join('');
        markProjectStorageExists(!!data.exists);
    } catch (e) {
        if (e && e.name === 'AbortError') return; // superseded flight, stay silent
        markProjectStorageExists(false);
    }
}

// ===== 25.5-05 (D-25.5-17/18): first-run wizard (session-scoped, no persistence) =====
function wizardEl(id) { return document.getElementById(id); }

export function closeFirstRunWizard() {
    const dlg = wizardEl('first-run-wizard');
    if (dlg) {
        try { if (dlg.open) dlg.close(); } catch (_) { /* ignore */ }
        dlg.classList.add('hidden');
    }
}

export function wizardShowStep(step) {
    const steps = ['1', '2-owner', '2-collaborator', '3'];
    for (const s of steps) {
        const el = wizardEl('first-run-wizard-step-' + s);
        if (el) el.classList.toggle('hidden', s !== step);
    }
    if (step === '3') { void loadWizardReadiness(); }
}

async function loadWizardReadiness() {
    const readyEl = wizardEl('wizard-readiness-ready');
    const tlsEl = wizardEl('wizard-readiness-tls');
    const inviteEl = wizardEl('wizard-readiness-invite-url');
    if (!readyEl || !tlsEl || !inviteEl) return;
    readyEl.textContent = '...';
    tlsEl.textContent = '...';
    inviteEl.textContent = '...';
    try {
        const resp = await apiRaw('/api/network/readiness');
        if (!resp || !resp.ok) throw new Error('readiness unavailable');
        const data = await resp.json();
        readyEl.textContent = data.ready ? t('wizard.ready_yes') : t('wizard.ready_no');
        tlsEl.textContent = data.tls_active ? t('wizard.tls_yes') : t('wizard.tls_no');
        inviteEl.textContent = data.invite_url ? String(data.invite_url) : t('wizard.invite_missing');
    } catch (_) {
        readyEl.textContent = t('wizard.readiness_unknown');
        tlsEl.textContent = t('wizard.readiness_unknown');
        inviteEl.textContent = t('wizard.readiness_unknown');
    }
}

export function openFirstRunWizard() {
    const dlg = wizardEl('first-run-wizard');
    if (!dlg) return;
    const serverMode = document.body && document.body.dataset && document.body.dataset.serverMode === 'true';
    const serverMsg = wizardEl('wizard-server-mode-message');
    const roleChoices = wizardEl('wizard-role-choices');
    const serverActions = wizardEl('wizard-server-mode-actions');
    if (serverMsg) serverMsg.classList.toggle('hidden', !serverMode);
    if (roleChoices) roleChoices.classList.toggle('hidden', serverMode);
    if (serverActions) serverActions.classList.toggle('hidden', !serverMode);
    wizardShowStep('1');
    dlg.classList.remove('hidden');
    bindDialogClose('first-run-wizard', closeFirstRunWizard);
    if (!dlg.open) {
        try { dlg.showModal(); } catch (_) { dlg.setAttribute('open', ''); }
    }
}
