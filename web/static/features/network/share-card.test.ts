/**
 * 22.12-review BL-03: pending-share card must not build inline handlers
 * from untrusted invite data.
 *
 * The old template interpolated project_name/from_name (LAN input,
 * owner-controlled over the join flow) into a double-quoted onclick
 * attribute while escaping only single quotes: a `"` closed the attribute
 * and a trailing `\` defeated the quote escaping — stored XSS on render,
 * no click needed. The card now carries names in data-* attributes
 * (escapeAttr) and wires Aceptar/Rechazar through addEventListener.
 *
 * Pure-logic module under test (zero DOM — the binder takes a minimal
 * querySelectorAll/addEventListener/dataset fake).
 */

import { describe, it, expect, vi } from 'vitest';
import { pendingShareCardHtml, bindShareCardActions } from './share-card.js';

const EVIL_NAME = `a" onmouseover="alert(1)`;
const EVIL_FROM = `x\\', 'y`;
const SCRIPT_NAME = `</div><script>alert(1)</script>`;

describe('pendingShareCardHtml (BL-03)', () => {
	it('emits no inline handlers', () => {
		const html = pendingShareCardHtml(
			{ id: 1, project_name: 'Docu', from_name: 'Maria', folder_path: '/d' },
			false,
		);
		expect(html).not.toContain('onclick');
		expect(html).not.toContain('onmouseover="');
	});

	it('keeps a double-quote breakout inside the data attribute', () => {
		const html = pendingShareCardHtml(
			{ id: 2, project_name: EVIL_NAME, from_name: 'Maria', folder_path: '/d' },
			false,
		);
		// The attribute value (first "..." run after data-project-name=)
		// holds only entities — no raw quote, so the attribute closes
		// exactly where the template closes it (no breakout).
		const m = html.match(/data-project-name="([^"]*)"/);
		expect(m).not.toBeNull();
		expect(m![1]).toBe('a&quot; onmouseover=&quot;alert(1)');
	});

	it('neutralizes script payloads in text and attribute slots', () => {
		const html = pendingShareCardHtml(
			{ id: 3, project_name: SCRIPT_NAME, from_name: SCRIPT_NAME, folder_path: '/d' },
			false,
		);
		expect(html).not.toContain('<script>');
		expect(html).toContain('&lt;script&gt;');
	});

	it('coerces a non-numeric share id instead of interpolating it', () => {
		const html = pendingShareCardHtml(
			{ id: '7";alert(1)//', project_name: 'Docu', from_name: 'M', folder_path: '/d' },
			false,
		);
		expect(html).toContain('data-share-id="0"');
		expect(html).not.toContain('alert(1)//');
	});

	it('keeps the unknown-sender badge and the test ids', () => {
		const html = pendingShareCardHtml(
			{ id: 4, project_name: 'Docu', from_name: '', folder_path: '/d' },
			true,
		);
		expect(html).toContain('origen desconocido');
		expect(html).toContain('data-testid="accept-share-btn"');
		expect(html).toContain('data-testid="reject-share-btn"');
	});

	it('renders a known sender name escaped in the meta line', () => {
		const html = pendingShareCardHtml(
			{ id: 5, project_name: 'Docu', from_name: EVIL_NAME, folder_path: '/d' },
			false,
		);
		// Element-text slot: & < > encoded (repo escapeHtml parity); raw
		// quotes in TEXT are inert (no attribute/JS-string layer here).
		expect(html).toContain('De: a" onmouseover="alert(1)');
		const m = html.match(/De: (.*?)<\/span>/);
		expect(m).not.toBeNull();
		expect(m![1]).not.toContain('<');
		expect(m![1]).not.toContain('>');
	});
});

describe('pendingShareCardHtml contact-request (D-23.5-09)', () => {
	const contactRequest = {
		id: 7,
		project_id: 0,
		project_name: 'Contacto',
		from_name: 'Ana',
		folder_path: '/',
		status: 'pending',
	};

	it('omits Carpeta remota for a contact-request share (the "/" prompt fix)', () => {
		const html = pendingShareCardHtml(contactRequest, false);
		expect(html).not.toContain('Carpeta remota');
		expect(html).not.toContain('folder_path');
	});

	it('renders Pendiente state for a pending contact request', () => {
		const html = pendingShareCardHtml(contactRequest, false);
		expect(html).toContain('Pendiente');
	});

	// 23.17.1 (bug 2): el antiguo argumento era `!matchShareToContact`, y una
	// solicitud entrante no tiene contacto local todavía → el nombre se ocultaba.
	it('muestra el nombre del emisor sin contacto local (bug 2)', () => {
		const html = pendingShareCardHtml({ ...contactRequest, from_name: 'Alicia' }, true);
		expect(html).toContain('De: Alicia');
		expect(html).not.toContain('origen desconocido');
	});

	it('reserva «origen desconocido» para shares sin from_name (bug 2)', () => {
		const html = pendingShareCardHtml({ ...contactRequest, from_name: '   ' }, false);
		expect(html).toContain('origen desconocido');
		expect(html).not.toContain('De: Alicia');
	});

	it('renders Aceptado state for an accepted contact request', () => {
		const html = pendingShareCardHtml({ ...contactRequest, status: 'accepted' }, false);
		expect(html).toContain('Aceptado');
	});

	it('renders Rechazado state for a rejected contact request', () => {
		const html = pendingShareCardHtml({ ...contactRequest, status: 'rejected' }, false);
		expect(html).toContain('Rechazado');
	});

	it('detects contact request via project_id=0 + project_name=Contacto even without isContactRequest flag', () => {
		const html = pendingShareCardHtml({
			id: 8,
			project_id: 0,
			project_name: 'Contacto',
			from_name: 'Luis',
			folder_path: '/',
			status: 'pending',
		}, false);
		expect(html).not.toContain('Carpeta remota');
		expect(html).toContain('Pendiente');
	});

	it('escapes peer-supplied from_name in contact-request meta (no inline handlers)', () => {
		const html = pendingShareCardHtml({
			...contactRequest,
			from_name: `a" onmouseover="alert(1)`,
		}, false);
		// Element-text slot: & < > encoded (escapeHtml parity); raw quotes
		// in TEXT are inert (no attribute/JS-string layer here), matching
		// the existing 'renders a known sender name escaped' precedent.
		expect(html).not.toContain('<script>');
		expect(html).not.toContain('onmouseover=<');
		const m = html.match(/De: (.*?)<\/span>/);
		expect(m).not.toBeNull();
		expect(m![1]).not.toContain('<');
		expect(m![1]).not.toContain('>');
		// The attribute slot is escapeAttr-guarded (no breakout).
		expect(html).toContain('data-from-name="a&quot; onmouseover=&quot;alert(1)"');
	});
});

function fakeButton(dataset) {
	return {
		dataset,
		_listeners: {},
		addEventListener(ev, fn) {
			this._listeners[ev] = fn;
		},
		click() {
			this._listeners.click();
		},
	};
}

describe('bindShareCardActions', () => {
	it('delivers decoded raw values to the modal on accept click', () => {
		const acceptBtn = fakeButton({
			acceptShare: '9',
			projectName: `A'DikTok "Especial"`,
			fromName: 'María',
		});
		const rejectBtn = fakeButton({ rejectShare: '9' });
		const root = {
			querySelectorAll(sel) {
				if (sel === '[data-accept-share]') return [acceptBtn];
				if (sel === '[data-reject-share]') return [rejectBtn];
				return [];
			},
		};
		const onAccept = vi.fn();
		const onReject = vi.fn();
		bindShareCardActions(root, onAccept, onReject);

		acceptBtn.click();
		expect(onAccept).toHaveBeenCalledTimes(1);
		expect(onAccept).toHaveBeenCalledWith(9, `A'DikTok "Especial"`, 'María');

		rejectBtn.click();
		expect(onReject).toHaveBeenCalledTimes(1);
		expect(onReject).toHaveBeenCalledWith(9);
	});

	it('ignores a root without querySelectorAll', () => {
		expect(() => bindShareCardActions(null, vi.fn(), vi.fn())).not.toThrow();
		expect(() => bindShareCardActions({}, vi.fn(), vi.fn())).not.toThrow();
	});

	it('accepts a backslash-tail name without breaking the call (F-UAT-10 kin)', () => {
		const acceptBtn = fakeButton({
			acceptShare: '11',
			projectName: EVIL_FROM,
			fromName: '',
		});
		const root = { querySelectorAll: (sel) => (sel === '[data-accept-share]' ? [acceptBtn] : []) };
		const onAccept = vi.fn();
		bindShareCardActions(root, onAccept, vi.fn());
		acceptBtn.click();
		expect(onAccept).toHaveBeenCalledWith(11, EVIL_FROM, '');
	});
});
