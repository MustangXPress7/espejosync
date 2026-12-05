/**
 * Cross-language crypto test vectors
 * Verifies JS crypto implementation against Go-generated golden test vectors
 */

import { describe, it, expect, beforeAll } from 'vitest';
import * as fs from 'fs';
import * as path from 'path';

// Import the crypto module (will be transpiled to dist)
import { 
	generateIdentity, 
	loadIdentity, 
	signJWT, 
	verifyJWT, 
	importPublicKey,
	exportPublicKey,
	getPublicKeyFromUserId,
	verifyUserId 
} from '../lib/crypto.js';

// Load Go-generated test vectors
const fixturePath = path.resolve(__dirname, '../../../internal/crypto/test_vectors.json');
let testVectors: any;

describe('Cross-language crypto compatibility', () => {
	beforeAll(() => {
		if (!fs.existsSync(fixturePath)) {
			throw new Error(`Test vectors not found at ${fixturePath}. Run Go tests first: go test ./internal/crypto/... -run TestCrossLanguageVectors`);
		}
		const content = fs.readFileSync(fixturePath, 'utf-8');
		testVectors = JSON.parse(content);
	});

	describe('Test Vector 1: Fixed seed -> deterministic keypair', () => {
		it('should produce same User ID from fixed seed', async () => {
			// Load identity from the fixed seed (32 bytes)
			const seedHex = testVectors.seed;
			const seedBytes = new Uint8Array(seedHex.match(/.{1,2}/g)!.map(byte => parseInt(byte, 16)));
			
			const identity = await loadIdentity(seedBytes, true); // useNoble=true for Node.js
			
			expect(identity.userId).toBe(testVectors.user_id);
			expect(Buffer.from(identity.publicKey as Uint8Array).toString('hex')).toBe(testVectors.public_key);
			expect(Buffer.from(identity.privateKey as Uint8Array).toString('hex')).toBe(testVectors.private_key_seed);
		});

		it('should verify User ID format', () => {
			expect(verifyUserId(testVectors.user_id)).toBe(true);
			expect(verifyUserId('invalid')).toBe(false);
			expect(verifyUserId('did:ed25519:')).toBe(false);
		});

		it('should extract public key from User ID', () => {
			const pubKey = getPublicKeyFromUserId(testVectors.user_id);
			expect(pubKey).not.toBeNull();
			expect(Buffer.from(pubKey!).toString('hex')).toBe(testVectors.public_key);
		});
	});

	describe('Test Vector 2: Go sign JWT -> JS verifyJWT', () => {
		it('should verify Go-signed JWT with JS', async () => {
			const goSignedJWT = testVectors.go_signed_jwt;
			const publicKeyHex = testVectors.public_key;
			
			// Import public key for verification
			const pubKeyBytes = new Uint8Array(publicKeyHex.match(/.{1,2}/g)!.map(byte => parseInt(byte, 16)));
			const publicKey = await importPublicKey(pubKeyBytes, true);
			
			// Verify with JS implementation
			const result = await verifyJWT(goSignedJWT, publicKey, true);
			
			expect(result).not.toBeNull();
			expect(result!.project_id).toBe(testVectors.claims.project_id);
			expect(result!.project_name).toBe(testVectors.claims.project_name);
			expect(result!.access).toBe(testVectors.claims.access);
			expect(result!.folder_path).toBe(testVectors.claims.folder_path);
			expect(result!.iss).toBe(testVectors.claims.iss);
		});
	});

	describe('Test Vector 3: JS sign JWT -> Go verify (simulated)', () => {
		it('should produce JWT verifiable by Go (same claims structure)', async () => {
			// Load identity from fixed seed
			const seedHex = testVectors.seed;
			const seedBytes = new Uint8Array(seedHex.match(/.{1,2}/g)!.map(byte => parseInt(byte, 16)));
			const identity = await loadIdentity(seedBytes, true);
			
			// Create JWT with same claims as test vectors
			const now = Math.floor(Date.now() / 1000);
			const exp = now + 24 * 60 * 60;
			
			const payload = {
				iss: testVectors.claims.iss,
				sub: 'invitation',
				aud: testVectors.claims.aud,
				project_id: testVectors.claims.project_id,
				project_name: testVectors.claims.project_name,
				access: testVectors.claims.access,
				folder_path: testVectors.claims.folder_path,
				exp,
				nbf: now,
				iat: now,
			};
			
			// Sign with JS
			const jsSignedJWT = await signJWT(payload, identity.privateKey as Uint8Array, true);
			
			// Verify with JS (should work)
			const publicKey = await importPublicKey(identity.publicKey as Uint8Array, true);
			const result = await verifyJWT(jsSignedJWT, publicKey, true);
			
			expect(result).not.toBeNull();
			expect(result!.project_id).toBe(testVectors.claims.project_id);
			
			// Verify structure matches Go JWT (3 parts)
			const parts = jsSignedJWT.split('.');
			expect(parts).toHaveLength(3);
		});
	});

	describe('Test Vector 5: Invalid signature rejected', () => {
		it('should reject JWT with modified signature', async () => {
			const goSignedJWT = testVectors.go_signed_jwt;
			const publicKeyHex = testVectors.public_key;
			
			const pubKeyBytes = new Uint8Array(publicKeyHex.match(/.{1,2}/g)!.map(byte => parseInt(byte, 16)));
			const publicKey = await importPublicKey(pubKeyBytes, true);
			
			// Modify the signature BY FLIPPING A BIT IN THE BYTES, not by replacing its last
			// character.
			//
			// MEDIDO: el metodo anterior (`goSignedJWT.slice(0, -1) + 'X'`) fallaba en el 17.5% de
			// las firmas reales medidas (7 de 40, sobre firmas regeneradas por el test de Go). Es el
			// mismo defecto que estaba en `internal/crypto/identity_test.go`, replicado aqui: la
			// firma Ed25519 son 64 bytes, y el ultimo grupo de 2 chars base64url codifica UN byte
			// entero, asi que el ultimo char solo aporta 4 bits. Los 2 bits sobrantes los ignora el
			// decodificador —Node igual que Go—, de modo que 16 de las 64 cadenas posibles para ese
			// caracter decodifican a los MISMOS bytes. Cuando la "X" caia en ese grupo, la "firma
			// invalida" era la firma buena y `verifyJWT` la aceptaba, que es exactamente lo que
			// hacia que la asercion no comprobara lo que decia comprobar.
			//
			// Se ha medido tambien que `verifyJWT` NO acepta ninguna mutacion que no colisione
			// (0 de 33 en el mismo muestreo): el unico modo en que este test poda fallar era la
			// colision, que es justo la que se ha eliminado. Ventana #59 en .planning/WINDOWS.md.
			const parts = goSignedJWT.split('.');
			const rawSig = Buffer.from(parts[2], 'base64url');
			rawSig[0] ^= 0x01;
			const tampered = parts[0] + '.' + parts[1] + '.' + rawSig.toString('base64url');
			
			const result = await verifyJWT(tampered, publicKey, true);
			
			expect(result).toBeNull();
		});
	});

	describe('Test Vector 6: Expired JWT rejected', () => {
		it('should reject expired JWT', async () => {
			const expiredJWT = testVectors.expired_jwt;
			const publicKeyHex = testVectors.public_key;
			
			const pubKeyBytes = new Uint8Array(publicKeyHex.match(/.{1,2}/g)!.map(byte => parseInt(byte, 16)));
			const publicKey = await importPublicKey(pubKeyBytes, true);
			
			const result = await verifyJWT(expiredJWT, publicKey, true);
			
			expect(result).toBeNull();
		});
	});

	describe('JWT structure compliance', () => {
		it('should have EdDSA algorithm in header', async () => {
			const seedHex = testVectors.seed;
			const seedBytes = new Uint8Array(seedHex.match(/.{1,2}/g)!.map(byte => parseInt(byte, 16)));
			const identity = await loadIdentity(seedBytes, true);
			
			const now = Math.floor(Date.now() / 1000);
			const exp = now + 24 * 60 * 60;
			
			const payload = {
				iss: testVectors.claims.iss,
				sub: 'invitation',
				aud: 'any',
				project_id: 42,
				project_name: 'Test Project',
				access: 'rw',
				folder_path: '/test',
				exp,
				nbf: now,
				iat: now,
			};
			
			const jwt = await signJWT(payload, identity.privateKey as Uint8Array, true);
			const parts = jwt.split('.');
			
			// Decode header
			const headerBytes = Buffer.from(parts[0], 'base64url');
			const header = JSON.parse(headerBytes.toString());
			
			expect(header.alg).toBe('EdDSA');
			expect(header.typ).toBe('JWT');
		});

		it('should have required claims in payload', async () => {
			const seedHex = testVectors.seed;
			const seedBytes = new Uint8Array(seedHex.match(/.{1,2}/g)!.map(byte => parseInt(byte, 16)));
			const identity = await loadIdentity(seedBytes, true);
			
			const now = Math.floor(Date.now() / 1000);
			const exp = now + 24 * 60 * 60;
			
			const payload = {
				iss: testVectors.claims.iss,
				sub: 'invitation',
				aud: 'any',
				project_id: 42,
				project_name: 'Test Project',
				access: 'rw',
				folder_path: '/test',
				exp,
				nbf: now,
				iat: now,
			};
			
			const jwt = await signJWT(payload, identity.privateKey as Uint8Array, true);
			const parts = jwt.split('.');
			
			// Decode payload
			const payloadBytes = Buffer.from(parts[1], 'base64url');
			const decoded = JSON.parse(payloadBytes.toString());
			
			expect(decoded.alg).toBeUndefined(); // alg is in header, not payload
			expect(decoded.iss).toBe(testVectors.claims.iss);
			expect(decoded.sub).toBe('invitation');
			expect(decoded.aud).toBe('any');
			expect(decoded.project_id).toBe(42);
			expect(decoded.project_name).toBe('Test Project');
			expect(decoded.access).toBe('rw');
			expect(decoded.folder_path).toBe('/test');
			expect(decoded.exp).toBeDefined();
			expect(decoded.nbf).toBeDefined();
			expect(decoded.iat).toBeDefined();
		});
	});
});