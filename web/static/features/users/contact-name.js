/**
 * 22.12-10 (G-22.12-1-2, T-22.12-10-03): the visible contact name never
 * renders identity or machine material. Pure module (no DOM) so the
 * frontend suite covers the predicate directly; esbuild inlines it into
 * app.js like share-card and lan-fusion (no second runtime copy).
 */
import { t } from '../../lib/i18n.js';

// Mirrors the backend IsUsernameShaped guard (sqlite.go): exactly
// "operator" or collab_<digits>_<digits>.
export function isUsernameShaped(name) {
    const n = (name || '').trim();
    if (n === 'operator') return true;
    return /^collab_\d+_\d+$/.test(n) || /^hosted_\d+$/.test(n);
}

// A literal DID (did:ed25519:...) must never render as a name — not a
// stored one (pre-existing rows are never rewritten; validation is
// write-time only) and not anything peer-supplied.
export function isDIDShaped(name) {
    return /^did:ed25519:.+/.test((name || '').trim());
}

// Display name for paint: a set human name wins; a username- or DID-shaped,
// or empty, name falls back to the neutral label. Never a short-DID
// identity string — the DID stays in its labeled Identidad row.
export function displayContactName(c) {
    const raw = ((c && c.display_name) || '').trim();
    if (raw && !isUsernameShaped(raw) && !isDIDShaped(raw)) return raw;
    const legacy = ((c && c.username) || '').trim();
    if (legacy && !isUsernameShaped(legacy) && !isDIDShaped(legacy)) return legacy;
    // A DID-created contact has a negative placeholder remote_user_id; never
    // render that internal id as a human name.
    return t('users.contact_no_name');
}
