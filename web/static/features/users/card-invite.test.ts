/**
 * 22.12-07 (G-22.12-1-4 part 4a): card general-invite client contract.
 *
 * Pins that the known-user branch forwards DID-plus-address (never a bare
 * local user_id as peer identity) and that the toast tells the truth:
 * delivered-to-peer vs local-only vs planned-deferred-delivery-with-link.
 */

import { describe, it, expect } from 'vitest';
import { resolveCardInvitePeer, buildCardInviteBody, cardInviteFeedback, buildLanCardAction } from './card-invite.js';

const PLANNED_COPY = 'Tu contacto no está despierto, pero podrá acceder a tu proyecto cuando se despierte con este enlace.';

describe('resolveCardInvitePeer', () => {
    const peers = [
        { did: 'did:ed25519:AAA', ip: '192.168.1.20', port: 9091, hostname: 'pc-b' },
        { did: 'did:ed25519:BBB', ip: '192.168.1.21', port: 0, hostname: 'pc-c' },
    ];

    it('matches the LAN peer by DID and returns its dial address', () => {
        expect(resolveCardInvitePeer({ did: 'did:ed25519:AAA' }, peers))
            .toEqual({ ip: '192.168.1.20', port: 9091 });
    });

    it('returns null without a DID, without peers, or without a match', () => {
        expect(resolveCardInvitePeer({ did: '' }, peers)).toBeNull();
        expect(resolveCardInvitePeer({ did: 'did:ed25519:AAA' }, null)).toBeNull();
        expect(resolveCardInvitePeer({ did: 'did:ed25519:ZZZ' }, peers)).toBeNull();
        expect(resolveCardInvitePeer(null, peers)).toBeNull();
    });

    it('returns null when the matched peer has no dialable address', () => {
        // port 0: listed but not invitable over LAN.
        expect(resolveCardInvitePeer({ did: 'did:ed25519:BBB' }, peers)).toBeNull();
    });

    it('resolves a DID-less contact by IP fallback via contactLanHost', () => {
        // Contact has no DID but a bound server_url; peer matches by IP.
        const contact = { did: '', server_url: 'http://192.168.1.50:53317' };
        const lanPeers = [{ did: '', ip: '192.168.1.50', port: 9091 }];
        expect(resolveCardInvitePeer(contact, lanPeers)).toEqual({ ip: '192.168.1.50', port: 9091 });
    });

    it('never resolves when both sides carry differing non-empty DIDs', () => {
        const contact = { did: 'did:ed25519:AAA' };
        const conflicting = [{ did: 'did:ed25519:BBB', ip: '192.168.1.50', port: 9091 }];
        expect(resolveCardInvitePeer(contact, conflicting)).toBeNull();
    });

    it('prefers strict DID match over IP fallback when both could match', () => {
        const contact = { did: 'did:ed25519:AAA', server_url: 'http://192.168.1.99:53317' };
        const mixed = [
            { did: 'did:ed25519:ZZZ', ip: '192.168.1.50', port: 9091 }, // IP matches another contact
            { did: 'did:ed25519:AAA', ip: '192.168.1.20', port: 9091 }, // strict DID match
        ];
        expect(resolveCardInvitePeer(contact, mixed)).toEqual({ ip: '192.168.1.20', port: 9091 });
    });
});

describe('buildCardInviteBody', () => {
    it('omits peer keys for the same-instance shape', () => {
        expect(buildCardInviteBody({ projectId: 3, userId: 7, folder: '/', access: 'rw', joinerDid: '' }))
            .toEqual({ project_id: 3, user_id: 7, folder_path: '/', access: 'rw', joiner_did: '', card_invite: true });
    });

    it('carries DID plus LAN address for the cross-machine leg', () => {
        const body = buildCardInviteBody({
            projectId: 3, userId: 7, folder: '/', access: 'rw',
            joinerDid: 'did:ed25519:AAA', peer: { ip: '192.168.1.20', port: 9091 },
        });
        expect(body.peer_ip).toBe('192.168.1.20');
        expect(body.peer_port).toBe(9091);
        expect(body.joiner_did).toBe('did:ed25519:AAA');
    });

    it('includes peer address fields when resolved via IP fallback (degraded DID-less shape)', () => {
        const body = buildCardInviteBody({
            projectId: 3, userId: 7, folder: '/', access: 'rw',
            joinerDid: '', peer: { ip: '192.168.1.50', port: 9091 },
        });
        expect(body.peer_ip).toBe('192.168.1.50');
        expect(body.peer_port).toBe(9091);
        expect(body.joiner_did).toBe('');
    });
});

describe('cardInviteFeedback', () => {
    it('keeps the historical success toast for the same-instance add', () => {
        expect(cardInviteFeedback({ sentPeer: false, ok: true, data: { message: 'member added' } }))
            .toEqual({ kind: 'success', text: 'Miembro añadido al proyecto', showLink: false });
    });

    it('toasts the server delivery message when the peer was reached', () => {
        expect(cardInviteFeedback({ sentPeer: true, ok: true, data: { delivered: true, message: 'Invitación enviada a 192.168.1.20' } }))
            .toEqual({ kind: 'success', text: 'Invitación enviada a 192.168.1.20', showLink: false });
    });

    it('plans deferred delivery instead of claiming a failed notification on a cross-machine POST', () => {
        const fb = cardInviteFeedback({
            sentPeer: true, ok: true,
            data: { delivered: false, token: 'abc', server_url: 'http://x' },
        });
        expect(fb).toEqual({ kind: 'warning', text: PLANNED_COPY, showLink: true });
    });

    it('does not toast plain success when the body carried no address and the server reported delivered:false', () => {
        const fb = cardInviteFeedback({ sentPeer: false, ok: true, data: { delivered: false, token: 'abc' } });
        expect(fb).toEqual({ kind: 'warning', text: PLANNED_COPY, showLink: true });
    });

    it('treats a parked invite as planned deferred delivery with one link', () => {
        const fb = cardInviteFeedback({ sentPeer: true, ok: true, data: { parked: true, token: 'abc' } });
        expect(fb).toEqual({ kind: 'warning', text: PLANNED_COPY, showLink: true });
    });

    it('falls back to the planned-deferred warning when an older server omits delivered', () => {
        const fb = cardInviteFeedback({ sentPeer: true, ok: true, data: {} });
        expect(fb).toEqual({ kind: 'warning', text: PLANNED_COPY, showLink: false });
    });

    it('surfaces backend errors without a link modal', () => {
        expect(cardInviteFeedback({ sentPeer: true, ok: false, data: { error: 'only the owner can add members' }, status: 403 }))
            .toEqual({ kind: 'error', text: 'Error al invitar: only the owner can add members', showLink: false });
    });
});

describe('buildLanCardAction', () => {
    it('renders exactly one action button for a LAN-only peer', () => {
        const html = buildLanCardAction({ id: 42 }, { ip: '192.168.1.50', port: 9091 });
        const btnCount = (html.match(/<button/g) || []).length;
        expect(btnCount).toBe(1);
        expect(html).toContain('data-action="invite-general"');
        expect(html).toContain('data-contact-id="42"');
        expect(html).toContain('<svg');
        expect(html).toContain('aria-label="Invitar o compartir un proyecto con este contacto en la red local"');
        // The unified button is not the old overlapping two-button shape:
        // no separate onclick showShareModal and no separate Invitar button.
        expect(html).not.toContain('showShareModal');
    });

    it('renders a single Invitar button for a contact without a LAN peer', () => {
        const html = buildLanCardAction({ id: 7 }, null);
        const btnCount = (html.match(/<button/g) || []).length;
        expect(btnCount).toBe(1);
        expect(html).toContain('data-action="invite-general"');
        expect(html).toContain('data-contact-id="7"');
        expect(html).toContain('Invitar');
        expect(html).not.toContain('Compartir');
        expect(html).not.toContain('showShareModal');
    });

    it('never produces the pre-change two-button overlap on one card', () => {
        const contact = { id: 9, did: 'did:ed25519:AAA' };
        const lanPeer = { ip: '192.168.1.50', port: 9091, did: 'did:ed25519:AAA' };
        const html = buildLanCardAction(contact, lanPeer);
        // Exactly one button, one data-action, one data-contact-id.
        expect((html.match(/data-action="invite-general"/g) || []).length).toBe(1);
        expect((html.match(/data-contact-id="9"/g) || []).length).toBe(1);
        // The label covers both invite and share for a LAN peer.
        expect(html).toContain('<svg');
        expect(html).toContain('aria-label="Invitar o compartir un proyecto con este contacto en la red local"');
    });
});
