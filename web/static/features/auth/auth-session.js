// D-24.10-04 (tracer): authentication/session helpers moved out of app.js,
// following the dependency-bag pattern of app-tabs.js (24.10-01),
// app-modals.js (24.10-02) and server-dashboard.js (24.10-03). The functions
// that must reach app.js-owned state (currentUser) or app.js services
// (lock) take an explicit dependency bag at call time so this module never
// imports app.js (no cycle). app.js keeps only coordination: an
// authDeps() bag + thin delegating wrappers preserving the original
// signatures. The moved bodies live only here (INV-18): no duplicate logic
// and no empty wrapper stubs. esbuild inlines this module into app.js's
// bundle, so window.* / data-action contracts are unchanged.
//
// updateUserDisplay is relocated here from app-modals.js, where 24.10-02
// hosted it pending this plan; this module is its single home now. The
// profile modal itself stays in app-modals.js.
//
// Threat T-24.10-04 (elevation of privilege): session semantics are
// preserved EXACTLY — this is a move, not a reinterpretation. checkAuth
// still seeds the optimistic operator user, loads /api/user/profile and
// returns true synchronously (the boot gate decision remains the caller's
// /api/status unlock check in app.js init). logout still defers to
// app.js lock(), which POSTs /api/gate/lock, removes the stored user,
// nulls currentUser and redirects to /gate. Do not weaken either path.
//
// UI auth is cookie-based (espejosync_gate, same-origin credentials);
// getAuthHeader therefore stays an empty header object, as before.

/**
 * Seed the optimistic user, repaint it, then adopt the real profile when
 * the cookie-backed GET resolves. `currentUser` is app.js-owned, so writes
 * cross via setCurrentUser and repaints via updateUserDisplay.
 * @param {{setCurrentUser: (user: {id: number, username: string, display_name?: string}) => void,
 *          updateUserDisplay: () => void}} deps
 */
export function checkAuth(deps = {}) {
    // WR-03 (24.10 review) deps contract: a partial bag fails fast BEFORE
    // seeding the optimistic user, fetching the profile or painting, so the
    // boot line `if (!checkAuth()) return;` never dies mid-mutation. The
    // production authDeps() bag is always complete; semantics unchanged.
    if (typeof deps.setCurrentUser !== 'function' || typeof deps.updateUserDisplay !== 'function') {
        throw new TypeError('checkAuth requires a complete auth deps bag (setCurrentUser, updateUserDisplay)');
    }
    deps.setCurrentUser({ id: 1, username: 'Operador' });
    fetch('/api/user/profile', { credentials: 'same-origin' })
        .then(r => r.ok ? r.json() : null)
        .then(data => {
            if (data && data.id) {
                deps.setCurrentUser({
                    id: data.id,
                    username: data.username,
                    display_name: data.display_name || data.visible_name || data.username
                });
                deps.updateUserDisplay();
            }
        })
        .catch(() => {});
    deps.updateUserDisplay();
    return true;
}

/**
 * End the session. The clearing primitive (POST /api/gate/lock, stored-user
 * removal, currentUser null, /gate redirect) is app.js lock() — shared with
 * the mobile-menu lock action and window.lock — so it crosses via the bag
 * and stays there untouched (T-24.10-04). Called without a lock in the bag
 * this fails loudly instead of silently leaving the session alive.
 * @param {{lock?: () => Promise<void>}} deps
 */
export function logout(deps = {}) {
    deps.lock();
}

/**
 * Auth header for UI requests. The UI authenticates with the
 * espejosync_gate cookie (same-origin credentials), so no header is sent.
 */
export function getAuthHeader() {
    return {};
}

/**
 * Paint the current user on the topbar avatar/name and the mobile menu
 * avatar. `currentUser` is app.js-owned, so it crosses via the bag.
 * (Relocated verbatim from features/ui/app-modals.js — 24.10-04.)
 * @param {{getCurrentUser?: () => ({username?: string, display_name?: string}|null)}} deps
 */
export function updateUserDisplay(deps = {}) {
    const currentUser = deps.getCurrentUser ? deps.getCurrentUser() : null;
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
