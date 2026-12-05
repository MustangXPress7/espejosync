/**
 * Dashboard repaint state helpers (23.17 review, P5).
 *
 * The 10-second dashboard poll rebuilds whole card containers with innerHTML.
 * That wipes two pieces of user state that live only in the DOM: open <details>
 * panels and an in-progress inline name edit. These helpers are DOM-only and
 * side-effect free so the contract is vitest-coverable without booting the app.
 */

/** @param {Element} el @param {number} index */
function detailKey(el, index) {
    const card = el.closest('[data-project-id], [data-contact-id], [data-peer-key]');
    if (card) {
        if (card.dataset.projectId) return 'p:' + card.dataset.projectId;
        if (card.dataset.contactId) return 'c:' + card.dataset.contactId;
        if (card.dataset.peerKey) return 'k:' + card.dataset.peerKey;
    }
    return 'i:' + index;
}

/**
 * Capture the `open` flag of every <details> inside a container.
 * @param {Element|null|undefined} root
 * @returns {Array<{key: string, open: boolean}>}
 */
export function captureDashboardDetails(root) {
    if (!root || typeof root.querySelectorAll !== 'function') return [];
    return Array.from(root.querySelectorAll('details')).map((el, i) => ({
        key: detailKey(el, i),
        open: el.open === true,
    }));
}

/**
 * Reapply a captured snapshot after a container rebuild. Entries whose card
 * disappeared are ignored; cards added since the snapshot keep their default.
 * @param {Element|null|undefined} root
 * @param {Array<{key: string, open: boolean}>} snapshot
 */
export function restoreDashboardDetails(root, snapshot) {
    if (!root || typeof root.querySelectorAll !== 'function' || !Array.isArray(snapshot)) return;
    const byKey = new Map(snapshot.map(s => [s.key, s.open]));
    Array.from(root.querySelectorAll('details')).forEach((el, i) => {
        const open = byKey.get(detailKey(el, i));
        if (open !== undefined) el.open = open;
    });
}

/**
 * True while the user is typing into a non-readonly field of this container.
 * A repaint in that window would discard the typed value and keyboard focus.
 * @param {Element|null|undefined} root
 * @returns {boolean}
 */
export function hasActiveInlineEdit(root) {
    if (!root || typeof root.contains !== 'function') return false;
    const doc = root.ownerDocument || (typeof document !== 'undefined' ? document : null);
    const active = doc && doc.activeElement;
    if (!active || !root.contains(active)) return false;
    const editable = typeof active.matches === 'function'
        && active.matches('input:not([readonly]), textarea:not([readonly]), [contenteditable="true"]');
    return Boolean(editable);
}
