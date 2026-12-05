/**
 * 22.12-10 (G-22.12-1-2, T-22.12-10-03): the visible contact name never
 * renders identity or machine material.
 *
 * Pure-logic module under test: imports the source file directly (same
 * shape as lan-fusion.test.ts), so no dist rebuild is needed to run this
 * suite.
 */

import { describe, it, expect } from 'vitest';
import { displayContactName, isUsernameShaped, isDIDShaped } from './contact-name.js';

const DID = 'did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';

describe('isUsernameShaped', () => {
	it('matches the exact machine vocabulary', () => {
		expect(isUsernameShaped('operator')).toBe(true);
		expect(isUsernameShaped('collab_7_123456789')).toBe(true);
	});

	it('never matches human names or empty values', () => {
		expect(isUsernameShaped('María')).toBe(false);
		expect(isUsernameShaped('operadora')).toBe(false);
		expect(isUsernameShaped('collab_x_y')).toBe(false);
		expect(isUsernameShaped('')).toBe(false);
		expect(isUsernameShaped(null)).toBe(false);
	});
});

describe('isDIDShaped', () => {
	it('matches the did:ed25519 prefix with a suffix', () => {
		expect(isDIDShaped(DID)).toBe(true);
	});

	it('rejects bare prefix, other schemes and empty', () => {
		expect(isDIDShaped('did:ed25519:')).toBe(false);
		expect(isDIDShaped('did:key:abc')).toBe(false);
		expect(isDIDShaped('María')).toBe(false);
		expect(isDIDShaped('')).toBe(false);
	});
});

describe('displayContactName', () => {
	it('renders a real stored name exactly as stored', () => {
		expect(displayContactName({ display_name: 'María del Salón', did: DID, remote_user_id: 3 })).toBe('María del Salón');
	});

	it('falls back to the neutral label for an empty name — never a short DID', () => {
		const out = displayContactName({ display_name: '', did: DID, remote_user_id: 3 });
		expect(out).toBe('Contacto sin nombre');
		expect(out).not.toContain('AAAA');
	});

	it('falls back to the neutral label for username-shaped stored names', () => {
		expect(displayContactName({ display_name: 'operator', did: DID, remote_user_id: 4 })).toBe('Contacto sin nombre');
		expect(displayContactName({ display_name: 'collab_7_123456789', did: DID, remote_user_id: 4 })).toBe('Contacto sin nombre');
	});

	it('falls back to the neutral label for a DID-shaped stored name (pre-existing rows, no migration)', () => {
		const out = displayContactName({ display_name: DID, remote_user_id: 5 });
		expect(out).toBe('Contacto sin nombre');
		expect(out).not.toContain('did:');
	});

	it('falls back to the neutral label with no identity data at all', () => {
		expect(displayContactName({})).toBe('Contacto sin nombre');
		expect(displayContactName(null)).toBe('Contacto sin nombre');
	});

	it('uses a human-shaped legacy username when display_name is empty', () => {
		expect(displayContactName({ display_name: '', username: 'maria', remote_user_id: 6 })).toBe('maria');
	});

	it('never uses a machine-shaped legacy username either', () => {
		expect(displayContactName({ display_name: '', username: 'operator', remote_user_id: 7 })).toBe('Contacto sin nombre');
	});
});
