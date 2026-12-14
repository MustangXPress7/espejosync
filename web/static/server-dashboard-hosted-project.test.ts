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

	// 24.15-06 (G-24.15-3a): un proyecto propio id=1 y uno de colaborador unido
	// con project_id=1 conviven en el dashboard. El discriminador es local_path:
	// la fila unida trae la ruta absoluta del espacio de trabajo; la fila
	// own-register ("En servidor" del propietario) llega SIN local_path
	// (omitido por omitempty en el payload real), solo con folder_path '/'.
	// El caso dispara el trigger de producción real: el CustomEvent
	// 'espejo:refresh-surfaces' que el bundle escucha en app.js y que invoca
	// el loadDashboard interno donde vive el filtro.
	it('colisión id=1: la tarjeta unida se pinta y la own-register no cuenta como unida', async () => {
		const joinedRow = {
			id: 41,
			project_id: 1,
			project_name: 'Proyecto unido',
			server_url: 'http://custodio:9091',
			local_path: 'C:/espacios/proyecto-unido',
		};
		const ownRegisterRow = {
			id: 42,
			project_id: 1,
			project_name: 'Proyecto propio',
			server_url: 'http://custodio:9091',
			folder_path: '/',
			// Sin local_path: así llega la fila own-register real (omitempty).
		};
		Object.defineProperty(globalThis, 'fetch', {
			configurable: true,
			writable: true,
			value: vi.fn(async (url: string) => {
				if (url === '/api/projects') {
					return jsonResponse([{ id: 1, name: 'Proyecto propio', owner_id: 1, created_at: '2026-01-01T00:00:00Z' }]);
				}
				if (url === '/api/remote-projects') return jsonResponse([joinedRow, ownRegisterRow]);
				if (url === '/api/network/peers') return jsonResponse([]);
				if (url === '/api/contacts') return jsonResponse([]);
				if (url.startsWith('/api/activity')) return jsonResponse({ activities: [], unread: 0 });
				return jsonResponse({});
			}),
		});
		document.body.innerHTML = `
			<div id="dash-greeting"><span class="dash-greeting-text"></span></div>
			<span id="stat-projects"></span>
			<span id="stat-peers"></span>
			<div id="dash-projects"></div>
			<div id="dash-peers"></div>
		`;

		document.dispatchEvent(new CustomEvent('espejo:refresh-surfaces', { detail: { surfaces: ['dashboard'] } }));

		const dashProjects = document.getElementById('dash-projects') as HTMLElement;
		await vi.waitFor(() => {
			expect(dashProjects.querySelector('.project-card[data-role="owner"]')).not.toBeNull();
		}, { timeout: 3000 });

		const remoteCards = dashProjects.querySelectorAll('.project-card[data-role="remote"]');
		// La fila unida cuenta como unida y pinta su tarjeta…
		expect(remoteCards).toHaveLength(1);
		expect(remoteCards[0].getAttribute('data-remote-id')).toBe('41');
		// …y la own-register no cuenta como unida ni pinta tarjeta remota.
		expect(dashProjects.querySelector('[data-remote-id="42"]')).toBeNull();
		expect(document.getElementById('stat-projects')?.textContent).toBe('2');
	});
});
