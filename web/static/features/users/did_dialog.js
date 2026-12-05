/**
 * 22.10-04 (F-20, D-04/D-22..D-25): DID paste dialog logic for +Nuevo Contacto.
 *
 * 22.12-14 (G-22.12-2-2): the add-contact dialog is DID-only — the name field
 * was removed (rename stays available on the contact itself via the existing
 * PUT path), so the dialog's create payload carries no name key and the
 * server derives the stored name itself (D-06 guard, DID-suffix default). The
 * bare pasted token cryptographically carries no name either way, so nothing
 * is lost by dropping the field.
 *
 * This module holds the pure, testable core. DOM wiring lives in app.js
 * (showAddContactDidModal and friends); creation goes through contactsApi,
 * never raw api; the offline verifyUserId gate runs BEFORE any network call
 * (D-04). The only DID validators in the codebase are lib verifyUserId here
 * and crypto.VerifyUserID on the backend — never hand-rolled regex, never a
 * private key or seed (format validation only, T-22.10-09).
 */
import { verifyUserId } from '../../lib/crypto.js';

// D-24: the literal example rides in every broken-format rejection.
export const DID_EXAMPLE = 'did:ed25519:...';

export const INVALID_DID_MESSAGE =
	'Token de identidad inválido. Pega el DID tal como aparece en el perfil, por ejemplo: ' + DID_EXAMPLE;

export function duplicateDidMessage(displayName) {
	const name = (displayName || '').trim();
	return name
		? `El contacto ya existe («${name}»): se conserva en tu lista sin duplicados.`
		: 'El contacto ya existe: se conserva en tu lista sin duplicados.';
}

// D-25: the identity brings no name (bare DID token), so the dialog defaults
// to the DID suffix — the same `Usuario <sufijo>` shape as contacts.js
// addContact — and the name stays editable afterwards via the existing PUT
// name path (both here and in Conexiones).
// D-23.5-09 / symptom 9: an unnamed DID contact must NOT inherit a fabricated
// "Usuario <did-suffix>" label — that machine-looking default previously
// blocked the mutual-contact accept flow from completing. Leave the name
// empty so the neutral UI fallback ("Sin nombre" / DID slice) renders and
// the real name can arrive later via handleAcceptShare.
export function defaultContactNameForDid(did) {
	return '';
}

// True when `name` is exactly what the dialog would have auto-filled for
// `did` — i.e. the user never typed a name. Used to avoid clobbering a
// customized stored name with an auto-default on the duplicate-merge path.
export function isAutoDefaultName(did, name) {
	return (name || '').trim() === defaultContactNameForDid(did);
}

// Offline gate (D-04): pure format validation, zero network.
export function validateDidInput(rawDid) {
	const did = (rawDid || '').trim();
	if (!did || !verifyUserId(did)) {
		return { ok: false, error: INVALID_DID_MESSAGE };
	}
	return { ok: true, did };
}

// D-23: duplicates merge into the existing row instead of creating a second
// one. Lookup runs against the in-memory contacts payload (no fetch here).
export function findDuplicateDid(contacts, did) {
	const list = contacts || [];
	for (const c of list) {
		if (c && (c.did || '') === did) return c;
	}
	return null;
}

// D-22: valid-but-unknown DIDs are kept as pending-first-encounter contacts —
// no valid DID is ever lost. The backend persists via UpsertContactByDID and
// the row renders with the `sin verificar` chip until a live connection
// binds it. remote_user_id is unknowable on this path (0 placeholder); the
// backend DID branch ignores it.
// 22.12-14: display_name rides ONLY when the caller actually typed one (the
// dialog no longer has a name field, so the key is omitted entirely and the
// server derives the stored name itself — D-06 guard / DID-suffix default).
// LAN callers (addPeerAsContact) still pass a hostname and keep the key.
export function buildDidCreatePayload(did, displayName) {
	const typed = (displayName || '').trim();
	const payload = {
		remote_user_id: 0,
		tailcat_addr: '',
		did,
	};
	if (typed) payload.display_name = typed;
	return payload;
}

/**
 * Offline-first submit orchestration (D-04/D-22/D-23/D-24).
 *
 * Order is the contract: (1) local verifyUserId gate — `createContact` and
 * `updateContactName` are NEVER called when validation fails; (2) duplicate
 * warn-plus-merge against `existingContacts` (D-23/D-02: a user-typed name
 * wins, an auto-default never clobbers); (3) pending-first-encounter create
 * (D-22). Network failures propagate to the caller (the dialog surfaces
 * them); backend 400s on this path mean defense-in-depth, not flow.
 *
 * 22.12-14: every result carries a `tone` ('error' | 'info' | 'success') so
 * the dialog toast renders the duplicate-merge as a notice, not a failure,
 * and a validation rejection as an error. `updateContactName` is optional —
 * the DID-only dialog passes no name, so the rename branch never runs there.
 */
export async function submitDidContact({ did, displayName, existingContacts, createContact, updateContactName, inviteContact, deliverInvite, autoInvite, shareContact, createShare, sendInvite, onCreated, invite }) {
	const checked = validateDidInput(did);
	if (!checked.ok) {
		return { outcome: 'invalid', tone: 'error', message: checked.error, contactId: null };
	}
	const cleanDid = checked.did;
	const typed = (displayName || '').trim();

	const existing = findDuplicateDid(existingContacts, cleanDid);
	if (existing) {
		if (typed && typed !== existing.display_name && typeof updateContactName === 'function') {
			await updateContactName(existing.id, typed);
		}
		return {
			outcome: 'duplicate-merged',
			tone: 'info',
			message: duplicateDidMessage(existing.display_name),
			contactId: existing.id,
		};
	}

	const created = await createContact(buildDidCreatePayload(cleanDid, typed));
	if (created && created.warning) {
		return { outcome: 'duplicate-merged', tone: 'info', message: created.warning, contactId: created.id || null };
	}
	// 23.9: every new DID contact starts a handshake. Say that instead of the
	// generic "added", which read as if the other side already knew.
	const createdMessage = created && created.pending
		? 'Solicitud de contacto enviada: el contacto aparecerá verificado cuando la acepte.'
		: 'Contacto agregado';
	// D-23.5-08: auto-invite — deliver the mutual-contact request to the peer
	// via POST /api/network/share project_id:0. Best-effort: a missing address
	// or delivery failure never rolls back the local contact; the delivery
	// result is surfaced to the caller so the dialog shows an honest toast
	// instead of claiming success when the peer was never notified (symptom 3).
	let inviteResult = null;
	const inviteFn = [inviteContact, deliverInvite, autoInvite, shareContact, createShare, sendInvite, onCreated, invite].find((f) => typeof f === 'function');
	if (inviteFn) {
		try { inviteResult = await inviteFn(created, cleanDid); } catch (e) {
			inviteResult = {
				ok: false,
				delivered: false,
				message: e && e.message ? String(e.message) : 'no se pudo entregar la invitación',
			};
		}
	}
	if (inviteResult && inviteResult.delivered === false) {
		const msg = (typeof inviteResult.message === 'string' && inviteResult.message)
			|| 'El contacto no fue notificado; usa el enlace para invitar manualmente';
		return {
			outcome: 'created',
			tone: 'warning',
			message: msg,
			contactId: (created && created.id) || null,
			inviteResult,
		};
	}
	return { outcome: 'created', tone: 'success', message: createdMessage, contactId: (created && created.id) || null };
}
