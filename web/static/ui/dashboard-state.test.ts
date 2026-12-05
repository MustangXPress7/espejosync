// @vitest-environment jsdom
/** Dashboard poll state contract (23.17 review, P5). */

import { describe, it, expect, beforeEach } from 'vitest';
import { captureDashboardDetails, restoreDashboardDetails, hasActiveInlineEdit } from './dashboard-state.js';

let root: HTMLElement;

beforeEach(() => {
	document.body.innerHTML = '<div id="cards"></div>';
	root = document.getElementById('cards') as HTMLElement;
});

function setCards(html: string) {
	root.innerHTML = html;
}

describe('dashboard details state', () => {
	it('captures and restores open flags keyed by the card id', () => {
		setCards(`
			<div class="dash-card" data-project-id="7"><details open><summary>A</summary></details></div>
			<div class="dash-card" data-project-id="8"><details><summary>B</summary></details></div>`);
		const snapshot = captureDashboardDetails(root);
		expect(snapshot).toEqual([
			{ key: 'p:7', open: true },
			{ key: 'p:8', open: false },
		]);

		setCards(`
			<div class="dash-card" data-project-id="7"><details><summary>A</summary></details></div>
			<div class="dash-card" data-project-id="8"><details><summary>B</summary></details></div>`);
		restoreDashboardDetails(root, snapshot);
		const details = root.querySelectorAll('details');
		expect(details[0].open).toBe(true);
		expect(details[1].open).toBe(false);
	});

	it('keys contact and peer cards, and falls back to position', () => {
		setCards(`
			<div class="contact-card" data-contact-id="3"><details open></details></div>
			<div class="contact-card" data-peer-key="did:ed25519:abc"><details open></details></div>
			<details></details>`);
		expect(captureDashboardDetails(root).map(s => s.key)).toEqual(['c:3', 'k:did:ed25519:abc', 'i:2']);
	});

	it('ignores cards that disappeared and leaves new cards alone', () => {
		setCards('<div data-project-id="7"><details open></details></div>');
		const snapshot = captureDashboardDetails(root);
		setCards('<div data-project-id="9"><details></details></div>');
		restoreDashboardDetails(root, snapshot);
		expect((root.querySelector('details') as HTMLDetailsElement).open).toBe(false);
	});
});

describe('hasActiveInlineEdit', () => {
	it('is false for a readonly name field', () => {
		setCards('<input class="contact-name-input" readonly />');
		const input = root.querySelector('input') as HTMLInputElement;
		input.focus();
		expect(hasActiveInlineEdit(root)).toBe(false);
	});

	it('is true while a non-readonly field inside the container has focus', () => {
		setCards('<input class="contact-name-input" />');
		const input = root.querySelector('input') as HTMLInputElement;
		input.focus();
		expect(document.activeElement).toBe(input);
		expect(hasActiveInlineEdit(root)).toBe(true);
	});

	it('is false when focus is outside the container', () => {
		document.body.insertAdjacentHTML('beforeend', '<input id="outside" />');
		setCards('<input class="contact-name-input" />');
		(document.getElementById('outside') as HTMLInputElement).focus();
		expect(hasActiveInlineEdit(root)).toBe(false);
	});
});
