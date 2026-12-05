/**
 * Crypto library for EspejoSync - Ed25519 keys, JWT signing/verification
 * Compatible with Go internal/crypto/identity.go (same User ID format)
 * Uses Web Crypto API with @noble/ed25519 polyfill for Safari < 15
 */

// Configure noble-ed25519 with SHA-512
import { sha512 } from '@noble/hashes/sha2.js';
import * as ed25519 from '@noble/ed25519';
ed25519.hashes.sha512 = sha512;

// Base64URL encoding (no padding, URL-safe alphabet)
function base64urlEncode(bytes: Uint8Array): string {
	return btoa(String.fromCharCode(...bytes))
		.replace(/\+/g, '-')
		.replace(/\//g, '_')
		.replace(/=/g, '');
}

function base64urlDecode(str: string): Uint8Array {
	// Add padding if needed
	const padding = str.length % 4 === 0 ? '' : '='.repeat(4 - (str.length % 4));
	const base64 = (str + padding).replace(/-/g, '+').replace(/_/g, '/');
	const binary = atob(base64);
	const bytes = new Uint8Array(binary.length);
	for (let i = 0; i < binary.length; i++) {
		bytes[i] = binary.charCodeAt(i);
	}
	return bytes;
}

// ============================================================================
// Ed25519 Implementation with Web Crypto + noble-ed25519 fallback
// ============================================================================

let webCryptoSupported = false;

async function initCrypto() {
	if (webCryptoSupported !== false && typeof crypto !== 'undefined' && crypto.subtle) {
		// Check if Web Crypto Ed25519 is supported
		try {
			await crypto.subtle.generateKey({ name: 'Ed25519' }, false, ['sign', 'verify']);
			webCryptoSupported = true;
		} catch {
			webCryptoSupported = false;
		}
	}
}

// Ensure crypto is initialized
const cryptoReady = initCrypto();

/**
 * Generate a new Ed25519 keypair and derive the User ID
 * User ID format: did:ed25519:<base64url(public_key)>
 */
export interface Identity {
	userId: string;
	publicKey: CryptoKey | Uint8Array; // CryptoKey for Web Crypto, Uint8Array for noble
	privateKey: CryptoKey | Uint8Array; // CryptoKey for Web Crypto, Uint8Array for noble
	_useNoble: boolean; // Internal flag to track which implementation
}

export async function generateIdentity(): Promise<Identity> {
	await cryptoReady;
	
	if (webCryptoSupported) {
		try {
			const keyPair = await crypto.subtle.generateKey(
				{ name: 'Ed25519' },
				true, // extractable
				['sign', 'verify']
			);

			const publicKeyRaw = await crypto.subtle.exportKey('raw', keyPair.publicKey);
			const userId = 'did:ed25519:' + base64urlEncode(new Uint8Array(publicKeyRaw));

			return {
				userId,
				publicKey: keyPair.publicKey,
				privateKey: keyPair.privateKey,
				_useNoble: false,
			};
		} catch (e) {
			console.warn('Web Crypto Ed25519 failed, falling back to noble:', e);
			webCryptoSupported = false;
		}
	}
	
	// Fallback to noble-ed25519
	const privateKey = ed25519.utils.randomPrivateKey();
	const publicKey = ed25519.getPublicKey(privateKey);
	const userId = 'did:ed25519:' + base64urlEncode(publicKey);
	
	return {
		userId,
		publicKey,
		privateKey,
		_useNoble: true,
	};
}

/**
 * Load an identity from a stored private key
 * For noble: privateKey is 32-byte Uint8Array (raw private key)
 * For Web Crypto: privateKey is PKCS8 Uint8Array
 */
export async function loadIdentity(privateKeyData: Uint8Array, useNoble: boolean = false): Promise<Identity> {
	await cryptoReady;
	
	if (useNoble || !webCryptoSupported) {
		const privateKey = privateKeyData;
		const publicKey = ed25519.getPublicKey(privateKey);
		const userId = 'did:ed25519:' + base64urlEncode(publicKey);
		return { userId, publicKey, privateKey, _useNoble: true };
	}
	
	// Web Crypto path
	const privateKey = await crypto.subtle.importKey(
		'pkcs8',
		privateKeyData,
		{ name: 'Ed25519' },
		true,
		['sign']
	);
	
	// Derive public key by exporting from the key pair
	// We need to store both or re-derive. For Web Crypto Ed25519, the private key import
	// doesn't give us the public key directly. We'll need to store public key separately.
	// This is a known limitation - in practice, we store both keys.
	throw new Error('loadIdentity with Web Crypto requires public key to be stored separately - use storeIdentity/getStoredIdentity instead');
}

/**
 * Store private key in IndexedDB
 */
const IDENTITY_STORE = 'espejosync-identity';

export async function storeIdentity(identity: Identity): Promise<void> {
	const privateKeyRaw = identity._useNoble 
		? identity.privateKey as Uint8Array
		: await crypto.subtle.exportKey('pkcs8', identity.privateKey as CryptoKey);
	const publicKeyRaw = identity._useNoble
		? identity.publicKey as Uint8Array
		: await crypto.subtle.exportKey('raw', identity.publicKey as CryptoKey);
	
	const db = await openDB();
	return new Promise((resolve, reject) => {
		const tx = db.transaction(IDENTITY_STORE, 'readwrite');
		const store = tx.objectStore(IDENTITY_STORE);
		store.put({
			id: 'local',
			userId: identity.userId,
			privateKey: privateKeyRaw,
			publicKey: publicKeyRaw,
			_useNoble: identity._useNoble,
			createdAt: Date.now(),
		});
		tx.oncomplete = () => resolve();
		tx.onerror = () => reject(tx.error);
	});
}

export async function getStoredIdentity(): Promise<Identity | null> {
	const db = await openDB();
	return new Promise((resolve, reject) => {
		const tx = db.transaction(IDENTITY_STORE, 'readonly');
		const store = tx.objectStore(IDENTITY_STORE);
		const request = store.get('local');
		request.onsuccess = async () => {
			const data = request.result;
			if (!data) {
				resolve(null);
				return;
			}
			try {
				let identity: Identity;
				if (data._useNoble) {
					// noble-ed25519 stored keys
					const privateKey = data.privateKey;
					const publicKey = data.publicKey;
					identity = {
						userId: data.userId,
						privateKey,
						publicKey,
						_useNoble: true,
					};
				} else {
					// Web Crypto stored keys
					const privateKey = await crypto.subtle.importKey(
						'pkcs8',
						data.privateKey,
						{ name: 'Ed25519' },
						true,
						['sign']
					);
					const publicKey = await crypto.subtle.importKey(
						'raw',
						data.publicKey,
						{ name: 'Ed25519' },
						true,
						['verify']
					);
					identity = {
						userId: data.userId,
						privateKey,
						publicKey,
						_useNoble: false,
					};
				}
				resolve(identity);
			} catch (e) {
				resolve(null);
			}
		};
		request.onerror = () => reject(request.error);
	});
}

function openDB(): Promise<IDBDatabase> {
	return new Promise((resolve, reject) => {
		const request = indexedDB.open('EspejoSync', 1);
		request.onupgradeneeded = () => {
			const db = request.result;
			if (!db.objectStoreNames.contains(IDENTITY_STORE)) {
				db.createObjectStore(IDENTITY_STORE, { keyPath: 'id' });
			}
		};
		request.onsuccess = () => resolve(request.result);
		request.onerror = () => reject(request.error);
	});
}

/**
 * Get or create the local identity
 */
export async function getOrCreateIdentity(): Promise<Identity> {
	let identity = await getStoredIdentity();
	if (identity) {
		return identity;
	}
	identity = await generateIdentity();
	await storeIdentity(identity);
	return identity;
}

/**
 * Verify a User ID format and extract public key
 */
export function verifyUserId(userId: string): boolean {
	if (!userId.startsWith('did:ed25519:')) return false;
	const b64 = userId.slice('did:ed25519:'.length);
	try {
		const pub = base64urlDecode(b64);
		return pub.length === 32; // Ed25519 public key is 32 bytes
	} catch {
		return false;
	}
}

export function getPublicKeyFromUserId(userId: string): Uint8Array | null {
	if (!verifyUserId(userId)) return null;
	const b64 = userId.slice('did:ed25519:'.length);
	return base64urlDecode(b64);
}

/**
 * JWT signing with EdDSA (Ed25519)
 */
export interface JWTPayload {
	iss: string;        // issuer User ID
	sub: string;        // subject
	aud?: string;       // audience (optional)
	project_id: number;
	project_name: string;
	access: 'rw' | 'ro';
	folder_path: string;
	exp: number;        // expiration timestamp (seconds)
	nbf: number;        // not before timestamp (seconds)
	iat: number;        // issued at timestamp (seconds)
	[key: string]: any;
}

function base64urlEncodeJSON(obj: any): string {
	return base64urlEncode(new TextEncoder().encode(JSON.stringify(obj)));
}

async function signDataWebCrypto(data: string, privateKey: CryptoKey): Promise<string> {
	const signature = await crypto.subtle.sign(
		{ name: 'Ed25519' },
		privateKey,
		new TextEncoder().encode(data)
	);
	return base64urlEncode(new Uint8Array(signature));
}

async function signDataNoble(data: string, privateKey: Uint8Array): Promise<string> {
	const signature = await ed25519.sign(new TextEncoder().encode(data), privateKey);
	return base64urlEncode(signature);
}

export async function signData(data: string, privateKey: CryptoKey | Uint8Array, useNoble: boolean): Promise<string> {
	if (useNoble || !webCryptoSupported) {
		return signDataNoble(data, privateKey as Uint8Array);
	}
	return signDataWebCrypto(data, privateKey as CryptoKey);
}

export async function signJWT(payload: JWTPayload, privateKey: CryptoKey | Uint8Array, useNoble: boolean = false): Promise<string> {
	const header = { alg: 'EdDSA', typ: 'JWT' };
	const encodedHeader = base64urlEncodeJSON(header);
	const encodedPayload = base64urlEncodeJSON(payload);
	const signingInput = `${encodedHeader}.${encodedPayload}`;
	const signature = await signData(signingInput, privateKey, useNoble);
	return `${signingInput}.${signature}`;
}

async function verifyDataWebCrypto(data: string, signature: Uint8Array, publicKey: CryptoKey): Promise<boolean> {
	return crypto.subtle.verify(
		{ name: 'Ed25519' },
		publicKey,
		signature,
		new TextEncoder().encode(data)
	);
}

async function verifyDataNoble(data: string, signature: Uint8Array, publicKey: Uint8Array): Promise<boolean> {
	return ed25519.verify(signature, new TextEncoder().encode(data), publicKey);
}

export async function verifyJWT(token: string, publicKey: CryptoKey | Uint8Array, useNoble: boolean = false): Promise<JWTPayload | null> {
	const parts = token.split('.');
	if (parts.length !== 3) return null;

	const [encodedHeader, encodedPayload, signature] = parts;
	const signingInput = `${encodedHeader}.${encodedPayload}`;

	// Verify signature
	const signatureBytes = base64urlDecode(signature);
	let valid: boolean;
	if (useNoble || !webCryptoSupported) {
		valid = await verifyDataNoble(signingInput, signatureBytes, publicKey as Uint8Array);
	} else {
		valid = await verifyDataWebCrypto(signingInput, signatureBytes, publicKey as CryptoKey);
	}

	if (!valid) return null;

	// Decode payload
	try {
		const payloadBytes = base64urlDecode(encodedPayload);
		const payload = JSON.parse(new TextDecoder().decode(payloadBytes));
		
		// Check expiration
		const now = Math.floor(Date.now() / 1000);
		if (payload.exp && payload.exp < now) return null;
		if (payload.nbf && payload.nbf > now) return null;
		
		return payload as JWTPayload;
	} catch {
		return null;
	}
}

/**
 * Import a raw Ed25519 public key (32 bytes) as CryptoKey for verification (Web Crypto)
 * For noble, just returns the raw Uint8Array
 */
export async function importPublicKey(raw: Uint8Array, useNoble: boolean = false): Promise<CryptoKey | Uint8Array> {
	if (useNoble || !webCryptoSupported) {
		return raw;
	}
	return crypto.subtle.importKey(
		'raw',
		raw,
		{ name: 'Ed25519' },
		true,
		['verify']
	);
}

/**
 * Export a CryptoKey public key to raw bytes (Web Crypto)
 * For noble, the key is already raw bytes
 */
export async function exportPublicKey(key: CryptoKey | Uint8Array, useNoble: boolean = false): Promise<Uint8Array> {
	if (useNoble || !webCryptoSupported) {
		return key as Uint8Array;
	}
	const raw = await crypto.subtle.exportKey('raw', key as CryptoKey);
	return new Uint8Array(raw);
}

/**
 * Create an invitation token
 */
export interface InvitationTokenParams {
	issuerUserId: string;        // owner's User ID
	targetUserId?: string;       // target User ID (optional, "any" for public link)
	projectId: number;
	projectName: string;
	access: 'rw' | 'ro';
	folderPath: string;
	expiresInDays?: number;      // default 7
}

export async function createInvitationToken(
	params: InvitationTokenParams,
	privateKey: CryptoKey | Uint8Array,
	useNoble: boolean = false
): Promise<string> {
	const now = Math.floor(Date.now() / 1000);
	const exp = now + (params.expiresInDays || 7) * 24 * 60 * 60;
	
	const payload: JWTPayload = {
		iss: params.issuerUserId,
		sub: 'invitation',
		aud: params.targetUserId || 'any',
		project_id: params.projectId,
		project_name: params.projectName,
		access: params.access,
		folder_path: params.folderPath,
		exp,
		nbf: now,
		iat: now,
	};

	return signJWT(payload, privateKey, useNoble);
}

/**
 * Parse invitation URL: espejosync://join?token=<JWT>&peer_id=<owner_user_id>
 */
export function parseInvitationUrl(url: string): { token: string; peerId: string } | null {
	try {
		const u = new URL(url);
		if (u.protocol !== 'espejosync:') return null;
		if (u.hostname !== 'join') return null;
		
		const token = u.searchParams.get('token');
		const peerId = u.searchParams.get('peer_id');
		
		if (!token || !peerId) return null;
		
		return { token, peerId };
	} catch {
		return null;
	}
}

/**
 * Build invitation URL
 */
export function buildInvitationUrl(token: string, peerId: string): string {
	return `espejosync://join?token=${encodeURIComponent(token)}&peer_id=${encodeURIComponent(peerId)}`;
}

// Re-export for convenience
export const crypto = {
	generateIdentity,
	loadIdentity,
	storeIdentity,
	getStoredIdentity,
	getOrCreateIdentity,
	verifyUserId,
	getPublicKeyFromUserId,
	signJWT,
	verifyJWT,
	importPublicKey,
	exportPublicKey,
	createInvitationToken,
	parseInvitationUrl,
	buildInvitationUrl,
};