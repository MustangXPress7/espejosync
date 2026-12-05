/**
 * Sync-completed toast helper (23.2-06, D-16/D-17).
 *
 * Single source of the "Sincronizacion completada" toast for push + pull +
 * bridge completion paths, on every role (owner, collaborator, server).
 * Dedups by (operation, project_id) with a short TTL so a burst of
 * completion events (e.g. background sync + manual pull landing together)
 * produces one toast instead of N.
 *
 * Pure logic + a thin showToast call so it is unit-testable under vitest
 * without booting the SPA. esbuild inlines this module into dist/app.js.
 */

const TTL_MS = 5000;

let serverMode = false;
let silenced = false;

const seen = new Set();

export function setServerMode(value) {
	serverMode = !!value;
}

export function isSyncToastSilenced() {
	return silenced;
}

export function setSyncToastSilenced(value) {
	silenced = !!value;
}

export function showSyncCompletedToast(operation, projectId) {
	// In server mode the operator can silence these toasts (default on).
	if (serverMode && silenced) return false;

	const key = `${operation}:${projectId}`;
	if (seen.has(key)) return false;

	seen.add(key);
	setTimeout(() => seen.delete(key), TTL_MS);

	const msg = 'Sincronización completada';
	const toastFn =
		(typeof showToast === 'function' && showToast) ||
		(typeof globalThis !== 'undefined' && typeof globalThis.showToast === 'function' && globalThis.showToast) ||
		(typeof window !== 'undefined' && typeof window.showToast === 'function' && window.showToast);
	if (typeof toastFn === 'function') {
		toastFn(msg, 'success');
	}
	return true;
}

// Test-only reset hook.
export function _resetSyncToastForTests() {
	seen.clear();
	silenced = false;
	serverMode = false;
}