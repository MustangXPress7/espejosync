/**
 * Join token utilities.
 *
 * Pure helpers for decoding and extracting authority-signed invitation tokens.
 * Extracted from web/static/app.js (phase 24.8, G-24.8-06) to reduce the
 * app.js god node surface.
 */

// Decode a base64url-encoded JWT-style token payload (no signature verification).
// HMAC-only links have 2 segments; authority-signed invitations add a third
// Ed25519 signature segment. The preview only needs the payload.
export function decodeJoinToken(token: string): any | null {
	try {
		const parts = token.split('.');
		if (parts.length < 2) return null;
		const payloadB64 = parts[0];
		// Add padding if needed for base64
		const padded = payloadB64 + '='.repeat((4 - payloadB64.length % 4) % 4);
		const json = atob(padded.replace(/-/g, '+').replace(/_/g, '/'));
		return JSON.parse(json);
	} catch (e) {
		console.error('Failed to decode token:', e);
		return null;
	}
}

// Extract a join token from either the raw token (payload.sig) or a full
// join link https://host:port/join?join_token=<token> sent by the owner.
export function extractJoinToken(input: string): string {
	const raw = (input || '').trim();
	if (!raw) return '';
	// Acepta tanto el token crudo como el enlace completo.
	const m = raw.match(/[?&]join_token=([^&]+)/);
	return m ? decodeURIComponent(m[1]) : raw;
}
