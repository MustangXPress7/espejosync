/**
 * 22.12-07 (G-22.12-1-4 part 4a): contact-card general-invite client half.
 *
 * The known-user branch of inviteToProject used to POST a bare local
 * user_id and toast success while a cross-machine peer learned nothing.
 * These pure helpers carry the delivery contract so app.js stays thin:
 *
 * - resolveCardInvitePeer: match the contact's DID against the LAN peer
 *   feed — the card's cross-machine address travels as peer_ip/peer_port,
 *   never as a user_id (meaningless in the peer id space, T-22.12-07-01).
 *   Reuses the lan-fusion predicate (DID equality primary, IP fallback only
 *   when at least one side is DID-less, differing non-empty DIDs never
 *   resolve) so one card never has two contradictory predicates (D-17).
 * - buildCardInviteBody: the members POST body, with peer keys only when
 *   a cross-machine address is known (same-instance shape untouched).
 * - cardInviteFeedback: truthful toast decision from what was sent plus
 *   what the server reported — a local-only add never claims the peer
 *   was notified (T-22.12-07-03). Inverted-role invites follow the
 *   identical leg: no role input anywhere here.
 */

import { lanPeerFusesIntoContact } from '../network/lan-fusion.js';
import { t, getLocale, translateError } from '../../lib/i18n.js';

void (false && getLocale());

/**
 * @param {{did?: string, server_url?: string}|null} contact
 * @param {Array<{did?: string, ip?: string, port?: number}>|null} peers
 * @returns {{ip: string, port: number}|null}
 */
export function resolveCardInvitePeer(contact, peers) {
    if (!contact) return null;
    const did = ((contact.did || '') + '').trim();

    if (!Array.isArray(peers)) return null;

    // Primary: strict DID equality — decides conflicts.
    if (did) {
        const byDid = peers.find(p =>
            p && p.ip && p.port && ((p.did || '') + '').trim() === did
        );
        if (byDid) {
            const port = Number(byDid.port);
            if (Number.isInteger(port) && port > 0 && port <= 65535) {
                return { ip: byDid.ip, port };
            }
        }
    }

    // Fallback: lan-fusion IP match when at least one side is DID-less.
    // lanPeerFusesIntoContact enforces: differing non-empty DIDs never fuse.
    for (const p of peers) {
        if (!p || !p.ip || !p.port) continue;
        if (lanPeerFusesIntoContact(p, contact)) {
            const port = Number(p.port);
            if (Number.isInteger(port) && port > 0 && port <= 65535) {
                return { ip: p.ip, port };
            }
        }
    }

    return null;
}

/**
 * @param {{projectId: number, userId: number, folder: string, access: string, joinerDid?: string, peer?: {ip: string, port: number}|null}} args
 */
export function buildCardInviteBody(args) {
    const body = {
        project_id: args.projectId,
        user_id: args.userId,
        folder_path: args.folder,
        access: args.access,
        joiner_did: args.joinerDid || '',
        card_invite: true,
    };
    if (args.peer && args.peer.ip && args.peer.port) {
        body.peer_ip = args.peer.ip;
        body.peer_port = args.peer.port;
    }
    if (args.tailcatAddr) {
        body.peer_tailcat_addr = args.tailcatAddr;
    }
    // Also pass server_url so the backend can use it for the push
    // (instead of constructing from peer_ip:peer_port).
    if (args.serverUrl) {
        body.peer_server_url = args.serverUrl;
    }
    return body;
}

/**
 * @param {{sentPeer: boolean, ok: boolean, data?: Record<string, unknown>|null, status?: number}} args
 * @returns {{kind: 'success'|'warning'|'error', text: string, showLink: boolean}}
 */
export function cardInviteFeedback(args) {
    const data = (args && args.data) || {};
    if (!args.ok) {
        const err = (typeof data.error === 'string' && data.error) ? (translateError(data.error) || data.error) : String(args.status || '');
        return { kind: 'error', text: t('users.invite_error', { message: err }), showLink: false };
    }
    // Degraded shape: the body carried no peer address but the server
    // reported non-delivery — never claim plain success (T-22.12-07-03).
    if (data.delivered === false) {
        const msg = (typeof data.message === 'string' && data.message)
            ? data.message
            : t('share.invite_created_msg');
        return { kind: 'warning', text: msg, showLink: typeof data.token === 'string' && !!data.token };
    }
    if (args.sentPeer) {
        if (data.delivered === true) {
            const msg = (typeof data.message === 'string' && data.message) ? data.message : t('users.invite_sent_to_contact');
            return { kind: 'success', text: msg, showLink: false };
        }
        // delivered === false (or absent on an older server): the member
        // path did NOT notify the peer — say so, and offer the manual link
        // when the server minted one.
        const msg = (typeof data.message === 'string' && data.message)
            ? data.message
            : t('share.invite_created_msg');
        return { kind: 'warning', text: msg, showLink: typeof data.token === 'string' && !!data.token };
    }
    return { kind: 'success', text: t('users.member_added_to_project'), showLink: false };
}

/**
 * 22.12-15 (G-22.12-2-7): pure helper returning the single unified LAN-card
 * action. One button per card — replaces the coexisting "Invitar" (inviteRow)
 * and "Compartir proyecto" (lanHtml) buttons that overlapped on the same card.
 * The button drives the general-invite flow (openGeneralInvite in app.js via
 * data-action="invite-general"), which picks a project per D-08 and invites
 * through the fallback-capable submit-time peer resolution (Task 1). Works
 * identically on owner and collaborator sides.
 *
 * @param {{id: number, did?: string}} contact
 * @param {{ip?: string, port?: number, did?: string}|null} lanPeer
 * @returns {string}
 */
export function buildLanCardAction(contact, lanPeer) {
    const hasLan = !!lanPeer;
    const title = hasLan
        ? t('users.invite_general_lan_title')
        : t('users.invite_general_title');
    // 25.6-23 (owner gap 2026-12-27): envelope again — 25.6-20 replaced the
    // envelope with a person-plus; the owner wants the envelope meaning back,
    // as a non-emoji SVG in the app's icon style (24x24, stroke 1.5, round).
    return `<button class="btn btn-primary btn-icon dash-icon-btn" data-action="invite-general" data-contact-id="${contact.id}" title="${title}" aria-label="${title}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/></svg></button>`;
}
