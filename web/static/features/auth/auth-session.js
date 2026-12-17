// 24.14-04 (D-24.14-06): authentication/session helpers — the single home
// of the session bodies. The former dependency-bag signatures are gone:
// session state is imported directly from features/shell/app-state.js
// (live binding + setter), so this module never imports app.js. lock(),
// formerly app.js-resident, is lowered here verbatim as the module's own
// session-clearing primitive; logout() delegates to it. esbuild inlines
// this module into app.js's bundle, so the boot / data-action contracts
// are unchanged.
//
// Threat T-24.10-04 (elevation of privilege): session semantics are
// preserved EXACTLY — this is a move, not a reinterpretation. checkAuth
// still seeds the optimistic operator user, loads /api/user/profile and
// returns true synchronously (the boot gate decision remains the caller's
// /api/status unlock check in the shell init). lock() still POSTs
// /api/gate/lock, removes the stored user, nulls currentUser and
// redirects to /gate, in that order. Do not weaken either path.
//
// UI auth is cookie-based (espejosync_gate, same-origin credentials);
// getAuthHeader therefore stays an empty header object, as before.

import { currentUser, setCurrentUser } from '../shell/app-state.js';
import { t } from '../../lib/i18n.js';

/**
 * Seed the optimistic user, repaint it, then adopt the real profile when
 * the cookie-backed GET resolves. Returns true synchronously (legacy
 * always-true contract, D-24.10-04b): the boot guard never blocks on the
 * profile fetch; a failed/absent profile simply keeps the seed.
 */
export function checkAuth() {
    setCurrentUser({ id: 1, username: t('auth.operator_default') });
    fetch('/api/user/profile', { credentials: 'same-origin' })
        .then(r => r.ok ? r.json() : null)
        .then(data => {
            if (data && data.id) {
                setCurrentUser({
                    id: data.id,
                    username: data.username,
                    display_name: data.display_name || data.visible_name || data.username
                });
                updateUserDisplay();
            }
        })
        .catch(() => {});
    updateUserDisplay();
    return true;
}

/**
 * End the session by delegating to the module-local clearing primitive.
 * Legacy fire-and-forget: the lock promise is discarded, exactly as the
 * shell-resident delegation behaved before the move.
 */
export function logout() {
    lock();
}

/**
 * Session-clearing primitive (lowered verbatim from app.js, 24.14-04):
 * POST /api/gate/lock, remove the stored user, null currentUser and
 * redirect to /gate — same order, same observables as before the move.
 */
export async function lock() {
    try { await fetch('/api/gate/lock', { method: 'POST', credentials: 'same-origin' }); } catch (e) {}
    localStorage.removeItem('user');
    setCurrentUser(null);
    location.href = '/gate';
}

/**
 * Auth header for UI requests. The UI authenticates with the
 * espejosync_gate cookie (same-origin credentials), so no header is sent.
 * A fresh empty object is returned on every call.
 */
export function getAuthHeader() {
    return {};
}

/**
 * Paint the current user on the topbar avatar/name and the mobile menu
 * avatar, reading the imported live binding.
 * (Relocated verbatim from features/ui/app-modals.js — 24.10-04.)
 */
export function updateUserDisplay() {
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
