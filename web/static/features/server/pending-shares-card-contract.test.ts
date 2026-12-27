/**
 * Regresión 23.17 (modo servidor): la solicitud de adhesión de un propietario
 * debe renderizarse con la MISMA tarjeta que una invitación de proyecto.
 *
 * share-card.js ya tenía la rama para contact requests (D-23.5-09), pero
 * app.js construía un `member-row` inline en las tres ramas de servidor, por
 * lo que la solicitud salía como texto plano. Este test fija el contrato:
 * ninguna rama de servidor genera HTML inline y todas delegan en el componente.
 */

import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import { pendingShareCardHtml } from '../network/share-card.js';

const here = path.dirname(fileURLToPath(import.meta.url));
const appSource = readFileSync(path.resolve(here, '../../app.js'), 'utf8');
// D-24.9-01: las cuatro ramas de render migraron a inbox-parking.js.
const moduleSource = readFileSync(path.resolve(here, '../sync/inbox-parking.js'), 'utf8');

const contactRequest = {
	id: 7,
	project_id: 0,
	project_name: 'Contacto',
	from_name: 'Propietario',
	folder_path: '/',
	status: 'pending',
};

describe('contact request comparte el contrato de tarjeta (23.17)', () => {
	it('el componente emite una tarjeta de solicitud sin línea de carpeta', () => {
		const html = pendingShareCardHtml(contactRequest, false);
		expect(html).toContain('dash-card-head');
		expect(html).toContain('Solicitud de contacto');
		expect(html).toContain('data-accept-share="7"');
		expect(html).toContain('data-reject-share="7"');
		expect(html).not.toContain('Carpeta remota');
	});

	it('ninguna rama de servidor construye un member-row inline', () => {
		expect(appSource).not.toContain("row.className = 'member-row contact-pending-share'");
		expect(moduleSource).not.toContain("row.className = 'member-row contact-pending-share'");
	});

	it('las cuatro superficies delegan en pendingShareCardHtml', () => {
		const calls = moduleSource.match(/pendingShareCardHtml\(s, !c\)/g) || [];
		// Tres ramas de servidor (servidor-contacts x2 + fallback) y el dashboard normal,
		// ahora todas en el único renderizador extraído.
		expect(calls.length).toBe(4);
	});
});
