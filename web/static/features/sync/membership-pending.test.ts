import { describe, it, expect } from 'vitest';
import { membershipPendingSummary, membershipPendingLinkHtml } from './parking-view.js';
import { activityActionLabel, membershipNoticeHtml } from './alerts-view.js';

describe('membership-pending (24.6-02)', () => {
	const didA = 'did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';
	const didAUnderscore = 'did_ed25519_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';

	it('dos filas de parking para el mismo DID normalizado en dos grafías cuentan como 2', () => {
		// Backend-only input shape: two entries can't share key; instead verify
		// recompute mode merges two spellings keyed by normalized DID.
		const parked = [
			{ change_id: 1, author_did: didA },
			{ change_id: 2, author_did: didAUnderscore },
		];
		const summary = membershipPendingSummary([{ did: didA, pending_count: 0 }], parked);
		expect(summary[0].count).toBe(2);
		expect(summary[0].changeIds).toEqual([1, 2]);
	});

	it('backend pending_memberships pending_count>0 renders link', () => {
		const summary = membershipPendingSummary([{ did: didA, pending_count: 3, change_ids: [1, 2, 3] }], null);
		expect(summary).toHaveLength(1);
		expect(summary[0].count).toBe(3);
	});

	it('un DID sin parking cuenta 0 y no genera enlace', () => {
		const summary = membershipPendingSummary([{ did: didA, pending_count: 0 }], []);
		expect(summary).toHaveLength(0);
		expect(membershipPendingLinkHtml({ did: didA, count: 0 }, (s) => String(s))).toBe('');
	});

	it('el enlace lleva a la pestaña de proyecto y el texto es "N cambios pendientes", nunca enviado/aplicado', () => {
		const html = membershipPendingLinkHtml({ did: didA, count: 2 }, (s) => String(s).replace(/&/g, '&amp;'));
		expect(html).toContain('membership-pending-link');
		expect(html).toContain('2 cambios pendientes');
		expect(html).not.toContain('enviado');
		expect(html).not.toContain('aplicado');
	});

	it('el enlace escapa DID y atributos', () => {
		const html = membershipPendingLinkHtml({ did: 'x" onmouseover="evil', count: 1 }, (s) => String(s).replace(/&/g, '&amp;').replace(/"/g, '&quot;'));
		expect(html).not.toContain('onmouseover="evil"');
	});

	it('already-approved DIDs are filtered out', () => {
		const out = membershipPendingSummary([{ did: didA, pending_count: 1 }], null, [didAUnderscore]);
		expect(out).toHaveLength(0);
	});

	it('las etiquetas de actividad nuevas son las del español acordado', () => {
		expect(activityActionLabel('membership_included')).toBe('incluyó a un miembro en');
		expect(activityActionLabel('membership_excluded')).toBe('no incluyó a un miembro en');
	});

	it('membershipNoticeHtml honest count + escape, empty when none', () => {
		expect(membershipNoticeHtml({ did: didA, count: 0 })).toBe('');
		const h = membershipNoticeHtml({ did: 'a<b', count: 2 });
		expect(h).toContain('2 cambios pendientes');
		expect(h).not.toContain('a<b');   // escaped
		expect(h).toContain('Contacto desconocido'); // nunca el DID crudo
	});

	it('membershipNoticeHtml usa el nombre de contacto resuelto cuando lo hay', () => {
		const h = membershipNoticeHtml({ did: didA, nombre: 'Ana', count: 1 });
		expect(h).toContain('1 cambio pendiente');
		expect(h).toContain('Ana');
		expect(h).not.toContain(didA);
	});
});
