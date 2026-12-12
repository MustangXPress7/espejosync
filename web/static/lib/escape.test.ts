/**
 * 22.12-review (BL-02/BL-03, IN-01): pure escaper contract.
 *
 * showToast escapes message/title AT THE SINK with escapeText, and the
 * pending-share card carries names in data-* attributes via escapeAttr, so
 * these two functions ARE the XSS boundary for peer-controlled strings
 * (owner-controlled project_name, err.detail bodies, invite from_name).
 * These tests lock the boundary: script/img/event-handler payloads must
 * come out inert, and attribute-breakout payloads (quotes, backslashes)
 * must stay inside their attribute.
 *
 * Pure-logic module under test (zero DOM, zero imports) so the node
 * environment needs no mocks.
 */

import { describe, it, expect } from 'vitest';
import { escapeText, escapeAttr, escapeHtml } from './escape.js';

const SCRIPT = `</div><script>alert(1)</script>`;
const IMG = `<img src=x onerror=alert(1)>`;
const ATTR_BREAKOUT = `a" onmouseover="alert(1)`;
const BACKSLASH_TAIL = `x\\' , 'y`;

describe('escapeText (BL-02 toast sink)', () => {
	it('neutralizes script injection in peer-controlled names', () => {
		const out = escapeText(`Te has unido al proyecto: ${SCRIPT}`);
		expect(out).not.toContain('<script>');
		expect(out).toContain('&lt;script&gt;');
	});

	it('neutralizes img-onerror reflected bodies (err.detail)', () => {
		const out = escapeText(`Error: 500\n${IMG}`);
		expect(out).not.toContain('<img');
		expect(out).toContain('&lt;img');
	});

	it('escapes ampersands first (no double-unescape hole)', () => {
		expect(escapeText('&lt;')).toBe('&amp;lt;');
	});

	it('leaves safe Spanish prose untouched (no over-escaping)', () => {
		expect(escapeText('Proyecto bloqueado hasta sincronizar')).toBe(
			'Proyecto bloqueado hasta sincronizar',
		);
	});

	it('tolerates nullish input', () => {
		expect(escapeText(null as any)).toBe('');
		expect(escapeText(undefined as any)).toBe('');
	});
});

describe('escapeHtml (canonical complete variant, 24.14-01 single home)', () => {
	it('escapes &, <, > and both quotes (identical strength to escapeAttr)', () => {
		for (const fn of [escapeHtml, escapeAttr]) {
			expect(fn(`a & b <c> "d" 'e'`)).toBe('a &amp; b &lt;c&gt; &quot;d&quot; &#39;e&#39;');
		}
	});

	it('neutralizes script and img payloads in text sinks', () => {
		expect(escapeHtml(SCRIPT)).not.toContain('<script>');
		expect(escapeHtml(SCRIPT)).toContain('&lt;script&gt;');
		expect(escapeHtml(IMG)).not.toContain('<img');
		expect(escapeHtml(IMG)).toContain('&lt;img');
	});

	it('keeps attribute breakouts inside the attribute', () => {
		const out = escapeHtml(ATTR_BREAKOUT);
		expect(out).not.toContain('"');
		expect(out).toContain('&quot;');
		expect(escapeHtml(BACKSLASH_TAIL)).not.toContain(`'`);
		expect(escapeHtml(BACKSLASH_TAIL)).toContain('&#39;');
	});

	it('tolerates nullish input', () => {
		expect(escapeHtml(null as any)).toBe('');
		expect(escapeHtml(undefined as any)).toBe('');
	});
});

describe('escapeAttr (BL-03 card data attributes, IN-01)', () => {
	it('keeps a double-quote breakout inside the attribute', () => {
		const out = escapeAttr(ATTR_BREAKOUT);
		expect(out).not.toContain('"');
		expect(out).toContain('&quot;');
	});

	it('escapes single quotes and survives backslash tails', () => {
		const out = escapeAttr(BACKSLASH_TAIL);
		expect(out).not.toContain(`'`);
		expect(out).toContain('&#39;');
		expect(out).toContain('\\');
	});

	it('neutralizes tag injection in attribute position', () => {
		const out = escapeAttr(IMG);
		expect(out).not.toContain('<');
		expect(out).not.toContain('>');
	});

	it('decodes back to the original through dataset semantics', () => {
		// dataset returns entities decoded: the modal must receive the raw
		// name (showAcceptShareModal paints it via textContent, safe).
		const raw = `A'DikTok "Especial" \\ gira`;
		const encoded = escapeAttr(raw);
		const decoded = encoded
			.replace(/&#39;/g, `'`)
			.replace(/&quot;/g, '"')
			.replace(/&gt;/g, '>')
			.replace(/&lt;/g, '<')
			.replace(/&amp;/g, '&');
		expect(decoded).toBe(raw);
	});
});
