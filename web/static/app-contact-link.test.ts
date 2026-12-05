// @vitest-environment jsdom
/**
 * 23.10-02 T2: pruebas de unidad del enlace de contacto personal.
 *
 *   - TestParseContactLink: parsea espejosync://contacto/<base64url> y extrae
 *     did, name, server_url, tailcat_addr, tailcat_port.
 *   - TestParseContactLinkRejects: entradas invalidas devuelven null.
 *   - TestEncodeDecodeRoundTrip: encodeBase64Url / decodeBase64Url son simetricas.
 */

import { describe, it, expect } from 'vitest';
import {
	parseContactLink,
	encodeBase64Url,
	decodeBase64Url,
} from './dist/app.js';

const did = 'did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';
const payload = {
	v: 1,
	role: 'Contacto',
	did,
	name: 'Juan Perez',
	server_url: 'http://192.168.1.77:9595',
	tailcat_addr: 'tcpLINK123.ts.net',
	tailcat_port: 9596,
};
const link = 'espejosync://contacto/' + encodeBase64Url(JSON.stringify(payload));

describe('parseContactLink - enlace de contacto', () => {
	it('extrae did, nombre, server_url, tailcat_addr y tailcat_port', () => {
		const parsed = parseContactLink(link);
		expect(parsed).toEqual(expect.objectContaining({
			v: 1,
			role: 'Contacto',
			did,
			name: 'Juan Perez',
			server_url: 'http://192.168.1.77:9595',
			tailcat_addr: 'tcpLINK123.ts.net',
			tailcat_port: 9596,
		}));
	});

	it('devuelve null para un enlace de servidor (prefijo distinto)', () => {
		const serverLink = 'espejosync://server/' + encodeBase64Url(JSON.stringify({ v: 1, did }));
		expect(parseContactLink(serverLink)).toBeNull();
	});

	it('devuelve null para entrada vacia, URL http y texto aleatorio', () => {
		expect(parseContactLink('')).toBeNull();
		expect(parseContactLink('https://example.com')).toBeNull();
		expect(parseContactLink('did:ed25519:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA')).toBeNull();
		expect(parseContactLink('espejosync://contacto/not-base64-json!!!')).toBeNull();
	});

	it('no falla con payload sin todos los campos', () => {
		const partial = { v: 1, role: 'Contacto', did };
		const partialLink = 'espejosync://contacto/' + encodeBase64Url(JSON.stringify(partial));
		const parsed = parseContactLink(partialLink);
		expect(parsed?.did).toBe(did);
		expect(parsed?.server_url).toBeUndefined();
	});
});

describe('encodeBase64Url / decodeBase64Url round trip', () => {
	it('es simmetrico para texto arbitrario', () => {
		const text = JSON.stringify(payload);
		expect(decodeBase64Url(encodeBase64Url(text))).toBe(text);
	});

	it('usa alfabeto url-safe (sin + / =)', () => {
		const encoded = encodeBase64Url(JSON.stringify(payload));
		expect(/^[A-Za-z0-9_-]*$/.test(encoded)).toBe(true);
	});
});
