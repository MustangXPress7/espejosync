/**
 * 22.10-04 (F-20, D-04/D-22..D-25): DID paste dialog validation tests.
 * 22.12-14 (G-22.12-2-2): the dialog is DID-only — the create payload carries
 * no name key unless a caller types one (the LAN path still does).
 *
 * Covers valid accept, broken-format reject with the literal did:ed25519:...
 * example, duplicate warn-plus-merge (info tone, never error), and
 * unknown-DID pending creation. The offline gate is asserted by spying the
 * ONLY two network seams (createContact / updateContactName): on invalid input
 * neither may be called — zero network calls before local validation (D-04).
 */

import { describe, it, expect, vi, beforeEach } from 'vitest';

// The dialog module is exercised through its compiled bundle, exactly like
// contacts.test.ts exercises dist/features/users/contacts.js (`npm test`
// rebuilds dist first via the pretest-equivalent `npm run build`).
import {
	DID_EXAMPLE,
	INVALID_DID_MESSAGE,
	duplicateDidMessage,
	defaultContactNameForDid,
	isAutoDefaultName,
	validateDidInput,
	findDuplicateDid,
	buildDidCreatePayload,
	submitDidContact,
} from '../../dist/features/users/did_dialog.js';

// Deterministic, well-formed DIDs: prefix plus 32 raw bytes in base64url.
// verifyUserId only checks the prefix and the decoded length, so fixed
// buffers are valid without any key material (and no key ever appears here).
function makeDid(fill: number): string {
	return 'did:ed25519:' + Buffer.alloc(32, fill).toString('base64url');
}

const ALICE_DID = makeDid(7);
const BOB_DID = makeDid(9);

function networkSpies() {
	return {
		createContact: vi.fn().mockResolvedValue({ id: 42 }),
		updateContactName: vi.fn().mockResolvedValue({ message: 'contact name updated' }),
	};
}

describe('did_dialog offline gate (D-04/D-24)', () => {
	beforeEach(() => {
		vi.clearAllMocks();
	});

	it('accepts a valid DID and defaults the name to the DID suffix (D-25)', () => {
		const checked = validateDidInput('  ' + ALICE_DID + '  ');
		expect(checked.ok).toBe(true);
		if (checked.ok) {
			expect(checked.did).toBe(ALICE_DID);
			expect(defaultContactNameForDid(checked.did)).toBe('');
		}
	});

	it('rejects broken formats with the message plus the literal example, storing nothing (D-24)', async () => {
		const broken = ['', '   ', 'not-a-did', 'did:ed25519:short', 'did:ed25519:!!!not-base64!!!', 'aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899'];
		for (const raw of broken) {
			const checked = validateDidInput(raw);
			expect(checked.ok).toBe(false);
			if (!checked.ok) {
				expect(checked.error).toContain(DID_EXAMPLE);
				expect(checked.error).toContain('did:ed25519:...');
			}
		}
		expect(INVALID_DID_MESSAGE).toContain('did:ed25519:...');

		// Zero network calls before local validation: neither seam fires.
		const spies = networkSpies();
		const result = await submitDidContact({
			did: 'rotura-total',
			displayName: 'Nadie',
			existingContacts: [],
			...spies,
		});
		expect(result.outcome).toBe('invalid');
		expect(result.message).toContain('did:ed25519:...');
		expect(spies.createContact).not.toHaveBeenCalled();
		expect(spies.updateContactName).not.toHaveBeenCalled();
	});

	it('never mistakes a seed-like hex string for a DID (T-22.10-09)', () => {
		expect(validateDidInput('00112233445566778899aabbccddeeff'.repeat(2)).ok).toBe(false);
	});
});

describe('did_dialog submit paths (D-22/D-23)', () => {
	beforeEach(() => {
		vi.clearAllMocks();
	});

	it('creates unknown DIDs as pending-first-encounter contacts with no name key so the server names them (D-22/D-25, 22.12-14)', async () => {
		const spies = networkSpies();
		const result = await submitDidContact({
			did: ALICE_DID,
			existingContacts: [],
			...spies,
		});
		expect(result.outcome).toBe('created');
		expect(result.tone).toBe('success');
		expect(result.contactId).toBe(42);
		expect(spies.updateContactName).not.toHaveBeenCalled();
		expect(spies.createContact).toHaveBeenCalledTimes(1);
		const payload = spies.createContact.mock.calls[0][0];
		expect(payload.did).toBe(ALICE_DID);
		// 22.12-14: the name-free dialog sends NO display_name at all; the
		// server derives the stored name itself (D-06 guard).
		expect('display_name' in payload).toBe(false);
	});

	it('still carries a caller-typed name when one is given (LAN addPeerAsContact)', async () => {
		const spies = networkSpies();
		await submitDidContact({ did: BOB_DID, displayName: '  Bea  ', existingContacts: [], ...spies });
		const payload = spies.createContact.mock.calls[0][0];
		expect(payload.display_name).toBe('Bea');
	});

	it('tones the duplicate outcome as an info notice, never an error (22.12-14)', async () => {
		const spies = networkSpies();
		const existing = [{ id: 7, did: ALICE_DID, display_name: 'Alicia vieja' }];
		const merged = await submitDidContact({ did: ALICE_DID, displayName: '', existingContacts: existing, ...spies });
		expect(merged.outcome).toBe('duplicate-merged');
		expect(merged.tone).toBe('info');

		spies.createContact.mockResolvedValueOnce({ id: 11, warning: 'El contacto ya existe: sin duplicados.' });
		const raced = await submitDidContact({ did: BOB_DID, displayName: '', existingContacts: [], ...spies });
		expect(raced.outcome).toBe('duplicate-merged');
		expect(raced.tone).toBe('info');

		const rejected = await submitDidContact({ did: 'rotura-total', displayName: '', existingContacts: [], ...spies });
		expect(rejected.outcome).toBe('invalid');
		expect(rejected.tone).toBe('error');
	});

	it('warns on duplicates and merges a typed name instead of a second row (D-23)', async () => {
		const spies = networkSpies();
		const existing = [{ id: 7, did: ALICE_DID, display_name: 'Alicia vieja' }];
		const result = await submitDidContact({
			did: ALICE_DID,
			displayName: 'Alicia nueva',
			existingContacts: existing,
			...spies,
		});
		expect(result.outcome).toBe('duplicate-merged');
		expect(result.contactId).toBe(7);
		expect(result.message).toContain('ya existe');
		expect(spies.createContact).not.toHaveBeenCalled();
		expect(spies.updateContactName).toHaveBeenCalledTimes(1);
		expect(spies.updateContactName).toHaveBeenCalledWith(7, 'Alicia nueva');
		expect(duplicateDidMessage('Alicia vieja')).toContain('ya existe');
	});

	it('never clobbers a customized name with an auto-default on duplicates (D-02/D-25)', async () => {
		const spies = networkSpies();
		const existing = [{ id: 7, did: ALICE_DID, display_name: 'Mi Alicia' }];
		const result = await submitDidContact({
			did: ALICE_DID,
			displayName: '',
			existingContacts: existing,
			...spies,
		});
		expect(result.outcome).toBe('duplicate-merged');
		expect(spies.createContact).not.toHaveBeenCalled();
		expect(spies.updateContactName).not.toHaveBeenCalled();
		expect(isAutoDefaultName(ALICE_DID, defaultContactNameForDid(ALICE_DID))).toBe(true);
		expect(isAutoDefaultName(ALICE_DID, 'Mi Alicia')).toBe(false);
	});

	it('surfaces a backend duplicate warning as a merge when the race hits (D-23)', async () => {
		const spies = networkSpies();
		spies.createContact.mockResolvedValueOnce({ id: 11, warning: 'El contacto ya existe: sin duplicados.' });
		const result = await submitDidContact({
			did: BOB_DID,
			displayName: '',
			existingContacts: [],
			...spies,
		});
		expect(result.outcome).toBe('duplicate-merged');
		expect(result.contactId).toBe(11);
	});

	it('finds duplicates by exact DID only', () => {
		const existing = [{ id: 1, did: ALICE_DID, display_name: 'A' }, { id: 2, display_name: ' legacy' }];
		expect(findDuplicateDid(existing, ALICE_DID)).toMatchObject({ id: 1 });
		expect(findDuplicateDid(existing, BOB_DID)).toBeNull();
		expect(findDuplicateDid([], ALICE_DID)).toBeNull();
	});

	it('builds the DID payload with the zero remote id the backend DID branch ignores, and no name key (22.12-14)', () => {
		const payload = buildDidCreatePayload(ALICE_DID, '');
		expect(payload).toMatchObject({ remote_user_id: 0, tailcat_addr: '', did: ALICE_DID });
		expect('display_name' in payload).toBe(false);

		const named = buildDidCreatePayload(ALICE_DID, '  Alicia  ');
		expect(named.display_name).toBe('Alicia');
	});

	describe('submitDidContact auto-invite delivery surfacing (symptom 3)', () => {
		it('returns a warning tone when the inviteFn reports delivered:false instead of silently succeeding', async () => {
			const spies = networkSpies();
			const inviteFn = vi.fn().mockResolvedValue({
				delivered: false,
				message: 'no se pudo contactar con el equipo del contacto',
			});
			const result = await submitDidContact({
				did: BOB_DID,
				displayName: '',
				existingContacts: [],
				...spies,
				inviteContact: inviteFn,
			});
			expect(result.outcome).toBe('created');
			expect(result.tone).toBe('warning');
			expect(result.message).toContain('no se pudo contactar');
			expect(result.contactId).toBe(42);
			expect(inviteFn).toHaveBeenCalledTimes(1);
		});

		it('keeps the success tone when the inviteFn reports delivered:true', async () => {
			const spies = networkSpies();
			const inviteFn = vi.fn().mockResolvedValue({ delivered: true, message: 'enviado' });
			const result = await submitDidContact({
				did: BOB_DID,
				displayName: '',
				existingContacts: [],
				...spies,
				inviteContact: inviteFn,
			});
			expect(result.outcome).toBe('created');
			expect(result.tone).toBe('success');
			expect(result.message).toBe('Contacto agregado');
		});

		it('warns instead of swallowing when the inviteFn throws', async () => {
			const spies = networkSpies();
			const inviteFn = vi.fn().mockRejectedValue(new Error('peer unreachable'));
			const result = await submitDidContact({
				did: BOB_DID,
				displayName: '',
				existingContacts: [],
				...spies,
				inviteContact: inviteFn,
			});
			expect(result.outcome).toBe('created');
			expect(result.tone).toBe('warning');
			expect(result.message).toContain('peer unreachable');
		});
	});
});
