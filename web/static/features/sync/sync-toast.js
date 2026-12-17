/**
 * Sync-completed toast helper (23.2-06, D-16/D-17).
 *
 * Single source of the "Sincronizacion completada" toast for push + pull +
 * bridge completion paths, on every role (owner, collaborator, server).
 * Dedups by (operation, project_id) with a short TTL so a burst of
 * completion events (e.g. background sync + manual pull landing together)
 * produces one toast instead of N.
 *
 * Pure logic + a thin espejo:toast dispatch so it is unit-testable under
 * vitest without booting the SPA. esbuild inlines this module into dist/app.js.
 */
import { t } from '../../lib/i18n.js';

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

	const msg = t('sync.completed');
	// 24.14-07: the shell renderer listens for espejo:toast on document and is
	// installed when the app bundle evaluates — before any sync can complete
	// (completion only happens after boot, from user-triggered work). With no
	// renderer mounted (tests, no shell) the dispatch is a silent no-op, as
	// the old global fallback was. Never a new global.
	try {
		if (typeof document !== 'undefined') {
			document.dispatchEvent(new CustomEvent('espejo:toast', { detail: { type: 'success', message: msg } }));
		}
	} catch { /* no renderer mounted — silent no-op */ }
	return true;
}

// Test-only reset hook.
export function _resetSyncToastForTests() {
	seen.clear();
	silenced = false;
	serverMode = false;
}