// @vitest-environment jsdom
/**
 * Regression for the normal-mode Conexiones column: buildConnectionsCards
 * must resolve its connection view-model builders in its own module scope.
 * Before the fix this threw ReferenceError with at least one contact, and
 * loadDashboard swallowed it, leaving the column without contact cards.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';

// The dashboard graph cycles through app-tabs/users-contacts; stub the
// TypeScript-flavoured seams this path never opens (same pattern as
// dash-accent-computed.test.ts).
vi.mock('./detail.js', () => ({ initProjectDetailRules: vi.fn() }));
vi.mock('../../ui/modal.js', () => ({ openModal: vi.fn(), closeModal: vi.fn() }));
vi.mock('../../core/join-utils.js', () => ({
	decodeJoinToken: vi.fn(() => null),
	extractJoinToken: vi.fn(() => null),
}));

import { buildConnectionsCards, loadDashboard } from './projects-dashboard.js';

function jsonResponse(body: unknown): Response {
	return {
		ok: true,
		status: 200,
		headers: { get: (n: string) => (n.toLowerCase() === 'content-type' ? 'application/json' : null) },
		json: async () => body,
		text: async () => JSON.stringify(body),
	} as unknown as Response;
}

const contact = {
	id: 7,
	display_name: 'Ada',
	username: 'ada',
	verified_at: '2026-12-01T00:00:00Z',
	did: 'did:ed25519:ada',
};

describe('normal-mode Conexiones cards (24.14 UAT regression)', () => {
	beforeEach(() => {
		Object.defineProperty(globalThis, 'fetch', {
			configurable: true,
			writable: true,
			value: vi.fn(async (url: string) => {
				if (String(url).includes('/api/projects/connections')) return jsonResponse([]);
				if (String(url).includes('/api/contacts/7/shared-projects')) {
					return jsonResponse({
						their_projects_where_i_collaborate: [],
						my_projects_where_they_collaborate: [],
					});
				}
				if (String(url).endsWith('/api/projects')) return jsonResponse([]);
				if (String(url).endsWith('/api/remote-projects')) return jsonResponse([]);
				if (String(url).includes('/api/network/peers')) return jsonResponse([]);
				if (String(url).endsWith('/api/contacts')) return jsonResponse([contact]);
				if (String(url).includes('/api/activity')) return jsonResponse({ activities: [], unread: 0 });
				if (String(url).includes('/api/network/shares')) return jsonResponse([]);
				return jsonResponse({});
			}),
		});
	});

	it('renders a connection card for an accepted contact without ReferenceError', async () => {
		const html = await buildConnectionsCards([contact], new Map(), new Map());

		expect(html).toContain('connection-card');
		expect(html).toContain('data-contact-id="7"');
		expect(html).toContain('Ada');
		expect(html).toContain('Sin proyectos');
	});

	it('loadDashboard paints the contact into #dash-peers in normal mode', async () => {
		document.body.innerHTML = `
			<div id="dash-greeting"></div>
			<span id="stat-projects"></span>
			<span id="stat-peers"></span>
			<section id="dash-projects"></section>
			<section id="dash-peers"></section>`;

		await loadDashboard();

		const column = document.getElementById('dash-peers');
		expect(column?.innerHTML).toContain('connection-card');
		expect(column?.innerHTML).toContain('data-contact-id="7"');
		expect(column?.innerHTML).toContain('Ada');
		expect(document.getElementById('stat-peers')?.textContent).toBe('1');
	});
});
