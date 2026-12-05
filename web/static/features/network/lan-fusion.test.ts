/**
 * 22.12-09 (G-22.12-1-3): LAN→card fusion predicate.
 *
 * Strict DID equality stays primary; an IP-match fallback fires only when at
 * least one side is DID-less. Two differing non-empty DIDs never fuse (IPs
 * are observed, not authenticated — T-22.12-09-01).
 *
 * Pure-logic module under test: imports the source file directly (same shape
 * as share-card.test.ts), so no dist rebuild is needed to run this suite.
 */

import { describe, it, expect } from 'vitest';
import { lanPeerFusesIntoContact, contactLanHost } from './lan-fusion.js';

const DID_A = 'did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';
const DID_B = 'did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB';

function peer(over = {}) {
	return { hostname: 'pc', ip: '192.168.1.50', port: 53317, version: '2.0.0', ...over };
}

function contact(over = {}) {
	return { id: 7, display_name: 'Maria', server_url: 'http://192.168.1.50:53317', ...over };
}

describe('contactLanHost', () => {
	it('extracts the host from a bound server_url', () => {
		expect(contactLanHost(contact())).toBe('192.168.1.50');
	});

	it('is empty when the contact has no bound address', () => {
		expect(contactLanHost(contact({ server_url: '' }))).toBe('');
		expect(contactLanHost(contact({ server_url: null }))).toBe('');
		expect(contactLanHost({})).toBe('');
	});

	it('is empty for a malformed server_url instead of throwing', () => {
		expect(contactLanHost(contact({ server_url: 'no-es-url' }))).toBe('');
	});
});

describe('lanPeerFusesIntoContact (22.12-09)', () => {
	it('fuses on strict DID equality (primary rule)', () => {
		expect(lanPeerFusesIntoContact(peer({ did: DID_A }), contact({ did: DID_A }))).toBe(true);
	});

	it('never fuses two differing non-empty DIDs, even on the same IP', () => {
		expect(lanPeerFusesIntoContact(peer({ did: DID_A, ip: '192.168.1.50' }), contact({ did: DID_B, server_url: 'http://192.168.1.50:53317' }))).toBe(false);
	});

	it('fuses a DID-less LAN peer into a verified contact via IP (mid-session identity)', () => {
		expect(lanPeerFusesIntoContact(peer({ did: '' }), contact({ did: DID_A }))).toBe(true);
	});

	it('fuses a DID-announcing peer into a bare DID-less contact via IP', () => {
		expect(lanPeerFusesIntoContact(peer({ did: DID_A }), contact({ did: '' }))).toBe(true);
	});

	it('fuses when both sides are DID-less on the same IP', () => {
		expect(lanPeerFusesIntoContact(peer({ did: '' }), contact({ did: '' }))).toBe(true);
	});

	it('does not fuse on IP mismatch without a DID match', () => {
		expect(lanPeerFusesIntoContact(peer({ did: '', ip: '192.168.1.99' }), contact({ did: DID_A }))).toBe(false);
		expect(lanPeerFusesIntoContact(peer({ did: '', ip: '192.168.1.99' }), contact({ did: '' }))).toBe(false);
	});

	it('does not fuse when the peer carries no IP', () => {
		expect(lanPeerFusesIntoContact(peer({ did: '', ip: '' }), contact({ did: '' }))).toBe(false);
	});

	it('does not fuse a DID-less peer against a contact with no bound address', () => {
		expect(lanPeerFusesIntoContact(peer({ did: '' }), contact({ did: DID_A, server_url: '' }))).toBe(false);
	});

	it('rejects null sides', () => {
		expect(lanPeerFusesIntoContact(null, contact({ did: DID_A }))).toBe(false);
		expect(lanPeerFusesIntoContact(peer({ did: DID_A }), null)).toBe(false);
	});
});
