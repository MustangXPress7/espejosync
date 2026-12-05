// @vitest-environment jsdom
/**
 * REGRESIÓN — servidor con un proyecto alojado (bug "server-new-project-lost").
 *
 * `loadServerDashboard` pintaba la tarjeta de un proyecto alojado con
 * `${escapeHtml(transport)}`, pero `transport` no existe en ese ámbito: la
 * plantilla lanzaba ReferenceError, el catch pintaba el estado de error y el
 * dashboard del servidor dejaba de mostrar la conexión del propietario y el
 * proyecto recién alojado.
 *
 * La prueba NO simula el render: importa el app.js real y dispara la acción
 * delegada `act_16`, que es la que invoca `loadServerDashboard` en producción.
 */

import { describe, it, expect, beforeAll, vi } from 'vitest';

function jsonResponse(body: unknown, ok = true, status = 200): Response {
	return {
		ok,
		status,
		headers: { get: (n: string) => (n.toLowerCase() === 'content-type' ? 'application/json' : null) },
		json: async () => body,
		text: async () => JSON.stringify(body),
	} as unknown as Response;
}

const hostedRow = {
	id: 7,
	project_id: 1,
	project_name: 'pppppppp',
	name: 'pppppppp',
	server_url: 'http://192.168.1.39:9595',
	tailcat_addr: 'tcpOWNER.ts.net',
	member_count: 1,
	last_seen_at: new Date().toISOString(),
};

const ownerContact = {
	id: 1,
	did: 'did:ed25519:OWNER',
	display_name: 'propi2',
	server_url: 'http://192.168.1.39:9595',
	tailcat_addr: 'tcpOWNER.ts.net',
};

describe('dashboard del servidor con proyecto alojado', () => {
	beforeAll(async () => {
		Object.defineProperty(globalThis, 'localStorage', {
			configurable: true,
			value: { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} },
		});
		(window as any).showToast = vi.fn();
		(window as any).confirmDangerous = vi.fn().mockResolvedValue(true);
		Object.defineProperty(globalThis, 'fetch', {
			configurable: true,
			writable: true,
			value: vi.fn(async (url: string) => {
				if (url === '/api/remote-projects') return jsonResponse([hostedRow]);
				if (url === '/api/db/integrity') return jsonResponse({ findings: [] });
				if (url === '/api/contacts/' || url === '/api/contacts') return jsonResponse([ownerContact]);
				return jsonResponse({});
			}),
		});
		// El módulo se importa una sola vez: las escuchas delegadas de
		// `act_16` se registran en este momento, igual que en la SPA real.
		// El bundle dist es autocontenido y es lo que sirve la app (//go:embed):
		// importar app.js fallaría porque ui/modal.js mezcla TS en un .js.
		await import('./dist/app.js');
	});

	it('renderiza el proyecto alojado y la conexión del propietario sin lanzar ReferenceError', async () => {
		document.body.innerHTML = `
			<div id="dashboard-server-mgmt" class="hidden"></div>
			<div id="servidor-projects"></div>
			<div id="servidor-contacts"></div>
			<div id="servidor-integrity" class="u-js-hidden"></div>
			<div id="servidor-integrity-text"></div>
			<div id="servidor-placeholder"></div>
			<span id="stat-server-projects"></span>
			<span id="stat-server-contacts"></span>
			<button id="refresh" data-action="act_16">Refrescar</button>
		`;

		const loggedErrors: unknown[][] = [];
		const consoleError = vi.spyOn(console, 'error').mockImplementation((...args: unknown[]) => {
			loggedErrors.push(args.map((a) => (a instanceof Error ? `${a.name}: ${a.message}` : String(a))));
		});
		(document.getElementById('refresh') as HTMLElement).click();
		// loadServerDashboard es async: deja que terminen los awaits internos.
		await new Promise((resolve) => setTimeout(resolve, 50));
		consoleError.mockRestore();

		// Ningún error: antes del fix aquí aparecía
		// `ReferenceError: transport is not defined`.
		expect(loggedErrors).toEqual([]);

		const projectsEl = document.getElementById('servidor-projects') as HTMLElement;
		const contactsEl = document.getElementById('servidor-contacts') as HTMLElement;

		// Si la plantilla lanza ReferenceError, el catch deja projectsEl vacío.
		expect(projectsEl.textContent).toContain('pppppppp');
		expect(projectsEl.querySelector('.project-card[data-role="remote"]')).not.toBeNull();
		// La tarjeta del colaborador (propietario alojado) también debe pintarse.
		expect(contactsEl.textContent).toContain('propi2');
	});
});
