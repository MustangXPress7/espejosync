// D-24.10-02: profile modal, mobile user menu and native-dialog close
// helpers moved out of app.js, following the dependency-bag pattern of
// app-tabs.js (24.10-01). Pure DOM helpers stay pure; the functions that
// must reach app.js-owned state (currentUser) or app.js services
// (trapFocus, fetchIdentity) take an explicit dependency bag at call time
// so this module never imports app.js (no cycle). app.js keeps only
// coordination: a modalsDeps() bag + thin delegating wrappers for the
// stateful functions, and direct imports under the original names for the
// pure ones. The moved bodies live only here (INV-18): no duplicate logic
// and no empty wrapper stubs. esbuild inlines this module into app.js's
// bundle, so window.* / data-action contracts are unchanged.
//
// Note (24.10-04): updateUserDisplay was relocated to
// features/auth/auth-session.js, its single auth home. The profile modal
// and the remaining helpers stay here (7 exported functions).

// 23.17-02: native <dialog> panels share the close contract of ui/modal.js.
// `cancel` (Escape) and `close` (Escape / backdrop / .close()) both route to
// the panel cleanup; the browser makes the background inert and restores focus
// to the invoker, so no manual focus trap or __returnFocusTo is needed.
export function bindDialogClose(panelId, onClose) {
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

export function handleDialogBackdropClick(e) {
    if (e.target === this && this.open) this.close();
}

export function toggleMobileUserMenu() {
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

export function closeMobileUserMenu() {
    const menu = document.getElementById('mobile-user-menu');
    if (menu && menu.open) menu.close();
}

export function handleMobileUserMenuClose() {
    const menu = document.getElementById('mobile-user-menu');
    const overlay = document.getElementById('mobile-user-menu-overlay');
    if (menu) menu.classList.add('hidden');
    if (overlay) overlay.classList.add('hidden');
}

/**
 * Open the profile modal: prefill the visible name, remember the invoker
 * for focus return (consumed by closeModal in ui/modal-dropdown.js), trap
 * focus and show the device identity token beside the name.
 * @param {{getCurrentUser: () => ({username?: string, display_name?: string}|null),
 *          trapFocus: (el: Element) => void,
 *          fetchIdentity: () => Promise<{user_id?: string}|null>}} deps
 */
export function showProfileModal(deps = {}) {
    // WR-03 (24.10 review) deps contract: a partial bag fails fast BEFORE
    // touching the DOM — no silent skips of trapFocus/fetchIdentity and no
    // half-open modal. The production modalsDeps() bag is always complete;
    // semantics for complete bags are unchanged.
    if (typeof deps.getCurrentUser !== 'function' || typeof deps.trapFocus !== 'function' || typeof deps.fetchIdentity !== 'function') {
        throw new TypeError('showProfileModal requires a complete modals deps bag (getCurrentUser, trapFocus, fetchIdentity)');
    }
    const currentUser = deps.getCurrentUser();
    document.getElementById('profile-name').value = currentUser ? (currentUser.display_name || currentUser.username) : '';
    const modal = document.getElementById('profile-modal');
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    deps.trapFocus(modal);
    document.getElementById('profile-name').focus();
    // 22.8-05 R11: show the device token beside the visible name so the user
    // learns that renaming does not rotate their identity.
    deps.fetchIdentity().then((identity) => {
        const tokenEl = document.getElementById('profile-identity-token');
        if (tokenEl) tokenEl.value = identity && identity.user_id ? identity.user_id : '';
    });
}

/**
 * Display name of the current user (visible name, fallback username).
 * @param {{getCurrentUser?: () => ({username?: string, display_name?: string}|null)}} deps
 */
export function getCurrentUserName(deps = {}) {
    const currentUser = deps.getCurrentUser ? deps.getCurrentUser() : null;
    return currentUser ? (currentUser.display_name || currentUser.username) : '';
}
