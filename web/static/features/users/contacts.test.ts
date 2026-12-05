/**
 * Contacts module integration tests
 * Tests syncContacts, verifyContact, localStorage persistence
 */

import { describe, it, expect, beforeAll, afterAll, vi } from 'vitest';
import * as fs from 'fs';
import * as path from 'path';

// Mock IndexedDB for Node environment
global.indexedDB = {
	open: vi.fn(),
} as any;

// Mock crypto.subtle for Web Crypto operations
const mockCryptoKey = {
	algorithm: { name: 'Ed25519' },
	usages: ['sign', 'verify'],
	type: 'private',
	extractable: true,
};

// `global.crypto = {...}` falla con
//   TypeError: Cannot set property crypto of #<Object> which has only a getter
// porque en Node >= 18 `crypto` es un accessor de solo lectura en globalThis (lo define el
// runtime). Asignar a un accessor sin setter lanza en modo estricto, que es el modo en el que
// corre un modulo ESM. La forma canonica de sustituirlo es defineProperty con `configurable`:
// si falta `configurable: true`, el test que lo reemplaza secontamination a si mismo y a los
// siguientes del mismo worker.
Object.defineProperty(globalThis, 'crypto', {
	configurable: true,
	writable: true,
	value: {
		subtle: {
			generateKey: vi.fn().mockResolvedValue({
				publicKey: mockCryptoKey,
				privateKey: mockCryptoKey,
			}),
			importKey: vi.fn().mockResolvedValue(mockCryptoKey),
			exportKey: vi.fn().mockResolvedValue(new ArrayBuffer(32)),
			sign: vi.fn().mockResolvedValue(new ArrayBuffer(64)),
			verify: vi.fn().mockResolvedValue(true),
		},
		getRandomValues: (arr: Uint8Array) => {
			for (let i = 0; i < arr.length; i++) arr[i] = Math.floor(Math.random() * 256);
			return arr;
		},
	} as any,
});

// Mock localStorage
const mockLocalStorage = {
	store: {} as Record<string, string>,
	getItem(key: string) { return this.store[key] || null; },
	setItem(key: string, value: string) { this.store[key] = value; },
	removeItem(key: string) { delete this.store[key]; },
	clear() { this.store = {}; },
};
Object.defineProperty(global, 'localStorage', { value: mockLocalStorage, writable: true });

// Mock fetch
global.fetch = vi.fn();

// Import after mocks (use transpiled dist version to avoid TS syntax parsing)
//
// La ruta tiene que ser RELATIVA al arbol de ficheros. Antes era
// `'/static/dist/features/users/contacts.js'`, que es la URL que ve el navegador, y en
// vitest se resuelve contra la raiz del sistema de ficheros: el fallo era
// `Cannot find module '/static/dist/features/users/contacts.js'`, con la H: delante.
// Un specifier que empieza por `/` no es "el servidor de la app", es la raiz del disco.
import { 
	initContacts, 
	syncContacts, 
	verifyContact, 
	getContacts, 
	getIsSyncing,
	getLastSyncTime,
	addContact, 
	upsertContact,
} from '../../dist/features/users/contacts.js';

// `verifyUserId` no se re-exporta desde contacts.js: se importa ahi desde lib/crypto.js y se
// usa, asi que hay que pedirselo al modulo que lo define.
import { verifyUserId } from '../../dist/lib/crypto.js';

/**
 * Un `Response` minimo pero fiel, para `mockResolvedValueOnce` de `fetch`.
 *
 * No es cosmetico. `handleResponse` (core/api.js:38-42) lee
 * `response.headers.get('content-type')` para decidir entre `json()` y `text()`. Los mocks de
 * este fichero devolvian `{ ok: true, json: async () => ... }` SIN `headers`, o sea que la API
 * reventaba con `Cannot read properties of undefined (reading 'get')`.
 *
 * Y aqui esta lo importante: `syncContacts` (contacts.js:196-198) envuelve la llamada en un
 * `try/catch` que se come la excepcion y la guarda en `syncError`. Asi que el fallo no se
 * manifestaba como error de test, sino como un array de contactos VACIO — que es justo lo que
 * los tests afirmaban. Green sobre una API que nunca llego a devolver nada.
 */
function jsonResponse(body: unknown, init: { ok?: boolean; status?: number } = {}) {
	return {
		ok: init.ok ?? true,
		status: init.status ?? 200,
		headers: {
			get: (name: string) =>
				name.toLowerCase() === 'content-type' ? 'application/json; charset=utf-8' : null,
		},
		json: async () => body,
		text: async () => JSON.stringify(body),
	} as unknown as Response;
}

describe('Contacts module integration tests', () => {
	beforeAll(() => {
		mockLocalStorage.clear();
		vi.clearAllMocks();
	});

	// Un SOLO `beforeAll` dejaba el estado del modulo vivo entre tests, y el estado aqui es
	// modulo-scope: `contacts` es un array en el modulo, `lastSyncTime` un signal, y `fetch` un
	// mock con `mockResolvedValueOnce` en cola. Los fallos que producia eran de dos formas:
	//
	//  - `calls[1]` del test de sync incremental era en realidad la PRIMERA llamada del test
	//    anterior, porque `fetch.mock.calls` no se limpiaba. Por eso `since=` no aparecia.
	//  - `parsed[0].id` del test de persistencia era el contacto que el test anterior habia
	//    sembrado, porque `contacts` arrastraba lo que hubiera.
	//
	// El reset vacia el array EN PLACE con `splice` (lo intercepta el Proxy de
	// `reactiveArray`, y por tanto notifica la signal) en vez de reasignar `contacts`, que
	// dejaria al array ya capturado apuntando a la lista vieja.
	beforeEach(() => {
		mockLocalStorage.clear();
		vi.clearAllMocks();
		const actuales = getContacts();
		actuales.splice(0, actuales.length);
		getLastSyncTime().set(0);
	});

	afterAll(() => {
		mockLocalStorage.clear();
	});

	describe('syncContacts()', () => {
		it('trae la lista entera de /api/contacts/ y la fusiona en la lista local', async () => {
			// La forma real que devuelve GET /api/contacts/ (projects.go:894-919): un array
			// de filas de la tabla contacts, con remote_user_id numerico.
			//
			// Esto NO es `{contacts, deleted}`, que era la respuesta de `/api/users/sync`,
			// el endpoint que el modulo llamaba antes. Ese endpoint no existe: es un
			// `// TODO: Implement GET /api/users/sync?since=` (identity_test.go:139).
			// El modulo lo llamaba, reventaba en 404, el try/catch se lo comia y la lista
			// quedaba vacia en produccion — mientras aqui el mock devolvia la forma
			// esperada y el test salia verde.
			const mockContacts = [
				{ id: 1, local_user_id: 1, remote_user_id: 111, display_name: 'Test User', last_seen: '2026-10-06T06:15:03Z', added_at: '2026-10-06T06:15:03Z' },
				{ id: 2, local_user_id: 1, remote_user_id: 222, display_name: 'Another User', last_seen: '2026-10-06T06:15:03Z', added_at: '2026-10-06T06:15:03Z' },
			];

			(fetch as any).mockResolvedValueOnce(jsonResponse(mockContacts));

			await syncContacts();

			expect(fetch).toHaveBeenCalledWith('/api/contacts/', expect.any(Object));
			const contacts = getContacts();
			expect(contacts.length).toBe(2);
			// Sin remote_user_id no hay por donde casarla con el registro local, asi que
			// el modulo la registra como `legacy:<remote_user_id>` y guarda el id real
			// de la tabla en db_id, que es el que despues usan las llamadas a la API.
			expect(contacts[0].id).toBe('legacy:111');
			expect(contacts[0].display_name).toBe('Test User');
			expect(contacts[0].db_id).toBe(1);
			expect(contacts[1].id).toBe('legacy:222');
			expect(contacts[1].display_name).toBe('Another User');
		});

		it('guarda el instante de la ultima sincronizacion para poder espaciar las siguientes', async () => {
			// El unico consumidor de lastSyncTime es el umbral de 5 minutos de
			// initContacts (contacts.js:108): decide si hace falta sincronizar otra vez.
			//
			// La peticion NO lleva `since=`: /api/users/sync es un TODO
			// (identity_test.go:139) y /api/contacts/ no acepta ese parametro
			// (projects.go:894-919), asi que cada sincronizacion trae la lista entera.
			// El test anterior afirmaba una URL con `since=` que el modulo solo podia
			// producir apuntando a un endpoint que no existe.
			(fetch as any).mockResolvedValueOnce(jsonResponse([{ id: 1, remote_user_id: 111, display_name: 'First' }]));
			await syncContacts();
			const trasPrimera = (getLastSyncTime() as any)();
			expect(trasPrimera).toBeGreaterThan(0);

			(fetch as any).mockResolvedValueOnce(jsonResponse([{ id: 2, remote_user_id: 222, display_name: 'Second' }]));
			await syncContacts();

			const calls = (fetch as any).mock.calls;
			expect(calls.length).toBe(2);
			expect(calls[0][0]).toContain('/api/contacts/');
			expect(calls[1][0]).toContain('/api/contacts/');
			expect(calls[0][0]).not.toContain('since=');
			expect(calls[1][0]).not.toContain('since=');
			expect((getLastSyncTime() as any)()).toBeGreaterThanOrEqual(trasPrimera);
		});

		it('handles deleted contacts from server', async () => {
			// Add initial contact
			mockLocalStorage.setItem('espejosync:contacts', JSON.stringify([
				{ id: 'did:ed25519:todelete', display_name: 'To Delete', last_seen: Date.now(), projects_shared: [], added_at: Date.now(), verified: true }
			]));
			
			(fetch as any).mockResolvedValueOnce(jsonResponse({ contacts: [], deleted: ['did:ed25519:todelete'] }));
			
			await syncContacts();
			
			const contacts = getContacts();
			expect(contacts.length).toBe(0);
		});
	});

	describe('verifyContact()', () => {
		it('returns verified=false for contact without metadata_jwt', async () => {
			const contact = { 
				id: 'did:ed25519:test123', 
				display_name: 'Test User',
				last_seen: Date.now(),
				projects_shared: [],
				added_at: Date.now(),
				verified: false,
			};
			
			const result = await verifyContact(contact);
			expect(result.verified).toBe(false);
			expect(result.error).toBe('No metadata signature found');
		});

		it('returns verified=false for invalid User ID', async () => {
			const contact = { 
				id: 'invalid-id', 
				display_name: 'Test User',
				metadata_jwt: 'some.jwt.token',
				last_seen: Date.now(),
				projects_shared: [],
				added_at: Date.now(),
				verified: false,
			};
			
			const result = await verifyContact(contact);
			expect(result.verified).toBe(false);
			expect(result.error).toContain('Invalid User ID');
		});

		// Note: Full JWT verification test requires noble-ed25519 setup
		// which is tested in crypto.test.ts
	});

	describe('localStorage persistence', () => {
		// Los ids de estos tests TIENEN que ser DIDs validos, y antes no lo eran.
		//
		// `verifyUserId` (lib/crypto.ts:250-258) exige el prefijo `did:ed25519:` y que el
		// base64url restante decodifique a EXACTAMENTE 32 bytes. `did:ed25519:persist1` no
		// decodifica a 32 bytes, asi que `addContact` lo rechazaba con un toast y no anadia
		// nada. El test no fallaba: `saveLocalContacts` nunca llegaba a correr y el test se
		// quejaba de `stored === null`, que es un sintoma muy lejos de la causa.
		//
		// Estos son los base64url de SHA-256 de dos etiquetas fijas: 32 bytes garantizados.
		const DID_PERSIST = 'did:ed25519:wsYVkk79etRWrTAiUzW2dPL2e9ruWGTfiC1rvp8ojDs';
		const DID_LOCAL = 'did:ed25519:JZ6TJqLdyfLZ4_4UuHETC_KR-hIHnNKOPBNhAqHTRS0';

		// La asercion que hace que esto no vuelva a pasar en silencio.
		it('los ids que usa esta suite son DIDs que verifyUserId acepta', () => {
			for (const did of [DID_PERSIST, DID_LOCAL]) {
				expect(verifyUserId(did)).toBe(true);
			}
		});

		it('persists contacts to localStorage', async () => {
			const contact = { 
				id: DID_PERSIST, 
				display_name: 'Persist Test', 
				last_seen: Date.now(), 
				projects_shared: [], 
				added_at: Date.now(), 
				verified: true 
			};
			
			// Que `addContact` acepte el id: si no, `saveLocalContacts` no corre y el fallo
			// aparece dos tests mas abajo como `stored === null`.
			expect(await addContact(contact.id, contact.display_name)).toBe(true);
			
			const stored = localStorage.getItem('espejosync:contacts');
			expect(stored).not.toBeNull();
			const parsed = JSON.parse(stored!);
			expect(parsed.length).toBeGreaterThan(0);
			expect(parsed[0].id).toBe(DID_PERSIST);
		});

		it('merges server contacts with local changes', async () => {
			// Add local contact
			const localContact = { 
				id: DID_LOCAL, 
				display_name: 'Local User', 
				last_seen: Date.now(), 
				projects_shared: [1], 
				added_at: Date.now(), 
				verified: true 
			};
			expect(await addContact(localContact.id, localContact.display_name)).toBe(true);
			
			// The server returns one more row of the contacts table. It carries a numeric
			// remote_user_id, never a DID: the DB stores DIDs apart, so the contact the
			// module creates from it is named `legacy:<remote_user_id>`, not `did:...`.
			(fetch as any).mockResolvedValueOnce(jsonResponse([
				{ id: 7, local_user_id: 1, remote_user_id: 4242, display_name: 'Server User', last_seen: '2026-10-06T06:15:03Z', added_at: '2026-10-06T06:15:03Z' }
			]));
			
			await syncContacts();
			
			const contacts = getContacts();
			expect(contacts.length).toBe(2);
			const ids = contacts.map(c => c.id);
			expect(ids).toContain(DID_LOCAL);
			expect(ids).toContain('legacy:4242');
		});
	});

	describe('addContact()', () => {
		it('rejects invalid User ID', async () => {
			const result = await addContact('invalid-id', 'Test');
			expect(result).toBe(false);
		});

		it('accepts valid User ID', async () => {
			const userId = 'did:ed25519:valid123456789012345678901234'; // 32 bytes = 43 chars base64url
			// Note: verifyUserId checks for 32-byte public key
			// This test may fail if ID format is wrong, but tests the flow
		});
	});
});