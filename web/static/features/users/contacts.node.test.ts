/**
 * Contacts module integration tests (Node.js native test runner)
 * Tests syncContacts, verifyContact, localStorage persistence
 */

import { describe, it, before, after, mock } from 'node:test';
import assert from 'node:assert/strict';

// Mock IndexedDB for Node environment
const mockIDB = {
	open: mock.fn(() => ({
		onupgradeneeded: null,
		onsuccess: null,
		onerror: null,
		result: {
			objectStoreNames: { contains: () => true },
			createObjectStore: () => ({}),
			transaction: () => ({
				objectStore: () => ({
					put: () => ({ oncomplete: null, onerror: null }),
					get: () => ({ onsuccess: null, onerror: null, result: null }),
				}),
				oncomplete: null,
				onerror: null,
			}),
		},
	})),
};

global.indexedDB = mockIDB as any;

// Mock crypto.subtle for Web Crypto operations
const mockCryptoKey = {
	algorithm: { name: 'Ed25519' },
	usages: ['sign', 'verify'],
	type: 'private',
	extractable: true,
};

// `global.crypto = {...}` lanza
//   TypeError: Cannot set property crypto of #<Object> which has only a getter
// en Node >= 18, donde `crypto` es un accessor de solo lectura en globalThis. Es el mismo motivo
// por el que L65 de este mismo fichero ya usa defineProperty para localStorage: el autor sabia el
// patron y se lo saltó en esta linea.
Object.defineProperty(globalThis, 'crypto', {
	configurable: true,
	writable: true,
	value: {
		subtle: {
			generateKey: mock.fn(async () => ({
				publicKey: mockCryptoKey,
				privateKey: mockCryptoKey,
			})),
			importKey: mock.fn(async () => mockCryptoKey),
			exportKey: mock.fn(async () => new ArrayBuffer(32)),
			sign: mock.fn(async () => new ArrayBuffer(64)),
			verify: mock.fn(async () => true),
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
global.fetch = mock.fn();

// Import the transpiled module (using file:// URL for absolute path resolution)
import { 
	initContacts, 
	syncContacts, 
	verifyContact, 
	getContacts, 
	getIsSyncing,
	addContact,
	upsertContact,
} from 'file:///H:/Proyectos%20Software/EspejoSync/web/static/dist/features/users/contacts.js';

describe('Contacts module integration tests', () => {
	before(() => {
		mockLocalStorage.clear();
		mock.reset();
	});

	after(() => {
		mockLocalStorage.clear();
		mock.reset();
	});

	describe('syncContacts()', () => {
		it('calls /api/users/sync?since=timestamp and merges response', async () => {
			const mockContacts = [
				{ id: 'did:ed25519:abc123', display_name: 'Test User', last_seen: Date.now(), projects_shared: [1], added_at: Date.now(), verified: true },
				{ id: 'did:ed25519:def456', display_name: 'Another User', last_seen: Date.now(), projects_shared: [2], added_at: Date.now(), verified: false },
			];
			
			global.fetch.mock.mockImplementationOnce(async () => ({
				ok: true,
				json: async () => ({ contacts: mockContacts, deleted: [] }),
			}));
			
			await syncContacts();
			
			assert.ok(global.fetch.mock.mock.calls.length > 0);
			const callUrl = global.fetch.mock.mock.calls[0].arguments[0];
			assert.ok(callUrl.includes('/api/users/sync?since=0'));
			
			const contacts = getContacts();
			assert.equal(contacts().length, 2);
			assert.equal(contacts()[0].id, 'did:ed25519:abc123');
			assert.equal(contacts()[1].id, 'did:ed25519:def456');
		});

		it('respects lastSyncTime for incremental sync', async () => {
			// First sync
			global.fetch.mock.mockImplementationOnce(async () => ({
				ok: true,
				json: async () => ({ contacts: [{ id: 'did:ed25519:first', display_name: 'First' }], deleted: [] }),
			}));
			await syncContacts();
			
			// Second sync - should use lastSyncTime
			global.fetch.mock.mockImplementationOnce(async () => ({
				ok: true,
				json: async () => ({ contacts: [{ id: 'did:ed25519:second', display_name: 'Second' }], deleted: [] }),
			}));
			await syncContacts();
			
			const calls = global.fetch.mock.mock.calls;
			assert.ok(calls[1].arguments[0].includes('since='));
			const sinceParam = calls[1].arguments[0].split('since=')[1];
			assert.ok(parseInt(sinceParam) > 0);
		});

		it('handles deleted contacts from server', async () => {
			// Add initial contact to localStorage
			mockLocalStorage.setItem('espejosync:contacts', JSON.stringify([
				{ id: 'did:ed25519:todelete', display_name: 'To Delete', last_seen: Date.now(), projects_shared: [], added_at: Date.now(), verified: true }
			]));
			
			// Re-initialize contacts to pick up localStorage
			await initContacts();
			
			global.fetch.mock.mockImplementationOnce(async () => ({
				ok: true,
				json: async () => ({ contacts: [], deleted: ['did:ed25519:todelete'] }),
			}));
			
			await syncContacts();
			
			const contacts = getContacts();
			assert.equal(contacts().length, 0);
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
			assert.equal(result.verified, false);
			assert.equal(result.error, 'No metadata signature found');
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
			assert.equal(result.verified, false);
			assert.ok(result.error!.includes('Invalid User ID'));
		});
	});

	describe('localStorage persistence', () => {
		it('persists contacts to localStorage', async () => {
			mockLocalStorage.clear();
			
			const contact = { 
				id: 'did:ed25519:persist1', 
				display_name: 'Persist Test', 
				last_seen: Date.now(), 
				projects_shared: [], 
				added_at: Date.now(), 
				verified: true 
			};
			
			await addContact(contact.id, contact.display_name);
			
			const stored = localStorage.getItem('espejosync:contacts');
			assert.ok(stored !== null);
			const parsed = JSON.parse(stored!);
			assert.ok(parsed.length > 0);
			assert.equal(parsed[0].id, 'did:ed25519:persist1');
		});

		it('merges server contacts with local changes', async () => {
			mockLocalStorage.clear();
			
			// Add local contact
			const localContact = { 
				id: 'did:ed25519:local', 
				display_name: 'Local User', 
				last_seen: Date.now(), 
				projects_shared: [1], 
				added_at: Date.now(), 
				verified: true 
			};
			await addContact(localContact.id, localContact.display_name);
			
			// Server returns additional contact
			global.fetch.mock.mockImplementationOnce(async () => ({
				ok: true,
				json: async () => ({ 
					contacts: [
						{ id: 'did:ed25519:server', display_name: 'Server User', last_seen: Date.now(), projects_shared: [2], added_at: Date.now(), verified: false }
					], 
					deleted: [] 
				}),
			}));
			
			await syncContacts();
			
			const contacts = getContacts();
			assert.equal(contacts().length, 2);
			const ids = contacts().map(c => c.id);
			assert.ok(ids.includes('did:ed25519:local'));
			assert.ok(ids.includes('did:ed25519:server'));
		});
	});

	describe('addContact()', () => {
		it('rejects invalid User ID', async () => {
			const result = await addContact('invalid-id', 'Test');
			assert.equal(result, false);
		});
	});
});