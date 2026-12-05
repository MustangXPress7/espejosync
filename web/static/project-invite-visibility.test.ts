// @vitest-environment jsdom
/**
 * REGRESIÓN — el colaborador debe VER la invitación de proyecto que llega por
 * /api/network/share-incoming (project_id>0). El commit 23.17.1-04 eliminó
 * `renderPendingProjectShares` junto con el panel legacy /api/invites/*, y el
 * share quedó almacenado pero sin superficie para aceptarlo.
 *
 * Usa el bundle real (lo que sirve //go:embed) y la función restaurada, sin
 * simular el render.
 */

import { describe, it, expect, beforeAll, vi } from 'vitest';

const incomingProjectInvite = {
	id: 42,
	token: 'firmado-por-la-autoridad',
	from_name: 'propi3',
	from_url: 'http://192.168.1.39:9595',
	project_id: 1,
	project_name: 'ttttttttttt',
	folder_path: '/',
	access: 'rw',
	status: 'pending',
	direction: 'in',
	expires_at: new Date(Date.now() + 3600_000).toISOString(),
};

describe('visibilidad de la invitación de proyecto en el colaborador', () => {
	beforeAll(async () => {
		Object.defineProperty(globalThis, 'localStorage', {
			configurable: true,
			value: { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} },
		});
		(window as any).showToast = vi.fn();
		Object.defineProperty(globalThis, 'fetch', {
			configurable: true,
			writable: true,
			value: vi.fn(async () => ({ ok: true, status: 200, headers: { get: () => 'application/json' }, json: async () => [] })),
		});
		await import('./dist/app.js');
	});

	it('pinta la invitación entrante en Proyectos con Aceptar y Rechazar', () => {
		document.body.innerHTML = '<div id="dash-projects"></div>';
		const render = (window as any).renderPendingProjectShares;
		expect(typeof render).toBe('function');

		render([incomingProjectInvite]);

		const column = document.getElementById('dash-projects') as HTMLElement;
		expect(column.textContent).toContain('Invitaciones de proyecto');
		expect(column.textContent).toContain('ttttttttttt');
		expect(column.querySelector('[data-accept-share="42"]')).not.toBeNull();
		expect(column.querySelector('[data-reject-share="42"]')).not.toBeNull();
	});

	it('no pinta nada cuando la invitación ya fue resuelta', () => {
		document.body.innerHTML = '<div id="dash-projects"></div>';
		(window as any).renderPendingProjectShares([{ ...incomingProjectInvite, status: 'accepted' }]);
		const column = document.getElementById('dash-projects') as HTMLElement;
		expect(column.querySelector('.pending-project-share')).toBeNull();
	});
});
