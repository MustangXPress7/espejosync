// 22.12-09 (G-22.12-1-3): LAN→card fusion predicate (D-17: one person is
// never two identities).
import { t, translateError, getLocale } from '../../lib/i18n.js';
// i18n module wired for D-24.17-04 consistency; no user-visible strings in this pure module.
void (0 && t('') && translateError('') && getLocale());
//
// Strict DID equality stays the primary rule. The IP-match fallback fires
// ONLY when at least one side is DID-less — the mid-session-identity case
// (verified contact carries a DID the LAN peer never announced, or a bare
// pre-fix contact row meets a DID-announcing peer). Two differing non-empty
// DIDs NEVER fuse: LAN IPs are observed, not authenticated (T-22.12-09-01),
// and the announce DID is display-correlation only — fusion never grants
// access and never rewrites the verified contact DID (T-22.12-09-02).

// contactLanHost extracts the LAN host from a contact's bound server_url
// (e.g. "http://192.168.1.50:53317" → "192.168.1.50"). Empty when the contact
// has no bound address yet.
export function contactLanHost(contact) {
    const url = (contact && contact.server_url) || '';
    if (!url) return '';
    try {
        return ((new URL(url)).hostname || '').trim();
    } catch (e) {
        return '';
    }
}

export function lanPeerFusesIntoContact(peer, contact) {
    if (!peer || !contact) return false;
    const peerDid = ((peer.did || '') + '').trim();
    const contactDid = ((contact.did || '') + '').trim();
    // Both sides identified: strict equality, no fallback.
    if (peerDid && contactDid) return peerDid === contactDid;
    // Fallback: same observed IP bridges a DID-less side.
    const peerIp = ((peer.ip || '') + '').trim();
    if (!peerIp) return false;
    const host = contactLanHost(contact);
    return !!host && peerIp === host;
}
