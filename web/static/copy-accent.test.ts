/**
 * Puerta permanente de la Regla 1 de docs/copy-guide.md (plan 23.1-07; gaps T6/T7).
 *
 * Convierte el escaneo sistematico de acentos en una asercion de `npm test`:
 * recorre las cadenas visibles de la UI (web/index.html, web/gate.html,
 * web/join.html y los modulos de web/static/) y falla si alguna reintroduce una
 * forma sin tilde. El mensaje de fallo lista cada hito con su forma correcta
 * para que la correccion sea inmediata.
 *
 * El escaneo (scripts/copy-accent-audit.mjs) es sistematico: no depende de la
 * lista de lineas de ningun audit puntual, sino del diccionario derivado de la
 * Regla 1.
 */

import { describe, it, expect } from 'vitest';
import {
	audit,
	formatHit,
	findHitsInText,
	ACCENT_PAIRS,
} from '../../scripts/copy-accent-audit.mjs';

describe('Regla 1 — acentos obligatorios en cadenas visibles (23.1-07)', () => {
	const { hits, filesScanned, stringsScanned } = audit();
	const detail = hits.map(formatHit).join('\n');

	it('no hay ninguna forma sin tilde en las cadenas visibles de la UI', () => {
		expect(
			hits,
			`Cadenas visibles sin la tilde de la Regla 1 (usa la forma correcta indicada):\n${detail}`,
		).toEqual([]);
	});

	it('el escaneo no puede pasar de forma vacua: cubre el alcance real', () => {
		expect(filesScanned.length).toBeGreaterThanOrEqual(4);
		expect(stringsScanned).toBeGreaterThanOrEqual(200);
	});

	it('incluye las paginas principales y el bundle de la UI', () => {
		expect(filesScanned).toContain('web/index.html');
		expect(filesScanned).toContain('web/gate.html');
		expect(filesScanned).toContain('web/join.html');
		expect(filesScanned).toContain('web/static/app.js');
	});

	it('detecta una forma sin tilde reintroducida (la puerta puede FALLAR)', () => {
		expect(ACCENT_PAIRS.length).toBeGreaterThan(0);
		const detected = findHitsInText('Administracion del sistema y la version', 1);
		const pairs = detected.map((h) => `${h.token} -> ${h.correct}`);
		expect(pairs).toContain('Administracion -> Administración');
		expect(pairs).toContain('version -> versión');
	});

	it('el diccionario no marca formas ya correctas (sin falsos positivos)', () => {
		expect(findHitsInText('Administración y versión listas', 1)).toEqual([]);
	});
});
